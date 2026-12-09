//go:build windows

package core

import (
	"context"
	"time"

	ole "github.com/go-ole/go-ole"
	"github.com/woeoio/go-com/sink"
)

// Session 是一条到 RTX Server 的 COM 会话，绑定到一个专用 STA 线程。
//
// 生命周期铁律（来自 go-com 真机实测，改动前读 README 硬约束）：
//   - 所有 COM 对象在 Run 所在的 STA 线程创建，事件 IDispatch 参数只在该线程解析；
//   - 事件 handler 跑在非 STA goroutine，只投递 rawEvent，解析回 STA 主循环；
//   - StartApp 优先，仅 -12758 才 RegisterApp 一次；重连只 StartApp，绝不 UnRegisterApp；
//   - StartApp 每进程累计上限到点返回 ErrRestartRequired，由调用方退进程。
//
// 实现 TODO（后续阶段）：本接口的具体实现放在 core/session_windows.go，
// 内部持 *ole.IDispatch（根对象 / APIObj）、*sink.Conn、事件发现缓存、startCalls 计数。
type Session interface {
	// Run 在调用方 goroutine 上建立 STA 并阻塞主循环（消息泵 + 事件解析 + 重连），
	// 直到 ctx 取消或发生致命错误（ErrRestartRequired）。必须在专用 goroutine 调用。
	Run(ctx context.Context) error

	// Root 返回根对象 IRTXSAPIRootObj 的 IDispatch（引用计数由 Session 管理，调用方勿 Release）。
	Root() *ole.IDispatch

	// API 返回当前 IRTXSAPIObj 应用对象的 IDispatch。仅当以 App 模式运行时有效。
	API() *ole.IDispatch

	// Subscribe 在指定 IDispatch 上订阅连接点事件。
	// handler 在非 STA goroutine 执行；需在 STA 解析 IDispatch 的事件请用 RawEvents。
	Subscribe(disp *ole.IDispatch, eventIID string, handlers map[int32]sink.Handler) (*sink.Conn, error)

	// RawEvents 供事件 handler 转交 sink.Event；Session 在 STA 线程消费并解析。
	RawEvents() chan<- sink.Event

	// CallApp 在 STA 线程上执行 fn（fn 内可直接调用 COM，返回的参数在此线程解析）。
	// 这是"任意 goroutine 想同步调一次 SDK"的统一入口。
	CallApp(fn func(api *ole.IDispatch) error) error

	// Close 停止应用、断开 sink、释放 COM 对象。可重复调用。
	Close() error
}

// Config 是会话配置，字段与 IRTXSAPIObj 属性一一对应。
// 默认值见 DefaultConfig；正式项目应替换配置源并生成新的 AppGUID / AppName。
type Config struct {
	Server     string // RTX Server SDK 地址（默认 127.0.0.1）
	ServerPort int16  // 必须 int16（SDK 硬约束）

	AppGUID     string
	AppName     string // RTX Server 需认可，SDK 示例值 RTXSTestApp 可用
	AppPriority int32
	AppThread   int32 // StartApp 线程数，示例用 4

	FilterAppName       string
	FilterRequestType   string
	FilterResponseType  string
	FilterSender        string
	FilterReceiver      string
	FilterReceiverState string
	FilterKey           string

	ReconnectBase time.Duration // OnAppStop 后初始退避（建议 5s）
	ReconnectMax  time.Duration // 退避上限（建议 2min）
	StatusEvery   time.Duration // 状态日志间隔，0 不打

	// MaxStartCalls 本进程允许累计 StartApp 的最大次数（含首启与重连）。
	// SDK 每进程约 64 次封顶，默认 32 留余量；<=0 表示不检查（不推荐）。
	MaxStartCalls int
}

// DefaultConfig 返回带 SDK 示例默认值的配置（仅用于跑通）。
// TODO(实现期): 改为从 env / 配置文件读取；正式 AppGUID/AppName 由调用方覆盖。
func DefaultConfig() Config {
	return Config{
		Server:              "127.0.0.1",
		ServerPort:          8006,
		AppGUID:             "{9FEF6E5D-136C-4B2C-83A5-25B05FDBAC02}", // SDK 示例值，正式替换
		AppName:             "RTXSTestApp",
		AppPriority:         0,
		AppThread:           4,
		FilterAppName:       "All",
		FilterRequestType:   "Tencent.RTX.IM",
		FilterResponseType:  "none",
		FilterSender:        "anyone",
		FilterReceiver:      "anyone",
		FilterReceiverState: "anystate",
		ReconnectBase:       5 * time.Second,
		ReconnectMax:        2 * time.Minute,
		StatusEvery:         time.Minute,
		MaxStartCalls:       32,
	}
}

// Validate 检查必填项。
func (c Config) Validate() error {
	if c.Server == "" {
		return ConfigError("Server 不能为空")
	}
	if c.ServerPort <= 0 {
		return ConfigError("ServerPort 必须 > 0 且为 int16")
	}
	if c.AppGUID == "" {
		return ConfigError("AppGUID 不能为空")
	}
	if c.AppName == "" {
		return ConfigError("AppName 不能为空")
	}
	if c.ReconnectBase <= 0 {
		return ConfigError("ReconnectBase 必须 > 0")
	}
	return nil
}

// NewSession 创建会话（尚未启动 Run）。
// TODO(实现期): 返回 *session，内部初始化通道与计数，不碰 COM（COM 初始化在 Run 的 STA 线程）。
func NewSession(cfg Config) (Session, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	panic("core.NewSession: TODO — 实现期填充")
}
