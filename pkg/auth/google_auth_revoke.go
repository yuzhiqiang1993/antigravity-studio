package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

// TokenRevokeOutcome 描述 Google OAuth 2.0 撤销端点的单次判定结果。
type TokenRevokeOutcome int

const (
	TokenRevokeSuccess TokenRevokeOutcome = iota
	TokenRevokeAlreadyInvalid
)

func (m *OAuthFlowManager) resolveRevokeURL() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.revokeURL != "" {
		return m.revokeURL
	}
	return GoogleRevokeURL
}

// RevokeTokenContext 向 Google OAuth 2.0 撤销端点提交令牌（POST form body，不写入 URL）。
// 返回 TokenRevokeSuccess 表示 Google 明确接受并撤销了该项目对当前账号的整个 OAuth 授权；
// 返回 TokenRevokeAlreadyInvalid 表示提交的令牌已过期或已撤销（无法凭此令牌确认移除其他历史令牌）。
func (m *OAuthFlowManager) RevokeTokenContext(ctx context.Context, token string, acc *model.AccountInfo, reg *network.Registry) (TokenRevokeOutcome, error) {
	trimmed := strings.TrimSpace(token)
	if trimmed == "" {
		return TokenRevokeAlreadyInvalid, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	form := url.Values{}
	form.Set("token", trimmed)

	resp, err := doOAuthRequestWithRetry(
		ctx,
		m.resolveHTTPClient(acc, reg),
		http.MethodPost,
		m.resolveRevokeURL(),
		form.Encode(),
		map[string]string{model.HeaderContentType: model.ContentTypeForm},
		m.resolveUserAgentProvider(),
	)
	if err != nil {
		return 0, fmt.Errorf("请求 Google 撤销授权失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := readGoogleOAuthResponse(resp.Body)
	if err != nil {
		return 0, fmt.Errorf("读取撤销授权响应失败 (HTTP %d): %w", resp.StatusCode, err)
	}
	if resp.StatusCode == http.StatusOK {
		return TokenRevokeSuccess, nil
	}
	if resp.StatusCode == http.StatusBadRequest && isRevokeInvalidTokenResponse(body) {
		return TokenRevokeAlreadyInvalid, nil
	}
	return 0, fmt.Errorf("Google 撤销授权返回异常 (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
}

func isRevokeInvalidTokenResponse(body []byte) bool {
	var payload struct {
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	if err := json.Unmarshal(body, &payload); err == nil {
		if strings.EqualFold(strings.TrimSpace(payload.Error), "invalid_token") {
			return true
		}
		desc := strings.ToLower(strings.TrimSpace(payload.ErrorDescription))
		if strings.Contains(desc, "expired or revoked") || strings.Contains(desc, "not revocable") {
			return true
		}
	}
	return strings.Contains(strings.ToLower(string(body)), "invalid_token")
}
