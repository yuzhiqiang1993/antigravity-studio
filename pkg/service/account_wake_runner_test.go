package service

import (
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestAccountWakeRunner_SelectionAndStopState(t *testing.T) {
	accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	accounts := []model.AccountInfo{
		{
			ID:      "a",
			Profile: model.AccountProfile{Email: "a@example.com"},
			Tokens:  model.OAuthTokens{RefreshToken: "rt-a"},
		},
		{
			ID:      "b",
			Profile: model.AccountProfile{Email: "b@example.com"},
			Tokens:  model.OAuthTokens{RefreshToken: "rt-b"},
		},
	}
	if err := accountStore.SaveAccounts(accounts); err != nil {
		t.Fatal(err)
	}
	accounts = accountStore.GetAccounts()

	runner := newAccountWakeRunner(accountStore, nil, nil, nil, nil)
	prepared := runner.Prepare(accounts)
	if prepared.TotalCount != 2 || !prepared.States["a"].IsSelected || !prepared.States["b"].IsSelected {
		t.Fatalf("unexpected prepared state: %+v", prepared)
	}

	selected := runner.SetSelected([]string{"a"}, false)
	if selected.TotalCount != 1 || selected.States["a"].IsSelected || !selected.States["b"].IsSelected {
		t.Fatalf("unexpected selection state: %+v", selected)
	}

	allSelected := runner.SetSelected(nil, true)
	if allSelected.TotalCount != 2 || !allSelected.States["a"].IsSelected || !allSelected.States["b"].IsSelected {
		t.Fatalf("unexpected select-all state: %+v", allSelected)
	}

	stopped := runner.Stop()
	if stopped.IsRunning {
		t.Fatalf("expected stopped progress, got %+v", stopped)
	}
}

func TestAccountWakeRunner_AppliesResultsAndPersistsProviderStatus(t *testing.T) {
	accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	accounts := []model.AccountInfo{
		{
			ID:      "gemini-ok",
			Profile: model.AccountProfile{Email: "gemini-ok@example.com"},
			Tokens:  model.OAuthTokens{AccessToken: "at-1"},
		},
		{
			ID:           "rate-limited",
			Profile:      model.AccountProfile{Email: "rate-limited@example.com"},
			Tokens:       model.OAuthTokens{AccessToken: "at-2"},
			GeminiStatus: model.ProviderStatusAvailable,
		},
		{
			ID:           "restricted",
			Profile:      model.AccountProfile{Email: "restricted@example.com"},
			Tokens:       model.OAuthTokens{AccessToken: "at-3"},
			ClaudeStatus: model.ProviderStatusUntested,
		},
	}
	if err := accountStore.SaveAccounts(accounts); err != nil {
		t.Fatal(err)
	}
	accounts = accountStore.GetAccounts()

	var wg sync.WaitGroup
	wg.Add(6)
	runner := newAccountWakeRunner(accountStore, nil, nil, nil, nil)
	runner.wake = func(
		account *model.AccountInfo,
		_ string,
		targetModel string,
		_ string,
		_ *network.Registry,
	) (*auth.AccountWakeResult, error) {
		defer wg.Done()
		switch account.ID {
		case "gemini-ok":
			return &auth.AccountWakeResult{Success: true, ResponseText: "ok"}, nil
		case "rate-limited":
			return &auth.AccountWakeResult{
				Success:       false,
				IsRateLimited: true,
				ErrorMessage:  "429 Too Many Requests",
			}, nil
		default:
			return &auth.AccountWakeResult{
				Success:      false,
				ErrorMessage: "HTTP 403: Forbidden",
			}, nil
		}
	}

	prepared := runner.Prepare(accounts)
	if prepared.TotalCount != 3 {
		t.Fatalf("unexpected prepared state: %+v", prepared)
	}
	if err := runner.Start(model.AccountWakeRequest{
		Targets: []model.AccountWakeTarget{
			model.AccountWakeTargetGemini,
			model.AccountWakeTargetClaude,
		},
		Concurrency: 3,
		Prompt:      "wake",
	}); err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("wake workers did not finish")
	}

	progress := waitForAccountWakeStop(t, runner, 2*time.Second)
	if progress.FinishedCount != 3 || progress.SuccessCount != 1 || progress.FailedCount != 2 {
		t.Fatalf("unexpected final progress: %+v", progress)
	}
	if got := progress.States["gemini-ok"].Status; got != model.AccountWakeStatusSuccess {
		t.Fatalf("expected success status, got %s", got)
	}
	if got := progress.States["rate-limited"].Status; got != model.AccountWakeStatusRateLimited {
		t.Fatalf("expected rate-limited status, got %s", got)
	}
	if got := progress.States["restricted"].Status; got != model.AccountWakeStatusFailed {
		t.Fatalf("expected failed status, got %s", got)
	}

	got := accountStatuses(accountStore.GetAccounts())
	if got["gemini-ok"].GeminiStatus != model.ProviderStatusAvailable {
		t.Fatalf("expected Gemini AVAILABLE, got %+v", got["gemini-ok"])
	}
	if got["rate-limited"].GeminiStatus != model.ProviderStatusAvailable {
		t.Fatalf("429 must not downgrade an available provider, got %+v", got["rate-limited"])
	}
	if got["restricted"].ClaudeStatus != model.ProviderStatusRestricted {
		t.Fatalf("expected Claude RESTRICTED, got %+v", got["restricted"])
	}
}

func TestAccountWakeRunner_DropsStaleRunResults(t *testing.T) {
	accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	account := model.AccountInfo{
		ID:      "a",
		Profile: model.AccountProfile{Email: "a@example.com"},
		Tokens:  model.OAuthTokens{AccessToken: "at"},
	}
	if err := accountStore.SaveAccounts([]model.AccountInfo{account}); err != nil {
		t.Fatal(err)
	}
	account = accountStore.GetAccounts()[0]

	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	var calls int
	var mu sync.Mutex
	runner := newAccountWakeRunner(accountStore, nil, nil, nil, nil)
	runner.wake = func(
		_ *model.AccountInfo,
		_ string,
		_ string,
		_ string,
		_ *network.Registry,
	) (*auth.AccountWakeResult, error) {
		mu.Lock()
		calls++
		call := calls
		mu.Unlock()
		if call == 1 {
			close(firstStarted)
			<-releaseFirst
			return &auth.AccountWakeResult{Success: false, ErrorMessage: "stale failure"}, nil
		}
		return &auth.AccountWakeResult{Success: true, ResponseText: "fresh success"}, nil
	}

	runner.Prepare([]model.AccountInfo{account})
	if err := runner.Start(model.AccountWakeRequest{
		Targets: []model.AccountWakeTarget{model.AccountWakeTargetGemini},
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-firstStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("first wake did not start")
	}
	runner.Stop()
	close(releaseFirst)

	if err := runner.Start(model.AccountWakeRequest{
		Targets: []model.AccountWakeTarget{model.AccountWakeTargetGemini},
	}); err != nil {
		t.Fatal(err)
	}
	progress := waitForAccountWakeStop(t, runner, 2*time.Second)
	if progress.FinishedCount != 1 || progress.SuccessCount != 1 || progress.FailedCount != 0 {
		t.Fatalf("stale result contaminated new run: %+v", progress)
	}
	if got := progress.States["a"].Status; got != model.AccountWakeStatusSuccess {
		t.Fatalf("expected fresh success, got %s", got)
	}
}

func TestAccountWakeRunner_StopBeforeQueuedAccountRuns(t *testing.T) {
	accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	accounts := []model.AccountInfo{
		{
			ID:      "a",
			Profile: model.AccountProfile{Email: "a@example.com"},
			Tokens:  model.OAuthTokens{AccessToken: "at-a"},
		},
		{
			ID:      "b",
			Profile: model.AccountProfile{Email: "b@example.com"},
			Tokens:  model.OAuthTokens{AccessToken: "at-b"},
		},
	}
	if err := accountStore.SaveAccounts(accounts); err != nil {
		t.Fatal(err)
	}
	accounts = accountStore.GetAccounts()

	started := make(chan struct{})
	release := make(chan struct{})
	runner := newAccountWakeRunner(accountStore, nil, nil, nil, nil)
	runner.wake = func(
		_ *model.AccountInfo,
		_ string,
		_ string,
		_ string,
		_ *network.Registry,
	) (*auth.AccountWakeResult, error) {
		select {
		case <-started:
		default:
			close(started)
		}
		<-release
		return &auth.AccountWakeResult{Success: true}, nil
	}

	runner.Prepare(accounts)
	if err := runner.Start(model.AccountWakeRequest{
		Targets:     []model.AccountWakeTarget{model.AccountWakeTargetGemini},
		Concurrency: 1,
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("first wake did not start")
	}
	stopped := runner.Stop()
	close(release)

	time.Sleep(50 * time.Millisecond)
	progress := runner.GetProgress()
	if stopped.FinishedCount != 0 || progress.FinishedCount != 0 {
		t.Fatalf("stopped task advanced results: stopped=%+v progress=%+v", stopped, progress)
	}
}

func waitForAccountWakeStop(t *testing.T, runner *accountWakeRunner, timeout time.Duration) model.AccountWakeProgress {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		progress := runner.GetProgress()
		if !progress.IsRunning {
			return progress
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("wake runner did not stop")
	return model.AccountWakeProgress{}
}

func accountStatuses(accounts []model.AccountInfo) map[string]model.AccountInfo {
	out := make(map[string]model.AccountInfo, len(accounts))
	for _, account := range accounts {
		out[account.ID] = account
	}
	return out
}
