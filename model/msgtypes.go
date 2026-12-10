package model

// RTX 内置消息类型常量，来自 VB6 参考实现 _RtxSDK/RtxMsgType.bas。
// 这些字符串是 RTX Server 与各客户端插件约定的 MsgType 标识：
// 监控应用注册时用 FilterRequestType 指定要监听哪一类，
// 主动发消息时用 app.Options.MsgType 指定投递到哪个客户端插件。
//
// 本项目主链路用 MsgTypeIM（Tencent.RTX.IM），其余类型列出以便消费者
// 扩展监听范围（如监听组织架构变更、系统消息、短信等），无需再翻 VB6 源码。
const (
	MsgTypeOrgStruct     = "Tencent.RTX.OrgStruct"     // 组织架构
	MsgTypeStore         = "Tencent.RTX.Store"         // 存储
	MsgTypeClientObjects = "Tencent.RTX.ClientObjects" // 客户端对象
	MsgTypeSession       = "Tencent.RTX.Session"       // 会话
	MsgTypeMDSession     = "Tencent.RTX.MDSession"     // 多人/多媒体会话
	MsgTypeUserSelector  = "Tencent.RTX.UserSelector"  // 用户选择器
	MsgTypeIM            = "Tencent.RTX.IM"            // IM 消息（本项目主链路）
	MsgTypeUserProfile   = "Tencent.RTX.UserProfile"   // 用户资料
	MsgTypeFileTransfer  = "Tencent.RTX.FileTransfer"  // 文件传输
	MsgTypeRTXLogin      = "Tencent.RTX.RTXLogin"      // 登录
	MsgTypeSms           = "Tencent.RTX.Sms"           // 手机短信
	MsgTypeConfig        = "Tencent.RTX.Config"        // 配置
	MsgTypeP2P           = "Tencent.RTX.P2P"           // 点对点
	MsgTypeSysMsg        = "Tencent.RTX.SYSMSG"        // 系统消息
	MsgTypeSearchUsers   = "Tencent.RTX.SearchUsers"   // 用户搜索
	MsgTypeLocalTab      = "Tencent.RTX.LocalTabManager"
	MsgTypeOffMsg        = "Tencent.RTX.OffMsgModule"
	MsgTypeUpdate        = "Tencent.RTX.UpdateModule"
	MsgTypeAlert         = "Tencent.RTX.Alert"     // 消息提醒
	MsgTypeBroadCast     = "Tencent.RTX.BroadCast" // 广播
	MsgTypeRTXCSDK       = "Tencent.RTX.RTXCSDK"
	MsgTypeWatcher       = "Tencent.RTX.Watcher"
	MsgTypeMsgManager    = "Tencent.RTX.MsgManager"
	MsgTypeRTXPhone      = "Tencent.RTX.RTXPhone"
	MsgTypeRightMgr      = "Tencent.RTX.RightMgr"
	MsgTypeUserDefine    = "Tencent.RTX.UserDefineWizard"
	MsgTypeRTXCPro       = "Tencent.RTX.RTXCPro"
	MsgTypeChangeState   = "Tencent.RTX.changestate" // 客户端状态
)
