package xml

import "github.com/woeoio/rtx-sdk-server-go/model"

// ParseMessageContent 解析 IRTXSAPIMessage.Content（完整 RTXCData XML）为领域消息。
//
// 分层要点：Key / Title / Mode / 正文 / 附件都在这里解析，不在 SDK 接入层。
// 因为每个应用的 Content 结构可能不同，解析是业务扩展点——上层可自行扩展或继承本函数。
//
// TODO(实现期):
//   - 用 encoding/xml 解析外层 RTXCData 的 <Item Key=...> 列表；
//   - Content Item 内部是转义的 RTXMsg XML，需 html.UnescapeString 后二次解析 <Txt>/<File>/<Img>；
//   - 注意 GB2312 编码（官方 XML 声明 encoding="GB2312"），必要时先转 UTF-8。
func ParseMessageContent(content string) (*model.Message, error) {
	panic("xml.ParseMessageContent: TODO — 实现期填充")
}

// ParseUploadFileInfo 解析文件监控 OnFileUploaded 的 bstrUploadFileInfo 参数。
// TODO(实现期): 解析 UploadFileInfo 属性；解析失败返回 error 而非 panic。
func ParseUploadFileInfo(raw string) (*model.UploadedFile, error) {
	panic("xml.ParseUploadFileInfo: TODO — 实现期填充")
}
