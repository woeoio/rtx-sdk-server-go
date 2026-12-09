//go:build windows

package filemon

import (
	"github.com/woeoio/rtx-sdk-server-go/core"
	"github.com/woeoio/rtx-sdk-server-go/model"
)

// OnUploaded 是文件上传通知回调。返回值决定是否下载该文件（对应 [out] pbDownload）。
// TODO(实现期): 因 sink 的 out 参数回写未验证，先用"回调返回值 → 由 STA 线程写回"的封装，
// 需 spike 确认可行；不可行则退化为"事件到即下载"或改用物理复制路径。
type OnUploaded func(f *model.UploadedFile) (download bool)

// OnDownloadComplete 是 SDK 下载完成回调。
type OnDownloadComplete func()

// OnDownloadFailed 是 SDK 下载失败回调（iCode 是错误码）。
type OnDownloadFailed func(iCode int64)

// Monitor 是 IRTXSAPIFileTransferMonitor 的 Go 包装。
type Monitor interface {
	OnUploaded(cb OnUploaded)
	OnDownloadComplete(cb OnDownloadComplete)
	OnDownloadFailed(cb OnDownloadFailed)

	// StartMonitor 开始监控（全系统独占，重复启动会踢掉其他实例）。
	StartMonitor() error
	// StopMonitor 停止监控。
	StopMonitor() error

	// DownloadFile 下载指定文件到 savePath。要求与 RTX 同机。
	DownloadFile(fileID, fileKey, savePath string) error
}

// New 基于会话创建文件监控对象。
// TODO(实现期): 确认文件监控事件 IID / DISPID 后用 session.Subscribe 订阅。
func New(s core.Session) (Monitor, error) {
	panic("filemon.New: TODO — 实现期填充（含 out 参数回写 spike）")
}
