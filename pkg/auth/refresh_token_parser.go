package auth

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// NewAccountID 生成确定性账号 ID，与 KMP newAccountId 完全一致：
// "acc_" + sha256(email.trim().lowercase()) 前 8 字节的十六进制。
//
// 确定性 ID 保证同一邮箱重复导入始终得到同一 ID，
// 与 KMP 已写入 accounts.v1.json 的账号可以互相覆盖更新，而不是产生重复账号。
func NewAccountID(email string) string {
	normalized := strings.ToLower(strings.TrimSpace(email))
	sum := sha256.Sum256([]byte(normalized))
	return "acc_" + fmt.Sprintf("%x", sum[:8])
}

// RefreshTokenEntry 代表解析出的单条账号与 Token 凭据
type RefreshTokenEntry struct {
	Token      string `json:"token"`
	Email      string `json:"email,omitempty"`
	Name       string `json:"name,omitempty"`
	CustomNote string `json:"custom_note,omitempty"`
}

var (
	tokenRegex = regexp.MustCompile(`1//[a-zA-Z0-9_\-]+`)
	emailRegex = regexp.MustCompile(`^[a-zA-Z0-9_.+-]+@[a-zA-Z0-9-]+\.[a-zA-Z0-9-.]+$`)
	separators = []string{"----", "---", "::", ":", ",", "\t", " "}

	// 无法仅凭字符判断这是 Token 续行还是备注，不允许静默拼接或丢弃。
	tokenContinuationRegex = regexp.MustCompile(`^[A-Za-z0-9_\-]+$`)
)

// Parse 解析原始多格式输入文本，智能识别纯 Token、按行 email:token、JSON 数组或备份 accounts.json
func Parse(input string) []RefreshTokenEntry {
	entries, _ := parseRefreshTokenInput(input)
	return entries
}

func parseRefreshTokenInput(input string) ([]RefreshTokenEntry, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return nil, nil
	}

	// 1. 尝试作为 JSON 解析
	jsonEntries := tryParseJSON(trimmed)
	if len(jsonEntries) > 0 {
		return dedupeByToken(jsonEntries), nil
	}

	// 2. 尝试作为按行文本解析
	lineEntries, err := parseLines(trimmed)
	if err != nil {
		return nil, err
	}
	if len(lineEntries) > 0 {
		return dedupeByToken(lineEntries), nil
	}

	// 3. 兜底正则全局提取所有的 1//... Refresh Token
	matches := tokenRegex.FindAllString(trimmed, -1)
	if len(matches) > 0 {
		var entries []RefreshTokenEntry
		for _, m := range matches {
			entries = append(entries, RefreshTokenEntry{Token: m})
		}
		return dedupeByToken(entries), nil
	}

	return nil, nil
}

func tryParseJSON(input string) []RefreshTokenEntry {
	var raw any
	if err := json.Unmarshal([]byte(input), &raw); err != nil {
		return nil
	}

	switch val := raw.(type) {
	case []any:
		var list []RefreshTokenEntry
		for _, item := range val {
			if entry := extractEntryFromMap(item); entry != nil {
				list = append(list, *entry)
			}
		}
		return list
	case map[string]any:
		// 支持 {"accounts": [...]} 或 {"trackedAccounts": [...]}
		if accs, ok := val["accounts"].([]any); ok {
			var list []RefreshTokenEntry
			for _, item := range accs {
				if entry := extractEntryFromMap(item); entry != nil {
					list = append(list, *entry)
				}
			}
			return list
		}
		if accs, ok := val["trackedAccounts"].([]any); ok {
			var list []RefreshTokenEntry
			for _, item := range accs {
				if entry := extractEntryFromMap(item); entry != nil {
					list = append(list, *entry)
				}
			}
			return list
		}
		// 单个对象
		if entry := extractEntryFromMap(val); entry != nil {
			return []RefreshTokenEntry{*entry}
		}
	}

	return nil
}

func extractEntryFromMap(item any) *RefreshTokenEntry {
	obj, ok := item.(map[string]any)
	if !ok {
		return nil
	}

	tokensObj, _ := obj["tokens"].(map[string]any)
	profileObj, _ := obj["profile"].(map[string]any)

	asString := func(v any) string {
		if s, ok := v.(string); ok {
			return strings.TrimSpace(s)
		}
		return ""
	}

	token := asString(obj["refresh_token"])
	if token == "" {
		token = asString(obj["refreshToken"])
	}
	if token == "" {
		token = asString(obj["token"])
	}
	if token == "" && tokensObj != nil {
		token = asString(tokensObj["refresh_token"])
		if token == "" {
			token = asString(tokensObj["refreshToken"])
		}
	}

	if token == "" {
		return nil
	}

	email := asString(obj["email"])
	if email == "" {
		email = asString(obj["user_email"])
	}
	if email == "" {
		email = asString(obj["antigravity_cockpit_active_email"])
	}
	if email == "" && profileObj != nil {
		email = asString(profileObj["email"])
	}

	var validEmail string
	if email != "" && emailRegex.MatchString(email) {
		validEmail = email
	}

	name := asString(obj["name"])
	if name == "" && profileObj != nil {
		name = asString(profileObj["name"])
	}

	customNote := asString(obj["custom_note"])
	if customNote == "" {
		customNote = asString(obj["customNote"])
	}
	if customNote == "" {
		customNote = asString(obj["note"])
	}

	return &RefreshTokenEntry{
		Token:      token,
		Email:      validEmail,
		Name:       name,
		CustomNote: customNote,
	}
}

func parseLines(input string) ([]RefreshTokenEntry, error) {
	var results []RefreshTokenEntry
	lines := strings.Split(input, "\n")

	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		line = strings.TrimPrefix(line, "-")
		line = strings.TrimPrefix(line, "*")
		line = strings.TrimSpace(line)

		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}

		email, token := splitLineEntry(line)
		if token == "" {
			continue
		}

		if i+1 < len(lines) && tokenContinuationRegex.MatchString(strings.TrimSpace(lines[i+1])) {
			return nil, fmt.Errorf("第 %d 行可能是 Token 续行或备注，无法安全识别。请将同一条 Token 放在一行；如果是备注，请在行首加 #", i+2)
		}

		results = append(results, RefreshTokenEntry{Token: token, Email: email})
	}

	return results, nil
}

// splitLineEntry 从单行中提取 email 与 token，兼容 email:token、token:email 与纯 token。
func splitLineEntry(line string) (email, token string) {
	for _, sep := range separators {
		if !strings.Contains(line, sep) {
			continue
		}
		parts := strings.Split(line, sep)
		if len(parts) < 2 {
			continue
		}

		first := strings.Trim(strings.TrimSpace(parts[0]), `"'`)
		second := strings.Trim(strings.TrimSpace(parts[1]), `"'`)

		if emailRegex.MatchString(first) && tokenRegex.MatchString(second) {
			return first, tokenRegex.FindString(second)
		}
		if tokenRegex.MatchString(first) && emailRegex.MatchString(second) {
			return second, tokenRegex.FindString(first)
		}
	}

	return "", tokenRegex.FindString(line)
}

func dedupeByToken(entries []RefreshTokenEntry) []RefreshTokenEntry {
	seen := make(map[string]bool)
	var out []RefreshTokenEntry
	for _, e := range entries {
		if !seen[e.Token] {
			seen[e.Token] = true
			out = append(out, e)
		}
	}
	return out
}
