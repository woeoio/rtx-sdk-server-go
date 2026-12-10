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

// Result 是自包含的文件获取结果：消费者拿到即可回写，无需额外携带输入附件。
// 字段语义与定型文档见 docs/04 §3.3 / §6。
type Result struct {
	FID           string // 回显输入附件的 FID；文件与消息记录是多对多，回写靠它批量定位
	LocalPath     string // 落地路径（FetchTo 时为 destPath）
	MD5           string // 自算内容摘要，文件去重键 / 落盘命名依据
	ExistedOnDisk bool   // 落盘前目标已存在且大小吻合；FetchTo 恒 false（它不判重）
}

// Fetcher 是主力文件获取对象：输入消息附件（含 FID），输出复制到本地的可用文件。
//
// 定位：与 filemon.Monitor 平行的另一套文件获取通道，由消费者按需选择；
// 本包不持有 COM 会话、不占用 SDK 文件监控独占对象。
type Fetcher interface {
	// Fetch 根据附件 FID 定位 RTX 服务端物理文件，复制到 destDir 并自行命名。
	//
	// 参数 destDir 是"目录"，不是完整文件路径——函数会自己拼出最终文件名。
	// 落盘规则（内容寻址 CAS）：{destDir}/[{md5[:2]}/{md5[2:4]}/]{md5}.dat
	//   - 文件名统一为 MD5 + ".dat"，与原始文件名无关：同一物理文件即使被改名转发，
	//     MD5 相同就落到同一路径，去重必然成立（若沿用原扩展名会落出多个副本）。
	//   - 分片由 Config.ShardByMD5 控制，开启时用 MD5 前 4 位分两级目录
	//     （每级 2 个十六进制字符，最多 16×16 个一级桶，避免单层 256 桶在大文件池里暴涨）。
	//   - 落盘前判重：目标已存在且大小与 a.Size 吻合则跳过复制，
	//     Result.ExistedOnDisk=true；大小不符视为损坏文件，重新原子复制覆盖。
	//
	// 传入完整文件路径（如 "D:/files/a.dll"）会被当作目录，
	// 拼出 "D:/files/a.dll/{md5}.dat" 这样的嵌套路径——需要自定义文件名请改用 FetchTo。
	// 物理文件不存在/不可读时返回错误，调用方可回退 filemon.DownloadFile。
	Fetch(a model.Attachment, destDir string) (Result, error)

	// FetchTo 复制到 destPath 指定的"完整文件路径"（含文件名），命名权完全在调用方。
	//
	// 与 Fetch 的区别：
	//   - destPath 是完整路径（如 "D:/files/原名.dll"），不做 MD5 命名、不分目录；
	//   - 不判重，Result.ExistedOnDisk 恒 false，每次都原子覆盖写；
	//   - 适合保留原始文件名、按业务维度（日期/发送人）分目录等自定义策略。
	//
	// 传入一个目录（如 "D:/files/"）会尝试把目录当文件覆盖写，通常失败。
	FetchTo(a model.Attachment, destPath string) (Result, error)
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

	// ShardByMD5 为 true 时按 MD5 前 4 位分两级目录落盘（md5[:2]/md5[2:4]/），
	// 推荐开启：单层 256 桶在大文件池里个别桶文件数会暴涨，两级共 65536 桶更均匀。
	// 仅影响 Fetch；FetchTo 的落盘路径由调用方完全指定，不受此开关影响。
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
//
// 定型流程（见 docs/04 §5.3）：**先读源算 MD5 → 拼目标路径 → 落盘前判重 → 未命中才复制**。
// 目标文件名就是 MD5，必须先拿到它才能判重——这是"先算 MD5"而非"边复制边算"的根本原因。
// 落盘布局见 Fetcher.Fetch 接口注释：统一 .dat + 可选两级分片，内容寻址。
func (f *fetcher) Fetch(a model.Attachment, destDir string) (Result, error) {
	src := install.AttachmentPath(f.installDir, a.FID)
	if src == "" {
		return Result{}, fmt.Errorf("filefetch: 非法 FID %q", a.FID)
	}
	dest := destDir
	if strings.TrimSpace(dest) == "" {
		dest = f.destDir
	}

	// 1. 先读源算 MD5（只读不写盘）。这一步本身就是一次完整读——判重的必要代价，
	//    但它让"重复文件"能跳过整个写盘动作。
	sum, err := fileMD5(src)
	if err != nil {
		return Result{}, err
	}

	// 2. 用 MD5 拼出最终目标路径（内容寻址：同一内容必然同一路径）。
	//    文件名统一 .dat，不带原始扩展名——否则同一文件被改名转发时 MD5 相同、
	//    扩展名不同，会落出多个副本，判重失效。需要保留原名请走 FetchTo。
	outDir := dest
	if f.shard {
		outDir = filepath.Join(dest, sum[:2], sum[2:4]) // 两级分片，避免单层 256 桶暴涨
	}
	local := filepath.Join(outDir, sum+".dat")

	// 3. 落盘前检测：目标已存在且大小吻合 → 命中，直接返回，零写盘。
	//    大小不符视为半截/损坏文件，落入下方覆盖流程。
	if info, err := os.Stat(local); err == nil && info.Mode().IsRegular() {
		if a.Size <= 0 || info.Size() == a.Size {
			return Result{FID: a.FID, LocalPath: local, MD5: sum, ExistedOnDisk: true}, nil
		}
	}

	// 4. 未命中：原子复制到目标（目标目录内 .part → rename，避免半截文件）
	if err := copyAtomic(src, local); err != nil {
		return Result{}, err
	}
	return Result{FID: a.FID, LocalPath: local, MD5: sum}, nil
}

// FetchTo 复制到调用方指定的完整路径（自定义命名/分目录）。
// 目标路径不是 MD5 命名的，"同名即同内容"前提不成立，故这里不做判重，直接原子覆盖。
func (f *fetcher) FetchTo(a model.Attachment, destPath string) (Result, error) {
	src := install.AttachmentPath(f.installDir, a.FID)
	if src == "" {
		return Result{}, fmt.Errorf("filefetch: 非法 FID %q", a.FID)
	}
	if strings.TrimSpace(destPath) == "" {
		return Result{}, fmt.Errorf("filefetch: destPath 不能为空")
	}
	sum, err := fileMD5(src)
	if err != nil {
		return Result{}, err
	}
	if err := copyAtomic(src, destPath); err != nil {
		return Result{}, err
	}
	return Result{FID: a.FID, LocalPath: destPath, MD5: sum}, nil
}

// fileMD5 流式读取源文件计算 MD5，只读不写盘。
// 独立出来是为了在"复制之前"就拿到 MD5——目标文件名与判重都依赖它。
func fileMD5(path string) (string, error) {
	in, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("filefetch: 打开物理文件失败（可回退 filemon.DownloadFile）: %w", err)
	}
	defer in.Close()
	return SumMD5(in)
}

// copyAtomic 流式复制 src 到 dst：先写 dst 同目录的 .part 临时文件再 rename。
// rename 在同一文件系统内是原子的，消费者不会读到半截文件。
// 注意这里不再"边复制边算 MD5"——MD5 已在 fileMD5 阶段独立算出。
func copyAtomic(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("filefetch: 打开物理文件失败（可回退 filemon.DownloadFile）: %w", err)
	}
	defer in.Close()

	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	tmp := dst + ".part"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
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
