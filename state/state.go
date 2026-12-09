//go:build windows

package state

import "github.com/woeoio/rtx-sdk-server-go/core"

// State 是 IRTXSAPIStateObj / ExStateManager 的 Go 包装（骨架）。
// TODO(实现期): 对照官方 func_itfState_* / func_itfExState_* 补齐。
type State interface {
	Session() core.Session
}

func New(s core.Session) (State, error) {
	panic("state.New: TODO — 实现期填充")
}
