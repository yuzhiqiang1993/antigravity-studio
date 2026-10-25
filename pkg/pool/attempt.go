package pool

import (
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ResolveQuotaScope resolves the consumed pool, not the model family or scheduling group.
func ResolveQuotaScope(snap *model.AccountQuotaSnapshot, modelID string) string {
	routingID, _ := accountRoutingModelID(snap, modelID)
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

func passModelCooldown(accountID string, snap *model.AccountQuotaSnapshot, modelID string, tracker *CooldownTracker) bool {
	if tracker == nil {
		return true
	}
	id := model.NormalizeModelID(modelID)
	if tracker.IsCoolingDown(accountID, modelCooldownScope(id)) {
		return false
	}
	if snap != nil {
		for _, q := range snap.Models {
			if modelQuotaMatches(q, id) && (tracker.IsCoolingDown(accountID, modelCooldownScope(q.ID)) ||
				(q.RuntimeModelID != "" && tracker.IsCoolingDown(accountID, modelCooldownScope(q.RuntimeModelID)))) {
				return false
			}
		}
	}
	return true
}

func passScopedRouting(acc model.AccountInfo, snap *model.AccountQuotaSnapshot, modelID string, tracker *CooldownTracker, breaker *AccountCircuitBreaker) bool {
	routingID, valid := accountRoutingModelID(snap, modelID)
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
	if tracker.IsCoolingDown(acc.ID, "quota/"+ResolveQuotaScope(snap, modelID)) || !passModelCooldown(acc.ID, snap, modelID, tracker) {
		return false
	}
	// A group-only dashboard cannot promise a particular permitted variant.
	if group == model.QuotaGroupGeminiArgon && model.NormalizeModelID(modelID) == group {
		for _, variant := range []string{"gemini-4-argon-high", "gemini-4-argon-medium", "gemini-4-argon-low"} {
			if tracker.IsCoolingDown(acc.ID, modelCooldownScope(variant)) {
				return false
			}
		}
	}
	return true
}

// AcquireRetryLease rechecks the same account before an in-place retry. A retry
// is not allowed to bypass cooldown, refreshed permissions or the half-open lease.
func (p *AccountPool) AcquireRetryLease(accountID string, dCtx model.AccountDecisionContext) (*model.RelayReservation, bool) {
	if p.accountStore == nil {
		return nil, false
	}
	accounts := p.accountStore.GetAccounts()
	cfg := p.getRelayConfigForAccounts(accounts)
	quotas := p.getQuotas()
	p.cooldownTracker.CleanRecovered(quotas, effectiveCandidateMinPercent(cfg.CandidateMinPercent))
	if !cfg.Enabled || len(accounts) < 2 {
		for i := range accounts {
			if accounts[i].ID == accountID {
				decision := &model.AccountSelectionDecision{SelectedAccount: &accounts[i]}
				ok := p.reserveDirectDecision(decision, dCtx.ModelID)
				return decision.Reservation, ok
			}
		}
		return nil, false
	}
	strategy := p.activeStrategyForFallback(cfg)
	relaxed := strategy == model.StrategyStickySession || strategy == model.StrategyRoundRobin
	candidates := filterEligibleCandidates(accounts, quotas, dCtx, cfg, p.cooldownTracker, p.circuitBreaker, relaxed, strategy != model.StrategyResetFirst)
	for _, account := range candidates {
		if account.ID == accountID {
			routingID, valid := routingModelID(accounts, quotas, dCtx.ModelID)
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

func (p *AccountPool) reserveDirectDecision(decision *model.AccountSelectionDecision, modelID string) bool {
	if !p.passDirectModelRouting(decision.SelectedAccount, modelID) {
		return false
	}
	routingID, _ := accountRoutingModelID(snapshotForAccount(p.getQuotas(), decision.SelectedAccount.ID), modelID)
	group := ResolveQuotaFamily(routingID)
	if group != model.QuotaGroupGeminiArgon {
		// Legacy relay-disabled routing does not acquire a half-open probe.
		decision.Reservation = p.circuitBreaker.closedReservation(decision.SelectedAccount.ID, group)
		return true
	}
	return p.reserveDecision(decision, group)
}

// RelayAttempt freezes scope and quota evidence before I/O. Complete is idempotent,
// including concurrent retry/terminal cleanup, and never consults a newer snapshot.
type RelayAttempt struct {
	once                                  sync.Once
	pool                                  *AccountPool
	accountID, modelID, group, quotaScope string
	version                               int64
	breakerGeneration                     uint64
	cooldown                              time.Duration
	transientCooldown                     time.Duration
	quotaExhausted                        bool
}

func (p *AccountPool) BeginRelayAttempt(accountID, modelID string, reservation ...*model.RelayReservation) *RelayAttempt {
	snap := p.getQuotas()[accountID]
	if routingID, valid := accountRoutingModelID(&snap, modelID); valid {
		modelID = routingID
	}
	configured := time.Duration(p.getRelayConfig().RateLimitCooldownSeconds) * time.Second
	if configured <= 0 {
		configured = time.Minute
	}
	scope := ResolveQuotaScope(&snap, modelID)
	a := &RelayAttempt{pool: p, accountID: accountID, modelID: modelID,
		group: ResolveQuotaFamily(modelID), quotaScope: scope, version: snap.FetchedAt,
		cooldown: smartCooldown(&snap, scope, configured)}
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

// Cancel releases an unused reservation without fabricating an upstream result.
func (a *RelayAttempt) Cancel() {
	if a == nil {
		return
	}
	a.once.Do(func() { a.pool.circuitBreaker.ReleaseLease(a.accountID, a.group, a.breakerGeneration) })
}

func (a *RelayAttempt) Complete(result *model.RelayResult) {
	if a == nil || result == nil || a.accountID == "" {
		return
	}
	a.once.Do(func() {
		p := a.pool
		p.telemetryTracker.RecordObservation(a.accountID, result.DurationMs, result.IsSuccess, a.group)
		if result.IsSuccess {
			p.circuitBreaker.RecordSuccess(a.accountID, a.group, a.breakerGeneration)
			return
		}
		if result.FailureKind == "account_unavailable" {
			p.cooldownTracker.RecordForbidden(a.accountID, "", 30*time.Minute)
		} else if result.StatusCode == 429 {
			if result.FailureKind == "quota_exhausted" || a.quotaExhausted {
				p.cooldownTracker.Record429(a.accountID, "quota/"+a.quotaScope, a.cooldown, a.version)
			} else {
				// RESOURCE_EXHAUSTED/429 alone also describes transient rate limits.
				p.cooldownTracker.MarkCooldown(a.accountID, a.transientCooldown, a.group)
			}
		} else if result.StatusCode == 403 {
			p.cooldownTracker.RecordForbidden(a.accountID, modelCooldownScope(a.modelID), 30*time.Minute)
		}
		p.circuitBreaker.RecordFailure(a.accountID, a.group, result.StatusCode, a.breakerGeneration)
		p.circuitBreaker.ReleaseLease(a.accountID, a.group, a.breakerGeneration)
	})
}
