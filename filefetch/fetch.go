//go:build windows

package filefetch

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/woeoio/rtx-sdk-server-go/install"
	"github.com/woeoio/rtx-sdk-server-go/model"
)

// Fetcher 是主力文件获取对象：输入消息附件（含 FID），输出复制到本地的可用文件。
//
// 定位：与 filemon.Monitor 平行的另一套文件获取通道，由消费者按需选择；
// 本包不持有 COM 会话、不占用 SDK 文件监控独占对象。
type Fetcher interface {
	// Fetch 根据附件 FID 定位 RTX 服务端物理文件并复制到 destDir。
	// 返回落盘路径与文件 MD5（自算，因 RTXCData 的 Hash 实测不可用于校验）。
	// 物理文件不存在/不可读时返回错误，调用方可回退 filemon.DownloadFile。
	Fetch(a model.Attachment, destDir string) (localPath string, md5hex string, err error)

	// FetchTo 复制到指定完整路径（destPath），用于自定义落盘命名/分目录策略。
	FetchTo(a model.Attachment, destPath string) (md5hex string, err error)
}

// Config 是 Fetcher 的配置。
type Config struct {
	// InstallDir 是 RTX Server 安装目录，**可选**：
	//   1. 显式指定 → 优先使用它（适合 RTX 装在非默认路径、或跨机 UNC 共享场景）；
	//   2. 留空 → 用 install.Detect() 读注册表（服务端 RTXServer\INSTALLDIR）；
	//   3. 两者都没有 → New 返回错误，调用方应拒绝启动服务。
	// 注意： Detect 找不到时不会回退默认路径（避免用错路径掩盖故障）。
	InstallDir string

	// DestDir 是复制落盘根目录。必填（空则 New 返回错误）。
	DestDir string

	// ShardByMD5 为 true 时按 md5 前 2 位分目录落盘（默认推荐，便于去重）。
	ShardByMD5 bool
}

type fetcher struct {
	installDir string
	destDir    string
	shard      bool
}

// New 创建主力文件获取对象。
//
// 安装目录按三层决策（fail-fast，见 Config.InstallDir）：
//  1. cfg.InstallDir 显式配置 → 优先；
//  2. 留空 → install.Detect() 读注册表；
//  3. 注册表也找不到 → 返回错误，**调用方应据此拒绝启动服务**。
//
// 确定路径后校验目录存在——配置写错（含 UNC 共享未挂载）在启动期就暴露，
// 不要等到运行时每次复制才失败。
func New(cfg Config) (Fetcher, error) {
	dest := strings.TrimSpace(cfg.DestDir)
	if dest == "" {
		return nil, fmt.Errorf("filefetch: DestDir 不能为空")
	}
	dir := strings.TrimSpace(cfg.InstallDir)
	if dir == "" {
		detected, err := install.Detect()
		if err != nil {
			return nil, fmt.Errorf("filefetch: 无法确定 RTX 安装目录（请显式配置 InstallDir，否则拒绝启动服务）: %w", err)
		}
		dir = detected
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("filefetch: RTX 安装目录 %q 不存在或不可访问（请检查 InstallDir / 共享挂载，否则拒绝启动服务）", dir)
	}
	return &fetcher{installDir: dir, destDir: dest, shard: cfg.ShardByMD5}, nil
}

// Fetch 从安装目录复制附件到 destDir；destDir 为空则用 Config.DestDir。
func (f *fetcher) Fetch(a model.Attachment, destDir string) (string, string, error) {
	src := install.AttachmentPath(f.installDir, a.FID)
	if src == "" {
		return "", "", fmt.Errorf("filefetch: 非法 FID %q", a.FID)
	}
	dest := destDir
	if strings.TrimSpace(dest) == "" {
		dest = f.destDir
	}
	tmp, sum, err := copyToTemp(src, dest)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = os.Remove(tmp) }()

	outDir := dest
	if f.shard {
		outDir = filepath.Join(dest, sum[:2])
		if err := os.MkdirAll(outDir, 0755); err != nil {
			return "", "", err
		}
	}
	ext := filepath.Ext(a.Name)
	if ext == "" {
		ext = ".dat"
	}
	local := filepath.Join(outDir, sum+ext)
	if err := os.Rename(tmp, local); err != nil {
		return "", "", err
	}
	return local, sum, nil
}

// FetchTo 复制到调用方指定的完整路径。
func (f *fetcher) FetchTo(a model.Attachment, destPath string) (string, error) {
	src := install.AttachmentPath(f.installDir, a.FID)
	if src == "" {
		return "", fmt.Errorf("filefetch: 非法 FID %q", a.FID)
	}
	if strings.TrimSpace(destPath) == "" {
		return "", fmt.Errorf("filefetch: destPath 不能为空")
	}
	tmp, sum, err := copyToTemp(src, filepath.Dir(destPath))
	if err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(tmp) }()
	if err := os.Rename(tmp, destPath); err != nil {
		return "", err
	}
	return sum, nil
}

// copyToTemp 流式复制物理文件到目标目录下的临时文件并计算 MD5。
// 先写临时文件再改名，避免消费者读到半截文件。
func copyToTemp(src, dir string) (tmpPath, sum string, err error) {
	in, err := os.Open(src)
	if err != nil {
		return "", "", fmt.Errorf("filefetch: 打开物理文件失败（可回退 filemon.DownloadFile）: %w", err)
	}
	defer in.Close()

	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", "", err
	}
	tmp, err := os.CreateTemp(dir, ".filefetch-*.part")
	if err != nil {
		return "", "", err
	}
	h := md5.New()
	if _, err := io.Copy(io.MultiWriter(tmp, h), in); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return "", "", err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return "", "", err
	}
	return tmp.Name(), hex.EncodeToString(h.Sum(nil)), nil
}

// LocalPath 计算某 FID 在 RTX 服务端的物理路径（{installDir}\Files\Common\{fid[:2]}\{fid}.dat）。
// 导出以便消费者排查；薄封装 install.AttachmentPath（唯一路径规则真相源）。
func LocalPath(installDir, fid string) string {
	return install.AttachmentPath(installDir, fid)
}

// SumMD5 流式计算文件 MD5（去重键/落盘分目录依据），避免大文件全量入内存。
func SumMD5(r io.Reader) (string, error) {
	h := md5.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
