package model

// 供应商模型发现契约。
//
// 对齐 CMP `DiscoveredModelInfo` 与 `ProviderAdapter.ModelCatalogResult`：
// 拉取上游 `/models` 后返回真实模型列表与元数据，解析失败时保留原始报文便于排查。

// DiscoveredModelInfo 从上游模型列表中发现的一个模型。
type DiscoveredModelInfo struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name,omitempty"`
	Vendor      string `json:"vendor,omitempty"`

	ContextWindow    *int `json:"context_window,omitempty"`
	MaxTokens        *int `json:"max_tokens,omitempty"`
	InputTokenLimit  *int `json:"input_token_limit,omitempty"`
	OutputTokenLimit *int `json:"output_token_limit,omitempty"`

	SupportsVision    *bool `json:"supports_vision,omitempty"`
	SupportsTools     *bool `json:"supports_tools,omitempty"`
	SupportsReasoning *bool `json:"supports_reasoning,omitempty"`

	DefaultReasoningLevel    string                      `json:"default_reasoning_level,omitempty"`
	SupportedReasoningLevels []string                    `json:"supported_reasoning_levels,omitempty"`
	ThinkingBudget           *int                        `json:"thinking_budget,omitempty"`
	MinThinkingBudget        *int                        `json:"min_thinking_budget,omitempty"`
	ReasoningMappings        map[string]ReasoningMapping `json:"reasoning_mappings,omitempty"`

	InputModalities  []string `json:"input_modalities,omitempty"`
	OutputModalities []string `json:"output_modalities,omitempty"`
}

// ProviderModelCatalogResult 模型目录拉取结果。
//
// ErrorMessage 非空表示拉取失败（HTTP 非 2xx、网络异常或无法解析），
// 此时 RawBody 仍可能带有上游原始响应，供「原始报文审查」使用。
type ProviderModelCatalogResult struct {
	Models       []DiscoveredModelInfo `json:"models"`
	RawBody      string                `json:"raw_body,omitempty"`
	ErrorMessage string                `json:"error_message,omitempty"`
	ErrorHint    string                `json:"error_hint,omitempty"`
	Endpoint     string                `json:"endpoint,omitempty"`
	StatusCode   int                   `json:"status_code,omitempty"`
}
