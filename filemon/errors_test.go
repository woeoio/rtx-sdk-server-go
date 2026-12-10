package filemon

import "testing"

func TestIsPermanentDownloadError(t *testing.T) {
	cases := []struct {
		code int64
		want bool
	}{
		{-19908, true},  // VB6: FileID/FileKey 有误
		{-12758, false}, // 应用不存在（非下载码）
		{0, false},
		{-19909, false}, // 相邻码不能误判
	}
	for _, c := range cases {
		if got := IsPermanentDownloadError(c.code); got != c.want {
			t.Errorf("IsPermanentDownloadError(%d)=%v want %v", c.code, got, c.want)
		}
	}
}

func TestDescribeDownloadError(t *testing.T) {
	if got := DescribeDownloadError(-19908); got == "" {
		t.Error("永久错误描述为空")
	}
	if got := DescribeDownloadError(-12345); got == "" {
		t.Error("普通错误描述为空")
	}
}
