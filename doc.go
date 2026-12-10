//go:build windows

// Package rtx 是腾讯通 RTX Server SDK 的 Go 语言完整包装，基于 github.com/woeoio/go-com。
//
// 目标：把官方 RTXServerApi / RTXSAPILib 两套 COM 接口封装成纯 Go API，
// 让任何 Go 项目 import 本库即可使用 RTX 服务端能力，无需再碰 COM / vtable / STA 细节。
//
// 设计原则
//
//  1. 全程 Go。SDK 接入底座只依赖 go-com（通用 COM 库），不引入 VB6 / twinBASIC / C# 运行时。
//  2. 分层。core 承担所有 COM 脏活（STA 线程、消息泵、IDispatch 参数线程亲和、引用计数、
//     注册生命周期），对象域包只暴露 Go 风格接口，model 是无 COM 依赖的纯数据。
//  3. 门面 + 对象域。根包提供 Client 作为总入口；root / app / filemon / org 等子包对应
//     SDK 的各 COM 对象，按需 import，避免一次性拉起全部能力。
//  4. 事件回调化。SDK 的连接点事件（OnRecvMessage / OnFileUploaded 等）统一转成 Go 回调，
//     在 STA 线程解析 IDispatch 参数后，再投递给业务 goroutine。
//  5. 文件获取双通道。filefetch（主力）：消息附件 FID → RTX 安装目录物理复制，无 COM、
//     不占独占对象；filemon（可选/回退）：官方 SDK DownloadFile。消费者按需选择，默认前者。
//
// 典型用法（完整可运行示例见 examples/message-monitor/main.go）
//
//	cli, err := rtx.NewClient(rtx.Config{ServerPort: 8006, AppName: "myapp"})
//	if err != nil { ... }
//	defer cli.Close()
//	monitor, err := cli.App()      // 消息监控对象
//	monitor.OnMessage(func(ctx context.Context, m *model.Message) { ... })
//	monitor.Run(ctx)               // 必须在专用 goroutine 调用（内部 LockOSThread + STA 泵）
//
// 注意 OnMessage 回调签名是 func(context.Context, *model.Message)，回调在独立
// goroutine 执行（不阻塞 STA 消息泵）；回调内如需取附件，用 filefetch.Fetch
// 同步复制，或交给 filequeue 编排异步任务。
//
// 消息去重（关键真机坑）：RTX 对超 25 人的群聊会把同一条消息拆成多批 OnRecvMessage，
// 各批 Key/正文相同、仅接收人不同。消费层必须用 m.DedupKey()（优先 im_message_id，
// Mode=4 时回退 Title）做幂等，并在命中重复批次时合并当批 m.Receivers——不要按 Key 去重，
// 也不要整条丢弃重复批次。详见 docs/04 §5.5。
//
// 硬约束（来自 go-com 真机实测与 RTX-SDK-注册与重连避坑.md，改动前务必阅读）
//
//   - 必须 GOARCH=386 编译：RTX Server SDK 是 32 位 COM 组件。
//   - ServerPort 必须 int16。
//   - 注册持久化：优先 StartApp，仅 -12758 才 RegisterApp 一次；重连只 StartApp，
//     绝不 UnRegisterApp。
//   - 事件 IDispatch 参数只能在创建它的 STA 线程解析，否则 0x8001010E；handler 只投递事件。
//   - StartApp 每进程累计约 64 次封顶，到限返回 core.ErrRestartRequired，由调用方退进程。
//   - 文件监控对象全系统独占，第二个会踢掉第一个；DownloadFile 要求程序与 RTX 同机。
//     故文件获取默认走 filefetch 物理复制，filemon 仅作回退。
//
// 当前状态：全部对象域已实现；Go 1.20 / 386+amd64 构建、vet、单测、race 均通过。
// RTX 真机端到端已验证：文本收发、老化零丢、OnAppStop/同 GUID 互踢后退避重连、
// 附件消息解析与物理落盘（详见 rtx-sdk-smoketest/README.md）。
// 尚未真机覆盖：正式 AppGUID/AppName、Win7 实机、FID↔FileKey 同一性。
// 版本约束：go 1.20（最后支持 Win7 SP1 的工具链），sqlite 锁定 v1.31.1。
// 详见 README.md 与 docs/。
package rtx
