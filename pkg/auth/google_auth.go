package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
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
	mu               sync.Mutex
	activeFlow       *activeOAuthFlow
	lastFinishedFlow *activeOAuthFlow
	clientRegistry   *network.Registry
	openURL          func(context.Context, string) error // nil 使用平台 opener；测试不启动真实浏览器。
	tokenURL         string                              // 空时使用 GoogleTokenURL
	userInfoURL      string                              // 空时使用 GoogleUserInfoURL
}

type activeOAuthFlow struct {
	state          string
	codeVerifier   string
	redirectURI    string
	server         *http.Server
	codeChan       chan string
	manualCodeChan chan string
	errChan        chan error
	accountChan    chan *model.AccountInfo
	ctx            context.Context
	cancel         context.CancelFunc
	exchangeMu     sync.Mutex
	lastCode       string
	lastAccount    *model.AccountInfo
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

// SetClientRegistry 注入共享客户端注册表，使 OAuth 换票、续期与导入统一走系统/Studio 全局出站代理。
func (m *OAuthFlowManager) SetClientRegistry(reg *network.Registry) {
	m.mu.Lock()
	m.clientRegistry = reg
	m.mu.Unlock()
}

func (m *OAuthFlowManager) resolveHTTPClient(acc *model.AccountInfo, reg *network.Registry) *http.Client {
	if reg == nil {
		m.mu.Lock()
		reg = m.clientRegistry
		m.mu.Unlock()
	}
	if reg != nil {
		if acc != nil {
			return reg.GetAPIClient(acc)
		}
		return reg.GlobalAPIClient()
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (m *OAuthFlowManager) resolveTokenURL() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.tokenURL != "" {
		return m.tokenURL
	}
	return GoogleTokenURL
}

func (m *OAuthFlowManager) resolveUserInfoURL() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.userInfoURL != "" {
		return m.userInfoURL
	}
	return GoogleUserInfoURL
}

func isTransientOAuthConnError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, ": eof") ||
		strings.HasSuffix(lower, "eof") ||
		strings.Contains(lower, "connection reset") ||
		strings.Contains(lower, "broken pipe") ||
		strings.Contains(lower, "server closed idle connection")
}

func doOAuthRequestWithRetry(
	ctx context.Context,
	client *http.Client,
	method string,
	targetURL string,
	body string,
	headers map[string]string,
) (*http.Response, error) {
	for attempt := 0; attempt < 2; attempt++ {
		var bodyReader io.Reader
		if body != "" {
			bodyReader = strings.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
		if err != nil {
			return nil, err
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err == nil {
			return resp, nil
		}
		if attempt == 0 && ctx.Err() == nil && isTransientOAuthConnError(err) {
			client.CloseIdleConnections()
			continue
		}
		return nil, err
	}
	return nil, context.Canceled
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

	// 若已有进行中的 flow，先优雅停止，并清理上一轮未消费的已完成 flow
	m.lastFinishedFlow = nil
	if m.activeFlow != nil {
		m.stopActiveFlowUnlocked()
	}

	listener, port, err := findAvailablePort(41321, 41350)
	if err != nil {
		m.mu.Unlock()
		return nil, fmt.Errorf("无法找到可用的 OAuth 本地回调端口: %w", err)
	}

	state := generateRandomString(24)
	codeVerifier := generateRandomString(48)
	codeChallenge := generateCodeChallenge(codeVerifier)
	redirectURI := fmt.Sprintf("http://127.0.0.1:%d/oauth2callback", port)

	ctx, cancel := context.WithCancel(context.Background())
	flow := &activeOAuthFlow{
		state:          state,
		codeVerifier:   codeVerifier,
		redirectURI:    redirectURI,
		codeChan:       make(chan string, 1),
		manualCodeChan: make(chan string, 1),
		errChan:        make(chan error, 1),
		accountChan:    make(chan *model.AccountInfo, 1),
		ctx:            ctx,
		cancel:         cancel,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/app-icon.png", handleAppIcon)
	mux.HandleFunc("/oauth2callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		callbackState := q.Get("state")
		code := q.Get("code")
		authErr := q.Get("error")

		if authErr != "" {
			writeOAuthCallbackPage(w, http.StatusBadRequest, false,
				"授权失败",
				"Google 返回错误："+authErr,
				"关掉这个标签页，回到客户端重新发起授权。")
			select {
			case flow.errChan <- fmt.Errorf("google auth error: %s", authErr):
			default:
			}
			return
		}

		if callbackState != state || code == "" {
			writeOAuthCallbackPage(w, http.StatusBadRequest, false,
				"授权校验未通过",
				"回调状态校验失败，授权链接可能已失效或来自其他窗口。",
				"关掉这个标签页，回到客户端重新发起授权。")
			select {
			case flow.errChan <- fmt.Errorf("state mismatch or missing code"):
			default:
			}
			return
		}

		select {
		case flow.codeChan <- code:
		default:
		}

		acc, err := m.ExchangeTokenAndFetchProfile(code)
		if err != nil {
			writeOAuthCallbackPage(w, http.StatusBadGateway, false,
				"授权未完成",
				"向 Google 换取凭据失败："+err.Error(),
				"请检查系统代理或 Studio「设置 → 网络代理」配置后，回到客户端重新发起授权，或复制浏览器地址栏链接粘贴至客户端重试。")
			select {
			case flow.errChan <- err:
			default:
			}
			return
		}

		writeOAuthCallbackPage(w, http.StatusOK, true,
			"授权成功",
			"Google 账号已成功关联，额度数据正在同步。",
			"可以关掉这个标签页了，回到客户端即可继续使用。")

		select {
		case flow.accountChan <- acc:
		default:
		}
		// 异步关闭监听，避免在当前回调请求内同步等待 server.Shutdown 超时，
		// 且保证已写入的 flow.accountChan 先被等待方消费。
		go m.finishFlow(flow)
	})

	server := &http.Server{Handler: mux}
	flow.server = server
	m.activeFlow = flow

	go func() {
		_ = server.Serve(listener)
	}()

	// 处理通过 SubmitManualCode 投递的手工授权码换票闭环（支持失败后继续重试）
	go func() {
		for {
			select {
			case code := <-flow.manualCodeChan:
				acc, err := m.ExchangeTokenAndFetchProfile(code)
				if err != nil {
					select {
					case flow.errChan <- err:
					default:
					}
					continue
				}
				select {
				case flow.accountChan <- acc:
				default:
				}
				m.finishFlow(flow)
				return
			case <-flow.ctx.Done():
				return
			}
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
	opener := m.openURL
	m.mu.Unlock() // 外部 opener 等待期间，取消授权仍能取得锁并取消 flow.ctx。

	if openBrowser {
		if opener == nil {
			opener = openBrowserURL
		}
		if err := opener(flow.ctx, authURL); err != nil {
			// 打开失败不是授权失败：仍返回原 URL 并保留回调，允许复制后手动打开。
			// 不记录 err 的文本：平台命令或注入实现可能在其中包含 OAuth URL。
			log.Printf("[OAuth] browser open failed (%s, %T); authorization URL retained; copy the link and open it manually", browserOpenFailureReason(err), err)
		}
	}

	return &OAuthURLResponse{
		AuthURL:     authURL,
		RedirectURI: redirectURI,
		State:       state,
	}, nil
}

// WaitForOAuthResult 异步等待 OAuth 授权完成并换取完整账号资料
func (m *OAuthFlowManager) WaitForOAuthResult(timeout time.Duration) (*model.AccountInfo, error) {
	m.mu.Lock()
	flow := m.activeFlow
	if flow == nil && m.lastFinishedFlow != nil {
		finished := m.lastFinishedFlow
		m.lastFinishedFlow = nil
		m.mu.Unlock()
		select {
		case acc := <-finished.accountChan:
			return acc, nil
		case err := <-finished.errChan:
			return nil, err
		default:
			return nil, fmt.Errorf("当前没有进行中的 OAuth 流程")
		}
	}
	m.mu.Unlock()

	if flow == nil {
		return nil, fmt.Errorf("当前没有进行中的 OAuth 流程")
	}

	defer func() {
		m.mu.Lock()
		if m.lastFinishedFlow == flow {
			m.lastFinishedFlow = nil
		}
		m.mu.Unlock()
	}()

	select {
	case acc := <-flow.accountChan:
		return acc, nil
	case err := <-flow.errChan:
		return nil, err
	case <-time.After(timeout):
		return nil, fmt.Errorf("OAuth 授权等待超时")
	case <-flow.ctx.Done():
		// 换票成功后流程会被立即关闭，结果通道与 ctx 可能同时就绪；
		// 这里先复查结果通道，避免把已经换到的账号当成“已取消”丢掉。
		select {
		case acc := <-flow.accountChan:
			return acc, nil
		case err := <-flow.errChan:
			return nil, err
		default:
		}
		return nil, fmt.Errorf("OAuth 授权已被取消")
	}
}

// finishFlow 结束指定流程；若它已被新流程取代则保持不动
func (m *OAuthFlowManager) finishFlow(flow *activeOAuthFlow) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.activeFlow == flow {
		m.stopActiveFlowUnlocked()
		if len(flow.accountChan) > 0 || len(flow.errChan) > 0 {
			m.lastFinishedFlow = flow
		}
	}
}

// ExtractAuthCode 从完整回调 URL、查询串或纯授权码中提取 code。
//
// 浏览器回调页的地址原样粘贴进来时，直接把它当作 code 提交会被 Google 判为
// invalid_grant / Malformed auth code，因此所有入口都必须先走这里。
func ExtractAuthCode(rawInput string) (string, error) {
	trimmed := strings.TrimSpace(rawInput)
	if trimmed == "" {
		return "", fmt.Errorf("授权代码或回调 URL 不能为空")
	}

	if u, err := url.Parse(trimmed); err == nil {
		if code := u.Query().Get("code"); code != "" {
			return code, nil
		}
	}

	// 退化为文本截取，兼容只粘贴了 ?code=... 或带额外空白的输入
	if idx := strings.Index(trimmed, "code="); idx >= 0 {
		code := trimmed[idx+len("code="):]
		if end := strings.IndexAny(code, "&#\n\r\t "); end >= 0 {
			code = code[:end]
		}
		if unescaped, err := url.QueryUnescape(code); err == nil {
			code = unescaped
		}
		if code != "" {
			return code, nil
		}
		return "", fmt.Errorf("无法从输入中提取有效的授权码 code")
	}

	// 纯授权码本身不含空白与查询分隔符
	if !strings.ContainsAny(trimmed, " \n\r\t&") {
		return trimmed, nil
	}

	return "", fmt.Errorf("无法从输入中提取有效的授权码 code")
}

// SubmitManualCode 支持手动粘贴完整回调 URL 或 code
func (m *OAuthFlowManager) SubmitManualCode(rawInput string) (string, error) {
	code, err := ExtractAuthCode(rawInput)
	if err != nil {
		return "", err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.activeFlow != nil {
		if m.activeFlow.codeChan != nil {
			select {
			case m.activeFlow.codeChan <- code:
			default:
			}
		}
		if m.activeFlow.manualCodeChan != nil {
			select {
			case m.activeFlow.manualCodeChan <- code:
			default:
			}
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
	ctx := context.Background()
	if flow != nil {
		flow.exchangeMu.Lock()
		defer flow.exchangeMu.Unlock()
		if flow.lastAccount != nil && flow.lastCode == code {
			return flow.lastAccount, nil
		}
		verifier = flow.codeVerifier
		redirectURI = flow.redirectURI
		if flow.ctx != nil && flow.ctx.Err() == nil {
			ctx = flow.ctx
		}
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

	client := m.resolveHTTPClient(nil, nil)
	resp, err := doOAuthRequestWithRetry(
		ctx,
		client,
		http.MethodPost,
		m.resolveTokenURL(),
		form.Encode(),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"},
	)
	if err != nil {
		return nil, fmt.Errorf("请求 Google Token 失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := readGoogleOAuthResponse(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取 Token 响应失败 (HTTP %d): %w", resp.StatusCode, err)
	}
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
	userResp, err := doOAuthRequestWithRetry(
		ctx,
		client,
		http.MethodGet,
		m.resolveUserInfoURL(),
		"",
		map[string]string{"Authorization": fmt.Sprintf("Bearer %s", tokenResp.AccessToken)},
	)
	if err != nil {
		return nil, fmt.Errorf("获取用户信息失败: %w", err)
	}
	defer userResp.Body.Close()

	userBody, err := readGoogleOAuthResponse(userResp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取用户信息响应失败 (HTTP %d): %w", userResp.StatusCode, err)
	}
	if userResp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("获取用户信息错误 (HTTP %d): %s", userResp.StatusCode, string(userBody))
	}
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

	if flow != nil {
		flow.lastCode = code
		flow.lastAccount = account
	}

	// 流程生命周期由调用方管理：必须等账号投递给等待方之后才能关闭回调监听，
	// 否则等待方会先收到“已取消”而丢掉刚换到的账号。
	return account, nil
}

// RefreshAccessToken 用 refresh_token 换取新的 access_token。
//
// 1:1 对齐 Google OAuth 2.0 `refresh_token` 授权类型（RFC 6749 §6）：
// 返回新的 accessToken 与其过期时间（Unix 毫秒）。
// 供官方模型拉取与代理链路的 401 自动续期复用。
func (m *OAuthFlowManager) RefreshAccessToken(refreshToken string, accountAndRegistry ...any) (string, int64, error) {
	return m.RefreshAccessTokenContext(context.Background(), refreshToken, accountAndRegistry...)
}

func (m *OAuthFlowManager) RefreshAccessTokenContext(ctx context.Context, refreshToken string, accountAndRegistry ...any) (string, int64, error) {
	if strings.TrimSpace(refreshToken) == "" {
		return "", 0, fmt.Errorf("refresh_token 为空，无法续期")
	}

	form := url.Values{}
	form.Set("client_id", GoogleClientID)
	form.Set("client_secret", GoogleClientSecret)
	form.Set("refresh_token", refreshToken)
	form.Set("grant_type", "refresh_token")

	var acc *model.AccountInfo
	var reg *network.Registry
	for _, arg := range accountAndRegistry {
		if a, ok := arg.(*model.AccountInfo); ok {
			acc = a
		} else if r, ok := arg.(*network.Registry); ok {
			reg = r
		}
	}
	client := m.resolveHTTPClient(acc, reg)
	resp, err := doOAuthRequestWithRetry(
		ctx,
		client,
		http.MethodPost,
		m.resolveTokenURL(),
		form.Encode(),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"},
	)
	if err != nil {
		return "", 0, fmt.Errorf("请求 Google Token 续期失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := readGoogleOAuthResponse(resp.Body)
	if err != nil {
		return "", 0, fmt.Errorf("读取 Token 续期响应失败 (HTTP %d): %w", resp.StatusCode, err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", 0, tokenRefreshError(resp.StatusCode, body)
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
	var payload struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(body, &payload)

	if payload.Error == "invalid_grant" {
		return fmt.Errorf("Refresh Token 无效或已失效：可能已被撤销、过期，或复制时被换行截断，请重新导出完整 Token (HTTP %d): %s", status, string(body))
	}

	return fmt.Errorf("Token 续期错误 (HTTP %d): %s", status, string(body))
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
	m.lastFinishedFlow = nil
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
	client := m.resolveHTTPClient(nil, nil)
	userResp, err := doOAuthRequestWithRetry(
		context.Background(),
		client,
		http.MethodGet,
		m.resolveUserInfoURL(),
		"",
		map[string]string{"Authorization": fmt.Sprintf("Bearer %s", accessToken)},
	)
	if err != nil {
		return nil, fmt.Errorf("获取用户信息失败: %w", err)
	}
	defer userResp.Body.Close()

	userBody, err := readGoogleOAuthResponse(userResp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取用户信息响应失败 (HTTP %d): %w", userResp.StatusCode, err)
	}
	if userResp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("获取用户信息错误 (HTTP %d): %s", userResp.StatusCode, string(userBody))
	}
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
		account.CustomNote = &entry.CustomNote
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
	entries, err := parseRefreshTokenInput(rawText)
	if err != nil {
		return nil, err
	}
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
