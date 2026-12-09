//go:build windows

// 消息监控消费者示例：收到消息后按 FID 从 RTX 物理目录复制附件，并自算 MD5 去重。
// 生产项目还应在此处接入数据库与 Web UI；本库只负责 SDK 能力，不落盘、不做 HTTP。
package main

import (
	"context"
	"log"
	"os"
	"os/signal"

	rtx "github.com/woeoio/rtx-sdk-server-go"
	"github.com/woeoio/rtx-sdk-server-go/core"
	"github.com/woeoio/rtx-sdk-server-go/filefetch"
	"github.com/woeoio/rtx-sdk-server-go/model"
)

func main() {
	// 正式部署请生成新的 AppGUID / AppName；示例值来自 SDK 文档。
	cli, err := rtx.NewClient(rtx.DefaultConfig())
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = cli.Close() }()

	monitor, err := cli.App()
	if err != nil {
		log.Fatal(err)
	}
	// 主力文件获取通道：FID → 安装目录物理复制（无 COM、自算 MD5 去重）。
	fetcher, err := filefetch.New(filefetch.Config{DestDir: "files", ShardByMD5: true})
	if err != nil {
		log.Fatal(err)
	}
	monitor.OnMessage(func(ctx context.Context, m *model.Message) {
		log.Printf("recv key=%s sender=%s text=%s attachments=%d", m.Key, m.Sender, m.Text, len(m.Attachments))
		for _, att := range m.Attachments {
			res, err := fetcher.Fetch(att, "")
			if err != nil {
				// 生产项目可在此回退 filemon.DownloadFile（需与 RTX 同机）。
				log.Printf("fetch attachment %s: %v", att.FID, err)
				continue
			}
			// res 自包含 FID/路径/MD5/磁盘命中提示，worker 可直接按 res.FID 批量回写。
			log.Printf("attachment %s -> %s md5=%s existed=%t", res.FID, res.LocalPath, res.MD5, res.ExistedOnDisk)
		}
	})

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	// Run 必须在专用 goroutine 调用（内部 LockOSThread + STA 消息泵）。
	if err := monitor.Run(ctx); err != nil {
		if core.IsRestartRequired(err) {
			// 进程内 StartApp 配额已到：退出并由 systemd / 守护拉起新进程。
			log.Printf("restart required: %v", err)
			os.Exit(3)
		}
		log.Fatal(err)
	}
}
