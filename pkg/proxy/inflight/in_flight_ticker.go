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
				r.triggerBroadcast()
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
	r.triggerBroadcast()
}

func (r *Registry) triggerBroadcast() {
	r.mu.Lock()
	if r.broadcasting {
		// 回调可重入 registry；不等待回调、不缓存可能过时的并发快照。
		r.broadcastPending = true
		r.mu.Unlock()
		return
	}
	r.broadcasting = true
	for {
		bc := r.onBroadcast
		extFn := r.externalProvider
		if r.closed || bc == nil {
			break
		}
		now := time.Now()
		snapshot := r.snapshotLocked(now)
		if extFn != nil {
			r.mu.Unlock()
			extra := extFn(now, snapshot)
			r.mu.Lock()
			if r.closed || r.onBroadcast == nil {
				break
			}
			snapshot = mergeExternalActiveSessions(snapshot, extra)
		}
		// 空闲初态不推送；非空到空仍会发布一次，以清除前端残留节点。
		if slices.Equal(snapshot, r.lastBroadcast) {
			break
		}
		// 回调拥有 snapshot，不能让它改写用于下次比较的缓存。
		r.lastBroadcast = slices.Clone(snapshot)
		r.broadcastPending = false
		r.mu.Unlock()
		bc(snapshot)
		r.mu.Lock()
		if !r.broadcastPending {
			break
		}
	}
	r.broadcasting = false
	r.broadcastPending = false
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
