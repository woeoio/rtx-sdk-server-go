//go:build windows

package rtx

import (
	"context"

	"github.com/woeoio/rtx-sdk-server-go/core"
)

// Client 是库的顶层门面，代表一次到 RTX Server 的连接。
// 消费者只需与 Client 及其返回的对象域交互，不接触 COM 细节。
//
// TODO(实现期): Client 内部持有 core.Session；各对象域方法按需构造并返回对应包装对象。
// 生命周期：NewClient 创建（尚未连 COM）→ 调用 Start/Run 启动会话 → Close 释放。
type Client struct {
	cfg     Config
	session core.Session
}

// Config 是顶层配置，内嵌 core.Config 并预留库级扩展项。
type Config struct {
	core.Config

	// InstallDir RTX 服务端安装目录。留空则由 install.Detect() 自动探测。
	// 用于"从物理目录复制附件"路径；不影响消息监控主链路。
	InstallDir string
}

// NewClient 创建客户端（不建立 COM 连接，COM 初始化在 Run 所在的 STA 线程完成）。
func NewClient(cfg Config) (*Client, error) {
	if err := cfg.Config.Validate(); err != nil {
		return nil, err
	}
	panic("rtx.NewClient: TODO — 实现期填充（构造 core.Session）")
}

// Run 启动会话并阻塞主循环，直到 ctx 取消或 ErrRestartRequired。
// 必须在专用 goroutine 调用。
func (c *Client) Run(ctx context.Context) error {
	panic("rtx.Client.Run: TODO — 实现期填充（委托 core.Session.Run）")
}

// Close 释放会话资源，可重复调用。
func (c *Client) Close() error {
	panic("rtx.Client.Close: TODO — 实现期填充")
}

// 对象域入口（TODO: 各返回对应包的接口类型，避免根包反向依赖具体实现）。
// 设计取舍：这些 getter 在后续阶段实现；当前骨架只声明意图，不 import 对象域包，
// 以免骨架阶段产生包级循环依赖。正式实现时可在此聚合，或让消费者直接 import 子包。
