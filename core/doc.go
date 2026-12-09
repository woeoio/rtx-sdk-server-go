//go:build windows

// Package core 是 rtx-sdk-server-go 的 COM 底座，封装 go-com 与 go-ole 的全部底层细节。
//
// 上层对象域包（root / app / filemon ...）只依赖本包暴露的 Go 接口，不直接碰：
//   - CoInitializeEx / STA 线程绑定 / 消息泵；
//   - IDispatch 的创建、AddRef/Release、属性读写、方法调用；
//   - sink 订阅、事件 IID/DISPID 发现、参数 VARIANT 逆序转换；
//   - SDK 错误码解析与重连配额。
//
// 本包不含任何业务概念（无 RTX 消息/文件/组织的领域语义），只提供通用机制。
// 所有在真机踩过的坑（见 README 硬约束）都应在本层一次性解决，上层不得重踩。
package core
