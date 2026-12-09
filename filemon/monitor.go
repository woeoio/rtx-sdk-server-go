//go:build windows

package filemon

import (
	"context"
	"strings"
	"sync"

	ole "github.com/go-ole/go-ole"
	"github.com/woeoio/go-com/sink"

	"github.com/woeoio/rtx-sdk-server-go/core"
	"github.com/woeoio/rtx-sdk-server-go/model"
	"github.com/woeoio/rtx-sdk-server-go/xml"
)

// OnUploaded 是文件上传通知回调。返回值决定是否下载该文件（对应 [out] pbDownload）。
//
// ⚠️ spike 结论（2026-12-09）：go-com/sink 的 Event.Args 由 convertArgs 从
// RawDISPPARAMS 复制为只读值（见 sink/variant_windows.go:18-48），Event 没有暴露
// rgvarg 原始指针，因此**无法回写 VARIANT_BOOL* pbDownload**。本实现退化为：
// 回调仅作通知，是否下载由业务显式调用 DownloadFile；主力通道请用 filefetch。
type OnUploaded func(f *model.UploadedFile) (download bool)

// OnDownloadComplete / OnDownloadFailed 对应 SDK 的下载事件。
type OnDownloadComplete func()
type OnDownloadFailed func(iCode int64)

// Monitor 是 IRTXSAPIFileTransferMonitor 的 Go 包装。
type Monitor interface {
	OnUploaded(cb OnUploaded)
	OnDownloadComplete(cb OnDownloadComplete)
	OnDownloadFailed(cb OnDownloadFailed)

	StartMonitor() error
	StopMonitor() error
	DownloadFile(fileID, fileKey, savePath string) error
	Session() core.Session
	// Call 是未封装方法的逃生口。
	Call(name string, args ...interface{}) (string, error)
	Close() error
}

type monitor struct {
	s    core.Session
	disp *ole.IDispatch
	conn *sink.Conn

	mu       sync.RWMutex
	uploaded OnUploaded
	done     OnDownloadComplete
	failed   OnDownloadFailed
}

func New(s core.Session) (Monitor, error) {
	if s == nil {
		return nil, core.ConfigError("filemon.New: Session 不能为空")
	}
	d, err := core.CreateFromRoot(s, "CreateAPIFileMonitorObj")
	if err != nil {
		return nil, err
	}
	m := &monitor{s: s, disp: d}
	if err := m.subscribe(); err != nil {
		_ = core.ReleaseDispatch(s, d)
		return nil, err
	}
	return m, nil
}

func (m *monitor) Session() core.Session { return m.s }

// subscribe 用 sink.Discover 反查事件 IID/DISPID，不硬编码未实测的常量。
func (m *monitor) subscribe() error {
	return m.s.CallApp(func(_ *ole.IDispatch) error {
		iid, err := sink.DiscoverEventIIDFromDispatch(m.disp)
		if err != nil {
			return core.DescribeErr("DiscoverEventIID(filemon)", err)
		}
		infos, err := sink.DiscoverDispatch(m.disp)
		if err != nil {
			return core.DescribeErr("DiscoverDispatch(filemon)", err)
		}
		dispID := func(name string) (int32, bool) {
			for _, info := range infos {
				if strings.EqualFold(info.Name, name) {
					return info.DispID, true
				}
			}
			return 0, false
		}
		handlers := make(map[int32]sink.Handler)
		if id, ok := dispID("OnFileUploaded"); ok {
			handlers[id] = m.onUploaded
		}
		if id, ok := dispID("OnDownloadComplete"); ok {
			handlers[id] = func(context.Context, sink.Event) error {
				m.mu.RLock()
				cb := m.done
				m.mu.RUnlock()
				if cb != nil {
					go cb()
				}
				return nil
			}
		}
		if id, ok := dispID("OnDownloadFail"); ok {
			handlers[id] = func(_ context.Context, e sink.Event) error {
				code := int64(0)
				if len(e.Args) > 0 {
					code = core.VariantInt64(e.Args[0].Value)
				}
				m.mu.RLock()
				cb := m.failed
				m.mu.RUnlock()
				if cb != nil {
					go cb(code)
				}
				return nil
			}
		}
		if len(handlers) == 0 {
			return core.ConfigError("filemon: 未发现任何已知事件，无法订阅")
		}
		conn, err := sink.Subscribe(sink.Config{
			Dispatch: m.disp,
			EventIID: iid,
			Handlers: handlers,
			Channel:  256,
		})
		if err != nil {
			return core.DescribeErr("sink.Subscribe(filemon)", err)
		}
		m.conn = conn
		return nil
	})
}

func (m *monitor) onUploaded(_ context.Context, e sink.Event) error {
	if len(e.Args) == 0 {
		return nil
	}
	raw, ok := e.Args[0].Value.(string)
	if !ok {
		return nil
	}
	f, err := xml.ParseUploadFileInfo(raw)
	if err != nil {
		return err
	}
	m.mu.RLock()
	cb := m.uploaded
	m.mu.RUnlock()
	if cb != nil {
		// pbDownload 无法回写，download 返回值仅作业务提示，由调用方显式下载。
		go func() { _ = cb(f) }()
	}
	return nil
}

func (m *monitor) OnUploaded(cb OnUploaded) {
	m.mu.Lock()
	m.uploaded = cb
	m.mu.Unlock()
}
func (m *monitor) OnDownloadComplete(cb OnDownloadComplete) {
	m.mu.Lock()
	m.done = cb
	m.mu.Unlock()
}
func (m *monitor) OnDownloadFailed(cb OnDownloadFailed) {
	m.mu.Lock()
	m.failed = cb
	m.mu.Unlock()
}

func (m *monitor) StartMonitor() error {
	return core.Invoke(m.s, m.disp, "StartFileMonitor")
}

// StopMonitor 断开事件订阅。SDK 没有 StopFileMonitor 方法，故不调用不存在的 COM 方法。
func (m *monitor) StopMonitor() error {
	if m.conn != nil {
		err := m.conn.Close()
		m.conn = nil
		return err
	}
	return nil
}

func (m *monitor) DownloadFile(fileID, fileKey, savePath string) error {
	return core.Invoke(m.s, m.disp, "DownloadFile", fileID, fileKey, savePath)
}
func (m *monitor) Call(name string, args ...interface{}) (string, error) {
	return core.CallText(m.s, m.disp, name, args...)
}
func (m *monitor) Close() error {
	_ = m.StopMonitor()
	if m.disp == nil {
		return nil
	}
	err := core.ReleaseDispatch(m.s, m.disp)
	m.disp = nil
	return err
}
