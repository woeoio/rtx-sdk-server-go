package install

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestAttachmentPath(t *testing.T) {
	const fid = "8CCAB2FC-F9B0-4287-A985-D0A4249570D1"
	got := AttachmentPath(`R:\`, fid)
	want := filepath.Join(`R:\`, "Files", "Common", "8C", fid+".dat")
	if got != want {
		t.Fatalf("AttachmentPath = %q, want %q", got, want)
	}
}

func TestAttachmentPathRejectsBadFID(t *testing.T) {
	for _, fid := range []string{"", "A", `..\evil`, `a\b`, ".."} {
		if got := AttachmentPath(`R:\`, fid); got != "" {
			t.Fatalf("fid %q 应被拒绝，得到 %q", fid, got)
		}
	}
	if got := AttachmentPath("", "8CCAB2FC"); got != "" {
		t.Fatalf("空 installDir 应返回空串，得到 %q", got)
	}
}

func TestDetectRegistryOrNotFound(t *testing.T) {
	// 开发机通常没装 RTX Server，注册表键不存在是正常情况：
	// 此时必须返回 ErrInstallDirNotFound（供上层拒绝启动），不得静默回退默认路径。
	dir, err := Detect()
	if errors.Is(err, ErrInstallDirNotFound) {
		if strings.TrimSpace(dir) != "" {
			t.Fatalf("未找到时应返回空路径，得到 %q", dir)
		}
		return
	}
	if err != nil {
		t.Fatalf("Detect 返回非预期错误: %v", err)
	}
	if strings.TrimSpace(dir) == "" {
		t.Fatal("探测成功时不应返回空路径")
	}
}
