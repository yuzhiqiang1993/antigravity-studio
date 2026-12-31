package control

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func mcpAssistanceTools() []mcpToolSpec {
	host := propString("app|ide|vscode|cli")
	modelID := propString("Exact model ID")
	readOnly := map[string]bool{"readOnlyHint": true}
	return []mcpToolSpec{
		{Name: "studio_accounts_list", Description: "List accounts, quotas, banked resets, and pool settings.", InputSchema: objectSchema(map[string]mcpProperty{}), Annotations: readOnly},
		{Name: "studio_hosts_list", Description: "Inspect hosts, conflicts, and optional latest versions.", InputSchema: objectSchema(map[string]mcpProperty{"fresh": propBool("Rescan clients"), "versions": propBool("Check latest versions online")}), Annotations: readOnly},
		{Name: "studio_experiments_get", Description: "Read host experiment overrides and built-in catalog.", InputSchema: objectSchema(map[string]mcpProperty{}), Annotations: readOnly},
		{Name: "studio_byok_list", Description: "List BYOK providers and bindings (redacted).", InputSchema: objectSchema(map[string]mcpProperty{}), Annotations: readOnly},
		{Name: "studio_host_clear_local_key", Description: "Clear conflicting App local Gemini key (confirm=true).", InputSchema: objectSchema(map[string]mcpProperty{"host": propString("app only"), "confirm": propBool("Confirm removal")}, "host", "confirm"), Annotations: map[string]bool{"destructiveHint": true}},
		{Name: "studio_verify", Description: "Verify a recent completed chat via local logs.", InputSchema: objectSchema(map[string]mcpProperty{"host": host, "model": modelID, "since": propInt("Start Unix ms")}, "host"), Annotations: readOnly},
		{Name: "studio_session_projects", Description: "List local projects for session handoff.", InputSchema: objectSchema(map[string]mcpProperty{}), Annotations: readOnly},
		{Name: "studio_session_handoff", Description: "Preview/copy session to app or cli (confirm=true).", InputSchema: objectSchema(map[string]mcpProperty{"id": propString("Session UUID"), "to": propString("app|cli"), "project": propString("Destination project ID"), "confirm": propBool("Confirm copy")}, "id", "to")},
		{Name: "studio_maintenance", Description: "Storage, sync preview, update check, or open update dialog (one option).", InputSchema: objectSchema(map[string]mcpProperty{"storage": propBool("Session storage"), "preview_sync": propBool("Preview sync"), "check_update": propBool("Check update"), "open_update": propBool("Show update dialog")})},
		{Name: "studio_failure", Description: "Explain one local failure by ID or latest 24h.", InputSchema: objectSchema(map[string]mcpProperty{"id": propString("Failure ID"), "host": host, "model": modelID}), Annotations: readOnly},
		{Name: "studio_models_list", Description: "Find models in local official and BYOK catalogs.", InputSchema: objectSchema(map[string]mcpProperty{"query": propString("Name, alias, or ID")}), Annotations: readOnly},
		{Name: "studio_account_check", Description: "Inspect local account and model evidence.", InputSchema: objectSchema(map[string]mcpProperty{"target": propString("Account ID/email"), "model": modelID}, "target"), Annotations: readOnly},
		{Name: "studio_settings_get", Description: "Read Studio settings, policies, preferences, and shortcuts.", InputSchema: objectSchema(map[string]mcpProperty{}), Annotations: readOnly},
		{Name: "studio_hud_status", Description: "Inspect HUD injection, config, and sprite support.", InputSchema: objectSchema(map[string]mcpProperty{}), Annotations: readOnly},
		{Name: "studio_usage", Description: "Summarize local estimated cost and latency.", InputSchema: objectSchema(map[string]mcpProperty{"days": propInt("1|7|30"), "host": host, "model": modelID}), Annotations: readOnly},
		{Name: "studio_sessions_list", Description: "Find local sessions by title, workspace, or ID.", InputSchema: objectSchema(map[string]mcpProperty{"query": propString("Filter"), "days": propInt("Recent days"), "host": host}), Annotations: readOnly},
		{Name: "studio_session_set", Description: "Rename or pin/unpin one session.", InputSchema: objectSchema(map[string]mcpProperty{"id": propString("Session ID"), "title": propString("New title"), "pinned": propBool("Pin state")}, "id")},
		{Name: "studio_issue_draft", Description: "Prepare sanitized local GitHub issue draft.", InputSchema: objectSchema(map[string]mcpProperty{"id": propString("Failure ID"), "title": propString("Title"), "body": propString("Sanitized steps"), "repo": propString("studio|themes")}), Annotations: readOnly},
	}
}

func hudMCPProperties(withToggle bool) map[string]mcpProperty {
	props := map[string]mcpProperty{
		"optimize_model":         propString("Optimizer model ID"),
		"optimize_custom_prompt": propString("Custom optimizer instruction (<=1500 chars)"),
		"optimize_shortcut":      propString("Shortcut (e.g. Alt+KeyP, default, none)"),
		"optimize_workspace":     propBool("Include workspace context"),
		"optimize_rules":         propBool("Include rules summary"),
		"optimize_history":       propBool("Include recent history"),
		"prompt_prediction":      propBool("Enable next-prompt prediction"),
		"prediction_model":       propString("Prediction model ID"),
		"show_pool_quota":        propBool("Show sidebar pool quota card"),
		"pool_sidebar": {Type: "object", Description: "Sidebar pool card options", Properties: map[string]mcpProperty{
			"enabled": propBool("Enable"), "expanded": propBool("Expanded"),
			"show_pool_quota": propBool("Pool quota"), "pool_family": propString("auto|both|gemini|claude"),
			"pool_window": propString("both|5h|weekly"), "show_pool_members": propBool("Members"),
			"show_host_account": propBool("Host account"), "show_account_quota": propBool("Account quota"),
		}},
		"pet_size":          propInt("75-150 (100 default)"),
		"pet_speed":         propInt("50-200 (100 default)"),
		"pet_stages":        {Type: "array", Items: &mcpProperty{Type: "integer"}, Description: "Two boundaries, e.g. [30,70]"},
		"show_file_actions": propBool("Show file actions"),
		"show_pet":          propBool("Show sprite"),
		"reset_pet":         propBool("Reset sprite defaults"),
	}
	if withToggle {
		props["enabled"] = propBool("Enable/disable HUD")
		props["host"] = propString("app|ide|vscode|all")
	}
	return props
}

func settingsSchema() mcpInputSchema {
	mode := propString("official_default|inherit|custom")
	modelID := propString("Custom model ID")
	return objectSchema(map[string]mcpProperty{
		"preset":                                  propString("light|saver|default"),
		"language":                                propString(strings.Join(model.StudioLanguages(), "|")),
		"reduce_motion":                           propBool("Reduce motion"),
		"desktop_notifications_enabled":           propBool("Desktop notifications"),
		"auto_check_update":                       propBool("Auto check updates"),
		"auto_download_update":                    propBool("Auto download updates"),
		"developer_mode":                          propBool("Developer mode"),
		"lightweight_mode":                        propBool("Lightweight tray mode"),
		"graphics_render_mode":                    propString("auto|no_partial|software"),
		"global_show_window_shortcut":             propString("Window shortcut (empty disables)"),
		"global_toggle_tray_shortcut":             propString("Tray shortcut (empty disables)"),
		"retry_global_shortcuts":                  propBool("Retry shortcut registration"),
		"session_auto_refresh_seconds":            propInt("0-3600s"),
		"activity_auto_scroll":                    propBool("Auto-scroll activity"),
		"collect_non_chat_logs":                   propBool("Collect non-chat logs"),
		"activity_persistence_enabled":            propBool("Persist activity logs"),
		"activity_retention_days":                 propInt("1-30 days"),
		"community_quota_benchmark_share_enabled": propBool("Share anonymous quota benchmarks"),
		"host_launch_proxy_env_enabled":           propBool("Forward HTTP proxy env to hosts"),
		"custom_pricing_path":                     propString("Absolute pricing JSON path"),
		"tray": {Type: "object", Description: "Tray title options", Properties: map[string]mcpProperty{
			"show_only_icon": propBool("Icon only"), "style": propString("compact|labeled"),
			"show_active_sessions": propBool("Sessions"), "show_avg_duration": propBool("Duration"),
			"show_tps": propBool("TPS"), "show_latest_model": propBool("Latest model"),
		}},
		"host_launch_args": {Type: "object", Description: "Host launch args", Properties: map[string]mcpProperty{
			"host": propString("app|ide|vscode"), "args": propString("CLI flags"), "clear": propBool("Clear"),
		}, Required: []string{"host"}},
		"host_launch_excluded_injections": {Type: "object", Description: "Excluded host injections", Properties: map[string]mcpProperty{
			"host": propString("app|ide|vscode"), "excluded": stringList("Removable injection IDs"),
		}, Required: []string{"host"}},
		"sidebar_order":       stringList("Sidebar page IDs"),
		"pin_account_manager": propBool("Pin Account Manager"),
		"desktop_preferences": {Type: "object", Description: "Desktop UI preferences", Properties: map[string]mcpProperty{
			"refresh_batch_check_availability":  propBool("Batch refresh availability"),
			"refresh_single_check_availability": propBool("Single refresh availability"),
			"activity_list_mode":                propString("cluster|timeline"),
			"overview_list_mode":                propString("cluster|timeline"),
			"theme_preview_autoplay":            propBool("Autoplay theme previews"),
			"card_view": {Type: "object", Description: "Account card view", Properties: map[string]mcpProperty{
				"density": propString("standard|compact"), "quota_style": propString("ring|bar"),
				"reset_time": propString("countdown|full|hidden"), "feature_models": propString("summary|all|hidden"),
				"note_mode": propString("filled|always|hidden"), "show_tier_badge": propBool("Tier"),
				"show_runtime_row": propBool("Runtime"), "show_custom_tags": propBool("Tags"),
				"show_proxy": propBool("Proxy"), "show_banked_reset": propBool("Resets"),
				"show_sync_time": propBool("Sync time"), "show_diagnostics": propBool("Diagnostics"),
			}},
		}},
		"title_model":           propString("AI title model"),
		"hud_optimize_model":    propString("HUD optimizer model"),
		"subagent":              {Type: "object", Properties: map[string]mcpProperty{"mode": mode, "model_id": modelID, "role": propString("research|coder|auditor|browser|image|self|type:Name"), "remove": propBool("Remove rule")}},
		"guardian":              {Type: "object", Properties: map[string]mcpProperty{"mode": mode, "model_id": modelID}},
		"host_path":             {Type: "object", Properties: map[string]mcpProperty{"host": propString("app|ide|vscode|cli"), "path": propString("Install path"), "clear": propBool("Clear")}, Required: []string{"host"}},
		"catalog_host":          propString("auto|app|ide|extension|cli"),
		"catalog_account":       propString("Account ID/email"),
		"clear_catalog_account": propBool("Follow host sign-in"),
	})
}

func assistanceURL(name string, args map[string]json.RawMessage) (string, error) {
	path := map[string]string{
		"studio_verify": wire.PathVerify, "studio_session_projects": wire.PathSessionProjects,
		"studio_failure": wire.PathFailure, "studio_models_list": wire.PathModelsList,
		"studio_settings_get": wire.PathSettings, "studio_hud_status": wire.PathHUD,
		"studio_usage": wire.PathUsage, "studio_sessions_list": wire.PathSessions,
		"studio_accounts_list": wire.PathAccounts, "studio_hosts_list": wire.PathHosts,
		"studio_experiments_get": wire.PathExperiments, "studio_byok_list": wire.PathBYOKProviders,
	}[name]
	values := url.Values{}
	for k, v := range args {
		var value string
		if name == "studio_hosts_list" && (k == "fresh" || k == "versions") {
			var flagVal *bool
			if json.Unmarshal(v, &flagVal) != nil || flagVal == nil {
				return "", fmt.Errorf("%s 应为 true 或 false", k)
			}
			value = strconv.FormatBool(*flagVal)
		} else if k == "days" || k == "since" {
			var n int64
			if json.Unmarshal(v, &n) != nil || n < 1 {
				return "", fmt.Errorf("天数或起始时间需要正整数")
			}
			value = strconv.FormatInt(n, 10)
		} else if json.Unmarshal(v, &value) != nil || strings.TrimSpace(value) == "" {
			return "", fmt.Errorf("请检查筛选条件，不要传入空值")
		}
		values.Set(k, value)
	}
	if len(values) > 0 {
		path += "?" + values.Encode()
	}
	return path, nil
}
