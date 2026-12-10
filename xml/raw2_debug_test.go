package xml

import (
	"strings"
	"testing"
)

// 真机探针抓到的带附件消息 Content（RAW#2）。关键证据：
//   - <Txt> 正文里夹带 U+0018(CAN) 控制字符 —— RTX 客户端发附件时会插入，
//     这是此前整条消息被 encoding/xml 判非法、app 层静默吞掉的根因；
//   - <File KEY=...> 属性含反引号/反斜杠/双重转义，内层 RTXMsg 走正则兜底。
const rawAttachmentMessage = `<RTXCData><Item Key="Mode" Type="Long">0</Item>` +
	`<Item Key="Content" Type="String">&lt;RTXMsg Ver="1.0"&gt;` +
	`&lt;Content&gt;` +
	`&lt;Txt&gt;附件: Alert.dll` + "\x18" + `4444&lt;/Txt&gt;` +
	`&lt;Font Name="宋体" CharSet="134" PAF="0" Size="9" YOffset="0" Effects="1073741824" Color="0"/&gt;` +
	`&lt;Obj&gt;` +
	`&lt;File Index="0" Pos="0" FileName="Alert.dll" FileSize="155280" TransType="1" FSeq="14" FID="C640CC2A-CB3B-42E5-A727-39A06164DE6B" KEY="` + "`" + `&amp;gt;:\%6Ap&amp;lt;0~/|\~" FSIP="-391599936" FSP="17183" FSDomain="192.168.168.232"/&gt;` +
	`&lt;/Obj&gt;` +
	`&lt;/Content&gt;` +
	`&lt;/RTXMsg&gt;` +
	`</Item><Item Key="Initiator" Type="String">dong</Item>` +
	`<Item Key="Key" Type="String">{9CF8FED0-4BFE-4514-89C5-D82F6F728218}</Item>` +
	`<Item Key="Title" Type="String">&lt;附件: Alert.dll&gt;4444</Item>` +
	`<Item Key="im_message_id" Type="Buffer">EAAAAM4wn5HyqnVJmFBHAVAwIyg=</Item></RTXCData>`

// TestParseAttachmentWithControlChar 回归：带 U+0018 的附件消息必须能被解析，
// 且 FID/Name/Size 正确。修复前此测试会因 encoding/xml 拒绝控制字符而失败。
func TestParseAttachmentWithControlChar(t *testing.T) {
	m, err := ParseMessageContent(rawAttachmentMessage)
	if err != nil {
		t.Fatalf("解析带控制字符的附件消息失败: %v", err)
	}
	if len(m.Attachments) != 1 {
		t.Fatalf("期望 1 个附件，实际 %d", len(m.Attachments))
	}
	a := m.Attachments[0]
	if a.FID != "C640CC2A-CB3B-42E5-A727-39A06164DE6B" {
		t.Errorf("FID = %q", a.FID)
	}
	if a.Name != "Alert.dll" {
		t.Errorf("Name = %q", a.Name)
	}
	if a.Size != 155280 {
		t.Errorf("Size = %d", a.Size)
	}
	if !strings.Contains(m.Text, "Alert.dll") {
		t.Errorf("Text = %q，应含附件文件名", m.Text)
	}
}

// TestSanitizeXMLControls 直接验证控制字符清洗：仅保留 TAB/LF/CR。
func TestSanitizeXMLControls(t *testing.T) {
	in := "a\x00b\x18c\td\ne\rf\x7fg"
	// \x7f 是 DEL，XML 1.0 允许；当前实现只剔除 <0x20 的 C0 控制字符，故保留。
	want := "abc\td\ne\rf\x7fg"
	got := sanitizeXMLControls(in)
	if got != want {
		t.Errorf("sanitizeXMLControls(%q) = %q, want %q", in, got, want)
	}
}
