package jsonwire

import "bytes"

// MaskJSONC 原地将注释与尾逗号替换为等长空格。保留换行和所有字节偏移，
// 是否为合法 JSON 仍由调用方解码时判断。
func MaskJSONC(data []byte) {
	MaskJSONCComments(data)
	for i := 0; i < len(data); i++ {
		switch data[i] {
		case '"':
			end := SkipString(data, i)
			if end < 0 {
				return
			}
			i = end - 1
		case ',':
			j := SkipSpaces(data, i+1)
			if j < len(data) && (data[j] == '}' || data[j] == ']') {
				data[i] = ' '
			}
		}
	}
}

// MaskJSONCComments 仅原地遮掉注释。编辑配置字段时仍需识别真实的逗号。
func MaskJSONCComments(data []byte) {
	for i := 0; i+1 < len(data); i++ {
		if data[i] == '"' {
			end := SkipString(data, i)
			if end < 0 {
				return
			}
			i = end - 1
			continue
		}
		if data[i] != '/' {
			continue
		}
		end := len(data)
		switch data[i+1] {
		case '/':
			if n := bytes.IndexByte(data[i+2:], '\n'); n >= 0 {
				end = i + 2 + n
			}
		case '*':
			if n := bytes.Index(data[i+2:], []byte("*/")); n >= 0 {
				end = i + 2 + n + 2
			}
		default:
			continue
		}
		for j := i; j < end; j++ {
			if data[j] != '\r' && data[j] != '\n' {
				data[j] = ' '
			}
		}
		i = end - 1
	}
}
