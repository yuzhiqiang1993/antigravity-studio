package store

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"runtime"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// ImportAuthenticatedAccount 导入认证换票结果（authenticationImport = true）。
// 保护本地用户维护的备注、标签、代理与排序，仅合并有效凭据与最新资料。
func (s *AccountStore) ImportAuthenticatedAccount(acc model.AccountInfo) error {
	_, err := s.saveAccountWithMode(acc, true, false)
	return err
}

// ImportHostSyncedAccount 专供宿主自动同步使用的认证导入。
// 若该邮箱已被用户主动删除（处于抑制名单）且当前不在池中，则在写锁内原子跳过，避免自动复活。
func (s *AccountStore) ImportHostSyncedAccount(acc model.AccountInfo) (bool, error) {
	return s.saveAccountWithMode(acc, true, true)
}

// ID 属于另一邮箱时绝不能按邮箱命中后提前返回，包括同一批次刚加入的记录。
func importAccountIndex(accounts []model.AccountInfo, acc model.AccountInfo) (int, error) {
	email := strings.TrimSpace(acc.Profile.Email)
	idx := -1
	for i, a := range accounts {
		if email != "" && strings.EqualFold(strings.TrimSpace(a.Profile.Email), email) {
			if idx >= 0 {
				return -1, fmt.Errorf("本机存在多个相同邮箱的账号，无法确认导入身份")
			}
			idx = i
		} else if acc.ID != "" && a.ID == acc.ID {
			return -1, fmt.Errorf("账号 ID 与其他邮箱冲突，禁止覆盖: %s", acc.ID)
		}
	}
	// 旧备份可能已留下重复 ID；按邮箱合并也必须确认将要保留的本机 ID 唯一。
	if idx >= 0 && acc.ID != accounts[idx].ID {
		for i, a := range accounts {
			if i != idx && a.ID == accounts[idx].ID {
				return -1, fmt.Errorf("本机账号 ID 不唯一: %s", a.ID)
			}
		}
	}
	return idx, nil
}

func prepareImportedAccount(accounts []model.AccountInfo, acc *model.AccountInfo) (int, error) {
	idx, err := importAccountIndex(accounts, *acc)
	if err != nil {
		return -1, err
	}
	// 备份、宿主和 IPC 传入的 project 未经本机验证。只继承本机对同一邮箱的结果。
	if idx >= 0 {
		acc.ID = accounts[idx].ID
		acc.Disabled = accounts[idx].Disabled
		acc.CloudCodeProjectID = accounts[idx].CloudCodeProjectID
	} else {
		acc.Disabled = false
		acc.CloudCodeProjectID = ""
		if acc.ID == "" {
			acc.ID = "acc_" + uuid.NewString()
		}
	}
	return idx, nil
}

func (s *AccountStore) saveAccountWithMode(acc model.AccountInfo, authenticationImport bool, respectHostSyncSuppression bool) (bool, error) {
	if !model.IsValidAccount(acc) {
		return false, fmt.Errorf("账号数据不完整或邮箱无效，禁止保存: %s", acc.Profile.Email)
	}

	s.accountWriteMu.Lock()
	defer s.accountWriteMu.Unlock()

	s.mu.RLock()
	oldAccounts := s.accounts
	oldActive := s.activeAccountID
	customTags := append([]string{}, s.customTags...)
	oldSuppressed := slices.Clone(s.suppressedHostSyncEmails)
	requiresBackup := s.requiresInvalidBackup
	pendingNorm := s.pendingNormalization
	suspendedByID := make(map[string]string)
	if authenticationImport {
		for _, a := range s.accounts {
			if msg := s.suspendedErrorMessageLocked(a); msg != nil {
				suspendedByID[a.ID] = *msg
			}
		}
	}
	s.mu.RUnlock()

	email := strings.TrimSpace(acc.Profile.Email)
	existingIndex, err := prepareImportedAccount(oldAccounts, &acc)
	if err != nil {
		return false, err
	}
	if respectHostSyncSuppression && existingIndex < 0 && hasSuppressedEmail(oldSuppressed, email) {
		return false, nil
	}

	if authenticationImport && existingIndex >= 0 {
		existing := oldAccounts[existingIndex]
		// 已被主动撤销并清空本机凭据的过期/封禁账号，禁止宿主周期自动同步将旧令牌或占位符写回。
		if respectHostSyncSuppression &&
			(existing.Status == model.AccountStatusExpired || existing.IsSuspended()) &&
			strings.TrimSpace(existing.Tokens.RefreshToken) == "" && strings.TrimSpace(existing.Tokens.AccessToken) == "" {
			return false, nil
		}
		// 宿主探测可能早于用户重登，写锁内只允许补齐缺失的凭据。
		if strings.TrimSpace(existing.Tokens.RefreshToken) != "" {
			if respectHostSyncSuppression {
				acc.Tokens = existing.Tokens
			} else if strings.TrimSpace(acc.Tokens.RefreshToken) == "" && existing.Tokens.AICodeScope == model.AICodeScopeMissing {
				return false, fmt.Errorf("本次登录没有返回新的长期授权，请重新登录并同意授权")
			}
		}
		acc = mergeImportedAccount(existing, acc)
		if msg, ok := suspendedByID[acc.ID]; ok {
			acc.Status = model.AccountStatusError
			acc.LastErrorMessage = &msg
		}
	}

	accounts, nextActiveID := applyImportedAccount(oldAccounts, oldActive, existingIndex, acc)
	nextSuppressed := oldSuppressed
	if !respectHostSyncSuppression {
		nextSuppressed = removeSuppressedEmails(oldSuppressed, email)
	}

	// 认证导入可能由宿主周期性触发；仅在状态未变且账号文件仍为普通文件时跳过落盘。
	if authenticationImport && !requiresBackup && !pendingNorm && nextActiveID == oldActive &&
		slices.Equal(oldSuppressed, nextSuppressed) && reflect.DeepEqual(oldAccounts, accounts) {
		// Windows 的 Mode().Perm() 不能反映 ACL，不用于判断是否需要重写。
		if info, err := os.Lstat(s.accountPath); err == nil && info.Mode().IsRegular() &&
			(runtime.GOOS == "windows" || info.Mode().Perm()&0o077 == 0) {
			return true, nil
		}
	}

	if err := s.persistAccountsLocked(accounts, nextActiveID, customTags, nextSuppressed); err != nil {
		return false, err
	}
	return true, nil
}

// 只替换整条记录和 IsActive，嵌套字段沿用只读快照，落盘发布前再深拷贝。
func applyImportedAccount(old []model.AccountInfo, activeID string, index int, acc model.AccountInfo) ([]model.AccountInfo, string) {
	accounts := slices.Clone(old)
	if index < 0 {
		accounts = append(accounts, acc)
	} else {
		accounts[index] = acc
	}
	activate := acc.IsActive || (activeID == "" && (index < 0 || len(accounts) == 1))
	if activate {
		activeID = acc.ID
	}
	for i := range accounts {
		if accounts[i].ID != activeID {
			accounts[i].IsActive = false
		} else if activate {
			accounts[i].IsActive = true
		}
	}
	return accounts, activeID
}

// mergeImportedAccount 将新导入的认证结果合并到已有账号。
// 保留用户维护的备注、标签与资料，只更新凭据与状态。
func mergeImportedAccount(existing, incoming model.AccountInfo) model.AccountInfo {
	merged := incoming

	// 资料：新值优先，空值回退旧值
	if strings.TrimSpace(merged.Profile.Name) == "" {
		merged.Profile.Name = existing.Profile.Name
	}
	if strings.TrimSpace(merged.Profile.AvatarURL) == "" {
		merged.Profile.AvatarURL = existing.Profile.AvatarURL
	}
	// OAuth 换票和批量导入构造的默认 Pro 不能替代已确认的套餐。
	if merged.Profile.Tier == "" || (existing.Profile.Tier != "" && incoming.Profile.Tier == model.TierPro) {
		merged.Profile.Tier = existing.Profile.Tier
		merged.Profile.PlanName = existing.Profile.PlanName
	} else if merged.Profile.PlanName == nil {
		merged.Profile.PlanName = existing.Profile.PlanName
	}

	// 凭据：refresh_token / token_type / id_token 缺失时保留旧值
	merged.Tokens = MergeOAuthTokens(existing.Tokens, merged.Tokens)

	// 用户维护字段：新值为空时保留旧值
	if merged.CustomNote == nil || strings.TrimSpace(*merged.CustomNote) == "" {
		merged.CustomNote = existing.CustomNote
	}
	if len(merged.Tags) == 0 {
		merged.Tags = existing.Tags
	}
	if merged.ProxyConfig == nil {
		merged.ProxyConfig = existing.ProxyConfig
	}
	if strings.TrimSpace(merged.UltraTier) == "" {
		merged.UltraTier = existing.UltraTier
	}
	if existing.AddedAt > 0 {
		merged.AddedAt = existing.AddedAt
	}
	if merged.LastRefreshedAt == 0 {
		merged.LastRefreshedAt = existing.LastRefreshedAt
	}
	if merged.SortOrder == 0 {
		merged.SortOrder = existing.SortOrder
	}
	if !merged.IsPinned {
		merged.IsPinned = existing.IsPinned
	}
	// 换票没有探测模型权限，不能用默认 AVAILABLE 覆盖已有筛查结果。
	if existing.GeminiStatus != "" {
		merged.GeminiStatus = existing.GeminiStatus
	}
	if existing.ClaudeStatus != "" {
		merged.ClaudeStatus = existing.ClaudeStatus
	}

	// 已有账号补授权不切换 Studio 主账号。
	merged.IsActive = existing.IsActive
	return merged
}

func (s *AccountStore) upsertAccountsBatch(incoming []model.AccountInfo, mergeExisting bool) ([]model.AccountInfo, error) {
	processed, _, err := s.upsertAccountsBatchInternal(incoming, mergeExisting, false)
	return processed, err
}

func (s *AccountStore) upsertAccountsBatchInternal(incoming []model.AccountInfo, mergeExisting, partial bool) ([]model.AccountInfo, []string, error) {
	if len(incoming) == 0 {
		return nil, nil, nil
	}

	var processed []model.AccountInfo
	var itemErrors []string
	err := s.mutateAccountsWithSuppression(func(accounts []model.AccountInfo, activeID string, customTags []string, suppressedEmails []string) ([]model.AccountInfo, string, []string, []string, bool, error) {
		processed = nil
		itemErrors = nil
		changed := false
		skipped := 0
		importedEmails := make([]string, 0, len(incoming))
		owners := make(map[string]string, len(incoming))

		for idx, acc := range incoming {
			email := strings.TrimSpace(acc.Profile.Email)
			if !model.IsValidAccount(acc) {
				skipped++
				if partial {
					itemErrors = append(itemErrors, fmt.Sprintf("第 %d 条账号 (%s) 数据不完整或邮箱无效，已跳过", idx+1, email))
				}
				continue
			}
			if acc.ID != "" {
				if owner, ok := owners[acc.ID]; ok && !strings.EqualFold(owner, email) {
					if partial {
						itemErrors = append(itemErrors, fmt.Sprintf("%s: 导入数据中账号 ID (%s) 与 %s 冲突，已跳过", email, acc.ID, owner))
						continue
					}
					return nil, "", nil, nil, false, fmt.Errorf("导入数据中同一账号 ID (%s) 对应多个邮箱: %s vs %s", acc.ID, owner, email)
				}
				owners[acc.ID] = email
			}
			existingIndex, err := prepareImportedAccount(accounts, &acc)
			if err != nil {
				if partial {
					itemErrors = append(itemErrors, fmt.Sprintf("%s: %v", email, err))
					continue
				}
				return nil, "", nil, nil, false, err
			}
			importedEmails = append(importedEmails, email)

			if existingIndex >= 0 {
				existing := accounts[existingIndex]
				next := acc
				if mergeExisting {
					next = mergeImportedAccount(existing, acc)
				}
				if !reflect.DeepEqual(existing, next) {
					accounts[existingIndex] = next
					changed = true
				}
				processed = append(processed, accounts[existingIndex])
			} else {
				accounts = append(accounts, acc)
				processed = append(processed, acc)
				changed = true
			}
		}

		if len(processed) == 0 {
			if !partial && skipped > 0 {
				return nil, "", nil, nil, false, fmt.Errorf("账号数据不完整或邮箱无效，无可导入的有效账号")
			}
			return nil, "", nil, nil, false, nil
		}

		nextSuppressed := removeSuppressedEmails(suppressedEmails, importedEmails...)
		if !slices.Equal(suppressedEmails, nextSuppressed) {
			changed = true
		}

		nextActiveID := activeID
		if nextActiveID == "" && len(accounts) > 0 {
			accounts[0].IsActive = true
			nextActiveID = accounts[0].ID
			changed = true
		}

		return accounts, nextActiveID, customTags, nextSuppressed, changed, nil
	})
	if err != nil {
		return nil, itemErrors, err
	}
	return processed, itemErrors, nil
}

// ImportAuthenticatedAccountsPartial 逐条导入认证换票账号：残缺或同 ID 异邮箱冲突条目单条跳过并记入 itemErrors，合法条目统一原子落盘。
func (s *AccountStore) ImportAuthenticatedAccountsPartial(incoming []model.AccountInfo) (imported []model.AccountInfo, itemErrors []string, err error) {
	processed, itemErrors, err := s.upsertAccountsBatchInternal(incoming, true, true)
	if err != nil || len(processed) == 0 {
		return nil, itemErrors, err
	}
	return snapshotAccountList(processed), itemErrors, nil
}

// SaveAccountsBatch 批量保存或更新账号列表，并在最后统一执行单次落盘。
func (s *AccountStore) SaveAccountsBatch(incoming []model.AccountInfo) (int, error) {
	processed, err := s.upsertAccountsBatch(incoming, false)
	if err != nil {
		return 0, err
	}
	return len(processed), nil
}

// ImportAuthenticatedAccountsBatch 批量导入认证账号，保护本地备注/标签并合并资料，最后统一执行单次原子落盘。
func (s *AccountStore) ImportAuthenticatedAccountsBatch(incoming []model.AccountInfo) ([]model.AccountInfo, error) {
	if len(incoming) == 0 {
		return nil, nil
	}
	processed, err := s.upsertAccountsBatch(incoming, true)
	if err != nil {
		return nil, err
	}
	return snapshotAccountList(processed), nil
}

// UpdateWakeStatuses 批量更新账号状态、错误信息及 Gemini/Claude 渠道状态，仅执行单次写盘。
// 返回 (changed, error)，供 accountWakeRunner 等批量巡检调度使用。
func (s *AccountStore) UpdateWakeStatuses(accountID string, status *model.AccountStatus, errorMessage *string, gemini *model.ProviderStatus, claude *model.ProviderStatus) (bool, error) {
	return s.UpdateWakeStatusesContext(context.Background(), accountID, status, errorMessage, gemini, claude)
}

// UpdateWakeStatusesContext 在取得账号写锁后再次检查任务是否已被取代。
func (s *AccountStore) UpdateWakeStatusesContext(ctx context.Context, accountID string, status *model.AccountStatus, errorMessage *string, gemini *model.ProviderStatus, claude *model.ProviderStatus) (bool, error) {
	changed := false
	var targetID, targetEmail string
	err := s.mutateAccounts(func(accounts []model.AccountInfo, activeID string, customTags []string) ([]model.AccountInfo, string, []string, bool, error) {
		if err := ctx.Err(); err != nil {
			return nil, "", nil, false, err
		}
		idx := findAccountIndex(accounts, accountID, accountLookupByIDOrTrimmedEmail)
		if idx < 0 {
			return nil, "", nil, false, fmt.Errorf("未找到账号: %s", accountID)
		}
		targetID = accounts[idx].ID
		targetEmail = accounts[idx].Profile.Email

		changed = false
		if status != nil {
			if accounts[idx].Status != *status || !reflect.DeepEqual(accounts[idx].LastErrorMessage, errorMessage) {
				accounts[idx].Status = *status
				accounts[idx].LastErrorMessage = nil
				if errorMessage != nil {
					msg := *errorMessage
					accounts[idx].LastErrorMessage = &msg
				}
				changed = true
			}
		}
		if gemini != nil {
			if accounts[idx].GeminiStatus != *gemini {
				accounts[idx].GeminiStatus = *gemini
				changed = true
			}
		}
		if claude != nil {
			if accounts[idx].ClaudeStatus != *claude {
				accounts[idx].ClaudeStatus = *claude
				changed = true
			}
		}

		return accounts, activeID, customTags, changed, nil
	})
	if err != nil {
		return false, err
	}
	if status != nil && *status == model.AccountStatusError && errorMessage != nil && model.IsAccountSuspendedMessage(*errorMessage) && targetID != "" {
		s.syncSuspendedQuotaSnapshot(targetID, targetEmail, *errorMessage)
	}
	return changed, nil
}
