package jsonwire

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"slices"
)

// CheckFloatRange 保留解码到 float64 时对溢出的拒绝，包括未使用的字段。
// 输入须已通过语法校验。跳过字符串，仅指数或超过 308 位的数值需要检查上界。
func CheckFloatRange(data []byte) error {
	_, err := CheckNumbers(data)
	return err
}

// CheckNumbers 同时报告是否存在对规范化规则敏感的负零，输入须已通过语法校验。
func CheckNumbers(data []byte) (negativeZero bool, err error) {
	for pos := 0; pos < len(data); {
		c := data[pos]
		switch {
		case c == '"':
			pos = SkipString(data, pos)
		case c == '-' || c >= '0' && c <= '9':
			end := ValueEnd(data, pos)
			raw := data[pos:end]
			if len(raw) > 308 || bytes.IndexAny(raw, "eE") >= 0 || c == '-' && raw[1] == '0' {
				var value float64
				if err := json.Unmarshal(raw, &value); err != nil {
					return false, err
				}
				if value == 0 && c == '-' {
					negativeZero = true
				}
			}
			pos = end
		default:
			pos++
		}
	}
	return negativeZero, nil
}

// NormalizeDocument 使整份目录只保留一份语义稳定的 JSON，再按需索引字段。
// jsontext 会合并正负零并将越界数值截断到浮点上限，需以原始数字校验兼容性。
func NormalizeDocument(body string) ([]byte, error) {
	normalized, err := jsontext.AppendFormat(nil, body,
		jsontext.EscapeForHTML(true), jsontext.EscapeForJS(true), jsontext.ReorderRawObjects(true),
		jsontext.CanonicalizeRawInts(true), jsontext.CanonicalizeRawFloats(true))
	if err == nil {
		negativeZero, err := CheckNumbers([]byte(body))
		if err != nil {
			return nil, err
		}
		if !negativeZero {
			return normalized, nil
		}
	}
	// 旧版可接受重复键、孤立代理码位和负零，按 encoding/json 语义处理。
	return canonical([]byte(body), false)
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
