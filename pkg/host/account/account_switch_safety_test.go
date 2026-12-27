package account

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/test/itemtable"
)

type fakeSwitchCredentials struct {
	captureErr, injectErr, restoreErr error
	captures, injections, restores    int
	onInject                          func()
	payload                           string
	restoreContextErr                 error
}

func (f *fakeSwitchCredentials) Capture(context.Context) (*SystemCredentialSnapshot, error) {
	f.captures++
	if f.captureErr != nil {
		return nil, f.captureErr
	}
	return &SystemCredentialSnapshot{Backend: "fake", Existed: f.payload != "", OriginalBytes: []byte(f.payload)}, nil
}
func (f *fakeSwitchCredentials) Inject(_ context.Context, acc model.AccountInfo) error {
	f.injections++
	f.payload = BuildCredentialPayload(acc, false)
	if f.onInject != nil {
		f.onInject()
	}
	return f.injectErr
}
func (f *fakeSwitchCredentials) Restore(ctx context.Context, snapshot *SystemCredentialSnapshot) error {
	f.restoreContextErr = ctx.Err()
	if f.restoreErr == nil {
		f.payload = string(snapshot.OriginalBytes)
	}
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
		"ANTIGRAVITY_DATA_DIR": "", "GEMINI_DATA_DIR": "", "AGY_CLI_FORCE_FILE_TOKEN_STORAGE": "",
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

func TestSwitchIDEStateDBIsNotRuntimeConfirmation(t *testing.T) {
	for _, running := range []bool{false, true} {
		t.Run(fmt.Sprintf("running=%t", running), func(t *testing.T) {
			home := credentialSandbox(t)
			c, account := switchSafetyCoordinator(t, home, &fakeSwitchCredentials{})
			path, _ := statedb.ResolveStateDbPath(model.HostTypeIDE)
			db := itemtable.Open(t, path)
			itemtable.Exec(t, db, itemtable.Schema)
			if running {
				var processes []host.ProcessSnapshot
				fixtures, _ := switchRestartFixture(t, home, c, func(context.Context) ([]host.ProcessSnapshot, error) { return processes, nil })
				processes = []host.ProcessSnapshot{fixtures[model.HostTypeIDE]}
			}
			report, err := c.ExecuteSwitch(model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToIDE: true}, nil)
			if err != nil || report.IDEWasRunning != running || !report.PrimaryAccountUpdated || report.OverallStatus != model.SwitchOverallSuccess ||
				report.Targets["ide"].Status != model.SwitchTargetConfigured || report.ErrorMessage != nil || report.AppCli.Message != nil {
				t.Fatalf("unexpected IDE confirmation or warning: report=%+v err=%v", report, err)
			}
		})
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

type oauthFixture func(*http.Request) string

func (f oauthFixture) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(f(req)))}, nil
}

func fixtureOAuth(t *testing.T, handler oauthFixture) *auth.OAuthFlowManager {
	t.Helper()
	clients := network.NewRegistry()
	t.Cleanup(clients.Close)
	clients.GlobalAPIClient().Transport = handler
	return auth.NewOAuthFlowManager(clients, func() string { return network.CloudCodeUserAgent("2.42.0", "hub") })
}

func TestSwitchChecksAICodeBeforeWritingHost(t *testing.T) {
	for _, tc := range []struct {
		name, scope, tier string
		blocked           bool
	}{
		{"缺少权限", "email profile", model.TierPro, true},
		{"未返回权限", "", model.TierFree, false},
		{"明确授权", "email https://www.googleapis.com/auth/aicode", model.TierFree, false},
		{"企业账号", "email", model.TierEnterprise, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := credentialSandbox(t)
			backend := &fakeSwitchCredentials{}
			c, target := switchSafetyCoordinator(t, home, backend)
			target.Profile.Tier = tc.tier
			target.Tokens.RefreshToken = "old-grant"
			primary := model.AccountInfo{ID: "keep", Profile: model.AccountProfile{Email: "keep@example.org"}, Tokens: model.OAuthTokens{AccessToken: "keep"}, IsActive: true}
			if err := c.accountStore.SaveAccounts([]model.AccountInfo{primary, target}); err != nil {
				t.Fatal(err)
			}
			calls := 0
			c.oauthManager = fixtureOAuth(t, func(r *http.Request) string {
				calls++
				if r.Method == http.MethodGet {
					return `{"email":"target@example.com"}`
				}
				if r.FormValue("refresh_token") == "new-grant" {
					return `{"access_token":"upgraded","expires_in":3600,"scope":"email https://www.googleapis.com/auth/aicode"}`
				}
				return fmt.Sprintf(`{"access_token":"fresh","expires_in":3600,"scope":%q}`, tc.scope)
			})
			syncer := NewHostAccountSyncService(c.credentials, c.accountStore, c.hostManager, nil)
			syncer.RecordObservedHostEmail(model.HostTypeIDE, primary.Profile.Email)
			c.BeforeApply = syncer.PrepareForSwitch
			req := model.AccountSwitchRequest{TargetAccountID: target.ID, ApplyToIDE: true, RestartIDE: true}
			report, err := c.ExecuteSwitch(req, nil)
			if !tc.blocked {
				if err != nil || !report.PrimaryAccountUpdated || backend.injections != 1 {
					t.Fatalf("可切换账号被拦截，错误 %v", err)
				}
				return
			}
			if !errors.Is(err, ErrMissingAICodeScope) || report != nil {
				t.Fatalf("未在切号前报告缺少权限，错误 %v", err)
			}
			_, err = c.ExecuteSwitch(req, nil)
			stored := c.accountStore.GetAccountByEmail(target.Profile.Email)
			if !errors.Is(err, ErrMissingAICodeScope) || calls != 1 || !NeedsAICodeReauth(*stored) || stored.Status != target.Status ||
				backend.captures != 0 || backend.injections != 0 || fileExists(personalSlot.file(home)) || c.accountStore.GetActiveAccountID() != primary.ID {
				t.Fatal("缺权限时重复刷新、写入宿主或改变主账号和调度状态")
			}
			if syncer.ObservedHostEmail(model.HostTypeIDE) != primary.Profile.Email {
				t.Fatal("校验失败时清除了仍然生效的宿主身份")
			}
			// 在 Studio 重新授权补齐同邮箱的权限后，再次切换必须使用新授权。
			target.Tokens.RefreshToken = "new-grant"
			target.Tokens.AccessToken = "upgraded"
			target.Tokens.AICodeScope = model.AICodeScopeGranted
			if err := c.accountStore.ImportAuthenticatedAccount(target); err != nil {
				t.Fatal(err)
			}
			report, err = c.ExecuteSwitch(req, nil)
			_, access, refresh, _ := ParseSystemCredentialPayload([]byte(backend.payload))
			if err != nil || report == nil || !report.PrimaryAccountUpdated || access != "upgraded" || refresh != "new-grant" || !c.verifySharedCredentialToken(report.AppliedAccount) {
				t.Fatalf("再次切号未使用补齐权限后的授权，错误 %v", err)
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
	if profile := parseAppCliCredentialProfile(path); profile == nil || profile.Email != "target@example.com" {
		t.Fatal("未识别 id_token_email")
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

type fakeKeychain struct {
	*fakeSwitchCredentials
	unified *fakeSwitchCredentials
}

func (f fakeKeychain) unifiedStore() SystemCredentialStore { return f.unified }

// #62：直连 App 只有统一登录钥匙串，旧进程退出时重新发布标记，重开 9 秒后才写入登录身份。
func TestSwitchAppFromUnifiedSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		home := credentialSandbox(t)
		old := "go-keyring-base64:" + base64.StdEncoding.EncodeToString([]byte(`{
			"token":{"access_token":"old","token_type":"Bearer","refresh_token":"old-refresh","expiry":"2026-12-21T04:03:26.000000+00:00"},
			"auth_method":"consumer","unified":true,"id_token_email":"old@example.com","writer_id":"fixture"
		}`))
		backend := fakeKeychain{&fakeSwitchCredentials{}, &fakeSwitchCredentials{payload: old}}
		c, account := switchSafetyCoordinator(t, home, backend)
		dir := filepath.Join(home, "custom")
		t.Setenv("ANTIGRAVITY_DATA_DIR", dir)
		marker := filepath.Join(dir, "antigravity-unified-session")
		storage, err := statedb.ResolveAppStoragePath()
		if err != nil {
			t.Fatal(err)
		}
		scope := filepath.Join(filepath.Dir(storage), "credential-user-scope")
		writeCredentialFixture(t, storage, []byte(`{"agy.onboarding.lastLoginUsername":"old@example.com"}`))
		if err := os.Chtimes(storage, time.Unix(1, 0), time.Unix(1, 0)); err != nil {
			t.Fatal(err)
		}
		publishOldSession := func() {
			writeCredentialFixture(t, marker, nil)
			writeCredentialFixture(t, scope, []byte("old-scope"))
		}
		publishOldSession()
		if got := c.credentials.readCachedSystemCredentialEmail(t.Context()); got != "old@example.com" {
			t.Error("未识别没有 ID token 的统一登录钥匙串")
		}
		var processes []host.ProcessSnapshot
		var launched time.Time
		var app host.ProcessSnapshot
		fixtures, controller := switchRestartFixture(t, home, c, func(context.Context) ([]host.ProcessSnapshot, error) {
			if !launched.IsZero() && time.Since(launched) >= 9*time.Second && len(processes) == 0 {
				processes = []host.ProcessSnapshot{host.NewTestProcessSnapshotFull(2147483570, app.CommandLine, app.ExecutablePath(), 200)}
				payload := backend.payload
				if fileExists(marker) {
					payload = backend.unified.payload
				}
				email, _, _, _ := ParseSystemCredentialPayload([]byte(payload))
				writeCredentialFixture(t, storage, []byte(`{"agy.onboarding.lastLoginUsername":"`+email+`"}`))
			}
			return processes, nil
		})
		app = fixtures[model.HostTypeApp]
		processes = []host.ProcessSnapshot{app}
		controller.onTerminate = func(int) { processes = nil; publishOldSession() }
		c.processManager.SetLaunchHostHookForTest(func(context.Context, model.HostType) error {
			for _, path := range []string{marker, scope} {
				if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("重启前仍指向旧登录 %s", filepath.Base(path))
				}
			}
			if backend.unified.payload != old || !c.verifySharedCredentialToken(account) || c.credentials.readCachedSystemCredentialEmail(t.Context()) != account.Profile.Email {
				t.Error("个人授权和统一授权混用")
			}
			if got, _ := statedb.ReadAppStorageEmail(storage); got != "old@example.com" {
				t.Error("Studio 不能自行改写 App 上次登录记录冒充确认")
			}
			launched = time.Now()
			return nil
		})
		report, err := c.ExecuteSwitch(model.AccountSwitchRequest{TargetAccountID: account.ID, ApplyToAppCli: true, RestartApp: true}, nil)
		if err != nil || !report.PrimaryAccountUpdated || report.Targets["app"].Status != model.SwitchTargetConfirmed {
			t.Fatalf("直连 App 延迟启动后未确认目标账号，状态 %v，错误 %v", report.Targets["app"].Status, err)
		}
	})
}

func TestSwitchUnifiedAndPersonalCredentials(t *testing.T) {
	for _, fileOnly := range []bool{false, true} {
		t.Run(fmt.Sprintf("fileOnly=%v", fileOnly), func(t *testing.T) {
			home := credentialSandbox(t)
			t.Setenv("AGY_CLI_FORCE_FILE_TOKEN_STORAGE", fmt.Sprint(fileOnly))
			entries := make(map[string]*SystemCredentialSnapshot)
			backend := &WindowsCredentialStore{
				read: func(target string) (*SystemCredentialSnapshot, error) {
					if entry := entries[target]; entry != nil {
						return cloneCredential(entry), nil
					}
					return nil, errWindowsCredentialNotFound
				},
				write: func(entry *SystemCredentialSnapshot) error {
					entries[entry.Windows.TargetName] = cloneCredential(entry)
					return nil
				},
			}
			c, personal := switchSafetyCoordinator(t, home, backend)
			unified := personal
			unified.ID, unified.Profile.Email = "unified", "other@example.com"
			id := "fixture." + base64.RawURLEncoding.EncodeToString([]byte(`{"aud":"`+unifiedClientID+`"}`)) + ".fixture"
			unified.Tokens.IDToken = &id
			unified.Tokens.AICodeScope = model.AICodeScopeMissing
			unified.Tokens.AccessToken, unified.Tokens.RefreshToken = "other-token", "other-refresh"
			if err := c.accountStore.SaveAccount(unified); err != nil {
				t.Fatal(err)
			}
			for _, target := range []model.AccountInfo{personal, unified, personal} {
				report, err := c.ExecuteSwitch(model.AccountSwitchRequest{TargetAccountID: target.ID, ApplyToAppCli: true}, nil)
				if err != nil || report.OverallStatus != model.SwitchOverallSuccess || !report.PrimaryAccountUpdated {
					t.Fatalf("未完成 %s 切换，错误 %v", target.ID, err)
				}
				if got := c.credentials.ReadConfiguredHostEmail(t.Context(), model.HostTypeCLI); got != target.Profile.Email {
					t.Errorf("切换后意外沿用其他账号，目标 %s", target.ID)
				}
				if got := findAvailableRefreshToken(unified.Profile.Email); got != "" {
					t.Fatal("个人授权续期不能借用统一登录的令牌")
				}
				if target.ID == unified.ID {
					if got := findAvailableRefreshToken(personal.Profile.Email); got != "" {
						t.Fatal("统一登录时读到了未激活的个人授权")
					}
					marker := "antigravity-unified-session"
					if fileOnly {
						marker = "jetski-standalone-oauth-token-unified-session"
					}
					if !fileExists(filepath.Join(home, ".gemini", marker)) {
						t.Fatal("未激活正确的登录标记")
					}
				}
			}
			if fileOnly {
				if len(entries) != 0 {
					t.Fatal("纯文件模式触碰了系统凭据")
				}
				return
			}
			entry := entries["gemini:antigravity-unified"]
			if entry == nil || entry.Windows.UserName != "antigravity-unified" || !bytes.Contains(entry.OriginalBytes, []byte(`"unified":true`)) {
				t.Fatal("未保留正确的统一凭据")
			}
			if err := backend.Restore(t.Context(), entry); err == nil {
				t.Fatal("统一凭据快照不得恢复到个人凭据")
			}
		})
	}
}

func TestSwitchKeepsPreviousSessionWhenActivationFails(t *testing.T) {
	for _, cause := range []string{"system", "marker", "scope"} {
		t.Run(cause, func(t *testing.T) {
			home := credentialSandbox(t)
			api := &fakeSwitchCredentials{payload: "original"}
			c, target := switchSafetyCoordinator(t, home, api)
			marker := filepath.Join(home, ".gemini", "antigravity-unified-session")
			dir, err := statedb.ResolveCurrentHostUserDataDir(model.HostTypeApp)
			if err != nil {
				t.Fatal(err)
			}
			scope := filepath.Join(dir, "credential-user-scope")
			writeCredentialFixture(t, marker, nil)
			writeCredentialFixture(t, scope, []byte("old-scope"))
			original := []byte(`{"email":"previous@example.com"}`)
			writeCredentialFixture(t, personalSlot.file(home), original)
			if cause == "system" {
				api.injectErr = errors.New("denied")
			} else {
				path := map[string]string{"scope": scope, "marker": marker}[cause]
				if err := os.Chmod(path, 0400); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(path, 0600) })
			}
			report, err := c.ExecuteSwitch(model.AccountSwitchRequest{TargetAccountID: target.ID, ApplyToAppCli: true}, nil)
			if err != nil || report.PrimaryAccountUpdated || report.OverallStatus != model.SwitchOverallError {
				t.Fatalf("无生效凭据时错误提交主号，状态 %v，错误 %v", report.OverallStatus, err)
			}
			if got, err := os.ReadFile(personalSlot.file(home)); err != nil || !bytes.Equal(got, original) || api.restores != 1 || api.payload != "original" {
				t.Error("未恢复本轮尚未生效的凭据，或重复回滚")
			}
			if got, err := os.ReadFile(scope); err != nil || string(got) != "old-scope" || !fileExists(marker) {
				t.Error("激活失败未保留原登录标记或用户作用域")
			}
		})
	}
}

func TestSwitchAppRequiresFreshLoginEvidence(t *testing.T) {
	for _, changed := range []bool{false, true} {
		t.Run(fmt.Sprintf("changed=%v", changed), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				home := credentialSandbox(t)
				c, account := switchSafetyCoordinator(t, home, &fakeSwitchCredentials{})
				path, err := statedb.ResolveAppStoragePath()
				if err != nil {
					t.Fatal(err)
				}
				writeCredentialFixture(t, path, []byte(`{"agy.onboarding.lastLoginUsername":"target@example.com"}`))
				_, before := c.credentials.readAppStorageEmailWithTime()
				want := model.SwitchTargetPendingRestart
				if changed {
					writeCredentialFixture(t, path, []byte(`{"agy.onboarding.lastLoginUsername":"previous@example.com"}`))
					if err := os.Chtimes(path, before, before.Add(time.Second)); err != nil {
						t.Fatal(err)
					}
					want = model.SwitchTargetFailed
				}
				var running []host.ProcessSnapshot
				fixtures, _ := switchRestartFixture(t, home, c, func(context.Context) ([]host.ProcessSnapshot, error) { return running, nil })
				running = []host.ProcessSnapshot{fixtures[model.HostTypeApp]}
				item, _ := c.verifySwitchHostRuntime(t.Context(), model.HostTypeApp, account.Profile.Email, true, before, switchTargetResult(model.SwitchTargetConfigured, ""), nil)
				if item.Status != want || changed && (item.ActualEmail == nil || *item.ActualEmail != "previous@example.com") {
					t.Fatalf("App 核验状态 %s，期望 %s", item.Status, want)
				}
			})
		})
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
	db := itemtable.Open(t, appPath)
	itemtable.Exec(t, db, itemtable.Schema)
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
			db := itemtable.Open(t, idePath)
			itemtable.Exec(t, db, itemtable.Schema)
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
	db := itemtable.Open(t, path)
	itemtable.Exec(t, db, itemtable.Schema)
	// 模拟外部触发器忽略 token 写入：只看到新邮箱不得算认证写入成功。
	itemtable.Exec(t, db, "CREATE TRIGGER ignore_token BEFORE INSERT ON ItemTable WHEN NEW.key = 'antigravityUnifiedStateSync.oauthToken' BEGIN SELECT RAISE(IGNORE); END")
	result, updated := c.updateSwitchStateDB(context.Background(), model.HostTypeIDE, account)
	if updated || result.Status != model.SwitchTargetFailed || len(itemtable.Rows(t, db)) != 0 {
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
			result, written, rollbackErr := c.updateSwitchSharedFile(t.Context(), account, &SwitchOriginalState{})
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
			if profile := parseAppCliCredentialProfile(primary); profile == nil || profile.Email != account.Profile.Email {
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
	result, written, _ := c.updateSwitchSharedFile(context.Background(), model.AccountInfo{Profile: model.AccountProfile{Email: "target@example.com"}, Tokens: model.OAuthTokens{AccessToken: "token"}}, &SwitchOriginalState{})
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
	result, written, rollbackErr := c.updateSwitchSharedFile(t.Context(), account, &SwitchOriginalState{})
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
