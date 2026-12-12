//go:build windows

package filequeue

import (
	"errors"
	"time"
)

// 任务状态。done/failed 是终态；pending/processing 可被 worker 领取或恢复。
const (
	StatusPending    = "pending"
	StatusProcessing = "processing"
	StatusDone       = "done"
	StatusFailed     = "failed"
)

// Task 是一次取件任务的输入（消费层只需填 FID，其余可选）。
// 字段与 model.Attachment 对齐，但本包不直接依赖 model——通过 filefetch.Fetcher 间接使用。
type Task struct {
	FID  string // 必填，UUID v4 文件 ID；同一 FID 幂等
	Key  string // 可选，回退 filemon.DownloadFile 用，本组件透传不消费
	Name string // 原始文件名，决定落盘扩展名
	Size int64  // FileSize，落盘前弱校验
}

// Result 是任务成功的产出，字段与 filefetch.Result 一一对应。
// FID 回显输入，供消费层按 FID 批量回写，链路自包含（见 docs/04 §6.2）。
type Result struct {
	FID           string
	LocalPath     string
	MD5           string
	ExistedOnDisk bool
}

// Options 是 Queue 的调优参数；零值取 DefaultOptions。
type Options struct {
	Workers     int           // worker 数，默认 4
	PollEvery   time.Duration // 无任务时的轮询间隔，默认 200ms
	LeaseTTL    time.Duration // 领取租约，默认 5min（须大于单次 Fetch 最坏耗时）
	MaxAttempts int           // 失败重试上限（含首次），默认 3
	RetryBase   time.Duration // 重试退避基数，默认 1s（指数）
	// RetryDelays 显式退避序列：第 n 次失败后等待 RetryDelays[n-1] 再重试。
	// 非空时优先使用（可表达"前几次快、最后一次拉长"的分布），长度不足时最后一次复用；
	// 为空则回退旧的指数退避 RetryBase*2^(n-1)（向后兼容）。
	RetryDelays []time.Duration
}

// DefaultOptions 返回带默认值的配置。
func DefaultOptions() Options {
	return Options{
		Workers:     4,
		PollEvery:   200 * time.Millisecond,
		LeaseTTL:    5 * time.Minute,
		MaxAttempts: 3,
		RetryBase:   time.Second,
	}
}

func (o Options) withDefaults() Options {
	d := DefaultOptions()
	if o.Workers > 0 {
		d.Workers = o.Workers
	}
	if o.PollEvery > 0 {
		d.PollEvery = o.PollEvery
	}
	if o.LeaseTTL > 0 {
		d.LeaseTTL = o.LeaseTTL
	}
	if o.MaxAttempts > 0 {
		d.MaxAttempts = o.MaxAttempts
	}
	if o.RetryBase > 0 {
		d.RetryBase = o.RetryBase
	}
	if len(o.RetryDelays) > 0 {
		d.RetryDelays = o.RetryDelays
	}
	return d
}

// Stats 是各状态的任务计数，供消费层展示运行状态。
type Stats struct {
	Pending    int
	Processing int
	Done       int
	Failed     int
}

// FailedTask 是终态失败任务的管理视图。
type FailedTask struct {
	ID        int64  `json:"id"`
	FID       string `json:"fid"`
	Key       string `json:"key"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	Attempts  int    `json:"attempts"`
	LastError string `json:"last_error"`
	UpdatedAt int64  `json:"updated_at"`
}

// ErrInvalidTask 表示 Task 缺少必填字段。
var ErrInvalidTask = errors.New("filequeue: Task.FID 不能为空")
