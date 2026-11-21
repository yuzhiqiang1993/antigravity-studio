package proxy

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestOfficialReactive413StripsHistoricalUserInlineMediaOnly(t *testing.T) {
	largeB64Old := strings.Repeat("A", 8192)
	largeB64Model := strings.Repeat("M", 8192)
	largeB64Latest := strings.Repeat("Z", 8192)

	var attempts atomic.Int32
	var secondAttemptBody string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		raw, _ := io.ReadAll(r.Body)
		bodyStr := string(raw)
		if n == 1 {
			if !strings.Contains(bodyStr, largeB64Old) {
				t.Errorf("first attempt unexpectedly modified body before 413")
			}
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			_, _ = io.WriteString(w, `{"error":{"code":413,"message":"Request Entity Too Large"}}`)
			return
		}
		secondAttemptBody = bodyStr
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"response":{"candidates":[{"content":{"role":"model","parts":[{"text":"recovered"}]}}]}}`)
	}))
	defer upstream.Close()
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)

	srv := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
	srv.httpClient = upstream.Client()

	reqBody := fmt.Sprintf(`{
		"model":"claude-sonnet-4",
		"request":{
			"contents":[
				{"role":"user","parts":[{"text":"step 1"},{"inlineData":{"mimeType":"image/png","data":%q}}]},
				{"role":"model","parts":[{"text":"thinking","thought":true,"thoughtSignature":"sig-keep-123"},{"inlineData":{"mimeType":"image/png","data":%q}}]},
				{"role":"user","parts":[{"text":"latest turn"},{"inlineData":{"mimeType":"image/png","data":%q}}]}
			]
		}
	}`, largeB64Old, largeB64Model, largeB64Latest)

	req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(reqBody))
	req.Header.Set("Authorization", "Bearer primary-token")
	recorder := httptest.NewRecorder()
	srv.handleOfficialRequest(recorder, req)

	respBytes := recorder.Body.String()
	if recorder.Code != http.StatusOK || !strings.Contains(respBytes, "recovered") {
		t.Fatalf("status=%d body=%s", recorder.Code, respBytes)
	}
	if got := attempts.Load(); got != 2 {
		t.Fatalf("attempts = %d, want 2", got)
	}
	// 1. 早期 user 轮次的大体积 inlineData 已被剥离并替换为文本说明
	if strings.Contains(secondAttemptBody, largeB64Old) {
		t.Fatalf("historical user inlineData was not stripped on 413 retry")
	}
	if !strings.Contains(secondAttemptBody, "Historical inline media (image/png) omitted") {
		t.Fatalf("omission placeholder missing in retry body: %s", secondAttemptBody)
	}
	// 2. model 轮次的 thoughtSignature 与 inlineData 严禁被改动
	if !strings.Contains(secondAttemptBody, "sig-keep-123") || !strings.Contains(secondAttemptBody, largeB64Model) {
		t.Fatalf("model turn was altered during 413 strip")
	}
	// 3. 最新 user 轮次的 inlineData 保持完好
	if !strings.Contains(secondAttemptBody, largeB64Latest) {
		t.Fatalf("latest user turn inlineData was unexpectedly stripped")
	}
}

func TestOfficial429TriggersQuotaRefreshAndPreflightWaitsForTransientThaw(t *testing.T) {
	srv := newOfficialRecoverySandbox(t, model.StrategyResetFirst)
	if err := srv.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// 将 backup 设为 0% 耗尽，仅 primary 拥有 62% 健康配额
	snapBackup, _ := srv.accountStore.GetQuotaSnapshot("backup")
	for gi := range snapBackup.Groups {
		for bi := range snapBackup.Groups[gi].Buckets {
			snapBackup.Groups[gi].Buckets[bi].RemainingFraction = 0
			snapBackup.Groups[gi].Buckets[bi].Percentage = 0
			snapBackup.Groups[gi].Buckets[bi].IsExhausted = true
		}
	}
	for mi := range snapBackup.Models {
		snapBackup.Models[mi].RemainingFraction = 0
		snapBackup.Models[mi].Percentage = 0
		snapBackup.Models[mi].IsExhausted = true
	}
	if err := srv.accountStore.SaveQuotaSnapshot("backup", snapBackup); err != nil {
		t.Fatal(err)
	}

	var refreshedAccount atomic.Value
	srv.SetQuotaRefreshTrigger(func(accountID string, _ time.Time) {
		refreshedAccount.Store(accountID)
	})

	// 1. 首次请求收到上游 429 时，自动触发对应账号的配额刷新回调
	srv.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusTooManyRequests,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"error":{"code":429,"message":"Resource has been exhausted (e.g. check quota)."}}`)),
			Request:    r,
		}, nil
	})}
	resp1 := runOfficialRecoveryRequest(t, srv, "/v1internal:generateContent", "primary-token")
	if resp1.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d, want 429", resp1.Code)
	}
	if got, _ := refreshedAccount.Load().(string); got != "primary" {
		t.Fatalf("429 quota refresh triggered for %q, want primary", got)
	}

	// 2. 当有额度的 primary 仅处于短暂瞬时冷却（300ms）时，新请求预检应等待解冻后正常执行成功，而不是直接抛 429
	srv.accountPool.MarkCooldown("primary", 300*time.Millisecond, "claude")
	srv.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"candidates":[]}`)),
			Request:    r,
		}, nil
	})}
	resp2 := runOfficialRecoveryRequest(t, srv, "/v1internal:generateContent", "primary-token")
	if resp2.Code != http.StatusOK {
		t.Fatalf("expected request to succeed after short transient cooldown thaw, got status=%d body=%s", resp2.Code, resp2.Body.String())
	}
}

func TestOfficialPipeline_FailoverSwitchCap(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	paths := store.NewAppDataPaths(root)
	config, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := config.Update(func(c *model.AppConfig) error {
		c.AccountPoolRelayConfig.Enabled = true
		c.AccountPoolRelayConfig.Strategy = model.StrategyFailoverRelay
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{"acc-1", "acc-2", "acc-3", "acc-4", "acc-5", "acc-6"}
	var list []model.AccountInfo
	for i, id := range ids {
		list = append(list, model.AccountInfo{
			ID: id, IsActive: i == 0, Status: model.AccountStatusActive,
			AddedAt: int64(i + 1),
			Profile: model.AccountProfile{Email: id + "@example.invalid"},
			Tokens:  model.OAuthTokens{AccessToken: id + "-token", RefreshToken: id + "-refresh", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()},
		})
	}
	if err := accounts.SaveAccounts(list); err != nil {
		t.Fatal(err)
	}
	for i, id := range ids {
		resetAt := time.Now().Add(time.Duration(i+1) * time.Hour).Unix()
		if err := accounts.SaveQuotaSnapshot(id, model.AccountQuotaSnapshot{
			AccountID: id, FetchedAt: time.Now().UnixMilli(),
			Groups: []model.QuotaGroup{{ID: "claude", Family: "claude", Buckets: []model.ModelQuotaInfo{
				{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.8},
				{ID: "claude-w", Window: model.QuotaWindowWeekly, RemainingFraction: 0.8, ResetTimeEpochSeconds: &resetAt},
			}}},
			Models: []model.ModelQuotaInfo{{ID: "claude-sonnet-4", RemainingFraction: 0.8}},
		}); err != nil {
			t.Fatal(err)
		}
	}

	accountPool := pool.NewAccountPool(accounts, pool.WithConfigStore(config), pool.WithStrategy(model.StrategyFailoverRelay))
	srv := NewServer(config, accounts, nil, accountPool, nil, nil)

	var seenTokens []string
	srv.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		seenTokens = append(seenTokens, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		return &http.Response{
			StatusCode: http.StatusTooManyRequests,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"error":{"code":429,"details":[{"reason":"QUOTA_EXHAUSTED"}]}}`)),
			Request:    r,
		}, nil
	})}

	resp := runOfficialRecoveryRequest(t, srv, "/v1internal:generateContent", "acc-1-token")
	if resp.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d, want 429", resp.Code)
	}
	// 初始账号 + 最多 maxOfficialFailoverSwitches (3) 次跨号切换 = 4 个不同账号
	if len(seenTokens) != maxOfficialFailoverSwitches+1 {
		t.Fatalf("failover attempted %d accounts (%v), want %d", len(seenTokens), seenTokens, maxOfficialFailoverSwitches+1)
	}
}

func TestOfficialPipeline_HighContextRateLimitedMicroWaitPreservesCache(t *testing.T) {
	srv := newOfficialRecoverySandbox(t, model.StrategyStickySession)
	var seenTokens []string
	srv.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		seenTokens = append(seenTokens, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if len(seenTokens) == 1 {
			h := make(http.Header)
			h.Set("Retry-After", "1")
			return &http.Response{
				StatusCode: http.StatusTooManyRequests,
				Header:     h,
				Body:       io.NopCloser(strings.NewReader(`{"error":{"code":429,"message":"Rate limit exceeded, retry in 50ms","details":[{"reason":"RATE_LIMIT_EXCEEDED","retryDelay":"0.05s"}]}}`)),
				Request:    r,
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"candidates":[]}`)),
			Request:    r,
		}, nil
	})}

	largePrompt := strings.Repeat("context ", 5000) // > 32768 chars
	body := fmt.Sprintf(`{"model":"claude-sonnet-4","session_id":"sticky-cache-sess","contents":[{"role":"user","parts":[{"text":%q}]}]}`, largePrompt)
	req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer primary-token")
	rec := httptest.NewRecorder()
	srv.handleOfficialRequest(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s, want 200", rec.Code, rec.Body.String())
	}
	if len(seenTokens) != 2 || seenTokens[0] != "primary-token" || seenTokens[1] != "primary-token" {
		t.Fatalf("expected micro-wait retry on same primary account to preserve prompt cache, got tokens=%v", seenTokens)
	}
}
