package inflight

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// GetActiveSessions 获取所有活跃在途会话快照（含宿主本地执行步骤会话）
func (r *Registry) GetActiveSessions() []model.ActiveSessionNodeState {
	now := time.Now()
	r.mu.RLock()
	base := r.snapshotLocked(now)
	extFn := r.externalProvider
	r.mu.RUnlock()
	if extFn == nil {
		return base
	}
	return mergeExternalActiveSessions(base, extFn(now, base))
}

func mergeExternalActiveSessions(base, extra []model.ActiveSessionNodeState) []model.ActiveSessionNodeState {
	if len(extra) == 0 {
		return base
	}
	extraBySession := make(map[string]bool, len(extra))
	for i := range extra {
		if sid := strings.TrimSpace(extra[i].SessionID); sid != "" {
			extraBySession[sid] = true
		}
	}
	merged := make([]model.ActiveSessionNodeState, 0, len(base)+len(extra))
	for i := range base {
		// 若同一会话已由本地活跃步骤无缝接力，跳过刚退场的旧 HTTP 节点以防重影闪烁
		if base[i].IsRetiring && extraBySession[strings.TrimSpace(base[i].SessionID)] {
			continue
		}
		merged = append(merged, base[i])
	}
	merged = append(merged, extra...)
	sortActiveSessionNodeStates(merged)
	return merged
}

// GetSessionTimingMillis 返回指定在途请求的起始与完成毫秒时间戳，用于实时耗时计时。
func (r *Registry) GetSessionTimingMillis(requestID string) (startedAtMs, completedAtMs int64, ok bool) {
	if r == nil || requestID == "" {
		return 0, 0, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	entry, exists := r.sessions[requestID]
	if !exists || entry.startTime.IsZero() {
		return 0, 0, false
	}
	startedAtMs = entry.startTime.UnixMilli()
	if entry.isRetiring && !entry.completedAt.IsZero() {
		completedAtMs = entry.completedAt.UnixMilli()
	}
	return startedAtMs, completedAtMs, true
}

// ActiveCount 返回当前非退场中的活跃请求数
func (r *Registry) ActiveCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	count := 0
	for _, e := range r.sessions {
		if !e.isRetiring {
			count++
		}
	}
	return count
}

func (r *Registry) snapshotLocked(now time.Time) []model.ActiveSessionNodeState {
	result := make([]model.ActiveSessionNodeState, 0, len(r.sessions))
	for _, e := range r.sessions {
		// 这里只读 entry：snapshotLocked 可能被多个 goroutine 同时以读锁调用，
		// 回写 e.quotaBadgeText 会造成数据竞争（历史 race）。
		// 动态解析结果直接写入本次快照，缓存由 SetQuotaBadge / RefreshAccountQuotas 在写锁下维护。
		badge := e.quotaBadgeText
		if badge == "" && r.quotaResolver != nil && e.isOfficial {
			if latest := r.quotaResolver(e.accountID, e.accountEmail, e.modelName); latest != "" {
				badge = latest
			}
		}
		alpha := e.exitAlpha
		if e.isRetiring {
			var expired bool
			alpha, expired = retiringExitAlpha(e.completedAt, now)
			if expired {
				continue
			}
		}
		var startedAtMs int64
		if !e.startTime.IsZero() {
			startedAtMs = e.startTime.UnixMilli()
		}
		var actionStartedAtMs int64
		if !e.actionStartedAt.IsZero() {
			actionStartedAtMs = e.actionStartedAt.UnixMilli()
		}
		_, actionLabel, _ := model.ResolveActionLabel(e.flowPhase, e.actionKind, e.toolCallName, e.actionTarget)
		result = append(result, model.ActiveSessionNodeState{
			SessionAttribution:  e.attribution,
			SessionID:           e.sessionID,
			SourceHost:          e.sourceHost,
			ClientSourceName:    e.clientSourceName,
			AccountEmail:        e.accountEmail,
			AccountID:           e.accountID,
			IsOfficial:          e.isOfficial,
			ModelName:           e.modelName,
			QuotaBadgeText:      badge,
			TokensPerSecond:     e.tokensPerSecond,
			TimeToFirstTokenMs:  e.timeToFirstTokenMs,
			StartedAtMs:         startedAtMs,
			ElapsedSeconds:      e.elapsedSeconds,
			TokenCount:          e.tokens,
			ContextTokens:       e.contextTokens,
			ContextBreakdown:    e.contextBreakdown,
			FlowPhase:           e.flowPhase,
			ActionKind:          e.actionKind,
			ActionLabel:         actionLabel,
			ActionStartedAtMs:   actionStartedAtMs,
			ToolCallName:        e.toolCallName,
			ActionTarget:        e.actionTarget,
			ExitAlpha:           alpha,
			IsRetiring:          e.isRetiring,
			IsSubagent:          e.isSubagent,
			ParentSessionID:     e.parentSessionID,
			SubagentTask:        e.subagentTask,
			SubagentTypeName:    e.subagentTypeName,
			SubagentRole:        e.subagentRole,
			SubagentRoleBucket:  e.subagentRoleBucket,
			SubagentPolicyMatch: e.subagentPolicyMatch,
			RequestID:           e.requestID,
		})
	}

	// 快照必须稳定有序：map 遍历顺序随机，若直接返回会让前端按 index 配对的锚点每帧跳动（抖动根因）。
	sortActiveSessionNodeStates(result)
	return result
}

func retiringExitAlpha(completedAt, now time.Time) (float64, bool) {
	elapsed := now.Sub(completedAt)
	if elapsed >= 300*time.Millisecond {
		return 0, true
	}
	stepsPassed := int(elapsed / (60 * time.Millisecond))
	return max(1.0-float64(stepsPassed)*0.2, 0.2), false
}

func sortActiveSessionNodeStates(states []model.ActiveSessionNodeState) {
	sort.Slice(states, func(i, j int) bool {
		if states[i].RequestID == states[j].RequestID {
			return states[i].SessionID < states[j].SessionID
		}
		return states[i].RequestID < states[j].RequestID
	})
}

const (
	inFlightRetiringTickInterval = 30 * time.Millisecond
	inFlightSteadyTickInterval   = 250 * time.Millisecond
)

func (r *Registry) hasRetiringSessionsLocked() bool {
	for _, e := range r.sessions {
		if e.isRetiring {
			return true
		}
	}
	return false
}

func (r *Registry) nextTickIntervalLocked() time.Duration {
	if r.hasRetiringSessionsLocked() {
		return inFlightRetiringTickInterval
	}
	return inFlightSteadyTickInterval
}

func (r *Registry) notifyTickerWakeLocked() {
	if r.tickerRunning && r.wakeTicker != nil {
		select {
		case r.wakeTicker <- struct{}{}:
		default:
		}
	}
}

func (r *Registry) startTickerIfNeededLocked() {
	if r.tickerRunning || r.closed {
		return
	}
	r.tickerRunning = true
	stop := make(chan struct{})
	wake := make(chan struct{}, 1)
	r.stopTicker = stop
	r.wakeTicker = wake
	go r.runTicker(stop, wake)
}

func (r *Registry) checkTickerStopLocked() {
	if len(r.sessions) == 0 && r.tickerRunning {
		if r.stopTicker != nil {
			close(r.stopTicker)
			r.stopTicker = nil
		}
		r.wakeTicker = nil
		r.tickerRunning = false
	}
}

func (r *Registry) stepTickerLocked(stop <-chan struct{}) (dirty, stillRunning bool, next time.Duration) {
	if r.closed || r.stopTicker != stop {
		return false, false, 0
	}
	if len(r.sessions) == 0 {
		r.tickerRunning = false
		r.stopTicker = nil
		r.wakeTicker = nil
		return false, false, 0
	}
	now := time.Now()
	var toDelete []string
	for reqID, e := range r.sessions {
		if !e.isRetiring {
			elapsed := int(now.Sub(e.startTime).Seconds())
			if elapsed != e.elapsedSeconds {
				e.elapsedSeconds = elapsed
				dirty = true
			}
		} else {
			alpha, expired := retiringExitAlpha(e.completedAt, now)
			if expired {
				toDelete = append(toDelete, reqID)
			} else if e.exitAlpha != alpha {
				e.exitAlpha = alpha
				dirty = true
			}
		}
	}
	for _, reqID := range toDelete {
		if e, exists := r.sessions[reqID]; exists {
			delete(r.sessions, reqID)
			if r.bySessionID[e.sessionID] == reqID {
				delete(r.bySessionID, e.sessionID)
			}
			dirty = true
		}
	}
	r.checkTickerStopLocked()
	stillRunning = r.tickerRunning && r.stopTicker == stop
	if stillRunning {
		next = r.nextTickIntervalLocked()
	}
	return dirty, stillRunning, next
}

func (r *Registry) runTicker(stop <-chan struct{}, wake <-chan struct{}) {
	r.mu.RLock()
	interval := r.nextTickIntervalLocked()
	r.mu.RUnlock()

	timer := time.NewTimer(interval)
	defer timer.Stop()

	resetTimer := func(d time.Duration) {
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(d)
	}

	for {
		select {
		case <-stop:
			return
		case <-wake:
			r.mu.RLock()
			active := !r.closed && r.stopTicker == stop && len(r.sessions) > 0
			next := interval
			if active {
				next = r.nextTickIntervalLocked()
			}
			r.mu.RUnlock()
			if active && next < interval {
				interval = next
				resetTimer(interval)
			}
		case <-timer.C:
			r.mu.Lock()
			dirty, stillRunning, next := r.stepTickerLocked(stop)
			r.mu.Unlock()
			if dirty {
				r.NotifySessionsChanged()
			}
			if !stillRunning {
				return
			}
			interval = next
			timer.Reset(interval)
		}
	}
}

// BroadcastActiveSessions 让周期指标刷新与即时阶段通知共用同一有序、去重出口。
func (r *Registry) BroadcastActiveSessions() {
	r.BroadcastUntilStopped(nil)
}

// BroadcastUntilStopped 在当前轮结束后响应周期广播器的停止信号，真实变更交由注册表继续发布。
func (r *Registry) BroadcastUntilStopped(stop <-chan struct{}) {
	select {
	case <-stop:
		return
	default:
	}
	r.mu.Lock()
	// 提供器可能请求重发。只有快照不变时，才合并连续的重复请求。
	if r.broadcasting {
		r.refreshRequested = true
		r.mu.Unlock()
		return
	}
	start := r.startBroadcastLocked()
	r.mu.Unlock()
	if start {
		r.broadcastLoop(stop)
	}
}

// 锁内合并同一轮的更新，慢回调期间不为每个进度变化创建协程。
func (r *Registry) queueBroadcastLocked() {
	if r.startBroadcastLocked() {
		go r.broadcastLoop(nil)
	}
}

func (r *Registry) startBroadcastLocked() bool {
	if r.closed || r.onBroadcast == nil {
		return false
	}
	if r.broadcasting {
		r.broadcastPending = true
		return false
	}
	r.broadcasting = true
	return true
}

// NotifySessionsChanged 标记真实的宿主步骤或网关状态变化，读快照期间的通知也不能被轮询去重吞掉。
func (r *Registry) NotifySessionsChanged() {
	r.mu.Lock()
	start := r.startBroadcastLocked()
	r.mu.Unlock()
	if start {
		r.broadcastLoop(nil)
	}
}

func (r *Registry) broadcastLoop(stop <-chan struct{}) {
	r.mu.Lock()
	refreshed := false
	for !r.closed && r.onBroadcast != nil {
		r.broadcastPending = false
		r.refreshRequested = false
		now := time.Now()
		snapshot := r.snapshotLocked(now)
		if extFn := r.externalProvider; extFn != nil {
			epoch := r.broadcastEpoch
			r.mu.Unlock()
			extra := extFn(now, snapshot)
			r.mu.Lock()
			// 回调或外部来源已换代，不能向新接收方投递旧会话。
			if r.closed || epoch != r.broadcastEpoch {
				continue
			}
			snapshot = mergeExternalActiveSessions(snapshot, extra)
		}
		changed := !slices.Equal(snapshot, r.lastBroadcast)
		if changed {
			// 回调拥有 snapshot，不能让它改写用于下次比较的缓存。
			r.lastBroadcast = slices.Clone(snapshot)
			bc := r.onBroadcast
			r.mu.Unlock()
			bc(snapshot)
			r.mu.Lock()
		}
		// 外部读取和广播回调都在锁外，两个阶段的变更都要补发。
		if !r.broadcastPending && (!r.refreshRequested || (refreshed && !changed)) {
			break
		}
		select {
		case <-stop:
			if r.broadcastPending && !r.closed && r.onBroadcast != nil {
				go r.broadcastLoop(nil)
				r.mu.Unlock()
				return
			}
		default:
			refreshed = !r.broadcastPending
			continue
		}
		break
	}
	r.broadcasting = false
	r.broadcastPending = false
	r.refreshRequested = false
	r.mu.Unlock()
}

// Reopen 重新开启已关闭的注册表（如代理服务重启后复用同一实例），恢复定时器与广播能力。
func (r *Registry) Reopen() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.closed {
		return
	}
	r.closed = false
	r.broadcastEpoch++
	r.lastBroadcast = nil
	r.broadcastPending = r.broadcasting
	r.sessions = make(map[string]*activeEntry)
	r.bySessionID = make(map[string]string)
}

// Close 关闭在途注册表并停止全部后台定时器。
// 已进入的广播回调允许完成；不等待回调，以支持回调内重入 Close。
func (r *Registry) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	r.sessionSources.Clear()
	r.lastBroadcast = nil
	if r.tickerRunning && r.stopTicker != nil {
		close(r.stopTicker)
		r.stopTicker = nil
		r.wakeTicker = nil
		r.tickerRunning = false
	}
	r.sessions = make(map[string]*activeEntry)
	r.bySessionID = make(map[string]string)
}

func generateRequestID(req *http.Request) string {
	if req != nil {
		if rid := req.Header.Get(model.HeaderXRequestID); rid != "" {
			return rid
		}
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return fmt.Sprintf("req_%d_%s", time.Now().UnixMilli(), hex.EncodeToString(b))
}
