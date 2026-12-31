package store

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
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

// GetAccount 根据 ID 获取单个账号
func (s *AccountStore) GetAccount(ctx context.Context, id string) (*model.AccountInfo, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if idx := findAccountIndex(s.accounts, id, accountLookupByIDOrTrimmedEmail); idx >= 0 {
		cp := SnapshotAccount(s.accounts[idx])
		return &cp, nil
	}
	return nil, fmt.Errorf("account not found: %s", id)
}

func (s *AccountStore) IsAccountDisabled(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	idx := findAccountIndex(s.accounts, id, accountLookupByID)
	return idx >= 0 && s.accounts[idx].Disabled
}

// SetAccountDisabled 只更新本机的手动禁用标记，不改凭据与健康状态。
func (s *AccountStore) SetAccountDisabled(id string, disabled bool) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		idx := findAccountIndex(accounts, id, accountLookupByID)
		if idx < 0 {
			return nil, "", nil, false, fmt.Errorf("account not found: %s", id)
		}
		changed := accounts[idx].Disabled != disabled
		accounts[idx].Disabled = disabled
		return accounts, activeID, customTags, changed, nil
	})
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

// BatchUpdateAccountTags 仅对身份仍匹配的账号增删标签。基于写锁内的当前值，一次落盘，不改备注。
func (s *AccountStore) BatchUpdateAccountTags(confirmed map[string]string, tags []string, remove bool) (int, error) {
	delta := dedupTrimmedTags(tags)
	changed := 0
	err := s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		for i := range accounts {
			a := &accounts[i]
			if email, ok := confirmed[a.ID]; !ok || !strings.EqualFold(email, a.Profile.Email) {
				continue
			}
			next := a.Tags
			if remove {
				next = slices.DeleteFunc(next, func(tag string) bool { return slices.Contains(delta, tag) })
			} else {
				next = dedupTrimmedTags(next, delta)
			}
			if !slices.Equal(a.Tags, next) {
				a.Tags = next
				changed++
			}
		}
		if !remove && changed > 0 {
			customTags = dedupTrimmedTags(customTags, delta)
		}
		return accounts, activeID, customTags, changed > 0, nil
	})
	if err != nil {
		return 0, err
	}
	return changed, nil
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
	return s.CleanInvalidAccountsIn(nil)
}

// CleanInvalidAccountsIn 在写锁内复核状态和已确认的账号身份。nil 用于旧版全量清理。
func (s *AccountStore) CleanInvalidAccountsIn(confirmed map[string]string) (int, error) {
	removedCount := 0
	var removedIDs []string
	err := s.mutateAccountsWithSuppression(func(accounts []model.AccountInfo, activeID string, customTags []string, suppressedEmails []string) ([]model.AccountInfo, string, []string, []string, bool, error) {
		initialCount := len(accounts)
		retained := make([]model.AccountInfo, 0, initialCount)
		removedIDs = nil
		var removedEmails []string

		for _, acc := range accounts {
			// 即使用户确认期间账号发生了变化，也不扩大清理范围。
			email, ok := confirmed[acc.ID]
			if acc.ID == activeID || acc.IsActive || confirmed != nil && (!ok || !strings.EqualFold(acc.Profile.Email, email)) {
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

// ============================================================================
// 账号凭据与元数据持久化更新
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
	// 同一次授权续期时，上游可以省略 scope 和 id_token。更换授权时不能混入上一份授权的身份。
	if merged.RefreshToken == current.RefreshToken {
		if merged.AICodeScope == "" {
			merged.AICodeScope = current.AICodeScope
		}
		if merged.IDToken == nil || strings.TrimSpace(*merged.IDToken) == "" {
			merged.IDToken = current.IDToken
		}
	}
	if strings.TrimSpace(merged.TokenType) == "" {
		merged.TokenType = current.TokenType
	}
	return merged
}

// IsOAuthTokenExpiringSoon 判断凭据是否将在 bufferSeconds 内过期（对齐 OAuthTokens.isExpiringSoon）。
// ExpiryTimestamp 兼容秒级与毫秒级历史数据。
func IsOAuthTokenExpiringSoon(tokens model.OAuthTokens, bufferSeconds int64) bool {
	return tokens.IsExpiringSoon(bufferSeconds)
}

// IsOAuthTokenExpired 判断 access token 是否已完全过期（对齐 OAuthTokens.isExpired）。
func IsOAuthTokenExpired(tokens model.OAuthTokens) bool {
	return tokens.IsExpired()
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
// 不修改账号状态、LastRefreshedAt 或其他字段，也不复活已删除账号（专供只读调试链路）。
func (s *AccountStore) UpdateAccessTokenIfPresent(accountID, refreshToken string, refreshed model.OAuthTokens) (bool, error) {
	return s.updateAccessTokenIfPresent(accountID, refreshToken, refreshed, false)
}

// RefreshAccessTokenIfPresent 在账号仍存在且 RefreshToken 未变化时原地更新 AccessToken、过期时间与 LastRefreshedAt。
// 不直接改写账号状态或错误原因（状态自愈由配额恢复链路按白名单原子提交），也不复活已删除账号。
func (s *AccountStore) RefreshAccessTokenIfPresent(accountID, refreshToken string, refreshed model.OAuthTokens) (bool, error) {
	return s.updateAccessTokenIfPresent(accountID, refreshToken, refreshed, true)
}

func (s *AccountStore) updateAccessTokenIfPresent(accountID, refreshToken string, refreshed model.OAuthTokens, touchLastRefreshed bool) (bool, error) {
	if accountID == "" || refreshToken == "" {
		return false, nil
	}
	committed := false
	err := s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		idx := findAccountIndex(accounts, accountID, accountLookupByID)
		if idx < 0 || accounts[idx].Tokens.RefreshToken != refreshToken {
			return nil, "", nil, false, nil
		}
		accounts[idx].Tokens.AccessToken = refreshed.AccessToken
		accounts[idx].Tokens.ExpiryTimestamp = refreshed.ExpiryTimestamp
		if refreshed.AICodeScope != "" {
			accounts[idx].Tokens.AICodeScope = refreshed.AICodeScope
		}
		if touchLastRefreshed {
			accounts[idx].LastRefreshedAt = time.Now().UnixMilli()
		}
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
	if acc.IsSuspended() {
		acc.Status = model.AccountStatusError
	} else {
		acc.Status = model.AccountStatusActive
		acc.LastErrorMessage = nil
	}
	acc.LastRefreshedAt = time.Now().UnixMilli()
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

// RestoreAccountStatusIfCurrent 仅在状态和错误原因仍与读取时一致时恢复账号。
func (s *AccountStore) RestoreAccountStatusIfCurrent(id string, expected model.AccountStatus, expectedError *string) (bool, error) {
	if expected == model.AccountStatusActive && expectedError == nil {
		return false, nil
	}
	changed := false
	err := s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		idx := findAccountIndex(accounts, id, accountLookupByID)
		if idx < 0 || accounts[idx].Status != expected || !reflect.DeepEqual(accounts[idx].LastErrorMessage, expectedError) {
			return nil, "", nil, false, nil
		}
		accounts[idx].Status = model.AccountStatusActive
		accounts[idx].LastErrorMessage = nil
		changed = true
		return accounts, activeID, customTags, true, nil
	})
	return changed && err == nil, err
}

// MarkAccountStatus 按 ID 或邮箱更新账号状态与错误信息，errorMessage 传 nil 表示清除。
// 状态未变化时跳过落盘，供配额巡检与续签自愈反复调用。
func (s *AccountStore) MarkAccountStatus(idOrEmail string, status model.AccountStatus, errorMessage *string) error {
	var targetID, targetEmail string
	err := s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		idx := findAccountIndex(accounts, idOrEmail, accountLookupByIDOrTrimmedEmail)
		if idx < 0 {
			return nil, "", nil, false, nil
		}
		targetID = accounts[idx].ID
		targetEmail = accounts[idx].Profile.Email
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
	if err != nil {
		return err
	}
	if status == model.AccountStatusError && errorMessage != nil && model.IsAccountSuspendedMessage(*errorMessage) && targetID != "" {
		s.syncSuspendedQuotaSnapshot(targetID, targetEmail, *errorMessage)
	}
	return nil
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

// UpdateClaudeStatus 更新单个账号的 Claude 可用性状态。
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

// UpdateAccountProxyConfig 更新账号专属代理配置（nil 表示恢复全局策略）。
func (s *AccountStore) UpdateAccountProxyConfig(id string, proxyConfig *model.AccountProxyConfig) error {
	return s.UpdateAccountProxyConfigIfCurrent(id, proxyConfig, nil)
}

// UpdateAccountProxyConfigIfCurrent 在同一次仓储变更中比对探测前的账号和代理，避免覆盖后来的编辑。
func (s *AccountStore) UpdateAccountProxyConfigIfCurrent(id string, proxyConfig *model.AccountProxyConfig, before *model.AccountInfo) error {
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		idx := findAccountIndex(accounts, id, accountLookupByIDOrEmail)
		if idx < 0 {
			return nil, "", nil, false, fmt.Errorf("未找到账号: %s", id)
		}
		if before != nil && (accounts[idx].ID != before.ID || !strings.EqualFold(accounts[idx].Profile.Email, before.Profile.Email) ||
			!reflect.DeepEqual(accounts[idx].ProxyConfig, before.ProxyConfig)) {
			return nil, "", nil, false, fmt.Errorf("测试期间账号或代理已变更，请重新检查")
		}
		if reflect.DeepEqual(accounts[idx].ProxyConfig, proxyConfig) {
			return nil, "", nil, false, nil
		}
		accounts[idx].ProxyConfig = proxyConfig
		return accounts, activeID, customTags, true, nil
	})
}

// UpdateAccountUltraTier 更新用户手动标记的 Ultra 倍率档位（"5x" | "20x" | ""，空串恢复按快照自动推断）。
func (s *AccountStore) UpdateAccountUltraTier(idOrEmail string, ultraTier model.UltraTier) error {
	normalized, ok := model.NormalizeUltraTier(ultraTier)
	if !ok {
		return fmt.Errorf("无效的 Ultra 档位: %s（仅支持 5x、20x 或留空自动识别）", ultraTier)
	}
	return s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		idx := findAccountIndex(accounts, idOrEmail, accountLookupByIDOrTrimmedEmail)
		if idx < 0 {
			return nil, "", nil, false, fmt.Errorf("未找到账号: %s", idOrEmail)
		}
		if accounts[idx].UltraTier == normalized {
			return nil, "", nil, false, nil
		}
		accounts[idx].UltraTier = normalized
		return accounts, activeID, customTags, true, nil
	})
}
