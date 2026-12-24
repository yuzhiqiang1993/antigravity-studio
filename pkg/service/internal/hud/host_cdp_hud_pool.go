package hud

import (
	"context"
	"math"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
)

func buildHUDPoolQuota(
	s *Deps,
	ctx context.Context,
	hostType model.HostType,
	convID string,
	metrics *model.ComposerHUDMetrics,
	activeFamily string,
	nowSec int64,
) *model.ComposerHUDPoolQuota {
	if s == nil || s.ConfigStore == nil {
		return nil
	}
	cfg := s.ConfigStore.ReadOnlySnapshot()
	if cfg == nil {
		return nil
	}
	attachHostInfo := func(dst *model.ComposerHUDPoolQuota) *model.ComposerHUDPoolQuota {
		if dst == nil || dst.Hidden || dst.Sidebar == nil || !dst.Sidebar.Enabled {
			return dst
		}
		if dst.Sidebar.ShowHostAccount {
			dst.HostAccount = resolveHUDHostAccountEmail(s, ctx, hostType, convID, metrics)
		}
		if dst.Sidebar.ShowAccountQuota {
			dst.HostQuota = buildHUDHostQuotaSummary(s, ctx, hostType, convID, metrics, activeFamily, nowSec)
		}
		return dst
	}
	// 非官方订阅或空会话只保留配置与宿主信息；官方订阅下即使隐藏左侧卡片也计算池聚合供顶栏额度浮层查看。
	if metrics == nil || metrics.SourceKind == "empty" || metrics.Routing == nil || !metrics.Routing.IsOfficial {
		sidebar := cfg.ComposerHUD.EffectivePoolSidebar()
		return attachHostInfo(&model.ComposerHUDPoolQuota{
			Hidden:  cfg.ComposerHUD.HidePoolQuota,
			Sidebar: &sidebar,
		})
	}
	var accounts []model.AccountInfo
	var quotas map[string]model.AccountQuotaSnapshot
	if s.AccountStore != nil {
		accounts = s.AccountStore.AccountsSnapshotReadOnly()
		quotas = s.AccountStore.QuotasSnapshotReadOnly()
	}
	result := summarizeHUDPool(accounts, quotas, cfg, activeFamily)
	result.Hidden = cfg.ComposerHUD.HidePoolQuota
	return attachHostInfo(result)
}

func resolveHUDHostAccountEmail(
	s *Deps,
	ctx context.Context,
	hostType model.HostType,
	convID string,
	metrics *model.ComposerHUDMetrics,
) string {
	if metrics != nil && metrics.Routing != nil {
		if email := strings.TrimSpace(metrics.Routing.HostAccountEmail); email != "" {
			return email
		}
	}
	email, acc := resolveDirectHostHUDAccount(s, ctx, hostType, convID)
	if strings.TrimSpace(email) != "" {
		return strings.TrimSpace(email)
	}
	if acc != nil {
		return strings.TrimSpace(acc.Profile.Email)
	}
	return ""
}

// 与账号页 calculatePoolQuotaSummaries 保持一致。只读本机快照，不触发刷新或调度准入。
func summarizeHUDPool(accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, cfg *model.AppConfig, activeFamily string) *model.ComposerHUDPoolQuota {
	relay := cfg.AccountPoolRelayConfig
	sidebar := cfg.ComposerHUD.EffectivePoolSidebar()
	result := &model.ComposerHUDPoolQuota{
		Sidebar:      &sidebar,
		ActiveFamily: activeFamily,
	}
	if relay.Enabled {
		result.Threshold = min(99, model.EffectiveCandidateMinPercent(relay.CandidateMinPercent))
	}
	excluded := make(map[string]bool, len(relay.ExcludedAccountIDs))
	for _, id := range relay.ExcludedAccountIDs {
		excluded[id] = true
	}
	gemini := model.ComposerHUDPoolFamily{Family: "gemini"}
	claude := model.ComposerHUDPoolFamily{Family: "claude"}
	for i := range accounts {
		acc := &accounts[i]
		snap, synced := quotas[acc.ID]
		if excluded[acc.ID] || snap.IsForbidden || snap.IsError || acc.Status == model.AccountStatusExpired ||
			acc.Status == model.AccountStatusError || acc.IsSuspended() || !pool.HasUsableCredential(*acc) {
			continue
		}
		gemini.Members++
		if !synced {
			paid := acc.Profile.Tier == model.TierPro || acc.Profile.Tier == model.TierEnterprise || acc.Profile.Tier == model.TierUltra
			if paid && acc.ClaudeStatus != model.ProviderStatusRestricted && !slices.ContainsFunc(acc.Tags, func(tag string) bool {
				return strings.EqualFold(tag, "jio")
			}) {
				claude.Members++
			}
			continue
		}
		weight := hudPoolWeight(&snap, acc.UltraTier)
		filterDisabledHUDGroups(&snap)
		addHUDPoolMember(&gemini, &snap, weight, float64(result.Threshold))
		if acc.ClaudeStatus != model.ProviderStatusRestricted && hasClaudeQuotaEvidence(&snap) {
			claude.Members++
			addHUDPoolMember(&claude, &snap, weight, float64(result.Threshold))
		}
	}
	for _, family := range []model.ComposerHUDPoolFamily{gemini, claude} {
		if family.FiveHour != nil || family.Weekly != nil {
			result.Families = append(result.Families, family)
		}
	}
	return result
}

func hasClaudeQuotaEvidence(snap *model.AccountQuotaSnapshot) bool {
	for _, g := range snap.Groups {
		if strings.EqualFold(g.Family, "claude") {
			return true
		}
	}
	for _, m := range snap.Models {
		if (m.Family != nil && strings.EqualFold(*m.Family, "claude")) || strings.Contains(strings.ToLower(m.ID), "claude") {
			return true
		}
	}
	return false
}

// 展示层忽略禁用桶，并允许按窗口回退到 models；仅在需要过滤时复制，不能改共享快照。
func filterDisabledHUDGroups(snap *model.AccountQuotaSnapshot) {
	disabled := func(q model.ModelQuotaInfo) bool { return q.Disabled }
	copied := false
	for i, group := range snap.Groups {
		if slices.ContainsFunc(group.Buckets, disabled) {
			if !copied {
				snap.Groups = slices.Clone(snap.Groups)
				copied = true
			}
			snap.Groups[i].Buckets = slices.DeleteFunc(slices.Clone(group.Buckets), disabled)
		}
	}
}

func addHUDPoolMember(family *model.ComposerHUDPoolFamily, snap *model.AccountQuotaSnapshot, weight, threshold float64) {
	weekly, five := pool.ExtractFamilyQuotaInfo(snap, family.Family)
	add := func(window **model.ComposerHUDPoolWindow, quota *model.ModelQuotaInfo, locked bool) (valid, blocked bool) {
		if quota == nil || math.IsNaN(quota.RemainingFraction) || quota.RemainingFraction < 0 || quota.RemainingFraction > 1 {
			return false, false
		}
		if *window == nil {
			*window = &model.ComposerHUDPoolWindow{}
		}
		(*window).Capacity += (100 - threshold) * weight
		if locked || quota.IsExhausted || quota.RemainingFraction <= threshold/100 {
			return true, true
		}
		(*window).Remaining += (quota.RemainingFraction*100 - threshold) * weight
		return true, false
	}
	// 周窗口受限时 5h 也无法使用；反过来，5h 耗尽不影响周余量。
	hasWeek, weekBlocked := add(&family.Weekly, weekly, false)
	hasFive, fiveBlocked := add(&family.FiveHour, five, weekBlocked)
	if (hasWeek || hasFive) && !weekBlocked && !fiveBlocked {
		family.Available++
	}
}

// 与账号页 resolvePoolCapacity 一致。套餐倍率仅用于折算容量，不能据此推断模型权限。
func hudPoolWeight(snap *model.AccountQuotaSnapshot, manual string) float64 {
	name := ""
	if snap.TierName != nil {
		name = *snap.TierName
	}
	tier, paid := model.TierFromEvidence(snap.PaidTierID, snap.PaidTierName)
	if !paid {
		tier, _ = model.TierFromEvidence(snap.CurrentTierID, name)
		if tier == model.TierFree {
			tier = snap.Tier
			if snap.IsPro && tier != model.TierUltra {
				tier = model.TierPro
			}
		}
	}
	switch tier {
	case model.TierPro, model.TierEnterprise:
		return 1
	case model.TierUltra:
		if manual == model.UltraTier20x {
			return 20
		}
		if manual == model.UltraTier5x {
			return 5
		}
		for i, raw := range []string{snap.PaidTierID, snap.CurrentTierID, snap.PaidTierName, name} {
			value := strings.ToLower(raw)
			if !strings.Contains(value, "ultra") {
				continue
			}
			if strings.Contains(value, "lite") || strings.Contains(value, "5x") {
				return 5
			}
			if i < 2 || strings.Contains(value, "20x") {
				return 20
			}
		}
		return 5
	default:
		return 0.25
	}
}
