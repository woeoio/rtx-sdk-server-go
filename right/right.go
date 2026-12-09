//go:build windows

package right

import (
	ole "github.com/go-ole/go-ole"

	"github.com/woeoio/rtx-sdk-server-go/core"
)

// Right 是 IRTXSAPIRightManager 的 Go 包装。返回 XML 字串的方法保留原文，
// 由上层用 xml 包按需解析（不同 RTX 版本字段可能扩展）。
type Right interface {
	Session() core.Session

	GetRightInfo(right string) (string, error)
	GetRoleInfo(role string) (string, error)
	GetRoleList() (string, error)
	GetRoleRightList(role string) (string, error)
	GetRoleUserList(role string) (string, error)
	GetUserRoleList(user string) (string, error)
	CheckUserRight(user, right string) (bool, error)

	AddRole(name, desc string) error
	DeleteRole(name string) error
	AddRightToRole(role, right string) error
	DeleteRightFromRole(role, right string) error
	AddUserToRole(user, role string) error
	DeleteUserFromRole(user, role string) error
	SetRoleRightValue(role, right string, deny, allow bool) error

	Call(name string, args ...interface{}) (string, error)
	Close() error
}

type rightObj struct {
	s    core.Session
	disp *ole.IDispatch
}

func New(s core.Session) (Right, error) {
	if s == nil {
		return nil, core.ConfigError("right.New: Session 不能为空")
	}
	d, err := core.CreateFromRoot(s, "get_RightManager")
	if err != nil {
		return nil, err
	}
	return &rightObj{s: s, disp: d}, nil
}

func (o *rightObj) Session() core.Session { return o.s }
func (o *rightObj) GetRightInfo(right string) (string, error) {
	return core.CallText(o.s, o.disp, "GetRightInfo", right)
}
func (o *rightObj) GetRoleInfo(role string) (string, error) {
	return core.CallText(o.s, o.disp, "GetRoleInfo", role)
}
func (o *rightObj) GetRoleList() (string, error) {
	return core.CallText(o.s, o.disp, "GetRoleList")
}
func (o *rightObj) GetRoleRightList(role string) (string, error) {
	return core.CallText(o.s, o.disp, "GetRoleRightList", role)
}
func (o *rightObj) GetRoleUserList(role string) (string, error) {
	return core.CallText(o.s, o.disp, "GetRoleUserList", role)
}
func (o *rightObj) GetUserRoleList(user string) (string, error) {
	return core.CallText(o.s, o.disp, "GetUserRoleList", user)
}
func (o *rightObj) CheckUserRight(user, right string) (bool, error) {
	return core.CallBool(o.s, o.disp, "CheckUserRight", user, right)
}
func (o *rightObj) AddRole(name, desc string) error {
	return core.Invoke(o.s, o.disp, "AddRole", name, desc)
}
func (o *rightObj) DeleteRole(name string) error {
	return core.Invoke(o.s, o.disp, "DeleteRole", name)
}
func (o *rightObj) AddRightToRole(role, right string) error {
	return core.Invoke(o.s, o.disp, "AddRightToRole", role, right)
}
func (o *rightObj) DeleteRightFromRole(role, right string) error {
	return core.Invoke(o.s, o.disp, "DeleteRightFromRole", role, right)
}
func (o *rightObj) AddUserToRole(user, role string) error {
	return core.Invoke(o.s, o.disp, "AddUserToRole", user, role)
}
func (o *rightObj) DeleteUserFromRole(user, role string) error {
	return core.Invoke(o.s, o.disp, "DeleteUserFromRole", user, role)
}
func (o *rightObj) SetRoleRightValue(role, right string, deny, allow bool) error {
	return core.Invoke(o.s, o.disp, "SetRoleRightValue", role, right, boolVariant(deny), boolVariant(allow))
}
func (o *rightObj) Call(name string, args ...interface{}) (string, error) {
	return core.CallText(o.s, o.disp, name, args...)
}
func (o *rightObj) Close() error {
	if o.disp == nil {
		return nil
	}
	err := core.ReleaseDispatch(o.s, o.disp)
	o.disp = nil
	return err
}

func boolVariant(v bool) int16 {
	if v {
		return -1
	}
	return 0
}
