package model

// 组织域数据模型，对应 SDK 的 DeptManager / UserManager / OrgManager / DisGroupManager
// 各方法返回的 XML 字串（见官方 XML 字串说明：UserList / DeptList / OrgManager 等）。
// 本文件只放解析后的值对象，XML 解析在 xml 包。

// User 是一个 RTX 用户。
type User struct {
	Name     string // 用户名（账号）
	RealName string // 姓名
	DeptID   int64  // 所属部门 ID
	Position string // 职位
	Email    string
	Mobile   string
	State    string // online / away / offline
}

// Dept 是一个部门。
type Dept struct {
	ID       int64
	Name     string
	ParentID int64
	Path     string // 部门层级路径
	Order    int
}

// DisGroup 是一个讨论组（群）。
type DisGroup struct {
	ID      string
	Name    string
	Creator string
	Members []string
}
