//go:build windows

package core

import (
	"fmt"
	"strconv"

	ole "github.com/go-ole/go-ole"
	oleutil "github.com/go-ole/go-ole/oleutil"
)

// 本文件集中 COM VARIANT / DISPPARAMS 与 Go 类型之间的转换工具。
// 底层依赖 go-com/sink 已暴露的 RawVARIANT / RawDISPPARAMS 内存镜像（386/amd64 分平台），
// 上层对象域包只调用这里的函数，不直接碰 unsafe / VARIANT。

// VariantText 把 VARIANT 的值转成字符串。
// 迁移自 rtx-connector-sample/message.go:variantText，并补 uint32 / uint64 / bool。
func VariantText(v interface{}) string {
	switch n := v.(type) {
	case nil:
		return ""
	case string:
		return n
	case int8:
		return strconv.FormatInt(int64(n), 10)
	case int16:
		return strconv.FormatInt(int64(n), 10)
	case int32:
		return strconv.FormatInt(int64(n), 10)
	case int64:
		return strconv.FormatInt(n, 10)
	case int:
		return strconv.Itoa(n)
	case uint8:
		return strconv.FormatUint(uint64(n), 10)
	case uint16:
		return strconv.FormatUint(uint64(n), 10)
	case uint32:
		return strconv.FormatUint(uint64(n), 10)
	case uint64:
		return strconv.FormatUint(n, 10)
	case bool:
		return strconv.FormatBool(n)
	default:
		return fmt.Sprintf("%v", n)
	}
}

// VariantInt64 把 VARIANT 的数值转成 int64（用于 OnAppStop iCode、iCode 等）。
// 迁移自 rtx-connector-sample/connector.go:argInt64。
func VariantInt64(v interface{}) int64 {
	switch n := v.(type) {
	case int8:
		return int64(n)
	case int16:
		return int64(n)
	case int32:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	case float32:
		return int64(n)
	case float64:
		return int64(n)
	case uint8:
		return int64(n)
	case uint16:
		return int64(n)
	case uint32:
		return int64(n)
	case uint64:
		return int64(n)
	case string:
		i, err := strconv.ParseInt(n, 10, 64)
		if err == nil {
			return i
		}
	}
	return 0
}

// GetPropText 读取 IDispatch 的字符串属性，返回 (值, error)。
// disp 只接受 *ole.IDispatch；其余类型返回 ConfigError。
func GetPropText(disp interface{}, name string) (string, error) {
	d, ok := disp.(*ole.IDispatch)
	if !ok || d == nil {
		return "", ConfigError("GetPropText: disp 不是 *ole.IDispatch")
	}
	v, err := oleutil.GetProperty(d, name)
	if err != nil {
		return "", DescribeErr("GetProperty("+name+")", err)
	}
	defer v.Clear()
	return VariantText(v.Value()), nil
}

// ClearVariant 安全释放 VARIANT（防止遗忘导致泄漏）。
// 接受 ole.VARIANT 值与 *ole.VARIANT；nil 直接忽略。
func ClearVariant(v interface{}) {
	switch n := v.(type) {
	case ole.VARIANT:
		n.Clear()
	case *ole.VARIANT:
		if n != nil {
			n.Clear()
		}
	}
}
