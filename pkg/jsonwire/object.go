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
	if !fields.ReadView(data) {
		return nil
	}
	return fields
}

// ReadView 在调用方的临时索引中读取已验证对象；所有字段仅在输入缓冲区仍有效时可用。
func (f Object) ReadView(data []byte) bool {
	clear(f)
	return scanObject(data, func(key string, start, end int) { f[key] = data[start:end:end] })
}

// ReadViewAt 在读取已校验的对象时同时定位待修改字段。重复键沿用最后一个值。
func (f Object) ReadViewAt(data []byte, field string) (FieldSpan, bool) {
	clear(f)
	var span FieldSpan
	ok := scanObject(data, func(key string, start, end int) {
		f[key] = data[start:end:end]
		if key == field {
			span = FieldSpan{Start: start, End: end, Raw: f[key]}
		}
	})
	return span, ok
}

func AsObject(raw json.RawMessage) (Object, bool) {
	obj := ViewObject(raw)
	return obj, obj != nil
}

func (f Object) Object(keys ...string) Object {
	for _, key := range keys {
		if obj := ViewObject(f[key]); obj != nil {
			return obj
		}
	}
	return nil
}

func (f Object) LookupObject(keys ...string) (Object, bool) {
	obj := f.Object(keys...)
	return obj, obj != nil
}

func (f Object) Array(keys ...string) []json.RawMessage {
	for _, key := range keys {
		if arr := Array(f[key]); arr != nil {
			return arr
		}
	}
	return nil
}

// Text 保留原始空白，适用于增量文本、参数和签名。
func (f Object) Text(key string) string {
	text, _ := String(f[key])
	return text
}

// SelectedString 以首个非 null 字段为准，空字符串或类型错误也会遮蔽次选字段。
func (f Object) SelectedString(keys ...string) string {
	for _, key := range keys {
		if f.Present(key) {
			return strings.TrimSpace(f.Text(key))
		}
	}
	return ""
}

// Array 与 ViewObject 一样，只接受已验证的字段切片。
func Array(raw json.RawMessage) []json.RawMessage {
	if start := SkipSpaces(raw, 0); start >= len(raw) || raw[start] != '[' {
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
func Scalar[T ~string | ~int | ~int64 | ~bool | *string](value T) json.RawMessage {
	raw, _ := json.Marshal(value)
	return raw
}

// Clone 在缓存边界断开字段与输入缓冲的共享，不改变原始 JSON。
func (f Object) Clone() Object {
	if f == nil {
		return nil
	}
	out := make(Object, len(f))
	for key, raw := range f {
		out[key] = bytes.Clone(raw)
	}
	return out
}

// RewriteObjects 对已验证的对象或数组逐层处理，未发生变化的分支仍引用原始字段。
// edit 在访问子节点之前执行，已删除的媒体等大字段不再遍历或分配。
func RewriteObjects(raw json.RawMessage, edit func(Object) int) (json.RawMessage, int) {
	start := SkipSpaces(raw, 0)
	if start >= len(raw) {
		return raw, 0
	}
	total := 0
	switch raw[start] {
	case '{':
		obj := ViewObject(raw)
		total = edit(obj)
		for key, value := range obj {
			if next, n := RewriteObjects(value, edit); n > 0 {
				obj[key] = next
				total += n
			}
		}
		if total > 0 {
			out, err := json.Marshal(obj)
			if err == nil {
				return out, total
			}
		}
	case '[':
		items := Array(raw)
		for i, value := range items {
			if next, n := RewriteObjects(value, edit); n > 0 {
				items[i] = next
				total += n
			}
		}
		if total > 0 {
			out, err := json.Marshal(items)
			if err == nil {
				return out, total
			}
		}
	}
	return raw, 0
}
