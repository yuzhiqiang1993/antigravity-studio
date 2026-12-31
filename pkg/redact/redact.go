// Package redact 提供零外部依赖的统一凭据、令牌、私钥、URL 用户信息与敏感字段脱敏能力。
package redact

import (
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// DefaultMarker 是自由文本片段替换与默认整段掩蔽标记。
const DefaultMarker = "[REDACTED]"

var (
	// 名称和 ID 可由用户填写，误粘的 URL、令牌、报文和长文本不进入控制面。
	unsafeModelLabelRe = regexp.MustCompile(`(?i)://|[?&={}"\x00-\x1f]|:[^\s/]+@|\b(bearer\s|sk-|AIza|ya29\.|1//|api[_-]?key\b|access_token\b|refresh_token\b)`)

	// fragmentPattern 匹配可定位并替换的敏感凭据片段（鉴权头、已知前缀令牌、JWT、PEM 私钥、URL 用户信息、键值参数）。
	fragmentPattern = regexp.MustCompile(
		`(?i:\b(?:bearer|basic)[ \t]+[^\s"',;&}\]]+` +
			`|\b(?:authorization|cookie|(?:access|refresh|auth|id|csrf)[_-]?token|x-goog-api-key|api[_-]?key|client[_-]?secret|private[_-]?key|pass(?:word|wd|phrase)|code[_-]?verifier|credential|secret|signature)["']?[ \t]*[:=][ \t]*` +
			`(?:"(?:\\.|[^"\\\r\n])*"|'(?:\\.|[^'\\\r\n])*'|(?:(?:bearer|basic)[ \t]+)?[^\s"',;&}\]]+)` +
			`|--[a-z0-9_-]*(?:key|token|password|passwd|secret|authorization)[ \t]+(?:"[^"\r\n]*"|'[^'\r\n]*'|[^\s"']+)` +
			`|[?&#](?:code|token|key|api_key|access_token|refresh_token|id_token|secret|auth|signature|sig|x-goog-api-key)=(?:[^&#\s"',;}\]]+)` +
			`|[a-z][a-z0-9+.-]*://[^/\s?#@]+@` +
			`|-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----[\s\S]*?(?:-----END [A-Z0-9 ]*PRIVATE KEY-----|$))` +
			`|(?:\bya29\.[A-Za-z0-9_./+\x7e=!-]{6,}|(?:^|[^A-Za-z0-9/])1//[A-Za-z0-9_./+\x7e=!-]{8,}|\bAIza[A-Za-z0-9_-]{8,}|\bsk-[A-Za-z0-9._-]{6,}|\b(?:gh[pousr]_|github_pat_)[A-Za-z0-9_]{8,}|\beyJ[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]*)`,
	)

	// assignmentHintPattern 捕获截断体或特殊编码（如 %3D）中的疑似敏感赋值，供整段掩蔽判断使用。
	assignmentHintPattern = regexp.MustCompile(
		`(?i)(?:\b(?:authorization|cookie|(?:access|refresh|auth|id|csrf)[_ -]?token|x-goog-api-key|api[_ -]?key|client[_ -]?secret|private[_ -]?key|pass(?:word|wd|phrase)|credential|secret|signature)[\\"'\s]*(?:[:=]|%3d)` +
			`|\b(?:token|key|auth|code)[\\"'\s]*(?:[:=]|%3d)[\\"'\s]*[^\s"',;&}\]]{6,})`,
	)

	// secretFieldPattern 匹配 JSON / Map / Header 中应掩蔽值的敏感键名。
	secretFieldPattern = regexp.MustCompile(
		`(?i)(?:authorization|cookie|(?:access|refresh|auth|id|csrf|session)[_-]?(?:token|cookie)|api[_-]?key|client[_-]?secret|private[_-]?key|pass(?:word|wd|phrase)|credential|secret|signature|^token$|^key$|^auth$|^bearer$|^x-.*-(?:token|key|auth|signature)$)`,
	)

	urlTokenPattern = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://[^\s"'<>]+`)
)

// ModelLabel 对模型或服务商标识做不依赖本地配置的过滤。
func ModelLabel(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	if utf8.RuneCountInString(value) > 128 || unsafeModelLabelRe.MatchString(value) || ContainsCredential(value) {
		return ""
	}
	return value
}

// ContainsCredential 判断文本是否包含疑似凭据、密钥、鉴权头或带用户信息的 URL。
// 普通邮箱地址（如 user@example.com）与普通 UUID/会话 ID 不会被误判。
func ContainsCredential(raw string) bool {
	if raw == "" {
		return false
	}
	return fragmentPattern.MatchString(raw) || assignmentHintPattern.MatchString(raw)
}

// ContainsCredentialBytes 判断字节片是否包含疑似凭据。
func ContainsCredentialBytes(raw []byte) bool {
	if len(raw) == 0 {
		return false
	}
	return fragmentPattern.Match(raw) || assignmentHintPattern.Match(raw)
}

// Text 将文本中匹配到的敏感片段替换为 [REDACTED]，保留其余非敏感上下文。
func Text(raw string) string {
	return TextWithMarker(raw, DefaultMarker)
}

// TextWithMarker 将文本中匹配到的敏感片段替换为指定 marker（为空时使用 [REDACTED]）。
func TextWithMarker(raw, marker string) string {
	if raw == "" {
		return ""
	}
	if marker == "" {
		marker = DefaultMarker
	}
	out := strings.ReplaceAll(raw, "\x00", "")
	return fragmentPattern.ReplaceAllStringFunc(out, func(match string) string {
		// 保留 "1//" 前置分隔符（非单词边界捕获的首字符）。
		if len(match) > 3 && match[1:4] == "1//" && !isAlphaNumSlash(match[0]) {
			return match[:1] + "1//" + marker
		}
		lower := strings.ToLower(match)
		for _, prefix := range []string{"bearer ", "bearer\t", "basic ", "basic\t"} {
			if strings.HasPrefix(lower, prefix) {
				return match[:len(prefix)-1] + " " + marker
			}
		}
		for _, tokenPrefix := range []string{"sk-", "AIza", "ya29.", "1//", "ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_"} {
			if strings.HasPrefix(match, tokenPrefix) {
				return tokenPrefix + marker
			}
		}
		return marker
	})
}

func isAlphaNumSlash(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '/'
}

// Bytes 将字节片中的敏感片段替换为 [REDACTED]；未命中时原样返回原切片避免额外分配。
func Bytes(raw []byte) []byte {
	if !fragmentPattern.Match(raw) {
		return raw
	}
	return []byte(Text(string(raw)))
}

// SafeMessage 面向 UI 提示与外部状态输出：一旦发现疑似凭据即整段替换为 [REDACTED]，避免泄露截断残片。
func SafeMessage(raw string) string {
	return SafeMessageWithFallback(raw, DefaultMarker)
}

// SafeMessageWithFallback 命中疑似凭据时整段返回 fallback（允许传空串或 "•••"），否则清理空字节后返回原文。
func SafeMessageWithFallback(raw, fallback string) string {
	if raw == "" {
		return ""
	}
	if ContainsCredential(raw) {
		return fallback
	}
	return strings.ReplaceAll(raw, "\x00", "")
}

// SafeError 当 err 包含疑似凭据时返回仅含 marker 的脱敏错误，否则原样返回 err。
func SafeError(err error, marker string) error {
	if err == nil {
		return nil
	}
	if marker == "" {
		marker = DefaultMarker
	}
	if ContainsCredential(err.Error()) {
		return errors.New(marker)
	}
	return err
}

// IsSecretFieldName 判断结构化 JSON / Header 字段名是否属于敏感凭据字段。
func IsSecretFieldName(name string) bool {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return false
	}
	return secretFieldPattern.MatchString(trimmed)
}

// PublicEndpoint 剥离 URL 中的用户信息、Query 与 Fragment；
// keepPath 为 false 时仅保留 scheme://host；指定 allowedSchemes 时不匹配的 scheme 返回空串。
func PublicEndpoint(raw string, keepPath bool, allowedSchemes ...string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if len(allowedSchemes) > 0 {
		matched := slices.ContainsFunc(allowedSchemes, func(s string) bool {
			return strings.EqualFold(strings.TrimSpace(s), scheme)
		})
		if !matched {
			return ""
		}
	}
	clean := url.URL{
		Scheme: scheme,
		Host:   u.Host,
	}
	if keepPath {
		clean.Path = strings.TrimRight(u.Path, "/")
	}
	return clean.String()
}

// SanitizeInlineURLs 将文本中的内嵌 URL 剥离用户信息、查询串和锚点，并对剩余文本做凭据片段替换。
func SanitizeInlineURLs(raw, marker string) string {
	if raw == "" {
		return ""
	}
	if marker == "" {
		marker = DefaultMarker
	}
	cleaned := urlTokenPattern.ReplaceAllStringFunc(raw, func(token string) string {
		// 剥离尾部常见标点后解析，再拼回尾部标点。
		suffix := ""
		trimmed := token
		for len(trimmed) > 0 && strings.ContainsRune(".,;:)]}", rune(trimmed[len(trimmed)-1])) {
			suffix = trimmed[len(trimmed)-1:] + suffix
			trimmed = trimmed[:len(trimmed)-1]
		}
		pub := PublicEndpoint(trimmed, true)
		if pub == "" {
			return marker + suffix
		}
		return TextWithMarker(pub, marker) + suffix
	})
	return TextWithMarker(cleaned, marker)
}
