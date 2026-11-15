package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// testAccountClaude 对单账号执行多模型多轮发信检测。
func (s *ClaudeScreeningService) testAccountClaude(
	ctx context.Context,
	account model.AccountInfo,
	models []ClaudeModelOption,
	rounds int,
	onProgress func(step, total int, message string),
) (model.ProviderStatus, error) {
	if len(models) == 0 {
		return model.ProviderStatusUntested, fmt.Errorf("未从官方模型探针获取到 Claude 族模型，请确保已登录官方账号并同步模型")
	}

	token := strings.TrimSpace(account.Tokens.AccessToken)
	expired := store.IsOAuthTokenExpiringSoon(account.Tokens, 60)
	if (token == "" || expired) && strings.TrimSpace(account.Tokens.RefreshToken) != "" {
		onProgress(0, len(models)*rounds, "正在刷新 Access Token...")
		if s.deps.RefreshAccessToken == nil {
			return model.ProviderStatusUntested, fmt.Errorf("未注入令牌续期依赖")
		}
		newToken, expiry, err := s.deps.RefreshAccessToken(ctx, account.Tokens.RefreshToken)
		if err != nil {
			return model.ProviderStatusUntested, fmt.Errorf("Token 刷新失败: %w", err)
		}
		if err := ctx.Err(); err != nil {
			return model.ProviderStatusUntested, err
		}
		if s.deps.UpdateTokensIfUnchanged != nil {
			committed, err := s.deps.UpdateTokensIfUnchanged(account.ID, account.Tokens, model.OAuthTokens{
				AccessToken:     newToken,
				ExpiryTimestamp: expiry,
			})
			if err != nil {
				return model.ProviderStatusUntested, fmt.Errorf("%w: %w", errScreeningTokenCommit, err)
			}
			if !committed {
				return model.ProviderStatusUntested, fmt.Errorf("%w: 账号凭据已变化，请重新筛查", errScreeningTokenCommit)
			}
		}
		token = newToken
	}
	if token == "" {
		return model.ProviderStatusUntested, fmt.Errorf("账号缺少可用 Access Token")
	}

	projectID := s.resolveProjectID(ctx, account, token)

	total := len(models) * rounds
	step := 0
	for _, m := range models {
		for round := 1; round <= rounds; round++ {
			if ctx.Err() != nil {
				return model.ProviderStatusUntested, ctx.Err()
			}
			step++
			msg := fmt.Sprintf("正在进行第 %d/%d 次发信测试...", round, rounds)
			if len(models) > 1 {
				msg = fmt.Sprintf("正在测试 %s (第 %d/%d 轮)...", m.DisplayName, round, rounds)
			}
			onProgress(step, total, msg)

			if err := s.executeRound(ctx, account, m, round, token, projectID); err != nil {
				return model.ProviderStatusUntested, fmt.Errorf("%s 第 %d 轮测试失败 (%w)", m.DisplayName, round, err)
			}
			if step < total {
				select {
				case <-ctx.Done():
					return model.ProviderStatusUntested, ctx.Err()
				case <-time.After(claudeRoundDelayMs * time.Millisecond):
				}
			}
		}
	}
	return model.ProviderStatusAvailable, nil
}

// executeRound 执行单轮发信（1:1 对齐 Kotlin ClaudeTestExecutor.executeRound）。
func (s *ClaudeScreeningService) executeRound(ctx context.Context, account model.AccountInfo, m ClaudeModelOption, round int, token, projectID string) error {
	client := s.clientFor(&account)
	var lastErr error
	rateLimitRetries := 0

	endpoints := claudeEndpoints()
	for _, endpoint := range endpoints {
		for _, candidateModel := range m.CandidateIDs {
			for attempt := 0; attempt < 2; attempt++ {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				status, body, err := s.postClaudeProbe(ctx, client, endpoint, candidateModel, token, projectID)
				if err != nil {
					lastErr = fmt.Errorf("网络异常: %w", err)
					break
				}
				switch status {
				case http.StatusOK:
					if isValidClaudeResponse(body) {
						return nil
					}
					lastErr = fmt.Errorf("响应内容异常")
				case http.StatusForbidden:
					return fmt.Errorf("403 Forbidden: 无 Claude 访问权限")
				case http.StatusTooManyRequests:
					if rateLimitRetries < claudeRateLimitRetries {
						rateLimitRetries++
						backoff := time.Duration(rateLimitRetries*3) * time.Second
						select {
						case <-ctx.Done():
							return ctx.Err()
						case <-time.After(backoff):
						}
						attempt--
						continue
					}
					return &RateLimitedError{Msg: fmt.Sprintf("429: 触发限流（已重试 %d 次仍受限）", claudeRateLimitRetries)}
				case http.StatusNotFound:
					if lastErr == nil {
						label := strings.TrimSpace(m.ID)
						if label == "" {
							label = candidateModel
						}
						lastErr = fmt.Errorf("404: 模型未就绪 (%s)", label)
					}
				case http.StatusUnauthorized:
					lastErr = fmt.Errorf("401: Token 失效")
				default:
					lastErr = fmt.Errorf("HTTP %d", status)
				}
				break
			}
		}
		// 若显式配置了自定义环境变量端点且已产生错误，不再回退公网端点以避免向真实 Google 泄露测试/代理流量
		if network.CloudCodeEnvBaseURL() != "" && lastErr != nil {
			break
		}
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("发信未响应")
	}
	return lastErr
}

// postClaudeProbe 发送一次探针请求。
func (s *ClaudeScreeningService) postClaudeProbe(ctx context.Context, client *http.Client, endpoint, candidateModel, token, projectID string) (int, string, error) {
	payload := map[string]any{
		"project": projectID,
		"model":   candidateModel,
		"request": map[string]any{
			"contents": []any{
				map[string]any{
					"role": "user",
					"parts": []any{
						map[string]any{"text": "ping"},
					},
				},
			},
			"generationConfig": map[string]any{
				"candidateCount":  1,
				"maxOutputTokens": claudeMaxOutputTokens,
			},
		},
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return 0, "", err
	}

	reqCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, strings.NewReader(string(bodyBytes)))
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", network.DefaultCloudCodeHostUserAgent())
	req.Header.Set("X-Goog-Api-Client", claudeClientHeader)

	resp, err := client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, "", err
	}
	return resp.StatusCode, string(data), nil
}

// resolveProjectID 解析 CloudCode 项目 ID（1:1 对齐 Kotlin resolveProjectId）。
func (s *ClaudeScreeningService) resolveProjectID(ctx context.Context, account model.AccountInfo, token string) string {
	client := s.clientFor(&account)

	ctx2, cancel := context.WithTimeout(ctx, claudeProjectResolveTo)
	defer cancel()

	for _, endpoint := range claudeEndpoints() {
		host := endpoint
		if idx := strings.Index(endpoint, "/v1internal"); idx >= 0 {
			host = endpoint[:idx]
		}
		project, err := s.loadCodeAssistProject(ctx2, client, host, token)
		if err == nil && project != "" {
			return project
		}
	}
	return claudeDefaultProjectID
}

// loadCodeAssistProject 调用 loadCodeAssist 提取项目 ID。
func (s *ClaudeScreeningService) loadCodeAssistProject(ctx context.Context, client *http.Client, host, token string) (string, error) {
	reqCtx, cancel := context.WithTimeout(ctx, claudeProjectResolveTo)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, host+"/v1internal:loadCodeAssist",
		strings.NewReader(`{"metadata":{"ideType":"ANTIGRAVITY"}}`))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", network.DefaultCloudCodeHostUserAgent())
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	if !json.Valid(data) {
		return "", fmt.Errorf("invalid loadCodeAssist JSON")
	}
	return network.ParseCloudCodeProjectID(data), nil
}

// clientFor 返回账号生效的 HTTP 客户端。
func (s *ClaudeScreeningService) clientFor(account *model.AccountInfo) *http.Client {
	if s.deps.ClientRegistry == nil {
		if defaultHTTPClient == nil {
			defaultHTTPClient = &http.Client{Timeout: 30 * time.Second}
		}
		return defaultHTTPClient
	}
	return s.deps.ClientRegistry.GetAPIClient(account)
}

var defaultHTTPClient *http.Client

// claudeEndpoints 返回待尝试的上游端点（1:1 对齐 Kotlin getEndpoints）。
func claudeEndpoints() []string {
	const defaultEndpoint = network.DefaultCloudCodeBaseURL + "/v1internal:streamGenerateContent"
	if envURL := network.CloudCodeEnvBaseURL(); envURL != "" {
		primary := envURL + "/v1internal:streamGenerateContent"
		if primary != defaultEndpoint {
			return []string{primary, defaultEndpoint}
		}
	}
	return []string{defaultEndpoint}
}

// isValidClaudeResponse 校验响应是否包含有效候选内容
// （1:1 对齐 Kotlin isValidClaudeResponse + hasCandidateContent）。
func isValidClaudeResponse(bodyText string) bool {
	trimmed := strings.TrimSpace(bodyText)
	if trimmed == "" {
		return false
	}

	var element any
	if err := json.Unmarshal([]byte(trimmed), &element); err == nil {
		// 数组形态需逐元素校验（对齐 Kotlin `element is JsonArray -> element.any { hasCandidateContent(it) }`）
		if arr, ok := element.([]any); ok {
			for _, item := range arr {
				if hasCandidateContent(item) {
					return true
				}
			}
			return false
		}
		return hasCandidateContent(element)
	}

	// SSE 形态：逐行解析 data: 前缀
	for _, line := range strings.Split(trimmed, "\n") {
		clean := strings.TrimSpace(line)
		clean = strings.TrimPrefix(clean, "data:")
		clean = strings.TrimSpace(clean)
		if clean == "" || clean == "[DONE]" {
			continue
		}
		var el any
		if err := json.Unmarshal([]byte(clean), &el); err == nil {
			if hasCandidateContent(el) {
				return true
			}
		}
	}
	return false
}

func hasCandidateContent(element any) bool {
	obj, ok := element.(map[string]any)
	if !ok {
		return false
	}
	target := obj
	if nested, ok := obj["response"].(map[string]any); ok {
		target = nested
	}

	if candidates, ok := target["candidates"].([]any); ok && len(candidates) > 0 {
		for _, c := range candidates {
			candObj, ok := c.(map[string]any)
			if !ok {
				continue
			}
			if content, ok := candObj["content"].(map[string]any); ok {
				if parts, ok := content["parts"].([]any); ok {
					for _, p := range parts {
						pObj, ok := p.(map[string]any)
						if !ok {
							continue
						}
						text, _ := pObj["text"].(string)
						thought, _ := pObj["thought"].(string)
						if strings.TrimSpace(text) != "" || strings.TrimSpace(thought) != "" {
							return true
						}
					}
				}
			}
			if _, exists := candObj["finishReason"]; exists {
				return true
			}
		}
	}

	if usage, ok := target["usageMetadata"].(map[string]any); ok {
		if count, ok := claudeNumericFromAny(usage["candidatesTokenCount"]); ok && count > 0 {
			return true
		}
	}
	return false
}

// isNetworkOrServerError 判定网络抖动或服务端偶发错误
// （1:1 对齐 Kotlin 的 SocketTimeout/Connect/UnknownHost + 5xx + timeout 文本判定）。
func isNetworkOrServerError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return true
	}
	msg := strings.ToLower(err.Error())
	for _, kw := range []string{"timed out", "timeout", "超时", "connection refused", "no such host",
		"network is unreachable", "network is down", "eof", "reset by peer",
		"http 500", "http 502", "http 503", "http 504",
		"网络异常", "发信未响应"} {
		if strings.Contains(msg, kw) {
			return true
		}
	}
	return false
}

// ExtractClaudeModels 从官方目录模型中提取 Claude 族候选
// （1:1 对齐 Kotlin `ClaudeModelCatalog.extractClaudeModels`）。
func ExtractClaudeModels(models []model.OfficialCatalogModel) []ClaudeModelOption {
	if len(models) == 0 {
		return nil
	}

	var claudeModels []model.OfficialCatalogModel
	for _, m := range models {
		if IsClaudeModel(m) {
			claudeModels = append(claudeModels, m)
		}
	}

	var targets []model.OfficialCatalogModel
	for _, m := range claudeModels {
		if !m.IsDeprecated {
			targets = append(targets, m)
		}
	}
	if len(targets) == 0 {
		targets = claudeModels
	}

	sort.SliceStable(targets, func(i, j int) bool {
		oi, oj := int64(1<<62), int64(1<<62)
		if targets[i].AgentSortOrder != nil {
			oi = *targets[i].AgentSortOrder
		}
		if targets[j].AgentSortOrder != nil {
			oj = *targets[j].AgentSortOrder
		}
		if oi != oj {
			return oi < oj
		}
		return targets[i].CatalogModelID < targets[j].CatalogModelID
	})

	seen := map[string]bool{}
	var out []ClaudeModelOption
	for _, m := range targets {
		if seen[m.CatalogModelID] {
			continue
		}
		seen[m.CatalogModelID] = true

		var candidates []string
		addUnique := func(v string) {
			v = strings.TrimSpace(v)
			if v == "" || slices.Contains(candidates, v) {
				return
			}
			candidates = append(candidates, v)
		}
		addUnique(m.CatalogModelID)
		addUnique(m.RuntimeModelID)
		addUnique(m.CanonicalModelID)
		addUnique(m.ProviderModelID)
		if len(candidates) == 0 {
			candidates = []string{m.CatalogModelID}
		}

		displayName := m.DisplayName
		if strings.TrimSpace(displayName) == "" {
			displayName = m.CatalogModelID
		}

		out = append(out, ClaudeModelOption{
			ID:           m.CatalogModelID,
			DisplayName:  displayName,
			CandidateIDs: candidates,
		})
	}
	return out
}

// IsClaudeModel 判定模型是否属于 Claude 族
// （1:1 对齐 Kotlin `ClaudeModelCatalog.isClaudeModel`）。
func IsClaudeModel(m model.OfficialCatalogModel) bool {
	if containsFold(m.ProviderVendor, "anthropic") || containsFold(m.CatalogAPIProvider, "anthropic") {
		return true
	}
	keywords := []string{"claude", "sonnet", "opus", "haiku"}
	matches := func(v string) bool {
		for _, kw := range keywords {
			if containsFold(v, kw) {
				return true
			}
		}
		return false
	}
	var title, desc string
	if m.Tags != nil {
		title = m.Tags.Title
		desc = m.Tags.Description
	}
	return matches(m.CatalogModelID) ||
		matches(m.DisplayName) ||
		matches(m.CanonicalModelID) ||
		matches(m.ProviderModelID) ||
		matches(m.BaseModelID) ||
		matches(m.RuntimeModelID) ||
		matches(title) ||
		matches(desc)
}

func containsFold(s, substr string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(substr))
}

// claudeNumericFromAny 宽松地把任意 JSON 数值转成 int。
func claudeNumericFromAny(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case int64:
		return int(n), true
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return int(i), true
		}
	}
	return 0, false
}
