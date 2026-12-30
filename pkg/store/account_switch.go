package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// CommitSwitchedAccount 提交切号结果：更新激活状态、设为主账号并写入 active-account.json
func (s *AccountStore) CommitSwitchedAccount(acc model.AccountInfo) error {
	return s.commitSwitchedAccount(acc, s.writeActiveAccountSnapshotLocked)
}

// writeMirror 必须像 WriteFileAtomically 一样：返回错误时不改变原目标文件。
// 独立参数只用于验证第二次写入和补偿失败，不改变其他账号保存路径。
func (s *AccountStore) commitSwitchedAccount(acc model.AccountInfo, writeMirror func(model.AccountInfo) error) error {
	s.accountWriteMu.Lock()
	defer s.accountWriteMu.Unlock()

	originalBytes, readErr := os.ReadFile(s.accountPath)
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		return fmt.Errorf("capture accounts before switch: %w", readErr)
	}
	defer clear(originalBytes)
	originalExisted := readErr == nil

	s.mu.RLock()
	accounts := snapshotAccountList(s.accounts)
	customTags := append([]string{}, s.customTags...)
	suppressed := slices.Clone(s.suppressedHostSyncEmails)
	originalBackup := s.requiresInvalidBackup
	targetIdx, err := importAccountIndex(accounts, acc)
	var suspendedErr *string
	if targetIdx >= 0 {
		suspendedErr = s.suspendedErrorMessageLocked(accounts[targetIdx])
	}
	s.mu.RUnlock()
	if err != nil {
		return err
	}

	accounts = prepareSwitchedAccounts(accounts, targetIdx, acc, suspendedErr)
	target := accounts[0]
	nextSuppressed := removeSuppressedEmails(suppressed, target.Profile.Email)

	// 两次落盘完成前，绝不向读者发布中间状态。
	accountsSnap, err := s.writeAccountsFileOnlyLocked(accounts, target.ID, customTags, nextSuppressed)
	if err != nil {
		return err
	}
	if err := writeMirror(target); err != nil {
		var restoreErr error
		if originalExisted {
			restoreErr = WriteFileAtomically(s.accountPath, originalBytes, true)
		} else {
			restoreErr = os.Remove(s.accountPath)
			if errors.Is(restoreErr, os.ErrNotExist) {
				restoreErr = nil
			}
		}
		s.mu.Lock()
		s.requiresInvalidBackup = originalBackup
		if restoreErr != nil {
			s.pendingNormalization = true
		}
		s.mu.Unlock()
		err = fmt.Errorf("write active account mirror: %w", err)
		if restoreErr != nil {
			return errors.Join(err, fmt.Errorf("补偿账号文件失败，磁盘状态可能不一致: %w", restoreErr))
		}
		return err
	}

	s.mu.Lock()
	s.accounts = accountsSnap
	s.activeAccountID = target.ID
	s.suppressedHostSyncEmails = nextSuppressed
	s.pendingNormalization = false
	s.snapshotRev++
	s.mu.Unlock()
	return nil
}

// 在独立草稿中合并目标账号并移到首位。其余账号保持相对顺序。
func prepareSwitchedAccounts(accounts []model.AccountInfo, targetIdx int, acc model.AccountInfo, suspendedErr *string) []model.AccountInfo {
	for i := range accounts {
		accounts[i].IsActive = i == targetIdx
	}
	if targetIdx < 0 {
		acc.CloudCodeProjectID = ""
		acc.IsActive = true
		acc.Status = model.AccountStatusActive
		return append([]model.AccountInfo{acc}, accounts...)
	}

	target := accounts[targetIdx]
	if suspendedErr != nil {
		target.Status = model.AccountStatusError
		target.LastErrorMessage = clonePtr(suspendedErr)
	} else {
		target.Status = model.AccountStatusActive
		target.LastErrorMessage = nil
	}
	target.Tokens = MergeOAuthTokens(target.Tokens, acc.Tokens)
	if acc.Profile.Tier != "" {
		target.Profile.Tier = acc.Profile.Tier
	}
	if acc.Profile.Name != "" {
		target.Profile.Name = acc.Profile.Name
	}
	if acc.Profile.AvatarURL != "" {
		target.Profile.AvatarURL = acc.Profile.AvatarURL
	}
	copy(accounts[1:], accounts[:targetIdx])
	accounts[0] = target
	return accounts
}

func (s *AccountStore) writeActiveAccountSnapshotLocked(acc model.AccountInfo) error {
	dir := s.paths.SharedRuntimeDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	targetFile := filepath.Join(dir, "active-account.json")
	snapshot := model.ActiveAccountSnapshot{
		Version:    1,
		AccountID:  acc.ID,
		Email:      acc.Profile.Email,
		Source:     "antigravity-studio",
		SwitchedAt: time.Now().UnixMilli(),
	}
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomically(targetFile, data, true)
}
