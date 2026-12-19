package inflight

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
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
	subagentTypeName     string
	subagentRole         string
	subagentRoleBucket   string
	subagentPolicyMatch  string
	startTime            time.Time
	tokens               int64
	contextTokens        int64
	contextLimit         int64
	contextProfile       requestctx.ModelContextProfile
	explicitContextLimit bool
	contextWeights       requestctx.ContextWeights
	contextBreakdown     *model.ContextBreakdown
	completedAt          time.Time
}

// QuotaResolverFunc 动态解析在途会话账号与模型的实时配额徽章文案
type QuotaResolverFunc func(accountID, accountEmail, modelName string) string

// ContextLimitResolverFunc 动态解析在途会话模型的真实上下文窗口上限
type ContextLimitResolverFunc func(modelCandidates ...string) int64

// ContextProfileResolverFunc 动态解析在途会话模型的方案 A 上下文画像
type ContextProfileResolverFunc func(modelCandidates ...string) requestctx.ModelContextProfile

// ExternalSessionsProviderFunc 补充网关 HTTP 流之外的宿主本地执行态会话。
type ExternalSessionsProviderFunc func(now time.Time, inFlight []model.ActiveSessionNodeState) []model.ActiveSessionNodeState

// ClientSourceDetectorFunc 按请求与会话探测客户端来源展示名。
type ClientSourceDetectorFunc func(r *http.Request, sessionID string) string

// Registry 线程安全的本地飞行中在途请求注册表
type Registry struct {
	sessionSources         requestctx.SessionSourceCache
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
	clientSourceDetector   ClientSourceDetectorFunc
	stopTicker             chan struct{}
	wakeTicker             chan struct{}
	tickerRunning          bool
	closed                 bool
}

// NewRegistry 创建在途请求注册表实例
func NewRegistry(onBroadcast ...func([]model.ActiveSessionNodeState)) *Registry {
	var bc func([]model.ActiveSessionNodeState)
	if len(onBroadcast) > 0 && onBroadcast[0] != nil {
		bc = onBroadcast[0]
	}

	return &Registry{
		sessions:    make(map[string]*activeEntry),
		bySessionID: make(map[string]string),
		onBroadcast: bc,
	}
}

// SetBroadcaster 设置或替换广播回调，并重置新接收方的去重缓存。
func (r *Registry) SetBroadcaster(bc func([]model.ActiveSessionNodeState)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.onBroadcast = bc
	r.lastBroadcast = nil
	r.broadcastPending = r.broadcasting
}

// SetBroadcasterIfUnset 为独立使用的广播器补齐出口，不覆盖组合根装配的业务通知。
func (r *Registry) SetBroadcasterIfUnset(bc func([]model.ActiveSessionNodeState)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.onBroadcast == nil {
		r.onBroadcast = bc
		r.lastBroadcast = nil
		r.broadcastPending = r.broadcasting
	}
}

// SetQuotaResolver 注入动态配额解析器，使在途会话快照与账号配额更新保持实时强同步。
func (r *Registry) SetQuotaResolver(resolver QuotaResolverFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.quotaResolver = resolver
}

// SetExternalSessionsProvider 注入宿主本地执行步骤会话提供器。
func (r *Registry) SetExternalSessionsProvider(provider ExternalSessionsProviderFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.externalProvider = provider
	r.lastBroadcast = nil
	r.broadcastPending = r.broadcasting
}

// SetContextLimitResolver 注入动态模型上下文上限解析器。
func (r *Registry) SetContextLimitResolver(resolver ContextLimitResolverFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.contextLimitResolver = resolver
}

// SetContextProfileResolver 注入动态方案 A 上下文画像解析器。
func (r *Registry) SetContextProfileResolver(resolver ContextProfileResolverFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.contextProfileResolver = resolver
}

// SetClientSourceDetector 注入实例级客户端来源探测器，零值时回退包级默认。
func (r *Registry) SetClientSourceDetector(detector ClientSourceDetectorFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.clientSourceDetector = detector
}

func (r *Registry) resolveContextProfileByCandidatesLocked(candidates ...string) requestctx.ModelContextProfile {
	if r.contextProfileResolver != nil {
		if profile := r.contextProfileResolver(candidates...); profile.WorkingLimit > 0 {
			return profile
		}
	}
	if r.contextLimitResolver != nil {
		if limit := r.contextLimitResolver(candidates...); limit > 0 {
			return requestctx.ModelContextProfile{WorkingLimit: limit}
		}
	}
	return requestctx.ModelContextProfile{}
}

func (r *Registry) resolveEntryContextProfileLocked(e *activeEntry) requestctx.ModelContextProfile {
	if e == nil {
		return requestctx.ModelContextProfile{}
	}
	if e.contextProfile.WorkingLimit > 0 {
		return e.contextProfile
	}
	if e.contextLimit > 0 {
		return requestctx.ModelContextProfile{WorkingLimit: e.contextLimit}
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
	return requestctx.ModelContextProfile{}
}

// RefreshAccountQuotas 显式刷新指定账号（或全部账号）的在途请求配额徽章并触发广播。
func (r *Registry) RefreshAccountQuotas(accountID string) {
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
	Purpose     requestctx.RequestPurposeInfo
}

// RegisterSession 注册新的在途请求会话，返回生成的或传入的 requestID（保留变参重载兼容已有单测）。
func (r *Registry) RegisterSession(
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
		case requestctx.RequestPurposeInfo:
			params.Purpose = v
		}
	}
	return r.RegisterSessionWithParams(params)
}

func (r *Registry) resolveSessionHostIdentityLocked(req *http.Request, sessID, host string) (sourceHost, clientSourceName string) {
	clientSourceName = strings.TrimSpace(host)
	sourceHost = requestctx.HostKeyFromClientSource(host)
	if sourceHost == "" {
		var detected string
		if r.clientSourceDetector != nil {
			detected = r.clientSourceDetector(req, sessID)
		} else {
			detected = r.sessionSources.Detect(req, sessID, nil, nil)
		}
		sourceHost = requestctx.HostKeyFromClientSource(detected)
		if sourceHost == "" && req != nil {
			sourceHost = requestctx.HostKeyFromClientSource(req.Header.Get(model.HeaderClientSource))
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
	return sourceHost, clientSourceName
}

// RegisterSessionWithParams 以强类型参数注册新的在途请求会话。
func (r *Registry) RegisterSessionWithParams(params RegisterSessionParams) string {
	r.mu.Lock()
	defer r.mu.Unlock()

	req := params.Request
	reqID := generateRequestID(req)
	if r.closed {
		return reqID
	}
	sessID := params.SessionID
	if sessID == "" && req != nil {
		sessID = req.Header.Get(model.HeaderSessionID)
	}
	if sessID == "" {
		sessID = "sess_" + reqID
	}

	sourceHost, clientSourceName := r.resolveSessionHostIdentityLocked(req, sessID, params.Host)

	purpose := params.Purpose
	isStudioAux := requestctx.IsStudioAuxiliaryPurposeInfo(purpose)
	if oldReqID, ok := r.bySessionID[sessID]; ok && !isStudioAux {
		if oldEntry, exists := r.sessions[oldReqID]; exists && oldEntry.isRetiring {
			delete(r.sessions, oldReqID)
		}
	}

	badge := ""
	if !params.IsOfficial {
		badge = "BYOK"
	} else if r.quotaResolver != nil {
		badge = r.quotaResolver(params.AccountID, params.Email, params.ModelName)
	}

	entry := &activeEntry{
		attribution:         params.Attribution,
		requestID:           reqID,
		sessionID:           sessID,
		sourceHost:          sourceHost,
		clientSourceName:    clientSourceName,
		accountEmail:        params.Email,
		accountID:           params.AccountID,
		isOfficial:          params.IsOfficial,
		modelName:           params.ModelName,
		quotaBadgeText:      badge,
		flowPhase:           model.PhaseDispatching,
		exitAlpha:           1.0,
		isSubagent:          params.IsSubagent,
		parentSessionID:     strings.TrimSpace(purpose.ParentSessionID),
		subagentTask:        strings.TrimSpace(purpose.SubagentTask),
		subagentTypeName:    strings.TrimSpace(purpose.SubagentTypeName),
		subagentRole:        strings.TrimSpace(purpose.SubagentRole),
		subagentRoleBucket:  strings.TrimSpace(purpose.SubagentRoleBucket),
		subagentPolicyMatch: strings.TrimSpace(purpose.SubagentPolicyMatch),
		startTime:           time.Now(),
	}
	if isStudioAux {
		entry.actionKind = string(purpose.CompressionState)
		entry.actionLocked = true
	}
	r.sessions[reqID] = entry
	if !isStudioAux {
		r.bySessionID[sessID] = reqID
	}

	r.startTickerIfNeededLocked()
	go r.triggerBroadcast()
	return reqID
}

// UpdateAttribution 替换请求的完整归因快照；切号时不沿用上一账号的额度徽章。
func (r *Registry) UpdateAttribution(reqID, accountID, accountEmail string, isOfficial bool, attribution model.SessionAttribution) {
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
					entry.contextBreakdown = requestctx.BuildContextBreakdownWithProfile(entry.contextWeights, entry.contextTokens, nextProfile)
				}
			}
		}
	}
	r.mu.Unlock()
	go r.triggerBroadcast()
}

// GetSessionRequestID 返回指定会话当前关联的主请求 ID（不包括 Studio 辅助任务）。
func (r *Registry) GetSessionRequestID(sessionID string) string {
	if r == nil || sessionID == "" {
		return ""
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.bySessionID[sessionID]
}
