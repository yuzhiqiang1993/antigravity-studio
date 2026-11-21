package quota

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

type quotaEventRecorder struct {
	mu     sync.Mutex
	events []model.QuotaUpdateEvent
}

type quotaRoundTripFunc func(*http.Request) (*http.Response, error)

func (f quotaRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func (r *quotaEventRecorder) EmitQuotaUpdated(event model.QuotaUpdateEvent) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, event)
}

func (r *quotaEventRecorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.events)
}

func TestQuotaPoller_RefreshCommitCancelAndDeduplicate(t *testing.T) {
	var calls atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	var startedOnce, releaseOnce sync.Once

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if calls.Add(1) == 1 {
			startedOnce.Do(func() { close(started) })
			<-release
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.URL.Path {
		case "/v1internal:loadCodeAssist":
			_, _ = w.Write([]byte(`{}`))
		case "/v1internal:retrieveUserQuotaSummary":
			_, _ = w.Write([]byte(`{"groups":[{"displayName":"Gemini","buckets":[{"bucketId":"gemini-5h","remainingFraction":0.5},{"bucketId":"gemini-weekly","remainingFraction":0.75,"resetTime":"2030-01-02T03:04:05Z"}]}]}`))
		case "/v1internal:fetchAvailableModels":
			_, _ = w.Write([]byte(`{"models":{"gemini-2.5-pro":{"quotaInfo":{"remainingFraction":0.5}}}}`))
		default:
			http.NotFound(w, req)
		}
	}))
	defer server.Close()
	defer releaseOnce.Do(func() { close(release) })
	t.Setenv(network.EnvCloudCodeURL, server.URL)

	paths := store.NewAppDataPaths(t.TempDir())
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("new account store: %v", err)
	}
	recorder := &quotaEventRecorder{}
	refresher := NewRefresher(NewFetcher(nil, nil), accountStore, recorder)
	poller := NewQuotaPollerWithRefresher(refresher, accountStore, nil, nil)
	account := model.AccountInfo{
		ID:      "account-1",
		Profile: model.AccountProfile{Email: "account-1@example.com"},
		Tokens:  model.OAuthTokens{AccessToken: "token"},
	}

	if err := accountStore.SaveAccounts([]model.AccountInfo{account}); err != nil {
		t.Fatal(err)
	}
	requestedAt := time.Now()
	done := make(chan struct{})
	go func() {
		poller.refreshBatch(context.Background(), []model.AccountInfo{account}, nil, 1)
		close(done)
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("quota refresh did not start")
	}

	poller.refreshBatch(context.Background(), []model.AccountInfo{account}, nil, 1)
	waitCtx, cancelWait := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancelWait()
	if _, err := refresher.RefreshAccount(waitCtx, account); err != context.DeadlineExceeded {
		t.Fatalf("manual waiter did not share the automatic request: %v", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("overlapping duplicate made %d requests, want 1 in-flight request", got)
	}

	releaseOnce.Do(func() { close(release) })
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("quota refresh did not finish")
	}

	snapshot, ok := accountStore.GetQuotaSnapshot(account.ID)
	if !ok || snapshot.AccountID != account.ID || snapshot.Email != account.Profile.Email || len(snapshot.Models) != 1 {
		t.Fatalf("committed snapshot = %+v, found=%v", snapshot, ok)
	}
	// 一次完整的配额刷新包含 3 个控制面请求：loadCodeAssist、retrieveUserQuotaSummary 与 fetchAvailableModels
	if got := calls.Load(); got != 3 {
		t.Fatalf("completed refresh made %d requests, want 3", got)
	}
	if got := recorder.count(); got != 1 {
		t.Fatalf("broadcast count = %d, want 1", got)
	}
	completed := refresher.completed[account.ID].finishedAt
	for _, interval := range []time.Duration{time.Minute, 10 * time.Minute} {
		if delay := refresher.NextRefreshDelay(account.ID, interval, completed.Add(interval-time.Nanosecond)); delay != time.Nanosecond {
			t.Fatalf("interval %s refreshed early: delay=%s", interval, delay)
		}
		if delay := refresher.NextRefreshDelay(account.ID, interval, completed.Add(interval)); delay != 0 {
			t.Fatalf("interval %s did not become due: delay=%s", interval, delay)
		}
	}
	if _, err := refresher.RefreshAccountSince(context.Background(), account, requestedAt); err != nil {
		t.Fatal(err)
	}
	if snapshot, err := refresher.RefreshAccountIfDue(context.Background(), account, time.Minute); snapshot != nil || err != nil || calls.Load() != 3 {
		t.Fatalf("completion was followed by a duplicate refresh: snapshot=%+v err=%v calls=%d", snapshot, err, calls.Load())
	}

	if err := os.Remove(paths.QuotasFile()); err != nil {
		t.Fatalf("remove quotas file: %v", err)
	}
	if err := os.Mkdir(paths.QuotasFile(), 0o700); err != nil {
		t.Fatalf("replace quotas file with directory: %v", err)
	}
	failedCommit := model.AccountInfo{
		ID:      "failed-commit",
		Profile: model.AccountProfile{Email: "failed-commit@example.com"},
		Tokens:  model.OAuthTokens{AccessToken: "token"},
	}
	if err := accountStore.SaveAccounts([]model.AccountInfo{account, failedCommit}); err != nil {
		t.Fatal(err)
	}
	poller.refreshBatch(context.Background(), []model.AccountInfo{failedCommit}, nil, 1)
	if _, ok := accountStore.GetQuotaSnapshot(failedCommit.ID); ok {
		t.Fatal("failed commit published an in-memory snapshot")
	}
	if got := recorder.count(); got != 1 {
		t.Fatalf("failed commit broadcast an event: count=%d", got)
	}

	beforeCancel := calls.Load()
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	poller.refreshBatch(cancelled, []model.AccountInfo{{ID: "cancelled"}}, nil, 1)
	if got := calls.Load(); got != beforeCancel {
		t.Fatalf("cancelled refresh made requests: before=%d after=%d", beforeCancel, got)
	}
	if _, ok := accountStore.GetQuotaSnapshot("cancelled"); ok {
		t.Fatal("cancelled refresh committed a snapshot")
	}
	if got := recorder.count(); got != 1 {
		t.Fatalf("cancelled refresh broadcast an event: count=%d", got)
	}
}

func TestQuotaPoller_StopAndRestartWaitForGeneration(t *testing.T) {
	var calls atomic.Int32
	started := make(chan int32, 32)
	cancelled := make(chan int32, 32)
	fetcher := NewFetcher(nil, nil)
	fetcher.httpClient.Transport = quotaRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		call := calls.Add(1)
		started <- call
		<-req.Context().Done()
		cancelled <- call
		return nil, req.Context().Err()
	})

	paths := store.NewAppDataPaths(t.TempDir())
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("new account store: %v", err)
	}
	accounts := make([]model.AccountInfo, 9)
	for i := range accounts {
		accounts[i] = model.AccountInfo{
			ID:     "account-" + string(rune('a'+i)),
			Tokens: model.OAuthTokens{AccessToken: "token"},
		}
	}
	if err := accountStore.SaveAccounts(accounts); err != nil {
		t.Fatalf("save accounts: %v", err)
	}
	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("new config store: %v", err)
	}
	if err := configStore.Update(func(config *model.AppConfig) error {
		config.QuotaActiveIntervalSeconds = 1
		config.QuotaBackgroundIntervalSeconds = 1
		return nil
	}); err != nil {
		t.Fatalf("configure poll intervals: %v", err)
	}
	poller := NewQuotaPoller(fetcher, accountStore, configStore, nil, nil)
	defer poller.Stop()

	waitFor := func(ch <-chan int32, count int, label string) {
		t.Helper()
		for i := 0; i < count; i++ {
			select {
			case <-ch:
			case <-time.After(3 * time.Second):
				t.Fatalf("timed out waiting for %s %d/%d", label, i+1, count)
			}
		}
	}

	poller.Start(context.Background())
	waitFor(started, 8, "first generation requests")

	restarted := make(chan struct{})
	go func() {
		poller.Restart(context.Background())
		close(restarted)
	}()
	select {
	case <-restarted:
	case <-time.After(3 * time.Second):
		t.Fatal("restart did not wait for the cancelled generation")
	}
	waitFor(cancelled, 8, "first generation cancellations")
	waitFor(started, 8, "second generation requests")

	stopped := make(chan struct{})
	go func() {
		poller.Stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("stop did not wait for the cancelled generation")
	}
	waitFor(cancelled, 8, "second generation cancellations")
	// 逐账号计时后，首轮未尝试的第九个账号可先于另外八个到期；它不是取消后的补刷。
	if got := calls.Load(); got < 16 || got > 17 {
		t.Fatalf("unexpected requests across two generations: calls=%d, want 16 or 17", got)
	}
}

func TestQuotaPoller_LowQuotaActiveAccountUsesShorterInterval(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("new account store: %v", err)
	}
	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("new config store: %v", err)
	}
	if err := configStore.Update(func(cfg *model.AppConfig) error {
		cfg.QuotaActiveIntervalSeconds = 60
		cfg.QuotaBackgroundIntervalSeconds = 1800
		cfg.AccountPoolRelayConfig.CandidateMinPercent = 5
		return nil
	}); err != nil {
		t.Fatalf("update config: %v", err)
	}

	activeAcc := model.AccountInfo{ID: "acc-active"}
	idleAcc := model.AccountInfo{ID: "acc-idle"}
	if err := accountStore.SaveAccounts([]model.AccountInfo{activeAcc, idleAcc}); err != nil {
		t.Fatalf("save accounts: %v", err)
	}
	poller := NewQuotaPoller(NewFetcher(nil, nil), accountStore, configStore, nil, func() []model.AccountInfo {
		return []model.AccountInfo{activeAcc}
	})

	cases := []struct {
		name           string
		snapshot       model.AccountQuotaSnapshot
		activeInterval int
		wantActiveSec  int
	}{
		{
			name: "healthy 5h keeps configured interval",
			snapshot: model.AccountQuotaSnapshot{
				AccountID: activeAcc.ID,
				Groups: []model.QuotaGroup{{
					ID:     "gemini",
					Family: "gemini",
					Buckets: []model.ModelQuotaInfo{
						{ID: "g-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.40},
						{ID: "g-w", Window: model.QuotaWindowWeekly, RemainingFraction: 0.10},
					},
				}},
			},
			activeInterval: 60,
			wantActiveSec:  60,
		},
		{
			name: "5h near threshold accelerates active refresh",
			snapshot: model.AccountQuotaSnapshot{
				AccountID: activeAcc.ID,
				Groups: []model.QuotaGroup{{
					ID:     "gemini",
					Family: "gemini",
					Buckets: []model.ModelQuotaInfo{
						{ID: "g-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.12},
					},
				}},
			},
			activeInterval: 60,
			wantActiveSec:  15,
		},
		{
			name: "independent argon weekly near threshold accelerates active refresh",
			snapshot: model.AccountQuotaSnapshot{
				AccountID: activeAcc.ID,
				Groups: []model.QuotaGroup{{
					ID:     model.QuotaGroupGeminiArgon,
					Family: "gemini",
					Buckets: []model.ModelQuotaInfo{
						{ID: "argon-w", Window: model.QuotaWindowWeekly, RemainingFraction: 0.10},
					},
				}},
			},
			activeInterval: 60,
			wantActiveSec:  15,
		},
		{
			name: "exhausted 5h does not accelerate",
			snapshot: model.AccountQuotaSnapshot{
				AccountID: activeAcc.ID,
				Groups: []model.QuotaGroup{{
					ID:     "gemini",
					Family: "gemini",
					Buckets: []model.ModelQuotaInfo{
						{ID: "g-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0, IsExhausted: true},
					},
				}},
			},
			activeInterval: 60,
			wantActiveSec:  60,
		},
		{
			name: "shorter user interval is preserved",
			snapshot: model.AccountQuotaSnapshot{
				AccountID: activeAcc.ID,
				Groups: []model.QuotaGroup{{
					ID:     "gemini",
					Family: "gemini",
					Buckets: []model.ModelQuotaInfo{
						{ID: "g-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.08},
					},
				}},
			},
			activeInterval: 10,
			wantActiveSec:  10,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := configStore.Update(func(cfg *model.AppConfig) error {
				cfg.QuotaActiveIntervalSeconds = tc.activeInterval
				return nil
			}); err != nil {
				t.Fatalf("update active interval: %v", err)
			}
			idleSnap := tc.snapshot
			idleSnap.AccountID = idleAcc.ID
			if err := accountStore.SaveQuotaSnapshot(activeAcc.ID, tc.snapshot); err != nil {
				t.Fatalf("save active snapshot: %v", err)
			}
			if err := accountStore.SaveQuotaSnapshot(idleAcc.ID, idleSnap); err != nil {
				t.Fatalf("save idle snapshot: %v", err)
			}
			if got := poller.RefreshState(activeAcc.ID).IntervalSeconds; got != tc.wantActiveSec {
				t.Fatalf("active interval = %ds, want %ds", got, tc.wantActiveSec)
			}
			if got := poller.RefreshState(idleAcc.ID).IntervalSeconds; got != 1800 {
				t.Fatalf("idle interval = %ds, want 1800s", got)
			}
		})
	}
}

func TestQuotaPoller_BackgroundJitterAndConcurrencyCap(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("new account store: %v", err)
	}
	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("new config store: %v", err)
	}
	if err := configStore.Update(func(cfg *model.AppConfig) error {
		cfg.QuotaActiveIntervalSeconds = 60
		cfg.QuotaBackgroundIntervalSeconds = 1800
		return nil
	}); err != nil {
		t.Fatalf("update config: %v", err)
	}

	var due []model.AccountInfo
	for i := 0; i < 20; i++ {
		due = append(due, model.AccountInfo{ID: "bg-" + string(rune('a'+i))})
	}
	poller := NewQuotaPoller(NewFetcher(nil, nil), accountStore, configStore, nil, nil)
	cfg := configStore.Get()

	// 1. 非活跃后台账号应获得正抖动错峰，同时 RefreshState 对外仍保持精确基准值 1800s
	seenOffsets := make(map[time.Duration]bool)
	for _, acc := range due {
		eff := poller.effectivePollInterval(cfg, acc.ID, false)
		if eff < 1800*time.Second || eff >= 1920*time.Second {
			t.Fatalf("effectivePollInterval(%s) = %s, want in [1800s, 1920s)", acc.ID, eff)
		}
		seenOffsets[eff-1800*time.Second] = true
	}
	if len(seenOffsets) < 5 {
		t.Fatalf("expected diverse deterministic stagger offsets, got %d unique values", len(seenOffsets))
	}

	// 2. 纯后台批次并发限制不超过 maxBackgroundRefreshConcurrency (4)
	if got := poller.batchConcurrency(due, map[string]bool{}, cfg); got != maxBackgroundRefreshConcurrency {
		t.Fatalf("background batchConcurrency = %d, want %d", got, maxBackgroundRefreshConcurrency)
	}
	// 包含活跃账号时恢复动态并发度
	if got := poller.batchConcurrency(due, map[string]bool{due[0].ID: true}, cfg); got <= maxBackgroundRefreshConcurrency {
		t.Fatalf("active batchConcurrency = %d, want > %d", got, maxBackgroundRefreshConcurrency)
	}
}

func TestQuotaPoller_SkipsSuspendedAndRevokedAccounts(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("new account store: %v", err)
	}
	tosMsg := "This service has been disabled in this account for violation of Terms of Service. TOS_VIOLATION"
	transientMsg := "HTTP 502 bad gateway"
	accounts := []model.AccountInfo{
		{ID: "acc-tos", Status: model.AccountStatusError, LastErrorMessage: &tosMsg, Tokens: model.OAuthTokens{AccessToken: "tok"}},
		{ID: "acc-expired", Status: model.AccountStatusExpired, Tokens: model.OAuthTokens{AccessToken: "tok"}},
		{ID: "acc-transient", Status: model.AccountStatusActive, LastErrorMessage: &transientMsg, Tokens: model.OAuthTokens{AccessToken: "tok"}},
	}
	if err := accountStore.SaveAccounts(accounts); err != nil {
		t.Fatalf("save accounts: %v", err)
	}
	if err := accountStore.SaveQuotaSnapshot("acc-tos", model.AccountQuotaSnapshot{
		AccountID: "acc-tos", IsForbidden: true, ErrorMessage: &tosMsg, FetchedAt: 1000,
	}); err != nil {
		t.Fatalf("save tos snapshot: %v", err)
	}

	var requested []string
	var mu sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requested = append(requested, r.Header.Get("Authorization")+" "+r.URL.Path)
		mu.Unlock()
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			_, _ = w.Write([]byte(`{}`))
		case "/v1internal:retrieveUserQuotaSummary":
			_, _ = w.Write([]byte(`{"groups":[]}`))
		case "/v1internal:fetchAvailableModels":
			_, _ = w.Write([]byte(`{"models":{}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	t.Setenv(network.EnvCloudCodeURL, server.URL)

	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("new config store: %v", err)
	}
	poller := NewQuotaPoller(NewFetcher(nil, nil), accountStore, configStore, nil, nil)

	if got := poller.RefreshState("acc-tos").NextRefreshAt; got != 0 {
		t.Fatalf("ToS account NextRefreshAt = %d, want 0", got)
	}
	if got := poller.RefreshState("acc-expired").NextRefreshAt; got != 0 {
		t.Fatalf("expired account NextRefreshAt = %d, want 0", got)
	}

	var tasks sync.WaitGroup
	poller.checkAndTrigger(context.Background(), &tasks)
	tasks.Wait()

	mu.Lock()
	defer mu.Unlock()
	if len(requested) != 3 {
		t.Fatalf("expected only the active transient account (3 stages) to be polled, got %d calls: %v", len(requested), requested)
	}
}
