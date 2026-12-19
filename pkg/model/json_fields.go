package model

import (
	"encoding/json"
	"strings"
)

// JSONFields 用于只读写少数字段的开放对象。未识别的字段保留原始 JSON，
// 尤其不能把整数经由 float64 往返，或把显式 null 当作空串。
type JSONFields map[string]json.RawMessage

func (f JSONFields) Object(key string) JSONFields {
	return ParseJSONFields(f[key])
}

func ParseJSONFields(raw json.RawMessage) JSONFields {
	var fields JSONFields
	if len(raw) == 0 || raw[0] != '{' || json.Unmarshal(raw, &fields) != nil {
		return nil
	}
	return fields
}

func (f JSONFields) Array(key string) []json.RawMessage {
	raw := f[key]
	var items []json.RawMessage
	if len(raw) == 0 || raw[0] != '[' || json.Unmarshal(raw, &items) != nil {
		return nil
	}
	return items
}

// Present 区分显式的 false、0、空串等值与未提供或 null。
func (f JSONFields) Present(key string) bool {
	raw := f[key]
	return len(raw) != 0 && string(raw) != "null"
}

func (f JSONFields) String(key string) (string, bool) {
	raw := f[key]
	var value string
	if len(raw) == 0 || raw[0] != '"' || json.Unmarshal(raw, &value) != nil {
		return "", false
	}
	return value, true
}

func (f JSONFields) FirstString(keys ...string) string {
	for _, key := range keys {
		if v, ok := f.String(key); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func (f JSONFields) Bool(key string) (bool, bool) {
	switch string(f[key]) {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	return false, false
}

// JSONScalar 只接受能无条件编码的标量；复合对象和浮点数仍需单独检查编码错误。
func JSONScalar[T ~string | ~int | ~int64 | ~bool](value T) json.RawMessage {
	raw, _ := json.Marshal(value)
	return raw
}
