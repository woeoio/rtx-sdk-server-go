//go:build windows

// Package install 探测 RTX Server 的安装目录，供"从物理文件目录复制附件"路径使用。
//
// 已确认事实（2026-12-09 真机实测）：
//   - 服务端注册表键：HKLM\SOFTWARE\Tencent\RTXServer，值名 INSTALLDIR
//     （从 R:\bin\BizMailServer.exe 二进制中提取；32 位视图可能落在 WOW6432Node 下）；
//   - 附件物理路径：{install_dir}\Files\Common\{FID[:2]}\{FID}.dat（明文，一级目录）；
//   - 同目录有同名 .ini 元数据（FileKey / RefCount / UploadTime），本项目不依赖。
//
// 本包无 go-com 依赖，只用 golang.org/x/sys/windows/registry。
package install
