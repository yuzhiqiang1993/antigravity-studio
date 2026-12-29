package pool

import (
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// AdmissionRejectionReason 标识账号准入评估在各阶段的拒绝原因。
type AdmissionRejectionReason int

const (
	AdmissionAllowed AdmissionRejectionReason = iota
	AdmissionRejectedActiveHost
	AdmissionRejectedProviderOrModel
	AdmissionRejectedCredential
	AdmissionRejectedRoutingBlock
	AdmissionRejectedExcluded
	AdmissionRejectedQuota
	AdmissionRejectedDisabled
)

// AdmissionOptions 控制统一准入评估在不同调用场景下的行为差异。
type AdmissionOptions struct {
	Identities            *store.OfficialIdentityRegistry
	ModelID               string
	RoutingModelID        string
	QuotaFamily           string
	HostAccountID         string
	ActiveHostMap         map[string]bool
	ExcludedMap           map[string]bool
	PoolQuotas            map[string]model.AccountQuotaSnapshot
	Tracker               *CooldownTracker
	Breaker               *AccountCircuitBreaker
	Thresholds            model.QuotaThresholds
	NowSec                int64
	ExcludeActiveHosts    bool
	StrictWeeklySelection bool
	RequireSnapshot       bool
	// SkipScopedRouting 跳过 Stage 3（冷却/断路器），用于计算瞬时冷却解冻时长；此时 PassedStage3 保持 false。
	SkipScopedRouting bool
}

// AdmissionResult 记录账号准入评估的阶段结果与拒绝原因。
type AdmissionResult struct {
	Eligible       bool
	PassedStage3   bool
	Rejection      AdmissionRejectionReason
	Snapshot       *model.AccountQuotaSnapshot
	HasQuotaRecord bool
}

// EvaluateAccountAdmission 统一评估单账号在指定模型与调度上下文下的准入资格。
// 各调用方（选号过滤、备选预览、后台恢复、无号预检诊断）共用此单一事实来源。
func EvaluateAccountAdmission(acc model.AccountInfo, opts AdmissionOptions) AdmissionResult {
	return evaluateAdmission(acc, opts, snapshotForAccount(opts.PoolQuotas, acc.ID))
}

// 只读本次决策的快照。仅消费准入结论时，快照副本无需逃逸到堆上。
func evaluateAdmission(acc model.AccountInfo, opts AdmissionOptions, snap *model.AccountQuotaSnapshot) AdmissionResult {
	if acc.Disabled {
		return AdmissionResult{Rejection: AdmissionRejectedDisabled}
	}
	var res AdmissionResult
	if opts.ExcludeActiveHosts && acc.ID != opts.HostAccountID && opts.ActiveHostMap[acc.ID] {
		res.Rejection = AdmissionRejectedActiveHost
		return res
	}

	res.Snapshot = snap
	res.HasQuotaRecord = snap != nil
	if opts.RequireSnapshot && !res.HasQuotaRecord {
		res.Rejection = AdmissionRejectedQuota
		return res
	}

	// Stage 1: Provider Match & Model Support
	if !passStage1ProviderMatch(acc, snap, opts.RoutingModelID) {
		res.Rejection = AdmissionRejectedProviderOrModel
		return res
	}
	routingID, supported := supportedRoute(opts.Identities, snap, opts.ModelID, opts.PoolQuotas)
	if !supported {
		res.Rejection = AdmissionRejectedProviderOrModel
		return res
	}

	// Stage 2: Enabled & Credential
	if !passStage2Credential(acc, res.Snapshot) {
		res.Rejection = AdmissionRejectedCredential
		return res
	}

	// Stage 3: Scoped Cooldown & Breaker
	if !opts.SkipScopedRouting {
		if !passResolvedRouting(acc, snap, opts.ModelID, routingID, opts.Tracker, opts.Breaker) {
			res.Rejection = AdmissionRejectedRoutingBlock
			return res
		}
		res.PassedStage3 = true
	}

	// Stage 4: Excluded & Quota threshold
	if opts.ExcludedMap[acc.ID] {
		res.Rejection = AdmissionRejectedExcluded
		return res
	}

	nowSec := opts.NowSec
	if nowSec == 0 {
		nowSec = time.Now().Unix()
	}
	var quotaOK bool
	if opts.StrictWeeklySelection {
		quotaOK = IsEligibleForWeeklyResetSelection(res.Snapshot, opts.QuotaFamily, opts.Thresholds, nowSec)
	} else {
		quotaOK = isEligibleForHealthyRoutingPool(res.Snapshot, opts.QuotaFamily, opts.Thresholds, nowSec)
	}
	if !quotaOK {
		res.Rejection = AdmissionRejectedQuota
		return res
	}

	res.Eligible = true
	res.Rejection = AdmissionAllowed
	return res
}

func buildExcludedAccountMap(excludedIDs []string) map[string]bool {
	excluded := make(map[string]bool, len(excludedIDs))
	for _, id := range excludedIDs {
		excluded[id] = true
	}
	return excluded
}

func buildActiveHostAccountMap(activeHostIDs []string, enabled bool) map[string]bool {
	if !enabled {
		return nil
	}
	active := make(map[string]bool, len(activeHostIDs))
	for _, id := range activeHostIDs {
		active[id] = true
	}
	return active
}
