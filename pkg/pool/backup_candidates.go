package pool

import (
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// GetRankedBackupCandidates 返回指定模型族的备用候选预览，不改变当前服务账号与策略绑定。
// 对齐 CMP AccountPoolManager.getRankedBackupCandidates。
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

	accounts := accountStore.GetAccounts()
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
	return p.rankedBackupCandidates(hostAccountID, modelID, activeHostIDs, accounts, quotas, cfg)
}

func (p *AccountPool) rankedBackupCandidates(hostAccountID, modelID string, activeHostIDs []string, accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, cfg model.AccountPoolRelayConfig) []model.AccountInfo {
	routingID, valid := routingModelID(accounts, quotas, modelID)
	if !valid {
		return nil
	}
	family := ResolveModelFamily(routingID)
	quotaFamily := ResolveQuotaFamily(routingID)
	minPercent := effectiveCandidateMinPercent(cfg.CandidateMinPercent)

	effectiveHost := ResolveHostAccount(accounts, model.AccountDecisionContext{
		HostAccountID: hostAccountID,
		ModelID:       modelID,
	})
	if effectiveHost == nil {
		effectiveHost = InferHostAccount(accounts)
	}

	excluded := make(map[string]bool, len(accounts))
	if effectiveHost != nil {
		excluded[effectiveHost.ID] = true
	}
	for _, accountID := range cfg.ExcludedAccountIDs {
		excluded[accountID] = true
	}
	// 其它宿主正在登录的账号不会被真实选号当作备用；预览也必须排除，
	// 否则界面会显示一个实际用不上的候选。当前主号自身不在排除之列。
	for _, accountID := range activeHostIDs {
		if effectiveHost == nil || accountID != effectiveHost.ID {
			excluded[accountID] = true
		}
	}
	eligible := make([]model.AccountInfo, 0, len(accounts))
	for _, account := range accounts {
		if excluded[account.ID] || !HasUsableCredential(account) {
			continue
		}
		snapshot, ok := quotas[account.ID]
		if !ok {
			continue
		}
		if snapshot.IsForbidden || snapshot.IsError || CredentialExpired(account, &snapshot) {
			continue
		}
		if !passScopedRouting(account, &snapshot, modelID, p.cooldownTracker, p.circuitBreaker, quotas) {
			continue
		}
		if !passStage1ProviderMatch(account, &snapshot, routingID) || !passModelSupport(&snapshot, modelID, quotas) {
			continue
		}
		if quotaFamily == model.QuotaGroupGeminiArgon && !passStage2Credential(account, &snapshot) {
			continue
		}
		if quotaFamily != model.QuotaGroupGeminiArgon && family == "gemini" && account.GeminiStatus == model.ProviderStatusRestricted {
			continue
		}
		if !IsEligibleForWeeklyResetSelection(&snapshot, quotaFamily, minPercent, time.Now().Unix()) {
			continue
		}
		eligible = append(eligible, account)
	}

	return SortAccountsByResetPriority(eligible, quotas, quotaFamily)
}

// GetTopRelayBackupAccounts 返回指定模型的备用候选预览（1:1 对齐 CMP AccountPoolManager.getTopRelayBackupAccounts）
func (p *AccountPool) GetTopRelayBackupAccounts(hostAccountID, modelID string) []model.AccountInfo {
	p.mu.RLock()
	accountStore := p.accountStore
	provider := p.activeHostIDsProvider
	p.mu.RUnlock()
	if accountStore == nil {
		return nil
	}
	accounts := accountStore.GetAccounts()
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

	strategy := cfg.Strategy
	if strategy == "" {
		strategy = p.GetStrategy()
	}

	servingID := p.selectors.FindServingAccount(strategy, effectiveHostID, family)
	switch strategy {
	case model.StrategyStickySession, model.StrategyRoundRobin:
		if family == model.QuotaGroupGeminiArgon {
			quotas := p.getQuotas()
			candidates := filterEligibleCandidates(accounts, quotas, model.AccountDecisionContext{HostAccountID: effectiveHostID, ModelID: modelID, ActiveHostIDs: activeHostIDs}, cfg, p.cooldownTracker, p.circuitBreaker, true, true)
			for _, candidate := range SortAccountsByUtility(candidates, quotas, family, effectiveCandidateMinPercent(cfg.CandidateMinPercent)) {
				if candidate.ID != effectiveHostID && candidate.ID != servingID {
					return []model.AccountInfo{candidate}
				}
			}
			return nil
		}
		candidates := p.GetRankedBackupCandidates(effectiveHostID, modelID)
		for _, c := range candidates {
			if c.ID != servingID {
				return []model.AccountInfo{c}
			}
		}
		return nil
	case model.StrategyResetFirst:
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
			return []model.AccountInfo{*standby}
		}
		return nil

	default:
		candidates := p.GetRankedBackupCandidates(effectiveHostID, modelID)
		for _, c := range candidates {
			if c.ID != servingID {
				return []model.AccountInfo{c}
			}
		}
		return nil
	}
}
