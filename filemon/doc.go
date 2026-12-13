// Package filemon 包装 IRTXSAPIFileTransferMonitor（文件监控对象）。
//
// 关键约束（2026-12-13 实测纠正）：
//   - 全系统同一时刻只允许一个文件监控对象，第二个会踢掉第一个；
//   - OnFileUploaded 事件由 RTX **8003 文件服务端口**投递（不是 AppServer 的 8006，
//     8006 只收 APPMSG 消息）。Config.ServerPort 默认 8003，与 Session.ServerPort 独立；
//   - OnFileUploaded(bstrUploadFileInfo, *VARIANT_BOOL pbDownload) 的 [out] pbDownload
//     已通过 go-com v0.2.0 的 sink.SyncHandler 同步回写 True，让服务端保留源文件；
//   - FileKey 常含未转义的 < 和 "（如 "><4a#t|,6zHN$hk"），xml.ParseUploadFileInfo
//     已内建容错解析，标准 XML 失败时按属性顺序兜底提取；
//   - DownloadFile(FileID, FileKey, saveName) 把文件落到进程目录下的 TmpFiles/
//     子目录（saveName 建议用纯 FileID），要求程序与 RTX 服务器同机（SDK 已知限制）。
//
// 注意：本项目主链路"文件获取"仍走物理目录复制（install 包/filefetch）；文件监控对象
// 是经 2026-12-13 实测验证可用的可选实时通道，供"抓纯文件传输"等场景使用。
// 详见 docs/01-架构与边界.md。
package filemon
