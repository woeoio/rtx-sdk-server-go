// Package state 包装 IRTXSAPIStateObj（状态对象）与 IRTXSAPIExStateManager（扩展状态管理）。
//
// SDK 定义见官方：StateObj（5 个方法）+ ExStateManager（6 个方法）。
// 已实现 StateObj 生命周期与 ExStateManager 五个方法；
// 用户状态查询在 root.QueryUserState，事件订阅尚未发现 IID/DISPID。
package state
