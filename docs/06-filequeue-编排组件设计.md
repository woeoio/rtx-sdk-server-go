# 06 filequeue 编排组件设计

> 初稿：2026-12-09 22:40；2026-12-10 更新状态：核心代码已实现并发布 v0.1.0，单测通过。
> 关联：`04-文件获取-物理复制定型方案.md` §六（消费层异步回写工作流）、
> `05-文档与代码差异清单.md`（已归档；§四 FID 形态结论仍有效）、`03-消费者集成指南.md`（消费层接入范式）。

## 一、定位：它是消费层组件，不是 SDK 库的一部分

`filequeue` 解决的是 `04` §六定义的工作流：**消息先入库 → FID 入队 → worker 异步 `Fetch` → 按 FID 批量回写**。
这段逻辑以前被判定为"消费层职责、本库不实现"。现在把它做成**可复用的独立组件**，理由与边界同时钉死：

- **复用**：多个消费层（rtx-msg-monitor、独立 IM 插件）都要写同一套队列 + worker + 重试，重复劳动收进组件。
- **规范化**：组件自带**有界 worker 池**，消费层不再裸写 `go cb`，避免消息风暴时 goroutine 无上限堆积。
- **解耦**：组件用**自己的 SQLite 文件**，不碰消费层的表结构；消费层只通过 `Enqueue(FID)` 和完成回调交互。

**三条不做**（越界即破坏定位）：

1. 不碰消费层的 `messages` / `attachments` / 任何业务表——组件自己的 DB 只有一张 `tasks` 表。
2. 不决定业务去重/回写语义——`ExistedOnDisk` 只是提示，`INSERT ... ON CONFLICT` 与 `ref_count` 仍是消费层的事（见 `04` §6.3）。
3. 不反向依赖任何消费层包——依赖方向恒为 `消费层 → filequeue → filefetch`，单向。

## 二、为什么是独立 module，而不是 SDK 库的子包

`filequeue` 带自己的 `go.mod`（module path = `github.com/woeoio/rtx-sdk-server-go/filequeue`），
**发布态用 `require github.com/woeoio/rtx-sdk-server-go v0.1.0`，无本地 replace**（早期设计期的本地 replace 已解除）。
这么做的目的是**父库 `go.mod` 零新增依赖**：

- SQLite 驱动（`modernc.org/sqlite`）只出现在 `filequeue/go.mod`，不污染 `rtx-sdk-server-go` 主库；
- 只 import 根包 / `app` / `filefetch` 的消费者，完全不知道 SQLite 存在；
- 需要编排能力的消费者单独 require `filequeue`，按需付费。

代价：`go build ./...` 在父目录不会递归进嵌套 module，`filequeue` 要单独构建/测试。验收命令见 §七。

**驱动选型**：`modernc.org/sqlite v1.31.1`（纯 Go，无 cgo）——项目硬性要求 `GOARCH=386` 交叉编译，
CGO 驱动在 386 下需要 32 位 gcc，不可用；且 1.31.1 是最后一个既提供 `sqlite_windows_386.go`、
又不依赖 Go 1.21 `runtime.Pinner` 的版本，**不要升级**。此选型与 `rtx-msg-monitor/DESIGN.md` 一致。

## 三、协作关系（谁调用谁）

```
消费层 OnMessageOnce（事件 2，标准档推荐）/ OnMessage（事件 1，逐批 / 零丢失档）
    │  回调在独立 goroutine（不阻塞 STA 泵）
    │  Enqueue(Task{FID, Key, Name, Size})   ← 一次 SQLite INSERT，毫秒级
    ▼
filequeue 自己的 tasks.db
    │  worker 轮询领取（租约）
    ▼
filefetch.Fetch(a)  →  Result{FID, LocalPath, MD5, ExistedOnDisk}
    │  写回 tasks（status=done + result）
    ▼
OnComplete(result)  回调消费层 → 消费层按 result.FID 批量 UPDATE 自己的附件表
```

关键点：

- 消息回调里**只做入库 + Enqueue**，不做复制、不算 MD5；回调在独立 goroutine 执行（不是 STA 线程），
  但仍应尽快返回。标准档用 `OnMessageOnce`（一条消息一次）；零丢失档用 `OnMessage` 接原始批时，
  回调内**先写持久化收件箱**再 Enqueue——Enqueue 失败不删收件箱行，重放补齐（见 `rtx-msg-monitor/DESIGN.md` §6.6）。
- worker 数量有界（默认 4，可配），不会随消息量无限增长。
- 完成回调在 worker goroutine 里同步调用；消费层回调应保持轻量（只写库），重活再自己开池。
- `OnComplete` 是 **at-least-once**，消费层按 `result.FID` 幂等回写。

## 四、任务表（组件自己的 DB）

表名 `tasks`，与消费层任何表都不同名、不同库文件：

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` | INTEGER PK | 自增 |
| `fid` | TEXT UNIQUE | 文件 ID（UUID v4，见 `05` §四）；唯一键保证同一 FID 只取一次 |
| `key` | TEXT | 文件 Key，供回退 `filemon.DownloadFile` 用（组件不调，透传） |
| `name` | TEXT | 原始文件名，决定落盘扩展名 |
| `size` | INTEGER | FileSize，落盘前弱校验 |
| `status` | TEXT | `pending` / `processing` / `done` / `failed` |
| `attempts` | INTEGER | 尝试次数 |
| `last_error` | TEXT | 最后一次失败原因 |
| `lease_until` | INTEGER | 租约到期（Unix 秒），崩溃恢复依据 |
| `notified` | INTEGER | 完成回调是否已送达（0/1） |
| `local_path` | TEXT | done 时的落盘路径 |
| `md5` | TEXT | done 时的自算 MD5 |
| `existed_on_disk` | INTEGER | done 时的磁盘命中提示 |
| `created_at` / `updated_at` | INTEGER | Unix 秒 |

**FID 唯一键**：消息与附件多对多，但同一 FID 的物理文件只需取一次（见 `04` §6.2）。
`Enqueue` 对同 FID 幂等——已存在（含 done）直接返回，不重复入队。

## 五、状态机与崩溃恢复

```
Enqueue → pending
worker 领取（原子 UPDATE ... WHERE status='pending' AND lease_until 过期）→ processing + 租约
    ├─ 成功 → done（写 Result）+ notified=0
    └─ 失败 → attempts+1；未超上限 → pending（退避），超限 → failed
```

**崩溃恢复（Open / Run 启动时各做一次）**：

1. `status=processing AND lease_until < now` → 重置为 `pending`（上个进程崩在处理途中）。
2. `status=done AND notified=0` → 重新触发 `OnComplete`（上次回调前崩了）。

因此完成通知是 **at-least-once**：消费层回调必须幂等（按 FID upsert），这与 `04` §6.3 的"写库一律幂等"同源。
**不追求 exactly-once**——进程内回调无法与 SQLite 事务原子提交，这是诚实边界。

**领取的原子性**：单条 SQL `UPDATE ... WHERE id = (SELECT id FROM tasks WHERE status='pending' ORDER BY id LIMIT 1) RETURNING *`
（`modernc.org/sqlite` 支持 RETURNING），多 worker 并发不会重复领同一条。
租约超时时间 > 单次 Fetch 最坏耗时，避免长任务被误判崩溃。

## 六、API 契约（核心）

```go
type Options struct {
    Workers     int           // worker 数，默认 4；<=0 取默认
    PollEvery   time.Duration // 无任务时的轮询间隔，默认 200ms
    LeaseTTL    time.Duration // 领取租约，默认 5min
    MaxAttempts int           // 失败重试上限，默认 3
    RetryBase   time.Duration // 重试退避基数，默认 1s（指数）
}

func Open(dbPath string, fetcher filefetch.Fetcher, opts Options) (*Queue, error)
func (q *Queue) Enqueue(t Task) error           // 幂等；Task 至少含 FID
func (q *Queue) OnComplete(cb func(Result))     // Run 前注册
func (q *Queue) Run(ctx context.Context) error  // 启动 worker 池，阻塞至 ctx 取消
func (q *Queue) Stats() (Stats, error)          // 各状态计数，供消费层展示
func (q *Queue) Close() error
```

`fetcher` 由消费层用 `filefetch.New(...)` 构造后注入——组件不决定 RTX 安装目录与落盘根目录，
保持"只编排、不配置"的边界。`Result` 字段与 `filefetch.Result` 一一对应
（FID / LocalPath / MD5 / ExistedOnDisk），消费层按 `Result.FID` 回写即可，链路自包含。

**回调幂等**：`OnComplete` 是 at-least-once（见 §五），消费层回调里须按 FID 幂等回写，
不要假定只调一次。组件内部对回调做了 panic 恢复，且只在回调正常返回后标记 `notified=1`；
若回调 panic，任务会在下次 `Run` 时重放。

## 七、验收命令

```bash
# Go 1.20 工具链（g 管理，GOTOOLCHAIN=local 防漂移）
cd rtx-sdk-server-go/filequeue
go mod tidy
go build ./...          && GOARCH=386 go build ./...
go vet ./...
go test ./...           && GOARCH=386 go test ./...
# 父库不受影响：
cd .. && go build ./... && GOARCH=386 go build ./... && go vet ./... && go test ./...
```

## 八、落地状态与后续

**已实现核心闭环**：任务表、幂等 Enqueue、有界 worker 池、租约崩溃恢复、完成通知重放、单测；
`go.mod` 已解除本地 replace，依赖父库发布版 `v0.1.0`，SQLite 锁 `v1.31.1`（Win7/386 约束）。

**验证边界**：单测与 386 构建通过；真机已验证的是 SDK 双事件与 `filefetch` 物理落盘，
`filequeue` 尚未接入真实消息流跑过端到端，接入 `rtx-msg-monitor` 时须补一次联调。

明确**不做**（后续按需）：

- `filemon.DownloadFile` 回退（组件只透传 Key，回退由消费层在失败时自行处理）；
- 批量 Enqueue / 优先级队列 / 定时清理 done 记录；
- Web API / 管理界面（那是消费层 rtx-msg-monitor 的阶段 2/3）。

## 九、决策时间线

| 时间 | 决策 |
|---|---|
| 同日 21:39 | `04` §六定型消费层异步回写工作流；FID 为唯一关联键 |
| 同日 22:25 | 确认 app 回调已在独立 goroutine（`go cb`），队列动机是背压 + 可靠性，不是解耦 STA |
| 同日 22:35 | 否决 JSON 文件队列（并发写/状态回写/回调不可持久/规模退化）；采纳独立编排组件 + 自有 SQLite |
| 同日 22:40 | 定型为独立 module，父库零新增依赖；驱动 `modernc.org/sqlite` 支持 386 |
| 2026-12-10 | 解除本地 replace，发布 v0.1.0；全套降 Go 1.20 / SQLite 锁 v1.31.1（Win7 SP1 + 386） |
| 2026-12-10 | SDK 内置 `aggregate` 与双事件后，消费层入队入口明确为 `OnMessageOnce`（推荐）；`OnComplete` at-least-once 语义入文档 |
| 2026-12-10 | **修正"事件推荐"表述（不反转通用默认）**：全套文档（README / doc.go / aggregate/doc.go / docs/01,03,04,06）补充**可靠性分档**——标准档仍默认推荐 `OnMessageOnce`；新增**零丢失档**：要求"进程崩溃不丢一条"时必须用 `OnMessage` 接原始批 + 自建持久化收件箱（WAL+FULL）+ 复用 `aggregate.New/Aggregator` 合批、成功后删行。起因：`rtx-msg-monitor` 十次修订拍板"消息 100% 落库"，`OnMessageOnce` 的 200ms 内存聚合窗口不满足；SDK 文档原文把"入库一律 OnMessageOnce"写成无条件默认，易误导零丢失场景消费者。范例指向 `rtx-msg-monitor/DESIGN.md` §5.0/§6.6 |
