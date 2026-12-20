package control

import (
	"context"
	"encoding/json"
	"net/http"
)

func mcpThemeToolDefinitions() []mcpToolSpec {
	return []mcpToolSpec{
		{
			Name:        "studio_theme_list",
			Description: "List active Studio theme config, curated built-in animated theme packs (source=preset), installed local theme packs, and read-only discovered Antigravity /theme plugins.",
			InputSchema: objectSchema(map[string]mcpProperty{}),
			Annotations: map[string]bool{"readOnlyHint": true, "idempotentHint": true},
		},
		{
			Name:        "studio_theme_validate",
			Description: "Validate a local theme directory or .agtheme archive against Studio & Antigravity /theme schema and security rules.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"path": propString("Absolute path to a theme directory or .agtheme/.zip archive"),
			}, "path"),
			Annotations: map[string]bool{"readOnlyHint": true},
		},
		{
			Name:        "studio_theme_install",
			Description: "Install a validated theme directory or .agtheme archive into Studio themes directory, optionally applying it immediately.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"path":  propString("Absolute path to a theme directory or .agtheme archive"),
				"apply": propBool("Apply the installed theme immediately (default false)"),
			}, "path"),
		},
		{
			Name:        "studio_theme_apply",
			Description: "Switch Studio theme mode, built-in palette, external theme pack, or wallpaper settings.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"theme_mode":           propString("system | light | dark"),
				"theme_palette":        propString("Built-in fallback palette: white | red | green | blue"),
				"source":               propString("builtin | preset | pack | antigravity_plugin"),
				"pack_id":              propString("Theme pack ID (curated preset ID or installed directory ID)"),
				"theme_label":          propString("Theme display label (auto-pairs dark/light variants sharing the same label)"),
				"theme_id":             propString("Explicit variant ID inside the pack"),
				"wallpaper_enabled":    propBool("Enable or hide theme wallpapers"),
				"wallpaper_opacity":    {Type: "number", Description: "Wallpaper opacity override between 0.05 and 1.0"},
				"discover_app_plugins": propBool("Enable or disable read-only discovery of ~/.gemini/config/plugins themes"),
			}),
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
			Description: "Copy a curated preset or installed Studio theme pack into ~/.gemini/config/plugins/<pack_id> so the user can also enable it in Antigravity App.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"source":  propString("Optional source: pack | preset (defaults to pack, auto-falls back to preset)"),
				"pack_id": propString("Curated preset or installed Studio theme pack ID"),
			}, "pack_id"),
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
	case "studio_theme_validate":
		return do(http.MethodPost, pathThemesValidate, args)
	case "studio_theme_install":
		return do(http.MethodPost, pathThemesInstall, args)
	case "studio_theme_apply":
		return do(http.MethodPost, pathThemesApply, args)
	case "studio_theme_pack":
		return do(http.MethodPost, pathThemesPack, args)
	case "studio_theme_export_app":
		return do(http.MethodPost, pathThemesExportApp, args)
	default:
		return Envelope{}, false
	}
}
