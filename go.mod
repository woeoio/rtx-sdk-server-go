module github.com/woeoio/rtx-sdk-server-go

go 1.20

// 全程 Go：SDK 接入底座依赖通用 COM 库 go-com，不引入任何 VB6/twinBASIC 运行时。
// go-com v0.2.0 提供 sink.SyncHandler + [out] VARIANT_BOOL 回写（filemon OnFileUploaded
// 回写 pbDownload 保留源文件所需），已发布到 GitHub，无本地 replace。
require (
	github.com/go-ole/go-ole v1.3.0
	github.com/woeoio/go-com v0.2.0
	golang.org/x/sys v0.1.0
)
