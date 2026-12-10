# rtx-sdk-server-go

> 状态：**全部对象域已实现**（2026-12-10）。Go 1.20 / 386+amd64 构建、vet、单测、race 全过。
> RTX 真机端到端已验证：文本收发、老化零丢、退避重连、附件解析与物理落盘、双事件去重（见 `rtx-sdk-smoketest`）。
> 文件获取主力通道 `filefetch`、异步编排 module `filequeue`、消息合批 `aggregate`、
> 报文构造与回执 `immsg` 均已可用。

腾讯通 RTX Server SDK 的 **Go 语言完整包装库**，基于 [`github.com/woeoio/go-com`](../../go/go-com)。
目标是把官方 COM 接口变成纯 Go API，让任何 Go 项目 `import` 即可使用 RTX 服务端能力。

## 为什么要这个库

一个 SDK 接入层，多处复用，避免每个项目重复踩 COM / STA / 注册 / 重连的坑：

| 消费者 | 形态 | 如何用它 |
|---|---|---|
| `rtx-sdk-server`（规划） | 独立 SDK 接口服务器 | 引入本库 + Web API + `/doc`，代替 RTX 官方 SDK DLL，供独立 IM 等跨语言项目经 HTTP 对接 |
| `rtx-msg-monitor`（规划） | 消息监控服务 | 引入本库，单 exe 发布，装 RTX 服务器同侧，做消息入库 + 文件落盘 |
| 独立 IM 的 Go 代理 | 连接器插件 | 经 `rtx-sdk-server` 的 HTTP 接口对接，或直接用本库进程内接入 |

## 分层

```
┌──────────────────────────────────────────────┐
│ 消费者：rtx-sdk-server / rtx-msg-monitor / IM 代理 │
└───────────────────┬──────────────────────────┘
                    │ import
┌───────────────────▼──────────────────────────┐
│ rtx-sdk-server-go（本库）                      │
│  ├─ 根包 rtx：Client 门面 + Config             │
│  ├─ root / app / filemon / org / ... 对象域包  │
│  ├─ filefetch 主力文件获取（消息附件→物理复制） │
│  ├─ model   纯数据（无 COM 依赖）              │
│  ├─ xml     RTXCData / 各类 XML 字串解析       │
│  ├─ install RTX 安装目录注册表探测             │
│  └─ core   COM/STA 底座（封装 go-com）         │
└───────────────────┬──────────────────────────┘
                    │ depends
┌───────────────────▼──────────────────────────┐
│ github.com/woeoio/go-com  (vtable / sink)     │
│ github.com/go-ole/go-ole v1.3.0               │
└──────────────────────────────────────────────┘
```

依赖方向：`对象域包 → core → go-com`；`model / xml / filefetch / install` 无 COM 依赖，可被任意包引用。
根包不反向依赖任何对象域包的具体实现细节（只做门面聚合）。

## 文件获取：两条通道，按需选择

库的消费者（消息监控、SDK 接口服务器、IM 代理）都需要拿文件，本库提供两条并行通道：

| | `filefetch/`（**主力/推荐**） | `filemon/`（可选/回退） |
|---|---|---|
| 触发 | 消息 Content 的 `<File>`/`<Img>` 节点带 FID | SDK `OnFileUploaded` 事件 |
| 取文件 | 源：`{installDir}\Files\Common\{fid[:2]}\{FID}.dat`（明文，实测）；落盘：内容寻址 `{md5}.dat`（可选 MD5 两级分片） | SDK `DownloadFile(FID, KEY)` |
| 前提 | 能访问 RTX 安装目录（同机或 UNC 共享） | 必须与 RTX 同机 |
| 代价 | 无 COM、不占独占对象、不受 64 槽位约束 | 独占对象（第二个踢掉第一个）+ out 参数 spike |
| 适用 | **所有挂消息的附件**（含纯文件上传产生的消息） | 纯上传无消息、或安装目录不可达时回退 |

**默认走 `filefetch`**；物理文件不存在/不可读时的 `filemon.DownloadFile` 回退由**消费层**决定
（本库不自动切通道）。`Fetch` 返回自包含 `Result{FID, LocalPath, MD5, ExistedOnDisk}`：
源端按 FID 定位、落盘按 MD5 内容寻址，两套键各司其职。
实测证据与完整论证见 `docs/04-文件获取-物理复制定型方案.md`（本主题真相源）。

## 目录职责

| 目录 | 对应 SDK 对象 / 职责 |
|---|---|
| `doc.go` | 根包 `rtx`：Client 门面、Config、库级设计约定 |
| `core/` | COM 底座：Session（STA 线程 + 消息泵）、错误码、GUID/DISPID 常量、VARIANT 转换 |
| `root/` | `IRTXSAPIRootObj` / `RootObj2`：对象工厂 + Login/SendIM/组织管理入口 |
| `app/` | `IRTXSAPIObj`：消息监控应用（注册/启动/重连 + 双事件 OnMessage/OnMessageOnce + OnAppStop） |
| `aggregate/` | 消息合批：多批 `OnRecvMessage` → 一条完整消息（事件 2 的引擎），无 COM 依赖 |
| `immsg/` | **构造消息 / 回执**：RTXMsg XML + RTXCData 报文构造、Ack 复用会话 Key、`MsgType` 常量见 `model/`；纯 Go 无 COM，移植自 VB6 `RtxMsgData.bas`（见 `docs/07`） |
| `filemon/` | `IRTXSAPIFileTransferMonitor`：官方文件监控 + DownloadFile + 三个事件（**可选/回退**） |
| `filefetch/` | **主力文件获取**：消息附件 FID → RTX 安装目录物理复制，无 COM 依赖（推荐） |
| `sms/` | `IRTXSAPISmsObj`：短信收发 |
| `auth/` | `IRTXSAPIUserAuthObj` / `UserAuthObj2`：用户认证 |
| `state/` | `IRTXSAPIStateObj` / `ExStateManager`：状态查询 |
| `org/` | `DeptManager` / `UserManager` / `OrgManager` / `DisGroupManager` |
| `right/` | `IRTXSAPIRightManager`：权限 |
| `data/` | `IRTXSAPIData` / `DataCollection`：通用数据容器 |
| `model/` | 纯数据结构（Message / Attachment / User / Dept ...），无 COM 依赖 |
| `xml/` | RTXCData 及各 XML 字串（`xml_*.md`）解析 |
| `install/` | 注册表探测 RTX 服务端安装目录：`HKLM\SOFTWARE\Tencent\RTXServer\INSTALLDIR`；找不到返回 `ErrInstallDirNotFound`（无默认路径回退，调用方拒绝启动）|
| `examples/` | 最小接入示例；常驻监控/真机烟测见 `../rtx-sdk-smoketest/` |
| `docs/` | 01 架构边界、02 对象映射、03 集成指南、04 文件获取真相源、05 差异台账（已归档）、06 filequeue 设计、07 VB6 参考实现移植映射 |

## 硬约束（改动前必读）

- **GOARCH=386**：RTX Server SDK 是 32 位 COM 组件，amd64 下 `CreateObject` 失败（没有注册类）。
- **ServerPort 用 int16**：传 int32 会失败。
- **注册持久化**：优先 `StartApp`；只有 `-12758`（应用不存在）才 `RegisterApp` 一次；
  重连靠 `OnAppStop` + 退避，只 `StartApp`，**绝不 `UnRegisterApp`**。
- **STA 线程亲和**：事件 `IDispatch` 参数只能在创建它的 STA 线程解析（否则 `0x8001010E`），
  handler 只投递事件，解析留给 STA 主循环。
- **StartApp 配额**：每进程累计约 64 次封顶，到限返回 `core.ErrRestartRequired`，
  调用方应退进程由守护拉起。
- **文件监控独占**：全系统只有一个文件监控对象，`DownloadFile` 要求与 RTX 同机；
  故文件获取默认走 `filefetch` 物理复制，`filemon` 仅作回退。
- **群聊 25 人分批去重 + 双事件**：超 25 人群聊同一消息会拆成多批 `OnRecvMessage`（Key 相同、接收人不同）。
  SDK 提供两个事件：
  - `OnMessageOnce`（事件 2，**标准档默认推荐**）：库内 `aggregate` 合并所有批次，一条消息只回调一次、`m.Receivers`
    是全量去重接收人，无需自己判重；
  - `OnMessage`（事件 1，**零丢失档用**）：每批一次、接收人是当批约 25 人，自行处理时须按 `m.DedupKey()` 幂等并合并每批
    `m.Receivers`。
  **两种都不要用 `Key` 去重**。详见 `docs/04` §5.5 / §5.6。
  **事件怎么选——先定可靠性档位**：
  - **标准档（默认）**：接受聚合器 ~200ms 内存静默窗口（硬崩溃最多丢窗口内尚未回调的消息），入库/监控/索引/附件落盘/SSE 广播一律 `OnMessageOnce`；
  - **零丢失档**：要求"进程崩溃也不丢一条"时，**必须**用 `OnMessage` 接原始批——回调内立即写本地持久化收件箱（WAL + `synchronous=FULL`）再返回，消费侧复用 `aggregate.New/Aggregator`（`Add`/`OnComplete`/`Close`）合批落库、成功后删收件箱行。范例：`rtx-msg-monitor`（`inbox.db`，DESIGN.md §5.0 / §6.6）。
  决策表见 `docs/03`「事件选择决策表」，`doc.go` 包注释也有一份速查。
- **脚本一律 Python，包管理 pnpm，Go 版本用 `g` 管理**（项目约定）。

## 版本与环境约束

- **Go 1.20**：Go 1.21 起最低要求 Win10/Server2016，**1.20 是最后支持 Win7 SP1 的版本**。
  必须用 Go 1.20.x 工具链编译（本机 `D:/pro/gvm/versions/1.20`，由 `g` 管理），编译产物才兼容 Win7。
- **GOARCH=386**：RTX Server SDK 是 32 位 COM 组件；本库的amd64 构建用于开发期类型检查，
  真机部署一律 386。
- `filequeue` 是**独立 module**，SQLite 依赖（`modernc.org/sqlite v1.31.1`）只在子模块，
  父库 `go.mod` 零新增依赖。v1.31.1 是最后一个既提供 `sqlite_windows_386.go`、又不依赖
  Go 1.21 `runtime.Pinner` 的版本，**不要升级**。

## 开发

本库与 `go-com` 均已按语义版本发布到 GitHub，`go.mod` 无本地 replace，可直接 `go get`：

```bash
go get github.com/woeoio/rtx-sdk-server-go@latest

# 在库目录内验证（Go 1.20 工具链，GOTOOLCHAIN=local 防止漂移）
go build ./...
GOARCH=386 go build ./...
go vet ./...
go test ./...

# 独立编排 module
cd filequeue && go test ./... && GOARCH=386 go test ./...
```

## 真机验证状态与投用前检查

### 已验证（2026-12-10，RTX Server 192.168.168.232）

- **消息端到端**：`rtxcli.exe` 与 RTX 客户端发文本消息，`OnRecvMessage` → `model.Message` 解析通过；
  老化测试零丢消息，同 GUID 双开互踢后持续退避重连恢复在线。
- **附件落盘**：客户端发 `DialerAllInOne.dll`，源 R 盘与 `D:\RTXFiles` 落盘字节数/MD5 一致，
  `Result{FID, LocalPath, MD5, ExistedOnDisk}` 链路闭环。
- **双事件**：`OnMessage` 每批一次、`OnMessageOnce` 聚合一次且 `Receivers` 全量（真机单聊 + 480 人 18 批单测样本）。
- **脏数据容错**：乱 KEY（空格/反斜杠/`&amp;gt;`/反引号）与正文 `U+0018` 控制字符均有回归样本覆盖。
- **纯文件上传（2026-12-10 13:58）**：客户端只传文件、不加文字，仍收到 `attach=1` 的 `<File>` 消息，
  `filefetch` 自动落盘 `Atl.dll`（69632 字节 / MD5 `6cbcd3924eb35d21d6515f0606817e66`）。
  结论：**消息监控 + `filefetch` 已覆盖纯上传，附件获取不必再建文件监控实例**；
  消息正文里的 `附件: Atl.dll` 是 RTX 自动摘要，不是用户手打文字。
- 完整证据与运行方式见 `../rtx-sdk-smoketest/README.md`。

### 仍待现场确认（不影响已验证链路，确认前不要对外承诺"已覆盖"）

1. **FID ↔ FileKey 同一性**：`docs/04` 仍标记为待确认；当前落盘只依赖 FID，不受影响。
2. **正式 AppGUID / AppName**：部署必须换成自己申请的值，勿用示例值 `RTXSTestApp`。
3. **Win7 SP1 实机 + UNC 共享**：工具链已按 Go 1.20/386 约束编译，但未在 Win7 实机与 UNC 挂载场景跑过。
4. **`filequeue` 接入真实消息流**：单测与 386 构建通过，尚未与 `rtx-msg-monitor` 联调（见 `docs/06` §八）。

## 相关文档

- `docs/01-架构与边界.md`
- `docs/02-SDK对象映射表.md`
- `docs/03-消费者集成指南.md`
- **`docs/04-文件获取-物理复制定型方案.md`** —— 文件获取主题的真相源（证据链 + 可执行细节 + 决策时间线）
- `docs/05-文档与代码差异清单.md` —— 已归档：2026-12-09 的 10 项差异全部由 `2eadcd0` 等提交收敛，保留台账
- `docs/06-filequeue-编排组件设计.md` —— 独立异步编排组件（自有 SQLite 任务表 + 有界 worker）
- 上游设计：`../viim/ai/007~011`、`../RTX-SDK-注册与重连避坑.md`
