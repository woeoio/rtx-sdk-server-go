// Package filemon 包装 IRTXSAPIFileTransferMonitor（文件监控对象）。
//
// 关键约束：
//   - 全系统同一时刻只允许一个文件监控对象，第二个会踢掉第一个；
//   - 事件 OnFileUploaded(UploadFileInfo, *VARIANT_BOOL pbDownload) 带 [out] 参数，
//     go-com/sink 当前 Event.Args 只读，回写 pbDownload 需先 spike（见 docs/01）；
//   - DownloadFile(FileID, FileKey, saveName) 要求程序与 RTX 服务器同机（SDK 已知 BUG）。
//
// 注意：本项目主链路"文件获取"走物理目录复制（install 包），文件监控对象仅作可选能力保留，
// 供将来"抓纯文件传输"等场景使用。详见 docs/01-架构与边界.md。
package filemon
