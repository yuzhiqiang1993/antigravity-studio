package auth

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// NewAccountID 生成确定性账号 ID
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
	separators = []string{"----", "---", "::", ":", ",", "\t", " "}

	// 无法仅凭字符判断这是 Token 续行还是备注，不允许静默拼接或丢弃。
	tokenContinuationRegex = regexp.MustCompile(`^[A-Za-z0-9_\-]+$`)
)

// Parse 解析原始多格式输入文本，智能识别纯 Token、按行 email:token、JSON 数组或备份 accounts.json
func Parse(input string) []RefreshTokenEntry {
	entries, _ := ParseWithError(input)
	return entries
}

// ParseWithError 解析导入凭据；结构或平台不受支持时整批拒绝，错误不包含输入内容。
func ParseWithError(input string) ([]RefreshTokenEntry, error) {
	trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(input), "\ufeff"))
	if trimmed == "" {
		return nil, nil
	}

	// 已识别的 JSON 不得回退到文本扫描，避免误导入 access_token 或其他字段中的凭据。
	raw := json.RawMessage(trimmed)
	if json.Valid(raw) {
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

// 只接受字符串型标记，缺失、空串和非字符串在兼容校验中语义不同。
func credentialMatches(obj jsonwire.Object, field string, values ...string) bool {
	value, ok := obj.String(field)
	return ok && slices.Contains(values, value)
}

func parseCredentialJSON(raw json.RawMessage) ([]RefreshTokenEntry, error) {
	obj := jsonwire.ViewObject(raw)
	var list []json.RawMessage
	if obj != nil {
		if err := validateCredentialContainer(obj); err != nil {
			return nil, err
		}
		if obj["accounts"] == nil {
			if data := obj.Object("data"); data["accounts"] != nil {
				if err := validateCredentialContainer(data); err != nil {
					return nil, err
				}
				obj = data
			}
		}
		switch {
		case obj["accounts"] != nil:
			list = obj.Array("accounts")
			if list == nil {
				return nil, fmt.Errorf("JSON accounts 必须为数组")
			}
		case obj["trackedAccounts"] != nil:
			list = obj.Array("trackedAccounts")
			if list == nil {
				return nil, fmt.Errorf("JSON trackedAccounts 必须为数组")
			}
		default:
			entry, err := parseCredentialRecord(obj)
			if entry == nil {
				return nil, err
			}
			return []RefreshTokenEntry{*entry}, err
		}
	} else if len(raw) == 0 || raw[0] != '[' || json.Unmarshal(raw, &list) != nil {
		return nil, nil
	}
	records := make([]jsonwire.Object, 0, len(list))
	sub2API := obj["type"] != nil || obj["proxies"] != nil
	for _, item := range list {
		if record := jsonwire.ViewObject(item); record != nil {
			sub2API = sub2API || record["credentials"] != nil || record["platform"] != nil
			records = append(records, record)
		}
	}
	if obj["accounts"] != nil && sub2API {
		if err := validateSub2APIHeader(obj); err != nil {
			return nil, err
		}
	}
	var entries []RefreshTokenEntry
	for _, record := range records {
		entry, err := parseCredentialRecord(record)
		if err != nil {
			return nil, err
		}
		if entry != nil {
			entries = append(entries, *entry)
		}
	}
	return entries, nil
}

const unsupportedCredential = "仅支持 Antigravity OAuth 账号，请仅选择 Antigravity OAuth 后重新导出"

func validateCredentialContainer(obj jsonwire.Object) error {
	if obj["platform"] != nil && !credentialMatches(obj, "platform", "antigravity") {
		return errors.New(unsupportedCredential)
	}
	if obj["type"] != nil && !credentialMatches(obj, "type", "", "antigravity", "sub2api-data", "sub2api-bundle") && !(credentialMatches(obj, "type", "oauth") && credentialMatches(obj, "platform", "antigravity")) {
		return errors.New(unsupportedCredential)
	}
	return nil
}

func validateSub2APIHeader(obj jsonwire.Object) error {
	if obj["type"] != nil && !credentialMatches(obj, "type", "", "sub2api-data", "sub2api-bundle") {
		return fmt.Errorf("不支持的 Sub2API 导出类型")
	}
	if raw := obj["version"]; raw != nil {
		var version *float64
		if json.Unmarshal(raw, &version) != nil || version == nil || (*version != 0 && *version != 1) {
			return fmt.Errorf("不支持的 Sub2API 导出版本，仅支持版本 0 或 1")
		}
	}
	if raw := obj["proxies"]; len(raw) > 0 && raw[0] != '[' {
		return fmt.Errorf("Sub2API proxies 必须为数组")
	}
	return nil
}

func parseCredentialRecord(obj jsonwire.Object) (*RefreshTokenEntry, error) {
	if obj["credentials"] != nil || obj["platform"] != nil {
		if !credentialMatches(obj, "platform", "antigravity") || !credentialMatches(obj, "type", "oauth") {
			return nil, errors.New(unsupportedCredential)
		}
		credentials := obj.Object("credentials")
		if credentials == nil {
			return nil, fmt.Errorf("Antigravity OAuth 账号的 credentials 必须为对象")
		}
		entry := extractEntryFromMap(credentials)
		if entry == nil {
			return nil, fmt.Errorf("Antigravity OAuth 账号缺少 Refresh Token，不能仅凭 Access Token 迁移")
		}
		entry.Email = validCredentialEmail(credentials.FirstString("email"))
		entry.Name = ""
		entry.CustomNote = obj.FirstString("notes", "name")
		return entry, nil
	}
	if obj["type"] != nil && !credentialMatches(obj, "type", "antigravity") {
		return nil, errors.New(unsupportedCredential)
	}
	entry := extractEntryFromMap(obj)
	if obj["type"] != nil && entry == nil {
		return nil, fmt.Errorf("CPA Antigravity 账号缺少 Refresh Token，不能仅凭 Access Token 迁移")
	}
	return entry, nil
}

func validCredentialEmail(email string) string {
	if model.IsValidAccountEmail(email) {
		return strings.TrimSpace(email)
	}
	return ""
}

func extractEntryFromMap(obj jsonwire.Object) *RefreshTokenEntry {
	tokensObj := obj.Object("tokens")
	profileObj := obj.Object("profile")
	token := cmp.Or(obj.FirstString("refresh_token", "refreshToken"), tokensObj.FirstString("refresh_token", "refreshToken"))
	if alias := obj.FirstString("token"); token == "" && alias != "" && tokenRegex.FindString(alias) == alias {
		token = alias
	}

	if token == "" {
		return nil
	}

	email := cmp.Or(obj.FirstString("email", "user_email", "antigravity_cockpit_active_email"), profileObj.FirstString("email"))
	name := cmp.Or(obj.FirstString("name"), profileObj.FirstString("name"))
	customNote := obj.FirstString("custom_note", "customNote", "note")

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

		if model.IsValidAccountEmail(first) && tokenRegex.MatchString(second) {
			return first, tokenRegex.FindString(second)
		}
		if tokenRegex.MatchString(first) && model.IsValidAccountEmail(second) {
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
