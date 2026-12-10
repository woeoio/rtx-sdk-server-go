package aggregate

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/woeoio/rtx-sdk-server-go/model"
)

// mkGroupBatch 造一条群聊分批消息：同 ImMessageID/Key，不同 Receivers（当批 25 人）。
func mkGroupBatch(batch int, receivers []string) *model.Message {
	return &model.Message{
		Key:          "{CC9DBDB1-BDF2-4BFF-A001-AAF9563C10BC}",
		ImMessageID:  "EAAAAJ8K+LmeTk5GitaNgtJOpmg=",
		Mode:         4,
		Title:        "480人群",
		Sender:       "user1888",
		Receivers:    receivers,
		DisGroupRecv: receivers,
		Text:         "群消息正文",
	}
}

func waitFor(t *testing.T, ch <-chan *model.Message, timeout time.Duration) *model.Message {
	t.Helper()
	select {
	case m := <-ch:
		return m
	case <-time.After(timeout):
		t.Fatalf("等待完整消息回调超时（%s）", timeout)
		return nil
	}
}

func assertNoMore(t *testing.T, ch <-chan *model.Message, quiet time.Duration) {
	t.Helper()
	select {
	case m := <-ch:
		t.Fatalf("不应有第二条完整消息，却收到 receivers=%v", m.Receivers)
	case <-time.After(quiet):
	}
}

// TestGroupBatchesCoalesceIntoOne 核心场景：480 人拆 18 批 → 只产出 1 条完整消息，
// Receivers 是全量去重合并（不是第一批的 25 人）。
func TestGroupBatchesCoalesceIntoOne(t *testing.T) {
	ch := make(chan *model.Message, 8)
	a := New(Options{QuietPeriod: 80 * time.Millisecond})
	a.OnComplete(func(_ context.Context, m *model.Message) { ch <- m })
	defer a.Close()

	total := 0
	for batch := 0; batch < 18; batch++ {
		var rs []string
		for i := 0; i < 25; i++ {
			rs = append(rs, fmt.Sprintf("user%03d", total))
			total++
		}
		a.Add(context.Background(), mkGroupBatch(batch, rs))
	}

	got := waitFor(t, ch, 2*time.Second)
	if len(got.Receivers) != total {
		t.Fatalf("全量接收人数 = %d，期望 %d", len(got.Receivers), total)
	}
	seen := make(map[string]bool)
	for _, r := range got.Receivers {
		if seen[r] {
			t.Fatalf("接收人重复: %s", r)
		}
		seen[r] = true
	}
	if got.Text != "群消息正文" || got.Sender != "user1888" {
		t.Fatalf("正文/Sender 取第一批失败: text=%q sender=%q", got.Text, got.Sender)
	}
	// 18 批合并只应触发一次
	assertNoMore(t, ch, 250*time.Millisecond)
}

// TestDedupSameReceiverAcrossBatches 跨批次重复接收人只保留一个。
func TestDedupSameReceiverAcrossBatches(t *testing.T) {
	ch := make(chan *model.Message, 4)
	a := New(Options{QuietPeriod: 60 * time.Millisecond})
	a.OnComplete(func(_ context.Context, m *model.Message) { ch <- m })
	defer a.Close()

	a.Add(context.Background(), mkGroupBatch(0, []string{"dzh", "xing", "dong"}))
	a.Add(context.Background(), mkGroupBatch(1, []string{"dong", "hunter", "xing"}))

	got := waitFor(t, ch, time.Second)
	if len(got.Receivers) != 4 {
		t.Fatalf("去重后应有 4 人(dzh/xing/dong/hunter)，实际 %d: %v", len(got.Receivers), got.Receivers)
	}
}

// TestDifferentMessagesNotMerged 两条不同消息（不同 ImMessageID）各自触发一次，不串台。
func TestDifferentMessagesNotMerged(t *testing.T) {
	ch := make(chan *model.Message, 8)
	a := New(Options{QuietPeriod: 60 * time.Millisecond})
	a.OnComplete(func(_ context.Context, m *model.Message) { ch <- m })
	defer a.Close()

	m1 := mkGroupBatch(0, []string{"a", "b"})
	m2 := mkGroupBatch(1, []string{"c", "d"})
	m2.ImMessageID = "ANOTHER-MESSAGE-ID"
	a.Add(context.Background(), m1)
	a.Add(context.Background(), m2)

	got1 := waitFor(t, ch, time.Second)
	got2 := waitFor(t, ch, time.Second)
	recv := func(m *model.Message) string { return fmt.Sprintf("%v", m.Receivers) }
	if recv(got1) == recv(got2) {
		t.Fatalf("两条不同消息 Receivers 相同，疑似串台: %s", recv(got1))
	}
	assertNoMore(t, ch, 200*time.Millisecond)
}

// TestCloseFlushesPending Close 冲刷最后一条仍在静默窗口内的消息。
func TestCloseFlushesPending(t *testing.T) {
	ch := make(chan *model.Message, 4)
	a := New(Options{QuietPeriod: 5 * time.Second}) // 静默窗口很长，不会自然到期
	a.OnComplete(func(_ context.Context, m *model.Message) { ch <- m })

	a.Add(context.Background(), mkGroupBatch(0, []string{"last", "msg"}))
	assertNoMore(t, ch, 100*time.Millisecond) // 未 Close 前不应触发
	a.Close()

	got := waitFor(t, ch, time.Second)
	if len(got.Receivers) != 2 {
		t.Fatalf("Close 冲刷的 Receivers = %v", got.Receivers)
	}
}

// TestDedupKeyFallbackTitle Mode=4 且无 ImMessageID 时按 Title 归组（VB6 兜底）。
func TestDedupKeyFallbackTitle(t *testing.T) {
	ch := make(chan *model.Message, 4)
	a := New(Options{QuietPeriod: 60 * time.Millisecond})
	a.OnComplete(func(_ context.Context, m *model.Message) { ch <- m })
	defer a.Close()

	m1 := &model.Message{Mode: 4, Title: "群A", Receivers: []string{"u1"}}
	m2 := &model.Message{Mode: 4, Title: "群A", Receivers: []string{"u2"}}
	a.Add(context.Background(), m1)
	a.Add(context.Background(), m2)

	got := waitFor(t, ch, time.Second)
	if len(got.Receivers) != 2 {
		t.Fatalf("Title 兜底归组失败，Receivers=%v", got.Receivers)
	}
}

// TestAttachmentsMerged 附件从后续批次补上并保留。
func TestAttachmentsMerged(t *testing.T) {
	ch := make(chan *model.Message, 4)
	a := New(Options{QuietPeriod: 60 * time.Millisecond})
	a.OnComplete(func(_ context.Context, m *model.Message) { ch <- m })
	defer a.Close()

	m1 := mkGroupBatch(0, []string{"a"})
	m2 := mkGroupBatch(1, []string{"b"})
	m2.Attachments = []model.Attachment{{FID: "FID-1", Name: "report.pdf", Size: 123}}
	a.Add(context.Background(), m1)
	a.Add(context.Background(), m2)

	got := waitFor(t, ch, time.Second)
	if len(got.Attachments) != 1 || got.Attachments[0].FID != "FID-1" {
		t.Fatalf("附件从后续批次补上失败: %+v", got.Attachments)
	}
}

// TestConcurrentAdd 并发 Add 不同消息不 panic，产出数量正确。
func TestConcurrentAdd(t *testing.T) {
	ch := make(chan *model.Message, 64)
	a := New(Options{QuietPeriod: 60 * time.Millisecond})
	a.OnComplete(func(_ context.Context, m *model.Message) { ch <- m })
	defer a.Close()

	const n = 20
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			m := mkGroupBatch(0, []string{fmt.Sprintf("u%d", i)})
			m.ImMessageID = fmt.Sprintf("imid-%d", i)
			a.Add(context.Background(), m)
		}(i)
	}
	wg.Wait()

	deadline := time.After(2 * time.Second)
	count := 0
	for count < n {
		select {
		case <-ch:
			count++
		case <-deadline:
			t.Fatalf("并发投递数量 = %d，期望 %d", count, n)
		}
	}
}
