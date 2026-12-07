package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/inflight"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
)

func TestOfficialDisabledHostCredentials(t *testing.T) {

	for _, entry := range []struct {
		path   string
		direct bool
	}{{"/v1internal:generateContent", false}, {"/v1internal:loadCodeAssist", false}, {"/v1internal:fetchAvailableModels", false}, {"/v1internal:fetchAvailableModels", true}} {
		for _, identity := range []string{"known token", "unknown token", "unknown token with current host", "host credentials", "expired token", "missing credentials", "host missing credentials"} {
			t.Run(fmt.Sprintf("%s/direct=%t/%s", entry.path, entry.direct, identity), func(t *testing.T) {
				s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
				s.SetClientSourceResolver(requestctx.ClientSourceDetectors{ResolveConnClientFn: func(string, string) string { return "Antigravity IDE" }})
				if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.Enabled = false; return nil }); err != nil {
					t.Fatal(err)
				}
				incoming, wantToken, wantAccount := "backup-token", "backup-token", "backup"
				wantStatus := http.StatusOK
				var wantRefreshes []string
				switch identity {
				case "unknown token":
					incoming, wantToken, wantAccount = "untracked-host-token", "untracked-host-token", ""
				case "unknown token with current host":
					incoming, wantToken, wantAccount = "untracked-host-token", "untracked-host-token", ""
				case "host credentials":
					incoming = ""
				case "expired token":
					accounts := s.accountStore.GetAccounts()
					accounts[1].Tokens.ExpiryTimestamp = time.Now().Add(-time.Hour).Unix()
					if err := s.accountStore.SaveAccounts(accounts); err != nil {
						t.Fatal(err)
					}
					wantToken, wantRefreshes = "backup-refreshed", []string{"backup"}
				case "missing credentials", "host missing credentials":
					incoming, wantToken, wantAccount, wantStatus = "", "", "", http.StatusBadGateway
					if identity == "host missing credentials" {
						accounts := s.accountStore.GetAccounts()
						accounts[1].Tokens = model.OAuthTokens{}
						if err := s.accountStore.SaveAccounts(accounts); err != nil {
							t.Fatal(err)
						}
					}
				}
				if identity == "unknown token with current host" || identity == "host credentials" || identity == "host missing credentials" {
					s.SetHostActiveEmailProvider(func(string) string { return "backup@example.invalid" })
				}
				s.inFlightRegistry = inflight.NewRegistry()
				t.Cleanup(s.inFlightRegistry.Close)
				var refreshed []string
				s.refreshAccessToken = func(_ context.Context, _ string, acc *model.AccountInfo, _ *network.Registry) (string, int64, error) {
					refreshed = append(refreshed, acc.ID)
					return acc.ID + "-refreshed", time.Now().Add(time.Hour).Unix(), nil
				}
				attempts := 0
				transport := recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
					attempts++
					wantTimeout := network.APITimeout
					if strings.Contains(entry.path, "generateContent") {
						wantTimeout = network.GatewayTimeout
					}
					deadline, ok := r.Context().Deadline()
					if remaining := time.Until(deadline); !ok || remaining < wantTimeout-time.Second || remaining > wantTimeout {
						t.Fatalf("upstream timeout=%s (deadline present: %v), want %s", remaining, ok, wantTimeout)
					}
					if got := extractBearerToken(r.Header.Get("Authorization")); got != wantToken {
						t.Fatalf("upstream token=%q want=%q", got, wantToken)
					}
					if strings.Contains(entry.path, "generateContent") {
						sessions := s.inFlightRegistry.GetActiveSessions()
						if len(sessions) != 1 || sessions[0].AccountID != wantAccount || sessions[0].RoutingStrategy != "" || sessions[0].IsRelayed {
							t.Fatalf("host attribution=%+v want account=%q", sessions, wantAccount)
						}
						if identity == "unknown token with current host" {
							if sessions[0].HostAccountEmail != "backup@example.invalid" || sessions[0].DecisionReason != "Relay disabled; keep host account" {
								t.Fatalf("unknown token host display attribution=%+v", sessions[0])
							}
						}
					}
					return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"models":{}}`)), Request: r}, nil
				})
				s.clientRegistry = network.NewRegistry()
				t.Cleanup(s.clientRegistry.CloseAll)
				s.clientRegistry.GlobalAPIClient().Transport = transport
				s.clientRegistry.GetGatewayClient(nil).Transport = transport
				s.httpClient = s.buildHttpClientWithRegistry(s.clientRegistry)
				body := `{"metadata":{"ideType":"ANTIGRAVITY"}}`
				if strings.Contains(entry.path, "generateContent") {
					body = `{"model":"claude-sonnet-4"}`
				}
				req := withTestHostConnection(httptest.NewRequest(http.MethodPost, entry.path, strings.NewReader(body)))
				if incoming != "" {
					req.Header.Set("Authorization", "Bearer "+incoming)
				}
				req.Header.Set("X-Antigravity-Client", "Antigravity IDE")
				response := httptest.NewRecorder()
				if entry.direct {
					s.handleOfficialCatalogRequest(response, req, entry.path)
				} else {
					s.handleOfficialRequest(response, req)
				}
				wantAttempts := 1
				if wantStatus != 200 {
					wantAttempts = 0
				}
				if response.Code != wantStatus || attempts != wantAttempts || !reflect.DeepEqual(refreshed, wantRefreshes) {
					t.Fatalf("status=%d attempts=%d refreshes=%v; want %d/%d/%v", response.Code, attempts, refreshed, wantStatus, wantAttempts, wantRefreshes)
				}
				if wantStatus != 200 && !strings.Contains(response.Body.String(), "凭据") {
					t.Fatalf("missing explicit credential error: %s", response.Body.String())
				}
			})
		}
	}
}

func TestOfficialDisabledRetriesStayOnHost(t *testing.T) {
	for _, entry := range []struct {
		path   string
		direct bool
	}{{"/v1internal:generateContent", false}, {"/v1internal:loadCodeAssist", false}, {"/v1internal:fetchAvailableModels", false}, {"/v1internal:fetchAvailableModels", true}} {
		for _, failure := range []string{"401", "401 refresh failure", "401 repeated", "unknown 401", "unknown 401 with current host", "503", "expired 503", "transport"} {
			t.Run(fmt.Sprintf("%s/direct=%t/%s", entry.path, entry.direct, failure), func(t *testing.T) {
				s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
				if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.Enabled = false; return nil }); err != nil {
					t.Fatal(err)
				}
				if failure == "unknown 401 with current host" {
					s.SetHostActiveEmailProvider(func(string) string { return "backup@example.invalid" })
				}
				if failure == "expired 503" {
					accounts := s.accountStore.GetAccounts()
					accounts[1].Tokens.ExpiryTimestamp = time.Now().Add(-time.Hour).Unix()
					if err := s.accountStore.SaveAccounts(accounts); err != nil {
						t.Fatal(err)
					}
				}
				serving := pool.NewFailoverRelayAccountSelector()
				serving.SetServingAccount("backup", "claude", "primary")
				s.accountPool = pool.NewAccountPool(s.accountStore, pool.WithConfigStore(s.configStore), pool.WithSelector(serving))
				s.accountPool.MarkCooldown("backup", time.Hour)
				for range pool.FailuresToTrip {
					s.accountPool.GetCircuitBreaker().RecordFailure("backup", "claude", 503)
				}
				var refreshed []string
				s.refreshAccessToken = func(_ context.Context, _ string, acc *model.AccountInfo, _ *network.Registry) (string, int64, error) {
					refreshed = append(refreshed, acc.ID)
					if acc.ID != "backup" {
						t.Fatalf("disabled recovery switched to %s", acc.ID)
					}
					if failure == "401 refresh failure" {
						return "", 0, errors.New("isolated host refresh failure")
					}
					return "backup-refreshed", time.Now().Add(time.Hour).Unix(), nil
				}
				incoming, wantStatus := "backup-token", http.StatusOK
				want := []string{"backup-token", "backup-token"}
				var wantRefreshes []string
				switch failure {
				case "401", "401 repeated":
					want, wantRefreshes = []string{"backup-token", "backup-refreshed"}, []string{"backup"}
					if failure == "401 repeated" {
						wantStatus = http.StatusUnauthorized
					}
				case "401 refresh failure":
					want, wantRefreshes, wantStatus = []string{"backup-token"}, []string{"backup"}, http.StatusUnauthorized
				case "unknown 401", "unknown 401 with current host":
					incoming, want, wantStatus = "untracked-host-token", []string{"untracked-host-token"}, http.StatusUnauthorized
				case "expired 503":
					want, wantRefreshes = []string{"backup-refreshed", "backup-refreshed"}, []string{"backup"}
				}
				var attempts []string
				s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
					attempts = append(attempts, extractBearerToken(r.Header.Get("Authorization")))
					status := http.StatusOK
					if strings.Contains(failure, "401") && (len(attempts) == 1 || failure == "401 repeated") {
						status = http.StatusUnauthorized
					} else if len(attempts) == 1 {
						if failure == "transport" {
							return nil, errors.New("isolated host connection failure")
						}
						status = http.StatusServiceUnavailable
					}
					return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"models":{}}`)), Request: r}, nil
				})}
				req := httptest.NewRequest(http.MethodPost, entry.path, strings.NewReader(`{"model":"claude-sonnet-4"}`))
				req.Header.Set("Authorization", "Bearer "+incoming)
				req.Header.Set("X-Antigravity-Client", "Antigravity IDE")
				response := httptest.NewRecorder()
				if entry.direct {
					s.handleOfficialCatalogRequest(response, req, entry.path)
				} else {
					s.handleOfficialRequest(response, req)
				}
				if response.Code != wantStatus || !reflect.DeepEqual(attempts, want) || !reflect.DeepEqual(refreshed, wantRefreshes) {
					t.Fatalf("status=%d attempts=%v refreshes=%v; want %d/%v/%v", response.Code, attempts, refreshed, wantStatus, want, wantRefreshes)
				}
				if serving.GetServingAccount("backup", "claude") != "primary" {
					t.Fatal("disabled request touched generation serving assignments")
				}
				for _, id := range []string{"primary", "backup"} {
					if latency, rate := s.accountPool.GetTelemetry().GetEWMA(id); latency != pool.DefaultBaselineLatencyMs || rate != 1 {
						t.Fatalf("disabled request produced %s scheduling feedback: %g/%g", id, latency, rate)
					}
				}
			})
		}
	}
}

func TestOfficialRoutingStrategyReflectsRequestRelayMode(t *testing.T) {
	for _, mode := range []string{"disabled", "single", "pooled"} {
		t.Run(mode, func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
			if err := s.configStore.Update(func(cfg *model.AppConfig) error {
				cfg.AccountPoolRelayConfig.Enabled = mode != "disabled"
				cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if mode == "single" {
				if err := s.accountStore.SaveAccounts(s.accountStore.GetAccounts()[:1]); err != nil {
					t.Fatal(err)
				}
			}
			s.inFlightRegistry = inflight.NewRegistry()
			t.Cleanup(s.inFlightRegistry.Close)
			want := ""
			if mode == "pooled" {
				want = model.StrategyRoundRobin
			}
			checks := 0
			checkAttribution := func() {
				checks++
				sessions := s.inFlightRegistry.GetActiveSessions()
				if len(sessions) != 1 || sessions[0].RoutingStrategy != want {
					t.Fatalf("in-flight sessions=%+v; want routing_strategy=%q", sessions, want)
				}
				if sessions[0].AccountID != "primary" || sessions[0].IsRelayed {
					t.Fatalf("fixture must serve on the host even when RR executes: %+v", sessions[0])
				}
			}
			s.onEvent = func(event model.TopologyEvent) {
				if event.Type == "request_start" || event.Type == "request_end" {
					checkAttribution()
				}
			}
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				checkAttribution()
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`)), Request: r}, nil
			})}
			response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
			if response.Code != http.StatusOK || checks != 3 {
				t.Fatalf("status=%d attribution checks=%d; want 200 and start/forward/end checks", response.Code, checks)
			}
			if s.configStore.Get().AccountPoolRelayConfig.Strategy != model.StrategyRoundRobin {
				t.Fatal("runtime attribution changed the saved scheduling strategy")
			}
		})
	}
}

func TestOfficialRelayedRequestScopesSessionIdentifiers(t *testing.T) {
	const (
		origConvUUID = "66b4c01e-cd5a-44ac-80d1-6056372d8607"
		origInvUUID  = "377c22e7-75bd-404a-9603-698ecb32d5fa"
		origReqID    = "agent/" + origConvUUID + "/1795166118576/" + origInvUUID + "/282"
		origSessID   = "-3750763034362895579"
	)
	rawBody := []byte(fmt.Sprintf(`{"model":"claude-sonnet-4","project":"aicode-consumers","requestId":%q,"request":{"sessionId":%q,"contents":[{"role":"user","parts":[{"text":"mention \"requestId\":\"agent/%s\""}]}]}}`,
		origReqID, origSessID, origConvUUID))

	// 1. 同号直通时完全保持原样；接力到不同目标账号时分别派生确定性且相互隔离的 requestId 与 sessionId，并强制改写顶层 project。
	env, err := parseRelayedEnvelope(rawBody)
	if err != nil {
		t.Fatal(err)
	}
	scope := func(accountID, projectID string) []byte {
		t.Helper()
		body, err := scopeRelayedUpstreamBody(env, accountID, projectID)
		if err != nil {
			t.Fatal(err)
		}
		return body
	}
	scopedB1 := scope("acc-b", "proj-b")
	scopedB2 := scope("acc-b", "proj-b")
	scopedC := scope("acc-c", "proj-c")
	if string(scopedB1) != string(scopedB2) {
		t.Fatalf("same account should produce deterministic identifiers")
	}

	extractMeta := func(data []byte) (proj, reqID, sessID, text string) {
		var parsed struct {
			Project   string `json:"project"`
			RequestID string `json:"requestId"`
			Request   struct {
				SessionID string `json:"sessionId"`
				Contents  []struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"contents"`
			} `json:"request"`
		}
		if err := json.Unmarshal(data, &parsed); err != nil {
			t.Fatalf("unmarshal scoped body: %v", err)
		}
		return parsed.Project, parsed.RequestID, parsed.Request.SessionID, parsed.Request.Contents[0].Parts[0].Text
	}
	projB, reqB, sessB, textB := extractMeta(scopedB1)
	projC, reqC, sessC, textC := extractMeta(scopedC)
	if projB != "proj-b" || projC != "proj-c" {
		t.Fatalf("project not isolated across accounts: b=%q c=%q", projB, projC)
	}
	if reqB == origReqID || reqC == origReqID || reqB == reqC {
		t.Fatalf("requestId not isolated across accounts: orig=%s b=%s c=%s", origReqID, reqB, reqC)
	}
	if sessB == origSessID || sessC == origSessID || sessB == sessC {
		t.Fatalf("sessionId not isolated across accounts: orig=%s b=%s c=%s", origSessID, sessB, sessC)
	}
	if !strings.Contains(textB, origConvUUID) || !strings.Contains(textC, origConvUUID) {
		t.Fatalf("contents text was unexpectedly rewritten: b=%q c=%q", textB, textC)
	}

	// 2. 端到端故障转移：宿主打 primary 用原始 requestId/project，429 切换 backup 后必须使用隔离后的 requestId 与 backup 自己的真实 project。
	s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
	if err := s.accountStore.UpdateCloudCodeProjectID(model.AccountInfo{ID: "backup", Profile: model.AccountProfile{Email: "backup@example.invalid"}}, "proj-backup-real"); err != nil {
		t.Fatal(err)
	}
	if err := s.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	type recordedAttempt struct {
		token     string
		project   string
		requestID string
	}
	var seen []recordedAttempt
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		var env struct {
			Project   string `json:"project"`
			RequestID string `json:"requestId"`
		}
		_ = json.Unmarshal(b, &env)
		seen = append(seen, recordedAttempt{
			token:     extractBearerToken(r.Header.Get("Authorization")),
			project:   env.Project,
			requestID: env.RequestID,
		})
		if len(seen) == 1 {
			return &http.Response{StatusCode: http.StatusTooManyRequests, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"error":{"message":"rate limit"}}`)), Request: r}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"candidates":[]}`)), Request: r}, nil
	})}

	req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(string(rawBody)))
	req.Header.Set("Authorization", "Bearer primary-token")
	req.Header.Set("X-Antigravity-Client", "Antigravity App")
	resp := httptest.NewRecorder()
	s.handleOfficialRequest(resp, req)
	if resp.Code != http.StatusOK || len(seen) != 2 {
		t.Fatalf("status=%d attempts=%+v", resp.Code, seen)
	}
	if seen[0].token != "primary-token" || seen[0].requestID != origReqID || seen[0].project != "aicode-consumers" {
		t.Fatalf("host primary attempt must preserve original requestId/project: %+v", seen[0])
	}
	if seen[1].token != "backup-token" || seen[1].project != "proj-backup-real" || seen[1].requestID == origReqID || !strings.HasPrefix(seen[1].requestID, "agent/") {
		t.Fatalf("failover backup attempt must isolate requestId and project: %+v", seen[1])
	}
}

func TestObserveIncomingHostAccountResolvesExactAndOAuthTokens(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)

	var mu sync.Mutex
	var observed []string
	done := make(chan struct{}, 2)
	s.SetOnObservedHostAccount(func(hostType model.HostType, email string) {
		mu.Lock()
		observed = append(observed, string(hostType)+":"+email)
		mu.Unlock()
		select {
		case done <- struct{}{}:
		default:
		}
	})

	var resolveCalls atomic.Int32
	s.SetTokenEmailResolver(func(ctx context.Context, accessToken string) (string, error) {
		resolveCalls.Add(1)
		if accessToken == "ya29.rotated-app-token" {
			return "rotated@example.com", nil
		}
		return "", errors.New("unexpected token")
	})

	// 1. 精确匹配本地账号 token：同步回调，不调用外部 userinfo。
	s.observeIncomingHostAccount("Antigravity App", "primary-token", true)
	if resolveCalls.Load() != 0 {
		t.Fatalf("exact local token should not call external resolver, got %d", resolveCalls.Load())
	}

	// 2. 非 Google OAuth 令牌（如 BYOK API key）绝不发送到外部 resolver。
	s.observeIncomingHostAccount("Antigravity App", "sk-secret-byok-key", true)
	s.observeIncomingHostAccount("Antigravity App", "unverified.eyJlbWFpbCI6ImJhY2t1cEBleGFtcGxlLmludmFsaWQifQ.sig", true)
	if len(observed) != 1 {
		t.Fatal("unverified email became an active host credential")
	}
	if resolveCalls.Load() != 0 {
		t.Fatalf("non-ya29 token must not call external resolver, got %d", resolveCalls.Load())
	}

	// 3. 宿主自行续签的 ya29. token：异步单飞解析一次并缓存。
	s.observeIncomingHostAccount("Antigravity App", "ya29.rotated-app-token", true)
	s.observeIncomingHostAccount("Antigravity App", "ya29.rotated-app-token", true)
	deadline := time.After(2 * time.Second)
	for {
		mu.Lock()
		count := len(observed)
		mu.Unlock()
		if count >= 2 {
			break
		}
		select {
		case <-done:
		case <-deadline:
			t.Fatalf("timed out waiting for async OAuth token email resolution; observed=%v", observed)
		}
	}
	// 再次命中缓存，不得触发第二次外部查询。
	s.observeIncomingHostAccount("Antigravity App", "ya29.rotated-app-token", true)
	if resolveCalls.Load() != 1 {
		t.Fatalf("expected exactly 1 resolver call for cached ya29 token, got %d", resolveCalls.Load())
	}
	if got := s.lookupObservedTokenEmail("ya29.rotated-app-token"); got != "rotated@example.com" {
		t.Fatalf("lookupObservedTokenEmail = %q, want rotated@example.com", got)
	}
}

func TestOfficialChatSessionCachesClientSourceWithoutRepeatedPortProbe(t *testing.T) {
	requestctx.ClearSessionSourceCache()
	t.Cleanup(requestctx.ClearSessionSourceCache)

	var portProbes atomic.Int32
	previous := requestctx.GetClientSourceResolver()
	requestctx.SetDefaultClientSourceResolver(requestctx.ClientSourceDetectors{
		ResolvePortClientFn: func(int, int) string {
			portProbes.Add(1)
			return "Antigravity IDE"
		},
	})
	t.Cleanup(func() { requestctx.SetDefaultClientSourceResolver(previous) })

	s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"response":{"candidates":[{"content":{"parts":[{"text":"ok"}]},"finishReason":"STOP"}]}}`)),
			Request:    r,
		}, nil
	})}

	const body = `{"model":"claude-sonnet-4","request":{"sessionId":"sess-cached-port-probe","contents":[{"role":"user","parts":[{"text":"hi"}]}]}}`
	for i := range 2 {
		req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:54321"
		req.Header.Set("Authorization", "Bearer primary-token")
		req.Header.Set("User-Agent", "antigravity/hub/2.35.0 (aidev_client; cl=900444555)")
		rec := httptest.NewRecorder()
		s.handleOfficialRequest(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("attempt %d status = %d, body = %s", i+1, rec.Code, rec.Body.String())
		}
	}
	if got := portProbes.Load(); got != 1 {
		t.Fatalf("expected cached session source to probe client port once across 2 requests, got %d", got)
	}
}

func TestOfficialChatSessionRefreshesClientSourceAcrossHostSwitch(t *testing.T) {
	requestctx.ClearSessionSourceCache()
	t.Cleanup(requestctx.ClearSessionSourceCache)

	const (
		parentSessionID = "036bcb47-3bc1-4e6d-a13e-0b9b2e60e6c7"
		subSessionID    = "fb14a98e-9bed-4809-8e5d-d13f18cdc198"
	)

	var currentHost atomic.Value
	currentHost.Store("Antigravity IDE")
	var portProbes atomic.Int32

	s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
	s.SetParentSessionResolver(func(sid string) string {
		if strings.EqualFold(sid, subSessionID) {
			return parentSessionID
		}
		return ""
	})
	s.SetClientSourceResolver(requestctx.ClientSourceDetectors{
		// 即便会话曾在 VS Code 打开过，实时连接进程身份仍必须优先。
		IsKnownVsCodeSessionFn: func(string) bool { return true },
		ResolvePortClientFn: func(int, int) string {
			portProbes.Add(1)
			v, _ := currentHost.Load().(string)
			return v
		},
	})

	bypassIDE := map[model.HostType]bool{model.HostTypeIDE: false}
	var observed []model.HostType
	s.SetHostDirectPassthroughChecker(func(ht model.HostType) bool {
		return bypassIDE[ht]
	})
	s.SetOnObservedHostTraffic(func(ht model.HostType) {
		observed = append(observed, ht)
	})

	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"response":{"candidates":[{"content":{"parts":[{"text":"ok"}]},"finishReason":"STOP"}]}}`)),
			Request:    r,
		}, nil
	})}

	makeReq := func(ctx context.Context, remoteAddr, sessionID string) *http.Request {
		body := `{"model":"claude-sonnet-4","request":{"sessionId":"` + sessionID + `","contents":[{"role":"user","parts":[{"text":"hi"}]}]}}`
		req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(body)).WithContext(ctx)
		req.RemoteAddr = remoteAddr
		req.Header.Set("Authorization", "Bearer primary-token")
		req.Header.Set("User-Agent", "antigravity/hub/2.37.0 (aidev_client; cl=1033035865)")
		return req
	}

	// 1. 先由 Antigravity IDE 在连接 C1 发起主会话与子代理请求：同连接仅探查 1 次端口。
	ideConnCtx := requestctx.WithConnClientSourceCache(context.Background())
	for _, sid := range []string{parentSessionID, subSessionID} {
		rec := httptest.NewRecorder()
		s.handleOfficialRequest(rec, makeReq(ideConnCtx, "127.0.0.1:50001", sid))
		if rec.Code != http.StatusOK {
			t.Fatalf("IDE request (%s) status = %d", sid, rec.Code)
		}
	}
	if got := portProbes.Load(); got != 1 {
		t.Fatalf("expected 1 port probe on IDE keep-alive connection, got %d", got)
	}

	// 2. IDE 关闭并断开接管，同一会话切回 Antigravity App 的新连接 C2（即使端口复用了 50001）。
	//    必须立即识别为 Antigravity App，既不能继续显示 IDE，也不能被 IDE 的直通开关误拦截。
	currentHost.Store("Antigravity App")
	bypassIDE[model.HostTypeIDE] = true
	appConnCtx := requestctx.WithConnClientSourceCache(context.Background())
	for _, sid := range []string{subSessionID, parentSessionID} {
		req := makeReq(appConnCtx, "127.0.0.1:50001", sid)
		if got := s.detectClientSource(req, sid); got != "Antigravity App" {
			t.Fatalf("after host switch (%s), detectClientSource = %q, want Antigravity App", sid, got)
		}
		if hostType, bypass := s.observeAndShouldDirectPassthrough(req, sid); hostType != model.HostTypeApp || bypass {
			t.Fatalf("after host switch (%s), passthrough = (%q, %v), want (%q, false)", sid, hostType, bypass, model.HostTypeApp)
		}
	}
	if got := portProbes.Load(); got != 2 {
		t.Fatalf("expected exactly 1 additional port probe on new App connection, got total %d", got)
	}

	// 3. 随后若出现无法反查端口的兜底请求，会话缓存也已被刷新为最新的 Antigravity App。
	currentHost.Store("")
	fallbackReq := makeReq(context.Background(), "", parentSessionID)
	if got := s.detectClientSource(fallbackReq, parentSessionID); got != "Antigravity App" {
		t.Fatalf("fallback detectClientSource after refresh = %q, want Antigravity App", got)
	}

	// 4. 无 ConnContext 场景下，远端端口变更也必须重新反查而不被旧端口缓存锁死。
	currentHost.Store("Antigravity IDE")
	reqPortA := makeReq(context.Background(), "127.0.0.1:61001", parentSessionID)
	if got := s.detectClientSource(reqPortA, parentSessionID); got != "Antigravity IDE" {
		t.Fatalf("no-conn-ctx port A = %q, want Antigravity IDE", got)
	}
	currentHost.Store("Antigravity App")
	reqPortB := makeReq(context.Background(), "127.0.0.1:61002", parentSessionID)
	if got := s.detectClientSource(reqPortB, parentSessionID); got != "Antigravity App" {
		t.Fatalf("no-conn-ctx port B = %q, want Antigravity App", got)
	}

	if len(observed) != 4 ||
		observed[0] != model.HostTypeIDE ||
		observed[1] != model.HostTypeIDE ||
		observed[2] != model.HostTypeApp ||
		observed[3] != model.HostTypeApp {
		t.Fatalf("unexpected observed host traffic sequence: %v", observed)
	}
}

func TestOfficialSameModelAccountSwitchPreservesThoughtsAndFallbackOn400(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
	if err := s.accountStore.UpdateCloudCodeProjectID(model.AccountInfo{ID: "backup", Profile: model.AccountProfile{Email: "backup@example.invalid"}}, "proj-backup-real"); err != nil {
		t.Fatal(err)
	}
	if err := s.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, accID := range []string{"primary", "backup"} {
		snap, ok := s.accountStore.GetQuotaSnapshot(accID)
		if !ok {
			t.Fatalf("missing quota snapshot for %s", accID)
		}
		snap.Models = append(snap.Models,
			model.ModelQuotaInfo{ID: "gemini-4-carbon-high", Window: model.QuotaWindowFiveHour, RemainingFraction: 1},
			model.ModelQuotaInfo{ID: "gemini-4-neon-xhigh", Window: model.QuotaWindowFiveHour, RemainingFraction: 1},
		)
		if err := s.accountStore.SaveQuotaSnapshot(accID, snap); err != nil {
			t.Fatal(err)
		}
	}

	const (
		sessionID = "sess-same-model-switch"
		sigTurn1  = "sig-carbon-turn-1"
		sigTurn2  = "sig-carbon-turn-2"
	)
	makeBody := func(modelName, historyThought, historySig string) string {
		return fmt.Sprintf(`{"model":%q,"project":"proj-host","requestId":"agent/req-1","request":{"sessionId":%q,"contents":[`+
			`{"role":"user","parts":[{"text":"step 1"}]},`+
			`{"role":"model","parts":[{"thought":true,"text":%q,"thoughtSignature":%q},{"functionCall":{"id":"call_1","name":"read_file","args":{"path":"a.go"}},"thoughtSignature":%q}]},`+
			`{"role":"user","parts":[{"functionResponse":{"id":"call_1","name":"read_file","response":{"ok":true}}}]}]}}`,
			modelName, sessionID, historyThought, historySig, historySig)
	}

	type sentRecord struct {
		token string
		body  string
	}
	var seen []sentRecord
	rejectOnBackup := false
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(r.Body)
		bodyStr := string(raw)
		tok := extractBearerToken(r.Header.Get("Authorization"))
		seen = append(seen, sentRecord{token: tok, body: bodyStr})
		if rejectOnBackup && tok == "backup-token" && strings.Contains(bodyStr, sigTurn2) {
			return &http.Response{
				StatusCode: http.StatusBadRequest,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"error":{"code":400,"message":"Invalid thought signature."}}`)),
				Request:    r,
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"response":{"candidates":[{"content":{"role":"model","parts":[{"thought":true,"text":"ok","thoughtSignature":"` + sigTurn2 + `"}]}}]}}`)),
			Request:    r,
		}, nil
	})}

	send := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer primary-token")
		req.Header.Set("X-Antigravity-Client", "Antigravity IDE")
		w := httptest.NewRecorder()
		s.handleOfficialRequest(w, req)
		return w
	}

	// 1. 第 1 轮命中 primary。
	if w := send(makeBody("gemini-4-carbon-high", "先分析需求", sigTurn1)); w.Code != http.StatusOK {
		t.Fatalf("turn 1 status=%d body=%s", w.Code, w.Body.String())
	}

	// 2. 排除 primary 强制切到 backup（同模型）：必须保留历史 thought 与原签名，不主动替换为 skip 哨兵。
	if err := s.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"primary"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if w := send(makeBody("gemini-4-carbon-high", "先分析需求", sigTurn1)); w.Code != http.StatusOK {
		t.Fatalf("turn 2 status=%d body=%s", w.Code, w.Body.String())
	}
	if len(seen) != 2 || seen[1].token != "backup-token" {
		t.Fatalf("expected turn 2 on backup, got %+v", seen)
	}
	if !strings.Contains(seen[1].body, "先分析需求") || !strings.Contains(seen[1].body, sigTurn1) {
		t.Fatalf("same-model account switch stripped historical thought/signature: %s", seen[1].body)
	}
	if strings.Contains(seen[1].body, geminiSkipThoughtSignatureValidatorBase64) {
		t.Fatalf("same-model account switch unexpectedly injected skip sentinel: %s", seen[1].body)
	}

	// 3. 若上游实际返回 400 Invalid thought signature，仍走 SanitizeOnError 被动清洗并原地重试成功。
	rejectOnBackup = true
	if w := send(makeBody("gemini-4-carbon-high", "第二轮思考", sigTurn2)); w.Code != http.StatusOK {
		t.Fatalf("turn 3 400 fallback status=%d body=%s", w.Code, w.Body.String())
	}
	if len(seen) != 4 {
		t.Fatalf("expected 400 + sanitized retry (total 4 attempts), got %d", len(seen))
	}
	if !strings.Contains(seen[3].body, geminiSkipThoughtSignatureValidatorBase64) || strings.Contains(seen[3].body, sigTurn2) {
		t.Fatalf("400 fallback did not sanitize rejected signature: %s", seen[3].body)
	}

	// 4. 同会话切换至不同官方模型时，仍主动清洗异源历史思考块与签名。
	rejectOnBackup = false
	if w := send(makeBody("gemini-4-neon-xhigh", "异模型思考", sigTurn1)); w.Code != http.StatusOK {
		t.Fatalf("cross-model turn status=%d body=%s", w.Code, w.Body.String())
	}
	last := seen[len(seen)-1]
	if strings.Contains(last.body, "异模型思考") || strings.Contains(last.body, sigTurn1) ||
		!strings.Contains(last.body, geminiSkipThoughtSignatureValidatorBase64) {
		t.Fatalf("cross-model switch did not proactively sanitize foreign thought/signature: %s", last.body)
	}
}
