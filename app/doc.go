// Package app 包装 IRTXSAPIObj（消息监控应用对象）与 IRTXSAPIMessage。
//
// 这是 RTX 消息监控的核心对象，也是 go-com 真机踩坑最集中的地方：
//   - 注册持久化：优先 StartApp，仅 -12758 才 RegisterApp 一次；
//   - 重连靠 OnAppStop 事件 + 指数退避，只 StartApp，绝不 UnRegisterApp；
//   - OnRecvMessage 参数是 IDispatch，只能在 STA 线程解析，handler 只投递；
//   - StartApp 每进程累计约 64 次封顶，到限返回 core.ErrRestartRequired。
//
// 这些机制由 core.Session 统一实现，本包只暴露"注册回调 + 运行"的 Go 风格接口。
package app
