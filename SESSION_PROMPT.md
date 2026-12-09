# 新会话启动提示词（SDK 库实现）

> 用法：新开一个会话，把下面「---」之间的内容整段贴进去。
> 这份提示词自包含，新会话看不到本项目历史对话，所有背景都在下面。

---

我要实现一个 Go 库：**rtx-sdk-server-go**——把腾讯通 RTX Server SDK 用 go-com 完整包装成纯 Go API。
骨架已搭好并推送到 GitHub，本次任务是**逐包填充实现**（骨架里所有构造函数都是 `panic("TODO — 实现期填充")`）。

## 项目位置与状态

- 本地根目录：`D:/code/rtx/rtx-sdk-server-go/`
- GitHub：`https://github.com/woeoio/rtx-sdk-server-go`（public，module 名与仓库路径一致）
- 当前状态：**37 个文件的骨架，已双架构编译通过（amd64 + 386），但零实现代码**
- 依赖：`github.com/woeoio/go-com`（本地 `D:/code/go/go-com`，go.mod 用 `replace ../../go/go-com`）、
  `github.com/go-ole/go-ole v1.3.0`

## 必读文件（按顺序，开始前全部读完）

1. `D:/code/rtx/rtx-sdk-server-go/README.md` —— 库定位、分层、目录职责、硬约束
2. `D:/code/rtx/rtx-sdk-server-go/docs/01-架构与边界.md` —— **最重要**：分层决策、SDK 接入 8 条硬约束
3. **`D:/code/rtx/rtx-sdk-server-go/docs/04-文件获取-物理复制定型方案.md`** —— 文件获取主题真相源：
   双通道决策、HTTP 方案废弃归因、真机落盘证据、注册表挖据、字段对比、可执行方案、待确认项
4. `D:/code/rtx/rtx-sdk-server-go/docs/02-SDK对象映射表.md` —— 17 个 SDK 接口 → Go 包、已确认常量
5. `D:/code/rtx/rtx-sdk-server-go/docs/03-消费者集成指南.md` —— 三类消费者 + 文末 TODO 清单（实现顺序依据）
6. `D:/code/go/go-com/README.md` —— go-com 能力边界、STA 消息泵判定表、事件发现机制
7. `D:/code/rtx/rtx-connector-sample/` —— **实现的直接参照**：
   `connector.go`（生命周期/重连/STA 解析）、`message.go`（属性读取/Text 提取）、
   `errors.go`（错误码与 HRESULT 解析）、`config.go`（配置）
8. `D:/code/rtx/RTX-SDK-注册与重连避坑.md` —— SDK 硬约束原文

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
9. **文件获取双通道，默认走 filefetch**：`filefetch/`（主力，本库同等重要的一等对象）从消息附件
   FID 定位物理文件 `{install_dir}\Files\Common\{fid[:2]}\{fid}.dat` 并复制（真机实测：一级目录、
   带连字符的 {FID}.dat、明文）；无 COM、不占文件监控独占对象、不受 64 槽位约束。
   `filemon/`（官方 SDK 文件监控）保留为可选/回退：物理复制失败或纯上传无消息时走 SDK `DownloadFile`。
   Hash 不可用于校验，落盘后自算 MD5。两条通道供所有消费者按需选择，非 rtx-msg-monitor 独享。
10. **文件监控对象的 out 参数**：`OnFileUploaded(..., VARIANT_BOOL* pbDownload)` 带 [out]，
    go-com/sink 当前 Event.Args 只读——实现 filemon 前先 spike 能否回写，不可行则退化方案；
    filefetch 不依赖此事件，无此问题。

## 建议实现顺序（见 docs/03 文末 TODO）

1. **core 底座**：`convert.go` 从 sample 迁移 → `install.Detect/AttachmentPath`（注册表）→
   `xml.ParseMessageContent/ParseUploadFileInfo` → `core.Session` 具体实现（STA 线程+泵+生命周期+重连）。
   这是所有对象域的地基，必须先稳。
2. **app 对象**：`app.New` + OnRecvMessage 事件解析回投，跑通"发一条消息能收到 model.Message"。
3. **root 对象**：工厂方法与全局方法。
4. **filefetch 主力通道**：`filefetch.New/Fetch/FetchTo` + `install.Detect` 联动，跑通"给一个消息附件能复制到本地并算 MD5"。
   注意 `New` 已是三层 fail-fast（显式 InstallDir → 注册表 → `ErrInstallDirNotFound` 拒绝启动，无默认回退）；
   `Fetch` 的**落盘前检测**已实现（`fileMD5` 先算 → 命中零写盘 → 未命中 `copyAtomic`，见 docs/04 §5.3/5.4）。
5. **其余对象域**（sms/auth/state/org/right/data/filemon）：对照 `docs/02` 的方法清单逐方法补。
6. **examples**：把两个骨架补成可运行示例。

## 每阶段验证

- `go build ./...` 与 `GOARCH=386 go build ./...` 都要过。
- core/app 跑通后，用 `D:/code/rtx/rtx-proto/rtxcli.exe`（账号 Dong/dzh，密码 0）向测试 RTX Server
  `192.168.168.232:8006` 发消息做端到端验证（该机可还原快照）。
- 每完成一个阶段就 commit（语义化 message），保持迭代有记录。

## 协作约定

- 中文交流，结构化分析，行动导向。
- 引用代码/文档用 `@文件路径:行号`。
- 修改遵循现有命名风格与分层边界（对象域不碰 COM，COM 细节只在 core）。
- 未经我明确许可**不要删除任何文件**。
- 脚本一律 Python（禁 PowerShell 写业务逻辑），Go 版本用 `g` 管理，包管理 pnpm（如涉及前端）。
- 生成正式 AppGUID/AppName 前，所有标识都用 SDK 示例测试值，不要当正式配置。
- 先读文件、理解现状再动手；每个包实现完报告一次进度（文件数 + 状态）。
