//go:build windows

package data

import "github.com/woeoio/rtx-sdk-server-go/core"

// Data 是 IRTXSAPIData 的 Go 包装（骨架）。
// TODO(实现期): 对照官方 func_itfData_* 清单补齐字段读写方法。
type Data interface {
	Session() core.Session
}

// Collection 是 IRTXSAPIDataCollection 的 Go 包装（骨架）。
// TODO(实现期): 对照官方 func_itfDataCollection_* 清单补齐集合方法。
type Collection interface {
	Session() core.Session
}

func New(s core.Session) (Data, error) {
	panic("data.New: TODO — 实现期填充")
}

func NewCollection(s core.Session) (Collection, error) {
	panic("data.NewCollection: TODO — 实现期填充")
}
