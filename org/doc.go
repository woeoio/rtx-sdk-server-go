// Package org 包装组织域的四个管理器对象：
//
//   - IRTXSAPIDeptManager（17 方法）—— 部门
//   - IRTXSAPIUserManager（15 方法）—— 用户
//   - IRTXSAPIOrgManager（3 方法）—— 组织架构
//   - IRTXSAPIDisGroupManager（13 方法）—— 讨论组
//
// 这些对象由根对象的 get_DeptManager / get_UserManager / get_OrgManager /
// CreateAPIFileMonitorObj... 等工厂方法返回。返回的组织 XML 字串（UserList /
// DeptList / OrgManager）由 xml 包解析成 model 值对象。
// TODO(实现期): 对照官方方法清单补齐四个接口。
package org
