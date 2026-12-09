//go:build windows

package root

import (
	"github.com/woeoio/rtx-sdk-server-go/core"
	"github.com/woeoio/rtx-sdk-server-go/model"
)

// Root 是 IRTXSAPIRootObj 的 Go 包装。所有方法在 core.Session 的 STA 线程上执行。
// TODO(实现期): 用 session.CallApp / Root() 封装 oleutil.CallMethod。
type Root interface {
	// 属性 / 版本
	GetVersion() (string, error)

	// 会话
	Login(userName, password string) (int64, error)

	// 消息
	SendIM(sender string, receivers string, content string) error

	// 状态查询
	QueryUserState(user string) (string, error)
	QueryUsersByState(state string) ([]string, error)
	KickOutUser(user string) error

	// 企业信息 / 权限
	GetEnterpriseInfo() (*model.User, error) // TODO: 字段名待对齐，先占位
	GetRightInfo() (string, error)
	GetUserRightList(user string) ([]string, error)
	SendNotify(title, content string, receivers string) error

	// Session 暴露给上层做扩展调用（危险区，调用方需自行保证 STA 线程）。
	Session() core.Session
}

// New 基于会话创建 Root 包装。
func New(s core.Session) Root {
	panic("root.New: TODO — 实现期填充")
}
