package proxy

import (
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// UpdatePhase 更新在途请求的状态机阶段及性能速率指标
func (r *InFlightRegistry) UpdatePhase(
	reqID string,
	phase model.SessionFlowPhase,
	tps float64,
	ttftMs int64,
) {
	r.mu.Lock()
	defer r.mu.Unlock()

	entry, ok := r.sessions[reqID]
	if !ok || entry.isRetiring {
		return
	}

	entry.flowPhase = phase
	if tps > 0 {
		entry.tokensPerSecond = tps
	}
	if ttftMs > 0 {
		entry.timeToFirstTokenMs = ttftMs
	}

	go r.triggerBroadcast()
}

// SetLiveAction 更新在途请求的当前动作语义（如 compression_task / thinking / tool_call / responding）；
// 当 lock 为 true 时锁定辅助任务语义，避免流式输出摘要时覆盖为普通对话回复。
func (r *InFlightRegistry) SetLiveAction(reqID, actionKind, toolName, actionTarget string, lock bool) {
	if r == nil || reqID == "" {
		return
	}
	actionKind = strings.TrimSpace(actionKind)
	toolName = strings.TrimSpace(toolName)
	actionTarget = strings.TrimSpace(actionTarget)

	r.mu.Lock()
	entry, ok := r.sessions[reqID]
	if !ok || entry.isRetiring || (entry.actionLocked && !lock) {
		r.mu.Unlock()
		return
	}
	changed := entry.actionKind != actionKind ||
		entry.toolCallName != toolName ||
		entry.actionTarget != actionTarget ||
		entry.actionLocked != (entry.actionLocked || lock)
	if !changed {
		r.mu.Unlock()
		return
	}
	entry.actionKind = actionKind
	entry.toolCallName = toolName
	entry.actionTarget = actionTarget
	if lock {
		entry.actionLocked = true
	}
	r.mu.Unlock()

	go r.triggerBroadcast()
}

// SetSessionHierarchy 记录在途请求的父会话归属及子代理任务摘要，用于在途态即可并入父会话卡片。
func (r *InFlightRegistry) SetSessionHierarchy(reqID, parentSessionID, subagentTask string) {
	if r == nil || reqID == "" {
		return
	}
	parentSessionID = strings.TrimSpace(parentSessionID)
	subagentTask = strings.TrimSpace(subagentTask)
	if parentSessionID == "" && subagentTask == "" {
		return
	}

	r.mu.Lock()
	entry, ok := r.sessions[reqID]
	if !ok || entry.isRetiring {
		r.mu.Unlock()
		return
	}
	if entry.parentSessionID == parentSessionID && entry.subagentTask == subagentTask {
		r.mu.Unlock()
		return
	}
	if parentSessionID != "" {
		entry.parentSessionID = parentSessionID
	}
	if subagentTask != "" {
		entry.subagentTask = subagentTask
	}
	r.mu.Unlock()

	go r.triggerBroadcast()
}

// SetQuotaBadge 设置在途请求的配额徽章文案（如 "5h 85%" 或 "BYOK"）
func (r *InFlightRegistry) SetQuotaBadge(reqID string, badgeText string) {
	r.mu.Lock()
	if entry, ok := r.sessions[reqID]; ok {
		entry.quotaBadgeText = badgeText
	}
	r.mu.Unlock()
	go r.triggerBroadcast()
}

// SetContextProfile 显式设置在途请求模型的方案 A 上下文画像（用于 BYOK 等路由阶段已确定绑定的场景）。
func (r *InFlightRegistry) SetContextProfile(reqID string, profile ModelContextProfile) {
	if profile.WorkingLimit <= 0 {
		return
	}
	r.mu.Lock()
	changed := false
	if entry, ok := r.sessions[reqID]; ok && (entry.contextProfile != profile || entry.contextLimit != profile.WorkingLimit) {
		entry.contextProfile = profile
		entry.contextLimit = profile.WorkingLimit
		entry.explicitContextLimit = true
		if entry.contextTokens > 0 {
			entry.contextBreakdown = BuildContextBreakdownWithProfile(entry.contextWeights, entry.contextTokens, profile)
			changed = true
		}
	}
	r.mu.Unlock()
	if changed {
		go r.triggerBroadcast()
	}
}

// SetContextWeights 保存在途请求的五大上下文权重分布，以便收到 contextTokens 时按实测拆解各分类占比。
func (r *InFlightRegistry) SetContextWeights(reqID string, weights ContextWeights) {
	if weights.TotalLen() <= 0 {
		return
	}
	r.mu.Lock()
	if entry, ok := r.sessions[reqID]; ok {
		entry.contextWeights = weights
		if entry.contextTokens > 0 {
			profile := r.resolveEntryContextProfileLocked(entry)
			entry.contextBreakdown = BuildContextBreakdownWithProfile(weights, entry.contextTokens, profile)
		}
	}
	r.mu.Unlock()
}

// SetContextTokens 更新在途请求的上下文 Token 水位（Input + CacheRead + CacheWrite）
func (r *InFlightRegistry) SetContextTokens(reqID string, contextTokens int64) {
	if contextTokens <= 0 {
		return
	}
	r.mu.Lock()
	changed := false
	if entry, ok := r.sessions[reqID]; ok && entry.contextTokens != contextTokens {
		entry.contextTokens = contextTokens
		profile := r.resolveEntryContextProfileLocked(entry)
		entry.contextBreakdown = BuildContextBreakdownWithProfile(entry.contextWeights, contextTokens, profile)
		changed = true
	}
	r.mu.Unlock()
	if changed {
		go r.triggerBroadcast()
	}
}

// RecordChunk 流式返回分块时更新指标并切入 STREAMING_BACK 阶段
func (r *InFlightRegistry) RecordChunk(reqID string, chunkTokens int, isFirst bool, elapsedMs int64) {
	r.mu.Lock()
	defer r.mu.Unlock()

	entry, ok := r.sessions[reqID]
	if !ok || entry.isRetiring {
		return
	}

	prevPhase := entry.flowPhase
	entry.tokens += int64(chunkTokens)
	if isFirst {
		entry.flowPhase = model.PhaseStreamingBack
		if entry.timeToFirstTokenMs == 0 {
			entry.timeToFirstTokenMs = elapsedMs
		}
	} else if entry.flowPhase == model.PhaseThinking || entry.flowPhase == model.PhaseDispatching {
		entry.flowPhase = model.PhaseStreamingBack
	}

	totalDurationSec := float64(elapsedMs) / 1000.0
	if totalDurationSec > 0 {
		entry.tokensPerSecond = float64(entry.tokens) / totalDurationSec
	}

	// 仅在首包或阶段跃迁时立即广播；后续分块由定时器按固定节拍推送，避免每个 SSE chunk 触发全量 IPC 广播。
	if isFirst || entry.flowPhase != prevPhase {
		go r.triggerBroadcast()
	}
}

// CompleteSession 请求结束，设置 isRetiring 状态并触发平滑退场
func (r *InFlightRegistry) CompleteSession(reqID string, totalTokens int64, contextTokens ...int64) {
	r.mu.Lock()
	defer r.mu.Unlock()

	entry, ok := r.sessions[reqID]
	if !ok || entry.isRetiring {
		return
	}

	if totalTokens > 0 {
		entry.tokens = totalTokens
	}
	if len(contextTokens) > 0 && contextTokens[0] > 0 {
		entry.contextTokens = contextTokens[0]
		profile := r.resolveEntryContextProfileLocked(entry)
		entry.contextBreakdown = BuildContextBreakdownWithProfile(entry.contextWeights, contextTokens[0], profile)
	}

	if entry.flowPhase != model.PhaseFailed &&
		entry.flowPhase != model.PhaseCancelled &&
		entry.flowPhase != model.PhaseInterrupted {
		entry.flowPhase = model.PhaseCompleted
	}
	entry.isRetiring = true
	entry.completedAt = time.Now()
	entry.exitAlpha = 1.0
	r.startTickerIfNeededLocked()
	r.notifyTickerWakeLocked()
	go r.triggerBroadcast()
}

// FailSession 标记请求异常失败或中断并触发退出
func (r *InFlightRegistry) FailSession(reqID string, phase model.SessionFlowPhase) {
	r.mu.Lock()
	if entry, ok := r.sessions[reqID]; ok {
		entry.flowPhase = phase
	}
	r.mu.Unlock()
	r.CompleteSession(reqID, 0)
}
