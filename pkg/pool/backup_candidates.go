package pool

import (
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
	candidates, _ := p.rankedRelayCandidates(hostID, modelID, accounts, p.getQuotas(), cfg, false)
	return cloneAccountInfoSlice(candidates)
}

// rankedRelayCandidates 按原始 ID 校验权限，按解析后的模型族统一准入、排序和代跑查找。
// 仅重置优先采用全池选举，其他策略的备用号应排除主号和所有宿主登录账号。
func (p *AccountPool) rankedRelayCandidates(
	hostID, modelID string, accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot,
	cfg model.AccountPoolRelayConfig, includeHostAccounts bool,
) ([]model.AccountInfo, string) {
	routingID, valid := routingModelID(accounts, quotas, modelID)
	if !valid {
		return nil, ""
	}
	dCtx := model.AccountDecisionContext{HostAccountID: hostID, ModelID: modelID}
	opts := selectionAdmissionOptions(dCtx, cfg, quotas, routingID, p.cooldownTracker, p.circuitBreaker, false, false)
	if !includeHostAccounts {
		opts.RequireSnapshot = true
		opts.ExcludedMap[hostID] = true
		p.mu.RLock()
		provider := p.activeHostIDsProvider
		p.mu.RUnlock()
		if provider != nil {
			for _, id := range provider() {
				opts.ExcludedMap[id] = true
			}
		}
	}

	eligible := make([]model.AccountInfo, 0, len(accounts))
	for _, account := range accounts {
		if EvaluateAccountAdmission(account, opts).Eligible {
			eligible = append(eligible, account)
		}
	}
	return SortAccountsByResetPriority(eligible, quotas, opts.QuotaFamily), opts.QuotaFamily
}

// GetTopRelayBackupAccounts 返回指定模型的备用候选预览。
func (p *AccountPool) GetTopRelayBackupAccounts(hostAccountID, modelID string) []model.AccountInfo {
	accounts, cfg, hostID := p.backupPreviewInputs(hostAccountID)
	if len(accounts) == 0 {
		return nil
	}
	strategy := effectivePoolStrategy(cfg, p.GetStrategy())
	candidates, family := p.rankedRelayCandidates(hostID, modelID, accounts, p.getQuotas(), cfg, strategy == model.StrategyResetFirst)
	if len(candidates) == 0 {
		return nil
	}
	servingID := p.selectors.FindServingAccount(strategy, hostID, family)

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
