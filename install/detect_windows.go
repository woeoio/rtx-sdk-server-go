//go:build windows

package install

import (
	"errors"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// ErrInstallDirNotFound 表示注册表里找不到 RTX Server 安装目录。
// 调用方（如 filefetch.New）应据此提示用户显式配置 InstallDir 并**拒绝启动**，
// 绝不可静默回退到猜测的默认路径——实测环境装在非默认盘（如 R:\），
// 用错路径会让每次附件复制都失败，故障被掩盖。
var ErrInstallDirNotFound = errors.New("install: 注册表未找到 RTX Server 安装目录")

const (
	// 服务端安装目录注册表位置（32 位程序在 64 位系统上读 WOW6432Node 视图）。
	serverKey     = `SOFTWARE\Tencent\RTXServer`
	serverKeyWow  = `SOFTWARE\WOW6432Node\Tencent\RTXServer`
	installDirVal = "INSTALLDIR"

	// 客户端安装目录（参考对照，本项目不用；HKLM\SOFTWARE\WOW6432Node\Tencent\RTXC → INSTDIR）。
	clientKey    = `SOFTWARE\WOW6432Node\Tencent\RTXC`
	clientDirVal = "INSTDIR"

	// DefaultServerDir 是 RTX Server 的常见默认安装路径，**仅供参考**。
	// 自 2026-12-09 起 Detect 不再自动回退到这里；显式配置 InstallDir 时若有把握可填它。
	DefaultServerDir = `C:\Program Files\Tencent\RTXServer`
)

// Detect 从注册表探测 RTX Server 安装目录（不猜默认路径）：
//  1. HKLM\SOFTWARE\Tencent\RTXServer\INSTALLDIR
//  2. HKLM\SOFTWARE\WOW6432Node\Tencent\RTXServer\INSTALLDIR（32 位视图兼容）
//
// 两处都找不到时返回 ErrInstallDirNotFound——由调用方决定拒绝启动，
// 本函数刻意不提供默认路径回退（见 ErrInstallDirNotFound 注释）。
//
// 注意：本项目编译为 386，天然是 32 位注册表视图，两个位置都要试。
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
	return "", ErrInstallDirNotFound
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
