package service

import (
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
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

func (s *StudioService) recordObservedHostStatuses(hosts []model.HostDetailedStatus) {
	if s == nil || len(hosts) == 0 {
		return
	}
	nowMs := time.Now().UnixMilli()
	becameDirect := false
	stateChanged := false

	s.hud.localStepMu.Lock()
	if s.hud.observedHostStates == nil {
		s.hud.observedHostStates = make(map[model.HostType]model.ClientIntegrationState, 4)
	}
	if s.hud.hostRestoredAtMs == nil {
		s.hud.hostRestoredAtMs = make(map[model.HostType]int64, 4)
	}
	for _, item := range hosts {
		norm := normalizeObservedHostType(item.Type)
		if norm == "" {
			continue
		}
		prev, hadPrev := s.hud.observedHostStates[norm]
		s.hud.observedHostStates[norm] = item.IntegrationState
		if hadPrev && prev != item.IntegrationState {
			stateChanged = true
		}
		if hadPrev && prev == model.IntegrationManaged && item.IntegrationState != model.IntegrationManaged {
			s.hud.hostRestoredAtMs[norm] = nowMs
			becameDirect = true
		} else if hadPrev && prev != model.IntegrationManaged && item.IntegrationState == model.IntegrationManaged {
			delete(s.hud.hostRestoredAtMs, norm)
		}
	}
	if becameDirect {
		s.hud.localStepCache = localStepCandidateCache{}
	}
	s.hud.localStepMu.Unlock()

	if becameDirect && s.proxyServer != nil && s.proxyServer.GetInFlightRegistry() != nil {
		s.proxyServer.GetInFlightRegistry().BroadcastActiveSessions()
	}
	if stateChanged {
		s.enqueueHUDPush("")
	}
}

func (s *StudioService) markHostIntegrationState(hostType model.HostType, state model.ClientIntegrationState) {
	if s == nil {
		return
	}
	norm := normalizeObservedHostType(hostType)
	if norm == "" {
		return
	}
	nowMs := time.Now().UnixMilli()

	s.hud.localStepMu.Lock()
	if s.hud.observedHostStates == nil {
		s.hud.observedHostStates = make(map[model.HostType]model.ClientIntegrationState, 4)
	}
	if s.hud.hostRestoredAtMs == nil {
		s.hud.hostRestoredAtMs = make(map[model.HostType]int64, 4)
	}
	s.hud.observedHostStates[norm] = state
	if state != model.IntegrationManaged {
		s.hud.hostRestoredAtMs[norm] = nowMs
	} else {
		delete(s.hud.hostRestoredAtMs, norm)
	}
	s.hud.localStepCache = localStepCandidateCache{}
	s.hud.localStepMu.Unlock()

	if state != model.IntegrationManaged && s.proxyServer != nil && s.proxyServer.GetInFlightRegistry() != nil {
		s.proxyServer.GetInFlightRegistry().BroadcastActiveSessions()
	}
	s.enqueueHUDPush("")
}

func (s *StudioService) isObservedHostDisconnectedOrDirect(sourceHost string, turnTimestamp int64) bool {
	if s == nil {
		return false
	}
	norm := normalizeObservedHostType(model.HostType(sourceHost))
	if norm == "" {
		return false
	}

	s.hud.localStepMu.Lock()
	defer s.hud.localStepMu.Unlock()
	if restoredAt := s.hud.hostRestoredAtMs[norm]; restoredAt > 0 && turnTimestamp <= restoredAt {
		return true
	}
	if state, known := s.hud.observedHostStates[norm]; known && state != model.IntegrationManaged {
		return true
	}
	return false
}

func (s *StudioService) invalidateLocalStepCandidates() {
	if s == nil {
		return
	}
	s.hud.localStepMu.Lock()
	s.hud.localStepCache = localStepCandidateCache{}
	s.hud.localStepMu.Unlock()
}
