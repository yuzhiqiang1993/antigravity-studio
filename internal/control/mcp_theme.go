package control

import (
	"context"
	"encoding/json"
	"net/http"
)

func mcpThemeToolDefinitions() []mcpToolSpec {
	return append(mcpThemeReadToolDefinitions(), mcpThemeWriteToolDefinitions()...)
}

func mcpThemeReadToolDefinitions() []mcpToolSpec {
	return []mcpToolSpec{
		{
			Name:        "studio_theme_list",
			Description: "List Studio appearance settings, active Antigravity host theme state, built-in Studio theme, and installed host/local theme packs (cover data stripped for compact context).",
			InputSchema: objectSchema(map[string]mcpProperty{}),
			Annotations: map[string]bool{"readOnlyHint": true, "idempotentHint": true},
		},
		{
			Name:        "studio_theme_community_list",
			Description: "Browse the public antigravity-themes community registry (with creator rankings, download counts, installed status, and available updates).",
			InputSchema: objectSchema(map[string]mcpProperty{
				"force": propBool("Bypass local 5-minute cache and fetch the latest registry index (default false)"),
			}),
			Annotations: map[string]bool{"readOnlyHint": true},
		},
		{
			Name:        "studio_theme_validate",
			Description: "Validate a local theme directory or .agtheme archive against Studio & Antigravity /theme schema and security rules.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"path": propString("Absolute path to a theme directory or .agtheme/.zip archive"),
			}, "path"),
			Annotations: map[string]bool{"readOnlyHint": true},
		},
	}
}

func mcpThemeWriteToolDefinitions() []mcpToolSpec {
	return []mcpToolSpec{
		{
			Name:        "studio_theme_community_install",
			Description: "Download, SHA-256 verify, and install (or update) a theme from the public antigravity-themes registry into Antigravity plugins, optionally activating it immediately.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"theme_id": propString("Community theme UID (e.g. yuzhiqiang1993/sakura-washi) or slug ID"),
				"activate": propBool("Activate as the live Antigravity host theme immediately after install (default false)"),
				"mode":     propString("Optional mode for dual light/dark themes when activate=true: light | dark"),
			}, "theme_id"),
		},
		{
			Name:        "studio_theme_activate_host",
			Description: "Immediately set an installed host theme plugin, built-in preset (e.g. antigravity-studio), or local pack as the active Antigravity host theme.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"pack_id": propString("Theme pack ID (e.g. antigravity-studio or installed plugin directory name)"),
				"source":  propString("Optional source: antigravity_plugin | preset | pack (auto-detected if omitted)"),
				"mode":    propString("Optional preferred mode for dual-mode themes: light | dark"),
			}, "pack_id"),
		},
		{
			Name:        "studio_theme_apply",
			Description: "Switch Studio's own UI theme mode (system | light | dark) and built-in palette (white | red | green | blue), or adjust external theme profile options.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"theme_mode":           propString("system | light | dark"),
				"theme_palette":        propString("Studio built-in palette: white | red | green | blue"),
				"source":               propString("builtin | preset | pack | antigravity_plugin"),
				"pack_id":              propString("Theme pack ID"),
				"theme_label":          propString("Theme display label"),
				"theme_id":             propString("Explicit variant ID inside the pack"),
				"wallpaper_enabled":    propBool("Enable or hide theme wallpapers"),
				"wallpaper_opacity":    {Type: "number", Description: "Wallpaper opacity override between 0.05 and 1.0"},
				"discover_app_plugins": propBool("Enable or disable discovery of ~/.gemini/config/plugins themes"),
			}),
		},
		{
			Name:        "studio_theme_save",
			Description: "Create or update a validated Antigravity host theme pack directly from structured JSON (manifest, color/syntax variants, and optional local or preset wallpapers).",
			InputSchema: objectSchema(map[string]mcpProperty{
				"pack_id":               propString("Lowercase kebab-case plugin directory ID (e.g. my-ocean-theme)"),
				"target":                propString("Target directory: antigravity_plugin (default) | pack"),
				"manifest":              {Type: "object", Description: "Plugin metadata (name, display_name, description, version, author_name, author_url, tags)"},
				"variants":              {Type: "array", Description: "One or more theme variants (id, label, mode: light|dark, seeds, syntax, wallpapers)", Items: &mcpProperty{Type: "object"}},
				"local_wallpaper_files": {Type: "object", AdditionalProperties: &mcpProperty{Type: "string"}, Description: "Optional map of relative wallpaper src to absolute local image file path"},
				"preset_wallpapers":     {Type: "object", AdditionalProperties: &mcpProperty{Type: "string"}, Description: "Optional map of relative wallpaper src to preset wallpaper key"},
				"apply":                 propBool("Activate as the current host theme after saving (default false)"),
				"active_theme_id":       propString("Optional variant ID to prefer when apply=true"),
			}, "pack_id", "variants"),
		},
		{
			Name:        "studio_theme_install",
			Description: "Install a validated local theme directory or .agtheme archive into Antigravity plugins (target=host) or Studio themes directory, optionally activating it.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"path":     propString("Absolute path to a theme directory or .agtheme archive"),
				"target":   propString("Install destination: host | studio (defaults to studio; forced to host when activate=true)"),
				"activate": propBool("Activate as the live Antigravity host theme immediately after installing (default false)"),
				"mode":     propString("Optional mode for dual light/dark themes when activate=true: light | dark"),
				"apply":    propBool("Apply inside Studio when target=studio (default false)"),
			}, "path"),
		},
		{
			Name:        "studio_theme_pack",
			Description: "Package a validated local theme directory into a single shareable .agtheme archive.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"dir":    propString("Absolute path to the source theme directory"),
				"output": propString("Optional destination .agtheme file path"),
			}, "dir"),
		},
		{
			Name:        "studio_theme_export_app",
			Description: "Copy a curated preset or installed Studio theme pack into ~/.gemini/config/plugins/<pack_id>.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"source":  propString("Optional source: pack | preset (defaults to pack, auto-falls back to preset)"),
				"pack_id": propString("Curated preset or installed Studio theme pack ID"),
			}, "pack_id"),
		},
		{
			Name:        "studio_theme_uninstall",
			Description: "Safely uninstall a pure theme plugin from Antigravity plugins (rejects plugins with skills/MCP/hooks) or a local Studio pack. Requires confirm=true after user confirmation.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"pack_id": propString("Theme pack ID to uninstall"),
				"target":  propString("Optional target: host | studio (auto-detected if omitted)"),
				"confirm": propBool("Required true after explicit user confirmation"),
			}, "pack_id", "confirm"),
			Annotations: map[string]bool{"destructiveHint": true},
		},
	}
}

func executeMCPThemeTool(
	ctx context.Context,
	client *Client,
	name string,
	args map[string]json.RawMessage,
) (Envelope, bool) {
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
	case "studio_theme_list":
		return do(http.MethodGet, pathThemes, nil)
	case "studio_theme_community_list":
		endpoint := pathThemesCommunity
		var force bool
		if json.Unmarshal(args["force"], &force) == nil && force {
			endpoint += "?force=1"
		}
		return do(http.MethodGet, endpoint, nil)
	case "studio_theme_community_install":
		return do(http.MethodPost, pathThemesCommunityInstall, args)
	case "studio_theme_activate_host":
		return do(http.MethodPost, pathThemesActivate, args)
	case "studio_theme_apply":
		return do(http.MethodPost, pathThemesApply, args)
	case "studio_theme_save":
		return do(http.MethodPost, pathThemesSave, args)
	case "studio_theme_validate":
		return do(http.MethodPost, pathThemesValidate, args)
	case "studio_theme_install":
		return do(http.MethodPost, pathThemesInstall, args)
	case "studio_theme_pack":
		return do(http.MethodPost, pathThemesPack, args)
	case "studio_theme_export_app":
		return do(http.MethodPost, pathThemesExportApp, args)
	case "studio_theme_uninstall":
		return do(http.MethodPost, pathThemesUninstall, args)
	default:
		return Envelope{}, false
	}
}
