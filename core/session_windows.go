//go:build windows

package core

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	ole "github.com/go-ole/go-ole"
	oleutil "github.com/go-ole/go-ole/oleutil"
	"github.com/woeoio/go-com/sink"
	"golang.org/x/sys/windows"
)

// StartApp 是"每进程"配额（约 64 次，跨 APIObj / GUID 共享），因此计数放在包级，
// 进程退出即归零。到限返回 ErrRestartRequired，调用方应退出进程让守护拉起。
var processStartCalls int64

func reserveStartCall(maxCalls int) error {
	if maxCalls <= 0 {
		atomic.AddInt64(&processStartCalls, 1)
		return nil
	}
	for {
		cur := atomic.LoadInt64(&processStartCalls)
		if cur >= int64(maxCalls) {
			return ErrRestartRequired
		}
		if atomic.CompareAndSwapInt64(&processStartCalls, cur, cur+1) {
			return nil
		}
	}
}

type callRequest struct {
	fn     func(*ole.IDispatch) error
	result chan error
}

// session 是 Session 接口的唯一实现。除 mu 保护的回调列表与状态位外，
// 所有字段只在 Run 所在的 STA 线程访问。
type session struct {
	cfg  Config
	logf func(string, ...any)

	calls      chan callRequest
	rawEvents  chan sink.Event
	stopSignal chan int64
	done       chan struct{}
	closeOnce  sync.Once

	mu           sync.RWMutex
	rawHandlers  []func(sink.Event)
	stopHandlers []func(int64)
	root         *ole.IDispatch
	api          *ole.IDispatch
	conn         *sink.Conn

	staThreadID uint32
	started     bool
	registered  bool
	startCalls  int
	running     int32 // 0 未启动 / 1 运行中 / 2 已停止
}

func newSession(cfg Config) *session {
	logf := cfg.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &session{
		cfg:        cfg,
		logf:       logf,
		calls:      make(chan callRequest, 128),
		rawEvents:  make(chan sink.Event, 256),
		stopSignal: make(chan int64, 8),
		done:       make(chan struct{}),
	}
}

func (s *session) closeDone() {
	s.closeOnce.Do(func() { close(s.done) })
}

// Run 在调用方 goroutine 上建立 STA 并阻塞主循环。
func (s *session) Run(ctx context.Context) error {
	if !atomic.CompareAndSwapInt32(&s.running, 0, 1) {
		return errors.New("core.Session: Run 只能调用一次")
	}
	defer func() {
		atomic.StoreInt32(&s.running, 2)
		s.closeDone()
	}()

	select {
	case <-s.done:
		return errors.New("core.Session: 会话已关闭，不能启动")
	default:
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	s.staThreadID = windows.GetCurrentThreadId()

	hr := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED)
	if hr != nil {
		if oe, ok := hr.(*ole.OleError); !ok || oe.Code() != 1 { // 1 = S_FALSE（本线程已初始化）
			return DescribeErr("CoInitializeEx", hr)
		}
	}
	defer ole.CoUninitialize()

	if err := s.createAPI(); err != nil {
		return err
	}
	defer s.releaseAPI()

	if err := s.subscribe(); err != nil {
		return err
	}
	defer func() {
		s.mu.Lock()
		conn := s.conn
		s.conn = nil
		s.mu.Unlock()
		if conn != nil {
			_ = conn.Close()
		}
	}()

	if err := s.startApp(); err != nil {
		return err
	}
	defer s.shutdown()

	s.logf("rtx session started: %s:%d app=%s", s.cfg.Server, s.cfg.ServerPort, s.cfg.AppName)
	return s.runLoop(ctx)
}

// createAPI 创建根对象与 APIObj，并写入 SDK 属性。只在 STA 线程调用。
func (s *session) createAPI() error {
	rootUnk, err := oleutil.CreateObject(RootProgID)
	if err != nil {
		return DescribeErr("CreateObject("+RootProgID+")", err)
	}
	defer rootUnk.Release()

	root, err := rootUnk.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return DescribeErr("QueryInterface IDispatch", err)
	}
	defer root.Release()

	v, err := oleutil.CallMethod(root, "CreateAPIObj")
	if err != nil {
		return DescribeErr("CreateAPIObj", err)
	}
	api := v.ToIDispatch()
	if api == nil {
		v.Clear()
		return ConfigError("CreateAPIObj 未返回 IDispatch")
	}
	api.AddRef()
	v.Clear()

	s.mu.Lock()
	s.root = root
	s.root.AddRef()
	s.api = api
	s.mu.Unlock()

	props := []struct {
		name string
		val  interface{}
	}{
		{"ServerIP", s.cfg.Server},
		{"ServerPort", s.cfg.ServerPort}, // int16：SDK 硬约束
		{"AppGUID", s.cfg.AppGUID},
		{"AppName", s.cfg.AppName},
		{"AppPriority", s.cfg.AppPriority},
		{"AppAction", int32(1)}, // AA_COPY
		{"FilterAppName", s.cfg.FilterAppName},
		{"FilterRequestType", s.cfg.FilterRequestType},
		{"FilterResponseType", s.cfg.FilterResponseType},
		{"FilterSender", s.cfg.FilterSender},
		{"FilterReceiver", s.cfg.FilterReceiver},
		{"FilterReceiverState", s.cfg.FilterReceiverState},
		{"FilterKey", s.cfg.FilterKey},
	}
	for _, p := range props {
		if _, err := oleutil.PutProperty(api, p.name, p.val); err != nil {
			return DescribeErr("PutProperty("+p.name+")", err)
		}
	}
	return nil
}

func (s *session) releaseAPI() {
	s.mu.Lock()
	root, api := s.root, s.api
	s.root, s.api = nil, nil
	s.mu.Unlock()
	if api != nil {
		api.Release()
	}
	if root != nil {
		root.Release()
	}
}

// subscribe 一次发现事件 IID 并订阅 OnRecvMessage + OnAppStop。
// 重连不重新发现——UnRegisterApp 后 TypeLib 可能失效（0x800401FD）。
func (s *session) subscribe() error {
	eventIID, err := sink.DiscoverEventIIDFromDispatch(s.api)
	if err != nil || strings.TrimSpace(eventIID) == "" {
		// 真机已确认事件 IID，发现失败时按已知常量回退，不让整条会话起不来。
		s.logf("warn: 事件 IID 发现失败(%v)，回退 %s", err, EventIIDApp)
		eventIID = EventIIDApp
	}
	if !strings.EqualFold(eventIID, EventIIDApp) {
		s.logf("warn: EventIID=%s 与预期 %s 不同（继续按发现值订阅）", eventIID, EventIIDApp)
	}

	handlers := map[int32]sink.Handler{
		DispIDRecvMessage: func(_ context.Context, e sink.Event) error {
			// sink handler 跑在非 STA goroutine，只投递；IDispatch 参数留到 STA 主循环解析。
			select {
			case s.rawEvents <- e:
			default: // 队列满则丢弃并立即释放 sink 已 AddRef 的参数
				releaseEventArgs(e)
			}
			return nil
		},
		DispIDAppStop: func(_ context.Context, e sink.Event) error {
			var code int64
			if len(e.Args) > 0 {
				code = VariantInt64(e.Args[0].Value)
			}
			releaseEventArgs(e)
			s.logf("OnAppStop iCode=%d，投递重连信号", code)
			select {
			case s.stopSignal <- code:
			default:
			}
			return nil
		},
	}

	conn, err := sink.Subscribe(sink.Config{
		Dispatch: s.api,
		EventIID: eventIID,
		Handlers: handlers,
		Channel:  256,
	})
	if err != nil {
		return DescribeErr("sink.Subscribe", err)
	}
	s.mu.Lock()
	s.conn = conn
	s.mu.Unlock()
	return nil
}

// releaseEventArgs 释放 sink 已 AddRef 的 IDispatch/IUnknown 事件参数。
func releaseEventArgs(e sink.Event) {
	for _, arg := range e.Args {
		switch v := arg.Value.(type) {
		case *ole.IDispatch:
			if v != nil {
				v.Release()
			}
		case *ole.IUnknown:
			if v != nil {
				v.Release()
			}
		}
	}
}

// callStartApp 是唯一允许调用 SDK StartApp 的入口，进程内累计次数数得准。
func (s *session) callStartApp() error {
	if err := reserveStartCall(s.cfg.MaxStartCalls); err != nil {
		s.logf("StartApp 累计 %d 次已达上限 MaxStartCalls=%d，返回 ErrRestartRequired",
			atomic.LoadInt64(&processStartCalls), s.cfg.MaxStartCalls)
		return err
	}
	s.startCalls++
	rv, err := oleutil.CallMethod(s.api, "StartApp", "", s.cfg.AppThread)
	if err != nil {
		return DescribeErr("StartApp", err)
	}
	rv.Clear()
	s.started = true
	return nil
}

// startApp：优先 StartApp；仅"应用不存在"(-12758) 才 RegisterApp 一次。
func (s *session) startApp() error {
	err := s.callStartApp()
	if err == nil {
		return nil
	}
	if IsRestartRequired(err) {
		return err
	}
	if IsAppNotFound(err) {
		s.logf("StartApp 返回 -12758（应用不存在），RegisterApp 一次")
		if err := s.registerApp(); err != nil {
			return err
		}
		if err := s.callStartApp(); err != nil {
			if IsRestartRequired(err) {
				return err
			}
			return DescribeErr("StartApp(after RegisterApp)", err)
		}
		return nil
	}
	if IsBadStartState(err) {
		s.logf("StartApp 返回 -2136340283（错误启动状态），StopApp 后重试")
		s.stopApp()
		if err := s.callStartApp(); err != nil {
			if IsRestartRequired(err) {
				return err
			}
			return DescribeErr("StartApp(after StopApp)", err)
		}
		return nil
	}
	return err
}

func (s *session) registerApp() error {
	if _, err := oleutil.CallMethod(s.api, "RegisterApp"); err != nil {
		return DescribeErr("RegisterApp", err)
	}
	s.registered = true
	s.logf("RegisterApp 完成（本进程首次且唯一一次）")
	return nil
}

func (s *session) stopApp() {
	if !s.started || s.api == nil {
		return
	}
	if rv, err := oleutil.CallMethod(s.api, "StopApp"); err == nil {
		rv.Clear()
	}
	s.started = false
}

func (s *session) shutdown() {
	s.stopApp()
	// 服务端注册是持久化的：正常退出不反注册，避免应用爆满。
	_ = s.registered
	s.logf("rtx session shutdown")
}

// runLoop 是 STA 主循环：消息泵 + 事件解析 + CallApp 调度 + OnAppStop 退避重连。
func (s *session) runLoop(ctx context.Context) error {
	pump := time.NewTicker(time.Millisecond)
	defer pump.Stop()

	var status <-chan time.Time
	var statusTick *time.Ticker
	if s.cfg.StatusEvery > 0 {
		statusTick = time.NewTicker(s.cfg.StatusEvery)
		defer statusTick.Stop()
		status = statusTick.C
	}

	for {
		select {
		case <-s.done:
			return nil
		case <-ctx.Done():
			return nil
		case <-pump.C:
			sink.PumpSTA() // RTX 事件跨 apartment 投递，必须在本 STA 线程泵
		case e := <-s.rawEvents:
			s.dispatchRaw(e)
		case code := <-s.stopSignal:
			s.mu.RLock()
			handlers := append([]func(int64){}, s.stopHandlers...)
			s.mu.RUnlock()
			for _, h := range handlers {
				h(code)
			}
			s.stopApp()
			// reconnect 内部持续退避重试直到成功 / ctx 取消 / 配额到限；
			// 失败不再退出循环等下一次 OnAppStop（同 GUID 冲突时永远等不到）。
			if err := s.reconnectLoop(ctx); err != nil {
				return err
			}
		case req := <-s.calls:
			req.result <- req.fn(s.api)
		case <-status:
			s.mu.RLock()
			backlog := 0
			if s.conn != nil {
				backlog = s.conn.Backlog()
			}
			s.mu.RUnlock()
			s.logf("status raw=%d stop=%d startCalls=%d/%d goroutines=%d sinkBacklog=%d",
				len(s.rawEvents), s.startCalls, atomic.LoadInt64(&processStartCalls),
				s.cfg.MaxStartCalls, runtime.NumGoroutine(), backlog)
		}
	}
}

func (s *session) dispatchRaw(e sink.Event) {
	defer releaseEventArgs(e)
	s.mu.RLock()
	handlers := append([]func(sink.Event){}, s.rawHandlers...)
	s.mu.RUnlock()
	for _, h := range handlers {
		h(e)
	}
}

// reconnectLoop 在 OnAppStop 后持续退避重试 StartApp，直到：
//   - 成功（回到正常消息泵）；
//   - ctx 取消 / 会话关闭（正常退出）；
//   - 配额到限 IsRestartRequired（返回错误，由调用方 os.Exit(3) 让守护拉起新进程）。
//
// 修复要点（2026-12-10 真机）：旧实现每次 OnAppStop 只重试一次，失败就退出循环
// 并把 backoff 翻倍存起来，但下一个 stopSignal 永远不来（同 GUID 被踢时对方仍占着
// 应用），于是再也不重连。现在失败后在循环内用 timer 继续下一次退避重试。
func (s *session) reconnectLoop(ctx context.Context) error {
	backoff := s.cfg.ReconnectBase
	if backoff <= 0 {
		backoff = 5 * time.Second
	}
	max := s.cfg.ReconnectMax
	if max <= 0 {
		max = 2 * time.Minute
	}
	for {
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-s.done:
			timer.Stop()
			return nil
		case <-timer.C:
		}

		s.logf("reconnect: StartApp（退避 %s，不反注册；累计 %d/%d）",
			backoff, atomic.LoadInt64(&processStartCalls), s.cfg.MaxStartCalls)
		err := s.startApp()
		if err == nil {
			s.logf("reconnect ok")
			return nil
		}
		if IsRestartRequired(err) {
			s.logf("reconnect 终止：%v", err)
			return err
		}
		s.logf("reconnect failed: %v；下次退避重试", err)
		next := backoff * 2
		if next > max {
			next = max
		}
		backoff = next
	}
}

func (s *session) onSTAThread() bool {
	return s.staThreadID != 0 && windows.GetCurrentThreadId() == s.staThreadID
}

// ---- Session 接口实现 ----

func (s *session) Root() *ole.IDispatch {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.root
}

func (s *session) API() *ole.IDispatch {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.api
}

func (s *session) Subscribe(disp *ole.IDispatch, eventIID string, handlers map[int32]sink.Handler) (*sink.Conn, error) {
	if disp == nil {
		return nil, ConfigError("Subscribe: disp 不能为空")
	}
	var conn *sink.Conn
	err := s.CallApp(func(_ *ole.IDispatch) error {
		c, err := sink.Subscribe(sink.Config{
			Dispatch: disp,
			EventIID: eventIID,
			Handlers: handlers,
			Channel:  256,
		})
		if err != nil {
			return DescribeErr("sink.Subscribe", err)
		}
		conn = c
		return nil
	})
	return conn, err
}

func (s *session) RawEvents() chan<- sink.Event { return s.rawEvents }

func (s *session) AddRawHandler(fn func(sink.Event)) {
	if fn == nil {
		return
	}
	s.mu.Lock()
	s.rawHandlers = append(s.rawHandlers, fn)
	s.mu.Unlock()
}

func (s *session) AddStopHandler(fn func(int64)) {
	if fn == nil {
		return
	}
	s.mu.Lock()
	s.stopHandlers = append(s.stopHandlers, fn)
	s.mu.Unlock()
}

func (s *session) CallApp(fn func(*ole.IDispatch) error) error {
	if fn == nil {
		return ConfigError("CallApp: fn 不能为空")
	}
	if atomic.LoadInt32(&s.running) == 0 {
		return errors.New("core.Session: 尚未 Run，不能调用 COM")
	}
	if s.onSTAThread() {
		return fn(s.api)
	}
	req := callRequest{fn: fn, result: make(chan error, 1)}
	select {
	case <-s.done:
		return errors.New("core.Session: 会话已关闭")
	case s.calls <- req:
	}
	select {
	case <-s.done:
		return errors.New("core.Session: 会话已关闭")
	case err := <-req.result:
		return err
	}
}

func (s *session) Close() error {
	s.closeDone()
	return nil
}
