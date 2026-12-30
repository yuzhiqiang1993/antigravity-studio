package hud

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const (
	maxHUDL1SessionCacheEntries  = 64
	hudStreamingDBThrottleMs     = 1500
	hudSubagentDiskThrottleMs    = 1500
	hudSubagentDiskThrottleFiles = 8
)

// retainBoundedCache 保证缓存已初始化。新键在达到上限时先清空再写入；已有键只覆盖，不触发清空。
func retainBoundedCache[V hudWorkingWindow | hudGatewayQueryCacheEntry | hudSubagentActivityCacheEntry | hudStreamingDBThrottleEntry | hudSubagentDiskCacheEntry | hudPushDedupEntry](cache map[string]V, key string, limit int) map[string]V {
	if cache == nil {
		return make(map[string]V, 16)
	}
	if _, exists := cache[key]; !exists && len(cache) >= limit {
		clear(cache)
	}
	return cache
}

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

type hudGatewayQueryFlight struct {
	activityVer uint64
	pricingRev  string
	identityRev uint64
	done        chan struct{}
	agg         hudSessionAggregates
	list        []model.ActivityLog
	stepsCount  int
	ok          bool
}

type hudSubagentActFlight struct {
	activityVer uint64
	done        chan struct{}
	rows        []store.SubagentActivityRow
	ok          bool
}

type hudSubagentDiskCacheEntry struct {
	stamp       string
	quickStamp  string
	checkedAtMs int64
	parsed      []session.SubagentDiskEntry
}

// Coordinator 收口 CDP 状态广播、自动注入唤醒、HUD 推送节流及本地步骤观测状态。
type Coordinator struct {
	autoWakeCh chan struct{}

	statusMu     sync.Mutex
	lastStatuses []model.HostCDPStatus
	hasStatuses  bool

	pushCh chan string

	inFlightMu    sync.Mutex
	inFlightCache map[string]hudInFlightPushState

	pushDedupMu    sync.Mutex
	pushDedupCache map[string]hudPushDedupEntry

	poolCacheMu      sync.Mutex
	poolSummaryCache hudPoolSummaryCache

	l1CacheMu          sync.Mutex
	l1QueryCache       map[string]hudGatewayQueryCacheEntry
	l1QueryFlights     map[string]*hudGatewayQueryFlight
	subagentActCache   map[string]hudSubagentActivityCacheEntry
	subagentActFlights map[string]*hudSubagentActFlight
	subagentDiskCache  map[string]hudSubagentDiskCacheEntry
	streamingDBCache   map[string]hudStreamingDBThrottleEntry
	workingWindows     map[string]hudWorkingWindow

	localStepMu        sync.Mutex
	localStepCache     localStepCandidateCache
	observedHostStates map[model.HostType]model.ClientIntegrationState
	hostRestoredAtMs   map[model.HostType]int64

	localWatchMu     sync.Mutex
	localWatchCancel map[string]context.CancelFunc
	localWatchSeq    map[string]uint64
	localWatchNext   uint64

	directQuotaMu       sync.Mutex
	directConvTurnCount map[string]int
	directQuotaLastAt   map[string]time.Time
	directQuotaHook     func(accountID string, since time.Time)
}

// 只记录最近一次同模型、同配置的工作窗口，其余数据始终使用当前快照。
type hudWorkingWindow struct {
	modelIDs       []string
	configRevision int64
	observed       time.Time
	limit          int64
	physical       int64
	threshold      int64
	kind           string
}

func (h *Coordinator) reconcileWorkingWindow(convID string, ctx *model.ComposerHUDContextMetrics, configRevision int64, started time.Time, extraModelIDs ...string) {
	if h == nil || ctx == nil {
		return
	}
	curModelIDs := compactHUDModelIDs(append([]string{ctx.ModelID}, extraModelIDs...)...)
	if len(curModelIDs) == 0 {
		return
	}
	h.l1CacheMu.Lock()
	defer h.l1CacheMu.Unlock()
	prev := h.workingWindows[convID]
	if prev.observed.After(started) {
		return
	}
	sameModel := sameHUDWindowModelSet(prev.modelIDs, curModelIDs)
	reportsPhysical := ctx.LimitKind == "host_reported" && ctx.LimitTokens == prev.physical && prev.limit < prev.physical
	fitsCapacity := ctx.PhysicalContextLimit <= 0 || prev.limit <= ctx.PhysicalContextLimit
	if (ctx.LimitTokens == 0 || reportsPhysical) && prev.limit > 0 && prev.configRevision == configRevision && sameModel && fitsCapacity {
		ctx.LimitTokens, ctx.CompressionThreshold, ctx.LimitKind = prev.limit, prev.threshold, prev.kind
		if ctx.PhysicalContextLimit <= 0 {
			ctx.PhysicalContextLimit = prev.physical
		}
		ctx.RemainingTokens, ctx.UsedPercent = computeHUDContextPercent(ctx.UsedTokens, ctx.LimitTokens)
	}
	next := hudWorkingWindow{modelIDs: curModelIDs, configRevision: configRevision, observed: started}
	if ctx.LimitKind == requestctx.LimitKindOfficialCompression || ctx.LimitKind == "host_reported" {
		next.limit, next.physical, next.threshold, next.kind = ctx.LimitTokens, ctx.PhysicalContextLimit, ctx.CompressionThreshold, ctx.LimitKind
	}
	h.workingWindows = retainBoundedCache(h.workingWindows, convID, maxHUDL1SessionCacheEntries)
	h.workingWindows[convID] = next
}

func (h *Coordinator) loadOrRunL1SessionQuery(
	ctx context.Context,
	convID string,
	activityVer uint64,
	pricingRev string,
	identityRev uint64,
	queryFn func() (hudSessionAggregates, []model.ActivityLog, int, bool),
) (hudSessionAggregates, []model.ActivityLog, int) {
	if h == nil {
		agg, list, steps, _ := queryFn()
		return agg, list, steps
	}
	for {
		h.l1CacheMu.Lock()
		if h.l1QueryCache != nil {
			if entry, ok := h.l1QueryCache[convID]; ok &&
				entry.activityVer == activityVer && entry.pricingRev == pricingRev && entry.identityRev == identityRev {
				h.l1CacheMu.Unlock()
				return entry.agg, slices.Clone(entry.list), entry.stepsCount
			}
		}
		if f := h.l1QueryFlights[convID]; f != nil &&
			f.activityVer == activityVer && f.pricingRev == pricingRev && f.identityRev == identityRev {
			h.l1CacheMu.Unlock()
			select {
			case <-f.done:
				if f.ok {
					return f.agg, slices.Clone(f.list), f.stepsCount
				}
				if ctx.Err() != nil {
					return hudSessionAggregates{}, nil, 0
				}
				continue
			case <-ctx.Done():
				return hudSessionAggregates{}, nil, 0
			}
		}
		if h.l1QueryFlights == nil {
			h.l1QueryFlights = make(map[string]*hudGatewayQueryFlight, 8)
		}
		f := &hudGatewayQueryFlight{
			activityVer: activityVer,
			pricingRev:  pricingRev,
			identityRev: identityRev,
			done:        make(chan struct{}),
		}
		h.l1QueryFlights[convID] = f
		h.l1CacheMu.Unlock()

		var (
			agg       hudSessionAggregates
			list      []model.ActivityLog
			steps     int
			cacheable bool
		)
		func() {
			defer func() {
				h.l1CacheMu.Lock()
				if cacheable && ctx.Err() == nil {
					f.agg, f.list, f.stepsCount, f.ok = agg, slices.Clone(list), steps, true
					h.l1QueryCache = retainBoundedCache(h.l1QueryCache, convID, maxHUDL1SessionCacheEntries)
					h.l1QueryCache[convID] = hudGatewayQueryCacheEntry{
						activityVer: activityVer,
						pricingRev:  pricingRev,
						identityRev: identityRev,
						agg:         agg,
						list:        slices.Clone(list),
						stepsCount:  steps,
					}
				}
				if h.l1QueryFlights[convID] == f {
					delete(h.l1QueryFlights, convID)
				}
				h.l1CacheMu.Unlock()
				close(f.done)
			}()
			agg, list, steps, cacheable = queryFn()
		}()
		return agg, list, steps
	}
}

func (h *Coordinator) loadOrRunSubagentActivityQuery(
	ctx context.Context,
	convID string,
	activityVer uint64,
	queryFn func() ([]store.SubagentActivityRow, error),
) ([]store.SubagentActivityRow, error) {
	if h == nil {
		return queryFn()
	}
	for {
		h.l1CacheMu.Lock()
		if h.subagentActCache != nil {
			if entry, ok := h.subagentActCache[convID]; ok && entry.activityVer == activityVer {
				h.l1CacheMu.Unlock()
				return entry.rows, nil
			}
		}
		if f := h.subagentActFlights[convID]; f != nil && f.activityVer == activityVer {
			h.l1CacheMu.Unlock()
			select {
			case <-f.done:
				if f.ok {
					return f.rows, nil
				}
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		if h.subagentActFlights == nil {
			h.subagentActFlights = make(map[string]*hudSubagentActFlight, 8)
		}
		f := &hudSubagentActFlight{activityVer: activityVer, done: make(chan struct{})}
		h.subagentActFlights[convID] = f
		h.l1CacheMu.Unlock()

		var (
			rows []store.SubagentActivityRow
			err  error
		)
		func() {
			defer func() {
				h.l1CacheMu.Lock()
				if err == nil && ctx.Err() == nil {
					cloned := slices.Clone(rows)
					f.rows, f.ok = cloned, true
					h.subagentActCache = retainBoundedCache(h.subagentActCache, convID, maxHUDL1SessionCacheEntries)
					h.subagentActCache[convID] = hudSubagentActivityCacheEntry{
						activityVer: activityVer,
						rows:        cloned,
					}
				}
				if h.subagentActFlights[convID] == f {
					delete(h.subagentActFlights, convID)
				}
				h.l1CacheMu.Unlock()
				close(f.done)
			}()
			rows, err = queryFn()
		}()
		return rows, err
	}
}

func (h *Coordinator) loadStreamingDBCache(convID string, nowMs int64) (session.SessionDBHUDDetail, bool, bool) {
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

func (h *Coordinator) storeStreamingDBCache(convID string, nowMs int64, detail session.SessionDBHUDDetail, ok bool) {
	h.l1CacheMu.Lock()
	defer h.l1CacheMu.Unlock()
	h.streamingDBCache = retainBoundedCache(h.streamingDBCache, convID, maxHUDL1SessionCacheEntries)
	h.streamingDBCache[convID] = hudStreamingDBThrottleEntry{
		fetchedAtMs: nowMs,
		detail:      detail,
		ok:          ok,
	}
}

func (h *Coordinator) loadSubagentDiskCacheFresh(convID, quickStamp string, nowMs int64) ([]session.SubagentDiskEntry, bool) {
	h.l1CacheMu.Lock()
	defer h.l1CacheMu.Unlock()
	if h.subagentDiskCache == nil {
		return nil, false
	}
	entry, ok := h.subagentDiskCache[convID]
	if !ok || len(entry.parsed) < hudSubagentDiskThrottleFiles || entry.quickStamp != quickStamp || nowMs-entry.checkedAtMs > hudSubagentDiskThrottleMs {
		return nil, false
	}
	return entry.parsed, true
}

func (h *Coordinator) loadSubagentDiskCache(convID, stamp, quickStamp string, nowMs int64) ([]session.SubagentDiskEntry, bool) {
	h.l1CacheMu.Lock()
	defer h.l1CacheMu.Unlock()
	if h.subagentDiskCache == nil {
		return nil, false
	}
	entry, ok := h.subagentDiskCache[convID]
	if !ok || entry.stamp != stamp {
		return nil, false
	}
	entry.quickStamp = quickStamp
	entry.checkedAtMs = nowMs
	h.subagentDiskCache[convID] = entry
	return entry.parsed, true
}

func (h *Coordinator) storeSubagentDiskCache(convID, stamp, quickStamp string, nowMs int64, parsed []session.SubagentDiskEntry) {
	h.l1CacheMu.Lock()
	defer h.l1CacheMu.Unlock()
	h.subagentDiskCache = retainBoundedCache(h.subagentDiskCache, convID, maxHUDL1SessionCacheEntries)
	h.subagentDiskCache[convID] = hudSubagentDiskCacheEntry{
		stamp:       stamp,
		quickStamp:  quickStamp,
		checkedAtMs: nowMs,
		parsed:      slices.Clone(parsed),
	}
}

func (h *Coordinator) EnsureChannels() {
	if h.autoWakeCh == nil {
		h.autoWakeCh = make(chan struct{}, 1)
	}
	if h.pushCh == nil {
		h.pushCh = make(chan string, 16)
	}
}

func (h *Coordinator) WakeAutoInject() {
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

func (h *Coordinator) shouldTriggerDirectQuotaRefresh(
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

// NewCoordinator 创建 Composer HUD 内部状态协调器。
func NewCoordinator() *Coordinator {
	return &Coordinator{
		autoWakeCh: make(chan struct{}, 1),
		pushCh:     make(chan string, 16),
	}
}

// AutoWakeCh 返回自动注入唤醒信号只读通道。
func (h *Coordinator) AutoWakeCh() <-chan struct{} {
	if h == nil {
		return nil
	}
	return h.autoWakeCh
}

// PushCh 返回即时 HUD 推送会话 ID 通道。
func (h *Coordinator) PushCh() chan string {
	if h == nil {
		return nil
	}
	return h.pushCh
}

// ShouldPublishCDPStatuses 记录并去重最近一次广播的宿主 CDP 状态；需要广播时返回 true。
func (h *Coordinator) ShouldPublishCDPStatuses(statuses []model.HostCDPStatus, force bool) bool {
	if h == nil {
		return false
	}
	cloned := slices.Clone(statuses)
	h.statusMu.Lock()
	unchanged := !force && h.hasStatuses && slices.Equal(h.lastStatuses, cloned)
	if !unchanged {
		h.lastStatuses = cloned
		h.hasStatuses = true
	}
	h.statusMu.Unlock()
	return !unchanged
}

// ClearObservedHostStateForTest 清理指定宿主的已观测直连状态，仅用于单测。
func (h *Coordinator) ClearObservedHostStateForTest(hostType model.HostType) {
	if h == nil {
		return
	}
	h.localStepMu.Lock()
	delete(h.observedHostStates, hostType)
	h.localStepMu.Unlock()
}

// SetDirectQuotaHookForTest 注入直连配额异步刷新观测钩子，仅用于单测。
func (h *Coordinator) SetDirectQuotaHookForTest(hook func(accountID string, since time.Time)) {
	if h == nil {
		return
	}
	h.directQuotaMu.Lock()
	h.directQuotaHook = hook
	h.directQuotaMu.Unlock()
}
