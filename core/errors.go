//go:build windows

package core

import (
	"errors"
	"fmt"

	ole "github.com/go-ole/go-ole"
)

// ErrRestartRequired 表示本进程 StartApp 累计次数已达上限，必须退出、由守护进程拉起。
//
// RTX SDK 的 StartApp 累计次数是"每进程"配额（约 64 次），跨 APIObj/GUID 共享，
// StopApp/UnRegisterApp 都不释放；但计数器在进程内，进程退出即归零——
// 所以这不是永久故障，而是"到点必须换进程"的运维约束。
// 调用方收到本错误应让进程返回非 0 退出码，由 systemd / 守护进程拉起，而非本进程内继续重试。
var ErrRestartRequired = errors.New("StartApp 累计达上限，需重启进程（配额进程退出即归零）")

// IsRestartRequired 便于 errors.Is 判断，兼容被 fmt.Errorf 包装过的场景。
func IsRestartRequired(err error) bool { return errors.Is(err, ErrRestartRequired) }

// SDKError 描述一次 SDK 调用失败：带上操作名与解析出的 HRESULT / SDK 码。
type SDKError struct {
	Op       string
	Err      error
	HResult  int32  // go-ole 的 OleError.Code()
	SDKCode  int32  // 从 EXCEPINFO.SCODE 解析出的 SDK 码（无异常时等于 HResult）
	HasCode  bool
}

func (e *SDKError) Error() string {
	if e.HasCode {
		return fmt.Sprintf("%s: %v (hresult=%d / 0x%08X, sdk=%d)",
			e.Op, e.Err, uint32(e.HResult), uint32(e.HResult), e.SDKCode)
	}
	return fmt.Sprintf("%s: %v", e.Op, e.Err)
}

func (e *SDKError) Unwrap() error { return e.Err }

// HResultFrom 从任意 error 中提取 SDK 错误码。
// go-ole 对 IDispatch::Invoke 异常返回 OleError{hr=DISP_E_EXCEPTION, subError=EXCEPINFO}，
// 真正的 SDK 码（如 -12758）在 EXCEPINFO.SCODE()；只看 Code() 会误判为非"应用不存在"。
func HResultFrom(err error) (sdkCode int32, ok bool) {
	if err == nil {
		return 0, false
	}
	var oe *ole.OleError
	if errors.As(err, &oe) {
		code := uint32(oe.Code())
		if code == DispEException {
			if ei, yes := oe.SubError().(ole.EXCEPINFO); yes {
				return int32(ei.SCODE()), true
			}
		}
		return int32(code), true
	}
	return 0, false
}

// DescribeErr 给日志用：包装一次操作失败，尽量带上可识别的 HRESULT。
func DescribeErr(op string, err error) error {
	if err == nil {
		return nil
	}
	code, ok := HResultFrom(err)
	return &SDKError{Op: op, Err: err, HResult: code, SDKCode: code, HasCode: ok}
}

// IsAppNotFound 判断"应用不存在"——这是唯一允许 RegisterApp 的情形。
func IsAppNotFound(err error) bool {
	code, ok := HResultFrom(err)
	return ok && int64(code) == ErrCodeAppNotFound
}

// IsBadStartState 判断"状态为错误启动"，需要先 StopApp 再启动。
func IsBadStartState(err error) bool {
	code, ok := HResultFrom(err)
	return ok && int64(code) == ErrCodeBadStartState
}

// ConfigError 表示配置非法。
type ConfigError string

func (e ConfigError) Error() string { return "config: " + string(e) }
