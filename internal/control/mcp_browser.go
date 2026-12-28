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
			Description: "List browsers, scanned profiles, Studio managed/mounted profiles (effective proxy/timezone/fingerprint/email/running), account bindings, launch_urls, storage root, and local proxy hints.",
			InputSchema: objectSchema(map[string]mcpProperty{}),
			Annotations: map[string]bool{"readOnlyHint": true, "idempotentHint": true},
		},
		{
			Name:        "studio_browser_profile_create",
			Description: "Create an isolated browser profile or mount an existing local user-data-dir (zero copy). Supports proxy modes, deterministic fingerprint isolation, timezone/region alignment, language, extra flags, and immediate account binding.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"name":                 propString("Display name"),
				"browser_id":           propString("Browser ID from studio_browser_list (e.g. chrome, edge, brave)"),
				"proxy_mode":           propString("account (default) | custom | global | system"),
				"custom_proxy":         {Type: "object", Description: "For proxy_mode=custom: {protocol, host, port}"},
				"region":               propString("Region preset (US, US-WEST, JP, SG, GB, DE, FR, NL, KR, TW, HK, CA, AU, IN, BR) to align timezone, language & geolocation"),
				"timezone_mode":        propString("auto | system | custom"),
				"timezone":             propString("IANA timezone when timezone_mode=custom"),
				"language":             propString("Language tag, e.g. en-US"),
				"fingerprint_mode":     propString("isolated (default) | off"),
				"fingerprint_seed":     propString("Explicit fingerprint seed (blank auto-derives)"),
				"fingerprint_override": {Type: "object", Description: "{hardware_concurrency, device_memory, webgl_vendor, webgl_renderer (e.g. 'Apple M4'/'RTX 4070'), window_width, window_height}"},
				"extra_args":           propString("Extra CLI flags"),
				"directory_path":       propString("Existing profile dir to mount without copying"),
				"note":                 propString("Note"),
				"bind_account":         propString("Account ID or email to bind"),
			}, "name", "browser_id"),
		},
		{
			Name:        "studio_browser_profile_update",
			Description: "Update a managed/mounted browser profile by profile_id or bound account email/ID. Unspecified fields stay unchanged; fingerprint_override patches fields and accepts GPU presets like 'Apple M4' or 'RTX 4070'.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"id":                         propString("Managed profile ID or bound account email/ID"),
				"browser_id":                 propString("Local browser ID for restored profile with needs_browser=true"),
				"name":                       propString("Display name"),
				"proxy_mode":                 propString("account | custom | global | system"),
				"custom_proxy":               {Type: "object", Description: "Custom proxy {protocol, host, port}"},
				"region":                     propString("Region preset (US, US-WEST, JP, SG, GB, DE, FR, NL, KR, TW, HK, CA, AU, IN, BR)"),
				"timezone_mode":              propString("auto | system | custom"),
				"timezone":                   propString("IANA timezone"),
				"language":                   propString("Language tag (empty resets to system)"),
				"fingerprint_mode":           propString("isolated | off"),
				"fingerprint_seed":           propString("Fingerprint seed (empty auto-derives)"),
				"fingerprint_override":       {Type: "object", Description: "Partial hardware override ({} clears overrides)"},
				"reset_fingerprint_override": propBool("Reset fingerprint_override & seed to auto"),
				"extra_args":                 propString("Extra CLI flags"),
				"note":                       propString("Note"),
				"update_binding":             propBool("Update or clear bound account"),
				"bind_account":               propString("Account ID or email (empty unbinds)"),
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
