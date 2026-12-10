package xml

import (
	"testing"
	"time"
)

const textMessageSample = `<RTXCData>
    <Item Key="Mode" Type="Long">0</Item>
    <Item Key="MessageFlag" Type="Long">0</Item>
    <Item Key="Content" Type="String">
        &lt;RTXMsg Ver="1.0"&gt;
        &lt;Content&gt;
        &lt;Txt&gt;你好，腾讯通&lt;/Txt&gt;
        &lt;/Content&gt;
        &lt;/RTXMsg&gt;
    </Item>
    <Item Key="Initiator" Type="String">dzh</Item>
    <Item Key="Key" Type="String">{803C0825-B259-472D-967B-6BF570947E89}</Item>
    <Item Key="MsgType" Type="String">Tencent.RTX.IM</Item>
    <Item Key="Receivers" Type="String">接收者用户名;</Item>
    <Item Key="Sender" Type="String">dzh</Item>
    <Item Key="Title" Type="String">你好，腾讯通</Item>
</RTXCData>`

const fileMessageSample = `<RTXCData>
    <Item Key="Mode" Type="Long">1</Item>
    <Item Key="Content" Type="String">
        &lt;RTXMsg Ver="1.0"&gt;&lt;Content&gt;
        &lt;Txt&gt;附件: Config.bas&lt;/Txt&gt;
        &lt;Obj&gt;
        &lt;File Index="0" Pos="0" FileName="Config.bas" FileSize="2444" TransType="1" FSeq="4" FID="8CCAB2FC-F9B0-4287-A985-D0A4249570D1" KEY="&amp;apos;3P[?;~}FUFZ^Bi" FSIP="151103680" FSP="17183" FSDomain="192.168.1.9"/&gt;
        &lt;/Obj&gt;
        &lt;/Content&gt;&lt;/RTXMsg&gt;
    </Item>
    <Item Key="Initiator" Type="String">dzh</Item>
    <Item Key="Key" Type="String">{D64F855B-B0FC-4EA4-A7B9-06A243A715B4}</Item>
    <Item Key="MsgType" Type="String">Tencent.RTX.IM</Item>
    <Item Key="Receivers" Type="String">Dong;Xing;Hunter;</Item>
    <Item Key="Sender" Type="String">DZH</Item>
    <Item Key="Title" Type="String">&lt;附件: Config.bas&gt;</Item>
</RTXCData>`

// TestParseTextWithXMLSpecialChars 回归：正文含 < > & 时，正常内层 XML 解析
// 不应被多余的 html.UnescapeString 破坏（immsg 构造消息场景必现）。
func TestParseTextWithXMLSpecialChars(t *testing.T) {
	content := `<RTXCData><Item Key="Mode" Type="Long">0</Item>` +
		`<Item Key="Content" Type="String">` +
		`&lt;RTXMsg Ver="1.0"&gt;&lt;Content&gt;&lt;Txt&gt;你好 &amp;lt;RTX&amp;gt; &amp;amp; 引号&lt;/Txt&gt;` +
		`&lt;/Content&gt;&lt;/RTXMsg&gt;</Item></RTXCData>`
	m, err := ParseMessageContent(content)
	if err != nil {
		t.Fatal(err)
	}
	if m.Text != `你好 <RTX> & 引号` {
		t.Errorf("Text=%q want %q", m.Text, `你好 <RTX> & 引号`)
	}
}

func TestParseMessageContentText(t *testing.T) {
	m, err := ParseMessageContent(textMessageSample)
	if err != nil {
		t.Fatalf("ParseMessageContent: %v", err)
	}
	if m.Key != "{803C0825-B259-472D-967B-6BF570947E89}" || m.Sender != "dzh" {
		t.Fatalf("Key/Sender 解析错误: %+v", m)
	}
	if m.Mode != 0 || m.MsgType != "Tencent.RTX.IM" || m.Title != "你好，腾讯通" {
		t.Fatalf("Mode/MsgType/Title 解析错误: %+v", m)
	}
	if m.Text != "你好，腾讯通" {
		t.Fatalf("Txt = %q", m.Text)
	}
	if len(m.Receivers) != 1 || m.Receivers[0] != "接收者用户名" {
		t.Fatalf("Receivers = %v", m.Receivers)
	}
	if len(m.Attachments) != 0 {
		t.Fatalf("文本消息不应有附件: %v", m.Attachments)
	}
}

func TestParseMessageContentFile(t *testing.T) {
	m, err := ParseMessageContent(fileMessageSample)
	if err != nil {
		t.Fatalf("ParseMessageContent: %v", err)
	}
	if m.Text != "附件: Config.bas" {
		t.Fatalf("Txt = %q", m.Text)
	}
	if len(m.Attachments) != 1 {
		t.Fatalf("Attachments = %+v", m.Attachments)
	}
	a := m.Attachments[0]
	if a.FID != "8CCAB2FC-F9B0-4287-A985-D0A4249570D1" || a.Name != "Config.bas" || a.Size != 2444 {
		t.Fatalf("附件字段解析错误: %+v", a)
	}
	if a.Kind != 0 || a.FSDomain != "192.168.1.9" || a.FSP != "17183" {
		t.Fatalf("附件扩展字段解析错误: %+v", a)
	}
}

func TestParseUploadFileInfo(t *testing.T) {
	raw := `<?xml version="1.0" encoding="GB2312"?>
<UploadFileInfo FileID="F884FD6D-C6C8-47E3-91DA-EA49BC80F6F1" FileKey="TBZTz\$k=y?bL8n"
  FileName="VBA6SDK_6_1.iso" FileSize="298100736" FileUploadTime="1774869992"
  FileSender="Dong" FileReceivers="dzh;hunter;" />`
	f, err := ParseUploadFileInfo(raw)
	if err != nil {
		t.Fatalf("ParseUploadFileInfo: %v", err)
	}
	if f.FileID != "F884FD6D-C6C8-47E3-91DA-EA49BC80F6F1" || f.Size != 298100736 {
		t.Fatalf("FileID/Size 解析错误: %+v", f)
	}
	if f.Name != "VBA6SDK_6_1.iso" || f.Sender != "Dong" || len(f.Receivers) != 2 {
		t.Fatalf("Name/Sender/Receivers 解析错误: %+v", f)
	}
	if !f.UploadTime.Equal(time.Unix(1774869992, 0)) {
		t.Fatalf("UploadTime = %v", f.UploadTime)
	}
}

func TestParseEmptyContent(t *testing.T) {
	if _, err := ParseMessageContent("  "); err == nil {
		t.Fatal("空 Content 应返回错误")
	}
	if _, err := ParseUploadFileInfo(""); err == nil {
		t.Fatal("空 UploadFileInfo 应返回错误")
	}
}
