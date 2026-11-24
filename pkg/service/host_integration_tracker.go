package service

import (
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/cdp"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"strings"
)

func normalizeObservedHostType(hostType model.HostType) model.HostType {
	switch strings.ToLower(strings.TrimSpace(string(hostType))) {
	case string(model.HostTypeApp):
		return model.HostTypeApp
	case string(model.HostTypeIDE):
		return model.HostTypeIDE
	case string(model.HostTypeCLI):
		return model.HostTypeCLI
	case string(model.HostTypeExtension), string(model.HostTypeVSCode):
		return model.HostTypeExtension
	default:
		return ""
	}
}

func (h *composerHUDCoordinator) recordObservedHostStatuses(hosts []model.HostDetailedStatus, proxyServer *proxy.Server, cdpManager *cdp.CDPManager) {
	if h == nil || len(hosts) == 0 {
		return
	}
	nowMs := time.Now().UnixMilli()
	becameDirect := false
	stateChanged := false

	h.localStepMu.Lock()
	if h.observedHostStates == nil {
		h.observedHostStates = make(map[model.HostType]model.ClientIntegrationState, 4)
	}
	if h.hostRestoredAtMs == nil {
		h.hostRestoredAtMs = make(map[model.HostType]int64, 4)
	}
	for _, item := range hosts {
		norm := normalizeObservedHostType(item.Type)
		if norm == "" {
			continue
		}
		prev, hadPrev := h.observedHostStates[norm]
		h.observedHostStates[norm] = item.IntegrationState
		if hadPrev && prev != item.IntegrationState {
			stateChanged = true
		}
		if hadPrev && prev == model.IntegrationManaged && item.IntegrationState != model.IntegrationManaged {
			h.hostRestoredAtMs[norm] = nowMs
			becameDirect = true
		} else if hadPrev && prev != model.IntegrationManaged && item.IntegrationState == model.IntegrationManaged {
			delete(h.hostRestoredAtMs, norm)
		}
	}
	if becameDirect {
		h.localStepCache = localStepCandidateCache{}
	}
	h.localStepMu.Unlock()

	if becameDirect && proxyServer != nil && proxyServer.GetInFlightRegistry() != nil {
		proxyServer.GetInFlightRegistry().BroadcastActiveSessions()
	}
	if stateChanged {
		h.enqueuePush(cdpManager, "")
	}
}

func (h *composerHUDCoordinator) markHostIntegrationState(hostType model.HostType, state model.ClientIntegrationState, proxyServer *proxy.Server, cdpManager *cdp.CDPManager) {
	if h == nil {
		return
	}
	norm := normalizeObservedHostType(hostType)
	if norm == "" {
		return
	}
	nowMs := time.Now().UnixMilli()

	h.localStepMu.Lock()
	if h.observedHostStates == nil {
		h.observedHostStates = make(map[model.HostType]model.ClientIntegrationState, 4)
	}
	if h.hostRestoredAtMs == nil {
		h.hostRestoredAtMs = make(map[model.HostType]int64, 4)
	}
	h.observedHostStates[norm] = state
	if state != model.IntegrationManaged {
		h.hostRestoredAtMs[norm] = nowMs
	} else {
		delete(h.hostRestoredAtMs, norm)
	}
	h.localStepCache = localStepCandidateCache{}
	h.localStepMu.Unlock()

	if state != model.IntegrationManaged && proxyServer != nil && proxyServer.GetInFlightRegistry() != nil {
		proxyServer.GetInFlightRegistry().BroadcastActiveSessions()
	}
	h.enqueuePush(cdpManager, "")
}

func (h *composerHUDCoordinator) isObservedHostDisconnectedOrDirect(sourceHost string, turnTimestamp int64) bool {
	if h == nil {
		return false
	}
	norm := normalizeObservedHostType(model.HostType(sourceHost))
	if norm == "" {
		return false
	}

	h.localStepMu.Lock()
	defer h.localStepMu.Unlock()
	if restoredAt := h.hostRestoredAtMs[norm]; restoredAt > 0 && turnTimestamp <= restoredAt {
		return true
	}
	if state, known := h.observedHostStates[norm]; known && state != model.IntegrationManaged {
		return true
	}
	return false
}

func (h *composerHUDCoordinator) invalidateLocalStepCandidates() {
	if h == nil {
		return
	}
	h.localStepMu.Lock()
	h.localStepCache = localStepCandidateCache{}
	h.localStepMu.Unlock()
}
