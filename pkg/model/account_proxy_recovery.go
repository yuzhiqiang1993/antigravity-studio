package model

// AccountProxyRecoveryCandidate 描述一条脱敏的本机可用代理恢复候选（融合本机监听端口与最近一次节点体检结果，绝不含凭据）。
type AccountProxyRecoveryCandidate struct {
	Label       string                `json:"label"`
	Source      string                `json:"source"`
	Protocol    OutboundProxyProtocol `json:"protocol"`
	Host        string                `json:"host"`
	Port        int                   `json:"port"`
	Region      string                `json:"region,omitempty"`
	Timezone    string                `json:"timezone,omitempty"`
	Reachable   bool                  `json:"reachable"`
	NodeName    string                `json:"node_name,omitempty"`
	LatencyMs   int64                 `json:"latency_ms,omitempty"`
	Recommended bool                  `json:"recommended,omitempty"`
	IsCurrent   bool                  `json:"is_current,omitempty"`
}

// AccountProxyRecoveryPlan 汇总单个账号的代理故障信号、绑定托管浏览器与一键修复候选列表。
type AccountProxyRecoveryPlan struct {
	AccountID             string                          `json:"account_id"`
	ConsecutiveFailures   int                             `json:"consecutive_failures"`
	CurrentProxy          *AccountProxyConfig             `json:"current_proxy,omitempty"`
	BoundBrowserProfileID string                          `json:"bound_browser_profile_id,omitempty"`
	BoundBrowserName      string                          `json:"bound_browser_name,omitempty"`
	HasNodeCheckResult    bool                            `json:"has_node_check_result"`
	Candidates            []AccountProxyRecoveryCandidate `json:"candidates"`
}

// ApplyAccountProxyFixRequest 一次提交账号专属代理替换及可选的绑定托管浏览器联动同步。
type ApplyAccountProxyFixRequest struct {
	AccountID          string                `json:"account_id"`
	Protocol           OutboundProxyProtocol `json:"protocol"`
	Host               string                `json:"host"`
	Port               int                   `json:"port"`
	Username           *string               `json:"username,omitempty"`
	Password           *string               `json:"password,omitempty"`
	Region             string                `json:"region,omitempty"`
	SyncBrowserProfile bool                  `json:"sync_browser_profile"`
}

// ApplyAccountProxyFixResult 返回代理修复与托管浏览器联动同步的实际结果。
type ApplyAccountProxyFixResult struct {
	AccountID          string `json:"account_id"`
	ProxyApplied       bool   `json:"proxy_applied"`
	BrowserSynced      bool   `json:"browser_synced"`
	BrowserProfileName string `json:"browser_profile_name,omitempty"`
}
