//go:build windows

package filequeue

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/woeoio/rtx-sdk-server-go/filefetch"
	"github.com/woeoio/rtx-sdk-server-go/model"
)

// OnComplete 是取件成功后的完成回调。参数自包含 FID，消费层据此批量回写。
// 注意：at-least-once——进程可能在回调发出后、notified 落库前崩溃，重启会重放。
// 消费层必须按 FID 幂等回写（INSERT ... ON CONFLICT），不要假定只调一次。
type OnComplete func(Result)

// Queue 是编排组件门面。线程安全：Enqueue/Stats/OnComplete 可从任意 goroutine 调用。
type Queue struct {
	store   *store
	fetcher filefetch.Fetcher
	opts    Options

	mu     sync.RWMutex
	onDone OnComplete
	closed bool
	wg     sync.WaitGroup
}

// Open 打开（或新建）任务库并做崩溃恢复。
//   - dbPath：组件自己的 SQLite 文件路径，如 "data/filequeue.db"；
//   - fetcher：由消费层用 filefetch.New 构造并传入（本组件不决定安装目录/落盘根）。
func Open(dbPath string, fetcher filefetch.Fetcher, opts Options) (*Queue, error) {
	if fetcher == nil {
		return nil, errors.New("filequeue: fetcher 不能为空")
	}
	s, err := openStore(dbPath)
	if err != nil {
		return nil, err
	}
	q := &Queue{store: s, fetcher: fetcher, opts: opts.withDefaults()}
	// 崩溃恢复：处理中但租约过期的任务退回 pending，下一轮 worker 会重新领取。
	now := time.Now().Unix()
	if _, err := s.db.Exec(
		`UPDATE tasks SET status = ?, lease_until = 0, updated_at = ?
		 WHERE status = ? AND lease_until > 0 AND lease_until < ?`,
		StatusPending, now, StatusProcessing, now,
	); err != nil {
		_ = s.close()
		return nil, fmt.Errorf("filequeue: 崩溃恢复失败: %w", err)
	}
	return q, nil
}

// OnComplete 注册完成回调（应在 Run 前设置）。
func (q *Queue) OnComplete(cb OnComplete) {
	q.mu.Lock()
	q.onDone = cb
	q.mu.Unlock()
}

// Enqueue 提交取件任务，按 FID 幂等。消费层在 OnMessage 回调里调用，开销只有一次 INSERT。
func (q *Queue) Enqueue(t Task) error {
	if t.FID == "" {
		return ErrInvalidTask
	}
	q.mu.RLock()
	closed := q.closed
	q.mu.RUnlock()
	if closed {
		return errors.New("filequeue: Queue 已关闭")
	}
	_, err := q.store.enqueue(t, time.Now().Unix())
	return err
}

// Run 启动 worker 池并阻塞，直到 ctx 取消。
// 启动时先重放"已完成但未通知"的任务，保证崩溃后回调不丢。
func (q *Queue) Run(ctx context.Context) error {
	if err := q.replayNotifications(); err != nil {
		return err
	}
	q.mu.RLock()
	workers := q.opts.Workers
	q.mu.RUnlock()
	for i := 0; i < workers; i++ {
		q.wg.Add(1)
		go q.worker(ctx)
	}
	// failed 低频复核协程：默认每小时把符合条件（未超龄、未超次数）的 failed
	// 任务重新入队，覆盖"文件晚于退避窗口才落盘"的场景。ReviewFailedEvery<0 关闭。
	q.mu.RLock()
	reviewEvery := q.opts.ReviewFailedEvery
	q.mu.RUnlock()
	if reviewEvery > 0 {
		q.wg.Add(1)
		go q.reviewLoop(ctx, reviewEvery)
	}
	<-ctx.Done()
	q.wg.Wait()
	return nil
}

// reviewLoop 定时调用 ReviewFailedNow，随 ctx 退出。
func (q *Queue) reviewLoop(ctx context.Context, every time.Duration) {
	defer q.wg.Done()
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if n, err := q.ReviewFailedNow(); err != nil {
				q.logf("filequeue: failed 复核失败: %v", err)
			} else if n > 0 {
				q.logf("filequeue: failed 复核重新入队 %d 条", n)
			}
		}
	}
}

// ReviewFailedNow 立即执行一次 failed 复核（导出供管理页手动触发与单测）。
// 返回重新入队数量。参数来自 Options 的 ReviewFailedMaxAge/MaxCount。
func (q *Queue) ReviewFailedNow() (int64, error) {
	q.mu.RLock()
	closed := q.closed
	maxAge := q.opts.ReviewFailedMaxAge
	maxCount := q.opts.ReviewFailedMaxCount
	q.mu.RUnlock()
	if closed {
		return 0, errors.New("filequeue: Queue 已关闭")
	}
	if maxAge <= 0 {
		maxAge = 24 * time.Hour
	}
	if maxCount <= 0 {
		maxCount = 24
	}
	now := time.Now().Unix()
	return q.store.requeueForReview(now, int64(maxAge.Seconds()), maxCount, now)
}

// worker 循环领取并处理任务，直到 ctx 取消。
func (q *Queue) worker(ctx context.Context) {
	defer q.wg.Done()
	ticker := time.NewTicker(q.opts.PollEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		now := time.Now()
		t, err := q.store.claim(ctx, now.Unix(), now.Add(q.opts.LeaseTTL).Unix())
		if err != nil {
			// context 取消期间的查询错误直接退出，避免刷屏。
			if ctx.Err() != nil {
				return
			}
			q.logf("filequeue: 领取任务失败: %v", err)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			continue
		}
		if t == nil {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			continue
		}
		q.process(ctx, t)
	}
}

// process 执行一次取件：调用 filefetch.Fetch，按结果落库并投递回调。
func (q *Queue) process(ctx context.Context, t *taskRow) {
	if ctx.Err() != nil {
		return
	}
	a := model.Attachment{FID: t.FID, Key: t.Key, Name: t.Name, Size: t.Size}
	fr, err := q.fetcher.Fetch(a, "")
	now := time.Now()

	if err != nil {
		attempts := t.Attempts
		backoff := q.retryBackoff(attempts)
		nextTry := now.Add(backoff).Unix()
		if dbErr := q.store.markFailed(t.ID, attempts, q.opts.MaxAttempts, nextTry, err.Error(), now.Unix()); dbErr != nil {
			q.logf("filequeue: 标记失败失败 fid=%s: %v", t.FID, dbErr)
		}
		return
	}

	r := Result{FID: fr.FID, Name: t.Name, Size: t.Size, LocalPath: fr.LocalPath, MD5: fr.MD5, ExistedOnDisk: fr.ExistedOnDisk}
	if dbErr := q.store.markDone(t.ID, r, now.Unix()); dbErr != nil {
		q.logf("filequeue: 标记完成失败 fid=%s: %v", t.FID, dbErr)
		return
	}
	q.deliver(t.ID, r)
}

// deliver 投递完成回调并标记 notified。无回调时也标记，避免重放空转。
func (q *Queue) deliver(id int64, r Result) {
	q.mu.RLock()
	cb := q.onDone
	q.mu.RUnlock()
	if cb != nil {
		// 回调是消费层代码，panic 不应拖垮 worker；标记 notified 后置，保证异常可重放。
		func() {
			defer func() {
				if v := recover(); v != nil {
					q.logf("filequeue: OnComplete panic fid=%s: %v", r.FID, v)
				}
			}()
			cb(r)
		}()
	}
	if err := q.store.markNotified(id, time.Now().Unix()); err != nil {
		q.logf("filequeue: 标记通知失败 fid=%s: %v", r.FID, err)
	}
}

// replayNotifications 重放崩溃前未送达的完成回调。
func (q *Queue) replayNotifications() error {
	rows, err := q.store.pendingNotify()
	if err != nil {
		return err
	}
	for _, t := range rows {
		q.deliver(t.ID, Result{
			FID:           t.FID,
			Name:          t.Name,
			Size:          t.Size,
			LocalPath:     t.LocalPath,
			MD5:           t.MD5,
			ExistedOnDisk: t.Existed,
		})
	}
	return nil
}

// Stats 返回各状态计数。
func (q *Queue) Stats() (Stats, error) {
	return q.store.stats()
}

// ListFailed 返回终态失败任务，供管理页展示与手动重试。
func (q *Queue) ListFailed(limit int) ([]FailedTask, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	return q.store.listFailed(limit)
}

// RetryFailed 将一条终态失败任务重新置为 pending；已处理中/成功任务不可重试。
func (q *Queue) RetryFailed(id int64) (bool, error) {
	if id <= 0 {
		return false, ErrInvalidTask
	}
	return q.store.retryFailed(id, time.Now().Unix())
}

// RetryNow 同步重试一条终态失败任务：立即执行一次取件，不走 worker 队列/退避，
// 成功则回写任务为 done 并投递 OnComplete 回调，返回 Result 供调用方即时回写文件信息；
// 失败则把新错误写回 last_error，保持 failed 终态，返回错误。
// 与 RetryFailed 的区别：RetryFailed 只重置状态等后台 worker 异步处理，
// RetryNow 用于"点击重试立即看到结果"的交互场景，调用者需自行处理阻塞耗时。
func (q *Queue) RetryNow(id int64) (Result, error) {
	if id <= 0 {
		return Result{}, ErrInvalidTask
	}
	t, err := q.store.getByID(id)
	if err != nil {
		return Result{}, err
	}
	if t == nil {
		return Result{}, fmt.Errorf("filequeue: 任务 %d 不存在", id)
	}
	if t.Status != StatusFailed {
		return Result{}, fmt.Errorf("filequeue: 任务 %d 状态为 %s，仅失败任务可同步重试", id, t.Status)
	}
	a := model.Attachment{FID: t.FID, Key: t.Key, Name: t.Name, Size: t.Size}
	fr, err := q.fetcher.Fetch(a, "")
	now := time.Now().Unix()
	if err != nil {
		// 保持 failed 终态，仅刷新错误信息；attempts 不再累加（同步重试是人工补救）。
		if dbErr := q.store.markFailed(t.ID, maxAttemptsForceTerminal(q.opts.MaxAttempts), q.opts.MaxAttempts, now, err.Error(), now); dbErr != nil {
			q.logf("filequeue: 同步重试错误回写失败 fid=%s: %v", t.FID, dbErr)
		}
		return Result{}, err
	}
	r := Result{FID: fr.FID, Name: t.Name, Size: t.Size, LocalPath: fr.LocalPath, MD5: fr.MD5, ExistedOnDisk: fr.ExistedOnDisk}
	if dbErr := q.store.markDone(t.ID, r, now); dbErr != nil {
		return Result{}, dbErr
	}
	q.deliver(t.ID, r)
	return r, nil
}

// maxAttemptsForceTerminal 返回保证 >= maxAttempts 的值，使 markFailed 把任务置为 failed 终态。
func maxAttemptsForceTerminal(maxAttempts int) int {
	if maxAttempts <= 0 {
		return 1
	}
	return maxAttempts
}

// Close 关闭任务库。应在 Run 返回后调用。
func (q *Queue) Close() error {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return nil
	}
	q.closed = true
	q.mu.Unlock()
	return q.store.close()
}

func (q *Queue) logf(format string, args ...any) {
	// 组件不强制日志实现；标准库兜底输出到 stderr，消费层可通过进程日志采集。
	fmt.Printf(format+"\n", args...)
}

// retryBackoff 计算第 attempts 次失败后的重试等待。
// attempts 从 1 起（claim 时 +1）；显式序列 RetryDelays[n-1]，超出复用最后一个。
// 未配置序列时保持旧的指数退避，兼容既有调用方。
func (q *Queue) retryBackoff(attempts int) time.Duration {
	d := q.opts.RetryDelays
	if len(d) > 0 {
		i := attempts - 1
		if i < 0 {
			i = 0
		}
		if i >= len(d) {
			i = len(d) - 1
		}
		if d[i] > 0 {
			return d[i]
		}
	}
	return q.opts.RetryBase * time.Duration(1<<uint(min(attempts-1, 30)))
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
