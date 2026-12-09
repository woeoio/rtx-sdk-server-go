// Package xml 解析 RTX Server SDK 返回的各种 XML 字串，产出 model 包的值对象。
//
// 覆盖范围（官方"XML 字串说明"章节）：
//   - RTXCData：IM 消息 Content，含 Key / Title / Mode / 正文 / <File>/<Img> 附件；
//   - UploadFileInfo：文件监控事件参数；
//   - UserList / DeptList / OrgManager / RightInfo / RightList / RoleInfo /
//     RoleList / SmsResult / UserRightList / EnterpriseInfo：组织与权限域。
//
// 本包无 COM 依赖，输入是字符串，输出是 model 类型，便于单测。
package xml
