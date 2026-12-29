package model

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"

type ProviderProtocol = string

const (
	ProtocolOpenAIChatCompletions ProviderProtocol = "openai_chat_completions"
	ProtocolAnthropicMessages     ProviderProtocol = "anthropic_messages"
	ProtocolGeminiGenerateContent ProviderProtocol = "gemini_generate_content"
	ProtocolOpenAIResponses       ProviderProtocol = "openai_responses"
)

func SupportsPromptCacheKey(protocol ProviderProtocol) bool {
	return protocol == ProtocolOpenAIChatCompletions || protocol == ProtocolOpenAIResponses
}

// PresetCategory 预设分类
type PresetCategory string

const (
	PresetCategoryAll         PresetCategory = "ALL"
	PresetCategoryAggregator  PresetCategory = "AGGREGATOR"
	PresetCategoryRecommended PresetCategory = "RECOMMENDED"
	PresetCategoryOfficial    PresetCategory = "OFFICIAL"
	PresetCategoryLocalCustom PresetCategory = "LOCAL_CUSTOM"
)

// ProviderPresetTemplate 服务商预设模板定义
type ProviderPresetTemplate struct {
	ID             string           `json:"id"`
	Name           string           `json:"name"`
	NameEn         string           `json:"name_en"`
	Protocol       string           `json:"protocol"` // "openai_chat_completions", "anthropic_messages", "gemini_generate_content"
	DefaultBaseURL string           `json:"default_base_url"`
	Description    string           `json:"description"`
	DescriptionEn  string           `json:"description_en"`
	Categories     []PresetCategory `json:"categories"`
	PlaceholderKey string           `json:"placeholder_key"`
	IconChar       string           `json:"icon_char"`
	IconColor      string           `json:"icon_color"`
	TagText        string           `json:"tag_text"`
	TagType        string           `json:"tag_type"` // "OFFICIAL", "AGGREGATOR", "LOCAL", "CUSTOM"
	IsCustomCard   bool             `json:"is_custom_card"`
}

// Provider 自定义 Provider 配置（兼容 config.v2.json 中的 providers 数组）
type Provider struct {
	ID                  string            `json:"id"`
	Name                string            `json:"name"`
	Protocol            ProviderProtocol  `json:"protocol"`
	BaseURL             string            `json:"base_url"`
	ModelsEndpoint      *string           `json:"models_endpoint,omitempty"`
	GenerateEndpoint    *string           `json:"generate_endpoint,omitempty"`
	APIKey              *string           `json:"api_key,omitempty"`
	Headers             map[string]string `json:"headers,omitempty"`
	HeaderOverrides     map[string]string `json:"header_overrides,omitempty"`
	ConnectTimeoutMs    int64             `json:"connect_timeout_ms"`
	RequestTimeoutMs    int64             `json:"request_timeout_ms"`
	StreamIdleTimeoutMs int64             `json:"stream_idle_timeout_ms"`
	MaxRetries          int               `json:"max_retries"`
	RetryDelayMs        int64             `json:"retry_delay_ms"`
	Enabled             bool              `json:"enabled"`
	SendPromptCacheKey  bool              `json:"send_prompt_cache_key,omitempty"`
	// Google Cloud（Vertex AI）服务账号鉴权：凭据文件路径优先于 API Key 中粘贴的服务账号 JSON；
	// 项目 ID 为空时取凭据中的 project_id，位置为空时按 API 地址推断（默认 global）。
	CredentialsFile *string `json:"credentials_file,omitempty"`
	GCPProjectID    *string `json:"gcp_project_id,omitempty"`
	GCPLocation     *string `json:"gcp_location,omitempty"`
}

// GoogleCredentialsFileInfo 服务账号凭据文件的非敏感摘要，供配置界面自动填充（不含私钥）。
type GoogleCredentialsFileInfo struct {
	Path        string `json:"path"`
	ProjectID   string `json:"project_id"`
	ClientEmail string `json:"client_email"`
}

// ProviderConfig 保持向后兼容别名
type ProviderConfig = Provider

type CanonicalModel struct {
	CanonicalModelID string   `json:"canonical_model_id"`
	ProviderVendor   string   `json:"provider_vendor"`
	BaseModelID      *string  `json:"base_model_id,omitempty"`
	Version          *string  `json:"version,omitempty"`
	DisplayName      string   `json:"display_name"`
	PricingAliases   []string `json:"pricing_aliases"`
}

type ModelRole = string

const (
	ModelRoleAgent           ModelRole = "agent"
	ModelRoleImageGeneration ModelRole = "image_generation"
)

type ModelModality = string

const (
	ModelModalityImage ModelModality = "image"
	ModelModalityAudio ModelModality = "audio"
	ModelModalityVideo ModelModality = "video"
)

type ReasoningLevel = string

const (
	ReasoningLevelOff      ReasoningLevel = "off"
	ReasoningLevelLow      ReasoningLevel = "low"
	ReasoningLevelMedium   ReasoningLevel = "medium"
	ReasoningLevelHigh     ReasoningLevel = "high"
	ReasoningLevelXHigh    ReasoningLevel = "x_high"
	ReasoningLevelMax      ReasoningLevel = "max"
	ReasoningLevelAdaptive ReasoningLevel = "adaptive"
	ReasoningLevelAuto     ReasoningLevel = "auto"
)

type ReasoningCapability struct {
	Supported         *bool                     `json:"supported,omitempty"`
	ThinkingBudget    *int                      `json:"thinking_budget,omitempty"`
	MinThinkingBudget *int                      `json:"min_thinking_budget,omitempty"`
	Levels            map[string]jsonwire.Value `json:"levels,omitempty"`
	Type              *string                   `json:"type,omitempty"`
}

type ModelCapabilities struct {
	Roles            []ModelRole         `json:"roles"`
	InputModalities  []ModelModality     `json:"input_modalities"`
	OutputModalities []ModelModality     `json:"output_modalities"`
	Tools            bool                `json:"tools"`
	InputMimeTypes   []string            `json:"input_mime_types"`
	Reasoning        ReasoningCapability `json:"reasoning"`
}

// RestoreVisionTextInput 兼容旧版控制面开启视觉时只写入 image 的对话绑定。
// 只有服务商明确报告支持文本输入才补齐，保留已配置输入和输出的模型限制。
func (c *ModelCapabilities) RestoreVisionTextInput(reportsText bool) {
	if reportsText && len(c.OutputModalities) == 0 && len(c.InputModalities) == 1 &&
		c.InputModalities[0] == ModelModalityImage && ContainsTrimmedFold(c.Roles, ModelRoleAgent) {
		c.InputModalities = []string{"text", ModelModalityImage}
	}
}

type TokenLimitSource = string

const (
	TokenLimitSourceCatalog    TokenLimitSource = "catalog"
	TokenLimitSourceConfigured TokenLimitSource = "configured"
)

type ModelTokenLimits struct {
	ContextWindow          *int64           `json:"context_window,omitempty"`
	ContextWindowSource    TokenLimitSource `json:"context_window_source"`
	InputTokenLimit        *int64           `json:"input_token_limit,omitempty"`
	InputTokenLimitSource  TokenLimitSource `json:"input_token_limit_source"`
	OutputTokenLimit       *int64           `json:"output_token_limit,omitempty"`
	OutputTokenLimitSource TokenLimitSource `json:"output_token_limit_source"`
}

type IdentityResolution struct {
	Status     string `json:"status"`     // "resolved", "unresolved", "conflict"
	Source     string `json:"source"`     // "official_provider_model", "provider_catalog", "user_configured", etc.
	Confidence string `json:"confidence"` // "exact", "registered", "unknown"
}

type ProviderModelBinding struct {
	BindingID          string                  `json:"binding_id"`
	ProviderConfigID   string                  `json:"provider_config_id"`
	ProviderModelID    string                  `json:"provider_model_id"`
	CanonicalModelID   *string                 `json:"canonical_model_id"`
	ProviderVendor     string                  `json:"provider_vendor"`
	DisplayName        string                  `json:"display_name"`
	IdentityResolution IdentityResolution      `json:"identity_resolution"`
	Source             string                  `json:"source"` // "official", "byok"
	Capabilities       ModelCapabilities       `json:"capabilities"`
	TokenLimits        ModelTokenLimits        `json:"token_limits"`
	CompressionPolicy  *ModelCompressionPolicy `json:"compression_policy,omitempty"`
	Tokenizer          jsonwire.Value          `json:"tokenizer,omitempty"`
	ShowFast           bool                    `json:"show_fast,omitempty"` // 额外公布 Fast 变体，保持普通变体不变。
	Enabled            bool                    `json:"enabled"`
}

type ModelVariantKind = string

const (
	ModelVariantDirect           ModelVariantKind = "direct"
	ModelVariantReasoningVariant ModelVariantKind = "reasoning_variant"
	ModelVariantTiered           ModelVariantKind = "tiered"
)

type ReasoningProfile struct {
	Level           *ReasoningLevel `json:"level,omitempty"`
	Mapping         jsonwire.Value  `json:"mapping,omitempty"`
	BudgetTokens    *int            `json:"budget_tokens,omitempty"`
	MinBudgetTokens *int            `json:"min_budget_tokens,omitempty"`
	Source          string          `json:"source"`
}

type ModelRouteVariant struct {
	VariantID            string            `json:"variant_id"`
	BindingID            *string           `json:"binding_id,omitempty"`
	CatalogModelID       string            `json:"catalog_model_id"`
	RuntimeModelID       string            `json:"runtime_model_id"`
	DisplayName          string            `json:"display_name"`
	Kind                 ModelVariantKind  `json:"kind"`
	Fast                 bool              `json:"fast,omitempty"`
	ReasoningProfile     *ReasoningProfile `json:"reasoning_profile,omitempty"`
	TierMemberVariantIDs []string          `json:"tier_member_variant_ids"`
	Enabled              bool              `json:"enabled"`
}

type CompressionPolicyTargetType = string

const (
	CompressionTargetOfficialCatalog CompressionPolicyTargetType = "official_catalog_model"
	CompressionTargetProviderBinding CompressionPolicyTargetType = "provider_model_binding"
	CompressionTargetModelRoute      CompressionPolicyTargetType = "model_route_variant"
)

type CustomModelCheckpointRetryConfig struct {
	MaxRetries             int   `json:"max_retries"`
	InitialSleepDurationMs int64 `json:"initial_sleep_duration_ms"`
	ExponentialMultiplier  int   `json:"exponential_multiplier"`
	IncludeErrorFeedback   bool  `json:"include_error_feedback"`
}

type ModelCompressionPolicy struct {
	Enabled                      bool                             `json:"enabled"`
	CheckpointModel              string                           `json:"checkpoint_model"`
	Strategy                     string                           `json:"strategy"`
	MaxOverheadRatio             string                           `json:"max_overhead_ratio"`
	MovingWindowSize             string                           `json:"moving_window_size"`
	UseLastPlannerModel          bool                             `json:"use_last_planner_model"`
	IsSync                       bool                             `json:"is_sync"`
	MaxUserRequests              int                              `json:"max_user_requests"`
	IncludeLastUserMessage       bool                             `json:"include_last_user_message"`
	IncludeConversationLog       bool                             `json:"include_conversation_log"`
	IncludeRunningTaskSnapshots  bool                             `json:"include_running_task_snapshots"`
	IncludeSubagentSnapshots     bool                             `json:"include_subagent_snapshots"`
	IncludeArtifactSnapshots     bool                             `json:"include_artifact_snapshots"`
	UseModelReportedTokenCount   bool                             `json:"use_model_reported_token_count,omitempty"`
	SessionSummaryPromptOverride string                           `json:"session_summary_prompt_override,omitempty"`
	RetryConfig                  CustomModelCheckpointRetryConfig `json:"retry_config"`
	TokenThreshold               int64                            `json:"token_threshold"`
	MaxTokenLimit                int64                            `json:"max_token_limit"`
	MaxOutputTokens              int64                            `json:"max_output_tokens"`
}

type ModelCompressionPolicyAssignment struct {
	TargetType CompressionPolicyTargetType `json:"target_type"`
	TargetID   string                      `json:"target_id"`
	Policy     ModelCompressionPolicy      `json:"policy"`
}

type ModelPreset struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Vendor      string `json:"vendor"`
	Description string `json:"description"`
	Enabled     bool   `json:"enabled"`
}

type ModelTestRequest struct {
	BindingID string `json:"binding_id,omitempty"`
	ModelID   string `json:"model_id,omitempty"`
	Prompt    string `json:"prompt,omitempty"`
	AccountID string `json:"account_id,omitempty"`
	// CheckTools 仅对单个 BYOK 模型执行两轮工具探测。
	CheckTools bool `json:"check_tools,omitempty"`
	// ToolProbeStream 仅在 CheckTools 开启时让两轮探测使用 SSE。
	ToolProbeStream bool `json:"tool_probe_stream,omitempty"`
	// CheckFast 仅对单个支持 Fast 的 BYOK 模型发起真实 Fast 加速档探测（不自动降级）。
	CheckFast bool `json:"check_fast,omitempty"`
	// VariantID 可选指定已保存的路由变体（按绑定与变体档位测试）。
	VariantID string `json:"variant_id,omitempty"`
}

type ModelTestResult struct {
	BindingID  string `json:"binding_id"`
	Status     string `json:"status"` // "success", "error", "pending"
	LatencyMs  int64  `json:"latency_ms"`
	StatusCode int    `json:"status_code,omitempty"`
	Error      string `json:"error,omitempty"`
	Message    string `json:"message,omitempty"`
	// RequestedServiceTier 探测时申请的服务档位（如 priority）。
	RequestedServiceTier string `json:"requested_service_tier,omitempty"`
	// ResponseServiceTier 服务商实际回报的服务档位（如 priority / default）。
	ResponseServiceTier string `json:"response_service_tier,omitempty"`
	// ServiceTierStatus 加速档核验结果：confirmed / default / unreported / other。
	ServiceTierStatus string `json:"service_tier_status,omitempty"`
	// ReasoningLevel 探测时携带的推理档位（若指定了变体）。
	ReasoningLevel string `json:"reasoning_level,omitempty"`
}
