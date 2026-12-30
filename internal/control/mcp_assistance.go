package control

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func mcpAssistanceTools() []mcpToolSpec {
	host := propString("Client: app, ide, vscode or cli")
	modelID := propString("Exact model ID. Look it up with studio_models_list first.")
	readOnly := map[string]bool{"readOnlyHint": true}
	return []mcpToolSpec{
		{Name: "studio_accounts_list", Description: "List local accounts, quota snapshots and current pool settings.", InputSchema: objectSchema(map[string]mcpProperty{}), Annotations: readOnly},
		{Name: "studio_hosts_list", Description: "Inspect client setup, conflicts, and optionally check latest versions online.", InputSchema: objectSchema(map[string]mcpProperty{"fresh": propBool("Rescan installed clients"), "versions": propBool("Check latest host versions online")}), Annotations: readOnly},
		{Name: "studio_experiments_get", Description: "Read current host experiment overrides and their status before making changes.", InputSchema: objectSchema(map[string]mcpProperty{}), Annotations: readOnly},
		{Name: "studio_byok_list", Description: "List configured providers and bindings without credentials.", InputSchema: objectSchema(map[string]mcpProperty{}), Annotations: readOnly},
		{Name: "studio_host_clear_local_key", Description: "Clear a conflicting local Gemini key for Antigravity App only after explicit approval.", InputSchema: objectSchema(map[string]mcpProperty{"host": propString("app only"), "confirm": propBool("Confirm removing this local key")}, "host", "confirm"), Annotations: map[string]bool{"destructiveHint": true}},
		{Name: "studio_verify", Description: "Verify a completed primary chat and masked routing via local logs. Use since from the setup time to exclude earlier chats. No test message is sent.", InputSchema: objectSchema(map[string]mcpProperty{"host": host, "model": modelID, "since": propInt("Earliest request start, Unix milliseconds. Defaults to the last 24h.")}, "host"), Annotations: readOnly},
		{Name: "studio_session_projects", Description: "List available local projects before copying a conversation to App.", InputSchema: objectSchema(map[string]mcpProperty{}), Annotations: readOnly},
		{Name: "studio_session_handoff", Description: "Preview copying a session and attachments to CLI or shared App/IDE/VS Code history. Set confirm only after the user approves the destination.", InputSchema: objectSchema(map[string]mcpProperty{"id": propString("Source session UUID"), "to": propString("app or cli"), "project": propString("Exact destination project ID"), "confirm": propBool("Confirm this copy")}, "id", "to")},
		{Name: "studio_maintenance", Description: "Summarize local storage, sync and update state. Choose at most one option. preview_sync reads the configured target, check_update contacts upstream, open_update requires a cached release. Never installs or applies sync.", InputSchema: objectSchema(map[string]mcpProperty{"storage": propBool("Measure local session storage"), "preview_sync": propBool("Compare the configured sync target"), "check_update": propBool("Check for a newer version online"), "open_update": propBool("Show update details in Studio")})},
		{Name: "studio_failure", Description: "Explain one local failed request by ID, or the latest failure in the last 24h. No payloads. Start here for a specific error.", InputSchema: objectSchema(map[string]mcpProperty{
			"id": propString("Local failure reference from Studio"), "host": host, "model": modelID,
		}), Annotations: readOnly},
		{Name: "studio_models_list", Description: "Find models by display name or ID in local official and BYOK catalogs. Check whether Studio offers them. Client visibility still requires evidence.", InputSchema: objectSchema(map[string]mcpProperty{
			"query": propString("Model or provider name, alias or ID"),
		}), Annotations: readOnly},
		{Name: "studio_account_check", Description: "Inspect account and model evidence locally.", InputSchema: objectSchema(map[string]mcpProperty{
			"target": propString("Account ID or email"), "model": modelID,
		}, "target"), Annotations: readOnly},
		{Name: "studio_settings_get", Description: "Read current model policies, compression, quota refresh and safe proxy settings before or after a change.", InputSchema: objectSchema(map[string]mcpProperty{}), Annotations: readOnly},
		{Name: "studio_hud_status", Description: "Check injection per client, sprite visibility, sizes, speed and theme support before tuning or requesting restarts.", InputSchema: objectSchema(map[string]mcpProperty{}), Annotations: readOnly},
		{Name: "studio_usage", Description: "Summarize local estimated cost, unpriced usage and latency. Do not present estimates as a bill.", InputSchema: objectSchema(map[string]mcpProperty{
			"days": propInt("1, 7 (default), or 30"), "host": host, "model": modelID,
		}), Annotations: readOnly},
		{Name: "studio_sessions_list", Description: "Find local conversations by title, workspace or ID. Do not infer deletion from incomplete sources.", InputSchema: objectSchema(map[string]mcpProperty{
			"query": propString("Title, project or ID"), "days": propInt("Optional number of recent days"), "host": host,
		}), Annotations: readOnly},
		{Name: "studio_session_set", Description: "Rename or set the pin state of one unambiguous session. Specify only one change.", InputSchema: objectSchema(map[string]mcpProperty{
			"id": propString("Exact ID from studio_sessions_list"), "title": propString("New title"), "pinned": propBool("Desired pin state"),
		}, "id")},
		{Name: "studio_issue_draft", Description: "Prepare a local GitHub preview from a failure ID or a reviewed title and body. Never submit or open it automatically.", InputSchema: objectSchema(map[string]mcpProperty{
			"id": propString("Local failure ID, not sent to GitHub"), "title": propString("Public title"), "body": propString("Public reproduction steps only, no logs or private text"), "repo": propString("studio (default) or themes"),
		}), Annotations: readOnly},
	}
}

func hudMCPProperties(withToggle bool) map[string]mcpProperty {
	props := map[string]mcpProperty{
		"optimize_model":         propString("Optional model ID used by the HUD prompt optimizer (empty restores default)"),
		"optimize_custom_prompt": propString("Custom additional instruction for prompt optimization (<=1500 chars, empty restores default)"),
		"optimize_shortcut":      propString("Prompt optimizer shortcut (e.g. Alt+KeyP, Mod+Shift+KeyP, default, or none to disable)"),
		"optimize_workspace":     propBool("Inject lightweight workspace context into prompt optimization"),
		"optimize_rules":         propBool("Inject workspace rules summary into prompt optimization"),
		"optimize_history":       propBool("Inject recent conversation summary into prompt optimization"),
		"prompt_prediction":      propBool("Enable or disable next-prompt prediction (Antigravity App)"),
		"prediction_model":       propString("Model ID for next-prompt prediction (empty follows optimize_model)"),
		"show_pool_quota":        propBool("Show or hide the host left-sidebar account pool & quota card"),
		"pool_sidebar": {Type: "object", Description: "Fine-tune host left-sidebar pool/quota card", Properties: map[string]mcpProperty{
			"enabled": propBool("Enable sidebar card"), "expanded": propBool("Expand by default"),
			"show_pool_quota": propBool("Show pool aggregate quota"), "pool_family": propString("auto | both | gemini | claude"),
			"pool_window": propString("both | 5h | weekly"), "show_pool_members": propBool("Show active/total members"),
			"show_host_account": propBool("Show signed-in host account"), "show_account_quota": propBool("Show host account 5h/weekly quota"),
		}},
		"pet_size":          propInt("Sprite size percent, 75 to 150; 100 is default"),
		"pet_speed":         propInt("Sprite speed percent, 50 to 200; 100 is default"),
		"pet_stages":        {Type: "array", Items: &mcpProperty{Type: "integer"}, Description: "Two increasing stage boundaries, for example 30 and 70"},
		"show_file_actions": propBool("Show or hide HUD file actions"),
		"show_pet":          propBool("Show or hide the composer sprite"),
		"reset_pet":         propBool("Restore sprite size, speed, and stages to defaults"),
	}
	if withToggle {
		props["enabled"] = propBool("true to enable Composer HUD, false to disable")
		props["host"] = propString("Required immediate target: app | ide | vscode | all. Automatic injection is shared across clients.")
	}
	return props
}

func settingsSchema() mcpInputSchema {
	mode := propString("official_default | inherit | custom")
	modelID := propString("Model ID for custom mode")
	return objectSchema(map[string]mcpProperty{
		"preset":                                  propString("Quick preset: light (low-memory standby) | saver (inherit subagent/guardian + light) | default (factory defaults)"),
		"language":                                propString("Studio display language (" + strings.Join(model.StudioLanguages(), ", ") + ")"),
		"reduce_motion":                           propBool("Reduce UI animations"),
		"desktop_notifications_enabled":           propBool("Enable or disable desktop notifications"),
		"auto_check_update":                       propBool("Automatically check for Studio updates"),
		"auto_download_update":                    propBool("Automatically pre-download updates when available"),
		"developer_mode":                          propBool("Enable or disable Studio developer mode"),
		"lightweight_mode":                        propBool("Enable or disable lightweight tray-resident mode"),
		"graphics_render_mode":                    propString("Graphics rendering mode (restart required): auto | no_partial (Windows only) | software"),
		"global_show_window_shortcut":             propString("Global shortcut to show/hide Studio window (e.g. CmdOrCtrl+Shift+Space; empty string disables)"),
		"global_toggle_tray_shortcut":             propString("Global shortcut to toggle the tray panel (e.g. CmdOrCtrl+Shift+T; empty string disables)"),
		"retry_global_shortcuts":                  propBool("Retry registering configured global shortcuts with the OS"),
		"session_auto_refresh_seconds":            propInt("Sessions list auto-refresh interval in seconds (0 disables, max 3600)"),
		"activity_auto_scroll":                    propBool("Auto-scroll activity log view"),
		"collect_non_chat_logs":                   propBool("Collect non-chat system endpoint activity logs"),
		"activity_persistence_enabled":            propBool("Persist activity logs to local SQLite DB"),
		"activity_retention_days":                 propInt("Activity log retention days (1 to 30)"),
		"community_quota_benchmark_share_enabled": propBool("Anonymously share redacted plan quota benchmark windows"),
		"host_launch_proxy_env_enabled":           propBool("Forward unauthenticated HTTP proxy env vars when launching desktop hosts"),
		"custom_pricing_path":                     propString("Absolute path to custom pricing JSON file (empty string restores built-in)"),
		"tray": {Type: "object", Description: "System tray status bar display settings", Properties: map[string]mcpProperty{
			"show_only_icon": propBool("Show tray icon only"), "style": propString("compact | labeled"),
			"show_active_sessions": propBool("Show active sessions count"), "show_avg_duration": propBool("Show average duration"),
			"show_tps": propBool("Show average TPS"), "show_latest_model": propBool("Show latest model name"),
		}},
		"host_launch_args": {Type: "object", Description: "Set or clear custom desktop host launch args", Properties: map[string]mcpProperty{
			"host": propString("app | ide | vscode"), "args": propString("Custom CLI launch arguments"), "clear": propBool("Clear custom launch args"),
		}, Required: []string{"host"}},
		"host_launch_excluded_injections": {Type: "object", Description: "Excluded removable auto-injections per desktop host", Properties: map[string]mcpProperty{
			"host": propString("app | ide | vscode"), "excluded": stringList("Removable IDs: arg:--remote-debugging-port=0, env:HTTP_PROXY, env:HTTPS_PROXY"),
		}, Required: []string{"host"}},
		"sidebar_order":         stringList("Custom sidebar page order (overview is always kept first; optional accountManager)"),
		"pin_account_manager":   propBool("Pin or unpin Account Manager (Vault & Browsers) in the sidebar"),
		"title_model":           propString("Title model, empty restores default"),
		"hud_optimize_model":    propString("Optimizer model, empty restores default"),
		"subagent":              {Type: "object", Properties: map[string]mcpProperty{"mode": mode, "model_id": modelID, "role": propString("Change only research, coder, auditor, browser, image, self, or type:Name"), "remove": propBool("Remove only the named rule")}},
		"guardian":              {Type: "object", Properties: map[string]mcpProperty{"mode": mode, "model_id": modelID}},
		"host_path":             {Type: "object", Properties: map[string]mcpProperty{"host": propString("app, ide, vscode or cli"), "path": propString("Installation path"), "clear": propBool("Explicitly clear path")}, Required: []string{"host"}},
		"catalog_host":          propString("auto, app, ide, extension or cli"),
		"catalog_account":       propString("Account ID or email"),
		"clear_catalog_account": propBool("Follow host sign-in"),
	})
}

func assistanceURL(name string, args map[string]json.RawMessage) (string, error) {
	path := map[string]string{
		"studio_verify": pathVerify, "studio_session_projects": pathSessionProjects,
		"studio_failure": pathFailure, "studio_models_list": pathModelsList,
		"studio_settings_get": pathSettings, "studio_hud_status": pathHUD,
		"studio_usage": pathUsage, "studio_sessions_list": pathSessions,
		"studio_accounts_list": pathAccounts, "studio_hosts_list": pathHosts,
		"studio_experiments_get": pathExperiments, "studio_byok_list": pathBYOKProviders,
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
