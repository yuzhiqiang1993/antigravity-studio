package model

import "strings"

// ActivityLog.ErrorSource 使用的来源标识，同时用于转换错误和前端诊断。
const (
	ErrorSourceStudioProxy         = "STUDIO_PROXY"
	ErrorSourceStudioAdapter       = "STUDIO_ADAPTER"
	ErrorSourceUpstreamAuth        = "UPSTREAM_AUTH"
	ErrorSourceUpstreamTransport   = "UPSTREAM_TRANSPORT"
	ErrorSourceUpstreamResponse    = "UPSTREAM_RESPONSE"
	ErrorSourceUpstreamProtocol    = "UPSTREAM_PROTOCOL"
	ErrorSourceDownstreamTransport = "DOWNSTREAM_TRANSPORT"
	ErrorSourceRequestCancelled    = "REQUEST_CANCELLED"
	ErrorSourceUpstreamTimeout     = "UPSTREAM_TIMEOUT"
)

// Studio 本地网关与辅助推理模块之间约定的内部 HTTP 请求头名。
const (
	HeaderSessionID            = "X-Session-Id"
	HeaderClientSource         = "X-Client-Source"
	HeaderStudioRequestPurpose = "X-Studio-Request-Purpose"
	HeaderStudioOperationID    = "X-Studio-Operation-Id"
)

// ActivityLog 映射 activity_logs SQLite 表。
//
// first_text_ms（首个正文文本交付耗时，不含思考与工具参数）与 first_token_ms 同族，
// 作为独立列存储而非塞进 extra_metadata_json，避免列表每行重复解析 JSON。
type ActivityLog struct {
	ID                          string   `json:"id"`
	Timestamp                   int64    `json:"timestamp"`
	Method                      string   `json:"method"`
	Path                        string   `json:"path"`
	StatusCode                  int      `json:"status_code"`
	DurationMs                  int64    `json:"duration_ms"`
	FirstTokenMs                *int64   `json:"first_token_ms"`
	FirstTextMs                 *int64   `json:"first_text_ms"`
	LastTokenMs                 *int64   `json:"last_token_ms"`
	GenerationDurationMs        *int64   `json:"generation_duration_ms"`
	TokensPerSecond             *float64 `json:"tokens_per_second"`
	TimePerOutputTokenMs        *float64 `json:"time_per_output_token_ms"`
	PerformanceOutputTokens     *int     `json:"performance_output_tokens"`
	FirstChunkPerformanceTokens *int     `json:"first_chunk_performance_tokens"`
	SpeedMetricsVersion         *int     `json:"speed_metrics_version"`
	SpeedUnmeasurableReason     *string  `json:"speed_unmeasurable_reason"`
	MaxChunkGapMs               *int64   `json:"max_chunk_gap_ms"`
	StallCount                  int      `json:"stall_count"`
	StallDurationMs             *int64   `json:"stall_duration_ms"`
	InputTokens                 *int     `json:"input_tokens"`
	OutputTokens                *int     `json:"output_tokens"`
	CacheReadTokens             *int     `json:"cache_read_tokens"`
	CacheWriteTokens            *int     `json:"cache_write_tokens"`
	ReasoningTokens             *int     `json:"reasoning_tokens"`
	UnattributedTokens          *int     `json:"unattributed_tokens"`
	TotalTokens                 *int     `json:"total_tokens"`
	ModelID                     *string  `json:"model_id"`
	ProviderName                *string  `json:"provider_name"`
	ClientSource                *string  `json:"client_source"`
	IsOfficialPassthrough       bool     `json:"is_official_passthrough"`
	RetryCount                  int      `json:"retry_count"`
	SessionID                   *string  `json:"session_id"`
	SessionTitle                *string  `json:"session_title,omitempty"`
	HostAccountEmail            *string  `json:"host_account_email"`
	RoutedAccountID             *string  `json:"routed_account_id"`
	RoutedAccountEmail          *string  `json:"routed_account_email"`
	IsRelayed                   bool     `json:"is_relayed"`
	ErrorMessage                *string  `json:"error_message"`
	ErrorSource                 *string  `json:"error_source"`
	HasPayload                  bool     `json:"has_payload"`
	CompressionState            *string  `json:"compression_state"`
	CheckpointIndex             *int     `json:"checkpoint_index"`
	ToolCallName                *string  `json:"tool_call_name"`
	ModelIdentityJSON           *string  `json:"model_identity_json"`
	ExtraMetadataJSON           *string  `json:"extra_metadata_json"`
	RoutingStrategy             *string  `json:"routing_strategy"`
	IsSubagent                  bool     `json:"is_subagent"`
}

// ActivityPayload 映射 activity_payloads SQLite 表
type ActivityPayload struct {
	LogID               string  `json:"log_id"`
	RequestHeadersJSON  *string `json:"request_headers_json"`
	RequestBody         *string `json:"request_body"`
	ResponseHeadersJSON *string `json:"response_headers_json"`
	ResponseBody        *string `json:"response_body"`
}

// ActivityToolCall 工具调用交付证据
type ActivityToolCall struct {
	ID      string `json:"id,omitempty"`
	Name    string `json:"name"`
	Target  string `json:"target,omitempty"`
	Summary string `json:"summary,omitempty"`
}

// ActivityLogFilter 日志条件分页查询参数
// ActivityLogFilter 调用日志多维过滤条件。
//
// clients / endpoints / routes / statuses / compressionStates / onlyAiChat 六个维度，
// 其中 statuses 使用 "2xx" / "4xx" / "5xx" 分档键。
type ActivityLogFilter struct {
	Search     string `json:"search,omitempty"`
	ModelID    string `json:"model_id,omitempty"`
	StatusCode int    `json:"status_code,omitempty"`
	Page       int    `json:"page"`
	PageSize   int    `json:"page_size"`

	// 时间范围：today / 1d / 24h / 7d / 14d / 30d / custom；空或 all 不限制时间。
	// 未知预设或无效自定义区间返回错误；日期按本地时区解析，起止边界均包含。
	TimeRange   string           `json:"time_range,omitempty"`
	CustomRange *CustomDateRange `json:"custom_range,omitempty"`

	// 来源客户端集合，空表示不限制
	Clients []string `json:"clients,omitempty"`
	// 端点路径集合（原始 path 精确匹配），空表示不限制
	Endpoints []string `json:"endpoints,omitempty"`
	// 路由键集合（官方直连 / 未知服务商 / 服务商名），空表示不限制
	Routes []string `json:"routes,omitempty"`
	// 状态集合："success" / "failed" / "pending" / "retried"，空表示不限制
	Statuses []string `json:"statuses,omitempty"`
	// 压缩状态集合，空表示不限制
	CompressionStates []string `json:"compression_states,omitempty"`
	// 需要排除的压缩/用途状态集合（如默认隐藏安全审查 agent_monitoring），空表示不排除
	ExcludeCompressionStates []string `json:"exclude_compression_states,omitempty"`
	// 模型集合，空表示不限制
	Models []string `json:"models,omitempty"`
	// 会话集合，空表示不限制
	Sessions []string `json:"sessions,omitempty"`
	// 仅看大模型会话/生成请求
	OnlyAiChat bool `json:"only_ai_chat,omitempty"`
}

// ActivityFilterFacet 单个筛选项及其真实命中计数。
type ActivityFilterFacet struct {
	Key   string `json:"key"`
	Count int64  `json:"count"`
	Label string `json:"label,omitempty"`
}

// ActivityFilterFacets 筛选面板可用的各维度候选及其计数。
type ActivityFilterFacets struct {
	Clients           []ActivityFilterFacet `json:"clients"`
	Endpoints         []ActivityFilterFacet `json:"endpoints"`
	Routes            []ActivityFilterFacet `json:"routes"`
	Statuses          []ActivityFilterFacet `json:"statuses"`
	CompressionStates []ActivityFilterFacet `json:"compression_states"`
	Models            []ActivityFilterFacet `json:"models,omitempty"`
	Sessions          []ActivityFilterFacet `json:"sessions,omitempty"`
}

// ActivityStatistics 日志聚合指标 (对齐 ActivityScreen 6 个 KPI 卡片)。
//
// 聚合范围是当前筛选下的全部日志（不是单页）；各 *Samples 表示该指标的有效样本数，
// 为 0 时前端必须显示“--”，不能用 0 冒充真实测量值。
// 首字/耗时/速率只统计成功请求（2xx–3xx）；
// 缓存命中率统计所有具备输入与缓存字段的日志，分母包含缓存写入。
type ActivityStatistics struct {
	TotalCount          int     `json:"total_count"`
	FailedCount         int     `json:"failed_count"`
	AverageFirstTokenMs float64 `json:"average_first_token_ms"`
	FirstTokenSamples   int     `json:"first_token_samples"`
	AverageTps          float64 `json:"average_tps"`
	TpsSamples          int     `json:"tps_samples"`
	ExactP50Tps         float64 `json:"exact_p50_tps"`
	ExactTpsSamples     int     `json:"exact_tps_samples"`
	EstimatedP50Tps     float64 `json:"estimated_p50_tps"`
	EstimatedTpsSamples int     `json:"estimated_tps_samples"`
	AverageE2eTps       float64 `json:"average_e2e_tps"`
	P50E2eTps           float64 `json:"p50_e2e_tps"`
	E2eTpsSamples       int     `json:"e2e_tps_samples"`
	AverageDuration     float64 `json:"average_duration"`
	DurationSamples     int     `json:"duration_samples"`
	CacheHitRate        float64 `json:"cache_hit_rate"`
	CacheSamples        int     `json:"cache_samples"`
}

// ActivityLogPage 分页返回结构体
type ActivityLogPage struct {
	Items      []ActivityLog      `json:"items"`
	Total      int                `json:"total"`
	Page       int                `json:"page"`
	PageSize   int                `json:"page_size"`
	TotalPages int                `json:"total_pages"`
	Statistics ActivityStatistics `json:"statistics"`
}

// ModelLatencyStat 单模型耗时与生成速率统计（1:1 对齐前端 ModelLatencyStat 契约）。
type ModelLatencyStat struct {
	ModelID               string   `json:"modelId"`
	DisplayName           *string  `json:"displayName"`
	SampleCount           int      `json:"sampleCount"`
	AverageFirstTokenMs   int64    `json:"averageFirstTokenMs"`
	MinFirstTokenMs       int64    `json:"minFirstTokenMs"`
	MaxFirstTokenMs       int64    `json:"maxFirstTokenMs"`
	P50FirstTokenMs       int64    `json:"p50FirstTokenMs"`
	P95FirstTokenMs       int64    `json:"p95FirstTokenMs"`
	AverageDurationMs     int64    `json:"averageDurationMs"`
	MinDurationMs         int64    `json:"minDurationMs"`
	MaxDurationMs         int64    `json:"maxDurationMs"`
	P50DurationMs         int64    `json:"p50DurationMs"`
	P95DurationMs         int64    `json:"p95DurationMs"`
	AverageTps            *float64 `json:"averageTps"`
	MinTps                *float64 `json:"minTps"`
	MaxTps                *float64 `json:"maxTps"`
	P50Tps                *float64 `json:"p50Tps"`
	ThroughputSampleCount int      `json:"throughputSampleCount"`
	ExactP50Tps           *float64 `json:"exactP50Tps,omitempty"`
	ExactSampleCount      int      `json:"exactSampleCount"`
	EstimatedP50Tps       *float64 `json:"estimatedP50Tps,omitempty"`
	EstimatedSampleCount  int      `json:"estimatedSampleCount"`
	P95MaxChunkGapMs      int64    `json:"p95MaxChunkGapMs"`
	TotalStallCount       int      `json:"totalStallCount"`
	CompletedCount        int      `json:"completedCount"`
	TotalRequests         int      `json:"totalRequests"`
}

// ModelLatencyOverview 模型耗时与速度综合统计（覆盖当前筛选条件的整库全量历史）。
type ModelLatencyOverview struct {
	ActiveModelCount           int                `json:"activeModelCount"`
	TotalCompletedRequests     int                `json:"totalCompletedRequests"`
	OverallAvgTtft             *int64             `json:"overallAvgTtft"`
	OverallAvgTps              *float64           `json:"overallAvgTps"`
	OverallExactP50Tps         *float64           `json:"overallExactP50Tps,omitempty"`
	OverallExactTpsSamples     int                `json:"overallExactTpsSamples"`
	OverallEstimatedP50Tps     *float64           `json:"overallEstimatedP50Tps,omitempty"`
	OverallEstimatedTpsSamples int                `json:"overallEstimatedTpsSamples"`
	OverallAvgDuration         int64              `json:"overallAvgDuration"`
	MaxAvgTtft                 int64              `json:"maxAvgTtft"`
	MaxAvgTps                  float64            `json:"maxAvgTps"`
	MaxAvgDuration             int64              `json:"maxAvgDuration"`
	Models                     []ModelLatencyStat `json:"models"`
}

// ActivityPage 别名兼容
type ActivityPage = ActivityLogPage

// ActivityQuery 别名兼容
type ActivityQuery = ActivityLogFilter

// TopologyEvent 拓扑实时事件（推送到前端全景拓扑图）
type TopologyEvent struct {
	Type        string  `json:"type"` // request_start, token_chunk, request_end
	RequestID   string  `json:"request_id"`
	ModelID     string  `json:"model_id"`
	AccountID   string  `json:"account_id"`
	AccountName string  `json:"account_name"`
	Client      string  `json:"client"` // cursor, antigravity, vscode
	Tokens      int     `json:"tokens"`
	DurationMs  int64   `json:"duration_ms"`
	SpeedTps    float64 `json:"speed_tps"`
	IsRelayed   bool    `json:"is_relayed"`
}

// DailyUsageBucket 每日用量聚合桶
type DailyUsageBucket struct {
	Date               string  `json:"date"`
	TotalTokens        int64   `json:"total_tokens"`
	InputTokens        int64   `json:"input_tokens"`
	OutputTokens       int64   `json:"output_tokens"`
	CacheTokens        int64   `json:"cache_tokens"`
	CacheWriteTokens   int64   `json:"cache_write_tokens"`
	UnattributedTokens int64   `json:"unattributed_tokens"`
	ReasoningTokens    int64   `json:"reasoning_tokens,omitempty"`
	CallCount          int64   `json:"call_count"`
	CostUsd            float64 `json:"cost_usd"`
}

// UsageStats 用量统计走势聚合实体
// CustomDateRange 自定义日期区间。
//
// StartDate / EndDate 为 YYYY-MM-DD；EndDate 为空或 FollowNow 为真时截止到当前时刻。
type CustomDateRange struct {
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	StartTime string `json:"start_time"` // HH:mm，空则 00:00
	EndTime   string `json:"end_time"`   // HH:mm，空则 23:59
	FollowNow bool   `json:"follow_now"`
}

type UsageStats struct {
	TotalTokens         int64              `json:"total_tokens"`
	TotalInput          int64              `json:"total_input"`
	TotalOutput         int64              `json:"total_output"`
	TotalCacheRead      int64              `json:"total_cache_read"`
	TotalCacheWrite     int64              `json:"total_cache_write"`
	TotalReasoning      int64              `json:"total_reasoning"`
	TotalUnattributed   int64              `json:"total_unattributed"`
	UnpricedCalls       int64              `json:"unpriced_calls"`
	UnpricedTokens      int64              `json:"unpriced_tokens"`
	UncertainCalls      int64              `json:"uncertain_calls"`
	ExcludedCalls       int64              `json:"excluded_calls"`
	ExcludedTokens      int64              `json:"excluded_tokens"`
	PricingRevision     string             `json:"pricing_revision"`
	TotalCalls          int64              `json:"total_calls"`
	TotalConversations  int64              `json:"total_conversations"`
	EstimatedCostUsd    float64            `json:"estimated_cost_usd"`
	EstimatedSavingsUsd float64            `json:"estimated_savings_usd"`
	DailyBuckets        []DailyUsageBucket `json:"daily_buckets"`
	// AvailableModels 当前区间内真实出现过的模型清单（供前端模型筛选下拉）
	AvailableModels []UsageModelFilterOption `json:"available_models"`

	// CostLowerBound 表示价格、用量或身份不完整；金额仅为已知部分，不是完整账单。
	CostLowerBound bool `json:"cost_lower_bound"`
	// PromptCacheHitRatio 提示词缓存命中率（0~1）；nil 表示无缓存数据。
	PromptCacheHitRatio  *float64 `json:"prompt_cache_hit_ratio"`
	CacheReportedInput   int64    `json:"cache_reported_input"`
	CacheUnreportedInput int64    `json:"cache_unreported_input"`
	CacheCoverageRatio   *float64 `json:"cache_coverage_ratio"`
	// CacheHitRateIncomplete 为真表示命中率因缺少输入侧数据而不完整。
	CacheHitRateIncomplete bool `json:"cache_hit_rate_incomplete"`
	// CnyRate 美元兑人民币汇率，用于成本的人民币折算展示。
	CnyRate float64 `json:"cny_rate"`

	// ModelBuckets 按模型的聚合明细。
	ModelBuckets []UsageModelBucket `json:"model_buckets"`
	// SourceBuckets 按来源客户端的聚合明细。
	SourceBuckets []UsageSourceBucket `json:"source_buckets"`
	// SessionBuckets 按会话的聚合明细（经服务层回填标题与项目归属并按展示上限收敛）。
	SessionBuckets []UsageSessionBucket `json:"session_buckets,omitempty"`
	// ProjectBuckets 按项目（工作区目录）的聚合明细。
	ProjectBuckets []UsageProjectBucket `json:"project_buckets,omitempty"`
}

// UsageModelBucket 单模型聚合桶。
type UsageModelBucket struct {
	ID             string  `json:"id"`
	DisplayName    string  `json:"display_name"`
	TotalTokens    int64   `json:"total_tokens"`
	Input          int64   `json:"input"`
	Output         int64   `json:"output"`
	CacheRead      int64   `json:"cache_read"`
	CacheWrite     int64   `json:"cache_write"`
	Reasoning      int64   `json:"reasoning"`
	Unattributed   int64   `json:"unattributed"`
	UnpricedCalls  int64   `json:"unpriced_calls"`
	UnpricedTokens int64   `json:"unpriced_tokens"`
	UncertainCalls int64   `json:"uncertain_calls"`
	PricingStatus  string  `json:"pricing_status"`
	Calls          int64   `json:"calls"`
	CostUsd        float64 `json:"cost_usd"`
	SavingsUsd     float64 `json:"savings_usd"`
	// PricingMatched 表示至少一笔调用命中价格，不代表整组完整计价。
	PricingMatched bool `json:"pricing_matched"`
	// CostLowerBound 为真表示该模型成本只是下界
	CostLowerBound bool `json:"cost_lower_bound"`
	// PricingTargetKey 为配置该模型计费覆盖规则的主键（BYOK 为 provider/providerModel，官方为规范 ID）。
	PricingTargetKey string `json:"pricing_target_key,omitempty"`
	// PricingResponseKey 在 BYOK 路由返回的实际模型名与绑定模型名不同时记录具体返回键。
	PricingResponseKey string `json:"pricing_response_key,omitempty"`
	// PricingMatchedKey 记录实际命中的目录或覆盖费率键，供界面透视计费来源。
	PricingMatchedKey string `json:"pricing_matched_key,omitempty"`
	// PricingOverrideKey 在命中用户自定义计费覆盖规则时记录对应规则键。
	PricingOverrideKey string `json:"pricing_override_key,omitempty"`
}

// PricingCatalogCandidate 费率目录候选条目，供前端搜索与关联参考定价。
type PricingCatalogCandidate struct {
	Key                 string  `json:"key"`
	Provider            string  `json:"provider"`
	ModelID             string  `json:"model_id"`
	Input               float64 `json:"input"`
	Output              float64 `json:"output"`
	CacheRead           float64 `json:"cache_read"`
	CacheWrite          float64 `json:"cache_write"`
	Reasoning           float64 `json:"reasoning"`
	HasInput            bool    `json:"has_input"`
	HasOutput           bool    `json:"has_output"`
	HasCacheRead        bool    `json:"has_cache_read"`
	HasCacheWrite       bool    `json:"has_cache_write"`
	HasReasoning        bool    `json:"has_reasoning"`
	ReasoningFromOutput bool    `json:"reasoning_from_output"`
	HasTiers            bool    `json:"has_tiers"`
}

// UsageSourceBucket 单来源客户端聚合桶。
type UsageSourceBucket struct {
	ID          string  `json:"id"`
	DisplayName string  `json:"display_name"`
	TotalTokens int64   `json:"total_tokens"`
	Calls       int64   `json:"calls"`
	CostUsd     float64 `json:"cost_usd"`
}

// UsageSessionBucket 单会话聚合桶。
type UsageSessionBucket struct {
	ID               string  `json:"id"`
	Title            string  `json:"title"`
	Source           string  `json:"source"`
	WorkspacePath    string  `json:"workspace_path,omitempty"`
	WorkspaceName    string  `json:"workspace_name,omitempty"`
	PrimaryModelID   string  `json:"primary_model_id,omitempty"`
	PrimaryModelName string  `json:"primary_model_name,omitempty"`
	ModelCount       int     `json:"model_count"`
	LastActiveMs     int64   `json:"last_active_ms"`
	TotalTokens      int64   `json:"total_tokens"`
	Input            int64   `json:"input"`
	Output           int64   `json:"output"`
	CacheRead        int64   `json:"cache_read"`
	CacheWrite       int64   `json:"cache_write"`
	Reasoning        int64   `json:"reasoning"`
	Unattributed     int64   `json:"unattributed"`
	Calls            int64   `json:"calls"`
	CostUsd          float64 `json:"cost_usd"`
	SavingsUsd       float64 `json:"savings_usd"`
	PricingMatched   bool    `json:"pricing_matched"`
	CostLowerBound   bool    `json:"cost_lower_bound"`
	UnpricedCalls    int64   `json:"unpriced_calls"`
}

// UsageProjectBucket 单项目（工作区目录）聚合桶。
type UsageProjectBucket struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	WorkspacePath  string  `json:"workspace_path,omitempty"`
	SessionCount   int64   `json:"session_count"`
	LastActiveMs   int64   `json:"last_active_ms"`
	TotalTokens    int64   `json:"total_tokens"`
	Input          int64   `json:"input"`
	Output         int64   `json:"output"`
	CacheRead      int64   `json:"cache_read"`
	CacheWrite     int64   `json:"cache_write"`
	Reasoning      int64   `json:"reasoning"`
	Unattributed   int64   `json:"unattributed"`
	Calls          int64   `json:"calls"`
	CostUsd        float64 `json:"cost_usd"`
	SavingsUsd     float64 `json:"savings_usd"`
	PricingMatched bool    `json:"pricing_matched"`
	CostLowerBound bool    `json:"cost_lower_bound"`
	UnpricedCalls  int64   `json:"unpriced_calls"`
}

// UsageFilter 用量统计的筛选条件。
//
// Sources 为空或包含 "all" 表示全部来源；Models / Model 为空或包含 "all" 表示全部模型。
type UsageFilter struct {
	Sources []string `json:"sources"`
	Models  []string `json:"models,omitempty"`
	Model   string   `json:"model,omitempty"`
}

// IsZero 判断筛选条件是否等价于无筛选（nil 或全量）。
func (f *UsageFilter) IsZero() bool {
	if f == nil {
		return true
	}
	hasSource := false
	for _, src := range f.Sources {
		s := strings.TrimSpace(src)
		if strings.EqualFold(s, "all") {
			hasSource = false
			break
		}
		if s != "" {
			hasSource = true
		}
	}
	if hasSource {
		return false
	}
	hasModel := false
	if m := strings.TrimSpace(f.Model); m != "" {
		if strings.EqualFold(m, "all") {
			return true
		}
		hasModel = true
	}
	for _, raw := range f.Models {
		m := strings.TrimSpace(raw)
		if strings.EqualFold(m, "all") {
			return true
		}
		if m != "" {
			hasModel = true
		}
	}
	return !hasModel
}

// UsageModelFilterOption 用量页模型筛选项。
type UsageModelFilterOption struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	CallCount   int64  `json:"call_count"`
	TotalTokens int64  `json:"total_tokens"`
}

// OverviewData 全景调度驾驶舱综合状态数据 DTO
type OverviewData struct {
	GatewayPort         int                      `json:"gateway_port"`
	IsGatewayRunning    bool                     `json:"is_gateway_running"`
	TotalRequestsToday  int64                    `json:"total_requests_today"`
	AvgLatencyText      string                   `json:"avg_latency_text"`
	ActiveChannelsCount int                      `json:"active_channels_count"`
	RoutingStrategyName string                   `json:"routing_strategy_name"`
	Hosts               []HostDetailedStatus     `json:"hosts"`
	ActiveSessions      []SessionItem            `json:"active_sessions"`
	TopologySessions    []ActiveSessionNodeState `json:"topology_sessions,omitempty"`
}

// TodayTrayMetrics 承载托盘状态栏展示所需的今日运行指标快照
type TodayTrayMetrics struct {
	TodayRequests int64   `json:"today_requests"`  // 今日总请求数
	AvgLatencySec float64 `json:"avg_latency_sec"` // 今日成功会话平均耗时（秒）
	AvgTPS        float64 `json:"avg_tps"`         // 今日平均每秒吐字速率（Tokens/s）
	LatestModel   string  `json:"latest_model"`    // 最近一次调用的模型名称
}
