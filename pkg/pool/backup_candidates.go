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

// backupPreviewInputs 仅为预览补齐缺失或已失效的宿主，不改变请求身份。
func (p *AccountPool) backupPreviewInputs(hostAccountID string) ([]model.AccountInfo, model.AccountPoolRelayConfig, string) {
	accounts := p.getAccountsReadOnly()
	if len(accounts) == 0 {
		return nil, model.AccountPoolRelayConfig{}, ""
	}
	cfg := p.getRelayConfigForAccounts(accounts)
	if !cfg.Enabled {
		return nil, cfg, ""
	}
	host := ResolveHostAccount(accounts, model.AccountDecisionContext{HostAccountID: hostAccountID})
	if host == nil {
		host = InferHostAccount(accounts)
	}
	return accounts, cfg, host.ID
}

// GetRankedBackupCandidates 返回备用候选预览，排除主号和其他宿主登录账号，不改变当前服务账号与策略绑定。
func (p *AccountPool) GetRankedBackupCandidates(hostAccountID, modelID string) []model.AccountInfo {
	accounts, cfg, hostID := p.backupPreviewInputs(hostAccountID)
	if len(accounts) == 0 {
		return []model.AccountInfo{}
	}
	return cloneAccountInfoSlice(p.rankedBackupCandidates(hostID, modelID, accounts, p.getQuotas(), cfg))
}

func (p *AccountPool) rankedBackupCandidates(
	hostID, modelID string, accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, cfg model.AccountPoolRelayConfig,
) []model.AccountInfo {
	routingID, valid := routingModelID(accounts, quotas, modelID)
	if !valid {
		return nil
	}
	quotaFamily := ResolveQuotaFamily(routingID)
	minPercent := effectiveCandidateMinPercent(cfg.CandidateMinPercent)

	// 预览和后台恢复都不能把其他宿主正在登录的账号当作备用。
	excluded := buildExcludedAccountMap(cfg.ExcludedAccountIDs)
	excluded[hostID] = true
	p.mu.RLock()
	provider := p.activeHostIDsProvider
	p.mu.RUnlock()
	if provider != nil {
		for _, id := range provider() {
			excluded[id] = true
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

	return SortAccountsByResetPriority(eligible, quotas, quotaFamily)
}

// rankedResetFirstCandidates 预览和恢复共用严格准入与全池排序，允许其他宿主账号参与。
func (p *AccountPool) rankedResetFirstCandidates(
	hostID, modelID string, accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, cfg model.AccountPoolRelayConfig,
) []model.AccountInfo {
	dCtx := model.AccountDecisionContext{HostAccountID: hostID, ModelID: modelID}
	candidates := filterEligibleCandidates(accounts, quotas, dCtx, cfg, p.cooldownTracker, p.circuitBreaker, false, false)
	return SortAccountsByResetPriority(candidates, quotas, ResolveQuotaFamily(modelID))
}

// GetTopRelayBackupAccounts 返回指定模型的备用候选预览。
func (p *AccountPool) GetTopRelayBackupAccounts(hostAccountID, modelID string) []model.AccountInfo {
	accounts, cfg, hostID := p.backupPreviewInputs(hostAccountID)
	if len(accounts) == 0 {
		return nil
	}
	strategy := effectivePoolStrategy(cfg, p.GetStrategy())
	servingID := p.selectors.FindServingAccount(strategy, hostID, ResolveQuotaFamily(modelID))
	quotas := p.getQuotas()
	var candidates []model.AccountInfo
	if strategy == model.StrategyResetFirst {
		candidates = p.rankedResetFirstCandidates(hostID, modelID, accounts, quotas, cfg)
	} else {
		candidates = p.rankedBackupCandidates(hostID, modelID, accounts, quotas, cfg)
	}

	// 重置优先在没有其他备用号时可回退到合格的宿主主号。
	var standby *model.AccountInfo
	for i := range candidates {
		if candidates[i].ID == servingID {
			continue
		}
		standby = &candidates[i]
		if standby.ID != hostID {
			break
		}
	}
	if standby == nil {
		return nil
	}
	return []model.AccountInfo{store.SnapshotAccount(*standby)}
}
