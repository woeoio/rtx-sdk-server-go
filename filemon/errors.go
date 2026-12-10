package filemon

// 下载失败码语义，来自 VB6 参考实现 cRtxFileMonitor.cls 的 OnDownloadFail 事件。
// 放在无 build tag 的文件里，纯 Go，便于任意平台单测。
const (
	errCodeFileKeyInvalid int64 = -19908 // FileID / FileKey 有误
)

// IsPermanentDownloadError 判断下载失败码是否为永久性错误（重试无意义）。
// 目前唯一的永久错误是 -19908（FileID/FileKey 有误）；其余按可重试的临时故障处理。
func IsPermanentDownloadError(iCode int64) bool {
	return iCode == errCodeFileKeyInvalid
}

// DescribeDownloadError 把下载失败码转成可读说明，便于日志/告警。
func DescribeDownloadError(iCode int64) string {
	if IsPermanentDownloadError(iCode) {
		return "FileID/FileKey 有误（-19908），重试无意义"
	}
	return "下载失败（" + itoa(iCode) + "）"
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
