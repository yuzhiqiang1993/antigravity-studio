package quota

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const (
	accountDebugTimeout   = 30 * time.Second
	accountDebugBodyLimit = 2 << 20
	debugReadErrorPrefix  = "读取响应失败: "
)

func IsAccountDebugEndpoint(endpoint string) bool {
	switch endpoint {
	case "loadCodeAssist", "retrieveUserQuotaSummary", "fetchAvailableModels":
		return true
	default:
		return false
	}
}

// DebugAccountAPI 使用账号专属网络配置，但不生成、保存配额或套餐信息。
func (f *Fetcher) DebugAccountAPI(ctx context.Context, account model.AccountInfo, endpoint string) *model.AccountAPIDebugResult {
	return f.debugAccountAPI(ctx, account, endpoint, accountDebugTimeout)
}

func (f *Fetcher) debugAccountAPI(ctx context.Context, account model.AccountInfo, endpoint string, timeout time.Duration) *model.AccountAPIDebugResult {
	result := &model.AccountAPIDebugResult{AccountID: account.ID, Endpoint: endpoint, Attempts: []model.AccountAPIDebugAttempt{}}
	secrets := []string{account.Tokens.AccessToken, account.Tokens.RefreshToken}
	if account.Tokens.IDToken != nil {
		secrets = append(secrets, *account.Tokens.IDToken)
	}
	defer func() { redactAccountDebugResult(result, secrets) }()
	if !IsAccountDebugEndpoint(endpoint) {
		result.Error = "不支持的调试端点"
		return result
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// 不修改 Registry 的共享客户端。禁用自动重定向，既防止跨源鉴权泄漏，
	// 也确保每次实际 HTTP 请求都有独立记录。
	client := *f.clientFor(&account)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	token := account.Tokens.AccessToken
	refreshed := false
	refresh := func() error {
		refreshed = true
		if f.tokenRefresh == nil || strings.TrimSpace(account.Tokens.RefreshToken) == "" {
			return errors.New("账号无可用的 token 续期方式")
		}
		newToken, err := debugRefreshToken(ctx, f.tokenRefresh, account.Tokens.RefreshToken)
		secrets = append(secrets, newToken)
		if err != nil {
			return fmt.Errorf("token 续期失败: %w", err)
		}
		if strings.TrimSpace(newToken) == "" {
			return errors.New("token 续期返回空 access token")
		}
		token = newToken
		return nil
	}
	if err := ctx.Err(); err != nil {
		result.Error = err.Error()
		return result
	}
	if strings.TrimSpace(token) == "" {
		if err := refresh(); err != nil {
			result.Error = err.Error()
			return result
		}
	}

	request := func(name, body string) (string, error) {
		for {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			attempt := debugPostJSON(ctx, &client, cloudCodeHosts()[0]+"/v1internal:"+name, name, token, body, f.userAgentProvider)
			result.Attempts = append(result.Attempts, attempt)
			if attempt.StatusCode == http.StatusUnauthorized && !refreshed && ctx.Err() == nil {
				if err := refresh(); err != nil {
					return "", err
				}
				continue
			}
			if attempt.Error != "" {
				return "", errors.New(attempt.Error)
			}
			return attempt.Body, nil
		}
	}

	body, err := request("loadCodeAssist", `{"metadata":{"ideType":"ANTIGRAVITY"}}`)
	if err != nil {
		result.Error = "loadCodeAssist 失败: " + err.Error()
		return result
	}
	if endpoint == "loadCodeAssist" {
		return result
	}
	var root struct {
		Project json.RawMessage `json:"cloudaicompanionProject"`
	}
	if err := json.Unmarshal([]byte(body), &root); err != nil {
		result.Error = "loadCodeAssist 前置响应不是有效 JSON，无法解析 cloudaicompanionProject"
		return result
	}
	var project string
	if json.Unmarshal(root.Project, &project) != nil {
		var object struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(root.Project, &object) == nil {
			project = object.ID
		}
	}
	project = strings.TrimSpace(project)
	if project == "" {
		result.Error = "loadCodeAssist 前置响应缺少有效 cloudaicompanionProject，未请求目标端点"
		return result
	}
	requestBody, _ := json.Marshal(map[string]string{"project": project})
	if _, err := request(endpoint, string(requestBody)); err != nil {
		result.Error = endpoint + " 失败: " + err.Error()
	}
	return result
}

// 旧续期回调不接受 context：只等待到整条调试链路截止，使用缓冲通道避免
// 迟到的回调阻塞。底层续期仍由原 OAuth 客户端超时约束，可能在返回后完成 token 回写；
// 不会因此启动后续调试请求或配额刷新。
func debugRefreshToken(ctx context.Context, refresh TokenRefreshFunc, token string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	type reply struct {
		token string
		err   error
	}
	done := make(chan reply, 1)
	go func() {
		value, err := refresh(token)
		done <- reply{value, err}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case value := <-done:
		if err := ctx.Err(); err != nil {
			return "", err
		}
		return value.token, value.err
	}
}

func debugPostJSON(ctx context.Context, client *http.Client, target, endpoint, token, body string, provider ...func() string) (attempt model.AccountAPIDebugAttempt) {
	attempt = model.AccountAPIDebugAttempt{Endpoint: endpoint, URL: target, Method: http.MethodPost, RequestBody: body}
	start := time.Now()
	defer func() { attempt.DurationMs = time.Since(start).Milliseconds() }()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(body))
	if err != nil {
		attempt.Error = err.Error()
		return
	}
	if req.URL.User != nil {
		attempt.Error = "上游 host 配置不允许 URL 用户凭据"
		req.URL.User = nil
		attempt.URL = req.URL.String()
		return
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", cloudCodeUserAgent(provider...))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		attempt.Error = err.Error()
		return
	}
	defer resp.Body.Close()
	attempt.StatusCode = resp.StatusCode
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, accountDebugBodyLimit+1))
	if len(data) > accountDebugBodyLimit {
		attempt.Truncated = true
		data = data[:accountDebugBodyLimit]
	}
	attempt.Body = string(data)
	switch {
	case readErr != nil:
		attempt.Error = debugReadErrorPrefix + readErr.Error()
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		attempt.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			attempt.Error += "（调试请求禁止自动重定向）"
		}
	case attempt.Truncated:
		attempt.Error = "响应超过 2 MiB，已截断"
	}
	return
}

const debugRedacted = "[REDACTED]"

var (
	debugBearerPattern        = regexp.MustCompile(`(?i)\b(Bearer|Basic)\s+[a-z0-9._~+/=-]+`)
	debugSensitiveTextPattern = regexp.MustCompile(`(?i)(["']?(?:access[_ -]?token|refresh[_ -]?token|id[_ -]?token|authorization|proxy[_ -]?authorization|token)["']?\s*[:=]\s*)(?:"(?:\\.|[^"\\])*(?:"|$)|'(?:\\.|[^'\\])*(?:'|$)|[^\s,;<>]+(?:\s+[^\s,;<>]+)?)`)
	debugJWTPattern           = regexp.MustCompile(`\beyJ[a-zA-Z0-9_-]+\.[a-zA-Z0-9_-]+\.[a-zA-Z0-9_-]+\b`)
	debugSensitiveXMLPattern  = regexp.MustCompile(`(?is)(<(?:access[_-]?token|refresh[_-]?token|id[_-]?token|authorization|token)\b[^>]*>).*?(</[^>]+>|$)`)
)

func debugSensitiveKey(key string) bool {
	key = strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(key))
	switch key {
	case "accesstoken", "refreshtoken", "idtoken", "authorization", "proxyauthorization", "token":
		return true
	}
	return false
}

func redactAccountDebugResult(result *model.AccountAPIDebugResult, secrets []string) {
	// 先收集所有 JSON 敏感值，防止它们又出现在别的响应或错误中。
	var collect func(any)
	collect = func(value any) {
		switch value := value.(type) {
		case map[string]any:
			for key, child := range value {
				if debugSensitiveKey(key) {
					if text, ok := child.(string); ok {
						secrets = append(secrets, text)
					}
				}
				collect(child)
			}
		case []any:
			for _, child := range value {
				collect(child)
			}
		}
	}
	for _, attempt := range result.Attempts {
		var value any
		if json.Unmarshal([]byte(attempt.Body), &value) == nil {
			collect(value)
		}
	}
	sort.Slice(secrets, func(i, j int) bool { return len(secrets[i]) > len(secrets[j]) })
	replacements := make([]string, 0, len(secrets)*6)
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		encoded, _ := json.Marshal(secret)
		for _, variant := range []string{secret, url.QueryEscape(secret), url.PathEscape(secret), string(encoded[1 : len(encoded)-1])} {
			replacements = append(replacements, variant, debugRedacted)
		}
	}
	replacer := strings.NewReplacer(replacements...)
	text := func(value string) string {
		value = replacer.Replace(value)
		value = debugBearerPattern.ReplaceAllString(value, "$1 "+debugRedacted)
		value = debugSensitiveXMLPattern.ReplaceAllString(value, "${1}"+debugRedacted+"${2}")
		value = debugSensitiveTextPattern.ReplaceAllString(value, "${1}\""+debugRedacted+"\"")
		return debugJWTPattern.ReplaceAllString(value, debugRedacted)
	}
	var scrub func(any) any
	scrub = func(value any) any {
		switch value := value.(type) {
		case map[string]any:
			out := make(map[string]any, len(value))
			for key, child := range value {
				if debugSensitiveKey(key) {
					out[text(key)] = debugRedacted
				} else {
					out[text(key)] = scrub(child)
				}
			}
			return out
		case []any:
			for i := range value {
				value[i] = scrub(value[i])
			}
			return value
		case string:
			return text(value)
		default:
			return value
		}
	}
	sanitize := func(body string) string {
		var value any
		if json.Valid([]byte(body)) {
			decoder := json.NewDecoder(strings.NewReader(body))
			decoder.UseNumber()
			if decoder.Decode(&value) == nil {
				original, _ := json.Marshal(value)
				data, err := json.Marshal(scrub(value))
				if err == nil {
					// 保留未涉及脱敏的 HTTP 原文（包括缩进与数值表示）。
					if string(original) == string(data) && text(body) == body {
						return body
					}
					return string(data)
				}
			}
		}
		return text(body)
	}
	result.AccountID = text(result.AccountID)
	result.Endpoint = text(result.Endpoint)
	result.Error = text(result.Error)
	for i := range result.Attempts {
		a := &result.Attempts[i]
		a.Endpoint, a.URL, a.Method = text(a.Endpoint), text(a.URL), text(a.Method)
		if a.Truncated || strings.HasPrefix(a.Error, debugReadErrorPrefix) {
			// 超限或读取失败都可能在裸 token 中间读断；读取失败不改变超限标记。
			for j := 0; j < len(replacements); j += 2 {
				secret := replacements[j]
				for n := min(len(secret)-1, len(a.Body)); n > 0; n-- {
					if strings.HasSuffix(a.Body, secret[:n]) {
						a.Body = a.Body[:len(a.Body)-n] + debugRedacted
						break
					}
				}
			}
		}
		a.RequestBody, a.Body, a.Error = sanitize(a.RequestBody), sanitize(a.Body), text(a.Error)
	}
}
