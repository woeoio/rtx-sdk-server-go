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

	"github.com/woeoio/rtx-sdk-server-go/aggregate"
	"github.com/woeoio/rtx-sdk-server-go/core"
	"github.com/woeoio/rtx-sdk-server-go/model"
	"github.com/woeoio/rtx-sdk-server-go/xml"
)

// OnMessage 是"原始消息"回调（事件 1）：OnRecvMessage 每触发一批就调用一次。
// 参数由 STA 线程解析成 model.Message 后才投递，业务回调在自己的 goroutine 执行，
// 可安全做入库 / 落盘等耗时操作，不阻塞 STA 泵。
// 注意：群聊超 25 人时同一条消息会分批触发多次，Receivers 只是当批约 25 人。
type OnMessage func(ctx context.Context, m *model.Message)

// OnMessageOnce 是"完整消息"回调（事件 2）：SDK 内部按消息 ID 合并所有批次后，
// 每条消息只调用一次，Receivers/DisGroupRecv 是合并去重后的全量接收人。
// 这是消息监控 / 入库场景 recommended 的事件——一条群消息只投递一次且收件人完整，
// 对应 VB6 cRtxMsgMonitor.OnRecvMsgOnce，但接收人是全量而非第一批的 25 人。
// 回调在独立 goroutine 执行。建议在 Run 前注册。
type OnMessageOnce = aggregate.OnComplete

// OnStopped 在 OnAppStop 触发时通知业务层降级（iCode 是 SDK 退出码）。
type OnStopped func(iCode int64)

// App 是 IRTXSAPIObj 的 Go 包装。
// 注册生命周期、重连、事件线程亲和、StartApp 配额全部由 core.Session 统一实现。
type App interface {
	// OnMessage 注册原始消息回调（事件 1，每批一次；建议在 Run 前调用）。
	OnMessage(cb OnMessage)
	// OnMessageOnce 注册完整消息回调（事件 2，每消息一次，接收人全量；建议在 Run 前调用）。
	OnMessageOnce(cb OnMessageOnce)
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

	// AggregateQuietPeriod 完整消息（事件 2）的静默窗口，默认 200ms；见 aggregate.Options。
	// AggregateFlushOnNewKey 收到不同消息时立即冲刷上一条（VB6 零延迟语义），默认 false。
	// AggregateMaxReceivers 单条完整消息最大接收人数，0 不限。
	AggregateQuietPeriod   time.Duration
	AggregateFlushOnNewKey bool
	AggregateMaxReceivers  int
}

type app struct {
	s      core.Session
	opts   Options
	parser func(string) (*model.Message, error)
	logf   func(string, ...any)
	agg    *aggregate.Aggregator

	mu            sync.RWMutex
	onMessage     OnMessage
	onMessageOnce OnMessageOnce
	onStopped     OnStopped
	runCtx        context.Context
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
	// 完整消息聚合器：内部缓冲多批、合并接收人、静默窗口到期只投递一次完整事件。
	a := &app{s: opts.Session, opts: opts, parser: opts.Parser, logf: logf}
	a.agg = aggregate.New(aggregate.Options{
		QuietPeriod:   opts.AggregateQuietPeriod,
		FlushOnNewKey: opts.AggregateFlushOnNewKey,
		MaxReceivers:  opts.AggregateMaxReceivers,
		Logf:          func(f string, args ...any) { logf("app: "+f, args...) },
	})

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
	if ctx == nil {
		ctx = context.Background()
	}
	// 事件 1：原始消息，每批都投递（群聊分批时会多次）。
	if cb != nil {
		go cb(ctx, m)
	}
	// 事件 2：把这一批喂给聚合器；同消息的多批会被合并，静默窗口到期后
	// 只投递一次带全量接收人的完整消息。仅在注册了 OnMessageOnce 时才聚合，
	// 避免无人订阅时白白维护缓冲计时器。
	a.mu.RLock()
	hasOnce := a.onMessageOnce != nil
	a.mu.RUnlock()
	if hasOnce {
		a.agg.Add(ctx, m)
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

// OnMessageOnce 注册完整消息回调。注册后聚合器开始缓冲；Register 后到达的
// 每一批都会进入聚合，静默窗口到期 / Close 时投递一次完整消息。
func (a *app) OnMessageOnce(cb OnMessageOnce) {
	a.mu.Lock()
	a.onMessageOnce = cb
	a.mu.Unlock()
	a.agg.OnComplete(cb)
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
	// 退出时冲刷仍在静默窗口内的最后一条消息，保证不漏。
	defer a.agg.Close()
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
