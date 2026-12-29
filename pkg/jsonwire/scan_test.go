package jsonwire

import (
	"bytes"
	"testing"
)

// 用逐字节转小写再查子串作参照，只折叠 ASCII，保留原始 UTF-8 和无效字节。
func FuzzContainsFoldASCII(f *testing.F) {
	f.Add("", "")
	f.Add("A_:A_B:A_b", "a_b:a_B")
	f.Add("x\"RequestType\":\"Image_Gen\"", `"requesttype":"image_gen"`)
	f.Add("\\u003Ccontext_Σ\\u003E", "\\u003ccontext_Σ\\u003e")
	f.Add("\xff/XYZ", "xyz/")
	f.Add("cHeCKpOiNt/", "checkpoint/")
	lower := func(s string) []byte {
		buf := []byte(s)
		for i, b := range buf {
			if b >= 'A' && b <= 'Z' {
				buf[i] = b + 'a' - 'A'
			}
		}
		return buf
	}
	f.Fuzz(func(t *testing.T, body, needle string) {
		target := lower(needle)
		want := bytes.Contains(lower(body), target)
		if got := ContainsFoldASCII([]byte(body), string(target)); got != want {
			t.Fatalf("ContainsFoldASCII(%q, %q) = %v, want %v", body, target, got, want)
		}
	})
}
