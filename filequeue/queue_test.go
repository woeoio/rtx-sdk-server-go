//go:build windows

package filequeue

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/woeoio/rtx-sdk-server-go/filefetch"
	"github.com/woeoio/rtx-sdk-server-go/model"
)

// fakeFetcher 是可控的假取件器：按 FID 返回成功或失败，并记录调用次数。
type fakeFetcher struct {
	mu      sync.Mutex
	calls   map[string]int
	failFor map[string]bool
	md5For  string
	delay   time.Duration
}

func newFakeFetcher() *fakeFetcher {
	return &fakeFetcher{calls: map[string]int{}, failFor: map[string]bool{}, md5For: "abc123"}
}

func (f *fakeFetcher) Fetch(a model.Attachment, destDir string) (filefetch.Result, error) {
	f.mu.Lock()
	f.calls[a.FID]++
	fail := f.failFor[a.FID]
	f.mu.Unlock()
	if f.delay > 0 {
		time.Sleep(f.delay)
	}
	if fail {
		return filefetch.Result{}, errors.New("simulated fetch failure")
	}
	return filefetch.Result{
		FID:           a.FID,
		LocalPath:     filepath.Join(destDir, f.md5For+".dat"),
		MD5:           f.md5For,
		ExistedOnDisk: false,
	}, nil
}

func (f *fakeFetcher) FetchTo(a model.Attachment, destPath string) (filefetch.Result, error) {
	return f.Fetch(a, destPath)
}

func (f *fakeFetcher) callCount(fid string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[fid]
}

func testOptions() Options {
	return Options{
		Workers:     2,
		PollEvery:   5 * time.Millisecond,
		LeaseTTL:    time.Minute,
		MaxAttempts: 3,
		RetryBase:   10 * time.Millisecond,
	}
}

func TestEnqueueIdempotent(t *testing.T) {
	s, err := openStore(filepath.Join(t.TempDir(), "q.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	now := time.Now().Unix()
	task := Task{FID: "FID-1", Name: "a.txt", Size: 3}

	ins1, err := s.enqueue(task, now)
	if err != nil || !ins1 {
		t.Fatalf("首次入队 inserted=%v err=%v", ins1, err)
	}
	ins2, err := s.enqueue(task, now)
	if err != nil || ins2 {
		t.Fatalf("重复入队应幂等 inserted=%v err=%v", ins2, err)
	}
	st, err := s.stats()
	if err != nil {
		t.Fatal(err)
	}
	if st.Pending != 1 {
		t.Fatalf("pending = %d, want 1", st.Pending)
	}
}

func TestRunProcessesAndNotifies(t *testing.T) {
	fetcher := newFakeFetcher()
	q, err := Open(filepath.Join(t.TempDir(), "q.db"), fetcher, testOptions())
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()

	results := make(chan Result, 4)
	q.OnComplete(func(r Result) { results <- r })

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- q.Run(ctx) }()

	for i := 1; i <= 3; i++ {
		if err := q.Enqueue(Task{FID: string(rune('A' + i)), Name: "x.dat", Size: 1}); err != nil {
			t.Fatal(err)
		}
	}

	seen := map[string]bool{}
	deadline := time.After(2 * time.Second)
	for len(seen) < 3 {
		select {
		case r := <-results:
			if r.FID == "" || r.MD5 != fetcher.md5For {
				t.Fatalf("结果字段异常: %+v", r)
			}
			// P0-1 回归：回调须带回 task 持久化的附件元数据，消费层据此回写 files.db。
			if r.Name != "x.dat" || r.Size != 1 {
				t.Fatalf("回调未带回 Name/Size: %+v", r)
			}
			seen[r.FID] = true
		case <-deadline:
			t.Fatalf("超时，仅收到 %d 个回调", len(seen))
		}
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run 未在 ctx 取消后返回")
	}

	st, err := q.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if st.Done != 3 {
		t.Fatalf("done = %d, want 3", st.Done)
	}
}

func TestFailedTaskRetriesThenFails(t *testing.T) {
	fetcher := newFakeFetcher()
	fid := "BAD-1"
	fetcher.failFor[fid] = true
	q, err := Open(filepath.Join(t.TempDir(), "q.db"), fetcher, testOptions())
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	if err := q.Enqueue(Task{FID: fid}); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- q.Run(ctx) }()

	deadline := time.Now().Add(2 * time.Second)
	for {
		st, err := q.Stats()
		if err != nil {
			t.Fatal(err)
		}
		if st.Failed == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("失败任务未进入终态: %+v", st)
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
	if got := fetcher.callCount(fid); got != 3 {
		t.Fatalf("Fetch 调用次数 = %d, want 3（MaxAttempts）", got)
	}
}

func TestRetryBackoffExplicitSequence(t *testing.T) {
	// 显式序列：前几次快速重试，最后一次拉长（真机 RTX 服务端 .dat 落盘晚约 3min）。
	opts := DefaultOptions()
	opts.MaxAttempts = 5
	opts.RetryDelays = []time.Duration{30 * time.Second, 90 * time.Second, 60 * time.Second, 27 * time.Minute}
	q := &Queue{opts: opts.withDefaults()}

	cases := []struct {
		attempts int
		want     time.Duration
	}{
		{1, 30 * time.Second},
		{2, 90 * time.Second},
		{3, 60 * time.Second},
		{4, 27 * time.Minute},
		{5, 27 * time.Minute}, // 超出序列复用最后一个
	}
	for _, tc := range cases {
		if got := q.retryBackoff(tc.attempts); got != tc.want {
			t.Fatalf("retryBackoff(%d) = %v, want %v", tc.attempts, got, tc.want)
		}
	}
}

func TestRetryBackoffFallbackExponential(t *testing.T) {
	// 未配显式序列时保持旧指数退避，向后兼容。
	opts := DefaultOptions()
	opts.RetryBase = time.Second
	q := &Queue{opts: opts.withDefaults()}
	cases := []struct {
		attempts int
		want     time.Duration
	}{
		{1, time.Second},
		{2, 2 * time.Second},
		{3, 4 * time.Second},
	}
	for _, tc := range cases {
		if got := q.retryBackoff(tc.attempts); got != tc.want {
			t.Fatalf("retryBackoff(%d) = %v, want %v", tc.attempts, got, tc.want)
		}
	}
}

func TestCrashRecoveryRequeuesStaleProcessing(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "q.db")
	s, err := openStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = s.enqueue(Task{FID: "STALE-1"}, time.Now().Unix())
	// 模拟进程崩在处理途中：status=processing 且租约已过期。
	stale := time.Now().Add(-time.Hour).Unix()
	if _, err := s.db.Exec(
		`UPDATE tasks SET status = ?, lease_until = ? WHERE fid = ?`,
		StatusProcessing, stale, "STALE-1",
	); err != nil {
		t.Fatal(err)
	}
	if err := s.close(); err != nil {
		t.Fatal(err)
	}

	// 重新 Open 应把过期 processing 退回 pending，随后 worker 正常取件。
	fetcher := newFakeFetcher()
	q, err := Open(dbPath, fetcher, testOptions())
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	st, err := q.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if st.Pending != 1 {
		t.Fatalf("恢复后 pending = %d, want 1", st.Pending)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- q.Run(ctx) }()
	deadline := time.Now().Add(2 * time.Second)
	for {
		st, _ := q.Stats()
		if st.Done == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("恢复任务未被处理: %+v", st)
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
}

func TestReplayUndeliveredNotification(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "q.db")
	s, err := openStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	_, _ = s.enqueue(Task{FID: "DONE-1", Name: "replay.pdf", Size: 77}, now)
	// 模拟"文件已取、回调未送达"的崩溃现场。
	if err := s.markDone(1, Result{FID: "DONE-1", LocalPath: "/tmp/x.dat", MD5: "z"}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.close(); err != nil {
		t.Fatal(err)
	}

	fetcher := newFakeFetcher()
	q, err := Open(dbPath, fetcher, testOptions())
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()

	replayed := make(chan Result, 2)
	q.OnComplete(func(r Result) { replayed <- r })
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- q.Run(ctx) }()

	select {
	case r := <-replayed:
		// P0-1 回归：崩溃重放路径也要带出 task 持久化的 Name/Size。
		if r.FID != "DONE-1" || r.MD5 != "z" || r.Name != "replay.pdf" || r.Size != 77 {
			t.Fatalf("重放结果不符（含 Name/Size）: %+v", r)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("未重放完成回调")
	}

	// 重放只应发生一次：notified 已落库。
	select {
	case r := <-replayed:
		t.Fatalf("回调被重复重放: %+v", r)
	case <-time.After(100 * time.Millisecond):
	}
	cancel()
	<-done
}

func TestEnqueueRejectsEmptyFID(t *testing.T) {
	q, err := Open(filepath.Join(t.TempDir(), "q.db"), newFakeFetcher(), testOptions())
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	if err := q.Enqueue(Task{}); !errors.Is(err, ErrInvalidTask) {
		t.Fatalf("空 FID 应返回 ErrInvalidTask, got %v", err)
	}
}

// TestRetryNowSuccess 验证同步重试：直接取件、回调、回写 done，立即返回 Result。
func TestRetryNowSuccess(t *testing.T) {
	s, err := openStore(filepath.Join(t.TempDir(), "q.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	now := time.Now().Unix()
	s.enqueue(Task{FID: "f1", Name: "a.pdf", Size: 10}, now)
	s.markFailed(1, 3, 3, now, "物理文件未落盘", now)

	ff := newFakeFetcher()
	notified := make(chan Result, 1)
	q := &Queue{store: s, fetcher: ff, opts: DefaultOptions()}
	q.OnComplete(func(r Result) { notified <- r })

	r, err := q.RetryNow(1)
	if err != nil {
		t.Fatalf("RetryNow 成功路径返回错误: %v", err)
	}
	if r.FID != "f1" || r.MD5 != "abc123" {
		t.Fatalf("Result=%+v", r)
	}
	if ff.calls["f1"] != 1 {
		t.Fatalf("期望同步取件 1 次，实际 %d", ff.calls["f1"])
	}
	select {
	case nr := <-notified:
		if nr.FID != "f1" {
			t.Fatalf("回调 Result FID=%s", nr.FID)
		}
	default:
		t.Fatal("同步重试成功应投递 OnComplete 回调")
	}
	task, _ := s.getByID(1)
	if task.Status != StatusDone {
		t.Fatalf("任务状态=%s 期望 done", task.Status)
	}
}

// TestRetryNowFailure 验证同步取件失败时把新错误写回 last_error 且保持 failed。
func TestRetryNowFailure(t *testing.T) {
	s, err := openStore(filepath.Join(t.TempDir(), "q.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	now := time.Now().Unix()
	s.enqueue(Task{FID: "f2", Name: "b.pdf"}, now)
	s.markFailed(1, 3, 3, now, "旧错误", now)

	ff := newFakeFetcher()
	ff.failFor["f2"] = true
	q := &Queue{store: s, fetcher: ff, opts: DefaultOptions()}
	if _, err := q.RetryNow(1); err == nil {
		t.Fatal("同步取件失败应返回错误")
	}
	task, _ := s.getByID(1)
	if task.Status != StatusFailed {
		t.Fatalf("失败后状态=%s 期望 failed", task.Status)
	}
	if task.LastError == "" || task.LastError == "旧错误" {
		t.Fatalf("last_error 应刷新为新错误，实际 %q", task.LastError)
	}
}

// TestRetryNowRejectsNonFailed 验证非失败任务不可同步重试。
func TestRetryNowRejectsNonFailed(t *testing.T) {
	s, err := openStore(filepath.Join(t.TempDir(), "q.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	s.enqueue(Task{FID: "f3"}, time.Now().Unix()) // 默认 pending
	q := &Queue{store: s, fetcher: newFakeFetcher(), opts: DefaultOptions()}
	if _, err := q.RetryNow(1); err == nil {
		t.Fatal("pending 任务不应允许同步重试")
	}
	if _, err := q.RetryNow(999); err == nil {
		t.Fatal("不存在的任务应返回错误")
	}
}
