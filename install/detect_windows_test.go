package install

import (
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

func TestDetectReturnsPath(t *testing.T) {
	dir, err := Detect()
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if strings.TrimSpace(dir) == "" {
		t.Fatal("Detect 返回空路径")
	}
}
