//go:build windows

package filequeue

import (
	"path/filepath"
	"testing"
	"time"
)

// setupFailedTask 造一条 failed 任务，可指定创建时间（用于测试 maxAge）。
func setupFailedTask(t *testing.T, dbPath, fid string, createdAt int64) *store {
	t.Helper()
	s, err := openStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.close() })
	_, _ = s.enqueue(Task{FID: fid, Name: "late.dat", Size: 10}, createdAt)
	// markFailed: attempts>=maxAttempts → failed 终态。
	if err := s.markFailed(1, 10, 10, createdAt, "late file", createdAt); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestReviewFailedRequeues(t *testing.T) {
	now := time.Now().Unix()
	s := setupFailedTask(t, filepath.Join(t.TempDir(), "q.db"), "LATE-1", now-60)

	// 默认 maxAge=24h、maxCount=24，刚创建 60s 的任务应被重新入队。
	n, err := s.requeueForReview(now, int64((24 * time.Hour).Seconds()), 24, now)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("复核应重新入队 1 条，得到 %d", n)
	}
	row, err := s.getByID(1)
	if err != nil || row == nil {
		t.Fatalf("读取任务失败: %v", err)
	}
	if row.Status != StatusPending {
		t.Fatalf("复核后状态应为 pending，得到 %s", row.Status)
	}
	if row.Attempts != 0 {
		t.Fatalf("复核应重置 attempts=0，得到 %d", row.Attempts)
	}
	// review_count 已 +1（从 taskRow 不直接读，用 SQL 查）。
	var rc int
	if err := s.db.QueryRow(`SELECT review_count FROM tasks WHERE id=1`).Scan(&rc); err != nil {
		t.Fatal(err)
	}
	if rc != 1 {
		t.Fatalf("review_count 应为 1，得到 %d", rc)
	}
}

func TestReviewFailedRespectsMaxCount(t *testing.T) {
	now := time.Now().Unix()
	s := setupFailedTask(t, filepath.Join(t.TempDir(), "q.db"), "LATE-2", now-60)
	// 先手动把 review_count 顶到上限。
	if _, err := s.db.Exec(`UPDATE tasks SET review_count = 24 WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	n, err := s.requeueForReview(now, int64((24 * time.Hour).Seconds()), 24, now)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("已达最大复核次数，不应再入队，得到 %d", n)
	}
}

func TestReviewFailedRespectsMaxAge(t *testing.T) {
	now := time.Now().Unix()
	// 创建于 48 小时前，超过 24h 最大年龄。
	s := setupFailedTask(t, filepath.Join(t.TempDir(), "q.db"), "OLD-1", now-int64((48*time.Hour).Seconds()))
	n, err := s.requeueForReview(now, int64((24 * time.Hour).Seconds()), 24, now)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("超过最大年龄的任务不应复核，得到 %d", n)
	}
}

func TestReviewFailedOnlyTouchesFailed(t *testing.T) {
	now := time.Now().Unix()
	s, err := openStore(filepath.Join(t.TempDir(), "q.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	// 一条 pending、一条 done，均不应被复核动到。
	_, _ = s.enqueue(Task{FID: "PENDING-1"}, now-60)
	_, _ = s.enqueue(Task{FID: "DONE-1"}, now-60)
	_ = s.markDone(2, Result{FID: "DONE-1", MD5: "x", LocalPath: "/x"}, now)
	n, err := s.requeueForReview(now, int64((24 * time.Hour).Seconds()), 24, now)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("非 failed 任务不应被复核，得到 %d", n)
	}
}
