# 02 SDK 对象 → Go 包映射表

> 依据：`viim/SDK文档/官方/01-server-sdk/第六章 ServerSDK API 参考/RTXServer SDK接口/`
> 与 `第二章/第一节 RTXSAPILib库参考/`。方法数为官方接口目录文件数（骨架阶段先列规模，实现期逐方法补齐）。

## 一、RTXSAPILib 库（新接口，推荐，本库主要包装对象）

| SDK 接口 | 方法数 | Go 包 | 状态 | 备注 |
|---|---|---|---|---|
| IRTXSAPIRootObj | 22 | `root` | 骨架 | 根对象/工厂/全局方法，最重要 |
| IRTXSAPIRootObj2 | 2 | `root` | 骨架 | 扩展根对象（get_OrgManager）|
| IRTXSAPIObj | 7 | `app` | 骨架 | 消息监控应用，注册/启动/重连/事件 |
| IRTXSAPIMessage | 16 | `app` / `model` | 骨架 | 属性读在 core，结果进 model；Key 在 Content 里由 xml 解析 |
| IRTXSAPIFileTransferMonitor | 3 | `filemon` | 骨架 | 官方文件监控（可选/回退；独占、同机、out 参数待 spike）|
| —（非 SDK 对象，本库自研） | — | **`filefetch`（主力）** | 骨架 | 消息附件 FID → 安装目录物理复制，无 COM，默认文件获取通道；返回 `Result{FID, LocalPath, MD5, ExistedOnDisk}` |
| IRTXSAPISmsObj | 7 | `sms` | 骨架 | 短信 |
| IRTXSAPIStateObj | 5 | `state` | 骨架 | 状态 |
| IRTXSAPIExStateManager | 6 | `state` | 骨架 | 扩展状态 |
| IRTXSAPIDeptManager | 17 | `org` | 骨架 | 部门 |
| IRTXSAPIUserManager | 15 | `org` | 骨架 | 用户 |
| IRTXSAPIOrgManager | 3 | `org` | 骨架 | 组织架构 |
| IRTXSAPIDisGroupManager | 13 | `org` | 骨架 | 讨论组 |
| IRTXSAPIRightManager | 17 | `right` | 骨架 | 权限 |
| IRTXSAPIUserAuthObj | 13 | `auth` | 骨架 | 认证 |
| IRTXSAPIUserAuthObj2 | 2 | `auth` | 骨架 | 认证扩展 |
| IRTXSAPIData | 19 | `data` | 骨架 | 通用数据容器 |
| IRTXSAPIDataCollection | 6 | `data` | 骨架 | 数据集合 |

## 二、事件接口 → Go 回调

| SDK 事件接口 | 事件 | Go 包 / 回调 |
|---|---|---|
| `_IRTXSAPIObjEvents` | OnRecvMessage, OnAppStop | `app.OnMessage` / `app.OnStopped` |
| `_IRTXSAPIFileTransferMonitorEvents` | OnFileUploaded, OnDownloadComplete, OnDownloadFail | `filemon.OnUploaded` / `OnDownloadComplete` / `OnDownloadFailed` |
| `_IRTXSAPISmsObjEvents` | 短信到达事件 | `sms`（实现期补）|
| `_IRTXSAPIUserAuthObjEvents` | 认证事件 | `auth`（实现期补）|

## 三、工厂方法（IRTXSAPIRootObj）

| 工厂方法 | 返回对象 | Go 入口（规划）|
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

文件监控事件 IID/DISPID：**未实测**，实现期用 `sink.Discover` 反查，不得凭事件顺序假定。

## 五、RTXServerApi 库（旧接口，兼容）

`第二章/第二节 RTXServerApi库参考`：功能列表 5 项（Is_User_Exit / Read_Number_of_Sms /
Read_Sms / Send_Sms / Sync_Orgstruct）+ RTXObject / Params 对象。
官方明确"主要用于兼容旧版本，以后不再扩展和更新"。
**本库第一版不包装**，如消费者有历史系统对接需求再补 `legacy/` 子包。
