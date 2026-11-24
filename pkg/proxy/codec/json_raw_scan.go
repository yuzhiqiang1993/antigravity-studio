package codec

import (
	"bytes"
	"encoding/json"
)

func isJSONSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n'
}

// SkipJSONSpaces 跳过连续的 JSON 空白字符并返回首个非空白下标。
func SkipJSONSpaces(data []byte, pos int) int {
	for pos < len(data) && isJSONSpace(data[pos]) {
		pos++
	}
	return pos
}

// SkipJSONString 跳过从 data[startPos] ('"') 开始的合法 JSON 字符串并返回闭合引号后的下一个下标。
func SkipJSONString(data []byte, startPos int) int {
	i := startPos + 1
	for i < len(data) {
		rel := bytes.IndexByte(data[i:], '"')
		if rel < 0 {
			return -1
		}
		quotePos := i + rel
		backslashes := 0
		for b := quotePos - 1; b > startPos && data[b] == '\\'; b-- {
			backslashes++
		}
		if backslashes%2 == 0 {
			return quotePos + 1
		}
		i = quotePos + 1
	}
	return -1
}

// skipJSONValue 跳过从 data[pos] 开始的单个合法 JSON 值并返回其结束下标。
func skipJSONValue(data []byte, pos int) int {
	pos = SkipJSONSpaces(data, pos)
	if pos >= len(data) {
		return -1
	}
	switch data[pos] {
	case '"':
		return SkipJSONString(data, pos)
	case '{', '[':
		depth := 1
		i := pos + 1
		for i < len(data) {
			switch data[i] {
			case '"':
				next := SkipJSONString(data, i)
				if next < 0 {
					return -1
				}
				i = next
				continue
			case '{', '[':
				depth++
			case '}', ']':
				depth--
				if depth == 0 {
					return i + 1
				}
			}
			i++
		}
		return -1
	default:
		i := pos + 1
		for i < len(data) {
			b := data[i]
			if isJSONSpace(b) || b == ',' || b == '}' || b == ']' {
				return i
			}
			i++
		}
		return i
	}
}

func decodeJSONObjectKey(rawKey []byte) (string, bool) {
	if len(rawKey) < 2 || rawKey[0] != '"' || rawKey[len(rawKey)-1] != '"' {
		return "", false
	}
	inner := rawKey[1 : len(rawKey)-1]
	if bytes.IndexByte(inner, '\\') < 0 {
		return string(inner), true
	}
	var decoded string
	if json.Unmarshal(rawKey, &decoded) != nil {
		return "", false
	}
	return decoded, true
}

// JSONFieldSpan 表示 JSON 顶层字段在原始切片中的偏移与切片。
type JSONFieldSpan struct {
	Start int
	End   int
	Raw   []byte
}

// IndexTopObjectSpans 在已通过 json.Valid 的字节切片上零拷贝索引顶层对象字段及其相对于 baseOffset 的起止偏移。
func IndexTopObjectSpans(data []byte, baseOffset int) (map[string]JSONFieldSpan, bool) {
	pos := SkipJSONSpaces(data, 0)
	if pos >= len(data) || data[pos] != '{' {
		return nil, false
	}
	pos = SkipJSONSpaces(data, pos+1)
	fields := make(map[string]JSONFieldSpan, 8)
	if pos < len(data) && data[pos] == '}' {
		return fields, true
	}
	for pos < len(data) {
		pos = SkipJSONSpaces(data, pos)
		if pos >= len(data) || data[pos] != '"' {
			return nil, false
		}
		keyEnd := SkipJSONString(data, pos)
		if keyEnd < 0 {
			return nil, false
		}
		key, ok := decodeJSONObjectKey(data[pos:keyEnd])
		if !ok {
			return nil, false
		}
		pos = SkipJSONSpaces(data, keyEnd)
		if pos >= len(data) || data[pos] != ':' {
			return nil, false
		}
		valStart := SkipJSONSpaces(data, pos+1)
		valEnd := skipJSONValue(data, valStart)
		if valEnd < 0 {
			return nil, false
		}
		fields[key] = JSONFieldSpan{
			Start: baseOffset + valStart,
			End:   baseOffset + valEnd,
			Raw:   data[valStart:valEnd],
		}
		pos = SkipJSONSpaces(data, valEnd)
		if pos >= len(data) {
			return nil, false
		}
		if data[pos] == '}' {
			return fields, true
		}
		if data[pos] != ',' {
			return nil, false
		}
		pos++
	}
	return nil, false
}

// ScanJSONArraySpans 在已通过 json.Valid 的数组字节切片上零拷贝遍历每个顶层元素及其相对于 baseOffset 的绝对偏移。
func ScanJSONArraySpans(data []byte, baseOffset int, visit func(absStart, absEnd int, elem []byte)) bool {
	pos := SkipJSONSpaces(data, 0)
	if pos >= len(data) || data[pos] != '[' {
		return false
	}
	pos = SkipJSONSpaces(data, pos+1)
	if pos < len(data) && data[pos] == ']' {
		return true
	}
	for pos < len(data) {
		elemStart := SkipJSONSpaces(data, pos)
		elemEnd := skipJSONValue(data, elemStart)
		if elemEnd < 0 {
			return false
		}
		visit(baseOffset+elemStart, baseOffset+elemEnd, data[elemStart:elemEnd])
		pos = SkipJSONSpaces(data, elemEnd)
		if pos >= len(data) {
			return false
		}
		if data[pos] == ']' {
			return true
		}
		if data[pos] != ',' {
			return false
		}
		pos++
	}
	return false
}
