//go:build windows

package right

import "github.com/woeoio/rtx-sdk-server-go/core"

// Right 是 IRTXSAPIRightManager 的 Go 包装（骨架）。
// TODO(实现期): 对照官方 func_itfRight_* 清单补齐权限/角色方法。
type Right interface {
	Session() core.Session
}

func New(s core.Session) (Right, error) {
	panic("right.New: TODO — 实现期填充")
}
