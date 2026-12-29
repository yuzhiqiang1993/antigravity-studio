package model

import (
	"fmt"
	"slices"
	"strings"
)

const (
	maxHostLaunchArgsBytes = 4096
	maxHostLaunchArgsCount = 64
)

// ParseHostLaunchArgs 将用户填写的附加启动参数字符串安全拆分为 argv 数组。
//
// 仅做参数分词与引号解析，绝不经由 shell 执行：
//   - 单引号内全部按字面量保留；
//   - 双引号内兼容 Windows 路径反斜杠，仅当反斜杠紧邻双引号时按 CommandLineToArgvW 规则转义；
//   - 拒绝空字节、换行符、未闭合引号以及超长或过多参数。
func ParseHostLaunchArgs(raw string) ([]string, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	if len(raw) > maxHostLaunchArgsBytes {
		return nil, fmt.Errorf("launch arguments exceed max length of %d bytes", maxHostLaunchArgsBytes)
	}
	if strings.ContainsAny(raw, "\x00\r\n") {
		return nil, fmt.Errorf("launch arguments cannot contain control or newline characters")
	}

	var (
		args     []string
		current  strings.Builder
		inSingle bool
		inDouble bool
		hasToken bool
	)

	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		switch {
		case inSingle:
			if ch == '\'' {
				inSingle = false
			} else {
				current.WriteByte(ch)
			}
		case inDouble:
			if ch == '\\' {
				slashes := 1
				for i+slashes < len(raw) && raw[i+slashes] == '\\' {
					slashes++
				}
				if i+slashes < len(raw) && raw[i+slashes] == '"' {
					for range slashes / 2 {
						current.WriteByte('\\')
					}
					if slashes%2 == 1 {
						current.WriteByte('"')
					} else {
						inDouble = false
					}
					i += slashes
					continue
				}
				for range slashes {
					current.WriteByte('\\')
				}
				i += slashes - 1
				continue
			}
			if ch == '"' {
				inDouble = false
			} else {
				current.WriteByte(ch)
			}
		default:
			if ch == ' ' || ch == '\t' {
				if hasToken {
					args = append(args, current.String())
					current.Reset()
					hasToken = false
				}
				continue
			}
			if ch == '\'' {
				inSingle = true
				hasToken = true
				continue
			}
			if ch == '"' {
				inDouble = true
				hasToken = true
				continue
			}
			current.WriteByte(ch)
			hasToken = true
		}
	}

	if inSingle || inDouble {
		return nil, fmt.Errorf("unterminated quote in launch arguments")
	}
	if hasToken {
		args = append(args, current.String())
	}
	if len(args) > maxHostLaunchArgsCount {
		return nil, fmt.Errorf("too many launch arguments (max %d)", maxHostLaunchArgsCount)
	}
	return args, nil
}

// NormalizeCustomHostLaunchArgs 校验并规范化桌面宿主自定义启动参数映射。
func NormalizeCustomHostLaunchArgs(raw map[string]string) (map[string]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	out := make(map[string]string)
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	for _, rawKey := range keys {
		val := strings.TrimSpace(raw[rawKey])
		if val == "" {
			continue
		}
		normKey := strings.ToLower(strings.TrimSpace(rawKey))
		if normKey == string(HostTypeVSCode) {
			normKey = string(HostTypeExtension)
		}
		switch HostType(normKey) {
		case HostTypeApp, HostTypeIDE, HostTypeExtension:
		default:
			return nil, fmt.Errorf("host %q does not support custom launch arguments", normKey)
		}
		if _, err := ParseHostLaunchArgs(val); err != nil {
			return nil, fmt.Errorf("invalid launch arguments for %s: %w", normKey, err)
		}
		// 规范键 extension 优先于别名 vscode（排序后 extension 在 vscode 之前）。
		if _, exists := out[normKey]; !exists {
			out[normKey] = val
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}
