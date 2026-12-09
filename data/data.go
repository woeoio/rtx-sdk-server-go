//go:build windows

package data

import (
	ole "github.com/go-ole/go-ole"

	"github.com/woeoio/rtx-sdk-server-go/core"
)

// Data 是 IRTXSAPIData 的 Go 包装。SDK 用它承载结构化参数。
type Data interface {
	Session() core.Session

	GetString(key string) (string, error)
	SetString(key, value string) error
	GetLong(key string) (int64, error)
	SetLong(key string, value int32) error
	GetBufferLength(key string) (int64, error)
	SetBuffer(key string, value []byte) error

	GetXML() (string, error)
	SetXML(v string) error
	GetFileName() (string, error)
	SetFileName(v string) error
	Clear() error

	GetData(key string) (Data, error)
	SetData(key string, value Data) error
	GetCollection(key string) (Collection, error)
	SetCollection(key string, value Collection) error

	Call(name string, args ...interface{}) (string, error)
	Close() error

	raw() *ole.IDispatch
}

// Collection 是 IRTXSAPIDataCollection 的 Go 包装。
type Collection interface {
	Session() core.Session
	Add(v Data) error
	Remove(index int32) error
	Count() (int64, error)
	Item(index int32) (Data, error)

	Call(name string, args ...interface{}) (string, error)
	Close() error

	raw() *ole.IDispatch
}

type dataObj struct {
	s    core.Session
	disp *ole.IDispatch
}

func New(s core.Session) (Data, error) {
	if s == nil {
		return nil, core.ConfigError("data.New: Session 不能为空")
	}
	d, err := core.CreateFromRoot(s, "CreateRTXSData")
	if err != nil {
		return nil, err
	}
	return &dataObj{s: s, disp: d}, nil
}

func NewCollection(s core.Session) (Collection, error) {
	if s == nil {
		return nil, core.ConfigError("data.NewCollection: Session 不能为空")
	}
	d, err := core.CreateFromRoot(s, "CreateRTXSDataCollection")
	if err != nil {
		return nil, err
	}
	return &collectionObj{s: s, disp: d}, nil
}

// newWithDispatch 供 GetData / Item 包装子对象使用。
func newWithDispatch(s core.Session, d *ole.IDispatch) Data { return &dataObj{s: s, disp: d} }

func (o *dataObj) Session() core.Session { return o.s }
func (o *dataObj) raw() *ole.IDispatch   { return o.disp }
func (o *dataObj) GetString(k string) (string, error) {
	return core.CallText(o.s, o.disp, "GetString", k)
}
func (o *dataObj) SetString(k, v string) error     { return core.Invoke(o.s, o.disp, "SetString", k, v) }
func (o *dataObj) GetLong(k string) (int64, error) { return core.CallInt64(o.s, o.disp, "GetLong", k) }
func (o *dataObj) SetLong(k string, v int32) error { return core.Invoke(o.s, o.disp, "SetLong", k, v) }
func (o *dataObj) GetBufferLength(k string) (int64, error) {
	return core.CallInt64(o.s, o.disp, "GetBufferLength", k)
}
func (o *dataObj) SetBuffer(k string, v []byte) error {
	return core.Invoke(o.s, o.disp, "SetBuffer", k, v)
}
func (o *dataObj) getPropText(name string) (string, error) {
	return core.GetTextProperty(o.s, o.disp, name)
}
func (o *dataObj) GetXML() (string, error)      { return o.getPropText("XML") }
func (o *dataObj) GetFileName() (string, error) { return o.getPropText("FileName") }
func (o *dataObj) SetXML(v string) error        { return core.PutText(o.s, o.disp, "XML", v) }
func (o *dataObj) SetFileName(v string) error   { return core.PutText(o.s, o.disp, "FileName", v) }
func (o *dataObj) Clear() error                 { return core.Invoke(o.s, o.disp, "Clear") }
func (o *dataObj) GetData(k string) (Data, error) {
	d, err := core.CallDispatch(o.s, o.disp, "GetRTXSData", k)
	if err != nil {
		return nil, err
	}
	return newWithDispatch(o.s, d), nil
}
func (o *dataObj) SetData(k string, v Data) error {
	if v == nil {
		return core.ConfigError("SetData: value 不能为空")
	}
	return core.Invoke(o.s, o.disp, "SetRTXSData", k, v.raw())
}
func (o *dataObj) GetCollection(k string) (Collection, error) {
	d, err := core.CallDispatch(o.s, o.disp, "GetRTXSDataCollection", k)
	if err != nil {
		return nil, err
	}
	return &collectionObj{s: o.s, disp: d}, nil
}
func (o *dataObj) SetCollection(k string, v Collection) error {
	if v == nil {
		return core.ConfigError("SetCollection: value 不能为空")
	}
	return core.Invoke(o.s, o.disp, "SetRTXSDataCollection", k, v.raw())
}
func (o *dataObj) Call(name string, args ...interface{}) (string, error) {
	return core.CallText(o.s, o.disp, name, args...)
}
func (o *dataObj) Close() error {
	if o.disp == nil {
		return nil
	}
	err := core.ReleaseDispatch(o.s, o.disp)
	o.disp = nil
	return err
}

type collectionObj struct {
	s    core.Session
	disp *ole.IDispatch
}

func (o *collectionObj) Session() core.Session { return o.s }
func (o *collectionObj) raw() *ole.IDispatch   { return o.disp }
func (o *collectionObj) Add(v Data) error {
	if v == nil {
		return core.ConfigError("Collection.Add: value 不能为空")
	}
	return core.Invoke(o.s, o.disp, "Add", v.raw())
}
func (o *collectionObj) Remove(index int32) error {
	return core.Invoke(o.s, o.disp, "Remove", index)
}
func (o *collectionObj) Count() (int64, error) {
	return core.GetIntProperty(o.s, o.disp, "Count")
}
func (o *collectionObj) Item(index int32) (Data, error) {
	d, err := core.GetDispatchProperty(o.s, o.disp, "Item", index)
	if err != nil {
		return nil, err
	}
	return newWithDispatch(o.s, d), nil
}
func (o *collectionObj) Call(name string, args ...interface{}) (string, error) {
	return core.CallText(o.s, o.disp, name, args...)
}
func (o *collectionObj) Close() error {
	if o.disp == nil {
		return nil
	}
	err := core.ReleaseDispatch(o.s, o.disp)
	o.disp = nil
	return err
}
