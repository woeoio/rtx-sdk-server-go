package filefetch

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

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

	local, sum, err := f.Fetch(att, "")
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if sum != helloMD5 {
		t.Fatalf("MD5 = %s, want %s", sum, helloMD5)
	}
	want := filepath.Join(dest, sum[:2], sum+".txt")
	if local != want {
		t.Fatalf("local = %q, want %q", local, want)
	}
	data, err := os.ReadFile(local)
	if err != nil || string(data) != "hello" {
		t.Fatalf("落盘内容 = %q, err = %v", data, err)
	}

	to := filepath.Join(t.TempDir(), "sub", "custom.dat")
	sum2, err := f.FetchTo(att, to)
	if err != nil || sum2 != helloMD5 {
		t.Fatalf("FetchTo: sum=%s err=%v", sum2, err)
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

func TestFetchMissingFile(t *testing.T) {
	f, err := New(Config{InstallDir: t.TempDir(), DestDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.Fetch(model.Attachment{FID: testFID}, ""); err == nil {
		t.Fatal("物理文件不存在时应返回错误，供上层回退 filemon")
	}
}
