package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/syncvault"
)

func browserSyncDevice(t *testing.T, id, email string) *StudioService {
	t.Helper()
	s, _ := newTestSyncStudioService(t)
	s.syncCoord.AccountsChanged = func([]string) {} // 不为测试账号刷新配额
	if id != "" {
		addBrowserSyncAccount(t, s, id, email)
	}
	return s
}

func reopenBrowserSyncDevice(t *testing.T, original *StudioService) *StudioService {
	t.Helper()
	paths := original.paths
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	s := NewStudioServiceWithDependencies(cfg, accounts, nil, nil, nil, StudioServiceDependencies{Paths: paths})
	t.Cleanup(func() { CloseStudioService(s) })
	s.syncCoord.AccountsChanged = func([]string) {}
	return s
}

func addBrowserSyncAccount(t *testing.T, s *StudioService, id, email string) {
	t.Helper()
	if err := s.SaveAccount(model.AccountInfo{ID: id, Profile: model.AccountProfile{Email: email}, Tokens: model.OAuthTokens{RefreshToken: "test-refresh", TokenType: "Bearer"}}); err != nil {
		t.Fatal(err)
	}
}

func editSyncBrowser(t *testing.T, s *StudioService, f func(*model.ExternalBrowserConfig)) {
	t.Helper()
	if err := s.configStore.Update(func(c *model.AppConfig) error { f(&c.ExternalBrowser); return nil }); err != nil {
		t.Fatal(err)
	}
}

func seedSyncBrowser(t *testing.T, s *StudioService, ids ...string) {
	t.Helper()
	external := t.TempDir()
	editSyncBrowser(t, s, func(c *model.ExternalBrowserConfig) {
		c.LaunchURLs = []string{"https://local.invalid/only"}
		c.CustomBrowsers = []model.CustomBrowserEntry{{ID: "custom_test", ExecutablePath: "/local/only/exe"}}
		c.ManagedProfiles = []model.ManagedBrowserProfile{{
			ID: "bp_source", BrowserID: "chrome", Name: "shared profile", Note: "browser note", CreatedAt: 100,
			ProxyMode: model.BrowserProxyModeCustom, CustomProxy: &model.BrowserCustomProxy{Host: "dedicated.invalid", Protocol: "http", Port: 8080},
			TimezoneMode: model.BrowserTimezoneModeCustom, Timezone: "Asia/Shanghai", Language: "zh-CN",
			FingerprintMode: model.BrowserFingerprintModeOff, FingerprintOverride: &model.BrowserFingerprintOverride{WindowWidth: 1280},
			ExtraArgs: "--device-only", DirectoryPath: external,
		}}
		c.AccountBindings = make(map[string]model.BrowserLaunchTarget)
		for _, id := range ids {
			c.AccountBindings[id] = model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: "bp_source"}
		}
	})
}

func TestBrowserBackupRoundTrip(t *testing.T) {
	a := browserSyncDevice(t, "a1", "Alice@example.com")
	addBrowserSyncAccount(t, a, "a2", "bob@example.com")
	seedSyncBrowser(t, a, "a1", "a2")
	scope := model.SyncScopeConfig{Accounts: true, IncludeAccountBrowser: true}
	for _, encrypted := range []bool{false, true} {
		path := filepath.Join(t.TempDir(), "archive.agysync")
		out, err := a.syncCoord.ExportToPath(path, model.EncryptedBackupExportRequest{Scope: scope, Encrypted: &encrypted, Passphrase: "test-pass"})
		if err != nil || out.BrowserCount != 2 {
			t.Fatalf("export: %v count=%d", err, out.BrowserCount)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, forbidden := range []string{"directory_path", "extra_args", "--device-only", "/local/only/exe", "local.invalid", "bp_source"} {
			if bytes.Contains(raw, []byte(forbidden)) {
				t.Fatalf("export contains %s", forbidden)
			}
		}
		if bytes.Contains(raw, []byte("dedicated.invalid")) == encrypted {
			t.Fatal("custom browser proxy should only be visible in plaintext mode")
		}
		b := browserSyncDevice(t, "b1", "alice@example.com")
		addBrowserSyncAccount(t, b, syncvault.AccountKeyForEmail("bob@example.com"), "unrelated@example.com")
		localRoot := filepath.Join(t.TempDir(), "profiles")
		editSyncBrowser(t, b, func(c *model.ExternalBrowserConfig) {
			c.ProfilesRootDir = localRoot
			c.LaunchURLs = []string{"https://destination.invalid/"}
			c.ManagedProfiles = []model.ManagedBrowserProfile{{ID: "bp_source", Name: "local", BrowserID: "chrome", CreatedAt: 200}}
			c.AccountBindings = map[string]model.BrowserLaunchTarget{"b1": {Mode: model.BrowserTargetSystemProfile, BrowserID: "edge"}}
		})
		before := b.configStore.Get().ExternalBrowser
		preview, err := b.InspectEncryptedBackup(model.EncryptedBackupInspectRequest{FilePath: path, Passphrase: "test-pass"})
		if err != nil || preview.BrowserCount != 2 || len(preview.Accounts) != 2 || preview.Accounts[0].BrowserAction != model.SyncActionUpdateLocal {
			t.Fatalf("preview: %v count=%d", err, preview.BrowserCount)
		}
		if _, err := os.Stat(localRoot); !os.IsNotExist(err) {
			t.Fatal("preview created a directory")
		}
		data, _ := json.Marshal(preview)
		if bytes.Contains(data, []byte("dedicated.invalid")) || bytes.Contains(data, []byte("browser note")) {
			t.Fatal("private browser settings leaked into preview")
		}
		req := model.EncryptedBackupImportRequest{FilePath: path, Passphrase: "test-pass", ImportAccounts: true}
		if _, err := b.ImportEncryptedBackup(req); err != nil || !reflect.DeepEqual(before, b.configStore.Get().ExternalBrowser) {
			t.Fatalf("opt-out changed bindings: %v", err)
		}
		req.IncludeAccountBrowser = true
		var first model.ExternalBrowserConfig
		for i := 0; i < 2; i++ {
			result, err := b.ImportEncryptedBackup(req)
			if err != nil || result.BrowsersRestored != 2 || result.BackupDir == "" {
				t.Fatalf("restore: %v count=%d", err, result.BrowsersRestored)
			}
			got := b.configStore.Get().ExternalBrowser
			if len(got.ManagedProfiles) != 2 || got.ManagedProfiles[0].Name != "local" || !reflect.DeepEqual(got.LaunchURLs, before.LaunchURLs) || len(got.CustomBrowsers) != 0 {
				t.Fatal("machine-specific settings changed or profile duplicated")
			}
			profile := got.ManagedProfiles[1]
			if profile.ID == "bp_source" || profile.DirectoryPath != profile.ID || profile.ExtraArgs != "" || profile.Language != "zh-CN" || profile.CustomProxy == nil || profile.CustomProxy.Port != 8080 || profile.FingerprintOverride == nil || profile.FingerprintOverride.WindowWidth != 1280 {
				t.Fatal("profile settings or storage identity lost")
			}
			if entries, err := os.ReadDir(filepath.Join(localRoot, profile.DirectoryPath)); err != nil || len(entries) != 0 {
				t.Fatalf("expected empty local profile: %v", err)
			}
			for _, acc := range b.accountStore.GetAccounts() {
				bound := got.AccountBindings[acc.ID].ProfileID == profile.ID
				if bound == (acc.Profile.Email == "unrelated@example.com") {
					t.Fatal("binding did not follow the merged account ID")
				}
			}
			if i == 1 && !reflect.DeepEqual(first, got) {
				t.Fatal("repeated restore changed browser config")
			}
			first = got
		}
	}
}

func TestBrowserSyncIndependentChangesAndConflict(t *testing.T) {
	a := browserSyncDevice(t, "left", "user@example.com")
	b := browserSyncDevice(t, "right", "user@example.com")
	seedSyncBrowser(t, a, "left")
	scope := model.SyncScopeConfig{Accounts: true, IncludeAccountBrowser: true}
	cfg := model.SyncTargetConfig{Backend: model.SyncBackendLocal, LocalPath: t.TempDir(), EncryptionMode: model.SyncEncryptionEncrypted, Scope: scope}
	req := model.SyncExecuteRequest{Scope: scope}
	run := func(s *StudioService) model.SyncExecuteResult {
		t.Helper()
		r, err := s.ExecuteSync(req)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	for _, s := range []*StudioService{a, b} {
		if _, err := s.SaveSyncTargetConfig(model.SyncTargetSaveRequest{Config: cfg, Passphrase: "test-pass"}); err != nil {
			t.Fatal(err)
		}
		run(s)
	}
	if p, err := b.PreviewSyncPlan(scope); err != nil || p.HasChanges {
		t.Fatalf("initial merge did not converge: %v", err)
	}
	editSyncBrowser(t, b, func(c *model.ExternalBrowserConfig) { c.ManagedProfiles[0].Language = "en-US" })
	if status, err := b.GetSyncStatus(); err != nil || status.LocalPendingChanges != 1 {
		t.Fatalf("pending=%d err=%v", status.LocalPendingChanges, err)
	}
	acc := a.accountStore.GetAccounts()[0]
	acc.Tokens.RefreshToken = "new-credential"
	if err := a.SaveAccount(acc); err != nil {
		t.Fatal(err)
	}
	req.Scope.IncludeAccountBrowser = false
	run(a)
	req.Scope = scope
	p, err := b.PreviewSyncPlan(scope)
	if err != nil || p.BrowsersPushed != 1 || p.AccountsUpdatedLocal != 1 || p.BrowserConflicts != 0 {
		t.Fatalf("mixed direction: %v %+v", err, p)
	}
	run(b)
	if b.accountStore.GetAccounts()[0].Tokens.RefreshToken != "new-credential" {
		t.Fatal("browser-only upload overwrote newer credentials")
	}
	if p, err := a.PreviewSyncPlan(scope); err != nil || !p.HasChanges || p.BrowsersPulled != 1 || p.AccountsUpdatedLocal != 0 {
		t.Fatalf("missing browser-only diff: %v %+v", err, p)
	}
	before := a.configStore.Get().ExternalBrowser.ManagedProfiles[0]
	result := run(a)
	after := a.configStore.Get().ExternalBrowser.ManagedProfiles[0]
	if result.BackupDir == "" || after.Language != "en-US" || after.DirectoryPath != before.DirectoryPath || after.ExtraArgs != before.ExtraArgs || result.Status.LocalPendingChanges != 0 {
		t.Fatal("browser-only merge lost local settings or rollback")
	}
	editSyncBrowser(t, a, func(c *model.ExternalBrowserConfig) { c.ManagedProfiles[0].Name = "left edit" })
	editSyncBrowser(t, b, func(c *model.ExternalBrowserConfig) { c.ManagedProfiles[0].Name = "right edit" })
	run(a)
	if p, err := b.PreviewSyncPlan(scope); err != nil || p.BrowserConflicts != 1 || !p.HasChanges {
		t.Fatalf("expected conflict: %v", err)
	}
	if _, err := b.ExecuteSync(req); err == nil {
		t.Fatal("conflict automatically overwritten")
	}
	req.BrowserConflictResolution = model.SyncConflictUseRemote
	run(b)
	if got := b.configStore.Get().ExternalBrowser.ManagedProfiles[0].Name; got != "left edit" {
		t.Fatalf("wrong winner: %s", got)
	}
	if err := b.BindAccountBrowserProfile("right", model.BrowserLaunchTarget{Mode: model.BrowserTargetSystemDefault}); err != nil {
		t.Fatal(err)
	}
	run(b)
	run(a)
	final := a.configStore.Get().ExternalBrowser
	if len(final.AccountBindings) != 0 || len(final.ManagedProfiles) != 1 {
		t.Fatal("unbind did not preserve the profile")
	}
	if p, err := a.PreviewSyncPlan(scope); err != nil || p.HasChanges {
		t.Fatalf("unbind failed to converge: %v", err)
	}
}

func TestBrowserSyncDeletionKeepsSharedProfile(t *testing.T) {
	a := browserSyncDevice(t, "a", "a@example.com")
	addBrowserSyncAccount(t, a, "b", "b@example.com")
	seedSyncBrowser(t, a, "a", "b")
	b := browserSyncDevice(t, "", "")
	scope := model.SyncScopeConfig{Accounts: true, IncludeAccountBrowser: true}
	cfg := model.SyncTargetConfig{Backend: model.SyncBackendLocal, LocalPath: t.TempDir(), EncryptionMode: model.SyncEncryptionNone, Scope: scope}
	req := model.SyncExecuteRequest{Scope: scope}
	for _, s := range []*StudioService{a, b} {
		if _, err := s.SaveSyncTargetConfig(model.SyncTargetSaveRequest{Config: cfg}); err != nil {
			t.Fatal(err)
		}
		if result, err := s.ExecuteSync(req); err != nil || result.AccountsDeleted != 0 {
			t.Fatalf("初始化失败 %v", err)
		}
	}
	first := b.configStore.Get().ExternalBrowser
	if len(first.ManagedProfiles) != 1 || len(first.AccountBindings) != 2 {
		t.Fatal("expected one shared environment")
	}
	profile := first.ManagedProfiles[0]
	if err := a.DeleteAccount("a"); err != nil {
		t.Fatal(err)
	}
	req.Scope.IncludeAccountBrowser = false
	if _, err := a.ExecuteSync(req); err != nil {
		t.Fatal(err)
	}
	key := syncvault.AccountKeyForEmail("a@example.com")
	raw, err := os.ReadFile(filepath.Join(syncvault.EnsureLocalBackupDir(cfg.LocalPath), syncvault.AccountObjectKeyForMode(key, false)))
	if err != nil || bytes.Contains(raw, []byte(`"browser"`)) {
		t.Fatalf("tombstone must not contain browser settings: %v", err)
	}
	stateBefore, err := b.syncCoord.Store.LoadState()
	if err != nil {
		t.Fatal(err)
	}
	writeErr := errors.New("模拟本机配置写入失败")
	b.syncCoord.UpdateConfig = func(func(*model.AppConfig, []model.AccountInfo) error) (model.AppConfig, error) {
		return model.AppConfig{}, writeErr
	}
	if _, err := b.ExecuteSync(req); !errors.Is(err, writeErr) {
		t.Fatalf("未触发写入失败 %v", err)
	}
	pending, err := b.syncCoord.Store.LoadState()
	if err != nil || len(pending.PendingBrowserUnbindIDs) != 1 || pending.PendingBrowserUnbindIDs[0] != key || pending.LastSyncAt != stateBefore.LastSyncAt || b.accountStore.GetAccountByEmail("a@example.com") != nil {
		t.Fatalf("失败后没有保留待解绑记录或提前推进水位 %v", err)
	}
	// 重建本机服务，从磁盘取回待解绑状态，不依赖上一次合并的返回值。
	b = reopenBrowserSyncDevice(t, b)
	if preview, err := b.PreviewSyncPlan(req.Scope); err != nil || !preview.HasChanges || preview.AccountsDeletedLocal != 0 {
		t.Fatalf("重试预览缺少待清理绑定 %v", err)
	}
	if result, err := b.ExecuteSync(req); err != nil || result.AccountsDeleted != 0 || result.Status.LocalPendingChanges != 0 {
		t.Fatalf("重试没有收敛 %v", err)
	}
	if state, err := b.syncCoord.Store.LoadState(); err != nil || len(state.PendingBrowserUnbindIDs) != 0 {
		t.Fatal("成功后没有清理待解绑记录")
	}
	got := b.configStore.Get().ExternalBrowser
	if len(got.AccountBindings) != 1 || got.AccountBindings[syncvault.AccountKeyForEmail("b@example.com")].ProfileID != profile.ID || !reflect.DeepEqual(got.ManagedProfiles, first.ManagedProfiles) {
		t.Fatal("deleting one account affected its shared profile")
	}
	if _, err := os.Stat(filepath.Join(b.paths.BrowserProfilesDir(), profile.DirectoryPath)); err != nil {
		t.Fatal(err)
	}
}

func TestBrowserBackupLegacyAndFailure(t *testing.T) {
	s := browserSyncDevice(t, "local", "user@example.com")
	seedSyncBrowser(t, s, "local")
	before := s.configStore.Get().ExternalBrowser
	archive := filepath.Join(t.TempDir(), "old.agysync")
	plain := false
	if _, err := s.syncCoord.ExportToPath(archive, model.EncryptedBackupExportRequest{Scope: model.DefaultSyncScopeConfig(), Encrypted: &plain}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(archive)
	if err != nil || bytes.Contains(raw, []byte(`"browser"`)) {
		t.Fatal("default export included browser settings")
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		t.Fatal(err)
	}
	raw = bytes.ReplaceAll(compact.Bytes(), []byte(`,"include_account_browser":false`), nil)
	if bytes.Contains(raw, []byte("include_account_browser")) {
		t.Fatal("legacy fixture still has the new field")
	}
	if err := os.WriteFile(archive, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	payload, _, err := syncvault.DecodeArchive(raw, "")
	if err != nil {
		t.Fatal(err)
	}
	req := model.EncryptedBackupImportRequest{FilePath: archive, ImportAccounts: true, IncludeAccountBrowser: true}
	if _, err := s.ImportEncryptedBackup(req); err != nil || !reflect.DeepEqual(before, s.configStore.Get().ExternalBrowser) {
		t.Fatalf("old backup changed browser bindings: %v", err)
	}
	payload.Scope.IncludeAccountBrowser = true
	write := func() {
		t.Helper()
		data, err := syncvault.EncodeArchive(*payload, false, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(archive, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	payload.Accounts[0].Browser = &syncvault.AccountBrowser{Mode: model.BrowserTargetSystemProfile, BrowserID: "chrome", ProfileDirectory: `..\outside`}
	write()
	if _, err := s.ImportEncryptedBackup(req); err == nil {
		t.Fatal("accepted a path instead of a profile name")
	}
	payload.Accounts[0].Browser.ProfileDirectory = "Profile 2"
	write()
	if _, err := s.ImportEncryptedBackup(req); err != nil {
		t.Fatal(err)
	}
	target := s.configStore.Get().ExternalBrowser.AccountBindings["local"]
	if !target.NeedsConfirmation {
		t.Fatal("cross-device system profile should require confirmation")
	}
	if err := s.BindAccountBrowserProfile("local", target); err != nil || s.configStore.Get().ExternalBrowser.AccountBindings["local"].NeedsConfirmation {
		t.Fatal("confirmation was not saved")
	}
	addBrowserSyncAccount(t, s, "other", "other@example.com")
	if err := s.BindAccountBrowserProfile("other", before.AccountBindings["local"]); err != nil {
		t.Fatal(err)
	}
	payload.Accounts[0].Browser = syncvault.ExtractAccountBrowser(before, "local")
	payload.Accounts[0].Browser.Profile.Name = "older setting"
	payload.Accounts[0].RefreshToken = "should-not-commit"
	write()
	if _, err := s.ImportEncryptedBackup(req); err == nil || s.configStore.Get().ExternalBrowser.ManagedProfiles[0].Name == "older setting" || s.accountStore.GetAccountByEmail("user@example.com").Tokens.RefreshToken == "should-not-commit" {
		t.Fatal("restore changed a shared profile outside the archive")
	}
	payload.Accounts[0].Browser.Profile.Key = strings.Repeat("0", 64)
	write()
	failed := errors.New("simulated write failure")
	s.syncCoord.UpdateConfig = func(func(*model.AppConfig, []model.AccountInfo) error) (model.AppConfig, error) {
		return model.AppConfig{}, failed
	}
	if _, err := s.ImportEncryptedBackup(req); !errors.Is(err, failed) {
		t.Fatalf("expected write failure: %v", err)
	}
	if entries, err := os.ReadDir(s.paths.BrowserProfilesDir()); err != nil || len(entries) != 0 {
		t.Fatalf("failed write left a new environment: %v", err)
	}
	if _, err := os.Stat(before.ManagedProfiles[0].DirectoryPath); err != nil {
		t.Fatal("failed write affected external storage")
	}
}

func TestBrowserSyncRelinkCustomBrowser(t *testing.T) {
	a := browserSyncDevice(t, "a", "alice@example.com")
	addBrowserSyncAccount(t, a, "b", "bob@example.com")
	seedSyncBrowser(t, a, "a", "b")
	editSyncBrowser(t, a, func(c *model.ExternalBrowserConfig) {
		c.CustomBrowsers[0].Engine = model.BrowserEngineChromium
		c.ManagedProfiles[0].BrowserID = c.CustomBrowsers[0].ID
	})
	b := browserSyncDevice(t, "", "")
	req := model.SyncExecuteRequest{Scope: model.SyncScopeConfig{Accounts: true, IncludeAccountBrowser: true}}
	cfg := model.SyncTargetConfig{Backend: model.SyncBackendLocal, LocalPath: t.TempDir(), EncryptionMode: model.SyncEncryptionNone, Scope: req.Scope}
	for _, s := range []*StudioService{a, b} {
		if _, err := s.SaveSyncTargetConfig(model.SyncTargetSaveRequest{Config: cfg}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.ExecuteSync(req); err != nil {
			t.Fatal(err)
		}
	}
	before := b.configStore.Get().ExternalBrowser
	if len(before.ManagedProfiles) != 1 || len(before.AccountBindings) != 2 {
		t.Fatal("共享环境未恢复")
	}
	p := before.ManagedProfiles[0]
	if p.BrowserID != "" || p.SyncBrowserID != "custom_test" || p.SyncBrowserEngine != model.BrowserEngineChromium {
		t.Fatal("恢复时直接复用了来源机器的浏览器 ID")
	}
	exe := filepath.Join(t.TempDir(), "fake-browser")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	add := func(engine string) string {
		t.Helper()
		entry, err := b.AddCustomBrowser(model.AddCustomBrowserRequest{Name: "Local", Engine: engine, ExecutablePath: exe})
		if err != nil {
			t.Fatal(err)
		}
		return entry.ID
	}
	local := add(model.BrowserEngineChromium)
	update := model.UpdateManagedBrowserProfileRequest{
		ID: p.ID, Name: p.Name, Note: p.Note, BrowserID: add(model.BrowserEngineGecko),
		ProxyMode: p.ProxyMode, CustomProxy: p.CustomProxy, TimezoneMode: p.TimezoneMode,
		Timezone: p.Timezone, Language: p.Language, FingerprintMode: p.FingerprintMode, FingerprintOverride: p.FingerprintOverride,
	}
	if _, err := b.UpdateManagedBrowserProfile(update); err == nil {
		t.Fatal("错误内核不能接管恢复的环境")
	}
	update.BrowserID = local
	got, err := b.UpdateManagedBrowserProfile(update)
	if err != nil || got.BrowserID != local || got.SyncBrowserID != "custom_test" || got.DirectoryPath != p.DirectoryPath {
		t.Fatalf("重新关联失败 %v", err)
	}
	if preview, err := b.PreviewSyncPlan(req.Scope); err != nil || preview.HasChanges {
		t.Fatalf("本机选择不应回传 %v", err)
	}
	editSyncBrowser(t, a, func(c *model.ExternalBrowserConfig) { c.ManagedProfiles[0].Name = "changed" })
	if _, err := a.ExecuteSync(req); err != nil {
		t.Fatal(err)
	}
	preview, err := b.PreviewSyncPlan(req.Scope)
	if err != nil || preview.BrowsersPulled != 2 || preview.Accounts[0].BrowserNeedsConfirmation || preview.Accounts[1].BrowserNeedsConfirmation {
		t.Fatalf("已关联环境不应重复要求确认 %v", err)
	}
	if _, err := b.ExecuteSync(req); err != nil {
		t.Fatal(err)
	}
	after := b.configStore.Get().ExternalBrowser
	if len(after.ManagedProfiles) != 1 || after.ManagedProfiles[0].BrowserID != local || after.ManagedProfiles[0].Name != "changed" || !reflect.DeepEqual(before.AccountBindings, after.AccountBindings) {
		t.Fatal("同步覆盖了本机浏览器或共享绑定")
	}
	if err := os.WriteFile(filepath.Join(b.paths.BrowserProfilesDir(), p.DirectoryPath, "Local State"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := b.RemoveCustomBrowser(local); err != nil {
		t.Fatal(err)
	}
	update.BrowserID = add(model.BrowserEngineChromium)
	if _, err := b.UpdateManagedBrowserProfile(update); err == nil {
		t.Fatal("已有数据的目录不应允许换浏览器")
	}
}

func TestBrowserBackupRetryAfterPartialDelete(t *testing.T) {
	s := browserSyncDevice(t, "local-removed", "removed@example.com")
	addBrowserSyncAccount(t, s, "local-returning", "returning@example.com")
	addBrowserSyncAccount(t, s, "local-other", "other@example.com")
	seedSyncBrowser(t, s, "local-removed", "local-returning", "local-other")
	before := s.configStore.Get().ExternalBrowser
	archive := filepath.Join(t.TempDir(), "retry.agysync")
	payload := syncvault.ArchivePayload{
		Scope:      model.SyncScopeConfig{Accounts: true, IncludeAccountBrowser: true},
		Tombstones: []syncvault.TombstoneRecord{{Email: "removed@example.com"}, {Email: "returning@example.com"}},
		Accounts: []syncvault.AccountShard{{
			AccountKey: "local-removed", Email: "new@example.com", RefreshToken: "test",
			Browser: &syncvault.AccountBrowser{Mode: model.BrowserTargetSystemProfile, BrowserID: "chrome", ProfileDirectory: "Profile 4"},
		}},
	}
	raw, err := syncvault.EncodeArchive(payload, false, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(archive, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	req := model.EncryptedBackupImportRequest{FilePath: archive, ImportAccounts: true, ApplyTombstones: true, IncludeAccountBrowser: true}
	writeErr := errors.New("模拟配置写入失败")
	s.syncCoord.UpdateConfig = func(func(*model.AppConfig, []model.AccountInfo) error) (model.AppConfig, error) {
		return model.AppConfig{}, writeErr
	}
	if _, err := s.ImportEncryptedBackup(req); !errors.Is(err, writeErr) {
		t.Fatalf("未触发写入失败 %v", err)
	}
	s = reopenBrowserSyncDevice(t, s)
	added := s.accountStore.GetAccountByEmail("new@example.com")
	if added == nil || added.ID == "local-removed" {
		t.Fatal("新增账号在重试前复用了已删除账号的 ID")
	}
	addBrowserSyncAccount(t, s, "local-returning", "returning@example.com")
	newTarget := model.BrowserLaunchTarget{Mode: model.BrowserTargetSystemProfile, BrowserID: "edge"}
	if err := s.BindAccountBrowserProfile("local-returning", newTarget); err != nil {
		t.Fatal(err)
	}
	req.ApplyTombstones = false
	if _, err := s.ImportEncryptedBackup(req); err != nil {
		t.Fatal(err)
	}
	got := s.configStore.Get().ExternalBrowser
	if _, ok := got.AccountBindings["local-removed"]; ok || got.AccountBindings["local-returning"] != newTarget ||
		got.AccountBindings["local-other"] != before.AccountBindings["local-other"] || !got.AccountBindings[added.ID].NeedsConfirmation {
		t.Fatal("离线恢复重试误删了有效绑定或未清理原绑定")
	}
	if state, err := s.syncCoord.Store.LoadState(); err != nil || len(state.PendingBrowserUnbindIDs) != 0 {
		t.Fatal("离线重试后仍有待清理绑定")
	}
}
