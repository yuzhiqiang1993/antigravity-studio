package store

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func (s *AccountStore) loadAccounts() error {
	s.accountWriteMu.Lock()
	defer s.accountWriteMu.Unlock()

	if _, err := os.Lstat(s.accountPath); os.IsNotExist(err) {
		s.mu.Lock()
		s.accounts = []model.AccountInfo{}
		s.activeAccountID = ""
		s.customTags = []string{}
		s.suppressedHostSyncEmails = []string{}
		s.mu.Unlock()
		return nil
	}

	data, err := os.ReadFile(s.accountPath)
	if err != nil {
		return fmt.Errorf("failed to read accounts.v1.json: %w", err)
	}

	var accData model.AccountStoreFile
	if err := json.Unmarshal(data, &accData); err != nil {
		s.mu.Lock()
		s.requiresInvalidBackup = true
		s.mu.Unlock()
		// 立即创建 .invalid.<UUID> 备份留存案发现场
		backupFile := fmt.Sprintf("%s.invalid.%s", s.accountPath, uuid.New().String())
		_ = WriteFileAtomically(backupFile, data, true)
		return fmt.Errorf("accounts.v1.json corrupted, backed up to %s: %w", backupFile, err)
	}

	accounts := accData.Accounts
	activeAccountID := accData.ActiveAccountID
	customTags := accData.CustomTags
	if customTags == nil {
		customTags = []string{}
	}
	suppressed := normalizeSuppressedEmails(accData.SuppressedHostSyncEmails)

	activeAccountID, needsNormalize := normalizeActiveAccount(accounts, activeAccountID)

	s.mu.Lock()
	s.accounts = snapshotAccountList(accounts)
	s.activeAccountID = activeAccountID
	s.customTags = customTags
	s.suppressedHostSyncEmails = suppressed
	if needsNormalize {
		s.pendingNormalization = true
	}
	s.mu.Unlock()

	if needsNormalize {
		_ = s.persistAccountsLocked(accounts, activeAccountID, customTags, suppressed)
	}
	return nil
}

func (s *AccountStore) loadQuotas() error {
	s.quotaWriteMu.Lock()
	defer s.quotaWriteMu.Unlock()

	if _, err := os.Lstat(s.quotaPath); os.IsNotExist(err) {
		return nil
	}

	data, err := os.ReadFile(s.quotaPath)
	if err != nil {
		return err
	}
	var qData model.QuotasData
	if err := json.Unmarshal(data, &qData); err != nil {
		return fmt.Errorf("failed to parse quotas.v1.json: %w", err)
	}
	if qData.Snapshots == nil {
		qData.Snapshots = make(map[string]model.AccountQuotaSnapshot)
	}
	normalized := false
	for id, snap := range qData.Snapshots {
		if snap.NormalizeLegacySharedGeminiPools() {
			qData.Snapshots[id] = snap
			normalized = true
		}
	}
	if normalized {
		// 仅尝试写回自愈后的存量快照，写回失败不阻断启动加载。
		if err := s.persistQuotaSnapshots(qData.Version, qData.Snapshots); err == nil {
			return nil
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.quotaVersion = qData.Version
	s.quotas = qData.Snapshots
	return nil
}

// writeAccountsFileOnlyLocked 仅完成容灾备份、序列化与原子写盘，不向内存发布状态。
// 调用方必须持有 s.accountWriteMu；I/O 期间不持有 s.mu，避免阻塞 GetAccounts() 等并发只读调用。
func (s *AccountStore) writeAccountsFileOnlyLocked(accounts []model.AccountInfo, activeID string, customTags []string, suppressedEmails []string) ([]model.AccountInfo, error) {
	s.mu.RLock()
	needsBackup := s.requiresInvalidBackup
	s.mu.RUnlock()

	if needsBackup {
		if raw, err := os.ReadFile(s.accountPath); err == nil {
			backupFile := fmt.Sprintf("%s.invalid.%s", s.accountPath, uuid.New().String())
			_ = WriteFileAtomically(backupFile, raw, true)
		}
		s.mu.Lock()
		s.requiresInvalidBackup = false
		s.mu.Unlock()
	}

	accountsSnap := snapshotAccountList(accounts)
	accData := model.AccountStoreFile{
		Version:                  1,
		Accounts:                 accountsSnap,
		ActiveAccountID:          activeID,
		CustomTags:               append([]string{}, customTags...),
		SuppressedHostSyncEmails: normalizeSuppressedEmails(suppressedEmails),
	}
	if accData.CustomTags == nil {
		accData.CustomTags = []string{}
	}

	data, err := json.MarshalIndent(accData, "", "    ")
	if err != nil {
		return nil, fmt.Errorf("failed to marshal accounts data: %w", err)
	}

	if err := WriteFileAtomically(s.accountPath, data, true); err != nil {
		return nil, fmt.Errorf("failed to atomically write accounts file: %w", err)
	}
	return accountsSnap, nil
}

// persistAccountsLocked 先原子落盘，再在极短写锁内提交内存状态。
// 调用方必须已持有 s.accountWriteMu，且不得持有 s.mu。
func (s *AccountStore) persistAccountsLocked(accounts []model.AccountInfo, activeID string, customTags []string, suppressedEmails []string) error {
	normalizedSuppressed := normalizeSuppressedEmails(suppressedEmails)
	accountsSnap, err := s.writeAccountsFileOnlyLocked(accounts, activeID, customTags, normalizedSuppressed)
	if err != nil {
		return err
	}

	s.mu.Lock()
	s.accounts = accountsSnap
	s.activeAccountID = activeID
	if customTags == nil {
		s.customTags = []string{}
	} else {
		s.customTags = append([]string{}, customTags...)
	}
	s.suppressedHostSyncEmails = normalizedSuppressed
	s.pendingNormalization = false
	s.mu.Unlock()
	return nil
}
