package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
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
			Description: "Redacted Studio status: gateway, hosts, accounts/quotas, relay, BYOK, HUD, warnings.",
			InputSchema: objectSchema(map[string]mcpProperty{}),
			Annotations: map[string]bool{"readOnlyHint": true, "idempotentHint": true},
		},
		{
			Name:        "studio_doctor",
			Description: "Run network diagnosis, launch check, host conflict scan, and recent error metadata.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"host": propString("app | ide | vscode | cli"),
			}),
			Annotations: map[string]bool{"readOnlyHint": true},
		},
		{
			Name:        "studio_account_login",
			Description: "Start Google OAuth login or account reauth (target), with optional browser_target and auto_bind_browser.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"target":            propString("Existing account ID/email to reauth"),
				"open_browser":      propBool("Open browser automatically (default true)"),
				"wait_seconds":      propInt("Sync wait seconds (default 30, max 180)"),
				"browser_target":    {Type: "object", Description: "{mode,profile_id,browser_id,profile_directory}"},
				"auto_bind_browser": propBool("Auto-bind opened browser to new account"),
			}),
		},
		{
			Name:        "studio_account_login_status",
			Description: "Poll Google OAuth flow status and redacted account summary.",
			InputSchema: objectSchema(map[string]mcpProperty{}),
			Annotations: map[string]bool{"readOnlyHint": true},
		},
		{
			Name:        "studio_account_submit_oauth_code",
			Description: "Submit OAuth callback URL or code to finish Google sign-in.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"input": propString("Callback URL or auth code"),
			}, "input"),
		},
		{
			Name:        "studio_account_pool_configure",
			Description: "Update relay scheduling or exclusions. Use one of exclude/include/excluded_account_ids per call.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"enabled":                     propBool("Enable relay scheduling"),
				"strategy":                    propString("FAILOVER_RELAY|RESET_FIRST|STICKY_SESSION|ROUND_ROBIN"),
				"candidate_min_percent":       propInt("Unified 5h+weekly threshold (1-100)"),
				"five_hour_min_percent":       propInt("5h threshold (1-100)"),
				"weekly_min_percent":          propInt("Weekly threshold (1-100)"),
				"rate_limit_cooldown_seconds": propInt("429 cooldown seconds"),
				"exclude":                     stringList("Add accounts to exclusions"),
				"include":                     stringList("Remove accounts from exclusions"),
				"excluded_account_ids":        stringList("Replace full exclusion list (needs replace_excluded=true)"),
				"replace_excluded":            propBool("Confirm full exclusion replacement"),
			}),
		},
		{
			Name:        "studio_host_connect",
			Description: "Connect host(s) to Studio gateway. Does not restart running editors.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"host": propString("app | ide | vscode | cli | all"),
			}, "host"),
		},
	}
}

func mcpConfigToolDefinitions() []mcpToolSpec {
	return []mcpToolSpec{
		{
			Name:        "studio_host_disconnect",
			Description: "Disconnect host(s) and restore direct connection.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"host": propString("app | ide | vscode | cli | all"),
			}, "host"),
		},
		{
			Name:        "studio_host_control",
			Description: "Start, restart, or stop desktop host. restart/stop require confirm=true.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"host":           propString("app | ide | vscode"),
				"action":         propString("start | restart | stop"),
				"confirm":        propBool("Required true for restart/stop"),
				"skip_preflight": propBool("Skip preflight before launch"),
			}, "host", "action"),
			Annotations: map[string]bool{"destructiveHint": true},
		},
		{
			Name:        "studio_hud_configure",
			Description: "Enable/disable Composer HUD and optionally update preferences.",
			InputSchema: objectSchema(hudMCPProperties(true), "enabled", "host"),
		},
		{
			Name:        "studio_experiments_set",
			Description: "Update host experiment overrides. enable_all requires confirm=true.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"enabled":     propBool("Enable/pause overrides"),
				"items":       {Type: "object", AdditionalProperties: &mcpProperty{Type: "boolean"}, Description: "Catalog item ID -> bool"},
				"overrides":   {Type: "object", AdditionalProperties: &mcpProperty{Type: "boolean"}, Description: "Raw flag -> bool"},
				"remove":      stringList("Flag names to remove"),
				"replace":     propBool("Replace all overrides"),
				"enable_all":  propBool("Enable all built-in items (needs confirm=true)"),
				"confirm":     propBool("Confirm enable_all"),
				"disable_all": propBool("Clear overrides and disable"),
			}),
		},
		{
			Name:        "studio_byok_presets",
			Description: "List built-in BYOK provider presets.",
			InputSchema: objectSchema(map[string]mcpProperty{}),
			Annotations: map[string]bool{"readOnlyHint": true, "idempotentHint": true},
		},
		{
			Name:        "studio_byok_upsert",
			Description: "Add/update a BYOK provider and bind models. Prefer api_key_env over api_key.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"provider_id":            propString("Existing provider ID"),
				"preset_id":              propString("Preset ID"),
				"name":                   propString("Display name"),
				"protocol":               propString("openai_chat_completions|openai_responses|anthropic_messages|gemini_generate_content"),
				"base_url":               propString("API base URL"),
				"enabled":                propBool("Enable provider"),
				"models_endpoint":        propString("Custom /models override (empty clears)"),
				"generate_endpoint":      propString("Custom generate override (empty clears)"),
				"connect_timeout_ms":     propInt("Connect timeout ms (1000-300000)"),
				"request_timeout_ms":     propInt("Request timeout ms (5000-3600000)"),
				"stream_idle_timeout_ms": propInt("Stream idle timeout ms (5000-3600000)"),
				"max_retries":            propInt("Max retries (0-5)"),
				"send_prompt_cache_key":  propBool("Send OpenAI prompt_cache_key"),
				"api_key":                propString("Write-only API key (prefer api_key_env)"),
				"api_key_env":            propString("Dedicated API key env var in the MCP process, starting with STUDIO_BYOK_"),
				"credentials_file":       propString("Vertex AI service account JSON path"),
				"clear_credentials_file": propBool("Clear saved credentials_file"),
				"gcp_project_id":         propString("Vertex GCP project ID"),
				"gcp_location":           propString("Vertex GCP location"),
				"models": {Type: "array", Description: "Models to bind", Items: &mcpProperty{
					Type: "object", Properties: byokModelItemProperties(true), Required: []string{"id"},
				}},
				"auto_fetch":       propBool("Auto-fetch and bind catalog models"),
				"auto_fetch_limit": propInt("Max auto-fetched models (1-20)"),
				"model_filter":     propString("Substring filter for auto_fetch"),
				"replace_models":   propBool("Replace existing bindings"),
				"test_connection":  propBool("Test up to 3 models (may incur cost)"),
			}),
		},
		{
			Name:        "studio_byok_test",
			Description: "Test provider/binding (optional variant_id, tool probe, fast check, all=true). Ask first.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"target":            propString("provider_id, binding_id, or model_id"),
				"variant_id":        propString("Optional reasoning variant_id"),
				"check_tools":       propBool("Run two-turn tool probe"),
				"tool_probe_stream": propBool("Stream both tool probe turns"),
				"check_fast":        propBool("Verify Fast tier"),
				"all":               propBool("Test all bound models of provider_id"),
			}, "target"),
		},
	}
}

func mcpSetupToolDefinitions() []mcpToolSpec {
	return []mcpToolSpec{
		{Name: "studio_byok_fetch", Description: "Refresh saved provider model catalog without saving.", InputSchema: objectSchema(map[string]mcpProperty{"provider_id": propString("Provider ID")}, "provider_id"), Annotations: map[string]bool{"readOnlyHint": true, "idempotentHint": true}},
		{Name: "studio_byok_toggle", Description: "Toggle one BYOK binding.", InputSchema: objectSchema(map[string]mcpProperty{"binding_id": propString("Binding ID")}, "binding_id")},
		{Name: "studio_byok_remove", Description: "Delete BYOK provider (confirm=true).", InputSchema: objectSchema(map[string]mcpProperty{"provider_id": propString("Provider ID"), "confirm": propBool("Confirm delete")}, "provider_id", "confirm"), Annotations: map[string]bool{"destructiveHint": true}},
		{Name: "studio_account_login_cancel", Description: "Cancel in-progress OAuth flow.", InputSchema: objectSchema(map[string]mcpProperty{})},
		{Name: "studio_account_delete", Description: "Delete one account (confirm=true).", InputSchema: objectSchema(map[string]mcpProperty{"target": propString("Account ID/email"), "confirm": propBool("Confirm delete")}, "target", "confirm"), Annotations: map[string]bool{"destructiveHint": true}},
		{Name: "studio_account_proxy_set", Description: "Set/clear account proxy (enabled=false clears; use password_env).", InputSchema: objectSchema(proxyProperties(true), "target", "enabled")},
		{Name: "studio_account_proxy_test", Description: "Test account proxy without saving.", InputSchema: objectSchema(proxyProperties(true), "target"), Annotations: map[string]bool{"readOnlyHint": true}},
		{Name: "studio_account_switch", Description: "Switch shared/IDE login (confirm=true).", InputSchema: objectSchema(map[string]mcpProperty{"confirm": propBool("Confirm scope/restarts"), "target": propString("Account ID/email"), "apply_ide": propBool("Include IDE"), "apply_app_cli": propBool("App/CLI/VS Code"), "restart_ide": propBool("Restart IDE"), "restart_app": propBool("Restart App"), "restart_vscode": propBool("Restart VS Code")}, "target", "confirm")},
		{Name: "studio_account_meta", Description: "Update account primary, pin, disabled, tags, note, or ultra_tier.", InputSchema: objectSchema(map[string]mcpProperty{"target": propString("Account ID/email"), "primary": propBool("Set primary"), "pinned": propBool("Pin/unpin"), "disabled": propBool("Disable/enable"), "tags": stringList("Replacement tags"), "note": propString("Note (empty clears)"), "ultra_tier": propString("5x | 20x | empty")}, "target")},
		{Name: "studio_quota_refresh", Description: "Set auto-refresh OR refresh_now=true with target or all=true (optional check_availability).", InputSchema: objectSchema(map[string]mcpProperty{"target": propString("Account ID/email"), "all": propBool("All accounts"), "check_availability": propBool("Run availability probe"), "enabled": propBool("Auto refresh"), "active_seconds": propInt("Active interval s"), "background_seconds": propInt("Idle interval s"), "idle_refresh_enabled": propBool("Refresh idle"), "refresh_now": propBool("Fetch now")})},
		{Name: "studio_outbound_proxy_set", Description: "Update global outbound proxy (confirm scope; test_before_save=true recommended).", InputSchema: objectSchema(proxyProperties(false))},
		{Name: "studio_outbound_proxy_test", Description: "Test global outbound proxy without saving.", InputSchema: objectSchema(proxyProperties(false)), Annotations: map[string]bool{"readOnlyHint": true}},
		{Name: "studio_settings", Description: "Patch Studio settings, desktop preferences, tray, shortcuts, host args, and routing policies.", InputSchema: settingsSchema()},
		{Name: "studio_models_official", Description: "Enable or disable official catalog models.", InputSchema: objectSchema(map[string]mcpProperty{"model_ids": stringList("Model IDs"), "enable": propBool("true enables")}, "model_ids", "enable")},
		{Name: "studio_models_compression", Description: "Set/clear context compression max_token_limit (token_threshold is passthrough-only and not currently read by host as an early trigger).", InputSchema: objectSchema(map[string]mcpProperty{"target_type": propString("official_catalog_model|provider_model_binding|model_route_variant"), "target_id": propString("Target ID"), "enabled": propBool("Enable/disable"), "max_token_limit": propInt("Effective context working limit"), "token_threshold": propInt("Passthrough-only legacy field; host currently uses max_token_limit"), "clear": propBool("Reset policy")}, "target_id")},
		{Name: "studio_hud_tune", Description: "Tune Composer HUD preferences without changing injection.", InputSchema: objectSchema(hudMCPProperties(false))},
	}
}

var mcpDirectPostRoutes = map[string]string{
	"studio_host_clear_local_key":        wire.PathHostsClearLocalKey,
	"studio_account_check":               wire.PathAccountCheck,
	"studio_session_handoff":             wire.PathSessionHandoff,
	"studio_maintenance":                 wire.PathMaintenance,
	"studio_session_set":                 wire.PathSessionSet,
	"studio_account_submit_oauth_code":   wire.PathAccountsLoginSubmit,
	"studio_account_pool_configure":      wire.PathAccountsPool,
	"studio_host_connect":                wire.PathHostsConnect,
	"studio_host_disconnect":             wire.PathHostsDisconnect,
	"studio_host_control":                wire.PathHostsControl,
	"studio_experiments_set":             wire.PathExperiments,
	"studio_byok_fetch":                  wire.PathBYOKFetch,
	"studio_byok_test":                   wire.PathBYOKTest,
	"studio_byok_toggle":                 wire.PathBYOKToggle,
	"studio_byok_remove":                 wire.PathBYOKRemove,
	"studio_account_delete":              wire.PathAccountsDelete,
	"studio_account_switch":              wire.PathAccountsSwitch,
	"studio_account_meta":                wire.PathAccountsMeta,
	"studio_quota_refresh":               wire.PathAccountsQuotaRefresh,
	"studio_settings":                    wire.PathSettings,
	"studio_models_official":             wire.PathModelsOfficial,
	"studio_models_compression":          wire.PathModelsCompression,
	"studio_models_sync":                 wire.PathModelsSync,
	"studio_hud_tune":                    wire.PathHUDTune,
	"studio_issue_draft":                 wire.PathIssuesDraft,
	"studio_theme_community_install":     wire.PathThemesCommunityInstall,
	"studio_theme_activate_host":         wire.PathThemesActivate,
	"studio_theme_apply":                 wire.PathThemesApply,
	"studio_theme_save":                  wire.PathThemesSave,
	"studio_theme_validate":              wire.PathThemesValidate,
	"studio_theme_install":               wire.PathThemesInstall,
	"studio_theme_pack":                  wire.PathThemesPack,
	"studio_theme_export_app":            wire.PathThemesExportApp,
	"studio_theme_uninstall":             wire.PathThemesUninstall,
	"studio_browser_profile_create":      wire.PathBrowserProfileCreate,
	"studio_browser_profile_update":      wire.PathBrowserProfileUpdate,
	"studio_browser_bind":                wire.PathBrowserBind,
	"studio_browser_default_set":         wire.PathBrowserDefault,
	"studio_browser_open":                wire.PathBrowserOpen,
	"studio_browser_close":               wire.PathBrowserProfileClose,
	"studio_browser_profile_clear_cache": wire.PathBrowserProfileClearCache,
	"studio_browser_profile_delete":      wire.PathBrowserProfileDelete,
	"studio_browser_custom_add":          wire.PathBrowserCustomAdd,
	"studio_browser_custom_remove":       wire.PathBrowserCustomRemove,
	"studio_browser_root_set":            wire.PathBrowserRoot,
	"studio_browser_launch_urls_set":     wire.PathBrowserLaunchURLs,
}

var mcpDirectGetRoutes = map[string]string{
	"studio_status":               wire.PathStatus,
	"studio_account_login_status": wire.PathAccountsLoginStatus,
	"studio_byok_presets":         wire.PathBYOKPresets,
	"studio_theme_list":           wire.PathThemes,
	"studio_browser_list":         wire.PathBrowser,
}

func executeMCPTool(ctx context.Context, client *Client, name string, args map[string]json.RawMessage) (wire.Envelope, bool) {
	if args == nil {
		args = map[string]json.RawMessage{}
	}
	do := func(method, path string, body map[string]json.RawMessage) (wire.Envelope, bool) {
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
		path := wire.PathDoctor
		var h string
		if json.Unmarshal(args["host"], &h) == nil && strings.TrimSpace(h) != "" {
			path += "?host=" + url.QueryEscape(strings.TrimSpace(h))
		}
		return do(http.MethodGet, path, nil)
	case "studio_theme_community_list":
		endpoint := wire.PathThemesCommunity
		var force bool
		if json.Unmarshal(args["force"], &force) == nil && force {
			endpoint += "?force=1"
		}
		return do(http.MethodGet, endpoint, nil)
	case "studio_browser_proxy_candidates_list", "studio_browser_proxy_candidates_manage":
		action := "list"
		if name == "studio_browser_proxy_candidates_manage" {
			action = mcpActionArg(args, "action")
			if action != "add" && action != "update" && action != "delete" {
				return invalidMCPInput("action 仅支持 add、update、delete"), true
			}
			args = stripKey(args, "action")
		} else {
			args = maps.Clone(args)
		}
		for key := range args {
			switch key {
			case "accounts", "book_password_env":
			case "proxies", "from", "confirm":
				if action == "list" {
					return invalidMCPInput("查询备选代理时请勿传修改参数"), true
				}
			default:
				return invalidMCPInput("备选代理参数无效，请勿传明文口令或代理凭据"), true
			}
		}
		if err := resolveMCPSyncSecrets(args); err != nil {
			return invalidMCPInput("请使用 MCP 进程中已设置的 STUDIO_SYNC_ 查看密码环境变量名"), true
		}
		return do(http.MethodPost, wire.PathBrowserCandidates+action, args)
	case "studio_byok_upsert":
		args = maps.Clone(args)
		if err := resolveMCPBYOKAPIKey(args); err != nil {
			return invalidMCPInput(err.Error()), true
		}
		return do(http.MethodPost, wire.PathBYOKUpsert, args)
	case "studio_account_login":
		return do(http.MethodPost, wire.PathAccountsLogin, loginArguments(args))
	case "studio_account_login_cancel":
		return do(http.MethodPost, wire.PathAccountsLoginCancel, nil)
	case "studio_hud_configure":
		var enabled *bool
		if json.Unmarshal(args["enabled"], &enabled) != nil || enabled == nil {
			return invalidMCPInput("请明确指定 enabled=true 或 false"), true
		}
		if *enabled {
			return do(http.MethodPost, wire.PathHUDEnable, args)
		}
		return do(http.MethodPost, wire.PathHUDDisable, args)
	case "studio_account_proxy_set", "studio_account_proxy_test", "studio_outbound_proxy_set", "studio_outbound_proxy_test":
		args = maps.Clone(args)
		if err := resolveMCPProxyPassword(args); err != nil {
			return invalidMCPInput(err.Error()), true
		}
		path := map[string]string{"studio_account_proxy_set": wire.PathAccountsProxy, "studio_account_proxy_test": wire.PathAccountsProxyTest, "studio_outbound_proxy_set": wire.PathNetworkProxy, "studio_outbound_proxy_test": wire.PathNetworkProxyTest}[name]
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
		"auto_reasoning":      propString("Custom auto reasoning mapping value (effort/budget/adaptive/native_level; empty clears)"),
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

func callMCPRoute(ctx context.Context, client *Client, method, path string, body map[string]json.RawMessage) wire.Envelope {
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
	for _, key := range []string{"target", "open_browser", "wait_seconds", "browser_target", "auto_bind_browser"} {
		if value, ok := args[key]; ok {
			payload[key] = value
		}
	}
	return payload
}

func resolveMCPBYOKAPIKey(args map[string]json.RawMessage) error {
	raw, ok := args["api_key_env"]
	if !ok {
		return nil
	}
	if _, hasPlain := args["api_key"]; hasPlain {
		return fmt.Errorf("请不要同时传递 api_key 和 api_key_env")
	}
	var envName string
	if json.Unmarshal(raw, &envName) != nil || !strings.HasPrefix(strings.TrimSpace(envName), "STUDIO_BYOK_") {
		return fmt.Errorf("请使用 STUDIO_BYOK_ 开头的专用 API Key 环境变量")
	}
	val, err := resolveCLIAPIKey("", strings.TrimSpace(envName), false, nil)
	if err != nil {
		return err
	}
	delete(args, "api_key_env")
	args["api_key"], _ = json.Marshal(val)
	return nil
}
