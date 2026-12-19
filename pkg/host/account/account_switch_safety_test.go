package account

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

type fakeSwitchCredentials struct {
	captureErr, injectErr, restoreErr error
	captures, injections, restores    int
	onInject                          func()
	restoreContextErr                 error
}

func (f *fakeSwitchCredentials) Capture(context.Context) (*SystemCredentialSnapshot, error) {
	f.captures++
	if f.captureErr != nil {
		return nil, f.captureErr
	}
	return &SystemCredentialSnapshot{Backend: "fake", Existed: true, OriginalBytes: []byte("old-secret")}, nil
}
func (f *fakeSwitchCredentials) Inject(context.Context, model.AccountInfo) error {
	f.injections++
	if f.onInject != nil {
		f.onInject()
	}
	return f.injectErr
}
func (f *fakeSwitchCredentials) Restore(ctx context.Context, _ *SystemCredentialSnapshot) error {
	f.restoreContextErr = ctx.Err()
	f.restores++
	return f.restoreErr
}

func credentialSandbox(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for key, value := range map[string]string{
		"HOME": home, "USERPROFILE": home,
		"APPDATA": filepath.Join(home, "Roaming"), "LOCALAPPDATA": filepath.Join(home, "Local"),
		"XDG_CONFIG_HOME":      filepath.Join(home, "config"),
		"ANTIGRAVITY_DATA_DIR": "", "GEMINI_DATA_DIR": "",
		"ANTIGRAVITY_APP_DATA_DIR": filepath.Join(home, "shared"),
		"ANTIGRAVITY_STUDIO_HOME":  filepath.Join(home, "studio"), "ANTIGRAVITY_STUDIO_CONFIG_PATH": "",
	} {
		t.Setenv(key, value)
	}
	return home
}

func writeCredentialFixture(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func switchSafetyCoordinator(t *testing.T, home string, backend SystemCredentialStore) (*AccountSwitchCoordinator, model.AccountInfo) {
	t.Helper()
	accounts, err := store.NewAccountStore(store.NewAppDataPaths(filepath.Join(home, "accounts")))
	if err != nil {
		t.Fatal(err)
	}
	account := model.AccountInfo{ID: "target", Profile: model.AccountProfile{Email: "target@example.com"}, Tokens: model.OAuthTokens{AccessToken: "target-token", ExpiryTimestamp: time.Now().Add(time.Hour).UnixMilli()}}
	if err := accounts.SaveAccount(account); err != nil {
		t.Fatal(err)
	}
	emptyScan := func(context.Context) ([]host.ProcessSnapshot, error) { return nil, nil }
	hosts := host.NewHostManager(ownership.NewHostOwnershipStore(t.TempDir()))
	hosts.SetProcessScanner(emptyScan)
	return &AccountSwitchCoordinator{credentials: NewSystemCredentials(backend), accountStore: accounts, processManager: host.NewTestProcessManager(nil, emptyScan, nil), hostManager: hosts}, account
}

func TestSwitchIDEUpdatesSharedCredentialsAndStudioPrimary(t *testing.T) {
	api := &fakeSwitchCredentials{}
	home := credentialSandbox(t)
	c, account := switchSafetyCoordinator(t, home, api)
	previous := model.AccountInfo{ID: "previous", Profile: model.AccountProfile{Email: "previous@example.com"}, Tokens: model.OAuthTokens{AccessToken: "previous-token"}, IsActive: true}
	if err := c.accountStore.SaveAccount(previous); err != nil {
		t.Fatal(err)
	}
	c.switchLock = c.credentials.switches.newLock(filepath.Join(home, "switch-lock"))
	var phases []string
	report, err := c.ExecuteSwitch(model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToIDE: true}, func(phase string) { phases = append(phases, phase) })
	if err != nil {
		t.Fatal(err)
	}
	lastStage, finalStages := byte('0'), 0
	for _, phase := range phases {
		if phase[0] < lastStage {
			t.Fatalf("progress went backwards: %v", phases)
		}
		lastStage = phase[0]
		if strings.HasPrefix(phase, "4/4") {
			finalStages++
		}
	}
	if lastStage != '4' || finalStages != 1 {
		t.Fatalf("completion stage must be emitted once: %v", phases)
	}
	if report.ErrorMessage != nil || report.AppCli.Message != nil {
		t.Fatalf("successful storage updates produced a warning: %+v", report)
	}
	if api.injections != 1 || !c.verifySharedCredentialToken(account) || c.accountStore.GetActiveAccountID() != account.ID {
		t.Fatal("IDE request did not update shared credentials and Studio primary")
	}
	if report.OverallStatus != model.SwitchOverallSuccess || report.IDE.Status == model.SwitchTargetConfirmed || report.AppCli.Status == model.SwitchTargetConfirmed {
		t.Fatal("unobserved runtimes were reported as confirmed")
	}
	// 旧宿主进程的后续同步不得把 Studio 主账号切回去。
	sync := NewHostAccountSyncService(NewSystemCredentials(nil), c.accountStore, nil, nil)
	sync.importHostAccount(previous.Profile.Email, "", "", model.TierPro, true)
	if c.accountStore.GetActiveAccountID() != account.ID {
		t.Fatal("host observation replaced the chosen Studio primary")
	}
}

func TestSwitchConfiguredHostRemainsUnconfirmedWarning(t *testing.T) {
	home := credentialSandbox(t)
	c, account := switchSafetyCoordinator(t, home, &fakeSwitchCredentials{})
	path, _ := statedb.ResolveStateDbPath(model.HostTypeIDE)
	db := openSwitchTestDatabase(t, path)
	execSwitchTestSQL(t, db, "CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)")
	report, err := c.ExecuteSwitch(model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToIDE: true}, nil)
	if err != nil || report.OverallStatus != model.SwitchOverallWarning || report.Targets["ide"].Status != model.SwitchTargetConfigured || report.ErrorMessage == nil || *report.ErrorMessage != "IDE：运行账号尚未确认" {
		t.Fatalf("configured host was confirmed or successful storage items polluted summary: report=%+v err=%v", report, err)
	}
}

func TestSwitchRejectsPlaceholderAndExpiredCredentials(t *testing.T) {
	for _, placeholder := range []bool{false, true} {
		t.Run(fmt.Sprint(placeholder), func(t *testing.T) {
			api := &fakeSwitchCredentials{}
			home := credentialSandbox(t)
			c, account := switchSafetyCoordinator(t, home, api)
			if placeholder {
				account.Tokens.AccessToken = "host:observation-only"
			} else {
				account.Tokens.ExpiryTimestamp = time.Now().Add(-time.Hour).UnixMilli()
			}
			if err := c.accountStore.SaveAccount(account); err != nil {
				t.Fatal(err)
			}
			if _, err := c.ExecuteSwitch(model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToIDE: true}, nil); err == nil || api.injections != 0 {
				t.Fatal("invalid credential reached shared storage")
			}
		})
	}
}

func TestSharedRefreshTokenRequiresMatchingIdentity(t *testing.T) {
	home := credentialSandbox(t)
	path := resolveJetskiStandaloneTokenFile(home)
	writeCredentialFixture(t, path, []byte(`{"token":{"refresh_token":"unattributed"}}`))
	if token := findAvailableRefreshToken("target@example.com"); token != "" {
		t.Fatal("unattributed token was attached to a host account")
	}
	writeCredentialFixture(t, path, []byte(`{"email":"target@example.com","token":{"refresh_token":"matching"}}`))
	if token := findAvailableRefreshToken("target@example.com"); token != "matching" {
		t.Fatal("matching credential was not recovered")
	}
	writeCredentialFixture(t, path, []byte(`{"id_token_email":"target@example.com","token":{"refresh_token":"matching-id-email"}}`))
	if token := findAvailableRefreshToken("target@example.com"); token != "matching-id-email" {
		t.Fatal("id_token_email credential was not recovered")
	}
	if email, err := readCredentialFileEmail(path); err != nil || email != "target@example.com" {
		t.Fatalf("readCredentialFileEmail failed on id_token_email: %q %v", email, err)
	}
	t.Setenv("ANTIGRAVITY_DATA_DIR", filepath.Join(home, "custom"))
	custom := resolveJetskiStandaloneTokenFile(home)
	writeCredentialFixture(t, custom, []byte(`{"token":{"user_email":"Other@example.com","refresh_token":"custom"}}`))
	if findAvailableRefreshToken("target@example.com") != "" || findAvailableRefreshToken("other@example.com") != "custom" {
		t.Fatal("shared credential lookup ignored the configured directory or nested identity")
	}
	writeCredentialFixture(t, custom, []byte(`{"antigravity_cockpit_active_email":"legacy@example.com","refresh_token":"legacy"}`))
	if findAvailableRefreshToken("legacy@example.com") != "legacy" {
		t.Fatal("legacy credential identity was ignored")
	}
}

func TestSwitchRepairsSharedCredentialsOverwrittenOnHostExit(t *testing.T) {
	var currentSystemBytes []byte
	api := &fakeSwitchCredentials{}
	home := credentialSandbox(t)
	c, account := switchSafetyCoordinator(t, home, api)
	primary := resolveJetskiStandaloneTokenFile(home)

	var processes []host.ProcessSnapshot
	fixtures, controller := switchRestartFixture(t, home, c, func(context.Context) ([]host.ProcessSnapshot, error) { return processes, nil })
	processes = []host.ProcessSnapshot{fixtures[model.HostTypeApp]}

	// 自定义 SystemCredentialStore，模拟旧宿主退出时将旧凭据反写回系统凭据与共享文件
	oldAcc := model.AccountInfo{Profile: model.AccountProfile{Email: "old@example.com"}, Tokens: model.OAuthTokens{AccessToken: "old-token", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}}
	customStore := &WindowsCredentialStore{
		read: func(target string) (*SystemCredentialSnapshot, error) {
			if len(currentSystemBytes) == 0 {
				return nil, errWindowsCredentialNotFound
			}
			return &SystemCredentialSnapshot{Backend: "windows", Existed: true, OriginalBytes: bytes.Clone(currentSystemBytes), Windows: &windowsCredentialMetadata{TargetName: target}}, nil
		},
		write: func(s *SystemCredentialSnapshot) error {
			currentSystemBytes = bytes.Clone(s.OriginalBytes)
			return nil
		},
		delete: func(string) error { currentSystemBytes = nil; return nil },
	}
	c.credentials = NewSystemCredentials(customStore)

	controller.onTerminate = func(int) {
		processes = nil
		// 模拟旧宿主进程退出钩子反写旧账号凭据
		writeCredentialFixture(t, primary, []byte(`{"id_token_email":"old@example.com","token":{"access_token":"old-token"}}`))
		currentSystemBytes = []byte(BuildCredentialPayload(oldAcc, true))
	}
	repairedBeforeLaunch := false
	c.processManager.SetLaunchHostHookForTest(func(context.Context, model.HostType) error {
		email, access, _, ok := ParseSystemCredentialPayload(currentSystemBytes)
		repairedBeforeLaunch = c.verifySharedCredentialToken(account) && ok && email == account.Profile.Email && access == account.Tokens.AccessToken
		return nil
	})
	_, err := c.ExecuteSwitch(model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true, RestartApp: true}, nil)
	if err != nil || !repairedBeforeLaunch {
		t.Fatalf("expected late credential overwrite by exiting host to be repaired before launch: err=%v repaired=%v", err, repairedBeforeLaunch)
	}
}

func TestSwitchSnapshotFailureIsLocal(t *testing.T) {
	for _, cause := range []string{"system", "file", "unsupported"} {
		t.Run(cause, func(t *testing.T) {
			api := &fakeSwitchCredentials{}
			var backend SystemCredentialStore = api
			if cause == "system" {
				api.captureErr = errors.New("capture denied")
			}
			if cause == "unsupported" {
				backend = &NoOpCredentialStore{}
			}
			home := credentialSandbox(t)
			primary := resolveJetskiStandaloneTokenFile(home)
			original := []byte(`{"email":"old@example.com","access_token":"old-token"}`)
			writeCredentialFixture(t, primary, original)
			if cause == "file" {
				writeCredentialFixture(t, primary, []byte("broken JSON"))
			}
			c, account := switchSafetyCoordinator(t, home, backend)
			report, err := c.ExecuteSwitch(model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToIDE: true}, nil)
			if err != nil || report.OverallStatus != model.SwitchOverallWarning || c.accountStore.GetActiveAccountID() != account.ID {
				t.Fatalf("local snapshot error aborted switch: report=%+v err=%v", report, err)
			}
			if cause == "file" {
				got, _ := os.ReadFile(primary)
				if string(got) != "broken JSON" || api.injections != 1 || report.Targets["shared_file"].Status != model.SwitchTargetFailed {
					t.Fatal("broken shared file overwritten or blocked system write")
				}
			} else if !c.verifySharedCredentialToken(account) || report.Targets["system"].Status != model.SwitchTargetFailed || api.injections != 0 {
				t.Fatal("system capture failure did not stay local")
			}
			if api.restores != 0 {
				t.Fatal("unattempted system item was restored")
			}
		})
	}
}

func TestSwitchPartialWriteRollbackReportsErrors(t *testing.T) {
	api := &fakeSwitchCredentials{injectErr: errors.New("partial injection failed"), restoreErr: errors.New("restore denied")}
	home := credentialSandbox(t)
	primary := resolveJetskiStandaloneTokenFile(home)
	original := []byte(`{"email":"old@example.com","access_token":"old-token"}`)
	writeCredentialFixture(t, primary, original)
	active := filepath.Join(store.NewAppDataPaths().SharedRuntimeDir(), "active-account.json")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	api.onInject = func() {
		writeCredentialFixture(t, active, []byte("external change"))
		cancel()
	}
	c, account := switchSafetyCoordinator(t, home, api)
	report, err := c.ExecuteSwitchContext(ctx, model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true}, nil)
	if !errors.Is(err, context.Canceled) || !errors.Is(err, ErrSwitchRollbackIncomplete) || report.OverallStatus != model.SwitchOverallWarning {
		t.Fatalf("cancellation or rollback incomplete cause lost: %v", err)
	}
	message := report.Targets["system"].Message
	if message == nil || !strings.Contains(*message, "partial injection failed") || !strings.Contains(*message, api.restoreErr.Error()) {
		t.Fatal("system item hid injection or local restoration failure")
	}
	if report.ErrorMessage == nil || !strings.Contains(*report.ErrorMessage, "回滚不完整") {
		t.Fatal("report hid rollback error")
	}
	if api.injections != 1 || api.restores != 1 {
		t.Fatal("failed write attempt was not restored")
	}
	if !c.verifySharedCredentialToken(account) {
		t.Fatal("system failure rolled back the successful shared file")
	}
	if api.restoreContextErr != nil {
		t.Fatal("local restore used a cancelled context")
	}
	if got, err := os.ReadFile(active); err != nil || string(got) != "external change" {
		t.Fatal("rollback touched an unattempted active-account file")
	}
}

func TestSwitchAllWritesFailDoesNotCommit(t *testing.T) {
	home := credentialSandbox(t)
	c, account := switchSafetyCoordinator(t, home, &fakeSwitchCredentials{captureErr: errors.New("capture denied")})
	writeCredentialFixture(t, resolveJetskiStandaloneTokenFile(home), []byte("broken JSON"))
	beforeID := c.accountStore.GetActiveAccountID()
	accountFile := store.NewAppDataPaths(filepath.Join(home, "accounts")).AccountsFile()
	before, err := os.ReadFile(accountFile)
	if err != nil {
		t.Fatal(err)
	}
	report, err := c.ExecuteSwitch(model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToIDE: true}, nil)
	if err != nil || report.OverallStatus != model.SwitchOverallError || c.accountStore.GetActiveAccountID() != beforeID {
		t.Fatalf("all-failed switch committed or returned a global item error: report=%+v err=%v", report, err)
	}
	if report.Targets["ide"].Status != model.SwitchTargetNotAvailable || report.Targets["app"].Status != model.SwitchTargetNotAvailable {
		t.Fatal("missing DB was counted as a successful write")
	}
	after, _ := os.ReadFile(accountFile)
	if !bytes.Equal(before, after) {
		t.Fatal("all-failed switch modified the account store")
	}
}

func TestSwitchNativeDBFailureDoesNotUndoOtherTargets(t *testing.T) {
	api := &fakeSwitchCredentials{injectErr: errors.New("system write denied")}
	home := credentialSandbox(t)
	c, account := switchSafetyCoordinator(t, home, api)
	idePath, _ := statedb.ResolveStateDbPath(model.HostTypeIDE)
	writeCredentialFixture(t, idePath, []byte("not a SQLite database"))
	appPath, _ := statedb.ResolveStateDbPath(model.HostTypeApp)
	db := openSwitchTestDatabase(t, appPath)
	execSwitchTestSQL(t, db, "CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)")
	report, err := c.ExecuteSwitch(model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToIDE: true}, nil)
	if err != nil || report.OverallStatus != model.SwitchOverallWarning || report.Targets["ide"].Status != model.SwitchTargetFailed || report.Targets["system"].Status != model.SwitchTargetFailed || report.Targets["app"].Status != model.SwitchTargetConfigured {
		t.Fatalf("target failures were not independent: report=%+v err=%v", report, err)
	}
	if api.restores != 1 || api.restoreContextErr != nil || !c.verifySharedCredentialToken(account) || c.accountStore.GetActiveAccountID() != account.ID {
		t.Fatal("system failure restored another target or blocked commit")
	}
	profile, err := statedb.NewSQLiteStateDbInjector().ReadProfile(context.Background(), appPath)
	if err != nil || profile == nil || profile.Email != account.Profile.Email {
		t.Fatal("IDE failure blocked App DB")
	}
	if got, _ := os.ReadFile(idePath); string(got) != "not a SQLite database" {
		t.Fatal("bad DB forcibly overwritten")
	}
}

func TestSwitchProtectedSharedFileDoesNotBlockNativeDB(t *testing.T) {
	for _, kind := range []string{"readonly", "symlink", "null"} {
		t.Run(kind, func(t *testing.T) {
			api := &fakeSwitchCredentials{captureErr: errors.New("system capture denied")}
			home := credentialSandbox(t)
			c, account := switchSafetyCoordinator(t, home, api)
			path := resolveJetskiStandaloneTokenFile(home)
			original := []byte(`{"email":"old@example.com","access_token":"old"}`)
			writeCredentialFixture(t, path, original)
			switch kind {
			case "readonly":
				if err := os.Chmod(path, 0400); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(path, 0600) })
			case "symlink":
				other := filepath.Join(home, "do-not-touch")
				writeCredentialFixture(t, other, original)
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(other, path); err != nil {
					t.Skip(err)
				}
			case "null":
				original = []byte("null")
				writeCredentialFixture(t, path, original)
			}
			idePath, _ := statedb.ResolveStateDbPath(model.HostTypeIDE)
			db := openSwitchTestDatabase(t, idePath)
			execSwitchTestSQL(t, db, "CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)")
			report, err := c.ExecuteSwitch(model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToIDE: true}, nil)
			if err != nil || report.Targets["shared_file"].Status != model.SwitchTargetFailed || report.Targets["ide"].Status != model.SwitchTargetConfigured || report.OverallStatus != model.SwitchOverallWarning || c.accountStore.GetActiveAccountID() != account.ID {
				t.Fatalf("protected shared file blocked native update: report=%+v err=%v", report, err)
			}
			if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, original) {
				t.Fatal("protected file was changed")
			}
			appPath, _ := statedb.ResolveStateDbPath(model.HostTypeApp)
			if _, err := os.Lstat(appPath); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("missing App DB was created")
			}
		})
	}
}

func TestSwitchNativeDBTransactionRejectsUnverifiedWrite(t *testing.T) {
	home := credentialSandbox(t)
	c, account := switchSafetyCoordinator(t, home, &fakeSwitchCredentials{})
	path, _ := statedb.ResolveStateDbPath(model.HostTypeIDE)
	db := openSwitchTestDatabase(t, path)
	execSwitchTestSQL(t, db, "CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)")
	// 模拟外部触发器忽略 token 写入：只看到新邮箱不得算认证写入成功。
	execSwitchTestSQL(t, db, "CREATE TRIGGER ignore_token BEFORE INSERT ON ItemTable WHEN NEW.key = 'antigravityUnifiedStateSync.oauthToken' BEGIN SELECT RAISE(IGNORE); END")
	result, updated := c.updateSwitchStateDB(context.Background(), model.HostTypeIDE, account)
	if updated || result.Status != model.SwitchTargetFailed || len(readSwitchTestRows(t, db)) != 0 {
		t.Fatal("failed readback committed partial native credentials")
	}
}

func TestCredentialCustomDirectoryAndFileOnlyOperations(t *testing.T) {
	for _, env := range []string{"", "GEMINI_DATA_DIR", "ANTIGRAVITY_DATA_DIR"} {
		t.Run(env, func(t *testing.T) {
			home := credentialSandbox(t)
			primary := filepath.Join(home, ".gemini", "jetski-standalone-oauth-token")
			if env != "" {
				dir := filepath.Join(home, "custom")
				t.Setenv(env, dir)
				primary = filepath.Join(dir, "jetski-standalone-oauth-token")
				writeCredentialFixture(t, primary, []byte(`{"unknown":9007199254740993,"token":{"provider_state":9007199254740995}}`))
				if env == "ANTIGRAVITY_DATA_DIR" {
					t.Setenv("GEMINI_DATA_DIR", filepath.Join(home, "ignored"))
				}
			}
			unrelated := filepath.Join(home, ".gemini", "oauth_creds.json")
			writeCredentialFixture(t, unrelated, []byte("unrelated-cli-credential"))
			account := model.AccountInfo{Profile: model.AccountProfile{Email: "target@example.com"}, Tokens: model.OAuthTokens{AccessToken: "token"}}
			c := &AccountSwitchCoordinator{}
			result, written, rollbackErr := c.updateSwitchSharedFile(t.Context(), account)
			if !written || result.Status != model.SwitchTargetConfigured || rollbackErr != nil {
				t.Fatalf("shared credential update failed: status=%v rollback=%v", result.Status, rollbackErr)
			}
			if data, err := os.ReadFile(unrelated); err != nil || string(data) != "unrelated-cli-credential" {
				t.Fatal("Antigravity switch touched generic CLI credentials")
			}
			if env != "" {
				fields, token, err := readAppCliCredential(primary)
				if err != nil || string(fields["unknown"]) != "9007199254740993" || string(token["provider_state"]) != "9007199254740995" {
					t.Fatal("credential update changed opaque provider metadata")
				}
			}
			if resolveJetskiStandaloneTokenFile(home) != primary {
				t.Fatal("incorrect primary path")
			}
			email, err := readCredentialFileEmail(primary)
			if err != nil || email != account.Profile.Email {
				t.Fatal("custom OAuth file was not written")
			}
			if !c.verifySharedCredentialToken(account) || result.ActualEmail == nil || *result.ActualEmail != account.Profile.Email {
				t.Fatal("verification did not use the custom OAuth path")
			}
			if result, written := c.updateSwitchStateDB(context.Background(), model.HostTypeIDE, account); written || result.Status != model.SwitchTargetNotAvailable {
				t.Fatal("missing native DB should not depend on system backend or be created")
			}
			idePath, err := statedb.ResolveStateDbPath(model.HostTypeIDE)
			if err != nil || idePath == "" {
				t.Fatal("IDE path is not canonical")
			}
		})
	}
}

func TestCredentialUnreadableFileFailsClosed(t *testing.T) {
	home := credentialSandbox(t)
	primary := resolveJetskiStandaloneTokenFile(home)
	writeCredentialFixture(t, primary, []byte("original-secret"))
	if err := os.Chmod(primary, 0000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(primary, 0600) })
	if _, err := os.ReadFile(primary); err == nil {
		t.Skip("this platform/user can read a mode-000 file")
	}
	if snapshot, err := captureFile(primary); err == nil || snapshot.OriginalBytes != nil {
		t.Fatal("unreadable existing file became an empty snapshot")
	}
	c := &AccountSwitchCoordinator{}
	result, written, _ := c.updateSwitchSharedFile(context.Background(), model.AccountInfo{Profile: model.AccountProfile{Email: "target@example.com"}, Tokens: model.OAuthTokens{AccessToken: "token"}})
	if written || result.Status != model.SwitchTargetFailed {
		t.Fatal("unreadable file was not rejected locally")
	}
}

func TestCredentialMissingTokenDoesNotReusePreviousAccount(t *testing.T) {
	home := credentialSandbox(t)
	primary := resolveJetskiStandaloneTokenFile(home)
	original := []byte(`{"email":"previous@example.com","access_token":"previous-token"}`)
	writeCredentialFixture(t, primary, original)
	account := model.AccountInfo{Profile: model.AccountProfile{Email: "target@example.com"}}
	c := &AccountSwitchCoordinator{}
	result, written, rollbackErr := c.updateSwitchSharedFile(t.Context(), account)
	if written || result.Status != model.SwitchTargetFailed || rollbackErr != nil {
		t.Fatal("missing target token must not borrow the previous account's token")
	}
	got, err := os.ReadFile(primary)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatal("rejected token update modified credentials")
	}
}

func TestCredentialFileSnapshotFailureAndAttemptedRollback(t *testing.T) {
	home := credentialSandbox(t)
	primary := resolveJetskiStandaloneTokenFile(home)
	original := []byte(`{"access_token":"old"}`)
	writeCredentialFixture(t, primary, original)
	badFile := filepath.Join(home, ".gemini", "oauth_credentials.json")
	if err := os.Mkdir(badFile, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := captureFile(badFile); err == nil {
		t.Fatal("non-regular credential snapshot accepted")
	}
	got, _ := os.ReadFile(primary)
	if !bytes.Equal(got, original) {
		t.Fatal("partial capture failure wrote the primary")
	}
	file, err := captureFile(primary)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := &SwitchOriginalState{Files: []FileSnapshot{file}}
	defer snapshot.clear()
	writeCredentialFixture(t, primary, []byte("external"))
	if err := snapshot.Rollback(); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(primary)
	if string(got) != "external" {
		t.Fatal("unattempted file was restored")
	}
	if err := snapshot.beforeFileWrite(primary); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(primary); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(primary, 0700); err != nil {
		t.Fatal(err)
	}
	if err := snapshot.Rollback(); err == nil {
		t.Fatal("file restore failure was swallowed")
	}
}
