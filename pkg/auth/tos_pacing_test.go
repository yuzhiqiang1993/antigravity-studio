package auth

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func fixtureUserAgent() string { return network.CloudCodeUserAgent("2.34.0", "hub") }

func TestMain(m *testing.M) {
	wakeTargetDelayFn = nil
	wakeAccountJitterFn = nil
	wakeCandidateRetryDelayFn = nil
	claudeRoundDelayFn = nil
	claudeAccountJitterFn = nil
	batchImportJitterFn = nil
	os.Exit(m.Run())
}

func TestClaudeScreeningRiskRequiresForbiddenStatus(t *testing.T) {
	for _, tc := range []struct {
		err  error
		trip bool
	}{
		{errors.New("proxy failed while reporting HTTP 403"), false},
		{fmt.Errorf("probe: %w", &network.HTTPStatusError{StatusCode: http.StatusForbidden, Cause: errors.New("refused")}), true},
		{&network.CloudCodeProjectHTTPError{StatusCode: http.StatusForbidden}, true},
	} {
		acc := model.AccountInfo{ID: "fixture"}
		svc := NewClaudeScreeningService(ClaudeScreeningDeps{
			ClientRegistry:    network.NewRegistry(),
			UserAgentProvider: fixtureUserAgent,
			ScreenAccount: func(context.Context, model.AccountInfo, []ClaudeModelOption, int, func(int, int, string)) error {
				return tc.err
			},
		})
		svc.PrepareScreening([]model.AccountInfo{acc}, 1, 1)
		breaker := newBatchRiskBreaker()
		for range batchRiskTripThreshold {
			svc.screenOneWithBreaker(t.Context(), svc.runID, acc, []ClaudeModelOption{{ID: "claude"}}, 1, 1, breaker, "test")
		}
		if (breaker.TrippedReason("test") != "") != tc.trip {
			t.Fatalf("unexpected breaker result for %v", tc.err)
		}
	}
}

func TestClaudeScreeningOnlyCommitsModelEvidence(t *testing.T) {
	t.Setenv(network.EnvCloudCodeURL, "https://screening.invalid")
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   model.ProviderStatus
	}{
		{"project 429", 429, "", model.ProviderStatusUntested},
		{"missing credentials", 0, "", model.ProviderStatusUntested},
		{"expired credentials", 0, "", model.ProviderStatusUntested},
		{"refresh 429", 0, "", model.ProviderStatusUntested},
		{"no UA", 0, "", model.ProviderStatusUntested},
		{"transport", 0, "", model.ProviderStatusUntested},
		{"model 401", 401, "", model.ProviderStatusUntested},
		{"generic 403", 403, `{"error":{"message":"project disabled"}}`, model.ProviderStatusUntested},
		{"model 503", 503, "", model.ProviderStatusUntested},
		{"invalid response", 200, `{}`, model.ProviderStatusUntested},
		{"partial SSE", 200, `data: {"response":{"candidates":[{"content":{"parts":[{"text":"partial"}]}}]}}` + "\n\nevent: error\ndata: {}\n\n", model.ProviderStatusUntested},
		{"empty finish reason", 200, `{"candidates":[{"finishReason":null}]}`, model.ProviderStatusUntested},
		{"temporary model limit", 429, "", model.ProviderStatusRateLimited},
		{"model denial", 403, `{"error":{"message":"model not allowed"}}`, model.ProviderStatusRestricted},
		{"model success", 200, `{"candidates":[{"content":{"parts":[{"text":"ok"}]}}]}`, model.ProviderStatusAvailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			acc := model.AccountInfo{ID: tc.name, CloudCodeProjectID: "fixture", Tokens: model.OAuthTokens{AccessToken: "fixture"}}
			persisted := model.ProviderStatusAvailable
			if tc.want == model.ProviderStatusAvailable {
				persisted = model.ProviderStatusRestricted
			}
			singleWrites, batchWrites, calls := 0, 0, 0
			svc := NewClaudeScreeningService(ClaudeScreeningDeps{
				ClientRegistry:    network.NewRegistry(),
				UserAgentProvider: fixtureUserAgent,
				UpdateClaudeStatus: func(id string, status model.ProviderStatus) error {
					if id != acc.ID {
						t.Fatalf("unexpected account %q", id)
					}
					singleWrites++
					persisted = status
					return nil
				},
				UpdateClaudeStatuses: func(updates map[string]model.ProviderStatus) error {
					if len(updates) != 1 || updates[acc.ID] != tc.want {
						t.Fatalf("unexpected batch: %v", updates)
					}
					batchWrites++
					return nil
				},
			})
			wantCalls := 1
			switch tc.name {
			case "project 429":
				acc.CloudCodeProjectID = ""
			case "missing credentials":
				acc.Tokens.AccessToken = ""
				wantCalls = 0
			case "expired credentials":
				acc.Tokens.ExpiryTimestamp = time.Now().Add(-time.Hour).Unix()
				wantCalls = 0
			case "refresh 429":
				acc.Tokens = model.OAuthTokens{RefreshToken: "fixture"}
				wantCalls = 0
				svc.deps.RefreshAccessToken = func(context.Context, string) (string, int64, error) { return "", 0, errors.New("HTTP 429") }
			case "no UA":
				svc.deps.UserAgentProvider = nil
				wantCalls = 0
			case "temporary model limit":
				wantCalls = 1 + claudeRateLimitRetries
			}
			t.Cleanup(svc.deps.ClientRegistry.Close)
			svc.deps.ClientRegistry.GlobalAPIClient().Transport = refreshContextTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if (tc.name == "project 429") != strings.HasSuffix(r.URL.Path, "loadCodeAssist") {
					t.Fatalf("unexpected stage: %s", r.URL.Path)
				}
				if tc.name == "transport" {
					return nil, io.ErrUnexpectedEOF
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})
			svc.PrepareScreening([]model.AccountInfo{acc}, 1, 1)
			run := func(t *testing.T) {
				svc.screenOneWithBreaker(t.Context(), svc.runID, acc, []ClaudeModelOption{{DisplayName: "Claude", CandidateIDs: []string{"claude"}}}, 1, 1, nil, "")
			}
			if tc.want == model.ProviderStatusRateLimited {
				synctest.Test(t, run) // 真实执行原有限流分支，退避只推进虚拟时间。
			} else {
				run(t)
			}
			st := svc.GetProgress().States[acc.ID]
			if calls != wantCalls || st.AssignedStatus != tc.want || st.IsRateLimited != (tc.want == model.ProviderStatusRateLimited) || (st.Status == ClaudeScreeningSuccess) != (tc.want == model.ProviderStatusAvailable) {
				t.Fatalf("calls=%d want %d; operation=%+v", calls, wantCalls, st)
			}
			n, err := svc.ApplyScreeningResults()
			wantWrites, wantPersisted := 0, model.ProviderStatusAvailable
			if tc.want == model.ProviderStatusRestricted || tc.want == model.ProviderStatusAvailable {
				wantWrites, wantPersisted = 1, tc.want
			}
			if err != nil || n != wantWrites || singleWrites != wantWrites || batchWrites != wantWrites || persisted != wantPersisted {
				t.Fatalf("single=%d batch=%d applied=%d err=%v qualification=%s", singleWrites, batchWrites, n, err, persisted)
			}
		})
	}
}

func TestAuthStrictUAAndMissingProjectGuards(t *testing.T) {
	t.Run("wake and oauth reject empty user-agent without spoofing", func(t *testing.T) {
		_, wakeErr := WakeAccountWithCandidatesContext(
			context.Background(),
			&model.AccountInfo{ID: "acc-no-ua", CloudCodeProjectID: "proj-1"},
			"tok",
			[]string{"gemini-3-flash"},
			"hi",
			network.NewRegistry(), nil,
		)
		if !errors.Is(wakeErr, network.ErrCloudCodeUserAgentUnavailable) {
			t.Fatalf("expected wake ErrCloudCodeUserAgentUnavailable, got %v", wakeErr)
		}

		mgr := &OAuthFlowManager{clientRegistry: network.NewRegistry(), tokenURL: "https://oauth.invalid/token"}
		_, _, oauthErr := mgr.RefreshAccessTokenContext(context.Background(), "rt-1", nil, nil)
		if !errors.Is(oauthErr, network.ErrCloudCodeUserAgentUnavailable) {
			t.Fatalf("expected oauth ErrCloudCodeUserAgentUnavailable, got %v", oauthErr)
		}
	})

	t.Run("wake and screening reject missing cloudaicompanionProject and avoid fake RESTRICTED", func(t *testing.T) {
		var streamCalls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "loadCodeAssist") {
				_, _ = io.WriteString(w, `{}`)
				return
			}
			streamCalls.Add(1)
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"ok\"}]},\"finishReason\":\"STOP\"}]}}\n\n")
		}))
		defer srv.Close()
		t.Setenv(network.EnvCloudCodeURL, srv.URL)

		_, wakeErr := WakeAccountWithCandidatesContext(
			WithWakeUserAgentProvider(context.Background(), fixtureUserAgent),
			&model.AccountInfo{ID: "acc-no-proj"},
			"tok",
			[]string{"gemini-3-flash"},
			"hi",
			network.NewRegistry(), nil,
		)
		if !errors.Is(wakeErr, network.ErrMissingCloudCodeProjectID) {
			t.Fatalf("expected wake ErrMissingCloudCodeProjectID, got %v", wakeErr)
		}

		svc := NewClaudeScreeningService(ClaudeScreeningDeps{ClientRegistry: network.NewRegistry(), UserAgentProvider: fixtureUserAgent})
		acc := model.AccountInfo{
			ID:     "acc-screen-no-proj",
			Tokens: model.OAuthTokens{AccessToken: "tok", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()},
		}
		svc.PrepareScreening([]model.AccountInfo{acc}, 1, 1)
		svc.screenOneWithBreaker(context.Background(), svc.runID, acc, []ClaudeModelOption{{ID: "claude-sonnet", DisplayName: "Claude Sonnet", CandidateIDs: []string{"claude-sonnet"}}}, 1, 1, nil, "")
		st := svc.GetProgress().States[acc.ID]
		if st.Status != ClaudeScreeningFailed || st.AssignedStatus != model.ProviderStatusUntested {
			t.Fatalf("missing project must keep UNTESTED instead of RESTRICTED: %+v", st)
		}
		if streamCalls.Load() != 0 {
			t.Fatalf("streamGenerateContent must not be called without real project, got %d", streamCalls.Load())
		}
	})

	t.Run("wake targets execute serially and runner fixes millisecond expiry check", func(t *testing.T) {
		paths := store.NewAppDataPaths(t.TempDir())
		accStore, err := store.NewAccountStore(paths)
		if err != nil {
			t.Fatal(err)
		}
		// 已过期的毫秒级时间戳必须被识别为过期并触发续期，而非误当成未来 50000 年有效。
		expiredMillis := time.Now().Add(-time.Hour).UnixMilli()
		acc := model.AccountInfo{
			ID:      "acc-ms-expiry",
			Profile: model.AccountProfile{Email: "ms@example.com", Tier: model.TierPro},
			Tokens:  model.OAuthTokens{AccessToken: "stale-tok", RefreshToken: "rt", ExpiryTimestamp: expiredMillis},
		}
		if err := accStore.SaveAccount(acc); err != nil {
			t.Fatal(err)
		}
		_ = accStore.SaveQuotaSnapshot(acc.ID, model.AccountQuotaSnapshot{
			AccountID: acc.ID,
			Models:    []model.ModelQuotaInfo{{ID: "gemini-3-flash"}, {ID: "claude-sonnet"}},
		})

		refreshed := 0
		runner := NewAccountWakeRunner(nil,
			accStore,
			network.NewRegistry(),
			func(context.Context, string) (string, int64, error) {
				refreshed++
				return "fresh-tok", 0, nil
			},
			func() []model.OfficialCatalogModel {
				return []model.OfficialCatalogModel{
					{CatalogModelID: "gemini-3-flash", Roles: []string{"agent"}},
					{CatalogModelID: "claude-sonnet", Roles: []string{"agent"}},
				}
			},
			nil,
			nil,
		)
		var maxInFlight atomic.Int32
		var inFlight atomic.Int32
		var seenTokens []string
		runner.wake = func(_ context.Context, a *model.AccountInfo, tok string, candidates []string, _ string, _ *network.Registry, write network.ProjectIDWriter) (*AccountWakeResult, error) {
			cur := inFlight.Add(1)
			defer inFlight.Add(-1)
			if cur > maxInFlight.Load() {
				maxInFlight.Store(cur)
			}
			seenTokens = append(seenTokens, tok)
			if err := write(*a, "proj-persisted-from-wake"); err != nil {
				return nil, err
			}
			a.CloudCodeProjectID = "proj-persisted-from-wake"
			return &AccountWakeResult{
				AccountID:       a.ID,
				ModelID:         candidates[0],
				ExecutedModelID: candidates[0],
				Success:         true,
				ResponseText:    "ok",
			}, nil
		}

		res, err := runner.WakeSingle(context.Background(), acc.ID, []model.AccountWakeTarget{
			model.AccountWakeTargetGemini,
			model.AccountWakeTargetClaude,
		}, "hi")
		if err != nil {
			t.Fatalf("WakeSingle failed: %v", err)
		}
		if maxInFlight.Load() != 1 || res.Status != model.AccountWakeStatusSuccess {
			t.Fatalf("expected serial target execution (maxInFlight=%d), status=%s", maxInFlight.Load(), res.Status)
		}
		if refreshed != 1 || len(seenTokens) != 2 || seenTokens[0] != "fresh-tok" {
			t.Fatalf("expected expired millis token refresh once -> fresh-tok, got refreshed=%d tokens=%v", refreshed, seenTokens)
		}
		if got, err := accStore.GetCloudCodeProjectID(acc); err != nil || got != "proj-persisted-from-wake" {
			t.Fatalf("persisted CloudCodeProjectID = %q, want proj-persisted-from-wake", got)
		}
	})

	t.Run("batch import caps concurrency at 2 and isolates connections", func(t *testing.T) {
		var active, maxConcurrent atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cur := active.Add(1)
			defer active.Add(-1)
			for {
				prev := maxConcurrent.Load()
				if cur <= prev || maxConcurrent.CompareAndSwap(prev, cur) {
					break
				}
			}
			time.Sleep(15 * time.Millisecond)
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/token":
				_, _ = w.Write([]byte(`{"access_token":"at","expires_in":3600}`))
			case "/userinfo":
				_, _ = w.Write([]byte(`{"email":"u@example.com"}`))
			}
		}))
		defer srv.Close()

		reg := network.NewRegistry()
		mgr := &OAuthFlowManager{
			clientRegistry:    network.NewRegistry(),
			userAgentProvider: fixtureUserAgent,
			tokenURL:          srv.URL + "/token",
			userInfoURL:       srv.URL + "/userinfo",
		}
		mgr.SetClientRegistry(reg)

		entries := make([]RefreshTokenEntry, 5)
		for i := range entries {
			entries[i] = RefreshTokenEntry{Token: "rt-" + string(rune('a'+i))}
		}
		res, err := mgr.ImportBatchEntriesContext(context.Background(), entries, 6)
		if err != nil || res.SuccessCount != 5 {
			t.Fatalf("ImportBatchEntries failed: err=%v res=%+v", err, res)
		}
		if maxConcurrent.Load() > 2 {
			t.Fatalf("expected batch import concurrency <= 2, got %d", maxConcurrent.Load())
		}
	})

	t.Run("wake and screening skip suspended accounts by default and halt on fatal ToS", func(t *testing.T) {
		suspendedMsg := "TOS_VIOLATION: service has been disabled in this account"
		accStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
		if err != nil {
			t.Fatal(err)
		}
		accounts := []model.AccountInfo{
			{ID: "ok1", Profile: model.AccountProfile{Email: "ok1@example.com"}, Tokens: model.OAuthTokens{AccessToken: "t1", RefreshToken: "r1", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}},
			{ID: "ok2", Profile: model.AccountProfile{Email: "ok2@example.com"}, Tokens: model.OAuthTokens{AccessToken: "t2", RefreshToken: "r2", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}},
			{ID: "ok3", Profile: model.AccountProfile{Email: "ok3@example.com"}, Tokens: model.OAuthTokens{AccessToken: "t3", RefreshToken: "r3", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}},
			{ID: "sus", Status: model.AccountStatusError, LastErrorMessage: &suspendedMsg, Profile: model.AccountProfile{Email: "sus@example.com"}, Tokens: model.OAuthTokens{AccessToken: "ts", RefreshToken: "rs", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}},
		}
		if err := accStore.SaveAccounts(accounts); err != nil {
			t.Fatal(err)
		}
		for _, a := range accounts {
			_ = accStore.SaveQuotaSnapshot(a.ID, model.AccountQuotaSnapshot{AccountID: a.ID, Models: []model.ModelQuotaInfo{{ID: "gemini-3-flash"}}})
		}

		var wakeActive, wakeMax atomic.Int32
		wakeContexts := make(chan context.Context, len(accounts))
		runner := NewAccountWakeRunner(nil, accStore, network.NewRegistry(), nil, func() []model.OfficialCatalogModel {
			return []model.OfficialCatalogModel{{CatalogModelID: "gemini-3-flash", Roles: []string{"agent"}}}
		}, nil, nil)
		runner.wake = func(ctx context.Context, a *model.AccountInfo, _ string, cands []string, _ string, _ *network.Registry, _ network.ProjectIDWriter) (*AccountWakeResult, error) {
			wakeContexts <- ctx
			cur := wakeActive.Add(1)
			defer wakeActive.Add(-1)
			for {
				prev := wakeMax.Load()
				if cur <= prev || wakeMax.CompareAndSwap(prev, cur) {
					break
				}
			}
			time.Sleep(15 * time.Millisecond)
			return &AccountWakeResult{AccountID: a.ID, ModelID: cands[0], ExecutedModelID: cands[0], Success: true, ResponseText: "ok"}, nil
		}
		prep := runner.Prepare(accounts)
		if prep.States["sus"].IsSelected || prep.TotalCount != 3 {
			t.Fatalf("expected suspended account unselected by default, got prep=%+v", prep)
		}
		finished := make(chan struct{})
		runner.onProgress = func(progress model.AccountWakeProgress) {
			if !progress.IsRunning {
				close(finished)
			}
		}
		if err := runner.Start(t.Context(), model.AccountWakeRequest{Concurrency: 8, Targets: []model.AccountWakeTarget{model.AccountWakeTargetGemini}}); err != nil {
			t.Fatal(err)
		}
		select {
		case <-finished:
		case <-time.After(5 * time.Second):
			t.Fatal("batch wake did not finish")
		}
		close(wakeContexts)
		if len(wakeContexts) != prep.TotalCount {
			t.Fatalf("expected %d wakes, got %d", prep.TotalCount, len(wakeContexts))
		}
		for ctx := range wakeContexts {
			if ctx.Err() == nil {
				t.Error("completed batch wake retained a live task context")
			}
		}
		if wakeMax.Load() > 2 {
			t.Fatalf("expected wake batch concurrency <= 2, got %d", wakeMax.Load())
		}

		// 验证 Claude 批量筛查默认跳过封禁账号，且探测命中 TOS_VIOLATION 立即中止后续轮次并标记封禁
		var probeHits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			probeHits.Add(1)
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"error":{"code":403,"message":"This service has been disabled in this account for violation of Terms of Service.","details":[{"reason":"TOS_VIOLATION"}]}}`)
		}))
		defer srv.Close()
		t.Setenv(network.EnvCloudCodeURL, srv.URL)

		var markedSuspended string
		screenSvc := NewClaudeScreeningService(ClaudeScreeningDeps{
			ClientRegistry:    network.NewRegistry(),
			UserAgentProvider: fixtureUserAgent,
			MarkAccountSuspended: func(id, reason string) error {
				markedSuspended = id + ":" + reason
				return nil
			},
		})
		accToTest := model.AccountInfo{ID: "live-tos", CloudCodeProjectID: "proj-1", Tokens: model.OAuthTokens{AccessToken: "tok", RefreshToken: "rt", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}}
		screenSvc.PrepareScreening([]model.AccountInfo{accToTest, accounts[3]}, 3, 2)
		if screenSvc.GetProgress().States["sus"].IsSelected {
			t.Fatal("expected suspended account unselected in Claude screening")
		}
		screenSvc.screenOneWithBreaker(context.Background(), screenSvc.runID, accToTest, []ClaudeModelOption{
			{ID: "claude-sonnet-4", DisplayName: "Sonnet", CandidateIDs: []string{"claude-sonnet-4", "claude-sonnet-fallback"}},
			{ID: "claude-opus-4", DisplayName: "Opus", CandidateIDs: []string{"claude-opus-4"}},
		}, 3, 6, nil, "")
		if probeHits.Load() != 1 {
			t.Fatalf("expected immediate stop on fatal ToS after 1 probe, got %d", probeHits.Load())
		}
		if !strings.HasPrefix(markedSuspended, "live-tos:") {
			t.Fatalf("expected MarkAccountSuspended callback, got %q", markedSuspended)
		}
	})
}

func TestBatchRiskBreakerTripsPerRouteAndRespectsRetryAfter(t *testing.T) {
	if got := parseRetryAfterDuration("7", 3*time.Second); got != 7*time.Second {
		t.Fatalf("parseRetryAfterDuration(7) = %v, want 7s", got)
	}
	if got := parseRetryAfterDuration("120", 3*time.Second); got != 30*time.Second {
		t.Fatalf("parseRetryAfterDuration(120) should clamp to 30s, got %v", got)
	}

	origAccountJitter := claudeAccountJitterFn
	origRoundDelay := claudeRoundDelayFn
	claudeAccountJitterFn = nil
	claudeRoundDelayFn = nil
	t.Cleanup(func() {
		claudeAccountJitterFn = origAccountJitter
		claudeRoundDelayFn = origRoundDelay
	})

	var calls atomic.Int32
	var isolatedHit atomic.Bool
	svc := NewClaudeScreeningService(ClaudeScreeningDeps{
		ClientRegistry:    network.NewRegistry(),
		UserAgentProvider: fixtureUserAgent,
		ScreenAccount: func(_ context.Context, acc model.AccountInfo, _ []ClaudeModelOption, _ int, _ func(int, int, string)) error {
			calls.Add(1)
			if acc.ID == "iso-1" {
				isolatedHit.Store(true)
				return nil
			}
			return errClaudeAccountSuspended
		},
	})
	accounts := []model.AccountInfo{
		{ID: "g1", Profile: model.AccountProfile{Email: "g1@example.com"}, Tokens: model.OAuthTokens{RefreshToken: "r1"}},
		{ID: "g2", Profile: model.AccountProfile{Email: "g2@example.com"}, Tokens: model.OAuthTokens{RefreshToken: "r2"}},
		{ID: "g3", Profile: model.AccountProfile{Email: "g3@example.com"}, Tokens: model.OAuthTokens{RefreshToken: "r3"}},
		{ID: "g4", Profile: model.AccountProfile{Email: "g4@example.com"}, Tokens: model.OAuthTokens{RefreshToken: "r4"}},
		{ID: "g5", Profile: model.AccountProfile{Email: "g5@example.com"}, Tokens: model.OAuthTokens{RefreshToken: "r5"}},
		{
			ID: "iso-1", Profile: model.AccountProfile{Email: "iso@example.com"}, Tokens: model.OAuthTokens{RefreshToken: "r6"},
			ProxyConfig: &model.AccountProxyConfig{Enabled: true, Host: "127.0.0.1", Port: 10808, Protocol: "socks5"},
		},
	}
	models := []ClaudeModelOption{{ID: "claude-sonnet-4", DisplayName: "Sonnet", CandidateIDs: []string{"claude-sonnet-4"}}}
	svc.PrepareScreening(accounts, 1, 1)
	if err := svc.StartScreening(context.Background(), accounts, ScreeningOptions{Models: models, Rounds: 1, Concurrency: 1}); err != nil {
		t.Fatal(err)
	}
	for svc.GetProgress().IsRunning {
		time.Sleep(5 * time.Millisecond)
	}
	if !isolatedHit.Load() {
		t.Fatal("expected account on separate proxy route not to be blocked by global route breaker")
	}
	if calls.Load() != 4 { // 3 global failures trigger breaker + 1 isolated proxy success
		t.Fatalf("expected 4 total screened accounts (2 global accounts skipped by breaker), got %d", calls.Load())
	}
	prog := svc.GetProgress()
	var pausedCount, failedCount int
	for _, id := range []string{"g1", "g2", "g3", "g4", "g5"} {
		st := prog.States[id]
		if st.Status == ClaudeScreeningPending && strings.Contains(st.Message, "已自动暂停") {
			pausedCount++
		} else if st.Status == ClaudeScreeningFailed {
			failedCount++
		}
	}
	if pausedCount != 2 || failedCount != 3 {
		t.Fatalf("expected 3 failed and 2 paused global accounts, got failed=%d paused=%d states=%+v", failedCount, pausedCount, prog.States)
	}
}

func TestScreeningRestartIgnoresPreviousRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		accounts := []model.AccountInfo{{ID: "a", Tokens: model.OAuthTokens{RefreshToken: "fixture"}}}
		opts := ScreeningOptions{Models: []ClaudeModelOption{{ID: "claude", DisplayName: "Claude"}}, Rounds: 1, Concurrency: 1}
		first, second := make(chan struct{}), make(chan struct{})
		var contexts []context.Context
		var events []ClaudeScreeningProgress
		var statuses []model.ProviderStatus
		svc := NewClaudeScreeningService(ClaudeScreeningDeps{
			ClientRegistry:    network.NewRegistry(),
			UserAgentProvider: fixtureUserAgent,
			ScreenAccount: func(ctx context.Context, _ model.AccountInfo, _ []ClaudeModelOption, _ int, report func(int, int, string)) error {
				contexts = append(contexts, ctx)
				if len(contexts) == 1 {
					<-first
					report(1, 1, "late")
					return ctx.Err()
				}
				report(1, 1, "current")
				<-second
				return nil
			},
			OnProgress:         func(snapshot ClaudeScreeningProgress) { events = append(events, snapshot) },
			UpdateClaudeStatus: func(_ string, status model.ProviderStatus) error { statuses = append(statuses, status); return nil },
		})
		start := func() {
			t.Helper()
			if err := svc.StartScreening(t.Context(), accounts, opts); err != nil {
				t.Fatal(err)
			}
			synctest.Wait()
		}
		svc.PrepareScreening(accounts, 1, 1)
		start()
		svc.StopScreening()
		start()
		prev := len(events)
		close(first)
		synctest.Wait()
		if got := svc.GetProgress(); !got.IsRunning || got.States["a"].Message != "current" || len(events) != prev {
			t.Errorf("old progress overwrote current run: %+v, events=%d", got, len(events)-prev)
		}
		close(second)
		synctest.Wait()
		last := events[len(events)-1]
		if last.IsRunning || last.FinishedCount != 1 || last.SuccessCount != 1 || len(statuses) != 1 || statuses[0] != model.ProviderStatusAvailable {
			t.Errorf("terminal progress missing: %+v statuses=%v", last, statuses)
		}
		if len(contexts) != 2 || contexts[0].Err() == nil || contexts[1].Err() == nil {
			t.Error("screening retained run contexts")
		}
	})
}
