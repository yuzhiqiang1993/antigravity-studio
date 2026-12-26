package model

import "strings"

// IsValidSessionID 过滤明显非法的会话 ID。
func IsValidSessionID(id string) bool {
	if len(id) < 8 || len(id) > 128 {
		return false
	}
	for _, ch := range id {
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') || ch == '-' || ch == '_' {
			continue
		}
		return false
	}
	return true
}

// NormalizeConversationID 将新会话占位符视作空绑定，无效非空 ID 则拒绝。
func NormalizeConversationID(raw string) (string, bool) {
	id := strings.TrimSpace(raw)
	switch strings.ToLower(id) {
	case "", "conversation", "new", "new-chat", "new_chat", "default", "placeholder", "null", "undefined":
		return "", true
	}
	if !IsValidSessionID(id) {
		return "", false
	}
	return id, true
}

// SessionSourceType 来源类型
type SessionSourceType = string

const (
	SessionSourceIDE           SessionSourceType = "ide"
	SessionSourceStandaloneApp SessionSourceType = "standalone_app"
	SessionSourceCLI           SessionSourceType = "cli"
	SessionSourceVSCode        SessionSourceType = "vscode"
)

// SessionSortOrder 排序规则
type SessionSortOrder = string

const (
	SessionSortOrderRecent       SessionSortOrder = "recent"
	SessionSortOrderInteractions SessionSortOrder = "interactions"
	SessionSortOrderTitle        SessionSortOrder = "title"
)

// SessionItem 会话核心实体
type SessionItem struct {
	ID         string            `json:"id"`
	Title      string            `json:"title"`
	SourceType SessionSourceType `json:"source_type"`
	// 标题来自消息、历史记录或任务正文时，仅供 Studio 原有列表显示。
	TitleFromContent bool `json:"-"`
	// SourceHosts is the filterable union of explicit references and inferred hosts.
	SourceHosts []string `json:"source_hosts"`
	// SourceInferredHosts is a subset of SourceHosts lacking an explicit reference.
	SourceInferredHosts []string `json:"source_inferred_hosts"`
	// SourceInferred conservatively marks the entire row for older clients.
	SourceInferred            bool              `json:"source_inferred"`
	SourceDetectionIncomplete bool              `json:"source_detection_incomplete"`
	ClientSourceName          string            `json:"client_source_name,omitempty"`
	WorkspacePath             string            `json:"workspace_path"`
	WorkspaceName             string            `json:"workspace_name"`
	StepCount                 int               `json:"step_count"`
	ModelCallCount            int               `json:"model_call_count,omitempty"`
	TotalTokens               int64             `json:"total_tokens"`
	ContextTokens             int64             `json:"context_tokens,omitempty"`
	ContextBreakdown          *ContextBreakdown `json:"context_breakdown,omitempty"`
	LastModelID               string            `json:"last_model_id,omitempty"`
	UpdatedAtEpochMillis      int64             `json:"updated_at_epoch_millis"`
	CreatedAtEpochMillis      int64             `json:"created_at_epoch_millis"`
	SizeBytes                 int64             `json:"size_bytes"`
	IsAbnormal                bool              `json:"is_abnormal"`
	// IsEmpty 无对话内容（无转录日志）的空壳会话：IDE 建了会话却从未发过消息。
	IsEmpty             bool     `json:"is_empty"`
	IsPinned            bool     `json:"is_pinned"`
	IsSubagent          bool     `json:"is_subagent"`
	SubagentCount       int      `json:"subagent_count,omitempty"`
	ActiveSubagentCount int      `json:"active_subagent_count,omitempty"`
	WorkspacePaths      []string `json:"workspace_paths"`
	BrainPath           string   `json:"brain_path"`
	HostDetail          *string  `json:"host_detail,omitempty"`
	IsRelay             bool     `json:"is_relay"`
}

// SessionCatalogResult 携带会话列表和本次来源检测的完整性状态。
// Items 始终为数组，来源检测不完整不代表会话列表为空或读取失败。
type SessionCatalogResult struct {
	Items                     []SessionItem `json:"items"`
	SourceDetectionIncomplete bool          `json:"source_detection_incomplete"`
}

// SessionFilter 会话查询与过滤参数
type SessionFilter struct {
	Query             string             `json:"query"`
	SourceType        *SessionSourceType `json:"source_type,omitempty"`
	SelectedWorkspace *string            `json:"selected_workspace,omitempty"`
	GroupByPath       bool               `json:"group_by_path"`
	SortOrder         SessionSortOrder   `json:"sort_order"`
}

// 会话删除进度阶段常量。
const (
	SessionDeletePhasePreparing     = "preparing"
	SessionDeletePhaseDeletingFiles = "deleting_files"
	SessionDeletePhaseSyncingHosts  = "syncing_hosts"
	SessionDeletePhaseNotifyingHost = "notifying_hosts"
	SessionDeletePhaseDone          = "done"
)

// SessionDeleteProgress 描述单条或批量会话删除的实时阶段与进度。
type SessionDeleteProgress struct {
	Phase     string `json:"phase"`
	Completed int    `json:"completed"`
	Total     int    `json:"total"`
	Batch     bool   `json:"batch"`
}
