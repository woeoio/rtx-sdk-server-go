package immsg

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"html"
	"strconv"
	"strings"

	"github.com/woeoio/rtx-sdk-server-go/model"
)

// Mode 对应 VB6 的 EnumImMode（见 RtxMsgData.bas）。
type Mode int64

const (
	OnePerson   Mode = 0 // 单人会话
	MultiPerson Mode = 1 // 多人会话
	DisGroup    Mode = 4 // 群聊
)

// Options 是 Build 的构造参数。
type Options struct {
	Mode Mode
	// Sender 写入 Initiator（真机样本里 Initiator 与 Sender 可能不同，构造时一般一致）。
	Sender string
	// SessionKey 是会话 GUID（带花括号）。留空则自动生成新的会话窗口。
	// 回执场景务必传原消息的 Key，否则会另开一个会话窗口。
	SessionKey string
	// Title 小窗口预览标题。留空则取正文前 30 字符 + "..."（VB6 IMAck 范式）。
	Title string
	// DisGroupID 群聊 ID；Mode=4 时填写，会同时写 DisGroupId 与 DisGroupRecv。
	DisGroupID int64
	// DisGroupRecv 群聊接收人列表（分号串）。VB6 用占位文本，实际应按业务填写。
	DisGroupRecv string
	// MessageID 是 im_message_id 的 16 字节。留空则 crypto/rand 生成。
	MessageID []byte
	// Color 是字体颜色，十六进制字符串如 "888888" / "0"；空按 "0"。
	Color string
	// FontName / CharSet / Size / Effects 是 RTXMsg <Font> 属性，空则用 RTX 客户端默认值。
	FontName string
	CharSet  string
	Size     string
	Effects  string
}

const (
	defaultFontName  = "宋体"
	defaultCharSet   = "134"
	defaultSize      = "9"
	defaultEffects   = "1073741824"
	titlePreviewSize = 30
	messageIDBytes   = 16
)

// NewSessionKey 生成 RTX 风格的会话 GUID：大写、带花括号。
// 对应 VB6 的 ToolsStr.GetGUID(True)。失败时返回 error，绝不静默返回空值——
// 空 Key 会让 RTX 另开会话窗口，属于难以察觉的故障。
func NewSessionKey() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("immsg: 生成会话 GUID 失败: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant
	return fmt.Sprintf("{%08X-%04X-%04X-%04X-%012X}",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// NewMessageID 生成 16 字节的 im_message_id。
func NewMessageID() ([]byte, error) {
	b := make([]byte, messageIDBytes)
	if _, err := rand.Read(b); err != nil {
		return nil, fmt.Errorf("immsg: 生成消息 ID 失败: %w", err)
	}
	return b, nil
}

// ContentFromText 把纯文本包成 RTXMsg XML（对应 VB6 IMCreateContentFromText）。
// 文本会做 XML 转义——VB6 直接字符串拼接，遇到 & < > 会产生非法 XML；
// 本实现修正了这个隐患。
func ContentFromText(text, color string) string {
	val := func(s, def string) string {
		if s == "" {
			return def
		}
		return xmlEscapeAttr(s)
	}
	c := color
	if c == "" {
		c = "0"
	}
	if n, err := strconv.ParseUint(strings.TrimPrefix(c, "&H"), 16, 32); err == nil {
		c = strconv.FormatUint(n, 10) // VB6: Val("&H" & Color)
	}
	var b strings.Builder
	b.WriteString(`<RTXMsg Ver="1.0"><Content>`)
	b.WriteString("<Txt>")
	// 正文做单层 XML 转义，与真机样本一致：外层 Item 的 &lt; 由 stdxml.Unmarshal
	// 还原后，内层 RTXMsg 里的 &lt; 再由内层 Unmarshal 还原一次，最终得到原文。
	b.WriteString(html.EscapeString(text))
	b.WriteString("</Txt>")
	fmt.Fprintf(&b, `<Font Name="%s" CharSet="%s" PAF="0" Size="%s" YOffset="0" Effects="%s" Color="%s"/>`,
		val("", defaultFontName), val("", defaultCharSet), val("", defaultSize), val("", defaultEffects), val(c, "0"))
	b.WriteString(`</Content></RTXMsg>`)
	return b.String()
}

// Build 构造完整的 RTXCData XML，可直接作为 app.SendMessage 的 content 参数。
// 产出字段顺序与真机样本一致，便于排查；所有文本均做 XML 转义。
func Build(text string, o Options) (string, error) {
	key := o.SessionKey
	if key == "" {
		var err error
		key, err = NewSessionKey()
		if err != nil {
			return "", err
		}
	}
	mid := o.MessageID
	if len(mid) == 0 {
		var err error
		mid, err = NewMessageID()
		if err != nil {
			return "", err
		}
	}
	title := o.Title
	if title == "" {
		title = preview(text)
	}

	content := ContentFromText(text, o.Color)
	items := []item{
		{"Mode", "Long", strconv.FormatInt(int64(o.Mode), 10)},
		{"Content", "String", content},
		{"im_message_id", "Buffer", base64.StdEncoding.EncodeToString(mid)},
		{"Initiator", "String", o.Sender},
		{"Key", "String", key},
		{"Title", "String", title},
	}
	if o.Mode == DisGroup && o.DisGroupID > 0 {
		items = append(items,
			item{"DisGroupId", "Long", strconv.FormatInt(o.DisGroupID, 10)},
			item{"DisGroupRecv", "String", o.DisGroupRecv},
		)
	}
	return wrapRTXCData(items), nil
}

// Ack 基于收到的消息构造回执（对应 VB6 IMAck + SendAck）。
// 回执复用原消息的 Mode / Key / Title / DisGroupID，只替换正文与颜色，
// 因此会落在同一个会话窗口；MessageID 每次新建（VB6 IM() 范式）。
// 典型用法：xml := immsg.Ack(m, "已收到", "888888"); app.SendMessage(m.Sender, xml)
func Ack(m *model.Message, text, color string) (string, error) {
	if m == nil {
		return "", fmt.Errorf("immsg: Ack 的消息不能为空")
	}
	recv := ""
	if m.Mode == int64(DisGroup) {
		recv = strings.Join(m.Receivers, ";") + ";"
	}
	return Build(text, Options{
		Mode:         Mode(m.Mode),
		Sender:       m.Sender,
		SessionKey:   m.Key,
		Title:        m.Title,
		DisGroupID:   m.DisGroupID,
		DisGroupRecv: recv,
		Color:        color,
	})
}

// LogLine 按 VB6 IMLog 范式输出可读日志摘要。
func LogLine(m *model.Message) string {
	if m == nil {
		return ""
	}
	switch Mode(m.Mode) {
	case DisGroup:
		return fmt.Sprintf("[群聊][%s 发给 (%d)%s] %s", m.Sender, m.DisGroupID, m.Title, m.Text)
	case MultiPerson:
		dr := strings.Join(m.Receivers, ";")
		if len(dr) > 20 {
			dr = dr[:20] + "..."
		}
		return fmt.Sprintf("[多人][%s 发给 %s] %s", m.Sender, dr, m.Text)
	default:
		return fmt.Sprintf("[单人][%s 发给 %s] %s", m.Sender, strings.Join(m.Receivers, ";"), m.Text)
	}
}

// item 是 RTXCData 里的一个 <Item Key=... Type=...>值</Item>。
type item struct{ key, typ, value string }

func wrapRTXCData(items []item) string {
	var b strings.Builder
	b.WriteString("<RTXCData>")
	for _, it := range items {
		// Item 的值必须是转义后的文本：内层 RTXMsg 的 < > 会被当成子元素，
		// 不转义会被 encoding/xml 当成嵌套节点，解析出的 Content 为空。
		// 注意解析器会用 html.UnescapeString 再解一层（兼容双重转义历史数据），
		// 所以这里只转义一次，与真机样本一致。
		fmt.Fprintf(&b, `<Item Key="%s" Type="%s">%s</Item>`, xmlEscapeAttr(it.key), it.typ, xmlEscapeText(it.value))
	}
	b.WriteString("</RTXCData>")
	return b.String()
}

// preview 复刻 VB6 的 Left(Txt,30) & "..."。
func preview(text string) string {
	r := []rune(text)
	if len(r) <= titlePreviewSize {
		return text + "..."
	}
	return string(r[:titlePreviewSize]) + "..."
}

func xmlEscapeText(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func xmlEscapeAttr(s string) string {
	v := xmlEscapeText(s)
	v = strings.ReplaceAll(v, "&#34;", "&quot;")
	return v
}
