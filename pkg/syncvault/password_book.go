package syncvault

import (
	"encoding/json"
	"slices"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	// PasswordBookKey 远端密码本分片路径（加密模式）。
	PasswordBookKey = "password_book/entries.enc"
	// PasswordBookPlainKey 远端密码本分片路径（明文 JSON 模式）。
	PasswordBookPlainKey = "password_book/entries.json"
)

// PasswordBookShard 是远端存储的密码本分片包装。
type PasswordBookShard struct {
	Entries          []model.PasswordBookBackupEntry `json:"entries"`
	ContentHash      string                          `json:"content_hash"`
	UpdatedAt        int64                           `json:"updated_at"`
	UpdatedByMachine string                          `json:"updated_by_machine,omitempty"`
}

// SanitizePasswordBookEntries 按邮箱去重排序，并在未勾选密码与 2FA 时剥离明文密钥。
func SanitizePasswordBookEntries(entries []model.PasswordBookBackupEntry, includeSecrets bool) []model.PasswordBookBackupEntry {
	if len(entries) == 0 {
		return nil
	}
	byEmail := make(map[string]model.PasswordBookBackupEntry, len(entries))
	for _, raw := range entries {
		email := strings.TrimSpace(raw.Email)
		if !model.IsValidAccountEmail(email) {
			continue
		}
		item := model.PasswordBookBackupEntry{
			Email:            email,
			Phone:            strings.TrimSpace(raw.Phone),
			RecoveryEmail:    strings.TrimSpace(raw.RecoveryEmail),
			Note:             strings.TrimSpace(raw.Note),
			Status:           strings.TrimSpace(raw.Status),
			CoolingStart:     raw.CoolingStart,
			CoolingDays:      raw.CoolingDays,
			Candidates:       slices.Clone(raw.Candidates),
			ProfileKey:       strings.TrimSpace(raw.ProfileKey),
			ProfileMode:      strings.TrimSpace(raw.ProfileMode),
			ProfileBrowserID: strings.TrimSpace(raw.ProfileBrowserID),
			ProfileDirectory: strings.TrimSpace(raw.ProfileDirectory),
		}
		if includeSecrets {
			item.Password = raw.Password
			item.TOTPSecret = strings.TrimSpace(raw.TOTPSecret)
			item.HasPassword = item.Password != ""
			item.HasTOTP = item.TOTPSecret != ""
		}
		byEmail[strings.ToLower(email)] = item
	}
	out := make([]model.PasswordBookBackupEntry, 0, len(byEmail))
	for _, item := range byEmail {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Email) < strings.ToLower(out[j].Email)
	})
	return out
}

// HasPasswordBookSecrets 判断密码本条目切片中是否存在明文登录密码或 2FA 密钥。
func HasPasswordBookSecrets(entries []model.PasswordBookBackupEntry) bool {
	for _, e := range entries {
		if e.Password != "" || strings.TrimSpace(e.TOTPSecret) != "" {
			return true
		}
	}
	return false
}

// PasswordBookContentHash 计算密码本集合的稳定内容摘要。
func PasswordBookContentHash(entries []model.PasswordBookBackupEntry, includeSecrets bool) string {
	clean := SanitizePasswordBookEntries(entries, includeSecrets)
	return hashJSON(json.Marshal(clean))
}

// PreviewPasswordBookMerge 估算将 incoming 合并进 local 后的新增、更新与未变条数。
func PreviewPasswordBookMerge(local, incoming []model.PasswordBookBackupEntry, includeSecrets bool) (added, updated, unchanged int) {
	localClean := SanitizePasswordBookEntries(local, includeSecrets)
	inClean := SanitizePasswordBookEntries(incoming, includeSecrets)
	localByEmail := make(map[string]model.PasswordBookBackupEntry, len(localClean))
	for _, item := range localClean {
		localByEmail[strings.ToLower(item.Email)] = item
	}
	for _, item := range inClean {
		key := strings.ToLower(item.Email)
		cur, exists := localByEmail[key]
		if !exists {
			added++
			continue
		}
		merged := mergeSinglePasswordEntry(cur, item, includeSecrets)
		if passwordEntryHash(cur) == passwordEntryHash(merged) {
			unchanged++
		} else {
			updated++
		}
	}
	return added, updated, unchanged
}

// MergePasswordBookEntries 按邮箱合并两端密码本（新增并集、已有条目补齐非空字段）。
func MergePasswordBookEntries(local, remote []model.PasswordBookBackupEntry, includeSecrets bool) []model.PasswordBookBackupEntry {
	localClean := SanitizePasswordBookEntries(local, includeSecrets)
	remoteClean := SanitizePasswordBookEntries(remote, includeSecrets)
	merged := make(map[string]model.PasswordBookBackupEntry, len(localClean)+len(remoteClean))
	for _, item := range localClean {
		merged[strings.ToLower(item.Email)] = item
	}
	for _, item := range remoteClean {
		key := strings.ToLower(item.Email)
		if cur, exists := merged[key]; exists {
			merged[key] = mergeSinglePasswordEntry(cur, item, includeSecrets)
		} else {
			merged[key] = item
		}
	}
	out := make([]model.PasswordBookBackupEntry, 0, len(merged))
	for _, item := range merged {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Email) < strings.ToLower(out[j].Email)
	})
	return out
}

func mergeSinglePasswordEntry(base, incoming model.PasswordBookBackupEntry, includeSecrets bool) model.PasswordBookBackupEntry {
	out := base
	if incoming.Phone != "" {
		out.Phone = incoming.Phone
	}
	if incoming.RecoveryEmail != "" {
		out.RecoveryEmail = incoming.RecoveryEmail
	}
	if incoming.Note != "" {
		out.Note = incoming.Note
	}
	if incoming.Status != "" {
		out.Status = incoming.Status
	}
	if incoming.CoolingStart > 0 && incoming.CoolingDays > 0 {
		out.CoolingStart, out.CoolingDays = incoming.CoolingStart, incoming.CoolingDays
	}
	if len(incoming.Candidates) > 0 {
		out.Candidates = slices.Clone(incoming.Candidates)
	}
	if incoming.ProfileMode != "" {
		out.ProfileKey = incoming.ProfileKey
		out.ProfileMode = incoming.ProfileMode
		out.ProfileBrowserID = incoming.ProfileBrowserID
		out.ProfileDirectory = incoming.ProfileDirectory
	}
	if includeSecrets {
		if incoming.Password != "" {
			out.Password = incoming.Password
			out.HasPassword = true
		}
		if incoming.TOTPSecret != "" {
			out.TOTPSecret = incoming.TOTPSecret
			out.HasTOTP = true
		}
	}
	return out
}

func passwordEntryHash(e model.PasswordBookBackupEntry) string {
	return hashJSON(json.Marshal(e))
}

func planPasswordBook(in SyncPlanInput, plan *SyncPlan, now int64) {
	includeSecrets := in.Scope.IncludesPasswordSecrets()
	localClean := SanitizePasswordBookEntries(in.LocalPasswordBook, includeSecrets)
	preview := model.SyncPasswordBookPreview{
		EntriesLocal: len(localClean),
		LocalLocked:  in.LocalPasswordBookLocked,
	}
	if in.Remote.PasswordBook != nil {
		preview.EntriesRemote = len(in.Remote.PasswordBook.Entries)
		preview.HasRemoteSecrets = HasPasswordBookSecrets(in.Remote.PasswordBook.Entries)
	}
	if !in.Scope.PasswordBook {
		preview.Action = model.SyncActionSkipped
		plan.Preview.PasswordBook = preview
		return
	}
	if in.LocalPasswordBookLocked {
		preview.Action = model.SyncActionSkipped
		plan.Preview.PasswordBook = preview
		return
	}

	localHash := PasswordBookContentHash(localClean, includeSecrets)
	if in.Remote.PasswordBook == nil {
		if len(localClean) == 0 {
			preview.Action = model.SyncActionUpToDate
			plan.Preview.PasswordBook = preview
			return
		}
		preview.Action = model.SyncActionPushRemote
		preview.PushedRemote = len(localClean)
		plan.PasswordBookPushToRemote = &PasswordBookShard{
			Entries: localClean, ContentHash: localHash, UpdatedAt: now, UpdatedByMachine: in.LocalState.MachineName,
		}
		recordPasswordBookState(&plan.NextLocalState, localHash, now)
		plan.Preview.PasswordBook = preview
		return
	}

	remoteClean := SanitizePasswordBookEntries(in.Remote.PasswordBook.Entries, includeSecrets)
	remoteHash := PasswordBookContentHash(remoteClean, includeSecrets)
	if localHash == remoteHash {
		preview.Action = model.SyncActionUpToDate
		recordPasswordBookState(&plan.NextLocalState, localHash, now)
		plan.Preview.PasswordBook = preview
		return
	}
	added, updated, _ := PreviewPasswordBookMerge(localClean, remoteClean, includeSecrets)
	merged := MergePasswordBookEntries(localClean, remoteClean, includeSecrets)
	mergedHash := PasswordBookContentHash(merged, includeSecrets)

	if added > 0 || updated > 0 {
		preview.AddedLocal, preview.UpdatedLocal = added, updated
		plan.PasswordBookApplyToLocal = remoteClean
	}
	if mergedHash != remoteHash {
		preview.PushedRemote = len(merged)
		plan.PasswordBookPushToRemote = &PasswordBookShard{
			Entries: merged, ContentHash: mergedHash, UpdatedAt: now, UpdatedByMachine: in.LocalState.MachineName,
		}
	}
	switch {
	case (added > 0 || updated > 0) && plan.PasswordBookPushToRemote != nil:
		preview.Action = model.SyncActionUpdateLocal
	case added > 0 || updated > 0:
		preview.Action = model.SyncActionUpdateLocal
	case plan.PasswordBookPushToRemote != nil:
		preview.Action = model.SyncActionPushRemote
	default:
		preview.Action = model.SyncActionUpToDate
	}
	recordPasswordBookState(&plan.NextLocalState, mergedHash, now)
	plan.Preview.PasswordBook = preview
}

func recordPasswordBookState(state *LocalSyncState, hash string, updatedAt int64) {
	state.BasePasswordBookHash = hash
	state.LastLocalPasswordBookHash = hash
	state.LocalPasswordBookUpdatedAt = updatedAt
}
