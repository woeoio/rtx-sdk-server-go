// Package aggregate 提供"每批一条 → 每消息一条完整事件"的群聊分批聚合器。
//
// 背景（真机坑，见 docs/04 §5.5）：RTX 把超过 25 人的群聊/多人会话消息拆成多批
// OnRecvMessage 投递（480 人拆 18 批、100 人拆 4 批）。各批的 Key / im_message_id /
// 正文完全相同，只有 Receivers / DisGroupRecv（当批约 25 人）不同。
//
// 本包把原始批次聚合成一条完整消息：按 Message.DedupKey() 归组，合并所有批次的
// Receivers / DisGroupRecv 去重成全量接收人，附件按 FID 去重，静默窗口到期后
// 通过 OnMessageOnce 回调投递一次。这条回调就是"完整去重后的消息事件"，
// 对应 VB6 的 cRtxMsgMonitor.OnRecvMsgOnce 事件，但接收人是全量而非第一批的 25 人。
//
// 与 app 层的关系：app.OnMessage 是"事件 1"（原始、每批都调），
// app.OnMessageOnce 是"事件 2"（本包产出、每消息一次）。两者并行投递，消费层先定可靠性档位再选：
//   - 标准档（默认）：消息监控/入库用 OnMessageOnce，一条消息只入库一次且接收人完整；
//     注意它的聚合缓冲在本进程内存，硬崩溃会丢静默窗口内尚未回调的消息；
//   - 零丢失档（崩溃也不丢一条）：用 OnMessage 接原始批，回调内立即落持久化收件箱再返回，
//     然后自行 New(opts) 一个本包 Aggregator（Add/OnComplete/Close）合批落库、成功后删收件箱行。
//     自建实例与 app 内置实例互不干扰。范例见 rtx-msg-monitor 的 inbox.db；
//   - 需要逐批处理的场景（如按批回执）：用 OnMessage。
//
// 触发语义：默认"静默窗口"——某条消息最后一批到达后 QuietPeriod 内无新批次即认为齐了。
// 这比 VB6 的"下一条不同 ID 到达才冲刷"更健壮：VB6 靠推断，最后一条消息会卡住不触发；
// 本包用静默窗口保证每条消息（含最后一条）都能触发。FlushOnNewKey 可开启 VB6 式零延迟，
// 但消息交错到达时可能产生两次回调，默认关闭。
//
// 本包无状态依赖、无 COM 调用，Aggregator 可被多个 goroutine 安全调用；回调在独立
// goroutine 执行，不阻塞投递线程。Close() 会冲刷所有未决消息（含最后一条）。
package aggregate
