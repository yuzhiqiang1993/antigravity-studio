package control

func mcpThemeToolDefinitions() []mcpToolSpec {
	return append(mcpThemeReadToolDefinitions(), mcpThemeWriteToolDefinitions()...)
}

func mcpThemeReadToolDefinitions() []mcpToolSpec {
	return []mcpToolSpec{
		{
			Name:        "studio_theme_list",
			Description: "List Studio appearance, host active theme, and installed themes.",
			InputSchema: objectSchema(map[string]mcpProperty{}),
			Annotations: map[string]bool{"readOnlyHint": true, "idempotentHint": true},
		},
		{
			Name:        "studio_theme_editable",
			Description: "Read structured manifest/variants of a theme pack for incremental edits.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"pack_id": propString("Pack or plugin ID"),
				"source":  propString("antigravity_plugin|pack|preset"),
			}, "pack_id"),
			Annotations: map[string]bool{"readOnlyHint": true, "idempotentHint": true},
		},
		{
			Name:        "studio_theme_community_list",
			Description: "Browse public antigravity-themes community catalog.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"force": propBool("Bypass 5m cache"),
			}),
			Annotations: map[string]bool{"readOnlyHint": true},
		},
		{
			Name:        "studio_theme_validate",
			Description: "Validate local theme directory or .agtheme archive.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"path": propString("Absolute dir or .agtheme path"),
			}, "path"),
			Annotations: map[string]bool{"readOnlyHint": true},
		},
	}
}

func mcpThemeWriteToolDefinitions() []mcpToolSpec {
	return []mcpToolSpec{
		{
			Name:        "studio_theme_community_install",
			Description: "Install/update a verified theme from antigravity-themes, optionally activating it.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"theme_id": propString("Community theme UID or ID"),
				"activate": propBool("Activate immediately"),
				"mode":     propString("light|dark"),
			}, "theme_id"),
		},
		{
			Name:        "studio_theme_activate_host",
			Description: "Set an installed theme as active Antigravity host theme.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"pack_id": propString("Pack or plugin ID"),
				"source":  propString("antigravity_plugin|pack"),
				"mode":    propString("light|dark"),
			}, "pack_id"),
		},
		{
			Name:        "studio_theme_apply",
			Description: "Update Studio UI mode, palette, or theme profile options.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"theme_mode":           propString("system|light|dark"),
				"theme_palette":        propString("white|red|green|blue"),
				"source":               propString("builtin|pack|antigravity_plugin"),
				"pack_id":              propString("Pack ID"),
				"theme_label":          propString("Theme label"),
				"theme_id":             propString("Variant ID"),
				"wallpaper_enabled":    propBool("Show wallpapers"),
				"wallpaper_opacity":    {Type: "number", Description: "0.05-1.0"},
				"discover_app_plugins": propBool("Discover ~/.gemini/config/plugins themes"),
			}),
		},
		{
			Name:        "studio_theme_save",
			Description: "Save structured theme draft JSON (supports source_pack_id/source_type for incremental edits).",
			InputSchema: objectSchema(map[string]mcpProperty{
				"pack_id":               propString("kebab-case pack ID"),
				"target":                propString("antigravity_plugin|pack"),
				"source_pack_id":        propString("Preserve untouched assets from pack ID"),
				"source_type":           propString("antigravity_plugin|pack|preset"),
				"manifest":              {Type: "object", Description: "Plugin manifest"},
				"variants":              {Type: "array", Description: "Theme variants", Items: &mcpProperty{Type: "object"}},
				"local_wallpaper_files": {Type: "object", AdditionalProperties: &mcpProperty{Type: "string"}, Description: "relSrc -> abs file path"},
				"preset_wallpapers":     {Type: "object", AdditionalProperties: &mcpProperty{Type: "string"}, Description: "Deprecated"},
				"apply":                 propBool("Activate after save"),
				"active_theme_id":       propString("Preferred variant ID"),
			}, "pack_id", "variants"),
		},
		{
			Name:        "studio_theme_install",
			Description: "Install local theme dir or .agtheme to host or studio.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"path":     propString("Absolute path"),
				"target":   propString("host|studio"),
				"activate": propBool("Activate host theme"),
				"mode":     propString("light|dark"),
				"apply":    propBool("Apply in Studio"),
			}, "path"),
		},
		{
			Name:        "studio_theme_pack",
			Description: "Pack theme directory into .agtheme.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"dir":    propString("Source dir"),
				"output": propString("Optional output .agtheme path"),
			}, "dir"),
		},
		{
			Name:        "studio_theme_export_app",
			Description: "Export Studio theme pack to Antigravity plugins dir.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"source":  propString("pack"),
				"pack_id": propString("Pack ID"),
			}, "pack_id"),
		},
		{
			Name:        "studio_theme_uninstall",
			Description: "Uninstall pure theme plugin or Studio pack (confirm=true).",
			InputSchema: objectSchema(map[string]mcpProperty{
				"pack_id": propString("Pack ID"),
				"target":  propString("host|studio"),
				"confirm": propBool("Confirm uninstall"),
			}, "pack_id", "confirm"),
			Annotations: map[string]bool{"destructiveHint": true},
		},
	}
}
