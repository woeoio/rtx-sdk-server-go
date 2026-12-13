//go:build windows

package rtx

import (
	"context"
	"sync"
	"time"

	"github.com/woeoio/rtx-sdk-server-go/app"
	"github.com/woeoio/rtx-sdk-server-go/auth"
	"github.com/woeoio/rtx-sdk-server-go/core"
	"github.com/woeoio/rtx-sdk-server-go/data"
	"github.com/woeoio/rtx-sdk-server-go/filemon"
	"github.com/woeoio/rtx-sdk-server-go/install"
	"github.com/woeoio/rtx-sdk-server-go/org"
	"github.com/woeoio/rtx-sdk-server-go/right"
	"github.com/woeoio/rtx-sdk-server-go/root"
	"github.com/woeoio/rtx-sdk-server-go/sms"
	"github.com/woeoio/rtx-sdk-server-go/state"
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
	smsObj     sms.Sms
	authObj    auth.Auth
	stateObj   state.State
	orgObj     org.Org
	rightObj   right.Right
	dataObj    data.Data
	collObj    data.Collection
	monObj     filemon.Monitor
	installDir string
}

// Config 是顶层配置，内嵌 core.Config 并预留库级扩展项。
type Config struct {
	core.Config

	// InstallDir RTX 服务端安装目录，**可选**：
	// 显式指定优先；留空则由 install.Detect() 读注册表；都没有则探测返回
	// install.ErrInstallDirNotFound——文件获取场景应据此拒绝启动，不静默回退默认路径。
	// 用于"从物理目录复制附件"路径；不影响消息监控主链路。
	InstallDir string

	// Sender / MsgType 供 App.SendMessage 使用；Sender 留空则由服务端按注册应用填充。
	Sender  string
	MsgType string

	// FileMonitorIP / FileMonitorPort 文件监控对象（OnFileUploaded 事件）的连接地址。
	// 与 Session（AppServer 8006）独立：事件由 8003 文件服务端口投递。
	// FileMonitorIP 留空时继承 Server（会话服务器地址）；FileMonitorPort 留空时默认 8003。
	// 远程服务器场景必须两者都显式配置，否则监控对象会连回 127.0.0.1。
	FileMonitorIP   string
	FileMonitorPort int

	// 完整消息事件（App.OnMessageOnce，见 aggregate 包）的聚合参数，可选：
	// AggregateQuietPeriod 静默窗口默认 200ms；FlushOnNewKey 默认 false；MaxReceivers 默认不限。
	AggregateQuietPeriod   time.Duration
	AggregateFlushOnNewKey bool
	AggregateMaxReceivers  int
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
	// 文件监控对象未显式指定 IP 时跟随会话服务器地址（远程 RTX 服务器场景）。
	if c.FileMonitorIP == "" {
		c.FileMonitorIP = d.Server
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
			Session:                c.session,
			Sender:                 c.cfg.Sender,
			MsgType:                c.cfg.MsgType,
			Logf:                   c.cfg.Logf, // 解析异常必须可见，否则 OnRecvMessage 解析失败会静默吞消息
			AggregateQuietPeriod:   c.cfg.AggregateQuietPeriod,
			AggregateFlushOnNewKey: c.cfg.AggregateFlushOnNewKey,
			AggregateMaxReceivers:  c.cfg.AggregateMaxReceivers,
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

// 以下对象域入口会在 STA 线程创建对应 COM 对象，因此请在 Run 已启动后调用。
// 每个对象按类型缓存，重复调用返回同一实例。

func (c *Client) Sms() (sms.Sms, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.smsObj == nil {
		v, err := sms.New(c.session)
		if err != nil {
			return nil, err
		}
		c.smsObj = v
	}
	return c.smsObj, nil
}

func (c *Client) Auth() (auth.Auth, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.authObj == nil {
		v, err := auth.New(c.session)
		if err != nil {
			return nil, err
		}
		c.authObj = v
	}
	return c.authObj, nil
}

func (c *Client) State() (state.State, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stateObj == nil {
		v, err := state.New(c.session)
		if err != nil {
			return nil, err
		}
		c.stateObj = v
	}
	return c.stateObj, nil
}

func (c *Client) Org() (org.Org, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.orgObj == nil {
		v, err := org.New(c.session)
		if err != nil {
			return nil, err
		}
		c.orgObj = v
	}
	return c.orgObj, nil
}

func (c *Client) Right() (right.Right, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rightObj == nil {
		v, err := right.New(c.session)
		if err != nil {
			return nil, err
		}
		c.rightObj = v
	}
	return c.rightObj, nil
}

func (c *Client) Data() (data.Data, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dataObj == nil {
		v, err := data.New(c.session)
		if err != nil {
			return nil, err
		}
		c.dataObj = v
	}
	return c.dataObj, nil
}

func (c *Client) Collection() (data.Collection, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.collObj == nil {
		v, err := data.NewCollection(c.session)
		if err != nil {
			return nil, err
		}
		c.collObj = v
	}
	return c.collObj, nil
}

// FileMonitor 返回官方文件监控对象（可选/回退通道）；主力文件获取请用 filefetch。
func (c *Client) FileMonitor() (filemon.Monitor, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.monObj == nil {
		// 文件监控对象走独立的 8003 文件服务端口（默认），地址可用 FileMonitorIP/Port 覆盖；
		// FileMonitorIP 未设置时已在 applyDefaults 中跟随会话 Server，远程 RTX 才不会连回本机。
		v, err := filemon.New(c.session, filemon.Config{
			ServerIP:   c.cfg.FileMonitorIP,
			ServerPort: c.cfg.FileMonitorPort,
		})
		if err != nil {
			return nil, err
		}
		c.monObj = v
	}
	return c.monObj, nil
}
