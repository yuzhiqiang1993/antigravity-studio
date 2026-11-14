package proxy

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type activeEntry struct {
	attribution          model.SessionAttribution
	requestID            string
	sessionID            string
	sourceHost           string
	clientSourceName     string
	accountEmail         string
	accountID            string
	isOfficial           bool
	modelName            string
	quotaBadgeText       string
	tokensPerSecond      float64
	timeToFirstTokenMs   int64
	elapsedSeconds       int
	flowPhase            model.SessionFlowPhase
	actionKind           string
	toolCallName         string
	actionTarget         string
	actionLocked         bool
	exitAlpha            float64
	isRetiring           bool
	isSubagent           bool
	startTime            time.Time
	tokens               int64
	contextTokens        int64
	contextLimit         int64
	contextProfile       ModelContextProfile
	explicitContextLimit bool
	contextWeights       ContextWeights
	contextBreakdown     *model.ContextBreakdown
	completedAt          time.Time
	cancelRetirement     chan struct{}
}

// QuotaResolverFunc 动态解析在途会话账号与模型的实时配额徽章文案
type QuotaResolverFunc func(accountID, accountEmail, modelName string) string

// ContextLimitResolverFunc 动态解析在途会话模型的真实上下文窗口上限
type ContextLimitResolverFunc func(modelCandidates ...string) int64

// ContextProfileResolverFunc 动态解析在途会话模型的方案 A 上下文画像
type ContextProfileResolverFunc func(modelCandidates ...string) ModelContextProfile

// ExternalSessionsProviderFunc 补充网关 HTTP 流之外的宿主本地执行态会话（如正在执行 run_command 等本地工具步骤）。
type ExternalSessionsProviderFunc func(now time.Time, inFlight []model.ActiveSessionNodeState) []model.ActiveSessionNodeState

// InFlightRegistry 线程安全的本地飞行中在途请求注册表（对齐 Kotlin RouteTopologyCoordinator.kt）
type InFlightRegistry struct {
	mu                     sync.RWMutex
	sessions               map[string]*activeEntry // key: requestID
	bySessionID            map[string]string       // sessionID -> requestID
	onBroadcast            func([]model.ActiveSessionNodeState)
	externalProvider       ExternalSessionsProviderFunc
	lastBroadcast          []model.ActiveSessionNodeState
	broadcasting           bool
	broadcastPending       bool
	quotaResolver          QuotaResolverFunc
	contextLimitResolver   ContextLimitResolverFunc
	contextProfileResolver ContextProfileResolverFunc
	stopTicker             chan struct{}
	tickerRunning          bool
	closed                 bool
}

// NewInFlightRegistry 创建在途请求注册表实例
func NewInFlightRegistry(onBroadcast ...func([]model.ActiveSessionNodeState)) *InFlightRegistry {
	var bc func([]model.ActiveSessionNodeState)
	if len(onBroadcast) > 0 && onBroadcast[0] != nil {
		bc = onBroadcast[0]
	}

	return &InFlightRegistry{
		sessions:    make(map[string]*activeEntry),
		bySessionID: make(map[string]string),
		onBroadcast: bc,
	}
}

// SetBroadcaster 设置或替换广播回调，并重置新接收方的去重缓存（连接 active_sessions_event 通道）。
func (r *InFlightRegistry) SetBroadcaster(bc func([]model.ActiveSessionNodeState)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.onBroadcast = bc
	r.lastBroadcast = nil
	r.broadcastPending = r.broadcasting
}

// SetBroadcasterIfUnset 为独立使用的广播器补齐出口，不覆盖组合根装配的业务通知。
func (r *InFlightRegistry) SetBroadcasterIfUnset(bc func([]model.ActiveSessionNodeState)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.onBroadcast == nil {
		r.onBroadcast = bc
		r.lastBroadcast = nil
		r.broadcastPending = r.broadcasting
	}
}

// SetQuotaResolver 注入动态配额解析器，使在途会话快照与账号配额更新保持实时强同步。
func (r *InFlightRegistry) SetQuotaResolver(resolver QuotaResolverFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.quotaResolver = resolver
}

// SetExternalSessionsProvider 注入宿主本地执行步骤会话提供器，使本地命令执行期间中枢拓扑与 HUD 保持连续活跃。
func (r *InFlightRegistry) SetExternalSessionsProvider(provider ExternalSessionsProviderFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.externalProvider = provider
	r.lastBroadcast = nil
	r.broadcastPending = r.broadcasting
}

// SetContextLimitResolver 注入动态模型上下文上限解析器。
func (r *InFlightRegistry) SetContextLimitResolver(resolver ContextLimitResolverFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.contextLimitResolver = resolver
}

// SetContextProfileResolver 注入动态方案 A 上下文画像解析器。
func (r *InFlightRegistry) SetContextProfileResolver(resolver ContextProfileResolverFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.contextProfileResolver = resolver
}

func (r *InFlightRegistry) resolveEntryContextProfileLocked(e *activeEntry) ModelContextProfile {
	if e == nil {
		return ModelContextProfile{}
	}
	if e.contextProfile.WorkingLimit > 0 {
		return e.contextProfile
	}
	if e.contextLimit > 0 {
		return ModelContextProfile{WorkingLimit: e.contextLimit}
	}
	if r.contextProfileResolver != nil {
		profile := r.contextProfileResolver(
			e.attribution.UpstreamModelID,
			e.attribution.RuntimeModelID,
			e.attribution.RequestedModelID,
			e.modelName,
		)
		if profile.WorkingLimit > 0 {
			e.contextProfile = profile
			e.contextLimit = profile.WorkingLimit
			return profile
		}
	}
	if r.contextLimitResolver == nil {
		return ModelContextProfile{}
	}
	limit := r.contextLimitResolver(
		e.attribution.UpstreamModelID,
		e.attribution.RuntimeModelID,
		e.attribution.RequestedModelID,
		e.modelName,
	)
	if limit > 0 {
		profile := ModelContextProfile{WorkingLimit: limit}
		e.contextProfile = profile
		e.contextLimit = limit
		return profile
	}
	return ModelContextProfile{}
}

func (r *InFlightRegistry) resolveEntryContextLimitLocked(e *activeEntry) int64 {
	return r.resolveEntryContextProfileLocked(e).WorkingLimit
}

// RefreshAccountQuotas 显式刷新指定账号（或全部账号）的在途请求配额徽章并触发广播。
func (r *InFlightRegistry) RefreshAccountQuotas(accountID string) {
	r.mu.Lock()
	if r.quotaResolver == nil {
		r.mu.Unlock()
		return
	}
	changed := false
	for _, e := range r.sessions {
		if e.isOfficial && (accountID == "" || e.accountID == accountID) {
			if latest := r.quotaResolver(e.accountID, e.accountEmail, e.modelName); latest != "" && latest != e.quotaBadgeText {
				e.quotaBadgeText = latest
				changed = true
			}
		}
	}
	r.mu.Unlock()

	// triggerBroadcast 会再次获取锁；RWMutex 不支持重入，必须在释放写锁后调用。
	if changed {
		r.triggerBroadcast()
	}
}

// RegisterSession 注册新的在途请求会话，返回生成的或传入的 requestID
func (r *InFlightRegistry) RegisterSession(
	req *http.Request,
	sessionID, host, email, modelName string,
	isSubagent bool,
	opts ...any,
) string {
	r.mu.Lock()
	defer r.mu.Unlock()

	isOfficial := true
	accountID := ""
	var attribution model.SessionAttribution
	for _, opt := range opts {
		switch v := opt.(type) {
		case bool:
			isOfficial = v
		case string:
			accountID = v
		case model.SessionAttribution:
			attribution = v
		}
	}

	reqID := generateRequestID(req)
	sessID := sessionID
	if sessID == "" && req != nil {
		sessID = req.Header.Get("X-Session-Id")
	}
	if sessID == "" {
		sessID = "sess_" + reqID
	}

	// `host` 传入的是客户端展示名（如 "Antigravity App"），拓扑只认 4 个宿主键，
	// 必须先归一化，否则前端拿不到宿主锚点、整条光缆会被丢弃。
	clientSourceName := strings.TrimSpace(host)
	sourceHost := HostKeyFromClientSource(host)
	if sourceHost == "" {
		detected := DetectClientSource(req, sessID)
		sourceHost = HostKeyFromClientSource(detected)
		if sourceHost == "" && req != nil {
			sourceHost = HostKeyFromClientSource(req.Header.Get("X-Client-Source"))
		}
		if sourceHost == "" {
			sourceHost = "app"
		} else if clientSourceName == "" {
			clientSourceName = detected
		}
	}
	if clientSourceName == "" {
		clientSourceName = sourceHost
	}

	// 检查并取消该 sessionID 可能正在退场的旧记录
	if oldReqID, ok := r.bySessionID[sessID]; ok {
		if oldEntry, exists := r.sessions[oldReqID]; exists && oldEntry.isRetiring {
			if oldEntry.cancelRetirement != nil {
				close(oldEntry.cancelRetirement)
				oldEntry.cancelRetirement = nil
			}
			delete(r.sessions, oldReqID)
		}
	}

	badge := ""
	if !isOfficial {
		badge = "BYOK"
	} else if r.quotaResolver != nil {
		badge = r.quotaResolver(accountID, email, modelName)
	}

	entry := &activeEntry{
		attribution:        attribution,
		requestID:          reqID,
		sessionID:          sessID,
		sourceHost:         sourceHost,
		clientSourceName:   clientSourceName,
		accountEmail:       email,
		accountID:          accountID,
		isOfficial:         isOfficial,
		modelName:          modelName,
		quotaBadgeText:     badge,
		tokensPerSecond:    0.0,
		timeToFirstTokenMs: 0,
		elapsedSeconds:     0,
		flowPhase:          model.PhaseDispatching,
		exitAlpha:          1.0,
		isRetiring:         false,
		isSubagent:         isSubagent,
		startTime:          time.Now(),
	}

	r.sessions[reqID] = entry
	r.bySessionID[sessID] = reqID

	r.startTickerIfNeededLocked()

	// 触发初始广播
	go r.triggerBroadcast()

	return reqID
}

// UpdateAttribution 替换请求的完整归因快照；切号时不沿用上一账号的额度徽章。
func (r *InFlightRegistry) UpdateAttribution(reqID, accountID, accountEmail string, isOfficial bool, attribution model.SessionAttribution) {
	r.mu.Lock()
	if entry, ok := r.sessions[reqID]; ok && !entry.isRetiring {
		if entry.accountID != accountID || entry.accountEmail != accountEmail || entry.isOfficial != isOfficial {
			entry.quotaBadgeText = ""
			if !isOfficial {
				entry.quotaBadgeText = "BYOK"
			} else if r.quotaResolver != nil {
				entry.quotaBadgeText = r.quotaResolver(accountID, accountEmail, entry.modelName)
			}
		}
		entry.accountID = accountID
		entry.accountEmail = accountEmail
		entry.isOfficial = isOfficial
		entry.attribution = attribution
		if !entry.explicitContextLimit && (r.contextProfileResolver != nil || r.contextLimitResolver != nil) {
			var nextProfile ModelContextProfile
			if r.contextProfileResolver != nil {
				nextProfile = r.contextProfileResolver(
					attribution.UpstreamModelID,
					attribution.RuntimeModelID,
					attribution.ResponseModelID,
					attribution.RequestedModelID,
					entry.modelName,
				)
			}
			if nextProfile.WorkingLimit <= 0 && r.contextLimitResolver != nil {
				if nextLimit := r.contextLimitResolver(
					attribution.UpstreamModelID,
					attribution.RuntimeModelID,
					attribution.ResponseModelID,
					attribution.RequestedModelID,
					entry.modelName,
				); nextLimit > 0 {
					nextProfile = ModelContextProfile{WorkingLimit: nextLimit}
				}
			}
			if nextProfile.WorkingLimit > 0 && (nextProfile != entry.contextProfile || nextProfile.WorkingLimit != entry.contextLimit) {
				entry.contextProfile = nextProfile
				entry.contextLimit = nextProfile.WorkingLimit
				if entry.contextTokens > 0 {
					entry.contextBreakdown = BuildContextBreakdownWithProfile(entry.contextWeights, entry.contextTokens, nextProfile)
				}
			}
		}
	}
	r.mu.Unlock()
	go r.triggerBroadcast()
}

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

// SetQuotaBadge 设置在途请求的配额徽章文案（如 "5h 85%" 或 "BYOK"）
func (r *InFlightRegistry) SetQuotaBadge(reqID string, badgeText string) {
	r.mu.Lock()
	if entry, ok := r.sessions[reqID]; ok {
		entry.quotaBadgeText = badgeText
	}
	r.mu.Unlock()
	go r.triggerBroadcast()
}

// SetContextLimit 显式设置在途请求模型的真实上下文窗口上限（用于 BYOK 等路由阶段已确定绑定的场景）。
func (r *InFlightRegistry) SetContextLimit(reqID string, limit int64) {
	if limit <= 0 {
		return
	}
	r.SetContextProfile(reqID, ModelContextProfile{WorkingLimit: limit})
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

// GetActiveSessions 获取所有活跃在途会话快照（含宿主本地执行步骤会话）
func (r *InFlightRegistry) GetActiveSessions() []model.ActiveSessionNodeState {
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
	sort.Slice(merged, func(i, j int) bool {
		if merged[i].RequestID == merged[j].RequestID {
			return merged[i].SessionID < merged[j].SessionID
		}
		return merged[i].RequestID < merged[j].RequestID
	})
	return merged
}

// GetSessionTimingMillis 返回指定在途请求的起始与完成毫秒时间戳，用于实时耗时计时。
func (r *InFlightRegistry) GetSessionTimingMillis(requestID string) (startedAtMs, completedAtMs int64, ok bool) {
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
func (r *InFlightRegistry) ActiveCount() int {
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

func (r *InFlightRegistry) snapshotLocked(now time.Time) []model.ActiveSessionNodeState {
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
			elapsed := now.Sub(e.completedAt)
			if elapsed >= 300*time.Millisecond {
				alpha = 0
			} else {
				stepsPassed := int(elapsed / (60 * time.Millisecond))
				alpha = 1.0 - float64(stepsPassed)*0.2
				if alpha < 0.2 {
					alpha = 0.2
				}
			}
		}
		_, actionLabel, _ := model.ResolveActionLabel(e.flowPhase, e.actionKind, e.toolCallName, e.actionTarget)
		result = append(result, model.ActiveSessionNodeState{
			SessionAttribution: e.attribution,
			SessionID:          e.sessionID,
			SourceHost:         e.sourceHost,
			ClientSourceName:   e.clientSourceName,
			AccountEmail:       e.accountEmail,
			AccountID:          e.accountID,
			IsOfficial:         e.isOfficial,
			ModelName:          e.modelName,
			QuotaBadgeText:     badge,
			TokensPerSecond:    e.tokensPerSecond,
			TimeToFirstTokenMs: e.timeToFirstTokenMs,
			ElapsedSeconds:     e.elapsedSeconds,
			TokenCount:         e.tokens,
			ContextTokens:      e.contextTokens,
			ContextBreakdown:   e.contextBreakdown,
			FlowPhase:          e.flowPhase,
			ActionKind:         e.actionKind,
			ActionLabel:        actionLabel,
			ToolCallName:       e.toolCallName,
			ActionTarget:       e.actionTarget,
			ExitAlpha:          alpha,
			IsRetiring:         e.isRetiring,
			IsSubagent:         e.isSubagent,
			RequestID:          e.requestID,
		})
	}

	// 快照必须稳定有序：map 遍历顺序随机，若直接返回会让前端按 index 配对的锚点每帧跳动（抖动根因）。
	sort.Slice(result, func(i, j int) bool {
		if result[i].RequestID == result[j].RequestID {
			return result[i].SessionID < result[j].SessionID
		}
		return result[i].RequestID < result[j].RequestID
	})
	return result
}

func (r *InFlightRegistry) startTickerIfNeededLocked() {
	if r.tickerRunning || r.closed {
		return
	}
	r.tickerRunning = true
	r.stopTicker = make(chan struct{})
	go r.runTicker(r.stopTicker)
}

func (r *InFlightRegistry) checkTickerStopLocked() {
	if len(r.sessions) == 0 && r.tickerRunning {
		if r.stopTicker != nil {
			close(r.stopTicker)
			r.stopTicker = nil
		}
		r.tickerRunning = false
	}
}

func (r *InFlightRegistry) runTicker(stop <-chan struct{}) {
	ticker := time.NewTicker(30 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			r.mu.Lock()
			// 已停止的旧 ticker 不得处理重新注册后启动的新一轮会话。
			if r.closed || r.stopTicker != stop {
				r.mu.Unlock()
				return
			}
			if len(r.sessions) == 0 {
				r.tickerRunning = false
				r.stopTicker = nil
				r.mu.Unlock()
				return
			}
			now := time.Now()
			// 只有内容真正变化时才广播：
			// 1) 整秒 elapsedSeconds 跳变；
			// 2) 退场透明度跨越 60ms 档位；
			// 3) 有会话被清理（数量变化）。
			// 其余 tick 的 payload 与上一次完全相同，广播只会白烧 IPC 与前端渲染。
			dirty := false
			var toDelete []string
			for reqID, e := range r.sessions {
				if !e.isRetiring {
					elapsed := int(now.Sub(e.startTime).Seconds())
					if elapsed != e.elapsedSeconds {
						e.elapsedSeconds = elapsed
						dirty = true
					}
				} else {
					elapsed := now.Sub(e.completedAt)
					if elapsed >= 300*time.Millisecond {
						toDelete = append(toDelete, reqID)
					} else {
						stepsPassed := int(elapsed / (60 * time.Millisecond))
						alpha := 1.0 - float64(stepsPassed)*0.2
						if alpha < 0.2 {
							alpha = 0.2
						}
						if e.exitAlpha != alpha {
							e.exitAlpha = alpha
							dirty = true
						}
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
			r.mu.Unlock()

			if dirty {
				r.triggerBroadcast()
			}
		}
	}
}

// BroadcastActiveSessions 让周期指标刷新与即时阶段通知共用同一有序、去重出口。
func (r *InFlightRegistry) BroadcastActiveSessions() {
	r.triggerBroadcast()
}

func (r *InFlightRegistry) triggerBroadcast() {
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

// Close 关闭在途注册表并停止全部后台定时器。
// 已进入的广播回调允许完成；不等待回调，以支持回调内重入 Close。
func (r *InFlightRegistry) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	r.lastBroadcast = nil
	if r.tickerRunning && r.stopTicker != nil {
		close(r.stopTicker)
		r.stopTicker = nil
		r.tickerRunning = false
	}
	for _, e := range r.sessions {
		if e.cancelRetirement != nil {
			close(e.cancelRetirement)
			e.cancelRetirement = nil
		}
	}
	r.sessions = make(map[string]*activeEntry)
	r.bySessionID = make(map[string]string)
}

func generateRequestID(req *http.Request) string {
	if req != nil {
		if rid := req.Header.Get("X-Request-Id"); rid != "" {
			return rid
		}
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return fmt.Sprintf("req_%d_%s", time.Now().UnixMilli(), hex.EncodeToString(b))
}
