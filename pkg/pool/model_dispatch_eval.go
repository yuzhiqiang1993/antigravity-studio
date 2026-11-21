package pool

import (
	"context"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// EvaluateModelDispatch 使用后端账号池真实准入、冷却/断路器作用域、5h 门槛与 Argon 池规则，
// 只读评估草稿配置下各模型系列与账号的可用性，彻底消除前端复制后端调度规则导致的漂移风险。
func (p *AccountPool) EvaluateModelDispatch(
	draft model.AccountPoolRelayConfig,
	catalog model.OfficialCatalogSnapshot,
) model.ModelDispatchEvaluation {
	res := model.ModelDispatchEvaluation{
		SeriesOptions: []model.DispatchModelSeriesOption{},
		Availability:  map[string]map[string]model.DispatchAccountAvailability{},
	}
	if p == nil || p.accountStore == nil {
		return res
	}

	accounts := p.accountStore.GetAccounts()
	var quotas map[string]model.AccountQuotaSnapshot
	if p.quotaStore != nil {
		if loaded, err := p.quotaStore.GetAllSnapshots(context.Background()); err == nil {
			quotas = loaded
		}
	}
	if quotas == nil {
		quotas = map[string]model.AccountQuotaSnapshot{}
	}

	minPercent := effectiveCandidateMinPercent(draft.CandidateMinPercent)
	if p.cooldownTracker != nil {
		p.cooldownTracker.CleanRecovered(quotas, minPercent)
	}

	configuredIDs := make([]string, 0, len(draft.ModelPreferredAccounts))
	for key := range draft.ModelPreferredAccounts {
		if trimmed := strings.TrimSpace(key); trimmed != "" {
			configuredIDs = append(configuredIDs, trimmed)
		}
	}

	seriesOptions := buildDispatchSeriesOptions(catalog.Models, quotas, configuredIDs)
	res.SeriesOptions = seriesOptions
	if len(seriesOptions) == 0 || len(accounts) == 0 {
		return res
	}

	excludedMap := buildExcludedAccountMap(draft.ExcludedAccountIDs)
	nowSec := time.Now().Unix()
	strictWeekly := !strategyAllowsRelaxed(effectivePoolStrategy(draft, p.currentStrategy))

	for _, opt := range seriesOptions {
		perAccount := make(map[string]model.DispatchAccountAvailability, len(accounts))
		for _, acc := range accounts {
			var snap *model.AccountQuotaSnapshot
			if s, ok := quotas[acc.ID]; ok {
				cp := s
				snap = &cp
			}
			perAccount[acc.ID] = p.evaluateAccountForSeries(
				acc,
				snap,
				quotas,
				opt,
				excludedMap,
				minPercent,
				nowSec,
				strictWeekly,
			)
		}
		res.Availability[opt.SeriesKey] = perAccount
	}
	return res
}

func (p *AccountPool) evaluateAccountForSeries(
	acc model.AccountInfo,
	snap *model.AccountQuotaSnapshot,
	allQuotas map[string]model.AccountQuotaSnapshot,
	opt model.DispatchModelSeriesOption,
	excludedMap map[string]bool,
	minPercent int,
	nowSec int64,
	strictWeekly bool,
) model.DispatchAccountAvailability {
	if excludedMap[acc.ID] {
		return model.DispatchAccountAvailability{Available: false, ReasonCode: "excluded"}
	}
	if acc.Status == model.AccountStatusExpired || !HasUsableCredential(acc) || CredentialExpired(acc, snap) {
		return model.DispatchAccountAvailability{Available: false, ReasonCode: "invalid_credential"}
	}
	if snap != nil && snap.IsForbidden {
		return model.DispatchAccountAvailability{Available: false, ReasonCode: "forbidden"}
	}
	if acc.Status == model.AccountStatusError || (snap != nil && snap.IsError) {
		return model.DispatchAccountAvailability{Available: false, ReasonCode: "error"}
	}

	probeModelID := pickSeriesProbeModelID(snap, opt)
	quotaFamily := ResolveQuotaFamily(probeModelID)
	modelFamily := ResolveModelFamily(probeModelID)

	// 账号级提供商状态诊断（保持与真实调度和唤醒状态语义一致）
	if modelFamily == "claude" {
		if acc.ClaudeStatus == model.ProviderStatusRateLimited {
			return model.DispatchAccountAvailability{Available: false, ReasonCode: "rate_limited"}
		}
		if acc.ClaudeStatus == model.ProviderStatusError {
			return model.DispatchAccountAvailability{Available: false, ReasonCode: "error"}
		}
		if acc.ClaudeStatus == model.ProviderStatusRestricted {
			return model.DispatchAccountAvailability{Available: false, ReasonCode: "model_unsupported"}
		}
	} else {
		isIndependentArgon := quotaFamily == model.QuotaGroupGeminiArgon && snap != nil && hasIndependentArgonQuota(snap)
		if !isIndependentArgon && acc.GeminiStatus == model.ProviderStatusRateLimited {
			return model.DispatchAccountAvailability{Available: false, ReasonCode: "rate_limited"}
		}
		if acc.GeminiStatus == model.ProviderStatusError {
			return model.DispatchAccountAvailability{Available: false, ReasonCode: "error"}
		}
		if quotaFamily != model.QuotaGroupGeminiArgon && acc.GeminiStatus == model.ProviderStatusRestricted {
			return model.DispatchAccountAvailability{Available: false, ReasonCode: "model_unsupported"}
		}
	}

	// Stage 1: 提供商资格与具体模型系列权限（复用后端权威实现）
	if !passStage1ProviderMatch(acc, snap, probeModelID) {
		return model.DispatchAccountAvailability{Available: false, ReasonCode: "model_unsupported"}
	}
	if !seriesModelSupportedBySnapshot(snap, opt, probeModelID, allQuotas) {
		return model.DispatchAccountAvailability{Available: false, ReasonCode: "model_unsupported"}
	}

	// Stage 3: 作用域级冷却与断路器（复用真实 CooldownTracker 与 AccountCircuitBreaker）
	if !seriesPassesScopedRouting(acc, snap, opt, probeModelID, p.cooldownTracker, p.circuitBreaker, allQuotas) {
		return model.DispatchAccountAvailability{Available: false, ReasonCode: "rate_limited"}
	}

	// Stage 4: 真实配额准入（优先检查系列模型自身窗口耗尽，再按后端真实池准入判定）
	if isSeriesModelsExplicitlyExhausted(snap, opt) {
		return model.DispatchAccountAvailability{Available: false, ReasonCode: "quota_exhausted"}
	}
	if snap != nil {
		var quotaOK bool
		if strictWeekly {
			quotaOK = IsEligibleForWeeklyResetSelection(snap, quotaFamily, minPercent, nowSec)
		} else {
			quotaOK = isEligibleForHealthyRoutingPool(snap, quotaFamily, minPercent, nowSec) ||
				HasFiveHourQuotaRemaining(snap, quotaFamily, false)
		}
		if !quotaOK {
			return model.DispatchAccountAvailability{Available: false, ReasonCode: "quota_exhausted"}
		}
	}

	return model.DispatchAccountAvailability{Available: true}
}

// pickSeriesProbeModelID 为账号挑出最贴合该系列的实际模型 ID（优先账号快照里实际命中的条目）。
func pickSeriesProbeModelID(snap *model.AccountQuotaSnapshot, opt model.DispatchModelSeriesOption) string {
	if snap != nil {
		for _, m := range snap.Models {
			if m.IsInternal || m.IsDeprecated || (m.IsRecommended != nil && !*m.IsRecommended) {
				continue
			}
			if modelMatchesSeries(m, opt) && !m.Disabled {
				if id := model.NormalizeModelID(m.ID); id != "" {
					return id
				}
			}
		}
		for _, m := range snap.Models {
			if modelMatchesSeries(m, opt) {
				if id := model.NormalizeModelID(m.ID); id != "" {
					return id
				}
			}
		}
	}
	for _, alias := range opt.Aliases {
		if norm := model.NormalizeModelID(alias); norm != "" {
			return norm
		}
	}
	return opt.SeriesKey
}

func seriesModelSupportedBySnapshot(
	snap *model.AccountQuotaSnapshot,
	opt model.DispatchModelSeriesOption,
	probeModelID string,
	allQuotas map[string]model.AccountQuotaSnapshot,
) bool {
	if snap == nil || len(snap.Models) == 0 {
		// 尚未拉取具体模型列表时，依赖家族级状态判断；Argon 独立规则由 passArgonModelSupport 处理。
		if ResolveQuotaFamily(probeModelID) == model.QuotaGroupGeminiArgon && snap != nil {
			return passArgonModelSupport(snap, probeModelID, allQuotas)
		}
		return true
	}

	snapHasAgentSorts := snapshotHasAgentSortOrder(snap)
	sawEnabled := false
	sawDisabled := false
	for _, m := range snap.Models {
		if m.IsInternal || m.IsDeprecated || (m.IsRecommended != nil && !*m.IsRecommended) {
			continue
		}
		if snapHasAgentSorts && m.AgentSortOrder == nil {
			continue
		}
		if !modelMatchesSeries(m, opt) {
			continue
		}
		if m.Disabled {
			sawDisabled = true
		} else {
			sawEnabled = true
		}
	}
	if sawDisabled && !sawEnabled {
		return false
	}
	if ResolveQuotaFamily(probeModelID) == model.QuotaGroupGeminiArgon {
		if !passArgonModelSupport(snap, probeModelID, allQuotas) {
			return false
		}
	}
	if snapHasAgentSorts && !sawEnabled {
		return false
	}
	if !sawEnabled && !passModelSupport(snap, probeModelID, allQuotas) {
		// 快照明确列出了模型清单但未包含该系列且无通用匹配，视为不支持。
		return false
	}
	return true
}

func seriesPassesScopedRouting(
	acc model.AccountInfo,
	snap *model.AccountQuotaSnapshot,
	opt model.DispatchModelSeriesOption,
	probeModelID string,
	tracker *CooldownTracker,
	breaker *AccountCircuitBreaker,
	allQuotas map[string]model.AccountQuotaSnapshot,
) bool {
	if !passScopedRouting(acc, snap, probeModelID, tracker, breaker, allQuotas) {
		return false
	}
	// 同时校验该系列已知别名的精确 model/<id> 冷却/断路器作用域
	for _, alias := range opt.Aliases {
		norm := model.NormalizeModelID(alias)
		if norm == "" || strings.EqualFold(norm, probeModelID) {
			continue
		}
		if !passScopedRouting(acc, snap, norm, tracker, breaker, allQuotas) {
			return false
		}
	}
	return true
}

func isSeriesModelsExplicitlyExhausted(snap *model.AccountQuotaSnapshot, opt model.DispatchModelSeriesOption) bool {
	if snap == nil || len(snap.Models) == 0 {
		return false
	}
	snapHasAgentSorts := snapshotHasAgentSortOrder(snap)
	windowedCount := 0
	exhaustedCount := 0
	for _, m := range snap.Models {
		if m.Disabled || m.IsInternal || m.IsDeprecated || (m.IsRecommended != nil && !*m.IsRecommended) {
			continue
		}
		if snapHasAgentSorts && m.AgentSortOrder == nil {
			continue
		}
		if !modelMatchesSeries(m, opt) {
			continue
		}
		if m.Window != model.QuotaWindowFiveHour && m.Window != model.QuotaWindowWeekly && m.Window != model.QuotaWindowDaily {
			continue
		}
		windowedCount++
		if m.IsExhausted || (isFiniteFraction(m.RemainingFraction) && m.RemainingFraction <= 0) {
			exhaustedCount++
		}
	}
	return windowedCount > 0 && exhaustedCount == windowedCount
}

func snapshotHasAgentSortOrder(snap *model.AccountQuotaSnapshot) bool {
	if snap == nil {
		return false
	}
	for _, m := range snap.Models {
		if m.AgentSortOrder != nil {
			return true
		}
	}
	return false
}

func modelMatchesSeries(m model.ModelQuotaInfo, opt model.DispatchModelSeriesOption) bool {
	targetSeries := opt.SeriesKey
	aliasSet := make(map[string]struct{}, len(opt.Aliases)+1)
	aliasSet[strings.ToLower(opt.SeriesKey)] = struct{}{}
	for _, a := range opt.Aliases {
		if n := strings.ToLower(model.NormalizeModelID(a)); n != "" {
			aliasSet[n] = struct{}{}
		}
	}
	idNorm := strings.ToLower(model.NormalizeModelID(m.ID))
	if model.ModelSeriesKey(m.ID) == targetSeries {
		return true
	}
	if _, ok := aliasSet[idNorm]; ok {
		return true
	}
	if m.RuntimeModelID != "" {
		rtNorm := strings.ToLower(model.NormalizeModelID(m.RuntimeModelID))
		if model.ModelSeriesKey(m.RuntimeModelID) == targetSeries {
			return true
		}
		if _, ok := aliasSet[rtNorm]; ok {
			return true
		}
	}
	return false
}
