package proxy

import (
	"net/http"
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
	parentSessionID      string
	subagentTask         string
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

// InFlightRegistry 线程安全的本地飞行中在途请求注册表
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

func (r *InFlightRegistry) resolveContextProfileByCandidatesLocked(candidates ...string) ModelContextProfile {
	if r.contextProfileResolver != nil {
		if profile := r.contextProfileResolver(candidates...); profile.WorkingLimit > 0 {
			return profile
		}
	}
	if r.contextLimitResolver != nil {
		if limit := r.contextLimitResolver(candidates...); limit > 0 {
			return ModelContextProfile{WorkingLimit: limit}
		}
	}
	return ModelContextProfile{}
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
	profile := r.resolveContextProfileByCandidatesLocked(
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
	return ModelContextProfile{}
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

// RegisterSessionParams 强类型描述在途会话注册参数，避免生产代码依赖弱类型 opts ...any。
type RegisterSessionParams struct {
	Request     *http.Request
	SessionID   string
	Host        string
	Email       string
	ModelName   string
	IsSubagent  bool
	IsOfficial  bool
	AccountID   string
	Attribution model.SessionAttribution
	Purpose     RequestPurposeInfo
}

// RegisterSession 注册新的在途请求会话，返回生成的或传入的 requestID（保留变参重载兼容已有单测）。
func (r *InFlightRegistry) RegisterSession(
	req *http.Request,
	sessionID, host, email, modelName string,
	isSubagent bool,
	opts ...any,
) string {
	params := RegisterSessionParams{
		Request:    req,
		SessionID:  sessionID,
		Host:       host,
		Email:      email,
		ModelName:  modelName,
		IsSubagent: isSubagent,
		IsOfficial: true,
	}
	for _, opt := range opts {
		switch v := opt.(type) {
		case bool:
			params.IsOfficial = v
		case string:
			params.AccountID = v
		case model.SessionAttribution:
			params.Attribution = v
		case RequestPurposeInfo:
			params.Purpose = v
		}
	}
	return r.RegisterSessionWithParams(params)
}

// RegisterSessionWithParams 以强类型参数注册新的在途请求会话。
func (r *InFlightRegistry) RegisterSessionWithParams(params RegisterSessionParams) string {
	r.mu.Lock()
	defer r.mu.Unlock()

	req := params.Request
	sessionID := params.SessionID
	host := params.Host
	email := params.Email
	modelName := params.ModelName
	isSubagent := params.IsSubagent
	isOfficial := params.IsOfficial
	accountID := params.AccountID
	attribution := params.Attribution
	purpose := params.Purpose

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

	isStudioAux := isStudioAuxiliaryPurposeInfo(purpose)
	// Studio 辅助请求（提示词优化、会话标题生成）沿用会话归属，但不能替换主会话节点或中断其退场。
	if oldReqID, ok := r.bySessionID[sessID]; ok && !isStudioAux {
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

	if isStudioAux {
		// 初次广播前即锁定用途，避免 service 在 seedInFlightLiveAction 前误认主请求。
		entry.actionKind = string(purpose.CompressionState)
		entry.actionLocked = true
	}
	r.sessions[reqID] = entry
	if !isStudioAux {
		r.bySessionID[sessID] = reqID
	}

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
			nextProfile := r.resolveContextProfileByCandidatesLocked(
				attribution.UpstreamModelID,
				attribution.RuntimeModelID,
				attribution.ResponseModelID,
				attribution.RequestedModelID,
				entry.modelName,
			)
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
