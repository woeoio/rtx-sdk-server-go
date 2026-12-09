//go:build windows

package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	ole "github.com/go-ole/go-ole"
	oleutil "github.com/go-ole/go-ole/oleutil"
	"github.com/woeoio/go-com/sink"

	"github.com/woeoio/rtx-sdk-server-go/core"
	"github.com/woeoio/rtx-sdk-server-go/model"
	"github.com/woeoio/rtx-sdk-server-go/xml"
)

// OnMessage 是业务侧接收消息的回调。参数由 STA 线程解析成 model.Message 后才投递，
// 业务回调在自己的 goroutine 执行，可安全做入库 / 落盘等耗时操作，不阻塞 STA 泵。
type OnMessage func(ctx context.Context, m *model.Message)

// OnStopped 在 OnAppStop 触发时通知业务层降级（iCode 是 SDK 退出码）。
type OnStopped func(iCode int64)

// App 是 IRTXSAPIObj 的 Go 包装。
// 注册生命周期、重连、事件线程亲和、StartApp 配额全部由 core.Session 统一实现。
type App interface {
	// OnMessage 注册消息回调（建议在 Run 前调用）。
	OnMessage(cb OnMessage)
	// OnStopped 注册应用停止回调。
	OnStopped(cb OnStopped)
	// Run 启动监控并阻塞；必须在专用 goroutine 调用。
	Run(ctx context.Context) error
	// SendMessage 用当前应用对象主动发消息（SDK 的 CreateMessage + SendMessage）。
	SendMessage(receivers, content string) error
	// Session 暴露底层会话，供高级用法扩展。
	Session() core.Session
}

// Options 是 App 的构造参数。
type Options struct {
	Session core.Session
	// Sender 主动发消息时写入 IRTXSAPIMessage.Sender；留空则由服务端按注册应用填充。
	Sender string
	// MsgType 主动发消息的消息类型，默认 Tencent.RTX.IM。
	MsgType string
	// Parser 允许业务替换 Content 解析策略；默认 xml.ParseMessageContent。
	Parser func(string) (*model.Message, error)
	// Logf 可选日志回调。
	Logf func(string, ...any)
}

type app struct {
	s      core.Session
	opts   Options
	parser func(string) (*model.Message, error)
	logf   func(string, ...any)

	mu        sync.RWMutex
	onMessage OnMessage
	onStopped OnStopped
	runCtx    context.Context
}

// New 基于会话创建消息监控对象，并注册 STA 事件解析回调。
//
// 关键点：OnRecvMessage 的 IDispatch 参数只能在创建它的 STA 线程解析，
// 因此这里只向 Session 注册处理器，由 Session 的 STA 主循环同步调用 handleRaw；
// 业务回调则在独立 goroutine 执行，避免阻塞消息泵。
func New(opts Options) (App, error) {
	if opts.Session == nil {
		return nil, core.ConfigError("app.New: Session 不能为空")
	}
	if opts.Parser == nil {
		opts.Parser = xml.ParseMessageContent
	}
	if opts.MsgType == "" {
		opts.MsgType = "Tencent.RTX.IM"
	}
	logf := opts.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}
	a := &app{s: opts.Session, opts: opts, parser: opts.Parser, logf: logf}

	opts.Session.AddRawHandler(a.handleRaw)
	opts.Session.AddStopHandler(func(iCode int64) {
		a.mu.RLock()
		cb := a.onStopped
		a.mu.RUnlock()
		if cb != nil {
			go cb(iCode)
		}
	})
	return a, nil
}

// handleRaw 在 STA 线程被调用；返回后 Session 统一 Release 事件参数。
func (a *app) handleRaw(e sink.Event) {
	if len(e.Args) == 0 {
		a.logf("app: OnRecvMessage 无参数")
		return
	}
	msgDisp, ok := e.Args[0].Value.(*ole.IDispatch)
	if !ok || msgDisp == nil {
		a.logf("app: OnRecvMessage 参数不是 IDispatch")
		return
	}

	sender, err := core.GetPropText(msgDisp, "Sender")
	if err != nil {
		a.logf("app: %v", err)
		return
	}
	receivers, err := core.GetPropText(msgDisp, "Receivers")
	if err != nil {
		a.logf("app: %v", err)
		return
	}
	content, err := core.GetPropText(msgDisp, "Content")
	if err != nil {
		a.logf("app: %v", err)
		return
	}

	m, err := a.parser(content)
	if err != nil {
		a.logf("app: 解析 Content 失败: %v", err)
		return
	}
	// SDK 属性是权威字段：Initiator / DisGroupRecv 不是完整收发人。
	if sender != "" {
		m.Sender = sender
	}
	if receivers != "" {
		m.Receivers = splitReceivers(receivers)
	}
	if v, err := oleutil.GetProperty(msgDisp, "TimeSent"); err == nil {
		if sec := core.VariantInt64(v.Value()); sec > 0 {
			m.TimeSent = time.Unix(sec, 0)
		}
		v.Clear()
	}

	a.mu.RLock()
	cb, ctx := a.onMessage, a.runCtx
	a.mu.RUnlock()
	if cb != nil {
		if ctx == nil {
			ctx = context.Background()
		}
		go cb(ctx, m)
	}
}

func splitReceivers(s string) []string {
	parts := strings.Split(s, ";")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (a *app) OnMessage(cb OnMessage) {
	a.mu.Lock()
	a.onMessage = cb
	a.mu.Unlock()
}

func (a *app) OnStopped(cb OnStopped) {
	a.mu.Lock()
	a.onStopped = cb
	a.mu.Unlock()
}

func (a *app) Run(ctx context.Context) error {
	a.mu.Lock()
	a.runCtx = ctx
	a.mu.Unlock()
	return a.s.Run(ctx)
}

func (a *app) Session() core.Session { return a.s }

// SendMessage 在 STA 线程内完成 CreateMessage → 写属性 → SendMessage → Release。
// 全程不把 COM 指针带出 STA，避免跨线程 Release 与 RPC_E_WRONG_THREAD。
func (a *app) SendMessage(receivers, content string) error {
	return a.s.CallApp(func(api *ole.IDispatch) error {
		v, err := oleutil.CallMethod(api, "CreateMessage")
		if err != nil {
			return core.DescribeErr("CreateMessage", err)
		}
		msg := v.ToIDispatch()
		if msg == nil {
			v.Clear()
			return errors.New("app: CreateMessage 未返回 IDispatch")
		}
		msg.AddRef()
		v.Clear()
		defer msg.Release()

		props := []struct {
			name string
			val  string
		}{
			{"Sender", a.opts.Sender},
			{"Receivers", receivers},
			{"Content", content},
			{"MsgType", a.opts.MsgType},
		}
		for _, p := range props {
			if p.val == "" {
				continue
			}
			if _, err := oleutil.PutProperty(msg, p.name, p.val); err != nil {
				return core.DescribeErr("PutProperty("+p.name+")", err)
			}
		}

		rv, err := oleutil.CallMethod(api, "SendMessage", msg, int16(-1)) // VARIANT_BOOL bSynMode
		if err != nil {
			return core.DescribeErr("SendMessage", err)
		}
		rv.Clear()
		return nil
	})
}
