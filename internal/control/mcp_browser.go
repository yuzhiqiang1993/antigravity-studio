package control

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func mcpBrowserToolDefinitions() []mcpToolSpec {
	defs := []mcpToolSpec{
		{
			Name:        "studio_browser_list",
			Description: "List installed & custom browsers, scanned system profiles, Studio managed/mounted isolated profiles (with effective_proxy, effective_proxy_status, effective_timezone, effective_fingerprint, detected_email, running state), account bindings, configured launch_urls, storage root, and local unauthenticated proxy hints (Clash/Surge/V2Ray listeners, Studio proxies, reachable local ports).",
			InputSchema: objectSchema(map[string]mcpProperty{}),
			Annotations: map[string]bool{"readOnlyHint": true, "idempotentHint": true},
		},
		{
			Name:        "studio_browser_profile_create",
			Description: "Create an isolated browser profile in Studio's standard directory OR mount an existing local Chromium/Firefox user-data-dir (zero copy; deleting later only removes the reference). Supports proxy modes (account|custom|global|system), deterministic hardware fingerprint isolation (with optional overrides), auto/custom timezone alignment, language, extra flags, and immediate account binding.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"name":                 propString("Display name for this browser profile"),
				"browser_id":           propString("Detected or custom browser ID from studio_browser_list (e.g. chrome, edge, brave)"),
				"proxy_mode":           propString("account (default) | custom | global | system. If account/global has no proxy configured, uses the system network. Chromium launch arguments support proxies without credentials."),
				"custom_proxy":         {Type: "object", Description: "Required when proxy_mode=custom: {protocol: 'http'|'socks5', host: '127.0.0.1', port: 7890}"},
				"region":               propString("Optional target region preset (US, US-WEST, JP, SG, GB, DE, FR, NL, KR, TW, HK, CA, AU, IN, BR, or Chinese names like 日本/美国/美西/新加坡). Auto-aligns timezone, language, Accept-Language, CDP Intl locale, and deterministic city geolocation."),
				"timezone_mode":        propString("auto (default, derives IANA timezone from proxy region) | system | custom"),
				"timezone":             propString("IANA timezone when timezone_mode=custom, e.g. America/New_York or Asia/Tokyo"),
				"language":             propString("Optional browser UI/Accept-Language tag, e.g. en-US"),
				"fingerprint_mode":     propString("isolated (default, deterministic per-account Canvas/WebGL/Audio/hardware & CDP timezone isolation) | off"),
				"fingerprint_seed":     propString("Optional explicit seed for deterministic fingerprint (blank derives automatically from bound email or profile directory)"),
				"fingerprint_override": {Type: "object", Description: "Optional hardware overrides {hardware_concurrency, device_memory, webgl_vendor, webgl_renderer (accepts short presets like 'Apple M4' / 'RTX 4070'), window_width, window_height}"},
				"extra_args":           propString("Optional extra browser CLI flags"),
				"directory_path":       propString("Optional absolute path to mount an existing local browser profile directory without copying"),
				"note":                 propString("Optional note"),
				"bind_account":         propString("Optional Studio account ID or email to bind immediately"),
			}, "name", "browser_id"),
		},
		{
			Name:        "studio_browser_profile_update",
			Description: "Update an existing managed or mounted browser profile by profile_id OR bound account email/ID (name, proxy_mode, custom_proxy, timezone_mode, timezone, language, fingerprint_mode, fingerprint_seed, fingerprint_override, reset_fingerprint_override, extra_args, note, or bound account). Unspecified fields keep their existing values; fingerprint_override patches individual fields and accepts short GPU presets such as 'Apple M4' or 'RTX 4070'.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"id":                         propString("Managed profile ID OR bound Studio account email/ID"),
				"browser_id":                 propString("Local browser ID for a restored empty profile with needs_browser=true. Select a compatible engine from studio_browser_list."),
				"name":                       propString("Optional new display name"),
				"proxy_mode":                 propString("Optional new proxy mode: account | custom | global | system"),
				"custom_proxy":               {Type: "object", Description: "Optional custom proxy object {protocol, host, port}"},
				"region":                     propString("Optional target region preset (US, US-WEST, JP, SG, GB, DE, FR, NL, KR, TW, HK, CA, AU, IN, BR). One-shot aligns timezone, language, Accept-Language, CDP Intl locale, and deterministic city geolocation (explicit timezone/language flags override individual fields)."),
				"timezone_mode":              propString("Optional timezone mode: auto | system | custom"),
				"timezone":                   propString("Optional IANA timezone"),
				"language":                   propString("Optional language tag (empty string resets to system)"),
				"fingerprint_mode":           propString("Optional fingerprint isolation mode: isolated | off"),
				"fingerprint_seed":           propString("Optional explicit fingerprint seed (empty string derives from bound email / folder)"),
				"fingerprint_override":       {Type: "object", Description: "Optional partial hardware override {hardware_concurrency, device_memory, webgl_vendor, webgl_renderer (accepts presets like 'Apple M4' / 'RTX 4070'), window_width, window_height}. Pass {} to clear overrides."},
				"reset_fingerprint_override": propBool("Set true to reset fingerprint_override and seed back to auto-derived deterministic values"),
				"extra_args":                 propString("Optional extra CLI flags"),
				"note":                       propString("Optional note"),
				"update_binding":             propBool("Set true to update or clear the bound account"),
				"bind_account":               propString("Account ID or email when update_binding=true (omit/empty to unbind)"),
			}, "id"),
		},
	}
	defs = append(defs, mcpBrowserActionToolDefinitions()...)
	return append(defs, mcpBrowserAdminToolDefinitions()...)
}

func mcpBrowserActionToolDefinitions() []mcpToolSpec {
	return []mcpToolSpec{
		{
			Name:        "studio_browser_bind",
			Description: "Bind a Studio account to a managed profile, scanned system profile, custom browser, or unbind back to global default (mode=system_default).",
			InputSchema: objectSchema(map[string]mcpProperty{
				"target":            propString("Studio account ID or email"),
				"mode":              propString("system_default | managed_profile | system_profile | custom_browser"),
				"profile_id":        propString("Managed profile ID when mode=managed_profile"),
				"browser_id":        propString("Browser ID when mode=system_profile or custom_browser"),
				"profile_directory": propString("Optional profile directory name (e.g. Default, Profile 2) or empty for browser default"),
			}, "target", "mode"),
		},
		{
			Name:        "studio_browser_default_set",
			Description: "Set the global default external browser/profile target (use mode=system_default to restore OS default browser).",
			InputSchema: objectSchema(map[string]mcpProperty{
				"mode":              propString("system_default | managed_profile | system_profile | custom_browser"),
				"profile_id":        propString("Managed profile ID when mode=managed_profile"),
				"browser_id":        propString("Browser ID when mode=system_profile or custom_browser"),
				"profile_directory": propString("Optional profile directory name"),
			}, "mode"),
		},
		{
			Name:        "studio_browser_open",
			Description: "Open one or more http/https URLs in the same browser window using an account's bound browser profile or explicit override. Omit url/urls to open the configured default launch_urls (defaults to " + model.DefaultBrowserLaunchURL + "). Passes supported proxy settings to the browser without testing connectivity first.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"url":             propString("Optional single http/https URL to open"),
				"urls":            {Type: "array", Items: &mcpProperty{Type: "string"}, Description: "Optional ordered list of http/https URLs to open together as tabs in one launch (max 8); omit both url and urls to use configured launch_urls"},
				"target":          propString("Optional Studio account ID or email"),
				"override_target": {Type: "object", Description: "Optional explicit BrowserLaunchTarget override"},
			}),
		},
		{
			Name:        "studio_browser_close",
			Description: "Gracefully close a running managed browser profile window by profile_id OR bound account email/ID, or close all running managed windows when all=true.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"profile_id": propString("Managed profile ID OR bound Studio account email/ID"),
				"all":        propBool("Close all running managed browser windows"),
			}),
		},
		{
			Name:        "studio_browser_profile_clear_cache",
			Description: "Clear disk caches for a managed browser profile (accepts profile_id OR bound account email/ID) while keeping Cookies and sign-in sessions intact.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"profile_id": propString("Managed profile ID OR bound Studio account email/ID"),
			}, "profile_id"),
		},
	}
}

func mcpBrowserAdminToolDefinitions() []mcpToolSpec {
	return []mcpToolSpec{
		{
			Name:        "studio_browser_profile_delete",
			Description: "Delete a managed profile (or remove an external directory mount reference without deleting disk files). Accepts profile_id OR bound account email/ID. Requires confirm=true after user confirmation.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"profile_id": propString("Managed profile ID OR bound Studio account email/ID"),
				"confirm":    propBool("Required true after explicit user confirmation"),
			}, "profile_id", "confirm"),
			Annotations: map[string]bool{"destructiveHint": true},
		},
		{
			Name:        "studio_browser_custom_add",
			Description: "Register a custom or portable browser executable path when it is not auto-detected by studio_browser_list.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"name":            propString("Display name (e.g. Portable Chromium)"),
				"engine":          propString("chromium (default) | gecko | generic"),
				"executable_path": propString("Absolute path to browser executable or macOS .app bundle"),
				"extra_args":      propString("Optional default extra CLI flags"),
			}, "name", "executable_path"),
		},
		{
			Name:        "studio_browser_custom_remove",
			Description: "Remove a previously registered custom browser entry by browser_id.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"browser_id": propString("Custom browser ID from studio_browser_list"),
			}, "browser_id"),
		},
		{
			Name:        "studio_browser_root_set",
			Description: "Change or reset Studio's managed browser profiles storage directory.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"dir":   propString("Absolute directory path"),
				"reset": propBool("Set true to restore OS standard default directory"),
			}),
		},
		{
			Name:        "studio_browser_launch_urls_set",
			Description: "Configure or reset the default http/https URLs opened when launching a browser profile (defaults to " + model.DefaultBrowserLaunchURL + ").",
			InputSchema: objectSchema(map[string]mcpProperty{
				"urls":  {Type: "array", Items: &mcpProperty{Type: "string"}, Description: "Ordered list of http/https URLs to open on launch (max 8)"},
				"reset": propBool("Set true to restore default " + model.DefaultBrowserLaunchURL),
			}),
		},
	}
}

func executeMCPBrowserTool(
	ctx context.Context,
	client *Client,
	name string,
	args map[string]json.RawMessage,
) (Envelope, bool) {
	do := func(method, path string, body map[string]json.RawMessage) (Envelope, bool) {
		return callMCPRoute(ctx, client, method, path, body), true
	}
	switch name {
	case "studio_browser_list":
		return do(http.MethodGet, pathBrowser, nil)
	case "studio_browser_profile_create":
		return do(http.MethodPost, pathBrowserProfileCreate, args)
	case "studio_browser_profile_update":
		return do(http.MethodPost, pathBrowserProfileUpdate, args)
	case "studio_browser_bind":
		return do(http.MethodPost, pathBrowserBind, args)
	case "studio_browser_default_set":
		return do(http.MethodPost, pathBrowserDefault, args)
	case "studio_browser_open":
		return do(http.MethodPost, pathBrowserOpen, args)
	case "studio_browser_close":
		return do(http.MethodPost, pathBrowserProfileClose, args)
	case "studio_browser_profile_clear_cache":
		return do(http.MethodPost, pathBrowserProfileClearCache, args)
	case "studio_browser_profile_delete":
		return do(http.MethodPost, pathBrowserProfileDelete, args)
	case "studio_browser_custom_add":
		return do(http.MethodPost, pathBrowserCustomAdd, args)
	case "studio_browser_custom_remove":
		return do(http.MethodPost, pathBrowserCustomRemove, args)
	case "studio_browser_root_set":
		return do(http.MethodPost, pathBrowserRoot, args)
	case "studio_browser_launch_urls_set":
		return do(http.MethodPost, pathBrowserLaunchURLs, args)
	default:
		return Envelope{}, false
	}
}
