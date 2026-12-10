package xml

import (
	"testing"

	"github.com/woeoio/rtx-sdk-server-go/model"
)

// 真机群聊样本（_RtxSDK/数据格式/Group.md，480 人群聊拆批）。
// 同一条消息拆成多批，Mode/Content/Key/Title/im_message_id 全相同，
// 只有 DisGroupRecv（当批约 25 人）不同。
const groupBatchSample = `<RTXCData><Item Key="Mode" Type="Long">4</Item>` +
	`<Item Key="DisGroupId" Type="Long">10004</Item>` +
	`<Item Key="Content" Type="String">&lt;RTXMsg Ver="1.0"&gt;` +
	`&lt;Content&gt;&lt;Txt&gt;你好啊啊&lt;/Txt&gt;` +
	`&lt;Font Name="宋体" CharSet="134"/&gt;&lt;/Content&gt;&lt;/RTXMsg&gt;</Item>` +
	`<Item Key="DisGroupRecv" Type="String">user1888;dzh;hunter;user1012;user1013;</Item>` +
	`<Item Key="Initiator" Type="String">user1888</Item>` +
	`<Item Key="Key" Type="String">{CC9DBDB1-BDF2-4BFF-A001-AAF9563C10BC}</Item>` +
	`<Item Key="Title" Type="String">行业资讯群3</Item>` +
	`<Item Key="im_message_id" Type="Buffer">EAAAAJ8K+LmeTk5GitaNgtJOpmg=</Item></RTXCData>`

// TestParseGroupBatchFields 验证群聊分批的字段被正确解析。
func TestParseGroupBatchFields(t *testing.T) {
	m, err := ParseMessageContent(groupBatchSample)
	if err != nil {
		t.Fatalf("解析群聊分批样本失败: %v", err)
	}
	if m.Mode != 4 {
		t.Errorf("Mode = %d, want 4", m.Mode)
	}
	if m.ImMessageID != "EAAAAJ8K+LmeTk5GitaNgtJOpmg=" {
		t.Errorf("ImMessageID = %q", m.ImMessageID)
	}
	if len(m.DisGroupRecv) != 5 || m.DisGroupRecv[1] != "dzh" {
		t.Errorf("DisGroupRecv = %v", m.DisGroupRecv)
	}
	if m.Title != "行业资讯群3" {
		t.Errorf("Title = %q", m.Title)
	}
	if got := m.DedupKey(); got != "imid:EAAAAJ8K+LmeTk5GitaNgtJOpmg=" {
		t.Errorf("DedupKey = %q, want imid:...", got)
	}
}

// TestDedupKeyBatchInvariant 核心回归：同消息的多个批次（不同 DisGroupRecv）
// 必须得到相同 DedupKey，否则消费层会把一条群消息重复入库 18 次。
func TestDedupKeyBatchInvariant(t *testing.T) {
	m1, _ := ParseMessageContent(groupBatchSample)
	// 模拟第二批：其他字段全同，只有 DisGroupRecv 换成另一批 25 人
	batch2 := replaceDisGroupRecv(groupBatchSample, "user2001;user2002;user2003;")
	m2, _ := ParseMessageContent(batch2)

	if m1.Key != m2.Key {
		t.Error("同消息多批的 Key 应相同（这正是不能单独用 Key 去重的原因）")
	}
	if m1.DedupKey() != m2.DedupKey() {
		t.Errorf("同消息多批 DedupKey 应一致: %q vs %q", m1.DedupKey(), m2.DedupKey())
	}
	// 但接收人不同——消费层必须合并，不能整条丢弃
	if len(m1.DisGroupRecv) == len(m2.DisGroupRecv) && m1.DisGroupRecv[0] == m2.DisGroupRecv[0] {
		t.Error("两批 DisGroupRecv 应不同，否则测试样本失去意义")
	}
}

// 真机单聊样本（rtx-sdk-smoketest/trace-raw.log RAW#1，2026-12-10 抓）。
// 验证解析器能从真实事件里提取 im_message_id（单聊 Mode=0，无 DisGroupRecv）。
const realSingleChatSample = `<RTXCData><Item Key="Mode" Type="Long">0</Item>` +
	`<Item Key="Content" Type="String">&lt;RTXMsg Ver="1.0"&gt;&lt;Content&gt;` +
	`&lt;Txt&gt;WATCHPING-094554-1&lt;/Txt&gt;&lt;/Content&gt;&lt;/RTXMsg&gt;</Item>` +
	`<Item Key="Initiator" Type="String">dong</Item>` +
	`<Item Key="Key" Type="String">{BFDAC6CB-7B96-45D8-B4CA-8D35940182A4}</Item>` +
	`<Item Key="Title" Type="String">WATCHPING-094554-1</Item>` +
	`<Item Key="im_message_id" Type="Buffer">EAAAAB3p5WTWfausX7QJlw==</Item>` +
	`<Item Key="Receivers" Type="String">dzh;</Item>` +
	`<Item Key="Sender" Type="String">dong</Item></RTXCData>`

// TestParseRealImMessageID 真机样本回归：im_message_id 必须被解析出来，
// 且 DedupKey 以 imid: 为前缀（单聊虽有 Key，也要优先用 im_message_id）。
func TestParseRealImMessageID(t *testing.T) {
	m, err := ParseMessageContent(realSingleChatSample)
	if err != nil {
		t.Fatalf("解析真机单聊样本失败: %v", err)
	}
	if m.ImMessageID != "EAAAAB3p5WTWfausX7QJlw==" {
		t.Errorf("ImMessageID = %q, want EAAAAB3p5WTWfausX7QJlw==", m.ImMessageID)
	}
	if len(m.DisGroupRecv) != 0 {
		t.Errorf("单聊不应有 DisGroupRecv, got %v", m.DisGroupRecv)
	}
	if want := "imid:EAAAAB3p5WTWfausX7QJlw=="; m.DedupKey() != want {
		t.Errorf("DedupKey = %q, want %q", m.DedupKey(), want)
	}
}

// TestDedupKeyFallbacks 验证 VB6 实测的两级兜底：
// Mode=4 且无 im_message_id → Title；其余无 imid → Key。
func TestDedupKeyFallbacks(t *testing.T) {
	cases := []struct {
		name string
		m    model.Message
		want string
	}{
		{"imid 优先", model.Message{ImMessageID: "ABC=", Title: "t", Key: "k", Mode: 4}, "imid:ABC="},
		{"群聊无 imid 回退 Title", model.Message{Title: "行业资讯群3", Key: "k", Mode: 4}, "title:行业资讯群3"},
		{"非群聊无 imid 回退 Key", model.Message{Title: "t", Key: "k", Mode: 0}, "key:k"},
		{"群聊无 imid 无 Title 回退 Key", model.Message{Key: "k", Mode: 4}, "key:k"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.m.DedupKey(); got != tc.want {
				t.Errorf("DedupKey = %q, want %q", got, tc.want)
			}
		})
	}
}

func replaceDisGroupRecv(sample, replacement string) string {
	const prefix = `<Item Key="DisGroupRecv" Type="String">`
	start := indexOf(sample, prefix)
	if start < 0 {
		return sample
	}
	start += len(prefix)
	end := indexOf(sample[start:], "</Item>")
	if end < 0 {
		return sample
	}
	return sample[:start] + replacement + sample[start+end:]
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
