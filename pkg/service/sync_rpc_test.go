package service

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/syncvault"
)

func newTestSyncStudioService(t *testing.T) (*StudioService, *store.AppDataPaths) {
	t.Helper()
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("NewAccountStore: %v", err)
	}
	svc := NewStudioServiceWithDependencies(cfgStore, accStore, nil, nil, nil, StudioServiceDependencies{
		Paths: paths,
	})
	t.Cleanup(func() { CloseStudioService(svc) })
	return svc, paths
}

func TestSyncRPC_ReportsLocalWriteFailureAfterPush(t *testing.T) {
	for _, name := range []string{store.SyncStateFileName, store.SyncVaultConfigFileName} {
		t.Run(name, func(t *testing.T) {
			svc, paths := newTestSyncStudioService(t)
			cfg := model.SyncTargetConfig{Backend: model.SyncBackendLocal, LocalPath: t.TempDir(), EncryptionMode: model.SyncEncryptionNone}
			if _, err := svc.SaveSyncTargetConfig(model.SyncTargetSaveRequest{Config: cfg}); err != nil {
				t.Fatal(err)
			}
			writeErr := errors.New("simulated write failure")
			svc.syncCoord.Store = syncvault.NewLocalStore(syncvault.LocalStorePaths{
				RootDir: paths.RootDir(), ConfigPath: paths.SyncVaultConfigFile(), SecretsPath: paths.SyncVaultSecretsFile(),
				StatePath: paths.SyncStateFile(), BackupsDir: paths.SyncBackupsDir(),
			}, func(path string, data []byte, guard bool) error {
				if filepath.Base(path) == name {
					return writeErr
				}
				return store.WriteFileAtomically(path, data, guard)
			})
			_, err := svc.ExecuteSync(model.SyncExecuteRequest{Scope: model.SyncScopeConfig{Accounts: true}})
			if !errors.Is(err, writeErr) || !strings.Contains(err.Error(), "远端已写入") {
				t.Fatalf("expected a partial sync error, got %v", err)
			}
			status, err := svc.GetSyncStatus()
			if err != nil || (status.LastSyncAt == 0) != (name == store.SyncStateFileName) {
				t.Fatalf("unexpected persisted sync time %d, err=%v", status.LastSyncAt, err)
			}
		})
	}
}

func TestSyncRPC_TwoDevicesEndToEndWithAntiResurrectionAndRewrap(t *testing.T) {
	vaultDir := t.TempDir()
	svcA, pathsA := newTestSyncStudioService(t)
	svcB, _ := newTestSyncStudioService(t)

	// 1. 设备 A 添加 2 个账号（带单账号代理）与 1 个 BYOK 服务商
	proxyA := &model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 7890}
	if err := svcA.SaveAccount(model.AccountInfo{
		ID:          "acc_a1",
		Profile:     model.AccountProfile{Email: "alice@example.com", Name: "Alice", Tier: model.TierUltra},
		Tokens:      model.OAuthTokens{RefreshToken: "1//alice-rt"},
		ProxyConfig: proxyA,
		Tags:        []string{"主力"},
		UltraTier:   model.UltraTier20x,
	}); err != nil {
		t.Fatalf("SaveAccount alice: %v", err)
	}
	if err := svcA.SaveAccount(model.AccountInfo{
		ID:      "acc_a2",
		Profile: model.AccountProfile{Email: "bob@example.com", Name: "Bob", Tier: model.TierPro},
		Tokens:  model.OAuthTokens{RefreshToken: "1//bob-rt"},
	}); err != nil {
		t.Fatalf("SaveAccount bob: %v", err)
	}
	apiKey := "sk-deepseek-secret"
	if _, err := svcA.updateConfig(func(cfg *model.AppConfig) error {
		cfg.Providers = []model.Provider{{
			ID: "prov-ds", Name: "DeepSeek", Protocol: model.ProtocolOpenAIChatCompletions,
			BaseURL: "https://api.deepseek.com", APIKey: &apiKey, Enabled: true,
		}}
		cfg.GoProxyPort = 9001
		return nil
	}); err != nil {
		t.Fatalf("updateConfig A: %v", err)
	}

	// 2. 设备 A 配置本地同步目录并推送
	targetCfg := model.SyncTargetConfig{
		Backend:     model.SyncBackendLocal,
		Preset:      "syncthing",
		DisplayName: "Syncthing Test",
		LocalPath:   vaultDir,
		NetworkMode: model.SyncNetworkDirect,
		Scope:       model.DefaultSyncScopeConfig(),
	}
	if _, err := svcA.SaveSyncTargetConfig(model.SyncTargetSaveRequest{
		Config:         targetCfg,
		Passphrase:     "vault-pass-1",
		TestConnection: true,
	}); err != nil {
		t.Fatalf("SaveSyncTargetConfig A: %v", err)
	}
	execA, err := svcA.ExecuteSync(model.SyncExecuteRequest{Scope: model.DefaultSyncScopeConfig()})
	if err != nil {
		t.Fatalf("ExecuteSync A: %v", err)
	}
	if execA.AccountsPushed != 2 || execA.BYOKAction != model.SyncActionPushRemote {
		t.Fatalf("unexpected sync A result: %+v", execA)
	}

	// 确认磁盘 vault 密文中不泄露明文 Refresh Token 或 API Key
	err = filepath.Walk(vaultDir, func(p string, info os.FileInfo, walkErr error) error {
		if walkErr != nil || info.IsDir() {
			return walkErr
		}
		raw, _ := os.ReadFile(p)
		if strings.Contains(string(raw), "1//alice-rt") || strings.Contains(string(raw), "sk-deepseek-secret") {
			t.Fatalf("plaintext secret leaked into vault file %s", p)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk vault: %v", err)
	}

	// 确认口令未写入 config.v2.json
	cfgRaw, _ := os.ReadFile(pathsA.ConfigFile())
	if strings.Contains(string(cfgRaw), "vault-pass-1") {
		t.Fatalf("passphrase must never be stored in config.v2.json")
	}

	// 3. 设备 B 接入同一目录，错口令必须失败，正确口令成功拉取
	if _, err := svcB.TestSyncTargetConfig(model.SyncTargetSaveRequest{
		Config:         targetCfg,
		Passphrase:     "wrong-pass",
		TestConnection: true,
	}); err == nil {
		t.Fatal("expected wrong passphrase to fail TestSyncTargetConfig")
	}
	if _, err := svcB.SaveSyncTargetConfig(model.SyncTargetSaveRequest{
		Config:         targetCfg,
		Passphrase:     "vault-pass-1",
		TestConnection: true,
	}); err != nil {
		t.Fatalf("SaveSyncTargetConfig B: %v", err)
	}
	execB, err := svcB.ExecuteSync(model.SyncExecuteRequest{Scope: model.DefaultSyncScopeConfig()})
	if err != nil {
		t.Fatalf("ExecuteSync B: %v", err)
	}
	if execB.AccountsAdded != 2 || execB.BYOKAction != model.SyncActionUpdateLocal || execB.BackupDir == "" {
		t.Fatalf("unexpected sync B result: %+v", execB)
	}
	// 验证设备 B 拉到的账号剥离了 A 的单账号代理，且保留了 B 自己的默认端口 8321
	aliceB := svcB.accountStore.GetAccountByEmail("alice@example.com")
	if aliceB == nil || aliceB.ProxyConfig != nil || aliceB.UltraTier != model.UltraTier20x {
		t.Fatalf("unexpected alice on B: %+v", aliceB)
	}
	cfgB := svcB.configStore.Get()
	if len(cfgB.Providers) != 1 || cfgB.Providers[0].Name != "DeepSeek" || cfgB.GoProxyPort != model.DefaultGoProxyPort {
		t.Fatalf("unexpected config on B: providers=%d port=%d", len(cfgB.Providers), cfgB.GoProxyPort)
	}

	// 4. 设备 B 删除 bob@example.com 并同步，验证设备 A 同步时移除且防复活
	if err := svcB.DeleteAccount("bob@example.com"); err != nil {
		t.Fatalf("DeleteAccount on B: %v", err)
	}
	if _, err := svcB.ExecuteSync(model.SyncExecuteRequest{Scope: model.DefaultSyncScopeConfig()}); err != nil {
		t.Fatalf("ExecuteSync B after delete: %v", err)
	}
	execA2, err := svcA.ExecuteSync(model.SyncExecuteRequest{Scope: model.DefaultSyncScopeConfig()})
	if err != nil {
		t.Fatalf("ExecuteSync A pull tombstone: %v", err)
	}
	if execA2.AccountsDeleted != 1 || svcA.accountStore.GetAccountByEmail("bob@example.com") != nil {
		t.Fatalf("expected bob deleted on A via tombstone, got %+v", execA2)
	}
	if !svcA.accountStore.IsHostSyncSuppressed("bob@example.com") {
		t.Fatal("expected bob suppressed on A to prevent host re-import")
	}

	// 5. 设备 A 在线更换主口令（RewrapVault）后，设备 B 使用新口令仍可解密
	if _, err := svcA.SaveSyncTargetConfig(model.SyncTargetSaveRequest{
		Config:           targetCfg,
		Passphrase:       "vault-pass-2",
		ChangePassphrase: true,
		TestConnection:   true,
	}); err != nil {
		t.Fatalf("change passphrase failed: %v", err)
	}
	if _, err := svcB.SaveSyncTargetConfig(model.SyncTargetSaveRequest{
		Config:         targetCfg,
		Passphrase:     "vault-pass-2",
		TestConnection: true,
	}); err != nil {
		t.Fatalf("re-open with new passphrase failed: %v", err)
	}

	// 6. 离线加密归档导出 + 解密预览 + 合并恢复到全新设备 C
	archivePath := filepath.Join(t.TempDir(), "backup.agysync")
	expRes, err := svcA.syncCoord.ExportToPath(archivePath, model.EncryptedBackupExportRequest{
		Scope:              model.DefaultSyncScopeConfig(),
		UseVaultPassphrase: true,
	})
	if err != nil || expRes.AccountCount != 1 || expRes.ProviderCount != 1 {
		t.Fatalf("exportEncryptedBackupToPath failed: err=%v res=%+v", err, expRes)
	}

	svcC, _ := newTestSyncStudioService(t)
	inspectRes, err := svcC.InspectEncryptedBackup(model.EncryptedBackupInspectRequest{
		FilePath:   archivePath,
		Passphrase: "vault-pass-2",
	})
	if err != nil || inspectRes.AccountsAdded != 1 || !inspectRes.HasBYOK {
		t.Fatalf("InspectEncryptedBackup failed: err=%v res=%+v", err, inspectRes)
	}
	impRes, err := svcC.ImportEncryptedBackup(model.EncryptedBackupImportRequest{
		FilePath:       archivePath,
		Passphrase:     "vault-pass-2",
		ImportAccounts: true,
		ImportBYOK:     true,
	})
	if err != nil || impRes.AccountsAdded != 1 || !impRes.BYOKRestored {
		t.Fatalf("ImportEncryptedBackup failed: err=%v res=%+v", err, impRes)
	}
}

func TestSyncRPC_PlainModeAndModeMismatchAndPlainArchive(t *testing.T) {
	vaultDir := t.TempDir()
	svcA, _ := newTestSyncStudioService(t)
	svcB, _ := newTestSyncStudioService(t)
	// 两台设备共用同一份数据，摘要应分别跟随本机语言。
	for svc, language := range map[*StudioService]string{svcA: "en-US", svcB: "zh-CN"} {
		if _, err := svc.updateConfig(func(cfg *model.AppConfig) error {
			cfg.Language = language
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}

	if err := svcA.SaveAccount(model.AccountInfo{
		ID:      "acc_plain_1",
		Profile: model.AccountProfile{Email: "plain@example.com", Name: "Plain", Tier: model.TierPro},
		Tokens:  model.OAuthTokens{RefreshToken: "1//plain-rt"},
	}); err != nil {
		t.Fatalf("SaveAccount: %v", err)
	}

	plainCfg := model.SyncTargetConfig{
		Backend:        model.SyncBackendLocal,
		Preset:         "syncthing",
		DisplayName:    "Local Plain Dir",
		LocalPath:      vaultDir,
		NetworkMode:    model.SyncNetworkDirect,
		EncryptionMode: model.SyncEncryptionNone,
		Scope:          model.DefaultSyncScopeConfig(),
	}
	statusA, err := svcA.SaveSyncTargetConfig(model.SyncTargetSaveRequest{
		Config:         plainCfg,
		TestConnection: true,
	})
	if err != nil || !statusA.Configured || statusA.HasPassphrase {
		t.Fatalf("SaveSyncTargetConfig plain failed: err=%v status=%+v", err, statusA)
	}

	execA, err := svcA.ExecuteSync(model.SyncExecuteRequest{Scope: model.DefaultSyncScopeConfig()})
	if err != nil || execA.AccountsPushed != 1 {
		t.Fatalf("ExecuteSync plain A failed: err=%v res=%+v", err, execA)
	}
	// 确认所有同步文件统一落在 Antigravity-Studio-Backup 子目录下，不污染父目录，且不加密模式下为可读 .json 分片
	if _, err := os.Stat(filepath.Join(vaultDir, "vault.json")); !os.IsNotExist(err) {
		t.Fatalf("expected parent dir %s not to contain scattered vault.json", vaultDir)
	}
	backupRoot := filepath.Join(vaultDir, "Antigravity-Studio-Backup")
	entries, err := os.ReadDir(filepath.Join(backupRoot, "accounts"))
	if err != nil || len(entries) == 0 {
		t.Fatalf("expected readable json shards in %s/accounts: err=%v", backupRoot, err)
	}
	hasJSON := false
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			hasJSON = true
		}
	}
	if !hasJSON {
		t.Fatalf("expected .json shard files in plain mode")
	}

	// 远端是未加密时，另一台设备用加密模式接入必须报错阻止混写
	encCfg := plainCfg
	encCfg.EncryptionMode = model.SyncEncryptionEncrypted
	if _, err := svcB.TestSyncTargetConfig(model.SyncTargetSaveRequest{
		Config:         encCfg,
		Passphrase:     "some-pass",
		TestConnection: true,
	}); err == nil {
		t.Fatal("expected mode mismatch error when connecting encrypted client to plain vault")
	}

	// 设备 B 直接选中 Antigravity-Studio-Backup 子目录本身，不重复嵌套且能直接拉取成功
	plainCfgSubdir := plainCfg
	plainCfgSubdir.LocalPath = backupRoot
	if _, err := svcB.SaveSyncTargetConfig(model.SyncTargetSaveRequest{
		Config:         plainCfgSubdir,
		TestConnection: true,
	}); err != nil {
		t.Fatalf("SaveSyncTargetConfig B plain subdir failed: %v", err)
	}
	execB, err := svcB.ExecuteSync(model.SyncExecuteRequest{Scope: model.DefaultSyncScopeConfig()})
	if err != nil || execB.AccountsAdded != 1 {
		t.Fatalf("ExecuteSync plain B failed: err=%v res=%+v", err, execB)
	}

	// 仅标签库变化时，B 仍应预览到差异、备份并合入，重复比对没有变化。
	if err := svcA.CreateCustomTag("未分配标签"); err != nil {
		t.Fatal(err)
	}
	req := model.SyncExecuteRequest{Scope: model.SyncScopeConfig{Accounts: true}}
	pushed, err := svcA.ExecuteSync(req)
	if err != nil || !strings.Contains(pushed.Status.LastSyncSummary, "Account tags") {
		t.Fatalf("tag-only upload summary=%q err=%v", pushed.Status.LastSyncSummary, err)
	}
	preview, err := svcB.PreviewSyncPlan(req.Scope)
	if err != nil || !preview.HasChanges || !preview.AccountMetaChanged || preview.AccountsUnchanged != 1 {
		t.Fatalf("missing tag-only diff: changed=%t unchanged=%d err=%v", preview.HasChanges, preview.AccountsUnchanged, err)
	}
	pulled, err := svcB.ExecuteSync(req)
	if err != nil || pulled.BackupDir == "" || !slices.Contains(svcB.GetCustomTags(), "未分配标签") || !strings.Contains(pulled.Status.LastSyncSummary, "标签") {
		t.Fatalf("tag-only sync failed: backup=%q tags=%v err=%v", pulled.BackupDir, svcB.GetCustomTags(), err)
	}
	if again, err := svcB.PreviewSyncPlan(req.Scope); err != nil || again.HasChanges {
		t.Fatalf("tag-only sync did not converge: changed=%t err=%v", again.HasChanges, err)
	}

	// 离线明文归档导出 + 免密预览 + 免密恢复
	noEnc := false
	plainArchivePath := filepath.Join(t.TempDir(), "plain.agysync")
	expRes, err := svcA.syncCoord.ExportToPath(plainArchivePath, model.EncryptedBackupExportRequest{
		Scope:     model.DefaultSyncScopeConfig(),
		Encrypted: &noEnc,
	})
	if err != nil || expRes.AccountCount != 1 {
		t.Fatalf("export plain archive failed: err=%v res=%+v", err, expRes)
	}

	svcC, _ := newTestSyncStudioService(t)
	inspectRes, err := svcC.InspectEncryptedBackup(model.EncryptedBackupInspectRequest{
		FilePath: plainArchivePath,
	})
	if err != nil || inspectRes.Encrypted || inspectRes.AccountsAdded != 1 {
		t.Fatalf("inspect plain archive failed: err=%v res=%+v", err, inspectRes)
	}
	impRes, err := svcC.ImportEncryptedBackup(model.EncryptedBackupImportRequest{
		FilePath:       plainArchivePath,
		ImportAccounts: true,
		ImportBYOK:     false,
	})
	if err != nil || impRes.AccountsAdded != 1 {
		t.Fatalf("import plain archive failed: err=%v res=%+v", err, impRes)
	}
}
