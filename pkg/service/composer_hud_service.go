package service

import (
	"slices"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const maxHUDL1SessionCacheEntries = 64

type hudGatewayQueryCacheEntry struct {
	activityVer uint64
	pricingRev  string
	identityRev uint64
	agg         hudSessionAggregates
	list        []model.ActivityLog
	stepsCount  int
}

// composerHUDCoordinator 收口 CDP 状态广播、自动注入唤醒、HUD 推送节流及本地步骤观测状态。
type composerHUDCoordinator struct {
	autoWakeCh chan struct{}

	statusMu     sync.Mutex
	lastStatuses []model.HostCDPStatus
	hasStatuses  bool

	pushCh chan string

	inFlightMu    sync.Mutex
	inFlightCache map[string]hudInFlightPushState

	l1CacheMu    sync.Mutex
	l1QueryCache map[string]hudGatewayQueryCacheEntry

	localStepMu        sync.Mutex
	localStepCache     localStepCandidateCache
	observedHostStates map[model.HostType]model.ClientIntegrationState
	hostRestoredAtMs   map[model.HostType]int64

	optimizeMu       sync.Mutex
	optimizeInFlight int
	optimizeLastAt   map[string]time.Time
	optimizeCooldown time.Duration
}

func (h *composerHUDCoordinator) loadL1SessionCache(convID string, activityVer uint64, pricingRev string, identityRev uint64) (hudSessionAggregates, []model.ActivityLog, int, bool) {
	h.l1CacheMu.Lock()
	defer h.l1CacheMu.Unlock()
	if h.l1QueryCache == nil {
		return hudSessionAggregates{}, nil, 0, false
	}
	entry, ok := h.l1QueryCache[convID]
	if !ok || entry.activityVer != activityVer || entry.pricingRev != pricingRev || entry.identityRev != identityRev {
		return hudSessionAggregates{}, nil, 0, false
	}
	return entry.agg, slices.Clone(entry.list), entry.stepsCount, true
}

func (h *composerHUDCoordinator) storeL1SessionCache(convID string, activityVer uint64, pricingRev string, identityRev uint64, agg hudSessionAggregates, list []model.ActivityLog, stepsCount int) {
	h.l1CacheMu.Lock()
	defer h.l1CacheMu.Unlock()
	if h.l1QueryCache == nil {
		h.l1QueryCache = make(map[string]hudGatewayQueryCacheEntry, 16)
	} else if _, exists := h.l1QueryCache[convID]; !exists && len(h.l1QueryCache) >= maxHUDL1SessionCacheEntries {
		clear(h.l1QueryCache)
	}
	h.l1QueryCache[convID] = hudGatewayQueryCacheEntry{
		activityVer: activityVer,
		pricingRev:  pricingRev,
		identityRev: identityRev,
		agg:         agg,
		list:        slices.Clone(list),
		stepsCount:  stepsCount,
	}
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
