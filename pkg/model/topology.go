package model

import "time"

// SessionFlowPhase 表示在途请求的状态机阶段（对齐 Kotlin RouteTopologyModels.kt）
type SessionFlowPhase string

const (
	PhaseDispatching   SessionFlowPhase = "DISPATCHING"    // 刚接收，正在路由分发
	PhaseThinking      SessionFlowPhase = "THINKING"       // 已发往上游，等待首字或模型思考中
	PhaseStreamingBack SessionFlowPhase = "STREAMING_BACK" // 已收到首字，流式返回中
	PhaseCompleted     SessionFlowPhase = "COMPLETED"      // 正常完整结束
	PhaseFinished      SessionFlowPhase = "FINISHED"       // 结束 (同义)
	PhaseFailed        SessionFlowPhase = "FAILED"         // 上游返回错误或网络异常
	PhaseCancelled     SessionFlowPhase = "CANCELLED"      // 用户主动取消
	PhaseInterrupted   SessionFlowPhase = "INTERRUPTED"    // 连接非正常中断
	PhaseUnknown       SessionFlowPhase = "UNKNOWN"        // 未知状态
)

// SessionAttribution 只记录请求执行链路已知的归因，模型展示名不作为执行身份。
type SessionAttribution struct {
	RequestedModelID string `json:"requested_model_id,omitempty"`
	RuntimeModelID   string `json:"runtime_model_id,omitempty"`
	UpstreamModelID  string `json:"upstream_model_id,omitempty"`
	ResponseModelID  string `json:"response_model_id,omitempty"`
	RoutingStrategy  string `json:"routing_strategy,omitempty"`
	DecisionReason   string `json:"decision_reason,omitempty"`
	HostAccountEmail string `json:"host_account_email,omitempty"`
	ProviderName     string `json:"provider_name,omitempty"`
	IsRelayed        bool   `json:"is_relayed,omitempty"`
	StatusCode       int    `json:"status_code,omitempty"`
}

// ActiveSessionNodeState 表示展示在拓扑上的单条在途会话状态
type ActiveSessionNodeState struct {
	SessionAttribution
	SessionID          string           `json:"session_id"`
	SourceHost         string           `json:"source_host"` // app, vscode, cli, ide
	ClientSourceName   string           `json:"client_source_name,omitempty"`
	AccountEmail       string           `json:"account_email"`
	AccountID          string           `json:"account_id,omitempty"`
	IsOfficial         bool             `json:"is_official"`
	ModelName          string           `json:"model_name"`
	QuotaBadgeText     string           `json:"quota_badge_text"`
	TokensPerSecond    float64          `json:"tokens_per_second"`
	TimeToFirstTokenMs int64            `json:"time_to_first_token_ms"`
	ElapsedSeconds     int              `json:"elapsed_seconds"`
	FlowPhase          SessionFlowPhase `json:"flow_phase"`
	ExitAlpha          float64          `json:"exit_alpha"`
	IsRetiring         bool             `json:"is_retiring"`
	IsSubagent         bool             `json:"is_subagent"`
	RequestID          string           `json:"request_id"`
}

// ToSessionItem 将在途节点转换为系统统一会话条目，保持与 OverviewData.ActiveSessions 兼容
func (s ActiveSessionNodeState) ToSessionItem() SessionItem {
	account := s.AccountEmail
	return SessionItem{
		ID:                   s.SessionID,
		Title:                s.ModelName,
		SourceType:           s.SourceHost,
		ClientSourceName:     s.ClientSourceName,
		WorkspaceName:        s.ModelName,
		StepCount:            s.ElapsedSeconds,
		TotalTokens:          int64(s.TokensPerSecond),
		UpdatedAtEpochMillis: time.Now().UnixMilli(),
		CreatedAtEpochMillis: time.Now().UnixMilli(),
		IsSubagent:           s.IsSubagent,
		HostDetail:           &account,
	}
}

// DominantFlowPhase 计算多个阶段集合中的显性主导阶段
// 优先级严格为：STREAMING_BACK (5) > THINKING (4) > DISPATCHING (3) > COMPLETED/FINISHED (2) > FAILED/INTERRUPTED/CANCELLED (1) > UNKNOWN (0)
func DominantFlowPhase(phases []SessionFlowPhase) SessionFlowPhase {
	if len(phases) == 0 {
		return PhaseUnknown
	}

	phaseWeight := func(p SessionFlowPhase) int {
		switch p {
		case PhaseStreamingBack:
			return 5
		case PhaseThinking:
			return 4
		case PhaseDispatching:
			return 3
		case PhaseCompleted, PhaseFinished:
			return 2
		case PhaseFailed, PhaseInterrupted, PhaseCancelled:
			return 1
		default:
			return 0
		}
	}

	dominant := phases[0]
	maxWeight := phaseWeight(dominant)
	for _, p := range phases[1:] {
		w := phaseWeight(p)
		if w > maxWeight {
			dominant = p
			maxWeight = w
		}
	}
	return dominant
}
