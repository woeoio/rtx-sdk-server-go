# 新会话启动提示词（SDK 库实现）

> 用法：新开一个会话，把下面「---」之间的内容整段贴进去。
> 这份提示词自包含，新会话看不到本项目历史对话，所有背景都在下面。

---

我要维护并集成 Go 库：**rtx-sdk-server-go**——把腾讯通 RTX Server SDK 用 go-com 完整包装成纯 Go API。
（原文写于骨架期；下列状态已于 2026-12-10 就地更新，历史任务背景保留供追溯。）

## 项目位置与状态

- 本地根目录：`D:/code/rtx/rtx-sdk-server-go/`
- GitHub：`https://github.com/woeoio/rtx-sdk-server-go`（public，module 名与仓库路径一致）
- 当前状态（2026-12-10）：**全部对象域已实现并发布**；Go 1.20 / 386+amd64 构建、vet、单测、race 全过；
  RTX 真机端到端闭环（文本收发、老化零丢、退避重连、附件落盘、双事件）。详见 README 顶部。
- 依赖：`github.com/woeoio/go-com`（已发布版，`go.mod` **无本地 replace**）、
  `github.com/go-ole/go-ole v1.3.0`；`filequeue` 独立 module 另依赖 `modernc.org/sqlite v1.31.1`。

## 必读文件（按顺序，开始前全部读完）

1. `D:/code/rtx/rtx-sdk-server-go/README.md` —— 库定位、分层、目录职责、硬约束、真机验证状态
2. `D:/code/rtx/rtx-sdk-server-go/docs/01-架构与边界.md` —— **最重要**：分层决策、SDK 接入硬约束、
   消息层真机坑（分批/乱 KEY/控制字符）、版本约束
3. **`D:/code/rtx/rtx-sdk-server-go/docs/04-文件获取-物理复制定型方案.md`** —— 文件获取主题真相源，
   §5.5/5.6 另含群聊拆批与双事件证据
4. `D:/code/rtx/rtx-sdk-server-go/docs/02-SDK对象映射表.md` —— SDK 对象/事件 → Go 包映射（已实现状态）
5. `D:/code/rtx/rtx-sdk-server-go/docs/03-消费者集成指南.md` —— 三类消费者接入范式 + 实现状态清单
6. `D:/code/rtx/rtx-sdk-server-go/docs/06-filequeue-编排组件设计.md` —— 消费层异步编排组件
7. `D:/code/rtx/rtx-sdk-server-go/docs/05-文档与代码差异清单.md` —— **已归档**，只作历史追溯，无待办
8. `D:/code/rtx/rtx-sdk-smoketest/README.md` —— 真机烟测/常驻监控程序与运行方式
9. `D:/code/go/go-com/README.md` —— go-com 能力边界、STA 消息泵判定表、事件发现机制
10. `D:/code/rtx/rtx-connector-sample/` —— **实现的直接参照**：
    `connector.go`（生命周期/重连/STA 解析）、`message.go`（属性读取/Text 提取）、
    `errors.go`（错误码与 HRESULT 解析）、`config.go`（配置）
11. `D:/code/rtx/RTX-SDK-注册与重连避坑.md` —— SDK 硬约束原文

## 项目目标与边界

把 RTX Server SDK 的 COM 接口包装成纯 Go API，让任何 Go 项目 `import` 即可用，不再碰 COM/vtable/STA。

- **本库只做 SDK 能力包装，不做业务**：不入库、不落盘、不做 HTTP（那些在消费者侧）。
- **全程 Go**：RTX 相关开发禁止 VB6 / twinBASIC。
- 三类消费者：①`rtx-sdk-server`（本库 + Web API + /doc 的接口服务器）；②`rtx-msg-monitor`（消息监控单 exe）；
  ③独立 IM 的 Go 代理。

## 已知事实与硬约束（改动前务必读 docs/01，这里列最关键的）

1. **GOARCH=386 编译**：SDK 是 32 位 COM，amd64 下 CreateObject 失败。
2. **ServerPort 必须 int16**。
3. **注册持久化**：优先 `StartApp`，仅 -12758 才 `RegisterApp` 一次；重连靠 `OnAppStop` + 退避，
   只 `StartApp`，**绝不 `UnRegisterApp`**。
4. **STA 线程亲和**：事件 `IDispatch` 参数只能在创建它的 STA 线程解析，否则 `0x8001010E`；
   sink handler 跑在非 STA goroutine，只投递事件，解析回 STA 主循环。
5. **事件参数 AddRef**：sink 已 AddRef，消费方用完必须 Release。
6. **StartApp 配额**：每进程约 64 次封顶，到限返回 `core.ErrRestartRequired`，调用方退进程由守护拉起。
7. **错误码位置**：SDK 码在 `EXCEPINFO.SCODE()`，不在 `OleError.Code()`（后者是 0x80020009）。
8. **Key 不在 SDK 属性层**：官方 `IRTXSAPIMessage` 只有 Sender/Receivers/Content 等，无 Key/Title/Mode；
   Key 在 `Content` 的 RTXCData XML 里 → **业务字段解析是上层扩展点**（`xml` 包 + `app.Options.Parser`），
   不要污染 core/app 的通用层。
9. **文件获取双通道，默认走 filefetch**：`filefetch/`（主力，本库一等对象）源端按附件 FID 定位
   `{install_dir}\Files\Common\{fid[:2]}\{fid}.dat`（真机实测：一级分片、FID 带连字符、明文），
   **落盘端按 MD5 内容寻址** `{md5}.dat`（`ShardByMD5=true` 时两级分片；`FetchTo` 由调用方指定完整路径保留原名）。
   两者都返回自包含 `Result{FID, LocalPath, MD5, ExistedOnDisk}`。无 COM、不占文件监控独占对象、
   不受 64 槽位约束。`filemon/` 仅作可选/回退：物理复制失败、或尚未证实的"只上传不产生消息"场景时由
   **消费层**决定是否走 SDK `DownloadFile`；纯上传已实测仍产生 `<File>` 消息，不构成建文件监控的理由。
   Hash 不可用于校验，自算 MD5。两条通道供所有消费者按需选择。
10. **文件监控对象的 out 参数已 spike 完成**：`OnFileUploaded(..., VARIANT_BOOL* pbDownload)` 带 [out]，
    go-com/sink 的 `Event.Args` 只读、无法回写，退化为显式 `DownloadFile`；事件 IID/DISPID 用
    `sink.Discover` 运行时反查。filefetch 不依赖此事件，无此问题。
11. **群聊 25 人分批 + 双事件**：480 人群拆 18 批 `OnRecvMessage`，各批 Key/ImMessageID/正文相同、
    Receivers/DisGroupRecv 不同。去重键是 `Message.DedupKey()`（im_message_id → Mode=4 的 Title → Key），
    **不能用 Key**。`app.OnMessage` 每批一次（零丢失档用：落收件箱 + 复用 aggregate）；`app.OnMessageOnce`
    由库内 `aggregate` 合并后一条消息一次、接收人全量（标准档推荐）。回调都在独立 goroutine，不阻塞 STA 泵；
    事件 2 默认 200ms 静默窗口，退出时冲刷。详见 `docs/03` 事件选择决策表。
12. **KEY 极乱 + XML 控制字符**：KEY 实测含空格/反斜杠/`&amp;gt;`/反引号，FID 才是稳定 UUID v4；
    正文出现过 `U+0018` 导致 `encoding/xml` 解析失败，由 `xml.sanitizeXMLControls` 剔除 C0（保留 \t\n\r）。
    `app.New` 必须透传 `Logf`，否则解析错误静默吞消息。

## 实现状态与未覆盖项（原「建议实现顺序」已全部完成）

- **已完成**：core 底座（STA 线程+泵+生命周期+退避重连）、app 双事件 + `aggregate` 合批、
  root 工厂、filefetch 主力通道（三层 fail-fast + 落盘前检测 + MD5 分片）、全部对象域、
  filequeue 独立 module、Go 1.20 降版与去 replace、真机端到端闭环。提交链见 `git log`。
- **仍未覆盖**：FID↔FileKey 同一性、正式 AppGUID/AppName、Win7 SP1 实机、UNC 共享读写、
  `filequeue` 接入真实消息流的联调。见 README「真机验证状态与投用前检查」。
- **纯上传已实证（2026-12-10 13:58）**：客户端只传文件、不加文字，仍产生 `attach=1` 的 `<File>` 消息
  并由 `filefetch` 自动落盘；**消息监控 + filefetch 已覆盖纯上传，不要因为"纯上传"再去建文件监控实例**。
- **维护原则**：真机发现新坑 → 库内修复 → 同步 `docs/01`~`04`/`06` 与 README → commit；
  `docs/05` 已归档，不要复活其中的待办语义。

## 验证方式

- Go 1.20 工具链（`D:/pro/gvm/versions/1.20`，由 `g` 管理，`GOTOOLCHAIN=local` 防漂移）：
  `go build ./...`、`GOARCH=386 go build ./...`、`go vet ./...`、`go test ./...`、
  `GOARCH=386 go test ./...` 都要过；`filequeue` 是独立 module，需在其目录单独跑。
- 真机：RTX Server `192.168.168.232:8006`，账号 xing/dzh/dong（密码 0），可用
  `D:/code/rtx/rtx-proto/rtxcli.exe` 发文本；常驻监控与双事件验证用
  `D:/code/rtx/rtx-sdk-smoketest/run-watch.bat` 和 `smoke.exe -once`（该机可还原快照）。
- 每次改动先同步文档再 commit（语义化 message），保持迭代有记录。

## 协作约定

- 中文交流，结构化分析，行动导向。
- 引用代码/文档用 `@文件路径:行号`。
- 修改遵循现有命名风格与分层边界（对象域不碰 COM，COM 细节只在 core）。
- 未经我明确许可**不要删除任何文件**。
- 脚本一律 Python（禁 PowerShell 写业务逻辑），Go 版本用 `g` 管理，包管理 pnpm（如涉及前端）。
- 生成正式 AppGUID/AppName 前，所有标识都用 SDK 示例测试值，不要当正式配置。
- 先读文件、理解现状再动手；每个包实现完报告一次进度（文件数 + 状态）。
