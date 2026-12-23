package control

import (
	"context"
	"encoding/json"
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
	return append(defs, mcpThemeToolDefinitions()...)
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
			Description: "Enable/disable multi-account pool scheduling and update strategy (FAILOVER_RELAY | RESET_FIRST | STICKY_SESSION | ROUND_ROBIN), min quota threshold, or cooldown.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"enabled":                     propBool("Enable or disable multi-account relay scheduling"),
				"strategy":                    propString("FAILOVER_RELAY | RESET_FIRST | STICKY_SESSION | ROUND_ROBIN"),
				"candidate_min_percent":       propInt("Minimum remaining quota percent threshold (1-100)"),
				"rate_limit_cooldown_seconds": propInt("Cooldown seconds after 429 rate limit"),
			}),
		},
		{
			Name:        "studio_host_connect",
			Description: "Connect one or all Antigravity hosts (app | ide | vscode | cli | all) to the local Studio gateway. Does NOT restart running editors automatically.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"host": propString("Target host: app | ide | vscode | cli | all (default all)"),
			}),
		},
	}
}

func mcpConfigToolDefinitions() []mcpToolSpec {
	return []mcpToolSpec{
		{
			Name:        "studio_host_disconnect",
			Description: "Disconnect one or all Antigravity hosts and safely restore direct official connection using Studio ownership receipts.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"host": propString("Target host: app | ide | vscode | cli | all (default all)"),
			}),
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
				"enabled":        propBool("true to enable Composer HUD, false to disable"),
				"host":           propString("Target host: all | app | ide | vscode (default all)"),
				"optimize_model": propString("Optional model ID used by the HUD prompt optimizer"),
				"pet_size":       propInt("Pet size percent, 75 to 150; 100 is default"),
				"pet_speed":      propInt("Pet speed percent, 50 to 200; 100 is default"),
				"pet_stages":     {Type: "array", Items: &mcpProperty{Type: "integer"}, Description: "Two increasing stage boundaries, for example 30 and 70"},
				"show_pet":       propBool("Show or hide the composer pet"),
				"reset_pet":      propBool("Restore pet size, speed, and stages to defaults"),
			}, "enabled"),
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
				"test_connection":  propBool("Run connectivity test on bound models after saving"),
			}),
		},
		{
			Name:        "studio_byok_test",
			Description: "Test connectivity (and optionally 2-turn tool calling) for a saved BYOK provider or model binding.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"target":      propString("provider_id, binding_id, or model_id"),
				"check_tools": propBool("Run two-turn tool call probe on the custom model"),
			}, "target"),
			Annotations: map[string]bool{"readOnlyHint": true},
		},
	}
}

func mcpSetupToolDefinitions() []mcpToolSpec {
	return []mcpToolSpec{
		{Name: "studio_byok_toggle", Description: "Enable or disable one saved BYOK model binding.", InputSchema: objectSchema(map[string]mcpProperty{"binding_id": propString("Binding ID")}, "binding_id")},
		{Name: "studio_byok_remove", Description: "Delete a BYOK provider after the user confirms. Requires confirm=true.", InputSchema: objectSchema(map[string]mcpProperty{"provider_id": propString("Provider ID"), "confirm": propBool("Must be true after explicit user confirmation")}, "provider_id", "confirm"), Annotations: map[string]bool{"destructiveHint": true}},
		{Name: "studio_account_login_cancel", Description: "Cancel the in-progress Google OAuth flow.", InputSchema: objectSchema(map[string]mcpProperty{})},
		{Name: "studio_account_delete", Description: "Delete one account after explicit user confirmation. Requires confirm=true.", InputSchema: objectSchema(map[string]mcpProperty{"target": propString("Account ID or email"), "confirm": propBool("Must be true after explicit user confirmation")}, "target", "confirm"), Annotations: map[string]bool{"destructiveHint": true}},
		{Name: "studio_account_proxy_set", Description: "Set or clear one account's dedicated HTTP/SOCKS5 proxy. Pass password_env instead of a raw password when possible. enabled=false clears it.", InputSchema: objectSchema(map[string]mcpProperty{"target": propString("Account ID or email"), "enabled": propBool("true to set, false to clear"), "protocol": propString("http or socks5"), "host": propString("Proxy host"), "port": propInt("Proxy port"), "username": propString("Optional proxy username"), "password": propString("Optional proxy password; prefer password_env"), "password_env": propString("Environment variable holding the proxy password")}, "target")},
		{Name: "studio_account_proxy_test", Description: "Probe an account proxy without saving it.", InputSchema: objectSchema(map[string]mcpProperty{"target": propString("Account ID or email"), "protocol": propString("http or socks5"), "host": propString("Proxy host"), "port": propInt("Proxy port"), "username": propString("Optional username"), "password_env": propString("Environment variable holding the proxy password")}, "target", "host"), Annotations: map[string]bool{"readOnlyHint": true}},
		{Name: "studio_account_switch", Description: "Switch an account onto IDE and/or App/CLI. Set restart flags only after the user agrees to restart running editors.", InputSchema: objectSchema(map[string]mcpProperty{"target": propString("Account ID or email"), "apply_ide": propBool("Switch IDE and VS Code"), "apply_app_cli": propBool("Switch App and CLI"), "restart_ide": propBool("Restart IDE after confirmation"), "restart_app": propBool("Restart App after confirmation"), "restart_vscode": propBool("Restart VS Code after confirmation")}, "target")},
		{Name: "studio_account_meta", Description: "Update account pin, primary flag, tags, note, or Ultra tier (5x, 20x, or empty for auto).", InputSchema: objectSchema(map[string]mcpProperty{"target": propString("Account ID or email"), "primary": propBool("Set as primary"), "pinned": propBool("Pin or unpin"), "tags": {Type: "array", Items: &mcpProperty{Type: "string"}, Description: "Replacement tag list"}, "note": propString("Replacement note; empty clears"), "ultra_tier": propString("5x, 20x, or empty")}, "target")},
		{Name: "studio_quota_refresh", Description: "Update quota auto-refresh settings and optionally refresh one account or all accounts now.", InputSchema: objectSchema(map[string]mcpProperty{"target": propString("Optional account ID or email; empty refreshes all when refresh_now=true"), "enabled": propBool("Enable automatic refresh"), "active_seconds": propInt("Active refresh interval"), "background_seconds": propInt("Idle refresh interval"), "idle_refresh_enabled": propBool("Refresh idle accounts"), "refresh_now": propBool("Fetch quotas immediately")})},
		{Name: "studio_outbound_proxy_set", Description: "Update the global outbound proxy. Modes: auto, direct, system, manual.", InputSchema: objectSchema(map[string]mcpProperty{"mode": propString("auto | direct | system | manual"), "protocol": propString("http or socks5"), "host": propString("Manual proxy host"), "port": propInt("Manual proxy port"), "fallback_to_direct": propBool("Allow direct probe when proxy fails"), "username": propString("Optional username"), "password_env": propString("Environment variable holding the password"), "clear_auth": propBool("Remove saved proxy auth")})},
		{Name: "studio_outbound_proxy_test", Description: "Probe an outbound proxy configuration without saving it.", InputSchema: objectSchema(map[string]mcpProperty{"mode": propString("auto | direct | system | manual"), "protocol": propString("http or socks5"), "host": propString("Manual proxy host"), "port": propInt("Manual proxy port"), "password_env": propString("Environment variable holding the password")}), Annotations: map[string]bool{"readOnlyHint": true}},
		{Name: "studio_settings", Description: "Update language, AI title model, HUD optimizer model, subagent policy, guardian policy, a custom host path, or the official catalog source.", InputSchema: objectSchema(map[string]mcpProperty{"language": propString("zh-CN or en-US"), "title_model": propString("AI title model; empty restores default"), "hud_optimize_model": propString("Prompt optimizer model"), "subagent": {Type: "object", Description: "mode and optional model_id"}, "guardian": {Type: "object", Description: "mode and optional model_id"}, "host_path": {Type: "object", Description: "host, path, clear"}, "catalog_host": propString("Official catalog host"), "catalog_account": propString("Official catalog account"), "clear_catalog_account": propBool("Follow the host's signed-in account")})},
		{Name: "studio_models_official", Description: "Enable or disable official catalog models.", InputSchema: objectSchema(map[string]mcpProperty{"model_ids": {Type: "array", Items: &mcpProperty{Type: "string"}}, "enable": propBool("true enables, false disables")}, "model_ids")},
		{Name: "studio_models_compression", Description: "Adjust an existing compression policy threshold. Does not create a policy from scratch.", InputSchema: objectSchema(map[string]mcpProperty{"target_type": propString("official_catalog_model | provider_model_binding | model_route_variant"), "target_id": propString("Policy target ID"), "enabled": propBool("Enable or disable"), "token_threshold": propInt("Token threshold"), "clear": propBool("Remove the assignment")}, "target_id")},
		{Name: "studio_hud_tune", Description: "Adjust the composer pet without changing HUD injection. Size is 75-150, speed is 50-200, stages are two boundaries such as 30 and 70.", InputSchema: objectSchema(map[string]mcpProperty{"pet_size": propInt("Size percent"), "pet_speed": propInt("Speed percent"), "pet_stages": {Type: "array", Items: &mcpProperty{Type: "integer"}, Description: "Two stage boundaries"}, "show_pet": propBool("Show or hide the pet"), "reset_pet": propBool("Restore defaults")})},
		{Name: "studio_issue_draft", Description: "Build a prefilled GitHub issue link from a user-confirmed diagnosis. Never submit the issue yourself.", InputSchema: objectSchema(map[string]mcpProperty{"title": propString("Issue title"), "body": propString("Issue body with version, system, steps, and redacted errors"), "repo": propString("studio or themes")}, "title", "body"), Annotations: map[string]bool{"readOnlyHint": true}},
	}
}

func executeMCPTool(ctx context.Context, client *Client, name string, args map[string]json.RawMessage) (Envelope, bool) {
	if args == nil {
		args = map[string]json.RawMessage{}
	}
	do := func(method, path string, body map[string]json.RawMessage) (Envelope, bool) {
		if body == nil {
			env, _, _ := client.Do(ctx, method, path, nil)
			return env, true
		}
		raw, err := json.Marshal(body)
		if err != nil {
			return Envelope{}, true
		}
		env, _, _ := client.Do(ctx, method, path, raw)
		return env, true
	}
	switch name {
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
		payload := map[string]json.RawMessage{"open_browser": json.RawMessage("true"), "wait_seconds": json.RawMessage("30")}
		if v, ok := args["open_browser"]; ok {
			payload["open_browser"] = v
		}
		if v, ok := args["wait_seconds"]; ok {
			payload["wait_seconds"] = v
		}
		return do(http.MethodPost, pathAccountsLogin, payload)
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
		var enabled bool
		if json.Unmarshal(args["enabled"], &enabled) == nil && enabled {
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
	case "studio_account_proxy_set":
		return do(http.MethodPost, pathAccountsProxy, args)
	case "studio_account_proxy_test":
		return do(http.MethodPost, pathAccountsProxyTest, args)
	case "studio_account_switch":
		return do(http.MethodPost, pathAccountsSwitch, args)
	case "studio_account_meta":
		return do(http.MethodPost, pathAccountsMeta, args)
	case "studio_quota_refresh":
		return do(http.MethodPost, pathAccountsQuotaRefresh, args)
	case "studio_outbound_proxy_set":
		return do(http.MethodPost, pathNetworkProxy, args)
	case "studio_outbound_proxy_test":
		return do(http.MethodPost, pathNetworkProxyTest, args)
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
		return executeMCPThemeTool(ctx, client, name, args)
	}
}

func objectSchema(props map[string]mcpProperty, required ...string) mcpInputSchema {
	return mcpInputSchema{Type: "object", Properties: props, Required: required}
}
func propString(desc string) mcpProperty { return mcpProperty{Type: "string", Description: desc} }
func propBool(desc string) mcpProperty   { return mcpProperty{Type: "boolean", Description: desc} }
func propInt(desc string) mcpProperty    { return mcpProperty{Type: "integer", Description: desc} }
