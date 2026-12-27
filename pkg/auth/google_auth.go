package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

const (
	GoogleClientID     = "1071006060591-tmhssin2h21lcre235vtolojh4g403ep.apps.googleusercontent.com"
	GoogleClientSecret = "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"
	GoogleAuthURL      = "https://accounts.google.com/o/oauth2/auth"
	GoogleTokenURL     = network.GoogleOAuthTokenURL
	GoogleRevokeURL    = network.GoogleOAuthRevokeURL
	GoogleUserInfoURL  = "https://www.googleapis.com/oauth2/v2/userinfo"
)

const aiCodeScope = "https://www.googleapis.com/auth/aicode"

const GoogleOAuthScopes = network.GoogleCloudPlatformScope +
	" https://www.googleapis.com/auth/userinfo.email" +
	" https://www.googleapis.com/auth/userinfo.profile" +
	" https://www.googleapis.com/auth/cclog" +
	" https://www.googleapis.com/auth/experimentsandconfigs" +
	" " + aiCodeScope

func classifyAICodeScope(scope string) string {
	scopes := strings.Fields(scope)
	if len(scopes) == 0 {
		return ""
	}
	if slices.Contains(scopes, aiCodeScope) {
		return model.AICodeScopeGranted
	}
	return model.AICodeScopeMissing
}

type refreshFlightKey struct {
	token          string
	stdTransport   *http.Transport
	fallbackClient *http.Client
}

type tokenRefreshCall struct {
	done    chan struct{}
	tokens  model.OAuthTokens
	err     error
	cancel  context.CancelFunc
	waiters int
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
	revokeURL         string                              // 空时使用 GoogleRevokeURL
	userInfoURL       string                              // 空时使用 GoogleUserInfoURL
}

type activeOAuthFlow struct {
	language     string             // 本次授权发起时的 Studio 界面语言，只用于本机回调页。
	reauth       *model.AccountInfo // 仅定向补授权使用，按该账号的网络策略换票并核验邮箱。
	state        string
	codeVerifier string
	redirectURI  string
	server       *http.Server
	listeners    []net.Listener
	errChan      chan error
	accountChan  chan *model.AccountInfo
	ctx          context.Context
	cancel       context.CancelFunc
	exchangeMu   sync.Mutex
	lastCode     string
	lastAccount  *model.AccountInfo
}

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

// OAuthURLResponse 返回给前端的授权 URL 及状态
type OAuthURLResponse struct {
	AuthURL     string                       `json:"auth_url"`
	RedirectURI string                       `json:"redirect_uri"`
	State       string                       `json:"state"`
	BrowserOpen *model.ExternalURLOpenResult `json:"browser_open,omitempty"`
}

// StartOAuthFlow 启动本地回调监听并生成 Google 授权 URL
func (m *OAuthFlowManager) StartOAuthFlow(openBrowser bool) (*OAuthURLResponse, error) {
	return m.StartOAuthFlowForAccount(openBrowser, nil)
}

// StartOAuthFlowForAccount 用同一个授权流程处理新增账号和指定账号的重新登录。
func (m *OAuthFlowManager) StartOAuthFlowForAccount(openBrowser bool, target *model.AccountInfo) (*OAuthURLResponse, error) {
	return m.StartOAuthFlowWithOpener(openBrowser, target, nil, model.LanguageChinese)
}

// StartOAuthFlowWithOpener 允许调用方注入自定义浏览器打开器（用于指定浏览器/Profile 拉起授权页）。
func (m *OAuthFlowManager) StartOAuthFlowWithOpener(openBrowser bool, target *model.AccountInfo, customOpen func(context.Context, string) error, language string) (*OAuthURLResponse, error) {
	m.mu.Lock()

	// 原子切换当前授权，旧回调的退出等待放在锁外。
	m.lastFinishedFlow = nil
	previous := m.detachActiveFlowLocked()

	listeners, port, err := listenOAuthCallback()
	if err != nil {
		m.mu.Unlock()
		previous.shutdownCallback()
		return nil, fmt.Errorf("无法找到可用的 OAuth 本地回调端口: %w", err)
	}

	state := generateOAuthToken()
	codeVerifier := generateOAuthToken()
	codeChallenge := generateCodeChallenge(codeVerifier)
	redirectURI := fmt.Sprintf("http://localhost:%d"+oauthCallbackPath, port)

	ctx, cancel := context.WithCancel(context.Background())
	flow := &activeOAuthFlow{
		language:     model.NormalizeStudioLanguage(language),
		reauth:       target,
		state:        state,
		codeVerifier: codeVerifier,
		redirectURI:  redirectURI,
		listeners:    listeners,
		errChan:      make(chan error, 1),
		accountChan:  make(chan *model.AccountInfo, 1),
		ctx:          ctx,
		cancel:       cancel,
	}

	server := &http.Server{Handler: m.callbackHandler(flow)}
	flow.server = server
	m.activeFlow = flow

	for _, ln := range listeners {
		go func(l net.Listener) {
			_ = server.Serve(l)
		}(ln)
	}

	params := url.Values{}
	params.Set("client_id", GoogleClientID)
	params.Set("redirect_uri", redirectURI)
	params.Set("response_type", "code")
	params.Set("scope", GoogleOAuthScopes)
	params.Set("state", state)
	params.Set("code_challenge", codeChallenge)
	params.Set("code_challenge_method", "S256")
	params.Set("access_type", "offline")
	params.Set("prompt", "consent")
	if target != nil {
		params.Set("login_hint", strings.TrimSpace(target.Profile.Email))
	}

	authURL := fmt.Sprintf("%s?%s", GoogleAuthURL, params.Encode())
	opener := m.openURL
	if opener == nil && customOpen != nil {
		opener = customOpen
	}
	m.mu.Unlock()
	previous.shutdownCallback()

	if openBrowser && flow.ctx.Err() == nil {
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
	account, _, err := m.WaitForOAuthResultWithState(timeout)
	return account, err
}

// WaitForOAuthResultWithState 返回实际完成的授权轮次，避免旧回调消费新一轮的浏览器绑定。
func (m *OAuthFlowManager) WaitForOAuthResultWithState(timeout time.Duration) (*model.AccountInfo, string, error) {
	m.mu.Lock()
	flow := m.activeFlow
	if flow == nil && m.lastFinishedFlow != nil {
		flow = m.lastFinishedFlow
		m.lastFinishedFlow = nil
		m.mu.Unlock()
		select {
		case acc := <-flow.accountChan:
			return acc, flow.state, nil
		case err := <-flow.errChan:
			return nil, flow.state, err
		default:
			return nil, flow.state, fmt.Errorf("当前没有进行中的 OAuth 流程")
		}
	}
	m.mu.Unlock()

	if flow == nil {
		return nil, "", fmt.Errorf("当前没有进行中的 OAuth 流程")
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
		return acc, flow.state, nil
	case err := <-flow.errChan:
		return nil, flow.state, err
	case <-time.After(timeout):
		return nil, flow.state, fmt.Errorf("OAuth 授权等待超时")
	case <-flow.ctx.Done():
		// 换票成功后流程会被立即关闭，结果通道与 ctx 可能同时就绪；
		// 这里先复查结果通道，避免把已经换到的账号当成“已取消”丢掉。
		select {
		case acc := <-flow.accountChan:
			return acc, flow.state, nil
		case err := <-flow.errChan:
			return nil, flow.state, err
		default:
		}
		return nil, flow.state, fmt.Errorf("OAuth 授权已被取消")
	}
}

// finishFlow 结束指定流程；若它已被新流程取代则保持不动
func (m *OAuthFlowManager) finishFlow(flow *activeOAuthFlow) {
	m.mu.Lock()
	if m.activeFlow != flow {
		m.mu.Unlock()
		return
	}
	m.detachActiveFlowLocked()
	if len(flow.accountChan) > 0 || len(flow.errChan) > 0 {
		m.lastFinishedFlow = flow
	}
	m.mu.Unlock()
	flow.shutdownCallback()
}

// ExchangeTokenAndFetchProfile 用 code 换取 tokens 并获取用户信息
func (m *OAuthFlowManager) ExchangeTokenAndFetchProfile(code string) (*model.AccountInfo, error) {
	m.mu.Lock()
	flow := m.activeFlow
	m.mu.Unlock()
	return m.exchangeTokenAndFetchProfile(flow, code)
}

type codeExchangeResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	TokenType    string `json:"token_type"`
	IDToken      string `json:"id_token"`
	Scope        string `json:"scope"`
}

func (m *OAuthFlowManager) exchangeCode(ctx context.Context, client *http.Client, code, verifier, redirectURI string) (*codeExchangeResponse, error) {
	form := url.Values{}
	form.Set("client_id", GoogleClientID)
	form.Set("client_secret", GoogleClientSecret)
	form.Set("code", code)
	form.Set("grant_type", "authorization_code")
	form.Set("redirect_uri", redirectURI)
	if verifier != "" {
		form.Set("code_verifier", verifier)
	}

	resp, err := doOAuthRequestWithRetry(
		ctx,
		client,
		http.MethodPost,
		m.resolveTokenURL(),
		form.Encode(),
		map[string]string{model.HeaderContentType: model.ContentTypeForm},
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

	var tokenResp codeExchangeResponse
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return nil, fmt.Errorf("解析 Token 响应失败: %w", err)
	}

	return &tokenResp, nil
}

func (m *OAuthFlowManager) exchangeTokenAndFetchProfile(flow *activeOAuthFlow, code string) (*model.AccountInfo, error) {
	verifier := ""
	redirectURI := "http://localhost" + oauthCallbackPath
	ctx := context.Background()
	if flow != nil {
		flow.exchangeMu.Lock()
		defer flow.exchangeMu.Unlock()
		if flow.ctx != nil {
			ctx = flow.ctx
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if flow.lastAccount != nil && flow.lastCode == code {
			return flow.lastAccount, nil
		}
		verifier = flow.codeVerifier
		redirectURI = flow.redirectURI
	}

	var target *model.AccountInfo
	if flow != nil {
		target = flow.reauth
	}
	client := m.resolveHTTPClient(target, nil)
	tokenResp, err := m.exchangeCode(ctx, client, code, verifier, redirectURI)
	if err != nil {
		return nil, err
	}
	userInfo, err := m.fetchGoogleUserInfo(ctx, client, tokenResp.AccessToken)
	if err != nil {
		return nil, err
	}

	if userInfo.Email == "" {
		return nil, fmt.Errorf("未能从 Google 获取到有效用户邮箱")
	}

	scope := classifyAICodeScope(tokenResp.Scope)
	if target != nil {
		if !strings.EqualFold(strings.TrimSpace(userInfo.Email), strings.TrimSpace(target.Profile.Email)) {
			return nil, errors.New("所选 Google 账号与待授权账号不一致，请重新选择")
		}
		if scope == model.AICodeScopeMissing || strings.TrimSpace(tokenResp.RefreshToken) == "" {
			return nil, errors.New("未拿到新版所需的完整授权，请重新登录并确认同意")
		}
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
			AICodeScope:     scope,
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

// 注销时先取消换票，避免旧监听器在下一轮授权开始后继续工作。
func (m *OAuthFlowManager) detachActiveFlowLocked() *activeOAuthFlow {
	flow := m.activeFlow
	m.activeFlow = nil
	if flow != nil && flow.cancel != nil {
		flow.cancel()
	}
	return flow
}

func (flow *activeOAuthFlow) shutdownCallback() {
	if flow == nil {
		return
	}
	if flow.server != nil {
		const shutdownTimeout = 500 * time.Millisecond
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		_ = flow.server.Shutdown(ctx)
	}
	for _, ln := range flow.listeners {
		_ = ln.Close()
	}
}

// CancelAuthorization 取消当前进行中的 OAuth 授权流程并关闭回调监听
func (m *OAuthFlowManager) CancelAuthorization() {
	m.mu.Lock()
	m.lastFinishedFlow = nil
	flow := m.detachActiveFlowLocked()
	m.mu.Unlock()
	flow.shutdownCallback()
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
		ln4, err := net.Listen("tcp4", model.LoopbackAddress(0))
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
	const wsaAddressInUse = syscall.Errno(10048)
	return errors.Is(err, syscall.EADDRINUSE) || (runtime.GOOS == "windows" && errors.Is(err, wsaAddressInUse))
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
