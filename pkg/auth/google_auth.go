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
	"os"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

const (
	GoogleAuthURL     = "https://accounts.google.com/o/oauth2/auth"
	GoogleTokenURL    = "https://oauth2.googleapis.com/token"
	GoogleUserInfoURL = "https://www.googleapis.com/oauth2/v2/userinfo"
)

// Google OAuth 桌面客户端标识与密钥。
//
// 源码仓库不内置明文 Client Secret；正式发布通过构建期 `-ldflags` 注入，
// 本地自编译可通过环境变量 `ANTIGRAVITY_GOOGLE_CLIENT_ID` / `ANTIGRAVITY_GOOGLE_CLIENT_SECRET` 提供。
var (
	GoogleClientID     = "1071006060591-tmhssin2h21lcre235vtolojh4g403ep.apps.googleusercontent.com"
	GoogleClientSecret = ""
)

// ResolveGoogleClientID 解析当前生效的 Google OAuth Client ID（环境变量优先于构建期注入值）。
func ResolveGoogleClientID() string {
	if v := strings.TrimSpace(os.Getenv("ANTIGRAVITY_GOOGLE_CLIENT_ID")); v != "" {
		return v
	}
	return strings.TrimSpace(GoogleClientID)
}

// ResolveGoogleClientSecret 解析当前生效的 Google OAuth Client Secret（环境变量优先于构建期注入值）。
func ResolveGoogleClientSecret() string {
	if v := strings.TrimSpace(os.Getenv("ANTIGRAVITY_GOOGLE_CLIENT_SECRET")); v != "" {
		return v
	}
	return strings.TrimSpace(GoogleClientSecret)
}

var GoogleOAuthScopes = []string{
	"https://www.googleapis.com/auth/cloud-platform",
	"https://www.googleapis.com/auth/userinfo.email",
	"https://www.googleapis.com/auth/userinfo.profile",
	"https://www.googleapis.com/auth/cclog",
	"https://www.googleapis.com/auth/experimentsandconfigs",
	"https://www.googleapis.com/auth/aicode",
}

type refreshFlightKey struct {
	token          string
	stdTransport   *http.Transport
	fallbackClient *http.Client
}

type tokenRefreshCall struct {
	done        chan struct{}
	accessToken string
	expiresAt   int64
	err         error
	cancel      context.CancelFunc
	waiters     int
	finished    bool
}

// OAuthFlowManager 管理前台触发的 Google OAuth 流程
type OAuthFlowManager struct {
	mu                sync.Mutex
	activeFlow        *activeOAuthFlow
	lastFinishedFlow  *activeOAuthFlow
	inFlightRefreshes map[refreshFlightKey]*tokenRefreshCall
	clientRegistry    *network.Registry
	userAgentProvider func() string
	openURL           func(context.Context, string) error // nil 使用平台 opener；测试不启动真实浏览器。
	tokenURL          string                              // 空时使用 GoogleTokenURL
	userInfoURL       string                              // 空时使用 GoogleUserInfoURL
}

type activeOAuthFlow struct {
	state          string
	codeVerifier   string
	redirectURI    string
	server         *http.Server
	listeners      []net.Listener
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

// NewOAuthFlowManager 创建独立的 OAuth 流程与令牌续期管理器。
func NewOAuthFlowManager(clientRegistry *network.Registry, userAgentProvider ...func() string) *OAuthFlowManager {
	m := &OAuthFlowManager{
		clientRegistry: clientRegistry,
	}
	if len(userAgentProvider) > 0 && userAgentProvider[0] != nil {
		m.userAgentProvider = userAgentProvider[0]
	}
	return m
}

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

// SetUserAgentProvider 注入可选宿主 User-Agent 解析器。
func (m *OAuthFlowManager) SetUserAgentProvider(provider func() string) {
	m.mu.Lock()
	m.userAgentProvider = provider
	m.mu.Unlock()
}

func (m *OAuthFlowManager) resolveUserAgentProvider() func() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.userAgentProvider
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
	userAgentProvider ...func() string,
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
		if req.Header.Get("User-Agent") == "" {
			ua, uaErr := network.ResolveCloudCodeUserAgentStrict(userAgentProvider...)
			if uaErr != nil {
				return nil, uaErr
			}
			req.Header.Set("User-Agent", ua)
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

	listeners, port, err := listenOAuthCallback()
	if err != nil {
		m.mu.Unlock()
		return nil, fmt.Errorf("无法找到可用的 OAuth 本地回调端口: %w", err)
	}

	state := generateOAuthToken()
	codeVerifier := generateOAuthToken()
	codeChallenge := generateCodeChallenge(codeVerifier)
	redirectURI := fmt.Sprintf("http://localhost:%d/auth/callback", port)

	ctx, cancel := context.WithCancel(context.Background())
	flow := &activeOAuthFlow{
		state:          state,
		codeVerifier:   codeVerifier,
		redirectURI:    redirectURI,
		listeners:      listeners,
		codeChan:       make(chan string, 1),
		manualCodeChan: make(chan string, 1),
		errChan:        make(chan error, 1),
		accountChan:    make(chan *model.AccountInfo, 1),
		ctx:            ctx,
		cancel:         cancel,
	}

	server := &http.Server{Handler: m.callbackHandler(flow)}
	flow.server = server
	m.activeFlow = flow

	for _, ln := range listeners {
		go func(l net.Listener) {
			_ = server.Serve(l)
		}(ln)
	}

	// 处理通过 SubmitManualCode 投递的手工授权码换票闭环（支持失败后继续重试）
	go func() {
		for {
			select {
			case code := <-flow.manualCodeChan:
				acc, err := m.ExchangeTokenAndFetchProfile(code)
				if err != nil {
					trySend(flow.errChan, err)
					continue
				}
				trySend(flow.accountChan, acc)
				m.finishFlow(flow)
				return
			case <-flow.ctx.Done():
				return
			}
		}
	}()

	params := url.Values{}
	params.Set("client_id", ResolveGoogleClientID())
	params.Set("redirect_uri", redirectURI)
	params.Set("response_type", "code")
	params.Set("scope", strings.Join(GoogleOAuthScopes, " "))
	params.Set("state", state)
	params.Set("code_challenge", codeChallenge)
	params.Set("code_challenge_method", "S256")
	params.Set("access_type", "offline")
	params.Set("prompt", "consent")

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

// ExchangeTokenAndFetchProfile 用 code 换取 tokens 并获取用户信息
func (m *OAuthFlowManager) ExchangeTokenAndFetchProfile(code string) (*model.AccountInfo, error) {
	m.mu.Lock()
	flow := m.activeFlow
	m.mu.Unlock()

	verifier := ""
	redirectURI := "http://localhost/auth/callback"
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
	form.Set("client_id", ResolveGoogleClientID())
	if secret := ResolveGoogleClientSecret(); secret != "" {
		form.Set("client_secret", secret)
	}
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
		m.resolveUserAgentProvider(),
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
	userInfo, err := m.fetchGoogleUserInfo(ctx, client, tokenResp.AccessToken)
	if err != nil {
		return nil, err
	}

	if userInfo.Email == "" {
		return nil, fmt.Errorf("未能从 Google 获取到有效用户邮箱")
	}

	var idTokenPtr *string
	if tokenResp.IDToken != "" {
		idTokenPtr = &tokenResp.IDToken
	}

	account := newAuthenticatedAccountInfo(
		userInfo.Email,
		userInfo.Name,
		userInfo.Picture,
		model.OAuthTokens{
			AccessToken:     tokenResp.AccessToken,
			RefreshToken:    tokenResp.RefreshToken,
			ExpiryTimestamp: time.Now().UnixMilli() + tokenResp.ExpiresIn*1000,
			TokenType:       tokenResp.TokenType,
			IDToken:         idTokenPtr,
		},
		true,
		"",
	)

	if flow != nil {
		flow.lastCode = code
		flow.lastAccount = account
	}

	// 流程生命周期由调用方管理：必须等账号投递给等待方之后才能关闭回调监听，
	// 否则等待方会先收到“已取消”而丢掉刚换到的账号。
	return account, nil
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
		for _, ln := range m.activeFlow.listeners {
			_ = ln.Close()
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

// --------------------------------------------------------------------------
// 辅助函数
// --------------------------------------------------------------------------

// listenOAuthCallback 申请系统随机临时端口并优先绑定 IPv4 + IPv6 双栈环回，
// 确保浏览器通过 http://localhost:<port>/auth/callback 回调时无论优先解析 127.0.0.1 还是 ::1 均无延迟失败。
func listenOAuthCallback() ([]net.Listener, int, error) {
	const maxAttempts = 5
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		ln4, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			lastErr = err
			continue
		}
		port := ln4.Addr().(*net.TCPAddr).Port
		ln6, err6 := net.Listen("tcp6", fmt.Sprintf("[::1]:%d", port))
		if err6 == nil {
			return []net.Listener{ln4, ln6}, port, nil
		}
		if attempt < maxAttempts-1 && isPortInUseError(err6) {
			_ = ln4.Close()
			continue
		}
		return []net.Listener{ln4}, port, nil
	}
	return nil, 0, fmt.Errorf("无可用端口: %w", lastErr)
}

func isPortInUseError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "address already in use") ||
		strings.Contains(msg, "only one usage of each socket address")
}

// generateOAuthToken 生成 32 字节随机数对应的 43 字符 Base64URL 令牌（对齐官方 state / PKCE verifier 形态）。
func generateOAuthToken() string {
	var b [32]byte
	_, _ = rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func generateCodeChallenge(verifier string) string {
	h := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

func trySend[T any](ch chan<- T, val T) {
	select {
	case ch <- val:
	default:
	}
}
