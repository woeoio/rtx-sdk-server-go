//go:build windows

package core

// RTX Server SDK 的对象注册名与事件常量。
// 来源：rtx-connector-sample 真机实测 + viim/ai/011 第 9 节 + 官方 SDK 文档。
// 这些是已确认的稳定值，不是占位；如需生成正式 AppGUID，由上层 Config 提供。

const (
	// RootProgID 是 RTXSAPILib 根对象的注册名。所有对象都从它创建。
	RootProgID = "RTXSAPIRootObj.RTXSAPIRootObj"

	// EventIIDApp 是 IRTXSAPIObj（消息监控应用对象）的连接点事件 IID。
	// 实测 {419C3FFC-4342-4353-8321-C119DE237207}。
	EventIIDApp = "{419C3FFC-4342-4353-8321-C119DE237207}"
)

// IRTXSAPIObj 事件的 DISPID（经 ITypeLib.GetTypeInfoOfGuid(EventIID) 反查得到）。
const (
	DispIDRecvMessage int32 = 1 // OnRecvMessage(IRTXSAPIMessage* pMsg)
	DispIDAppStop     int32 = 2 // OnAppStop(int iCode)
)

// IRTXSAPIFileTransferMonitor 事件的 DISPID。
// TODO(实现期): 在真机用 sink.Discover 从 TypeLib 反查确认这三个值——
// 官方事件名 OnFileUploaded / OnDownloadComplete / OnDownloadFail 已确认，
// 但 DISPID 未实测，不得凭顺序假定。
const (
	DispIDFileUploaded   int32 = 0 // OnFileUploaded(BSTR, VARIANT_BOOL* out)
	DispIDDownloadDone   int32 = 0 // OnDownloadComplete()
	DispIDDownloadFailed int32 = 0 // OnDownloadFail(int iCode)
)

// SDK 错误码（VB6 Err.Number，历史源码实测）。
const (
	ErrCodeAppNotFound   int64 = -12758      // 应用不存在 → 唯一允许 RegisterApp 的情形
	ErrCodeBadStartState int64 = -2136340283 // 错误启动状态 → 先 StopApp 再 StartApp
	ErrCodeLoginFailed   int64 = -17726      // 登录失败 → 直接重试

	// DispEException 是 IDispatch::Invoke 异常的 HRESULT；真正的 SDK 码在 EXCEPINFO.SCODE 里。
	DispEException uint32 = 0x80020009
)
