package model

// SelectionPreviewRequest 仅用于本机调度草稿试算，空会话表示新请求。
type SelectionPreviewRequest struct {
	ModelID       string                 `json:"model_id"`
	HostAccountID string                 `json:"host_account_id"`
	SessionID     string                 `json:"session_id,omitempty"`
	Config        AccountPoolRelayConfig `json:"config"`
}

// SelectionPreview 不返回凭据、内部租约或可用于执行调度的对象。
type SelectionPreview struct {
	SelectedID string                  `json:"selected_id,omitempty"`
	ReasonCode SelectionReasonCode     `json:"reason_code,omitempty"`
	Family     string                  `json:"family,omitempty"`
	Entries    []SelectionPreviewEntry `json:"entries"`
}

type SelectionPreviewEntry struct {
	AccountID string `json:"account_id"`
	Blocked   string `json:"blocked,omitempty"`
	Until     int64  `json:"until,omitempty"`
	Relaxed   bool   `json:"relaxed,omitempty"`
}

const (
	PreviewDisabled     = "disabled"
	PreviewDirect       = "direct_only"
	PreviewActiveHost   = "other_host"
	PreviewModel        = "model"
	PreviewCredential   = "credential"
	PreviewExcluded     = "excluded"
	PreviewQuota        = "quota"
	PreviewExhausted    = "exhausted"
	PreviewThreshold    = "threshold"
	PreviewCooling      = "cooldown"
	PreviewBreaker      = "breaker"
	PreviewModelCooling = "model_cooldown"
)
