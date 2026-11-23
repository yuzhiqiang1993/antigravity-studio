package model

import "strings"

// 内置子代理角色分类桶，用于在配置未明示具体 TypeName 时提供稳定易理解的路由与统计分组。
const (
	SubagentRoleResearch = "research"
	SubagentRoleCoder    = "coder"
	SubagentRoleAuditor  = "auditor"
	SubagentRoleBrowser  = "browser"
	SubagentRoleImage    = "image"
	SubagentRoleSelf     = "self"
)

// BuiltinSubagentRoleBuckets 定义展示与规则匹配顺序的内置标准子代理角色列表。
var BuiltinSubagentRoleBuckets = []string{
	SubagentRoleResearch,
	SubagentRoleCoder,
	SubagentRoleAuditor,
	SubagentRoleBrowser,
	SubagentRoleImage,
	SubagentRoleSelf,
}

// SubagentIdentity 描述单个子代理会话经磁盘元数据或请求上下文归一化后的血缘与角色身份。
type SubagentIdentity struct {
	IsSubagent            bool   `json:"is_subagent"`
	ParentSessionID       string `json:"parent_session_id,omitempty"`
	DirectParentSessionID string `json:"direct_parent_session_id,omitempty"`
	TypeName              string `json:"type_name,omitempty"`
	Role                  string `json:"role,omitempty"`
	RoleBucket            string `json:"role_bucket,omitempty"`
	SourceKind            string `json:"source_kind,omitempty"`
	SpawnStepIndex        int    `json:"spawn_step_index,omitempty"`
}

// ClassifySubagentRoleBucket 将宿主原始 TypeName 与 Role 文本归一为语义稳定的内置角色分类。
// 优先匹配特征明确的专业类型（image / browser / auditor / research / self），通用 worker 置后兜底为 coder。
func ClassifySubagentRoleBucket(typeName, role string) string {
	combined := strings.ToLower(strings.TrimSpace(typeName + " " + role))
	if combined == "" {
		return ""
	}
	if strings.Contains(combined, "image-generator") || strings.Contains(combined, "image_generator") || strings.Contains(combined, "image generator") {
		return SubagentRoleImage
	}
	if strings.Contains(combined, "browser") {
		return SubagentRoleBrowser
	}
	if strings.Contains(combined, "auditor") ||
		strings.Contains(combined, "reviewer") ||
		strings.Contains(combined, "challenger") ||
		strings.Contains(combined, "verifier") ||
		strings.Contains(combined, "spec_miner") ||
		strings.Contains(combined, "checker") {
		return SubagentRoleAuditor
	}
	if strings.Contains(combined, "research") ||
		strings.Contains(combined, "investigator") ||
		strings.Contains(combined, "explorer") ||
		strings.Contains(combined, "search") {
		return SubagentRoleResearch
	}
	if strings.EqualFold(strings.TrimSpace(typeName), "self") ||
		strings.Contains(combined, "orchestrator") ||
		strings.Contains(combined, "coordinator") {
		return SubagentRoleSelf
	}
	if strings.Contains(combined, "coder") ||
		strings.Contains(combined, "worker") ||
		strings.Contains(combined, "updater") ||
		strings.Contains(combined, "implement") ||
		strings.Contains(combined, "developer") {
		return SubagentRoleCoder
	}
	return ""
}

// NormalizeSubagentRuleMatch 规范化规则匹配表达式（"role:<bucket>" 或 "type:<typeName>"）。
func NormalizeSubagentRuleMatch(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if prefix, rest, ok := strings.Cut(trimmed, ":"); ok {
		cleanRest := strings.TrimSpace(rest)
		if cleanRest == "" {
			return ""
		}
		switch strings.ToLower(strings.TrimSpace(prefix)) {
		case "role":
			return "role:" + strings.ToLower(cleanRest)
		case "type":
			return "type:" + cleanRest
		default:
			return ""
		}
	}
	// 无前缀时，若命中内置角色桶名则归一化为 role:<bucket>，否则按精确 type:<name> 处理。
	lower := strings.ToLower(trimmed)
	for _, bucket := range BuiltinSubagentRoleBuckets {
		if lower == bucket {
			return "role:" + bucket
		}
	}
	return "type:" + trimmed
}

// SessionSubagentNode 描述主会话下单个派生的子代理节点（用于会话详情谱系树与统计拆解）。
type SessionSubagentNode struct {
	ID                   string  `json:"id"`
	ParentID             string  `json:"parent_id,omitempty"`
	RootID               string  `json:"root_id,omitempty"`
	Depth                int     `json:"depth"`
	Role                 string  `json:"role,omitempty"`
	TypeName             string  `json:"type_name,omitempty"`
	RoleBucket           string  `json:"role_bucket,omitempty"`
	Task                 string  `json:"task,omitempty"`
	ModelID              string  `json:"model_id,omitempty"`
	RequestedModelID     string  `json:"requested_model_id,omitempty"`
	DisplayModel         string  `json:"display_model,omitempty"`
	PolicyMatch          string  `json:"policy_match,omitempty"`
	Status               string  `json:"status"`
	ActionLabel          string  `json:"action_label,omitempty"`
	SourceKind           string  `json:"source_kind,omitempty"`
	SpawnStepIndex       int     `json:"spawn_step_index,omitempty"`
	UpdatedAtEpochMillis int64   `json:"updated_at_epoch_millis,omitempty"`
	DurationMs           int64   `json:"duration_ms,omitempty"`
	CallCount            int     `json:"call_count"`
	InputTokens          int64   `json:"input_tokens,omitempty"`
	OutputTokens         int64   `json:"output_tokens,omitempty"`
	CacheReadTokens      int64   `json:"cache_read_tokens,omitempty"`
	CacheWriteTokens     int64   `json:"cache_write_tokens,omitempty"`
	ReasoningTokens      int64   `json:"reasoning_tokens,omitempty"`
	TotalTokens          int64   `json:"total_tokens"`
	EstimatedCostUsd     float64 `json:"estimated_cost_usd"`
}

// SessionSubagentTree 描述指定主会话关联的完整子代理谱系与父子开销对比汇总。
type SessionSubagentTree struct {
	SessionID           string                `json:"session_id"`
	MainCalls           int                   `json:"main_calls"`
	MainTotalTokens     int64                 `json:"main_total_tokens"`
	MainCostUsd         float64               `json:"main_cost_usd"`
	SubagentCalls       int                   `json:"subagent_calls"`
	SubagentTotalTokens int64                 `json:"subagent_total_tokens"`
	SubagentCostUsd     float64               `json:"subagent_cost_usd"`
	CombinedTotalTokens int64                 `json:"combined_total_tokens"`
	CombinedCostUsd     float64               `json:"combined_cost_usd"`
	ActiveCount         int                   `json:"active_count"`
	Nodes               []SessionSubagentNode `json:"nodes"`
}
