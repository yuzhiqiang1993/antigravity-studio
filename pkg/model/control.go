package model

// LocalControlSkillTarget 描述一个检测到的本机 AI 助手 Skill 安装目录。
type LocalControlSkillTarget struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Dir       string `json:"dir"`
	SkillFile string `json:"skill_file"`
	Detected  bool   `json:"detected"`
	Installed bool   `json:"installed"`
	Status    string `json:"status"` // missing / current / outdated / custom / blocked
}

// LocalControlPromptTemplate 描述界面上供用户一键复制发给任意外部 AI 的快捷引导语。
type LocalControlPromptTemplate struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Prompt string `json:"prompt"`
}

// LocalControlInfo 返回供前端设置页展示的本地 AI 控制面状态与一键安装信息（不含访问令牌明文）。
type LocalControlInfo struct {
	Enabled         bool                         `json:"enabled"`
	Running         bool                         `json:"running"`
	Port            int                          `json:"port"`
	StateFilePath   string                       `json:"state_file_path"`
	CLIPath         string                       `json:"cli_path"`
	CLIInstalled    bool                         `json:"cli_installed"`
	CLIStatus       string                       `json:"cli_status"` // 当前脚本静态检查，不代表已执行 CLI 或连接 MCP
	CLIInPath       bool                         `json:"cli_in_path"`
	CLICommand      string                       `json:"cli_command"`
	MCPConfigJSON   string                       `json:"mcp_config_json"`
	SkillTargets    []LocalControlSkillTarget    `json:"skill_targets"`
	PromptTemplates []LocalControlPromptTemplate `json:"prompt_templates"`
}

// ExternalControlActionEvent 描述外部 AI / CLI 通过本地控制面完成一次写操作后通知前端的轻量事件。
type ExternalControlActionEvent struct {
	Action    string `json:"action"`
	Summary   string `json:"summary"`
	Detail    string `json:"detail,omitempty"`
	Timestamp int64  `json:"timestamp"`
}

// ControlQuotaWindowSummary 精简后的配额窗口摘要（供外部 AI 决策，不含冗余模型数组）。
type ControlQuotaWindowSummary struct {
	Percent   int    `json:"percent"`
	ResetTime string `json:"reset_time,omitempty"`
}

// ControlAccountSummary 脱敏账号摘要（严禁包含任何 AccessToken / RefreshToken / IDToken）。
type ControlAccountSummary struct {
	ID                  string                      `json:"id"`
	Email               string                      `json:"email"`
	Name                string                      `json:"name,omitempty"`
	Tier                AccountTier                 `json:"tier"`
	Status              AccountStatus               `json:"status"`
	IsActive            bool                        `json:"is_active"`
	HasUsableCredential bool                        `json:"has_usable_credential"`
	HasRefreshToken     bool                        `json:"has_refresh_token"`
	Disabled            bool                        `json:"disabled"`
	ExcludedFromPool    bool                        `json:"excluded_from_pool"`
	PoolMember          bool                        `json:"pool_member"` // 计入 relay_pool_count，具体型号仍需单独判断
	IsPinned            bool                        `json:"is_pinned"`
	UltraTier           UltraTier                   `json:"ultra_tier,omitempty"`
	Tags                []string                    `json:"tags,omitempty"`
	Note                string                      `json:"note,omitempty"`
	Proxy               *ControlAccountProxySummary `json:"proxy,omitempty"`
	Gemini5h            *ControlQuotaWindowSummary  `json:"gemini_5h,omitempty"`
	GeminiWeekly        *ControlQuotaWindowSummary  `json:"gemini_weekly,omitempty"`
	Claude5h            *ControlQuotaWindowSummary  `json:"claude_5h,omitempty"`
	ClaudeWeekly        *ControlQuotaWindowSummary  `json:"claude_weekly,omitempty"`
	BankedResets        []BankedQuotaReset          `json:"banked_resets,omitempty"`
	QuotaError          string                      `json:"quota_error,omitempty"`
	CooldownScopes      []string                    `json:"cooldown_scopes,omitempty"`
}

// ControlAccountProxySummary 是账号专属代理的脱敏摘要，不含用户名和密码。
type ControlAccountProxySummary struct {
	Enabled  bool                  `json:"enabled"`
	Protocol OutboundProxyProtocol `json:"protocol"`
	Host     string                `json:"host"`
	Port     int                   `json:"port"`
	HasAuth  bool                  `json:"has_auth"`
}

// ControlCandidateRequest 通过控制面修改或查询账号的本机备选代理。
type ControlCandidateRequest struct {
	Accounts []string `json:"accounts"`
	Proxies  []string `json:"proxies,omitempty"`
	From     string   `json:"from,omitempty"`
	Confirm  bool     `json:"confirm,omitempty"`
}

// ControlVaultTrackingRequest 用于通过控制面调整密码本条目的自定义状态、冷静期和独立浏览器绑定。
type ControlVaultTrackingRequest struct {
	Target       string               `json:"target"`
	CreateEmail  string               `json:"create_email,omitempty"`
	Status       *string              `json:"status,omitempty"`
	CoolingStart *int64               `json:"cooling_start,omitempty"`
	CoolingDays  *int                 `json:"cooling_days,omitempty"`
	ClearCooling bool                 `json:"clear_cooling,omitempty"`
	Profile      *BrowserLaunchTarget `json:"profile,omitempty"`
	ClearProfile bool                 `json:"clear_profile,omitempty"`
}

// ControlHostSummary 宿主接入、运行态与冲突摘要。
type ControlHostSummary struct {
	Type                    HostType                 `json:"type"`
	Name                    string                   `json:"name"`
	IsInstalled             bool                     `json:"is_installed"`
	IsRunning               bool                     `json:"is_running"`
	IntegrationState        ClientIntegrationState   `json:"integration_state"`
	ConfigurationState      ClientConfigurationState `json:"configuration_state"`
	RuntimeRouteState       HostRuntimeRouteState    `json:"runtime_route_state,omitempty"`
	RestartRequired         bool                     `json:"restart_required"`
	PassthroughActive       bool                     `json:"passthrough_active"`
	ActiveEmail             string                   `json:"active_email,omitempty"`
	InstallPath             string                   `json:"install_path,omitempty"`
	Version                 string                   `json:"version,omitempty"`
	LocalGeminiApiKeyActive bool                     `json:"local_gemini_api_key_active"`
	LocalGeminiApiKeySource string                   `json:"local_gemini_api_key_source,omitempty"`
	ExternalEndpoint        string                   `json:"external_endpoint,omitempty"`
	CLILaunchCommand        string                   `json:"cli_launch_command,omitempty"`
}

// ControlBYOKModelSummary 脱敏后的自定义模型绑定摘要。
type ControlBYOKModelSummary struct {
	BindingID       string   `json:"binding_id"`
	ProviderModelID string   `json:"provider_model_id"`
	DisplayName     string   `json:"display_name"`
	Vendor          string   `json:"vendor,omitempty"`
	Enabled         bool     `json:"enabled"`
	ShowFast        bool     `json:"show_fast,omitempty"`
	ContextWindow   *int64   `json:"context_window,omitempty"`
	OutputLimit     *int64   `json:"output_limit,omitempty"`
	Tools           bool     `json:"tools"`
	Reasoning       bool     `json:"reasoning"`
	ReasoningLevels []string `json:"reasoning_levels,omitempty"`
	Vision          bool     `json:"vision"`
}

// ControlBYOKProviderSummary 脱敏后的 BYOK 服务商摘要（严禁暴露明文 API Key）。
type ControlBYOKProviderSummary struct {
	SendPromptCacheKey        bool                      `json:"send_prompt_cache_key"`
	ID                        string                    `json:"id"`
	Name                      string                    `json:"name"`
	Protocol                  ProviderProtocol          `json:"protocol"`
	BaseURL                   string                    `json:"base_url"`
	Enabled                   bool                      `json:"enabled"`
	HasAPIKey                 bool                      `json:"has_api_key"`
	APIKeyMask                string                    `json:"api_key_mask,omitempty"`
	HasCredentialsFile        bool                      `json:"has_credentials_file"`
	GCPProjectID              string                    `json:"gcp_project_id,omitempty"`
	GCPLocation               string                    `json:"gcp_location,omitempty"`
	HasCustomModelsEndpoint   bool                      `json:"has_custom_models_endpoint,omitempty"`
	HasCustomGenerateEndpoint bool                      `json:"has_custom_generate_endpoint,omitempty"`
	ConnectTimeoutMs          int64                     `json:"connect_timeout_ms,omitempty"`
	RequestTimeoutMs          int64                     `json:"request_timeout_ms,omitempty"`
	StreamIdleTimeoutMs       int64                     `json:"stream_idle_timeout_ms,omitempty"`
	MaxRetries                int                       `json:"max_retries,omitempty"`
	Models                    []ControlBYOKModelSummary `json:"models"`
}

// ControlThemeSummary 描述 Studio 自身外观与 Antigravity 宿主当前主题的精简状态摘要。
type ControlThemeSummary struct {
	ThemeMode             string `json:"theme_mode"`
	ThemePalette          string `json:"theme_palette"`
	HostThemeMode         string `json:"host_theme_mode,omitempty"`
	HostActiveLightPreset string `json:"host_active_light_preset,omitempty"`
	HostActiveDarkPreset  string `json:"host_active_dark_preset,omitempty"`
	ActiveHostPackID      string `json:"active_host_pack_id,omitempty"`
	InstalledHostThemes   int    `json:"installed_host_themes"`
}

// ControlStatusSnapshot 一次性聚合给外部 AI 的完整只读状态快照（全脱敏）。
type ControlStatusSnapshot struct {
	App                 AppInfo                      `json:"app"`
	Summary             SystemSummaryDTO             `json:"summary"`
	UpstreamHealth      UpstreamHealthStatus         `json:"upstream_health"`
	OutboundProxyMode   OutboundProxyMode            `json:"outbound_proxy_mode"`
	OutboundEndpoint    string                       `json:"outbound_endpoint,omitempty"`
	RelayConfig         AccountPoolRelayConfig       `json:"relay_config"`
	Hosts               []ControlHostSummary         `json:"hosts"`
	Accounts            []ControlAccountSummary      `json:"accounts"`
	BYOKProviders       []ControlBYOKProviderSummary `json:"byok_providers"`
	ComposerHUDConfig   ComposerHUDConfig            `json:"composer_hud_config"`
	HostCDPStatuses     []HostCDPStatus              `json:"host_cdp_statuses"`
	HostExperiments     HostExperimentsStatus        `json:"host_experiments"`
	Theme               ControlThemeSummary          `json:"theme"`
	OfficialModelCount  int                          `json:"official_model_count"`
	EnabledBYOKCount    int                          `json:"enabled_byok_count"`
	Warnings            []string                     `json:"warnings,omitempty"`
	SuggestedNextAction []string                     `json:"suggested_next_actions,omitempty"`
}

// ControlDoctorLogEntry 最近失败请求的脱敏元数据（绝不含请求/响应正文）。
type ControlDoctorLogEntry struct {
	Timestamp     int64  `json:"timestamp"`
	ClientSource  string `json:"client_source,omitempty"`
	ModelID       string `json:"model_id,omitempty"`
	StatusCode    int    `json:"status_code"`
	DurationMs    int64  `json:"duration_ms"`
	ErrorSource   string `json:"error_source,omitempty"`
	ProviderName  string `json:"provider_name,omitempty"`
	RouteDecision string `json:"route_decision,omitempty"`
}

// ControlDoctorReport 面向外部 AI 排障的综合体检报告。
type ControlDoctorReport struct {
	CheckedAt          int64                         `json:"checked_at"`
	GatewayRunning     bool                          `json:"gateway_running"`
	GatewayPort        int                           `json:"gateway_port"`
	UpstreamHealth     UpstreamHealthStatus          `json:"upstream_health"`
	NetworkDiagnosis   NetworkDiagnosis              `json:"network_diagnosis"`
	CurrentNetwork     CurrentNetworkStatus          `json:"current_network"`
	LaunchVerification *HostLaunchVerificationResult `json:"launch_verification,omitempty"`
	Hosts              []ControlHostSummary          `json:"hosts"`
	RecentErrors       []ControlDoctorLogEntry       `json:"recent_errors,omitempty"`
	Issues             []string                      `json:"issues,omitempty"`
	NextActions        []string                      `json:"next_actions,omitempty"`
}

// ControlBYOKModelInput 外部 AI 指定要绑定的单个模型定义（大部分字段可选，会自动结合上游目录补齐）。
type ControlBYOKModelInput struct {
	ID                string   `json:"id"`
	DisplayName       string   `json:"display_name,omitempty"`
	Vendor            string   `json:"vendor,omitempty"`
	ContextWindow     *int64   `json:"context_window,omitempty"`
	OutputLimit       *int64   `json:"output_limit,omitempty"`
	Tools             *bool    `json:"tools,omitempty"`
	Reasoning         *bool    `json:"reasoning,omitempty"`
	ReasoningLevels   []string `json:"reasoning_levels,omitempty"`
	AutoReasoning     *string  `json:"auto_reasoning,omitempty"`
	ThinkingBudget    *int     `json:"thinking_budget,omitempty"`
	MinThinkingBudget *int     `json:"min_thinking_budget,omitempty"`
	ShowFast          *bool    `json:"show_fast,omitempty"`
	Vision            *bool    `json:"vision,omitempty"`
	Enabled           *bool    `json:"enabled,omitempty"`
}

// ControlBYOKModelUpdateRequest 局部更新单个已保存 BYOK 绑定的显示名、上下文上限、能力与思考档位。
type ControlBYOKModelUpdateRequest struct {
	BindingID         string    `json:"binding_id"`
	DisplayName       *string   `json:"display_name,omitempty"`
	Vendor            *string   `json:"vendor,omitempty"`
	ContextWindow     *int64    `json:"context_window,omitempty"`
	OutputLimit       *int64    `json:"output_limit,omitempty"`
	Tools             *bool     `json:"tools,omitempty"`
	Vision            *bool     `json:"vision,omitempty"`
	ShowFast          *bool     `json:"show_fast,omitempty"`
	Reasoning         *bool     `json:"reasoning,omitempty"`
	ReasoningLevels   *[]string `json:"reasoning_levels,omitempty"`
	AutoReasoning     *string   `json:"auto_reasoning,omitempty"`
	ThinkingBudget    *int      `json:"thinking_budget,omitempty"`
	MinThinkingBudget *int      `json:"min_thinking_budget,omitempty"`
}

// ControlBYOKUpsertRequest 一键添加或更新 BYOK 服务商及模型的高阶请求。
type ControlBYOKUpsertRequest struct {
	SendPromptCacheKey   *bool                   `json:"send_prompt_cache_key,omitempty"`
	ProviderID           string                  `json:"provider_id,omitempty"`
	PresetID             string                  `json:"preset_id,omitempty"`
	Name                 string                  `json:"name,omitempty"`
	Protocol             ProviderProtocol        `json:"protocol,omitempty"`
	BaseURL              string                  `json:"base_url,omitempty"`
	ModelsEndpoint       *string                 `json:"models_endpoint,omitempty"`
	GenerateEndpoint     *string                 `json:"generate_endpoint,omitempty"`
	ConnectTimeoutMs     *int64                  `json:"connect_timeout_ms,omitempty"`
	RequestTimeoutMs     *int64                  `json:"request_timeout_ms,omitempty"`
	StreamIdleTimeoutMs  *int64                  `json:"stream_idle_timeout_ms,omitempty"`
	MaxRetries           *int                    `json:"max_retries,omitempty"`
	Enabled              *bool                   `json:"enabled,omitempty"`
	APIKey               string                  `json:"api_key,omitempty"`
	CredentialsFile      string                  `json:"credentials_file,omitempty"`
	ClearCredentialsFile bool                    `json:"clear_credentials_file,omitempty"`
	GCPProjectID         string                  `json:"gcp_project_id,omitempty"`
	GCPLocation          string                  `json:"gcp_location,omitempty"`
	Models               []ControlBYOKModelInput `json:"models,omitempty"`
	AutoFetch            bool                    `json:"auto_fetch,omitempty"`
	AutoFetchLimit       int                     `json:"auto_fetch_limit,omitempty"`
	ModelFilter          string                  `json:"model_filter,omitempty"`
	ReplaceModels        bool                    `json:"replace_models,omitempty"`
	TestConnection       bool                    `json:"test_connection,omitempty"`
}

// ControlBYOKUpsertResult 一键添加/更新 BYOK 后的结构化反馈（脱敏）。
type ControlBYOKUpsertResult struct {
	Created            bool                       `json:"created"`
	Provider           ControlBYOKProviderSummary `json:"provider"`
	FetchedModelCount  int                        `json:"fetched_model_count,omitempty"`
	FetchWarning       string                     `json:"fetch_warning,omitempty"`
	TestResults        []ModelTestResult          `json:"test_results,omitempty"`
	NeedsClientRefresh bool                       `json:"needs_client_refresh"`
}

// ControlOAuthStatus 描述当前外部 AI 发起的 Google OAuth 流程状态。
type ControlOAuthStatus struct {
	State           string                 `json:"state"` // idle | pending | succeeded | failed | cancelled
	FlowID          string                 `json:"flow_id,omitempty"`
	TargetAccountID string                 `json:"target_account_id,omitempty"`
	AuthURL         string                 `json:"auth_url,omitempty"`
	RedirectURI     string                 `json:"redirect_uri,omitempty"`
	BrowserOpen     *ExternalURLOpenResult `json:"browser_open,omitempty"`
	StartedAt       int64                  `json:"started_at,omitempty"`
	CompletedAt     int64                  `json:"completed_at,omitempty"`
	Account         *ControlAccountSummary `json:"account,omitempty"`
	Error           string                 `json:"error,omitempty"`
}

// ControlModelTestSummary 只保留测试证据，服务商原始报错和文本可能包含凭据。
func ControlModelTestSummary(result *ModelTestResult, bindingID string) ModelTestResult {
	if result == nil {
		return ModelTestResult{BindingID: bindingID, Status: "error", Error: "未能完成测试，请检查服务商配置和网络"}
	}
	out := ModelTestResult{
		BindingID: result.BindingID, Status: result.Status, LatencyMs: result.LatencyMs,
		StatusCode: result.StatusCode, ServiceTierStatus: result.ServiceTierStatus,
		ReasoningLevel: result.ReasoningLevel,
	}
	if out.Status != "success" {
		out.Error = "模型测试未通过，请核对具体绑定、协议和授权"
	}
	return out
}
