package controlplane

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// controlStateFilePath 返回当前服务的 control.json 路径。
func controlStateFilePath(s *Service) string {
	if s == nil || s.Paths == nil {
		return ""
	}
	return s.Paths.ControlStateFile()
}

// BuildControlAccounts 返回全脱敏的账号与双池配额摘要（不含任何 OAuth Token）。
func BuildControlAccounts(s *Service) []model.ControlAccountSummary {
	if s == nil || s.Accounts == nil {
		return []model.ControlAccountSummary{}
	}
	accounts := s.GetAccounts()
	quotas := s.Accounts.QuotasSnapshotReadOnly()
	cooldowns := s.GetAccountPoolCooldownScopes()
	excluded := map[string]bool{}
	if s.Config != nil {
		for _, id := range model.NormalizeRelayExcludedAccountIDs(s.Config.GetRelayConfig().ExcludedAccountIDs, accounts) {
			excluded[id] = true
		}
	}

	out := make([]model.ControlAccountSummary, 0, len(accounts))
	for _, acc := range accounts {
		// 账号凭据仍有效时也可能因配额被拒而暂时无法入池。
		snap, hasQuota := quotas[acc.ID]
		item := model.ControlAccountSummary{
			ID:                  acc.ID,
			Email:               acc.Profile.Email,
			Name:                acc.Profile.Name,
			Tier:                acc.Profile.Tier,
			Status:              acc.Status,
			IsActive:            acc.IsActive,
			HasUsableCredential: acc.HasUsableCredential,
			HasRefreshToken:     acc.HasRefreshToken,
			Disabled:            acc.Disabled,
			ExcludedFromPool:    excluded[acc.ID],
			PoolMember:          !excluded[acc.ID] && s.EligibleMember(acc, &snap),
			IsPinned:            acc.IsPinned,
			UltraTier:           acc.UltraTier,
			Tags:                acc.Tags,
			Note:                controlAccountNote(acc.CustomNote),
			Proxy:               controlProxySummary(acc.ProxyConfig),
			CooldownScopes:      cooldowns[acc.ID],
		}
		if hasQuota {
			fillControlQuotaSummary(&item, snap)
		}
		out = append(out, item)
	}
	return out
}

func controlAccountNote(note *string) string {
	if note == nil {
		return ""
	}
	return strings.TrimSpace(*note)
}

func controlProxySummary(cfg *model.AccountProxyConfig) *model.ControlAccountProxySummary {
	if cfg == nil || !cfg.Enabled {
		return nil
	}
	return &model.ControlAccountProxySummary{
		Enabled:  true,
		Protocol: cfg.Protocol,
		Host:     cfg.Host,
		Port:     cfg.Port,
		HasAuth:  cfg.Username != nil && strings.TrimSpace(*cfg.Username) != "",
	}
}

func fillControlQuotaSummary(item *model.ControlAccountSummary, snap model.AccountQuotaSnapshot) {
	if snap.IsForbidden {
		item.QuotaError = "account_forbidden"
	} else if snap.IsError {
		item.QuotaError = "quota_refresh_failed"
	}
	if len(snap.BankedResets) > 0 {
		item.BankedResets = slices.Clone(snap.BankedResets)
	}
	for _, group := range snap.Groups {
		if group.BucketMatchesScope("gemini") {
			item.Gemini5h = minWindowSummary(group.Buckets, model.QuotaWindowFiveHour)
			item.GeminiWeekly = minWindowSummary(group.Buckets, model.QuotaWindowWeekly)
		} else if group.BucketMatchesScope("claude") {
			item.Claude5h = minWindowSummary(group.Buckets, model.QuotaWindowFiveHour)
			item.ClaudeWeekly = minWindowSummary(group.Buckets, model.QuotaWindowWeekly)
		}
	}
}

func minWindowSummary(buckets []model.ModelQuotaInfo, window model.QuotaWindow) *model.ControlQuotaWindowSummary {
	var best *model.ModelQuotaInfo
	for i := range buckets {
		b := &buckets[i]
		if b.Disabled || b.Window != window {
			continue
		}
		if best == nil || b.RemainingFraction < best.RemainingFraction {
			best = b
		}
	}
	if best == nil {
		return nil
	}
	out := &model.ControlQuotaWindowSummary{Percent: best.Percentage}
	if best.ResetTimeIso != nil {
		out.ResetTime = strings.TrimSpace(*best.ResetTimeIso)
	}
	return out
}

// BuildControlHosts 返回四个宿主的精简状态、冲突标记与 CLI 启动命令。
func BuildControlHosts(s *Service, fresh bool) []model.ControlHostSummary {
	if s == nil {
		return []model.ControlHostSummary{}
	}
	var raw []model.HostDetailedStatus
	if fresh {
		raw = s.RefreshHosts()
	} else {
		raw = s.GetHosts()
	}
	port := s.GatewayPort()
	out := make([]model.ControlHostSummary, 0, len(raw))
	for _, h := range raw {
		item := model.ControlHostSummary{
			Type:                    h.Type,
			Name:                    h.Name,
			IsInstalled:             h.IsInstalled,
			IsRunning:               h.IsRunning,
			IntegrationState:        h.IntegrationState,
			ConfigurationState:      h.ConfigurationState,
			RuntimeRouteState:       h.RuntimeRouteState,
			RestartRequired:         h.RestartRequired,
			PassthroughActive:       h.PassthroughActive,
			InstallPath:             h.InstallPath,
			Version:                 h.Version,
			LocalGeminiApiKeyActive: h.LocalGeminiApiKeyActive,
			LocalGeminiApiKeySource: h.LocalGeminiApiKeySource,
		}
		if h.ActiveEmail != nil {
			item.ActiveEmail = strings.TrimSpace(*h.ActiveEmail)
		}
		if h.ExternalEndpoint != nil {
			item.ExternalEndpoint = controlEndpoint(*h.ExternalEndpoint)
		}
		if model.NormalizeCoreHostType(h.Type) == model.HostTypeCLI {
			if port > 0 && port != model.DefaultGoProxyPort {
				item.CLILaunchCommand = model.CloudCodeURLEnv + "=" + model.LoopbackHTTPURL(port) + " agy-studio"
			} else {
				item.CLILaunchCommand = "agy-studio"
			}
		}
		out = append(out, item)
	}
	return out
}

// BuildControlBYOKProviders 返回全脱敏的 BYOK 服务商与已绑定模型列表（严禁返回明文 API Key）。
func BuildControlBYOKProviders(s *Service) []model.ControlBYOKProviderSummary {
	if s == nil || s.Config == nil {
		return []model.ControlBYOKProviderSummary{}
	}
	return providerSummaries(s.Config.Get())
}

func providerSummaries(cfg model.AppConfig) []model.ControlBYOKProviderSummary {
	bindingsByProvider := make(map[string][]model.ControlBYOKModelSummary, len(cfg.Providers))
	for _, b := range cfg.ProviderModelBindings {
		bindingsByProvider[b.ProviderConfigID] = append(bindingsByProvider[b.ProviderConfigID], toControlBYOKModelSummary(b))
	}
	out := make([]model.ControlBYOKProviderSummary, 0, len(cfg.Providers))
	for _, p := range cfg.Providers {
		models := bindingsByProvider[p.ID]
		if models == nil {
			models = []model.ControlBYOKModelSummary{}
		}
		out = append(out, toControlBYOKProviderSummary(p, models))
	}
	return out
}

func toControlBYOKModelSummary(b model.ProviderModelBinding) model.ControlBYOKModelSummary {
	vision := false
	for _, m := range b.Capabilities.InputModalities {
		if m == model.ModelModalityImage {
			vision = true
			break
		}
	}
	reasoning := b.Capabilities.Reasoning.Supported != nil && *b.Capabilities.Reasoning.Supported
	var levels []string
	if len(b.Capabilities.Reasoning.Levels) > 0 {
		for k := range b.Capabilities.Reasoning.Levels {
			levels = append(levels, k)
		}
		slices.Sort(levels)
	}
	return model.ControlBYOKModelSummary{
		BindingID:       b.BindingID,
		ProviderModelID: b.ProviderModelID,
		DisplayName:     b.EffectiveDisplayName(),
		Vendor:          b.ProviderVendor,
		Enabled:         b.Enabled,
		ShowFast:        b.ShowFast,
		ContextWindow:   b.TokenLimits.ContextWindow,
		OutputLimit:     b.TokenLimits.OutputTokenLimit,
		Tools:           b.Capabilities.Tools,
		Reasoning:       reasoning,
		ReasoningLevels: levels,
		Vision:          vision,
	}
}

func toControlBYOKProviderSummary(p model.Provider, models []model.ControlBYOKModelSummary) model.ControlBYOKProviderSummary {
	apiKey := ""
	if p.APIKey != nil {
		apiKey = strings.TrimSpace(*p.APIKey)
	}
	credFile := ""
	if p.CredentialsFile != nil {
		credFile = strings.TrimSpace(*p.CredentialsFile)
	}
	return model.ControlBYOKProviderSummary{
		ID:                        p.ID,
		Name:                      p.Name,
		Protocol:                  p.Protocol,
		BaseURL:                   controlEndpoint(p.BaseURL),
		Enabled:                   p.Enabled,
		HasAPIKey:                 apiKey != "",
		APIKeyMask:                maskSecretTail(apiKey),
		HasCredentialsFile:        credFile != "",
		GCPProjectID:              model.StringOrEmpty(p.GCPProjectID),
		GCPLocation:               model.StringOrEmpty(p.GCPLocation),
		HasCustomModelsEndpoint:   p.ModelsEndpoint != nil && strings.TrimSpace(*p.ModelsEndpoint) != "",
		HasCustomGenerateEndpoint: p.GenerateEndpoint != nil && strings.TrimSpace(*p.GenerateEndpoint) != "",
		ConnectTimeoutMs:          p.ConnectTimeoutMs,
		RequestTimeoutMs:          p.RequestTimeoutMs,
		StreamIdleTimeoutMs:       p.StreamIdleTimeoutMs,
		MaxRetries:                p.MaxRetries,
		SendPromptCacheKey:        p.SendPromptCacheKey,
		Models:                    models,
	}
}

// 自定义端点可能把认证放在 URL 的用户信息、查询、路径或片段中。
func controlEndpoint(raw string) string {
	return SanitizeControlEndpoint(raw)
}

func maskSecretTail(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "{") {
		return "service_account_json(redacted)"
	}
	if len(trimmed) <= 8 {
		return "****"
	}
	return trimmed[:3] + "..." + trimmed[len(trimmed)-4:]
}

// BuildControlStatus 一次性聚合面向外部 AI 的全局只读状态快照（全脱敏）。
func BuildControlStatus(s *Service) model.ControlStatusSnapshot {
	cfg := s.GetConfig()
	hosts := BuildControlHosts(s, false)
	accounts := BuildControlAccounts(s)
	providers := providerSummaries(cfg)
	cdpStatuses, _ := s.GetHostCDPStatus()
	hudCfg, _ := s.GetComposerConfig()
	upstream := SanitizeUpstreamHealth(s.GetUpstreamHealth())

	enabledBYOK := 0
	for _, p := range providers {
		for _, m := range p.Models {
			if m.Enabled {
				enabledBYOK++
			}
		}
	}
	snap := model.ControlStatusSnapshot{
		App:                s.GetAppInfo(),
		Summary:            s.GetSummary(),
		UpstreamHealth:     upstream,
		OutboundProxyMode:  cfg.OutboundProxy.Mode,
		OutboundEndpoint:   s.Clients.EffectiveOutboundEndpointLabel(cfg.OutboundProxy, s.GatewayPort()),
		RelayConfig:        cfg.AccountPoolRelayConfig,
		Hosts:              hosts,
		Accounts:           accounts,
		BYOKProviders:      providers,
		ComposerHUDConfig:  hudCfg,
		HostCDPStatuses:    SanitizeHostCDPStatuses(cdpStatuses),
		HostExperiments:    s.GetHostExperimentsStatus(),
		Theme:              buildControlThemeSummary(s, cfg),
		OfficialModelCount: upstream.CachedModelCount,
		EnabledBYOKCount:   enabledBYOK,
	}
	snap.Warnings, snap.SuggestedNextAction = deriveControlStatusHints(snap)
	return snap
}

func buildControlThemeSummary(s *Service, cfg model.AppConfig) model.ControlThemeSummary {
	summary := model.ControlThemeSummary{
		ThemeMode:    cfg.ThemeMode,
		ThemePalette: cfg.ThemePalette,
	}
	if s == nil || s.API == nil {
		return summary
	}
	catalog := s.ListThemes()
	summary.HostThemeMode = catalog.HostThemeMode
	summary.HostActiveLightPreset = catalog.HostActiveLightPreset
	summary.HostActiveDarkPreset = catalog.HostActiveDarkPreset
	for _, pack := range catalog.Packs {
		if pack.InstalledInApp || pack.Source == model.ThemeSourceAntigravityPlugin {
			summary.InstalledHostThemes++
		}
		if pack.ActiveInHost && summary.ActiveHostPackID == "" {
			summary.ActiveHostPackID = pack.PackID
		}
	}
	return summary
}

func deriveControlStatusHints(snap model.ControlStatusSnapshot) ([]string, []string) {
	var warnings, actions []string
	if !snap.Summary.IsRunning {
		warnings = append(warnings, "本地代理网关未运行")
	}
	if len(snap.Accounts) == 0 && snap.EnabledBYOKCount == 0 {
		actions = append(actions, "尚未登录 Google 账号且未启用 BYOK 模型，可运行: studioctl account login --wait 120 或 studioctl byok add")
	}
	for _, h := range snap.Hosts {
		if h.RestartRequired {
			warnings = append(warnings, fmt.Sprintf("%s 已写入接管配置但需重启才能生效", h.Name))
			actions = append(actions, fmt.Sprintf("提醒用户保存工作并确认后，运行: studioctl host restart %s --confirm", h.Type))
		}
		if h.LocalGeminiApiKeyActive {
			warnings = append(warnings, fmt.Sprintf("%s 检测到本地 Gemini API Key，请求会绕过 Studio 账号池与自定义模型", h.Name))
			actions = append(actions, fmt.Sprintf("征得用户同意后运行: studioctl host clear-local-key %s --confirm", h.Type))
		}
		if h.ExternalEndpoint != "" {
			warnings = append(warnings, fmt.Sprintf("%s 检测到外部环境变量代理残留: %s", h.Name, h.ExternalEndpoint))
		}
	}
	if snap.UpstreamHealth.Status != "" && snap.UpstreamHealth.Status != model.UpstreamStatusHealthy {
		warnings = append(warnings, fmt.Sprintf("上游节点状态异常 (%s)", snap.UpstreamHealth.Kind))
		actions = append(actions, "运行 studioctl doctor --json 排查网络与节点健康")
	}
	return warnings, actions
}

// BuildControlDoctor 运行面向外部 AI 排障的综合网络、宿主与脱敏异常日志体检。
func BuildControlDoctor(s *Service, hostType string) model.ControlDoctorReport {
	report := model.ControlDoctorReport{
		CheckedAt:        time.Now().UnixMilli(),
		GatewayRunning:   s.GatewayRunning(),
		GatewayPort:      s.GatewayPort(),
		UpstreamHealth:   SanitizeUpstreamHealth(s.GetUpstreamHealth()),
		NetworkDiagnosis: s.DiagnoseNetwork(),
		CurrentNetwork:   s.ProbeCurrentNetwork(),
		Hosts:            BuildControlHosts(s, true),
	}
	report.NetworkDiagnosis.AIAdvice = ""
	report.NetworkDiagnosis.Checks = slices.Clone(report.NetworkDiagnosis.Checks)
	for i := range report.NetworkDiagnosis.Checks {
		report.NetworkDiagnosis.Checks[i].Detail = ""
	}
	report.CurrentNetwork.AntigravityError, report.CurrentNetwork.GatewayDetail = "", ""
	if verify, err := s.VerifyHostLaunchConfig(strings.TrimSpace(hostType)); err == nil {
		report.LaunchVerification = verify
	}
	report.RecentErrors = recentFailedLogSummaries(s, 10)
	report.Issues, report.NextActions = summarizeDoctorIssues(report)
	return report
}

func recentFailedLogSummaries(s *Service, limit int) []model.ControlDoctorLogEntry {
	if s == nil || s.Activity == nil || limit <= 0 {
		return nil
	}
	page, err := s.GetActivityLogs(&model.ActivityQuery{
		Page:     1,
		PageSize: limit,
		Statuses: []string{"failed"},
	})
	if err != nil || page == nil || len(page.Items) == 0 {
		return nil
	}
	var providers []model.Provider
	if s.Config != nil {
		providers = s.Config.ReadOnlySnapshot().Providers
	}
	out := make([]model.ControlDoctorLogEntry, 0, len(page.Items))
	for _, row := range page.Items {
		out = append(out, model.ControlDoctorLogEntry{
			Timestamp:     row.Timestamp,
			ClientSource:  model.StringOrEmpty(row.ClientSource),
			ModelID:       SanitizeControlModelLabel(model.StringOrEmpty(row.ModelID), providers...),
			StatusCode:    row.StatusCode,
			DurationMs:    row.DurationMs,
			ErrorSource:   model.StringOrEmpty(row.ErrorSource),
			ProviderName:  SanitizeControlModelLabel(model.StringOrEmpty(row.ProviderName), providers...),
			RouteDecision: model.StringOrEmpty(row.RoutingStrategy),
		})
	}
	return out
}

func summarizeDoctorIssues(report model.ControlDoctorReport) ([]string, []string) {
	var issues, actions []string
	if !report.GatewayRunning {
		issues = append(issues, "Studio 本地网关未运行")
		actions = append(actions, "检查端口冲突或重启 Studio")
	}
	if report.NetworkDiagnosis.Issue != "" && report.NetworkDiagnosis.Issue != "ok" {
		issues = append(issues, "网络体检异常: "+string(report.NetworkDiagnosis.Issue))
	}
	if report.LaunchVerification != nil && report.LaunchVerification.Overall != "ok" {
		issues = append(issues, fmt.Sprintf("宿主启动链路检测(%s): %s", report.LaunchVerification.Overall, report.LaunchVerification.Summary))
	}
	for _, h := range report.Hosts {
		if h.RestartRequired {
			issues = append(issues, fmt.Sprintf("%s 待重启生效", h.Name))
			actions = append(actions, fmt.Sprintf("确认保存工作后运行: studioctl host restart %s --confirm", h.Type))
		}
		if h.LocalGeminiApiKeyActive {
			issues = append(issues, fmt.Sprintf("%s 存在本地 Gemini API Key 冲突", h.Name))
			actions = append(actions, fmt.Sprintf("确认后运行: studioctl host clear-local-key %s --confirm", h.Type))
		}
	}
	return issues, actions
}

// ApplyControlRelayConfig 在后端自动持有最新 ConfigRevision 执行账号池调度局部更新。
func ApplyControlRelayConfig(s *Service, in RelayConfigInput) (model.AccountPoolRelayConfig, error) {
	if s == nil || s.Config == nil {
		return model.AccountPoolRelayConfig{}, fmt.Errorf("配置存储未初始化")
	}
	cfg := s.GetConfig()
	next := cfg.AccountPoolRelayConfig
	if in.Enabled != nil {
		next.Enabled = *in.Enabled
	}
	if in.Strategy != nil && strings.TrimSpace(*in.Strategy) != "" {
		next.Strategy = model.AccountSelectionStrategy(strings.ToUpper(strings.TrimSpace(*in.Strategy)))
	}
	if err := in.applyThresholds(&next); err != nil {
		return next, err
	}
	if in.RateLimitCooldownSeconds != nil {
		next.RateLimitCooldownSeconds = *in.RateLimitCooldownSeconds
	}
	if in.ExcludedAccountIDs != nil || len(in.Exclude)+len(in.Include) > 0 {
		if (in.ExcludedAccountIDs != nil && len(in.Exclude)+len(in.Include) > 0) || (len(in.Exclude) > 0 && len(in.Include) > 0) {
			return next, fmt.Errorf("追加排除、恢复和替换名单每次只能选一种")
		}
		accounts := s.GetAccounts()
		targets := append(in.Exclude, in.Include...)
		if in.ExcludedAccountIDs != nil {
			targets = *in.ExcludedAccountIDs
		}
		ids := model.NormalizeRelayAccountIDs(targets, accounts)
		if len(targets) != 0 && len(ids) == 0 {
			return next, fmt.Errorf("账号名单不能为空白")
		}
		known := make(map[string]bool, len(accounts))
		for _, acc := range accounts {
			known[acc.ID] = true
		}
		for _, id := range ids {
			if !known[id] && !slices.Contains(next.ExcludedAccountIDs, id) {
				return next, fmt.Errorf("找不到账号，请核对账号列表")
			}
		}
		switch {
		case in.ExcludedAccountIDs != nil:
			next.ExcludedAccountIDs = ids
		case len(in.Include) > 0:
			next.ExcludedAccountIDs = slices.DeleteFunc(next.ExcludedAccountIDs, func(id string) bool { return slices.Contains(ids, id) })
		default:
			next.ExcludedAccountIDs = append(next.ExcludedAccountIDs, ids...)
		}
	}
	if err := s.SetRelayConfig(next, cfg.ConfigRevision); err != nil {
		return model.AccountPoolRelayConfig{}, err
	}
	return s.GetConfig().AccountPoolRelayConfig, nil
}
