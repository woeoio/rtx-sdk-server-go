//go:build windows

// Package filequeue 提供"消息附件 FID → 异步取文件 → 按 FID 回写"的可复用编排组件。
//
// 定位（见 docs/06-filequeue-编排组件设计.md）：它是消费层组件，不是 SDK 库的一部分。
//   - 消费层 OnMessage 只做轻量 Enqueue（一次 SQLite INSERT），复制/MD5 交给有界 worker 池；
//   - 组件用**自己的** SQLite 文件，不碰消费层的任何业务表；
//   - 完成后通过 OnComplete 回调把 Result 交还消费层，由消费层按 Result.FID 批量回写。
//
// 依赖方向单向：消费层 → filequeue → filefetch。组件不反向依赖任何消费层包。
//
// 可靠性：任务先落库再消费，进程崩溃重启后未完成的 processing 任务自动回到 pending，
// 已完成但未送达的 done 任务会重放回调（at-least-once），故消费层回调必须幂等。
//
// 本包带独立 go.mod，SQLite 驱动不污染 SDK 主库。仅支持 Windows（与 filefetch 一致）。
package filequeue
