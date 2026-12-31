package model

import (
	"strings"
	"time"
)

// SessionFlowPhase 表示在途请求的状态机阶段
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
	RequestedModelID   string              `json:"requested_model_id,omitempty"`
	RuntimeModelID     string              `json:"runtime_model_id,omitempty"`
	UpstreamModelID    string              `json:"upstream_model_id,omitempty"`
	ResponseModelID    string              `json:"response_model_id,omitempty"`
	RoutingStrategy    string              `json:"routing_strategy,omitempty"`
	DecisionReasonCode SelectionReasonCode `json:"decision_reason_code,omitempty"`
	DecisionReason     string              `json:"decision_reason,omitempty"`
	HostAccountEmail   string              `json:"host_account_email,omitempty"`
	ProviderName       string              `json:"provider_name,omitempty"`
	IsRelayed          bool                `json:"is_relayed,omitempty"`
	StatusCode         int                 `json:"status_code,omitempty"`
}

// ActiveSessionNodeState 表示展示在拓扑上的单条在途会话状态
type ActiveSessionNodeState struct {
	SessionAttribution
	SessionID           string            `json:"session_id"`
	SessionTitle        string            `json:"session_title,omitempty"`
	SourceHost          string            `json:"source_host"` // app, vscode, cli, ide
	ClientSourceName    string            `json:"client_source_name,omitempty"`
	AccountEmail        string            `json:"account_email"`
	AccountID           string            `json:"account_id,omitempty"`
	IsOfficial          bool              `json:"is_official"`
	ModelName           string            `json:"model_name"`
	QuotaBadgeText      string            `json:"quota_badge_text"`
	TokensPerSecond     float64           `json:"tokens_per_second"`
	TimeToFirstTokenMs  int64             `json:"time_to_first_token_ms"`
	StartedAtMs         int64             `json:"started_at_ms,omitempty"`
	ElapsedSeconds      int               `json:"elapsed_seconds"`
	TokenCount          int64             `json:"token_count,omitempty"`
	ContextTokens       int64             `json:"context_tokens,omitempty"`
	ContextBreakdown    *ContextBreakdown `json:"context_breakdown,omitempty"`
	FlowPhase           SessionFlowPhase  `json:"flow_phase"`
	ActionKind          string            `json:"action_kind,omitempty"`
	ActionLabel         string            `json:"action_label,omitempty"`
	ActionStartedAtMs   int64             `json:"action_started_at_ms,omitempty"`
	ToolCallName        string            `json:"tool_call_name,omitempty"`
	ActionTarget        string            `json:"action_target,omitempty"`
	BackgroundTaskCount int               `json:"background_task_count,omitempty"`
	ExitAlpha           float64           `json:"exit_alpha"`
	IsRetiring          bool              `json:"is_retiring"`
	IsSubagent          bool              `json:"is_subagent"`
	ParentSessionID     string            `json:"parent_session_id,omitempty"`
	SubagentTask        string            `json:"subagent_task,omitempty"`
	SubagentTypeName    string            `json:"subagent_type_name,omitempty"`
	SubagentRole        string            `json:"subagent_role,omitempty"`
	SubagentRoleBucket  string            `json:"subagent_role_bucket,omitempty"`
	SubagentPolicyMatch string            `json:"subagent_policy_match,omitempty"`
	RequestID           string            `json:"request_id"`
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
		TotalTokens:          s.TokenCount,
		ContextTokens:        s.ContextTokens,
		ContextBreakdown:     s.ContextBreakdown,
		LastModelID:          s.ModelName,
		UpdatedAtEpochMillis: time.Now().UnixMilli(),
		CreatedAtEpochMillis: time.Now().UnixMilli(),
		IsSubagent:           s.IsSubagent,
		HostDetail:           &account,
	}
}

// ActiveSessionCount 总览和托盘浮窗都展示宿主接力的本地步骤，退场节点仅用于动画。
func ActiveSessionCount(rows []ActiveSessionNodeState) int {
	count := 0
	for i := range rows {
		if !rows[i].IsRetiring {
			count++
		}
	}
	return count
}

// TrayTitleSessionCount 菜单栏保留后台任务，跳过短暂的本地工具和步骤。
func TrayTitleSessionCount(rows []ActiveSessionNodeState) int {
	count := 0
	for i := range rows {
		row := &rows[i]
		if !row.IsRetiring && row.ActionKind != "local_tool" && row.ActionKind != "wait_confirm" && !strings.HasPrefix(row.RequestID, "local_step_") {
			count++
		}
	}
	return count
}

// IsLocalExecutionActionKind 标记本地工具、等待确认与后台任务。此类活动显示在拓扑中，不代表官方请求仍在途。
func IsLocalExecutionActionKind(kind string) bool {
	return kind == "local_tool" || kind == "wait_confirm" || kind == "background_task"
}

// IsComposerAuxiliaryAction 区分单独计费的辅助请求与主会话的在途状态。
func IsComposerAuxiliaryAction(kind string) bool {
	return kind == "prompt_optimize" || kind == "prompt_prediction" || kind == "title_generation"
}
