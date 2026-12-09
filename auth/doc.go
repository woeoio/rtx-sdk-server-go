// Package auth 包装 IRTXSAPIUserAuthObj / UserAuthObj2（用户认证对象）。
//
// SDK 定义见官方：IRTXSAPIUserAuthObj（13 个方法）+ UserAuthObj2（2 个），
// 事件 _IRTXSAPIUserAuthObjEvents 尚未订阅（需真机发现 IID/DISPID）；
// 已实现官方清单中的属性读写与认证方法，其余方法经 Auth.Call 可达。
package auth
