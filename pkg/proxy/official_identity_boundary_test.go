package proxy

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/inflight"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func withTestHostConnection(r *http.Request) *http.Request {
	r.RemoteAddr = "127.0.0.1:45678"
	local := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8456}
	return r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, local))
}

func TestControlPlaneModelCannotOverrideHostIdentity(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
	byok := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("control request reached BYOK") }))
	t.Cleanup(byok.Close)
	configureSubagentBYOK(t, s.configStore, byok.URL)
	s.SetOfficialCatalogSourceProvider(func() catalog.Source { return catalog.Source{Host: "app", AccountID: "primary"} })
	s.SetHostActiveEmailProvider(func(source string) string {
		if source == "VS Code" {
			return "backup@example.invalid"
		}
		return ""
	})
	source := ""
	s.SetClientSourceResolver(requestctx.ClientSourceDetectors{ResolveConnClientFn: func(string, string) string { return source }})
	const body = `{"model":"byok-deepseek-v3","request":{"model":"claude-sonnet-4"}}`
	for _, path := range []string{"/v1internal:loadCodeAssist", "/v1internal/hash/retrieveUserQuotaSummary", "/v1internal:fetchAvailableModels"} {
		for _, owner := range []string{"", "Antigravity CLI", "VS Code"} {
			source = owner
			calls := 0
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Header.Get("Authorization") != "Bearer backup-token" || r.URL.Path != requestctx.NormalizeProxyPath(path) {
					t.Fatalf("wrong control-plane identity or path: %s", r.URL.Path)
				}
				return &http.Response{StatusCode: 403, Body: io.NopCloser(strings.NewReader("denied"))}, nil
			})}
			r := withTestHostConnection(httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
			r.Header.Set("X-Antigravity-Client", "VS Code") // display hint is not credential evidence
			w := httptest.NewRecorder()
			s.handleFallback(w, r)
			if owner == "VS Code" {
				if w.Code != 403 || w.Body.String() != "denied" || calls != 1 {
					t.Fatalf("%s: status=%d calls=%d body=%s", path, w.Code, calls, w.Body)
				}
			} else if w.Code != 502 || calls != 0 {
				t.Fatalf("%s owner=%q borrowed credentials: status=%d calls=%d", path, owner, w.Code, calls)
			}
		}
	}
}

func TestGenerationAccessDenialIsTerminal(t *testing.T) {
	// 1. 原因不明的普通 403 或无明确单号封禁归因的 PERMISSION_DENIED 绝不跨号试探（防连坐）。
	for _, tc := range []struct {
		status int
		body   string
	}{
		{403, "forbidden"},
		{503, `{"error":{"status":"PERMISSION_DENIED"}}`},
	} {
		s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
		if err := s.configStore.Update(func(c *model.AppConfig) error { c.AccountPoolRelayConfig.ExcludedAccountIDs = nil; return nil }); err != nil {
			t.Fatal(err)
		}
		calls := 0
		s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
			calls++
			return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})}
		w := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
		if calls != 1 || w.Code != tc.status || w.Body.String() != tc.body {
			t.Fatalf("%d: calls=%d status=%d body=%s", tc.status, calls, w.Code, w.Body)
		}
	}

	// 2. 明确 account_unavailable 时允许单次兜底切到健康备用号并标红原号。
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"401 account_disabled", 401, `{"error":{"details":[{"reason":"ACCOUNT_DISABLED"}]}}`},
		{"429 tos_violation", 429, "This service has been disabled for violation of Terms of Service."},
	} {
		t.Run(tc.name+"/fallback succeeds", func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
			if err := s.configStore.Update(func(c *model.AppConfig) error { c.AccountPoolRelayConfig.ExcludedAccountIDs = nil; return nil }); err != nil {
				t.Fatal(err)
			}
			var auths []string
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				auths = append(auths, r.Header.Get("Authorization"))
				if len(auths) == 1 {
					return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`))}, nil
			})}
			w := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
			if w.Code != 200 || len(auths) != 2 || auths[0] != "Bearer primary-token" || auths[1] != "Bearer backup-token" {
				t.Fatalf("status=%d auths=%v body=%s", w.Code, auths, w.Body.String())
			}
			acc, err := s.accountStore.GetAccount(context.Background(), "primary")
			if err != nil || acc == nil || acc.Status != model.AccountStatusError {
				t.Fatalf("primary not marked ERROR: %+v err=%v", acc, err)
			}
		})
	}

	// 3. 双命中熔断红线：3 账号池全返回封禁/403 时，最多只切 1 次（第 2 个号再次拒绝即硬终止），绝不波及第 3 个号。
	t.Run("double hit trips after one fallback", func(t *testing.T) {
		s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
		accounts := s.accountStore.GetAccounts()
		third := accounts[1]
		third.ID, third.Profile.Email = "third", "third@example.invalid"
		third.Tokens.AccessToken, third.Tokens.RefreshToken = "third-token", "third-refresh"
		accounts = append(accounts, third)
		if err := s.accountStore.SaveAccounts(accounts); err != nil {
			t.Fatal(err)
		}
		if snap, ok := s.accountStore.GetQuotaSnapshot("backup"); ok {
			snap.AccountID = "third"
			if err := s.accountStore.SaveQuotaSnapshot("third", snap); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.configStore.Update(func(c *model.AppConfig) error { c.AccountPoolRelayConfig.ExcludedAccountIDs = nil; return nil }); err != nil {
			t.Fatal(err)
		}
		var auths []string
		s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
			auths = append(auths, r.Header.Get("Authorization"))
			return &http.Response{
				StatusCode: 403,
				Body:       io.NopCloser(strings.NewReader(`{"error":{"details":[{"reason":"TOS_VIOLATION"}]}}`)),
			}, nil
		})}
		w := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
		if w.Code != 403 || len(auths) != 2 {
			t.Fatalf("expected double-hit fuse at 2 attempts, got status=%d auths=%v", w.Code, auths)
		}
		for _, auth := range auths {
			if auth == "Bearer third-token" {
				t.Fatalf("double-hit fuse leaked request to third account: %v", auths)
			}
		}
	})

	// 4. ACCESS_TOKEN_SCOPE_INSUFFICIENT 仅表示当前令牌缺少本次操作权限，应终止本次请求，
	// 绝不触发封号式切号、不将整个账号持久化为 ERROR，也不写入整号全局冷却。
	t.Run("ACCESS_TOKEN_SCOPE_INSUFFICIENT does not poison whole account", func(t *testing.T) {
		s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
		if err := s.configStore.Update(func(c *model.AppConfig) error { c.AccountPoolRelayConfig.ExcludedAccountIDs = nil; return nil }); err != nil {
			t.Fatal(err)
		}
		if snap, ok := s.accountStore.GetQuotaSnapshot("primary"); ok {
			family := "claude"
			snap.Models = append(snap.Models, model.ModelQuotaInfo{ID: "claude-opus-4", Family: &family, Window: model.QuotaWindowUnknown})
			if err := s.accountStore.SaveQuotaSnapshot("primary", snap); err != nil {
				t.Fatal(err)
			}
		}
		var quotaRefreshes int
		s.quotaRefreshTrigger = func(string, time.Time) { quotaRefreshes++ }
		var auths []string
		body := `{"error":{"code":403,"status":"PERMISSION_DENIED","message":"Request had insufficient authentication scopes.","details":[{"reason":"ACCESS_TOKEN_SCOPE_INSUFFICIENT"}]}}`
		s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
			auths = append(auths, r.Header.Get("Authorization"))
			return &http.Response{StatusCode: 403, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}
		w := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
		if w.Code != 403 || len(auths) != 1 || auths[0] != "Bearer primary-token" {
			t.Fatalf("scope insufficient should terminate without failover: status=%d auths=%v", w.Code, auths)
		}
		if quotaRefreshes != 0 {
			t.Fatalf("scope insufficient must not trigger quota refresh, got %d", quotaRefreshes)
		}
		acc, err := s.accountStore.GetAccount(context.Background(), "primary")
		if err != nil || acc == nil || acc.Status == model.AccountStatusError {
			t.Fatalf("scope insufficient poisoned account status: %+v err=%v", acc, err)
		}
		// 账号在同模型与另一模型上均不应被写入 30 分钟冷却或整号封禁。
		for _, modelName := range []string{"claude-sonnet-4", "claude-opus-4"} {
			nextAuth := ""
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				nextAuth = r.Header.Get("Authorization")
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`))}, nil
			})}
			nextReq := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(`{"model":"`+modelName+`"}`))
			nextReq.Header.Set("Authorization", "Bearer primary-token")
			nextW := httptest.NewRecorder()
			s.handleOfficialRequest(nextW, nextReq)
			if nextW.Code != 200 || nextAuth != "Bearer primary-token" {
				t.Fatalf("scope insufficient blocked primary on %s: status=%d auth=%q body=%s", modelName, nextW.Code, nextAuth, nextW.Body.String())
			}
		}
	})
}

func TestRelayDisabledGenerationRequiresConfirmedPortOwner(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
	if err := s.configStore.Update(func(c *model.AppConfig) error { c.AccountPoolRelayConfig.Enabled = false; return nil }); err != nil {
		t.Fatal(err)
	}
	s.SetHostActiveEmailProvider(func(source string) string {
		if source == "VS Code" {
			return "backup@example.invalid"
		}
		return ""
	})
	portOwner := ""
	s.SetClientSourceResolver(requestctx.ClientSourceDetectors{
		ResolvePortClientFn: func(int, int) string { return "VS Code" },
		ResolveConnClientFn: func(remote, local string) string {
			if remote != "127.0.0.1:45678" || local != "127.0.0.1:8456" {
				t.Fatalf("unexpected connection endpoints: %s -> %s", remote, local)
			}
			return portOwner
		},
	})

	for _, owner := range []string{"", "Antigravity CLI", "VS Code"} {
		portOwner = owner
		calls := 0
		s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
			calls++
			if got := r.Header.Get("Authorization"); got != "Bearer backup-token" {
				t.Fatalf("owner=%q wrong token %q", owner, got)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`))}, nil
		})}
		req := withTestHostConnection(httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(`{"model":"claude-sonnet-4"}`)))
		req.Header.Set("X-Antigravity-Client", "VS Code") // 展示来源不能当成无凭据时的本地身份授权
		w := httptest.NewRecorder()
		s.handleOfficialRequest(w, req)
		if owner == "VS Code" {
			if w.Code != 200 || calls != 1 {
				t.Fatalf("confirmed owner=%q failed: status=%d calls=%d body=%s", owner, w.Code, calls, w.Body.String())
			}
		} else if w.Code != 502 || calls != 0 {
			t.Fatalf("unconfirmed owner=%q borrowed VS Code credentials: status=%d calls=%d", owner, w.Code, calls)
		}
	}
}

func TestHostCredentialAndObservationRequireConnection(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
	s.SetHostActiveEmailProvider(func(string) string { return "backup@example.invalid" })
	var observed model.HostType
	s.SetOnObservedHostAccount(func(host model.HostType, _ string) { observed = host })
	for _, tc := range []string{"legacy resolver", "port only", "missing local", "invalid remote", "non-loopback remote", "unknown owner", "confirmed"} {
		t.Run(tc, func(t *testing.T) {
			r := withTestHostConnection(httptest.NewRequest(http.MethodGet, "/", nil))
			switch tc {
			case "missing local":
				r = r.WithContext(t.Context())
			case "invalid remote":
				r.RemoteAddr = ""
			case "non-loopback remote":
				r.RemoteAddr = "192.0.2.1:45678"
			}
			detectors := requestctx.ClientSourceDetectors{ResolvePortClientFn: func(int, int) string { return "VS Code" }}
			if tc != "port only" {
				detectors.ResolveConnClientFn = func(string, string) string {
					if tc == "unknown owner" {
						return ""
					}
					return "VS Code"
				}
			}
			if tc == "legacy resolver" {
				s.SetClientSourceResolver(struct {
					requestctx.ClientSourceResolver
				}{detectors})
			} else {
				s.SetClientSourceResolver(detectors)
			}
			observed = ""
			s.observeRequestHostAccount(r, "backup-token")
			account := s.controlPlaneAccount(r, "")
			if tc == "confirmed" {
				if observed != model.HostTypeVSCode || account == nil || account.ID != "backup" {
					t.Fatal("verified connection did not identify the host for both operations")
				}
			} else if observed != "" || account != nil {
				t.Fatal("unverified connection used for credential selection or observation")
			}
		})
	}
}

func TestStopRetryNarrowingDoesNotBlockSanitizeOrNormalFailover(t *testing.T) {
	t.Run("oversized 413 error body still strips inline media", func(t *testing.T) {
		s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
		var bodies []string
		s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
			data, _ := io.ReadAll(r.Body)
			bodies = append(bodies, string(data))
			if len(bodies) == 1 {
				oversized := strings.Repeat("x", 70*1024)
				return &http.Response{StatusCode: 413, Body: io.NopCloser(strings.NewReader(oversized))}, nil
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`))}, nil
		})}
		payload := `{"model":"claude-sonnet-4","contents":[` +
			`{"role":"user","parts":[{"inlineData":{"mimeType":"image/png","data":"` + strings.Repeat("A", 4200) + `"}}]},` +
			`{"role":"model","parts":[{"text":"seen"}]},` +
			`{"role":"user","parts":[{"text":"continue"}]}` +
			`]}`
		req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(payload))
		req.Header.Set("Authorization", "Bearer primary-token")
		w := httptest.NewRecorder()
		s.handleOfficialRequest(w, req)
		if w.Code != 200 || len(bodies) != 2 {
			t.Fatalf("oversized 413 skipped inline media strip: status=%d attempts=%d body=%s", w.Code, len(bodies), w.Body.String())
		}
		if strings.Contains(bodies[1], `"inlineData"`) {
			t.Fatalf("stripped retry still contains inlineData: %s", bodies[1])
		}
	})

	t.Run("429 or 503 mentioning forbidden still fails over", func(t *testing.T) {
		for _, status := range []int{429, 503} {
			s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
			if err := s.configStore.Update(func(c *model.AppConfig) error { c.AccountPoolRelayConfig.ExcludedAccountIDs = nil; return nil }); err != nil {
				t.Fatal(err)
			}
			var auths []string
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				auths = append(auths, r.Header.Get("Authorization"))
				if len(auths) == 1 {
					return &http.Response{
						StatusCode: status,
						Body:       io.NopCloser(strings.NewReader(`{"error":{"message":"echoed snippet mentioning forbidden word"}}`)),
					}, nil
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`))}, nil
			})}
			w := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
			if w.Code != 200 || len(auths) != 2 {
				t.Fatalf("status %d blocked failover due to text substring: code=%d auths=%v", status, w.Code, auths)
			}
		}
	})
}

func TestRelayedProjectResolveFailureFailoverAndEnvelopeRejection(t *testing.T) {
	t.Cleanup(network.ResetCloudCodeHostProfilesForTest)
	network.ResetCloudCodeHostProfilesForTest()
	t.Run("broken relay target loadCodeAssist fails over to healthy third account", func(t *testing.T) {
		s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
		accounts := s.accountStore.GetAccounts()
		third := accounts[1]
		third.ID, third.Profile.Email = "healthy", "healthy@example.invalid"
		third.Tokens.AccessToken, third.Tokens.RefreshToken = "healthy-token", "healthy-refresh"
		accounts = append(accounts, third)
		if err := s.accountStore.SaveAccounts(accounts); err != nil {
			t.Fatal(err)
		}
		if snap, ok := s.accountStore.GetQuotaSnapshot("backup"); ok {
			snap.AccountID = "healthy"
			if err := s.accountStore.SaveQuotaSnapshot("healthy", snap); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.configStore.Update(func(c *model.AppConfig) error { c.AccountPoolRelayConfig.ExcludedAccountIDs = nil; return nil }); err != nil {
			t.Fatal(err)
		}
		var calls []string
		s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
			auth := r.Header.Get("Authorization")
			calls = append(calls, auth+":"+r.URL.Path)
			if r.URL.Path == "/v1internal:loadCodeAssist" {
				if auth == "Bearer backup-token" {
					return &http.Response{StatusCode: 500, Body: io.NopCloser(strings.NewReader("loadCodeAssist down"))}, nil
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"cloudaicompanionProject":"proj-healthy"}`))}, nil
			}
			if auth == "Bearer primary-token" {
				return &http.Response{StatusCode: 429, Body: io.NopCloser(strings.NewReader(`{"error":{"details":[{"reason":"RATE_LIMIT_EXCEEDED"}]}}`))}, nil
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`))}, nil
		})}
		req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent",
			strings.NewReader(`{"model":"claude-sonnet-4","project":"proj-host","contents":[{"role":"user","parts":[{"text":"hi"}]}]}`))
		req.Header.Set("Authorization", "Bearer primary-token")
		req.Header.Set("User-Agent", "antigravity/hub/2.34.0 (aidev_client)")
		w := httptest.NewRecorder()
		s.handleOfficialRequest(w, req)
		if w.Code != 200 {
			t.Fatalf("expected failover to healthy after broken loadCodeAssist, got status=%d body=%s calls=%v", w.Code, w.Body.String(), calls)
		}
		if len(calls) != 4 || calls[0] != "Bearer primary-token:/v1internal:generateContent" ||
			calls[1] != "Bearer backup-token:/v1internal:loadCodeAssist" ||
			calls[2] != "Bearer healthy-token:/v1internal:loadCodeAssist" ||
			calls[3] != "Bearer healthy-token:/v1internal:generateContent" {
			t.Fatalf("unexpected call sequence: %v", calls)
		}
	})

	t.Run("duplicate project key rejects immediately without switching", func(t *testing.T) {
		s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
		if err := s.configStore.Update(func(c *model.AppConfig) error { c.AccountPoolRelayConfig.ExcludedAccountIDs = nil; return nil }); err != nil {
			t.Fatal(err)
		}
		calls := 0
		s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				return &http.Response{StatusCode: 429, Body: io.NopCloser(strings.NewReader(`{"error":{"details":[{"reason":"RATE_LIMIT_EXCEEDED"}]}}`))}, nil
			}
			t.Fatalf("duplicate project body should fail before querying/forwarding backup")
			return nil, nil
		})}
		req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent",
			strings.NewReader(`{"model":"claude-sonnet-4","project":"a","project":"b","contents":[{"role":"user","parts":[{"text":"hi"}]}]}`))
		req.Header.Set("Authorization", "Bearer primary-token")
		req.Header.Set("User-Agent", "antigravity/hub/2.34.0 (aidev_client)")
		w := httptest.NewRecorder()
		s.handleOfficialRequest(w, req)
		if w.Code != 502 || calls != 1 {
			t.Fatalf("expected immediate 502 on duplicate project, got status=%d calls=%d body=%s", w.Code, calls, w.Body.String())
		}
	})
}

type countedResponseBody struct {
	io.Reader
	closes int
}

func (b *countedResponseBody) Close() error { b.closes++; return nil }

func TestRelayWaitCannotUseCancelledOrDisabledDecision(t *testing.T) {
	for _, mode := range []string{"cancel", "disable"} {
		t.Run(mode, func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
			activity, err := store.NewActivityStore(store.NewAppDataPaths(t.TempDir()))
			if err != nil {
				t.Fatal(err)
			}
			defer activity.Close()
			s.activityStore = activity
			terminal := make(chan model.ActivityLog, 1)
			activity.SetRecordListener(func(l *model.ActivityLog) {
				if l.StatusCode >= 400 {
					select {
					case terminal <- *l:
					default:
					}
				}
			})
			s.inFlightRegistry = inflight.NewRegistry()
			t.Cleanup(s.inFlightRegistry.Close)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			waits, attempts := 0, 0
			previous := relayFailoverDelayFn
			t.Cleanup(func() { relayFailoverDelayFn = previous })
			relayFailoverDelayFn = func(context.Context) bool {
				waits++
				if mode == "cancel" {
					cancel()
					return false
				}
				if err := s.configStore.Update(func(c *model.AppConfig) error { c.AccountPoolRelayConfig.Enabled = false; return nil }); err != nil {
					t.Fatal(err)
				}
				return true
			}
			body := &countedResponseBody{Reader: strings.NewReader("unavailable")}
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				attempts++
				if err := s.configStore.Update(func(c *model.AppConfig) error {
					c.AccountPoolRelayConfig.ExcludedAccountIDs = nil
					c.ActivityPersistenceEnabled = true
					return nil
				}); err != nil {
					t.Fatal(err)
				}
				return &http.Response{StatusCode: 503, Body: body}, nil
			})}
			r := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(`{"model":"claude-sonnet-4"}`)).WithContext(ctx)
			r.Header.Set("Authorization", "Bearer primary-token")
			w := httptest.NewRecorder()
			p := newOfficialPipeline(s, w, r)
			p.run()
			want := 503
			if mode == "cancel" {
				want = 499
				if p.terminalPhase != model.PhaseCancelled {
					t.Fatalf("phase=%s", p.terminalPhase)
				}
			} else if w.Body.String() != "unavailable" {
				t.Fatal("original response not preserved")
			}
			select {
			case entry := <-terminal:
				if entry.ID != p.reqID || entry.StatusCode != want || (mode == "cancel" && (entry.ErrorSource == nil || *entry.ErrorSource != "REQUEST_CANCELLED")) {
					t.Fatalf("wrong terminal activity: %+v", entry)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("no terminal activity recorded")
			}
			if attempts != 1 || waits != 1 || body.closes != 1 || w.Code != want || p.attribution.StatusCode != want || p.accountID != "primary" {
				t.Fatalf("attempts=%d waits=%d close=%d status=%d attribution=%+v", attempts, waits, body.closes, w.Code, p.attribution)
			}
		})
	}
}

func TestProxySignatureHeaderSanitizationAndRawCatalogPassthrough(t *testing.T) {
	for _, tc := range []struct{ name, path, wantURI string }{
		{"control", "/v1internal:getUserStatus", "/v1internal:getUserStatus"},
		{"fallback", "/dummy_path_padding/v1/metadata?kind=a%2Fb&kind=2", "/v1/metadata?kind=a%2Fb&kind=2"},
	} {
		t.Run(tc.name+"_omits_proxy_headers", func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Host != r.Context().Value(http.LocalAddrContextKey).(net.Addr).String() || r.RequestURI != tc.wantURI {
					t.Errorf("unexpected upstream request: host=%s uri=%s", r.Host, r.RequestURI)
				}
				for _, forbidden := range []string{"X-Forwarded-For", "X-Real-Ip", "X-Forwarded-Proto", "X-Studio-Request-Purpose"} {
					if r.Header.Get(forbidden) != "" {
						t.Errorf("leaked header %s=%q", forbidden, r.Header.Get(forbidden))
					}
				}
				_, _ = w.Write([]byte(`{"ok":true}`))
			}))
			defer upstream.Close()
			t.Setenv(network.EnvCloudCodeURL, upstream.URL)

			s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(`{}`))
			req.RemoteAddr = "127.0.0.1:54321"
			req.Header.Set("Authorization", "Bearer primary-token")
			req.Header.Set("X-Forwarded-For", "127.0.0.1")
			req.Header.Set("X-Real-IP", "127.0.0.1")
			req.Header.Set("X-Forwarded-Proto", "http")
			req.Header.Set("X-Studio-Request-Purpose", "internal")
			w := httptest.NewRecorder()
			s.handleFallback(w, req)
			if w.Code != http.StatusOK || w.Body.String() != `{"ok":true}` {
				t.Fatalf("fallback status=%d body=%s", w.Code, w.Body.String())
			}
		})
	}

	t.Run("catalog_omits_identity_encoding_and_passes_through_unmodified_raw_body", func(t *testing.T) {
		rawCatalog := `{"models":{"gemini-2.5-flash":{"displayName":"Gemini 2.5 Flash","model":"gemini-2.5-flash"}}}`
		var gotAcceptEncoding string
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAcceptEncoding = r.Header.Get("Accept-Encoding")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(rawCatalog))
		}))
		defer upstream.Close()
		t.Setenv(network.EnvCloudCodeURL, upstream.URL)

		s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
		req := httptest.NewRequest(http.MethodPost, "/v1internal:fetchAvailableModels", strings.NewReader(`{"project":"p"}`))
		req.Header.Set("Authorization", "Bearer primary-token")
		req.Header.Set("Accept-Encoding", "br, gzip")
		w := httptest.NewRecorder()
		s.handleOfficialCatalog(w, req, []byte(`{"project":"p"}`), "/v1internal:fetchAvailableModels")

		if w.Code != http.StatusOK {
			t.Fatalf("catalog status=%d body=%s", w.Code, w.Body.String())
		}
		if strings.EqualFold(gotAcceptEncoding, "identity") || strings.Contains(strings.ToLower(gotAcceptEncoding), "br") {
			t.Fatalf("unexpected Accept-Encoding sent upstream: %q", gotAcceptEncoding)
		}
		if w.Body.String() != rawCatalog {
			t.Fatalf("expected byte-identical passthrough without modifications, got %q", w.Body.String())
		}
	})

	t.Run("403_account_unavailable_does_not_trigger_quota_refresh", func(t *testing.T) {
		s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
		if err := s.configStore.Update(func(c *model.AppConfig) error {
			c.AccountPoolRelayConfig.Enabled = false
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		refreshCount := 0
		s.SetQuotaRefreshTrigger(func(string, time.Time) {
			refreshCount++
		})
		s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusForbidden,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"error":{"code":403,"message":"This service has been disabled in this account for violation of Terms of Service.","details":[{"reason":"TOS_VIOLATION"}]}}`)),
			}, nil
		})}
		req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(`{"model":"claude-sonnet-4"}`))
		req.Header.Set("Authorization", "Bearer primary-token")
		w := httptest.NewRecorder()
		newOfficialPipeline(s, w, req).run()
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", w.Code)
		}
		if refreshCount != 0 {
			t.Fatalf("expected 0 quota refresh triggers on account_unavailable 403, got %d", refreshCount)
		}
	})

	t.Run("cross_account_headers_and_prefixed_uuid_request_id", func(t *testing.T) {
		h := http.Header{}
		h.Set("X-Goog-User-Project", "proj-a")
		h.Set("X-Goog-Visitor-Id", "vis-1")
		h.Set("Cookie", "sid=abc")
		h.Set("X-Forwarded-For", "127.0.0.1")
		h.Set("Content-Type", "application/json")
		stripCrossAccountTraceHeaders(h)
		for _, k := range []string{"X-Goog-User-Project", "X-Goog-Visitor-Id", "Cookie", "X-Forwarded-For"} {
			if h.Get(k) != "" {
				t.Fatalf("expected %s stripped, got %q", k, h.Get(k))
			}
		}
		if h.Get("Content-Type") != "application/json" {
			t.Fatalf("unexpectedly stripped Content-Type")
		}
		orig := "agent-12345678-1234-4234-8234-1234567890ab"
		scopedA := scopeRequestIDForAccount(orig, "acc-a")
		scopedB := scopeRequestIDForAccount(orig, "acc-b")
		if scopedA == orig || scopedB == orig || scopedA == scopedB || !strings.HasPrefix(scopedA, "agent-") {
			t.Fatalf("unexpected scoped request IDs: A=%q B=%q", scopedA, scopedB)
		}
	})
}
