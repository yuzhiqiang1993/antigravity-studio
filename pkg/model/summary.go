package model

// SystemSummaryDTO 系统运行与网关概览汇总强类型契约。
type SystemSummaryDTO struct {
	TotalRequests           int64  `json:"total_requests"`
	TodayRequests           int64  `json:"today_requests"`
	TotalTokens             int64  `json:"total_tokens"`
	ProxyPort               int    `json:"proxy_port"`
	IsRunning               bool   `json:"is_running"`
	WindowVisible           bool   `json:"window_visible"`
	AccountCount            int    `json:"account_count"`
	RelayPoolCount          int    `json:"relay_pool_count"`
	RelayPoolDisabledReason string `json:"relay_pool_disabled_reason"`
	ActiveReqs              int    `json:"active_reqs"`
	AvgLatency              string `json:"avg_latency"`
	Strategy                string `json:"strategy"`
	ModelDispatchEnabled    bool   `json:"model_dispatch_enabled"`
	HasModelDispatchRules   bool   `json:"has_model_dispatch_rules"`
}
