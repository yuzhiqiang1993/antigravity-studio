package wire

type OutboundProxyRequest struct {
	TestBeforeSave bool   `json:"test_before_save,omitempty"`
	Mode           string `json:"mode,omitempty"`
	Protocol       string `json:"protocol,omitempty"`
	Host           string `json:"host,omitempty"`
	Port           int    `json:"port,omitempty"`
	Fallback       *bool  `json:"fallback_to_direct,omitempty"`
	Username       string `json:"username,omitempty"`
	Password       string `json:"password,omitempty"`
	PasswordEnv    string `json:"password_env,omitempty"`
	ClearAuth      bool   `json:"clear_auth"`
}

type GatewayPortRequest struct {
	Port    int  `json:"port"`
	Confirm bool `json:"confirm"`
}

type NodeCheckActionRequest struct {
	Action    string   `json:"action"` // start | cancel
	Direct    bool     `json:"direct,omitempty"`
	SourceIDs []string `json:"source_ids,omitempty"`
	KernelID  string   `json:"kernel_id,omitempty"`
	Ports     string   `json:"ports,omitempty"`
	RunID     int64    `json:"run_id,omitempty"`
}

type OfficialModelsRequest struct {
	ModelIDs []string `json:"model_ids"`
	Enable   *bool    `json:"enable"`
}

type TestModelRequest struct {
	Target          string `json:"target"`
	VariantID       string `json:"variant_id,omitempty"`
	CheckTools      bool   `json:"check_tools"`
	ToolProbeStream bool   `json:"tool_probe_stream,omitempty"`
	CheckFast       bool   `json:"check_fast,omitempty"`
	All             bool   `json:"all,omitempty"`
}

type ToggleBindingRequest struct {
	BindingID string `json:"binding_id"`
}

type RemoveProviderRequest struct {
	ProviderID string `json:"provider_id"`
	Confirm    bool   `json:"confirm"`
}

type FetchProviderRequest struct {
	ProviderID string `json:"provider_id"`
}

type ModelsSyncRequest struct {
	RetryUpstream bool `json:"retry_upstream,omitempty"`
}

type RemoveModelRequest struct {
	BindingID string `json:"binding_id"`
	Confirm   bool   `json:"confirm"`
}

type CompressionRequest struct {
	TargetType     string `json:"target_type"`
	TargetID       string `json:"target_id"`
	Enabled        *bool  `json:"enabled,omitempty"`
	MaxTokenLimit  *int64 `json:"max_token_limit,omitempty"`
	TokenThreshold *int64 `json:"token_threshold,omitempty"`
	Clear          bool   `json:"clear"`
}

type PricingSetRequest struct {
	TargetKey  string   `json:"target_key"`
	Mode       string   `json:"mode,omitempty"` // alias | custom | free
	AliasKey   string   `json:"alias_key,omitempty"`
	Input      *float64 `json:"input,omitempty"`
	Output     *float64 `json:"output,omitempty"`
	CacheRead  *float64 `json:"cache_read,omitempty"`
	CacheWrite *float64 `json:"cache_write,omitempty"`
	Reasoning  *float64 `json:"reasoning,omitempty"`
	Clear      bool     `json:"clear,omitempty"`
}
