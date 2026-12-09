//go:build windows

// 独立 SDK 接口服务器消费者示例：进程内持有单条 COM 会话，
// 把消息事件转成 DTO 后可由外部 HTTP /doc 层广播（本示例不引入 HTTP 框架）。
// 真实实现：Gin/Echo 路由 → root/app/org 方法；SSE/WebSocket 广播 OnMessage；
// 收到 core.ErrRestartRequired 时返回非 0 退出码，由守护拉起。
package main

import (
	"context"
	"log"
	"os"
	"os/signal"

	rtx "github.com/woeoio/rtx-sdk-server-go"
	"github.com/woeoio/rtx-sdk-server-go/core"
	"github.com/woeoio/rtx-sdk-server-go/model"
)

func main() {
	cli, err := rtx.NewClient(rtx.DefaultConfig())
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = cli.Close() }()

	// Root 的方法都经 Session.CallApp 串行执行；HTTP handler 不应直接持有 COM 指针。
	root := cli.Root()
	version, err := root.GetVersion()
	if err != nil {
		log.Printf("GetVersion (Run 前): %v", err)
	} else {
		log.Printf("SDK version: %s", version)
	}

	monitor, err := cli.App()
	if err != nil {
		log.Fatal(err)
	}
	monitor.OnMessage(func(_ context.Context, m *model.Message) {
		// 这里把 m 转成 DTO 后投给 SSE / WebSocket 广播。
		log.Printf("dto: key=%s sender=%s text=%s", m.Key, m.Sender, m.Text)
	})

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := monitor.Run(ctx); err != nil {
		if core.IsRestartRequired(err) {
			os.Exit(3)
		}
		log.Fatal(err)
	}
}
