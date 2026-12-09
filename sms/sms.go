//go:build windows

package sms

import "github.com/woeoio/rtx-sdk-server-go/core"

// Sms 是 IRTXSAPISmsObj 的 Go 包装（骨架）。
// TODO(实现期): 对照官方 func_itfSms_* 方法清单补齐：SendSms / ReadSms 等。
type Sms interface {
	Session() core.Session
}

func New(s core.Session) (Sms, error) {
	panic("sms.New: TODO — 实现期填充")
}
