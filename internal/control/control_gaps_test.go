package control

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/zalando/go-keyring"
)

func TestControlVaultTrackingAndStandaloneCandidates(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockRestore)
	h := fixtureControls(t)
	book := service.DesktopPasswordBook(h.svc)
	if err := book.OpenLocal(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	standalone, err := book.Save(service.PasswordEntry{Email: "solo@example.invalid", Note: "secret-note"}, "secret-pass", "", false)
	if err != nil {
		t.Fatal(err)
	}
	book.Lock()

	// 1. 列表不暴露密码与备注明文
	listEnv := h.mcpResult(t, "studio_vault_tracking", `{"action":"list"}`)
	if !listEnv.OK {
		t.Fatalf("vault list failed: %s %s", listEnv.ErrorCode, listEnv.Error)
	}
	raw, _ := json.Marshal(listEnv)
	for _, secret := range []string{"secret-pass", "secret-note", "solo@example.invalid"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatalf("vault list leaked %q: %s", secret, raw)
		}
	}

	// 2. 更新独立条目的状态、冷静期和浏览器绑定
	startTs := time.Now().Unix()
	updEnv := h.mcpResult(t, "studio_vault_tracking", `{
		"action":"update",
		"target":"`+standalone.ID+`",
		"status":"养号中",
		"cooling_days":7,
		"cooling_start":`+jsonInt(startTs)+`,
		"profile":{"mode":"system_profile","browser_id":"chrome","profile_directory":"Profile 9"}
	}`)
	if !updEnv.OK {
		t.Fatalf("vault update failed: %s %s", updEnv.ErrorCode, updEnv.Error)
	}
	var upd vaultTrackingUpdateResponse
	if err := json.Unmarshal(updEnv.Data, &upd); err != nil {
		t.Fatal(err)
	}
	if !upd.Changed || !upd.Entry.IsStandalone || upd.Entry.Status != "养号中" || upd.Entry.CoolingDays != 7 || upd.Entry.Profile == nil || upd.Entry.Profile.ProfileDirectory != "Profile 9" {
		t.Fatalf("unexpected vault update result: %+v", upd)
	}

	// 3. 拒绝传入明文口令/密码字段
	if bad := h.mcpResult(t, "studio_vault_tracking", `{"action":"update","target":"`+standalone.ID+`","password":"leak"}`); bad.OK || bad.ErrorCode != "INVALID_ARGUMENTS" {
		t.Fatalf("expected INVALID_ARGUMENTS for secret field, got %+v", bad)
	}

	// 4. 独立密码本条目支持 proxy-candidates 增查
	addCand := h.cliResult(t, "browser", "proxy-candidates", "add", "--account", standalone.ID, "--proxy", "7901")
	rows := candidateResults(t, addCand)
	if len(rows) != 1 || rows[0].EntryID != standalone.ID || len(rows[0].Candidates) != 1 || rows[0].Candidates[0].Port != 7901 {
		t.Fatalf("standalone proxy-candidates add failed: %+v", rows)
	}

	// 5. CLI 清空状态与冷静期
	clearEnv := h.cliResult(t, "vault", "set", standalone.ID, "--clear-status", "--clear-cooling", "--clear-browser")
	if !clearEnv.OK {
		t.Fatalf("vault cli clear failed: %s %s", clearEnv.ErrorCode, clearEnv.Error)
	}
}

func TestControlDesktopPreferencesBYOKAndGuards(t *testing.T) {
	h := fixtureControls(t)

	// 1. DesktopPreferences 通过 MCP 与 CLI 读写
	prefEnv := h.mcpResult(t, "studio_settings", `{
		"desktop_preferences": {
			"refresh_batch_check_availability": true,
			"activity_list_mode": "timeline",
			"overview_list_mode": "timeline",
			"theme_preview_autoplay": true,
			"card_view": {"density": "compact", "quota_style": "bar", "show_diagnostics": true}
		}
	}`)
	if !prefEnv.OK {
		t.Fatalf("desktop preferences update failed: %s %s", prefEnv.ErrorCode, prefEnv.Error)
	}
	var st settingsSummary
	if err := json.Unmarshal(prefEnv.Data, &st); err != nil || st.DesktopPreferences == nil {
		t.Fatalf("settings summary missing desktop_preferences: %v", err)
	}
	if !st.DesktopPreferences.RefreshBatchCheckAvailability || st.DesktopPreferences.ActivityListMode != "timeline" ||
		st.DesktopPreferences.CardView.Density != "compact" || st.DesktopPreferences.CardView.QuotaStyle != "bar" ||
		!st.DesktopPreferences.CardView.ShowDiagnostics {
		t.Fatalf("unexpected desktop preferences: %+v", st.DesktopPreferences)
	}

	// 2. BYOK api_key_env（仅放行 STUDIO_BYOK_ 前缀）、auto_reasoning、clear_credentials_file
	t.Setenv("GITHUB_TOKEN", "ghp-must-not-be-readable-via-mcp")
	if rejected := h.mcpResult(t, "studio_byok_upsert", `{
		"name": "BlockedEnv",
		"protocol": "openai_responses",
		"base_url": "https://api.example.invalid/v1",
		"api_key_env": "GITHUB_TOKEN"
	}`); rejected.OK || !strings.Contains(rejected.Error, "STUDIO_BYOK_") {
		t.Fatalf("expected non-STUDIO_BYOK_ env var rejection, got: %+v", rejected)
	}
	t.Setenv("STUDIO_BYOK_OPENAI_KEY", "sk-test-secret-env-value")
	upEnv := h.mcpResult(t, "studio_byok_upsert", `{
		"name": "EnvOpenAI",
		"protocol": "openai_responses",
		"base_url": "https://api.example.invalid/v1",
		"api_key_env": "STUDIO_BYOK_OPENAI_KEY",
		"models": [{"id": "gpt-5.4", "reasoning": true, "auto_reasoning": "high"}]
	}`)
	if !upEnv.OK {
		t.Fatalf("byok upsert with api_key_env failed: %s %s", upEnv.ErrorCode, upEnv.Error)
	}
	var upRes model.ControlBYOKUpsertResult
	if err := json.Unmarshal(upEnv.Data, &upRes); err != nil || !upRes.Provider.HasAPIKey || len(upRes.Provider.Models) != 1 {
		t.Fatalf("unexpected upsert result: %+v (err=%v)", upRes, err)
	}
	if raw, _ := json.Marshal(upEnv); bytes.Contains(raw, []byte("sk-test-secret-env-value")) {
		t.Fatalf("api_key_env value leaked into response")
	}
	bindingID := upRes.Provider.Models[0].BindingID
	updModel := h.cliResult(t, "byok", "model", "update", bindingID, "--auto-reasoning", "medium")
	if !updModel.OK {
		t.Fatalf("byok model update auto-reasoning failed: %s %s", updModel.ErrorCode, updModel.Error)
	}
	clearCred := h.mcpResult(t, "studio_byok_upsert", `{"provider_id":"`+upRes.Provider.ID+`","clear_credentials_file":true}`)
	if !clearCred.OK {
		t.Fatalf("byok clear_credentials_file failed: %s %s", clearCred.ErrorCode, clearCred.Error)
	}

	// 3. 确认门禁：claim_reset / revoke / wake / claude_screen / browser close include_system / sync_assets
	for _, tc := range []struct {
		name string
		tool string
		args string
	}{
		{"claim_reset", "studio_account_maintenance", `{"action":"claim_reset","target":"a","reset_id":"r1"}`},
		{"revoke", "studio_account_maintenance", `{"action":"revoke","target":"a"}`},
		{"wake_quick", "studio_account_maintenance", `{"action":"wake_quick","target":"a"}`},
		{"wake_start", "studio_account_maintenance", `{"action":"wake_start"}`},
		{"claude_screen_start", "studio_account_maintenance", `{"action":"claude_screen_start"}`},
		{"claude_screen_apply", "studio_account_maintenance", `{"action":"claude_screen_apply"}`},
		{"browser_close_all_system", "studio_browser_close", `{"all":true,"include_system":true}`},
		{"browser_close_system_target", "studio_browser_close", `{"target":{"mode":"system_profile","browser_id":"chrome"}}`},
		{"sync_assets", "studio_system", `{"action":"sync_assets"}`},
	} {
		env := h.mcpResult(t, tc.tool, tc.args)
		if env.OK || env.ErrorCode != "CONFIRMATION_REQUIRED" {
			t.Fatalf("%s expected CONFIRMATION_REQUIRED, got ok=%v code=%s err=%s", tc.name, env.OK, env.ErrorCode, env.Error)
		}
	}

	// 4. 只读查询：wake_status / claude_screen_status
	for _, tc := range []struct {
		name string
		tool string
		args string
	}{
		{"wake_status", "studio_account_maintenance", `{"action":"wake_status"}`},
		{"claude_screen_status", "studio_account_maintenance", `{"action":"claude_screen_status"}`},
	} {
		if env := h.mcpResult(t, tc.tool, tc.args); !env.OK {
			t.Fatalf("%s failed: %s %s", tc.name, env.ErrorCode, env.Error)
		}
	}

	// 5. 主题增量编辑读取
	packDir := filepath.Join(h.paths.AntigravityPluginsDir(), "demo-edit-theme")
	if err := os.MkdirAll(filepath.Join(packDir, "themes"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packDir, "plugin.json"), []byte(`{"name":"demo-edit-theme","displayName":"Demo Edit","version":"1.0.0"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packDir, "themes", "dark.json"), []byte(`{"id":"demo-dark","label":"Demo Edit Dark","mode":"dark","seeds":{"background":"#111318","foreground":"#e6eaf2","primary":"#6366f1","primaryForeground":"#ffffff","codeForeground":"#cbd5e1"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	edEnv := h.mcpResult(t, "studio_theme_editable", `{"pack_id":"demo-edit-theme","source":"antigravity_plugin"}`)
	if !edEnv.OK {
		t.Fatalf("theme editable failed: %s %s", edEnv.ErrorCode, edEnv.Error)
	}
	var editable model.EditableThemePack
	if err := json.Unmarshal(edEnv.Data, &editable); err != nil || editable.PackID != "demo-edit-theme" || len(editable.Variants) != 1 || editable.Directory != "" {
		t.Fatalf("unexpected editable theme pack: %+v (err=%v)", editable, err)
	}
}

func TestControlActivityLogsRedacted(t *testing.T) {
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", t.TempDir())
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	actStore, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = actStore.Close() })

	email := "alice.secret@example.invalid"
	errMsg := "upstream-raw-secret-error"
	if _, err := actStore.DB().Exec(`INSERT INTO activity_logs
		(id, timestamp, method, path, status_code, duration_ms, model_id, client_source, host_account_email, routed_account_email, error_message)
		VALUES (?, ?, 'POST', '/v1/chat', 502, 420, 'gemini-3-pro', 'app', ?, ?, ?)`,
		"log-1", time.Now().UnixMilli(), email, email, errMsg); err != nil {
		t.Fatal(err)
	}

	svc := service.NewStudioService(cfgStore, nil, actStore, nil, nil, paths)
	t.Cleanup(func() { service.CloseStudioService(svc) })
	srv := NewServer(svc, paths.ControlStateFile(), paths.RootDir())
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Stop() })

	h := &testControlHarness{paths: paths, configStore: cfgStore, svc: svc, server: srv}
	env := h.mcpResult(t, "studio_system", `{"action":"activity_logs","time_range":"7d","page":1,"page_size":10,"facets":true}`)
	if !env.OK {
		t.Fatalf("activity_logs failed: %s %s", env.ErrorCode, env.Error)
	}
	raw, _ := json.Marshal(env)
	for _, secret := range []string{email, errMsg} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatalf("activity_logs leaked %q: %s", secret, raw)
		}
	}
	var resp activityLogsControlResponse
	if err := json.Unmarshal(env.Data, &resp); err != nil || resp.Total != 1 || len(resp.Items) != 1 || resp.Facets == nil {
		t.Fatalf("unexpected activity_logs response: %+v (err=%v)", resp, err)
	}
}

func jsonInt(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}
