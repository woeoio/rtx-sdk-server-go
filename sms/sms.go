//go:build windows

package sms

import (
	"errors"

	ole "github.com/go-ole/go-ole"

	"github.com/woeoio/rtx-sdk-server-go/core"
)

// Sms 是 IRTXSAPISmsObj 的 Go 包装。
// 方法在 core.Session 的 STA 线程执行；所有 SDK 方法均可经 Call 扩展调用。
type Sms interface {
	Session() core.Session

	// 应用生命周期（遵守注册持久化约定：优先 StartApp，只有应用不存在才 RegisterApp）
	StartApp(password string, threads int32) error
	StopApp() error
	RegisterApp() error
	// UnregisterApp 仅供服务端下线清理使用；重连路径绝不调用。
	UnregisterApp() error

	// 短信
	SendMoSms(mobile, receiver, msg, recvID string) error
	ResendSms(sender, cookie, xmlResult string) error

	// Call 是未封装方法的逃生口（返回值转字符串）。
	Call(name string, args ...interface{}) (string, error)
	Close() error
}

type smsObj struct {
	s    core.Session
	disp *ole.IDispatch
}

func New(s core.Session) (Sms, error) {
	if s == nil {
		return nil, core.ConfigError("sms.New: Session 不能为空")
	}
	d, err := core.CreateFromRoot(s, "CreateAPISmsObj")
	if err != nil {
		return nil, err
	}
	return &smsObj{s: s, disp: d}, nil
}

func (o *smsObj) Session() core.Session { return o.s }

func (o *smsObj) StartApp(password string, threads int32) error {
	return core.Invoke(o.s, o.disp, "StartApp", password, threads)
}

func (o *smsObj) StopApp() error       { return core.Invoke(o.s, o.disp, "StopApp") }
func (o *smsObj) RegisterApp() error   { return core.Invoke(o.s, o.disp, "RegisterApp") }
func (o *smsObj) UnregisterApp() error { return core.Invoke(o.s, o.disp, "UnRegisterApp") }
func (o *smsObj) SendMoSms(mobile, receiver, msg, recvID string) error {
	return core.Invoke(o.s, o.disp, "SendMoSmsMessage", mobile, receiver, msg, recvID)
}
func (o *smsObj) ResendSms(sender, cookie, xmlResult string) error {
	return core.Invoke(o.s, o.disp, "ReSendSmsMessage", sender, cookie, xmlResult)
}
func (o *smsObj) Call(name string, args ...interface{}) (string, error) {
	return core.CallText(o.s, o.disp, name, args...)
}
func (o *smsObj) Close() error {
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
