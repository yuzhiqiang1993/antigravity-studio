package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

type refreshContextTransport func(*http.Request) (*http.Response, error)

func (f refreshContextTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestReadWakeStreamRejectsOversizedLine(t *testing.T) {
	const limit = 2 * 1024 * 1024
	input := strings.NewReader(strings.Repeat("x", limit+4096))
	_, err := network.DrainStreamResponse(context.Background(), input, limit)
	if err == nil || !strings.Contains(err.Error(), "超过") {
		t.Fatalf("oversized line: err=%v", err)
	}
	if consumed := limit + 4096 - input.Len(); consumed != limit+1 {
		t.Fatalf("read %d bytes, want %d", consumed, limit+1)
	}
}

func TestRefreshAccessTokenContextCancelsRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{})
	clients := network.NewRegistry()
	defer clients.Close()
	clients.GlobalAPIClient().Transport = refreshContextTransport(func(req *http.Request) (*http.Response, error) {
		close(started)
		<-req.Context().Done()
		return nil, req.Context().Err()
	})
	result := make(chan error, 1)
	go func() {
		_, err := NewOAuthFlowManager(clients, fixtureUserAgent).RefreshAccessTokenContext(ctx, "fixture-refresh", nil, nil)
		result <- err
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("refresh did not reach the fake transport")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("refresh lost cancellation: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("refresh request outlived cancellation")
	}
}

func TestClaudeScreeningCancellationDoesNotCommitStatus(t *testing.T) {
	for _, stage := range []string{"429", "network", "refresh"} {
		t.Run(stage, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", "https://screening.invalid")
			clients := network.NewRegistry()
			t.Cleanup(clients.Close)
			clients.GlobalAPIClient().Transport = refreshContextTransport(func(req *http.Request) (*http.Response, error) {
				if strings.HasSuffix(req.URL.Path, "loadCodeAssist") {
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"cloudaicompanionProject":"fixture"}`))}, nil
				}
				cancel()
				if stage == "network" {
					return nil, req.Context().Err()
				}
				return &http.Response{StatusCode: http.StatusTooManyRequests, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
			})
			commits := 0
			s := NewClaudeScreeningService(ClaudeScreeningDeps{
				UserAgentProvider:  fixtureUserAgent,
				ClientRegistry:     clients,
				UpdateClaudeStatus: func(string, model.ProviderStatus) error { commits++; return nil },
				RefreshAccessToken: func(refreshCtx context.Context, _ string) (model.OAuthTokens, error) {
					if refreshCtx != ctx {
						t.Fatal("refresh context was not propagated")
					}
					cancel()
					return model.OAuthTokens{}, refreshCtx.Err()
				},
			})
			var probeErr error
			s.deps.ScreenAccount = func(ctx context.Context, acc model.AccountInfo, models []ClaudeModelOption, rounds int, progress func(int, int, string)) error {
				_, probeErr = s.testAccountClaude(ctx, acc, models, rounds, progress)
				return probeErr
			}
			account := model.AccountInfo{ID: "fixture", Tokens: model.OAuthTokens{
				AccessToken: "access", RefreshToken: "refresh", ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
			}}
			if stage == "refresh" {
				account.Tokens.AccessToken = ""
			}
			s.PrepareScreening([]model.AccountInfo{account}, 1, 1)
			s.screenOneWithBreaker(ctx, s.runID, account, []ClaudeModelOption{{DisplayName: "Claude", CandidateIDs: []string{"claude"}}}, 1, 1, nil, "")
			if !errors.Is(probeErr, context.Canceled) || commits != 0 || s.GetProgress().States[account.ID].Status != ClaudeScreeningPending {
				t.Fatalf("cancellation error=%v commits=%d state=%+v", probeErr, commits, s.GetProgress().States[account.ID])
			}
		})
	}
}

func TestClaudeScreeningSkipsChangedCredentials(t *testing.T) {
	clients := network.NewRegistry()
	t.Cleanup(clients.Close)
	clients.GlobalAPIClient().Transport = refreshContextTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("uncommitted credentials reached the upstream")
		return nil, errors.New("unexpected request")
	})
	commits := 0
	s := NewClaudeScreeningService(ClaudeScreeningDeps{
		UserAgentProvider:  fixtureUserAgent,
		ClientRegistry:     clients,
		UpdateClaudeStatus: func(string, model.ProviderStatus) error { commits++; return nil },
		RefreshAccessToken: func(context.Context, string) (model.OAuthTokens, error) {
			return model.OAuthTokens{AccessToken: "renewed", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}, nil
		},
		UpdateTokensIfUnchanged: func(string, model.OAuthTokens, model.OAuthTokens) (bool, error) {
			return false, nil
		},
	})
	account := model.AccountInfo{ID: "fixture", Tokens: model.OAuthTokens{RefreshToken: "refresh"}}
	s.PrepareScreening([]model.AccountInfo{account}, 1, 1)
	s.screenOneWithBreaker(context.Background(), s.runID, account, []ClaudeModelOption{{DisplayName: "Claude", CandidateIDs: []string{"claude"}}}, 1, 1, nil, "")
	state := s.GetProgress().States[account.ID]
	if commits != 0 || state.Status != ClaudeScreeningFailed || state.AssignedStatus != model.ProviderStatusUntested {
		t.Fatalf("local credential conflict changed model qualification: %+v", state)
	}
}

// 浏览器地址栏里的回调地址被原样粘贴时，必须提取出 code，
// 否则整串 URL 会被当作授权码发给 Google，返回 Malformed auth code。
func TestExtractAuthCode(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "完整回调 URL",
			input: "http://localhost:63651/auth/callback?state=abc&code=4/0AX%2Fdef&scope=email",
			want:  "4/0AX/def",
		},
		{
			name:  "旧路径回调 URL",
			input: "http://127.0.0.1:41321/oauth2callback?state=abc&code=4/0AX%2Fdef&scope=email",
			want:  "4/0AX/def",
		},
		{
			name:  "仅查询串",
			input: "?code=4/0AX-def&state=abc",
			want:  "4/0AX-def",
		},
		{
			name:  "纯授权码",
			input: "  4/0AX_def-123  ",
			want:  "4/0AX_def-123",
		},
		{
			name:  "带换行的 URL",
			input: "http://127.0.0.1:41321/oauth2callback?code=4/0AX\n",
			want:  "4/0AX",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ExtractAuthCode(tc.input)
			if err != nil {
				t.Fatalf("ExtractAuthCode(%q) 返回错误: %v", tc.input, err)
			}
			if got != tc.want {
				t.Fatalf("ExtractAuthCode(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}

	if _, err := ExtractAuthCode("   "); err == nil {
		t.Fatal("空输入应当报错")
	}
}

// 换票成功后流程会立即关闭，等待方必须仍然拿到账号，
// 否则浏览器授权成功而 Studio 静默丢失该账号。
func TestWaitForOAuthResultKeepsAccountWhenFlowCloses(t *testing.T) {
	for i := 0; i < 50; i++ {
		manager := &OAuthFlowManager{}
		ctx, cancel := context.WithCancel(context.Background())
		flow := &activeOAuthFlow{
			state:       "current-flow",
			errChan:     make(chan error, 1),
			accountChan: make(chan *model.AccountInfo, 1),
			ctx:         ctx,
			cancel:      cancel,
		}
		manager.activeFlow = flow

		want := &model.AccountInfo{Profile: model.AccountProfile{Email: "user@example.com"}}
		go func() {
			// 与 StartOAuthFlow 中的换票闭环一致：先投递结果，再关闭流程
			flow.accountChan <- want
			manager.finishFlow(flow)
		}()

		got, state, err := manager.WaitForOAuthResultWithState(2 * time.Second)
		if state != flow.state {
			t.Fatal("授权结束后丢失了对应的浏览器绑定轮次")
		}
		if err != nil {
			t.Fatalf("第 %d 次等待返回错误: %v", i, err)
		}
		if got == nil || got.Profile.Email != want.Profile.Email {
			t.Fatalf("第 %d 次等待丢失账号: got %+v", i, got)
		}
	}
}

func TestOAuthExchangeUsesClientRegistryAndRetriesEOF(t *testing.T) {
	var tokenAttempts atomic.Int32
	var proxyHit atomic.Bool

	proxyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHit.Store(true)
		switch r.URL.Path {
		case "/token":
			if r.UserAgent() != fixtureUserAgent() {
				t.Errorf("unexpected OAuth token User-Agent: %q", r.UserAgent())
			}
			if tokenAttempts.Add(1) == 1 {
				// 模拟首次连接被远端/代理直接掐断导致 EOF
				hj, ok := w.(http.Hijacker)
				if ok {
					conn, _, err := hj.Hijack()
					if err == nil {
						_ = conn.Close()
						return
					}
				}
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"at-1","refresh_token":"rt-1","expires_in":3600,"token_type":"Bearer","scope":"email https://www.googleapis.com/auth/aicode.extra"}`))
		case "/userinfo":
			if r.UserAgent() != fixtureUserAgent() {
				t.Errorf("unexpected OAuth userinfo User-Agent: %q", r.UserAgent())
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"email":"proxy-user@example.com","name":"Proxy User"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer proxyServer.Close()

	proxyParsed, err := url.Parse(proxyServer.URL)
	if err != nil {
		t.Fatalf("parse proxy url: %v", err)
	}
	proxyHost, proxyPortStr, err := net.SplitHostPort(proxyParsed.Host)
	if err != nil {
		t.Fatalf("split proxy host port: %v", err)
	}
	proxyPort, _ := strconv.Atoi(proxyPortStr)

	reg := network.NewRegistry()
	reg.SetOutboundProxyProvider(func() model.OutboundProxyConfig {
		return model.OutboundProxyConfig{
			Mode:     model.OutboundProxyModeManual,
			Protocol: model.OutboundProxyProtocolHTTP,
			Host:     proxyHost,
			Port:     proxyPort,
		}
	})

	manager := &OAuthFlowManager{
		clientRegistry:    network.NewRegistry(),
		userAgentProvider: fixtureUserAgent,
		tokenURL:          "http://oauth2.example.test/token",
		userInfoURL:       "http://oauth2.example.test/userinfo",
	}
	manager.SetClientRegistry(reg)

	acc, err := manager.ExchangeTokenAndFetchProfile("code-123")
	if err != nil {
		t.Fatalf("ExchangeTokenAndFetchProfile failed: %v", err)
	}
	if !proxyHit.Load() {
		t.Fatal("expected OAuth token exchange to route through clientRegistry outbound proxy")
	}
	if acc.Tokens.AICodeScope != model.AICodeScopeMissing {
		t.Fatal("相似权限不能当作已授予 aicode")
	}
	if acc.Profile.Email != "proxy-user@example.com" {
		t.Fatalf("unexpected account email: %s", acc.Profile.Email)
	}
	if tokenAttempts.Load() != 2 {
		t.Fatalf("expected 2 token attempts (1 EOF retry), got %d", tokenAttempts.Load())
	}
}

func TestOAuthReauthorizationRequiresSameAccountAndGrant(t *testing.T) {
	clients := network.NewRegistry()
	defer clients.Close()
	manager := NewOAuthFlowManager(clients, fixtureUserAgent)
	defer manager.CancelAuthorization()
	target := &model.AccountInfo{ID: "existing", Profile: model.AccountProfile{Email: "user@example.org"}}
	response, err := manager.StartOAuthFlowForAccount(false, target)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(response.AuthURL)
	if err != nil || parsed.Query().Get("login_hint") != target.Profile.Email {
		t.Fatal("补授权没有带上目标账号提示")
	}
	for _, tc := range []struct {
		email, scope, refresh string
		ok                    bool
	}{
		{"other@example.org", aiCodeScope, "new", false},
		{"user@example.org", "email", "new", false},
		{"user@example.org", aiCodeScope, "", false},
		{"USER@example.org", aiCodeScope, "new", true},
	} {
		clients.GlobalAPIClient().Transport = refreshContextTransport(func(req *http.Request) (*http.Response, error) {
			body := fmt.Sprintf(`{"email":%q}`, tc.email)
			if req.Method == http.MethodPost {
				body = fmt.Sprintf(`{"access_token":"test","refresh_token":%q,"scope":%q,"expires_in":3600}`, tc.refresh, tc.scope)
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
		})
		got, err := manager.ExchangeTokenAndFetchProfile("test-code")
		if (err == nil) != tc.ok || (got != nil) != tc.ok {
			t.Fatalf("补授权校验不符合预期，错误 %v", err)
		}
	}
}

func TestOAuthShutdownReleasesManagerLock(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		close(started)
		<-release
	}))
	defer server.Close()
	closing := make(chan struct{})
	server.Config.RegisterOnShutdown(func() { close(closing) })
	manager := &OAuthFlowManager{activeFlow: &activeOAuthFlow{server: server.Config}}
	request := make(chan error, 1)
	go func() {
		resp, err := server.Client().Get(server.URL)
		if err == nil {
			resp.Body.Close()
		}
		request <- err
	}()
	select {
	case <-started:
	case err := <-request:
		t.Fatalf("callback failed to start: %v", err)
	}
	done := make(chan struct{})
	go func() {
		manager.CancelAuthorization()
		close(done)
	}()
	select {
	case <-closing:
	case <-done:
		t.Error("shutdown did not wait for the active callback")
	}
	if manager.mu.TryLock() {
		manager.mu.Unlock()
	} else {
		t.Error("callback shutdown blocks unrelated token refreshes")
	}
	close(release)
	<-done
	if err := <-request; err != nil {
		t.Fatal(err)
	}
}

func TestReplacedOAuthCallbackCannotExchangeOnNewFlow(t *testing.T) {
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer upstream.Close()
	manager := &OAuthFlowManager{
		clientRegistry:    network.NewRegistry(),
		tokenURL:          upstream.URL,
		userAgentProvider: func() string { return "test" },
	}
	defer manager.CancelAuthorization()
	first, err := manager.StartOAuthFlow(false)
	if err != nil {
		t.Fatal(err)
	}
	old := manager.activeFlow
	if _, err := manager.StartOAuthFlow(false); err != nil {
		t.Fatal(err)
	}
	// 已进入旧监听器的回调，直到下一轮授权开始后才处理。
	req := httptest.NewRequest(http.MethodGet, first.RedirectURI+"?state="+url.QueryEscape(first.State)+"&code=fixture", nil)
	w := httptest.NewRecorder()
	old.server.Handler.ServeHTTP(w, req)
	if calls.Load() != 0 || w.Code == http.StatusOK {
		t.Fatalf("stale callback attempted an exchange: calls=%d status=%d", calls.Load(), w.Code)
	}
	if current := manager.activeFlow; current == nil || current == old || current.ctx.Err() != nil {
		t.Fatal("new authorization was interrupted")
	}
}

func TestOAuthCallbackFailureRendersErrorPageAndAllowsManualRetry(t *testing.T) {
	var failToken atomic.Bool
	failToken.Store(true)
	var tokenCalls atomic.Int32

	oauthUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			tokenCalls.Add(1)
			if failToken.Load() {
				w.WriteHeader(http.StatusBadGateway)
				_, _ = w.Write([]byte(`{"error":"upstream_unreachable"}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"at-ok","refresh_token":"rt-ok","expires_in":3600,"token_type":"Bearer"}`))
		case "/userinfo":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"email":"retry@example.com","name":"Retry User"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer oauthUpstream.Close()

	manager := &OAuthFlowManager{
		clientRegistry:    network.NewRegistry(),
		userAgentProvider: fixtureUserAgent,
		openURL:           func(context.Context, string) error { return nil },
		tokenURL:          oauthUpstream.URL + "/token",
		userInfoURL:       oauthUpstream.URL + "/userinfo",
	}
	t.Cleanup(manager.CancelAuthorization)

	resp, err := manager.StartOAuthFlow(false)
	if err != nil {
		t.Fatalf("StartOAuthFlow failed: %v", err)
	}
	parsedAuth, err := url.Parse(resp.AuthURL)
	if err != nil {
		t.Fatalf("parse AuthURL failed: %v", err)
	}
	if parsedAuth.Scheme+"://"+parsedAuth.Host+parsedAuth.Path != "https://accounts.google.com/o/oauth2/auth" {
		t.Fatalf("unexpected AuthURL endpoint: %s", resp.AuthURL)
	}
	q := parsedAuth.Query()
	if q.Get("prompt") != "consent" || q.Get("access_type") != "offline" || q.Get("code_challenge_method") != "S256" {
		t.Fatalf("unexpected OAuth query params: %v", q)
	}
	if len(resp.State) != 43 || len(q.Get("code_challenge")) != 43 {
		t.Fatalf("expected 43-char state and code_challenge, got state=%d challenge=%d", len(resp.State), len(q.Get("code_challenge")))
	}
	if !strings.HasPrefix(resp.RedirectURI, "http://localhost:") || !strings.HasSuffix(resp.RedirectURI, "/auth/callback") {
		t.Fatalf("unexpected RedirectURI: %s", resp.RedirectURI)
	}
	wantScopes := strings.Join([]string{
		"https://www.googleapis.com/auth/cloud-platform",
		"https://www.googleapis.com/auth/userinfo.email",
		"https://www.googleapis.com/auth/userinfo.profile",
		"https://www.googleapis.com/auth/cclog",
		"https://www.googleapis.com/auth/experimentsandconfigs",
		"https://www.googleapis.com/auth/aicode",
	}, " ")
	if q.Get("scope") != wantScopes {
		t.Fatalf("unexpected OAuth scopes: %q", q.Get("scope"))
	}

	callbackURL := fmt.Sprintf("%s?state=%s&code=%s",
		resp.RedirectURI,
		url.QueryEscape(resp.State),
		url.QueryEscape("code-retry-1"),
	)

	// 1. 首次回调：上游换票失败，浏览器回调页必须返回错误而非“授权成功”
	cbResp, err := http.Get(callbackURL)
	if err != nil {
		t.Fatalf("GET callback failed: %v", err)
	}
	cbBody, _ := io.ReadAll(cbResp.Body)
	_ = cbResp.Body.Close()

	if cbResp.StatusCode == http.StatusOK || !strings.Contains(string(cbBody), "授权未完成") {
		t.Fatalf("expected error callback page, got status=%d body=%s", cbResp.StatusCode, string(cbBody))
	}

	// 消费首次失败错误
	if _, err := manager.WaitForOAuthResult(time.Second); err == nil {
		t.Fatal("expected first WaitForOAuthResult to return error")
	}

	// 2. 修复上游后，手工提取授权码并再次兑换，流程仍存活并成功换取账号
	failToken.Store(false)
	code, err := ExtractAuthCode(callbackURL)
	if err != nil {
		t.Fatalf("ExtractAuthCode failed: %v", err)
	}
	acc, err := manager.ExchangeTokenAndFetchProfile(code)
	if err != nil {
		t.Fatalf("ExchangeTokenAndFetchProfile after manual retry failed: %v", err)
	}
	if acc == nil || acc.Profile.Email != "retry@example.com" {
		t.Fatalf("unexpected account after manual retry: %+v", acc)
	}
}

func TestWakeAccountCandidateFailureAlignment(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"cloudaicompanionProject":"proj-wake-test"}`))
		case "/v1internal:streamGenerateContent":
			var payload struct {
				Model string `json:"model"`
			}
			_ = json.NewDecoder(r.Body).Decode(&payload)
			switch payload.Model {
			case "gemini-3.8-flash-high":
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"error":"rate_limited"}`))
			case "gemini-2.5-flash":
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`账号无权限调用 gemini-2.5-flash`))
			case "gemini-500-first":
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`upstream error`))
			case "gemini-cancel-second":
				cancel()
				w.WriteHeader(http.StatusGatewayTimeout)
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)

	acc := &model.AccountInfo{
		ID:      "acc-wake-align",
		Profile: model.AccountProfile{Email: "wake-align@example.com"},
	}

	// 1. 首模型 429、回退模型 403：ExecutedModelID / ErrorMessage / IsRateLimited 必须同源指向 429 模型
	res, err := WakeAccountWithCandidatesContext(
		WithWakeUserAgentProvider(context.Background(), fixtureUserAgent),
		acc,
		"tok-1",
		[]string{"gemini-3.8-flash-high", "gemini-2.5-flash"},
		"ping",
		network.NewRegistry(), nil,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Success || !res.IsRateLimited || res.ExecutedModelID != "gemini-3.8-flash-high" {
		t.Fatalf("unexpected wake result: %+v", res)
	}
	if !strings.Contains(res.ErrorMessage, "gemini-3.8-flash-high") || strings.Contains(res.ErrorMessage, "gemini-2.5-flash") {
		t.Fatalf("mismatched wake error message: %q", res.ErrorMessage)
	}

	// 2. 首模型 500、回退模型期间取消上下文：返回当前实际尝试的模型 ID
	cancelRes, cancelErr := WakeAccountWithCandidatesContext(
		WithWakeUserAgentProvider(ctx, fixtureUserAgent),
		acc,
		"tok-1",
		[]string{"gemini-500-first", "gemini-cancel-second"},
		"ping",
		network.NewRegistry(), nil,
	)
	if !errors.Is(cancelErr, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", cancelErr)
	}
	if cancelRes == nil || cancelRes.ExecutedModelID != "gemini-cancel-second" {
		t.Fatalf("expected ExecutedModelID=gemini-cancel-second on cancel, got %+v", cancelRes)
	}
}

func TestClaudeScreeningMessageAndNotFoundLabel(t *testing.T) {
	m1 := ClaudeModelOption{ID: "claude-sonnet-4-6", DisplayName: "Claude Sonnet 4.6", CandidateIDs: []string{"claude-sonnet-4-6", "MODEL_PLACEHOLDER_M403"}}
	m2 := ClaudeModelOption{ID: "claude-opus-4-6", DisplayName: "Claude Opus 4.6"}
	m3 := ClaudeModelOption{ID: "claude-haiku-4-5", DisplayName: "Claude Haiku 4.5"}

	if got := formatClaudeScreeningSuccessMessage([]ClaudeModelOption{m1}, 2); got != "通过 Claude Sonnet 4.6 2 次发信检测，确认稳定可用" {
		t.Fatalf("single model message = %q", got)
	}
	if got := formatClaudeScreeningSuccessMessage([]ClaudeModelOption{m1, m2}, 2); got != "通过 Claude Sonnet 4.6 / Claude Opus 4.6 共 4 次发信检测，确认稳定可用" {
		t.Fatalf("two models message = %q", got)
	}
	if got := formatClaudeScreeningSuccessMessage([]ClaudeModelOption{m1, m2, m3}, 2); got != "通过 Claude Sonnet 4.6 等 3 个模型共 6 次发信检测，确认稳定可用" {
		t.Fatalf("three models message = %q", got)
	}

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer upstream.Close()
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)

	svc := NewClaudeScreeningService(ClaudeScreeningDeps{ClientRegistry: network.NewRegistry(), UserAgentProvider: fixtureUserAgent})
	err := svc.executeRound(context.Background(), model.AccountInfo{ID: "acc-claude"}, m1, 1, "tok", "proj")
	if err == nil {
		t.Fatal("expected 404 error")
	}
	if strings.Contains(err.Error(), "MODEL_PLACEHOLDER_") || !strings.Contains(err.Error(), "claude-sonnet-4-6") {
		t.Fatalf("expected public model ID in 404 error, got %q", err.Error())
	}
}

func TestWakeAccountStreamEarlyExitOnCloudCodeEnvelope(t *testing.T) {
	var streamQuery string
	var streamEnvelope jsonwire.Object
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"cloudaicompanionProject":{"id":"proj-early-exit"}}`))
		case "/v1internal:streamGenerateContent":
			streamQuery = r.URL.RawQuery
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &streamEnvelope)
			w.Header().Set("Content-Type", "text/event-stream")
			flusher, _ := w.(http.Flusher)
			// 发送 CloudCode 标准多帧短流并正常收尾 EOF，不再在首帧处主动断流产生 RST_STREAM。
			_, _ = w.Write([]byte("data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"Hi! \"}]}}]}}\n\n"))
			if flusher != nil {
				flusher.Flush()
			}
			_, _ = w.Write([]byte("data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"I am Gemini.\"}]},\"finishReason\":\"STOP\"}]}}\n\n"))
			_, _ = w.Write([]byte("data: [DONE]\n\n"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)

	var observed []string
	ctx := WithWakeCandidateObserver(context.Background(), func(modelID string) {
		observed = append(observed, modelID)
	})

	res, err := WakeAccountWithCandidatesContext(
		WithWakeUserAgentProvider(ctx, fixtureUserAgent),
		&model.AccountInfo{ID: "acc-early-exit"},
		"tok-early",
		[]string{"gemini-3.8-flash-high"},
		"ping",
		network.NewRegistry(), nil,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.Success || res.ResponseText != "Hi! I am Gemini." || res.ExecutedModelID != "gemini-3.8-flash-high" {
		t.Fatalf("unexpected wake result: %+v", res)
	}
	if streamQuery != "alt=sse" {
		t.Fatalf("wake query = %q, want alt=sse", streamQuery)
	}
	for _, field := range []string{"project", "model", "userAgent", "requestType", "requestId", "request"} {
		if _, ok := streamEnvelope[field]; !ok {
			t.Fatalf("wake envelope missing %q: %+v", field, streamEnvelope)
		}
	}
	if sessID := streamEnvelope.Object("request").Text("sessionId"); strings.TrimSpace(sessID) == "" {
		t.Fatalf("wake inner request missing sessionId: %+v", streamEnvelope)
	}
	if len(observed) != 1 || observed[0] != "gemini-3.8-flash-high" {
		t.Fatalf("unexpected candidate observer calls: %v", observed)
	}

	// 验证当环境变量误指向本地 Studio 调度网关端口时，唤醒请求强制绕过本地网关直连官方上游，不触发账号池调度策略
	reg := network.NewRegistry()
	reg.SetGatewayPortProvider(func() int { return 8321 })
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", "http://127.0.0.1:8321")
	if got := wakeCloudCodeBaseURL(reg); got != network.DefaultCloudCodeBaseURL {
		t.Fatalf("expected self gateway URL to bypass local scheduling proxy and use %q, got %q", network.DefaultCloudCodeBaseURL, got)
	}
}

func TestGoogleAuthUserInfoRejectsNon200Response(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"acc-tok","expires_in":3600}`))
		case "/userinfo":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"invalid_token"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	mgr := &OAuthFlowManager{
		clientRegistry:    network.NewRegistry(),
		userAgentProvider: fixtureUserAgent,
		tokenURL:          srv.URL + "/token",
		userInfoURL:       srv.URL + "/userinfo",
	}
	_, err := mgr.ImportEntryViaRefreshTokenContext(context.Background(), RefreshTokenEntry{
		Token: "1//fake-refresh",
		Email: "fallback@example.com",
	})
	if err == nil {
		t.Fatal("expected error when userinfo returns 401 even if entry.Email is present")
	}
	if !strings.Contains(err.Error(), "HTTP 401") {
		t.Fatalf("expected HTTP 401 error message, got %v", err)
	}
}

func TestRefreshAccessTokenSingleflightAndCancelIsolation(t *testing.T) {
	var upstreamHits atomic.Int32
	entered := make(chan struct{})
	release := make(chan struct{})
	mgr := &OAuthFlowManager{
		clientRegistry:    network.NewRegistry(),
		userAgentProvider: fixtureUserAgent,
		tokenURL:          "https://oauth-singleflight.invalid/token",
	}
	client := &http.Client{
		Transport: refreshContextTransport(func(req *http.Request) (*http.Response, error) {
			if upstreamHits.Add(1) == 1 {
				close(entered)
			}
			select {
			case <-release:
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(`{"access_token":"coalesced-tok","expires_in":3600,"scope":"email https://www.googleapis.com/auth/aicode"}`)),
				}, nil
			case <-req.Context().Done():
				return nil, req.Context().Err()
			}
		}),
	}

	cancelCtx, cancelWaiter := context.WithCancel(context.Background())
	defer cancelWaiter()

	type result struct {
		tok model.OAuthTokens
		err error
	}
	canceledRes := make(chan result, 1)
	okRes1 := make(chan result, 1)
	okRes2 := make(chan result, 1)

	go func() {
		tok, err := mgr.refreshAccessTokenWithClient(cancelCtx, "1//shared-refresh", client)
		canceledRes <- result{tok, err}
	}()
	<-entered
	go func() {
		tok, err := mgr.refreshAccessTokenWithClient(context.Background(), "1//shared-refresh", client)
		okRes1 <- result{tok, err}
	}()
	go func() {
		tok, err := mgr.refreshAccessTokenWithClient(context.Background(), "1//shared-refresh", client)
		okRes2 <- result{tok, err}
	}()

	time.Sleep(25 * time.Millisecond)
	cancelWaiter()
	if r := <-canceledRes; !errors.Is(r.err, context.Canceled) {
		t.Fatalf("cancelled waiter expected context.Canceled, got err=%v", r.err)
	}

	close(release)
	for i, ch := range []chan result{okRes1, okRes2} {
		r := <-ch
		if r.err != nil || r.tok.AccessToken != "coalesced-tok" || r.tok.AICodeScope != model.AICodeScopeGranted {
			t.Fatalf("waiter %d expected coalesced-tok, got err=%v", i+1, r.err)
		}
	}
	if got := upstreamHits.Load(); got != 1 {
		t.Fatalf("expected 1 coalesced upstream token refresh, got %d", got)
	}
}

func TestRefreshAfterLastWaiterCanceled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mgr := &OAuthFlowManager{
			clientRegistry:    network.NewRegistry(),
			tokenURL:          "https://refresh.invalid/token",
			userAgentProvider: func() string { return "test" },
		}
		var calls atomic.Int32
		oldReturning, releaseNew := make(chan struct{}), make(chan struct{})
		client := &http.Client{Transport: refreshContextTransport(func(req *http.Request) (*http.Response, error) {
			if calls.Add(1) == 1 {
				<-req.Context().Done()
				<-oldReturning
				return nil, req.Context().Err()
			}
			<-releaseNew
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"access_token":"renewed","expires_in":3600}`)),
			}, nil
		})}

		results := make(chan error, 3)
		refresh := func(ctx context.Context) {
			tok, err := mgr.refreshAccessTokenWithClient(ctx, "fixture", client)
			if err == nil && (tok.AccessToken != "renewed" || tok.AICodeScope != "") {
				err = errors.New("unexpected refresh result")
			}
			results <- err
		}
		ctx, cancel := context.WithCancel(context.Background())
		go refresh(ctx)
		synctest.Wait()
		cancel()
		if err := <-results; !errors.Is(err, context.Canceled) {
			t.Fatalf("first caller: %v", err)
		}

		// 旧请求收到取消但尚未退出。新请求应独立发起，旧请求退出后仍可合并。
		go refresh(context.Background())
		synctest.Wait()
		close(oldReturning)
		synctest.Wait()
		go refresh(context.Background())
		synctest.Wait()
		close(releaseNew)
		for range 2 {
			if err := <-results; err != nil {
				t.Errorf("new caller inherited stale failure: %v", err)
			}
		}
		if got := calls.Load(); got != 2 {
			t.Errorf("upstream requests = %d, want 2", got)
		}
	})
}

func TestDoOAuthRequestWithRetryHandlesTwoConsecutiveEOFs(t *testing.T) {
	origBackoffs := oauthRetryBackoffs
	oauthRetryBackoffs = []time.Duration{time.Millisecond, time.Millisecond}
	t.Cleanup(func() { oauthRetryBackoffs = origBackoffs })

	var attempts atomic.Int32
	var closeOnAttempt []bool
	client := &http.Client{
		Transport: refreshContextTransport(func(req *http.Request) (*http.Response, error) {
			n := attempts.Add(1)
			closeOnAttempt = append(closeOnAttempt, req.Close)
			if n <= 2 {
				return nil, io.EOF
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"access_token":"ok"}`)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	resp, err := doOAuthRequestWithRetry(context.Background(), client, http.MethodPost, "https://oauth2.googleapis.com/token", "grant_type=refresh_token", nil, fixtureUserAgent)
	if err != nil {
		t.Fatalf("doOAuthRequestWithRetry failed after transient EOFs: %v", err)
	}
	defer resp.Body.Close()

	if got := attempts.Load(); got != 3 {
		t.Fatalf("attempts = %d, want 3", got)
	}
	if len(closeOnAttempt) != 3 || closeOnAttempt[0] || !closeOnAttempt[1] || !closeOnAttempt[2] {
		t.Fatalf("req.Close per attempt = %v, want [false true true]", closeOnAttempt)
	}
}
