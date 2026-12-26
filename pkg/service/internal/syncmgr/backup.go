package syncmgr

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/syncvault"
)

func (s *Coordinator) ExportToPath(targetPath string, req model.EncryptedBackupExportRequest) (model.EncryptedBackupExportResult, error) {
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

	accounts, appCfg := s.backupInputs()

	payload := syncvault.ArchivePayload{
		FormatVersion: syncvault.VaultFormatVersion,
		CreatedAt:     now,
		SourceMachine: state.MachineName,
		Scope:         req.Scope,
	}
	browserCount := 0
	if req.Scope.Accounts {
		for _, acc := range accounts {
			if shard, ok := syncvault.ExtractAccountShard(acc, req.Scope.IncludeAccountProxy, now, state.MachineName); ok {
				if req.Scope.IncludeAccountBrowser {
					shard.Browser = syncvault.ExtractAccountBrowser(appCfg.ExternalBrowser, acc.ID)
					if !shard.Browser.Valid() {
						return model.EncryptedBackupExportResult{}, errors.New("有账号的浏览器配置无效，请先检查绑定，或取消勾选浏览器配置")
					}
					if shard.Browser != nil {
						browserCount++
					}
				}
				payload.Accounts = append(payload.Accounts, shard)
			}
		}
		for _, tomb := range state.Tombstones {
			payload.Tombstones = append(payload.Tombstones, tomb)
		}
		if s.Accounts != nil {
			payload.CustomTags = s.Accounts.GetCustomTags()
			payload.SuppressedHostSyncEmails = s.Accounts.GetSuppressedHostSyncEmails()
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
		BrowserCount:            browserCount,
		AccountCount:            len(payload.Accounts),
		ProviderCount:           providerCount,
		BindingCount:            bindingCount,
		SkippedCredentialsFiles: skippedCreds,
	}, nil
}

func (s *Coordinator) backupInputs() ([]model.AccountInfo, model.AppConfig) {
	var accounts []model.AccountInfo
	if s.Accounts != nil {
		accounts = s.Accounts.GetAccounts()
	}
	var cfg model.AppConfig
	if s.Config != nil {
		cfg = s.Config.Get()
	}
	return accounts, cfg
}

func (s *Coordinator) readBackup(filePath, passphrase string, useVault bool) (*syncvault.ArchivePayload, []byte, bool, error) {
	if filePath == "" {
		return nil, nil, false, errors.New("请先选择备份文件")
	}
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, nil, false, fmt.Errorf("读取备份文件失败: %w", err)
	}
	payload, encrypted, err := syncvault.DecodeArchiveWithPassphrase(raw, func() (string, error) {
		return s.resolveBackupPassphrase(passphrase, useVault)
	})
	return payload, raw, encrypted, err
}

// InspectEncryptedBackup 读取 .agysync 文件（自动识别是否加密）并生成与当前本机的合并预览。
func (s *Coordinator) InspectEncryptedBackup(req model.EncryptedBackupInspectRequest, version *PreviewVersion) (model.EncryptedBackupInspectResult, error) {
	filePath := strings.TrimSpace(req.FilePath)
	payload, raw, encrypted, err := s.readBackup(filePath, req.Passphrase, req.UseVaultPassphrase)
	if err != nil {
		return model.EncryptedBackupInspectResult{}, err
	}
	accounts, appCfg := s.backupInputs()
	if version != nil {
		*version = localVersion(accounts, appCfg.ConfigRevision)
		version.path, version.digest = filePath, sha256.Sum256(raw)
	}
	res := syncvault.PreviewEncryptedArchiveImport(filePath, int64(len(raw)), payload, accounts, appCfg, false)
	res.Encrypted = encrypted
	return res, nil
}

// ImportEncryptedBackup 以合并模式恢复本地 .agysync 备份文件（自动识别加密与未加密包，写前自动备份本机原文件）。
func (s *Coordinator) ImportEncryptedBackup(req model.EncryptedBackupImportRequest, expected *PreviewVersion) (model.EncryptedBackupImportResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !req.ImportAccounts && !req.ImportBYOK {
		return model.EncryptedBackupImportResult{}, errors.New("请至少选择一项要恢复的数据")
	}
	filePath := strings.TrimSpace(req.FilePath)
	payload, raw, _, err := s.readBackup(filePath, req.Passphrase, req.UseVaultPassphrase)
	if err != nil {
		return model.EncryptedBackupImportResult{}, err
	}

	// 直接核对解码所用字节，避免校验通过后按路径再开一次文件。
	if expected != nil {
		accounts, cfg := s.backupInputs()
		current := localVersion(accounts, cfg.ConfigRevision)
		current.path, current.digest = filePath, sha256.Sum256(raw)
		if current != *expected {
			return model.EncryptedBackupImportResult{}, errPreviewChanged
		}
	}

	var browsers browserRestore
	if req.ImportAccounts {
		localStore, err := s.syncLocalStore()
		if err != nil {
			return model.EncryptedBackupImportResult{}, err
		}
		state, err := localStore.LoadState()
		if err != nil {
			return model.EncryptedBackupImportResult{}, err
		}
		browsers.pending = state.PendingBrowserUnbindIDs
	}
	if req.ImportAccounts && req.IncludeAccountBrowser {
		browsers.items, err = syncvault.ArchiveBrowsers(payload)
		if err != nil {
			return model.EncryptedBackupImportResult{}, err
		}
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

	if req.ImportAccounts && len(payload.Accounts)+len(payload.Tombstones)+len(browsers.pending) > 0 {
		var deleteEmails []string
		var suppressed []string
		if req.ApplyTombstones {
			for _, tomb := range payload.Tombstones {
				deleteEmails = append(deleteEmails, tomb.Email)
			}
			suppressed = payload.SuppressedHostSyncEmails
		}
		mergeRes, err := s.applySyncedAccountsToLocal(payload.Accounts, deleteEmails, req.IncludeAccountProxy, payload.CustomTags, suppressed, browsers)
		if err != nil {
			return model.EncryptedBackupImportResult{}, fmt.Errorf("本机恢复未完成: %w", err)
		}
		res.BrowsersRestored = len(browsers.items)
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
