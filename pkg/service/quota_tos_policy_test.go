package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auxiliary"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/quota"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func sessionAttemptFixture(accID, modelID string, status int, body string) auxiliary.AuxiliaryTextAttempt {
	return auxiliary.AuxiliaryTextAttempt{
		Account:      &model.AccountInfo{ID: accID},
		ModelID:      modelID,
		StatusCode:   status,
		ResponseBody: []byte(body),
	}
}

type serviceRoundTripFunc func(*http.Request) (*http.Response, error)

func (f serviceRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestQuotaServiceRefreshAllDisablesInferenceProbeAndCapsConcurrency(t *testing.T) {

	var inFlight atomic.Int32
	var maxInFlight atomic.Int32
	var probeCalls atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := inFlight.Add(1)
		for {
			prev := maxInFlight.Load()
			if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
				break
			}
		}
		defer inFlight.Add(-1)

		w.Header().Set("Content-Type", "application/json")
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			_, _ = io.WriteString(w, `{"cloudaicompanionProject":"proj-`+token+`"}`)
		case "/v1internal:retrieveUserQuotaSummary":
			_, _ = io.WriteString(w, `{"groups":[{"displayName":"Gemini","buckets":[{"bucketId":"gemini-5h","remainingFraction":0.8,"resetTime":"2030-01-02T03:04:05Z"}]}]}`)
		case "/v1internal:fetchAvailableModels":
			time.Sleep(25 * time.Millisecond)
			_, _ = io.WriteString(w, `{"models":{"gemini-2.5-flash":{"quotaInfo":{"remainingFraction":0.8}}}}`)
		case "/v1internal:streamGenerateContent":
			probeCalls.Add(1)
			http.Error(w, "RefreshAll must never invoke inference probe", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv(network.EnvCloudCodeURL, server.URL)

	accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("new account store: %v", err)
	}
	suspendedMsg := "TOS_VIOLATION: account has been suspended"
	accounts := []model.AccountInfo{
		{ID: "h1", Profile: model.AccountProfile{Email: "h1@example.com"}, Tokens: model.OAuthTokens{AccessToken: "h1"}},
		{ID: "h2", Profile: model.AccountProfile{Email: "h2@example.com"}, Tokens: model.OAuthTokens{AccessToken: "h2"}},
		{ID: "h3", Profile: model.AccountProfile{Email: "h3@example.com"}, Tokens: model.OAuthTokens{AccessToken: "h3"}},
		{ID: "h4", Profile: model.AccountProfile{Email: "h4@example.com"}, Tokens: model.OAuthTokens{AccessToken: "h4"}},
		{ID: "s1", Status: model.AccountStatusError, LastErrorMessage: &suspendedMsg, Profile: model.AccountProfile{Email: "s1@example.com"}, Tokens: model.OAuthTokens{AccessToken: "s1"}},
		{ID: "s2", Status: model.AccountStatusActive, Profile: model.AccountProfile{Email: "s2@example.com"}, Tokens: model.OAuthTokens{AccessToken: "s2"}},
	}
	if err := accountStore.SaveAccounts(accounts); err != nil {
		t.Fatalf("save accounts: %v", err)
	}
	if err := accountStore.SaveQuotaSnapshot("s2", model.AccountQuotaSnapshot{AccountID: "s2", IsForbidden: true}); err != nil {
		t.Fatalf("save forbidden snapshot: %v", err)
	}

	fetcher := quota.NewFetcher(nil, nil, fixtureQuotaUserAgent)
	fetcher.SetProjectIDResolvedCallback(accountStore.UpdateCloudCodeProjectID)
	svc := NewQuotaService(fetcher, accountStore, nil, nil, nil)

	results, err := svc.RefreshAll(context.Background())
	if err != nil {
		t.Fatalf("RefreshAll: %v", err)
	}
	if len(results) != len(accounts) {
		t.Fatalf("RefreshAll results len = %d, want %d", len(results), len(accounts))
	}
	for _, acc := range accounts {
		res, ok := results[acc.ID]
		if !ok {
			t.Fatalf("account %s missing RefreshAll result", acc.ID)
		}
		if acc.ID == "s1" || acc.ID == "s2" {
			if !res.Skipped || res.Success {
				t.Fatalf("suspended/forbidden account %s should be skipped in RefreshAll, got %+v", acc.ID, res)
			}
			continue
		}
		if !res.Success || res.Skipped {
			t.Fatalf("account %s RefreshAll failed: %+v", acc.ID, res)
		}
		if gotProj, err := accountStore.GetCloudCodeProjectID(acc); err != nil || gotProj != "proj-"+acc.ID {
			t.Fatalf("account %s CloudCodeProjectID = %q, want proj-%s", acc.ID, gotProj, acc.ID)
		}
	}
	if probeCalls.Load() != 0 {
		t.Fatalf("RefreshAll must not send streamGenerateContent probe, got %d calls", probeCalls.Load())
	}
	if maxInFlight.Load() > 2 {
		t.Fatalf("RefreshAll concurrency = %d, want <= 2", maxInFlight.Load())
	}
}

func TestQuotaServiceRefreshAccountProbesOnlySuspendedAccounts(t *testing.T) {

	var probeTokens []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"cloudaicompanionProject":"proj-`+token+`"}`)
		case "/v1internal:retrieveUserQuotaSummary":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"groups":[{"displayName":"Gemini","buckets":[{"bucketId":"gemini-5h","remainingFraction":1,"resetTime":"2030-01-02T03:04:05Z"}]}]}`)
		case "/v1internal:fetchAvailableModels":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"models":{"gemini-2.5-flash":{"quotaInfo":{"remainingFraction":1}}}}`)
		case "/v1internal:streamGenerateContent":
			if r.URL.Query().Get("alt") != "sse" {
				t.Fatalf("expected ?alt=sse, got %q", r.URL.RawQuery)
			}
			var env struct {
				Project     string         `json:"project"`
				Model       string         `json:"model"`
				RequestID   string         `json:"requestId"`
				RequestType string         `json:"requestType"`
				UserAgent   string         `json:"userAgent"`
				Request     map[string]any `json:"request"`
			}
			if err := json.NewDecoder(r.Body).Decode(&env); err != nil {
				t.Fatalf("decode streamGenerateContent body: %v", err)
			}
			if env.Project != "proj-"+token || !strings.HasPrefix(env.RequestID, "agent/") || env.RequestType != "agent" || env.UserAgent == "" {
				t.Fatalf("incomplete official envelope: %+v", env)
			}
			if sessID, _ := env.Request["sessionId"].(string); strings.TrimSpace(sessID) == "" {
				t.Fatalf("missing request.sessionId in envelope: %+v", env.Request)
			}
			probeTokens = append(probeTokens, token)
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: {\"response\":{\"candidates\":[{\"finishReason\":\"STOP\",\"content\":{\"parts\":[{\"text\":\"ok\"}]}}]}}\n\n")
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv(network.EnvCloudCodeURL, server.URL)

	accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("new account store: %v", err)
	}
	suspendedMsg := "TOS_VIOLATION: account has been suspended"
	if err := accountStore.SaveAccounts([]model.AccountInfo{
		{ID: "healthy", Status: model.AccountStatusActive, Profile: model.AccountProfile{Email: "healthy@example.com"}, Tokens: model.OAuthTokens{AccessToken: "healthy"}},
		{ID: "suspended-status", Status: model.AccountStatusError, LastErrorMessage: &suspendedMsg, Profile: model.AccountProfile{Email: "suspended@example.com"}, Tokens: model.OAuthTokens{AccessToken: "suspended-status"}},
		{ID: "forbidden-snap", Status: model.AccountStatusActive, Profile: model.AccountProfile{Email: "forbidden@example.com"}, Tokens: model.OAuthTokens{AccessToken: "forbidden-snap"}},
	}); err != nil {
		t.Fatalf("save accounts: %v", err)
	}
	if err := accountStore.SaveQuotaSnapshot("forbidden-snap", model.AccountQuotaSnapshot{AccountID: "forbidden-snap", IsForbidden: true}); err != nil {
		t.Fatalf("save forbidden snapshot: %v", err)
	}

	eventBus := NewEventBus()
	var trayNotifications atomic.Int32
	unsub := eventBus.SubscribeTrayState(func() {
		trayNotifications.Add(1)
	})
	defer unsub()
	svc := NewQuotaService(quota.NewFetcher(nil, nil, fixtureQuotaUserAgent), accountStore, nil, nil, eventBus)

	beforeHealthy := trayNotifications.Load()
	resHealthy, err := svc.RefreshAccount(context.Background(), "healthy")
	if err != nil || !resHealthy.Success {
		t.Fatalf("healthy RefreshAccount failed: res=%+v err=%v", resHealthy, err)
	}
	healthyTrayDelta := trayNotifications.Load() - beforeHealthy
	if len(probeTokens) != 0 {
		t.Fatalf("healthy RefreshAccount must not probe inference, got %v", probeTokens)
	}

	beforeSusp := trayNotifications.Load()
	resSusp, err := svc.RefreshAccount(context.Background(), "suspended-status")
	if err != nil || !resSusp.Success || resSusp.IsForbidden {
		t.Fatalf("suspended-status RefreshAccount failed: res=%+v err=%v", resSusp, err)
	}
	suspTrayDelta := trayNotifications.Load() - beforeSusp
	recovered, _ := accountStore.GetAccount(context.Background(), "suspended-status")
	if recovered.Status != model.AccountStatusActive || recovered.LastErrorMessage != nil {
		t.Fatalf("suspended account was not restored to ACTIVE: status=%q err=%v", recovered.Status, recovered.LastErrorMessage)
	}
	if suspTrayDelta != healthyTrayDelta+1 {
		t.Fatalf("recovering suspended account tray events=%d, want %d (healthy=%d + 1 account_list_updated)", suspTrayDelta, healthyTrayDelta+1, healthyTrayDelta)
	}

	resForb, err := svc.RefreshAccount(context.Background(), "forbidden-snap")
	if err != nil || !resForb.Success || resForb.IsForbidden {
		t.Fatalf("forbidden-snap RefreshAccount failed: res=%+v err=%v", resForb, err)
	}
	if len(probeTokens) != 2 || probeTokens[0] != "suspended-status" || probeTokens[1] != "forbidden-snap" {
		t.Fatalf("expected inference probe strictly on suspended/forbidden accounts, got %v", probeTokens)
	}
}

func TestRestrictedSingleDuringQuotaBatchWaitsForOwnRecheck(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		accounts, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
		if err != nil {
			t.Fatal(err)
		}
		acc := model.AccountInfo{ID: "restricted", Profile: model.AccountProfile{Email: "restricted@example.test"}, Tokens: model.OAuthTokens{AccessToken: "fixture"}}
		if err := accounts.SaveAccount(acc); err != nil {
			t.Fatal(err)
		}
		if err := accounts.SaveQuotaSnapshot(acc.ID, model.AccountQuotaSnapshot{AccountID: acc.ID, IsForbidden: true}); err != nil {
			t.Fatal(err)
		}
		registry := network.NewRegistry()
		var loads, probes atomic.Int32
		release := make(chan struct{})
		registry.GlobalAPIClient().Transport = serviceRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			var body string
			switch req.URL.Path {
			case "/v1internal:loadCodeAssist":
				if loads.Add(1) == 1 {
					<-release
				}
				body = `{"cloudaicompanionProject":"fixture"}`
			case "/v1internal:retrieveUserQuotaSummary":
				body = `{"groups":[]}`
			case "/v1internal:fetchAvailableModels":
				body = `{"models":{"gemini-flash":{}}}`
			case "/v1internal:streamGenerateContent":
				probes.Add(1)
				body = `data: {"response":{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"ok"}]}}]}}` + "\n\n"
			default:
				return nil, errors.New("unexpected request: " + req.URL.Path)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
		})
		svc := NewQuotaService(quota.NewFetcher(nil, registry, fixtureQuotaUserAgent), accounts, nil, nil, nil)
		// 1. RefreshAll 跳过已确认封禁账号，零上游请求。
		batchResults, err := svc.RefreshAll(context.Background())
		if err != nil || !batchResults[acc.ID].Skipped || loads.Load() != 0 {
			t.Fatalf("RefreshAll should skip forbidden account without upstream calls: results=%+v err=%v loads=%d", batchResults, err, loads.Load())
		}
		// 2. 进行中的非探测刷新与并发显式解封复核仍保持同号串行且共享单次复核。
		go func() {
			snap, err := svc.RefreshAccountSince(context.Background(), acc.ID, time.Now().Add(-time.Minute))
			if err != nil || snap == nil || !snap.IsForbidden {
				t.Errorf("ordinary refresh result = %+v, err=%v", snap, err)
			}
		}()
		synctest.Wait()
		for range 2 {
			go func() {
				result, err := svc.RefreshAccount(context.Background(), acc.ID)
				if err != nil || result == nil || !result.Success || result.IsForbidden {
					t.Errorf("explicit recheck result = %+v, err=%v", result, err)
				}
			}()
		}
		synctest.Wait()
		if loads.Load() != 1 || probes.Load() != 0 {
			t.Errorf("same-account work ran in parallel: loads=%d probes=%d", loads.Load(), probes.Load())
		}
		close(release)
		synctest.Wait()
		if loads.Load() != 2 || probes.Load() != 1 {
			t.Errorf("expected one ordinary fetch and one shared recheck: loads=%d probes=%d", loads.Load(), probes.Load())
		}
	})
}

func TestClaudeScreeningWiringPersistsProjectIDAndUsesAccountProxy(t *testing.T) {
	isolateCloudCodeHosts(t)
	t.Cleanup(func() {
		auth.GetDefaultOAuthManager().SetClientRegistry(nil)
	})

	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accProxy := model.AccountInfo{
		ID:      "acc-claude-proxy",
		Status:  model.AccountStatusActive,
		Profile: model.AccountProfile{Email: "claude-proxy@example.com"},
		Tokens: model.OAuthTokens{
			RefreshToken:    "rt-claude-proxy",
			ExpiryTimestamp: time.Now().Add(-time.Minute).UnixMilli(),
		},
		ProxyConfig: &model.AccountProxyConfig{
			Enabled:  true,
			Protocol: model.OutboundProxyProtocolHTTP,
			Host:     "127.0.0.1",
			Port:     18888,
		},
	}
	if err := accStore.SaveAccount(accProxy); err != nil {
		t.Fatal(err)
	}

	svc := NewStudioService(cfgStore, accStore, nil, nil, nil, paths)
	t.Cleanup(func() { CloseStudioService(svc) })
	updateObservedHosts(svc, []model.HostDetailedStatus{fixtureInstalledApp()})
	if err := svc.SetOfficialCatalogAccount(accProxy.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.catalogProbe.ApplyRawCatalogForSource(`{"response":{"models":{"claude-sonnet-4":{"displayName":"Claude Sonnet 4"}}}}`, nil, officialCatalogSource(svc)); err != nil {
		t.Fatal(err)
	}

	var globalHits atomic.Int32
	svc.clientRegistry.GlobalAPIClient().Transport = serviceRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		globalHits.Add(1)
		return nil, errors.New("global client must not be used for account with dedicated proxy")
	})

	// 验证 Registry 为该账号分配的底层 Transport 真实绑定了账号专属代理地址
	accClient := svc.clientRegistry.GetAPIClient(&accProxy)
	baseTr, ok := accClient.Transport.(*http.Transport)
	if !ok || baseTr.Proxy == nil {
		t.Fatalf("expected dedicated *http.Transport with Proxy func for account, got %T", accClient.Transport)
	}
	testOAuthReq, _ := http.NewRequest(http.MethodPost, auth.GoogleTokenURL, nil)
	if proxyURL, pErr := baseTr.Proxy(testOAuthReq); pErr != nil || proxyURL == nil || proxyURL.String() != "http://127.0.0.1:18888" {
		t.Fatalf("account transport proxy = (%v, %v), want http://127.0.0.1:18888", proxyURL, pErr)
	}

	var oauthCalls atomic.Int32
	var seenProbeProject string
	localServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			oauthCalls.Add(1)
			_ = r.ParseForm()
			if r.Form.Get("refresh_token") != "rt-claude-proxy" {
				t.Errorf("unexpected refresh_token %q", r.Form.Get("refresh_token"))
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"access_token":"fresh-claude-tok","expires_in":3600}`)
		case "/v1internal:loadCodeAssist":
			if r.Header.Get("Authorization") != "Bearer fresh-claude-tok" {
				t.Errorf("loadCodeAssist auth = %q", r.Header.Get("Authorization"))
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"cloudaicompanionProject":"proj-claude-screened"}`)
		case "/v1internal:streamGenerateContent":
			var body struct {
				Project string `json:"project"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			seenProbeProject = body.Project
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"ok\"}]}}]}}\n\n")
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer localServer.Close()
	t.Setenv(network.EnvCloudCodeURL, localServer.URL)
	localURL, err := url.Parse(localServer.URL)
	if err != nil {
		t.Fatal(err)
	}
	directClient := localServer.Client()
	accClient.Transport = serviceRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() == auth.GoogleTokenURL {
			clone := req.Clone(req.Context())
			target := *req.URL
			target.Scheme, target.Host = localURL.Scheme, localURL.Host
			clone.URL, clone.Host = &target, ""
			return directClient.Transport.RoundTrip(clone)
		}
		if req.URL.Host != localURL.Host {
			return nil, errors.New("unexpected external host: " + req.URL.String())
		}
		return directClient.Transport.RoundTrip(req)
	})

	svc.PrepareClaudeScreening(1, 1)
	if err := svc.StartClaudeScreening([]string{"claude-sonnet-4"}, 1, 1); err != nil {
		t.Fatalf("StartClaudeScreening: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		prog := svc.GetClaudeScreeningProgress()
		if !prog.IsRunning && prog.FinishedCount == 1 {
			if prog.SuccessCount != 1 || prog.FailedCount != 0 {
				t.Fatalf("unexpected screening progress: %+v", prog)
			}
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if prog := svc.GetClaudeScreeningProgress(); prog.IsRunning || prog.SuccessCount != 1 {
		t.Fatalf("claude screening did not succeed cleanly: %+v", prog)
	}
	if globalHits.Load() != 0 {
		t.Fatalf("global HTTP client was hit %d times, expected 0", globalHits.Load())
	}
	if oauthCalls.Load() != 1 {
		t.Fatalf("expected 1 OAuth refresh call over account client, got %d", oauthCalls.Load())
	}
	if seenProbeProject != "proj-claude-screened" {
		t.Fatalf("probe project = %q, want proj-claude-screened", seenProbeProject)
	}
	if got, err := accStore.GetCloudCodeProjectID(accProxy); err != nil || got != "proj-claude-screened" {
		t.Fatalf("persisted CloudCodeProjectID = %q, want proj-claude-screened", got)
	}
}

func TestSingleQuotaRefreshBypassesBatchQueueAndOfficialModelTestSkipsSuspended(t *testing.T) {
	isolateCloudCodeHosts(t)
	blockedBatch := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if strings.HasPrefix(token, "slow-") {
			<-blockedBatch
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			_, _ = io.WriteString(w, `{"cloudaicompanionProject":"proj-`+token+`"}`)
		case "/v1internal:retrieveUserQuotaSummary":
			_, _ = io.WriteString(w, `{"groups":[{"displayName":"Gemini","buckets":[{"bucketId":"gemini-5h","remainingFraction":0.9,"resetTime":"2030-01-02T03:04:05Z"}]}]}`)
		case "/v1internal:fetchAvailableModels":
			_, _ = io.WriteString(w, `{"models":{"gemini-2.5-flash":{"quotaInfo":{"remainingFraction":0.9}}}}`)
		case "/v1internal:streamGenerateContent":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"ok\"}]},\"finishReason\":\"STOP\"}]}}\n\n")
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv(network.EnvCloudCodeURL, server.URL)

	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, _ := store.NewConfigStore(paths)
	accStore, _ := store.NewAccountStore(paths)
	suspendedMsg := "TOS_VIOLATION: account has been suspended"
	accounts := []model.AccountInfo{
		{ID: "b1", Status: model.AccountStatusError, LastErrorMessage: &suspendedMsg, Profile: model.AccountProfile{Email: "b1@example.com"}, Tokens: model.OAuthTokens{AccessToken: "slow-1"}},
		{ID: "b2", Profile: model.AccountProfile{Email: "b2@example.com"}, Tokens: model.OAuthTokens{AccessToken: "slow-2"}},
		{ID: "fast", Status: model.AccountStatusActive, Profile: model.AccountProfile{Email: "fast@example.com"}, Tokens: model.OAuthTokens{AccessToken: "fast"}},
	}
	if err := accStore.SaveAccounts(accounts); err != nil {
		t.Fatal(err)
	}

	svc := NewStudioService(cfgStore, accStore, nil, nil, nil, paths)
	t.Cleanup(func() { CloseStudioService(svc) })
	updateObservedHosts(svc, []model.HostDetailedStatus{fixtureInstalledApp()})

	batchDone := make(chan struct{})
	go func() {
		defer close(batchDone)
		_, _ = svc.quotaService.RefreshAll(context.Background())
	}()

	// 显式单刷 fast 不应被慢批次占满的 manualSlots 饿死
	singleCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// 发起受限单刷或显式单刷：对于尚未被慢槽位锁住的账号或受限复核应快速完成
	singleRes, err := svc.quotaService.RefreshAccount(singleCtx, "fast")
	if err != nil || singleRes == nil || !singleRes.Success {
		close(blockedBatch)
		t.Fatalf("explicit single refresh blocked or failed during batch: res=%+v err=%v", singleRes, err)
	}
	close(blockedBatch)
	<-batchDone

	// 官方模型连通性测试未指定账号时必须自动跳过排在首位的封禁号 b1，命中健康号并写回 ProjectID
	testRes, err := svc.TestModelConnection(model.TestModelRequest{ModelID: "gemini-2.5-flash"})
	if err != nil || testRes == nil || testRes.Status != "success" {
		t.Fatalf("TestModelConnection failed: res=%+v err=%v", testRes, err)
	}
	if gotProj, _ := accStore.GetCloudCodeProjectID(accounts[2]); gotProj != "proj-fast" {
		t.Fatalf("expected TestModelConnection to select healthy account 'fast' and persist proj-fast, got %q", gotProj)
	}

	// [P1-5] 辅助请求遇到普通单模型 403 PERMISSION_DENIED 时走模型级局部冷却，不升级为全账号 30 分钟冷却
	ap := pool.NewAccountPool(accStore)
	defer ap.Close()
	reportAuxiliaryUpstreamFeedback(
		&StudioService{accountPool: ap},
		sessionAttemptFixture("fast", "claude-opus-5-5", http.StatusForbidden, `{"error":{"status":"PERMISSION_DENIED","message":"You do not have access to this model"}}`),
	)
	ct := ap.GetCooldownTracker()
	if !ct.IsCoolingDown("fast", "model/claude-opus-5-5") || ct.IsCoolingDown("fast", "gemini") || ct.IsCoolingDown("fast", "claude") {
		t.Fatal("ordinary auxiliary 403 PERMISSION_DENIED must only cool down model/claude-opus-5-5, not the whole account")
	}
}
