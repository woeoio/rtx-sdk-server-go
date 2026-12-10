package xml

import (
	"fmt"
	"testing"
)

// 构造一条只改 <File KEY> 的 IM 消息（内层 RTXMsg 是 HTML 转义的，与真机一致）。
func msgWithFileKey(fileKey string) string {
	return `<RTXCData><Item Key="Content" Type="String">` +
		`&lt;RTXMsg&gt;&lt;Content&gt;&lt;Txt&gt;hi&lt;/Txt&gt;` +
		`&lt;Obj&gt;&lt;File Index="0" FileName="weird.dll" FileSize="12345" FID="FID-ABC-123" KEY="` + fileKey + `" FSDomain="192.168.168.232"/&gt;&lt;/Obj&gt;` +
		`&lt;/Content&gt;&lt;/RTXMsg&gt;` +
		`</Item></RTXCData>`
}

// TestWeirdFileKeys 验证 RTX 客户端各种"乱 KEY"下仍能抽出附件核心字段。
// 真机证据：KEY 值含反引号/反斜杠/双重转义/空格，导致内层 RTXMsg stdxml 解析失败，
// 依赖 regex 兜底。FID 是标准 GUID、位于 KEY 之前，理论上不受 KEY 内容影响。
func TestWeirdFileKeys(t *testing.T) {
	cases := []struct {
		name string
		key  string
	}{
		{"真机样本", "`&amp;gt;:\\%6Ap&amp;lt;0~/|\\~"},
		{"带空格", "a b c  d"},
		{"带反斜杠", `C:\temp\file`},
		{"带中文与全角字符", "中文 ＫＥＹ 值"},
		{"带内嵌双引号", `ab"cd"ef`},
		{"空 KEY", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, err := ParseMessageContent(msgWithFileKey(tc.key))
			if err != nil {
				t.Fatalf("解析失败: %v", err)
			}
			if len(m.Attachments) != 1 {
				t.Fatalf("期望 1 个附件，实际 %d；Text=%q", len(m.Attachments), m.Text)
			}
			a := m.Attachments[0]
			if a.FID != "FID-ABC-123" || a.Name != "weird.dll" || a.Size != 12345 {
				t.Errorf("关键字段错位: FID=%q Name=%q Size=%d", a.FID, a.Name, a.Size)
			}
			fmt.Printf("  [%s] KEY原文=%q -> 解析KEY=%q FID=%q\n", tc.name, tc.key, a.Key, a.FID)
		})
	}
}
