package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func newIsolatedHostAccountSync(t *testing.T) (*HostAccountSyncService, string) {
	t.Helper()
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", "ANTIGRAVITY_DATA_DIR", "GEMINI_DATA_DIR"} {
		t.Setenv(key, home)
	}
	accounts, err := store.NewAccountStore(store.NewAppDataPaths(filepath.Join(home, "studio")))
	if err != nil {
		t.Fatal(err)
	}
	// Only error scans or explicitly seeded snapshots are allowed: no OS probe or network.
	manager := &HostManager{
		detectTTL: time.Hour,
		scanProcessesHook: func(context.Context) ([]ProcessSnapshot, error) {
			return nil, errors.New("fixture: no snapshot seeded")
		},
	}
	return NewHostAccountSyncService(accounts, manager, nil), home
}

func seedHostAccountSyncSnapshot(s *HostAccountSyncService, hosts ...model.HostDetailedStatus) {
	s.hostManager.detectMu.Lock()
	defer s.hostManager.detectMu.Unlock()
	s.hostManager.detectCache = map[int]detectCacheEntry{0: {at: time.Now(), results: hosts, generation: s.hostManager.detectCacheGeneration.Load()}}
}

func writeHostAccountSyncCredential(t *testing.T, home, email string) {
	t.Helper()
	path := appCliCredentialFiles(home)[0]
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"email":"`+email+`","refresh_token":"fixture-only"}`), 0600); err != nil {
		t.Fatal(err)
	}
	appCliCredentialCache.Delete(path)
}

func TestHostAccountSyncContextScanFailureHasNoSideEffects(t *testing.T) {
	s, home := newIsolatedHostAccountSync(t)
	writeHostAccountSyncCredential(t, home, "configured@example.com")
	failure := errors.New("fixture scan denied")
	var scans, refreshes, changes atomic.Int32
	s.hostManager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) {
		scans.Add(1)
		return nil, failure
	}
	s.onQuotaRefresh = func(string) { refreshes.Add(1) }
	s.onActiveChanged = func(string, string) { changes.Add(1) }
	before := time.Now().Add(-2 * hostActiveGracePeriod)
	s.ideActiveEmail, s.appCliActiveEmail = "old-ide@example.com", "old-app@example.com"
	s.ideActiveAt, s.appCliActiveAt = before, before

	for i := 0; i < 2; i++ {
		if err := s.SyncContext(context.Background()); !errors.Is(err, failure) {
			t.Fatalf("scan failure lost: %v", err)
		}
	}
	// The compatibility API must obey the same failure boundary.
	s.Sync()
	if scans.Load() != 3 || len(s.accountStore.GetAccounts()) != 0 || refreshes.Load() != 0 || changes.Load() != 0 {
		t.Fatalf("failed scan cached or committed: scans=%d accounts=%d refreshes=%d changes=%d", scans.Load(), len(s.accountStore.GetAccounts()), refreshes.Load(), changes.Load())
	}
	if s.ideActiveEmail != "old-ide@example.com" || s.appCliActiveEmail != "old-app@example.com" || !s.ideActiveAt.Equal(before) || !s.appCliActiveAt.Equal(before) {
		t.Fatal("failed scan changed active evidence or its timestamp")
	}

	// A confirmed empty snapshot is not an error: static import is still supported.
	s.onQuotaRefresh = nil
	seedHostAccountSyncSnapshot(s)
	if err := s.SyncContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	accounts := s.accountStore.GetAccounts()
	if len(accounts) != 1 || accounts[0].Profile.Email != "configured@example.com" {
		t.Fatalf("confirmed idle host did not import static evidence correctly: %+v", accounts)
	}
	if ide, app := s.ActiveEmails(); ide != "" || app != "" {
		t.Fatalf("static evidence became runtime activity: %q %q", ide, app)
	}
}

func TestHostAccountSyncContextUsesRuntimeSnapshot(t *testing.T) {
	s, home := newIsolatedHostAccountSync(t)
	writeHostAccountSyncCredential(t, home, "configured@example.com")
	ide, app, cli := "ide@example.com", "app@example.com", "cli@example.com"
	seedHostAccountSyncSnapshot(s,
		model.HostDetailedStatus{Type: model.HostTypeIDE, IsRunning: true, ActiveEmail: &ide},
		model.HostDetailedStatus{Type: model.HostTypeCLI, IsRunning: true, ActiveEmail: &cli},
		model.HostDetailedStatus{Type: model.HostTypeApp, IsRunning: true, ActiveEmail: &app},
	)
	changes := 0
	s.onActiveChanged = func(gotIDE, gotApp string) {
		changes++
		if gotIDE != ide || gotApp != app {
			t.Errorf("wrong runtime evidence: %q %q", gotIDE, gotApp)
		}
	}
	if err := s.SyncContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if gotIDE, gotApp := s.ActiveEmails(); gotIDE != ide || gotApp != app || changes != 1 {
		t.Fatalf("wrong active state: %q %q changes=%d", gotIDE, gotApp, changes)
	}
	accounts := s.accountStore.GetAccounts()
	if len(accounts) != 2 {
		t.Fatalf("expected runtime profiles only, got %d", len(accounts))
	}
	for _, account := range accounts {
		if account.Profile.Email != ide && account.Profile.Email != app {
			t.Fatalf("static or CLI profile won over runtime App: %+v", account)
		}
	}
}

func TestHostAccountSyncContextStopCancelsScanAndCanRestart(t *testing.T) {
	s, home := newIsolatedHostAccountSync(t)
	writeHostAccountSyncCredential(t, home, "configured@example.com")
	started := make(chan struct{}, 2)
	canceled := make(chan struct{}, 2)
	s.hostManager.scanProcessesHook = func(ctx context.Context) ([]ProcessSnapshot, error) {
		started <- struct{}{}
		<-ctx.Done()
		canceled <- struct{}{}
		return nil, ctx.Err()
	}
	for i := 0; i < 2; i++ {
		s.Start(time.Hour)
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("background scan did not start")
		}
		stopped := make(chan struct{})
		go func() { s.Stop(); close(stopped) }()
		select {
		case <-stopped:
		case <-time.After(time.Second):
			t.Fatal("Stop did not cancel the in-flight scan")
		}
		select {
		case <-canceled:
		default:
			t.Fatal("Stop returned before the scan exited")
		}
	}
	if len(s.accountStore.GetAccounts()) != 0 {
		t.Fatal("canceled scan imported static credentials")
	}
}

func TestHostAccountSyncContextSwitchExclusionAndCanceledWait(t *testing.T) {
	s, home := newIsolatedHostAccountSync(t)
	seedHostAccountSyncSnapshot(s)
	if err := s.BeginSwitch(context.Background(), true, true); err != nil {
		t.Fatal(err)
	}
	defer s.EndSwitch()
	writeHostAccountSyncCredential(t, home, "uncommitted@example.com")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if err := s.SyncContext(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("sync did not cancel its switch-lock wait: %v", err)
	}
	if err := s.BeginSwitch(ctx, true, true); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("BeginSwitch did not cancel its lock wait: %v", err)
	}
	s.Start(time.Hour)
	stopped := make(chan struct{})
	go func() { s.Stop(); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("Stop waited for the switch transaction instead of canceling")
	}
	if len(s.accountStore.GetAccounts()) != 0 {
		t.Fatal("sync imported uncommitted credentials during switch")
	}
}

// DetectAllContext derives a child context only after Sync captures its generation.
// Observing that derivation lets the test invalidate evidence without sleep races.
type hostSyncObservedContext struct {
	context.Context
	entered chan struct{}
	once    sync.Once
}

func (c *hostSyncObservedContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.entered) })
	return c.Context.Done()
}

func TestHostAccountSyncContextPrepareDiscardsInFlightEvidence(t *testing.T) {
	s, home := newIsolatedHostAccountSync(t)
	writeHostAccountSyncCredential(t, home, "stale@example.com")
	seedHostAccountSyncSnapshot(s)
	s.hostManager.detectMu.Lock()
	parent, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	ctx := &hostSyncObservedContext{Context: parent, entered: make(chan struct{})}
	result := make(chan error, 1)
	go func() { result <- s.SyncContext(ctx) }()
	select {
	case <-ctx.entered:
	case <-parent.Done():
		s.hostManager.detectMu.Unlock()
		t.Fatal("sync did not enter detection")
	}
	s.PrepareForSwitch(true, true)
	s.hostManager.detectMu.Unlock()
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	if len(s.accountStore.GetAccounts()) != 0 {
		t.Fatal("invalidated evidence was imported")
	}
}

func TestHostAccountSyncContextEndSwitchDropsTransactionSnapshot(t *testing.T) {
	s, home := newIsolatedHostAccountSync(t)
	if err := s.BeginSwitch(context.Background(), true, true); err != nil {
		t.Fatal(err)
	}
	transient := "uncommitted@example.com"
	seedHostAccountSyncSnapshot(s, model.HostDetailedStatus{Type: model.HostTypeApp, IsRunning: true, ActiveEmail: &transient})
	// Simulate rollback completing before the switch lock is released.
	writeHostAccountSyncCredential(t, home, "restored@example.com")
	s.EndSwitch()
	if err := s.SyncContext(context.Background()); err == nil {
		t.Fatal("transaction snapshot survived EndSwitch instead of forcing a new scan")
	}
	if len(s.accountStore.GetAccounts()) != 0 {
		t.Fatal("failed post-switch scan imported credentials")
	}
	seedHostAccountSyncSnapshot(s)
	if err := s.SyncContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	accounts := s.accountStore.GetAccounts()
	if len(accounts) != 1 || accounts[0].Profile.Email != "restored@example.com" {
		t.Fatalf("did not resume from rolled-back credentials: %+v", accounts)
	}
}

func TestHostAccountSyncContextRollbackIncompleteBlocksUntilSuccessfulSwitch(t *testing.T) {
	s, home := newIsolatedHostAccountSync(t)
	writeHostAccountSyncCredential(t, home, "uncommitted@example.com")
	scanFailure := errors.New("fixture scan denied")
	scans := 0
	s.hostManager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) {
		scans++
		return nil, scanFailure
	}
	restoreFailure := errors.New("fixture restore denied")
	switchErr := fmt.Errorf("switch failed: %w", errors.Join(ErrSwitchRollbackIncomplete, restoreFailure))
	if err := s.BeginSwitch(context.Background(), true, true); err != nil {
		t.Fatal(err)
	}
	s.EndSwitch(switchErr)

	assertBlocked := func() {
		t.Helper()
		if err := s.SyncContext(context.Background()); !errors.Is(err, ErrSwitchRollbackIncomplete) || !errors.Is(err, restoreFailure) {
			t.Fatalf("sync did not preserve rollback failure chain: %v", err)
		}
		if scans != 0 || len(s.accountStore.GetAccounts()) != 0 {
			t.Fatalf("blocked sync scanned or imported credentials: scans=%d accounts=%d", scans, len(s.accountStore.GetAccounts()))
		}
	}
	assertBlocked()
	// 即使已有可用快照，也不得读取/导入事务失败留下的文件凭据。
	seedHostAccountSyncSnapshot(s)
	assertBlocked()
	s.Sync()
	assertBlocked()

	if err := s.BeginSwitch(context.Background(), true, true); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(s.syncBlockedErr, ErrSwitchRollbackIncomplete) {
		t.Error("BeginSwitch cleared the safety block before success")
	}
	s.EndSwitch(errors.New("subsequent switch failed before writes"))
	assertBlocked()

	if err := s.BeginSwitch(context.Background(), true, true); err != nil {
		t.Fatal(err)
	}
	writeHostAccountSyncCredential(t, home, "confirmed@example.com")
	s.EndSwitch(nil)
	if err := s.SyncContext(context.Background()); !errors.Is(err, scanFailure) || scans != 1 {
		t.Fatalf("successful switch did not resume scanning: scans=%d err=%v", scans, err)
	}
	seedHostAccountSyncSnapshot(s)
	if err := s.SyncContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	accounts := s.accountStore.GetAccounts()
	if len(accounts) != 1 || accounts[0].Profile.Email != "confirmed@example.com" {
		t.Fatal("successful switch did not resume import of confirmed credentials")
	}
}

func TestHostAccountSyncContextIDERuntimeFromStateDb(t *testing.T) {
	s, _ := newIsolatedHostAccountSync(t)
	idePath, err := ResolveStateDbPath(model.HostTypeIDE)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(idePath), 0700); err != nil {
		t.Fatal(err)
	}
	injector := NewSQLiteStateDbInjector()
	tokens := model.OAuthTokens{
		AccessToken:     "test-access-token",
		RefreshToken:    "test-refresh-token",
		ExpiryTimestamp: time.Now().Add(time.Hour).UnixMilli(),
		TokenType:       "Bearer",
	}
	if err := injector.InjectOAuthCredentials(context.Background(), idePath, tokens, "ide-user@example.com"); err != nil {
		t.Fatal(err)
	}
	defer stateDbProfileCache.Delete(idePath)

	// IDE 在运行，但 hosts 列表中 ActiveEmail 为空（模拟动态链路未提供时）
	seedHostAccountSyncSnapshot(s,
		model.HostDetailedStatus{Type: model.HostTypeIDE, IsRunning: true},
	)
	if err := s.SyncContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	gotIDE, _ := s.ActiveEmails()
	if gotIDE != "ide-user@example.com" {
		t.Fatalf("expected running IDE to extract email from state.vscdb, got %q", gotIDE)
	}

	accounts := s.accountStore.GetAccounts()
	if len(accounts) != 1 || accounts[0].Profile.Email != "ide-user@example.com" {
		t.Fatalf("expected imported account from running IDE state.vscdb, got %+v", accounts)
	}
	if accounts[0].Tokens.RefreshToken != "test-refresh-token" {
		t.Fatalf("expected full refresh token imported, got %q", accounts[0].Tokens.RefreshToken)
	}
}
