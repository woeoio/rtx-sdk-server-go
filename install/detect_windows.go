//go:build windows

package install

const (
	// 服务端安装目录注册表位置（32 位程序在 64 位系统上读 WOW6432Node 视图）。
	serverKey    = `SOFTWARE\Tencent\RTXServer`
	serverKeyWow = `SOFTWARE\WOW6432Node\Tencent\RTXServer`
	installDirVal = "INSTALLDIR"

	// 客户端安装目录（参考对照，本项目不用；HKLM\SOFTWARE\WOW6432Node\Tencent\RTXC → INSTDIR）。
	clientKey    = `SOFTWARE\WOW6432Node\Tencent\RTXC`
	clientDirVal = "INSTDIR"

	// 找不到注册表时的默认回退路径。
	defaultServerDir = `C:\Program Files\Tencent\RTXServer`
)

// Detect 按优先级探测 RTX Server 安装目录：
//  1. HKLM\SOFTWARE\Tencent\RTXServer\INSTALLDIR
//  2. HKLM\SOFTWARE\WOW6432Node\Tencent\RTXServer\INSTALLDIR（32 位视图兼容）
//  3. 默认路径 C:\Program Files\Tencent\RTXServer
//
// 注意：本项目编译为 386，天然是 32 位注册表视图，两个位置都要试。
// TODO(实现期): 用 registry.OpenKey + registry.QUERY_VALUE 读取。
func Detect() (string, error) {
	panic("install.Detect: TODO — 实现期填充")
}

// AttachmentPath 返回附件 FID 对应的物理文件路径：
//   {installDir}\Files\Common\{fid[:2]}\{fid}.dat
//
// 真机实测：只有一级 {FID[:2]} 子目录，文件名是带连字符的 {FID}.dat，内容明文。
// TODO(实现期): 路径拼接 + 校验 fid 至少 2 字符。
func AttachmentPath(installDir, fid string) string {
	panic("install.AttachmentPath: TODO — 实现期填充")
}
