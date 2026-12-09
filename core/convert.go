//go:build windows

package core

// 本文件集中 COM VARIANT / DISPPARAMS 与 Go 类型之间的转换工具。
// 底层依赖 go-com/sink 已暴露的 RawVARIANT / RawDISPPARAMS 内存镜像（386/amd64 分平台），
// 上层对象域包只调用这里的函数，不直接碰 unsafe / VARIANT。

// VariantText 把 VARIANT 的值转成字符串。
// TODO(实现期): 从 rtx-connector-sample/message.go:variantText 迁移并扩展
// （string / int32 / int64 / int / uint32 / uint64 / nil）。
func VariantText(v interface{}) string {
	panic("core.VariantText: TODO — 实现期填充")
}

// VariantInt64 把 VARIANT 的数值转成 int64（用于 OnAppStop iCode、iCode 等）。
// TODO(实现期): 从 rtx-connector-sample/connector.go:argInt64 迁移。
func VariantInt64(v interface{}) int64 {
	panic("core.VariantInt64: TODO — 实现期填充")
}

// GetPropText 读取 IDispatch 的字符串属性，返回 (值, error)。
// TODO(实现期): 内部 oleutil.GetProperty → VariantText → Clear。
func GetPropText(disp interface{}, name string) (string, error) {
	panic("core.GetPropText: TODO — 实现期填充")
}

// ClearVariant 安全释放 VARIANT（防止遗忘导致泄漏）。
// TODO(实现期): 包一层 ole.VARIANT.Clear，供 defer 使用。
func ClearVariant(v interface{}) {
	panic("core.ClearVariant: TODO — 实现期填充")
}
