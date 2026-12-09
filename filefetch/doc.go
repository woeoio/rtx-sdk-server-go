// Package filefetch 提供"从消息附件的 FID 定位并复制 RTX 服务端物理文件"的
// 主力文件获取对象。它与 filemon（官方 SDK 文件监控）并存，消费者按需选择。
//
// 为什么是主力（实测证据见 docs/01-架构与边界.md §四）：
//   - 消息 Content 的 <File>/<Img> 节点已带齐 FID/Key/FileName/FileSize，
//     拿到 FID 即可定位物理文件，无需注册独占的文件监控对象、无需处理回调；
//   - RTX 服务端物理存储已实测：{installDir}\Files\Common\{fid[:2]}\{fid}.dat，
//     只有一级分片目录、文件名带连字符、内容为明文，直接复制即得原文件；
//   - 安装目录走注册表自动探测（HKLM\SOFTWARE\Tencent\RTXServer\INSTALLDIR，见 install 包）。
//
// 与 filemon 的分工：
//   - filefetch：主力。消息驱动、纯文件 IO、不受 SDK 64 槽位/独占约束；
//     前提 = 监控程序能访问 RTX 安装目录（同机或 UNC 共享）。
//   - filemon：可选/回退。SDK DownloadFile 走官方通道，适合抓"纯文件上传"
//     或物理目录不可达的场景；代价 = 独占对象 + 同机 + out 参数 spike。
//
// 本包不依赖 COM/go-com，是无状态的文件 IO 层；可脱离 SDK 会话独立使用与单测。
package filefetch
