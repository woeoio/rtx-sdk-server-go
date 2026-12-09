//go:build windows

package org

import (
	"strconv"
	"strings"

	ole "github.com/go-ole/go-ole"

	"github.com/woeoio/rtx-sdk-server-go/core"
	"github.com/woeoio/rtx-sdk-server-go/model"
	"github.com/woeoio/rtx-sdk-server-go/xml"
)

// Org 聚合组织域四个管理器：DeptManager / UserManager / OrgManager / DisGroupManager。
// 方法名与官方 SDK 对齐；返回 XML 字串的方法在 xml 包解析为 model 值对象。
type Org interface {
	Session() core.Session

	// DeptManager
	GetDeptList() ([]model.Dept, error)
	GetChildDepts(name string) ([]model.Dept, error)
	GetDeptUsers(name string) ([]model.User, error)
	GetUserDepts(user string) ([]model.Dept, error)
	IsDeptExist(name string) (bool, error)
	AddDept(name, parent string) error
	DelDept(name string, complete bool) error
	SetDeptName(oldName, newName string) error
	SetParentDept(name, parent string) error

	// UserManager
	GetUserList(deptID int64) ([]model.User, error)
	IsUserExist(user string) (bool, error)
	AddUser(user string, authType int32) error
	DeleteUser(user string) error
	SetUserPwd(user, password string) error
	UinToUserName(uin int64) (string, error)
	UserNameToUin(user string) (int64, error)

	// OrgManager (RootObj2)
	EnumAllOrgInfo() (string, error)
	SetOrgUser(user, org string) error

	// DisGroupManager
	GetDisGroups() ([]model.DisGroup, error)
	GetAllDisGroupIds() ([]int64, error)
	GetDisGroupUsers(id int64) ([]string, error)
	GetDisGroupNameByID(id int64) (string, error)
	AddDisGroup(name string) (int64, error)
	DelDisGroup(id int64) error
	AddUserToDisGroup(id int64, user string) error
	DelUserFromDisGroup(id int64, user string) error
	IsDisGroupExist(id int64) (bool, error)

	// Call 是未封装方法的逃生口。which 取 "dept" / "user" / "org" / "group"。
	Call(which, name string, args ...interface{}) (string, error)
	Close() error
}

type managers struct {
	s     core.Session
	dept  *ole.IDispatch
	user  *ole.IDispatch
	org   *ole.IDispatch
	group *ole.IDispatch
}

func New(s core.Session) (Org, error) {
	if s == nil {
		return nil, core.ConfigError("org.New: Session 不能为空")
	}
	m := &managers{s: s}
	var err error
	// 四个管理器可能分属 RootObj / RootObj2；逐个尽力创建，失败的方法会在调用时报错。
	if m.dept, err = core.CreateFromRoot(s, "get_DeptManager"); err != nil {
		return nil, err
	}
	if m.user, err = core.CreateFromRoot(s, "get_UserManager"); err != nil {
		_ = core.ReleaseDispatch(s, m.dept)
		return nil, err
	}
	m.org, _ = core.CreateFromRoot(s, "get_OrgManager")
	m.group, _ = core.CreateFromRootEither(s, "get_DisGroupManager", "DisGroupManager")
	return m, nil
}

func (m *managers) Session() core.Session { return m.s }

func (m *managers) pick(which string) (*ole.IDispatch, error) {
	switch strings.ToLower(which) {
	case "dept":
		return m.dept, nil
	case "user":
		return m.user, nil
	case "org":
		return m.org, nil
	case "group", "disgroup":
		return m.group, nil
	default:
		return nil, core.ConfigError("org.Call: which 必须是 dept/user/org/group")
	}
}

func (m *managers) Call(which, name string, args ...interface{}) (string, error) {
	d, err := m.pick(which)
	if err != nil {
		return "", err
	}
	return core.CallText(m.s, d, name, args...)
}

func (m *managers) GetDeptList() ([]model.Dept, error) {
	// 官方没有 GetDeptList 方法，用根部门名 "" 取全部子部门；上层可按实现替换。
	raw, err := core.CallText(m.s, m.dept, "GetChildDepts", "")
	if err != nil {
		return nil, err
	}
	return xml.ParseDeptList(raw)
}

func (m *managers) GetChildDepts(name string) ([]model.Dept, error) {
	raw, err := core.CallText(m.s, m.dept, "GetChildDepts", name)
	if err != nil {
		return nil, err
	}
	return xml.ParseDeptList(raw)
}

func (m *managers) GetDeptUsers(name string) ([]model.User, error) {
	raw, err := core.CallText(m.s, m.dept, "GetDeptUsers", name)
	if err != nil {
		return nil, err
	}
	return xml.ParseUserList(raw)
}

func (m *managers) GetUserDepts(user string) ([]model.Dept, error) {
	raw, err := core.CallText(m.s, m.dept, "GetUserDepts", user)
	if err != nil {
		return nil, err
	}
	return xml.ParseDeptList(raw)
}

func (m *managers) IsDeptExist(name string) (bool, error) {
	return core.CallBool(m.s, m.dept, "IsDeptExist", name)
}

func (m *managers) AddDept(name, parent string) error {
	return core.Invoke(m.s, m.dept, "AddDept", name, parent)
}

func (m *managers) DelDept(name string, complete bool) error {
	return core.Invoke(m.s, m.dept, "DelDept", name, boolToVariant(complete))
}

func (m *managers) SetDeptName(oldName, newName string) error {
	return core.Invoke(m.s, m.dept, "SetDeptName", oldName, newName)
}

func (m *managers) SetParentDept(name, parent string) error {
	return core.Invoke(m.s, m.dept, "SetParentDept", name, parent)
}

func (m *managers) GetUserList(deptID int64) ([]model.User, error) {
	// 用户列表在 DeptManager 下按部门取；deptID <= 0 时用空名表示全部。
	name := ""
	if deptID > 0 {
		name = intToString(deptID)
	}
	raw, err := core.CallText(m.s, m.dept, "GetDeptUsers", name)
	if err != nil {
		return nil, err
	}
	return xml.ParseUserList(raw)
}

func (m *managers) IsUserExist(user string) (bool, error) {
	return core.CallBool(m.s, m.user, "IsUserExist", user)
}

func (m *managers) AddUser(user string, authType int32) error {
	return core.Invoke(m.s, m.user, "AddUser", user, authType)
}

func (m *managers) DeleteUser(user string) error {
	return core.Invoke(m.s, m.user, "DeleteUser", user)
}

func (m *managers) SetUserPwd(user, password string) error {
	return core.Invoke(m.s, m.user, "SetUserPwd", user, password)
}

func (m *managers) UinToUserName(uin int64) (string, error) {
	return core.CallText(m.s, m.user, "UinToUserName", int32(uin))
}

func (m *managers) UserNameToUin(user string) (int64, error) {
	return core.CallInt64(m.s, m.user, "UserNameToUin", user)
}

func (m *managers) EnumAllOrgInfo() (string, error) {
	return core.CallText(m.s, m.org, "EnumAllOrgInfo")
}

func (m *managers) SetOrgUser(user, org string) error {
	return core.Invoke(m.s, m.org, "SetOrgUser", user, org)
}

func (m *managers) GetDisGroups() ([]model.DisGroup, error) {
	ids, err := m.GetAllDisGroupIds()
	if err != nil {
		return nil, err
	}
	out := make([]model.DisGroup, 0, len(ids))
	for _, id := range ids {
		name, err := m.GetDisGroupNameByID(id)
		if err != nil {
			continue
		}
		out = append(out, model.DisGroup{ID: intToString(id), Name: name})
	}
	return out, nil
}

func (m *managers) GetAllDisGroupIds() ([]int64, error) {
	raw, err := core.CallText(m.s, m.group, "GetAllDisGroupIds")
	if err != nil {
		return nil, err
	}
	return xml.ParseIDList(raw)
}

func (m *managers) GetDisGroupUsers(id int64) ([]string, error) {
	raw, err := core.CallText(m.s, m.group, "GetDisGroupUsers", int32(id))
	if err != nil {
		return nil, err
	}
	users, err := xml.ParseUserList(raw)
	if err == nil && len(users) > 0 {
		out := make([]string, 0, len(users))
		for _, u := range users {
			out = append(out, u.Name)
		}
		return out, nil
	}
	return strings.Split(strings.Trim(raw, ";"), ";"), nil
}

func (m *managers) GetDisGroupNameByID(id int64) (string, error) {
	return core.CallText(m.s, m.group, "GetDisGroupNameById", int32(id))
}

func (m *managers) AddDisGroup(name string) (int64, error) {
	return core.CallInt64(m.s, m.group, "AddDisGroup", name)
}

func (m *managers) DelDisGroup(id int64) error {
	return core.Invoke(m.s, m.group, "DelDisGroup", int32(id))
}

func (m *managers) AddUserToDisGroup(id int64, user string) error {
	return core.Invoke(m.s, m.group, "AddUserToDisGroup", int32(id), user)
}

func (m *managers) DelUserFromDisGroup(id int64, user string) error {
	return core.Invoke(m.s, m.group, "DelUserFromDisGroup", int32(id), user)
}

func (m *managers) IsDisGroupExist(id int64) (bool, error) {
	return core.CallBool(m.s, m.group, "IsDisGroupExist", int32(id))
}

func (m *managers) Close() error {
	for _, d := range []*ole.IDispatch{m.dept, m.user, m.org, m.group} {
		if d != nil {
			_ = core.ReleaseDispatch(m.s, d)
		}
	}
	return nil
}

func boolToVariant(v bool) int16 {
	if v {
		return -1
	}
	return 0
}

func intToString(v int64) string {
	if v == 0 {
		return ""
	}
	return strconv.FormatInt(v, 10)
}
