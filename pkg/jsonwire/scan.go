// Package jsonwire 在已校验的 JSON 上按需索引对象和数组，不复制大段历史或内联媒体。
package jsonwire

import "bytes"

func isJSONSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n'
}

// SkipSpaces 跳过连续的 JSON 空白字符并返回首个非空白下标。
func SkipSpaces(data []byte, pos int) int {
	for pos < len(data) && isJSONSpace(data[pos]) {
		pos++
	}
	return pos
}

// SkipString 跳过从 data[startPos] ('"') 开始的合法 JSON 字符串并返回闭合引号后的下一个下标。
func SkipString(data []byte, startPos int) int {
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

// ValueEnd 跳过从 data[pos] 开始的单个合法 JSON 值并返回其结束下标。
func ValueEnd(data []byte, pos int) int {
	pos = SkipSpaces(data, pos)
	if pos >= len(data) {
		return -1
	}
	switch data[pos] {
	case '"':
		return SkipString(data, pos)
	case '{', '[':
		depth := 1
		i := pos + 1
		for i < len(data) {
			switch data[i] {
			case '"':
				next := SkipString(data, i)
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

// FieldSpan 表示 JSON 顶层字段在原始切片中的偏移与切片。
type FieldSpan struct {
	Start int
	End   int
	Raw   []byte
}

// IndexObject 索引已校验对象的顶层字段。Raw 引用原始字节，偏移相对 baseOffset。
func IndexObject(data []byte, baseOffset int) (map[string]FieldSpan, bool) {
	fields := make(map[string]FieldSpan, 8)
	if !scanObject(data, func(key string, start, end int) {
		fields[key] = FieldSpan{Start: baseOffset + start, End: baseOffset + end, Raw: data[start:end:end]}
	}) {
		return nil, false
	}
	return fields, true
}

func scanObject(data []byte, visit func(key string, start, end int)) bool {
	pos := SkipSpaces(data, 0)
	if pos >= len(data) || data[pos] != '{' {
		return false
	}
	pos = SkipSpaces(data, pos+1)
	if pos < len(data) && data[pos] == '}' {
		return true
	}
	for pos < len(data) {
		pos = SkipSpaces(data, pos)
		if pos >= len(data) || data[pos] != '"' {
			return false
		}
		keyEnd := SkipString(data, pos)
		if keyEnd < 0 {
			return false
		}
		key, ok := String(data[pos:keyEnd])
		if !ok {
			return false
		}
		pos = SkipSpaces(data, keyEnd)
		if pos >= len(data) || data[pos] != ':' {
			return false
		}
		valStart := SkipSpaces(data, pos+1)
		valEnd := ValueEnd(data, valStart)
		if valEnd < 0 {
			return false
		}
		visit(key, valStart, valEnd)
		pos = SkipSpaces(data, valEnd)
		if pos >= len(data) {
			return false
		}
		if data[pos] == '}' {
			return true
		}
		if data[pos] != ',' {
			return false
		}
		pos++
	}
	return false
}

// ScanArray 在已通过 json.Valid 的数组字节切片上零拷贝遍历每个顶层元素及其相对于 baseOffset 的绝对偏移。
func ScanArray(data []byte, baseOffset int, visit func(absStart, absEnd int, elem []byte)) bool {
	pos := SkipSpaces(data, 0)
	if pos >= len(data) || data[pos] != '[' {
		return false
	}
	pos = SkipSpaces(data, pos+1)
	if pos < len(data) && data[pos] == ']' {
		return true
	}
	for pos < len(data) {
		elemStart := SkipSpaces(data, pos)
		elemEnd := ValueEnd(data, elemStart)
		if elemEnd < 0 {
			return false
		}
		visit(baseOffset+elemStart, baseOffset+elemEnd, data[elemStart:elemEnd:elemEnd])
		pos = SkipSpaces(data, elemEnd)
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

// ContainsFoldASCII 以零额外内存分配实现纯 ASCII 大小写不敏感子串匹配。
func ContainsFoldASCII(haystack []byte, lowerNeedle string) bool {
	n := len(lowerNeedle)
	if n == 0 {
		return true
	}
	if len(haystack) < n {
		return false
	}
	// 标点不受大小写影响，先按顺序找它们可排除不含目标字段的大段正文。
	// 只收窄一次起始位置，避免标点密集时对每个候选串都调用 IndexByte。
	for i := range n {
		c := lowerNeedle[i]
		if c >= 'a' && c <= 'z' {
			continue
		}
		skip := bytes.IndexByte(haystack[i:], c)
		if skip < 0 || skip > len(haystack)-n {
			return false
		}
		haystack = haystack[skip:]
	}
	first := lowerNeedle[0]
	firstUpper := first
	if first >= 'a' && first <= 'z' {
		firstUpper = first - ('a' - 'A')
	}
	limit := len(haystack) - n
	for i := 0; i <= limit; i++ {
		b := haystack[i]
		if b != first && b != firstUpper {
			continue
		}
		matched := true
		for j := 1; j < n; j++ {
			hb := haystack[i+j]
			if hb >= 'A' && hb <= 'Z' {
				hb += 'a' - 'A'
			}
			if hb != lowerNeedle[j] {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}
