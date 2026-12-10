// Package immsg 提供 RTX IM 消息的纯 Go 构造工具：把消息内容（RTXMsg XML）与
// 消息包装（RTXCData）拼成可直接交给 app.SendMessage 的 Content 字符串。
//
// 来源：VB6 参考实现 _RtxSDK/RtxMsgData.bas（作者邓伟）。本包复刻其以下范式，
// 并修正了 VB6 里"字符串直接拼接不转义"的隐患：
//
//   - IMCreateContentFromText：把文本 + Font 包成 <RTXMsg Ver="1.0">；
//   - IM：构造 RTXCData 包（Mode / Content / im_message_id / Initiator / Key / Title
//     / DisGroupId / DisGroupRecv），其中 Key 是会话 GUID、im_message_id 是 16 随机字节；
//   - IMAck / SendAck：回执复用原消息的 Mode / Key / Title / DisGroupId，只换正文与颜色；
//   - IMLog：按单人 / 多人 / 群聊三种模式输出日志摘要。
//
// 关键语义（真机确认，见 _RtxSDK/数据格式/IM.md）：
//   - Key 是会话 GUID，不是消息 ID；回执必须复用原 Key 才会落在同一会话窗口；
//   - Title 群聊时是会话标题，SDK 来源的群消息可能没有 im_message_id，此时靠 Title 去重；
//   - im_message_id 是 16 字节，XML 里以 Base64 承载（Type="Buffer"）。
//
// 本包不依赖 COM / go-ole，可在任意平台编译与单测；产出的字符串直接传给
// app.SendMessage(receivers, xml) 即可发送。
package immsg
