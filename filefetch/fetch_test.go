package filefetch

import (
	"os"
	"path/filepath"
	"testing"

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

func TestFetchMissingFile(t *testing.T) {
	f, err := New(Config{InstallDir: t.TempDir(), DestDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.Fetch(model.Attachment{FID: testFID}, ""); err == nil {
		t.Fatal("物理文件不存在时应返回错误，供上层回退 filemon")
	}
}
