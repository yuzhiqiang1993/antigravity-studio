package jsonwire

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
)

// CheckFloatRange 保留解码到 float64 时对溢出的拒绝，包括未使用的字段。
// 输入须已通过语法校验。跳过字符串，仅指数或超过 308 位的数值需要检查上界。
func CheckFloatRange(data []byte) error {
	for pos := 0; pos < len(data); {
		c := data[pos]
		switch {
		case c == '"':
			pos = SkipString(data, pos)
		case c == '-' || c >= '0' && c <= '9':
			end := ValueEnd(data, pos)
			raw := data[pos:end]
			if len(raw) > 308 || bytes.IndexAny(raw, "eE") >= 0 {
				var value float64
				if err := json.Unmarshal(raw, &value); err != nil {
					return err
				}
			}
			pos = end
		default:
			pos++
		}
	}
	return nil
}

// NormalizeValue 按标准 JSON 解码、重编码的语义归一工具参数。缺失字段沿用 null。
func NormalizeValue(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return json.RawMessage("null"), nil
	}
	return canonical(raw, false)
}

// CompactValue 返回已验证参数的文本表示，供以字符串传递参数的协议使用。
func CompactValue(raw json.RawMessage) string {
	result, _ := NormalizeValue(raw)
	return string(result)
}

// Canonical 保留原始数字精度，用于比较工具参数和生成稳定的回放键。
func Canonical(data []byte) (string, error) {
	result, err := canonical(data, true)
	return string(result), err
}

// Snapshot 让跨帧保存的值脱离原缓冲，并按标准解码语义归一数字、转义和重复键。
func (f Object) Snapshot() Object {
	if f == nil {
		return nil
	}
	dst := make(Object, len(f))
	for key, raw := range f {
		value, err := NormalizeValue(raw)
		if err != nil {
			return nil
		}
		dst[key] = value
	}
	return dst
}

func canonical(data []byte, keepNumbers bool) ([]byte, error) {
	if !json.Valid(data) {
		return nil, fmt.Errorf("invalid JSON")
	}
	// 回放项中的密文可能很大，单串无需再经过 Decoder 的增长缓冲。
	if v, ok := String(data); ok {
		return json.Marshal(v)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if keepNumbers {
		decoder.UseNumber()
	}
	return appendValue(nil, decoder)
}

// 字符串转义和数值格式由 encoding/json 处理。对象按解码后的键排序，重名键取最后一个。
func appendValue(dst []byte, d *json.Decoder) ([]byte, error) {
	t, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch t {
	case json.Delim('{'):
		fields := make(map[string][]byte)
		for d.More() {
			k, err := d.Token()
			if err != nil {
				return nil, err
			}
			v, err := appendValue(nil, d)
			if err != nil {
				return nil, err
			}
			fields[k.(string)] = v
		}
		keys := make([]string, 0, len(fields))
		for k := range fields {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		dst = append(dst, '{')
		for i, k := range keys {
			if i > 0 {
				dst = append(dst, ',')
			}
			name, _ := json.Marshal(k)
			dst = append(dst, name...)
			dst = append(dst, ':')
			dst = append(dst, fields[k]...)
		}
		_, err = d.Token()
		return append(dst, '}'), err
	case json.Delim('['):
		dst = append(dst, '[')
		for first := true; d.More(); first = false {
			if !first {
				dst = append(dst, ',')
			}
			dst, err = appendValue(dst, d)
			if err != nil {
				return nil, err
			}
		}
		_, err = d.Token()
		return append(dst, ']'), err
	default:
		raw, err := json.Marshal(t)
		return append(dst, raw...), err
	}
}
