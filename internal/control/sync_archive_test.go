package control

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/cli"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func TestControlSyncArchiveCLIAndMCPRoundTrip(t *testing.T) {
	const (
		syncPass   = "cli-sync-pass-987654"
		bookMaster = "cli-book-master-123456"
		rtSecret   = "rt-control-top-secret"
		loginPwd   = "login-pwd-top-secret"
		totpSecret = "JBSWY3DPEHPK3PXP"
	)
	t.Setenv("STUDIO_SYNC_TEST_PASS", syncPass)
	t.Setenv("STUDIO_SYNC_TEST_BOOK", bookMaster)

	src := newTestControlHarness(t)
	if err := src.svc.SaveAccount(model.AccountInfo{
		ID: "acc-src", Profile: model.AccountProfile{Email: "migrate@example.com", Name: "Migrate"},
		Tokens: model.OAuthTokens{RefreshToken: rtSecret, TokenType: "Bearer"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := src.configStore.Update(func(c *model.AppConfig) error {
		c.ExternalBrowser = model.ExternalBrowserConfig{
			LaunchURLs: []string{"https://mail.google.com", "https://ipinfo.io"},
			ManagedProfiles: []model.ManagedBrowserProfile{{
				ID: "bp_src_1", BrowserID: "chrome", Name: "Migrate Profile", CreatedAt: 100,
				ProxyMode: model.BrowserProxyModeSystem, TimezoneMode: model.BrowserTimezoneModeAuto,
			}},
			AccountBindings: map[string]model.BrowserLaunchTarget{
				"acc-src": {Mode: model.BrowserTargetManagedProfile, ProfileID: "bp_src_1"},
			},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	pb := service.DesktopPasswordBook(src.svc)
	if err := pb.Unlock(context.Background(), bookMaster, true); err != nil {
		t.Fatal(err)
	}
	pb.Lock()
	if _, _, err := pb.MergeEntries(context.Background(), bookMaster, []model.PasswordBookBackupEntry{{
		Email: "migrate@example.com", Password: loginPwd, TOTPSecret: totpSecret, Note: "migrated",
	}}, true, nil, nil); err != nil {
		t.Fatal(err)
	}

	archivePath := filepath.Join(t.TempDir(), "migration.agysync")
	code, env := runTestCLI(t, src,
		"sync", "export",
		"--output", archivePath,
		"--accounts=true",
		"--credentials=true",
		"--password-book=true",
		"--password-secrets=true",
		"--browser-profiles=true",
		"--passphrase-env", "STUDIO_SYNC_TEST_PASS",
		"--book-password-env", "STUDIO_SYNC_TEST_BOOK",
	)
	if code != 0 || !env.OK {
		t.Fatalf("cli sync export failed: code=%d env=%+v", code, env)
	}
	assertNoSecrets(t, string(env.Data), syncPass, bookMaster, rtSecret, loginPwd, totpSecret)

	// 在全新目标实例上通过 CLI inspect + confirm 守卫 + MCP studio_sync import 恢复
	dst := newTestControlHarness(t)
	dstPB := service.DesktopPasswordBook(dst.svc)
	if err := dstPB.Unlock(context.Background(), bookMaster, true); err != nil {
		t.Fatal(err)
	}
	dstPB.Lock()

	code, env = runTestCLI(t, dst,
		"sync", "inspect",
		"--file", archivePath,
		"--passphrase-env", "STUDIO_SYNC_TEST_PASS",
		"--book-password-env", "STUDIO_SYNC_TEST_BOOK",
	)
	if code != 0 || !env.OK {
		t.Fatalf("cli sync inspect failed: code=%d env=%+v", code, env)
	}
	assertNoSecrets(t, string(env.Data), syncPass, bookMaster, rtSecret, loginPwd, totpSecret)
	var inspected syncArchiveInspectResponse
	if err := json.Unmarshal(env.Data, &inspected); err != nil {
		t.Fatalf("decode inspect: %v", err)
	}
	if !inspected.HasAccounts || !inspected.HasAccountCredentials || !inspected.HasPasswordBook || !inspected.HasPasswordSecrets || !inspected.HasBrowserBundle || inspected.BrowserProfileCount != 1 {
		t.Fatalf("unexpected inspect summary: %+v", inspected)
	}

	// 缺少 --confirm 必须被拦截
	code, env = runTestCLI(t, dst,
		"sync", "import",
		"--file", archivePath,
		"--passphrase-env", "STUDIO_SYNC_TEST_PASS",
		"--book-password-env", "STUDIO_SYNC_TEST_BOOK",
	)
	if code == 0 || env.OK {
		t.Fatalf("expected import without --confirm to fail: code=%d env=%+v", code, env)
	}

	// 通过 MCP studio_sync import（confirm=true）完成恢复
	client := cli.NewClient(WithStatePath(dst.paths.ControlStateFile()), WithAutoStart(false))
	callPayload, err := json.Marshal(map[string]json.RawMessage{
		"action":                json.RawMessage(`"import"`),
		"file_path":             mustMarshalJSON(t, archivePath),
		"passphrase_env":        json.RawMessage(`"STUDIO_SYNC_TEST_PASS"`),
		"book_password_env":     json.RawMessage(`"STUDIO_SYNC_TEST_BOOK"`),
		"import_accounts":       json.RawMessage(`true`),
		"import_password_book":  json.RawMessage(`true`),
		"import_browser_bundle": json.RawMessage(`true`),
		"confirm":               json.RawMessage(`true`),
	})
	if err != nil {
		t.Fatal(err)
	}
	reqLine := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"studio_sync","arguments":` + string(callPayload) + `}}` + "\n"
	var out bytes.Buffer
	if err := cli.ServeMCPStdio(context.Background(), client, strings.NewReader(reqLine), &out); err != nil && err != io.EOF {
		t.Fatalf("serve mcp stdio: %v", err)
	}
	sc := bufio.NewScanner(&out)
	if !sc.Scan() {
		t.Fatalf("expected mcp response line, err=%v", sc.Err())
	}
	respLine := sc.Text()
	if strings.Contains(respLine, `"isError":true`) {
		t.Fatalf("mcp studio_sync import failed: %s", respLine)
	}
	assertNoSecrets(t, respLine, syncPass, bookMaster, rtSecret, loginPwd, totpSecret)

	// 验证目标设备已完整恢复账号 RT、密码本与浏览器环境
	accs := dst.svc.GetAccounts()
	if len(accs) != 1 || !accs[0].HasRefreshToken {
		t.Fatalf("expected restored account with RT, got %+v", accs)
	}
	rawAcc := dst.accountStore.GetAccountByEmail("migrate@example.com")
	if rawAcc == nil || rawAcc.Tokens.RefreshToken != rtSecret {
		t.Fatalf("expected persisted RT secret, raw=%+v", rawAcc)
	}
	browserCfg := dst.svc.GetConfig().ExternalBrowser
	if len(browserCfg.ManagedProfiles) != 1 || len(browserCfg.LaunchURLs) != 2 {
		t.Fatalf("expected restored browser bundle, got %+v", browserCfg)
	}
	entries, err := dstPB.ExportEntries(context.Background(), bookMaster, true, nil)
	if err != nil || len(entries) != 1 || entries[0].Password != loginPwd || entries[0].TOTPSecret != totpSecret {
		t.Fatalf("expected restored password book secrets, err=%v entries=%+v", err, entries)
	}
}

func assertNoSecrets(t *testing.T, text string, secrets ...string) {
	t.Helper()
	for _, s := range secrets {
		if strings.Contains(text, s) {
			t.Fatalf("response leaked secret %q: %s", s, text)
		}
	}
}

func mustMarshalJSON(t *testing.T, v string) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
