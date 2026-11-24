package model

// SessionSourceType 来源类型
type SessionSourceType = string

const (
	SessionSourceIDE           SessionSourceType = "ide"
	SessionSourceStandaloneApp SessionSourceType = "standalone_app"
	SessionSourceCLI           SessionSourceType = "cli"
	SessionSourceVSCode        SessionSourceType = "vscode"
	// 以下为历史保留常量（四宿主边界内不再新增解析映射；前端历史引用随 M4/M5 统筹收敛）。
	SessionSourceIntelliJ      SessionSourceType = "intellij_idea"
	SessionSourceAndroidStudio SessionSourceType = "android_studio"
	SessionSourceXcode         SessionSourceType = "xcode"
	SessionSourceZed           SessionSourceType = "zed"
	SessionSourceJetBrains     SessionSourceType = "jetbrains"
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
	// SourceHosts is the filterable union of explicit references and inferred hosts.
	SourceHosts []string `json:"source_hosts"`
	// SourceInferredHosts is a subset of SourceHosts lacking an explicit reference.
	SourceInferredHosts []string `json:"source_inferred_hosts"`
	// SourceInferred conservatively marks the entire row for older clients.
	SourceInferred            bool   `json:"source_inferred"`
	SourceDetectionIncomplete bool   `json:"source_detection_incomplete"`
	ClientSourceName          string `json:"client_source_name,omitempty"`
	WorkspacePath             string `json:"workspace_path"`
	WorkspaceName             string `json:"workspace_name"`
	StepCount                 int               `json:"step_count"`
	ModelCallCount            int               `json:"model_call_count,omitempty"`
	TotalTokens               int64             `json:"total_tokens"`
	ContextTokens             int64             `json:"context_tokens,omitempty"`
	ContextBreakdown          *ContextBreakdown `json:"context_breakdown,omitempty"`
	LastModelID               string            `json:"last_model_id,omitempty"`
	UpdatedAtEpochMillis      int64  `json:"updated_at_epoch_millis"`
	CreatedAtEpochMillis      int64  `json:"created_at_epoch_millis"`
	SizeBytes                 int64  `json:"size_bytes"`
	IsAbnormal                bool   `json:"is_abnormal"`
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
