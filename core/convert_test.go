package core

import "testing"

func TestVariantText(t *testing.T) {
	cases := []struct {
		v    interface{}
		want string
	}{
		{nil, ""},
		{"abc", "abc"},
		{int32(-12758), "-12758"},
		{int64(192168001), "192168001"},
		{uint32(8006), "8006"},
		{uint64(4294967296), "4294967296"},
		{true, "true"},
	}
	for _, c := range cases {
		if got := VariantText(c.v); got != c.want {
			t.Errorf("VariantText(%v) = %q, want %q", c.v, got, c.want)
		}
	}
}

func TestVariantInt64(t *testing.T) {
	cases := []struct {
		v    interface{}
		want int64
	}{
		{int32(-2136340283), -2136340283},
		{uint64(123), 123},
		{"42", 42},
		{"nope", 0},
		{nil, 0},
	}
	for _, c := range cases {
		if got := VariantInt64(c.v); got != c.want {
			t.Errorf("VariantInt64(%v) = %d, want %d", c.v, got, c.want)
		}
	}
}

func TestGetPropTextRejectsNil(t *testing.T) {
	if _, err := GetPropText(nil, "Sender"); err == nil {
		t.Fatal("nil IDispatch 应返回错误")
	}
}
