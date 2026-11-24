package pool

import (
	"log"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ResolveQuotaScope resolves the consumed pool, not the model family or scheduling group.
func ResolveQuotaScope(snap *model.AccountQuotaSnapshot, modelID string, poolQuotas ...map[string]model.AccountQuotaSnapshot) string {
	routingID, _ := accountRoutingModelID(snap, modelID, poolQuotas...)
	group := ResolveQuotaFamily(routingID)
	if group == model.QuotaGroupGeminiArgon && !hasIndependentArgonQuota(snap) {
		return "gemini"
	}
	return group
}

func snapshotForAccount(quotas map[string]model.AccountQuotaSnapshot, accountID string) *model.AccountQuotaSnapshot {
	snap, ok := quotas[accountID]
	if !ok {
		return nil
	}
	return &snap
}

func modelCooldownScope(modelID string) string {
	return "model/" + strings.ToLower(model.NormalizeModelID(modelID))
}

func passModelCooldown(accountID string, snap *model.AccountQuotaSnapshot, modelID string, tracker *CooldownTracker, routingIDOpt ...string) bool {
	if tracker == nil {
		return true
	}
	id := model.NormalizeModelID(modelID)
	if tracker.IsCoolingDown(accountID, modelCooldownScope(id)) {
		return false
	}
	routingID := ""
	if len(routingIDOpt) > 0 {
		routingID = model.NormalizeModelID(routingIDOpt[0])
	}
	if routingID != "" && !strings.EqualFold(routingID, id) && tracker.IsCoolingDown(accountID, modelCooldownScope(routingID)) {
		return false
	}
	if snap != nil {
		for _, q := range snap.Models {
			matched := modelQuotaMatches(q, id) || (routingID != "" && modelQuotaMatches(q, routingID))
			if matched && (tracker.IsCoolingDown(accountID, modelCooldownScope(q.ID)) ||
				(q.RuntimeModelID != "" && tracker.IsCoolingDown(accountID, modelCooldownScope(q.RuntimeModelID)))) {
				return false
			}
		}
	}
	return true
}

func passScopedRouting(acc model.AccountInfo, snap *model.AccountQuotaSnapshot, modelID string, tracker *CooldownTracker, breaker *AccountCircuitBreaker, poolQuotas ...map[string]model.AccountQuotaSnapshot) bool {
	routingID, valid := accountRoutingModelID(snap, modelID, poolQuotas...)
	if !valid {
		return false
	}
	group := ResolveQuotaFamily(routingID)
	if !passStage3CooldownAndBreaker(acc, group, tracker, breaker) {
		return false
	}
	if tracker == nil {
		return true
	}
	if tracker.IsCoolingDown(acc.ID, "quota/"+ResolveQuotaScope(snap, modelID, poolQuotas...)) ||
		!passModelCooldown(acc.ID, snap, modelID, tracker, routingID) {
		return false
	}
	// A group-only dashboard cannot promise a particular permitted variant.
	if group == model.QuotaGroupGeminiArgon && model.NormalizeModelID(modelID) == group {
		variants := resolveArgonVariantsForScope(snap, poolQuotas...)
		if len(variants) == 0 {
			return false
		}
		for _, variant := range variants {
			if tracker.IsCoolingDown(acc.ID, modelCooldownScope(variant)) {
				return false
			}
		}
	}
	return true
}

// AcquireRetryLease rechecks the same account before an in-place retry. A retry
// is not allowed to bypass cooldown, refreshed permissions or the half-open lease when enabled.
// With scheduling disabled, only the current host may retry, without a pool reservation.
func (p *AccountPool) AcquireRetryLease(accountID string, dCtx model.AccountDecisionContext) (*model.RelayReservation, bool) {
	accounts := p.getAccountsReadOnly()
	if accounts == nil && p.accountStore == nil {
		return nil, false
	}
	if host, disabled := p.disabledHostAccount(accounts, dCtx); disabled {
		return nil, host != nil && host.ID == accountID
	}
	if accountFailed(accountID, dCtx) {
		return nil, false
	}
	quotas := p.getQuotas()
	p.selectorMu.Lock()
	defer p.selectorMu.Unlock()
	cfg := p.getRelayConfigForAccounts(accounts)
	if !cfg.Enabled {
		p.selectors.ClearAll()
		host := resolveDisabledHost(accounts, dCtx)
		return nil, host != nil && host.ID == accountID
	}
	p.cooldownTracker.CleanRecovered(quotas, effectiveCandidateMinPercent(cfg.CandidateMinPercent))
	if len(accounts) < 2 {
		for i := range accounts {
			if accounts[i].ID == accountID {
				if isModelDispatchEnabled(cfg) && !isAuxiliaryOrInternalModel(dCtx) {
					if allowed, _ := singleAccountAllowedByModelPriority(accounts[i], accounts, quotas, dCtx, cfg); !allowed {
						return nil, false
					}
				}
				decision := &model.AccountSelectionDecision{SelectedAccount: &accounts[i]}
				ok := p.reserveDirectDecision(decision, dCtx.ModelID, quotas)
				return decision.Reservation, ok
			}
		}
		return nil, false
	}
	strategy := effectivePoolStrategy(cfg, p.GetStrategy())
	relaxed := strategyAllowsRelaxed(strategy)
	excludeActiveHosts := strategy != model.StrategyResetFirst
	var candidates []model.AccountInfo
	if isModelDispatchEnabled(cfg) {
		host := ResolveHostAccount(accounts, dCtx)
		plan := p.prepareModelDispatchPipeline(accounts, quotas, dCtx, cfg, strategy, host, false)
		if plan.usedRule && len(plan.candidates) == 0 && plan.fallback == nil && isAuxiliaryOrInternalModel(dCtx) {
			plan = p.prepareModelDispatchPipeline(accounts, quotas, dCtx, cfg, strategy, host, true)
		}
		candidates = plan.candidates
		if len(candidates) == 0 && plan.fallback != nil && plan.fallback.SelectedAccount != nil && plan.fallback.SelectedAccount.ID == accountID {
			return plan.fallback.Reservation, true
		}
	} else {
		candidates = filterEligibleCandidates(accounts, quotas, dCtx, cfg, p.cooldownTracker, p.circuitBreaker, relaxed, excludeActiveHosts)
	}
	for _, account := range candidates {
		if account.ID == accountID {
			routingID, valid := routingModelID(excludeFailedAccounts(accounts, dCtx), quotas, dCtx.ModelID)
			if !valid {
				return nil, false
			}
			return p.circuitBreaker.AcquireLease(accountID, ResolveQuotaFamily(routingID))
		}
	}
	return nil, false
}

func (p *AccountPool) reserveDecision(decision *model.AccountSelectionDecision, group string) bool {
	reservation, ok := p.circuitBreaker.AcquireLease(decision.SelectedAccount.ID, group)
	decision.Reservation = reservation
	return ok
}

func (p *AccountPool) reserveDirectDecision(decision *model.AccountSelectionDecision, modelID string, quotas map[string]model.AccountQuotaSnapshot) bool {
	if !p.passDirectModelRouting(decision.SelectedAccount, modelID, quotas) {
		return false
	}
	routingID, _ := accountRoutingModelID(snapshotForAccount(quotas, decision.SelectedAccount.ID), modelID, quotas)
	return p.reserveDecision(decision, ResolveQuotaFamily(routingID))
}

// RelayAttempt freezes scope and quota evidence before I/O. Complete is idempotent,
// including concurrent retry/terminal cleanup, and never consults a newer snapshot.
type RelayAttempt struct {
	once                                  sync.Once
	mu                                    sync.Mutex
	pool                                  *AccountPool
	accountID, modelID, group, quotaScope string
	version                               int64
	breakerGeneration                     uint64
	skipBreakerFailure                    bool
	softBypassStart                       time.Time
	cooldown                              time.Duration
	transientCooldown                     time.Duration
	retryAfter                            time.Duration
	cooldownDeadline                      time.Time
	quotaExhausted                        bool
}

func (p *AccountPool) BeginRelayAttempt(accountID, modelID string, reservation ...*model.RelayReservation) *RelayAttempt {
	// 每次上游尝试前读一次目标账号的快照即可；若快照无精确命中且可能发生跨套餐同义映射时才按需查询池快照。
	snap := p.getQuotaSnapshot(accountID)
	normID := model.NormalizeModelID(modelID)
	if _, exact := matchedRoutingModelID(&snap, normID, true); exact {
		if routingID, valid := accountRoutingModelID(&snap, modelID); valid {
			modelID = routingID
		}
	} else if routingID, valid := accountRoutingModelID(&snap, modelID); valid && !strings.EqualFold(routingID, normID) {
		modelID = routingID
	} else if p != nil && normID != "" && !isFamilyLevelModelID(normID) {
		if routingID, valid := accountRoutingModelID(&snap, modelID, p.getQuotas()); valid {
			modelID = routingID
		}
	}
	configured := time.Duration(p.getRelayConfig().RateLimitCooldownSeconds) * time.Second
	if configured <= 0 {
		configured = time.Minute
	}
	scope := ResolveQuotaScope(&snap, modelID)
	cooldown, deadline := smartCooldown(&snap, scope, configured)
	a := &RelayAttempt{pool: p, accountID: accountID, modelID: modelID,
		group: ResolveQuotaFamily(modelID), quotaScope: scope, version: snap.FetchedAt,
		cooldown: cooldown, cooldownDeadline: deadline}
	// Healthy quotas retain the smart short backoff; low/unknown quotas retain
	// the configured fallback, without a reset-length wait for ambiguous 429s.
	a.transientCooldown = min(a.cooldown, configured)
	var token *model.RelayReservation
	if len(reservation) > 0 {
		token = reservation[0]
	} else {
		// Compatibility callers without a reservation cannot own an existing probe.
		token = p.circuitBreaker.closedReservation(accountID, a.group)
	}
	if token != nil && token.AccountID == accountID && token.SchedulingGroup == a.group {
		a.breakerGeneration = token.Generation
	}
	buckets := FamilyFiveHourQuotas(&snap, scope)
	if weekly := FamilyWeeklyQuota(&snap, scope); weekly != nil {
		buckets = append(buckets, *weekly)
	}
	for _, q := range buckets {
		if !q.Disabled && isFiniteFraction(q.RemainingFraction) && (q.IsExhausted || q.RemainingFraction <= 0) {
			a.quotaExhausted = true
		}
	}
	return a
}

// SetRetryAfter 记录上游返回的显式短时限流退避时长，供 rate_limited 场景细粒度控制冷却窗口。
func (a *RelayAttempt) SetRetryAfter(d time.Duration) {
	if a != nil && d > 0 {
		a.retryAfter = d
	}
}

// SetSkipBreakerFailure 标记同一网关请求对同一账号重复原地重试失败时不再累加断路器失败计数。
func (a *RelayAttempt) SetSkipBreakerFailure(skip bool) {
	if a != nil {
		a.mu.Lock()
		a.skipBreakerFailure = skip
		a.mu.Unlock()
	}
}

// SetSoftBypassStart 标记本次尝试来自软熔断兜底放行，真实成功时可主动将断路器治愈为 CLOSED。
func (a *RelayAttempt) SetSoftBypassStart(startedAt time.Time) {
	if a != nil {
		a.mu.Lock()
		a.softBypassStart = startedAt
		a.mu.Unlock()
	}
}

// ConfirmStreamProgress 在 HTTP 200 流式请求收到首个有效分片时提前将半开探针转正闭合，避免长流阻塞并发。
func (a *RelayAttempt) ConfirmStreamProgress() {
	if a == nil || a.pool == nil || a.accountID == "" {
		return
	}
	a.mu.Lock()
	gen := a.breakerGeneration
	softStart := a.softBypassStart
	a.mu.Unlock()

	if gen != 0 {
		if nextGen, ok := a.pool.circuitBreaker.ConfirmHalfOpenStream(a.accountID, a.group, gen); ok {
			a.mu.Lock()
			a.breakerGeneration = nextGen
			a.mu.Unlock()
			return
		}
	}
	if !softStart.IsZero() {
		a.pool.circuitBreaker.RecordSoftBypassSuccess(a.accountID, a.group, softStart)
	}
}

// Cancel releases an unused reservation without fabricating an upstream result.
func (a *RelayAttempt) Cancel() {
	if a == nil {
		return
	}
	a.once.Do(func() {
		a.mu.Lock()
		gen := a.breakerGeneration
		a.mu.Unlock()
		a.pool.circuitBreaker.ReleaseLease(a.accountID, a.group, gen)
	})
}

func (a *RelayAttempt) Complete(result *model.RelayResult) {
	if a == nil || result == nil || a.accountID == "" {
		return
	}
	a.once.Do(func() {
		p := a.pool
		a.mu.Lock()
		gen := a.breakerGeneration
		skipBreaker := a.skipBreakerFailure
		softStart := a.softBypassStart
		a.mu.Unlock()

		if result.StatusCode == 499 || IsNonAccountFailureKind(result.FailureKind) {
			p.circuitBreaker.ReleaseLease(a.accountID, a.group, gen)
			return
		}
		transportFailure := result.FailureKind == "upstream_transport"
		p.telemetryTracker.RecordObservation(a.accountID, result.DurationMs, result.IsSuccess && !transportFailure, a.group)
		if transportFailure {
			// No upstream HTTP response exists: trip the breaker, never infer any denial scope.
			if consecutive := p.telemetryTracker.RecordFailureSignal(a.accountID, "transport"); consecutive >= proxyRiskConsecutiveTransportThreshold {
				log.Printf("[AccountPool] 账号 %s 连续发生 %d 次上游传输故障，建议检查专属出站代理节点连通性与 TLS 状态", a.accountID, consecutive)
			}
			if !skipBreaker {
				p.circuitBreaker.RecordFailure(a.accountID, a.group, 502, gen)
			}
			p.circuitBreaker.ReleaseLease(a.accountID, a.group, gen)
			p.ScheduleRuntimeStateSave()
			return
		}
		if result.IsSuccess {
			p.circuitBreaker.RecordSuccess(a.accountID, a.group, gen)
			if !softStart.IsZero() {
				p.circuitBreaker.RecordSoftBypassSuccess(a.accountID, a.group, softStart)
			}
			return
		}
		if result.StatusCode == 401 || (result.StatusCode == 403 && result.FailureKind != "location_unsupported") || result.FailureKind == "account_unavailable" {
			p.telemetryTracker.RecordFailureSignal(a.accountID, "auth")
		}
		if result.FailureKind == "account_unavailable" {
			p.cooldownTracker.RecordForbidden(a.accountID, "", 30*time.Minute)
		} else if result.StatusCode == 429 {
			if result.FailureKind == "quota_exhausted" || a.quotaExhausted {
				if !a.cooldownDeadline.IsZero() {
					p.cooldownTracker.record429Until(a.accountID, "quota/"+a.quotaScope, a.cooldownDeadline, a.version)
				} else {
					p.cooldownTracker.Record429(a.accountID, "quota/"+a.quotaScope, a.cooldown, a.version)
				}
			} else {
				// 短时限流（rate_limited 或未明示的 RESOURCE_EXHAUSTED/429）仅标记模型族短冷却，不写入配额版本锁。
				cooldown := a.transientCooldown
				if result.FailureKind == "rate_limited" && a.retryAfter > 0 {
					cooldown = min(a.retryAfter, 5*time.Minute)
				}
				p.cooldownTracker.MarkCooldown(a.accountID, cooldown, a.group)
			}
		} else if result.FailureKind == "location_unsupported" {
			p.MarkCooldown(a.accountID, max(a.transientCooldown, time.Minute))
		} else if result.FailureKind == "model_unsupported" {
			p.cooldownTracker.RecordForbidden(a.accountID, modelCooldownScope(a.modelID), 15*time.Minute)
		} else if result.StatusCode == 403 {
			p.cooldownTracker.RecordForbidden(a.accountID, modelCooldownScope(a.modelID), 30*time.Minute)
		}
		if !skipBreaker {
			p.circuitBreaker.RecordAttemptFailure(a.accountID, a.group, result.StatusCode, result.FailureKind, gen)
		}
		p.circuitBreaker.ReleaseLease(a.accountID, a.group, gen)
		p.ScheduleRuntimeStateSave()
	})
}
