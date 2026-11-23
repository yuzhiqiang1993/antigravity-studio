package service

import (
	"slices"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

const (
	maxHUDL1SessionCacheEntries = 64
	hudStreamingDBThrottleMs    = 1500
)

type hudGatewayQueryCacheEntry struct {
	activityVer uint64
	pricingRev  string
	identityRev uint64
	agg         hudSessionAggregates
	list        []model.ActivityLog
	stepsCount  int
}

type hudSubagentActivityCacheEntry struct {
	activityVer uint64
	rows        []store.SubagentActivityRow
}

type hudStreamingDBThrottleEntry struct {
	fetchedAtMs int64
	detail      session.SessionDBHUDDetail
	ok          bool
}

type hudSubagentDiskParsedEntry struct {
	cid            string
	role           string
	typeName       string
	modelID        string
	sourceKind     string
	diskModMs      int64
	spawnStepIndex int
	killed         bool
	finishedOnDisk bool
	swarmWorking   bool
	lastErrKind    string
}

type hudSubagentDiskCacheEntry struct {
	stamp  string
	parsed []hudSubagentDiskParsedEntry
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

	l1CacheMu          sync.Mutex
	l1QueryCache       map[string]hudGatewayQueryCacheEntry
	subagentActCache   map[string]hudSubagentActivityCacheEntry
	subagentDiskCache  map[string]hudSubagentDiskCacheEntry
	streamingDBCache   map[string]hudStreamingDBThrottleEntry

	localStepMu        sync.Mutex
	localStepCache     localStepCandidateCache
	observedHostStates map[model.HostType]model.ClientIntegrationState
	hostRestoredAtMs   map[model.HostType]int64

	optimizeMu       sync.Mutex
	optimizeInFlight int
	optimizeLastAt   map[string]time.Time
	optimizeCooldown time.Duration

	directQuotaMu       sync.Mutex
	directConvTurnCount map[string]int
	directQuotaLastAt   map[string]time.Time
	directQuotaHook     func(accountID string, since time.Time)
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

func (h *composerHUDCoordinator) loadSubagentActivityCache(convID string, activityVer uint64) ([]store.SubagentActivityRow, bool) {
	h.l1CacheMu.Lock()
	defer h.l1CacheMu.Unlock()
	if h.subagentActCache == nil {
		return nil, false
	}
	entry, ok := h.subagentActCache[convID]
	if !ok || entry.activityVer != activityVer {
		return nil, false
	}
	return entry.rows, true
}

func (h *composerHUDCoordinator) storeSubagentActivityCache(convID string, activityVer uint64, rows []store.SubagentActivityRow) {
	h.l1CacheMu.Lock()
	defer h.l1CacheMu.Unlock()
	if h.subagentActCache == nil {
		h.subagentActCache = make(map[string]hudSubagentActivityCacheEntry, 16)
	} else if _, exists := h.subagentActCache[convID]; !exists && len(h.subagentActCache) >= maxHUDL1SessionCacheEntries {
		clear(h.subagentActCache)
	}
	h.subagentActCache[convID] = hudSubagentActivityCacheEntry{
		activityVer: activityVer,
		rows:        slices.Clone(rows),
	}
}

func (h *composerHUDCoordinator) loadStreamingDBCache(convID string, nowMs int64) (session.SessionDBHUDDetail, bool, bool) {
	h.l1CacheMu.Lock()
	defer h.l1CacheMu.Unlock()
	if h.streamingDBCache == nil {
		return session.SessionDBHUDDetail{}, false, false
	}
	entry, ok := h.streamingDBCache[convID]
	if !ok || nowMs-entry.fetchedAtMs > hudStreamingDBThrottleMs {
		return session.SessionDBHUDDetail{}, false, false
	}
	return entry.detail, entry.ok, true
}

func (h *composerHUDCoordinator) storeStreamingDBCache(convID string, nowMs int64, detail session.SessionDBHUDDetail, ok bool) {
	h.l1CacheMu.Lock()
	defer h.l1CacheMu.Unlock()
	if h.streamingDBCache == nil {
		h.streamingDBCache = make(map[string]hudStreamingDBThrottleEntry, 16)
	} else if _, exists := h.streamingDBCache[convID]; !exists && len(h.streamingDBCache) >= maxHUDL1SessionCacheEntries {
		clear(h.streamingDBCache)
	}
	h.streamingDBCache[convID] = hudStreamingDBThrottleEntry{
		fetchedAtMs: nowMs,
		detail:      detail,
		ok:          ok,
	}
}

func (h *composerHUDCoordinator) loadSubagentDiskCache(convID, stamp string) ([]hudSubagentDiskParsedEntry, bool) {
	h.l1CacheMu.Lock()
	defer h.l1CacheMu.Unlock()
	if h.subagentDiskCache == nil {
		return nil, false
	}
	entry, ok := h.subagentDiskCache[convID]
	if !ok || entry.stamp != stamp {
		return nil, false
	}
	return entry.parsed, true
}

func (h *composerHUDCoordinator) storeSubagentDiskCache(convID, stamp string, parsed []hudSubagentDiskParsedEntry) {
	h.l1CacheMu.Lock()
	defer h.l1CacheMu.Unlock()
	if h.subagentDiskCache == nil {
		h.subagentDiskCache = make(map[string]hudSubagentDiskCacheEntry, 16)
	} else if _, exists := h.subagentDiskCache[convID]; !exists && len(h.subagentDiskCache) >= maxHUDL1SessionCacheEntries {
		clear(h.subagentDiskCache)
	}
	h.subagentDiskCache[convID] = hudSubagentDiskCacheEntry{
		stamp:  stamp,
		parsed: slices.Clone(parsed),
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

const (
	hudDirectQuotaRefreshCooldown = 60 * time.Second
	hudDirectMissingSnapCooldown  = 90 * time.Second
	hudMaxDirectQuotaTrackConvs   = 64
)

func (h *composerHUDCoordinator) shouldTriggerDirectQuotaRefresh(
	convID string,
	accountID string,
	completedTurns int,
	isStreaming bool,
	missingSnapshot bool,
	now time.Time,
) (bool, time.Time) {
	if accountID == "" {
		return false, time.Time{}
	}
	h.directQuotaMu.Lock()
	defer h.directQuotaMu.Unlock()

	newTurnCompleted := false
	if convID != "" && completedTurns > 0 && !isStreaming {
		if h.directConvTurnCount == nil {
			h.directConvTurnCount = make(map[string]int, 16)
		}
		prev, seen := h.directConvTurnCount[convID]
		if !seen {
			if len(h.directConvTurnCount) >= hudMaxDirectQuotaTrackConvs {
				clear(h.directConvTurnCount)
			}
			h.directConvTurnCount[convID] = completedTurns
		} else if completedTurns > prev {
			h.directConvTurnCount[convID] = completedTurns
			newTurnCompleted = true
		} else if completedTurns < prev {
			h.directConvTurnCount[convID] = completedTurns
		}
	}

	if !missingSnapshot && !newTurnCompleted {
		return false, time.Time{}
	}
	if h.directQuotaLastAt == nil {
		h.directQuotaLastAt = make(map[string]time.Time, 8)
	}
	cooldown := hudDirectQuotaRefreshCooldown
	if missingSnapshot && !newTurnCompleted {
		cooldown = hudDirectMissingSnapCooldown
	}
	if lastAt, ok := h.directQuotaLastAt[accountID]; ok && now.Sub(lastAt) < cooldown {
		return false, time.Time{}
	}
	h.directQuotaLastAt[accountID] = now
	return true, now.Add(-hudDirectQuotaRefreshCooldown)
}
