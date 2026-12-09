//go:build windows

package auth

import (
	"errors"

	ole "github.com/go-ole/go-ole"
	oleutil "github.com/go-ole/go-ole/oleutil"

	"github.com/woeoio/rtx-sdk-server-go/core"
)

// Auth 是 IRTXSAPIUserAuthObj / UserAuthObj2 的 Go 包装。
type Auth interface {
	Session() core.Session

	// 应用生命周期
	StartApp(password string, threads int32) error
	StopApp() error
	RegisterApp() error
	// UnregisterApp 仅供下线清理；重连路径绝不调用。
	UnregisterApp() error

	// 属性（AppGUID / AppName）
	AppGUID() (string, error)
	SetAppGUID(v string) error
	AppName() (string, error)
	SetAppName(v string) error

	// 认证
	GetSessionKey(user string) (string, error)
	QueryUserAuthType(user string) (bool, error)
	SetUserAuthType(user string, authorized bool) error
	SignatureAuth(user, sign string) (bool, error)

	Call(name string, args ...interface{}) (string, error)
	Close() error
}

type authObj struct {
	s    core.Session
	disp *ole.IDispatch
}

func New(s core.Session) (Auth, error) {
	if s == nil {
		return nil, core.ConfigError("auth.New: Session 不能为空")
	}
	d, err := core.CreateFromRootEither(s, "get_UserAuthObj", "UserAuthObj")
	if err != nil {
		return nil, err
	}
	return &authObj{s: s, disp: d}, nil
}

func (o *authObj) Session() core.Session { return o.s }

func (o *authObj) StartApp(password string, threads int32) error {
	return core.Invoke(o.s, o.disp, "StartApp", password, threads)
}
func (o *authObj) StopApp() error       { return core.Invoke(o.s, o.disp, "StopApp") }
func (o *authObj) RegisterApp() error   { return core.Invoke(o.s, o.disp, "RegisterApp") }
func (o *authObj) UnregisterApp() error { return core.Invoke(o.s, o.disp, "UnRegisterApp") }

func (o *authObj) getPropText(name string) (string, error) {
	var out string
	err := o.s.CallApp(func(_ *ole.IDispatch) error {
		v, err := oleutil.GetProperty(o.disp, name)
		if err != nil {
			return core.DescribeErr("GetProperty("+name+")", err)
		}
		defer v.Clear()
		out = core.VariantText(v.Value())
		return nil
	})
	return out, err
}

func (o *authObj) AppGUID() (string, error)  { return o.getPropText("AppGUID") }
func (o *authObj) AppName() (string, error)  { return o.getPropText("AppName") }
func (o *authObj) SetAppGUID(v string) error { return core.PutText(o.s, o.disp, "AppGUID", v) }
func (o *authObj) SetAppName(v string) error { return core.PutText(o.s, o.disp, "AppName", v) }

func (o *authObj) GetSessionKey(user string) (string, error) {
	return core.CallText(o.s, o.disp, "GetSessionKey", user)
}
func (o *authObj) QueryUserAuthType(user string) (bool, error) {
	return core.CallBool(o.s, o.disp, "QueryUserAuthType", user)
}
func (o *authObj) SetUserAuthType(user string, authorized bool) error {
	v := int16(0)
	if authorized {
		v = -1 // VARIANT_BOOL true
	}
	return core.Invoke(o.s, o.disp, "SetUserAuthType", user, v)
}
func (o *authObj) SignatureAuth(user, sign string) (bool, error) {
	return core.CallBool(o.s, o.disp, "SignatureAuth", user, sign)
}
func (o *authObj) Call(name string, args ...interface{}) (string, error) {
	return core.CallText(o.s, o.disp, name, args...)
}
func (o *authObj) Close() error {
	if o.disp == nil {
		return nil
	}
	err := core.ReleaseDispatch(o.s, o.disp)
	o.disp = nil
	if err != nil && !errors.Is(err, core.ErrRestartRequired) {
		return err
	}
	return nil
}
