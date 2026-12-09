//go:build windows

// 消息监控消费者骨架（实现期补可运行代码）。
// 演示引入本库后如何收到消息、如何从 FID 复制物理文件。
package main

import (
	"context"

	"github.com/woeoio/rtx-sdk-server-go"
	"github.com/woeoio/rtx-sdk-server-go/model"
)

func main() {
	// TODO(实现期): 用真实配置构造 Client；正式 AppGUID/AppName 替换示例值。
	cli, err := rtx.NewClient(rtx.Config{})
	if err != nil {
		panic(err)
	}
	defer cli.Close()

	// TODO(实现期): cli.App() 取消息监控对象，注册回调。
	_ = func(ctx context.Context, m *model.Message) {
		// 消息入库；对每个 Attachment 用 install.AttachmentPath 复制 .dat 并自算 MD5 去重。
	}

	// TODO(实现期): 在专用 goroutine 运行，处理 core.ErrRestartRequired → 退进程由守护拉起。
}
