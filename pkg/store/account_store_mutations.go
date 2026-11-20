package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// Load Clean Architecture 标准上下文读取接口
func (s *AccountStore) Load(ctx context.Context) (*model.AccountStoreFile, error) {
	if err := s.loadAccounts(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	res := model.AccountStoreFile{
		Version:                  1,
		Accounts:                 snapshotAccountList(s.accounts),
		ActiveAccountID:          s.activeAccountID,
		CustomTags:               append([]string{}, s.customTags...),
		SuppressedHostSyncEmails: slices.Clone(s.suppressedHostSyncEmails),
	}
	return &res, nil
}

// Save Clean Architecture 标准上下文写入接口
func (s *AccountStore) Save(ctx context.Context, file *model.AccountStoreFile) error {
	if file == nil {
		return fmt.Errorf("cannot save nil account store file")
	}
	return s.mutateAccountsWithSuppression(func(_ []model.AccountInfo, _ string, _ []string, _ []string) ([]model.AccountInfo, string, []string, []string, bool, error) {
		return snapshotAccountList(file.Accounts), file.ActiveAccountID, append([]string{}, file.CustomTags...), normalizeSuppressedEmails(file.SuppressedHostSyncEmails), true, nil
	})
}

// GetAccount 根据 ID 获取单个账号
func (s *AccountStore) GetAccount(ctx context.Context, id string) (*model.AccountInfo, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if idx := findAccountIndex(s.accounts, id, accountLookupByIDOrTrimmedEmail); idx >= 0 {
		cp := snapshotAccount(s.accounts[idx])
		return &cp, nil
	}
	return nil, fmt.Errorf("account not found: %s", id)
}

// TogglePinAccount 切换账号的置顶状态
func (s *AccountStore) TogglePinAccount(id string) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		idx := findAccountIndex(accounts, id, accountLookupByID)
		if idx < 0 {
			return nil, "", nil, false, fmt.Errorf("account not found: %s", id)
		}
		accounts[idx].IsPinned = !accounts[idx].IsPinned
		return accounts, activeID, customTags, true, nil
	})
}

// CreateCustomTag 创建全局自定义标签
func (s *AccountStore) CreateCustomTag(tag string) error {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return nil
	}
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		if slices.Contains(customTags, tag) {
			return nil, "", nil, false, nil
		}
		nextTags := append(append([]string{}, customTags...), tag)
		return accounts, activeID, nextTags, true, nil
	})
}

// RenameCustomTag 重命名全局自定义标签并级联更新所有引用该标签的账号
func (s *AccountStore) RenameCustomTag(oldTag, newTag string) error {
	oldTag = strings.TrimSpace(oldTag)
	newTag = strings.TrimSpace(newTag)
	if oldTag == "" || newTag == "" || oldTag == newTag {
		return nil
	}
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		// 1. 更新全局标签库
		updatedTags := make([]string, 0, len(customTags))
		found := false
		for _, t := range customTags {
			if t == oldTag {
				updatedTags = append(updatedTags, newTag)
				found = true
			} else if t == newTag {
				// 避免重复
			} else {
				updatedTags = append(updatedTags, t)
			}
		}
		if !found {
			updatedTags = append(updatedTags, newTag)
		}

		// 2. 级联更新账号中的标签
		for i := range accounts {
			hasOld := false
			newAccTags := make([]string, 0, len(accounts[i].Tags))
			for _, t := range accounts[i].Tags {
				if t == oldTag {
					hasOld = true
					newAccTags = append(newAccTags, newTag)
				} else {
					newAccTags = append(newAccTags, t)
				}
			}
			if hasOld {
				accounts[i].Tags = newAccTags
			}
		}
		return accounts, activeID, updatedTags, true, nil
	})
}

// DeleteCustomTag 删除全局自定义标签并级联从所有账号中移除
func (s *AccountStore) DeleteCustomTag(tag string) error {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return nil
	}
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		// 1. 从全局库移除
		updatedTags := make([]string, 0, len(customTags))
		for _, t := range customTags {
			if t != tag {
				updatedTags = append(updatedTags, t)
			}
		}

		// 2. 级联从所有账号中移除该标签
		for i := range accounts {
			newAccTags := make([]string, 0, len(accounts[i].Tags))
			for _, t := range accounts[i].Tags {
				if t != tag {
					newAccTags = append(newAccTags, t)
				}
			}
			accounts[i].Tags = newAccTags
		}
		return accounts, activeID, updatedTags, true, nil
	})
}

// CleanInvalidAccounts 清理除当前激活账号外所有状态为 ERROR 或已过期的账号
func (s *AccountStore) CleanInvalidAccounts() (int, error) {
	removedCount := 0
	var removedIDs []string
	err := s.mutateAccountsWithSuppression(func(accounts []model.AccountInfo, activeID string, customTags []string, suppressedEmails []string) ([]model.AccountInfo, string, []string, []string, bool, error) {
		initialCount := len(accounts)
		retained := make([]model.AccountInfo, 0, initialCount)
		removedIDs = nil
		var removedEmails []string

		for _, acc := range accounts {
			// 激活账号必须保留
			if acc.ID == activeID || acc.IsActive {
				retained = append(retained, acc)
				continue
			}
			// 过滤错误/过期状态或凭据已自然过期的账号
			if acc.Status == model.AccountStatusError ||
				acc.Status == model.AccountStatusExpired ||
				(acc.Tokens.AccessToken == "" && acc.Tokens.RefreshToken == "") ||
				(acc.Tokens.RefreshToken == "" && IsOAuthTokenExpired(acc.Tokens)) {
				removedIDs = append(removedIDs, acc.ID)
				if email := strings.TrimSpace(acc.Profile.Email); email != "" {
					removedEmails = append(removedEmails, email)
				}
				continue
			}
			retained = append(retained, acc)
		}

		removedCount = initialCount - len(retained)
		nextSuppressed := addSuppressedEmails(suppressedEmails, removedEmails...)
		return retained, activeID, customTags, nextSuppressed, removedCount > 0, nil
	})
	if err != nil {
		return 0, err
	}
	if len(removedIDs) > 0 {
		_ = s.deleteQuotaSnapshots(removedIDs...)
	}
	return removedCount, nil
}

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
	s.mu.RUnlock()

	var target model.AccountInfo
	var targetIdx = -1
	for i := range accounts {
		if accounts[i].ID == acc.ID || (accounts[i].Profile.Email != "" && strings.EqualFold(accounts[i].Profile.Email, acc.Profile.Email)) {
			accounts[i].IsActive = true
			accounts[i].Status = model.AccountStatusActive
			accounts[i].Tokens = MergeOAuthTokens(accounts[i].Tokens, acc.Tokens)
			if acc.Profile.Tier != "" {
				accounts[i].Profile.Tier = acc.Profile.Tier
			}
			if acc.Profile.Name != "" {
				accounts[i].Profile.Name = acc.Profile.Name
			}
			if acc.Profile.AvatarURL != "" {
				accounts[i].Profile.AvatarURL = acc.Profile.AvatarURL
			}
			target = accounts[i]
			targetIdx = i
		} else {
			accounts[i].IsActive = false
		}
	}

	if targetIdx < 0 {
		acc.IsActive = true
		acc.Status = model.AccountStatusActive
		target = acc
		accounts = append([]model.AccountInfo{target}, accounts...)
	} else if targetIdx > 0 {
		// target 是值副本，不受原切片重排影响。
		copy(accounts[1:targetIdx+1], accounts[:targetIdx])
		accounts[0] = target
	}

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
	s.mu.Unlock()
	return nil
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

// ============================================================================
// KMP AccountPersistence 契约对齐（data/storage/AccountStore.kt）
// ============================================================================

// MergeOAuthTokens 将刷新结果合并进现有凭据。
// OAuth refresh grant 可能不返回 id_token 或新的 refresh_token，
// 此时必须保留账号自身旧值，避免跨认证载体产生不一致（对齐 OAuthTokens.mergeRefreshResult）。
func MergeOAuthTokens(current, refreshed model.OAuthTokens) model.OAuthTokens {
	merged := refreshed
	refreshedAccess := strings.TrimSpace(merged.AccessToken)
	currentAccess := strings.TrimSpace(current.AccessToken)
	if (refreshedAccess == "" || strings.HasPrefix(refreshedAccess, "host:")) &&
		currentAccess != "" && !strings.HasPrefix(currentAccess, "host:") {
		merged.AccessToken = current.AccessToken
		merged.ExpiryTimestamp = current.ExpiryTimestamp
	}
	if strings.TrimSpace(merged.RefreshToken) == "" {
		merged.RefreshToken = current.RefreshToken
	}
	if strings.TrimSpace(merged.TokenType) == "" {
		merged.TokenType = current.TokenType
	}
	if merged.IDToken == nil || strings.TrimSpace(*merged.IDToken) == "" {
		merged.IDToken = current.IDToken
	}
	return merged
}

// IsOAuthTokenExpiringSoon 判断凭据是否将在 bufferSeconds 内过期（对齐 OAuthTokens.isExpiringSoon）。
// ExpiryTimestamp 兼容秒级与毫秒级历史数据。
func IsOAuthTokenExpiringSoon(tokens model.OAuthTokens, bufferSeconds int64) bool {
	access := strings.TrimSpace(tokens.AccessToken)
	if (access == "" || strings.HasPrefix(access, "host:")) && strings.TrimSpace(tokens.RefreshToken) != "" {
		return true
	}
	expirySec := tokens.ExpiryTimestamp
	if expirySec > 100_000_000_000 { // 毫秒级归一化
		expirySec = expirySec / 1000
	}
	if expirySec <= 0 {
		return false
	}
	nowSec := time.Now().Unix()
	return expirySec-nowSec <= bufferSeconds
}

// IsOAuthTokenExpired 判断 access token 是否已完全过期（对齐 OAuthTokens.isExpired）。
func IsOAuthTokenExpired(tokens model.OAuthTokens) bool {
	access := strings.TrimSpace(tokens.AccessToken)
	if (access == "" || strings.HasPrefix(access, "host:")) && strings.TrimSpace(tokens.RefreshToken) != "" {
		return true
	}
	expirySec := tokens.ExpiryTimestamp
	if expirySec > 100_000_000_000 {
		expirySec /= 1000
	}
	return expirySec > 0 && expirySec <= time.Now().Unix()
}

// UpdateTokens 更新指定账号（按邮箱，忽略大小写）的凭据与资料。
// 成功后账号回到 ACTIVE 并清除错误信息（对齐 AccountStore.updateTokens）。
func (s *AccountStore) UpdateTokens(email string, tokens model.OAuthTokens, name string, avatarURL string) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		idx := findAccountIndex(accounts, email, accountLookupByEmail)
		if idx < 0 {
			return nil, "", nil, false, fmt.Errorf("账号不存在: %s", email)
		}
		nextAccounts, nextActiveID := applyTokenUpdate(accounts, activeID, idx, tokens, name, avatarURL)
		return nextAccounts, nextActiveID, customTags, true, nil
	})
}

// UpdateTokensIfUnchanged 仅在账号 ID 和完整凭据仍与快照一致时提交续签结果。
// 返回 false、nil 表示账号已删除或凭据已变化；落盘失败返回错误且不发布新状态。
func (s *AccountStore) UpdateTokensIfUnchanged(accountID string, expected, tokens model.OAuthTokens) (bool, error) {
	if accountID == "" {
		return false, nil
	}
	committed := false
	err := s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		idx := findAccountIndex(accounts, accountID, accountLookupByID)
		if idx < 0 || !reflect.DeepEqual(accounts[idx].Tokens, expected) {
			return nil, "", nil, false, nil
		}
		nextAccounts, nextActiveID := applyTokenUpdate(accounts, activeID, idx, tokens, "", "")
		committed = true
		return nextAccounts, nextActiveID, customTags, true, nil
	})
	if err != nil {
		return false, err
	}
	return committed, nil
}

// UpdateAccessTokenIfPresent 仅在账号仍存在且 RefreshToken 未变化时原地更新 AccessToken 与过期时间。
// 不修改账号状态、LastRefreshedAt 或其他字段，也不复活已删除账号。
func (s *AccountStore) UpdateAccessTokenIfPresent(accountID string, refreshToken string, accessToken string, expiresAt int64) (bool, error) {
	if accountID == "" || refreshToken == "" {
		return false, nil
	}
	committed := false
	err := s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		idx := findAccountIndex(accounts, accountID, accountLookupByID)
		if idx < 0 || accounts[idx].Tokens.RefreshToken != refreshToken {
			return nil, "", nil, false, nil
		}
		accounts[idx].Tokens.AccessToken = accessToken
		accounts[idx].Tokens.ExpiryTimestamp = expiresAt
		committed = true
		return accounts, activeID, customTags, true, nil
	})
	if err != nil {
		return false, err
	}
	return committed, nil
}

func applyTokenUpdate(accounts []model.AccountInfo, activeID string, idx int, tokens model.OAuthTokens, name string, avatarURL string) ([]model.AccountInfo, string) {
	acc := accounts[idx]
	acc.Tokens = MergeOAuthTokens(acc.Tokens, tokens)
	if strings.TrimSpace(name) != "" {
		acc.Profile.Name = name
	}
	if strings.TrimSpace(avatarURL) != "" {
		acc.Profile.AvatarURL = avatarURL
	}
	acc.Status = model.AccountStatusActive
	acc.LastRefreshedAt = time.Now().UnixMilli()
	acc.LastErrorMessage = nil
	accounts[idx] = acc

	nextActiveID := activeID
	if acc.IsActive {
		for i := range accounts {
			accounts[i].IsActive = i == idx
		}
		nextActiveID = acc.ID
	}
	return accounts, nextActiveID
}

// MarkAccountError 将账号标记为 ERROR 并记录错误原因（对齐 AccountStore.markAccountError）。
// 账号不存在时静默成功，避免巡检循环因个别脏数据中断。
func (s *AccountStore) MarkAccountError(email string, errorMessage string) error {
	return s.MarkAccountStatus(email, model.AccountStatusError, &errorMessage)
}

// MarkAccountStatus 按 ID 或邮箱更新账号状态与错误信息，errorMessage 传 nil 表示清除。
// 状态未变化时跳过落盘，供配额巡检与续签自愈反复调用。
func (s *AccountStore) MarkAccountStatus(idOrEmail string, status model.AccountStatus, errorMessage *string) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		idx := findAccountIndex(accounts, idOrEmail, accountLookupByIDOrTrimmedEmail)
		if idx < 0 {
			return nil, "", nil, false, nil
		}
		if accounts[idx].Status == status && reflect.DeepEqual(accounts[idx].LastErrorMessage, errorMessage) {
			return nil, "", nil, false, nil
		}

		accounts[idx].Status = status
		accounts[idx].LastErrorMessage = nil
		if errorMessage != nil {
			msg := *errorMessage
			accounts[idx].LastErrorMessage = &msg
		}
		return accounts, activeID, customTags, true, nil
	})
}

// UpdateAccountNote 更新指定账号的自定义备注（对齐 AccountStore.updateAccountNote）。
// note 传空或空串时清除备注。
func (s *AccountStore) UpdateAccountNote(idOrEmail string, note string) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		targetIdx := findAccountIndex(accounts, idOrEmail, accountLookupByIDOrTrimmedEmail)
		if targetIdx < 0 {
			return nil, "", nil, false, fmt.Errorf("未找到账号: %s", idOrEmail)
		}

		trimmed := strings.TrimSpace(note)
		if trimmed == "" {
			accounts[targetIdx].CustomNote = nil
		} else {
			accounts[targetIdx].CustomNote = &trimmed
		}
		return accounts, activeID, customTags, true, nil
	})
}

// UpdateGeminiStatus 更新单个账号的 Gemini 可用性状态（对齐 AccountStore.updateGeminiStatus）。
func (s *AccountStore) UpdateGeminiStatus(accountID string, status model.ProviderStatus) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		idx := findAccountIndex(accounts, accountID, accountLookupByID)
		if idx < 0 {
			return nil, "", nil, false, fmt.Errorf("未找到账号: %s", accountID)
		}
		if accounts[idx].GeminiStatus == status {
			return nil, "", nil, false, nil
		}

		accounts[idx].GeminiStatus = status
		return accounts, activeID, customTags, true, nil
	})
}

// UpdateClaudeStatus 更新单个账号的 Claude 可用性状态（对齐 AccountStore.updateClaudeStatus）。
func (s *AccountStore) UpdateClaudeStatus(accountID string, status model.ProviderStatus) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		idx := findAccountIndex(accounts, accountID, accountLookupByID)
		if idx < 0 {
			return nil, "", nil, false, fmt.Errorf("未找到账号: %s", accountID)
		}
		if accounts[idx].ClaudeStatus == status {
			return nil, "", nil, false, nil
		}

		accounts[idx].ClaudeStatus = status
		return accounts, activeID, customTags, true, nil
	})
}

// UpdateClaudeStatuses 批量更新 Claude 状态（对齐 AccountStore.updateClaudeStatuses）。
func (s *AccountStore) UpdateClaudeStatuses(statuses map[string]model.ProviderStatus) error {
	if len(statuses) == 0 {
		return nil
	}
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		changed := false
		for i := range accounts {
			if status, ok := statuses[accounts[i].ID]; ok {
				if accounts[i].ClaudeStatus != status {
					accounts[i].ClaudeStatus = status
					changed = true
				}
			}
		}
		return accounts, activeID, customTags, changed, nil
	})
}

// UpdateAccountTier 更新账号订阅等级（对齐 AccountStore.updateAccountTier）。
func (s *AccountStore) UpdateAccountTier(accountID string, tier model.AccountTier) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		idx := findAccountIndex(accounts, accountID, accountLookupByIDOrEmail)
		if idx < 0 {
			return nil, "", nil, false, fmt.Errorf("未找到账号: %s", accountID)
		}
		if accounts[idx].Profile.Tier == tier {
			return nil, "", nil, false, nil
		}

		accounts[idx].Profile.Tier = tier
		return accounts, activeID, customTags, true, nil
	})
}

// UpdateAccountProxyConfig 更新账号专属代理配置（nil 表示恢复直连）。
func (s *AccountStore) UpdateAccountProxyConfig(id string, proxyConfig *model.AccountProxyConfig) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		idx := findAccountIndex(accounts, id, accountLookupByIDOrEmail)
		if idx < 0 {
			return nil, "", nil, false, fmt.Errorf("未找到账号: %s", id)
		}
		if reflect.DeepEqual(accounts[idx].ProxyConfig, proxyConfig) {
			return nil, "", nil, false, nil
		}
		accounts[idx].ProxyConfig = proxyConfig
		return accounts, activeID, customTags, true, nil
	})
}
