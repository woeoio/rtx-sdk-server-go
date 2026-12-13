package filemon

import "testing"

// 2026-12-13 实测：OnFileUploaded 事件走 8003 文件服务端口，不是 8006 AppServer。
// 默认配置必须是 8003，且允许用户覆盖。
func TestConfigDefaults(t *testing.T) {
	c := Config{}.withDefaults()
	if c.ServerIP != "127.0.0.1" {
		t.Fatalf("ServerIP = %q, want 127.0.0.1", c.ServerIP)
	}
	if c.ServerPort != 8003 {
		t.Fatalf("ServerPort = %d, want 8003（文件服务端口）", c.ServerPort)
	}

	custom := Config{ServerIP: "192.168.1.9", ServerPort: 9003}.withDefaults()
	if custom.ServerIP != "192.168.1.9" || custom.ServerPort != 9003 {
		t.Fatalf("自定义配置被覆盖: %+v", custom)
	}

	// 端口 <=0 时回落到 8003（防止误传 0 连到默认错误端口）。
	zero := Config{ServerPort: 0}.withDefaults()
	if zero.ServerPort != 8003 {
		t.Fatalf("ServerPort=0 未回落到 8003: %d", zero.ServerPort)
	}
}
