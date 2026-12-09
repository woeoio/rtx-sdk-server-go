//go:build windows

package state

import (
	"errors"

	ole "github.com/go-ole/go-ole"

	"github.com/woeoio/rtx-sdk-server-go/core"
)

// State 聚合 IRTXSAPIStateObj 与 IRTXSAPIExStateManager。
// StateObj 本身只有应用生命周期方法；用户状态查询走 root.QueryUserState，
// 扩展状态（ExState）走本对象。
type State interface {
	Session() core.Session

	StartApp(password string, threads int32) error
	StopApp() error
	RegisterApp() error
	// UnregisterApp 仅供下线清理；重连路径绝不调用。
	UnregisterApp() error

	// 扩展状态
	RegisterExState(name string) error
	UnregisterExState(name string) error
	GetExStateList() (string, error)
	GetUserExState(name, user string) (int64, error)
	SetUserExState(name, users, states string) error

	Call(name string, args ...interface{}) (string, error)
	Close() error
}

type stateObj struct {
	s    core.Session
	disp *ole.IDispatch
	ext  *ole.IDispatch
}

func New(s core.Session) (State, error) {
	if s == nil {
		return nil, core.ConfigError("state.New: Session 不能为空")
	}
	d, err := core.CreateFromRoot(s, "CreateAPIStateObj")
	if err != nil {
		return nil, err
	}
	ext, err := core.CreateFromRoot(s, "get_ExStateManager")
	if err != nil {
		_ = core.ReleaseDispatch(s, d)
		return nil, err
	}
	return &stateObj{s: s, disp: d, ext: ext}, nil
}

func (o *stateObj) Session() core.Session { return o.s }

func (o *stateObj) StartApp(password string, threads int32) error {
	return core.Invoke(o.s, o.disp, "StartApp", password, threads)
}
func (o *stateObj) StopApp() error       { return core.Invoke(o.s, o.disp, "StopApp") }
func (o *stateObj) RegisterApp() error   { return core.Invoke(o.s, o.disp, "RegisterApp") }
func (o *stateObj) UnregisterApp() error { return core.Invoke(o.s, o.disp, "UnRegisterApp") }

func (o *stateObj) RegisterExState(name string) error {
	return core.Invoke(o.s, o.ext, "RegisterExState", name)
}
func (o *stateObj) UnregisterExState(name string) error {
	return core.Invoke(o.s, o.ext, "UnRegisterExState", name)
}
func (o *stateObj) GetExStateList() (string, error) {
	return core.CallText(o.s, o.ext, "GetExStateList")
}
func (o *stateObj) GetUserExState(name, user string) (int64, error) {
	return core.CallInt64(o.s, o.ext, "GetUserExState", name, user)
}
func (o *stateObj) SetUserExState(name, users, states string) error {
	return core.Invoke(o.s, o.ext, "SetUserExState", name, users, states)
}
func (o *stateObj) Call(name string, args ...interface{}) (string, error) {
	return core.CallText(o.s, o.ext, name, args...)
}
func (o *stateObj) Close() error {
	var first error
	if o.ext != nil {
		first = core.ReleaseDispatch(o.s, o.ext)
		o.ext = nil
	}
	if o.disp != nil {
		if err := core.ReleaseDispatch(o.s, o.disp); err != nil && first == nil {
			first = err
		}
		o.disp = nil
	}
	if errors.Is(first, core.ErrRestartRequired) {
		return nil
	}
	return first
}
