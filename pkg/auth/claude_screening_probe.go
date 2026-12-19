package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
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
	expired := account.Tokens.IsExpiringSoon(60)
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
		refreshed := model.OAuthTokens{AccessToken: strings.TrimSpace(newToken), ExpiryTimestamp: expiry}
		if !usableScreeningToken(refreshed) {
			return model.ProviderStatusUntested, fmt.Errorf("续期未返回可用 Access Token")
		}
		if s.deps.UpdateTokensIfUnchanged != nil {
			committed, err := s.deps.UpdateTokensIfUnchanged(account.ID, account.Tokens, refreshed)
			if err != nil {
				return model.ProviderStatusUntested, fmt.Errorf("%w: %w", errScreeningTokenCommit, err)
			}
			if !committed {
				return model.ProviderStatusUntested, fmt.Errorf("%w: 账号凭据已变化，请重新筛查", errScreeningTokenCommit)
			}
		}
		token = refreshed.AccessToken
	} else if !usableScreeningToken(account.Tokens) {
		return model.ProviderStatusUntested, fmt.Errorf("账号缺少可用 Access Token")
	}

	projectID, projErr := s.resolveProjectID(ctx, account, token)
	if projErr != nil {
		return model.ProviderStatusUntested, projErr
	}

	total := len(models) * rounds
	step := 0
	anyModelSucceeded := false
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
				resStatus := claudeModelResult(err)
				if anyModelSucceeded && resStatus == model.ProviderStatusRestricted {
					resStatus = model.ProviderStatusAvailable
				}
				return resStatus, fmt.Errorf("%s 第 %d 轮测试失败 (%w)", m.DisplayName, round, err)
			}
			if step < total {
				if !waitAuthPacing(ctx, claudeRoundDelayFn) {
					return model.ProviderStatusUntested, ctx.Err()
				}
			}
		}
		anyModelSucceeded = true
	}
	return model.ProviderStatusAvailable, nil
}

// executeRound 执行单轮发信。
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
				status, body, retryAfter, err := s.postClaudeProbe(ctx, client, endpoint, candidateModel, token, projectID)
				if err != nil {
					if status != 0 { // 已拿到响应头但未完整读出，不能把它当成未执行再发一次。
						return &network.HTTPStatusError{StatusCode: status, Cause: fmt.Errorf("读取筛查响应失败 (HTTP %d): %w", status, err)}
					}
					lastErr = fmt.Errorf("网络异常: %w", err)
					break
				}
				switch status {
				case http.StatusOK:
					if isValidClaudeResponse(body) {
						return nil
					}
					return fmt.Errorf("未收到完整的成功推理结果")
				case http.StatusForbidden:
					if model.IsAccountSuspendedMessage(body) {
						return fmt.Errorf("%w: %s", errClaudeAccountSuspended, network.SummarizeCloudCodeErrorBody(body, 200))
					}
					if claudeModelAccessDenied(body) {
						return errClaudeModelDenied
					}
					return &network.HTTPStatusError{StatusCode: status, Cause: fmt.Errorf("HTTP 403: 请求被拒绝，无法确认 Claude 模型资格")}
				case http.StatusBadRequest:
					if model.IsAccountSuspendedMessage(body) {
						return fmt.Errorf("%w: %s", errClaudeAccountSuspended, network.SummarizeCloudCodeErrorBody(body, 200))
					}
					lastErr = &network.HTTPStatusError{StatusCode: status, Cause: fmt.Errorf("HTTP 400")}
				case http.StatusTooManyRequests:
					if rateLimitRetries < claudeRateLimitRetries {
						rateLimitRetries++
						backoff := claudeRateLimitBackoffFn(rateLimitRetries, retryAfter)
						timer := time.NewTimer(backoff)
						select {
						case <-ctx.Done():
							timer.Stop()
							return ctx.Err()
						case <-timer.C:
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
						lastErr = &network.HTTPStatusError{StatusCode: status, Cause: fmt.Errorf("404: 模型未就绪 (%s)", label)}
					}
				case http.StatusUnauthorized:
					return &network.HTTPStatusError{StatusCode: status, Cause: fmt.Errorf("401: Token 失效")}
				default:
					lastErr = &network.HTTPStatusError{StatusCode: status, Cause: fmt.Errorf("HTTP %d", status)}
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

// postClaudeProbe 使用与官方客户端一致的 SSE 信封发送轻量探针并完整读完响应流。
func (s *ClaudeScreeningService) postClaudeProbe(ctx context.Context, client *http.Client, endpoint, candidateModel, token, projectID string) (int, string, string, error) {
	ua, uaErr := network.ResolveCloudCodeUserAgentStrict(s.deps.UserAgentProvider)
	if uaErr != nil {
		return 0, "", "", uaErr
	}
	bodyBytes, err := network.BuildOfficialProbePayload(projectID, candidateModel, "", ua)
	if err != nil {
		return 0, "", "", err
	}

	reqCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return 0, "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "text/event-stream")

	resp, err := client.Do(req)
	if err != nil {
		return 0, "", "", err
	}
	defer func() { _ = resp.Body.Close() }()

	retryAfter := resp.Header.Get("Retry-After")
	data, err := network.DrainStreamResponse(reqCtx, resp.Body, 2<<20)
	if err != nil {
		return resp.StatusCode, "", retryAfter, err
	}
	return resp.StatusCode, string(data), retryAfter, nil
}

// resolveProjectID 解析账号真实的 CloudCode 项目 ID，缺失直接返回错误而不回退假值。
func (s *ClaudeScreeningService) resolveProjectID(ctx context.Context, account model.AccountInfo, token string) (string, error) {
	client := s.clientFor(&account)

	ctx2, cancel := context.WithTimeout(ctx, claudeProjectResolveTo)
	defer cancel()

	host := network.EffectiveCloudCodeBaseURL()
	if endpoints := claudeEndpoints(); len(endpoints) > 0 {
		if idx := strings.Index(endpoints[0], "/v1internal"); idx > 0 {
			host = endpoints[0][:idx]
		}
	}
	return s.deps.ClientRegistry.Projects().ResolveCloudCodeProjectID(ctx2, client, host, account, token, s.deps.UserAgentProvider, s.deps.OnProjectIDResolved)
}

// clientFor 返回账号生效的 HTTP 客户端。
func (s *ClaudeScreeningService) clientFor(account *model.AccountInfo) *http.Client {
	return s.deps.ClientRegistry.GetAPIClient(account)
}

// claudeEndpoints 返回待尝试的上游端点。
func claudeEndpoints() []string {
	const defaultEndpoint = network.DefaultCloudCodeBaseURL + network.CloudCodeStreamGeneratePath
	if envURL := network.CloudCodeEnvBaseURL(); envURL != "" {
		primary := envURL + network.CloudCodeStreamGeneratePath
		if primary != defaultEndpoint {
			return []string{primary, defaultEndpoint}
		}
	}
	return []string{defaultEndpoint}
}

// isValidClaudeResponse 校验响应是否包含有效候选内容。
func isValidClaudeResponse(bodyText string) bool {
	trimmed := strings.TrimSpace(bodyText)
	if trimmed == "" {
		return false
	}

	var element any
	if err := json.Unmarshal([]byte(trimmed), &element); err == nil {
		// 数组形态需逐元素校验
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

	return network.CompletedCloudCodeProbe(bodyText)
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

		}
	}

	if usage, ok := target["usageMetadata"].(map[string]any); ok {
		if count, ok := claudeNumericFromAny(usage["candidatesTokenCount"]); ok && count > 0 {
			return true
		}
	}
	return false
}

func usableScreeningToken(tokens model.OAuthTokens) bool {
	token := strings.TrimSpace(tokens.AccessToken)
	return token != "" && !strings.HasPrefix(token, "host:") && !tokens.IsExpired()
}

func claudeModelResult(err error) model.ProviderStatus {
	var limited *RateLimitedError
	switch {
	case err == nil:
		return model.ProviderStatusAvailable
	case errors.Is(err, errClaudeModelDenied):
		return model.ProviderStatusRestricted
	case errors.As(err, &limited):
		return model.ProviderStatusRateLimited
	default:
		return model.ProviderStatusUntested
	}
}

// 项目、凭据和模型权限都可能收到 403；只采信明确针对模型的拒绝。
func claudeModelAccessDenied(body string) bool {
	var payload struct {
		Error struct {
			Message string                    `json:"message"`
			Details []struct{ Reason string } `json:"details"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(body), &payload) == nil {
		for _, d := range payload.Error.Details {
			if d.Reason == "MODEL_ACCESS_DENIED" || d.Reason == "MODEL_NOT_ALLOWED" {
				return true
			}
		}
		body = payload.Error.Message
	}
	msg := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(body)), ".")
	switch strings.TrimPrefix(msg, "permission_denied: ") {
	case "model not allowed", "model access denied", "you do not have access to this model", "your account does not have access to this model":
		return true
	}
	return false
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
