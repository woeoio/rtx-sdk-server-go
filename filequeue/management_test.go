//go:build windows

package filequeue

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestListAndRetryFailed(t *testing.T) {
	s, err := openStore(filepath.Join(t.TempDir(), "q.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	now := time.Now().Unix()
	if _, err := s.enqueue(Task{FID: "f1", Name: "a.pdf"}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.markFailed(1, 3, 3, now, "文件不存在", now); err != nil {
		t.Fatal(err)
	}
	q := &Queue{store: s}
	tasks, err := q.ListFailed(20)
	if err != nil || len(tasks) != 1 || tasks[0].FID != "f1" || tasks[0].LastError != "文件不存在" {
		t.Fatalf("tasks=%+v err=%v", tasks, err)
	}
	if ok, err := q.RetryFailed(1); err != nil || !ok {
		t.Fatalf("retry=%v err=%v", ok, err)
	}
	if ok, err := q.RetryFailed(1); err != nil || ok {
		t.Fatalf("pending 任务不应重复重试: %v %v", ok, err)
	}
	stats, _ := q.Stats()
	if stats.Pending != 1 || stats.Failed != 0 {
		t.Fatalf("stats=%+v", stats)
	}
}

func TestPendingBackoffIsHonored(t *testing.T) {
	s, err := openStore(filepath.Join(t.TempDir(), "q.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	now := time.Now().Unix()
	s.enqueue(Task{FID: "f1"}, now)
	if err := s.markFailed(1, 1, 3, now+60, "临时错误", now); err != nil {
		t.Fatal(err)
	}
	task, err := s.claim(context.Background(), now, now+30)
	if err != nil || task != nil {
		t.Fatalf("退避期间不应领取: task=%+v err=%v", task, err)
	}
}
