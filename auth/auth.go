//go:build windows

package auth

import "github.com/woeoio/rtx-sdk-server-go/core"

// Auth 是 IRTXSAPIUserAuthObj / UserAuthObj2 的 Go 包装（骨架）。
// TODO(实现期): 对照官方 func_itfUserAuth_* 补齐认证方法与事件回调。
type Auth interface {
	Session() core.Session
}

func New(s core.Session) (Auth, error) {
	panic("auth.New: TODO — 实现期填充")
}
