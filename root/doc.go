// Package root 包装 IRTXSAPIRootObj / IRTXSAPIRootObj2：SDK 的根对象与对象工厂。
//
// 根对象是所有 SDK 能力的入口：
//   - 工厂：CreateAPIObj / CreateAPIFileMonitorObj / CreateAPISmsObj / CreateAPIStateObj /
//     CreateRTXSData / CreateRTXSDataCollection，以及 get_DeptManager / get_UserManager /
//     get_OrgManager / get_RightManager / get_UserAuthObj / get_ExStateManager / get_DisGroupManager；
//   - 全局方法：Login / SendIM / QueryUserState / QueryUsersByState / KickOutUser /
//     GetVersion / GetEnterpriseInfo / GetRightInfo / GetUserRightList / SendNotify。
//
// 对象通过 core.Session 创建，本包只定义 Go 接口与调用签名，不碰 COM。
package root
