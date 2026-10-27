package host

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

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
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

func credentialSandbox(t *testing.T, backend SystemCredentialStore) string {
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
	original := DefaultSystemCredentialStore
	DefaultSystemCredentialStore = backend
	t.Cleanup(func() { DefaultSystemCredentialStore = original })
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

func switchSafetyCoordinator(t *testing.T, home string) (*AccountSwitchCoordinator, model.AccountInfo) {
	t.Helper()
	accounts, err := store.NewAccountStore(store.NewAppDataPaths(filepath.Join(home, "accounts")))
	if err != nil {
		t.Fatal(err)
	}
	account := model.AccountInfo{ID: "target", Profile: model.AccountProfile{Email: "target@example.com"}, Tokens: model.OAuthTokens{AccessToken: "target-token", ExpiryTimestamp: time.Now().Add(time.Hour).UnixMilli()}}
	if err := accounts.SaveAccount(account); err != nil {
		t.Fatal(err)
	}
	emptyScan := func(context.Context) ([]ProcessSnapshot, error) { return nil, nil }
	hosts := NewHostManager()
	hosts.scanProcessesHook = emptyScan
	return &AccountSwitchCoordinator{accountStore: accounts, processManager: &ProcessManager{scanProcesses: emptyScan}, hostManager: hosts}, account
}

func TestSwitchIDEUpdatesSharedCredentialsAndStudioPrimary(t *testing.T) {
	api := &fakeSwitchCredentials{}
	home := credentialSandbox(t, api)
	c, account := switchSafetyCoordinator(t, home)
	previous := model.AccountInfo{ID: "previous", Profile: model.AccountProfile{Email: "previous@example.com"}, Tokens: model.OAuthTokens{AccessToken: "previous-token"}, IsActive: true}
	if err := c.accountStore.SaveAccount(previous); err != nil {
		t.Fatal(err)
	}
	report, err := c.ExecuteSwitch(model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToIDE: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if api.injections != 1 || !c.verifySharedCredentialToken(account) || c.accountStore.GetActiveAccountID() != account.ID {
		t.Fatal("IDE request did not update shared credentials and Studio primary")
	}
	if report.OverallStatus != model.SwitchOverallWarning || report.IDE.Status == model.SwitchTargetConfirmed || report.AppCli.Status == model.SwitchTargetConfirmed {
		t.Fatal("unobserved runtimes were reported as confirmed")
	}
	// 旧宿主进程的后续同步不得把 Studio 主账号切回去。
	sync := NewHostAccountSyncService(c.accountStore, nil, nil)
	sync.importHostAccount(previous.Profile.Email, "", "", model.TierPro, true)
	if c.accountStore.GetActiveAccountID() != account.ID {
		t.Fatal("host observation replaced the chosen Studio primary")
	}
}

func TestSwitchRejectsPlaceholderAndExpiredCredentials(t *testing.T) {
	for _, placeholder := range []bool{false, true} {
		t.Run(fmt.Sprint(placeholder), func(t *testing.T) {
			api := &fakeSwitchCredentials{}
			home := credentialSandbox(t, api)
			c, account := switchSafetyCoordinator(t, home)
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
	home := credentialSandbox(t, &fakeSwitchCredentials{})
	path := resolveJetskiStandaloneTokenFile(home)
	writeCredentialFixture(t, path, []byte(`{"token":{"refresh_token":"unattributed"}}`))
	if token := findAvailableRefreshToken("target@example.com"); token != "" {
		t.Fatal("unattributed token was attached to a host account")
	}
	writeCredentialFixture(t, path, []byte(`{"email":"target@example.com","token":{"refresh_token":"matching"}}`))
	if token := findAvailableRefreshToken("target@example.com"); token != "matching" {
		t.Fatal("matching credential was not recovered")
	}
}

func TestSwitchSnapshotFailureStopsBeforeWrites(t *testing.T) {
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
			home := credentialSandbox(t, backend)
			primary := primaryAppCliCredentialFile(home)
			original := []byte(`{"email":"old@example.com","access_token":"old-token"}`)
			writeCredentialFixture(t, primary, original)
			if cause == "file" {
				if err := os.MkdirAll(filepath.Join(store.NewAppDataPaths().SharedRuntimeDir(), "active-account.json"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			c, account := switchSafetyCoordinator(t, home)
			report, err := c.ExecuteSwitch(model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true, ApplyToIDE: true}, func(string) { t.Fatal("snapshot failure reached later stages") })
			if err == nil || report.OverallStatus != model.SwitchOverallError {
				t.Fatal("snapshot failure was not returned")
			}
			if cause == "unsupported" && !errors.Is(err, ErrSystemCredentialUnsupported) {
				t.Fatal(err)
			}
			got, err := os.ReadFile(primary)
			if err != nil || !bytes.Equal(got, original) {
				t.Fatal("snapshot failure modified credentials")
			}
			if api.injections != 0 || api.restores != 0 {
				t.Fatal("snapshot failure attempted a system write or restore")
			}
		})
	}
}

func TestSwitchPartialWriteRollbackReportsErrors(t *testing.T) {
	api := &fakeSwitchCredentials{injectErr: errors.New("partial injection failed"), restoreErr: errors.New("restore denied")}
	home := credentialSandbox(t, api)
	primary := primaryAppCliCredentialFile(home)
	original := []byte(`{"email":"old@example.com","access_token":"old-token"}`)
	writeCredentialFixture(t, primary, original)
	active := filepath.Join(store.NewAppDataPaths().SharedRuntimeDir(), "active-account.json")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	api.onInject = func() {
		writeCredentialFixture(t, active, []byte("external change"))
		cancel()
	}
	c, account := switchSafetyCoordinator(t, home)
	report, err := c.ExecuteSwitchContext(ctx, model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true}, nil)
	if err == nil || !strings.Contains(err.Error(), "partial injection failed") || !errors.Is(err, api.restoreErr) {
		t.Fatalf("lost original/rollback error: %v", err)
	}
	if !errors.Is(err, ErrSwitchRollbackIncomplete) || !errors.Is(err, context.Canceled) {
		t.Fatalf("rollback marker or cancellation cause lost: %v", err)
	}
	if report.ErrorMessage == nil || !strings.Contains(*report.ErrorMessage, "回滚不完整") {
		t.Fatal("report hid rollback error")
	}
	if api.injections != 1 || api.restores != 1 {
		t.Fatal("failed write attempt was not restored")
	}
	got, _ := os.ReadFile(primary)
	if !bytes.Equal(got, original) {
		t.Fatal("earlier file writes were not rolled back")
	}
	got, _ = os.ReadFile(active)
	if string(got) != "external change" {
		t.Fatal("rollback touched an unattempted active-account file")
	}
}

func TestSwitchFailedVerificationDoesNotCommit(t *testing.T) {
	home := credentialSandbox(t, &fakeSwitchCredentials{})
	c, account := switchSafetyCoordinator(t, home)
	beforeID := c.accountStore.GetActiveAccountID()
	accountFile := store.NewAppDataPaths(filepath.Join(home, "accounts")).AccountsFile()
	before, err := os.ReadFile(accountFile)
	if err != nil {
		t.Fatal(err)
	}
	msg := "runtime still has old account"
	report := &model.AccountSwitchReport{
		IDE:    model.AccountSwitchTargetResult{Status: model.SwitchTargetConfigured},
		AppCli: model.AccountSwitchTargetResult{Status: model.SwitchTargetFailed, Message: &msg},
	}
	snapshot := &SwitchOriginalState{}
	if err := c.commitVerifiedSwitch(report, account, true, snapshot); err == nil || !strings.Contains(err.Error(), msg) {
		t.Fatal("verification failure was ignored")
	}
	if snapshot.AccountWriteAttempted || c.accountStore.GetActiveAccountID() != beforeID {
		t.Fatal("verification failure committed active account")
	}
	after, _ := os.ReadFile(accountFile)
	if !bytes.Equal(before, after) {
		t.Fatal("verification failure wrote account store")
	}
}

func TestCredentialCustomDirectoryAndFileOnlyOperations(t *testing.T) {
	for _, env := range []string{"", "GEMINI_DATA_DIR", "ANTIGRAVITY_DATA_DIR"} {
		t.Run(env, func(t *testing.T) {
			home := credentialSandbox(t, &NoOpCredentialStore{})
			primary := filepath.Join(home, ".gemini", "jetski-standalone-oauth-token")
			if env != "" {
				dir := filepath.Join(home, "custom")
				t.Setenv(env, dir)
				primary = filepath.Join(dir, "jetski-standalone-oauth-token")
				if env == "ANTIGRAVITY_DATA_DIR" {
					t.Setenv("GEMINI_DATA_DIR", filepath.Join(home, "ignored"))
				}
			}
			unrelated := filepath.Join(home, ".gemini", "oauth_creds.json")
			writeCredentialFixture(t, unrelated, []byte("unrelated-cli-credential"))
			account := model.AccountInfo{Profile: model.AccountProfile{Email: "target@example.com"}, Tokens: model.OAuthTokens{AccessToken: "token"}}
			if err := syncAppCliCredentialFiles(home, account); err != nil {
				t.Fatal(err)
			}
			if data, err := os.ReadFile(unrelated); err != nil || string(data) != "unrelated-cli-credential" {
				t.Fatal("Antigravity switch touched generic CLI credentials")
			}
			if primaryAppCliCredentialFile(home) != primary {
				t.Fatal("incorrect primary path")
			}
			email, err := readCredentialFileEmail(primary)
			if err != nil || email != account.Profile.Email {
				t.Fatal("custom OAuth file was not written")
			}
			c := &AccountSwitchCoordinator{}
			if !c.verifySharedCredentialToken(account) || c.readAppCliConfiguredEmail() != account.Profile.Email {
				t.Fatal("verification did not use the custom OAuth path")
			}
			if filepath.Dir(resolveJetskiStandaloneTokenFile(home)) != filepath.Dir(primary) {
				t.Fatal("projection uses a different directory")
			}
			snapshot, err := c.captureOriginalState(true, false)
			if err != nil {
				t.Fatalf("IDE-only snapshots must not depend on system backend: %v", err)
			}
			defer snapshot.clear()
			idePath, err := ResolveStateDbPath(model.HostTypeIDE)
			if err != nil || c.resolveIdeStateDbFile() != idePath {
				t.Fatal("IDE path is not canonical")
			}
		})
	}
}

func TestCredentialUnreadableFileFailsClosed(t *testing.T) {
	home := credentialSandbox(t, &fakeSwitchCredentials{})
	primary := primaryAppCliCredentialFile(home)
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
	if _, err := (&AccountSwitchCoordinator{}).captureOriginalState(false, true); err == nil {
		t.Fatal("unreadable file did not abort transaction capture")
	}
}

func TestCredentialMissingTokenDoesNotReusePreviousAccount(t *testing.T) {
	home := credentialSandbox(t, &NoOpCredentialStore{})
	primary := primaryAppCliCredentialFile(home)
	original := []byte(`{"email":"previous@example.com","access_token":"previous-token"}`)
	writeCredentialFixture(t, primary, original)
	account := model.AccountInfo{Profile: model.AccountProfile{Email: "target@example.com"}}
	if err := syncAppCliCredentialFiles(home, account); err == nil {
		t.Fatal("missing target token must not borrow the previous account's token")
	}
	got, err := os.ReadFile(primary)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatal("rejected token update modified credentials")
	}
}

func TestCredentialFileSnapshotFailureAndAttemptedRollback(t *testing.T) {
	home := credentialSandbox(t, &NoOpCredentialStore{})
	primary := primaryAppCliCredentialFile(home)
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
