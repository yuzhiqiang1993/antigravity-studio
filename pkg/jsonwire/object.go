package jsonwire

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// Object 用于只读写少数字段的开放对象。未识别的字段保留原始 JSON，
// 尤其不能把整数经由 float64 往返，或把显式 null 当作空串。
type Object map[string]json.RawMessage

// ParseObject 校验并索引单个对象。字段切片与输入共用存储，不能跨行缓存。
func ParseObject(data []byte) Object {
	if !json.Valid(data) {
		return nil
	}
	return ViewObject(data)
}

// ViewObject 仅用于已通过 JSON 校验的数据，例如上级对象中的字段。
func ViewObject(data []byte) Object {
	if start := SkipSpaces(data, 0); start >= len(data) || data[start] != '{' {
		return nil
	}
	fields := make(Object)
	if !scanObject(data, func(key string, start, end int) {
		fields[key] = data[start:end:end]
	}) {
		return nil
	}
	return fields
}

func (f Object) Object(key string) Object { return ViewObject(f[key]) }

func (f Object) Array(key string) []json.RawMessage { return Array(f[key]) }

// Array 与 ViewObject 一样，只接受已验证的字段切片。
func Array(raw json.RawMessage) []json.RawMessage {
	if len(raw) == 0 || raw[0] != '[' {
		return nil
	}
	items := make([]json.RawMessage, 0)
	if !ScanArray(raw, 0, func(_, _ int, item []byte) { items = append(items, item) }) {
		return nil
	}
	return items
}

// Objects 忽略列表中的非对象项，保持其余条目的原始顺序。
func (f Object) Objects(key string) []Object {
	var out []Object
	ScanArray(f[key], 0, func(_, _ int, item []byte) {
		if obj := ViewObject(item); obj != nil {
			out = append(out, obj)
		}
	})
	return out
}

// Number 保留 JSON 数字的原始文本，调用者按协议决定是否接受小数或指数。
func (f Object) Number(key string) (json.Number, bool) { return Number(f[key]) }

func Number(raw json.RawMessage) (json.Number, bool) {
	if len(raw) == 0 || (raw[0] != '-' && (raw[0] < '0' || raw[0] > '9')) {
		return "", false
	}
	return json.Number(raw), true
}

// Float 按别名顺序读取数值，不把数字字符串当作数字。
func (f Object) Float(keys ...string) (float64, bool) {
	for _, key := range keys {
		if number, ok := f.Number(key); ok {
			if v, err := number.Float64(); err == nil {
				return v, true
			}
		}
	}
	return 0, false
}

// Present 区分显式的 false、0、空串等值与未提供或 null。
func (f Object) Present(key string) bool {
	raw := f[key]
	return len(raw) != 0 && string(raw) != "null"
}

func (f Object) String(key string) (string, bool) {
	return String(f[key])
}

func String(raw []byte) (string, bool) {
	if len(raw) < 2 || raw[0] != '"' || raw[len(raw)-1] != '"' {
		return "", false
	}
	inner := raw[1 : len(raw)-1]
	if bytes.IndexByte(inner, '\\') < 0 && utf8.Valid(inner) {
		return string(inner), true
	}
	var value string
	if json.Unmarshal(raw, &value) != nil {
		return "", false
	}
	return value, true
}

func (f Object) FirstString(keys ...string) string {
	for _, key := range keys {
		if v, ok := f.String(key); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func (f Object) Bool(keys ...string) (bool, bool) {
	for _, key := range keys {
		switch string(f[key]) {
		case "true":
			return true, true
		case "false":
			return false, true
		}
	}
	return false, false
}

// BoolPtr 让能力探测区分明确不支持和服务商没有声明。
func (f Object) BoolPtr(keys ...string) *bool {
	if v, ok := f.Bool(keys...); ok {
		return &v
	}
	return nil
}

// Scalar 只接受能无条件编码的标量。复合对象和浮点数仍需单独检查编码错误。
func Scalar[T ~string | ~int | ~int64 | ~bool](value T) json.RawMessage {
	raw, _ := json.Marshal(value)
	return raw
}
