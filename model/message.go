package model

import "time"

// Message 是 OnRecvMessage 解析后的领域消息。
// 注意分层：SDK 的 IRTXSAPIMessage 只有 Sender/Receivers/Content 等通用属性；
// Key / Title / Mode / 正文 / 附件都在 Content（RTXCData XML）里，由业务层（xml 包）解析扩展。
type Message struct {
	Key       string   // RTXCData 的 <Item Key="Key">，会话 GUID；注意：群聊分批时同消息多批共享同一个 Key，不能单独当消息去重键
	MsgType   string   // 如 Tencent.RTX.IM
	Mode      int64    // RTXCData 的 Mode；4=群聊
	Title     string   // 群聊标题等；Mode=4 且无 ImMessageID 时作去重兜底（见 VB6 RtxMsgMon.cls）
	Sender    string   // IRTXSAPIMessage.Sender
	Receivers []string // 由 Receivers 分号串拆分；群聊分批时只是当批约 25 人，不是全量接收人
	Initiator string   // 群聊发起人
	Text      string   // <Txt> 正文
	Content   string   // 完整 Content XML（RTXCData 原文，排查用）
	TimeSent  time.Time

	// ImMessageID 是 <Item Key="im_message_id" Type="Buffer"> 的 Base64 消息 ID。
	// 真机行为：RTX 把超过 25 人的群消息拆成多批 OnRecvMessage，同消息的每一批
	// Key / ImMessageID / 正文完全相同，只有 DisGroupRecv（当批约 25 人）不同。
	// 因此消费层必须按 DedupKey() 去重（而非 Key），否则同一条消息会被入库多次。
	ImMessageID string
	// DisGroupRecv 是 <Item Key="DisGroupRecv"> 的当批接收人列表（群聊分批用，非全量）。
	DisGroupRecv []string
	// DisGroupID 是 <Item Key="DisGroupId"> 的群聊 ID（Mode=4 时有效）。
	// VB6 RtxMsgData.bas 在构造群消息/回执时必填此字段，否则客户端无法定位群窗口。
	DisGroupID int64

	Attachments []Attachment // 消息内嵌的 <File> / <Img>
}

// DedupKey 返回消费层做消息去重应使用的键（无状态，可直接调用）。
//
// 规则复刻自 VB6 实测经验（rtx.im.server/src/RtxMsgMon.cls，2023-04-19 定型）：
//  1. 优先 im_message_id（Base64 消息 ID）——群聊分批时各批一致，是可靠的消息身份；
//  2. im_message_id 为空且 Mode==4（群聊）时回退 Title——部分 SDK 来源的群消息不产生
//     im_message_id，此时 Title 是唯一可用的批次不变量；
//  3. 两者都为空时回退 Key——至少保证单聊/普通消息有去重键，但注意群聊分批场景下
//     Key 会导致重复（故仅作最后兜底，不建议依赖）。
//
// 重要：去重命中的重复批次不要整条丢弃——每批 Receivers/DisGroupRecv 不同，
// 消费层应把当批接收人合并进已有消息记录。详见 docs/04 §5.4。
func (m *Message) DedupKey() string {
	if m.ImMessageID != "" {
		return "imid:" + m.ImMessageID
	}
	if m.Mode == 4 && m.Title != "" {
		return "title:" + m.Title
	}
	return "key:" + m.Key
}

// Attachment 是消息 Content 里 <File> / <Img> 节点描述的一个附件。
// 关键字段来自 SDK 数据格式实测（_RtxSDK/数据格式/IM.md）：
//   - FID/Key 是下载标识；FSP/FSDomain/FSIP 是早期 HTTP 方案字段，本项目不用于下载；
//   - Hash 不可用于校验（<Img> 为空、<File> 无此属性），落盘后自算 MD5。
type Attachment struct {
	FID      string // 文件 ID，对应物理文件 {FID}.dat
	Key      string // 文件 Key（= 文件监控侧 FileKey，形态一致，待真机确认同一性）
	Name     string // 原始文件名（FileName）
	Size     int64  // FileSize
	FSP      string // 文件服务端口（数据格式里有，本项目下载不依赖）
	FSDomain string // 文件服务域名（同上）
	FSIP     string // 文件服务 IP（同上）
	Hash     string // RTXCData 的 Hash，实测不可靠，勿用于校验
	Kind     AttachmentKind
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
	FileID     string
	FileKey    string
	Name       string
	Size       int64
	UploadTime time.Time
	Sender     string
	Receivers  []string
}
