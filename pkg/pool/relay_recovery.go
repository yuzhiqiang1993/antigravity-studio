package pool

import (
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// CheckAndRestoreHostRelay 主动检查并恢复宿主主号服务
func (p *AccountPool) CheckAndRestoreHostRelay() {
	var accounts []model.AccountInfo
	if p.accountStore != nil {
		accounts = p.accountStore.AccountsSnapshotReadOnly()
	}
	if _, disabled := p.disabledHostAccount(accounts, model.AccountDecisionContext{}); disabled {
		return
	}
	if len(accounts) == 0 {
		return
	}
	quotas := p.getQuotas()
	p.selectorMu.Lock()
	defer p.selectorMu.Unlock()
	cfg := p.getRelayConfigForAccounts(accounts)
	if !cfg.Enabled {
		p.selectors.ClearAll()
		return
	}
	effectiveStrategy := effectivePoolStrategy(cfg, p.GetStrategy())
	dispatchActive := isModelDispatchEnabled(cfg)
	p.syncBindingStrategyForDispatch(effectiveStrategy, dispatchActive)
	minPercent := effectiveCandidateMinPercent(cfg.CandidateMinPercent)

	// 1. 检查并清理 429 冷却与版本锁
	p.cooldownTracker.CleanRecovered(quotas, minPercent)

	excludedMap := buildExcludedAccountMap(cfg.ExcludedAccountIDs)

	nowSec := time.Now().Unix()
	p.selectors.ClearExcept(effectiveStrategy)
	servingState, ok := p.selectors.Get(effectiveStrategy).(selectorServingEditor)
	if !ok || (effectiveStrategy != model.StrategyFailoverRelay && effectiveStrategy != model.StrategyResetFirst) {
		return
	}
	for target, servingID := range buildRelayTargetMap(servingState.GetServingMap(), accounts) {
		if effectiveStrategy == model.StrategyResetFirst {
			p.restoreResetFirstTarget(target, servingID, servingState, accounts, quotas, cfg)
			continue
		}
		opts := AdmissionOptions{
			ModelID: target.family, RoutingModelID: target.family, QuotaFamily: target.family, ExcludedMap: excludedMap,
			PoolQuotas: quotas, Tracker: p.cooldownTracker, Breaker: p.circuitBreaker, MinPercent: minPercent, NowSec: nowSec,
			StrictWeeklySelection: true, RequireSnapshot: true,
		}
		p.restoreFailoverTarget(target, servingID, servingState, accounts, quotas, cfg, opts)
	}
}

func (p *AccountPool) restoreFailoverTarget(target relayTarget, servingID string, servingState selectorServingEditor, accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, cfg model.AccountPoolRelayConfig, admissionOpts AdmissionOptions) {
	hostID := target.hostID
	family := target.family
	hostAccount := findAccountByID(accounts, hostID)
	if hostAccount == nil {
		servingState.SetServingAccount(hostID, family, "")
		return
	}

	// 检查宿主是否恢复健康
	canRestoreHost := EvaluateAccountAdmission(*hostAccount, admissionOpts).Eligible
	if canRestoreHost {
		if servingID != "" {
			servingState.SetServingAccount(hostID, family, "")
		}
		return
	}

	// 宿主未恢复，检查当前代跑号是否仍合格；若不合格或当前尚未指定代跑号，换下一个最优备用号
	var servingAccount *model.AccountInfo
	if servingID != "" {
		servingAccount = findAccountByID(accounts, servingID)
	}
	servingEligible := servingAccount != nil && EvaluateAccountAdmission(*servingAccount, admissionOpts).Eligible

	if !servingEligible {
		// 后台恢复必须与真实选号同口径：其它宿主正在登录的账号不会被选作备用号。
		p.mu.RLock()
		provider := p.activeHostIDsProvider
		p.mu.RUnlock()
		var activeHostIDs []string
		if provider != nil {
			activeHostIDs = provider()
		}
		backups := p.rankedBackupCandidates(hostID, family, activeHostIDs, accounts, quotas, cfg)
		var nextServingID string
		for _, b := range backups {
			if b.ID != hostID && b.ID != servingID {
				nextServingID = b.ID
				break
			}
		}
		servingState.SetServingAccount(hostID, family, nextServingID)
	}
}

func (p *AccountPool) restoreResetFirstTarget(target relayTarget, servingID string, servingState selectorServingEditor, accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, cfg model.AccountPoolRelayConfig) {
	hostID := target.hostID
	family := target.family
	dCtx := model.AccountDecisionContext{
		HostAccountID: hostID,
		ModelID:       family,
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
	if len(candidates) > 0 {
		sorted := SortAccountsByResetPriority(candidates, quotas, family)
		optimal := sorted[0]
		if optimal.ID == hostID {
			servingState.SetServingAccount(hostID, family, "")
		} else if optimal.ID != servingID {
			servingState.SetServingAccount(hostID, family, optimal.ID)
		}
	} else if servingID != "" {
		servingState.SetServingAccount(hostID, family, "")
	}
}

// relayTarget 是后台恢复巡检的单个检查目标（宿主主号 + 调度分组）。
type relayTarget struct {
	hostID string
	family string
}

// buildRelayTargetMap 把已有代跑映射展开为检查目标，并主动纳入当前宿主主号的各调度分组，
// 以便主号跌破阈值时进入选举、恢复资格时切回主号。
func buildRelayTargetMap(servingMap map[string]string, accounts []model.AccountInfo) map[relayTarget]string {
	targetMap := make(map[relayTarget]string, len(servingMap)+3)
	for k, servingID := range servingMap {
		hostID, family := splitServingKey(k)
		targetMap[relayTarget{hostID: hostID, family: family}] = servingID
	}
	if effectiveHost := InferHostAccount(accounts); effectiveHost != nil {
		for _, fam := range []string{"gemini", "claude", model.QuotaGroupGeminiArgon} {
			key := relayTarget{hostID: effectiveHost.ID, family: fam}
			if _, exists := targetMap[key]; !exists {
				targetMap[key] = ""
			}
		}
	}
	return targetMap
}
