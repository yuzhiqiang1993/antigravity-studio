package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

const (
	GoogleClientID     = "1071006060591-tmhssin2h21lcre235vtolojh4g403ep.apps.googleusercontent.com"
	GoogleClientSecret = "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"
	GoogleAuthURL      = "https://accounts.google.com/o/oauth2/v2/auth"
	GoogleTokenURL     = "https://oauth2.googleapis.com/token"
	GoogleUserInfoURL  = "https://www.googleapis.com/oauth2/v2/userinfo"
)

var GoogleOAuthScopes = []string{
	"https://www.googleapis.com/auth/cloud-platform",
	"https://www.googleapis.com/auth/userinfo.email",
	"https://www.googleapis.com/auth/userinfo.profile",
	"https://www.googleapis.com/auth/cclog",
	"https://www.googleapis.com/auth/experimentsandconfigs",
}

// OAuthFlowManager 管理前台触发的 Google OAuth 流程
type OAuthFlowManager struct {
	mu         sync.Mutex
	activeFlow *activeOAuthFlow
}

type activeOAuthFlow struct {
	state        string
	codeVerifier string
	redirectURI  string
	server       *http.Server
	codeChan     chan string
	errChan      chan error
	accountChan  chan *model.AccountInfo
	ctx          context.Context
	cancel       context.CancelFunc
}

var (
	defaultOAuthManager *OAuthFlowManager
	oauthOnce           sync.Once
)

func GetDefaultOAuthManager() *OAuthFlowManager {
	oauthOnce.Do(func() {
		defaultOAuthManager = &OAuthFlowManager{}
	})
	return defaultOAuthManager
}

// OAuthURLResponse 返回给前端的授权 URL 及状态
type OAuthURLResponse struct {
	AuthURL     string `json:"auth_url"`
	RedirectURI string `json:"redirect_uri"`
	State       string `json:"state"`
}

// StartOAuthFlow 启动本地回调监听并生成 Google 授权 URL
func (m *OAuthFlowManager) StartOAuthFlow(openBrowser bool) (*OAuthURLResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// 若已有进行中的 flow，先优雅停止
	if m.activeFlow != nil {
		m.stopActiveFlowUnlocked()
	}

	listener, port, err := findAvailablePort(41321, 41350)
	if err != nil {
		return nil, fmt.Errorf("无法找到可用的 OAuth 本地回调端口: %w", err)
	}

	state := generateRandomString(24)
	codeVerifier := generateRandomString(48)
	codeChallenge := generateCodeChallenge(codeVerifier)
	redirectURI := fmt.Sprintf("http://127.0.0.1:%d/oauth2callback", port)

	ctx, cancel := context.WithCancel(context.Background())
	flow := &activeOAuthFlow{
		state:        state,
		codeVerifier: codeVerifier,
		redirectURI:  redirectURI,
		codeChan:     make(chan string, 1),
		errChan:      make(chan error, 1),
		accountChan:  make(chan *model.AccountInfo, 1),
		ctx:          ctx,
		cancel:       cancel,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/oauth2callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		callbackState := q.Get("state")
		code := q.Get("code")
		authErr := q.Get("error")

		if authErr != "" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("<h1>授权失败</h1><p>" + authErr + "</p>"))
			select {
			case flow.errChan <- fmt.Errorf("google auth error: %s", authErr):
			default:
			}
			return
		}

		if callbackState != state || code == "" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("<h1>状态校验失败</h1><p>非法请求或 Code 为空</p>"))
			select {
			case flow.errChan <- fmt.Errorf("state mismatch or missing code"):
			default:
			}
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html>
<html>
<head><title>授权成功</title><style>body{font-family:sans-serif;text-align:center;padding:50px;background:#f8fafc;color:#1e293b;}</style></head>
<body>
  <h2>🎉 Antigravity Studio 授权成功</h2>
  <p>您已成功完成 Google 账号关联，本页面可安全关闭并返回客户端。</p>
</body>
</html>`))

		select {
		case flow.codeChan <- code:
		default:
		}
	})

	server := &http.Server{Handler: mux}
	flow.server = server
	m.activeFlow = flow

	go func() {
		_ = server.Serve(listener)
	}()

	// 启动后台自动换票闭环
	go func() {
		select {
		case code := <-flow.codeChan:
			acc, err := m.ExchangeTokenAndFetchProfile(code)
			if err != nil {
				select {
				case flow.errChan <- err:
				default:
				}
				return
			}
			select {
			case flow.accountChan <- acc:
			default:
			}
		case <-flow.ctx.Done():
			return
		}
	}()

	params := url.Values{}
	params.Set("client_id", GoogleClientID)
	params.Set("redirect_uri", redirectURI)
	params.Set("response_type", "code")
	params.Set("scope", strings.Join(GoogleOAuthScopes, " "))
	params.Set("state", state)
	params.Set("code_challenge", codeChallenge)
	params.Set("code_challenge_method", "S256")
	params.Set("access_type", "offline")
	params.Set("prompt", "consent select_account")

	authURL := fmt.Sprintf("%s?%s", GoogleAuthURL, params.Encode())

	if openBrowser {
		_ = openBrowserURL(authURL)
	}

	return &OAuthURLResponse{
		AuthURL:     authURL,
		RedirectURI: redirectURI,
		State:       state,
	}, nil
}

// WaitForCallback 异步阻塞等待浏览器回调
func (m *OAuthFlowManager) WaitForCallback(timeout time.Duration) (string, error) {
	m.mu.Lock()
	flow := m.activeFlow
	m.mu.Unlock()

	if flow == nil {
		return "", fmt.Errorf("当前没有进行中的 OAuth 流程")
	}

	select {
	case code := <-flow.codeChan:
		return code, nil
	case err := <-flow.errChan:
		return "", err
	case <-time.After(timeout):
		return "", fmt.Errorf("OAuth 授权等待超时")
	}
}

// WaitForOAuthResult 异步等待 OAuth 授权完成并换取完整账号资料
func (m *OAuthFlowManager) WaitForOAuthResult(timeout time.Duration) (*model.AccountInfo, error) {
	m.mu.Lock()
	flow := m.activeFlow
	m.mu.Unlock()

	if flow == nil {
		return nil, fmt.Errorf("当前没有进行中的 OAuth 流程")
	}

	select {
	case acc := <-flow.accountChan:
		return acc, nil
	case err := <-flow.errChan:
		return nil, err
	case <-time.After(timeout):
		return nil, fmt.Errorf("OAuth 授权等待超时")
	case <-flow.ctx.Done():
		return nil, fmt.Errorf("OAuth 授权已被取消")
	}
}

// SubmitManualCode 支持手动粘贴完整回调 URL 或 code
func (m *OAuthFlowManager) SubmitManualCode(rawInput string) (string, error) {
	trimmed := strings.TrimSpace(rawInput)
	if trimmed == "" {
		return "", fmt.Errorf("授权代码或回调 URL 不能为空")
	}

	code := trimmed
	if strings.Contains(trimmed, "code=") {
		u, err := url.Parse(trimmed)
		if err == nil {
			code = u.Query().Get("code")
		} else {
			// 纯文本截取
			parts := strings.Split(trimmed, "code=")
			if len(parts) > 1 {
				code = strings.Split(parts[1], "&")[0]
				code, _ = url.QueryUnescape(code)
			}
		}
	}

	if code == "" {
		return "", fmt.Errorf("无法从输入中提取有效的授权码 code")
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.activeFlow != nil && m.activeFlow.codeChan != nil {
		select {
		case m.activeFlow.codeChan <- code:
		default:
		}
	}

	return code, nil
}

// ExchangeTokenAndFetchProfile 用 code 换取 tokens 并获取用户信息
func (m *OAuthFlowManager) ExchangeTokenAndFetchProfile(code string) (*model.AccountInfo, error) {
	m.mu.Lock()
	flow := m.activeFlow
	m.mu.Unlock()

	verifier := ""
	redirectURI := "http://127.0.0.1:41321/oauth2callback"
	if flow != nil {
		verifier = flow.codeVerifier
		redirectURI = flow.redirectURI
	}

	// 1. 发起 Token 兑换
	form := url.Values{}
	form.Set("client_id", GoogleClientID)
	form.Set("client_secret", GoogleClientSecret)
	form.Set("code", code)
	form.Set("grant_type", "authorization_code")
	form.Set("redirect_uri", redirectURI)
	if verifier != "" {
		form.Set("code_verifier", verifier)
	}

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.PostForm(GoogleTokenURL, form)
	if err != nil {
		return nil, fmt.Errorf("请求 Google Token 失败: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Token 兑换错误 (HTTP %d): %s", resp.StatusCode, string(body))
	}

	var tokenResp struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
		TokenType    string `json:"token_type"`
		IDToken      string `json:"id_token"`
	}
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return nil, fmt.Errorf("解析 Token 响应失败: %w", err)
	}

	// 2. 获取用户 Profile
	req, _ := http.NewRequest(http.MethodGet, GoogleUserInfoURL, nil)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", tokenResp.AccessToken))
	userResp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("获取用户信息失败: %w", err)
	}
	defer userResp.Body.Close()

	userBody, _ := io.ReadAll(userResp.Body)
	var userInfo struct {
		Email   string `json:"email"`
		Name    string `json:"name"`
		Picture string `json:"picture"`
	}
	_ = json.Unmarshal(userBody, &userInfo)

	if userInfo.Email == "" {
		return nil, fmt.Errorf("未能从 Google 获取到有效用户邮箱")
	}
	if userInfo.Name == "" {
		userInfo.Name = strings.Split(userInfo.Email, "@")[0]
	}

	accountID := NewAccountID(userInfo.Email)
	now := time.Now().UnixMilli()

	planName := "Google AI Pro"
	var idTokenPtr *string
	if tokenResp.IDToken != "" {
		idTokenPtr = &tokenResp.IDToken
	}

	account := &model.AccountInfo{
		ID: accountID,
		Profile: model.AccountProfile{
			Email:     userInfo.Email,
			Name:      userInfo.Name,
			AvatarURL: userInfo.Picture,
			Tier:      model.TierPro,
			PlanName:  &planName,
		},
		Tokens: model.OAuthTokens{
			AccessToken:     tokenResp.AccessToken,
			RefreshToken:    tokenResp.RefreshToken,
			ExpiryTimestamp: now + tokenResp.ExpiresIn*1000,
			TokenType:       tokenResp.TokenType,
			IDToken:         idTokenPtr,
		},
		IsActive:        true,
		IsPinned:        false,
		SortOrder:       0,
		Status:          model.AccountStatusActive,
		AddedAt:         now,
		LastRefreshedAt: now,
		GeminiStatus:    "AVAILABLE",
		ClaudeStatus:    "AVAILABLE",
	}

	// 流程完成，停止回调服务器
	m.mu.Lock()
	m.stopActiveFlowUnlocked()
	m.mu.Unlock()

	return account, nil
}

// RefreshAccessToken 用 refresh_token 换取新的 access_token。
//
// 1:1 对齐 Google OAuth 2.0 `refresh_token` 授权类型（RFC 6749 §6）：
// 返回新的 accessToken 与其过期时间（Unix 毫秒）。
// 供官方模型拉取与代理链路的 401 自动续期复用。
func (m *OAuthFlowManager) RefreshAccessToken(refreshToken string, accountAndRegistry ...any) (string, int64, error) {
	if strings.TrimSpace(refreshToken) == "" {
		return "", 0, fmt.Errorf("refresh_token 为空，无法续期")
	}

	form := url.Values{}
	form.Set("client_id", GoogleClientID)
	form.Set("client_secret", GoogleClientSecret)
	form.Set("refresh_token", refreshToken)
	form.Set("grant_type", "refresh_token")

	client := &http.Client{Timeout: 15 * time.Second}
	var acc *model.AccountInfo
	var reg *network.Registry
	for _, arg := range accountAndRegistry {
		if a, ok := arg.(*model.AccountInfo); ok {
			acc = a
		} else if r, ok := arg.(*network.Registry); ok {
			reg = r
		}
	}
	if reg != nil && acc != nil {
		client = reg.GetAPIClient(acc)
	}
	resp, err := client.PostForm(GoogleTokenURL, form)
	if err != nil {
		return "", 0, fmt.Errorf("请求 Google Token 续期失败: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("Token 续期错误 (HTTP %d): %s", resp.StatusCode, string(body))
	}

	var tokenResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return "", 0, fmt.Errorf("解析 Token 续期响应失败: %w", err)
	}
	if tokenResp.AccessToken == "" {
		return "", 0, fmt.Errorf("Token 续期响应缺少 access_token")
	}

	expiresAt := time.Now().UnixMilli() + tokenResp.ExpiresIn*1000
	return tokenResp.AccessToken, expiresAt, nil
}

func (m *OAuthFlowManager) stopActiveFlowUnlocked() {
	if m.activeFlow != nil {
		if m.activeFlow.cancel != nil {
			m.activeFlow.cancel()
		}
		if m.activeFlow.server != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()
			_ = m.activeFlow.server.Shutdown(ctx)
		}
		m.activeFlow = nil
	}
}

// CancelAuthorization 取消当前进行中的 OAuth 授权流程并关闭回调监听
func (m *OAuthFlowManager) CancelAuthorization() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopActiveFlowUnlocked()
}

// ImportEntryViaRefreshToken 通过给定的 RefreshTokenEntry 真实向 Google 兑换 access_token 并拉取用户信息
func (m *OAuthFlowManager) ImportEntryViaRefreshToken(entry RefreshTokenEntry) (*model.AccountInfo, error) {
	trimmed := strings.TrimSpace(entry.Token)
	if trimmed == "" {
		return nil, fmt.Errorf("refresh_token 为空")
	}

	accessToken, expiry, err := m.RefreshAccessToken(trimmed)
	if err != nil {
		return nil, fmt.Errorf("使用 refresh_token 换取凭据失败: %w", err)
	}

	// 拉取用户 Profile
	client := &http.Client{Timeout: 15 * time.Second}
	req, _ := http.NewRequest(http.MethodGet, GoogleUserInfoURL, nil)
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", accessToken))
	userResp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("获取用户信息失败: %w", err)
	}
	defer userResp.Body.Close()

	userBody, _ := io.ReadAll(userResp.Body)
	var userInfo struct {
		Email   string `json:"email"`
		Name    string `json:"name"`
		Picture string `json:"picture"`
	}
	_ = json.Unmarshal(userBody, &userInfo)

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
	if name == "" {
		name = strings.Split(email, "@")[0]
	}

	accountID := NewAccountID(email)
	now := time.Now().UnixMilli()

	planName := "Google AI Pro"
	account := &model.AccountInfo{
		ID: accountID,
		Profile: model.AccountProfile{
			Email:     email,
			Name:      name,
			AvatarURL: userInfo.Picture,
			Tier:      model.TierPro,
			PlanName:  &planName,
		},
		Tokens: model.OAuthTokens{
			AccessToken:     accessToken,
			RefreshToken:    trimmed,
			ExpiryTimestamp: expiry,
			TokenType:       "Bearer",
		},
		IsActive:        false,
		IsPinned:        false,
		SortOrder:       0,
		Status:          model.AccountStatusActive,
		AddedAt:         now,
		LastRefreshedAt: now,
		GeminiStatus:    "AVAILABLE",
		ClaudeStatus:    "AVAILABLE",
	}

	if entry.CustomNote != "" {
		// 如果需要可以在模型中支持 CustomNote
	}

	return account, nil
}

// ImportRefreshToken 兼容单个 refresh_token 导入
func (m *OAuthFlowManager) ImportRefreshToken(refreshToken string) (*model.AccountInfo, error) {
	return m.ImportEntryViaRefreshToken(RefreshTokenEntry{Token: refreshToken})
}

// BatchImportResult 批量导入结果
type BatchImportResult struct {
	TotalCount       int                 `json:"total_count"`
	SuccessCount     int                 `json:"success_count"`
	FailedCount      int                 `json:"failed_count"`
	ImportedAccounts []model.AccountInfo `json:"imported_accounts"`
	Errors           []string            `json:"errors"`
}

// ImportBatchEntries 并发批量导入多条 RefreshTokenEntry (1:1 对齐 CMP 6 并发控制)
func (m *OAuthFlowManager) ImportBatchEntries(entries []RefreshTokenEntry, concurrency int) (*BatchImportResult, error) {
	if len(entries) == 0 {
		return nil, fmt.Errorf("未能从输入中识别出有效的 Refresh Token 或账号数据")
	}

	if concurrency <= 0 {
		concurrency = 6
	}

	type importResult struct {
		account *model.AccountInfo
		err     error
	}

	sem := make(chan struct{}, concurrency)
	resultsChan := make(chan importResult, len(entries))

	var wg sync.WaitGroup
	for _, entry := range entries {
		wg.Add(1)
		go func(e RefreshTokenEntry) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			acc, err := m.ImportEntryViaRefreshToken(e)
			resultsChan <- importResult{account: acc, err: err}
		}(entry)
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

// ImportBatchRawText 解析并并发批量导入原始文本
func (m *OAuthFlowManager) ImportBatchRawText(rawText string) (*BatchImportResult, error) {
	entries := Parse(rawText)
	if len(entries) == 0 {
		return nil, fmt.Errorf("未能从输入中识别出有效的 Refresh Token 或账号数据")
	}
	return m.ImportBatchEntries(entries, 6)
}

// ImportBatchRefreshTokens 批量解析并导入多条 refresh_token (兼容旧接口)
func (m *OAuthFlowManager) ImportBatchRefreshTokens(tokens []string) ([]model.AccountInfo, error) {
	var entries []RefreshTokenEntry
	for _, tok := range tokens {
		t := strings.TrimSpace(tok)
		if t != "" {
			entries = append(entries, RefreshTokenEntry{Token: t})
		}
	}

	res, err := m.ImportBatchEntries(entries, 6)
	if err != nil {
		return nil, err
	}
	if len(res.ImportedAccounts) == 0 {
		return nil, fmt.Errorf("批量导入的所有凭据换取均失败")
	}
	return res.ImportedAccounts, nil
}

// --------------------------------------------------------------------------
// 辅助函数
// --------------------------------------------------------------------------

func findAvailablePort(start, end int) (net.Listener, int, error) {
	for p := start; p <= end; p++ {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if err == nil {
			return ln, p, nil
		}
	}
	return nil, 0, fmt.Errorf("无可用端口")
}

func generateRandomString(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)[:n]
}

func generateCodeChallenge(verifier string) string {
	h := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

func openBrowserURL(targetURL string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", targetURL).Start()
	case "windows":
		return exec.Command("cmd", "/c", "start", "", targetURL).Start()
	default:
		return exec.Command("xdg-open", targetURL).Start()
	}
}
