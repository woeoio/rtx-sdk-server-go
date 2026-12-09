module github.com/woeoio/rtx-sdk-server-go

go 1.20

// 全程 Go：SDK 接入底座依赖通用 COM 库 go-com，不引入任何 VB6/twinBASIC 运行时。
// go-com 尚未发布到公网，开发期用 replace 指向本地仓库；发布前由维护者改为语义版本。
require (
	github.com/go-ole/go-ole v1.3.0
	github.com/woeoio/go-com v0.0.0
	golang.org/x/sys v0.1.0 // indirect
)

replace github.com/woeoio/go-com => ../../go/go-com
