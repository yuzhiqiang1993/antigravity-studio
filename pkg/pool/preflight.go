package pool

import (
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// LowQuotaScope 描述导致全部候选账号低于阈值的配额窗口范围。
type LowQuotaScope string

const (
	LowQuotaScopeUnknown  LowQuotaScope = ""
	LowQuotaScopeFiveHour LowQuotaScope = "five_hour"
	LowQuotaScopeWeekly   LowQuotaScope = "weekly"
	LowQuotaScopeBoth     LowQuotaScope = "both"
	LowQuotaScopeEither   LowQuotaScope = "either"
)

// PreflightDiagnosis 汇总预检无号根因及池内模型支持度上下文，供网关精准生成免误导错误说明。
type PreflightDiagnosis struct {
	Reason                  string
	TotalUsableAccounts     int
	ModelSupportedAccounts  int
	BreakerTransportInduced bool
	BelowThresholdScope     LowQuotaScope
}

// ResolvePreflightNoAccountReason 诊断预检无可用账号的深层根因
func (p *AccountPool) ResolvePreflightNoAccountReason(family, modelID string) string {
	return p.DiagnosePreflight(family, modelID).Reason
}

// DiagnosePreflight 返回无号根因、池内有效账号数、拥有当前模型权限的账号数及熔断触发类型。
func (p *AccountPool) DiagnosePreflight(family, modelID string) PreflightDiagnosis {
	if p.accountStore == nil {
		return PreflightDiagnosis{Reason: model.PreflightNoAccountReasonNoAccounts}
	}
	allAccounts := p.accountStore.AccountsSnapshotReadOnly()
	if len(allAccounts) == 0 {
		return PreflightDiagnosis{Reason: model.PreflightNoAccountReasonNoAccounts}
	}

	cfg := p.getRelayConfigForAccounts(allAccounts)
	excludedMap := buildExcludedAccountMap(cfg.ExcludedAccountIDs)

	var candidates []model.AccountInfo
	for _, acc := range allAccounts {
		if !acc.Disabled && !excludedMap[acc.ID] && HasUsableCredential(acc) {
			candidates = append(candidates, acc)
		}
	}
	if len(candidates) == 0 {
		return PreflightDiagnosis{Reason: model.PreflightNoAccountReasonNoAccounts}
	}
	diag := PreflightDiagnosis{TotalUsableAccounts: len(candidates)}

	targetFamily := strings.ToLower(family)
	if targetFamily == "" {
		targetFamily = ResolveModelFamily(modelID)
	}
	if targetFamily == "" {
		targetFamily = "gemini"
	}

	if targetFamily == "claude" {
		allClaudeRestricted := true
		for _, acc := range candidates {
			if acc.ClaudeStatus != model.ProviderStatusRestricted {
				allClaudeRestricted = false
				break
			}
		}
		if allClaudeRestricted {
			diag.Reason = model.PreflightNoAccountReasonClaudeRestricted
			return diag
		}
	}

	quotas := p.getQuotas()
	routingID, valid := routingModelID(candidates, quotas, modelID)
	if !valid {
		diag.Reason = model.PreflightNoAccountReasonModelUnsupported
		return diag
	}
	quotaFamily := ResolveQuotaFamily(routingID)
	minPercent := model.EffectiveCandidateMinPercent(cfg.CandidateMinPercent)
	effectiveStrategy := effectivePoolStrategy(cfg, p.GetStrategy())
	allowRelaxed := strategyAllowsRelaxed(effectiveStrategy)

	opts := AdmissionOptions{
		Identities: p.identities,
		ModelID:    modelID, RoutingModelID: routingID, QuotaFamily: quotaFamily,
		ExcludedMap: excludedMap, PoolQuotas: quotas, Tracker: p.cooldownTracker,
		Breaker: p.circuitBreaker, MinPercent: minPercent, NowSec: time.Now().Unix(),
		StrictWeeklySelection: !allowRelaxed,
	}

	supported := make([]model.AccountInfo, 0, len(candidates))
	results := make([]AdmissionResult, 0, len(candidates))
	for _, acc := range candidates {
		res := EvaluateAccountAdmission(acc, opts)
		if res.Rejection == AdmissionRejectedProviderOrModel {
			continue
		}
		supported = append(supported, acc)
		results = append(results, res)
	}
	diag.ModelSupportedAccounts = len(supported)
	if len(supported) == 0 {
		diag.Reason = model.PreflightNoAccountReasonModelUnsupported
		return diag
	}

	diag.Reason = p.classifyPreflightRejections(supported, results, opts)
	switch diag.Reason {
	case model.PreflightNoAccountReasonAllCircuitBroken:
		diag.BreakerTransportInduced = p.allBlockedBreakersFromTransport(supported, quotaFamily)
	case model.PreflightNoAccountReasonAllBelowThreshold:
		diag.BelowThresholdScope = classifyBelowThresholdScope(results, quotaFamily, minPercent)
	}
	return diag
}

func (p *AccountPool) allBlockedBreakersFromTransport(supported []model.AccountInfo, quotaFamily string) bool {
	if p.circuitBreaker == nil {
		return false
	}
	allTransport, hasBlocked := true, false
	for _, acc := range supported {
		if blocked, transportInduced := p.circuitBreaker.IsBlockedByTransportFailure(acc.ID, quotaFamily); blocked {
			hasBlocked = true
			if !transportInduced {
				allTransport = false
			}
		}
	}
	return hasBlocked && allTransport
}

type preflightBlocks struct {
	cooldown, breaker, modelRejected bool
}

func (p *AccountPool) inspectPreflightBlocks(id string, snap *model.AccountQuotaSnapshot, opts AdmissionOptions) preflightBlocks {
	routingID, _ := accountRoutingModelID(p.identities, snap, opts.ModelID, opts.PoolQuotas)
	quotaScope := "quota/" + ResolveQuotaScope(p.identities, snap, opts.ModelID, opts.PoolQuotas)
	var blocks preflightBlocks
	if tracker := p.cooldownTracker; tracker != nil {
		blocks.modelRejected = !passModelCooldown(id, snap, opts.ModelID, tracker, routingID)
		blocks.cooldown = tracker.IsCoolingDown(id, opts.QuotaFamily) || tracker.IsCoolingDown(id, quotaScope)
	}
	blocks.breaker = p.circuitBreaker != nil && !p.circuitBreaker.CanAcquireLease(id, opts.QuotaFamily, true)
	return blocks
}

func (p *AccountPool) classifyPreflightRejections(supported []model.AccountInfo, results []AdmissionResult, opts AdmissionOptions) string {
	var hasNonZero, providerRejected, hasSupported bool
	allBelowThreshold := true
	var anyCooldown, anyBreaker bool
	var eligible preflightBlocks
	for i := range supported {
		res := results[i]
		snap := res.Snapshot
		if IsQuotaZero(snap, opts.QuotaFamily) {
			continue
		}
		hasNonZero = true
		switch res.Rejection {
		case AdmissionRejectedProviderOrModel:
			providerRejected = true
			continue
		case AdmissionRejectedCredential:
			continue
		}
		hasSupported = true
		below := IsAccountBelowThreshold(snap, opts.QuotaFamily, opts.MinPercent)
		allBelowThreshold = allBelowThreshold && below
		if res.Rejection != AdmissionRejectedRoutingBlock {
			continue
		}

		blocks := p.inspectPreflightBlocks(supported[i].ID, snap, opts)
		anyCooldown = anyCooldown || blocks.cooldown
		anyBreaker = anyBreaker || blocks.breaker
		if below && (opts.StrictWeeklySelection || !HasFiveHourQuotaRemaining(snap, opts.QuotaFamily, false)) {
			continue
		}
		// 同一账号可同时被多处拦截，优先解释短冷却，其次才是熔断和模型拒绝。
		switch {
		case blocks.cooldown:
			eligible.cooldown = true
		case blocks.breaker:
			eligible.breaker = true
		case blocks.modelRejected:
			eligible.modelRejected = true
		default:
			eligible.cooldown = true
		}
	}

	switch {
	case !hasNonZero:
		return model.PreflightNoAccountReasonAllTrulyExhausted
	case eligible.cooldown:
		return model.PreflightNoAccountReasonAllRateLimited
	case eligible.breaker:
		return model.PreflightNoAccountReasonAllCircuitBroken
	case eligible.modelRejected:
		return model.PreflightNoAccountReasonModelUnsupported
	case hasSupported && allBelowThreshold:
		return model.PreflightNoAccountReasonAllBelowThreshold
	case anyCooldown:
		return model.PreflightNoAccountReasonAllRateLimited
	case anyBreaker:
		return model.PreflightNoAccountReasonAllCircuitBroken
	case providerRejected && !hasSupported:
		return model.PreflightNoAccountReasonModelUnsupported
	default:
		return model.PreflightNoAccountReasonGeneric
	}
}

func classifyBelowThresholdScope(results []AdmissionResult, family string, thresholdPercent int) LowQuotaScope {
	minimum := candidateMinFraction(thresholdPercent)
	checked := 0
	anyFiveHour, anyWeekly := false, false
	allFiveHour, allWeekly := true, true

	for i := range results {
		res := results[i]
		if res.Rejection == AdmissionRejectedCredential || !quotaSnapshotAvailable(res.Snapshot) {
			continue
		}
		fiveHourLow := false
		for _, q := range FamilyFiveHourQuotas(res.Snapshot, family) {
			if !quotaAboveFraction(q, minimum) {
				fiveHourLow = true
				break
			}
		}
		weekly := FamilyWeeklyQuota(res.Snapshot, family)
		weeklyLow := weekly != nil && !quotaAboveFraction(*weekly, minimum)
		if !fiveHourLow && !weeklyLow {
			continue
		}
		checked++
		anyFiveHour = anyFiveHour || fiveHourLow
		anyWeekly = anyWeekly || weeklyLow
		allFiveHour = allFiveHour && fiveHourLow
		allWeekly = allWeekly && weeklyLow
	}

	switch {
	case checked == 0:
		return LowQuotaScopeUnknown
	case allFiveHour && allWeekly:
		return LowQuotaScopeBoth
	case anyFiveHour && !anyWeekly:
		return LowQuotaScopeFiveHour
	case !anyFiveHour && anyWeekly:
		return LowQuotaScopeWeekly
	default:
		return LowQuotaScopeEither
	}
}
