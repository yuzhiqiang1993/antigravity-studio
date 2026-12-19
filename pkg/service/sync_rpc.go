package service

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/syncvault"
)

// GetSyncStatus 返回当前同步目标配置摘要、本机资产统计与待同步变更计数（不含明文凭据）。
func (s *StudioService) GetSyncStatus() (model.SyncTargetStatus, error) {
	return s.buildSyncTargetStatus()
}

// SaveSyncScope 持久化同步范围偏好（Google 账号池 / BYOK 策略 / 单账号代理开关）。
func (s *StudioService) SaveSyncScope(scope model.SyncScopeConfig) (model.SyncTargetStatus, error) {
	localStore, err := s.syncLocalStore()
	if err != nil {
		return model.SyncTargetStatus{}, err
	}
	cfg, _, err := localStore.LoadTargetConfig()
	if err != nil {
		return model.SyncTargetStatus{}, err
	}
	cfg.Scope = scope
	if err := localStore.SaveTargetConfig(cfg); err != nil {
		return model.SyncTargetStatus{}, err
	}
	return s.buildSyncTargetStatus()
}

// TestSyncTargetConfig 测试目标存储的连通性、写权限以及远端 Vault 加密口令是否匹配。
func (s *StudioService) TestSyncTargetConfig(req model.SyncTargetSaveRequest) (model.SyncConnectionTestResult, error) {
	cfg := syncvault.NormalizeTargetConfig(req.Config)
	secret, passphrase, _, err := s.resolveTargetSecrets(req)
	if err != nil {
		return model.SyncConnectionTestResult{}, err
	}
	if err := validateTargetSaveInputs(cfg, secret, passphrase); err != nil {
		return model.SyncConnectionTestResult{}, err
	}
	backend, err := syncvault.NewBackend(cfg, secret, s.syncHTTPClient(cfg.NetworkMode))
	if err != nil {
		return model.SyncConnectionTestResult{}, err
	}

	ctx := s.operationContext()
	start := time.Now()
	if err := backend.Check(ctx); err != nil {
		return model.SyncConnectionTestResult{}, err
	}
	header, err := syncvault.LoadVaultHeader(ctx, backend)
	if err != nil {
		return model.SyncConnectionTestResult{}, err
	}
	wantEncrypted := cfg.EncryptionMode != model.SyncEncryptionNone
	res := model.SyncConnectionTestResult{
		Success:           true,
		RemoteInitialized: header != nil,
		LatencyMs:         time.Since(start).Milliseconds(),
		Message:           "存储可正常读写，首次同步将自动初始化加密同步仓",
	}
	if !wantEncrypted {
		res.Message = "存储可正常读写，首次同步将初始化未加密 JSON 同步目录"
	}
	if header != nil {
		res.RemoteEncryptionMode = header.EffectiveMode()
		if err := checkRemoteEncryptionMatch(header, wantEncrypted); err != nil {
			return model.SyncConnectionTestResult{}, err
		}
		if wantEncrypted && !req.ChangePassphrase {
			if _, err := syncvault.OpenVault(*header, passphrase); err != nil {
				return model.SyncConnectionTestResult{}, err
			}
			res.Message = "存储可正常读写，同步加密口令验证通过"
		} else if !wantEncrypted {
			res.Message = "存储可正常读写，已匹配远端未加密备份目录"
		}
	}
	return res, nil
}

// SaveSyncTargetConfig 保存同步存储目标与本机加密口令；支持保存前连通性校验与在线更换主口令。
func (s *StudioService) SaveSyncTargetConfig(req model.SyncTargetSaveRequest) (model.SyncTargetStatus, error) {
	localStore, err := s.syncLocalStore()
	if err != nil {
		return model.SyncTargetStatus{}, err
	}
	cfg := syncvault.NormalizeTargetConfig(req.Config)
	secret, passphrase, oldPassphrase, err := s.resolveTargetSecrets(req)
	if err != nil {
		return model.SyncTargetStatus{}, err
	}
	if err := validateTargetSaveInputs(cfg, secret, passphrase); err != nil {
		return model.SyncTargetStatus{}, err
	}

	wantEncrypted := cfg.EncryptionMode != model.SyncEncryptionNone
	if req.TestConnection || (wantEncrypted && req.ChangePassphrase) {
		backend, err := syncvault.NewBackend(cfg, secret, s.syncHTTPClient(cfg.NetworkMode))
		if err != nil {
			return model.SyncTargetStatus{}, err
		}
		ctx := s.operationContext()
		if err := backend.Check(ctx); err != nil {
			return model.SyncTargetStatus{}, err
		}
		header, err := syncvault.LoadVaultHeader(ctx, backend)
		if err != nil {
			return model.SyncTargetStatus{}, err
		}
		if header != nil {
			if err := checkRemoteEncryptionMatch(header, wantEncrypted); err != nil {
				return model.SyncTargetStatus{}, err
			}
			if wantEncrypted {
				if req.ChangePassphrase && oldPassphrase != "" && oldPassphrase != passphrase {
					nextHeader, _, err := syncvault.RewrapVault(*header, oldPassphrase, passphrase)
					if err != nil {
						return model.SyncTargetStatus{}, fmt.Errorf("更换远端加密口令失败: %w", err)
					}
					if err := syncvault.SaveVaultHeader(ctx, backend, nextHeader); err != nil {
						return model.SyncTargetStatus{}, fmt.Errorf("更新远端密钥信封失败: %w", err)
					}
				} else if _, err := syncvault.OpenVault(*header, passphrase); err != nil {
					return model.SyncTargetStatus{}, err
				}
			}
		}
	}

	storedPassphrase := passphrase
	if !wantEncrypted {
		storedPassphrase = ""
	}
	// 先落盘凭据与配置，再返回最新状态
	if err := localStore.SaveSecrets(syncvault.LocalSecrets{
		Secret:     secret,
		Passphrase: storedPassphrase,
	}); err != nil {
		return model.SyncTargetStatus{}, err
	}
	if err := localStore.SaveTargetConfig(cfg); err != nil {
		return model.SyncTargetStatus{}, err
	}
	return s.buildSyncTargetStatus()
}

// PreviewSyncPlan 读取远端加密快照并与本机对比，返回可视化变更预览（不改写本机或远端）。
func (s *StudioService) PreviewSyncPlan(scope model.SyncScopeConfig) (model.SyncPreviewResult, error) {
	backend, cfg, sec, err := s.openConfiguredBackend()
	if err != nil {
		return model.SyncPreviewResult{}, err
	}
	plan, _, _, err := s.planSyncAgainstRemote(s.operationContext(), backend, cfg, sec.Passphrase, scope, "")
	if err != nil {
		return model.SyncPreviewResult{}, err
	}
	return plan.Preview, nil
}

// ExecuteSync 执行一次端到端加密双向同步，合入前自动保留本机原文件回滚副本。
func (s *StudioService) ExecuteSync(req model.SyncExecuteRequest) (model.SyncExecuteResult, error) {
	s.syncCoord.mu.Lock()
	defer s.syncCoord.mu.Unlock()

	if !req.Scope.Accounts && !req.Scope.BYOK {
		return model.SyncExecuteResult{}, errors.New("请至少勾选一项要同步的内容")
	}
	backend, cfg, sec, err := s.openConfiguredBackend()
	if err != nil {
		return model.SyncExecuteResult{}, err
	}
	ctx := s.operationContext()
	plan, remote, cipher, err := s.planSyncAgainstRemote(ctx, backend, cfg, sec.Passphrase, req.Scope, req.BYOKConflictResolution)
	if err != nil {
		return model.SyncExecuteResult{}, err
	}
	if plan.Preview.BYOK.Conflict {
		return model.SyncExecuteResult{}, errors.New("BYOK 配置存在双端冲突，请先选择以远端或本机为准后再同步")
	}

	if !remote.Initialized {
		header, newCipher, err := syncvault.CreateVaultWithMode(cfg.EncryptionMode, sec.Passphrase)
		if err != nil {
			return model.SyncExecuteResult{}, err
		}
		if err := syncvault.SaveVaultHeader(ctx, backend, header); err != nil {
			return model.SyncExecuteResult{}, fmt.Errorf("初始化远端同步仓失败: %w", err)
		}
		cipher = newCipher
	}

	var backupDir string
	willModifyLocal := len(plan.LocalAccountsUpsert) > 0 || len(plan.LocalAccountsDelete) > 0 || plan.BYOKApplyToLocal != nil
	if willModifyLocal {
		if backupDir, err = s.createPreSyncBackup(); err != nil {
			return model.SyncExecuteResult{}, err
		}
	}

	var mergeRes store.AccountSyncMergeResult
	if req.Scope.Accounts && (len(plan.LocalAccountsUpsert) > 0 || len(plan.LocalAccountsDelete) > 0 || plan.ShouldPutRemoteMeta) {
		mergeRes, err = s.applySyncedAccountsToLocal(
			plan.LocalAccountsUpsert,
			plan.LocalAccountsDelete,
			req.Scope.IncludeAccountProxy,
			plan.MergedCustomTags,
			plan.MergedSuppressed,
		)
		if err != nil {
			return model.SyncExecuteResult{}, fmt.Errorf("合入本机账号失败: %w", err)
		}
	}
	if req.Scope.BYOK && plan.BYOKApplyToLocal != nil {
		if err := s.applySyncedBYOKToLocal(*plan.BYOKApplyToLocal); err != nil {
			return model.SyncExecuteResult{}, fmt.Errorf("合入本机 BYOK 配置失败: %w", err)
		}
	}

	now := time.Now().UnixMilli()
	summary := formatSyncSummary(mergeRes.Added, mergeRes.Updated, mergeRes.Deleted, len(plan.RemoteAccountsPut), plan.Preview.BYOK.Action)
	watermark := syncvault.MachineWatermarkShard{
		MachineID:   plan.NextLocalState.MachineID,
		MachineName: plan.NextLocalState.MachineName,
		LastSyncAt:  now,
		Summary:     summary,
	}
	if err := syncvault.PushSyncChanges(ctx, backend, cipher, plan, watermark); err != nil {
		return model.SyncExecuteResult{}, err
	}

	nextState := plan.NextLocalState
	nextState.LastSyncAt = now
	nextState.LastSyncMachine = nextState.MachineName
	nextState.LastSyncSummary = summary
	if backupDir != "" {
		nextState.LastBackupDir = backupDir
	}
	if err := s.syncCoord.store.SaveState(nextState); err != nil {
		return model.SyncExecuteResult{}, fmt.Errorf("远端已写入，但本机同步状态保存失败，请重新检查差异后再同步。%w", err)
	}
	if cfg.Scope != req.Scope {
		cfg.Scope = req.Scope
		if err := s.syncCoord.store.SaveTargetConfig(cfg); err != nil {
			return model.SyncExecuteResult{}, fmt.Errorf("远端已写入，但本机同步范围保存失败。%w", err)
		}
	}
	status, err := s.buildSyncTargetStatus()
	if err != nil {
		return model.SyncExecuteResult{}, fmt.Errorf("远端已写入，但读取本机同步状态失败。%w", err)
	}
	return model.SyncExecuteResult{
		SyncedAt:        now,
		AccountsAdded:   mergeRes.Added,
		AccountsUpdated: mergeRes.Updated,
		AccountsDeleted: mergeRes.Deleted,
		AccountsPushed:  len(plan.RemoteAccountsPut),
		BYOKAction:      plan.Preview.BYOK.Action,
		BackupDir:       backupDir,
		Warnings:        plan.Preview.Warnings,
		Status:          status,
	}, nil
}

// PickSyncLocalDirectory 打开系统目录选择器，选取本地同步文件夹（如 iCloud / OneDrive / Syncthing）。
func (s *StudioService) PickSyncLocalDirectory(title string) (string, error) {
	s.mu.RLock()
	win := s.mainWindow
	s.mu.RUnlock()
	if strings.TrimSpace(title) == "" {
		title = "选择本地同步目录"
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:    win,
		Title:     title,
		Directory: true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return strings.TrimSpace(paths[0]), nil
}

// PickEncryptedBackupFile 打开系统文件选择器，选取本地 .agysync 加密备份文件。
func (s *StudioService) PickEncryptedBackupFile(title string) (string, error) {
	s.mu.RLock()
	win := s.mainWindow
	s.mu.RUnlock()
	if strings.TrimSpace(title) == "" {
		title = "选择加密备份文件 (.agysync)"
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:  win,
		Title:   title,
		Filters: []mygo.FileFilter{{Name: "Antigravity Encrypted Backup", Extensions: []string{"agysync"}}},
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return strings.TrimSpace(paths[0]), nil
}

// ExportEncryptedBackup 弹出保存对话框并导出单文件端到端加密备份 (.agysync)。
func (s *StudioService) ExportEncryptedBackup(req model.EncryptedBackupExportRequest) (model.EncryptedBackupExportResult, error) {
	s.mu.RLock()
	win := s.mainWindow
	s.mu.RUnlock()
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "导出加密备份 (.agysync)"
	}
	defaultName := "antigravity-studio-backup-" + time.Now().Format("20060102-150405") + ".agysync"
	targetPath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      win,
		Title:       title,
		DefaultPath: defaultName,
		Filters:     []mygo.FileFilter{{Name: "Antigravity Encrypted Backup", Extensions: []string{"agysync"}}},
	})
	if err != nil || strings.TrimSpace(targetPath) == "" {
		return model.EncryptedBackupExportResult{}, err
	}
	if !strings.HasSuffix(strings.ToLower(targetPath), ".agysync") {
		targetPath += ".agysync"
	}
	return s.exportEncryptedBackupToPath(targetPath, req)
}

func (s *StudioService) exportEncryptedBackupToPath(targetPath string, req model.EncryptedBackupExportRequest) (model.EncryptedBackupExportResult, error) {
	if !req.Scope.Accounts && !req.Scope.BYOK {
		return model.EncryptedBackupExportResult{}, errors.New("请至少勾选一项要导出的内容")
	}
	encrypted := req.Encrypted == nil || *req.Encrypted
	var passphrase string
	if encrypted {
		var err error
		passphrase, err = s.resolveBackupPassphrase(req.Passphrase, req.UseVaultPassphrase)
		if err != nil {
			return model.EncryptedBackupExportResult{}, err
		}
	}
	localStore, err := s.syncLocalStore()
	if err != nil {
		return model.EncryptedBackupExportResult{}, err
	}
	state, _ := localStore.LoadState()
	now := time.Now().UnixMilli()

	var accounts []model.AccountInfo
	if s.accountStore != nil {
		accounts = s.accountStore.GetAccounts()
	}
	var appCfg model.AppConfig
	if s.configStore != nil {
		appCfg = s.configStore.Get()
	}

	payload := syncvault.ArchivePayload{
		FormatVersion: syncvault.VaultFormatVersion,
		CreatedAt:     now,
		SourceMachine: state.MachineName,
		Scope:         req.Scope,
	}
	if req.Scope.Accounts {
		for _, acc := range accounts {
			if shard, ok := syncvault.ExtractAccountShard(acc, req.Scope.IncludeAccountProxy, now, state.MachineName); ok {
				payload.Accounts = append(payload.Accounts, shard)
			}
		}
		for _, tomb := range state.Tombstones {
			payload.Tombstones = append(payload.Tombstones, tomb)
		}
		if s.accountStore != nil {
			payload.CustomTags = s.accountStore.GetCustomTags()
			payload.SuppressedHostSyncEmails = s.accountStore.GetSuppressedHostSyncEmails()
		}
	}
	var skippedCreds []string
	if req.Scope.BYOK {
		byok, skipped := syncvault.ExtractBYOKPayload(appCfg, accounts)
		payload.BYOK = &byok
		skippedCreds = skipped
	}
	encoded, err := syncvault.EncodeArchive(payload, encrypted, passphrase)
	if err != nil {
		return model.EncryptedBackupExportResult{}, err
	}
	if err := store.WriteFileAtomically(targetPath, encoded, true); err != nil {
		return model.EncryptedBackupExportResult{}, fmt.Errorf("写入备份文件失败: %w", err)
	}
	if skippedCreds == nil {
		skippedCreds = []string{}
	}
	providerCount, bindingCount := 0, 0
	if payload.BYOK != nil {
		providerCount = len(payload.BYOK.Providers)
		bindingCount = len(payload.BYOK.ProviderModelBindings)
	}
	return model.EncryptedBackupExportResult{
		FilePath:                targetPath,
		SizeBytes:               int64(len(encoded)),
		AccountCount:            len(payload.Accounts),
		ProviderCount:           providerCount,
		BindingCount:            bindingCount,
		SkippedCredentialsFiles: skippedCreds,
	}, nil
}

// InspectEncryptedBackup 读取 .agysync 文件（自动识别是否加密）并生成与当前本机的合并预览。
func (s *StudioService) InspectEncryptedBackup(req model.EncryptedBackupInspectRequest) (model.EncryptedBackupInspectResult, error) {
	filePath := strings.TrimSpace(req.FilePath)
	if filePath == "" {
		return model.EncryptedBackupInspectResult{}, errors.New("请先选择备份文件")
	}
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return model.EncryptedBackupInspectResult{}, fmt.Errorf("读取备份文件失败: %w", err)
	}
	isEnc, err := syncvault.IsArchiveEncrypted(raw)
	if err != nil {
		return model.EncryptedBackupInspectResult{}, err
	}
	var passphrase string
	if isEnc {
		passphrase, err = s.resolveBackupPassphrase(req.Passphrase, req.UseVaultPassphrase)
		if err != nil {
			return model.EncryptedBackupInspectResult{}, err
		}
	}
	payload, encrypted, err := syncvault.DecodeArchive(raw, passphrase)
	if err != nil {
		return model.EncryptedBackupInspectResult{}, err
	}
	var accounts []model.AccountInfo
	if s.accountStore != nil {
		accounts = s.accountStore.GetAccounts()
	}
	var appCfg model.AppConfig
	if s.configStore != nil {
		appCfg = s.configStore.Get()
	}
	res := syncvault.PreviewEncryptedArchiveImport(filePath, int64(len(raw)), payload, accounts, appCfg, false)
	res.Encrypted = encrypted
	return res, nil
}

// ImportEncryptedBackup 以合并模式恢复本地 .agysync 备份文件（自动识别加密与未加密包，写前自动备份本机原文件）。
func (s *StudioService) ImportEncryptedBackup(req model.EncryptedBackupImportRequest) (model.EncryptedBackupImportResult, error) {
	s.syncCoord.mu.Lock()
	defer s.syncCoord.mu.Unlock()

	if !req.ImportAccounts && !req.ImportBYOK {
		return model.EncryptedBackupImportResult{}, errors.New("请至少选择一项要恢复的数据")
	}
	filePath := strings.TrimSpace(req.FilePath)
	if filePath == "" {
		return model.EncryptedBackupImportResult{}, errors.New("请先选择备份文件")
	}
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return model.EncryptedBackupImportResult{}, fmt.Errorf("读取备份文件失败: %w", err)
	}
	isEnc, err := syncvault.IsArchiveEncrypted(raw)
	if err != nil {
		return model.EncryptedBackupImportResult{}, err
	}
	var passphrase string
	if isEnc {
		passphrase, err = s.resolveBackupPassphrase(req.Passphrase, req.UseVaultPassphrase)
		if err != nil {
			return model.EncryptedBackupImportResult{}, err
		}
	}
	payload, _, err := syncvault.DecodeArchive(raw, passphrase)
	if err != nil {
		return model.EncryptedBackupImportResult{}, err
	}

	backupDir, err := s.createPreSyncBackup()
	if err != nil {
		return model.EncryptedBackupImportResult{}, err
	}
	res := model.EncryptedBackupImportResult{
		RestoredAt: time.Now().UnixMilli(),
		BackupDir:  backupDir,
		Warnings:   []string{},
	}

	if req.ImportAccounts && len(payload.Accounts)+len(payload.Tombstones) > 0 {
		var deleteEmails []string
		var suppressed []string
		if req.ApplyTombstones {
			for _, tomb := range payload.Tombstones {
				deleteEmails = append(deleteEmails, tomb.Email)
			}
			suppressed = payload.SuppressedHostSyncEmails
		}
		mergeRes, err := s.applySyncedAccountsToLocal(payload.Accounts, deleteEmails, req.IncludeAccountProxy, payload.CustomTags, suppressed)
		if err != nil {
			return model.EncryptedBackupImportResult{}, fmt.Errorf("恢复账号池失败: %w", err)
		}
		res.AccountsAdded = mergeRes.Added
		res.AccountsUpdated = mergeRes.Updated
		res.AccountsDeleted = mergeRes.Deleted
	}
	if req.ImportBYOK && payload.BYOK != nil {
		if err := s.applySyncedBYOKToLocal(*payload.BYOK); err != nil {
			return model.EncryptedBackupImportResult{}, fmt.Errorf("恢复 BYOK 配置失败: %w", err)
		}
		res.BYOKRestored = true
	}
	if localStore, err := s.syncLocalStore(); err == nil && backupDir != "" {
		if st, stErr := localStore.LoadState(); stErr == nil {
			st.LastBackupDir = backupDir
			_ = localStore.SaveState(st)
		}
	}
	return res, nil
}
