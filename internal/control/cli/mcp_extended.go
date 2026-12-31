package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
)

func mcpExtendedToolDefinitions() []mcpToolSpec {
	return append(append(mcpExtendedConfigTools(), mcpExtendedNetworkTools()...), mcpExtendedOpsTools()...)
}

func mcpExtendedNetworkTools() []mcpToolSpec {
	return []mcpToolSpec{
		{
			Name:        "studio_network_status",
			Description: "Read-only network status, outbound proxy inspection, official regions, and live DNS/TLS diagnosis.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"probe":          propBool("Live probe"),
				"diagnose":       propBool("DNS/TLS diagnosis"),
				"regions":        propBool("Official regions"),
				"account_egress": propBool("Account egress"),
			}),
			Annotations: map[string]bool{"readOnlyHint": true},
		},
		{
			Name:        "studio_network",
			Description: "Network status/diagnose, gateway port (confirm=true), and node checks.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"action":         propString("status|diagnose|gateway_port|node_check_status|node_check_start|node_check_cancel"),
				"probe":          propBool("Live probe"),
				"diagnose":       propBool("DNS/TLS diagnosis"),
				"regions":        propBool("Official regions"),
				"account_egress": propBool("Account egress"),
				"port":           propInt("Gateway port"),
				"direct":         propBool("Test direct"),
				"source_ids":     stringList("Node source IDs"),
				"kernel_id":      propString("Kernel ID"),
				"ports":          propString("Comma-separated ports"),
				"run_id":         propInt("Run ID"),
				"confirm":        propBool("Confirm gateway_port"),
			}, "action"),
		},
	}
}

func mcpExtendedConfigTools() []mcpToolSpec {
	return []mcpToolSpec{
		{
			Name:        "studio_account_maintenance",
			Description: "Tags, host sync, clean invalid, availability probe, claim reset, revoke, wake, and Claude screening.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"action":       propString("tags_list|tag_create|tag_rename|tag_delete|sync_host|clean_invalid|availability|claim_reset|revoke|wake_status|wake_quick|wake_start|wake_stop|claude_screen_status|claude_screen_start|claude_screen_stop|claude_screen_apply"),
				"tag":          propString("Tag"),
				"new_tag":      propString("New tag"),
				"target":       propString("Account ID/email"),
				"reset_id":     propString("Reset ticket ID"),
				"accounts":     stringList("Account IDs/emails"),
				"targets":      stringList("GEMINI|CLAUDE"),
				"prompt":       propString("Wake prompt"),
				"gemini_model": propString("Gemini model ID"),
				"claude_model": propString("Claude model ID"),
				"model_ids":    stringList("Claude model IDs"),
				"rounds":       propInt("Screening rounds"),
				"concurrency":  propInt("Concurrency"),
				"confirm":      propBool("Confirm mutating/probing op"),
			}, "action"),
		},
		{
			Name:        "studio_vault_tracking",
			Description: "List/update non-secret password book tracking (status, cooling, standalone browser binding).",
			InputSchema: objectSchema(map[string]mcpProperty{
				"action":            propString("list|update"),
				"target":            propString("Account ID, email, or entry ID"),
				"create_email":      propString("Email for new standalone entry"),
				"status":            propString("Status label (empty clears)"),
				"cooling_start":     propInt("Cooling start Unix s"),
				"cooling_days":      propInt("Cooling days (>0)"),
				"clear_cooling":     propBool("Clear cooling"),
				"profile":           {Type: "object", Description: "Standalone BrowserLaunchTarget"},
				"clear_profile":     propBool("Clear standalone binding"),
				"book_password_env": propString("STUDIO_SYNC_ env name"),
			}, "action"),
		},
		{
			Name:        "studio_host_launch",
			Description: "Preview/verify host launch args or migrate shared proxy env (confirm=true).",
			InputSchema: objectSchema(map[string]mcpProperty{
				"action":  propString("preview|migrate_env"),
				"host":    propString("app|ide|vscode|cli"),
				"verify":  propBool("Run live check"),
				"confirm": propBool("Confirm migrate_env"),
			}, "action"),
		},
		{
			Name:        "studio_models_sync",
			Description: "Sync official model catalog.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"retry_upstream": propBool("Reset proxy pools first"),
			}),
		},
		{
			Name:        "studio_byok_model",
			Description: "Update or remove (confirm=true) one saved BYOK binding.",
			InputSchema: objectSchema(byokModelItemProperties(false), "action", "binding_id"),
		},
		{
			Name:        "studio_pricing",
			Description: "List/search pricing catalog or set/clear custom overrides.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"action":      propString("list|set|clear"),
				"query":       propString("Search keyword"),
				"target_key":  propString("Pricing key"),
				"mode":        propString("alias|custom|free"),
				"alias_key":   propString("Reference key"),
				"input":       {Type: "number", Description: "USD/1M in"},
				"output":      {Type: "number", Description: "USD/1M out"},
				"cache_read":  {Type: "number", Description: "USD/1M cache read"},
				"cache_write": {Type: "number", Description: "USD/1M cache write"},
				"reasoning":   {Type: "number", Description: "USD/1M reasoning"},
			}, "action"),
		},
	}
}

func mcpSyncToolSpec() mcpToolSpec {
	return mcpToolSpec{
		Name:        "studio_sync",
		Description: "Backup, restore & cloud sync: status, scope, target (STUDIO_SYNC_* env secrets), preview, execute (confirm=true), or offline .agysync export/inspect/import (confirm=true for import or plaintext export) covering accounts (RT/proxy), password book (passwords/2FA), browser profiles, and BYOK.",
		InputSchema: objectSchema(map[string]mcpProperty{
			"action":                      propString("status|scope|target|preview|execute|export|inspect|import"),
			"accounts":                    propBool("Include accounts"),
			"include_account_credentials": propBool("Include account RT"),
			"include_account_proxy":       propBool("Include account proxies"),
			"include_account_browser":     propBool("Include per-account browser bindings"),
			"browser_profiles":            propBool("Include full browser profiles & launch URLs"),
			"password_book":               propBool("Include password book"),
			"include_password_secrets":    propBool("Include login passwords & 2FA secrets"),
			"byok":                        propBool("Include BYOK & relay policy"),
			"file_path":                   propString(".agysync file path"),
			"encrypted":                   propBool("Encrypt .agysync (default true)"),
			"use_vault_passphrase":        propBool("Reuse saved vault passphrase"),
			"import_accounts":             propBool("Restore accounts"),
			"import_password_book":        propBool("Restore password book"),
			"import_browser_bundle":       propBool("Restore full browser profiles"),
			"import_byok":                 propBool("Restore BYOK"),
			"apply_tombstones":            propBool("Apply account deletions"),
			"backend":                     propString("local|webdav|s3|github|gitee"),
			"preset":                      propString("Target preset ID"),
			"display_name":                propString("Target display name"),
			"local_path":                  propString("Local sync dir"),
			"endpoint":                    propString("WebDAV/S3 URL"),
			"bucket":                      propString("S3 bucket"),
			"region":                      propString("S3 region"),
			"repo":                        propString("Git owner/repo"),
			"branch":                      propString("Git branch"),
			"prefix":                      propString("Path prefix"),
			"path_style":                  propBool("S3 path-style"),
			"webdav_compatibility":        propBool("WebDAV compat mode"),
			"username":                    propString("WebDAV user or S3 AK"),
			"network_mode":                propString("direct|follow_studio"),
			"encryption_mode":             propString("encrypted|none"),
			"secret_env":                  propString("STUDIO_SYNC_* remote secret env"),
			"passphrase_env":              propString("STUDIO_SYNC_* passphrase env"),
			"book_password_env":           propString("STUDIO_SYNC_* password book master env"),
			"keep_existing_secret":        propBool("Keep saved secret"),
			"keep_existing_passphrase":    propBool("Keep saved passphrase"),
			"change_passphrase":           propBool("Rotate passphrase"),
			"test_connection":             propBool("Test before save"),
			"test_only":                   propBool("Test without save"),
			"byok_conflict_resolution":    propString("use_remote|use_local"),
			"browser_conflict_resolution": propString("use_remote|use_local"),
			"confirm":                     propBool("Confirm mutating or plaintext op"),
		}, "action"),
	}
}

func mcpExtendedOpsTools() []mcpToolSpec {
	readOnly := map[string]bool{"readOnlyHint": true}
	return []mcpToolSpec{
		mcpSyncToolSpec(),
		{
			Name:        "studio_usage_insights",
			Description: "Read quota value estimates (quota_value) or model latency stats (latency).",
			InputSchema: objectSchema(map[string]mcpProperty{
				"kind":    propString("quota_value|latency"),
				"refresh": propBool("Refresh benchmarks"),
				"days":    propInt("1|7|30"),
				"host":    propString("app|ide|vscode|cli"),
				"model":   propString("Model ID"),
			}, "kind"),
			Annotations: readOnly,
		},
		{
			Name:        "studio_session_manage",
			Description: "Subagents, AI title, move/delete sessions (confirm=true), or workspace import.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"action":          propString("subagents|generate_title|move|delete|workspace_import"),
				"id":              propString("Session ID"),
				"ids":             stringList("Session IDs"),
				"rejected_titles": stringList("Rejected titles"),
				"workspace":       propString("Target workspace"),
				"path":            propString(".code-workspace path"),
				"apply":           propBool("Apply import (confirm=true)"),
				"confirm":         propBool("Confirm mutating op"),
			}, "action"),
		},
		{
			Name:        "studio_update",
			Description: "Check updates, read changelogs, manage signed downloads, or open dialog.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"action":  propString("status|check|changelog|download|cancel_download|ignore|clear_ignore|open"),
				"version": propString("latest|current|x.y.z"),
				"list":    propBool("List recent versions"),
				"limit":   propInt("List limit (1-50)"),
				"lang":    propString("zh|en|all"),
				"fresh":   propBool("Bypass cache"),
			}, "action"),
		},
		{
			Name:        "studio_system",
			Description: "CLI/Skill status or sync (confirm=true), redacted activity logs, perf, GC, or clear logs (confirm=true).",
			InputSchema: objectSchema(map[string]mcpProperty{
				"action":       propString("install_status|sync_assets|activity_logs|perf|gc|clear_activity_logs"),
				"time_range":   propString("today|1d|24h|7d|14d|30d|all"),
				"page":         propInt("Page"),
				"page_size":    propInt("Max 50"),
				"model":        propString("Models CSV"),
				"client":       propString("Clients CSV"),
				"status":       propString("Statuses CSV"),
				"session":      propString("Sessions CSV"),
				"only_ai_chat": propBool("AI chats only"),
				"facets":       propBool("Include facets"),
				"confirm":      propBool("Confirm sync_assets/clear_activity_logs"),
			}, "action"),
		},
	}
}

func mcpActionArg(args map[string]json.RawMessage, key string) string {
	var v string
	_ = json.Unmarshal(args[key], &v)
	return strings.ToLower(strings.TrimSpace(v))
}

func stripKey(args map[string]json.RawMessage, keys ...string) map[string]json.RawMessage {
	out := maps.Clone(args)
	for _, k := range keys {
		delete(out, k)
	}
	return out
}

func executeMCPExtendedTool(ctx context.Context, client *Client, name string, args map[string]json.RawMessage) (wire.Envelope, bool) {
	do := func(method, path string, body map[string]json.RawMessage) (wire.Envelope, bool) {
		return callMCPRoute(ctx, client, method, path, body), true
	}
	switch name {
	case "studio_account_maintenance":
		return executeMCPAccountMaintenanceTool(ctx, client, args)
	case "studio_vault_tracking":
		return executeMCPVaultTrackingTool(ctx, client, args)
	case "studio_theme_editable":
		return executeMCPQueryGet(ctx, client, wire.PathThemesEditable, args, []string{"pack_id", "source"})
	case "studio_host_launch":
		switch mcpActionArg(args, "action") {
		case "preview":
			return executeMCPQueryGet(ctx, client, wire.PathHostsLaunchPreview, args, []string{"host", "verify"})
		case "migrate_env":
			return do(http.MethodPost, wire.PathHostsMigrateEnv, stripKey(args, "action"))
		default:
			return invalidMCPInput("action 仅支持 preview 或 migrate_env"), true
		}
	case "studio_byok_model":
		switch mcpActionArg(args, "action") {
		case "update":
			return do(http.MethodPost, wire.PathBYOKModelUpdate, stripKey(args, "action"))
		case "remove":
			return do(http.MethodPost, wire.PathBYOKModelRemove, stripKey(args, "action"))
		default:
			return invalidMCPInput("action 仅支持 update 或 remove"), true
		}
	case "studio_pricing":
		switch mcpActionArg(args, "action") {
		case "list":
			return executeMCPQueryGet(ctx, client, wire.PathPricing, args, []string{"query"})
		case "set":
			return do(http.MethodPost, wire.PathPricing, stripKey(args, "action"))
		case "clear":
			body := stripKey(args, "action")
			body["clear"] = json.RawMessage("true")
			return do(http.MethodPost, wire.PathPricing, body)
		default:
			return invalidMCPInput("action 仅支持 list、set 或 clear"), true
		}
	case "studio_network_status":
		return executeMCPQueryGet(ctx, client, wire.PathNetworkStatus, args, []string{"probe", "diagnose", "regions", "account_egress"})
	case "studio_network":
		return executeMCPNetworkTool(ctx, client, args)
	case "studio_sync":
		return executeMCPSyncTool(ctx, client, args)
	case "studio_usage_insights":
		switch mcpActionArg(args, "kind") {
		case "quota_value":
			return executeMCPQueryGet(ctx, client, wire.PathUsageQuotaValue, args, []string{"refresh"})
		case "latency":
			return executeMCPQueryGet(ctx, client, wire.PathUsageLatency, args, []string{"days", "host", "model"})
		default:
			return invalidMCPInput("kind 仅支持 quota_value 或 latency"), true
		}
	case "studio_session_manage":
		return executeMCPSessionManageTool(ctx, client, args)
	case "studio_update":
		if mcpActionArg(args, "action") == "changelog" {
			return executeMCPQueryGet(ctx, client, wire.PathUpdatesChangelog, args, []string{"version", "list", "limit", "lang", "fresh"})
		}
		return do(http.MethodPost, wire.PathUpdates, args)
	case "studio_system":
		switch mcpActionArg(args, "action") {
		case "install_status":
			return do(http.MethodGet, wire.PathControlInstallStatus, nil)
		case "sync_assets":
			return do(http.MethodPost, wire.PathControlSyncAssets, stripKey(args, "action"))
		case "activity_logs":
			return executeMCPQueryGet(ctx, client, wire.PathActivityLogs, args, []string{"time_range", "page", "page_size", "model", "client", "status", "session", "only_ai_chat", "facets"})
		case "perf":
			return do(http.MethodGet, wire.PathSystemPerformance, nil)
		case "gc":
			return do(http.MethodPost, wire.PathSystemPerformance, map[string]json.RawMessage{"trigger_gc": json.RawMessage("true")})
		case "clear_activity_logs":
			return do(http.MethodPost, wire.PathActivityClear, stripKey(args, "action"))
		default:
			return invalidMCPInput("action 仅支持 install_status、sync_assets、activity_logs、perf、gc 或 clear_activity_logs"), true
		}
	default:
		return wire.Envelope{}, false
	}
}

func executeMCPNetworkTool(ctx context.Context, client *Client, args map[string]json.RawMessage) (wire.Envelope, bool) {
	switch act := mcpActionArg(args, "action"); act {
	case "status":
		return executeMCPQueryGet(ctx, client, wire.PathNetworkStatus, args, []string{"probe", "diagnose", "regions", "account_egress"})
	case "diagnose":
		return callMCPRoute(ctx, client, http.MethodGet, wire.PathNetworkStatus+"?probe=true&diagnose=true", nil), true
	case "gateway_port":
		return callMCPRoute(ctx, client, http.MethodPost, wire.PathNetworkGatewayPort, stripKey(args, "action")), true
	case "node_check_status":
		return callMCPRoute(ctx, client, http.MethodGet, wire.PathNetworkNodeCheck, nil), true
	case "node_check_start", "node_check_cancel":
		body := stripKey(args, "action")
		body["action"], _ = json.Marshal(strings.TrimPrefix(act, "node_check_"))
		return callMCPRoute(ctx, client, http.MethodPost, wire.PathNetworkNodeCheck, body), true
	default:
		return invalidMCPInput("action 仅支持 status、diagnose、gateway_port、node_check_status、node_check_start 或 node_check_cancel"), true
	}
}

func executeMCPSyncTool(ctx context.Context, client *Client, args map[string]json.RawMessage) (wire.Envelope, bool) {
	act := mcpActionArg(args, "action")
	switch act {
	case "status":
		return callMCPRoute(ctx, client, http.MethodGet, wire.PathSync, nil), true
	case "preview":
		return callMCPRoute(ctx, client, http.MethodPost, wire.PathMaintenance, map[string]json.RawMessage{"preview_sync": json.RawMessage("true")}), true
	case "scope":
		return callMCPRoute(ctx, client, http.MethodPost, wire.PathSyncScope, stripKey(args, "action")), true
	case "target", "execute", "export", "inspect", "import":
		body := stripKey(args, "action")
		if err := resolveMCPSyncSecrets(body); err != nil {
			return invalidMCPInput(err.Error()), true
		}
		route := map[string]string{
			"target":  wire.PathSyncTarget,
			"execute": wire.PathSyncExecute,
			"export":  wire.PathSyncExport,
			"inspect": wire.PathSyncInspect,
			"import":  wire.PathSyncImport,
		}[act]
		return callMCPRoute(ctx, client, http.MethodPost, route, body), true
	default:
		return invalidMCPInput("action 仅支持 status、scope、target、preview、execute、export、inspect 或 import"), true
	}
}

func executeMCPSessionManageTool(ctx context.Context, client *Client, args map[string]json.RawMessage) (wire.Envelope, bool) {
	switch mcpActionArg(args, "action") {
	case "subagents":
		return executeMCPQueryGet(ctx, client, wire.PathSessionSubagents, args, []string{"id"})
	case "generate_title":
		return callMCPRoute(ctx, client, http.MethodPost, wire.PathSessionGenerateTitle, stripKey(args, "action")), true
	case "move":
		return callMCPRoute(ctx, client, http.MethodPost, wire.PathSessionMove, stripKey(args, "action")), true
	case "delete":
		return callMCPRoute(ctx, client, http.MethodPost, wire.PathSessionDelete, stripKey(args, "action")), true
	case "workspace_import":
		return callMCPRoute(ctx, client, http.MethodPost, wire.PathSessionWorkspaceImport, stripKey(args, "action")), true
	default:
		return invalidMCPInput("action 仅支持 subagents、generate_title、move、delete 或 workspace_import"), true
	}
}

func executeMCPQueryGet(ctx context.Context, client *Client, base string, args map[string]json.RawMessage, keys []string) (wire.Envelope, bool) {
	q := url.Values{}
	for _, k := range keys {
		raw, ok := args[k]
		if !ok {
			continue
		}
		var b bool
		var n int64
		var s string
		switch {
		case json.Unmarshal(raw, &b) == nil:
			q.Set(k, strconv.FormatBool(b))
		case json.Unmarshal(raw, &n) == nil:
			q.Set(k, strconv.FormatInt(n, 10))
		case json.Unmarshal(raw, &s) == nil && strings.TrimSpace(s) != "":
			q.Set(k, strings.TrimSpace(s))
		default:
			return invalidMCPInput(fmt.Sprintf("参数 %s 格式无效", k)), true
		}
	}
	path := base
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	return callMCPRoute(ctx, client, http.MethodGet, path, nil), true
}

func executeMCPAccountMaintenanceTool(ctx context.Context, client *Client, args map[string]json.RawMessage) (wire.Envelope, bool) {
	do := func(method, path string, body map[string]json.RawMessage) (wire.Envelope, bool) {
		return callMCPRoute(ctx, client, method, path, body), true
	}
	switch act := mcpActionArg(args, "action"); act {
	case "tags_list":
		return do(http.MethodGet, wire.PathAccountsTags, nil)
	case "tag_create", "tag_rename", "tag_delete":
		body := stripKey(args, "action")
		body["action"], _ = json.Marshal(strings.TrimPrefix(act, "tag_"))
		return do(http.MethodPost, wire.PathAccountsTags, body)
	case "sync_host":
		return do(http.MethodPost, wire.PathAccountsSyncHost, nil)
	case "clean_invalid":
		return do(http.MethodPost, wire.PathAccountsCleanInvalid, stripKey(args, "action"))
	case "availability":
		return do(http.MethodPost, wire.PathAccountsAvailability, stripKey(args, "action"))
	case "claim_reset":
		return do(http.MethodPost, wire.PathAccountsClaimReset, stripKey(args, "action"))
	case "revoke":
		return do(http.MethodPost, wire.PathAccountsRevoke, stripKey(args, "action"))
	case "wake_status":
		return do(http.MethodGet, wire.PathAccountsWake, nil)
	case "wake_quick", "wake_start", "wake_stop":
		body := stripKey(args, "action")
		body["action"], _ = json.Marshal(strings.TrimPrefix(act, "wake_"))
		return do(http.MethodPost, wire.PathAccountsWake, body)
	case "claude_screen_status":
		return do(http.MethodGet, wire.PathAccountsClaudeScreen, nil)
	case "claude_screen_start", "claude_screen_stop", "claude_screen_apply":
		body := stripKey(args, "action")
		body["action"], _ = json.Marshal(strings.TrimPrefix(act, "claude_screen_"))
		return do(http.MethodPost, wire.PathAccountsClaudeScreen, body)
	default:
		return invalidMCPInput("action 仅支持 tags_list、tag_create、tag_rename、tag_delete、sync_host、clean_invalid、availability、claim_reset、revoke、wake_* 或 claude_screen_*"), true
	}
}

func executeMCPVaultTrackingTool(ctx context.Context, client *Client, args map[string]json.RawMessage) (wire.Envelope, bool) {
	act := mcpActionArg(args, "action")
	if act != "list" && act != "update" {
		return invalidMCPInput("action 仅支持 list 或 update"), true
	}
	body := stripKey(args, "action")
	for key := range body {
		switch key {
		case "book_password_env":
		case "target", "create_email", "status", "cooling_start", "cooling_days", "clear_cooling", "profile", "clear_profile":
			if act == "list" {
				return invalidMCPInput("查询密码本状态时请勿传修改参数"), true
			}
		default:
			return invalidMCPInput("密码本运维参数无效，请勿传密码、2FA 密钥或明文口令"), true
		}
	}
	if err := resolveMCPSyncSecrets(body); err != nil {
		return invalidMCPInput("请使用 MCP 进程中已设置的 STUDIO_SYNC_ 查看密码环境变量名"), true
	}
	route := wire.PathVaultTrackingList
	if act == "update" {
		route = wire.PathVaultTrackingUpdate
	}
	return callMCPRoute(ctx, client, http.MethodPost, route, body), true
}
