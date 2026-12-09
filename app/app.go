//go:build windows

package app

import (
	"context"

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
// TODO(实现期): 内部持有 core.Session；Run 委托 Session.Run，事件经 xml.ParseMessageContent 解析。
type App interface {
	// OnMessage 注册消息回调（必须在 Run 前调用）。
	OnMessage(cb OnMessage)
	// OnStopped 注册应用停止回调。
	OnStopped(cb OnStopped)
	// Run 启动监控并阻塞；必须在专用 goroutine 调用。
	Run(ctx context.Context) error
	// SendMessage 用当前应用对象主动发消息（SDK 的 SendMessage / CreateMessage）。
	SendMessage(receivers, content string) error
}

// Options 是 App 的构造参数。
type Options struct {
	Session core.Session
	// Parser 允许业务替换 Content 解析器（业务扩展点：每个应用 Content 可能不同）。
	// 为空则用 xml.ParseMessageContent。
	Parser func(string) (*model.Message, error)
}

// New 创建消息监控应用对象。
func New(opts Options) (App, error) {
	if opts.Parser == nil {
		opts.Parser = xml.ParseMessageContent
	}
	panic("app.New: TODO — 实现期填充")
}
