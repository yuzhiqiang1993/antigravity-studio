package account

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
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
	manager := host.NewTestHostManager(ownership.NewHostOwnershipStore(t.TempDir()), time.Hour, func(context.Context) ([]host.ProcessSnapshot, error) {
		return nil, errors.New("fixture: no snapshot seeded")
	})
	return NewHostAccountSyncService(NewSystemCredentials(nil), accounts, manager, nil), home
}

func seedHostAccountSyncSnapshot(s *HostAccountSyncService, hosts ...model.HostDetailedStatus) {
	s.hostManager.SeedDetectCacheForTest(0, hosts, nil)
}

func writeHostAccountSyncCredential(t *testing.T, home, email string) {
	t.Helper()
	path := resolveJetskiStandaloneTokenFile(home)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"email":"`+email+`","refresh_token":"fixture-only"}`), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestHostAccountSyncContextScanFailureHasNoSideEffects(t *testing.T) {
	s, home := newIsolatedHostAccountSync(t)
	writeHostAccountSyncCredential(t, home, "configured@example.com")
	failure := errors.New("fixture scan denied")
	var scans, refreshes, changes atomic.Int32
	s.hostManager.SetProcessScanner(func(context.Context) ([]host.ProcessSnapshot, error) {
		scans.Add(1)
		return nil, failure
	})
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
	if len(accounts) != 3 {
		t.Fatalf("expected all distinct runtime profiles, got %d", len(accounts))
	}
	for _, account := range accounts {
		if account.Profile.Email != ide && account.Profile.Email != app && account.Profile.Email != cli {
			t.Fatalf("static or CLI profile won over runtime App: %+v", account)
		}
	}
}

func TestHostAccountSyncKeepsFourHostIdentitiesAndPublishesExpiry(t *testing.T) {
	s, _ := newIsolatedHostAccountSync(t)
	ide, app, cli, vscode := "ide@example.com", "app@example.com", "cli@example.com", "vscode@example.com"
	seedHostAccountSyncSnapshot(s,
		model.HostDetailedStatus{Type: model.HostTypeIDE, IsRunning: true, ActiveEmail: &ide},
		model.HostDetailedStatus{Type: model.HostTypeApp, IsRunning: true, ActiveEmail: &app},
		model.HostDetailedStatus{Type: model.HostTypeCLI, IsRunning: true, ActiveEmail: &cli},
		model.HostDetailedStatus{Type: model.HostTypeExtension, IsRunning: true, ActiveEmail: &vscode},
	)
	changes := 0
	s.onActiveChanged = func(string, string) { changes++ }
	if err := s.SyncContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"ide": ide, "app": app, "cli": cli, "vscode": vscode, "app_cli": app}
	if got := s.ActiveHostEmails(); !reflect.DeepEqual(got, want) || changes != 1 {
		t.Fatalf("host identities merged: got=%v want=%v changes=%d", got, want, changes)
	}
	if accounts := s.accountStore.GetAccounts(); len(accounts) != 4 {
		t.Fatalf("runtime identities not all imported: %+v", accounts)
	}
	seedHostAccountSyncSnapshot(s)
	if err := s.SyncContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := s.ActiveHostEmails(); !reflect.DeepEqual(got, want) || changes != 1 {
		t.Fatalf("grace evidence discarded: got=%v changes=%d", got, changes)
	}
	s.mu.Lock()
	expired := time.Now().Add(-2 * hostActiveGracePeriod)
	s.ideActiveAt, s.appCliActiveAt = expired, expired
	for hostType, activity := range s.activeByHost {
		activity.at = expired
		s.activeByHost[hostType] = activity
	}
	s.mu.Unlock()
	// Reading expired evidence must not consume the pending clear notification.
	_ = s.ActiveHostEmails()
	for range 2 {
		if err := s.SyncContext(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	for hostType, email := range s.ActiveHostEmails() {
		if email != "" {
			t.Errorf("expired %s kept email %q", hostType, email)
		}
	}
	if changes != 2 {
		t.Fatalf("expiry must emit one clear event, changes=%d", changes)
	}
}

func TestHostAccountSyncPublishesSameIdentityAfterEvidenceExpires(t *testing.T) {
	s, _ := newIsolatedHostAccountSync(t)
	email := "runtime@example.com"
	seedHostAccountSyncSnapshot(s,
		model.HostDetailedStatus{Type: model.HostTypeIDE, IsRunning: true, ActiveEmail: &email},
		model.HostDetailedStatus{Type: model.HostTypeApp, IsRunning: true, ActiveEmail: &email},
		model.HostDetailedStatus{Type: model.HostTypeCLI, IsRunning: true, ActiveEmail: &email},
		model.HostDetailedStatus{Type: model.HostTypeVSCode, IsRunning: true, ActiveEmail: &email},
	)
	changes := 0
	s.onActiveChanged = func(string, string) { changes++ }
	if err := s.SyncContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	expired := time.Now().Add(-2 * hostActiveGracePeriod)
	s.ideActiveAt, s.appCliActiveAt = expired, expired
	for hostType, activity := range s.activeByHost {
		activity.at = expired
		s.activeByHost[hostType] = activity
	}
	s.mu.Unlock()
	for hostType, active := range s.ActiveHostEmails() {
		if active != "" {
			t.Fatalf("expired %s evidence remained visible", hostType)
		}
	}
	for range 2 {
		if err := s.SyncContext(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if changes != 2 {
		t.Fatalf("same identity recovery must emit once, changes=%d", changes)
	}
	for hostType, active := range s.ActiveHostEmails() {
		if active != email {
			t.Errorf("%s identity did not recover: %q", hostType, active)
		}
	}
}

func TestHostAccountSyncRejectsConflictingVSCodeRuntimeIdentity(t *testing.T) {
	s, _ := newIsolatedHostAccountSync(t)
	a, b := "a@example.com", "b@example.com"
	seedHostAccountSyncSnapshot(s,
		model.HostDetailedStatus{Type: model.HostTypeExtension, IsRunning: true, ActiveEmail: &a},
		model.HostDetailedStatus{Type: model.HostTypeVSCode, IsRunning: true, ActiveEmail: &b},
	)
	if err := s.SyncContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := s.ActiveHostEmails()["vscode"]; got != "" || len(s.accountStore.GetAccounts()) != 0 {
		t.Fatalf("conflicting runtime evidence was trusted: %q", got)
	}
}

func TestHostAccountSyncContextStopCancelsScanAndCanRestart(t *testing.T) {
	s, home := newIsolatedHostAccountSync(t)
	writeHostAccountSyncCredential(t, home, "configured@example.com")
	started := make(chan struct{}, 2)
	canceled := make(chan struct{}, 2)
	s.hostManager.SetProcessScanner(func(ctx context.Context) ([]host.ProcessSnapshot, error) {
		started <- struct{}{}
		<-ctx.Done()
		canceled <- struct{}{}
		return nil, ctx.Err()
	})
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
	unlock := s.hostManager.LockDetectForTest()
	parent, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	ctx := &hostSyncObservedContext{Context: parent, entered: make(chan struct{})}
	result := make(chan error, 1)
	go func() { result <- s.SyncContext(ctx) }()
	select {
	case <-ctx.entered:
	case <-parent.Done():
		unlock()
		t.Fatal("sync did not enter detection")
	}
	s.PrepareForSwitch(true, true)
	unlock()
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
	s.hostManager.SetProcessScanner(func(context.Context) ([]host.ProcessSnapshot, error) {
		scans++
		return nil, scanFailure
	})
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
	idePath, err := statedb.ResolveStateDbPath(model.HostTypeIDE)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(idePath), 0700); err != nil {
		t.Fatal(err)
	}
	injector := statedb.NewSQLiteStateDbInjector()
	tokens := model.OAuthTokens{
		AccessToken:     "test-access-token",
		RefreshToken:    "test-refresh-token",
		ExpiryTimestamp: time.Now().Add(time.Hour).UnixMilli(),
		TokenType:       "Bearer",
	}
	if err := injector.InjectOAuthCredentials(context.Background(), idePath, tokens, "ide-user@example.com"); err != nil {
		t.Fatal(err)
	}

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

func TestSyncHostAuthorizationRequiresVerifiedUpgrade(t *testing.T) {
	for _, source := range []string{"system", "file", "ide", "unknown-scope", "missing-scope", "other-email", "unified", "deleted", "reauthorized"} {
		t.Run(source, func(t *testing.T) {
			s, home := newIsolatedHostAccountSync(t)
			t.Setenv("AGY_CLI_FORCE_FILE_TOKEN_STORAGE", fmt.Sprint(source == "file"))
			primary := model.AccountInfo{ID: "primary", IsActive: true, Profile: model.AccountProfile{Email: "main@example.org"}, Tokens: model.OAuthTokens{AccessToken: "main"}}
			target := model.AccountInfo{ID: "local", Profile: model.AccountProfile{Email: "user@example.org"},
				CustomNote: new("local"), AddedAt: 123, Tokens: model.OAuthTokens{RefreshToken: "old", AICodeScope: model.AICodeScopeMissing}}
			if err := s.accountStore.SaveAccounts([]model.AccountInfo{primary, target}); err != nil {
				t.Fatal(err)
			}
			candidate := target
			candidate.Tokens = model.OAuthTokens{RefreshToken: "new", AccessToken: "host", ExpiryTimestamp: time.Now().Add(time.Hour).UnixMilli()}
			backend := &fakeSwitchCredentials{payload: BuildCredentialPayload(candidate, true)}
			s.credentials = NewSystemCredentials(backend)
			switch source {
			case "file":
				writeCredentialFixture(t, personalSlot.file(home), []byte(BuildCredentialPayload(candidate, false)))
			case "ide":
				backend.payload = BuildCredentialPayload(target, false)
				path, err := statedb.ResolveStateDbPath(model.HostTypeIDE)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := statedb.NewSQLiteStateDbInjector().InjectOAuthCredentials(t.Context(), path, candidate.Tokens, candidate.Profile.Email); err != nil {
					t.Fatal(err)
				}
			case "unified":
				writeCredentialFixture(t, credentialSessionMarker(home), nil)
			}
			calls := 0
			oauth := fixtureOAuth(t, func(r *http.Request) string {
				calls++
				if r.Method == http.MethodPost {
					if r.FormValue("refresh_token") != "new" {
						t.Error("使用了非候选授权")
					}
					if source == "unknown-scope" {
						return `{"access_token":"renewed","expires_in":3600}`
					}
					if source == "missing-scope" {
						return `{"access_token":"renewed","expires_in":3600,"scope":"email"}`
					}
					return `{"access_token":"renewed","expires_in":3600,"scope":"email https://www.googleapis.com/auth/aicode"}`
				}
				if r.Header.Get("Authorization") != "Bearer renewed" {
					t.Error("未用本次换票结果校验邮箱")
				}
				switch source {
				case "other-email":
					return `{"email":"other@example.org"}`
				case "deleted":
					if err := s.accountStore.DeleteAccount(target.ID); err != nil {
						t.Error(err)
					}
				case "reauthorized":
					concurrent := candidate
					concurrent.Tokens.RefreshToken = "concurrent"
					if err := s.accountStore.ImportAuthenticatedAccount(concurrent); err != nil {
						t.Error(err)
					}
				}
				return `{"email":"USER@example.org"}`
			})
			err := s.SyncHostAuthorization(t.Context(), target.ID, oauth)
			got := s.accountStore.GetAccountByEmail(target.Profile.Email)
			if s.accountStore.GetActiveAccountID() != primary.ID || backend.injections != 0 {
				t.Fatal("同步反向改写宿主或主账号")
			}
			switch source {
			case "system", "file", "ide":
				if err != nil || calls != 2 || got.Tokens.RefreshToken != "new" || got.Tokens.AccessToken != "renewed" || got.Tokens.AICodeScope != model.AICodeScopeGranted || got.IsActive || got.AddedAt != 123 || *got.CustomNote != "local" {
					t.Fatalf("未能按账号更新已验证授权，错误 %v", err)
				}
				if source == "file" && backend.captures != 0 {
					t.Fatal("文件模式读取了系统凭据")
				}
			case "deleted":
				if err == nil || got != nil || !s.accountStore.IsHostSyncSuppressed(target.Profile.Email) {
					t.Fatal("已删除账号被重新导入")
				}
			case "reauthorized":
				if err == nil || got.Tokens.RefreshToken != "concurrent" {
					t.Fatal("覆盖了用户并发重登")
				}
			default:
				if err == nil || !reflect.DeepEqual(got.Tokens, target.Tokens) || (source == "unified" && calls != 0) {
					t.Fatal("未验证授权被使用")
				}
			}
		})
	}
}

func TestHostAccountSyncDoesNotReimportDeletedAccount(t *testing.T) {
	s, home := newIsolatedHostAccountSync(t)
	ideEmail := "active-ide@example.com"
	staticEmail := "static-app@example.com"
	writeHostAccountSyncCredential(t, home, staticEmail)
	seedHostAccountSyncSnapshot(s,
		model.HostDetailedStatus{Type: model.HostTypeIDE, IsRunning: true, ActiveEmail: &ideEmail},
	)
	if err := s.SyncContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	initial := s.accountStore.GetAccounts()
	if len(initial) != 2 {
		t.Fatalf("expected 2 initial synced accounts, got %+v", initial)
	}
	for _, acc := range initial {
		if err := s.accountStore.SaveQuotaSnapshot(acc.ID, model.AccountQuotaSnapshot{
			AccountID: acc.ID,
			Email:     acc.Profile.Email,
			FetchedAt: 123456,
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.accountStore.DeleteAccount(acc.ID); err != nil {
			t.Fatal(err)
		}
		if _, ok := s.accountStore.GetQuotaSnapshot(acc.ID); ok {
			t.Fatalf("deleted account %s still has stale quota snapshot", acc.ID)
		}
	}

	// 模拟应用重启：重新加载 accounts.v1.json 后，再次同步不得复活已删账号（无论运行态还是静态残留）。
	reloaded, err := store.NewAccountStore(store.NewAppDataPaths(filepath.Join(home, "studio")))
	if err != nil {
		t.Fatal(err)
	}
	s.accountStore = reloaded
	if err := s.SyncContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := reloaded.GetAccounts(); len(got) != 0 {
		t.Fatalf("deleted host accounts were re-imported after sync: %+v", got)
	}
	if gotIDE, _ := s.ActiveEmails(); gotIDE != ideEmail {
		t.Fatalf("runtime host active email should still be observed, got %q", gotIDE)
	}

	// 未删除的新宿主账号仍正常自动导入。
	freshEmail := "fresh-app@example.com"
	seedHostAccountSyncSnapshot(s,
		model.HostDetailedStatus{Type: model.HostTypeIDE, IsRunning: true, ActiveEmail: &ideEmail},
		model.HostDetailedStatus{Type: model.HostTypeApp, IsRunning: true, ActiveEmail: &freshEmail},
	)
	if err := s.SyncContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	afterFresh := reloaded.GetAccounts()
	if len(afterFresh) != 1 || afterFresh[0].Profile.Email != freshEmail {
		t.Fatalf("expected only fresh host account imported, got %+v", afterFresh)
	}

	// 用户显式重新添加后，自动解除该邮箱的抑制。
	if err := reloaded.SaveAccount(model.AccountInfo{
		Profile: model.AccountProfile{Email: ideEmail},
		Tokens:  model.OAuthTokens{RefreshToken: "manual-rt"},
		Status:  model.AccountStatusActive,
	}); err != nil {
		t.Fatal(err)
	}
	if reloaded.IsHostSyncSuppressed(ideEmail) {
		t.Fatalf("explicit SaveAccount did not clear host sync suppression for %s", ideEmail)
	}
	if !reloaded.IsHostSyncSuppressed(staticEmail) {
		t.Fatalf("unrelated suppressed email %s was unexpectedly cleared", staticEmail)
	}
}

func TestHostAccountSyncObservedHostEmailSurvivesLSProbeErrorAndClearsOnExit(t *testing.T) {
	s, _ := newIsolatedHostAccountSync(t)
	s.hostManager.SetObservedHostEmailProvider(s.ObservedHostEmail)

	// 模拟 Antigravity 2.34.0：App 正在运行，但 LS 进程命令行缺少 --csrf_token 导致 hostAccountProbeError。
	seedProbeErr := func(hosts ...model.HostDetailedStatus) {
		s.hostManager.SeedDetectCacheForTest(
			0,
			hosts,
			host.NewHostAccountProbeError(errors.New("账号状态读取失败: LS user status token unavailable for PID 40465")),
		)
	}

	var changes atomic.Int32
	s.onActiveChanged = func(string, string) { changes.Add(1) }

	// 网关观测到 App 真实入站账号后，应立刻激活「当前登录」并触发事件。
	s.RecordObservedHostEmail(model.HostTypeApp, "live-app@example.com")
	if got := s.ActiveHostEmails(); got[model.HostTypeApp] != "live-app@example.com" || got["app_cli"] != "live-app@example.com" {
		t.Fatalf("unexpected active host emails after observation: %+v", got)
	}
	if changes.Load() != 1 {
		t.Fatalf("expected 1 active-change notification, got %d", changes.Load())
	}

	// 即使宽限期已过，只要进程仍在运行，SyncContext 应通过观测态保活且不再返回 LS probe error。
	s.mu.Lock()
	expired := time.Now().Add(-2 * hostActiveGracePeriod)
	s.appCliActiveAt = expired
	if act, ok := s.activeByHost[model.HostTypeApp]; ok {
		act.at = expired
		s.activeByHost[model.HostTypeApp] = act
	}
	s.mu.Unlock()

	seedProbeErr(model.HostDetailedStatus{Type: model.HostTypeApp, IsRunning: true})
	if err := s.SyncContext(context.Background()); err != nil {
		t.Fatalf("observed running host should resolve LS probe error cleanly, got: %v", err)
	}
	if got := s.ActiveHostEmails(); got[model.HostTypeApp] != "live-app@example.com" {
		t.Fatalf("running host lost observed email during sync: %+v", got)
	}

	// 宿主进程退出后，应立即清除观测态。
	seedHostAccountSyncSnapshot(s, model.HostDetailedStatus{Type: model.HostTypeApp, IsRunning: false})
	if err := s.SyncContext(context.Background()); err != nil {
		t.Fatalf("SyncContext after exit: %v", err)
	}
	if got := s.ObservedHostEmail(model.HostTypeApp); got != "" {
		t.Fatalf("stopped host retained stale observed email %q", got)
	}
}

func TestHostAccountSyncAfterSwitchRejectsStaleTraffic(t *testing.T) {
	s, _ := newIsolatedHostAccountSync(t)
	old, current := "old@example.com", "current@example.com"
	s.RecordObservedHostEmail(model.HostTypeApp, old)
	if err := s.BeginSwitch(t.Context(), true, false); err != nil {
		t.Fatal(err)
	}
	s.EndSwitch()
	var changes []string
	s.onActiveChanged = func(_, app string) { changes = append(changes, app) }
	s.RecordConfirmedHostEmail(model.HostTypeApp, current)
	s.RecordObservedHostEmail(model.HostTypeApp, old)
	syncApp := func(email string) {
		t.Helper()
		seedHostAccountSyncSnapshot(s, model.HostDetailedStatus{Type: model.HostTypeApp, IsRunning: true, ActiveEmail: &email})
		if err := s.SyncContext(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	syncApp(current)
	for range 2 {
		s.RecordObservedHostEmail(model.HostTypeApp, old)
		syncApp(current)
	}
	if !reflect.DeepEqual(changes, []string{current}) || s.ObservedHostEmail(model.HostTypeApp) != current {
		t.Fatalf("旧请求覆盖了切号结果，当前登录变更 %v，观测 %q", changes, s.ObservedHostEmail(model.HostTypeApp))
	}
	syncApp(old)
	// 紧接着一次探测缺失时，也不能用上个账号的缓存把刚确认的新身份覆盖掉。
	seedHostAccountSyncSnapshot(s, model.HostDetailedStatus{Type: model.HostTypeApp, IsRunning: true, ActiveEmail: &current, ActiveEmailFromFallback: true})
	if err := s.SyncContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := s.ActiveHostEmails(); got["app"] != old || got["app_cli"] != old || len(changes) != 2 {
		t.Fatalf("宿主再次切号未生效，当前登录 %v，变更 %v", got, changes)
	}
	expired := time.Now().Add(-2 * hostActiveGracePeriod)
	s.confirmedByHost[model.HostTypeApp] = hostAccountActivity{email: old, at: expired}
	s.activeByHost[model.HostTypeApp] = hostAccountActivity{email: old, at: expired}
	s.appCliActiveAt = expired
	s.observedByHost[model.HostTypeApp] = hostAccountActivity{email: current, at: expired.Add(-time.Minute)}
	if err := s.SyncContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := s.ActiveHostEmails(); got["app"] != "" || got["app_cli"] != "" {
		t.Fatalf("宽限期过后仍用旧观测续期 %v", got)
	}
	s.RecordObservedHostEmail(model.HostTypeApp, current)
	if got := s.ActiveHostEmails()["app"]; got != current {
		t.Fatalf("宿主探测过期后应能通过新请求恢复登录，得到 %q", got)
	}
}

func TestHostAccountSyncAppStorageRewriteKeepsLiveLogin(t *testing.T) {
	s, _ := newIsolatedHostAccountSync(t)
	path, err := statedb.ResolveAppStoragePath()
	if err != nil {
		t.Fatal(err)
	}
	writeLogin := func(email string, stamp time.Time) {
		t.Helper()
		pathFixture(t, path, []byte(`{"agy.onboarding.lastLoginUsername":"`+email+`"}`), 0600)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	old, current := "old@example.com", "current@example.com"
	writeLogin(old, time.Now().Add(-time.Minute))
	s.RecordObservedHostEmail(model.HostTypeApp, current)
	seedHostAccountSyncSnapshot(s, model.HostDetailedStatus{Type: model.HostTypeApp, IsRunning: true})
	checkLogin := func(want string) {
		t.Helper()
		if err := s.SyncContext(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := s.ActiveHostEmails(); got["app"] != want || got["app_cli"] != want {
			t.Fatalf("当前登录 %v，预期 %s", got, want)
		}
	}
	checkLogin(current)
	stamp := time.Now().Add(time.Minute).Truncate(time.Second)
	writeLogin(old, stamp)
	checkLogin(current)
	if _, modTime := s.credentials.readAppStorageEmailWithTime(); !modTime.Equal(stamp) {
		t.Fatal("重启核验应保留文件的实际修改时间")
	}
	writeLogin("another@example.com", time.Now().Add(2*time.Minute))
	checkLogin("another@example.com")
}

func TestHostAccountSyncAppStorageAndPersistedObservedRecovery(t *testing.T) {
	s, home := newIsolatedHostAccountSync(t)
	statePath := filepath.Join(home, "studio", store.HostObservedStateFileName)
	s.SetObservedStatePath(statePath)
	s.hostManager.SetObservedHostEmailProvider(s.FallbackRunningHostEmail)

	// 预先在 accounts.v1.json 固定主账号为 account-b，用于验证观测和恢复绝不覆写 Studio 主账号。
	if err := s.accountStore.SaveAccounts([]model.AccountInfo{
		{ID: "acc-b", IsActive: true, Status: model.AccountStatusActive, Profile: model.AccountProfile{Email: "primary-b@example.com"}, Tokens: model.OAuthTokens{RefreshToken: "rt-b"}},
		{ID: "acc-a", Status: model.AccountStatusActive, Profile: model.AccountProfile{Email: "real-host-a@example.com"}, Tokens: model.OAuthTokens{RefreshToken: "rt-a"}},
	}); err != nil {
		t.Fatal(err)
	}

	// 1. 网关观测到 App 真实宿主账号 A 后，应持久化到独立状态文件且不修改 accounts.v1.json 的 is_active。
	s.RecordObservedHostEmail(model.HostTypeApp, "real-host-a@example.com")
	if _, err := os.Stat(statePath); err != nil {
		t.Fatalf("expected persisted observed state file: %v", err)
	}
	if s.accountStore.GetActiveAccountID() != "acc-b" {
		t.Fatalf("RecordObservedHostEmail mutated Studio primary to %q", s.accountStore.GetActiveAccountID())
	}

	// 2. 模拟重启 Studio：新建 HostAccountSyncService 并加载持久化观测文件。
	manager2 := host.NewTestHostManager(ownership.NewHostOwnershipStore(t.TempDir()), time.Hour, func(context.Context) ([]host.ProcessSnapshot, error) {
		return nil, errors.New("fixture: no snapshot seeded")
	})
	s2 := NewHostAccountSyncService(NewSystemCredentials(nil), s.accountStore, manager2, nil)
	s2.SetObservedStatePath(statePath)
	manager2.SetObservedHostEmailProvider(s2.FallbackRunningHostEmail)

	// 未运行（尚未同步）时不得将离线持久化观测伪装为运行态 ActiveHostEmails。
	if got := s2.ActiveHostEmails()[model.HostTypeApp]; got != "" {
		t.Fatalf("persisted observation leaked into ActiveHostEmails before running host confirmation: %q", got)
	}

	// 运行中的 App 2.34+ 缺少 --csrf_token 时，通过持久化观测立即恢复出真实宿主 A。
	manager2.SeedDetectCacheForTest(
		0,
		[]model.HostDetailedStatus{{Type: model.HostTypeApp, IsRunning: true}},
		host.NewHostAccountProbeError(errors.New("LS user status token unavailable")),
	)
	if err := s2.SyncContext(context.Background()); err != nil {
		t.Fatalf("restarted SyncContext should recover running App via persisted observation: %v", err)
	}
	if got := s2.ActiveHostEmails()[model.HostTypeApp]; got != "real-host-a@example.com" {
		t.Fatalf("recovered app active email = %q, want real-host-a@example.com", got)
	}

	// 3. 用户在客户端内自行换号，app_storage.json 更新时间晚于上次观测：同步应立刻采用 app_storage.json 中的新账号。
	appStoragePath, err := statedb.ResolveAppStoragePath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(appStoragePath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(appStoragePath, []byte(`{"agy.onboarding.lastLoginUsername":"switched-c@example.com"}`), 0600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Minute)
	if err := os.Chtimes(appStoragePath, future, future); err != nil {
		t.Fatal(err)
	}
	if got := NewSystemCredentials(&NoOpCredentialStore{}).ReadConfiguredHostEmail(context.Background(), model.HostTypeApp); got != "switched-c@example.com" {
		t.Fatalf("ReadConfiguredHostEmail(app) = %q, want switched-c@example.com", got)
	}
	if got := s2.FallbackRunningHostEmail(model.HostTypeApp); got != "switched-c@example.com" {
		t.Fatalf("newer app_storage.json should win over older observation, got %q", got)
	}

	// 4. 若 app_storage.json 时间早于切号/网关最新观测，则以最新观测为准，避免旧文件反冲。
	past := time.Now().Add(-10 * time.Minute)
	if err := os.Chtimes(appStoragePath, past, past); err != nil {
		t.Fatal(err)
	}
	if got := s2.FallbackRunningHostEmail(model.HostTypeApp); got != "real-host-a@example.com" {
		t.Fatalf("newer observation should win over stale app_storage.json, got %q", got)
	}

	// 5. PrepareForSwitch 会同时清理旧持久化观测，防止旧账号在切号失败/未重启时继续回弹。
	s2.PrepareForSwitch(true, false)
	s3 := NewHostAccountSyncService(NewSystemCredentials(nil), s.accountStore, manager2, nil)
	s3.SetObservedStatePath(statePath)
	if err := os.Remove(appStoragePath); err != nil {
		t.Fatal(err)
	}
	if got := s3.FallbackRunningHostEmail(model.HostTypeApp); got != "" {
		t.Fatalf("PrepareForSwitch did not clear persisted observation, got %q", got)
	}
}
