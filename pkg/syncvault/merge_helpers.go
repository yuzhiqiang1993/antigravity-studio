package syncvault

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func resolveLocalAccountUpdatedAt(acc model.AccountInfo, base AccountSyncBaseline, hash string, now int64) int64 {
	if base.LastLocalHash == hash && base.LocalUpdatedAt > 0 {
		return base.LocalUpdatedAt
	}
	if base.SyncedHash == hash && base.SyncedAt > 0 {
		return base.SyncedAt
	}
	if base.LastLocalHash != "" && base.LastLocalHash != hash {
		return now
	}
	if acc.AddedAt > 0 {
		if acc.AddedAt < 100_000_000_000 {
			return acc.AddedAt * 1000
		}
		return acc.AddedAt
	}
	return now
}

func syncList(language string, values []string) string {
	return strings.Join(values, msgListSeparator.Text(language))
}

func describeAccountChange(before, after AccountShard, includeProxy bool, language string) string {
	var parts []string
	if strings.TrimSpace(before.RefreshToken) != strings.TrimSpace(after.RefreshToken) {
		parts = append(parts, msgChangeCredentials.Text(language))
	}
	if !equalStringPtr(before.CustomNote, after.CustomNote) {
		parts = append(parts, msgChangeNote.Text(language))
	}
	if !slices.Equal(sortedClone(before.Tags), sortedClone(after.Tags)) {
		parts = append(parts, msgChangeTags.Text(language))
	}
	if before.UltraTier != after.UltraTier || before.Tier != after.Tier {
		parts = append(parts, msgChangeTier.Text(language))
	}
	if before.IsPinned != after.IsPinned || before.SortOrder != after.SortOrder {
		parts = append(parts, msgChangeOrder.Text(language))
	}
	if includeProxy && !equalProxy(before.ProxyConfig, after.ProxyConfig) {
		parts = append(parts, msgChangeProxy.Text(language))
	}
	if len(parts) == 0 {
		return msgChangeMetadata.Text(language)
	}
	return fmt.Sprintf(msgChangedFields.Text(language), syncList(language, parts))
}

func makeDiffItem(shard AccountShard, action, detail string, localAt, remoteAt int64, credChanged bool) model.SyncAccountDiffItem {
	return model.SyncAccountDiffItem{
		AccountKey:        shard.AccountKey,
		Email:             shard.Email,
		Name:              shard.Name,
		Tier:              string(shard.Tier),
		Tags:              nonNilSlice(normalizeTags(shard.Tags)),
		Action:            action,
		Detail:            detail,
		SourceMachine:     shard.UpdatedByMachine,
		LocalUpdatedAt:    localAt,
		RemoteUpdatedAt:   remoteAt,
		CredentialChanged: credChanged,
	}
}

func collectAccountKeys(local, remote map[string]AccountShard, tombs map[string]TombstoneRecord) []string {
	set := make(map[string]bool, len(local)+len(remote)+len(tombs))
	for k := range local {
		set[k] = true
	}
	for k := range remote {
		set[k] = true
	}
	for k := range tombs {
		set[k] = true
	}
	return sortedKeys(set)
}

func sortAccountDiffs(items []model.SyncAccountDiffItem) {
	rank := func(action string) int {
		switch action {
		case model.SyncActionDeleteLocal, model.SyncActionDeleteRemote:
			return 0
		case model.SyncActionAddLocal, model.SyncActionUpdateLocal, model.SyncActionPushRemote:
			return 1
		default:
			return 2
		}
	}
	sort.Slice(items, func(i, j int) bool {
		ri, rj := rank(items[i].Action), rank(items[j].Action)
		if ri != rj {
			return ri < rj
		}
		return strings.ToLower(items[i].Email) < strings.ToLower(items[j].Email)
	})
}

func latestRemoteMachine(machines []MachineWatermarkShard) (string, int64) {
	var bestName string
	var bestAt int64
	for _, m := range machines {
		if m.LastSyncAt > bestAt {
			bestAt = m.LastSyncAt
			bestName = m.MachineName
		}
	}
	return bestName, bestAt
}

func estimateSyncBytes(in SyncPlanInput, plan *SyncPlan) int64 {
	est := int64(len(plan.RemoteAccountsPut)*1024 + len(plan.LocalAccountsUpsert)*1024)
	est += int64(plan.Preview.BrowsersPulled+plan.Preview.BrowsersPushed) * 512
	if plan.BYOKPushToRemote != nil {
		est += int64(len(plan.BYOKPushToRemote.Payload.Providers)*512 + len(plan.BYOKPushToRemote.Payload.ProviderModelBindings)*640 + 1024)
	}
	if plan.BYOKApplyToLocal != nil {
		est += int64(len(plan.BYOKApplyToLocal.Providers)*512 + len(plan.BYOKApplyToLocal.ProviderModelBindings)*640 + 1024)
	}
	if plan.PasswordBookPushToRemote != nil {
		est += int64(len(plan.PasswordBookPushToRemote.Entries)*512 + 512)
	}
	if len(plan.PasswordBookApplyToLocal) > 0 {
		est += int64(len(plan.PasswordBookApplyToLocal)*512 + 512)
	}
	if plan.BrowserBundlePushToRemote != nil {
		est += int64(len(plan.BrowserBundlePushToRemote.Payload.ManagedProfiles)*512 + 512)
	}
	if plan.BrowserBundleApplyToLocal != nil {
		est += int64(len(plan.BrowserBundleApplyToLocal.ManagedProfiles)*512 + 512)
	}
	if est == 0 && in.Remote.PayloadBytes > 0 {
		return in.Remote.PayloadBytes
	}
	return est
}

func cloneLocalSyncState(src LocalSyncState) LocalSyncState {
	dst := src
	dst.Accounts = make(map[string]AccountSyncBaseline, len(src.Accounts))
	for k, v := range src.Accounts {
		dst.Accounts[k] = v
	}
	dst.Tombstones = make(map[string]TombstoneRecord, len(src.Tombstones))
	for k, v := range src.Tombstones {
		dst.Tombstones[k] = v
	}
	return dst
}

func sortedKeys(m map[string]bool) []string {
	if len(m) == 0 {
		return []string{}
	}
	return slices.Sorted(maps.Keys(m))
}

func sortedClone(in []string) []string {
	out := normalizeTags(in)
	sort.Strings(out)
	return out
}

func equalStringPtr(a, b *string) bool {
	sa, sb := "", ""
	if a != nil {
		sa = strings.TrimSpace(*a)
	}
	if b != nil {
		sb = strings.TrimSpace(*b)
	}
	return sa == sb
}

func equalProxy(a, b *model.AccountProxyConfig) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return a.Enabled == b.Enabled &&
		a.Protocol == b.Protocol &&
		a.Host == b.Host &&
		a.Port == b.Port &&
		equalStringPtr(a.Username, b.Username) &&
		equalStringPtr(a.Password, b.Password)
}
