package jsonwire

import (
	"encoding/json"
	"reflect"
	"testing"
)

// 借用底层切片的视图与标准库持有的副本必须逐字段一致，包括转义键、重复键、
// 混合数组和超过浮点数精度的整型。损坏的整行不能暴露部分结果。
func FuzzObjectView(f *testing.F) {
	for _, input := range []string{
		`{"id":"old","\u0069d":9007199254740993,"a":[0,false,null,"[\"}", {},[1,2]]}`,
		`{"input":{"escaped":"\\\""},"x":-2.4e-5}`,
		"{\"\xff\":false}", " \n{ }", `{"data":true}trailing`, `{"data":{"nested":`,
	} {
		f.Add(input)
	}
	f.Fuzz(func(t *testing.T, input string) {
		data := []byte(input)
		var expected Object
		if json.Unmarshal(data, &expected) != nil {
			expected = nil
		}
		got := ParseObject(data)
		if !reflect.DeepEqual(got, expected) {
			t.Fatalf("view = %s, want %s", got, expected)
		}
		for key, raw := range expected {
			if raw[0] == '"' {
				var want string
				actual, ok := got.String(key)
				if json.Unmarshal(raw, &want) != nil || !ok || actual != want {
					t.Fatalf("string %q mismatch", key)
				}
			}
			if raw[0] != '[' {
				continue
			}
			var arr []json.RawMessage
			if json.Unmarshal(raw, &arr) != nil || !reflect.DeepEqual(got.Array(key), arr) {
				t.Fatalf("array %q mismatch", key)
			}
		}
	})
}
