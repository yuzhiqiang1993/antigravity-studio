package proxy

import (
	"slices"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
)

func (p *officialPipeline) onRelayDecision(decision *model.AccountSelectionDecision) {
	p.reservation = decision.Reservation
	p.pendingDecision = decision
}

func (p *officialPipeline) waitAndSwitchRelayAccount(nextAccount *model.AccountInfo, nextRelayed bool) bool {
	if !waitRelayFailoverDelay(p.r.Context()) || p.r.Context().Err() != nil || !p.relayModeActive() {
		return false
	}
	p.finalAccount = nextAccount
	p.finalRelayed = nextRelayed
	p.tokenRefreshed = false
	p.prepareThoughtSignaturesForAccount()
	return true
}

func (p *officialPipeline) selectPoolRetry(failed *model.AccountInfo, modelScoped ...bool) *model.AccountSelectionDecision {
	s := p.server
	if p.relayDisabled || p.r.Context().Err() != nil || !p.relayModeActive() {
		return nil
	}

	retryContext := p.dCtx
	retryContext.ActiveHostIDs = s.resolveActiveHostIDs()
	retryContext.FailedAccountIDs = slices.Clone(p.failedAccountIDs)
	if len(modelScoped) > 0 && modelScoped[0] {
		retryContext.ModelScopedFailure = true
	}

	decision, err := s.accountPool.SelectNextAfterFailure(p.r.Context(), failed.ID, retryContext)
	if err != nil || decision == nil || decision.SelectedAccount == nil || decision.Strategy != p.requestStrategy ||
		p.r.Context().Err() != nil || !p.relayModeActive() || slices.Contains(p.failedAccountIDs, decision.SelectedAccount.ID) {
		if decision != nil {
			p.releaseReservation(decision.Reservation)
		}
		return nil
	}
	return decision
}

func (p *officialPipeline) selectRetryAccount(failed *model.AccountInfo, modelScoped ...bool) (*model.AccountInfo, bool) {
	if failed == nil || !p.isAiChat || !p.relayEnabled || p.r.Context().Err() != nil {
		return nil, false
	}
	if p.failoverSwitches >= maxOfficialFailoverSwitches {
		return nil, false
	}
	if !slices.Contains(p.failedAccountIDs, failed.ID) {
		p.failedAccountIDs = append(p.failedAccountIDs, failed.ID)
	}
	if decision := p.selectPoolRetry(failed, modelScoped...); decision != nil {
		p.onRelayDecision(decision)
		if p.finalAccount == nil || decision.SelectedAccount.ID != p.finalAccount.ID {
			p.failoverSwitches++
		}
		return decision.SelectedAccount, decision.IsRelayed
	}
	return nil, false
}

func (p *officialPipeline) syncAttemptAttribution() {
	s := p.server
	nextID, nextEmail := "", ""
	if p.finalAccount != nil {
		nextID, nextEmail = p.finalAccount.ID, p.finalAccount.Profile.Email
	}
	accountChanged := p.accountID != nextID || p.accountEmail != nextEmail
	if accountChanged {
		p.routingStrategy, p.decisionReason = "", ""
		p.finalRelayed = pool.IsRelayedAccount(p.finalAccount, p.hostAccount)
	}
	if p.pendingDecision != nil && p.pendingDecision.SelectedAccount != nil && p.pendingDecision.SelectedAccount.ID == nextID {
		p.routingStrategy = p.pendingDecision.Strategy
		p.decisionReason = p.pendingDecision.Reason
		p.finalRelayed = p.pendingDecision.IsRelayed
	}
	p.pendingDecision = nil
	p.accountID, p.accountEmail = nextID, nextEmail
	p.isRelayed = p.finalRelayed
	p.attribution.RoutingStrategy = p.routingStrategy
	p.attribution.DecisionReason = p.decisionReason
	p.attribution.IsRelayed = p.isRelayed
	p.publishAttribution()
	if accountChanged && p.isAiChat && s.inFlightRegistry != nil {
		badgeEmail := p.accountEmail
		if badgeEmail == "" {
			badgeEmail = p.attribution.HostAccountEmail
		}
		s.inFlightRegistry.SetQuotaBadge(p.reqID, s.resolveQuotaBadgeText(p.accountID, badgeEmail, p.modelID))
	}
}

func (p *officialPipeline) acquireInPlaceRetry() bool {
	s := p.server
	if p.r.Context().Err() != nil {
		return false
	}
	if p.relayDisabled || !p.isAiChat || p.finalAccount == nil || s.accountPool == nil {
		return true
	}
	if p.relayEnabled && !p.relayModeActive() {
		return false
	}
	retryContext := p.dCtx
	retryContext.ActiveHostIDs = s.resolveActiveHostIDs()
	retryContext.FailedAccountIDs = slices.DeleteFunc(slices.Clone(p.failedAccountIDs), func(id string) bool {
		return id == p.finalAccount.ID
	})
	var admitted bool
	p.reservation, admitted = s.accountPool.AcquireRetryLease(p.finalAccount.ID, retryContext)
	if p.r.Context().Err() != nil || (p.relayEnabled && !p.relayModeActive()) {
		p.releaseReservation(p.reservation)
		p.reservation = nil
		return false
	}
	return admitted
}
