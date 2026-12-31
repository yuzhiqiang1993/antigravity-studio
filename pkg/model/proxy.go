package model

const (
	SpeedMetricsVersionGeneration = 5
	MaxExactFirstChunkTokens      = 2
	SpeedPrecisionExact           = "exact"
	SpeedPrecisionEstimated       = "estimated"
)

// StreamMetrics 流式响应性能指标（由 SSE 字节流观测器生成并写入日志库）
type StreamMetrics struct {
	FirstTokenMs int64 `json:"first_token_ms"`
	// FirstTextMs 是首个正文文本的交付耗时，不含思考与工具参数；0 表示未观测。
	FirstTextMs                 int64    `json:"first_text_ms"`
	LastTokenMs                 int64    `json:"last_token_ms"`
	GenerationDurationMs        int64    `json:"generation_duration_ms"`
	TokensPerSecond             *float64 `json:"tokens_per_second"`
	TimePerOutputTokenMs        *float64 `json:"time_per_output_token_ms"`
	PerformanceOutputTokens     int      `json:"performance_output_tokens"`
	FirstChunkPerformanceTokens int      `json:"first_chunk_performance_tokens"`
	SpeedMetricsVersion         int      `json:"speed_metrics_version"`
	SpeedPrecision              string   `json:"speed_precision,omitempty"`
	SpeedUnmeasurableReason     *string  `json:"speed_unmeasurable_reason,omitempty"`
	MaxChunkGapMs               int64    `json:"max_chunk_gap_ms"`
	StallCount                  int      `json:"stall_count"`
	StallDurationMs             int64    `json:"stall_duration_ms"`
	InputTokens                 int      `json:"input_tokens"`
	OutputTokens                int      `json:"output_tokens"`
	TotalTokens                 int      `json:"total_tokens"`
}

// CircuitBreakerState 三态断路器状态
type CircuitBreakerState = string

const (
	CircuitBreakerClosed   CircuitBreakerState = "CLOSED"
	CircuitBreakerOpen     CircuitBreakerState = "OPEN"
	CircuitBreakerHalfOpen CircuitBreakerState = "HALF_OPEN"
)

// AccountSelectionStrategy 账号池调度策略
type AccountSelectionStrategy = string

const (
	StrategyFailoverRelay AccountSelectionStrategy = "FAILOVER_RELAY"
	StrategyResetFirst    AccountSelectionStrategy = "RESET_FIRST"
	StrategyStickySession AccountSelectionStrategy = "STICKY_SESSION"
	StrategyRoundRobin    AccountSelectionStrategy = "ROUND_ROBIN"
)

var schedulingDisabled = LocalizedMessage{
	"zh-CN": "调度已关闭",
	"en-US": "Scheduling off",
	"zh-TW": "調度已關閉",
	"ja":    "ルーティング無効",
	"ko":    "라우팅 꺼짐",
	"es":    "Enrutamiento desactivado",
	"pt-BR": "Roteamento desativado",
	"id":    "Perutean nonaktif",
	"vi":    "Đã tắt định tuyến",
	"ru":    "Маршрутизация выключена",
}

func SchedulingDisabledLabel(lang string) string { return schedulingDisabled.Text(lang) }

var strategyLabels = map[AccountSelectionStrategy]LocalizedMessage{
	StrategyFailoverRelay: {
		"zh-CN": "故障转移",
		"en-US": "Failover",
		"zh-TW": "容錯移轉",
		"ja":    "自動切替",
		"ko":    "장애 조치",
		"es":    "Respaldo",
		"pt-BR": "Reserva",
		"id":    "Cadangan",
		"vi":    "Dự phòng",
		"ru":    "Резерв",
	},
	StrategyResetFirst: {
		"zh-CN": "重置优先",
		"en-US": "Reset First",
		"zh-TW": "重設優先",
		"ja":    "リセット順",
		"ko":    "초기화 우선",
		"es":    "Renovación",
		"pt-BR": "Renovação",
		"id":    "Urut reset",
		"vi":    "Đặt lại sớm",
		"ru":    "По сбросу",
	},
	StrategyStickySession: {
		"zh-CN": "粘性会话",
		"en-US": "Sticky Session",
		"zh-TW": "對話綁定",
		"ja":    "接続先固定",
		"ko":    "세션 고정",
		"es":    "Sesión fija",
		"pt-BR": "Sessão fixa",
		"id":    "Sesi tetap",
		"vi":    "Giữ phiên",
		"ru":    "Привязка",
	},
	StrategyRoundRobin: {
		"zh-CN": "负载均衡",
		"en-US": "Round Robin",
		"zh-TW": "負載平衡",
		"ja":    "負荷分散",
		"ko":    "부하 분산",
		"es":    "Rotación",
		"pt-BR": "Rodízio",
		"id":    "Merata",
		"vi":    "Cân bằng",
		"ru":    "Баланс",
	},
}

// SelectionStrategyDisplayName 保留原有中文调用方的显示约定。
func SelectionStrategyDisplayName(s AccountSelectionStrategy) string {
	return SelectionStrategyLabel(s, LanguageChinese)
}

func SelectionStrategyLabel(s AccountSelectionStrategy, lang string) string {
	if s == "" {
		s = StrategyFailoverRelay
	}
	if label, ok := strategyLabels[s]; ok {
		return label.Text(lang)
	}
	return s
}

// AccountDecisionContext 调度决策输入上下文
type AccountDecisionContext struct {
	ModelID          string   `json:"model_id"`
	SessionID        string   `json:"session_id"`
	IsSubagent       bool     `json:"is_subagent"`
	ParentSessionID  string   `json:"parent_session_id,omitempty"`
	HostAccountEmail string   `json:"host_account_email"`
	HostAccountID    string   `json:"host_account_id,omitempty"`
	ActiveHostIDs    []string `json:"active_host_ids,omitempty"`
	IsAuxiliaryTask  bool     `json:"is_auxiliary_task,omitempty"`
	ClientSource     string   `json:"client_source,omitempty"`
	// FailedAccountIDs excludes accounts already failed by this request, before quota tiers or probe admission.
	FailedAccountIDs []string `json:"-"`
	// PoolAccountIDs 是本次选号时账号池的全量会员 ID，用于区分「账号已被删除 / 已失效」
	// 与「账号存在但没有本次请求模型的权限」：候选集已按具体模型过滤，单独看候选集
	// 无法区分这两种情况，而接管映射的粒度是模型族而非具体模型。
	PoolAccountIDs []string `json:"-"`
	// PreserveStickyOnModelMismatch 为 true 时表示原有粘性绑定账号仍健康，
	// 仅因模型权限不适用于当前请求而临时另选，不得销毁或覆写原绑定。
	PreserveStickyOnModelMismatch bool `json:"-"`
	// PreserveRelayOnModelMismatch 非 nil 时明确指示 FAILOVER_RELAY 当前代跑账号是否
	// 仅因模型权限不匹配落选（由 AccountPool 按真实资格计算）；nil 时退化兼容 PoolAccountIDs 检查。
	PreserveRelayOnModelMismatch *bool `json:"-"`
	// ModelScopedFailure 为 true 时表示本次失败重选仅由单模型能力/权限拒绝触发
	// （如 403 模型拒绝、思考档位不支持），失败账号在同族其他模型上仍健康，
	// 重选时不得清空该账号在全族其他正常会话或宿主代跑上的既有绑定。
	ModelScopedFailure bool `json:"-"`
}

// RelayServingAssignment 宿主主号与模型族维度的活跃接力承载记录
type RelayServingAssignment struct {
	HostAccountID    string `json:"host_account_id"`
	ServingAccountID string `json:"serving_account_id"`
	Family           string `json:"family"`
	SchedulingGroup  string `json:"scheduling_group,omitempty"`
	// SuspendedReason 说明宿主让位的原因：
	// RATE_LIMITED > QUOTA_LOW > PREEMPTIVE；空值表示调度器未记录明确原因。
	SuspendedReason string `json:"suspended_reason,omitempty"`
}

// 挂起原因类别
const (
	// SuspendedReasonRateLimited 故障转移下主号处于 429 冷却。
	SuspendedReasonRateLimited = "RATE_LIMITED"
	// SuspendedReasonQuotaLow 故障转移下主号配额跌破安全线。
	SuspendedReasonQuotaLow = "QUOTA_LOW"
	// SuspendedReasonPreemptive 重置优先下主号让位给临期账号。
	SuspendedReasonPreemptive = "PREEMPTIVE"
)

// 预检无可用账号原因类别
const (
	PreflightNoAccountReasonNone              = "NONE"
	PreflightNoAccountReasonNoAccounts        = "NO_ACCOUNTS"
	PreflightNoAccountReasonClaudeRestricted  = "CLAUDE_RESTRICTED"
	PreflightNoAccountReasonModelUnsupported  = "MODEL_UNSUPPORTED"
	PreflightNoAccountReasonAllTrulyExhausted = "ALL_TRULY_EXHAUSTED"
	PreflightNoAccountReasonAllRateLimited    = "ALL_RATE_LIMITED"
	PreflightNoAccountReasonAllCircuitBroken  = "ALL_CIRCUIT_BROKEN"
	PreflightNoAccountReasonAllBelowThreshold = "ALL_BELOW_THRESHOLD"
	PreflightNoAccountReasonGeneric           = "GENERIC_UNQUALIFIED"
)

// RelayReservation is an in-process ownership token captured atomically with admission.
// It is never sent over IPC or reconstructed from an account's current breaker state.
type RelayReservation struct {
	AccountID       string
	SchedulingGroup string
	Generation      uint64
}

// SelectionReasonCode 账号调度决策的结构化原因码。
type SelectionReasonCode = string

const (
	ReasonSelectedPrimaryHost           SelectionReasonCode = "SELECTED_PRIMARY_HOST"
	ReasonKeepCurrentRelayServing       SelectionReasonCode = "KEEP_CURRENT_RELAY_SERVING"
	ReasonTempBackupModelPermission     SelectionReasonCode = "TEMP_BACKUP_MODEL_PERMISSION"
	ReasonPrimaryUnavailableFailover    SelectionReasonCode = "PRIMARY_UNAVAILABLE_FAILOVER"
	ReasonKeepRelayServingAfterFailure  SelectionReasonCode = "KEEP_RELAY_SERVING_AFTER_FAILURE"
	ReasonFailoverNextBackup            SelectionReasonCode = "FAILOVER_NEXT_BACKUP"
	ReasonFailoverNextBackupKeepMapping SelectionReasonCode = "FAILOVER_NEXT_BACKUP_KEEP_MAPPING"
	ReasonRestoredPrimaryAfterFailure   SelectionReasonCode = "RESTORED_PRIMARY_AFTER_FAILURE"
	ReasonResetFirstEarliestWeekly      SelectionReasonCode = "RESET_FIRST_EARLIEST_WEEKLY"
	ReasonAuxiliaryWithoutBinding       SelectionReasonCode = "AUXILIARY_WITHOUT_BINDING"
	ReasonStickyReusedBinding           SelectionReasonCode = "STICKY_REUSED_BINDING"
	ReasonStickyInheritedParent         SelectionReasonCode = "STICKY_INHERITED_PARENT"
	ReasonStickyBoundNew                SelectionReasonCode = "STICKY_BOUND_NEW"
	ReasonStickyTempModelPermission     SelectionReasonCode = "STICKY_TEMP_MODEL_PERMISSION"
	ReasonAuxiliaryReusedSameFamily     SelectionReasonCode = "AUXILIARY_REUSED_SAME_FAMILY"
	ReasonAuxiliaryReusedOtherFamily    SelectionReasonCode = "AUXILIARY_REUSED_OTHER_FAMILY"
	ReasonSWRRSelected                  SelectionReasonCode = "SWRR_SELECTED"
	ReasonSWRRSelectedAfterFailure      SelectionReasonCode = "SWRR_SELECTED_AFTER_FAILURE"
	ReasonLastGaspHost                  SelectionReasonCode = "LAST_GASP_HOST"
	ReasonLastGaspBackup                SelectionReasonCode = "LAST_GASP_BACKUP"
	ReasonCircuitBreakerSoftBypass      SelectionReasonCode = "CIRCUIT_BREAKER_SOFT_BYPASS"
	ReasonSingleAccountAdmitted         SelectionReasonCode = "SINGLE_ACCOUNT_ADMITTED"
	ReasonSingleAccountKeepAdmitted     SelectionReasonCode = "SINGLE_ACCOUNT_KEEP_ADMITTED"
	ReasonPoolDisabledUseHost           SelectionReasonCode = "POOL_DISABLED_USE_HOST"
	ReasonRelayDisabledKeepHost         SelectionReasonCode = "RELAY_DISABLED_KEEP_HOST"
)

// AccountSelectionDecision 调度决策结果
type AccountSelectionDecision struct {
	SelectedAccount *AccountInfo             `json:"selected_account"`
	Strategy        AccountSelectionStrategy `json:"strategy"`
	IsRelayed       bool                     `json:"is_relayed"`
	ReasonCode      SelectionReasonCode      `json:"reason_code,omitempty"`
	Reason          string                   `json:"reason"`
	Reservation     *RelayReservation        `json:"-"`
}

// RelayResult 的失败分类与非标准取消状态。分类依赖明确证据，不能只按 HTTP 状态推断。
const (
	StatusClientClosedRequest       = 499
	RelayFailureClientCancelled     = "client_cancelled"
	RelayFailureUpstreamTransport   = "upstream_transport"
	RelayFailureDownstreamError     = "downstream_error"
	RelayFailureAccountUnavailable  = "account_unavailable"
	RelayFailureAuthError           = "auth_error"
	RelayFailureInsufficientScope   = "insufficient_scope"
	RelayFailureLocationUnsupported = "location_unsupported"
	RelayFailureModelUnsupported    = "model_unsupported"
	RelayFailureContextOverflow     = "context_overflow"
	RelayFailureRateLimited         = "rate_limited"
	RelayFailureQuotaExhausted      = "quota_exhausted"
	RelayFailureServerOverloaded    = "server_overloaded"
)

// RelayResult 中继执行结果回调
type RelayResult struct {
	AccountID  string `json:"account_id"`
	StatusCode int    `json:"status_code"`
	DurationMs int64  `json:"duration_ms"`
	IsSuccess  bool   `json:"is_success"`
	Error      string `json:"error,omitempty"`
	ModelName  string `json:"model_name,omitempty"`
	ModelID    string `json:"model_id,omitempty"`
	// FailureKind requires explicit evidence, never just an HTTP status.
	// client_cancelled / downstream_error only release the reservation, without telemetry or breaker feedback.
	// upstream_transport records an upstream transport failure for the breaker, never a model/account/quota denial.
	// quota_exhausted / account_unavailable / model_unsupported retain their explicit upstream denial scopes.
	FailureKind string `json:"failure_kind,omitempty"`
}
