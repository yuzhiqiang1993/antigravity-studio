package quota

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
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
			_, _ = w.Write([]byte(`{"cloudaicompanionProject":"test-project-1"}`))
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
	refresher := NewRefresher(NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent), accountStore, recorder)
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
		poller.refreshDueAccount(context.Background(), account.ID, false, time.Time{})
		close(done)
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("quota refresh did not start")
	}

	poller.refreshDueAccount(context.Background(), account.ID, false, time.Time{})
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
	toCancel := model.AccountInfo{ID: "cancelled", Tokens: model.OAuthTokens{AccessToken: "token"}}
	if err := accountStore.SaveAccounts([]model.AccountInfo{account, failedCommit, toCancel}); err != nil {
		t.Fatal(err)
	}
	poller.refreshDueAccount(context.Background(), failedCommit.ID, false, time.Time{})
	if _, ok := accountStore.GetQuotaSnapshot(failedCommit.ID); ok {
		t.Fatal("failed commit published an in-memory snapshot")
	}
	if got := recorder.count(); got != 1 {
		t.Fatalf("failed commit broadcast an event: count=%d", got)
	}

	beforeCancel := calls.Load()
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	poller.refreshDueAccount(cancelled, toCancel.ID, false, time.Time{})
	if got := calls.Load(); got != beforeCancel {
		t.Fatalf("cancelled refresh made requests: before=%d after=%d", beforeCancel, got)
	}
	if _, ok := accountStore.GetQuotaSnapshot(toCancel.ID); ok {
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
	fetcher := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent)
	fetcher.clientRegistry.GlobalAPIClient().Transport = quotaRoundTripFunc(func(req *http.Request) (*http.Response, error) {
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
	waitFor(started, 1, "first generation requests")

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
	waitFor(cancelled, 1, "first generation cancellations")
	waitFor(started, 1, "second generation requests")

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
	waitFor(cancelled, 1, "second generation cancellations")
	if got := calls.Load(); got != 2 {
		t.Fatalf("unexpected requests across two generations: calls=%d, want 2", got)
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
	poller := NewQuotaPoller(NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent), accountStore, configStore, nil, func() []model.AccountInfo {
		return []model.AccountInfo{activeAcc}
	})

	cases := []struct {
		name           string
		snapshot       model.AccountQuotaSnapshot
		activeInterval int
		relayDisabled  bool
		split          bool
		wantActiveSec  int
	}{
		{
			name: "weekly 14 percent is outside 2 percent threshold plus headroom",
			snapshot: model.AccountQuotaSnapshot{AccountID: activeAcc.ID, Models: []model.ModelQuotaInfo{
				{Window: model.QuotaWindowWeekly, RemainingFraction: 0.14},
			}},
			split: true, activeInterval: 60, wantActiveSec: 60,
		},
		{
			name: "5h 18 percent is near its 10 percent threshold",
			snapshot: model.AccountQuotaSnapshot{AccountID: activeAcc.ID, Models: []model.ModelQuotaInfo{
				{Window: model.QuotaWindowFiveHour, RemainingFraction: 0.18},
			}},
			split: true, activeInterval: 60, wantActiveSec: 45,
		},
		{
			name: "healthy 5h and weekly keep configured interval",
			snapshot: model.AccountQuotaSnapshot{
				AccountID: activeAcc.ID,
				Groups: []model.QuotaGroup{{
					ID:     "gemini",
					Family: "gemini",
					Buckets: []model.ModelQuotaInfo{
						{ID: "g-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.40},
						{ID: "g-w", Window: model.QuotaWindowWeekly, RemainingFraction: 0.40},
					},
				}},
			},
			activeInterval: 60,
			wantActiveSec:  60,
		},
		{
			name: "weekly near threshold accelerates active refresh",
			snapshot: model.AccountQuotaSnapshot{
				AccountID: activeAcc.ID,
				Groups: []model.QuotaGroup{{
					ID:     "gemini",
					Family: "gemini",
					Buckets: []model.ModelQuotaInfo{
						{ID: "g-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.98},
						{ID: "g-w", Window: model.QuotaWindowWeekly, RemainingFraction: 0.10},
					},
				}},
			},
			activeInterval: 60,
			wantActiveSec:  45,
		},
		{
			name: "disabled relay keeps the 15 minute interval even with low quota",
			snapshot: model.AccountQuotaSnapshot{
				AccountID: activeAcc.ID,
				Models: []model.ModelQuotaInfo{
					{Window: model.QuotaWindowWeekly, RemainingFraction: 0.10},
				},
			},
			activeInterval: 900,
			relayDisabled:  true,
			wantActiveSec:  900,
		},
		{
			name: "exhausted weekly does not accelerate",
			snapshot: model.AccountQuotaSnapshot{
				AccountID: activeAcc.ID,
				Groups: []model.QuotaGroup{{
					ID:     "gemini",
					Family: "gemini",
					Buckets: []model.ModelQuotaInfo{
						{ID: "g-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.98},
						{ID: "g-w", Window: model.QuotaWindowWeekly, RemainingFraction: 0, IsExhausted: true},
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
			wantActiveSec:  45,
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
				cfg.AccountPoolRelayConfig.Enabled = !tc.relayDisabled
				if tc.split {
					cfg.AccountPoolRelayConfig.SetQuotaThresholds(10, 2)
				} else {
					cfg.AccountPoolRelayConfig.SetQuotaThresholds(5, 5)
				}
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
	poller := NewQuotaPoller(NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent), accountStore, configStore, nil, nil)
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

	// 连续唤醒不能突破并发上限，等待期间失效的账号不应访问上游。
	synctest.Test(t, func(t *testing.T) {
		accounts := due[:8]
		poller := NewQuotaPoller(NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent), accountStore, configStore, nil, func() []model.AccountInfo {
			return accounts[:5]
		})
		for i := range accounts {
			accounts[i].Tokens.AccessToken = accounts[i].ID
		}
		if err := accountStore.SaveAccounts(accounts); err != nil {
			t.Fatal(err)
		}
		var started atomic.Int32
		release := make(chan struct{})
		unblock := sync.OnceFunc(func() { close(release) })
		defer poller.Stop()
		defer unblock()
		poller.refresher.fetcher.clientRegistry.GlobalAPIClient().Transport = quotaRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			started.Add(1)
			<-release
			return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader("{}"))}, nil
		})
		poller.Start(t.Context())
		for range 3 {
			poller.Wake()
			synctest.Wait()
			if started.Load() != 5 {
				t.Fatalf("started %d requests, want 4 active + 1 background", started.Load())
			}
		}
		if err := accountStore.MarkAccountStatus(accounts[4].ID, model.AccountStatusExpired, nil); err != nil {
			t.Fatal(err)
		}
		if err := accountStore.SaveQuotaSnapshot(accounts[7].ID, model.AccountQuotaSnapshot{AccountID: accounts[7].ID, IsForbidden: true}); err != nil {
			t.Fatal(err)
		}
		unblock()
		synctest.Wait()
		poller.Wake()
		time.Sleep(3*time.Second - time.Millisecond)
		synctest.Wait()
		if started.Load() != 5 {
			t.Fatal("background refresh started before the minimum gap")
		}
		// 在错峰即将结束时再次唤醒，不能把下一次刷新继续往后推。
		time.Sleep(5 * time.Second)
		poller.Wake()
		time.Sleep(time.Millisecond)
		synctest.Wait()
		if started.Load() != 6 || poller.RefreshState(accounts[6].ID).LastAttemptAt == 0 {
			t.Fatal("next eligible background account did not run within 8 seconds")
		}
		time.Sleep(9 * time.Second)
		synctest.Wait()
		if started.Load() != 6 {
			t.Fatalf("queued restricted accounts reached upstream (%d requests)", started.Load())
		}
	})
}

func TestQuotaPoller_IdleOptOutDuringStagger(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	config, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	list := []model.AccountInfo{
		{ID: "first", Tokens: model.OAuthTokens{AccessToken: "first"}},
		{ID: "next", Tokens: model.OAuthTokens{AccessToken: "next"}},
		{ID: "idle", Tokens: model.OAuthTokens{AccessToken: "idle"}},
	}
	if err := accounts.SaveAccounts(list); err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		clients := network.NewRegistry()
		defer clients.Close()
		var calls []string
		clients.GlobalAPIClient().Transport = quotaRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			calls = append(calls, req.Header.Get("Authorization"))
			return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader("{}"))}, nil
		})
		var active []model.AccountInfo
		poller := NewQuotaPoller(NewFetcher(nil, nil, clients, fixtureUserAgent), accounts, config, nil, func() []model.AccountInfo { return active })
		poller.Start(t.Context())
		defer poller.Stop()
		poller.Wake()
		synctest.Wait()
		if len(calls) != 1 || calls[0] != "Bearer first" {
			t.Fatalf("missing preference should allow idle polling, got %v", calls)
		}
		if err := config.Update(func(cfg *model.AppConfig) error {
			cfg.QuotaBackgroundAutoRefreshEnabled = new(false)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		active = list[1:2]
		poller.Wake()
		synctest.Wait()
		if len(calls) != 2 || calls[1] != "Bearer next" {
			t.Fatalf("active account blocked by idle cooldown: %v", calls)
		}
		states := poller.RefreshStates()
		if !states["next"].AutoRefreshEnabled || states["next"].NextRefreshAt == 0 || states["idle"].AutoRefreshEnabled || states["idle"].NextRefreshAt != 0 {
			t.Fatalf("unexpected schedules after idle opt-out: %+v", states)
		}
		active = nil
		poller.Wake()
		time.Sleep(time.Minute)
		synctest.Wait()
		if len(calls) != 2 || poller.RefreshState("next").NextRefreshAt != 0 {
			t.Fatalf("idle polling continued after opt-out: %v", calls)
		}
		_, _ = poller.refresher.RefreshAccount(t.Context(), list[2])
		if len(calls) != 3 || calls[2] != "Bearer idle" {
			t.Fatalf("manual refresh was blocked: %v", calls)
		}
		if err := config.Update(func(cfg *model.AppConfig) error {
			cfg.QuotaAutoRefreshEnabled = false
			cfg.QuotaBackgroundAutoRefreshEnabled = new(true)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		active = list[1:2]
		poller.Wake()
		synctest.Wait()
		if len(calls) != 3 || poller.RefreshState("next").AutoRefreshEnabled || poller.RefreshState("first").AutoRefreshEnabled {
			t.Fatal("master switch did not stop both schedules")
		}
	})
}

func TestQuotaPoller_CatalogBackfillAfterScheduledAndManualRefresh(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		accounts, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
		if err != nil {
			t.Fatal(err)
		}
		var list []model.AccountInfo
		for _, id := range []string{"scheduled", "manual", "queued", "promoted"} {
			list = append(list, model.AccountInfo{ID: id, Tokens: model.OAuthTokens{AccessToken: id}})
		}
		if err := accounts.SaveAccounts(list); err != nil {
			t.Fatal(err)
		}
		for _, acc := range list[1:] {
			if err := accounts.SaveQuotaSnapshot(acc.ID, model.AccountQuotaSnapshot{AccountID: acc.ID, FetchedAt: time.Now().Add(-10 * time.Second).UnixMilli()}); err != nil {
				t.Fatal(err)
			}
		}
		clients := network.NewRegistry()
		defer clients.Close()
		calls := make(chan string, 8)
		clients.GlobalAPIClient().Transport = quotaRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			calls <- strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ")
			return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader("{}"))}, nil
		})
		var active []model.AccountInfo
		poller := NewQuotaPoller(NewFetcher(nil, nil, clients, fixtureUserAgent), accounts, nil, nil, func() []model.AccountInfo { return active })
		poller.Start(t.Context())
		defer poller.Stop()
		poller.Wake()
		synctest.Wait()
		deadline := poller.nextBackgroundAt
		poller.QueueCatalogRefresh([]string{"manual", "queued", "promoted"}, time.Now().Add(-2*time.Second))
		synctest.Wait()
		if len(calls) != 1 || <-calls != "scheduled" || !deadline.After(time.Now()) {
			t.Fatal("catalog backfill did not respect the scheduled refresh gap")
		}
		active = list[3:]
		poller.Wake()
		synctest.Wait()
		_, _ = poller.refresher.RefreshAccount(t.Context(), list[1])
		if len(calls) != 2 || <-calls != "promoted" || <-calls != "manual" {
			t.Fatal("active or manual refresh blocked by the idle queue")
		}
		time.Sleep(time.Until(deadline))
		synctest.Wait()
		if len(calls) != 1 || <-calls != "queued" {
			t.Fatal("deduplicated manual request consumed a second idle gap")
		}
	})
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
		{ID: "acc-disabled", Disabled: true, Status: model.AccountStatusActive, Tokens: model.OAuthTokens{AccessToken: "disabled"}},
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
			_, _ = w.Write([]byte(`{"cloudaicompanionProject":"test-project-1"}`))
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
	poller := NewQuotaPoller(NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent), accountStore, configStore, nil, nil)

	if state := poller.RefreshState("acc-disabled"); state.AutoRefreshEnabled || state.NextRefreshAt != 0 {
		t.Fatalf("disabled account still scheduled: %+v", state)
	}
	if poller.refreshDueAccount(context.Background(), "acc-disabled", false, time.Now()) {
		t.Fatal("queued catalog refresh ran after disabling account")
	}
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

func TestBackgroundPollReusesCachedProjectAndFallsBackOn404(t *testing.T) {
	var loadCalls, summaryCalls, modelsCalls atomic.Int32
	var forceStale404 atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			loadCalls.Add(1)
			_, _ = w.Write([]byte(`{"cloudaicompanionProject":"proj-fresh","currentTier":{"id":"free-tier"},"paidTier":{"id":"g1-pro-tier","name":"Google AI Pro"}}`))
		case "/v1internal:retrieveUserQuotaSummary":
			summaryCalls.Add(1)
			_, _ = w.Write([]byte(`{"groups":[]}`))
		case "/v1internal:fetchAvailableModels":
			modelsCalls.Add(1)
			if forceStale404.Load() {
				forceStale404.Store(false)
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"error":{"code":404,"message":"project not found"}}`))
				return
			}
			_, _ = w.Write([]byte(`{"models":{"gemini-2.5-flash":{"displayName":"Gemini 2.5 Flash"}}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	t.Setenv(network.EnvCloudCodeURL, server.URL)

	fetcher := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent)
	credits := 120.5
	tierName := "Google AI Pro"
	existing := &model.AccountQuotaSnapshot{
		AccountID:     "acc-1",
		FetchedAt:     time.Now().Add(-30 * time.Minute).UnixMilli(),
		Tier:          model.TierPro,
		IsPro:         true,
		CurrentTierID: "free-tier",
		PaidTierID:    "g1-pro-tier",
		PaidTierName:  "Google AI Pro",
		TierName:      &tierName,
		AICredits:     &credits,
	}
	acc := model.AccountInfo{
		ID:                 "acc-1",
		CloudCodeProjectID: "proj-cached",
		Profile:            model.AccountProfile{Email: "pro@example.com", Tier: model.TierPro},
		Tokens:             model.OAuthTokens{AccessToken: "tok"},
	}

	// 1. 后台轮询命中近期有效缓存时应跳过 loadCodeAssist，并完整继承 Pro 层级与 AI 积分。
	snap, err := fetcher.FetchAccountQuotaContext(WithBackgroundTierReuse(context.Background(), existing), acc)
	if err != nil {
		t.Fatalf("cached background fetch failed: %v", err)
	}
	if loadCalls.Load() != 0 || summaryCalls.Load() != 1 || modelsCalls.Load() != 1 {
		t.Fatalf("expected 0 loadCodeAssist / 1 summary / 1 models, got %d/%d/%d", loadCalls.Load(), summaryCalls.Load(), modelsCalls.Load())
	}
	if !snap.IsPro || snap.Tier != model.TierPro || snap.PaidTierID != "g1-pro-tier" || snap.AICredits == nil || *snap.AICredits != 120.5 {
		t.Fatalf("cached tier metadata lost: %+v", snap)
	}

	// 2. 跳过阶段 1 后若下游报 404，应自动回退补跑 loadCodeAssist 并成功返回。
	forceStale404.Store(true)
	snap2, err := fetcher.FetchAccountQuotaContext(WithBackgroundTierReuse(context.Background(), existing), acc)
	if err != nil || snap2 == nil || !snap2.IsPro {
		t.Fatalf("fallback fetch failed: snap=%+v err=%v", snap2, err)
	}
	if loadCalls.Load() != 1 {
		t.Fatalf("expected 1 fallback loadCodeAssist call after 404, got %d", loadCalls.Load())
	}
}

func TestQuotaPollerIdleDetectorScalesBackgroundInterval(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := configStore.Update(func(cfg *model.AppConfig) error {
		cfg.QuotaActiveIntervalSeconds = 60
		cfg.QuotaBackgroundIntervalSeconds = 1800
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	var idle atomic.Bool
	poller := NewQuotaPoller(NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent), accountStore, configStore, nil, nil)
	poller.SetIdleDetector(idle.Load)

	cfg := configStore.Get()
	if got := poller.accountInterval(cfg, "acc-1", false); got != 30*time.Minute {
		t.Fatalf("normal background interval = %v, want 30m", got)
	}
	idle.Store(true)
	if got := poller.accountInterval(cfg, "acc-1", false); got != 2*time.Hour {
		t.Fatalf("idle background interval = %v, want 2h", got)
	}
	if got := poller.accountInterval(cfg, "acc-1", true); got != 60*time.Second {
		t.Fatalf("active interval must not be throttled when idle, got %v", got)
	}
	idle.Store(false)
	if got := poller.accountInterval(cfg, "acc-1", false); got != 30*time.Minute {
		t.Fatalf("restored background interval = %v, want 30m", got)
	}
}

func TestQuotaPoller_StopWithConcurrentIdleDetectorNoDeadlock(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	acc := model.AccountInfo{
		ID:     "acc-idle-stop",
		Status: model.AccountStatusActive,
		Tokens: model.OAuthTokens{AccessToken: "tok", RefreshToken: "ref"},
	}
	if err := accountStore.SaveAccounts([]model.AccountInfo{acc}); err != nil {
		t.Fatal(err)
	}

	inDetector := make(chan struct{})
	releaseDetector := make(chan struct{})
	var enteredOnce sync.Once
	poller := NewQuotaPoller(NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent), accountStore, configStore, nil, nil)
	poller.SetIdleDetector(func() bool {
		enteredOnce.Do(func() { close(inDetector) })
		<-releaseDetector
		return true
	})

	poller.Start(context.Background())
	<-inDetector

	stopped := make(chan struct{})
	go func() {
		poller.Stop()
		close(stopped)
	}()

	// 给 Stop 充分机会先进入锁阶段，再释放 idleDetector，确认不会形成双锁互等死锁。
	time.Sleep(20 * time.Millisecond)
	close(releaseDetector)

	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("QuotaPoller.Stop deadlocked with concurrent idleDetector")
	}
}
