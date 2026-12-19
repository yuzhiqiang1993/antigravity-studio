package network

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// TestOutboundProxy 必须按真实 Cloud Code 会话的语义判定，而不是"能握手就算通"。
func fixtureUserAgent() string { return CloudCodeUserAgent("2.34.0", "hub") }

func TestOutboundProxyValidatesRealSession(t *testing.T) {
	tests := []struct {
		name        string
		status      int
		body        string
		token       string
		wantSuccess bool
		wantSession bool
		wantWarning string
		wantError   string
	}{
		{
			name: "authenticated session", status: http.StatusOK,
			body: `{"currentTier":{"id":"standard"}}`, token: "token-1",
			wantSuccess: true, wantSession: true,
		},
		{
			name: "no account only proves reachability", status: http.StatusUnauthorized,
			body:        `{"error":{"code":401,"status":"UNAUTHENTICATED"}}`,
			wantSuccess: true, wantWarning: "未使用账号会话",
		},
		{
			name: "credential rejected is a warning", status: http.StatusUnauthorized,
			body: `{"error":{"code":401}}`, token: "expired",
			wantSuccess: true, wantWarning: "HTTP 401",
		},
		{
			name: "region blocked is a warning", status: http.StatusForbidden,
			body: `{"error":{"code":403}}`, token: "token-1",
			wantSuccess: true, wantWarning: "HTTP 403",
		},
		{
			name: "rate limited is a warning", status: http.StatusTooManyRequests,
			body: `{"error":{"code":429}}`, token: "token-1",
			wantSuccess: true, wantWarning: "HTTP 429",
		},
		{
			name: "captive portal is not success", status: http.StatusOK,
			body: `<html>login</html>`, token: "token-1",
			wantError: "非 JSON",
		},
		{
			name: "server error is failure", status: http.StatusInternalServerError,
			body: `{"error":{"code":500}}`, token: "token-1",
			wantError: "HTTP 500",
		},
		{
			name: "proxy auth required is failure", status: http.StatusProxyAuthRequired,
			body: "", token: "token-1",
			wantError: "407",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var method, path, authorization string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				method, path = r.Method, r.URL.Path
				authorization = r.Header.Get("Authorization")
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()

			res := NewRegistry().TestOutboundProxy(context.Background(),
				model.OutboundProxyConfig{Mode: model.OutboundProxyModeDirect},
				OutboundProbe{UserAgent: fixtureUserAgent(), BaseURL: server.URL, AccessToken: test.token}, 0)

			if method != http.MethodPost || path != CloudCodeLoadCodeAssistPath {
				t.Fatalf("probe = %s %s, want POST %s", method, path, CloudCodeLoadCodeAssistPath)
			}
			wantAuthorization := ""
			if test.token != "" {
				wantAuthorization = "Bearer " + test.token
			}
			if authorization != wantAuthorization {
				t.Fatalf("authorization = %q, want %q", authorization, wantAuthorization)
			}
			if res.Success != test.wantSuccess {
				t.Fatalf("success = %v (error %q), want %v", res.Success, res.Error, test.wantSuccess)
			}
			if res.SessionVerified != test.wantSession {
				t.Fatalf("session verified = %v, want %v", res.SessionVerified, test.wantSession)
			}
			if !strings.Contains(res.Warning, test.wantWarning) {
				t.Fatalf("warning = %q, want contains %q", res.Warning, test.wantWarning)
			}
			if !strings.Contains(res.Error, test.wantError) {
				t.Fatalf("error = %q, want contains %q", res.Error, test.wantError)
			}
			if !res.Direct || res.EndpointLabel != "直连" {
				t.Fatalf("route = direct:%v label:%q, want direct route", res.Direct, res.EndpointLabel)
			}
		})
	}
}

// 代理不可用时要如实报失败，并把"直连可连通"作为诊断信息，而不是判定测试通过。
func TestOutboundProxyDiagnosesDeadProxy(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"currentTier":{"id":"standard"}}`))
	}))
	defer server.Close()

	port := closedPort(t)
	res := NewRegistry().TestOutboundProxy(context.Background(), model.OutboundProxyConfig{
		Mode:             model.OutboundProxyModeManual,
		Protocol:         model.OutboundProxyProtocolHTTP,
		Host:             "127.0.0.1",
		Port:             port,
		FallbackToDirect: true,
	}, OutboundProbe{UserAgent: fixtureUserAgent(), BaseURL: server.URL, AccessToken: "token-1"}, 0)

	if res.Success {
		t.Fatal("dead proxy must not be reported as success")
	}
	if !res.FellBackToDirect {
		t.Fatalf("direct diagnostic should be recorded, error = %q", res.Error)
	}
	if res.Direct {
		t.Fatal("primary route was the proxy, direct must stay false")
	}
	if !strings.Contains(res.Error, "直连可连通") || !strings.Contains(res.Error, "运行时会继续走已配置的代理") {
		t.Fatalf("error should explain the fallback gap, got %q", res.Error)
	}
	if want := fmt.Sprintf("http://127.0.0.1:%d", port); res.EndpointLabel != want {
		t.Fatalf("endpoint label = %q, want %q", res.EndpointLabel, want)
	}
}

// 关闭直连回退时，探测不得为诊断而直连，避免账号凭据绕过用户明确配置的代理。
func TestOutboundProxyNeverProbesDirectWhenStrict(t *testing.T) {
	var hits int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	res := NewRegistry().TestOutboundProxy(context.Background(), model.OutboundProxyConfig{
		Mode:             model.OutboundProxyModeManual,
		Protocol:         model.OutboundProxyProtocolHTTP,
		Host:             "127.0.0.1",
		Port:             closedPort(t),
		FallbackToDirect: false,
	}, OutboundProbe{UserAgent: fixtureUserAgent(), BaseURL: server.URL, AccessToken: "token-1"}, 0)

	if res.Success || res.FellBackToDirect {
		t.Fatalf("strict proxy failure should not fall back: %+v", res)
	}
	if hits != 0 {
		t.Fatalf("strict mode leaked %d direct request(s)", hits)
	}
}

// 无可用代理且关闭直连回退时，必须在发起任何请求前给出明确原因。
func TestOutboundProxyBlocksStrictWithoutRoute(t *testing.T) {
	tests := []struct {
		name string
		cfg  model.OutboundProxyConfig
		port int
		want string
	}{
		{
			name: "manual without host",
			cfg:  model.OutboundProxyConfig{Mode: model.OutboundProxyModeManual, FallbackToDirect: false},
			want: "未配置有效的主机与端口",
		},
		{
			name: "manual pointing at studio itself",
			cfg:  model.OutboundProxyConfig{Mode: model.OutboundProxyModeManual, Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 8321, FallbackToDirect: false},
			port: 8321,
			want: "本地监听端口",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			res := NewRegistry().TestOutboundProxy(context.Background(), test.cfg, OutboundProbe{}, test.port)
			if res.Success || !strings.Contains(res.Error, test.want) {
				t.Fatalf("result = %+v, want error containing %q", res, test.want)
			}
		})
	}
}

// closedPort 返回一个刚释放、必定拒绝连接的本地端口。
func closedPort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatalf("release port: %v", err)
	}
	return port
}

func TestOfficialModelProbesTargetModel(t *testing.T) {
	clients := NewRegistry()
	t.Cleanup(clients.Close)
	var seenModel, seenSessionID string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"cloudaicompanionProject":{"id":"proj-official-probe"}}`))
		case "/v1internal:streamGenerateContent":
			var body struct {
				Project     string `json:"project"`
				Model       string `json:"model"`
				RequestID   string `json:"requestId"`
				RequestType string `json:"requestType"`
				UserAgent   string `json:"userAgent"`
				Request     struct {
					SessionID string `json:"sessionId"`
				} `json:"request"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			seenModel, seenSessionID = body.Model, body.Request.SessionID
			if body.Project != "proj-official-probe" || body.RequestID == "" || body.RequestType != "agent" || !strings.HasPrefix(body.UserAgent, "antigravity/hub/2.34.0 ") {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte("unexpected envelope"))
				return
			}
			if body.Model == "claude-opus-5-5" {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`PERMISSION_DENIED: model not allowed`))
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			if body.Model == "incomplete" {
				_, _ = w.Write([]byte("data: [DONE]\n\n"))
				return
			}
			_, _ = w.Write([]byte("data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"ok\"}]},\"finishReason\":\"STOP\"}]}\n\n"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", srv.URL)

	acc := &model.AccountInfo{
		ID:     "acc-probe",
		Tokens: model.OAuthTokens{AccessToken: "valid-token"},
	}

	okRes := clients.TestOfficialModelWithProjectWriter(context.Background(), acc, "models/gemini-3.8-flash-high", srv.Client(), nil, fixtureUserAgent)
	if okRes.Status != "success" || seenModel != "gemini-3.8-flash-high" || !strings.Contains(okRes.Message, "gemini-3.8-flash-high") {
		t.Fatalf("expected model probe success, got seen=%q res=%+v", seenModel, okRes)
	}
	if seenSessionID == "" {
		t.Fatal("expected official sessionId in envelope")
	}

	if res := clients.TestOfficialModelWithProjectWriter(context.Background(), acc, "incomplete", srv.Client(), nil, fixtureUserAgent); res.Status != "error" || res.StatusCode != http.StatusOK {
		t.Fatalf("empty generation must not report model success: %+v", res)
	}

	denyRes := clients.TestOfficialModelWithProjectWriter(context.Background(), acc, "claude-opus-5-5", srv.Client(), nil, fixtureUserAgent)
	if denyRes.Status != "error" || denyRes.StatusCode != http.StatusForbidden || !strings.Contains(denyRes.Error, "claude-opus-5-5") {
		t.Fatalf("expected 403 model probe failure, got %+v", denyRes)
	}
}

func TestResolveCloudCodeProjectIDOnboardsRealOrRejectsMissing(t *testing.T) {
	projects := newCloudCodeProjects()

	var onboardCalls atomic.Int32
	var seenOnboardBody jsonwire.Object
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1internal:onboardUser" {
			n := onboardCalls.Add(1)
			_ = json.NewDecoder(r.Body).Decode(&seenOnboardBody)
			if n == 1 {
				_, _ = w.Write([]byte(`{"done":false}`))
				return
			}
			_, _ = w.Write([]byte(`{"done":true,"response":{"cloudaicompanionProject":{"id":"onboarded-real-proj"}}}`))
			return
		}
		switch r.Header.Get("Authorization") {
		case "Bearer missing-project":
			_, _ = w.Write([]byte(`{"currentTier":{"id":"free-tier"}}`))
		case "Bearer ineligible-account":
			_, _ = w.Write([]byte(`{"ineligibleTiers":[{"tierId":"free-tier","reasonCode":"UNSUPPORTED_LOCATION","reasonMessage":"region blocked"}],"allowedTiers":[{"id":"free-tier","isDefault":true}]}`))
		case "Bearer enterprise-user-defined":
			_, _ = w.Write([]byte(`{"allowedTiers":[{"id":"standard-tier","isDefault":true,"userDefinedCloudaicompanionProject":true}]}`))
		case "Bearer new-consumer":
			_, _ = w.Write([]byte(`{"allowedTiers":[{"id":"free-tier","isDefault":true}]}`))
		case "Bearer html-portal":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html>login</html>`))
		default:
			_, _ = w.Write([]byte(`{"cloudaicompanionProject":"real-proj-direct"}`))
		}
	}))
	defer srv.Close()

	// 非 JSON 响应报错阻断
	if proj, err := projects.ResolveCloudCodeProjectID(context.Background(), srv.Client(), srv.URL, model.AccountInfo{ID: "acc-html"}, "html-portal", fixtureUserAgent, nil); !errors.Is(err, ErrInvalidCloudCodeProjectResponse) || proj != "" {
		t.Fatalf("non-JSON response = (%q, %v), want ErrInvalidCloudCodeProjectResponse", proj, err)
	}

	// 缺失项目且无 allowedTiers 直接报错，绝不编造假项目 ID
	if proj, err := projects.ResolveCloudCodeProjectID(context.Background(), srv.Client(), srv.URL, model.AccountInfo{ID: "acc-missing"}, "missing-project", fixtureUserAgent, nil); !errors.Is(err, ErrMissingCloudCodeProjectID) || proj != "" {
		t.Fatalf("missing project = (%q, %v), want ErrMissingCloudCodeProjectID", proj, err)
	}

	// 受限账号（ineligibleTiers 且无激活层级）直接中止，不调用 onboardUser
	if proj, err := projects.ResolveCloudCodeProjectID(context.Background(), srv.Client(), srv.URL, model.AccountInfo{ID: "acc-ineligible"}, "ineligible-account", fixtureUserAgent, nil); !errors.Is(err, ErrMissingCloudCodeProjectID) || proj != "" {
		t.Fatalf("ineligible account = (%q, %v), want ErrMissingCloudCodeProjectID", proj, err)
	}

	// 要求绑定自有 GCP 项目的企业/组织层级不调用 onboardUser，明确报错
	if proj, err := projects.ResolveCloudCodeProjectID(context.Background(), srv.Client(), srv.URL, model.AccountInfo{ID: "acc-ent"}, "enterprise-user-defined", fixtureUserAgent, nil); !errors.Is(err, ErrUserDefinedProjectRequired) || !errors.Is(err, ErrMissingCloudCodeProjectID) || proj != "" {
		t.Fatalf("enterprise account = (%q, %v), want ErrUserDefinedProjectRequired", proj, err)
	}
	if onboardCalls.Load() != 0 {
		t.Fatalf("expected 0 onboardUser calls before consumer onboarding, got %d", onboardCalls.Load())
	}

	// 未初始化消费级新号自动走 onboardUser LRO 拿到服务端分配的真实项目并持久化
	var onboardSaved string
	proj, err := projects.ResolveCloudCodeProjectID(context.Background(), srv.Client(), srv.URL, model.AccountInfo{ID: "acc-new"}, "new-consumer", fixtureUserAgent, func(_ model.AccountInfo, p string) error {
		onboardSaved = p
		return nil
	})
	if err != nil || proj != "onboarded-real-proj" || onboardSaved != "onboarded-real-proj" || onboardCalls.Load() != 2 {
		t.Fatalf("onboarded project = (%q, %q, %v, calls=%d), want onboarded-real-proj in 2 LRO polls", proj, onboardSaved, err, onboardCalls.Load())
	}
	if seenOnboardBody.Text("tierId") != "free-tier" {
		t.Fatalf("unexpected onboardUser tierId: %+v", seenOnboardBody)
	}
	if _, hasFakeProj := seenOnboardBody["cloudaicompanionProject"]; hasFakeProj {
		t.Fatalf("consumer onboardUser must not send synthetic cloudaicompanionProject: %+v", seenOnboardBody)
	}

	// 已有真实项目的账号直接返回，不再调用 onboardUser
	var resolved string
	proj, err = projects.ResolveCloudCodeProjectID(context.Background(), srv.Client(), srv.URL, model.AccountInfo{ID: "acc-real"}, "real-token", fixtureUserAgent, func(_ model.AccountInfo, p string) error {
		resolved = p
		return nil
	})
	if err != nil || proj != "real-proj-direct" || resolved != "real-proj-direct" || onboardCalls.Load() != 2 {
		t.Fatalf("real project = (%q, %q, %v, onboardCalls=%d)", proj, resolved, err, onboardCalls.Load())
	}
}

func TestRegistryProxyInvalidationDuringDetection(t *testing.T) {
	first, other := NewRegistry(), NewRegistry()
	started, release := make(chan struct{}), make(chan struct{})
	done := make(chan []model.NetworkProxyEndpoint, 1)
	go func() {
		done <- first.systemProxy.load(func() []model.NetworkProxyEndpoint {
			close(started)
			<-release
			return []model.NetworkProxyEndpoint{{Host: "old"}}
		})
	}()
	<-started
	first.InvalidateSystemProxyCache()
	first.systemProxy.load(func() []model.NetworkProxyEndpoint { return []model.NetworkProxyEndpoint{{Host: "new"}} })
	close(release)
	if got := (<-done)[0].Host; got != "old" {
		t.Fatalf("in-flight result=%q", got)
	}
	detect := func() []model.NetworkProxyEndpoint { return []model.NetworkProxyEndpoint{{Host: "other"}} }
	if got := first.systemProxy.load(detect)[0].Host; got != "new" {
		t.Fatalf("invalidated result overwrote current proxy: %q", got)
	}
	if got := other.systemProxy.load(detect)[0].Host; got != "other" {
		t.Fatalf("proxy leaked between registries: %q", got)
	}
}
