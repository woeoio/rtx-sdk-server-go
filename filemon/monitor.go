//go:build windows

package filemon

import (
	"context"
	"strconv"
	"strings"
	"sync"

	ole "github.com/go-ole/go-ole"
	"github.com/woeoio/go-com/sink"

	"github.com/woeoio/rtx-sdk-server-go/core"
	"github.com/woeoio/rtx-sdk-server-go/model"
	"github.com/woeoio/rtx-sdk-server-go/xml"
)

// OnUploaded 是文件上传通知回调。回调在后台 goroutine 执行（Invoke 返回之后），
// 因此在回调里调用 DownloadFile 是安全的，拿到的将是保留下来的真实文件。
//
// 返回值 download 保留兼容语义：SDK 已在 COM 回调线程同步回写 [out] pbDownload=True
// 保留服务端源文件，业务据此显式 DownloadFile；返回 false 仅作业务提示，不影响
// 已回写的保留决策（宁可多保留一个临时文件，也不要误删导致 DownloadFile 拿空壳）。
//
// 历史：2026-12-12 用 sink.SyncHandler + vtable.SetByRefBool 打通了 pbDownload
// 回写通道；此前因 Event.Args 只读、回调异步，回写赶不上 Invoke 返回，服务端删源，
// DownloadFile 只能拿到 0 字节空壳。主通道仍可用 filefetch 物理复制。
type OnUploaded func(f *model.UploadedFile) (download bool)

// DebugLog 可选诊断钩子：非 nil 时在 OnFileUploaded 同步回调里打印原始参数
// VType / 回写结果，用于排查 pbDownload out 参数是否被事件源正确传递。
// 仅用于 spike/排障，生产不设置即零开销。
var DebugLog func(format string, args ...any)

func debugf(format string, args ...any) {
	if DebugLog != nil {
		DebugLog(format, args...)
	}
}

// OnDownloadComplete / OnDownloadFailed 对应 SDK 的下载事件。
type OnDownloadComplete func()
type OnDownloadFailed func(iCode int64)

// Monitor 是 IRTXSAPIFileTransferMonitor 的 Go 包装。
type Monitor interface {
	OnUploaded(cb OnUploaded)
	OnDownloadComplete(cb OnDownloadComplete)
	OnDownloadFailed(cb OnDownloadFailed)

	StartMonitor() error
	StopMonitor() error
	DownloadFile(fileID, fileKey, savePath string) error
	Session() core.Session
	// Call 是未封装方法的逃生口。
	Call(name string, args ...interface{}) (string, error)
	Close() error
}

// Config 是文件监控对象的独立连接配置。
//
// 关键（2026-12-13 实测纠正）：OnFileUploaded 事件由 RTX **8003 文件服务端口**投递，
// 不是 AppServer 的 8006（8006 只收 APPMSG 消息）。官方 VB6 示例 FileTranferMonitor.frm
// 第 109 行 txtFileSvrPort 默认 8003、第 173-175 行把 ServerIP/ServerPort 设到监控对象上。
// 监控对象的 ServerPort 与 Session.ServerPort 相互独立，必须显式设置。
type Config struct {
	ServerIP   string // 默认 127.0.0.1
	ServerPort int    // 默认 8003（文件服务端口；<=0 时取默认）
}

const (
	defaultServerIP   = "127.0.0.1"
	defaultServerPort = 8003
)

func (c Config) withDefaults() Config {
	if c.ServerIP == "" {
		c.ServerIP = defaultServerIP
	}
	if c.ServerPort <= 0 {
		c.ServerPort = defaultServerPort
	}
	return c
}

type monitor struct {
	s    core.Session
	disp *ole.IDispatch
	conn *sink.Conn
	cfg  Config

	mu       sync.RWMutex
	uploaded OnUploaded
	done     OnDownloadComplete
	failed   OnDownloadFailed
}

// New 创建文件监控对象。可选传入 Config 覆盖连接地址；不传时用 127.0.0.1:8003。
func New(s core.Session, cfg ...Config) (Monitor, error) {
	if s == nil {
		return nil, core.ConfigError("filemon.New: Session 不能为空")
	}
	var c Config
	if len(cfg) > 0 {
		c = cfg[0]
	}
	c = c.withDefaults()
	d, err := core.CreateFromRoot(s, "CreateAPIFileMonitorObj")
	if err != nil {
		return nil, err
	}
	m := &monitor{s: s, disp: d, cfg: c}
	if err := m.subscribe(); err != nil {
		_ = core.ReleaseDispatch(s, d)
		return nil, err
	}
	return m, nil
}

func (m *monitor) Session() core.Session { return m.s }

// subscribe 用 sink.Discover 反查事件 IID/DISPID，不硬编码未实测的常量。
func (m *monitor) subscribe() error {
	return m.s.CallApp(func(_ *ole.IDispatch) error {
		iid, err := sink.DiscoverEventIIDFromDispatch(m.disp)
		if err != nil {
			return core.DescribeErr("DiscoverEventIID(filemon)", err)
		}
		infos, err := sink.DiscoverDispatch(m.disp)
		if err != nil {
			return core.DescribeErr("DiscoverDispatch(filemon)", err)
		}
		dispID := func(name string) (int32, bool) {
			for _, info := range infos {
				if strings.EqualFold(info.Name, name) {
					return info.DispID, true
				}
			}
			return 0, false
		}
		handlers := make(map[int32]sink.Handler)
		// OnFileUploaded 必须走同步通道：[out] pbDownload 的回写赶在 Invoke 返回前才生效，
		// 据此让服务端保留源文件，后续 DownloadFile 才能拿到真内容。
		syncHandlers := make(map[int32]sink.SyncHandler)
		if id, ok := dispID("OnFileUploaded"); ok {
			syncHandlers[id] = m.onUploadedSync
		}
		if id, ok := dispID("OnDownloadComplete"); ok {
			handlers[id] = func(context.Context, sink.Event) error {
				m.mu.RLock()
				cb := m.done
				m.mu.RUnlock()
				if cb != nil {
					go cb()
				}
				return nil
			}
		}
		if id, ok := dispID("OnDownloadFail"); ok {
			handlers[id] = func(_ context.Context, e sink.Event) error {
				code := int64(0)
				if len(e.Args) > 0 {
					code = core.VariantInt64(e.Args[0].Value)
				}
				m.mu.RLock()
				cb := m.failed
				m.mu.RUnlock()
				if cb != nil {
					go cb(code)
				}
				return nil
			}
		}
		if len(handlers) == 0 && len(syncHandlers) == 0 {
			return core.ConfigError("filemon: 未发现任何已知事件，无法订阅")
		}
		conn, err := sink.Subscribe(sink.Config{
			Dispatch:     m.disp,
			EventIID:     iid,
			Handlers:     handlers,
			SyncHandlers: syncHandlers,
			Channel:      256,
		})
		if err != nil {
			return core.DescribeErr("sink.Subscribe(filemon)", err)
		}
		m.conn = conn
		return nil
	})
}

// onUploadedSync 在 COM 回调（STA）线程同步执行：
//  1. 解析 UploadFileInfo；
//  2. 回写 [out] pbDownload=True，让服务端保留源文件（必须在 Invoke 返回前完成）；
//  3. 把业务回调异步投递，确保 DownloadFile 发生在 Invoke 返回之后——此时服务端
//     已读走 pbDownload=True 并保留文件，go-ole 的 STA marshal 保证这次 COM 调用
//     排在事件 Invoke 之后，DownloadFile 因此能拿到真实内容而非被删空的壳。
//
// 同步段只做解析 + 回写（微秒级），慢操作（DownloadFile）一律留在异步段。
func (m *monitor) onUploadedSync(_ context.Context, e *sink.SyncEvent) error {
	if len(e.Args) == 0 {
		return nil
	}
	raw, ok := e.Args[0].Value.(string)
	if !ok {
		return nil
	}
	f, err := xml.ParseUploadFileInfo(raw)
	if err != nil {
		return err
	}

	// OnFileUploaded(bstrUploadFileInfo, [out] pbDownload)：pbDownload 是自然序
	// 第 1 个（第二个）参数。回写 True 保留；回写失败不阻断业务通知（宁可业务
	// 自己 filefetch，也不要因为回写异常丢掉事件）。
	if DebugLog != nil {
		for i, a := range e.Args {
			debugf("[out-diag] arg[%d] VType=0x%04X value=%v", i, a.VType, a.Value)
		}
	}
	wrote := e.SetOutBool(1, true)
	debugf("[out-diag] SetOutBool(1,true)=%v cArgs=%d", wrote, len(e.Args))

	m.mu.RLock()
	cb := m.uploaded
	m.mu.RUnlock()
	if cb != nil {
		// 异步段：Invoke 返回后才真正执行业务回调（含 DownloadFile）。
		f := f
		go func() { _ = cb(f) }()
	}
	return nil
}

func (m *monitor) OnUploaded(cb OnUploaded) {
	m.mu.Lock()
	m.uploaded = cb
	m.mu.Unlock()
}
func (m *monitor) OnDownloadComplete(cb OnDownloadComplete) {
	m.mu.Lock()
	m.done = cb
	m.mu.Unlock()
}
func (m *monitor) OnDownloadFailed(cb OnDownloadFailed) {
	m.mu.Lock()
	m.failed = cb
	m.mu.Unlock()
}

func (m *monitor) StartMonitor() error {
	// 官方顺序：先设 ServerIP/ServerPort 到监控对象，再 StartFileMonitor。
	// VB6 示例把 ServerPort 作为字符串写（txtFileSvrPort.Text），这里同样用 PutText。
	if err := core.PutText(m.s, m.disp, "ServerIP", m.cfg.ServerIP); err != nil {
		return core.DescribeErr("filemon.ServerIP", err)
	}
	if err := core.PutText(m.s, m.disp, "ServerPort", strconv.Itoa(m.cfg.ServerPort)); err != nil {
		return core.DescribeErr("filemon.ServerPort", err)
	}
	return core.Invoke(m.s, m.disp, "StartFileMonitor")
}

// StopMonitor 断开事件订阅。SDK 没有 StopFileMonitor 方法，故不调用不存在的 COM 方法。
func (m *monitor) StopMonitor() error {
	if m.conn != nil {
		err := m.conn.Close()
		m.conn = nil
		return err
	}
	return nil
}

func (m *monitor) DownloadFile(fileID, fileKey, savePath string) error {
	return core.Invoke(m.s, m.disp, "DownloadFile", fileID, fileKey, savePath)
}
func (m *monitor) Call(name string, args ...interface{}) (string, error) {
	return core.CallText(m.s, m.disp, name, args...)
}
func (m *monitor) Close() error {
	_ = m.StopMonitor()
	if m.disp == nil {
		return nil
	}
	err := core.ReleaseDispatch(m.s, m.disp)
	m.disp = nil
	return err
}
