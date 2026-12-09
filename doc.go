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
// 典型用法（骨架，实现见后续阶段）
//
//	cli, err := rtx.NewClient(rtx.Config{ServerPort: 8006, AppName: "myapp"})
//	if err != nil { ... }
//	defer cli.Close()
//	app, err := cli.App()          // 消息监控对象
//	app.OnMessage(func(m model.Message) { ... })
//	app.Run(ctx)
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
// 当前状态：目录与 API 契约骨架，实现 TODO。详见 README.md 与 docs/。
package rtx
