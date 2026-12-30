package control

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// 控制面只读回可配置字段。压缩提示词、宿主路径和提供商凭据不进入摘要。
type settingsSummary struct {
	Revision                            int64                           `json:"revision"`
	Language                            string                          `json:"language"`
	ThemeMode                           string                          `json:"theme_mode"`
	ThemePalette                        string                          `json:"theme_palette"`
	ReduceMotion                        bool                            `json:"reduce_motion"`
	DesktopNotificationsEnabled         bool                            `json:"desktop_notifications_enabled"`
	AutoCheckUpdate                     bool                            `json:"auto_check_update"`
	AutoDownloadUpdate                  bool                            `json:"auto_download_update"`
	IgnoredVersion                      string                          `json:"ignored_version,omitempty"`
	DeveloperMode                       bool                            `json:"developer_mode"`
	LightweightMode                     bool                            `json:"lightweight_mode"`
	GraphicsRenderMode                  string                          `json:"graphics_render_mode"`
	SessionAutoRefreshSeconds           int                             `json:"session_auto_refresh_seconds"`
	ActivityAutoScroll                  bool                            `json:"activity_auto_scroll"`
	CollectNonChatLogs                  bool                            `json:"collect_non_chat_logs"`
	ActivityPersistenceEnabled          bool                            `json:"activity_persistence_enabled"`
	ActivityRetentionDays               int                             `json:"activity_retention_days"`
	CommunityQuotaBenchmarkShareEnabled bool                            `json:"community_quota_benchmark_share_enabled"`
	HostLaunchProxyEnvEnabled           bool                            `json:"host_launch_proxy_env_enabled"`
	HostLaunchExcludedInjections        map[string][]string             `json:"host_launch_excluded_injections,omitempty"`
	HasCustomHostLaunchArgs             map[string]bool                 `json:"has_custom_host_launch_args,omitempty"`
	HasCustomPricingPath                bool                            `json:"has_custom_pricing_path"`
	PricingOverridesCount               int                             `json:"pricing_overrides_count"`
	Tray                                model.TrayTitleConfig           `json:"tray"`
	GlobalShowWindowShortcut            string                          `json:"global_show_window_shortcut,omitempty"`
	GlobalToggleTrayShortcut            string                          `json:"global_toggle_tray_shortcut,omitempty"`
	GlobalShortcuts                     *model.GlobalShortcutsStatus    `json:"global_shortcuts,omitempty"`
	SidebarOrder                        []string                        `json:"sidebar_order,omitempty"`
	PasswordBookPinned                  bool                            `json:"password_book_pinned,omitempty"`
	DesktopPreferences                  *desktopPreferencesSummary      `json:"desktop_preferences,omitempty"`
	TitleModel                          string                          `json:"title_model"`
	HUDModel                            string                          `json:"hud_optimize_model"`
	HUDPredictionEnabled                bool                            `json:"hud_prediction_enabled"`
	HUDPredictionModel                  string                          `json:"hud_prediction_model,omitempty"`
	Subagent                            model.SubagentModelPolicy       `json:"subagent"`
	Guardian                            model.PolicyGuardianModelPolicy `json:"guardian"`
	CatalogHost                         string                          `json:"catalog_host"`
	CatalogAccount                      string                          `json:"catalog_account"`
	Outbound                            outboundSummary                 `json:"outbound_proxy"`
	QuotaEnabled                        bool                            `json:"quota_auto_refresh_enabled"`
	ActiveSeconds                       int                             `json:"active_seconds"`
	BackgroundSeconds                   int                             `json:"background_seconds"`
	IdleEnabled                         bool                            `json:"idle_refresh_enabled"`
	Compression                         []compressionSummary            `json:"compression"`
}

type compressionSummary struct {
	TargetType     string `json:"target_type"`
	TargetID       string `json:"target_id"`
	Enabled        bool   `json:"enabled"`
	MaxTokenLimit  int64  `json:"max_token_limit,omitempty"`
	TokenThreshold int64  `json:"token_threshold"`
}

func summarizeSettings(c model.AppConfig, dataDir string, shortcuts *model.GlobalShortcutsStatus) settingsSummary {
	st := settingsSummary{
		Revision: c.ConfigRevision, Language: c.Language, ThemeMode: c.ThemeMode, ThemePalette: c.ThemePalette,
		ReduceMotion: c.ReduceMotion, DesktopNotificationsEnabled: c.DesktopNotificationsEnabled,
		AutoCheckUpdate: c.AutoCheckUpdate, AutoDownloadUpdate: c.IsAutoDownloadUpdateEnabled(),
		IgnoredVersion: model.StringOrEmpty(c.IgnoredVersion), DeveloperMode: c.DeveloperMode,
		LightweightMode: c.LightweightMode, GraphicsRenderMode: c.EffectiveGraphicsRenderMode(),
		SessionAutoRefreshSeconds: c.SessionAutoRefreshSeconds,
		ActivityAutoScroll:        c.ActivityAutoScroll, CollectNonChatLogs: c.CollectNonChatLogs,
		ActivityPersistenceEnabled: c.ActivityPersistenceEnabled, ActivityRetentionDays: c.ActivityRetentionDays,
		CommunityQuotaBenchmarkShareEnabled: c.IsCommunityQuotaBenchmarkShareEnabled(),
		HostLaunchProxyEnvEnabled:           c.IsHostLaunchProxyEnvEnabled(),
		HostLaunchExcludedInjections:        c.HostLaunchExcludedInjections,
		HasCustomPricingPath:                c.CustomPricingPath != nil && strings.TrimSpace(*c.CustomPricingPath) != "",
		PricingOverridesCount:               len(c.PricingOverrides),
		Tray:                                model.NormalizeTrayTitleConfig(c.TrayConfig),
		GlobalShowWindowShortcut:            c.GlobalShowWindowShortcut,
		GlobalToggleTrayShortcut:            c.GlobalToggleTrayShortcut,
		GlobalShortcuts:                     shortcuts,
		TitleModel:                          c.AITitleModel, HUDModel: c.ComposerHUD.OptimizeModel,
		HUDPredictionEnabled: !c.ComposerHUD.DisablePromptPrediction, HUDPredictionModel: c.ComposerHUD.PredictionModel,
		Subagent: c.SubagentModelPolicy, Guardian: c.PolicyGuardianModelPolicy,
		CatalogHost: c.OfficialCatalogHost, CatalogAccount: c.OfficialCatalogAccountID,
		Outbound: redactOutbound(c.OutboundProxy), QuotaEnabled: c.QuotaAutoRefreshEnabled,
		ActiveSeconds: c.QuotaActiveIntervalSeconds, BackgroundSeconds: c.QuotaBackgroundIntervalSeconds,
		IdleEnabled: c.QuotaBackgroundAutoRefreshEnabled == nil || *c.QuotaBackgroundAutoRefreshEnabled,
		Compression: make([]compressionSummary, 0, len(c.CompressionPolicyAssignments)),
	}
	if len(c.CustomHostLaunchArgs) > 0 {
		st.HasCustomHostLaunchArgs = make(map[string]bool, len(c.CustomHostLaunchArgs))
		for k, v := range c.CustomHostLaunchArgs {
			if strings.TrimSpace(v) != "" {
				st.HasCustomHostLaunchArgs[k] = true
			}
		}
	}
	for _, v := range c.CompressionPolicyAssignments {
		st.Compression = append(st.Compression, compressionSummary{
			TargetType: v.TargetType, TargetID: v.TargetID, Enabled: v.Policy.Enabled,
			MaxTokenLimit: v.Policy.MaxTokenLimit, TokenThreshold: v.Policy.TokenThreshold,
		})
	}
	if strings.TrimSpace(dataDir) != "" {
		if prefs, err := store.LoadDesktopPreferences(dataDir); err == nil {
			st.SidebarOrder = effectiveControlSidebarOrder(prefs)
			st.PasswordBookPinned = slices.Contains(st.SidebarOrder, "accountManager")
			st.DesktopPreferences = summarizeDesktopPreferences(prefs)
		}
	}
	return st
}

func (s *Server) currentSettingsSummary() settingsSummary {
	shortcuts := s.studioService.GetGlobalShortcutsStatus()
	return summarizeSettings(s.studioService.GetConfig(), s.dataDir, &shortcuts)
}

func (s *Server) handleSettingsGet(w http.ResponseWriter, _ *http.Request) {
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(s.currentSettingsSummary())})
}

var controlSidebarAllowed = []string{"overview", "accounts", "models", "customize", "sessions", "usage", "activity", "backup", "accountManager"}

func effectiveControlSidebarOrder(prefs store.DesktopPreferences) []string {
	order := []string{"overview"}
	found := false
	for _, raw := range prefs.SidebarOrder {
		id := raw
		if id == "passwords" || id == "browsers" {
			id = "accountManager"
		}
		if slices.Contains(controlSidebarAllowed, id) {
			found = true
			if !slices.Contains(order, id) {
				order = append(order, id)
			}
		}
	}
	if found {
		return order
	}
	order = []string{"overview", "accounts", "models", "customize", "sessions", "usage", "activity", "backup"}
	if prefs.PasswordBookPinned {
		order = slices.Insert(order, 2, "accountManager")
	}
	return order
}

func (s *Server) applySidebarPreferences(order *[]string, pinAccountManager *bool) error {
	if strings.TrimSpace(s.dataDir) == "" {
		return fmt.Errorf("未找到桌面偏好存储目录")
	}
	if order != nil {
		for _, id := range *order {
			if !slices.Contains(controlSidebarAllowed, strings.TrimSpace(id)) {
				return fmt.Errorf("不支持的侧栏项 %q，可选：%s", id, strings.Join(controlSidebarAllowed, ", "))
			}
		}
	}
	return store.UpdateDesktopPreferences(s.dataDir, func(p *store.DesktopPreferences) {
		next := effectiveControlSidebarOrder(*p)
		if order != nil {
			clean := []string{"overview"}
			for _, raw := range *order {
				id := strings.TrimSpace(raw)
				if !slices.Contains(clean, id) {
					clean = append(clean, id)
				}
			}
			next = clean
		}
		if pinAccountManager != nil {
			idx := slices.Index(next, "accountManager")
			if *pinAccountManager && idx < 0 {
				at := len(next)
				if accIdx := slices.Index(next, "accounts"); accIdx >= 0 {
					at = accIdx + 1
				}
				next = slices.Insert(next, at, "accountManager")
			} else if !*pinAccountManager && idx >= 0 {
				next = slices.Delete(next, idx, idx+1)
			}
		}
		p.SidebarOrder = next
		p.PasswordBookPinned = slices.Contains(next, "accountManager")
	})
}

type desktopPreferencesSummary struct {
	CardView                       store.AccountCardViewConfig `json:"card_view"`
	RefreshBatchCheckAvailability  bool                        `json:"refresh_batch_check_availability"`
	RefreshSingleCheckAvailability bool                        `json:"refresh_single_check_availability"`
	ActivityListMode               string                      `json:"activity_list_mode"`
	OverviewListMode               string                      `json:"overview_list_mode"`
	ThemePreviewAutoplay           bool                        `json:"theme_preview_autoplay"`
}

type accountCardViewPatch struct {
	Density         *string `json:"density,omitempty"`
	QuotaStyle      *string `json:"quota_style,omitempty"`
	ResetTime       *string `json:"reset_time,omitempty"`
	FeatureModels   *string `json:"feature_models,omitempty"`
	NoteMode        *string `json:"note_mode,omitempty"`
	ShowTierBadge   *bool   `json:"show_tier_badge,omitempty"`
	ShowRuntimeRow  *bool   `json:"show_runtime_row,omitempty"`
	ShowCustomTags  *bool   `json:"show_custom_tags,omitempty"`
	ShowProxy       *bool   `json:"show_proxy,omitempty"`
	ShowBankedReset *bool   `json:"show_banked_reset,omitempty"`
	ShowSyncTime    *bool   `json:"show_sync_time,omitempty"`
	ShowDiagnostics *bool   `json:"show_diagnostics,omitempty"`
}

type desktopPreferencesPatch struct {
	CardView                       *accountCardViewPatch `json:"card_view,omitempty"`
	RefreshBatchCheckAvailability  *bool                 `json:"refresh_batch_check_availability,omitempty"`
	RefreshSingleCheckAvailability *bool                 `json:"refresh_single_check_availability,omitempty"`
	ActivityListMode               *string               `json:"activity_list_mode,omitempty"`
	OverviewListMode               *string               `json:"overview_list_mode,omitempty"`
	ThemePreviewAutoplay           *bool                 `json:"theme_preview_autoplay,omitempty"`
}

func summarizeDesktopPreferences(prefs store.DesktopPreferences) *desktopPreferencesSummary {
	return &desktopPreferencesSummary{
		CardView:                       prefs.CardViewConfig,
		RefreshBatchCheckAvailability:  prefs.RefreshBatchCheckAvailability,
		RefreshSingleCheckAvailability: prefs.RefreshSingleCheckAvailability,
		ActivityListMode:               prefs.ActivityListMode,
		OverviewListMode:               prefs.OverviewListMode,
		ThemePreviewAutoplay:           prefs.ThemePreviewAutoplay,
	}
}

func validateDesktopPreferencesPatch(in desktopPreferencesPatch) error {
	checkEnum := func(val *string, field string, allowed ...string) error {
		if val == nil {
			return nil
		}
		v := strings.ToLower(strings.TrimSpace(*val))
		if !slices.Contains(allowed, v) {
			return fmt.Errorf("%s 仅支持 %s", field, strings.Join(allowed, "、"))
		}
		return nil
	}
	for _, err := range []error{
		checkEnum(in.ActivityListMode, "activity_list_mode", "cluster", "timeline"),
		checkEnum(in.OverviewListMode, "overview_list_mode", "cluster", "timeline"),
	} {
		if err != nil {
			return err
		}
	}
	if c := in.CardView; c != nil {
		for _, err := range []error{
			checkEnum(c.Density, "card_view.density", "standard", "compact"),
			checkEnum(c.QuotaStyle, "card_view.quota_style", "ring", "bar"),
			checkEnum(c.ResetTime, "card_view.reset_time", "countdown", "full", "hidden"),
			checkEnum(c.FeatureModels, "card_view.feature_models", "summary", "all", "hidden"),
			checkEnum(c.NoteMode, "card_view.note_mode", "filled", "always", "hidden"),
		} {
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Server) applyDesktopPreferences(in desktopPreferencesPatch) error {
	if strings.TrimSpace(s.dataDir) == "" {
		return fmt.Errorf("未找到桌面偏好存储目录")
	}
	if err := validateDesktopPreferencesPatch(in); err != nil {
		return err
	}
	return store.UpdateDesktopPreferences(s.dataDir, func(p *store.DesktopPreferences) {
		if in.RefreshBatchCheckAvailability != nil {
			p.RefreshBatchCheckAvailability = *in.RefreshBatchCheckAvailability
		}
		if in.RefreshSingleCheckAvailability != nil {
			p.RefreshSingleCheckAvailability = *in.RefreshSingleCheckAvailability
		}
		if in.ActivityListMode != nil {
			p.ActivityListMode = strings.ToLower(strings.TrimSpace(*in.ActivityListMode))
		}
		if in.OverviewListMode != nil {
			p.OverviewListMode = strings.ToLower(strings.TrimSpace(*in.OverviewListMode))
		}
		if in.ThemePreviewAutoplay != nil {
			p.ThemePreviewAutoplay = *in.ThemePreviewAutoplay
		}
		if c := in.CardView; c != nil {
			applyCardViewPatch(&p.CardViewConfig, *c)
		}
	})
}

func applyCardViewPatch(dst *store.AccountCardViewConfig, c accountCardViewPatch) {
	if c.Density != nil {
		dst.Density = strings.ToLower(strings.TrimSpace(*c.Density))
	}
	if c.QuotaStyle != nil {
		dst.QuotaStyle = strings.ToLower(strings.TrimSpace(*c.QuotaStyle))
	}
	if c.ResetTime != nil {
		dst.ResetTime = strings.ToLower(strings.TrimSpace(*c.ResetTime))
	}
	if c.FeatureModels != nil {
		dst.FeatureModels = strings.ToLower(strings.TrimSpace(*c.FeatureModels))
	}
	if c.NoteMode != nil {
		dst.NoteMode = strings.ToLower(strings.TrimSpace(*c.NoteMode))
	}
	if c.ShowTierBadge != nil {
		dst.ShowTierBadge = *c.ShowTierBadge
	}
	if c.ShowRuntimeRow != nil {
		dst.ShowRuntimeRow = *c.ShowRuntimeRow
	}
	if c.ShowCustomTags != nil {
		dst.ShowCustomTags = *c.ShowCustomTags
	}
	if c.ShowProxy != nil {
		dst.ShowProxy = *c.ShowProxy
	}
	if c.ShowBankedReset != nil {
		dst.ShowBankedReset = *c.ShowBankedReset
	}
	if c.ShowSyncTime != nil {
		dst.ShowSyncTime = *c.ShowSyncTime
	}
	if c.ShowDiagnostics != nil {
		dst.ShowDiagnostics = *c.ShowDiagnostics
	}
}
