package control

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func mcpAssistanceTools() []mcpToolSpec {
	host := propString("Client: app, ide, vscode or cli")
	modelID := propString("Exact model ID. Look it up with studio_models_list first.")
	readOnly := map[string]bool{"readOnlyHint": true}
	return []mcpToolSpec{
		{Name: "studio_accounts_list", Description: "List local accounts, quota snapshots and current pool settings.", InputSchema: objectSchema(map[string]mcpProperty{}), Annotations: readOnly},
		{Name: "studio_hosts_list", Description: "Inspect client setup and conflicts. Use fresh only for an explicit rescan, which may check versions online.", InputSchema: objectSchema(map[string]mcpProperty{"fresh": propBool("Rescan installed clients")}), Annotations: readOnly},
		{Name: "studio_experiments_get", Description: "Read current host experiment overrides and their status before making changes.", InputSchema: objectSchema(map[string]mcpProperty{}), Annotations: readOnly},
		{Name: "studio_byok_list", Description: "List configured providers and bindings without credentials.", InputSchema: objectSchema(map[string]mcpProperty{}), Annotations: readOnly},
		{Name: "studio_host_clear_local_key", Description: "Clear a conflicting local Gemini key for Antigravity App only after explicit approval.", InputSchema: objectSchema(map[string]mcpProperty{"host": propString("app only"), "confirm": propBool("Confirm removing this local key")}, "host", "confirm"), Annotations: map[string]bool{"destructiveHint": true}},
		{Name: "studio_verify", Description: "Verify a completed primary chat and masked routing via local logs. Use since from the setup time to exclude earlier chats. No test message is sent.", InputSchema: objectSchema(map[string]mcpProperty{"host": host, "model": modelID, "since": propInt("Earliest request start, Unix milliseconds. Defaults to the last 24h.")}, "host"), Annotations: readOnly},
		{Name: "studio_session_projects", Description: "List available local projects before copying a conversation to App.", InputSchema: objectSchema(map[string]mcpProperty{}), Annotations: readOnly},
		{Name: "studio_session_handoff", Description: "Preview copying a session and attachments to CLI or shared App/IDE/VS Code history. Set confirm only after the user approves the destination.", InputSchema: objectSchema(map[string]mcpProperty{"id": propString("Source session UUID"), "to": propString("app or cli"), "project": propString("Exact destination project ID"), "confirm": propBool("Confirm this copy")}, "id", "to")},
		{Name: "studio_maintenance", Description: "Summarize local storage, sync and update state. Choose at most one option. preview_sync reads the configured target, check_update contacts upstream, open_update requires a cached release. Never installs or applies sync.", InputSchema: objectSchema(map[string]mcpProperty{"storage": propBool("Measure local session storage"), "preview_sync": propBool("Compare the configured sync target"), "check_update": propBool("Check for a newer version online"), "open_update": propBool("Show update details in Studio")})},
		{Name: "studio_failure", Description: "Explain one local failed request by ID, or the latest failure in the last 24h. No payloads. Start here for a specific error.", InputSchema: objectSchema(map[string]mcpProperty{
			"id": propString("Local failure reference from Studio"), "host": host, "model": modelID,
		}), Annotations: readOnly},
		{Name: "studio_models_list", Description: "Find models by display name or ID in local official and BYOK catalogs. Check whether Studio offers them. Client visibility still requires evidence.", InputSchema: objectSchema(map[string]mcpProperty{
			"query": propString("Model or provider name, alias or ID"),
		}), Annotations: readOnly},
		{Name: "studio_account_check", Description: "Inspect account and model evidence locally. Only sync authorization after confirming the same account with the user. Sync contacts the upstream and may refresh quota.", InputSchema: objectSchema(map[string]mcpProperty{
			"target": propString("Account ID or email"), "model": modelID, "sync_auth": propBool("Sync existing authorization for this account"), "confirm": propBool("Explicit approval for sync_auth"),
		}, "target")},
		{Name: "studio_settings_get", Description: "Read current model policies, compression, quota refresh and safe proxy settings before or after a change.", InputSchema: objectSchema(map[string]mcpProperty{}), Annotations: readOnly},
		{Name: "studio_hud_status", Description: "Check injection per client, sprite visibility, sizes, speed and theme support before tuning or requesting restarts.", InputSchema: objectSchema(map[string]mcpProperty{}), Annotations: readOnly},
		{Name: "studio_usage", Description: "Summarize local estimated cost, unpriced usage and latency. Do not present estimates as a bill.", InputSchema: objectSchema(map[string]mcpProperty{
			"days": propInt("1, 7 (default), or 30"), "host": host, "model": modelID,
		}), Annotations: readOnly},
		{Name: "studio_sessions_list", Description: "Find local conversations by title, workspace or ID. Do not infer deletion from incomplete sources.", InputSchema: objectSchema(map[string]mcpProperty{
			"query": propString("Title, project or ID"), "days": propInt("Optional number of recent days"), "host": host,
		}), Annotations: readOnly},
		{Name: "studio_session_set", Description: "Rename or set the pin state of one unambiguous session. Specify only one change.", InputSchema: objectSchema(map[string]mcpProperty{
			"id": propString("Exact ID from studio_sessions_list"), "title": propString("New title"), "pinned": propBool("Desired pin state"),
		}, "id")},
		{Name: "studio_issue_draft", Description: "Prepare a local GitHub preview from a failure ID or a reviewed title and body. Never submit or open it automatically.", InputSchema: objectSchema(map[string]mcpProperty{
			"id": propString("Local failure ID, not sent to GitHub"), "title": propString("Public title"), "body": propString("Public reproduction steps only, no logs or private text"), "repo": propString("studio (default) or themes"),
		}), Annotations: readOnly},
	}
}

func settingsSchema() mcpInputSchema {
	mode := propString("official_default | inherit | custom")
	modelID := propString("Model ID for custom mode")
	return objectSchema(map[string]mcpProperty{
		"language": propString("Studio display language (" + strings.Join(model.StudioLanguages(), ", ") + ")"), "title_model": propString("Title model, empty restores default"), "hud_optimize_model": propString("Optimizer model, empty restores default"),
		"subagent":     {Type: "object", Properties: map[string]mcpProperty{"mode": mode, "model_id": modelID, "role": propString("Change only research, coder, auditor, browser, image, self, or type:Name"), "remove": propBool("Remove only the named rule")}},
		"guardian":     {Type: "object", Properties: map[string]mcpProperty{"mode": mode, "model_id": modelID}},
		"host_path":    {Type: "object", Properties: map[string]mcpProperty{"host": propString("app, ide, vscode or cli"), "path": propString("Installation path"), "clear": propBool("Explicitly clear path")}, Required: []string{"host"}},
		"catalog_host": propString("auto, app, ide, extension or cli"), "catalog_account": propString("Account ID or email"), "clear_catalog_account": propBool("Follow host sign-in"),
	})
}

func assistanceURL(name string, args map[string]json.RawMessage) (string, error) {
	path := map[string]string{
		"studio_verify": pathVerify, "studio_session_projects": pathSessionProjects,
		"studio_failure": pathFailure, "studio_models_list": pathModelsList,
		"studio_settings_get": pathSettings, "studio_hud_status": pathHUD,
		"studio_usage": pathUsage, "studio_sessions_list": pathSessions,
		"studio_accounts_list": pathAccounts, "studio_hosts_list": pathHosts,
		"studio_experiments_get": pathExperiments, "studio_byok_list": pathBYOKProviders,
	}[name]
	values := url.Values{}
	for k, v := range args {
		var value string
		if name == "studio_hosts_list" && k == "fresh" {
			var fresh *bool
			if json.Unmarshal(v, &fresh) != nil || fresh == nil {
				return "", fmt.Errorf("fresh 应为 true 或 false")
			}
			value = strconv.FormatBool(*fresh)
		} else if k == "days" || k == "since" {
			var n int64
			if json.Unmarshal(v, &n) != nil || n < 1 {
				return "", fmt.Errorf("天数或起始时间需要正整数")
			}
			value = strconv.FormatInt(n, 10)
		} else if json.Unmarshal(v, &value) != nil || strings.TrimSpace(value) == "" {
			return "", fmt.Errorf("请检查筛选条件，不要传入空值")
		}
		values.Set(k, value)
	}
	if len(values) > 0 {
		path += "?" + values.Encode()
	}
	return path, nil
}
