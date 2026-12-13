package filefetch

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/woeoio/rtx-sdk-server-go/install"
	"github.com/woeoio/rtx-sdk-server-go/model"
)

const (
	testFID  = "A5BCA43C-1111-2222-3333-D2C172C6A363"
	helloMD5 = "5d41402abc4b2a76b9719d911017c592"
)

func setupSource(t *testing.T, installDir string) {
	t.Helper()
	dir := filepath.Join(installDir, "Files", "Common", testFID[:2])
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, testFID+".dat"), []byte("hello"), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestFetchAndFetchTo(t *testing.T) {
	installDir := t.TempDir()
	setupSource(t, installDir)
	dest := t.TempDir()

	f, err := New(Config{InstallDir: installDir, DestDir: dest, ShardByMD5: true})
	if err != nil {
		t.Fatal(err)
	}
	att := model.Attachment{FID: testFID, Name: "hello.txt"}

	res, err := f.Fetch(att, "")
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if res.FID != testFID {
		t.Fatalf("FID = %q, want %q", res.FID, testFID)
	}
	if res.ExistedOnDisk {
		t.Fatal("首次 Fetch 不应命中磁盘")
	}
	if res.MD5 != helloMD5 {
		t.Fatalf("MD5 = %s, want %s", res.MD5, helloMD5)
	}
	// 内容寻址：统一 .dat 扩展名（不带原始 .txt），MD5 前 4 位分两级目录
	want := filepath.Join(dest, res.MD5[:2], res.MD5[2:4], res.MD5+".dat")
	if res.LocalPath != want {
		t.Fatalf("local = %q, want %q", res.LocalPath, want)
	}
	data, err := os.ReadFile(res.LocalPath)
	if err != nil || string(data) != "hello" {
		t.Fatalf("落盘内容 = %q, err = %v", data, err)
	}

	to := filepath.Join(t.TempDir(), "sub", "custom.dat")
	res2, err := f.FetchTo(att, to)
	if err != nil {
		t.Fatalf("FetchTo: %v", err)
	}
	if res2.FID != testFID || res2.LocalPath != to || res2.MD5 != helloMD5 || res2.ExistedOnDisk {
		t.Fatalf("FetchTo 结果不符: %+v", res2)
	}
	if data, err := os.ReadFile(to); err != nil || string(data) != "hello" {
		t.Fatalf("FetchTo 落盘内容 = %q, err = %v", data, err)
	}
}

func TestNewRejectsEmptyDestDir(t *testing.T) {
	if _, err := New(Config{}); err == nil {
		t.Fatal("空 DestDir 应返回错误")
	}
}

func TestNewRejectsMissingInstallDir(t *testing.T) {
	// 显式配置一个不存在的目录：应在 New 阶段就失败（启动期暴露），
	// 不要拖到 Fetch 时才发现每次复制都失败。
	missing := filepath.Join(t.TempDir(), "no-such-dir")
	if _, err := New(Config{InstallDir: missing, DestDir: t.TempDir()}); err == nil {
		t.Fatal("InstallDir 目录不存在时应返回错误")
	}
}

func TestNewNoConfigFailsWhenRegistryMissing(t *testing.T) {
	// 未显式配置、且本机注册表无 RTX Server 时：New 必须返回 ErrInstallDirNotFound，
	// 供上层拒绝启动（而非静默用默认路径蒙混过关）。
	// 若开发机恰好装了 RTX Server 且注册表有值，则跳过此断言。
	_, regErr := install.Detect()
	if regErr == nil {
		t.Skip("本机注册表存在 RTX Server 安装目录，跳过未配置场景")
	}
	if !errors.Is(regErr, install.ErrInstallDirNotFound) {
		t.Fatalf("Detect 返回非预期错误: %v", regErr)
	}
	_, err := New(Config{DestDir: t.TempDir()})
	if !errors.Is(err, install.ErrInstallDirNotFound) {
		t.Fatalf("未配置且注册表缺失时应返回 ErrInstallDirNotFound，得到: %v", err)
	}
}

func TestFetchSkipsCopyWhenTargetExists(t *testing.T) {
	// 落盘前检测：目标已存在且大小吻合 → 直接复用，不覆盖内容（零写盘）。
	installDir := t.TempDir()
	setupSource(t, installDir) // 源内容是 "hello"，MD5 = helloMD5
	dest := t.TempDir()

	// 预置同 MD5 名的目标文件，内容与源不同但大小相同（5 字节）→ 应被复用、不被覆盖
	existing := filepath.Join(dest, helloMD5[:2], helloMD5[2:4], helloMD5+".dat")
	if err := os.MkdirAll(filepath.Dir(existing), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(existing, []byte("WORLD"), 0644); err != nil {
		t.Fatal(err)
	}

	f, err := New(Config{InstallDir: installDir, DestDir: dest, ShardByMD5: true})
	if err != nil {
		t.Fatal(err)
	}
	res, err := f.Fetch(model.Attachment{FID: testFID, Name: "hello.txt", Size: 5}, "")
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if res.MD5 != helloMD5 || res.LocalPath != existing {
		t.Fatalf("命中路径/MD5 不符: local=%q MD5=%q", res.LocalPath, res.MD5)
	}
	if !res.ExistedOnDisk {
		t.Fatal("命中已有文件应置 ExistedOnDisk=true")
	}
	data, _ := os.ReadFile(res.LocalPath)
	if string(data) != "WORLD" {
		t.Fatalf("已存在文件被覆盖，内容=%q", data)
	}
}

func TestFetchOverwritesCorruptTarget(t *testing.T) {
	// 目标存在但大小与 FileSize 不符 → 视为半截文件，重新复制覆盖。
	installDir := t.TempDir()
	setupSource(t, installDir)
	dest := t.TempDir()
	existing := filepath.Join(dest, helloMD5[:2], helloMD5[2:4], helloMD5+".dat")
	if err := os.MkdirAll(filepath.Dir(existing), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(existing, []byte("X"), 0644); err != nil { // 大小 1 ≠ 5
		t.Fatal(err)
	}
	f, err := New(Config{InstallDir: installDir, DestDir: dest, ShardByMD5: true})
	if err != nil {
		t.Fatal(err)
	}
	res, err := f.Fetch(model.Attachment{FID: testFID, Name: "hello.txt", Size: 5}, "")
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if res.ExistedOnDisk {
		t.Fatal("损坏目标被重新复制，不应标记磁盘命中")
	}
	data, _ := os.ReadFile(res.LocalPath)
	if string(data) != "hello" {
		t.Fatalf("损坏目标未被覆盖，内容=%q", data)
	}
}

func TestFetchCasIgnoresOriginalExtension(t *testing.T) {
	// 内容寻址意图：同一物理文件以不同原始文件名/扩展名到达，MD5 相同 => 同一落盘路径
	// （统一 .dat）。若沿用原扩展名会落出 .dll/.txt/.dat 多个副本，去重失效。
	installDir := t.TempDir()
	setupSource(t, installDir) // 源内容 "hello"，MD5=helloMD5
	dest := t.TempDir()
	f, err := New(Config{InstallDir: installDir, DestDir: dest, ShardByMD5: true})
	if err != nil {
		t.Fatal(err)
	}

	// 第一次以 .dll 名义获取
	r1, err := f.Fetch(model.Attachment{FID: testFID, Name: "x.dll"}, "")
	if err != nil {
		t.Fatal(err)
	}
	// 第二次以 .txt 名义获取同名内容
	r2, err := f.Fetch(model.Attachment{FID: testFID, Name: "y.txt"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if r1.LocalPath != r2.LocalPath {
		t.Fatalf("同一 MD5 应落同一路径: %q vs %q", r1.LocalPath, r2.LocalPath)
	}
	if filepath.Ext(r1.LocalPath) != ".dat" {
		t.Fatalf("落盘应统一 .dat 扩展名，实际 %q", r1.LocalPath)
	}
	if !r2.ExistedOnDisk {
		t.Fatal("第二次获取同内容应命中磁盘判重")
	}
	want := filepath.Join(dest, helloMD5[:2], helloMD5[2:4], helloMD5+".dat")
	if r1.LocalPath != want {
		t.Fatalf("分片路径不符: got %q want %q", r1.LocalPath, want)
	}
}

func TestFetchMissingFile(t *testing.T) {
	f, err := New(Config{InstallDir: t.TempDir(), DestDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Fetch(model.Attachment{FID: testFID}, ""); err == nil {
		t.Fatal("物理文件不存在时应返回错误，供上层队列退避重试")
	}
}

// TestFetchRejectsSizeMismatch 源文件还没落盘完（实际字节数 ≠ 声明大小）时必须报错，
// 且不能算出半截内容的 MD5 落盘——交给上层队列按退避重试，等 .dat 写完再取。
// 这是 RTX 服务端 .dat 落盘延迟（极小文件约 3:11、大文件渐进写入）的关键保护。
func TestFetchRejectsSizeMismatch(t *testing.T) {
	installDir := t.TempDir()
	setupSource(t, installDir) // 源实际是 "hello" = 5 字节
	dest := t.TempDir()
	f, err := New(Config{InstallDir: installDir, DestDir: dest, ShardByMD5: true})
	if err != nil {
		t.Fatal(err)
	}

	// 声明 100 字节（模拟文件仍在写入中），应失败
	_, err = f.Fetch(model.Attachment{FID: testFID, Name: "hello.txt", Size: 100}, "")
	if err == nil {
		t.Fatal("源文件大小与声明不符时应返回错误")
	}
	if !strings.Contains(err.Error(), "大小校验失败") {
		t.Fatalf("错误信息应指出大小校验失败，得到: %v", err)
	}

	// 失败不应留下任何真正落盘的 .dat（MD5 阶段就拒绝了）。
	// .staging 临时目录本身可能存在（streamToPart 创建），但里面应是空的。
	filepath.Walk(dest, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && filepath.Ext(path) == ".dat" {
			t.Errorf("大小不符时不应落盘 .dat，却有 %s", path)
		}
		if err == nil && !info.IsDir() && strings.HasPrefix(filepath.Base(path), "part-") {
			t.Errorf("大小不符时不应残留临时文件 %s", path)
		}
		return nil
	})

	// 声明小于实际（模拟截断）同样拒绝
	if _, err := f.Fetch(model.Attachment{FID: testFID, Name: "hello.txt", Size: 3}, ""); err == nil {
		t.Fatal("声明大小小于实际时应返回错误")
	}
}

// TestFetchToRejectsSizeMismatch FetchTo 也要做同样的大小校验，且不留下 .part 残file。
func TestFetchToRejectsSizeMismatch(t *testing.T) {
	installDir := t.TempDir()
	setupSource(t, installDir)
	dest := filepath.Join(t.TempDir(), "custom.dat")
	f, err := New(Config{InstallDir: installDir, DestDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.FetchTo(model.Attachment{FID: testFID, Size: 999}, dest); err == nil {
		t.Fatal("FetchTo 大小不符时应返回错误")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("大小不符时目标文件不应存在，err=%v", err)
	}
	if _, err := os.Stat(dest + ".part"); !os.IsNotExist(err) {
		t.Fatalf("大小不符时不应残留 .part，err=%v", err)
	}
}

// TestFetchSizeZeroStillChecksStability 未声明大小（Size=0，消息头常见）时，
// 不再"跳过校验"——仍靠文件自身稳定性判定（读前/读后 stat + 实际字节数三者一致）。
// 稳定文件应成功；这正是修复的盲区：最需要防空壳的小附件恰恰 size 常为 0。
func TestFetchSizeZeroStillChecksStability(t *testing.T) {
	installDir := t.TempDir()
	setupSource(t, installDir)
	dest := t.TempDir()
	f, err := New(Config{InstallDir: installDir, DestDir: dest})
	if err != nil {
		t.Fatal(err)
	}
	res, err := f.Fetch(model.Attachment{FID: testFID, Name: "hello.txt"}, "")
	if err != nil {
		t.Fatalf("Size=0 且文件稳定时应成功，得到: %v", err)
	}
	data, _ := os.ReadFile(res.LocalPath)
	if string(data) != "hello" {
		t.Fatalf("Size=0 落盘内容不符: %q", data)
	}
}

// TestFileMD5SizedDetectsGrowingFile 读到一半仍在增长的文件必须被拒绝——
// 这是 size=0 消息头场景下唯一能识别"写入中"的依据。用 goroutine 边追加边读制造竞态。
func TestFileMD5SizedDetectsGrowingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "growing.dat")
	// 预置一块内容，随后在读取期间持续追加。
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), 1<<20), 0644); err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0644)
		if err != nil {
			return
		}
		defer f.Close()
		for {
			select {
			case <-stop:
				return
			default:
				_, _ = f.Write(bytes.Repeat([]byte("y"), 64<<10))
				time.Sleep(time.Millisecond)
			}
		}
	}()
	// 多次尝试：只要有一次被稳定性判定拒绝即证明保护生效（读得足够快时可能恰好稳定）。
	caught := false
	staging := filepath.Join(t.TempDir(), stagingDir)
	for i := 0; i < 20; i++ {
		part, _, _, err := streamToPart(path, staging, 0)
		if err != nil {
			_ = os.Remove(part)
			caught = true
			break
		}
		_ = os.Remove(part)
	}
	close(stop)
	wg.Wait()
	if !caught {
		t.Fatal("文件在读取期间持续增长，稳定性判定却从未拒绝")
	}
}

// TestCleanupStagingOnNew 启动期清理崩溃残留的临时文件（.staging/part-* 与旧版 *.dat.part）。
func TestCleanupStagingOnNew(t *testing.T) {
	installDir := t.TempDir()
	setupSource(t, installDir)
	dest := t.TempDir()
	staging := filepath.Join(dest, stagingDir)
	if err := os.MkdirAll(staging, 0755); err != nil {
		t.Fatal(err)
	}
	// 造两类残留。
	if err := os.WriteFile(filepath.Join(staging, "part-stale1"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	shard := filepath.Join(dest, "aa", "bb")
	if err := os.MkdirAll(shard, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shard, "deadbeef.dat.part"), []byte("y"), 0644); err != nil {
		t.Fatal(err)
	}
	// 正常文件不应被清掉。
	normal := filepath.Join(shard, "keep.dat")
	if err := os.WriteFile(normal, []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}

	if _, err := New(Config{InstallDir: installDir, DestDir: dest}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(staging, "part-stale1")); !os.IsNotExist(err) {
		t.Fatalf(".staging/part-* 未清理: %v", err)
	}
	if _, err := os.Stat(filepath.Join(shard, "deadbeef.dat.part")); !os.IsNotExist(err) {
		t.Fatalf("旧版 .dat.part 未清理: %v", err)
	}
	if _, err := os.Stat(normal); err != nil {
		t.Fatalf("正常 .dat 被误删: %v", err)
	}
}

