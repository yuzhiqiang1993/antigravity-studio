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
	return append(defs, mcpBrowserToolDefinitions()...)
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
				"candidate_min_percent":       propInt("Minimum remaining quota percent threshold (1-100)"),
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
			Description: "Enable or disable Composer HUD host UI enhancement (writes IDE/VS Code debug port config and hot-injects ready hosts).",
			InputSchema: objectSchema(map[string]mcpProperty{
				"enabled":           propBool("true to enable Composer HUD, false to disable"),
				"host":              propString("Required immediate target: app | ide | vscode | all. Automatic injection is shared across clients."),
				"optimize_model":    propString("Optional model ID used by the HUD prompt optimizer"),
				"pet_size":          propInt("Sprite size percent, 75 to 150; 100 is default"),
				"pet_speed":         propInt("Sprite speed percent, 50 to 200; 100 is default"),
				"pet_stages":        {Type: "array", Items: &mcpProperty{Type: "integer"}, Description: "Two increasing stage boundaries, for example 30 and 70"},
				"show_file_actions": propBool("Show or hide the HUD file actions"),
				"show_pet":          propBool("Show or hide the composer sprite"),
				"reset_pet":         propBool("Restore sprite size, speed, and stages to defaults"),
			}, "enabled", "host"),
		},
		{
			Name:        "studio_experiments_set",
			Description: "Enable/disable or update host experiment flag overrides in Studio.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"enabled":   propBool("Enable or disable host experiment overrides"),
				"overrides": {Type: "object", AdditionalProperties: &mcpProperty{Type: "boolean"}, Description: "Map of experiment flag name to boolean value"},
				"remove":    {Type: "array", Items: &mcpProperty{Type: "string"}, Description: "Flag names to remove"},
				"replace":   propBool("Replace all existing overrides instead of merging"),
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
			Description: "Add or update a BYOK provider and bind models automatically (handles route variants, runtime slots and default compression policies). Optionally tests connectivity.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"provider_id":      propString("Optional existing provider ID to update"),
				"preset_id":        propString("Built-in preset ID from studio_byok_presets"),
				"name":             propString("Display name for the provider"),
				"protocol":         propString("openai_chat_completions | openai_responses | anthropic_messages | gemini_generate_content"),
				"base_url":         propString("Provider API base URL"),
				"api_key":          propString("Provider API key (write-only; never returned in responses)"),
				"credentials_file": propString("Path to Google Vertex AI service account JSON file"),
				"gcp_project_id":   propString("Optional GCP project ID for Vertex AI"),
				"gcp_location":     propString("Optional GCP location for Vertex AI"),
				"models": {Type: "array", Description: "Explicit models to bind", Items: &mcpProperty{
					Type: "object", Properties: map[string]mcpProperty{"id": propString("Upstream model ID"), "display_name": propString("Optional display name")}, Required: []string{"id"},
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
			Description: "Test a saved provider or model binding. This may incur charges, ask first.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"target":            propString("provider_id, binding_id, or model_id"),
				"check_tools":       propBool("Run two-turn tool call probe on the custom model"),
				"tool_probe_stream": propBool("Run both tool probe turns over a streaming connection. May incur charges."),
			}, "target"),
		},
	}
}

func mcpSetupToolDefinitions() []mcpToolSpec {
	return []mcpToolSpec{
		{Name: "studio_byok_toggle", Description: "Enable or disable one saved BYOK model binding.", InputSchema: objectSchema(map[string]mcpProperty{"binding_id": propString("Binding ID")}, "binding_id")},
		{Name: "studio_byok_remove", Description: "Delete a BYOK provider after the user confirms. Requires confirm=true.", InputSchema: objectSchema(map[string]mcpProperty{"provider_id": propString("Provider ID"), "confirm": propBool("Must be true after explicit user confirmation")}, "provider_id", "confirm"), Annotations: map[string]bool{"destructiveHint": true}},
		{Name: "studio_account_login_cancel", Description: "Cancel the in-progress Google OAuth flow.", InputSchema: objectSchema(map[string]mcpProperty{})},
		{Name: "studio_account_delete", Description: "Delete one account after explicit user confirmation. Requires confirm=true.", InputSchema: objectSchema(map[string]mcpProperty{"target": propString("Account ID or email"), "confirm": propBool("Must be true after explicit user confirmation")}, "target", "confirm"), Annotations: map[string]bool{"destructiveHint": true}},
		{Name: "studio_account_proxy_set", Description: "Set a dedicated proxy. Use test_before_save=true to verify before saving. Explicit enabled=false clears it. Use a dedicated password_env, never paste a password.", InputSchema: objectSchema(proxyProperties(true), "target", "enabled")},
		{Name: "studio_account_proxy_test", Description: "Test the saved dedicated proxy for this account, or an explicit candidate. Check session_verified before reporting success.", InputSchema: objectSchema(proxyProperties(true), "target"), Annotations: map[string]bool{"readOnlyHint": true}},
		{Name: "studio_account_switch", Description: "Changing the shared login affects App, CLI and VS Code even for IDE. Confirm the scope first. Set restart flags only after the user agrees to restart running editors.", InputSchema: objectSchema(map[string]mcpProperty{"confirm": propBool("Confirm scope and any requested restarts with the user first"), "target": propString("Account ID or email"), "apply_ide": propBool("Include IDE and shared login"), "apply_app_cli": propBool("App, CLI and VS Code shared login"), "restart_ide": propBool("Restart IDE after confirmation"), "restart_app": propBool("Restart App after confirmation"), "restart_vscode": propBool("Restart VS Code after confirmation")}, "target", "confirm")},
		{Name: "studio_account_meta", Description: "Update account pin, primary flag, tags, note, or Ultra tier (5x, 20x, or empty for auto).", InputSchema: objectSchema(map[string]mcpProperty{"target": propString("Account ID or email"), "primary": propBool("Set as primary"), "pinned": propBool("Pin or unpin"), "tags": {Type: "array", Items: &mcpProperty{Type: "string"}, Description: "Replacement tag list"}, "note": propString("Replacement note; empty clears"), "ultra_tier": propString("5x, 20x, or empty")}, "target")},
		{Name: "studio_quota_refresh", Description: "Change global auto-refresh settings OR set refresh_now=true with exactly one of target or all=true.", InputSchema: objectSchema(map[string]mcpProperty{"target": propString("One account ID or email"), "all": propBool("Explicitly refresh all accounts"), "enabled": propBool("Enable automatic refresh"), "active_seconds": propInt("Active refresh interval"), "background_seconds": propInt("Idle refresh interval"), "idle_refresh_enabled": propBool("Refresh idle accounts"), "refresh_now": propBool("Fetch quotas immediately")})},
		{Name: "studio_outbound_proxy_set", Description: "Confirm global scope, then use test_before_save=true to verify before saving.", InputSchema: objectSchema(proxyProperties(false))},
		{Name: "studio_outbound_proxy_test", Description: "Test global settings without saving. A direct fallback does not verify the proxy.", InputSchema: objectSchema(proxyProperties(false)), Annotations: map[string]bool{"readOnlyHint": true}},
		{Name: "studio_settings", Description: "Change one group of Studio settings. Read studio_settings_get before and after. Use subagent.role to change one rule.", InputSchema: settingsSchema()},
		{Name: "studio_models_official", Description: "Enable or disable official catalog models.", InputSchema: objectSchema(map[string]mcpProperty{"model_ids": {Type: "array", Items: &mcpProperty{Type: "string"}}, "enable": propBool("true enables, false disables")}, "model_ids", "enable")},
		{Name: "studio_models_compression", Description: "Adjust an existing compression policy threshold. Does not create a policy from scratch.", InputSchema: objectSchema(map[string]mcpProperty{"target_type": propString("official_catalog_model | provider_model_binding | model_route_variant"), "target_id": propString("Policy target ID"), "enabled": propBool("Enable or disable"), "token_threshold": propInt("Token threshold"), "clear": propBool("Remove the assignment")}, "target_id")},
		{Name: "studio_hud_tune", Description: "Adjust the composer sprite without changing HUD injection. Size is 75-150, speed is 50-200, stages are two boundaries such as 30 and 70.", InputSchema: objectSchema(map[string]mcpProperty{"pet_size": propInt("Size percent"), "pet_speed": propInt("Speed percent"), "pet_stages": {Type: "array", Items: &mcpProperty{Type: "integer"}, Description: "Two stage boundaries"}, "show_file_actions": propBool("Show HUD file actions"), "show_pet": propBool("Show or hide the sprite"), "reset_pet": propBool("Restore defaults")})},
	}
}

func executeMCPTool(ctx context.Context, client *Client, name string, args map[string]json.RawMessage) (Envelope, bool) {
	if args == nil {
		args = map[string]json.RawMessage{}
	}
	do := func(method, path string, body map[string]json.RawMessage) (Envelope, bool) {
		return callMCPRoute(ctx, client, method, path, body), true
	}
	switch name {
	case "studio_accounts_list", "studio_hosts_list", "studio_experiments_get", "studio_byok_list",
		"studio_verify", "studio_session_projects", "studio_failure", "studio_models_list", "studio_settings_get", "studio_hud_status", "studio_usage", "studio_sessions_list":
		path, err := assistanceURL(name, args)
		if err != nil {
			return invalidMCPInput(err.Error()), true
		}
		return do(http.MethodGet, path, nil)
	case "studio_host_clear_local_key":
		return do(http.MethodPost, pathHostsClearLocalKey, args)
	case "studio_account_check", "studio_session_handoff", "studio_maintenance", "studio_session_set":
		path := map[string]string{"studio_account_check": pathAccountCheck, "studio_session_handoff": pathSessionHandoff,
			"studio_maintenance": pathMaintenance, "studio_session_set": pathSessionSet}[name]
		return do(http.MethodPost, path, args)
	case "studio_status":
		return do(http.MethodGet, pathStatus, nil)
	case "studio_doctor":
		path := pathDoctor
		var h string
		if json.Unmarshal(args["host"], &h) == nil && strings.TrimSpace(h) != "" {
			path += "?host=" + url.QueryEscape(strings.TrimSpace(h))
		}
		return do(http.MethodGet, path, nil)
	case "studio_account_login":
		return do(http.MethodPost, pathAccountsLogin, loginArguments(args))
	case "studio_account_login_status":
		return do(http.MethodGet, pathAccountsLoginStatus, nil)
	case "studio_account_submit_oauth_code":
		return do(http.MethodPost, pathAccountsLoginSubmit, args)
	case "studio_account_pool_configure":
		return do(http.MethodPost, pathAccountsPool, args)
	case "studio_host_connect":
		return do(http.MethodPost, pathHostsConnect, args)
	case "studio_host_disconnect":
		return do(http.MethodPost, pathHostsDisconnect, args)
	case "studio_host_control":
		return do(http.MethodPost, pathHostsControl, args)
	case "studio_hud_configure":
		var enabled *bool
		if json.Unmarshal(args["enabled"], &enabled) != nil || enabled == nil {
			return invalidMCPInput("请明确指定 enabled=true 或 false"), true
		}
		if *enabled {
			return do(http.MethodPost, pathHUDEnable, args)
		}
		return do(http.MethodPost, pathHUDDisable, args)
	case "studio_experiments_set":
		return do(http.MethodPost, pathExperiments, args)
	case "studio_byok_presets":
		return do(http.MethodGet, pathBYOKPresets, nil)
	case "studio_byok_upsert":
		return do(http.MethodPost, pathBYOKUpsert, args)
	case "studio_byok_test":
		return do(http.MethodPost, pathBYOKTest, args)
	case "studio_byok_toggle":
		return do(http.MethodPost, pathBYOKToggle, args)
	case "studio_byok_remove":
		return do(http.MethodPost, pathBYOKRemove, args)
	case "studio_account_login_cancel":
		return do(http.MethodPost, pathAccountsLoginCancel, nil)
	case "studio_account_delete":
		return do(http.MethodPost, pathAccountsDelete, args)
	case "studio_account_proxy_set", "studio_account_proxy_test", "studio_outbound_proxy_set", "studio_outbound_proxy_test":
		args = maps.Clone(args)
		if err := resolveMCPProxyPassword(args); err != nil {
			return invalidMCPInput(err.Error()), true
		}
		path := map[string]string{"studio_account_proxy_set": pathAccountsProxy, "studio_account_proxy_test": pathAccountsProxyTest, "studio_outbound_proxy_set": pathNetworkProxy, "studio_outbound_proxy_test": pathNetworkProxyTest}[name]
		return do(http.MethodPost, path, args)
	case "studio_account_switch":
		return do(http.MethodPost, pathAccountsSwitch, args)
	case "studio_account_meta":
		return do(http.MethodPost, pathAccountsMeta, args)
	case "studio_quota_refresh":
		return do(http.MethodPost, pathAccountsQuotaRefresh, args)
	case "studio_settings":
		return do(http.MethodPost, pathSettings, args)
	case "studio_models_official":
		return do(http.MethodPost, pathModelsOfficial, args)
	case "studio_models_compression":
		return do(http.MethodPost, pathModelsCompression, args)
	case "studio_hud_tune":
		return do(http.MethodPost, pathHUDTune, args)
	case "studio_issue_draft":
		return do(http.MethodPost, pathIssuesDraft, args)
	default:
		if env, ok := executeMCPThemeTool(ctx, client, name, args); ok {
			return env, true
		}
		return executeMCPBrowserTool(ctx, client, name, args)
	}
}

func objectSchema(props map[string]mcpProperty, required ...string) mcpInputSchema {
	return mcpInputSchema{Type: "object", Properties: props, Required: required}
}
func propString(desc string) mcpProperty { return mcpProperty{Type: "string", Description: desc} }
func propBool(desc string) mcpProperty   { return mcpProperty{Type: "boolean", Description: desc} }
func propInt(desc string) mcpProperty    { return mcpProperty{Type: "integer", Description: desc} }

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
