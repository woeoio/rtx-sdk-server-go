package aggregate

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/woeoio/rtx-sdk-server-go/model"
)

// Options 是聚合器配置。
type Options struct {
	// QuietPeriod 静默窗口：某条消息最后一批到达后，等待多久没有新批次就判定"齐了"，
	// 触发一次 OnComplete。默认 200ms。RTX 同一消息的批次在毫秒级内连续投递，
	// 200ms 足够覆盖；如需更宽松可调大。设为 0 使用默认值。
	QuietPeriod time.Duration

	// FlushOnNewKey 开启 VB6 式零延迟：收到不同 DedupKey 的消息时，立即冲刷上一条
	// 仍在静默等待的消息。默认 false——若两条不同消息交错到达（A1 B1 A2 B2），
	// 会导致 A/B 各触发两次，破坏"每消息一次"语义。仅在消息严格串行时开启。
	FlushOnNewKey bool

	// MaxReceivers 单条完整消息允许合并的最大接收人数，0 表示不限（防御性上限）。
	MaxReceivers int

	// Logf 可选日志回调。
	Logf func(string, ...any)
}

// OnComplete 是完整消息回调（事件 2）：每条消息（跨所有批次）只调用一次，
// 携带合并后的全量接收人。回调在独立 goroutine 执行，可安全做入库等耗时操作。
type OnComplete func(ctx context.Context, m *model.Message)

// Aggregator 把"每批一条"的原始消息聚合成"每消息一条完整事件"。
// 线程安全：Add / OnComplete / FlushKey / Close 可从任意 goroutine 调用。
type Aggregator struct {
	mu      sync.Mutex
	opts    Options
	cb      OnComplete
	logf    func(string, ...any)
	pending map[string]*pendingMsg // key = DedupKey()，一条消息一个聚合窗口
	lastKey string                 // 最近一次 Add 的 key（FlushOnNewKey 用）
	closed  bool
}

type pendingMsg struct {
	base      *model.Message      // 第一批副本：正文/附件/Sender/Key 等取它
	ctx       context.Context     // 最近一批的上下文，回调时透传
	receivers map[string]struct{} // 合并去重后的全量接收人
	timer     *time.Timer
	gen       uint64 // 代数：每次批次到达自增，防止旧计时器误冲刷新窗口
}

// New 创建聚合器。
func New(opts Options) *Aggregator {
	if opts.QuietPeriod <= 0 {
		opts.QuietPeriod = 200 * time.Millisecond
	}
	logf := opts.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &Aggregator{
		opts:    opts,
		logf:    logf,
		pending: make(map[string]*pendingMsg),
	}
}

// OnComplete 注册完整消息回调（应在投递消息前设置）。
func (a *Aggregator) OnComplete(cb OnComplete) {
	a.mu.Lock()
	a.cb = cb
	a.mu.Unlock()
}

// Add 喂入一条原始批次消息（与 app.OnMessage 事件 1 收到的是同一份）。
// 同一条消息的多批按 DedupKey() 归组；新批到达会重置静默计时器并合并接收人。
func (a *Aggregator) Add(ctx context.Context, m *model.Message) {
	if m == nil {
		return
	}
	key := m.DedupKey()
	if key == "" {
		// 无任何去重字段的畸形消息：无法归组，直接单独投递，避免被合并进别的消息。
		a.deliverOne(ctx, m)
		return
	}

	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return
	}
	p := a.pending[key]
	if p == nil {
		cp := *m
		cp.Receivers = append([]string(nil), m.Receivers...)
		cp.DisGroupRecv = append([]string(nil), m.DisGroupRecv...)
		cp.Attachments = append([]model.Attachment(nil), m.Attachments...)
		p = &pendingMsg{
			base:      &cp,
			ctx:       ctx,
			receivers: make(map[string]struct{}),
		}
		a.pending[key] = p
	}
	// 合并接收人：SDK 的 Receivers 是权威字段（当批约 25 人），DisGroupRecv 一并纳入。
	for _, r := range m.Receivers {
		p.receivers[r] = struct{}{}
	}
	for _, r := range m.DisGroupRecv {
		p.receivers[r] = struct{}{}
	}
	// 附件：首批为空、后续批有时补上（同消息各批正文/附件本应相同）。
	if len(p.base.Attachments) == 0 && len(m.Attachments) > 0 {
		p.base.Attachments = append([]model.Attachment(nil), m.Attachments...)
	}
	if ctx != nil {
		p.ctx = ctx
	}

	// 重置静默计时器；用 gen 区分代次，旧计时器到期时若 gen 不符则忽略。
	if p.timer != nil {
		p.timer.Stop()
	}
	p.gen++
	gen := p.gen
	p.timer = time.AfterFunc(a.opts.QuietPeriod, func() { a.flush(key, gen) })

	prev := a.lastKey
	a.lastKey = key
	flushPrev := a.opts.FlushOnNewKey && prev != "" && prev != key
	a.mu.Unlock()

	if flushPrev {
		a.FlushKey(prev)
	}
}

// FlushKey 立即冲刷指定 DedupKey 的聚合窗口（幂等：不存在则无操作）。
func (a *Aggregator) FlushKey(key string) {
	a.mu.Lock()
	p, ok := a.pending[key]
	if !ok {
		a.mu.Unlock()
		return
	}
	full, cb := a.take(p)
	delete(a.pending, key)
	a.mu.Unlock()
	a.deliver(p.ctx, full, cb)
}

// Close 冲刷所有未决消息并停止接受新消息。幂等。
// 应在消息泵退出时调用，保证最后一条消息（还在静默窗口内）也能投递。
func (a *Aggregator) Close() {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return
	}
	a.closed = true
	type item struct {
		key string
		p   *pendingMsg
	}
	items := make([]item, 0, len(a.pending))
	for k, p := range a.pending {
		items = append(items, item{k, p})
	}
	a.pending = make(map[string]*pendingMsg)
	a.mu.Unlock()

	for _, it := range items {
		full, cb := a.take(it.p)
		a.deliver(it.p.ctx, full, cb)
	}
}

// Stats 返回当前未决的聚合窗口数（排查用）。
func (a *Aggregator) Stats() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.pending)
}

// flush 是 time.AfterFunc 回调：仅当 key 仍存在且代数吻合时才冲刷。
func (a *Aggregator) flush(key string, gen uint64) {
	a.mu.Lock()
	p, ok := a.pending[key]
	if !ok || p.gen != gen {
		a.mu.Unlock()
		return
	}
	full, cb := a.take(p)
	delete(a.pending, key)
	a.mu.Unlock()
	a.deliver(p.ctx, full, cb)
}

// take 在持锁状态下从 pendingMsg 构造完整消息；调用方负责从 map 删除。
func (a *Aggregator) take(p *pendingMsg) (*model.Message, OnComplete) {
	if p.timer != nil {
		p.timer.Stop()
	}
	full := *p.base // 浅拷贝；Receivers/DisGroupRecv 用新切片，避免共享底层数组
	list := make([]string, 0, len(p.receivers))
	for r := range p.receivers {
		list = append(list, r)
	}
	sort.Strings(list) // 稳定顺序，便于消费层幂等比对
	if a.opts.MaxReceivers > 0 && len(list) > a.opts.MaxReceivers {
		list = list[:a.opts.MaxReceivers]
	}
	full.Receivers = list
	full.DisGroupRecv = append([]string(nil), list...)
	return &full, a.cb
}

// deliver 在独立 goroutine 投递回调，不阻塞调用方；panic 被捕获不影响主流程。
func (a *Aggregator) deliver(ctx context.Context, m *model.Message, cb OnComplete) {
	if cb == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	go func() {
		defer func() {
			if v := recover(); v != nil {
				a.logf("aggregate: OnComplete panic: %v", v)
			}
		}()
		cb(ctx, m)
	}()
}

// deliverOne 投递无法归组的畸形消息（DedupKey 为空）。
func (a *Aggregator) deliverOne(ctx context.Context, m *model.Message) {
	a.mu.Lock()
	cb := a.cb
	closed := a.closed
	a.mu.Unlock()
	if closed {
		return
	}
	a.deliver(ctx, m, cb)
}
