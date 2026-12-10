# 02 SDK 对象 → Go 包映射表

> 依据：`viim/SDK文档/官方/01-server-sdk/第六章 ServerSDK API 参考/RTXServer SDK接口/`
> 与 `第二章/第一节 RTXSAPILib库参考/`。方法数为官方接口目录文件数（规模参考）。
> 2026-12-10 更新：全部对象域**已实现**，状态列从骨架期改写；补充双事件、聚合字段与实测结论。
> 未逐一覆盖的冷门方法经各包的 `Call` 通道可达。

## 一、RTXSAPILib 库（新接口，推荐，本库主要包装对象）

| SDK 接口 | 方法数 | Go 包 | 状态 | 备注 |
|---|---|---|---|---|
| IRTXSAPIRootObj | 22 | `root` | 已实现 | 根对象/工厂/全局方法，最重要 |
| IRTXSAPIRootObj2 | 2 | `root` | 已实现 | 扩展根对象（get_OrgManager）|
| IRTXSAPIObj | 7 | `app` | 已实现 | 消息监控应用：注册/启动/重连 + **双事件 OnMessage / OnMessageOnce** + OnAppStop |
| IRTXSAPIMessage | 16 | `app` / `model` | 已实现 | 属性读在 core，结果进 model；Key/Title/Mode/正文在 Content 里由 xml 解析；新增 `ImMessageID`/`DisGroupRecv` 与 `DedupKey()` |
| IRTXSAPIFileTransferMonitor | 3 | `filemon` | 已实现 | 官方文件监控（可选/回退；out 参数不可回写，退化为显式 DownloadFile）|
| —（非 SDK 对象，本库自研） | — | **`filefetch`（主力）** | 已实现 | 消息附件 FID → 安装目录物理复制，无 COM，默认文件获取通道；`Fetch` 内容寻址 `{md5}.dat`，`FetchTo` 调用方命名；返回 `Result{FID, LocalPath, MD5, ExistedOnDisk}` |
| —（非 SDK 对象，库内聚合） | — | **`aggregate`** | 已实现 | `DedupKey()` 合批 → 一条完整消息；事件 2 的引擎，无 COM 依赖 |
| IRTXSAPISmsObj | 7 | `sms` | 已实现 | 短信 |
| IRTXSAPIStateObj | 5 | `state` | 已实现 | 状态 |
| IRTXSAPIExStateManager | 6 | `state` | 已实现 | 扩展状态 |
| IRTXSAPIDeptManager | 17 | `org` | 已实现 | 部门 |
| IRTXSAPIUserManager | 15 | `org` | 已实现 | 用户 |
| IRTXSAPIOrgManager | 3 | `org` | 已实现 | 组织架构 |
| IRTXSAPIDisGroupManager | 13 | `org` | 已实现 | 讨论组 |
| IRTXSAPIRightManager | 17 | `right` | 已实现 | 权限 |
| IRTXSAPIUserAuthObj | 13 | `auth` | 已实现 | 认证 |
| IRTXSAPIUserAuthObj2 | 2 | `auth` | 已实现 | 认证扩展 |
| IRTXSAPIData | 19 | `data` | 已实现 | 通用数据容器 |
| IRTXSAPIDataCollection | 6 | `data` | 已实现 | 数据集合 |

> 消费层还有独立 module `filequeue`（自有 SQLite 任务表 + 有界 worker），不在本表——
> 它 import 本库，本库不 import 它，见 `06-filequeue-编排组件设计.md`。

## 二、事件接口 → Go 回调

| SDK 事件接口 | 事件 | Go 包 / 回调 |
|---|---|---|
| `_IRTXSAPIObjEvents` | OnRecvMessage | `app.OnMessage`（事件 1，每批一次；`aggregate` 侧每批喂入）|
| `_IRTXSAPIObjEvents` | OnRecvMessage（合批后） | `app.OnMessageOnce`（事件 2，一条消息一次、接收人全量，标准档推荐；零丢失档用 `OnMessage` + 收件箱，见 `03`）|
| `_IRTXSAPIObjEvents` | OnAppStop | `app.OnStopped`（配合持续退避重连）|
| `_IRTXSAPIFileTransferMonitorEvents` | OnFileUploaded, OnDownloadComplete, OnDownloadFail | `filemon.OnUploaded` / `OnDownloadComplete` / `OnDownloadFailed`（IID/DISPID 运行时 `sink.Discover` 反查）|
| `_IRTXSAPISmsObjEvents` | 短信到达事件 | `sms`（未逐方法覆盖，经 Call 可达）|
| `_IRTXSAPIUserAuthObjEvents` | 认证事件 | `auth`（未逐方法覆盖，经 Call 可达）|

两个消息回调签名均为 `func(context.Context, *model.Message)`，在**独立 goroutine** 执行，
不阻塞 STA 泵。事件 2 默认 200ms 静默窗口，可通过 `app.Options.AggregateQuietPeriod`
调整、`AggregateFlushOnNewKey` 切 VB6 零延迟语义；`Run` 退出时冲刷最后一条。
详见 `04` §5.6。

## 三、工厂方法（IRTXSAPIRootObj）

| 工厂方法 | 返回对象 | Go 入口 |
|---|---|---|
| CreateAPIObj | IRTXSAPIObj | `app.New` |
| CreateAPIFileMonitorObj | IRTXSAPIFileTransferMonitor | `filemon.New` |
| CreateAPISmsObj | IRTXSAPISmsObj | `sms.New` |
| CreateAPIStateObj | IRTXSAPIStateObj | `state.New` |
| get_DeptManager / get_UserManager / get_OrgManager / get_DisGroupManager | 组织四对象 | `org.New` |
| get_RightManager | IRTXSAPIRightManager | `right.New` |
| get_UserAuthObj | IRTXSAPIUserAuthObj | `auth.New` |
| get_ExStateManager | IRTXSAPIExStateManager | `state.New` |
| CreateRTXSData / CreateRTXSDataCollection | Data / Collection | `data.New` / `NewCollection` |

## 四、已确认常量

| 常量 | 值 | 来源 |
|---|---|---|
| Root ProgID | `RTXSAPIRootObj.RTXSAPIRootObj` | 官方示例 + sample 实测 |
| App 事件 IID | `{419C3FFC-4342-4353-8321-C119DE237207}` | go-com S4 ITypeLib 反查 |
| OnRecvMessage DISPID | 1 | 同上 |
| OnAppStop DISPID | 2 | 同上 |
| 应用不存在错误码 | -12758 | 历史源码实测 |
| 错误启动状态 | -2136340283 | 同上 |
| 登录失败 | -17726 | 同上 |
| DISP_E_EXCEPTION | 0x80020009 | COM 标准 |

文件监控事件 IID/DISPID 不写死，`filemon` 运行时用 `sink.Discover` 反查（已实测可行）。

## 五、RTXServerApi 库（旧接口，兼容）

`第二章/第二节 RTXServerApi库参考`：功能列表 5 项（Is_User_Exit / Read_Number_of_Sms /
Read_Sms / Send_Sms / Sync_Orgstruct）+ RTXObject / Params 对象。
官方明确"主要用于兼容旧版本，以后不再扩展和更新"。
**本库第一版不包装**，如消费者有历史系统对接需求再补 `legacy/` 子包。
