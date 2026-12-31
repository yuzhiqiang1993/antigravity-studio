package syncvault

import (
	"fmt"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// RemoteSnapshot 表示从远端存储解密后的当前完整视图。
type RemoteSnapshot struct {
	Initialized   bool
	Header        *VaultHeader
	Accounts      map[string]AccountShard
	Meta          *AccountMetaShard
	PasswordBook  *PasswordBookShard
	BrowserBundle *BrowserBundleShard
	BYOK          *BYOKShard
	Machines      []MachineWatermarkShard
	PayloadBytes  int64
}

// SyncPlanInput 提供三方对比规划所需的全部纯内存快照。
type SyncPlanInput struct {
	TargetLabel             string
	Backend                 string
	Encrypted               bool
	Scope                   model.SyncScopeConfig
	NowMillis               int64
	LocalState              LocalSyncState
	LocalAccounts           []model.AccountInfo
	LocalCustomTags         []string
	LocalSuppressed         []string
	LocalPasswordBook       []model.PasswordBookBackupEntry
	LocalPasswordBookLocked bool
	LocalConfig             model.AppConfig
	Remote                  RemoteSnapshot
	BYOKConflictOverride    string // "" | "use_remote" | "use_local"
	BrowserConflictOverride string
}

// SyncPlan 封装预览 DTO 与可供执行阶段直接落地的双向变更指令。
type SyncPlan struct {
	Preview                   model.SyncPreviewResult
	LocalAccountsUpsert       []AccountShard
	LocalBrowsers             map[string]AccountBrowser
	BrowserOnlyPuts           int      // 仅改浏览器的分片不重复计入账号凭据推送
	LocalAccountsDelete       []string // emails to remove & suppress
	RemoteAccountsPut         []AccountShard
	MergedCustomTags          []string
	MergedSuppressed          []string
	ShouldApplyLocalMeta      bool
	ShouldPutRemoteMeta       bool
	PasswordBookApplyToLocal  []model.PasswordBookBackupEntry
	PasswordBookPushToRemote  *PasswordBookShard
	BrowserBundleApplyToLocal *BrowserBundlePayload
	BrowserBundlePushToRemote *BrowserBundleShard
	BYOKApplyToLocal          *BYOKPayload
	BYOKPushToRemote          *BYOKShard
	NextLocalState            LocalSyncState
	SkippedCredFileCounts     int
}

// BuildSyncPlan 对本机、上次同步基线与远端快照执行三方对比，产出可读预览与落地动作。
func BuildSyncPlan(in SyncPlanInput) *SyncPlan {
	now := in.NowMillis
	state := cloneLocalSyncState(in.LocalState)
	if state.Accounts == nil {
		state.Accounts = map[string]AccountSyncBaseline{}
	}
	if state.Tombstones == nil {
		state.Tombstones = map[string]TombstoneRecord{}
	}

	plan := &SyncPlan{
		Preview: model.SyncPreviewResult{
			TargetLabel:       in.TargetLabel,
			Backend:           in.Backend,
			Encrypted:         in.Encrypted,
			RemoteInitialized: in.Remote.Initialized,
			Scope:             in.Scope,
			Accounts:          []model.SyncAccountDiffItem{},
			Warnings:          []string{},
		},
		NextLocalState: state,
		LocalBrowsers:  make(map[string]AccountBrowser),
	}
	plan.Preview.RemoteMachineName, plan.Preview.RemoteUpdatedAt = latestRemoteMachine(in.Remote.Machines)

	if in.Scope.Accounts {
		planAccounts(in, plan, now)
		if len(state.PendingBrowserUnbindIDs) > 0 {
			plan.Preview.Warnings = append(plan.Preview.Warnings, msgSyncInterrupted.Text(in.LocalConfig.Language))
		}
	}
	planPasswordBook(in, plan, now)
	planBrowserBundle(in, plan, now)
	planBYOK(in, plan, now)

	plan.Preview.EstimatedPayloadBytes = estimateSyncBytes(in, plan)
	plan.Preview.HasChanges = (in.Scope.Accounts && len(state.PendingBrowserUnbindIDs) > 0) ||
		len(plan.LocalAccountsUpsert) > 0 ||
		len(plan.LocalAccountsDelete) > 0 ||
		len(plan.RemoteAccountsPut) > 0 ||
		plan.Preview.AccountMetaChanged ||
		len(plan.LocalBrowsers) > 0 || plan.Preview.BrowserConflicts > 0 ||
		len(plan.PasswordBookApplyToLocal) > 0 ||
		plan.PasswordBookPushToRemote != nil ||
		plan.BrowserBundleApplyToLocal != nil ||
		plan.BrowserBundlePushToRemote != nil ||
		plan.BYOKApplyToLocal != nil ||
		plan.BYOKPushToRemote != nil ||
		plan.Preview.BYOK.Conflict
	return plan
}

func planAccounts(in SyncPlanInput, plan *SyncPlan, now int64) {
	includeProxy := in.Scope.IncludeAccountProxy
	includeCreds := in.Scope.IncludesAccountCredentials()
	localByKey := make(map[string]AccountShard, len(in.LocalAccounts))
	localUpdatedAt := make(map[string]int64, len(in.LocalAccounts))
	var skippedNoRT []string

	for _, acc := range in.LocalAccounts {
		shard, ok := ExtractAccountShardWithOptions(acc, includeProxy, includeCreds, now, in.LocalState.MachineName)
		if !ok {
			if model.IsValidAccountEmail(acc.Profile.Email) {
				skippedNoRT = append(skippedNoRT, strings.TrimSpace(acc.Profile.Email))
			}
			continue
		}
		hash := AccountContentHash(shard, includeProxy)
		base := in.LocalState.Accounts[shard.AccountKey]
		ts := resolveLocalAccountUpdatedAt(acc, base, hash, now)
		shard.UpdatedAt = ts
		if in.Scope.IncludeAccountBrowser {
			shard.Browser = ExtractAccountBrowser(in.LocalConfig.ExternalBrowser, acc.ID)
		}
		localByKey[shard.AccountKey] = shard
		localUpdatedAt[shard.AccountKey] = ts
	}
	if len(skippedNoRT) > 0 {
		plan.Preview.Warnings = append(plan.Preview.Warnings,
			fmt.Sprintf(msgMissingTokens.Text(in.LocalConfig.Language), syncList(in.LocalConfig.Language, skippedNoRT)))
	}

	allKeys := collectAccountKeys(localByKey, in.Remote.Accounts, in.LocalState.Tombstones)
	suppressedSet := make(map[string]bool)
	for _, e := range in.LocalSuppressed {
		if norm := strings.ToLower(strings.TrimSpace(e)); norm != "" {
			suppressedSet[norm] = true
		}
	}
	if in.Remote.Meta != nil {
		for _, e := range in.Remote.Meta.SuppressedHostSyncEmails {
			if norm := strings.ToLower(strings.TrimSpace(e)); norm != "" {
				suppressedSet[norm] = true
			}
		}
	}

	for _, key := range allKeys {
		localShard, hasLocal := localByKey[key]
		remoteShard, hasRemote := in.Remote.Accounts[key]
		tomb, hasTomb := in.LocalState.Tombstones[key]
		base := in.LocalState.Accounts[key]
		dec := decideSingleAccount(accountDecisionInput{
			key:            key,
			language:       in.LocalConfig.Language,
			hasLocal:       hasLocal,
			local:          localShard,
			localUpdatedAt: localUpdatedAt[key],
			hasRemote:      hasRemote,
			remote:         remoteShard,
			hasTomb:        hasTomb,
			tomb:           tomb,
			base:           base,
			includeProxy:   includeProxy,
			now:            now,
			machineName:    in.LocalState.MachineName,
		})
		if !hasLocal && hasRemote && remoteShard.DeletedAt > 0 {
			// 账号删除已落盘、后续配置写入失败时，重试也要清理旧基线。
			delete(plan.NextLocalState.Accounts, key)
		}
		planAccountBrowser(in, plan, &dec, localShard, remoteShard, base)
		applyAccountDecision(plan, dec, includeProxy, now, suppressedSet)
	}

	sortAccountDiffs(plan.Preview.Accounts)
	mergeAccountMeta(in, plan, suppressedSet)
}

type accountDecisionInput struct {
	language       string
	key            string
	hasLocal       bool
	local          AccountShard
	localUpdatedAt int64
	hasRemote      bool
	remote         AccountShard
	hasTomb        bool
	tomb           TombstoneRecord
	base           AccountSyncBaseline
	includeProxy   bool
	now            int64
	machineName    string
}

type accountDecision struct {
	diff        model.SyncAccountDiffItem
	upsertLocal *AccountShard
	deleteLocal string
	putRemote   *AccountShard
	newBase     *AccountSyncBaseline
	newTomb     *TombstoneRecord
	clearTomb   string
}

func decideSingleAccount(d accountDecisionInput) accountDecision {
	remoteDeleted := d.hasRemote && d.remote.DeletedAt > 0
	remoteAlive := d.hasRemote && d.remote.DeletedAt == 0

	// 1. 仅本机存活，远端无记录
	if d.hasLocal && !d.hasRemote {
		shard := d.local
		hash := AccountContentHash(shard, d.includeProxy)
		return accountDecision{
			diff:      makeDiffItem(shard, model.SyncActionPushRemote, msgAccountNewLocal.Text(d.language), d.localUpdatedAt, 0, false),
			putRemote: &shard,
			newBase:   &AccountSyncBaseline{Email: shard.Email, SyncedHash: hash, SyncedAt: d.now, LastLocalHash: hash, LocalUpdatedAt: d.localUpdatedAt},
			clearTomb: d.key,
		}
	}

	// 2. 本机无，远端存活
	if !d.hasLocal && remoteAlive {
		if d.hasTomb && d.tomb.DeletedAt >= d.remote.UpdatedAt {
			tombShard := AccountShard{
				AccountKey:       d.key,
				Email:            d.remote.Email,
				Name:             d.remote.Name,
				Tier:             d.remote.Tier,
				UpdatedAt:        d.tomb.DeletedAt,
				DeletedAt:        d.tomb.DeletedAt,
				UpdatedByMachine: d.machineName,
			}
			tombCopy := d.tomb
			return accountDecision{
				diff:      makeDiffItem(d.remote, model.SyncActionDeleteRemote, msgAccountDeletedLocal.Text(d.language), d.tomb.DeletedAt, d.remote.UpdatedAt, false),
				putRemote: &tombShard,
				newTomb:   &tombCopy,
			}
		}
		shard := d.remote
		hash := AccountContentHash(shard, d.includeProxy)
		return accountDecision{
			diff:        makeDiffItem(shard, model.SyncActionAddLocal, msgAccountNewRemote.Text(d.language), 0, shard.UpdatedAt, false),
			upsertLocal: &shard,
			newBase:     &AccountSyncBaseline{Email: shard.Email, SyncedHash: hash, SyncedAt: d.now, LastLocalHash: hash, LocalUpdatedAt: shard.UpdatedAt},
			clearTomb:   d.key,
		}
	}

	// 3. 本机存活，远端已是墓碑删除
	if d.hasLocal && remoteDeleted {
		if d.remote.DeletedAt >= d.localUpdatedAt {
			tomb := TombstoneRecord{AccountKey: d.key, Email: d.local.Email, DeletedAt: d.remote.DeletedAt, MachineName: d.remote.UpdatedByMachine}
			return accountDecision{
				diff:        makeDiffItem(d.local, model.SyncActionDeleteLocal, msgAccountDeletedRemote.Text(d.language), d.localUpdatedAt, d.remote.DeletedAt, false),
				deleteLocal: d.local.Email,
				newTomb:     &tomb,
			}
		}
		shard := d.local
		hash := AccountContentHash(shard, d.includeProxy)
		return accountDecision{
			diff:      makeDiffItem(shard, model.SyncActionPushRemote, msgAccountRestore.Text(d.language), d.localUpdatedAt, d.remote.DeletedAt, true),
			putRemote: &shard,
			newBase:   &AccountSyncBaseline{Email: shard.Email, SyncedHash: hash, SyncedAt: d.now, LastLocalHash: hash, LocalUpdatedAt: d.localUpdatedAt},
			clearTomb: d.key,
		}
	}

	// 4. 双方均存活
	if d.hasLocal && remoteAlive {
		return decideBothAliveAccount(d)
	}

	// 5. 其余均为双方皆已删除或本地残留无远端对应墓碑，无需动作
	if d.hasTomb {
		tombCopy := d.tomb
		return accountDecision{newTomb: &tombCopy}
	}
	return accountDecision{}
}

func decideBothAliveAccount(d accountDecisionInput) accountDecision {
	localHash := AccountContentHash(d.local, d.includeProxy)
	remoteHash := AccountContentHash(d.remote, d.includeProxy)
	if localHash == remoteHash {
		return accountDecision{
			diff:      makeDiffItem(d.local, model.SyncActionUpToDate, msgAccountSame.Text(d.language), d.localUpdatedAt, d.remote.UpdatedAt, false),
			newBase:   &AccountSyncBaseline{Email: d.local.Email, SyncedHash: localHash, SyncedAt: d.now, LastLocalHash: localHash, LocalUpdatedAt: d.localUpdatedAt},
			clearTomb: d.key,
		}
	}

	credChanged := strings.TrimSpace(d.local.RefreshToken) != strings.TrimSpace(d.remote.RefreshToken)
	localChanged := d.base.SyncedHash == "" || localHash != d.base.SyncedHash
	remoteChanged := d.base.SyncedHash == "" || remoteHash != d.base.SyncedHash

	// 仅远端修改
	if !localChanged && remoteChanged {
		shard := d.remote
		return accountDecision{
			diff:        makeDiffItem(shard, model.SyncActionUpdateLocal, describeAccountChange(d.local, shard, d.includeProxy, d.language), d.localUpdatedAt, shard.UpdatedAt, credChanged),
			upsertLocal: &shard,
			newBase:     &AccountSyncBaseline{Email: shard.Email, SyncedHash: remoteHash, SyncedAt: d.now, LastLocalHash: remoteHash, LocalUpdatedAt: shard.UpdatedAt},
			clearTomb:   d.key,
		}
	}
	// 仅本机修改
	if localChanged && !remoteChanged {
		shard := d.local
		return accountDecision{
			diff:      makeDiffItem(shard, model.SyncActionPushRemote, describeAccountChange(d.remote, shard, d.includeProxy, d.language), d.localUpdatedAt, d.remote.UpdatedAt, credChanged),
			putRemote: &shard,
			newBase:   &AccountSyncBaseline{Email: shard.Email, SyncedHash: localHash, SyncedAt: d.now, LastLocalHash: localHash, LocalUpdatedAt: d.localUpdatedAt},
			clearTomb: d.key,
		}
	}

	// 双端均有差异：
	// - 首次建联（无基线）按较新方补齐空元数据；
	// - 已有基线下的并发改写以较新方为准，不把较新方主动清空的备注/标签/代理回填复活。
	preserveClearedFields := strings.TrimSpace(d.base.SyncedHash) != ""
	if d.remote.UpdatedAt > d.localUpdatedAt {
		merged := mergeAliveAccountFields(d.local, d.remote, d.includeProxy, preserveClearedFields)
		mergedHash := AccountContentHash(merged, d.includeProxy)
		dec := accountDecision{
			diff:        makeDiffItem(merged, model.SyncActionUpdateLocal, describeAccountChange(d.local, merged, d.includeProxy, d.language), d.localUpdatedAt, d.remote.UpdatedAt, credChanged),
			upsertLocal: &merged,
			newBase:     &AccountSyncBaseline{Email: merged.Email, SyncedHash: mergedHash, SyncedAt: d.now, LastLocalHash: mergedHash, LocalUpdatedAt: merged.UpdatedAt},
			clearTomb:   d.key,
		}
		if mergedHash != remoteHash {
			dec.putRemote = &merged
		}
		return dec
	}

	merged := mergeAliveAccountFields(d.remote, d.local, d.includeProxy, preserveClearedFields)
	mergedHash := AccountContentHash(merged, d.includeProxy)
	dec := accountDecision{
		diff:      makeDiffItem(merged, model.SyncActionPushRemote, describeAccountChange(d.remote, merged, d.includeProxy, d.language), d.localUpdatedAt, d.remote.UpdatedAt, credChanged),
		putRemote: &merged,
		newBase:   &AccountSyncBaseline{Email: merged.Email, SyncedHash: mergedHash, SyncedAt: d.now, LastLocalHash: mergedHash, LocalUpdatedAt: merged.UpdatedAt},
		clearTomb: d.key,
	}
	if mergedHash != localHash {
		dec.upsertLocal = &merged
	}
	return dec
}

func mergeAliveAccountFields(older, newer AccountShard, includeProxy, preserveClearedFields bool) AccountShard {
	merged := newer
	if strings.TrimSpace(merged.Name) == "" {
		merged.Name = older.Name
	}
	if strings.TrimSpace(merged.AvatarURL) == "" {
		merged.AvatarURL = older.AvatarURL
	}
	if merged.Tier == "" {
		merged.Tier = older.Tier
	}
	if merged.PlanName == nil {
		merged.PlanName = cloneStringPtr(older.PlanName)
	}
	if !preserveClearedFields {
		if merged.CustomNote == nil && older.CustomNote != nil {
			merged.CustomNote = cloneStringPtr(older.CustomNote)
		}
		if len(merged.Tags) == 0 && len(older.Tags) > 0 {
			merged.Tags = normalizeTags(older.Tags)
		}
	}
	if merged.UltraTier == "" {
		merged.UltraTier = older.UltraTier
	}
	if merged.AddedAt == 0 || (older.AddedAt > 0 && older.AddedAt < merged.AddedAt) {
		merged.AddedAt = older.AddedAt
	}
	if !includeProxy {
		merged.ProxyConfig = nil
	} else if !preserveClearedFields && merged.ProxyConfig == nil {
		merged.ProxyConfig = older.ProxyConfig
	}
	return merged
}

func applyAccountDecision(plan *SyncPlan, dec accountDecision, includeProxy bool, now int64, suppressed map[string]bool) {
	if dec.diff.AccountKey != "" {
		plan.Preview.Accounts = append(plan.Preview.Accounts, dec.diff)
		switch dec.diff.Action {
		case model.SyncActionAddLocal:
			plan.Preview.AccountsAddedLocal++
		case model.SyncActionUpdateLocal:
			plan.Preview.AccountsUpdatedLocal++
		case model.SyncActionDeleteLocal:
			plan.Preview.AccountsDeletedLocal++
		case model.SyncActionPushRemote:
			plan.Preview.AccountsPushedRemote++
		case model.SyncActionDeleteRemote:
			plan.Preview.AccountsDeletedRemote++
		case model.SyncActionUpToDate:
			plan.Preview.AccountsUnchanged++
		}
	}
	if dec.upsertLocal != nil {
		plan.LocalAccountsUpsert = append(plan.LocalAccountsUpsert, *dec.upsertLocal)
		delete(suppressed, strings.ToLower(strings.TrimSpace(dec.upsertLocal.Email)))
	}
	if dec.deleteLocal != "" {
		plan.LocalAccountsDelete = append(plan.LocalAccountsDelete, dec.deleteLocal)
		suppressed[strings.ToLower(strings.TrimSpace(dec.deleteLocal))] = true
		delete(plan.NextLocalState.Accounts, AccountKeyForEmail(dec.deleteLocal))
	}
	if dec.putRemote != nil {
		plan.RemoteAccountsPut = append(plan.RemoteAccountsPut, *dec.putRemote)
		if dec.putRemote.DeletedAt > 0 {
			suppressed[strings.ToLower(strings.TrimSpace(dec.putRemote.Email))] = true
			delete(plan.NextLocalState.Accounts, dec.putRemote.AccountKey)
		}
	}
	if dec.newBase != nil {
		plan.NextLocalState.Accounts[AccountKeyForEmail(dec.newBase.Email)] = *dec.newBase
	}
	if dec.clearTomb != "" {
		delete(plan.NextLocalState.Tombstones, dec.clearTomb)
	}
	if dec.newTomb != nil {
		plan.NextLocalState.Tombstones[dec.newTomb.AccountKey] = *dec.newTomb
	}
	_ = includeProxy
	_ = now
}

func mergeAccountMeta(in SyncPlanInput, plan *SyncPlan, suppressedSet map[string]bool) {
	tagSet := make(map[string]bool)
	for _, t := range in.LocalCustomTags {
		if trimmed := strings.TrimSpace(t); trimmed != "" {
			tagSet[trimmed] = true
		}
	}
	if in.Remote.Meta != nil {
		for _, t := range in.Remote.Meta.CustomTags {
			if trimmed := strings.TrimSpace(t); trimmed != "" {
				tagSet[trimmed] = true
			}
		}
	}
	for _, a := range plan.LocalAccountsUpsert {
		for _, t := range a.Tags {
			if trimmed := strings.TrimSpace(t); trimmed != "" {
				tagSet[trimmed] = true
			}
		}
	}
	plan.MergedCustomTags = sortedKeys(tagSet)
	plan.MergedSuppressed = sortedKeys(suppressedSet)

	// 合并结果可能只需要写回一端，分别与各自的标签库和抑制名单比较。
	metaChanged := func(tags, suppressed []string) bool {
		emails := make(map[string]bool, len(suppressed))
		for _, email := range suppressed {
			if key := strings.ToLower(strings.TrimSpace(email)); key != "" {
				emails[key] = true
			}
		}
		return !slices.Equal(sortedClone(tags), plan.MergedCustomTags) || !slices.Equal(sortedKeys(emails), plan.MergedSuppressed)
	}
	plan.ShouldApplyLocalMeta = metaChanged(in.LocalCustomTags, in.LocalSuppressed)
	remoteMetaChanged := len(plan.MergedCustomTags) > 0 || len(plan.MergedSuppressed) > 0
	if in.Remote.Meta != nil {
		remoteMetaChanged = metaChanged(in.Remote.Meta.CustomTags, in.Remote.Meta.SuppressedHostSyncEmails)
	}
	plan.ShouldPutRemoteMeta = remoteMetaChanged || (in.Remote.Meta == nil && len(plan.RemoteAccountsPut) > 0)
	plan.Preview.AccountMetaChanged = plan.ShouldApplyLocalMeta || remoteMetaChanged
}
