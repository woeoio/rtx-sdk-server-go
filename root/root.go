//go:build windows

package root

import (
	"errors"
	"strings"

	ole "github.com/go-ole/go-ole"
	oleutil "github.com/go-ole/go-ole/oleutil"

	"github.com/woeoio/rtx-sdk-server-go/core"
)

// Root 是 IRTXSAPIRootObj / RootObj2 的 Go 包装。
// 所有 COM 调用经 core.Session.CallApp 钉在 STA 线程；本包不直接碰 CoInitialize / vtable。
type Root interface {
	// 属性 / 版本
	GetVersion() (string, error)

	// 会话：SDK 返回 short，转成 int64
	Login(userName, password string) (int64, error)

	// 消息：SDK 签名为 SendIM(sender, pwd, receivers, msg, sessionID)
	SendIM(sender, password, receivers, content, sessionID string) error

	// 状态查询
	QueryUserState(user string) (string, error)
	QueryUsersByState(state string) ([]string, error)
	KickOutUser(user, password string) (int64, error)

	// 企业信息 / 权限：SDK 返回 XML 字串，由上层 xml 包按需解析
	GetEnterpriseInfo() (string, error)
	GetRightInfo(right string) (string, error)
	GetUserRightList(user string) (string, error)

	// 通知：SDK 签名为 SendNotify(receiver, title, delayTime, msg)
	SendNotify(receiver, title string, delayTime int32, content string) error

	// Session 暴露给上层做扩展调用（调用方需自行保证 STA 线程，建议用 Session.CallApp）。
	Session() core.Session
}

type rootObj struct{ s core.Session }

// New 基于会话创建 Root 包装。
func New(s core.Session) Root {
	if s == nil {
		return nil
	}
	return &rootObj{s: s}
}

func (r *rootObj) Session() core.Session { return r.s }

// callText 在 STA 线程调用根对象方法并把 VARIANT 转成字符串，VARIANT 不出 STA。
func (r *rootObj) callText(name string, args ...interface{}) (string, error) {
	var out string
	err := r.s.CallApp(func(_ *ole.IDispatch) error {
		root := r.s.Root()
		if root == nil {
			return errors.New("root: 会话尚未创建根对象（需先 Run）")
		}
		v, err := oleutil.CallMethod(root, name, args...)
		if err != nil {
			return core.DescribeErr(name, err)
		}
		defer v.Clear()
		out = core.VariantText(v.Value())
		return nil
	})
	return out, err
}

func (r *rootObj) callNumber(name string, args ...interface{}) (int64, error) {
	var out int64
	err := r.s.CallApp(func(_ *ole.IDispatch) error {
		root := r.s.Root()
		if root == nil {
			return errors.New("root: 会话尚未创建根对象（需先 Run）")
		}
		v, err := oleutil.CallMethod(root, name, args...)
		if err != nil {
			return core.DescribeErr(name, err)
		}
		defer v.Clear()
		out = core.VariantInt64(v.Value())
		return nil
	})
	return out, err
}

func (r *rootObj) GetVersion() (string, error) { return r.callText("GetVersion") }

func (r *rootObj) Login(user, password string) (int64, error) {
	return r.callNumber("Login", user, password)
}

func (r *rootObj) SendIM(sender, password, receivers, content, sessionID string) error {
	_, err := r.callText("SendIM", sender, password, receivers, content, sessionID)
	return err
}

func (r *rootObj) QueryUserState(user string) (string, error) {
	return r.callText("QueryUserState", user)
}

func (r *rootObj) QueryUsersByState(state string) ([]string, error) {
	s, err := r.callText("QueryUsersByState", state)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(s, ";")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out, nil
}

func (r *rootObj) KickOutUser(user, password string) (int64, error) {
	return r.callNumber("KickOutUser", user, password)
}

func (r *rootObj) GetEnterpriseInfo() (string, error) {
	return r.callText("GetEnterpriseInfo")
}

func (r *rootObj) GetRightInfo(right string) (string, error) {
	return r.callText("GetRightInfo", right)
}

func (r *rootObj) GetUserRightList(user string) (string, error) {
	// 官方方法名是 GetRightInfo（文档原文），参数语义是用户账号。
	return r.callText("GetRightInfo", user)
}

func (r *rootObj) SendNotify(receiver, title string, delayTime int32, content string) error {
	_, err := r.callText("SendNotify", receiver, title, delayTime, content)
	return err
}
