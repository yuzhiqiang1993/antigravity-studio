package model

// ContextBreakdown 记录上下文用量的五大分类明细（对齐 Antigravity 官方上下文用量面板）
type ContextBreakdown struct {
	// 各类别 Token 数
	SystemPromptTokens int64 `json:"system_prompt_tokens"`
	ToolsTokens        int64 `json:"tools_tokens"`
	MessagesTokens     int64 `json:"messages_tokens"`
	McpTokens          int64 `json:"mcp_tokens"`
	SkillsTokens       int64 `json:"skills_tokens"`
	TotalTokens        int64 `json:"total_tokens"`
	ContextLimit       int64 `json:"context_limit"`

	// 各类别占总上下文窗口的百分比（如 3.5 代表 3.5%）
	SystemPromptPct float64 `json:"system_prompt_pct"`
	ToolsPct        float64 `json:"tools_pct"`
	MessagesPct     float64 `json:"messages_pct"`
	McpPct          float64 `json:"mcp_pct"`
	SkillsPct       float64 `json:"skills_pct"`
	TotalPct        float64 `json:"total_pct"`
}
