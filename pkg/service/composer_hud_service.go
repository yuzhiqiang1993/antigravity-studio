package service

import (
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// composerHUDCoordinator 收口 CDP 状态广播、自动注入唤醒、HUD 推送节流及本地步骤观测状态。
type composerHUDCoordinator struct {
	autoWakeCh chan struct{}

	statusMu     sync.Mutex
	lastStatuses []model.HostCDPStatus
	hasStatuses  bool

	pushCh chan string

	inFlightMu    sync.Mutex
	inFlightCache map[string]hudInFlightPushState

	localStepMu        sync.Mutex
	localStepCache     localStepCandidateCache
	observedHostStates map[model.HostType]model.ClientIntegrationState
	hostRestoredAtMs   map[model.HostType]int64

	optimizeMu       sync.Mutex
	optimizeInFlight int
	optimizeLastAt   map[string]time.Time
	optimizeCooldown time.Duration
}

func (h *composerHUDCoordinator) ensureChannels() {
	if h.autoWakeCh == nil {
		h.autoWakeCh = make(chan struct{}, 1)
	}
	if h.pushCh == nil {
		h.pushCh = make(chan string, 16)
	}
}

func (h *composerHUDCoordinator) wakeAutoInject() {
	if h.autoWakeCh == nil {
		return
	}
	select {
	case h.autoWakeCh <- struct{}{}:
	default:
	}
}
