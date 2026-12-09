package model

import "time"

// Message 是 OnRecvMessage 解析后的领域消息。
// 注意分层：SDK 的 IRTXSAPIMessage 只有 Sender/Receivers/Content 等通用属性；
// Key / Title / Mode / 正文 / 附件都在 Content（RTXCData XML）里，由业务层（xml 包）解析扩展。
type Message struct {
	Key       string   // RTXCData 的 <Item Key="Key">，消息去重依据
	MsgType   string   // 如 Tencent.RTX.IM
	Mode      int64    // RTXCData 的 Mode
	Title     string   // 群聊标题等
	Sender    string   // IRTXSAPIMessage.Sender
	Receivers []string // 由 Receivers 分号串拆分
	Initiator string   // 群聊发起人
	Text      string   // <Txt> 正文
	Content   string   // 完整 Content XML（RTXCData 原文，排查用）
	TimeSent  time.Time
	Attachments []Attachment // 消息内嵌的 <File> / <Img>
}

// Attachment 是消息 Content 里 <File> / <Img> 节点描述的一个附件。
// 关键字段来自 SDK 数据格式实测（_RtxSDK/数据格式/IM.md）：
//   - FID/Key 是下载标识；FSP/FSDomain/FSIP 是早期 HTTP 方案字段，本项目不用于下载；
//   - Hash 不可用于校验（<Img> 为空、<File> 无此属性），落盘后自算 MD5。
type Attachment struct {
	FID       string // 文件 ID，对应物理文件 {FID}.dat
	Key       string // 文件 Key（= 文件监控侧 FileKey，形态一致，待真机确认同一性）
	Name      string // 原始文件名（FileName）
	Size      int64  // FileSize
	FSP       string // 文件服务端口（数据格式里有，本项目下载不依赖）
	FSDomain  string // 文件服务域名（同上）
	FSIP      string // 文件服务 IP（同上）
	Hash      string // RTXCData 的 Hash，实测不可靠，勿用于校验
	Kind      AttachmentKind
}

type AttachmentKind int

const (
	AttachmentFile AttachmentKind = iota // <File>
	AttachmentImg                        // <Img>
)

// UploadedFile 是 SDK 文件监控 OnFileUploaded 事件解析出的文件信息。
// 对比 Attachment：本类型独有 FileUploadTime，且没有服务器地址字段——
// 这是"文件监控非必需"论证的核心（见 docs/01-架构与边界.md）。
type UploadedFile struct {
	FileID        string
	FileKey       string
	Name          string
	Size          int64
	UploadTime    time.Time
	Sender        string
	Receivers     []string
}
