//go:build windows

package rtx

import (
	"context"
	"sync"

	"github.com/woeoio/rtx-sdk-server-go/app"
	"github.com/woeoio/rtx-sdk-server-go/core"
	"github.com/woeoio/rtx-sdk-server-go/install"
	"github.com/woeoio/rtx-sdk-server-go/root"
)

// Client 是库的顶层门面，代表一次到 RTX Server 的连接。
// 消费者只与 Client 及其返回的对象域交互，不接触 COM 细节。
//
// 生命周期：NewClient 创建（不建立 COM 连接）→ 在专用 goroutine 调用 Run
// → Close 释放。对象域入口在 Run 前后都可取得；真正的 COM 调用发生在 Run
// 建立的 STA 线程上。
type Client struct {
	cfg     Config
	session core.Session

	mu         sync.Mutex
	appObj     app.App
	rootObj    root.Root
	installDir string
}

// Config 是顶层配置，内嵌 core.Config 并预留库级扩展项。
type Config struct {
	core.Config

	// InstallDir RTX 服务端安装目录。留空则由 install.Detect() 自动探测。
	// 用于"从物理目录复制附件"路径；不影响消息监控主链路。
	InstallDir string

	// Sender / MsgType 供 App.SendMessage 使用；Sender 留空则由服务端按注册应用填充。
	Sender  string
	MsgType string
}

// applyDefaults 用 SDK 示例默认值补齐未设置的字段，让 rtx.Config{} 也能跑通示例。
// 正式部署请显式提供 AppGUID / AppName。
func (c Config) applyDefaults() Config {
	d := core.DefaultConfig()
	if c.Server != "" {
		d.Server = c.Server
	}
	if c.ServerPort != 0 {
		d.ServerPort = c.ServerPort
	}
	if c.AppGUID != "" {
		d.AppGUID = c.AppGUID
	}
	if c.AppName != "" {
		d.AppName = c.AppName
	}
	if c.AppPriority != 0 {
		d.AppPriority = c.AppPriority
	}
	if c.AppThread != 0 {
		d.AppThread = c.AppThread
	}
	if c.FilterAppName != "" {
		d.FilterAppName = c.FilterAppName
	}
	if c.FilterRequestType != "" {
		d.FilterRequestType = c.FilterRequestType
	}
	if c.FilterResponseType != "" {
		d.FilterResponseType = c.FilterResponseType
	}
	if c.FilterSender != "" {
		d.FilterSender = c.FilterSender
	}
	if c.FilterReceiver != "" {
		d.FilterReceiver = c.FilterReceiver
	}
	if c.FilterReceiverState != "" {
		d.FilterReceiverState = c.FilterReceiverState
	}
	if c.FilterKey != "" {
		d.FilterKey = c.FilterKey
	}
	if c.ReconnectBase > 0 {
		d.ReconnectBase = c.ReconnectBase
	}
	if c.ReconnectMax > 0 {
		d.ReconnectMax = c.ReconnectMax
	}
	if c.StatusEvery > 0 {
		d.StatusEvery = c.StatusEvery
	}
	if c.MaxStartCalls > 0 {
		d.MaxStartCalls = c.MaxStartCalls
	}
	if c.Logf != nil {
		d.Logf = c.Logf
	}
	c.Config = d
	return c
}

// DefaultConfig 返回带 SDK 示例默认值的顶层配置（仅用于跑通）。
func DefaultConfig() Config {
	return Config{Config: core.DefaultConfig()}
}

// NewClient 创建客户端（不建立 COM 连接）。
func NewClient(cfg Config) (*Client, error) {
	cfg = cfg.applyDefaults()
	s, err := core.NewSession(cfg.Config)
	if err != nil {
		return nil, err
	}
	return &Client{cfg: cfg, session: s, installDir: cfg.InstallDir}, nil
}

// Run 启动会话并阻塞主循环，直到 ctx 取消或 ErrRestartRequired。
// 必须在专用 goroutine 调用（内部 LockOSThread 并建立 STA）。
func (c *Client) Run(ctx context.Context) error {
	return c.session.Run(ctx)
}

// Close 通知会话退出；幂等。Run 会在退出时完成 COM 资源清理。
func (c *Client) Close() error {
	return c.session.Close()
}

// Session 暴露底座给高级用法（例如自定义对象订阅），调用方应通过 CallApp 访问 COM。
func (c *Client) Session() core.Session { return c.session }

// App 返回消息监控对象（单例缓存）。
func (c *Client) App() (app.App, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.appObj == nil {
		a, err := app.New(app.Options{
			Session: c.session,
			Sender:  c.cfg.Sender,
			MsgType: c.cfg.MsgType,
		})
		if err != nil {
			return nil, err
		}
		c.appObj = a
	}
	return c.appObj, nil
}

// Root 返回根对象包装（单例缓存）。
func (c *Client) Root() root.Root {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rootObj == nil {
		c.rootObj = root.New(c.session)
	}
	return c.rootObj
}

// InstallDir 返回 RTX Server 安装目录：优先使用配置值，否则探测注册表。
func (c *Client) InstallDir() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.installDir == "" {
		dir, err := install.Detect()
		if err != nil {
			return "", err
		}
		c.installDir = dir
	}
	return c.installDir, nil
}
