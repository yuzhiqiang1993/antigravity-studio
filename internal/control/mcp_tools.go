package control

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"strings"
)

type mcpToolSpec struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema mcpInputSchema  `json:"inputSchema"`
	Annotations map[string]bool `json:"annotations,omitempty"`
}

type mcpInputSchema struct {
	Type       string                 `json:"type"`
	Properties map[string]mcpProperty `json:"properties"`
	Required   []string               `json:"required,omitempty"`
}

type mcpProperty struct {
	Type                 string                 `json:"type"`
	Description          string                 `json:"description,omitempty"`
	Items                *mcpProperty           `json:"items,omitempty"`
	Properties           map[string]mcpProperty `json:"properties,omitempty"`
	Required             []string               `json:"required,omitempty"`
	AdditionalProperties *mcpProperty           `json:"additionalProperties,omitempty"`
}

func mcpToolDefinitions() []mcpToolSpec {
	defs := append(mcpCoreToolDefinitions(), mcpConfigToolDefinitions()...)
	defs = append(defs, mcpSetupToolDefinitions()...)
	defs = append(defs, mcpAssistanceTools()...)
	defs = append(defs, mcpThemeToolDefinitions()...)
	defs = append(defs, mcpBrowserToolDefinitions()...)
	return append(defs, mcpExtendedToolDefinitions()...)
}

func mcpCoreToolDefinitions() []mcpToolSpec {
	return []mcpToolSpec{
		{
			Name:        "studio_status",
			Description: "Get full redacted status of Antigravity Studio: gateway port, 4 hosts, accounts & 5h/weekly quotas, relay pool config, BYOK providers, Composer HUD and warnings.",
			InputSchema: objectSchema(map[string]mcpProperty{}),
			Annotations: map[string]bool{"readOnlyHint": true, "idempotentHint": true},
		},
		{
			Name:        "studio_doctor",
			Description: "Run network diagnosis, launch verification, host conflict checks and fetch redacted recent error metadata for troubleshooting.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"host": propString("Optional host to verify launch config for: app | ide | vscode | cli"),
			}),
			Annotations: map[string]bool{"readOnlyHint": true},
		},
		{
			Name:        "studio_account_login",
			Description: "Start Google OAuth sign-in flow (opens browser by default) and optionally wait for completion. Returns auth_url and status.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"open_browser": propBool("Whether to open the system browser automatically (default true)"),
				"wait_seconds": propInt("Seconds to wait synchronously for user consent (default 30, max 180; 0 to return auth_url immediately)"),
			}),
		},
		{
			Name:        "studio_account_login_status",
			Description: "Poll the current Google OAuth sign-in flow status and receive the redacted account summary once completed.",
			InputSchema: objectSchema(map[string]mcpProperty{}),
			Annotations: map[string]bool{"readOnlyHint": true},
		},
		{
			Name:        "studio_account_submit_oauth_code",
			Description: "Submit a manually copied OAuth callback URL or authorization code to complete Google sign-in.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"input": propString("Callback URL or OAuth authorization code"),
			}, "input"),
		},
		{
			Name:        "studio_account_pool_configure",
			Description: "Configure scheduling or membership. Use only one of exclude, include or excluded_account_ids per call. Prefer incremental changes.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"enabled":                     propBool("Enable or disable multi-account relay scheduling"),
				"strategy":                    propString("FAILOVER_RELAY | RESET_FIRST | STICKY_SESSION | ROUND_ROBIN"),
				"candidate_min_percent":       propInt("Set both window thresholds together (1-100). Cannot combine with window-specific thresholds"),
				"five_hour_min_percent":       propInt("5-hour remaining quota threshold (1-100). Omitted value keeps the current setting"),
				"weekly_min_percent":          propInt("Weekly remaining quota threshold (1-100). Omitted value keeps the current setting"),
				"rate_limit_cooldown_seconds": propInt("Cooldown seconds after 429 rate limit"),
				"exclude":                     stringList("Add these account IDs or emails to the exclusion list"),
				"include":                     stringList("Remove only these account IDs or emails from the exclusion list"),
				"excluded_account_ids":        stringList("Replace the entire exclusion list. An empty list clears it. Requires replace_excluded=true"),
				"replace_excluded":            propBool("Set true only when the user explicitly requests replacing or clearing all exclusions"),
			}),
		},
		{
			Name:        "studio_host_connect",
			Description: "Connect one or all Antigravity hosts (app | ide | vscode | cli | all) to the local Studio gateway. Does NOT restart running editors automatically.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"host": propString("Required target: app | ide | vscode | cli. Use all only for an explicit request covering all clients."),
			}, "host"),
		},
	}
}

func mcpConfigToolDefinitions() []mcpToolSpec {
	return []mcpToolSpec{
		{
			Name:        "studio_host_disconnect",
			Description: "Disconnect one or all Antigravity hosts and safely restore direct official connection using Studio ownership receipts.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"host": propString("Required target: app | ide | vscode | cli. Use all only for an explicit request covering all clients."),
			}, "host"),
		},
		{
			Name:        "studio_host_control",
			Description: "Start, restart, or stop an Antigravity desktop host (app | ide | vscode). Restart and stop require confirm=true AFTER asking the user to save work.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"host":           propString("Target host: app | ide | vscode"),
				"action":         propString("Action: start | restart | stop"),
				"confirm":        propBool("Required true for restart or stop after user confirmation"),
				"skip_preflight": propBool("Skip upstream catalog preflight before launching"),
			}, "host", "action"),
			Annotations: map[string]bool{"destructiveHint": true},
		},
		{
			Name:        "studio_hud_configure",
			Description: "Enable or disable Composer HUD host UI enhancement and optionally update optimizer, prediction, sidebar quota, and sprite preferences.",
			InputSchema: objectSchema(hudMCPProperties(true), "enabled", "host"),
		},
		{
			Name:        "studio_experiments_set",
			Description: "Update host experiment overrides. Use enabled=false to pause and keep the selection. Routing protection remains active. Obtain user confirmation before enabling all experiments.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"enabled":     propBool("Enable or disable host experiment overrides"),
				"items":       {Type: "object", AdditionalProperties: &mcpProperty{Type: "boolean"}, Description: "Map of built-in catalog item ID to desired enabled state (automatically expands grouped/inverted flags)"},
				"overrides":   {Type: "object", AdditionalProperties: &mcpProperty{Type: "boolean"}, Description: "Map of raw experiment flag name to boolean value"},
				"remove":      {Type: "array", Items: &mcpProperty{Type: "string"}, Description: "Flag names to remove"},
				"replace":     propBool("Replace all existing overrides instead of merging"),
				"enable_all":  propBool("Enable all built-in items, including computer use, memory, remote browser and migration. Requires confirm=true."),
				"confirm":     propBool("Set true only after the user confirms enable_all"),
				"disable_all": propBool("Clear all overrides and disable"),
			}),
		},
		{
			Name:        "studio_byok_presets",
			Description: "List all built-in BYOK provider presets (IDs, protocols, default base URLs) such as deepseek, openai, anthropic, google_gemini, vertex_ai, openrouter, ollama.",
			InputSchema: objectSchema(map[string]mcpProperty{}),
			Annotations: map[string]bool{"readOnlyHint": true, "idempotentHint": true},
		},
		{
			Name:        "studio_byok_upsert",
			Description: "Add or update a BYOK provider (including enable/disable, custom endpoints, timeouts, retries) and bind models automatically. Optionally tests connectivity.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"provider_id":            propString("Optional existing provider ID to update"),
				"preset_id":              propString("Built-in preset ID from studio_byok_presets"),
				"name":                   propString("Display name for the provider"),
				"protocol":               propString("openai_chat_completions | openai_responses | anthropic_messages | gemini_generate_content"),
				"base_url":               propString("Provider API base URL"),
				"enabled":                propBool("Enable or disable the provider"),
				"models_endpoint":        propString("Optional custom /models endpoint override (empty clears)"),
				"generate_endpoint":      propString("Optional custom generate endpoint override (empty clears)"),
				"connect_timeout_ms":     propInt("Connect timeout in ms (1000-300000)"),
				"request_timeout_ms":     propInt("Request timeout in ms (5000-3600000)"),
				"stream_idle_timeout_ms": propInt("Stream idle timeout in ms (5000-3600000)"),
				"max_retries":            propInt("Max retries (0-5)"),
				"send_prompt_cache_key":  propBool("Send a session cache key to compatible OpenAI Chat or Responses providers. Omit to keep the saved setting."),
				"api_key":                propString("Provider API key (write-only; never returned in responses)"),
				"credentials_file":       propString("Path to Google Vertex AI service account JSON file"),
				"gcp_project_id":         propString("Optional GCP project ID for Vertex AI"),
				"gcp_location":           propString("Optional GCP location for Vertex AI"),
				"models": {Type: "array", Description: "Explicit models to bind", Items: &mcpProperty{
					Type: "object", Properties: byokModelItemProperties(true), Required: []string{"id"},
				}},
				"auto_fetch":       propBool("Automatically fetch and bind models from provider catalog"),
				"auto_fetch_limit": propInt("Max models to bind when auto_fetch=true (1-20)"),
				"model_filter":     propString("Optional substring filter for auto_fetch"),
				"replace_models":   propBool("Replace existing bindings only with explicit approval"),
				"test_connection":  propBool("Test up to 3 bound models after saving. May incur charges, ask first."),
			}),
		},
		{
			Name:        "studio_byok_test",
			Description: "Test a saved provider or model binding (supports single test, two-turn tool probe, fast tier check, or all=true for all bindings of a provider). May incur charges, ask first.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"target":            propString("provider_id, binding_id, or model_id"),
				"check_tools":       propBool("Run two-turn tool call probe on the custom model"),
				"tool_probe_stream": propBool("Run both tool probe turns over a streaming connection. May incur charges."),
				"check_fast":        propBool("Verify Fast tier availability"),
				"all":               propBool("Test all bound models under target provider_id concurrently"),
			}, "target"),
		},
	}
}

func mcpSetupToolDefinitions() []mcpToolSpec {
	return []mcpToolSpec{
		{Name: "studio_byok_fetch", Description: "Refresh a saved provider model catalog without changing providers or bindings. Contacts the configured upstream.", InputSchema: objectSchema(map[string]mcpProperty{"provider_id": propString("Saved provider ID")}, "provider_id"), Annotations: map[string]bool{"readOnlyHint": true, "idempotentHint": true}},
		{Name: "studio_byok_toggle", Description: "Enable or disable one saved BYOK model binding.", InputSchema: objectSchema(map[string]mcpProperty{"binding_id": propString("Binding ID")}, "binding_id")},
		{Name: "studio_byok_remove", Description: "Delete a BYOK provider after the user confirms. Requires confirm=true.", InputSchema: objectSchema(map[string]mcpProperty{"provider_id": propString("Provider ID"), "confirm": propBool("Must be true after explicit user confirmation")}, "provider_id", "confirm"), Annotations: map[string]bool{"destructiveHint": true}},
		{Name: "studio_account_login_cancel", Description: "Cancel the in-progress Google OAuth flow.", InputSchema: objectSchema(map[string]mcpProperty{})},
		{Name: "studio_account_delete", Description: "Delete one account after explicit user confirmation. Requires confirm=true.", InputSchema: objectSchema(map[string]mcpProperty{"target": propString("Account ID or email"), "confirm": propBool("Must be true after explicit user confirmation")}, "target", "confirm"), Annotations: map[string]bool{"destructiveHint": true}},
		{Name: "studio_account_proxy_set", Description: "Set a dedicated proxy. Use test_before_save=true to verify before saving. Explicit enabled=false clears it. Use a dedicated password_env, never paste a password.", InputSchema: objectSchema(proxyProperties(true), "target", "enabled")},
		{Name: "studio_account_proxy_test", Description: "Test the saved dedicated proxy for this account, or an explicit candidate. Check session_verified before reporting success.", InputSchema: objectSchema(proxyProperties(true), "target"), Annotations: map[string]bool{"readOnlyHint": true}},
		{Name: "studio_account_switch", Description: "Changing the shared login affects App, CLI and VS Code even for IDE. Confirm the scope first. Set restart flags only after the user agrees to restart running editors.", InputSchema: objectSchema(map[string]mcpProperty{"confirm": propBool("Confirm scope and any requested restarts with the user first"), "target": propString("Account ID or email"), "apply_ide": propBool("Include IDE and shared login"), "apply_app_cli": propBool("App, CLI and VS Code shared login"), "restart_ide": propBool("Restart IDE after confirmation"), "restart_app": propBool("Restart App after confirmation"), "restart_vscode": propBool("Restart VS Code after confirmation")}, "target", "confirm")},
		{Name: "studio_account_meta", Description: "Update account pin, primary flag, manual disable state, tags, note, or Ultra tier (5x, 20x, or empty for auto).", InputSchema: objectSchema(map[string]mcpProperty{"target": propString("Account ID or email"), "primary": propBool("Set as primary"), "pinned": propBool("Pin or unpin"), "disabled": propBool("Manually disable or enable account"), "tags": {Type: "array", Items: &mcpProperty{Type: "string"}, Description: "Replacement tag list"}, "note": propString("Replacement note; empty clears"), "ultra_tier": propString("5x, 20x, or empty")}, "target")},
		{Name: "studio_quota_refresh", Description: "Change global auto-refresh settings OR set refresh_now=true with exactly one of target or all=true.", InputSchema: objectSchema(map[string]mcpProperty{"target": propString("One account ID or email"), "all": propBool("Explicitly refresh all accounts"), "enabled": propBool("Enable automatic refresh"), "active_seconds": propInt("Active refresh interval"), "background_seconds": propInt("Idle refresh interval"), "idle_refresh_enabled": propBool("Refresh idle accounts"), "refresh_now": propBool("Fetch quotas immediately")})},
		{Name: "studio_outbound_proxy_set", Description: "Confirm global scope, then use test_before_save=true to verify before saving.", InputSchema: objectSchema(proxyProperties(false))},
		{Name: "studio_outbound_proxy_test", Description: "Test global settings without saving. A direct fallback does not verify the proxy.", InputSchema: objectSchema(proxyProperties(false)), Annotations: map[string]bool{"readOnlyHint": true}},
		{Name: "studio_settings", Description: "Change Studio settings (general, tray, notifications, updates, activity logs, sidebar, host launch args/exclusions, AI title/subagent/guardian policies, catalog source). Read studio_settings_get before and after.", InputSchema: settingsSchema()},
		{Name: "studio_models_official", Description: "Enable or disable official catalog models.", InputSchema: objectSchema(map[string]mcpProperty{"model_ids": {Type: "array", Items: &mcpProperty{Type: "string"}}, "enable": propBool("true enables, false disables")}, "model_ids", "enable")},
		{Name: "studio_models_compression", Description: "Create (for official_catalog_model or provider_model_binding) or adjust context compression working limit (max_token_limit, which actually triggers host auto-compaction), optional passthrough token_threshold (currently unused by official hosts), or clear=true to reset.", InputSchema: objectSchema(map[string]mcpProperty{"target_type": propString("official_catalog_model | provider_model_binding | model_route_variant"), "target_id": propString("Policy target ID"), "enabled": propBool("Enable or disable"), "max_token_limit": propInt("Context working limit tokens that triggers host auto-compaction"), "token_threshold": propInt("Optional passthrough checkpoint token threshold (currently unread by official hosts)"), "clear": propBool("Remove or reset the assignment")}, "target_id")},
		{Name: "studio_hud_tune", Description: "Adjust Composer HUD preferences (prompt optimizer model/prompt/shortcut/context toggles, next-prompt prediction toggle/model, sidebar quota card options, file actions, and sprite size/speed/stages/visibility) without changing HUD injection.", InputSchema: objectSchema(hudMCPProperties(false))},
	}
}

var mcpDirectPostRoutes = map[string]string{
	"studio_host_clear_local_key":        pathHostsClearLocalKey,
	"studio_account_check":               pathAccountCheck,
	"studio_session_handoff":             pathSessionHandoff,
	"studio_maintenance":                 pathMaintenance,
	"studio_session_set":                 pathSessionSet,
	"studio_account_submit_oauth_code":   pathAccountsLoginSubmit,
	"studio_account_pool_configure":      pathAccountsPool,
	"studio_host_connect":                pathHostsConnect,
	"studio_host_disconnect":             pathHostsDisconnect,
	"studio_host_control":                pathHostsControl,
	"studio_experiments_set":             pathExperiments,
	"studio_byok_fetch":                  pathBYOKFetch,
	"studio_byok_upsert":                 pathBYOKUpsert,
	"studio_byok_test":                   pathBYOKTest,
	"studio_byok_toggle":                 pathBYOKToggle,
	"studio_byok_remove":                 pathBYOKRemove,
	"studio_account_delete":              pathAccountsDelete,
	"studio_account_switch":              pathAccountsSwitch,
	"studio_account_meta":                pathAccountsMeta,
	"studio_quota_refresh":               pathAccountsQuotaRefresh,
	"studio_settings":                    pathSettings,
	"studio_models_official":             pathModelsOfficial,
	"studio_models_compression":          pathModelsCompression,
	"studio_models_sync":                 pathModelsSync,
	"studio_hud_tune":                    pathHUDTune,
	"studio_issue_draft":                 pathIssuesDraft,
	"studio_theme_community_install":     pathThemesCommunityInstall,
	"studio_theme_activate_host":         pathThemesActivate,
	"studio_theme_apply":                 pathThemesApply,
	"studio_theme_save":                  pathThemesSave,
	"studio_theme_validate":              pathThemesValidate,
	"studio_theme_install":               pathThemesInstall,
	"studio_theme_pack":                  pathThemesPack,
	"studio_theme_export_app":            pathThemesExportApp,
	"studio_theme_uninstall":             pathThemesUninstall,
	"studio_browser_profile_create":      pathBrowserProfileCreate,
	"studio_browser_profile_update":      pathBrowserProfileUpdate,
	"studio_browser_bind":                pathBrowserBind,
	"studio_browser_default_set":         pathBrowserDefault,
	"studio_browser_open":                pathBrowserOpen,
	"studio_browser_close":               pathBrowserProfileClose,
	"studio_browser_profile_clear_cache": pathBrowserProfileClearCache,
	"studio_browser_profile_delete":      pathBrowserProfileDelete,
	"studio_browser_custom_add":          pathBrowserCustomAdd,
	"studio_browser_custom_remove":       pathBrowserCustomRemove,
	"studio_browser_root_set":            pathBrowserRoot,
	"studio_browser_launch_urls_set":     pathBrowserLaunchURLs,
}

var mcpDirectGetRoutes = map[string]string{
	"studio_status":               pathStatus,
	"studio_account_login_status": pathAccountsLoginStatus,
	"studio_byok_presets":         pathBYOKPresets,
	"studio_theme_list":           pathThemes,
	"studio_browser_list":         pathBrowser,
}

func executeMCPTool(ctx context.Context, client *Client, name string, args map[string]json.RawMessage) (Envelope, bool) {
	if args == nil {
		args = map[string]json.RawMessage{}
	}
	do := func(method, path string, body map[string]json.RawMessage) (Envelope, bool) {
		return callMCPRoute(ctx, client, method, path, body), true
	}
	if path, ok := mcpDirectPostRoutes[name]; ok {
		return do(http.MethodPost, path, args)
	}
	if path, ok := mcpDirectGetRoutes[name]; ok {
		return do(http.MethodGet, path, nil)
	}
	switch name {
	case "studio_accounts_list", "studio_hosts_list", "studio_experiments_get", "studio_byok_list",
		"studio_verify", "studio_session_projects", "studio_failure", "studio_models_list", "studio_settings_get", "studio_hud_status", "studio_usage", "studio_sessions_list":
		path, err := assistanceURL(name, args)
		if err != nil {
			return invalidMCPInput(err.Error()), true
		}
		return do(http.MethodGet, path, nil)
	case "studio_doctor":
		path := pathDoctor
		var h string
		if json.Unmarshal(args["host"], &h) == nil && strings.TrimSpace(h) != "" {
			path += "?host=" + url.QueryEscape(strings.TrimSpace(h))
		}
		return do(http.MethodGet, path, nil)
	case "studio_theme_community_list":
		endpoint := pathThemesCommunity
		var force bool
		if json.Unmarshal(args["force"], &force) == nil && force {
			endpoint += "?force=1"
		}
		return do(http.MethodGet, endpoint, nil)
	case "studio_account_login":
		return do(http.MethodPost, pathAccountsLogin, loginArguments(args))
	case "studio_account_login_cancel":
		return do(http.MethodPost, pathAccountsLoginCancel, nil)
	case "studio_hud_configure":
		var enabled *bool
		if json.Unmarshal(args["enabled"], &enabled) != nil || enabled == nil {
			return invalidMCPInput("请明确指定 enabled=true 或 false"), true
		}
		if *enabled {
			return do(http.MethodPost, pathHUDEnable, args)
		}
		return do(http.MethodPost, pathHUDDisable, args)
	case "studio_account_proxy_set", "studio_account_proxy_test", "studio_outbound_proxy_set", "studio_outbound_proxy_test":
		args = maps.Clone(args)
		if err := resolveMCPProxyPassword(args); err != nil {
			return invalidMCPInput(err.Error()), true
		}
		path := map[string]string{"studio_account_proxy_set": pathAccountsProxy, "studio_account_proxy_test": pathAccountsProxyTest, "studio_outbound_proxy_set": pathNetworkProxy, "studio_outbound_proxy_test": pathNetworkProxyTest}[name]
		return do(http.MethodPost, path, args)
	default:
		return executeMCPExtendedTool(ctx, client, name, args)
	}
}

func objectSchema(props map[string]mcpProperty, required ...string) mcpInputSchema {
	return mcpInputSchema{Type: "object", Properties: props, Required: required}
}
func propString(desc string) mcpProperty { return mcpProperty{Type: "string", Description: desc} }
func propBool(desc string) mcpProperty   { return mcpProperty{Type: "boolean", Description: desc} }
func propInt(desc string) mcpProperty    { return mcpProperty{Type: "integer", Description: desc} }

func byokModelItemProperties(forUpsert bool) map[string]mcpProperty {
	props := map[string]mcpProperty{
		"display_name":        propString("Display name"),
		"vendor":              propString("Vendor label"),
		"context_window":      propInt("Context window tokens"),
		"output_limit":        propInt("Output limit tokens"),
		"tools":               propBool("Tool calling support"),
		"vision":              propBool("Image input support"),
		"show_fast":           propBool("Offer Fast tier"),
		"reasoning":           propBool("Reasoning support"),
		"reasoning_levels":    stringList("Reasoning levels (off, low, medium, high, x_high, max, adaptive)"),
		"thinking_budget":     propInt("Gemini thinking budget"),
		"min_thinking_budget": propInt("Gemini min thinking budget"),
	}
	if forUpsert {
		props["id"] = propString("Upstream model ID")
		props["enabled"] = propBool("Enable binding")
	} else {
		props["action"] = propString("update | remove")
		props["binding_id"] = propString("Target binding ID")
		props["confirm"] = propBool("Required true when action=remove")
	}
	return props
}

func callMCPRoute(ctx context.Context, client *Client, method, path string, body map[string]json.RawMessage) Envelope {
	var raw []byte
	if body != nil {
		var err error
		raw, err = json.Marshal(body)
		if err != nil {
			return invalidMCPInput("工具参数无效")
		}
	}
	env, _, _ := client.Do(ctx, method, path, raw)
	return env
}

func loginArguments(args map[string]json.RawMessage) map[string]json.RawMessage {
	payload := map[string]json.RawMessage{"open_browser": json.RawMessage("true"), "wait_seconds": json.RawMessage("30")}
	for key := range payload {
		if value, ok := args[key]; ok {
			payload[key] = value
		}
	}
	return payload
}
