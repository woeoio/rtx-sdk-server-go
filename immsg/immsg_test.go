package immsg

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/woeoio/rtx-sdk-server-go/model"
	rtxml "github.com/woeoio/rtx-sdk-server-go/xml"
)

func TestBuildAndParseRoundTrip(t *testing.T) {
	text := "你好 <RTX> & \"引号\""
	xml, err := Build(text, Options{
		Mode:       OnePerson,
		Sender:     "dzh",
		SessionKey: "{9CF8FED0-4BFE-4514-89C5-D82F6F728218}",
		Title:      "测试",
	})
	if err != nil {
		t.Fatal(err)
	}
	m, err := rtxml.ParseMessageContent(xml)
	if err != nil {
		t.Fatalf("构造的 XML 无法被解析器还原: %v\n%s", err, xml)
	}
	if m.Text != text {
		t.Errorf("正文=%q want %q", m.Text, text)
	}
	if m.Mode != 0 || m.Sender != "dzh" && m.Initiator != "dzh" {
		t.Errorf("Mode/Initiator 还原错误: %+v", m)
	}
	if m.Key != "{9CF8FED0-4BFE-4514-89C5-D82F6F728218}" {
		t.Errorf("会话 Key 还原错误: %q", m.Key)
	}
	if m.ImMessageID == "" {
		t.Error("im_message_id 丢失")
	}
	b, err := base64.StdEncoding.DecodeString(m.ImMessageID)
	if err != nil || len(b) != 16 {
		t.Errorf("im_message_id 非 16 字节: len=%d err=%v", len(b), err)
	}
}

func TestBuildGroupSetsDisGroupID(t *testing.T) {
	xml, err := Build("群消息", Options{
		Mode:         DisGroup,
		Sender:       "dzh",
		SessionKey:   "{D64F855B-B0FC-4EA4-A7B9-06A243A715B4}",
		Title:        "测试群",
		DisGroupID:   10001,
		DisGroupRecv: "Dong;Xing;",
	})
	if err != nil {
		t.Fatal(err)
	}
	m, err := rtxml.ParseMessageContent(xml)
	if err != nil {
		t.Fatal(err)
	}
	if m.DisGroupID != 10001 {
		t.Errorf("DisGroupID=%d want 10001", m.DisGroupID)
	}
	if len(m.DisGroupRecv) != 2 {
		t.Errorf("DisGroupRecv=%v", m.DisGroupRecv)
	}
}

func TestAckReusesSessionKeyAndGroupID(t *testing.T) {
	orig := &model.Message{
		Mode:       4,
		Key:        "{D64F855B-B0FC-4EA4-A7B9-06A243A715B4}",
		Title:      "测试群",
		Sender:     "dzh",
		Receivers:  []string{"Dong", "Xing"},
		DisGroupID: 10001,
	}
	ack, err := Ack(orig, "已收到", "888888")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ack, orig.Key) {
		t.Error("回执未复用原会话 Key，会另开会话窗口")
	}
	if !strings.Contains(ack, "10001") {
		t.Error("回执未复用 DisGroupId")
	}
	m, err := rtxml.ParseMessageContent(ack)
	if err != nil {
		t.Fatal(err)
	}
	if m.Key != orig.Key || m.DisGroupID != orig.DisGroupID {
		t.Errorf("回执字段错误: %+v", m)
	}
}

func TestNewSessionKeyFormat(t *testing.T) {
	k, err := NewSessionKey()
	if err != nil {
		t.Fatal(err)
	}
	if len(k) != 38 || !strings.HasPrefix(k, "{") || !strings.HasSuffix(k, "}") {
		t.Errorf("会话 GUID 格式错误: %q", k)
	}
}

func TestColorHexToDecimal(t *testing.T) {
	got := ContentFromText("hi", "888888")
	if !strings.Contains(got, `Color="8947848"`) {
		t.Errorf("十六进制颜色未转十进制: %s", got)
	}
}

func TestLogLine(t *testing.T) {
	m := &model.Message{Mode: 4, Sender: "dzh", Title: "测试群", DisGroupID: 10001, Text: "你好"}
	if got := LogLine(m); !strings.Contains(got, "[群聊]") || !strings.Contains(got, "10001") {
		t.Errorf("群聊日志格式错误: %s", got)
	}
}
