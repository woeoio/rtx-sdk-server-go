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
//  6. 构造与解析对称。immsg（纯 Go）构造 RTXMsg/RTXCData 报文与回执，xml 解析收到的报文；
//     消息类型常量见 model.MsgType*。移植自 VB6 参考实现，映射见 docs/07。
//
// 典型用法（完整可运行示例见 examples/message-monitor/main.go）
//
//	cli, err := rtx.NewClient(rtx.Config{ServerPort: 8006, AppName: "myapp"})
//	if err != nil { ... }
//	defer cli.Close()
//	monitor, err := cli.App()      // 消息监控对象
//	monitor.OnMessageOnce(func(ctx context.Context, m *model.Message) { ... }) // 事件2：完整消息（标准档推荐）
//	monitor.OnMessage(func(ctx context.Context, m *model.Message) { ... })     // 事件1：原始每批（零丢失档用）
//	monitor.Run(ctx)               // 必须在专用 goroutine 调用（内部 LockOSThread + STA 泵）
//
// 两个消息事件（回调签名均为 func(context.Context, *model.Message)，在独立 goroutine
// 执行，不阻塞 STA 泵）：
//   - OnMessageOnce（事件 2，标准档推荐）：SDK 内置 aggregate 按消息 ID 合并所有批次后，
//     一条消息只回调一次，m.Receivers 是全量去重接收人。消息监控/入库直接用它，
//     一次入库、无需自己判重。但聚合缓冲在进程内存，硬崩溃会丢窗口内未回调消息。
//   - OnMessage（事件 1）：每批 OnRecvMessage 一次，m.Receivers 只是当批约 25 人；
//     需要逐批处理、或要求"崩溃零丢失"时用（回调内立即落持久化收件箱，再复用 aggregate
//     合批落库）。回调内如需取附件，用 filefetch.Fetch 或 filequeue 编排。
//
// 消息去重（关键真机坑）：RTX 对超 25 人的群聊把同一条消息拆成多批（480 人拆 18 批），
// 各批 Key/正文相同、仅接收人不同。事件 2 已在库内完成合并；若用事件 1 自行处理，
// 必须按 m.DedupKey()（优先 im_message_id，Mode=4 回退 Title）幂等入库并合并每批
// m.Receivers——不要按 Key 去重，也不要整条丢弃重复批次。详见 docs/04 §5.5 / §5.6。
//
// 事件选择速查（供 AI / 新消费者直接判断）——先定可靠性档位：
//   - 标准档（默认，推荐）：入库、消息监控、全文索引、附件落盘、SSE 广播 → 用 OnMessageOnce：
//     一次回调就是一条完整消息，m.Receivers 已是全量，无需自己按 DedupKey() 判重。
//     代价：聚合缓冲是进程内存态，硬崩溃最多丢 ~200ms 静默窗口内尚未回调的消息。
//   - 零丢失档（要求"进程崩溃也不丢一条"）→ 用 OnMessage 接原始批：回调内立即落本地
//     持久化收件箱（WAL + synchronous=FULL）再返回；消费侧复用 aggregate.New/Aggregator
//     的 Add/OnComplete/Close 合批落库，成功后删收件箱行。范例：rtx-msg-monitor 的 inbox.db
//     （DESIGN.md §5.0 / §6.6）。注意：不能指望 OnMessageOnce 满足零丢失——聚合在内存里。
//   - 逐批回执 / 按批 ACK / 不等静默窗口的极致实时 → 用 OnMessage：必须自己按 DedupKey() 幂等，
//     并合并每批 m.Receivers，命中重复批次时不要整条丢弃。
//   - 拿不准且无零丢失要求就选 OnMessageOnce，它不会漏接收人。完整决策表见 docs/03「事件选择决策表」。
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
// 纯文件上传亦已实证（2026-12-10 13:58）：客户端只传文件、不加文字，仍产生带 <File> 的 attach=1
// 消息，filefetch 自动落盘；故 filemon 不是附件获取的必要通道。
// 尚未真机覆盖：正式 AppGUID/AppName、Win7 实机、UNC 共享、FID↔FileKey 同一性。
// 版本约束：go 1.20（最后支持 Win7 SP1 的工具链），sqlite 锁定 v1.31.1。
// 详见 README.md 与 docs/。
package rtx
