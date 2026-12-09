# rtx-sdk-server-go

> 状态：**目录与 API 契约骨架**（2026-12-09 搭建）。实现 TODO，见各包内注释与 docs/。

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
| 取文件 | 从安装目录复制 `{fid}.dat`（明文，实测） | SDK `DownloadFile(FID, KEY)` |
| 前提 | 能访问 RTX 安装目录（同机或 UNC 共享） | 必须与 RTX 同机 |
| 代价 | 无 COM、不占独占对象、不受 64 槽位约束 | 独占对象（第二个踢掉第一个）+ out 参数 spike |
| 适用 | **所有挂消息的附件**（含纯文件上传产生的消息） | 纯上传无消息、或安装目录不可达时回退 |

**默认走 `filefetch`**，失败（物理文件不存在/不可读）再回退 `filemon.DownloadFile`。
实测证据与完整论证见 `docs/04-文件获取-物理复制定型方案.md`（本主题真相源）。

## 目录职责

| 目录 | 对应 SDK 对象 / 职责 |
|---|---|
| `doc.go` | 根包 `rtx`：Client 门面、Config、库级设计约定 |
| `core/` | COM 底座：Session（STA 线程 + 消息泵）、错误码、GUID/DISPID 常量、VARIANT 转换 |
| `root/` | `IRTXSAPIRootObj` / `RootObj2`：对象工厂 + Login/SendIM/组织管理入口 |
| `app/` | `IRTXSAPIObj`：消息监控应用（注册/启动/重连 + OnRecvMessage/OnAppStop） |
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
| `examples/` | 消息监控、SDK 接口服务器的最小示例骨架 |
| `docs/` | 架构与边界、SDK 对象映射表、消费者集成指南 |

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
- **脚本一律 Python，包管理 pnpm，Go 版本用 `g` 管理**（项目约定）。

## 开发

```bash
# 开发期 go.mod 用 replace 指向本地 go-com（../../go/go-com）
GOARCH=386 go build ./...
GOARCH=386 go test ./...
```

发布到 GitHub / 公网前，把 `go.mod` 里的 `replace` 去掉，改为正式版本号。

## 相关文档

- `docs/01-架构与边界.md`
- `docs/02-SDK对象映射表.md`
- `docs/03-消费者集成指南.md`
- **`docs/04-文件获取-物理复制定型方案.md`** —— 文件获取主题的真相源（证据链 + 可执行细节 + 决策时间线）
- 上游设计：`../viim/ai/007~011`、`../RTX-SDK-注册与重连避坑.md`
