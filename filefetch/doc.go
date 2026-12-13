// Package filefetch 提供"从消息附件的 FID 定位并复制 RTX 服务端物理文件"的
// 主力文件获取对象。它与 filemon（官方 SDK 文件监控）并存，消费者按需选择。
//
// 为什么是主力（实测证据见 docs/01-架构与边界.md §四）：
//   - 消息 Content 的 <File>/<Img> 节点已带齐 FID/Key/FileName/FileSize，
//     拿到 FID 即可定位物理文件，无需注册独占的文件监控对象、无需处理回调；
//   - RTX 服务端**源端**物理存储已实测：{installDir}\Files\Common\{fid[:2]}\{fid}.dat，
//     只有一级分片目录、文件名带连字符、内容为明文（唯一真相源：install.AttachmentPath）；
//   - **落盘端是另一套规则**：Fetch 先算源 MD5，再内容寻址写入
//     {destDir}/[{md5[:2]}/{md5[2:4]}/]{md5}.dat，统一 .dat 扩展名、与原始文件名无关；
//     需要保留原文件名请用 FetchTo（由调用方指定完整路径）。详见 Fetcher 接口注释与 docs/01 §四；
//   - 安装目录走注册表自动探测（HKLM\SOFTWARE\Tencent\RTXServer\INSTALLDIR，见 install 包）。
//
// 与 filemon 的分工（本包不调用 filemon，两者是消费者层面二选一的取件通道）：
//   - filefetch：主力。消息驱动、纯文件 IO、不受 SDK 64 槽位/独占约束；
//     前提 = 监控程序能访问 RTX 安装目录（同机或 UNC 共享）。
//     取件失败（文件尚未落盘/大小不符）时返回错误，由上层队列退避重试，本包无 DownloadFile 回退。
//   - filemon：SDK 官方文件监控通道，跨机投递事件不可达；是否使用由消费者决定。
//
// 本包不依赖 COM/go-com，是无状态的文件 IO 层；可脱离 SDK 会话独立使用与单测。
package filefetch
