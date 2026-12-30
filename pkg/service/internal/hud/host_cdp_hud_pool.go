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
			if acc := findAccountByEmailReadOnly(s.AccountStore, dst.HostAccount); acc != nil {
				dst.HostDisabled = acc.Disabled
				dst.HostExcluded = slices.Contains(cfg.AccountPoolRelayConfig.ExcludedAccountIDs, acc.ID)
			}
		}
		if dst.Sidebar.ShowAccountQuota {
			dst.HostQuota = buildHUDHostQuotaSummary(s, ctx, hostType, convID, metrics, activeFamily, nowSec)
		}
		return dst
	}
	// 无论当前会话使用官方订阅、BYOK 还是新会话，均按配置汇总账号池额度（隐藏左侧卡片时也保留池聚合供顶栏额度浮层查看）。
	var accounts []model.AccountInfo
	var quotas map[string]model.AccountQuotaSnapshot
	var accountRev uint64
	if s.AccountStore != nil {
		accounts, quotas, accountRev = s.AccountStore.PoolStateSnapshotReadOnly()
	}
	result := summarizeHUDPoolCached(s.HUD, accounts, quotas, accountRev, cfg, activeFamily)
	result.Hidden = cfg.ComposerHUD.HidePoolQuota
	return attachHostInfo(result)
}

type hudPoolSummaryCache struct {
	accountRev uint64
	configRev  int64
	cfgPtr     *model.AppConfig
	byFamily   map[string]*model.ComposerHUDPoolQuota
}

func summarizeHUDPoolCached(
	h *Coordinator,
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	accountRev uint64,
	cfg *model.AppConfig,
	activeFamily string,
) *model.ComposerHUDPoolQuota {
	if h == nil || cfg == nil {
		return SummarizeHUDPool(accounts, quotas, cfg, activeFamily)
	}
	h.poolCacheMu.Lock()
	cache := &h.poolSummaryCache
	if cache.byFamily != nil && cache.accountRev == accountRev && cache.configRev == cfg.ConfigRevision && cache.cfgPtr == cfg {
		if cached, ok := cache.byFamily[activeFamily]; ok {
			h.poolCacheMu.Unlock()
			return cloneHUDPoolSummary(cached)
		}
	}
	h.poolCacheMu.Unlock()

	computed := SummarizeHUDPool(accounts, quotas, cfg, activeFamily)

	h.poolCacheMu.Lock()
	cache = &h.poolSummaryCache
	if cache.byFamily == nil || cache.accountRev != accountRev || cache.configRev != cfg.ConfigRevision || cache.cfgPtr != cfg {
		cache.accountRev = accountRev
		cache.configRev = cfg.ConfigRevision
		cache.cfgPtr = cfg
		cache.byFamily = make(map[string]*model.ComposerHUDPoolQuota, 3)
	}
	cache.byFamily[activeFamily] = cloneHUDPoolSummary(computed)
	h.poolCacheMu.Unlock()
	return computed
}

func cloneHUDPoolSummary(src *model.ComposerHUDPoolQuota) *model.ComposerHUDPoolQuota {
	if src == nil {
		return nil
	}
	cp := *src
	if src.Sidebar != nil {
		sb := *src.Sidebar
		cp.Sidebar = &sb
	}
	if len(src.Families) > 0 {
		cp.Families = make([]model.ComposerHUDPoolFamily, len(src.Families))
		for i, fam := range src.Families {
			if fam.FiveHour != nil {
				w := *fam.FiveHour
				fam.FiveHour = &w
			}
			if fam.Weekly != nil {
				w := *fam.Weekly
				fam.Weekly = &w
			}
			cp.Families[i] = fam
		}
	}
	return &cp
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

// SummarizeHUDPool 为宿主和桌面托盘汇总账号池。只读本机快照，不触发刷新或调度准入。
func SummarizeHUDPool(accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, cfg *model.AppConfig, activeFamily string) *model.ComposerHUDPoolQuota {
	relay := cfg.AccountPoolRelayConfig
	sidebar := cfg.ComposerHUD.EffectivePoolSidebar()
	result := &model.ComposerHUDPoolQuota{
		Sidebar:      &sidebar,
		ActiveFamily: activeFamily,
	}
	if relay.Enabled {
		result.Threshold = model.EffectiveCandidateMinPercent(relay.CandidateMinPercent)
		thresholds := relay.QuotaThresholds()
		result.FiveHourThreshold, result.WeeklyThreshold = thresholds.FiveHour, thresholds.Weekly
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
		if acc.Disabled || excluded[acc.ID] || snap.IsForbidden || snap.IsError || acc.Status == model.AccountStatusExpired ||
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
		addHUDPoolMember(&gemini, &snap, weight, result.FiveHourThreshold, result.WeeklyThreshold)
		if acc.ClaudeStatus != model.ProviderStatusRestricted && hasClaudeQuotaEvidence(&snap) {
			claude.Members++
			addHUDPoolMember(&claude, &snap, weight, result.FiveHourThreshold, result.WeeklyThreshold)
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

func addHUDPoolMember(family *model.ComposerHUDPoolFamily, snap *model.AccountQuotaSnapshot, weight float64, fiveHourThreshold, weeklyThreshold int) {
	weekly, five := pool.ExtractFamilyQuotaInfo(snap, family.Family)
	add := func(window **model.ComposerHUDPoolWindow, quota *model.ModelQuotaInfo, threshold float64, locked bool) (valid, blocked bool) {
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
	hasWeek, weekBlocked := add(&family.Weekly, weekly, float64(weeklyThreshold), false)
	hasFive, fiveBlocked := add(&family.FiveHour, five, float64(fiveHourThreshold), weekBlocked)
	if (hasWeek || hasFive) && !weekBlocked && !fiveBlocked {
		family.Available++
	}
}

// 与账号页 resolvePoolCapacity 一致。套餐倍率仅用于折算容量，不能据此推断模型权限。
func hudPoolWeight(snap *model.AccountQuotaSnapshot, manual string) float64 {
	planTier, _, _ := model.ResolveEffectivePlanTier(model.AccountInfo{UltraTier: manual}, snap)
	switch planTier {
	case model.PlanTierPro:
		return 1
	case model.PlanTierUltra5x:
		return 5
	case model.PlanTierUltra20x:
		return 20
	default:
		return 0.25
	}
}
