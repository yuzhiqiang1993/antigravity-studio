package model

import (
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// HostCDPState 宿主 CDP 注入就绪状态枚举
type HostCDPState = string

const (
	HostCDPStateNotInstalled  HostCDPState = "not_installed"
	HostCDPStateNotRunning    HostCDPState = "not_running"
	HostCDPStateDebugDisabled HostCDPState = "debug_disabled"
	HostCDPStateReady         HostCDPState = "ready"
	HostCDPStateInjected      HostCDPState = "injected"
)

// HostCDPStatus 单端宿主的 CDP 调试端口
type HostCDPStatus struct {
	HostType       HostType     `json:"host_type"`
	Name           string       `json:"name"`
	IsInstalled    bool         `json:"is_installed"`
	IsRunning      bool         `json:"is_running"`
	DebugEnabled   bool         `json:"debug_enabled"`
	DebugPort      int          `json:"debug_port,omitempty"`
	ArgvConfigured bool         `json:"argv_configured"`
	ArgvPath       string       `json:"argv_path,omitempty"`
	NeedsRestart   bool         `json:"needs_restart"`
	TargetCount    int          `json:"target_count"`
	InjectedCount  int          `json:"injected_count"`
	IsInjected     bool         `json:"is_injected"`
	State          HostCDPState `json:"state"`
	LastError      string       `json:"last_error,omitempty"`
}

// PromptOptimizeStyle 提示词增强优化风格（当前固定为简洁明了）
type PromptOptimizeStyle = string

const (
	PromptOptimizeStyleConcise PromptOptimizeStyle = "concise"
)

// PromptOptimizeCustomPromptMaxRunes 限制用户自定义提示词优化附加指令的最大字符数。
const PromptOptimizeCustomPromptMaxRunes = 1500

// ComposerHUDConfig 宿主 Composer HUD 热注入与提示词优化偏好配置
type ComposerHUDConfig struct {
	AutoInject               bool                      `json:"auto_inject"`
	HideOctopus              bool                      `json:"hide_octopus,omitempty"`
	HideFileActions          bool                      `json:"hide_file_actions,omitempty"`
	HidePoolQuota            bool                      `json:"hide_pool_quota,omitempty"`
	PoolSidebar              *ComposerHUDSidebarConfig `json:"pool_sidebar,omitempty"`
	PetSizeScale             int                       `json:"pet_size_scale,omitempty"`
	PetSpeedScale            int                       `json:"pet_speed_scale,omitempty"`
	PetStageThresholds       []int                     `json:"pet_stage_thresholds,omitempty"`
	OptimizeStyle            PromptOptimizeStyle       `json:"optimize_style"`
	OptimizeModel            string                    `json:"optimize_model"`
	OptimizeCustomPrompt     string                    `json:"optimize_custom_prompt,omitempty"`
	OptimizeDisableWorkspace bool                      `json:"optimize_disable_workspace,omitempty"`
	OptimizeIncludeRules     bool                      `json:"optimize_include_rules,omitempty"`
	OptimizeDisableHistory   bool                      `json:"optimize_disable_history,omitempty"`
	OptimizeShortcut         string                    `json:"optimize_shortcut,omitempty"`
}

// IncludeOptimizeWorkspace 返回提示词优化是否注入工作区轻上下文（默认开启）。
func (c ComposerHUDConfig) IncludeOptimizeWorkspace() bool {
	return !c.OptimizeDisableWorkspace
}

// IncludeOptimizeRules 返回提示词优化是否注入工作区规则文件摘要（默认关闭）。
func (c ComposerHUDConfig) IncludeOptimizeRules() bool {
	return c.OptimizeIncludeRules
}

// IncludeOptimizeHistory 返回提示词优化是否注入近期会话摘要（默认开启）。
func (c ComposerHUDConfig) IncludeOptimizeHistory() bool {
	return !c.OptimizeDisableHistory
}

// IsEnglishLanguage 判断给定语言标识是否为英文（如 en / en-US）。
func IsEnglishLanguage(lang string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(lang)), "en")
}

// LocalizedText 按语言标识返回英文或中文文案。非英文一律使用中文。
func LocalizedText(lang, zh, en string) string {
	if IsEnglishLanguage(lang) {
		return en
	}
	return zh
}

// NormalizeHUDLanguage 规范化 HUD 与提示词优化使用的语言标识（仅返回 en-US 或 zh-CN）。
func NormalizeHUDLanguage(lang string) string {
	if IsEnglishLanguage(lang) {
		return "en-US"
	}
	return "zh-CN"
}

// NormalizeComposerHUDConfig 规范化 Composer HUD 配置并填充安全默认值
func NormalizeComposerHUDConfig(cfg ComposerHUDConfig) ComposerHUDConfig {
	// 提示词优化风格已收敛为统一简洁明了，旧配置中的其他枚举值统一归并为 concise
	cfg.OptimizeStyle = PromptOptimizeStyleConcise
	cfg.OptimizeModel = strings.TrimSpace(cfg.OptimizeModel)
	cfg.OptimizeCustomPrompt = normalizeOptimizeCustomPrompt(cfg.OptimizeCustomPrompt)
	cfg.OptimizeShortcut = NormalizePromptOptimizeShortcut(cfg.OptimizeShortcut)
	cfg.PetSizeScale = normalizePetSizeScale(cfg.PetSizeScale)
	cfg.PetSpeedScale = normalizePetSpeedScale(cfg.PetSpeedScale)
	cfg.PetStageThresholds = normalizePetStageThresholds(cfg.PetStageThresholds)
	cfg.PoolSidebar = normalizePoolSidebarConfig(cfg.PoolSidebar)
	return cfg
}

func normalizeOptimizeCustomPrompt(raw string) string {
	text := strings.ReplaceAll(raw, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	if utf8.RuneCountInString(text) <= PromptOptimizeCustomPromptMaxRunes {
		return text
	}
	runes := []rune(text)
	return strings.TrimSpace(string(runes[:PromptOptimizeCustomPromptMaxRunes]))
}

func normalizePetSizeScale(raw int) int {
	if raw <= 0 || raw == 100 {
		return 0
	}
	if raw < 75 {
		return 75
	}
	if raw > 150 {
		return 150
	}
	return raw
}

func normalizePetSpeedScale(raw int) int {
	if raw <= 0 || raw == 100 {
		return 0
	}
	if raw < 50 {
		return 50
	}
	if raw > 200 {
		return 200
	}
	return raw
}

func normalizePetStageThresholds(raw []int) []int {
	if len(raw) == 0 {
		return nil
	}
	seen := make(map[int]bool, len(raw))
	out := make([]int, 0, len(raw))
	for _, v := range raw {
		if v < 1 || v > 99 || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
		if len(out) >= 4 {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	sort.Ints(out)
	return out
}

// PromptOptimizeTimeout 是一次提示词优化（含账号重试）的总预算。
const PromptOptimizeTimeout = 60 * time.Second

// PromptOptimizeMaxRunes 与 PromptOptimizeMaxBytes 限制单次提示词优化输入体积，
// 防止误粘贴超长日志触发异常大包或阻塞本地编辑体验。
const (
	PromptOptimizeMaxRunes = 24000
	PromptOptimizeMaxBytes = 32 * 1024
)

// PromptOptimizeRequest 提示词增强优化请求
type PromptOptimizeRequest struct {
	Text           string              `json:"text"`
	Style          PromptOptimizeStyle `json:"style,omitempty"`
	ModelID        string              `json:"model_id,omitempty"`
	ConversationID string              `json:"conversation_id,omitempty"`
	PresetIDs      []string            `json:"preset_ids,omitempty"`
}

// PromptOptimizeResult 提示词增强优化结果
type PromptOptimizeResult struct {
	OptimizedText string `json:"optimized_text"`
	Style         string `json:"style"`
	ModelID       string `json:"model_id"`
	DurationMs    int64  `json:"duration_ms"`
	Error         string `json:"error,omitempty"`
}

// ComposerHUDContextMetrics 宿主 HUD 展示的会话上下文结构化指标
type ComposerHUDContextMetrics struct {
	UsedTokens           int64   `json:"used_tokens"`
	LimitTokens          int64   `json:"limit_tokens"`
	RemainingTokens      int64   `json:"remaining_tokens"`
	UsedPercent          float64 `json:"used_percent"`
	PhysicalContextLimit int64   `json:"physical_context_limit,omitempty"`
	CompressionThreshold int64   `json:"compression_threshold,omitempty"`
	LimitKind            string  `json:"limit_kind,omitempty"`
	BreakdownKind        string  `json:"breakdown_kind,omitempty"`
	SourceKind           string  `json:"source_kind,omitempty"`
	SourceLabel          string  `json:"source_label,omitempty"`
	SystemPromptTokens   int64   `json:"system_prompt_tokens"`
	McpTokens            int64   `json:"mcp_tokens"`
	SkillsTokens         int64   `json:"skills_tokens"`
	MessagesTokens       int64   `json:"messages_tokens"`
	UserTokens           int64   `json:"user_tokens"`
	AssistantTokens      int64   `json:"assistant_tokens"`
	ThinkingTokens       int64   `json:"thinking_tokens"`
	ToolsTokens          int64   `json:"tools_tokens"`
	SummariesTokens      int64   `json:"summaries_tokens"`
	AttachmentsTokens    int64   `json:"attachments_tokens"`
	AttachmentCount      int     `json:"attachment_count"`
	StepsCount           int     `json:"steps_count"`
	CharCount            int64   `json:"char_count"`
	ModelID              string  `json:"model_id,omitempty"`
	ModelDisplayName     string  `json:"model_display_name,omitempty"`
}

// ComposerHUDPerfMetrics 宿主 HUD 展示的生成性能与参考费用指标
type ComposerHUDPerfMetrics struct {
	FirstTokenMs               *int64   `json:"first_token_ms,omitempty"`
	FirstTokenFallbackUsed     bool     `json:"first_token_fallback_used,omitempty"`
	TokensPerSecond            *float64 `json:"tokens_per_second,omitempty"`
	TpsFallbackUsed            bool     `json:"tps_fallback_used,omitempty"`
	TpsEstimated               bool     `json:"tps_estimated,omitempty"`
	GenerationDurationMs       *int64   `json:"generation_duration_ms,omitempty"`
	EndToEndTokensPerSecond    *float64 `json:"end_to_end_tokens_per_second,omitempty"`
	DurationMs                 *int64   `json:"duration_ms,omitempty"`
	DurationFallbackUsed       bool     `json:"duration_fallback_used,omitempty"`
	LastTurnDurationMs         int64    `json:"-"`
	StartedAtMs                int64    `json:"started_at_ms,omitempty"`
	InputTokens                *int     `json:"input_tokens,omitempty"`
	OutputTokens               *int     `json:"output_tokens,omitempty"`
	CacheReadTokens            *int     `json:"cache_read_tokens,omitempty"`
	CacheWriteTokens           *int     `json:"cache_write_tokens,omitempty"`
	ReasoningTokens            *int     `json:"reasoning_tokens,omitempty"`
	EstimatedCostUsd           float64  `json:"estimated_cost_usd"`
	SessionCostUsd             float64  `json:"session_cost_usd"`
	SessionTotalTokens         int64    `json:"session_total_tokens,omitempty"`
	SessionInputTokens         int64    `json:"session_input_tokens,omitempty"`
	SessionOutputTokens        int64    `json:"session_output_tokens,omitempty"`
	SessionCacheReadTokens     int64    `json:"session_cache_read_tokens,omitempty"`
	SessionCacheWriteTokens    int64    `json:"session_cache_write_tokens,omitempty"`
	SessionReasoningTokens     int64    `json:"session_reasoning_tokens,omitempty"`
	SessionStepsCount          int      `json:"session_steps_count,omitempty"`
	SessionRequestCount        int      `json:"session_request_count,omitempty"`
	SessionAvgFirstTokenMs     *int64   `json:"session_avg_first_token_ms,omitempty"`
	SessionAvgDurationMs       *int64   `json:"session_avg_duration_ms,omitempty"`
	SessionAvgTokensPerSecond  *float64 `json:"session_avg_tokens_per_second,omitempty"`
	SessionTpsEstimated        bool     `json:"session_tps_estimated,omitempty"`
	SessionExactP50Tps         *float64 `json:"session_exact_p50_tps,omitempty"`
	SessionExactTpsSamples     int      `json:"session_exact_tps_samples,omitempty"`
	SessionEstimatedP50Tps     *float64 `json:"session_estimated_p50_tps,omitempty"`
	SessionEstimatedTpsSamples int      `json:"session_estimated_tps_samples,omitempty"`
	QuotaBadge                 string   `json:"quota_badge,omitempty"`
	ModelID                    string   `json:"model_id,omitempty"`
	Status                     string   `json:"status,omitempty"`
	ActionKind                 string   `json:"action_kind,omitempty"`
	ActionLabel                string   `json:"action_label,omitempty"`
	ActionStartedAtMs          int64    `json:"action_started_at_ms,omitempty"`
	ActionTarget               string   `json:"action_target,omitempty"`
	BackgroundTaskCount        int      `json:"background_task_count,omitempty"`
	ErrorHint                  string   `json:"error_hint,omitempty"`
	Timestamp                  int64    `json:"timestamp,omitempty"`
	LogID                      string   `json:"log_id,omitempty"`
	Scope                      string   `json:"scope,omitempty"`
	SourceKind                 string   `json:"source_kind,omitempty"`
	SourceLabel                string   `json:"source_label,omitempty"`
}

// ComposerHUDRoutingMetrics 宿主 HUD 展示的全链路调度与模型路由信息
type ComposerHUDRoutingMetrics struct {
	Strategy         string `json:"strategy,omitempty"`
	StrategyLabel    string `json:"strategy_label,omitempty"`
	IsOfficial       bool   `json:"is_official"`
	IsRelayed        bool   `json:"is_relayed,omitempty"`
	AccountEmail     string `json:"account_email,omitempty"`
	HostAccountEmail string `json:"host_account_email,omitempty"`
	ProviderName     string `json:"provider_name,omitempty"`
	QuotaBadge       string `json:"quota_badge,omitempty"`
	RequestedModelID string `json:"requested_model_id,omitempty"`
	RuntimeModelID   string `json:"runtime_model_id,omitempty"`
	UpstreamModelID  string `json:"upstream_model_id,omitempty"`
	ResponseModelID  string `json:"response_model_id,omitempty"`
	DisplayModel     string `json:"display_model,omitempty"`
	DecisionReason   string `json:"decision_reason,omitempty"`
	DecisionRaw      string `json:"decision_raw,omitempty"`
	RetryCount       int    `json:"retry_count,omitempty"`
	InheritedFromL1  bool   `json:"inherited_from_l1,omitempty"`
	StatusCode       int    `json:"status_code,omitempty"`
}

// ComposerHUDSubagentItem 宿主 HUD 展示的单个所属子代理实时与累计状态
type ComposerHUDSubagentItem struct {
	RequestedModelID string   `json:"requested_model_id,omitempty"`
	UpstreamModelID  string   `json:"upstream_model_id,omitempty"`
	ResponseModelID  string   `json:"response_model_id,omitempty"`
	ID               string   `json:"id"`
	Role             string   `json:"role,omitempty"`
	TypeName         string   `json:"type_name,omitempty"`
	RoleBucket       string   `json:"role_bucket,omitempty"`
	PolicyMatch      string   `json:"policy_match,omitempty"`
	ModelID          string   `json:"model_id,omitempty"`
	DisplayModel     string   `json:"display_model,omitempty"`
	Strategy         string   `json:"strategy,omitempty"`
	StrategyLabel    string   `json:"strategy_label,omitempty"`
	IsOfficial       bool     `json:"is_official,omitempty"`
	IsRelayed        bool     `json:"is_relayed,omitempty"`
	AccountEmail     string   `json:"account_email,omitempty"`
	HostAccountEmail string   `json:"host_account_email,omitempty"`
	ProviderName     string   `json:"provider_name,omitempty"`
	QuotaBadge       string   `json:"quota_badge,omitempty"`
	Status           string   `json:"status"`
	ActionKind       string   `json:"action_kind,omitempty"`
	ActionLabel      string   `json:"action_label,omitempty"`
	ActionTarget     string   `json:"action_target,omitempty"`
	TokensPerSecond  *float64 `json:"tokens_per_second,omitempty"`
	TpsEstimated     bool     `json:"tps_estimated,omitempty"`
	DurationMs       *int64   `json:"duration_ms,omitempty"`
	StartedAtMs      int64    `json:"started_at_ms,omitempty"`
	TotalTokens      int64    `json:"total_tokens,omitempty"`
	EstimatedCostUsd float64  `json:"estimated_cost_usd,omitempty"`
	SourceKind       string   `json:"source_kind,omitempty"`
}

// ComposerHUDSubagentSummary 宿主 HUD 展示的主会话所属子代理聚合快照
type ComposerHUDSubagentSummary struct {
	TotalCount       int                       `json:"total_count"`
	ActiveCount      int                       `json:"active_count"`
	DoneCount        int                       `json:"done_count"`
	TotalTokens      int64                     `json:"total_tokens,omitempty"`
	EstimatedCostUsd float64                   `json:"estimated_cost_usd,omitempty"`
	Items            []ComposerHUDSubagentItem `json:"items,omitempty"`
}

// ComposerHUDQuotaWindow 宿主 HUD 展示的单个时间窗口配额（5h / weekly）
type ComposerHUDQuotaWindow struct {
	RemainingPercent float64 `json:"remaining_percent"`
	ResetAtSeconds   int64   `json:"reset_at_seconds,omitempty"`
	IsExhausted      bool    `json:"is_exhausted,omitempty"`
}

// ComposerHUDQuotaFamily 宿主 HUD 展示的单个模型族双窗口配额（Gemini / Claude）
type ComposerHUDQuotaFamily struct {
	Family   string                  `json:"family"`
	Weekly   *ComposerHUDQuotaWindow `json:"weekly,omitempty"`
	FiveHour *ComposerHUDQuotaWindow `json:"five_hour,omitempty"`
}

// ComposerHUDQuotaSummary 宿主 HUD 弹窗与顶栏展示的双池配额摘要
type ComposerHUDQuotaSummary struct {
	AccountEmail string                   `json:"account_email,omitempty"`
	IsRelayed    bool                     `json:"is_relayed,omitempty"`
	ActiveFamily string                   `json:"active_family,omitempty"`
	Families     []ComposerHUDQuotaFamily `json:"families,omitempty"`
}

// ComposerHUDMetrics 推送给已注入宿主 Composer HUD 的完整指标快照
type ComposerHUDMetrics struct {
	ConversationID   string                      `json:"conversation_id,omitempty"`
	Language         string                      `json:"language,omitempty"`
	SourceKind       string                      `json:"source_kind,omitempty"`
	SourceLabel      string                      `json:"source_label,omitempty"`
	RequestRefresh   bool                        `json:"request_refresh,omitempty"`
	Context          *ComposerHUDContextMetrics  `json:"context,omitempty"`
	Performance      *ComposerHUDPerfMetrics     `json:"performance,omitempty"`
	Routing          *ComposerHUDRoutingMetrics  `json:"routing,omitempty"`
	Subagents        *ComposerHUDSubagentSummary `json:"subagents,omitempty"`
	Quota            *ComposerHUDQuotaSummary    `json:"quota,omitempty"`
	PoolQuota        *ComposerHUDPoolQuota       `json:"pool_quota,omitempty"`
	OptimizeStyle    PromptOptimizeStyle         `json:"optimize_style"`
	OptimizeModel    string                      `json:"optimize_model,omitempty"`
	OptimizeCustom   bool                        `json:"optimize_custom,omitempty"`
	OptimizeShortcut string                      `json:"optimize_shortcut,omitempty"`
	UpdatedAt        int64                       `json:"updated_at"`
}
