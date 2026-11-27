package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

// RefreshAccessToken 用 refresh_token 换取新的 access_token。
//
// 1:1 对齐 Google OAuth 2.0 `refresh_token` 授权类型（RFC 6749 §6）：
// 返回新的 accessToken 与其过期时间（Unix 毫秒）。
// 供官方模型拉取与代理链路的 401 自动续期复用。
func (m *OAuthFlowManager) RefreshAccessToken(refreshToken string, accountAndRegistry ...any) (string, int64, error) {
	return m.RefreshAccessTokenContext(context.Background(), refreshToken, accountAndRegistry...)
}

func (m *OAuthFlowManager) RefreshAccessTokenContext(ctx context.Context, refreshToken string, accountAndRegistry ...any) (string, int64, error) {
	var acc *model.AccountInfo
	var reg *network.Registry
	for _, arg := range accountAndRegistry {
		if a, ok := arg.(*model.AccountInfo); ok {
			acc = a
		} else if r, ok := arg.(*network.Registry); ok {
			reg = r
		}
	}
	return m.refreshAccessTokenWithClient(ctx, refreshToken, m.resolveHTTPClient(acc, reg))
}

func (m *OAuthFlowManager) refreshAccessTokenWithClient(ctx context.Context, refreshToken string, client *http.Client) (string, int64, error) {
	trimmed := strings.TrimSpace(refreshToken)
	if trimmed == "" {
		return "", 0, model.MarkPermanentTokenRefreshError(fmt.Errorf("refresh_token 为空，无法续期"))
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", 0, model.MarkTransientTokenRefreshError(err)
	}
	if m == nil {
		m = GetDefaultOAuthManager()
	}

	key := refreshFlightKey{token: trimmed}
	if client != nil && client.Transport != nil {
		if tr, ok := client.Transport.(*http.Transport); ok {
			key.stdTransport = tr
		} else {
			key.fallbackClient = client
		}
	}

	m.mu.Lock()
	if m.inFlightRefreshes == nil {
		m.inFlightRefreshes = make(map[refreshFlightKey]*tokenRefreshCall)
	}
	call, joined := m.inFlightRefreshes[key]
	if joined && !call.finished {
		call.waiters++
		m.mu.Unlock()
	} else {
		sharedCtx, cancel := context.WithCancel(context.Background())
		call = &tokenRefreshCall{
			done:    make(chan struct{}),
			cancel:  cancel,
			waiters: 1,
		}
		m.inFlightRefreshes[key] = call
		m.mu.Unlock()

		go func() {
			tok, exp, err := m.doRefreshAccessToken(sharedCtx, trimmed, client)
			m.mu.Lock()
			call.accessToken, call.expiresAt, call.err = tok, exp, err
			call.finished = true
			delete(m.inFlightRefreshes, key)
			m.mu.Unlock()
			cancel()
			close(call.done)
		}()
	}

	select {
	case <-call.done:
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", 0, model.MarkTransientTokenRefreshError(ctxErr)
		}
		return call.accessToken, call.expiresAt, call.err
	case <-ctx.Done():
		m.mu.Lock()
		call.waiters--
		shouldCancel := call.waiters <= 0 && !call.finished
		m.mu.Unlock()
		if shouldCancel {
			call.cancel()
		}
		return "", 0, model.MarkTransientTokenRefreshError(ctx.Err())
	}
}

func (m *OAuthFlowManager) doRefreshAccessToken(ctx context.Context, refreshToken string, client *http.Client) (string, int64, error) {
	form := url.Values{}
	form.Set("client_id", ResolveGoogleClientID())
	if secret := ResolveGoogleClientSecret(); secret != "" {
		form.Set("client_secret", secret)
	}
	form.Set("refresh_token", refreshToken)
	form.Set("grant_type", "refresh_token")

	resp, err := doOAuthRequestWithRetry(
		ctx,
		client,
		http.MethodPost,
		m.resolveTokenURL(),
		form.Encode(),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"},
		m.resolveUserAgentProvider(),
	)
	if err != nil {
		return "", 0, model.MarkTransientTokenRefreshError(fmt.Errorf("请求 Google Token 续期失败: %w", err))
	}
	defer resp.Body.Close()

	body, err := readGoogleOAuthResponse(resp.Body)
	if err != nil {
		return "", 0, model.MarkTransientTokenRefreshError(fmt.Errorf("读取 Token 续期响应失败 (HTTP %d): %w", resp.StatusCode, err))
	}
	if resp.StatusCode != http.StatusOK {
		return "", 0, tokenRefreshError(resp.StatusCode, body)
	}

	var tokenResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return "", 0, model.MarkTransientTokenRefreshError(fmt.Errorf("解析 Token 续期响应失败: %w", err))
	}
	if tokenResp.AccessToken == "" {
		return "", 0, model.MarkTransientTokenRefreshError(fmt.Errorf("Token 续期响应缺少 access_token"))
	}

	expiresAt := time.Now().UnixMilli() + tokenResp.ExpiresIn*1000
	return tokenResp.AccessToken, expiresAt, nil
}

func readGoogleOAuthResponse(body io.Reader) ([]byte, error) {
	const maxOAuthResponseBytes = 1 << 20
	data, err := io.ReadAll(io.LimitReader(body, maxOAuthResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxOAuthResponseBytes {
		return nil, fmt.Errorf("Google OAuth 响应超过 %d 字节限制", maxOAuthResponseBytes)
	}
	return data, nil
}

// tokenRefreshError 把 Google token 端点的错误翻译成用户能照做的提示。
//
// invalid_grant 保留原文：上游还有按这个标记判定凭据失效的逻辑，不能吞掉。
func tokenRefreshError(status int, body []byte) error {
	if status == http.StatusTooManyRequests || status >= http.StatusInternalServerError {
		return model.MarkTransientTokenRefreshError(fmt.Errorf("Token 续期错误 (HTTP %d): %s", status, string(body)))
	}
	var payload struct {
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	_ = json.Unmarshal(body, &payload)

	errCode := strings.ToLower(strings.TrimSpace(payload.Error))
	if errCode == "invalid_grant" {
		return model.MarkPermanentTokenRefreshError(fmt.Errorf("Refresh Token 无效或已失效：可能已被撤销、过期，或复制时被换行截断，请重新导出完整 Token (HTTP %d): %s", status, string(body)))
	}
	if errCode == "unauthorized_client" || errCode == "invalid_client" ||
		strings.Contains(strings.ToLower(payload.ErrorDescription), "revoked") ||
		strings.Contains(strings.ToLower(string(body)), "invalid_grant") {
		return model.MarkPermanentTokenRefreshError(fmt.Errorf("Token 续期错误 (HTTP %d): %s", status, string(body)))
	}

	return model.MarkTransientTokenRefreshError(fmt.Errorf("Token 续期错误 (HTTP %d): %s", status, string(body)))
}

// ImportEntryViaRefreshToken 通过给定的 RefreshTokenEntry 真实向 Google 兑换 access_token 并拉取用户信息
func (m *OAuthFlowManager) ImportEntryViaRefreshToken(entry RefreshTokenEntry) (*model.AccountInfo, error) {
	return m.ImportEntryViaRefreshTokenContext(context.Background(), entry)
}

// ImportEntryViaRefreshTokenContext 支持取消地通过 RefreshTokenEntry 兑换凭据并拉取用户信息。
func (m *OAuthFlowManager) ImportEntryViaRefreshTokenContext(ctx context.Context, entry RefreshTokenEntry) (*model.AccountInfo, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	return m.importEntryWithClient(ctx, entry, m.resolveHTTPClient(nil, nil))
}

func (m *OAuthFlowManager) newBatchImportClient() (*http.Client, func()) {
	m.mu.Lock()
	reg := m.clientRegistry
	m.mu.Unlock()
	if reg != nil {
		return reg.NewEphemeralAPIClient(15 * time.Second)
	}
	return m.resolveHTTPClient(nil, nil), func() {}
}

func (m *OAuthFlowManager) importEntryWithClient(ctx context.Context, entry RefreshTokenEntry, client *http.Client) (*model.AccountInfo, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(entry.Token)
	if trimmed == "" {
		return nil, fmt.Errorf("refresh_token 为空")
	}

	accessToken, expiry, err := m.refreshAccessTokenWithClient(ctx, trimmed, client)
	if err != nil {
		return nil, fmt.Errorf("使用 refresh_token 换取凭据失败: %w", err)
	}

	// 拉取用户 Profile
	userInfo, err := m.fetchGoogleUserInfo(ctx, client, accessToken)
	if err != nil {
		return nil, err
	}

	email := userInfo.Email
	if email == "" {
		email = entry.Email
	}
	if email == "" {
		return nil, fmt.Errorf("未能获取到该 Token 对应的 Google 账号邮箱")
	}

	name := userInfo.Name
	if name == "" {
		name = entry.Name
	}

	return newAuthenticatedAccountInfo(
		email,
		name,
		userInfo.Picture,
		model.OAuthTokens{
			AccessToken:     accessToken,
			RefreshToken:    trimmed,
			ExpiryTimestamp: expiry,
			TokenType:       "Bearer",
		},
		false,
		entry.CustomNote,
	), nil
}

type googleUserInfo struct {
	Email   string `json:"email"`
	Name    string `json:"name"`
	Picture string `json:"picture"`
}

// fetchGoogleUserInfo 使用 access_token 拉取并解析 Google 用户资料。
func (m *OAuthFlowManager) fetchGoogleUserInfo(ctx context.Context, client *http.Client, accessToken string) (googleUserInfo, error) {
	userResp, err := doOAuthRequestWithRetry(
		ctx,
		client,
		http.MethodGet,
		m.resolveUserInfoURL(),
		"",
		map[string]string{"Authorization": fmt.Sprintf("Bearer %s", accessToken)},
		m.resolveUserAgentProvider(),
	)
	if err != nil {
		return googleUserInfo{}, fmt.Errorf("获取用户信息失败: %w", err)
	}
	defer userResp.Body.Close()

	userBody, err := readGoogleOAuthResponse(userResp.Body)
	if err != nil {
		return googleUserInfo{}, fmt.Errorf("读取用户信息响应失败 (HTTP %d): %w", userResp.StatusCode, err)
	}
	if userResp.StatusCode != http.StatusOK {
		return googleUserInfo{}, fmt.Errorf("获取用户信息错误 (HTTP %d): %s", userResp.StatusCode, string(userBody))
	}
	var userInfo googleUserInfo
	_ = json.Unmarshal(userBody, &userInfo)
	return userInfo, nil
}

// ResolveUserEmailContext 通过合法 OAuth access_token 查询对应 Google 账号邮箱。
// 复用共享全局出站代理与宿主 User-Agent，供本地代理观测无 CSRF 令牌宿主（如 Antigravity 2.34+）的登录身份。
func (m *OAuthFlowManager) ResolveUserEmailContext(ctx context.Context, accessToken string) (string, error) {
	accessToken = strings.TrimSpace(accessToken)
	if accessToken == "" {
		return "", fmt.Errorf("access token 为空")
	}
	client := m.resolveHTTPClient(nil, nil)
	info, err := m.fetchGoogleUserInfo(ctx, client, accessToken)
	if err != nil {
		return "", err
	}
	email := strings.TrimSpace(info.Email)
	if !model.IsValidAccountEmail(email) {
		return "", fmt.Errorf("未返回有效邮箱")
	}
	return email, nil
}

// newAuthenticatedAccountInfo 按统一默认配置构造已完成 OAuth 鉴权的账号信息。
func newAuthenticatedAccountInfo(
	email, name, avatarURL string,
	tokens model.OAuthTokens,
	isActive bool,
	customNote string,
) *model.AccountInfo {
	if name == "" {
		name = strings.Split(email, "@")[0]
	}

	now := time.Now().UnixMilli()
	planName := "Google AI Pro"
	account := &model.AccountInfo{
		ID: NewAccountID(email),
		Profile: model.AccountProfile{
			Email:     email,
			Name:      name,
			AvatarURL: avatarURL,
			Tier:      model.TierPro,
			PlanName:  &planName,
		},
		Tokens:          tokens,
		IsActive:        isActive,
		IsPinned:        false,
		SortOrder:       0,
		Status:          model.AccountStatusActive,
		AddedAt:         now,
		LastRefreshedAt: now,
		GeminiStatus:    "AVAILABLE",
		ClaudeStatus:    "AVAILABLE",
	}

	if customNote != "" {
		note := customNote
		account.CustomNote = &note
	}

	return account
}

// BatchImportResult 批量导入结果
type BatchImportResult struct {
	TotalCount       int                 `json:"total_count"`
	SuccessCount     int                 `json:"success_count"`
	FailedCount      int                 `json:"failed_count"`
	ImportedAccounts []model.AccountInfo `json:"imported_accounts"`
	Errors           []string            `json:"errors"`
}

// ImportBatchEntries 并发受限（<=2）、连接物理隔离、带随机抖动地批量导入多条 RefreshTokenEntry。
func (m *OAuthFlowManager) ImportBatchEntries(entries []RefreshTokenEntry, concurrency int) (*BatchImportResult, error) {
	return m.ImportBatchEntriesContext(context.Background(), entries, concurrency)
}

// ImportBatchEntriesContext 支持取消地批量导入多条 RefreshTokenEntry。
func (m *OAuthFlowManager) ImportBatchEntriesContext(ctx context.Context, entries []RefreshTokenEntry, concurrency int) (*BatchImportResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("未能从输入中识别出有效的 Refresh Token 或账号数据")
	}

	if concurrency <= 0 || concurrency > 2 {
		concurrency = 2
	}

	type importResult struct {
		account *model.AccountInfo
		err     error
	}

	sem := make(chan struct{}, concurrency)
	resultsChan := make(chan importResult, len(entries))

	var wg sync.WaitGroup
	for idx, entry := range entries {
		wg.Add(1)
		go func(i int, e RefreshTokenEntry) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				resultsChan <- importResult{err: ctx.Err()}
				return
			}
			defer func() { <-sem }()

			if i > 0 {
				if !waitAuthPacing(ctx, batchImportJitterFn) {
					resultsChan <- importResult{err: ctx.Err()}
					return
				}
			}
			client, cleanup := m.newBatchImportClient()
			if cleanup != nil {
				defer cleanup()
			}
			acc, err := m.importEntryWithClient(ctx, e, client)
			resultsChan <- importResult{account: acc, err: err}
		}(idx, entry)
	}

	wg.Wait()
	close(resultsChan)

	result := &BatchImportResult{
		TotalCount: len(entries),
	}

	for r := range resultsChan {
		if r.err != nil {
			result.FailedCount++
			result.Errors = append(result.Errors, r.err.Error())
		} else if r.account != nil {
			result.SuccessCount++
			result.ImportedAccounts = append(result.ImportedAccounts, *r.account)
		}
	}

	return result, nil
}

// ImportBatchRawText 解析并批量导入原始文本
func (m *OAuthFlowManager) ImportBatchRawText(rawText string) (*BatchImportResult, error) {
	return m.ImportBatchRawTextContext(context.Background(), rawText)
}

// ImportBatchRawTextContext 支持取消地解析并批量导入原始文本。
func (m *OAuthFlowManager) ImportBatchRawTextContext(ctx context.Context, rawText string) (*BatchImportResult, error) {
	entries, err := ParseWithError(rawText)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("未能从输入中识别出有效的 Refresh Token 或账号数据")
	}
	return m.ImportBatchEntriesContext(ctx, entries, 2)
}
