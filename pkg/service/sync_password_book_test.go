package service

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func boolPtr(v bool) *bool { return &v }

func seedPasswordBookMaster(t *testing.T, s *StudioService, master string, entries []model.PasswordBookBackupEntry) {
	t.Helper()
	book := DesktopPasswordBook(s)
	if err := book.Unlock(context.Background(), master, true); err != nil {
		t.Fatalf("unlock/create password book: %v", err)
	}
	book.Lock()
	if _, _, err := book.MergeEntries(context.Background(), master, entries, true, nil, nil); err != nil {
		t.Fatalf("seed password book entries: %v", err)
	}
}

func TestSyncPasswordBookAndBrowserBundleRoundTrip(t *testing.T) {
	const (
		archivePass = "archive-secret-pass"
		bookMaster  = "book-master-pass-1"
		dstMaster   = "book-master-pass-2"
	)
	src := browserSyncDevice(t, "acc-1", "alice@example.com")
	addBrowserSyncAccount(t, src, "acc-2", "bob@example.com")
	if err := src.SaveAccount(model.AccountInfo{
		ID: "acc-1", Profile: model.AccountProfile{Email: "alice@example.com", Name: "Alice"},
		Tags:   []string{"work"},
		Tokens: model.OAuthTokens{RefreshToken: "rt-alice-secret", TokenType: "Bearer"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := src.SaveAccount(model.AccountInfo{
		ID: "acc-2", Profile: model.AccountProfile{Email: "bob@example.com", Name: "Bob"},
		Tokens: model.OAuthTokens{RefreshToken: "rt-bob-secret", TokenType: "Bearer"},
	}); err != nil {
		t.Fatal(err)
	}
	editSyncBrowser(t, src, func(c *model.ExternalBrowserConfig) {
		c.LaunchURLs = []string{"https://mail.google.com", "https://ipinfo.io"}
		c.DefaultTarget = &model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: "bp_idle"}
		c.ManagedProfiles = []model.ManagedBrowserProfile{
			{
				ID: "bp_bound", BrowserID: "chrome", Name: "Alice Env", CreatedAt: 100,
				ProxyMode: model.BrowserProxyModeCustom, CustomProxy: &model.BrowserCustomProxy{Protocol: "socks5", Host: "127.0.0.1", Port: 7890},
				TimezoneMode: model.BrowserTimezoneModeCustom, Timezone: "America/Los_Angeles", Language: "en-US",
				ExtraArgs: "--local-only-arg", DirectoryPath: t.TempDir(),
			},
			{
				ID: "bp_idle", BrowserID: "chrome", Name: "Unbound Idle", CreatedAt: 200,
				ProxyMode: model.BrowserProxyModeSystem, TimezoneMode: model.BrowserTimezoneModeAuto,
			},
		}
		c.AccountBindings = map[string]model.BrowserLaunchTarget{
			"acc-1": {Mode: model.BrowserTargetManagedProfile, ProfileID: "bp_bound"},
		}
	})
	seedPasswordBookMaster(t, src, bookMaster, []model.PasswordBookBackupEntry{
		{
			Email: "alice@example.com", Password: "alice-login-pwd", TOTPSecret: "JBSWY3DPEHPK3PXP",
			RecoveryEmail: "alice-rec@example.com", Note: "primary", Status: "normal",
		},
		{
			Email: "extra@example.com", Password: "extra-login-pwd", Note: "standby", Status: "normal",
		},
	})

	// 场景 A：全量加密导出（含 RT、登录密码/2FA、全量浏览器配置）并恢复到新设备
	fullArchive := filepath.Join(t.TempDir(), "full.agysync")
	expRes, err := src.ExportEncryptedBackupToPath(fullArchive, model.EncryptedBackupExportRequest{
		Scope: model.SyncScopeConfig{
			Accounts: true, IncludeAccountCredentials: boolPtr(true),
			PasswordBook: true, IncludePasswordSecrets: boolPtr(true),
			BrowserProfiles: true,
		},
		Encrypted:          boolPtr(true),
		Passphrase:         archivePass,
		PasswordBookMaster: bookMaster,
	})
	if err != nil {
		t.Fatalf("full export failed: %v", err)
	}
	if expRes.AccountCount != 2 || !expRes.IncludedAccountCredentials || expRes.PasswordBookCount != 2 || !expRes.IncludedPasswordSecrets || expRes.BrowserProfileCount != 2 {
		t.Fatalf("unexpected export result: %+v", expRes)
	}

	dst := browserSyncDevice(t, "", "")
	seedPasswordBookMaster(t, dst, dstMaster, nil)
	preview, err := dst.InspectEncryptedBackup(model.EncryptedBackupInspectRequest{
		FilePath: fullArchive, Passphrase: archivePass, PasswordBookMaster: dstMaster,
	})
	if err != nil {
		t.Fatalf("inspect full archive failed: %v", err)
	}
	if !preview.HasAccountCredentials || !preview.HasPasswordBook || !preview.HasPasswordSecrets || preview.PasswordBookAdded != 2 || !preview.HasBrowserBundle || preview.BrowserProfileCount != 2 || preview.BrowserLaunchURLCount != 2 {
		t.Fatalf("unexpected inspect preview: %+v", preview)
	}

	impRes, err := dst.ImportEncryptedBackup(model.EncryptedBackupImportRequest{
		FilePath: fullArchive, Passphrase: archivePass, PasswordBookMaster: dstMaster,
		ImportAccounts: true, IncludeAccountCredentials: boolPtr(true),
		ImportPasswordBook: true, IncludePasswordSecrets: boolPtr(true),
		ImportBrowserBundle: true,
	})
	if err != nil {
		t.Fatalf("import full archive failed: %v", err)
	}
	if impRes.AccountsAdded != 2 || impRes.PasswordBookAdded != 2 || impRes.BrowserProfilesRestored != 2 {
		t.Fatalf("unexpected import result: %+v", impRes)
	}
	dstBrowser := dst.GetConfig().ExternalBrowser
	if len(dstBrowser.ManagedProfiles) != 2 || !slices.Equal(dstBrowser.LaunchURLs, []string{"https://mail.google.com", "https://ipinfo.io"}) {
		t.Fatalf("browser bundle not fully restored: %+v", dstBrowser)
	}
	for _, p := range dstBrowser.ManagedProfiles {
		if p.ExtraArgs != "" {
			t.Fatalf("extra_args should never be restored from backup: %q", p.ExtraArgs)
		}
	}
	dstEntries, err := DesktopPasswordBook(dst).ExportEntries(context.Background(), dstMaster, true, nil)
	if err != nil || len(dstEntries) != 2 {
		t.Fatalf("read restored password book: err=%v len=%d", err, len(dstEntries))
	}
	if dstEntries[0].Password != "alice-login-pwd" || dstEntries[0].TOTPSecret != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("password book secrets not restored: %+v", dstEntries[0])
	}

	// 场景 B：关闭 RT 与登录密码/2FA 导出（明文模式验证无敏感泄露），并在已有本地凭据的设备上安全合并
	metaArchive := filepath.Join(t.TempDir(), "meta.agysync")
	metaExp, err := src.ExportEncryptedBackupToPath(metaArchive, model.EncryptedBackupExportRequest{
		Scope: model.SyncScopeConfig{
			Accounts: true, IncludeAccountCredentials: boolPtr(false),
			PasswordBook: true, IncludePasswordSecrets: boolPtr(false),
		},
		Encrypted:          boolPtr(false),
		PasswordBookMaster: bookMaster,
	})
	if err != nil {
		t.Fatalf("meta export failed: %v", err)
	}
	if metaExp.IncludedAccountCredentials || metaExp.IncludedPasswordSecrets {
		t.Fatalf("expected secrets excluded: %+v", metaExp)
	}
	raw, err := os.ReadFile(metaArchive)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"rt-alice-secret", "rt-bob-secret", "alice-login-pwd", "JBSWY3DPEHPK3PXP", "extra-login-pwd"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatalf("meta archive leaked secret %q", secret)
		}
	}

	localOnly := browserSyncDevice(t, "local-a", "alice@example.com")
	if err := localOnly.SaveAccount(model.AccountInfo{
		ID: "local-a", Profile: model.AccountProfile{Email: "alice@example.com"},
		Tokens: model.OAuthTokens{RefreshToken: "keep-local-rt", TokenType: "Bearer"},
	}); err != nil {
		t.Fatal(err)
	}
	seedPasswordBookMaster(t, localOnly, dstMaster, []model.PasswordBookBackupEntry{
		{Email: "alice@example.com", Password: "keep-local-password", TOTPSecret: "MZXW6YTBOI2GQZLJ", Note: "old-note"},
	})
	if _, err := localOnly.ImportEncryptedBackup(model.EncryptedBackupImportRequest{
		FilePath: metaArchive, PasswordBookMaster: dstMaster,
		ImportAccounts: true, IncludeAccountCredentials: boolPtr(false),
		ImportPasswordBook: true, IncludePasswordSecrets: boolPtr(false),
	}); err != nil {
		t.Fatalf("meta import failed: %v", err)
	}
	accounts := localOnly.GetAccounts()
	rawAcc := localOnly.accountStore.GetAccountByEmail("alice@example.com")
	if len(accounts) != 1 || rawAcc == nil || rawAcc.Tokens.RefreshToken != "keep-local-rt" || !slices.Contains(accounts[0].Tags, "work") {
		t.Fatalf("local RT should be preserved and tokenless new account skipped: accounts=%+v raw=%+v", accounts, rawAcc)
	}
	mergedPB, err := DesktopPasswordBook(localOnly).ExportEntries(context.Background(), dstMaster, true, nil)
	if err != nil || len(mergedPB) != 2 {
		t.Fatalf("read merged password book: err=%v len=%d", err, len(mergedPB))
	}
	for _, item := range mergedPB {
		if item.Email == "alice@example.com" {
			if item.Password != "keep-local-password" || item.TOTPSecret != "MZXW6YTBOI2GQZLJ" || item.RecoveryEmail != "alice-rec@example.com" {
				t.Fatalf("local password/2FA must be preserved while metadata updates: %+v", item)
			}
		}
	}
}
