package controlplane

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// TraySettingsInput 局部更新系统托盘显示配置。
type TraySettingsInput struct {
	ShowOnlyIcon       *bool   `json:"show_only_icon,omitempty"`
	Style              *string `json:"style,omitempty"`
	ShowActiveSessions *bool   `json:"show_active_sessions,omitempty"`
	ShowAvgDuration    *bool   `json:"show_avg_duration,omitempty"`
	ShowTPS            *bool   `json:"show_tps,omitempty"`
	ShowLatestModel    *bool   `json:"show_latest_model,omitempty"`
}

// HostLaunchArgsInput 设置或清除桌面宿主自定义启动参数。
type HostLaunchArgsInput struct {
	Host  string `json:"host"`
	Args  string `json:"args,omitempty"`
	Clear bool   `json:"clear,omitempty"`
}

// HostLaunchExclusionsInput 设置桌面宿主显式移除的自动注入项白名单。
type HostLaunchExclusionsInput struct {
	Host     string   `json:"host"`
	Excluded []string `json:"excluded"`
}

// GeneralSettingsInput 汇聚系统通用、外观动效、托盘、通知、日志、性能、场景预设、全局快捷键与宿主启动配置。
type GeneralSettingsInput struct {
	Preset                              *string                    `json:"preset,omitempty"`
	ReduceMotion                        *bool                      `json:"reduce_motion,omitempty"`
	DesktopNotificationsEnabled         *bool                      `json:"desktop_notifications_enabled,omitempty"`
	AutoCheckUpdate                     *bool                      `json:"auto_check_update,omitempty"`
	AutoDownloadUpdate                  *bool                      `json:"auto_download_update,omitempty"`
	DeveloperMode                       *bool                      `json:"developer_mode,omitempty"`
	LightweightMode                     *bool                      `json:"lightweight_mode,omitempty"`
	GraphicsRenderMode                  *string                    `json:"graphics_render_mode,omitempty"`
	SessionAutoRefreshSeconds           *int                       `json:"session_auto_refresh_seconds,omitempty"`
	ActivityAutoScroll                  *bool                      `json:"activity_auto_scroll,omitempty"`
	CollectNonChatLogs                  *bool                      `json:"collect_non_chat_logs,omitempty"`
	ActivityPersistenceEnabled          *bool                      `json:"activity_persistence_enabled,omitempty"`
	ActivityRetentionDays               *int                       `json:"activity_retention_days,omitempty"`
	CommunityQuotaBenchmarkShareEnabled *bool                      `json:"community_quota_benchmark_share_enabled,omitempty"`
	HostLaunchProxyEnvEnabled           *bool                      `json:"host_launch_proxy_env_enabled,omitempty"`
	CustomPricingPath                   *string                    `json:"custom_pricing_path,omitempty"`
	GlobalShowWindowShortcut            *string                    `json:"global_show_window_shortcut,omitempty"`
	GlobalToggleTrayShortcut            *string                    `json:"global_toggle_tray_shortcut,omitempty"`
	RetryGlobalShortcuts                bool                       `json:"retry_global_shortcuts,omitempty"`
	Tray                                *TraySettingsInput         `json:"tray,omitempty"`
	HostLaunchArgs                      *HostLaunchArgsInput       `json:"host_launch_args,omitempty"`
	HostLaunchExclusions                *HostLaunchExclusionsInput `json:"host_launch_excluded_injections,omitempty"`
}

// HasAny 判断是否指定了任意一项通用设置变更或重试操作。
func (in GeneralSettingsInput) HasAny() bool {
	return in != (GeneralSettingsInput{})
}

// ApplyGeneralSettings 校验并局部更新一组系统通用配置。
func ApplyGeneralSettings(s *Service, in GeneralSettingsInput) error {
	if s == nil || s.Config == nil {
		return fmt.Errorf("配置存储未初始化")
	}
	if err := validateGeneralSettings(in); err != nil {
		return err
	}
	preset := ""
	if in.Preset != nil {
		var err error
		preset, err = normalizeSettingsPreset(*in.Preset)
		if err != nil {
			return err
		}
	}
	// 只重试快捷键注册时无须保存配置。
	retry := in.RetryGlobalShortcuts
	in.RetryGlobalShortcuts = false
	if in.HasAny() {
		applyWindow := in.LightweightMode != nil || preset != ""
		if err := s.UpdateGeneral(applyWindow, func(c *model.AppConfig) error {
			if preset != "" {
				model.ApplySettingsPreset(c, preset)
			}
			return applyGeneralSettingsLocked(c, in)
		}); err != nil {
			return err
		}
		if s.AfterGeneralPatch != nil {
			retentionChanged := in.ActivityRetentionDays != nil || preset == model.SettingsPresetDefault
			shortcutsChanged := in.GlobalShowWindowShortcut != nil || in.GlobalToggleTrayShortcut != nil
			s.AfterGeneralPatch(in.CustomPricingPath != nil, retentionChanged, shortcutsChanged)
		}
	}
	if retry && s.API != nil {
		_ = s.RetryGlobalShortcuts()
	}
	return nil
}

func validateGeneralSettings(in GeneralSettingsInput) error {
	if in.SessionAutoRefreshSeconds != nil && (*in.SessionAutoRefreshSeconds < 0 || *in.SessionAutoRefreshSeconds > 3600) {
		return fmt.Errorf("会话自动刷新间隔需在 0 到 3600 秒之间（0 表示关闭）")
	}
	if in.GraphicsRenderMode != nil {
		mode, ok := model.NormalizeGraphicsRenderMode(*in.GraphicsRenderMode)
		if !ok {
			return fmt.Errorf("不支持的图形渲染模式 %q，仅支持 auto、no_partial 或 software", *in.GraphicsRenderMode)
		}
		if mode == model.GraphicsRenderModeNoPartial && runtime.GOOS != "windows" {
			return fmt.Errorf("关闭局部刷新（no_partial）仅在 Windows 生效，当前系统请使用 auto 或 software")
		}
	}
	if in.ActivityRetentionDays != nil && (*in.ActivityRetentionDays < 1 || *in.ActivityRetentionDays > 30) {
		return fmt.Errorf("活动日志保留天数需在 1 到 30 天之间")
	}
	if in.Tray != nil && in.Tray.Style != nil {
		st := strings.ToLower(strings.TrimSpace(*in.Tray.Style))
		if st != model.TrayTitleStyleCompact && st != model.TrayTitleStyleLabeled {
			return fmt.Errorf("托盘样式仅支持 compact 或 labeled")
		}
	}
	if in.CustomPricingPath != nil {
		p := strings.TrimSpace(*in.CustomPricingPath)
		if p != "" && !filepath.IsAbs(p) {
			return fmt.Errorf("自定义费率文件路径必须为绝对路径，传空字符串可恢复默认")
		}
	}
	if in.HostLaunchArgs != nil {
		if _, err := normalizeDesktopHostKey(in.HostLaunchArgs.Host); err != nil {
			return err
		}
		if in.HostLaunchArgs.Clear == (strings.TrimSpace(in.HostLaunchArgs.Args) != "") {
			return fmt.Errorf("宿主启动参数请明确提供 args 或设置 clear=true，两者只能选一项")
		}
		if !in.HostLaunchArgs.Clear {
			if _, err := model.ParseHostLaunchArgs(in.HostLaunchArgs.Args); err != nil {
				return err
			}
		}
	}
	if in.HostLaunchExclusions != nil {
		if _, err := normalizeDesktopHostKey(in.HostLaunchExclusions.Host); err != nil {
			return err
		}
		for _, item := range in.HostLaunchExclusions.Excluded {
			if !model.IsRemovableHostLaunchInjection(strings.TrimSpace(item)) {
				return fmt.Errorf("不允许移除自动注入项 %q，仅支持 arg:--remote-debugging-port=0、env:HTTP_PROXY、env:HTTPS_PROXY", item)
			}
		}
	}
	return nil
}

func applyGeneralSettingsLocked(c *model.AppConfig, in GeneralSettingsInput) error {
	if in.LightweightMode != nil {
		c.LightweightMode = *in.LightweightMode
	}
	if in.GraphicsRenderMode != nil {
		mode, _ := model.NormalizeGraphicsRenderMode(*in.GraphicsRenderMode)
		if mode == model.GraphicsRenderModeAuto {
			c.GraphicsRenderMode = ""
		} else {
			c.GraphicsRenderMode = mode
		}
	}
	if in.ReduceMotion != nil {
		c.ReduceMotion = *in.ReduceMotion
	}
	if in.DesktopNotificationsEnabled != nil {
		c.DesktopNotificationsEnabled = *in.DesktopNotificationsEnabled
	}
	if in.AutoCheckUpdate != nil {
		c.AutoCheckUpdate = *in.AutoCheckUpdate
	}
	if in.AutoDownloadUpdate != nil {
		v := *in.AutoDownloadUpdate
		c.AutoDownloadUpdate = &v
	}
	if in.DeveloperMode != nil {
		c.DeveloperMode = *in.DeveloperMode
	}
	if in.SessionAutoRefreshSeconds != nil {
		c.SessionAutoRefreshSeconds = *in.SessionAutoRefreshSeconds
	}
	if in.ActivityAutoScroll != nil {
		c.ActivityAutoScroll = *in.ActivityAutoScroll
	}
	if in.CollectNonChatLogs != nil {
		c.CollectNonChatLogs = *in.CollectNonChatLogs
	}
	if in.ActivityPersistenceEnabled != nil {
		c.ActivityPersistenceEnabled = *in.ActivityPersistenceEnabled
	}
	if in.ActivityRetentionDays != nil {
		c.ActivityRetentionDays = *in.ActivityRetentionDays
	}
	if in.CommunityQuotaBenchmarkShareEnabled != nil {
		v := *in.CommunityQuotaBenchmarkShareEnabled
		c.CommunityQuotaBenchmarkShareEnabled = &v
	}
	if in.HostLaunchProxyEnvEnabled != nil {
		v := *in.HostLaunchProxyEnvEnabled
		c.HostLaunchProxyEnvEnabled = &v
	}
	if in.CustomPricingPath != nil {
		p := strings.TrimSpace(*in.CustomPricingPath)
		if p == "" {
			c.CustomPricingPath = nil
		} else {
			c.CustomPricingPath = &p
		}
	}
	if err := applyGlobalShortcutsLocked(c, in.GlobalShowWindowShortcut, in.GlobalToggleTrayShortcut); err != nil {
		return err
	}
	if in.Tray != nil {
		applyTraySettings(&c.TrayConfig, *in.Tray)
	}
	if in.HostLaunchArgs != nil {
		host, _ := normalizeDesktopHostKey(in.HostLaunchArgs.Host)
		if c.CustomHostLaunchArgs == nil {
			c.CustomHostLaunchArgs = map[string]string{}
		}
		if in.HostLaunchArgs.Clear {
			delete(c.CustomHostLaunchArgs, host)
		} else {
			c.CustomHostLaunchArgs[host] = strings.TrimSpace(in.HostLaunchArgs.Args)
		}
		normalized, err := model.NormalizeCustomHostLaunchArgs(c.CustomHostLaunchArgs)
		if err != nil {
			return err
		}
		c.CustomHostLaunchArgs = normalized
	}
	if in.HostLaunchExclusions != nil {
		host, _ := normalizeDesktopHostKey(in.HostLaunchExclusions.Host)
		if c.HostLaunchExcludedInjections == nil {
			c.HostLaunchExcludedInjections = map[string][]string{}
		}
		if len(in.HostLaunchExclusions.Excluded) == 0 {
			delete(c.HostLaunchExcludedInjections, host)
		} else {
			c.HostLaunchExcludedInjections[host] = slices.Clone(in.HostLaunchExclusions.Excluded)
		}
		c.HostLaunchExcludedInjections = model.NormalizeHostLaunchExcludedInjections(c.HostLaunchExcludedInjections)
	}
	return nil
}

func applyTraySettings(dst *model.TrayTitleConfig, in TraySettingsInput) {
	if in.ShowOnlyIcon != nil {
		dst.ShowOnlyIcon = *in.ShowOnlyIcon
	}
	if in.Style != nil {
		dst.Style = strings.ToLower(strings.TrimSpace(*in.Style))
	}
	if in.ShowActiveSessions != nil {
		dst.ShowActiveSessions = *in.ShowActiveSessions
	}
	if in.ShowAvgDuration != nil {
		dst.ShowAvgDuration = *in.ShowAvgDuration
	}
	if in.ShowTPS != nil {
		dst.ShowTPS = *in.ShowTPS
	}
	if in.ShowLatestModel != nil {
		dst.ShowLatestModel = *in.ShowLatestModel
	}
	*dst = model.NormalizeTrayTitleConfig(*dst)
}

func normalizeDesktopHostKey(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "app":
		return model.HostTypeApp, nil
	case "ide":
		return model.HostTypeIDE, nil
	case "vscode", "extension":
		return model.HostTypeExtension, nil
	default:
		return "", fmt.Errorf("该项仅支持桌面宿主 app、ide 或 vscode")
	}
}

func applyControlProviderOptions(p *model.Provider, req model.ControlBYOKUpsertRequest) error {
	openAI := model.SupportsPromptCacheKey(p.Protocol)
	if req.SendPromptCacheKey != nil {
		if *req.SendPromptCacheKey && !openAI {
			return fmt.Errorf("send_prompt_cache_key 仅适用于 OpenAI Chat 或 Responses 协议")
		}
		p.SendPromptCacheKey = *req.SendPromptCacheKey
	}
	if !openAI {
		p.SendPromptCacheKey = false
	}
	if req.Enabled != nil {
		p.Enabled = *req.Enabled
	}
	if req.ModelsEndpoint != nil {
		ep := strings.TrimSpace(*req.ModelsEndpoint)
		if ep == "" {
			p.ModelsEndpoint = nil
		} else {
			p.ModelsEndpoint = &ep
		}
	}
	if req.GenerateEndpoint != nil {
		ep := strings.TrimSpace(*req.GenerateEndpoint)
		if ep == "" {
			p.GenerateEndpoint = nil
		} else {
			p.GenerateEndpoint = &ep
		}
	}
	if req.ConnectTimeoutMs != nil {
		if *req.ConnectTimeoutMs < 1000 || *req.ConnectTimeoutMs > 300_000 {
			return fmt.Errorf("连接超时 connect_timeout_ms 需在 1000 到 300000 毫秒之间")
		}
		p.ConnectTimeoutMs = *req.ConnectTimeoutMs
	}
	if req.RequestTimeoutMs != nil {
		if *req.RequestTimeoutMs < 5000 || *req.RequestTimeoutMs > 3_600_000 {
			return fmt.Errorf("请求超时 request_timeout_ms 需在 5000 到 3600000 毫秒之间")
		}
		p.RequestTimeoutMs = *req.RequestTimeoutMs
	}
	if req.StreamIdleTimeoutMs != nil {
		if *req.StreamIdleTimeoutMs < 5000 || *req.StreamIdleTimeoutMs > 3_600_000 {
			return fmt.Errorf("流式空闲超时 stream_idle_timeout_ms 需在 5000 到 3600000 毫秒之间")
		}
		p.StreamIdleTimeoutMs = *req.StreamIdleTimeoutMs
	}
	if req.MaxRetries != nil {
		if *req.MaxRetries < 0 || *req.MaxRetries > 5 {
			return fmt.Errorf("最大重试次数 max_retries 需在 0 到 5 之间")
		}
		p.MaxRetries = *req.MaxRetries
	}
	return nil
}

// ApplySingleBYOKModel 局部更新单个已保存 BYOK 绑定的元信息、上下文窗口、能力与思考档位。
func ApplySingleBYOKModel(s *Service, req model.ControlBYOKModelUpdateRequest) (model.ControlBYOKModelSummary, error) {
	if s == nil || s.Config == nil {
		return model.ControlBYOKModelSummary{}, fmt.Errorf("配置存储未初始化")
	}
	bindingID := strings.TrimSpace(req.BindingID)
	if bindingID == "" {
		return model.ControlBYOKModelSummary{}, fmt.Errorf("请指定 binding_id")
	}
	cfg := s.Config.Get()
	var binding model.ProviderModelBinding
	found := false
	for _, b := range cfg.ProviderModelBindings {
		if b.BindingID == bindingID {
			binding = b
			found = true
			break
		}
	}
	if !found {
		return model.ControlBYOKModelSummary{}, fmt.Errorf("未找到自定义模型绑定 %q", bindingID)
	}
	var protocol model.ProviderProtocol
	for _, p := range cfg.Providers {
		if p.ID == binding.ProviderConfigID {
			protocol = p.Protocol
			break
		}
	}
	if err := patchBYOKBinding(&binding, protocol, req); err != nil {
		return model.ControlBYOKModelSummary{}, err
	}
	if err := s.SaveSingleProviderModel(binding); err != nil {
		return model.ControlBYOKModelSummary{}, err
	}
	for _, b := range s.Config.Get().ProviderModelBindings {
		if b.BindingID == bindingID {
			return toControlBYOKModelSummary(b), nil
		}
	}
	return toControlBYOKModelSummary(binding), nil
}

func patchBYOKBinding(b *model.ProviderModelBinding, protocol model.ProviderProtocol, req model.ControlBYOKModelUpdateRequest) error {
	if req.DisplayName != nil {
		name := strings.TrimSpace(*req.DisplayName)
		if name == "" {
			return fmt.Errorf("模型显示名称不能为空")
		}
		b.DisplayName = name
	}
	if req.Vendor != nil {
		b.ProviderVendor = strings.TrimSpace(*req.Vendor)
	}
	if req.ContextWindow != nil {
		if *req.ContextWindow <= 0 {
			return fmt.Errorf("上下文窗口 context_window 必须大于 0")
		}
		v := *req.ContextWindow
		b.TokenLimits.ContextWindow = &v
		b.TokenLimits.InputTokenLimit = &v
		b.TokenLimits.ContextWindowSource = model.TokenLimitSourceConfigured
		b.TokenLimits.InputTokenLimitSource = model.TokenLimitSourceConfigured
	}
	if req.OutputLimit != nil {
		if *req.OutputLimit <= 0 {
			return fmt.Errorf("输出上限 output_limit 必须大于 0")
		}
		v := *req.OutputLimit
		b.TokenLimits.OutputTokenLimit = &v
		b.TokenLimits.OutputTokenLimitSource = model.TokenLimitSourceConfigured
	}
	if req.Tools != nil {
		b.Capabilities.Tools = *req.Tools
	}
	if req.Vision != nil {
		setBindingVision(&b.Capabilities, *req.Vision)
	}
	if req.ShowFast != nil {
		if *req.ShowFast && !b.CanOfferFast(protocol) {
			return fmt.Errorf("该模型或协议不支持 Fast 加速档")
		}
		b.ShowFast = *req.ShowFast
	}
	if req.Reasoning != nil {
		v := *req.Reasoning
		b.Capabilities.Reasoning.Supported = &v
		if !v {
			b.Capabilities.Reasoning.Levels = nil
			b.Capabilities.Reasoning.ThinkingBudget = nil
			b.Capabilities.Reasoning.MinThinkingBudget = nil
		}
	}
	if req.ReasoningLevels != nil {
		if err := applyReasoningLevels(b, protocol, *req.ReasoningLevels); err != nil {
			return err
		}
	}
	if req.AutoReasoning != nil {
		if err := applyAutoReasoningMapping(b, protocol, *req.AutoReasoning); err != nil {
			return err
		}
	}
	if req.ThinkingBudget != nil {
		if *req.ThinkingBudget <= 0 {
			b.Capabilities.Reasoning.ThinkingBudget = nil
		} else {
			b.Capabilities.Reasoning.ThinkingBudget = new(*req.ThinkingBudget)
		}
	}
	if req.MinThinkingBudget != nil {
		if *req.MinThinkingBudget <= 0 {
			b.Capabilities.Reasoning.MinThinkingBudget = nil
		} else {
			b.Capabilities.Reasoning.MinThinkingBudget = new(*req.MinThinkingBudget)
		}
	}
	return nil
}

func setBindingVision(c *model.ModelCapabilities, enabled bool) {
	if enabled {
		if len(c.InputModalities) == 0 {
			c.InputModalities = []string{"text"}
		}
		if !slices.Contains(c.InputModalities, model.ModelModalityImage) {
			c.InputModalities = append(c.InputModalities, model.ModelModalityImage)
		}
		for _, mime := range []string{"image/png", "image/jpeg", "image/webp"} {
			if !slices.Contains(c.InputMimeTypes, mime) {
				c.InputMimeTypes = append(c.InputMimeTypes, mime)
			}
		}
		return
	}
	// 保留提交时用于比较的原始能力切片。
	c.InputModalities = slices.DeleteFunc(slices.Clone(c.InputModalities), func(m string) bool { return m == model.ModelModalityImage })
	c.InputMimeTypes = slices.DeleteFunc(slices.Clone(c.InputMimeTypes), func(m string) bool { return strings.HasPrefix(strings.ToLower(m), "image/") })
}

func applyReasoningLevels(b *model.ProviderModelBinding, protocol model.ProviderProtocol, rawLevels []string) error {
	if len(rawLevels) == 0 {
		b.Capabilities.Reasoning.Levels = nil
		return nil
	}
	mappings := make(map[string]model.ReasoningMapping, len(rawLevels))
	for _, raw := range rawLevels {
		level, ok := model.ParseReasoningLevelKey(raw)
		if !ok {
			return fmt.Errorf("不支持的思考档位 %q（可选 off/low/medium/high/x_high/max/adaptive）", raw)
		}
		m := model.DefaultReasoningMapping(protocol, level)
		if m == nil || !model.IsReasoningMappingSupported(protocol, *m, b.TokenLimits.OutputTokenLimit) {
			return fmt.Errorf("当前协议 %s 不支持思考档位 %q", protocol, level)
		}
		mappings[level] = *m
	}
	rawJSON, err := json.Marshal(mappings)
	if err != nil {
		return err
	}
	var parsed model.ReasoningCapability
	if err := json.Unmarshal(rawJSON, &parsed.Levels); err != nil {
		return err
	}
	b.Capabilities.Reasoning.Supported = new(true)
	b.Capabilities.Reasoning.Levels = parsed.Levels
	return nil
}
