package store

import (
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// AccountSyncMergeBatch 描述一次云端同步或离线恢复需要原子合入 AccountStore 的变更集。
type AccountSyncMergeBatch struct {
	Upserts               []model.AccountInfo
	DeleteEmails          []string
	IncludeCredentials    *bool
	IncludeProxy          bool
	MergeCustomTags       []string
	MergeSuppressedEmails []string
	// BeforeCommit 在账号写锁内核对最终 ID 并准备关联数据，失败时不写入账号库。
	BeforeCommit func(accounts []model.AccountInfo, removedIDs []string) error
}

// AccountSyncMergeResult 记录单次同步合入后的实际变更统计与新增账号 ID。
type AccountSyncMergeResult struct {
	Added             int
	Updated           int
	Deleted           int
	AddedAccountID    []string
	RemovedAccountIDs []string
}

// ApplySyncedAccounts 在单一账号写锁内原子合并远端或离线备份的账号变更，
// 严格保护本机主号（activeAccountId）、CloudCodeProjectID、封禁态与未勾选时的单账号代理配置。
func (s *AccountStore) ApplySyncedAccounts(batch AccountSyncMergeBatch) (AccountSyncMergeResult, error) {
	var result AccountSyncMergeResult

	err := s.mutateAccountsWithSuppression(func(
		oldAccounts []model.AccountInfo,
		activeID string,
		customTags []string,
		suppressedEmails []string,
	) ([]model.AccountInfo, string, []string, []string, bool, error) {
		accounts, delIDs, delEmails := removeAccountsByEmail(oldAccounts, batch.DeleteEmails)
		result = AccountSyncMergeResult{Deleted: len(delIDs), RemovedAccountIDs: delIDs}
		changed := len(delIDs) > 0

		includeCreds := batch.IncludeCredentials == nil || *batch.IncludeCredentials
		upsertedEmails := make([]string, 0, len(batch.Upserts))
		for _, incoming := range batch.Upserts {
			email := strings.TrimSpace(incoming.Profile.Email)
			if !model.IsValidAccountEmail(email) {
				continue
			}
			idx := findAccountIndex(accounts, email, accountLookupByTrimmedEmail)
			if idx >= 0 {
				upsertedEmails = append(upsertedEmails, email)
				next := mergeSyncedIntoExisting(accounts[idx], incoming, batch.IncludeProxy, includeCreds)
				if !reflect.DeepEqual(accounts[idx], next) {
					accounts[idx] = next
					result.Updated++
					changed = true
				}
				continue
			}
			if !includeCreds || strings.TrimSpace(incoming.Tokens.RefreshToken) == "" {
				continue
			}
			upsertedEmails = append(upsertedEmails, email)
			// 同批删除的 ID 仍可能关联本机浏览器，不能让新账号在配置落盘前继承它。
			if slices.Contains(delIDs, strings.TrimSpace(incoming.ID)) {
				incoming.ID = ""
			}
			created := buildNewSyncedAccount(accounts, incoming, batch.IncludeProxy)
			accounts = append(accounts, created)
			result.Added++
			result.AddedAccountID = append(result.AddedAccountID, created.ID)
			changed = true
		}

		nextTags := dedupTrimmedTags(customTags, batch.MergeCustomTags)
		for _, acc := range accounts {
			nextTags = dedupTrimmedTags(nextTags, acc.Tags)
		}
		if !slices.Equal(customTags, nextTags) {
			changed = true
		}

		nextSuppressed := addSuppressedEmails(suppressedEmails, batch.MergeSuppressedEmails...)
		nextSuppressed = addSuppressedEmails(nextSuppressed, delEmails...)
		nextSuppressed = removeSuppressedEmails(nextSuppressed, upsertedEmails...)
		if !slices.Equal(suppressedEmails, nextSuppressed) {
			changed = true
		}

		nextActiveID, activeChanged := normalizeActiveAccount(accounts, activeID)
		if activeChanged {
			changed = true
		}
		if batch.BeforeCommit != nil {
			if err := batch.BeforeCommit(accounts, delIDs); err != nil {
				return nil, "", nil, nil, false, err
			}
		}
		return accounts, nextActiveID, nextTags, nextSuppressed, changed, nil
	})
	if err != nil {
		return AccountSyncMergeResult{}, err
	}
	if len(result.RemovedAccountIDs) > 0 {
		_ = s.deleteQuotaSnapshots(result.RemovedAccountIDs...)
	}
	return result, nil
}

func removeAccountsByEmail(accounts []model.AccountInfo, deleteEmails []string) ([]model.AccountInfo, []string, []string) {
	if len(deleteEmails) == 0 {
		return accounts, nil, nil
	}
	delSet := make(map[string]bool, len(deleteEmails))
	for _, raw := range deleteEmails {
		if norm := strings.ToLower(strings.TrimSpace(raw)); norm != "" {
			delSet[norm] = true
		}
	}
	if len(delSet) == 0 {
		return accounts, nil, nil
	}
	retained := make([]model.AccountInfo, 0, len(accounts))
	var removedIDs, removedEmails []string
	for _, acc := range accounts {
		email := strings.ToLower(strings.TrimSpace(acc.Profile.Email))
		if delSet[email] {
			removedIDs = append(removedIDs, acc.ID)
			removedEmails = append(removedEmails, acc.Profile.Email)
			continue
		}
		retained = append(retained, acc)
	}
	return retained, removedIDs, removedEmails
}

func mergeSyncedIntoExisting(existing, incoming model.AccountInfo, includeProxy, includeCreds bool) model.AccountInfo {
	next := SnapshotAccount(existing)
	if strings.TrimSpace(incoming.Profile.Name) != "" {
		next.Profile.Name = strings.TrimSpace(incoming.Profile.Name)
	}
	if strings.TrimSpace(incoming.Profile.AvatarURL) != "" {
		next.Profile.AvatarURL = strings.TrimSpace(incoming.Profile.AvatarURL)
	}
	if incoming.Profile.Tier != "" {
		next.Profile.Tier = incoming.Profile.Tier
	}
	if incoming.Profile.PlanName != nil {
		next.Profile.PlanName = clonePtr(incoming.Profile.PlanName)
	}
	next.CustomNote = clonePtr(incoming.CustomNote)
	next.Tags = dedupTrimmedTags(incoming.Tags)
	next.UltraTier = incoming.UltraTier
	next.IsPinned = incoming.IsPinned
	next.SortOrder = incoming.SortOrder
	if incoming.AddedAt > 0 && (next.AddedAt == 0 || incoming.AddedAt < next.AddedAt) {
		next.AddedAt = incoming.AddedAt
	}
	if includeProxy {
		if incoming.ProxyConfig != nil {
			cp := *incoming.ProxyConfig
			cp.Username = clonePtr(cp.Username)
			cp.Password = clonePtr(cp.Password)
			next.ProxyConfig = &cp
		} else {
			next.ProxyConfig = nil
		}
	}

	incomingRT := strings.TrimSpace(incoming.Tokens.RefreshToken)
	if includeCreds && incomingRT != "" && incomingRT != strings.TrimSpace(existing.Tokens.RefreshToken) {
		next.Tokens.RefreshToken = incomingRT
		next.Tokens.AICodeScope = ""
		next.Tokens.AccessToken = ""
		next.Tokens.ExpiryTimestamp = 0
		if strings.TrimSpace(incoming.Tokens.TokenType) != "" {
			next.Tokens.TokenType = incoming.Tokens.TokenType
		}
		if !existing.IsSuspended() {
			next.Status = model.AccountStatusActive
			next.LastErrorMessage = nil
		}
	}
	return next
}

func buildNewSyncedAccount(existing []model.AccountInfo, incoming model.AccountInfo, includeProxy bool) model.AccountInfo {
	acc := SnapshotAccount(incoming)
	acc.ID = ensureUniqueAccountID(existing, acc.ID)
	acc.IsActive = false
	acc.Disabled = false
	acc.CloudCodeProjectID = ""
	acc.Tokens.AICodeScope = ""
	acc.Tokens.AccessToken = ""
	acc.Tokens.ExpiryTimestamp = 0
	if strings.TrimSpace(acc.Tokens.TokenType) == "" {
		acc.Tokens.TokenType = "Bearer"
	}
	acc.Status = model.AccountStatusActive
	acc.LastErrorMessage = nil
	acc.GeminiStatus = model.ProviderStatusUntested
	acc.ClaudeStatus = model.ProviderStatusUntested
	acc.Tags = dedupTrimmedTags(acc.Tags)
	if acc.AddedAt == 0 {
		acc.AddedAt = time.Now().UnixMilli()
	}
	if !includeProxy {
		acc.ProxyConfig = nil
	}
	return acc
}

func ensureUniqueAccountID(existing []model.AccountInfo, candidate string) string {
	id := strings.TrimSpace(candidate)
	if id != "" && findAccountIndex(existing, id, accountLookupByID) < 0 {
		return id
	}
	return "acc_" + uuid.NewString()
}
