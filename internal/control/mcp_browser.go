package control

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

func browserProfileSchemaProperties(forCreate bool) map[string]mcpProperty {
	props := map[string]mcpProperty{
		"name":                 propString("Display name"),
		"browser_id":           propString("Browser ID from studio_browser_list"),
		"proxy_mode":           propString("account | custom | global | system"),
		"custom_proxy":         {Type: "object", Description: "{protocol,host,port}"},
		"region":               propString("US/US-WEST/JP/SG/GB/DE/FR/NL/KR/TW/HK/CA/AU/IN/BR"),
		"timezone_mode":        propString("auto | system | custom"),
		"timezone":             propString("IANA timezone when timezone_mode=custom"),
		"language":             propString("Language tag, e.g. en-US"),
		"fingerprint_mode":     propString("isolated | off"),
		"fingerprint_seed":     propString("Fingerprint seed (blank auto-derives)"),
		"fingerprint_override": {Type: "object", Description: "{hardware_concurrency,device_memory,webgl_vendor,webgl_renderer,window_width,window_height}"},
		"extra_args":           propString("Extra CLI flags"),
		"note":                 propString("Note"),
		"bind_account":         propString("Account ID/email. Blank unbinds on update."),
	}
	if forCreate {
		props["directory_path"] = propString("Existing profile dir to mount without copying")
	} else {
		props["id"] = propString("Profile ID or bound account ID/email")
		props["reset_fingerprint_override"] = propBool("Reset overrides and seed")
		props["update_binding"] = propBool("Update or clear bound account")
	}
	return props
}

func browserTargetSchemaProperties(withTarget bool) map[string]mcpProperty {
	props := map[string]mcpProperty{
		"mode":              propString("system_default | managed_profile | system_profile | custom_browser"),
		"profile_id":        propString("For managed_profile"),
		"browser_id":        propString("For system_profile or custom_browser"),
		"profile_directory": propString("Directory (e.g. Profile 2), blank for default"),
	}
	if withTarget {
		props["target"] = propString("Studio account ID or email")
	}
	return props
}

func mcpBrowserToolDefinitions() []mcpToolSpec {
	defs := []mcpToolSpec{
		{
			Name:        "studio_browser_list",
			Description: "List browsers, profiles, effective proxy and fingerprint, bindings, launch URLs, root and local_proxy_hints.",
			InputSchema: objectSchema(map[string]mcpProperty{}),
			Annotations: map[string]bool{"readOnlyHint": true, "idempotentHint": true},
		},
		{
			Name:        "studio_browser_profile_create",
			Description: "Create an isolated profile or mount an existing directory without copying it.",
			InputSchema: objectSchema(browserProfileSchemaProperties(true), "name", "browser_id"),
		},
		{
			Name:        "studio_browser_profile_update",
			Description: "Patch only supplied fields of a managed or mounted profile. GPU presets include Apple M4 and RTX 4070.",
			InputSchema: objectSchema(browserProfileSchemaProperties(false), "id"),
		},
	}
	defs = append(defs, mcpToolSpec{
		Name:        "studio_browser_proxy_candidates_list",
		Description: "List saved local browser proxy alternatives per account.",
		InputSchema: objectSchema(candidateProperties(), "accounts"),
		Annotations: map[string]bool{"readOnlyHint": true, "idempotentHint": true},
	})
	props := candidateProperties()
	props["action"] = propString("add (deduplicated), update or delete")
	props["proxies"] = stringList("Local ports (HTTP 127.0.0.1) or loopback HTTP/SOCKS5 URLs without credentials. Max 64 per account.")
	props["from"] = propString("Update: replace this exact address with one proxy")
	props["confirm"] = propBool("User confirmation required for update/delete")
	defs = append(defs, mcpToolSpec{
		Name:        "studio_browser_proxy_candidates_manage",
		Description: "Change saved alternatives atomically for all targets. Active proxies stay unchanged.",
		InputSchema: objectSchema(props, "accounts", "action", "proxies"),
	})
	defs = append(defs, mcpBrowserActionToolDefinitions()...)
	return append(defs, mcpBrowserAdminToolDefinitions()...)
}

func mcpBrowserActionToolDefinitions() []mcpToolSpec {
	return []mcpToolSpec{
		{
			Name:        "studio_browser_bind",
			Description: "Bind an account to a browser profile. system_default unbinds.",
			InputSchema: objectSchema(browserTargetSchemaProperties(true), "target", "mode"),
		},
		{
			Name:        "studio_browser_default_set",
			Description: "Set default browser/profile. system_default restores OS default.",
			InputSchema: objectSchema(browserTargetSchemaProperties(false), "mode"),
		},
		{
			Name:        "studio_browser_open",
			Description: "Open tabs in one profile without a proxy preflight. Omit URLs to use configured launch URLs.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"url":             propString("Single HTTP(S) URL"),
				"urls":            {Type: "array", Items: &mcpProperty{Type: "string"}, Description: "Up to 8 HTTP(S) URLs in tab order"},
				"target":          propString("Optional Studio account ID or email"),
				"override_target": {Type: "object", Description: "BrowserLaunchTarget"},
			}),
		},
		{
			Name:        "studio_browser_close",
			Description: "Gracefully close one managed profile, an explicit browser target (system/custom requires confirm=true), or all profiles (include_system=true requires confirm=true).",
			InputSchema: objectSchema(map[string]mcpProperty{
				"profile_id":     propString("Managed profile ID or bound account ID/email"),
				"target":         {Type: "object", Description: "Optional BrowserLaunchTarget {mode, profile_id, browser_id, profile_directory}"},
				"all":            propBool("Close all running managed profiles (or all browser sessions when include_system=true)"),
				"include_system": propBool("When all=true, also close system/custom browser sessions (requires confirm=true)"),
				"confirm":        propBool("Required true when closing system/custom browsers or include_system=true"),
			}),
		},
		{
			Name:        "studio_browser_profile_clear_cache",
			Description: "Clear profile disk caches, preserving cookies and sign-ins.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"profile_id": propString("Profile ID or bound account ID/email"),
			}, "profile_id"),
		},
	}
}

func mcpBrowserAdminToolDefinitions() []mcpToolSpec {
	return []mcpToolSpec{
		{
			Name:        "studio_browser_profile_delete",
			Description: "Delete managed profile or detach external directory without deleting its files. Confirm first.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"profile_id": propString("Profile ID or bound account ID/email"),
				"confirm":    propBool("Required true after explicit user confirmation"),
			}, "profile_id", "confirm"),
			Annotations: map[string]bool{"destructiveHint": true},
		},
		{
			Name:        "studio_browser_custom_add",
			Description: "Register an undetected browser executable.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"name":            propString("Display name (e.g. Portable Chromium)"),
				"engine":          propString("chromium (default) | gecko | generic"),
				"executable_path": propString("Absolute path to browser executable or macOS .app bundle"),
				"extra_args":      propString("Optional default extra CLI flags"),
			}, "name", "executable_path"),
		},
		{
			Name:        "studio_browser_custom_remove",
			Description: "Unregister a custom browser.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"browser_id": propString("Custom browser ID from studio_browser_list"),
			}, "browser_id"),
		},
		{
			Name:        "studio_browser_root_set",
			Description: "Set/reset the managed profiles directory.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"dir":   propString("Absolute directory path"),
				"reset": propBool("Set true to restore OS standard default directory"),
			}),
		},
		{
			Name:        "studio_browser_launch_urls_set",
			Description: "Set/reset default profile launch URLs.",
			InputSchema: objectSchema(map[string]mcpProperty{
				"urls":  {Type: "array", Items: &mcpProperty{Type: "string"}, Description: "Up to 8 HTTP(S) URLs in tab order"},
				"reset": propBool("Set true to restore default " + model.DefaultBrowserLaunchURL),
			}),
		},
	}
}

func candidateProperties() map[string]mcpProperty {
	return map[string]mcpProperty{
		"accounts":          stringList("Studio account IDs, emails, or standalone vault entry IDs"),
		"book_password_env": propString("STUDIO_SYNC_ variable name only"),
	}
}
