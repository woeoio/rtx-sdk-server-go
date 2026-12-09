//go:build windows

// 独立 SDK 接口服务器消费者骨架（实现期补可运行代码）。
// 演示在本库之上加 HTTP API + /doc，把 SDK 能力暴露成接口服务。
package main

import (
	"github.com/woeoio/rtx-sdk-server-go"
)

func main() {
	// TODO(实现期):
	//  1. rtx.NewClient 建单会话（COM 串行，所有调用经 Session.CallApp）；
	//  2. Gin/Echo 路由：root/app/org 方法 → REST；/doc 挂 Swagger；
	//  3. SSE/WebSocket 广播 app.OnMessage；
	//  4. 收到 core.ErrRestartRequired 返回非 0 退出，由守护拉起。
	_, _ = rtx.NewClient(rtx.Config{})
}
