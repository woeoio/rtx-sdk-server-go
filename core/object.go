//go:build windows

package core

import (
	"errors"

	ole "github.com/go-ole/go-ole"
	oleutil "github.com/go-ole/go-ole/oleutil"
)

// 本文件提供对象域共用的 COM 调用助手。所有函数都经 Session.CallApp 钉在 STA 线程，
// VARIANT 在 STA 线程内转换/释放，绝不把 COM 指针或 VARIANT 的所有权交给业务 goroutine。

func dispatchOf(s Session, disp *ole.IDispatch) error {
	if s == nil {
		return ConfigError("Session 不能为空")
	}
	if disp == nil {
		return ConfigError("COM 对象尚未创建（需先 New 并确保 Session 已 Run）")
	}
	return nil
}

// Invoke 调用 disp 上的方法，丢弃返回值。
func Invoke(s Session, disp *ole.IDispatch, name string, args ...interface{}) error {
	if err := dispatchOf(s, disp); err != nil {
		return err
	}
	return s.CallApp(func(_ *ole.IDispatch) error {
		v, err := oleutil.CallMethod(disp, name, args...)
		if err != nil {
			return DescribeErr(name, err)
		}
		v.Clear()
		return nil
	})
}

// CallText 调用方法并返回字符串结果。
func CallText(s Session, disp *ole.IDispatch, name string, args ...interface{}) (string, error) {
	if err := dispatchOf(s, disp); err != nil {
		return "", err
	}
	var out string
	err := s.CallApp(func(_ *ole.IDispatch) error {
		v, err := oleutil.CallMethod(disp, name, args...)
		if err != nil {
			return DescribeErr(name, err)
		}
		defer v.Clear()
		out = VariantText(v.Value())
		return nil
	})
	return out, err
}

// CallInt64 调用方法并返回整数结果。
func CallInt64(s Session, disp *ole.IDispatch, name string, args ...interface{}) (int64, error) {
	if err := dispatchOf(s, disp); err != nil {
		return 0, err
	}
	var out int64
	err := s.CallApp(func(_ *ole.IDispatch) error {
		v, err := oleutil.CallMethod(disp, name, args...)
		if err != nil {
			return DescribeErr(name, err)
		}
		defer v.Clear()
		out = VariantInt64(v.Value())
		return nil
	})
	return out, err
}

// CallBool 调用方法并返回布尔结果（VARIANT_BOOL 由 go-ole 转成 int16/int32）。
func CallBool(s Session, disp *ole.IDispatch, name string, args ...interface{}) (bool, error) {
	if err := dispatchOf(s, disp); err != nil {
		return false, err
	}
	var out bool
	err := s.CallApp(func(_ *ole.IDispatch) error {
		v, err := oleutil.CallMethod(disp, name, args...)
		if err != nil {
			return DescribeErr(name, err)
		}
		defer v.Clear()
		switch n := v.Value().(type) {
		case bool:
			out = n
		case int16:
			out = n != 0
		default:
			out = VariantInt64(n) != 0
		}
		return nil
	})
	return out, err
}

// CallDispatch 调用返回 IDispatch 的工厂方法。返回的指针已 AddRef，调用方负责用 ReleaseDispatch 释放。
func CallDispatch(s Session, disp *ole.IDispatch, name string, args ...interface{}) (*ole.IDispatch, error) {
	if err := dispatchOf(s, disp); err != nil {
		return nil, err
	}
	var out *ole.IDispatch
	err := s.CallApp(func(_ *ole.IDispatch) error {
		v, err := oleutil.CallMethod(disp, name, args...)
		if err != nil {
			return DescribeErr(name, err)
		}
		d := v.ToIDispatch()
		if d == nil {
			v.Clear()
			return errors.New(name + ": 未返回 IDispatch")
		}
		d.AddRef()
		v.Clear()
		out = d
		return nil
	})
	return out, err
}

// CreateFromRoot 调用根对象的工厂方法创建 SDK 子对象。
func CreateFromRoot(s Session, factory string, args ...interface{}) (*ole.IDispatch, error) {
	if s == nil {
		return nil, ConfigError("Session 不能为空")
	}
	var out *ole.IDispatch
	err := s.CallApp(func(_ *ole.IDispatch) error {
		root := s.Root()
		if root == nil {
			return errors.New("根对象尚未创建（需先 Run）")
		}
		v, err := oleutil.CallMethod(root, factory, args...)
		if err != nil {
			return DescribeErr(factory, err)
		}
		d := v.ToIDispatch()
		if d == nil {
			v.Clear()
			return errors.New(factory + ": 未返回 IDispatch")
		}
		d.AddRef()
		v.Clear()
		out = d
		return nil
	})
	return out, err
}

// CreateFromRootEither 依次尝试两个工厂名（部分 SDK 版本属性名带 get_ 前缀）。
func CreateFromRootEither(s Session, first, second string, args ...interface{}) (*ole.IDispatch, error) {
	d, err := CreateFromRoot(s, first, args...)
	if err == nil {
		return d, nil
	}
	return CreateFromRoot(s, second, args...)
}

// PutText 在 STA 线程写字符串属性。
func PutText(s Session, disp *ole.IDispatch, name, value string) error {
	if err := dispatchOf(s, disp); err != nil {
		return err
	}
	return s.CallApp(func(_ *ole.IDispatch) error {
		if _, err := oleutil.PutProperty(disp, name, value); err != nil {
			return DescribeErr("PutProperty("+name+")", err)
		}
		return nil
	})
}

// PutInt32 在 STA 线程写整数属性。
func PutInt32(s Session, disp *ole.IDispatch, name string, value int32) error {
	if err := dispatchOf(s, disp); err != nil {
		return err
	}
	return s.CallApp(func(_ *ole.IDispatch) error {
		if _, err := oleutil.PutProperty(disp, name, value); err != nil {
			return DescribeErr("PutProperty("+name+")", err)
		}
		return nil
	})
}

// GetTextProperty 在 STA 线程读取字符串属性（含带索引属性的场景）。
func GetTextProperty(s Session, disp *ole.IDispatch, name string, args ...interface{}) (string, error) {
	if err := dispatchOf(s, disp); err != nil {
		return "", err
	}
	var out string
	err := s.CallApp(func(_ *ole.IDispatch) error {
		v, err := oleutil.GetProperty(disp, name, args...)
		if err != nil {
			return DescribeErr("GetProperty("+name+")", err)
		}
		defer v.Clear()
		out = VariantText(v.Value())
		return nil
	})
	return out, err
}

// GetDispatchProperty 在 STA 线程读取返回 IDispatch 的属性（如 Collection.Item）。
func GetDispatchProperty(s Session, disp *ole.IDispatch, name string, args ...interface{}) (*ole.IDispatch, error) {
	if err := dispatchOf(s, disp); err != nil {
		return nil, err
	}
	var out *ole.IDispatch
	err := s.CallApp(func(_ *ole.IDispatch) error {
		v, err := oleutil.GetProperty(disp, name, args...)
		if err != nil {
			return DescribeErr("GetProperty("+name+")", err)
		}
		d := v.ToIDispatch()
		if d == nil {
			v.Clear()
			return errors.New(name + ": 属性未返回 IDispatch")
		}
		d.AddRef()
		v.Clear()
		out = d
		return nil
	})
	return out, err
}

// GetIntProperty 在 STA 线程读取整数属性。
func GetIntProperty(s Session, disp *ole.IDispatch, name string, args ...interface{}) (int64, error) {
	if err := dispatchOf(s, disp); err != nil {
		return 0, err
	}
	var out int64
	err := s.CallApp(func(_ *ole.IDispatch) error {
		v, err := oleutil.GetProperty(disp, name, args...)
		if err != nil {
			return DescribeErr("GetProperty("+name+")", err)
		}
		defer v.Clear()
		out = VariantInt64(v.Value())
		return nil
	})
	return out, err
}

// ReleaseDispatch 在 STA 线程释放由 CallDispatch/CreateFromRoot 返回的 IDispatch。
func ReleaseDispatch(s Session, disp *ole.IDispatch) error {
	if s == nil || disp == nil {
		return nil
	}
	return s.CallApp(func(_ *ole.IDispatch) error {
		disp.Release()
		return nil
	})
}
