//go:build windows

package install

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	// 服务端安装目录注册表位置（32 位程序在 64 位系统上读 WOW6432Node 视图）。
	serverKey     = `SOFTWARE\Tencent\RTXServer`
	serverKeyWow  = `SOFTWARE\WOW6432Node\Tencent\RTXServer`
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
// 注册表缺失/无权限不视为错误，按设计回退；调用方无需特殊处理。
func Detect() (string, error) {
	for _, key := range []string{serverKey, serverKeyWow} {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, key, registry.QUERY_VALUE)
		if err != nil {
			continue // 32/64 位视图只有一个存在很正常
		}
		value, _, err := k.GetStringValue(installDirVal)
		_ = k.Close()
		if err == nil {
			if dir := strings.TrimSpace(value); dir != "" {
				return filepath.Clean(dir), nil
			}
		}
	}
	return defaultServerDir, nil
}

// AttachmentPath 返回附件 FID 对应的物理文件路径：
//
//	{installDir}\Files\Common\{fid[:2]}\{fid}.dat
//
// 真机实测：只有一级 {FID[:2]} 子目录，文件名是带连字符的 {FID}.dat，内容明文。
// FID 非法（长度 < 2 或含路径分隔符）时返回空串——调用方据此回退 SDK DownloadFile。
func AttachmentPath(installDir, fid string) string {
	if len(fid) < 2 || strings.ContainsAny(fid, `/\`) || strings.Contains(fid, "..") {
		return ""
	}
	if strings.TrimSpace(installDir) == "" {
		return ""
	}
	return filepath.Join(installDir, "Files", "Common", fid[:2], fid+".dat")
}
