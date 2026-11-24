package pool

import (
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func cloneAccountInfoSlice(in []model.AccountInfo) []model.AccountInfo {
	if len(in) == 0 {
		return in
	}
	out := make([]model.AccountInfo, len(in))
	for i := range in {
		out[i] = store.SnapshotAccount(in[i])
	}
	return out
}

// GetRankedBackupCandidates 返回指定模型族的备用候选预览，不改变当前服务账号与策略绑定。
//
// 预览必须与真实选号口径一致：注入 activeHostIDsProvider 后，这里同样排除其它宿主
// 正在登录的账号（Reset First 例外由 rankedBackupCandidates 的调用方策略决定）。
func (p *AccountPool) GetRankedBackupCandidates(hostAccountID, modelID string) []model.AccountInfo {
	p.mu.RLock()
	accountStore := p.accountStore
	provider := p.activeHostIDsProvider
	p.mu.RUnlock()
	if accountStore == nil {
		return []model.AccountInfo{}
	}

	accounts := accountStore.AccountsSnapshotReadOnly()
	if len(accounts) == 0 {
		return []model.AccountInfo{}
	}
	cfg := p.getRelayConfigForAccounts(accounts)
	if !cfg.Enabled {
		return []model.AccountInfo{}
	}
	var activeHostIDs []string
	if provider != nil {
		activeHostIDs = provider()
	}
	quotas := p.getQuotas()
	return cloneAccountInfoSlice(p.rankedBackupCandidates(hostAccountID, modelID, activeHostIDs, accounts, quotas, cfg))
}

func (p *AccountPool) rankedBackupCandidates(hostAccountID, modelID string, activeHostIDs []string, accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, cfg model.AccountPoolRelayConfig) []model.AccountInfo {
	routingID, valid := routingModelID(accounts, quotas, modelID)
	if !valid {
		return nil
	}
	quotaFamily := ResolveQuotaFamily(routingID)
	minPercent := effectiveCandidateMinPercent(cfg.CandidateMinPercent)

	effectiveHost := ResolveHostAccount(accounts, model.AccountDecisionContext{
		HostAccountID: hostAccountID,
		ModelID:       modelID,
	})
	if effectiveHost == nil {
		effectiveHost = InferHostAccount(accounts)
	}

	excluded := buildExcludedAccountMap(cfg.ExcludedAccountIDs)
	if effectiveHost != nil {
		excluded[effectiveHost.ID] = true
	}
	// 其它宿主正在登录的账号不会被真实选号当作备用；预览也必须排除，
	// 否则界面会显示一个实际用不上的候选。当前主号自身不在排除之列。
	for _, accountID := range activeHostIDs {
		if effectiveHost == nil || accountID != effectiveHost.ID {
			excluded[accountID] = true
		}
	}

	opts := AdmissionOptions{
		ModelID:               modelID,
		RoutingModelID:        routingID,
		QuotaFamily:           quotaFamily,
		ExcludedMap:           excluded,
		PoolQuotas:            quotas,
		Tracker:               p.cooldownTracker,
		Breaker:               p.circuitBreaker,
		MinPercent:            minPercent,
		NowSec:                time.Now().Unix(),
		StrictWeeklySelection: true,
		RequireSnapshot:       true,
	}

	eligible := make([]model.AccountInfo, 0, len(accounts))
	for _, account := range accounts {
		if EvaluateAccountAdmission(account, opts).Eligible {
			eligible = append(eligible, account)
		}
	}
	var blocked bool
	eligible, blocked = narrowBackupCandidatesByModelPriority(accounts, quotas, modelID, routingID, cfg, eligible)
	if blocked {
		return nil
	}

	return SortAccountsByResetPriority(eligible, quotas, quotaFamily)
}

func narrowBackupCandidatesByModelPriority(
	allAccounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	modelID string,
	routingID string,
	cfg model.AccountPoolRelayConfig,
	candidates []model.AccountInfo,
) ([]model.AccountInfo, bool) {
	if !isModelDispatchEnabled(cfg) || len(candidates) == 0 {
		return candidates, false
	}
	preferredMap, hasRule := resolvePreferredAccountsForModel(allAccounts, quotas, modelID, routingID, cfg)
	if !hasRule {
		return candidates, false
	}
	preferred := make([]model.AccountInfo, 0, len(candidates))
	for _, acc := range candidates {
		if preferredMap[acc.ID] {
			preferred = append(preferred, acc)
		}
	}
	if len(preferred) > 0 {
		return preferred, false
	}
	if !cfg.AllowModelPriorityFallback() {
		return nil, true
	}
	return candidates, false
}

// GetTopRelayBackupAccounts 返回指定模型的备用候选预览
func (p *AccountPool) GetTopRelayBackupAccounts(hostAccountID, modelID string) []model.AccountInfo {
	p.mu.RLock()
	accountStore := p.accountStore
	provider := p.activeHostIDsProvider
	p.mu.RUnlock()
	if accountStore == nil {
		return nil
	}
	accounts := accountStore.AccountsSnapshotReadOnly()
	if len(accounts) == 0 {
		return nil
	}
	cfg := p.getRelayConfigForAccounts(accounts)
	if !cfg.Enabled {
		return nil
	}
	var activeHostIDs []string
	if provider != nil {
		activeHostIDs = provider()
	}

	family := ResolveQuotaFamily(modelID)
	effectiveHost := ResolveHostAccount(accounts, model.AccountDecisionContext{
		HostAccountID: hostAccountID,
		ModelID:       modelID,
	})
	if effectiveHost == nil {
		effectiveHost = InferHostAccount(accounts)
	}
	var effectiveHostID string
	if effectiveHost != nil {
		effectiveHostID = effectiveHost.ID
	}

	effectiveStrategy := effectivePoolStrategy(cfg, p.GetStrategy())

	servingID := p.selectors.FindServingAccount(effectiveStrategy, effectiveHostID, family)
	switch effectiveStrategy {
	case model.StrategyStickySession, model.StrategyRoundRobin:
		return p.selectStickyTopRelayBackup(accounts, activeHostIDs, cfg, effectiveHostID, modelID, family, servingID)
	case model.StrategyResetFirst:
		return p.selectResetFirstTopRelayBackup(accounts, cfg, effectiveHostID, modelID, family, servingID)
	default:
		candidates := p.rankedBackupCandidates(effectiveHostID, modelID, activeHostIDs, accounts, p.getQuotas(), cfg)
		for _, c := range candidates {
			if c.ID != servingID {
				return []model.AccountInfo{store.SnapshotAccount(c)}
			}
		}
		return nil
	}
}

func (p *AccountPool) selectStickyTopRelayBackup(
	accounts []model.AccountInfo,
	activeHostIDs []string,
	cfg model.AccountPoolRelayConfig,
	effectiveHostID, modelID, family, servingID string,
) []model.AccountInfo {
	if family == model.QuotaGroupGeminiArgon {
		quotas := p.getQuotas()
		dCtx := model.AccountDecisionContext{HostAccountID: effectiveHostID, ModelID: modelID, ActiveHostIDs: activeHostIDs}
		candidates := filterEligibleCandidates(accounts, quotas, dCtx, cfg, p.cooldownTracker, p.circuitBreaker, true, true)
		var blocked bool
		candidates, blocked = narrowBackupCandidatesByModelPriority(accounts, quotas, modelID, modelID, cfg, candidates)
		if blocked {
			return nil
		}
		for _, candidate := range SortAccountsByUtility(candidates, quotas, family, effectiveCandidateMinPercent(cfg.CandidateMinPercent)) {
			if candidate.ID != effectiveHostID && candidate.ID != servingID {
				return []model.AccountInfo{store.SnapshotAccount(candidate)}
			}
		}
		return nil
	}
	candidates := p.rankedBackupCandidates(effectiveHostID, modelID, activeHostIDs, accounts, p.getQuotas(), cfg)
	for _, c := range candidates {
		if c.ID != servingID {
			return []model.AccountInfo{store.SnapshotAccount(c)}
		}
	}
	return nil
}

func (p *AccountPool) selectResetFirstTopRelayBackup(
	accounts []model.AccountInfo,
	cfg model.AccountPoolRelayConfig,
	effectiveHostID, modelID, family, servingID string,
) []model.AccountInfo {
	quotas := p.getQuotas()
	dCtx := model.AccountDecisionContext{
		HostAccountID: effectiveHostID,
		ModelID:       modelID,
	}
	candidates := filterEligibleCandidates(
		accounts,
		quotas,
		dCtx,
		cfg,
		p.cooldownTracker,
		p.circuitBreaker,
		false,
		false,
	)
	var blocked bool
	candidates, blocked = narrowBackupCandidatesByModelPriority(accounts, quotas, modelID, modelID, cfg, candidates)
	if blocked {
		return nil
	}
	sorted := SortAccountsByResetPriority(candidates, quotas, ResolveQuotaFamily(modelID))
	var standby *model.AccountInfo
	for i := range sorted {
		if sorted[i].ID != servingID && sorted[i].ID != effectiveHostID {
			standby = &sorted[i]
			break
		}
	}
	if standby == nil && family != model.QuotaGroupGeminiArgon {
		for i := range sorted {
			if sorted[i].ID != servingID {
				standby = &sorted[i]
				break
			}
		}
	}
	if standby != nil {
		return []model.AccountInfo{store.SnapshotAccount(*standby)}
	}
	return nil
}
