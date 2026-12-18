package control

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

type mcpToolSpec struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations,omitempty"`
}

func mcpToolDefinitions() []mcpToolSpec {
	return append(mcpCoreToolDefinitions(), mcpConfigToolDefinitions()...)
}

func mcpCoreToolDefinitions() []mcpToolSpec {
	return []mcpToolSpec{
		{
			Name:        "studio_status",
			Description: "Get full redacted status of Antigravity Studio: gateway port, 4 hosts, accounts & 5h/weekly quotas, relay pool config, BYOK providers, Composer HUD and warnings.",
			InputSchema: emptyObjectSchema(),
			Annotations: map[string]any{"readOnlyHint": true, "idempotentHint": true},
		},
		{
			Name:        "studio_doctor",
			Description: "Run network diagnosis, launch verification, host conflict checks and fetch redacted recent error metadata for troubleshooting.",
			InputSchema: objectSchema(map[string]any{
				"host": propString("Optional host to verify launch config for: app | ide | vscode | cli"),
			}),
			Annotations: map[string]any{"readOnlyHint": true},
		},
		{
			Name:        "studio_account_login",
			Description: "Start Google OAuth sign-in flow (opens browser by default) and optionally wait for completion. Returns auth_url and status.",
			InputSchema: objectSchema(map[string]any{
				"open_browser": propBool("Whether to open the system browser automatically (default true)"),
				"wait_seconds": propInt("Seconds to wait synchronously for user consent (default 30, max 180; 0 to return auth_url immediately)"),
			}),
		},
		{
			Name:        "studio_account_login_status",
			Description: "Poll the current Google OAuth sign-in flow status and receive the redacted account summary once completed.",
			InputSchema: emptyObjectSchema(),
			Annotations: map[string]any{"readOnlyHint": true},
		},
		{
			Name:        "studio_account_submit_oauth_code",
			Description: "Submit a manually copied OAuth callback URL or authorization code to complete Google sign-in.",
			InputSchema: objectSchemaRequired(map[string]any{
				"input": propString("Callback URL or OAuth authorization code"),
			}, "input"),
		},
		{
			Name:        "studio_account_pool_configure",
			Description: "Enable/disable multi-account pool scheduling and update strategy (FAILOVER_RELAY | RESET_FIRST | STICKY_SESSION | ROUND_ROBIN), min quota threshold, or cooldown.",
			InputSchema: objectSchema(map[string]any{
				"enabled":                     propBool("Enable or disable multi-account relay scheduling"),
				"strategy":                    propString("FAILOVER_RELAY | RESET_FIRST | STICKY_SESSION | ROUND_ROBIN"),
				"candidate_min_percent":       propInt("Minimum remaining quota percent threshold (1-100)"),
				"rate_limit_cooldown_seconds": propInt("Cooldown seconds after 429 rate limit"),
			}),
		},
		{
			Name:        "studio_host_connect",
			Description: "Connect one or all Antigravity hosts (app | ide | vscode | cli | all) to the local Studio gateway. Does NOT restart running editors automatically.",
			InputSchema: objectSchema(map[string]any{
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
			InputSchema: objectSchema(map[string]any{
				"host": propString("Target host: app | ide | vscode | cli | all (default all)"),
			}),
		},
		{
			Name:        "studio_host_control",
			Description: "Start, restart, or stop an Antigravity desktop host (app | ide | vscode). Restart and stop require confirm=true AFTER asking the user to save work.",
			InputSchema: objectSchemaRequired(map[string]any{
				"host":           propString("Target host: app | ide | vscode"),
				"action":         propString("Action: start | restart | stop"),
				"confirm":        propBool("Required true for restart or stop after user confirmation"),
				"skip_preflight": propBool("Skip upstream catalog preflight before launching"),
			}, "host", "action"),
			Annotations: map[string]any{"destructiveHint": true},
		},
		{
			Name:        "studio_hud_configure",
			Description: "Enable or disable Composer HUD host UI enhancement (writes IDE/VS Code debug port config and hot-injects ready hosts).",
			InputSchema: objectSchemaRequired(map[string]any{
				"enabled":        propBool("true to enable Composer HUD, false to disable"),
				"host":           propString("Target host: all | app | ide | vscode (default all)"),
				"optimize_model": propString("Optional model ID used by the HUD prompt optimizer"),
			}, "enabled"),
		},
		{
			Name:        "studio_experiments_set",
			Description: "Enable/disable or update host experiment flag overrides in Studio.",
			InputSchema: objectSchema(map[string]any{
				"enabled":   propBool("Enable or disable host experiment overrides"),
				"overrides": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "boolean"}, "description": "Map of experiment flag name to boolean value"},
				"remove":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Flag names to remove"},
				"replace":   propBool("Replace all existing overrides instead of merging"),
			}),
		},
		{
			Name:        "studio_byok_presets",
			Description: "List all built-in BYOK provider presets (IDs, protocols, default base URLs) such as deepseek, openai, anthropic, google_gemini, vertex_ai, openrouter, ollama.",
			InputSchema: emptyObjectSchema(),
			Annotations: map[string]any{"readOnlyHint": true, "idempotentHint": true},
		},
		{
			Name:        "studio_byok_upsert",
			Description: "Add or update a BYOK provider and bind models automatically (handles route variants, runtime slots and default compression policies). Optionally tests connectivity.",
			InputSchema: objectSchema(map[string]any{
				"provider_id":      propString("Optional existing provider ID to update"),
				"preset_id":        propString("Built-in preset ID from studio_byok_presets"),
				"name":             propString("Display name for the provider"),
				"protocol":         propString("openai_chat_completions | openai_responses | anthropic_messages | gemini_generate_content"),
				"base_url":         propString("Provider API base URL"),
				"api_key":          propString("Provider API key (write-only; never returned in responses)"),
				"credentials_file": propString("Path to Google Vertex AI service account JSON file"),
				"gcp_project_id":   propString("Optional GCP project ID for Vertex AI"),
				"gcp_location":     propString("Optional GCP location for Vertex AI"),
				"models":           map[string]any{"type": "array", "items": map[string]any{"type": "object", "properties": map[string]any{"id": propString("Upstream model ID"), "display_name": propString("Optional display name")}, "required": []string{"id"}}, "description": "Explicit models to bind"},
				"auto_fetch":       propBool("Automatically fetch and bind models from provider catalog"),
				"auto_fetch_limit": propInt("Max models to bind when auto_fetch=true (1-20)"),
				"model_filter":     propString("Optional substring filter for auto_fetch"),
				"test_connection":  propBool("Run connectivity test on bound models after saving"),
			}),
		},
		{
			Name:        "studio_byok_test",
			Description: "Test connectivity (and optionally 2-turn tool calling) for a saved BYOK provider or model binding.",
			InputSchema: objectSchemaRequired(map[string]any{
				"target":      propString("provider_id, binding_id, or model_id"),
				"check_tools": propBool("Run two-turn tool call probe on the custom model"),
			}, "target"),
			Annotations: map[string]any{"readOnlyHint": true},
		},
	}
}

func executeMCPTool(ctx context.Context, client *Client, name string, args map[string]any) (Envelope, bool) {
	if args == nil {
		args = map[string]any{}
	}
	do := func(method, path string, body any) (Envelope, bool) {
		env, _, _ := client.Do(ctx, method, path, body)
		return env, true
	}
	switch name {
	case "studio_status":
		return do(http.MethodGet, "/v1/status", nil)
	case "studio_doctor":
		path := "/v1/doctor"
		if h, ok := args["host"].(string); ok && strings.TrimSpace(h) != "" {
			path += "?host=" + url.QueryEscape(strings.TrimSpace(h))
		}
		return do(http.MethodGet, path, nil)
	case "studio_account_login":
		payload := map[string]any{"open_browser": true, "wait_seconds": 30}
		if v, ok := args["open_browser"]; ok {
			payload["open_browser"] = v
		}
		if v, ok := args["wait_seconds"]; ok {
			payload["wait_seconds"] = v
		}
		return do(http.MethodPost, "/v1/accounts/login", payload)
	case "studio_account_login_status":
		return do(http.MethodGet, "/v1/accounts/login/status", nil)
	case "studio_account_submit_oauth_code":
		return do(http.MethodPost, "/v1/accounts/login/submit", args)
	case "studio_account_pool_configure":
		return do(http.MethodPost, "/v1/accounts/pool", args)
	case "studio_host_connect":
		return do(http.MethodPost, "/v1/hosts/connect", args)
	case "studio_host_disconnect":
		return do(http.MethodPost, "/v1/hosts/disconnect", args)
	case "studio_host_control":
		return do(http.MethodPost, "/v1/hosts/control", args)
	case "studio_hud_configure":
		if enabled, _ := args["enabled"].(bool); enabled {
			return do(http.MethodPost, "/v1/hud/enable", args)
		}
		return do(http.MethodPost, "/v1/hud/disable", args)
	case "studio_experiments_set":
		return do(http.MethodPost, "/v1/experiments", args)
	case "studio_byok_presets":
		return do(http.MethodGet, "/v1/byok/presets", nil)
	case "studio_byok_upsert":
		return do(http.MethodPost, "/v1/byok/upsert", args)
	case "studio_byok_test":
		return do(http.MethodPost, "/v1/byok/test", args)
	default:
		return Envelope{}, false
	}
}

func emptyObjectSchema() map[string]any {
	return map[string]any{"type": "object", "properties": map[string]any{}}
}

func objectSchema(props map[string]any) map[string]any {
	return map[string]any{"type": "object", "properties": props}
}

func objectSchemaRequired(props map[string]any, required ...string) map[string]any {
	return map[string]any{"type": "object", "properties": props, "required": required}
}

func propString(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func propBool(desc string) map[string]any   { return map[string]any{"type": "boolean", "description": desc} }
func propInt(desc string) map[string]any    { return map[string]any{"type": "integer", "description": desc} }
