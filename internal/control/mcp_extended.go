package control

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func mcpExtendedToolDefinitions() []mcpToolSpec {
	return append(mcpExtendedConfigTools(), mcpExtendedOpsTools()...)
}

func mcpExtendedConfigTools() []mcpToolSpec {
	return []mcpToolSpec{
		{
			Name:        "studio_account_maintenance",
			Description: "Manage custom tags, sync signed-in host accounts, or preview/clean invalid accounts. tag_delete and clean_invalid delete require confirm=true.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"action":  propString("tags_list | tag_create | tag_rename | tag_delete | sync_host | clean_invalid"),
				"tag":     propString("Tag name"),
				"new_tag": propString("New tag name for tag_rename"),
				"confirm": propBool("Required true for tag_delete or executing clean_invalid"),
			}, "action"),
		},
		{
			Name:        "studio_host_launch",
			Description: "Inspect host launch args/proxy forwarding (preview, optional verify=true) or migrate conflicting shared proxy env vars (migrate_env, confirm=true).",
			InputSchema: objectSchema(map[string]mcpProperty{
				"action":  propString("preview | migrate_env"),
				"host":    propString("app | ide | vscode | cli (for preview)"),
				"verify":  propBool("Run live launch verification (for preview)"),
				"confirm": propBool("Required true for migrate_env"),
			}, "action"),
		},
		{
			Name:        "studio_models_sync",
			Description: "Refresh the official model catalog from upstream (set retry_upstream=true to reset proxy pools first).",
			InputSchema: objectSchema(map[string]mcpProperty{
				"retry_upstream": propBool("Reset proxy pools and retry sync"),
			}),
		},
		{
			Name:        "studio_byok_model",
			Description: "Update one saved BYOK binding (name, vendor, limits, tools, vision, fast, reasoning levels/budget) or remove it (confirm=true).",
			InputSchema: objectSchema(map[string]mcpProperty{
				"action":              propString("update | remove"),
				"binding_id":          propString("Target binding ID"),
				"display_name":        propString("Display name"),
				"vendor":              propString("Vendor label"),
				"context_window":      propInt("Context window tokens"),
				"output_limit":        propInt("Max output tokens"),
				"tools":               propBool("Tool calling support"),
				"vision":              propBool("Image input support"),
				"show_fast":           propBool("Offer Fast tier"),
				"reasoning":           propBool("Enable reasoning"),
				"reasoning_levels":    stringList("off, low, medium, high, x_high, max, adaptive"),
				"thinking_budget":     propInt("Gemini thinking budget (<=0 clears)"),
				"min_thinking_budget": propInt("Gemini min thinking budget (<=0 clears)"),
				"confirm":             propBool("Required true when action=remove"),
			}, "action", "binding_id"),
		},
		{
			Name:        "studio_pricing",
			Description: "List custom pricing overrides / search built-in pricing catalog (list), set an override (set: alias|custom|free), or remove it (clear).",
			InputSchema: objectSchema(map[string]mcpProperty{
				"action":      propString("list | set | clear"),
				"query":       propString("Catalog search keyword (for list)"),
				"target_key":  propString("Model pricing key (for set/clear)"),
				"mode":        propString("alias | custom | free (for set)"),
				"alias_key":   propString("Reference key when mode=alias"),
				"input":       {Type: "number", Description: "USD/1M input"},
				"output":      {Type: "number", Description: "USD/1M output"},
				"cache_read":  {Type: "number", Description: "USD/1M cache read"},
				"cache_write": {Type: "number", Description: "USD/1M cache write"},
				"reasoning":   {Type: "number", Description: "USD/1M reasoning"},
			}, "action"),
		},
		{
			Name:        "studio_network",
			Description: "Inspect network/egress/regions/upstream health (status), run full live probe + DNS/TLS/proxy diagnosis & region-mismatch assessment (diagnose), change gateway port (gateway_port, confirm=true), or manage node checks (node_check_status|node_check_start|node_check_cancel).",
			InputSchema: objectSchema(map[string]mcpProperty{
				"action":         propString("status | diagnose | gateway_port | node_check_status | node_check_start | node_check_cancel"),
				"probe":          propBool("Probe live reachability, egress & assessment (status)"),
				"diagnose":       propBool("Run DNS/TLS/proxy diagnosis checks (status)"),
				"regions":        propBool("Include official regions (status)"),
				"account_egress": propBool("Probe account proxy egress (status)"),
				"port":           propInt("New gateway TCP port (gateway_port)"),
				"direct":         propBool("Test direct route (node_check_start)"),
				"source_ids":     stringList("Discovered node source IDs (node_check_start)"),
				"kernel_id":      propString("Discovered kernel ID (node_check_start)"),
				"ports":          propString("Comma-separated local proxy ports (node_check_start)"),
				"run_id":         propInt("Run ID (node_check_cancel)"),
				"confirm":        propBool("Required true for gateway_port"),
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
			Description: "Read redacted plan quota value estimates & community benchmarks (quota_value) or per-model TTFT/TPS latency rankings (latency).",
			InputSchema: objectSchema(map[string]mcpProperty{
				"kind":    propString("quota_value | latency"),
				"refresh": propBool("Force refresh community benchmarks (quota_value)"),
				"days":    propInt("1, 7 (default), or 30 (latency)"),
				"host":    propString("app | ide | vscode | cli (latency)"),
				"model":   propString("Exact model ID (latency)"),
			}, "kind"),
			Annotations: readOnly,
		},
		{
			Name:        "studio_session_manage",
			Description: "Inspect subagent lineage (subagents), generate AI title candidates (generate_title), move workspace (move, confirm=true), delete sessions (delete, confirm=true), or scan/apply .code-workspace import (workspace_import).",
			InputSchema: objectSchema(map[string]mcpProperty{
				"action":          propString("subagents | generate_title | move | delete | workspace_import"),
				"id":              propString("Session ID"),
				"ids":             stringList("Session IDs (delete)"),
				"rejected_titles": stringList("Rejected titles (generate_title)"),
				"workspace":       propString("Destination workspace path (move)"),
				"path":            propString(".code-workspace file or dir path (workspace_import)"),
				"apply":           propBool("Apply recommended import (workspace_import, requires confirm=true)"),
				"confirm":         propBool("Required true for move, delete, or workspace_import apply"),
			}, "action"),
		},
		{
			Name:        "studio_announcements_list",
			Description: "Read Studio announcements and official Gemini quota reset summary.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"fresh": propBool("Bypass 5-minute cache"),
			}),
			Annotations: readOnly,
		},
		{
			Name:        "studio_update",
			Description: "Check updates, read release notes/changelogs for latest/current/specific versions (action=changelog, optional list=true), start/cancel signed download, ignore/clear ignored version, or open the update dialog. Never installs automatically.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"action":  propString("status | check | changelog | download | cancel_download | ignore | clear_ignore | open"),
				"version": propString("Version for changelog (latest|current|x.y.z), download, or ignore"),
				"list":    propBool("List recent versions with summaries (action=changelog)"),
				"limit":   propInt("Number of versions to list (action=changelog, default 10, max 50)"),
				"lang":    propString("zh | en | all (action=changelog)"),
				"fresh":   propBool("Fetch latest remote release notes directly (action=changelog)"),
			}, "action"),
		},
		{
			Name:        "studio_system",
			Description: "Read runtime CPU/memory snapshot (perf), trigger GC (gc), or clear all activity logs (clear_activity_logs, confirm=true).",
			InputSchema: objectSchema(map[string]mcpProperty{
				"action":  propString("perf | gc | clear_activity_logs"),
				"confirm": propBool("Required true for clear_activity_logs"),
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

func executeMCPExtendedTool(ctx context.Context, client *Client, name string, args map[string]json.RawMessage) (Envelope, bool) {
	do := func(method, path string, body map[string]json.RawMessage) (Envelope, bool) {
		return callMCPRoute(ctx, client, method, path, body), true
	}
	switch name {
	case "studio_account_maintenance":
		switch act := mcpActionArg(args, "action"); act {
		case "tags_list":
			return do(http.MethodGet, pathAccountsTags, nil)
		case "tag_create", "tag_rename", "tag_delete":
			body := stripKey(args, "action")
			body["action"], _ = json.Marshal(strings.TrimPrefix(act, "tag_"))
			return do(http.MethodPost, pathAccountsTags, body)
		case "sync_host":
			return do(http.MethodPost, pathAccountsSyncHost, nil)
		case "clean_invalid":
			return do(http.MethodPost, pathAccountsCleanInvalid, stripKey(args, "action"))
		default:
			return invalidMCPInput("action 仅支持 tags_list、tag_create、tag_rename、tag_delete、sync_host 或 clean_invalid"), true
		}
	case "studio_host_launch":
		switch mcpActionArg(args, "action") {
		case "preview":
			return executeMCPQueryGet(ctx, client, pathHostsLaunchPreview, args, []string{"host", "verify"})
		case "migrate_env":
			return do(http.MethodPost, pathHostsMigrateEnv, stripKey(args, "action"))
		default:
			return invalidMCPInput("action 仅支持 preview 或 migrate_env"), true
		}
	case "studio_models_sync":
		return do(http.MethodPost, pathModelsSync, args)
	case "studio_byok_model":
		switch mcpActionArg(args, "action") {
		case "update":
			return do(http.MethodPost, pathBYOKModelUpdate, stripKey(args, "action"))
		case "remove":
			return do(http.MethodPost, pathBYOKModelRemove, stripKey(args, "action"))
		default:
			return invalidMCPInput("action 仅支持 update 或 remove"), true
		}
	case "studio_pricing":
		switch mcpActionArg(args, "action") {
		case "list":
			return executeMCPQueryGet(ctx, client, pathPricing, args, []string{"query"})
		case "set":
			return do(http.MethodPost, pathPricing, stripKey(args, "action"))
		case "clear":
			body := stripKey(args, "action")
			body["clear"] = json.RawMessage("true")
			return do(http.MethodPost, pathPricing, body)
		default:
			return invalidMCPInput("action 仅支持 list、set 或 clear"), true
		}
	case "studio_network":
		return executeMCPNetworkTool(ctx, client, args)
	case "studio_sync":
		return executeMCPSyncTool(ctx, client, args)
	case "studio_usage_insights":
		switch mcpActionArg(args, "kind") {
		case "quota_value":
			return executeMCPQueryGet(ctx, client, pathUsageQuotaValue, args, []string{"refresh"})
		case "latency":
			return executeMCPQueryGet(ctx, client, pathUsageLatency, args, []string{"days", "host", "model"})
		default:
			return invalidMCPInput("kind 仅支持 quota_value 或 latency"), true
		}
	case "studio_session_manage":
		return executeMCPSessionManageTool(ctx, client, args)
	case "studio_announcements_list":
		return executeMCPQueryGet(ctx, client, pathAnnouncements, args, []string{"fresh"})
	case "studio_update":
		if mcpActionArg(args, "action") == "changelog" {
			return executeMCPQueryGet(ctx, client, pathUpdatesChangelog, args, []string{"version", "list", "limit", "lang", "fresh"})
		}
		return do(http.MethodPost, pathUpdates, args)
	case "studio_system":
		switch mcpActionArg(args, "action") {
		case "perf":
			return do(http.MethodGet, pathSystemPerformance, nil)
		case "gc":
			return do(http.MethodPost, pathSystemPerformance, map[string]json.RawMessage{"trigger_gc": json.RawMessage("true")})
		case "clear_activity_logs":
			return do(http.MethodPost, pathActivityClear, stripKey(args, "action"))
		default:
			return invalidMCPInput("action 仅支持 perf、gc 或 clear_activity_logs"), true
		}
	default:
		return Envelope{}, false
	}
}

func executeMCPNetworkTool(ctx context.Context, client *Client, args map[string]json.RawMessage) (Envelope, bool) {
	switch act := mcpActionArg(args, "action"); act {
	case "status":
		return executeMCPQueryGet(ctx, client, pathNetworkStatus, args, []string{"probe", "diagnose", "regions", "account_egress"})
	case "diagnose":
		return callMCPRoute(ctx, client, http.MethodGet, pathNetworkStatus+"?probe=true&diagnose=true", nil), true
	case "gateway_port":
		return callMCPRoute(ctx, client, http.MethodPost, pathNetworkGatewayPort, stripKey(args, "action")), true
	case "node_check_status":
		return callMCPRoute(ctx, client, http.MethodGet, pathNetworkNodeCheck, nil), true
	case "node_check_start", "node_check_cancel":
		body := stripKey(args, "action")
		body["action"], _ = json.Marshal(strings.TrimPrefix(act, "node_check_"))
		return callMCPRoute(ctx, client, http.MethodPost, pathNetworkNodeCheck, body), true
	default:
		return invalidMCPInput("action 仅支持 status、diagnose、gateway_port、node_check_status、node_check_start 或 node_check_cancel"), true
	}
}

func executeMCPSyncTool(ctx context.Context, client *Client, args map[string]json.RawMessage) (Envelope, bool) {
	act := mcpActionArg(args, "action")
	switch act {
	case "status":
		return callMCPRoute(ctx, client, http.MethodGet, pathSync, nil), true
	case "preview":
		return callMCPRoute(ctx, client, http.MethodPost, pathMaintenance, map[string]json.RawMessage{"preview_sync": json.RawMessage("true")}), true
	case "scope":
		return callMCPRoute(ctx, client, http.MethodPost, pathSyncScope, stripKey(args, "action")), true
	case "target", "execute", "export", "inspect", "import":
		body := stripKey(args, "action")
		if err := resolveMCPSyncSecrets(body); err != nil {
			return invalidMCPInput(err.Error()), true
		}
		route := map[string]string{
			"target":  pathSyncTarget,
			"execute": pathSyncExecute,
			"export":  pathSyncExport,
			"inspect": pathSyncInspect,
			"import":  pathSyncImport,
		}[act]
		return callMCPRoute(ctx, client, http.MethodPost, route, body), true
	default:
		return invalidMCPInput("action 仅支持 status、scope、target、preview、execute、export、inspect 或 import"), true
	}
}

func executeMCPSessionManageTool(ctx context.Context, client *Client, args map[string]json.RawMessage) (Envelope, bool) {
	switch mcpActionArg(args, "action") {
	case "subagents":
		return executeMCPQueryGet(ctx, client, pathSessionSubagents, args, []string{"id"})
	case "generate_title":
		return callMCPRoute(ctx, client, http.MethodPost, pathSessionGenerateTitle, stripKey(args, "action")), true
	case "move":
		return callMCPRoute(ctx, client, http.MethodPost, pathSessionMove, stripKey(args, "action")), true
	case "delete":
		return callMCPRoute(ctx, client, http.MethodPost, pathSessionDelete, stripKey(args, "action")), true
	case "workspace_import":
		return callMCPRoute(ctx, client, http.MethodPost, pathSessionWorkspaceImport, stripKey(args, "action")), true
	default:
		return invalidMCPInput("action 仅支持 subagents、generate_title、move、delete 或 workspace_import"), true
	}
}

func executeMCPQueryGet(ctx context.Context, client *Client, base string, args map[string]json.RawMessage, keys []string) (Envelope, bool) {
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
