//go:build windows

package filequeue

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	_ "modernc.org/sqlite"
)

// store 是组件自己的 SQLite 任务表。与消费层业务库完全隔离——不同文件、不同表。
// MaxOpenConns(1)：任务表写入密集但量小，单连接串行化可根除 SQLITE_BUSY，无需 busy_timeout 竞态处理。
type store struct {
	db *sql.DB
}

func openStore(path string) (*store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("filequeue: 打开任务库失败: %w", err)
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("filequeue: 连接任务库失败: %w", err)
	}
	s := &store{db: db}
	if err := s.init(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *store) init() error {
	const schema = `
CREATE TABLE IF NOT EXISTS tasks (
	id             INTEGER PRIMARY KEY AUTOINCREMENT,
	fid            TEXT NOT NULL UNIQUE,
	key            TEXT NOT NULL DEFAULT '',
	name           TEXT NOT NULL DEFAULT '',
	size           INTEGER NOT NULL DEFAULT 0,
	status         TEXT NOT NULL,
	attempts       INTEGER NOT NULL DEFAULT 0,
	last_error     TEXT NOT NULL DEFAULT '',
	lease_until    INTEGER NOT NULL DEFAULT 0,
	notified       INTEGER NOT NULL DEFAULT 0,
	local_path     TEXT NOT NULL DEFAULT '',
	md5            TEXT NOT NULL DEFAULT '',
	existed_on_disk INTEGER NOT NULL DEFAULT 0,
	review_count   INTEGER NOT NULL DEFAULT 0,
	created_at     INTEGER NOT NULL,
	updated_at     INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_tasks_status ON tasks(status);
CREATE INDEX IF NOT EXISTS idx_tasks_notify ON tasks(status, notified);
`
	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("filequeue: 建表失败: %w", err)
	}
	// 旧库迁移：review_count 列是后加的（failed 低频复核），老任务库没有。
	// SQLite 的 "duplicate column name" 是可预期的幂等错误，忽略之。
	if _, err := s.db.Exec(`ALTER TABLE tasks ADD COLUMN review_count INTEGER NOT NULL DEFAULT 0`); err != nil {
		if !strings.Contains(err.Error(), "duplicate column") {
			return fmt.Errorf("filequeue: 迁移 review_count 列失败: %w", err)
		}
	}
	return nil
}

func (s *store) close() error { return s.db.Close() }

// enqueue 幂等入队：同一 FID 只插一次（UNIQUE 冲突直接忽略）。
// 返回 inserted=true 表示新任务，false 表示已存在（含已完成）。
func (s *store) enqueue(t Task, now int64) (inserted bool, err error) {
	const q = `
INSERT INTO tasks(fid, key, name, size, status, created_at, updated_at)
VALUES(?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(fid) DO NOTHING`
	r, err := s.db.Exec(q, t.FID, t.Key, t.Name, t.Size, StatusPending, now, now)
	if err != nil {
		return false, fmt.Errorf("filequeue: 入队失败: %w", err)
	}
	n, err := r.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// taskRow 是一条任务在领取/重放时需要的字段。
type taskRow struct {
	ID        int64
	FID       string
	Key       string
	Name      string
	Size      int64
	Attempts  int
	LocalPath string
	MD5       string
	Existed   bool
	Status    string
	LastError string
}

// getByID 读取单条任务（含状态），供同步重试 RetryNow 使用。
func (s *store) getByID(id int64) (*taskRow, error) {
	row := s.db.QueryRow(`SELECT id, fid, key, name, size, attempts, status, last_error FROM tasks WHERE id = ?`, id)
	var t taskRow
	if err := row.Scan(&t.ID, &t.FID, &t.Key, &t.Name, &t.Size, &t.Attempts, &t.Status, &t.LastError); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("filequeue: 读取任务失败: %w", err)
	}
	return &t, nil
}

// claim 原子领取一条可处理任务，并把租约设为 now+leaseTTL、attempts+1。
// 可处理 = pending，或 processing 但租约已过期（上 worker 崩了）。
// 单条 UPDATE ... RETURNING 保证多 worker 并发不会重复领同一条。
func (s *store) claim(ctx context.Context, now, leaseUntil int64) (*taskRow, error) {
	const q = `
UPDATE tasks
SET status = 'processing', lease_until = ?, attempts = attempts + 1, updated_at = ?
WHERE id = (
	SELECT id FROM tasks
	WHERE (status = 'pending' AND lease_until <= ?) OR (status = 'processing' AND lease_until < ?)
	ORDER BY id LIMIT 1
)
RETURNING id, fid, key, name, size, attempts`
	row := s.db.QueryRowContext(ctx, q, leaseUntil, now, now, now)
	var t taskRow
	if err := row.Scan(&t.ID, &t.FID, &t.Key, &t.Name, &t.Size, &t.Attempts); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("filequeue: 领取任务失败: %w", err)
	}
	return &t, nil
}

// markDone 标记任务成功并写入结果；notified 重置为 0，由 deliver 回调后置 1。
func (s *store) markDone(id int64, r Result, now int64) error {
	const q = `
UPDATE tasks
SET status = ?, local_path = ?, md5 = ?, existed_on_disk = ?, notified = 0, last_error = '', updated_at = ?
WHERE id = ?`
	_, err := s.db.Exec(q, StatusDone, r.LocalPath, r.MD5, boolToInt(r.ExistedOnDisk), now, id)
	if err != nil {
		return fmt.Errorf("filequeue: 标记完成失败: %w", err)
	}
	return nil
}

// markFailed 标记失败：未超上限回 pending（带退避租约），超限置 failed 终态。
func (s *store) markFailed(id int64, attempts, maxAttempts int, nextTry int64, errText string, now int64) error {
	status := StatusPending
	if attempts >= maxAttempts {
		status = StatusFailed
	}
	const q = `
UPDATE tasks
SET status = ?, lease_until = ?, last_error = ?, updated_at = ?
WHERE id = ?`
	_, err := s.db.Exec(q, status, nextTry, errText, now, id)
	if err != nil {
		return fmt.Errorf("filequeue: 标记失败失败: %w", err)
	}
	return nil
}

// markNotified 标记完成回调已送达。
func (s *store) markNotified(id int64, now int64) error {
	const q = `UPDATE tasks SET notified = 1, updated_at = ? WHERE id = ?`
	_, err := s.db.Exec(q, now, id)
	if err != nil {
		return fmt.Errorf("filequeue: 标记通知失败: %w", err)
	}
	return nil
}

// pendingNotify 取出所有已完成但回调未送达的任务（崩溃重放用）。
// 带出 name/size：重放的 Result 也要自包含元数据，消费层回写 files.db 不依赖内存。
func (s *store) pendingNotify() ([]taskRow, error) {
	const q = `
SELECT id, fid, name, size, local_path, md5, existed_on_disk
FROM tasks
WHERE status = 'done' AND notified = 0
ORDER BY id`
	rows, err := s.db.Query(q)
	if err != nil {
		return nil, fmt.Errorf("filequeue: 查询待通知失败: %w", err)
	}
	defer rows.Close()
	var out []taskRow
	for rows.Next() {
		var t taskRow
		var existed int
		if err := rows.Scan(&t.ID, &t.FID, &t.Name, &t.Size, &t.LocalPath, &t.MD5, &existed); err != nil {
			return nil, err
		}
		t.Existed = existed != 0
		out = append(out, t)
	}
	return out, rows.Err()
}

// stats 汇总各状态计数。
func (s *store) stats() (Stats, error) {
	const q = `SELECT status, COUNT(*) FROM tasks GROUP BY status`
	rows, err := s.db.Query(q)
	if err != nil {
		return Stats{}, fmt.Errorf("filequeue: 统计失败: %w", err)
	}
	defer rows.Close()
	var out Stats
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return Stats{}, err
		}
		switch status {
		case StatusPending:
			out.Pending = n
		case StatusProcessing:
			out.Processing = n
		case StatusDone:
			out.Done = n
		case StatusFailed:
			out.Failed = n
		}
	}
	return out, rows.Err()
}

func (s *store) listFailed(limit int) ([]FailedTask, error) {
	rows, err := s.db.Query(`SELECT id, fid, key, name, size, attempts, last_error, updated_at FROM tasks WHERE status = ? ORDER BY updated_at DESC, id DESC LIMIT ?`, StatusFailed, limit)
	if err != nil {
		return nil, fmt.Errorf("filequeue: 查询失败任务: %w", err)
	}
	defer rows.Close()
	out := make([]FailedTask, 0)
	for rows.Next() {
		var t FailedTask
		if err := rows.Scan(&t.ID, &t.FID, &t.Key, &t.Name, &t.Size, &t.Attempts, &t.LastError, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *store) retryFailed(id, now int64) (bool, error) {
	res, err := s.db.Exec(`UPDATE tasks SET status = ?, attempts = 0, lease_until = 0, last_error = '', updated_at = ? WHERE id = ? AND status = ?`, StatusPending, now, id, StatusFailed)
	if err != nil {
		return false, fmt.Errorf("filequeue: 重试任务失败: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// requeueForReview 把满足条件的 failed 任务重新置为 pending，供低频复核使用。
// 条件：状态 failed + 创建时间未超过 maxAge + 复核次数未达上限。
// attempts 归零让任务重新走完整退避序列；review_count+1 记录本轮复核，防止无限循环。
// 返回本次重新入队的数量。
func (s *store) requeueForReview(now int64, maxAgeSec int64, maxCount int, leaseUntil int64) (int64, error) {
	const q = `
UPDATE tasks
SET status = ?, attempts = 0, lease_until = ?, review_count = review_count + 1, updated_at = ?
WHERE status = ? AND created_at > ? AND review_count < ?`
	res, err := s.db.Exec(q, StatusPending, leaseUntil, now, StatusFailed, now-maxAgeSec, maxCount)
	if err != nil {
		return 0, fmt.Errorf("filequeue: failed 复核重新入队失败: %w", err)
	}
	return res.RowsAffected()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
