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
	entries, _ := ParseWithError(input)
	return entries
}

func parseRefreshTokenInput(input string) ([]RefreshTokenEntry, error) {
	return ParseWithError(input)
}

// ParseWithError 解析导入凭据；结构或平台不受支持时整批拒绝，错误不包含输入内容。
func ParseWithError(input string) ([]RefreshTokenEntry, error) {
	trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(input), "\ufeff"))
	if trimmed == "" {
		return nil, nil
	}

	// 已识别的 JSON 不得回退到文本扫描，避免误导入 access_token 或其他字段中的凭据。
	var raw any
	if err := json.Unmarshal([]byte(trimmed), &raw); err == nil {
		entries, err := parseCredentialJSON(raw)
		if err != nil {
			return nil, err
		}
		if len(entries) == 0 {
			return nil, fmt.Errorf("JSON 中未找到可导入的 Refresh Token")
		}
		return dedupeByToken(entries), nil
	} else if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		return nil, fmt.Errorf("JSON 格式无效，请检查后重新导入")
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

func parseCredentialJSON(raw any) ([]RefreshTokenEntry, error) {
	if obj, ok := raw.(map[string]any); ok {
		if err := validateCredentialContainer(obj); err != nil {
			return nil, err
		}
		// API 只解包明确的 data.accounts，不递归遍历任意 data 或其他字段。
		if _, hasAccounts := obj["accounts"]; !hasAccounts {
			if data, ok := obj["data"].(map[string]any); ok {
				if _, ok := data["accounts"]; ok {
					if err := validateCredentialContainer(data); err != nil {
						return nil, err
					}
					obj = data
				}
			}
		}
		if accounts, exists := obj["accounts"]; exists {
			list, ok := accounts.([]any)
			if !ok {
				return nil, fmt.Errorf("JSON accounts 必须为数组")
			}
			if err := validateSub2APIHeader(obj, list); err != nil {
				return nil, err
			}
			raw = list
		} else if accounts, exists := obj["trackedAccounts"]; exists {
			list, ok := accounts.([]any)
			if !ok {
				return nil, fmt.Errorf("JSON trackedAccounts 必须为数组")
			}
			raw = list
		} else {
			raw = []any{obj}
		}
	}

	var entries []RefreshTokenEntry
	if list, ok := raw.([]any); ok {
		for _, item := range list {
			entry, err := parseCredentialRecord(item)
			if err != nil {
				return nil, err
			}
			if entry != nil {
				entries = append(entries, *entry)
			}
		}
	}
	return entries, nil
}

func validateCredentialContainer(obj map[string]any) error {
	if platform, exists := obj["platform"]; exists && platform != "antigravity" {
		return fmt.Errorf("仅支持 Antigravity OAuth 账号，请仅选择 Antigravity OAuth 后重新导出")
	}
	if kind, exists := obj["type"]; exists && kind != "" && kind != "antigravity" && kind != "sub2api-data" && kind != "sub2api-bundle" && !(kind == "oauth" && obj["platform"] == "antigravity") {
		return fmt.Errorf("仅支持 Antigravity OAuth 账号，请仅选择 Antigravity OAuth 后重新导出")
	}
	return nil
}

func validateSub2APIHeader(obj map[string]any, accounts []any) error {
	_, sub2API := obj["proxies"]
	if _, hasType := obj["type"]; hasType {
		sub2API = true
	}
	for _, item := range accounts {
		if record, ok := item.(map[string]any); ok {
			_, credentials := record["credentials"]
			_, platform := record["platform"]
			sub2API = sub2API || credentials || platform
		}
	}
	if !sub2API {
		return nil // Studio 自有备份的 version 不属于 Sub2API 契约。
	}
	if kind, exists := obj["type"]; exists && kind != "" && kind != "sub2api-data" && kind != "sub2api-bundle" {
		return fmt.Errorf("不支持的 Sub2API 导出类型")
	}
	if version, exists := obj["version"]; exists && version != float64(0) && version != float64(1) {
		return fmt.Errorf("不支持的 Sub2API 导出版本，仅支持版本 0 或 1")
	}
	if proxies, exists := obj["proxies"]; exists {
		if _, ok := proxies.([]any); !ok {
			return fmt.Errorf("Sub2API proxies 必须为数组")
		}
	}
	return nil
}

func parseCredentialRecord(item any) (*RefreshTokenEntry, error) {
	obj, ok := item.(map[string]any)
	if !ok {
		return nil, nil
	}
	_, hasCredentials := obj["credentials"]
	_, hasPlatform := obj["platform"]
	if hasCredentials || hasPlatform {
		if obj["platform"] != "antigravity" || obj["type"] != "oauth" {
			return nil, fmt.Errorf("仅支持 Antigravity OAuth 账号，请仅选择 Antigravity OAuth 后重新导出")
		}
		credentials, ok := obj["credentials"].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("Antigravity OAuth 账号的 credentials 必须为对象")
		}
		entry := extractEntryFromMap(credentials)
		if entry == nil {
			return nil, fmt.Errorf("Antigravity OAuth 账号缺少 Refresh Token，不能仅凭 Access Token 迁移")
		}
		entry.Email = validCredentialEmail(credentialString(credentials["email"]))
		entry.Name = ""
		entry.CustomNote = credentialString(obj["notes"], obj["name"])
		return entry, nil
	}
	if kind, exists := obj["type"]; exists && kind != "antigravity" {
		return nil, fmt.Errorf("仅支持 Antigravity OAuth 账号，请仅选择 Antigravity OAuth 后重新导出")
	}
	entry := extractEntryFromMap(obj)
	if obj["type"] == "antigravity" && entry == nil {
		return nil, fmt.Errorf("CPA Antigravity 账号缺少 Refresh Token，不能仅凭 Access Token 迁移")
	}
	return entry, nil
}

func credentialString(values ...any) string {
	for _, value := range values {
		if s, ok := value.(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func validCredentialEmail(email string) string {
	if emailRegex.MatchString(email) {
		return email
	}
	return ""
}

func extractEntryFromMap(item any) *RefreshTokenEntry {
	obj, ok := item.(map[string]any)
	if !ok {
		return nil
	}

	tokensObj, _ := obj["tokens"].(map[string]any)
	profileObj, _ := obj["profile"].(map[string]any)

	token := credentialString(obj["refresh_token"], obj["refreshToken"], tokensObj["refresh_token"], tokensObj["refreshToken"])
	if alias := credentialString(obj["token"]); token == "" && alias != "" && tokenRegex.FindString(alias) == alias {
		token = alias
	}

	if token == "" {
		return nil
	}

	email := credentialString(obj["email"], obj["user_email"], obj["antigravity_cockpit_active_email"], profileObj["email"])
	name := credentialString(obj["name"], profileObj["name"])
	customNote := credentialString(obj["custom_note"], obj["customNote"], obj["note"])

	return &RefreshTokenEntry{
		Token:      token,
		Email:      validCredentialEmail(email),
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
