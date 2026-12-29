package control

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func runTestCLI(t *testing.T, h *testControlHarness, args ...string) (int, Envelope) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := RunCLI(
		append(args, "--json"),
		&stdout,
		&stderr,
		strings.NewReader(""),
		WithStatePath(h.paths.ControlStateFile()),
		WithAutoStart(false),
	)
	var env Envelope
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("decode envelope for %v: %v (stdout=%s stderr=%s)", args, err, stdout.String(), stderr.String())
	}
	return code, env
}

func TestExtendedGeneralSettingsTraySidebarAndHUD(t *testing.T) {
	h := newTestControlHarness(t)

	code, env := runTestCLI(t, h,
		"settings",
		"--language", "en-US",
		"--reduce-motion=true",
		"--notifications=false",
		"--auto-check-update=false",
		"--auto-download-update=true",
		"--developer-mode=true",
		"--session-refresh", "45",
		"--activity-auto-scroll=false",
		"--collect-non-chat=true",
		"--activity-persistence=true",
		"--activity-retention", "21",
		"--community-share=false",
		"--host-proxy-env=false",
		"--tray-icon-only=true",
		"--tray-style", "compact",
		"--tray-sessions=false",
		"--tray-duration=true",
		"--tray-tps=false",
		"--tray-model=false",
		"--sidebar-order", "overview,models,accounts",
		"--pin-account-manager=true",
		"--host", "app",
		"--host-launch-args", "--disable-gpu",
	)
	if code != 0 || !env.OK {
		t.Fatalf("settings update failed: code=%d env=%+v", code, env)
	}

	code, getEnv := runTestCLI(t, h, "settings", "get")
	if code != 0 || !getEnv.OK {
		t.Fatalf("settings get failed: code=%d env=%+v", code, getEnv)
	}
	cfg := h.configStore.Get()
	if cfg.Language != "en-US" || !cfg.ReduceMotion || cfg.DesktopNotificationsEnabled || cfg.AutoCheckUpdate || !cfg.IsAutoDownloadUpdateEnabled() || !cfg.DeveloperMode {
		t.Fatalf("unexpected general settings: %+v", cfg)
	}
	if cfg.SessionAutoRefreshSeconds != 45 || cfg.ActivityAutoScroll || !cfg.CollectNonChatLogs || !cfg.ActivityPersistenceEnabled || cfg.ActivityRetentionDays != 21 || cfg.IsCommunityQuotaBenchmarkShareEnabled() {
		t.Fatalf("unexpected activity/session settings: %+v", cfg)
	}
	if !cfg.TrayConfig.ShowOnlyIcon || cfg.TrayConfig.Style != model.TrayTitleStyleCompact || cfg.TrayConfig.ShowActiveSessions || !cfg.TrayConfig.ShowAvgDuration || cfg.TrayConfig.ShowTPS || cfg.TrayConfig.ShowLatestModel {
		t.Fatalf("unexpected tray settings: %+v", cfg.TrayConfig)
	}
	if cfg.IsHostLaunchProxyEnvEnabled() || cfg.CustomHostLaunchArgs[model.HostTypeApp] != "--disable-gpu" {
		t.Fatalf("unexpected host launch settings: proxy=%v args=%+v", cfg.IsHostLaunchProxyEnvEnabled(), cfg.CustomHostLaunchArgs)
	}
	var gotSettings struct {
		PasswordBookPinned bool     `json:"password_book_pinned"`
		SidebarOrder       []string `json:"sidebar_order"`
	}
	if err := json.Unmarshal(getEnv.Data, &gotSettings); err != nil {
		t.Fatalf("decode settings get: %v", err)
	}
	if !gotSettings.PasswordBookPinned || len(gotSettings.SidebarOrder) < 3 || gotSettings.SidebarOrder[0] != "overview" || gotSettings.SidebarOrder[1] != "models" {
		t.Fatalf("settings get missing desktop sidebar preferences: %+v", gotSettings)
	}

	const hudModelID = "gemini-2.5-flash"
	if err := h.accountStore.SaveQuotaSnapshot("acc_hud_opt", model.AccountQuotaSnapshot{
		AccountID: "acc_hud_opt",
		Models: []model.ModelQuotaInfo{
			{ID: hudModelID, DisplayName: "Gemini 2.5 Flash", RemainingFraction: 0.8, Percentage: 80},
		},
	}); err != nil {
		t.Fatalf("seed hud quota: %v", err)
	}

	code, env = runTestCLI(t, h,
		"hud", "tune",
		"--optimize-model", hudModelID,
		"--optimize-prompt", "Keep it concise",
		"--optimize-shortcut", "Mod+Shift+KeyP",
		"--optimize-workspace=true",
		"--optimize-rules=false",
		"--optimize-history=true",
		"--prediction=true",
		"--prediction-model", hudModelID,
		"--pool-quota=true",
		"--sidebar-enabled=true",
		"--sidebar-family", "both",
		"--sidebar-window", "weekly",
		"--sidebar-account=true",
	)
	if code != 0 || !env.OK {
		t.Fatalf("hud tune failed: code=%d env=%+v", code, env)
	}
	hud := h.configStore.Get().ComposerHUD
	if hud.OptimizeModel != hudModelID || hud.OptimizeCustomPrompt != "Keep it concise" || hud.OptimizeShortcut != "Mod+Shift+KeyP" {
		t.Fatalf("unexpected optimizer config: %+v", hud)
	}
	if hud.DisablePromptPrediction || hud.PredictionModel != hudModelID || hud.PoolSidebar == nil || hud.PoolSidebar.PoolFamily != "both" || hud.PoolSidebar.PoolWindow != "weekly" {
		t.Fatalf("unexpected prediction/sidebar config: %+v", hud)
	}
}

func TestExtendedExperimentsCatalogAndInvertedItems(t *testing.T) {
	h := newTestControlHarness(t)

	code, env := runTestCLI(t, h, "experiments", "get")
	if code != 0 || !env.OK {
		t.Fatalf("experiments get failed: code=%d env=%+v", code, env)
	}
	var got experimentsResponse
	if err := json.Unmarshal(env.Data, &got); err != nil {
		t.Fatalf("decode experiments response: %v", err)
	}
	if len(got.Catalog) != 28 {
		t.Fatalf("expected 28 built-in experiment catalog items, got %d", len(got.Catalog))
	}

	// hide_upgrade_prompts 是反向标志，native_memory 是多 flag 联动项
	code, env = runTestCLI(t, h, "experiments", "set", "--enable", "--item", "hide_upgrade_prompts=true", "--item", "native_memory=true")
	if code != 0 || !env.OK {
		t.Fatalf("experiments set items failed: code=%d env=%+v", code, env)
	}
	ov := h.configStore.Get().HostExperiments.Overrides
	if val, ok := ov["enable-model-selector-upgrade-prompts"]; !ok || val {
		t.Fatalf("expected inverted flag false for hide_upgrade_prompts, got ok=%v val=%v", ok, val)
	}
	if !ov["enable-native-memory"] || !ov["enable-native-memory-consolidation"] {
		t.Fatalf("expected linked native_memory flags enabled, got %+v", ov)
	}

	code, env = runTestCLI(t, h, "experiments", "set", "--disable-all")
	if code != 0 || !env.OK {
		t.Fatalf("experiments disable-all failed: code=%d env=%+v", code, env)
	}
	if h.configStore.Get().HostExperiments.Enabled || len(h.configStore.Get().HostExperiments.Overrides) != 0 {
		t.Fatalf("expected experiments cleared, got %+v", h.configStore.Get().HostExperiments)
	}
}

func TestExtendedAccountsTagsBYOKModelCompressionAndPricing(t *testing.T) {
	h := newTestControlHarness(t)
	if err := h.accountStore.SaveAccount(model.AccountInfo{
		ID:      "acc_ext_1",
		Profile: model.AccountProfile{Email: "ext@example.com", Name: "Ext"},
		Tokens:  model.OAuthTokens{AccessToken: "ya29.test-ext-access", RefreshToken: "1//test-ext-refresh"},
		Status:  model.AccountStatusActive,
	}); err != nil {
		t.Fatalf("seed account: %v", err)
	}

	// 1. 账号全局标签与禁用状态
	if code, env := runTestCLI(t, h, "account", "tags", "create", "team-a"); code != 0 || !env.OK {
		t.Fatalf("create tag failed: code=%d env=%+v", code, env)
	}
	if code, env := runTestCLI(t, h, "account", "tags", "rename", "team-a", "team-b"); code != 0 || !env.OK {
		t.Fatalf("rename tag failed: code=%d env=%+v", code, env)
	}
	if code, env := runTestCLI(t, h, "account", "tags", "delete", "team-b"); code == 0 || env.ErrorCode != "CONFIRMATION_REQUIRED" {
		t.Fatalf("expected tag delete confirmation guard, got code=%d env=%+v", code, env)
	}
	if code, env := runTestCLI(t, h, "account", "tags", "delete", "team-b", "--confirm"); code != 0 || !env.OK {
		t.Fatalf("delete tag failed: code=%d env=%+v", code, env)
	}
	if code, env := runTestCLI(t, h, "account", "meta", "ext@example.com", "--disable"); code != 0 || !env.OK {
		t.Fatalf("disable account failed: code=%d env=%+v", code, env)
	}
	if acc, err := h.accountStore.GetAccount(context.Background(), "acc_ext_1"); err != nil || !acc.Disabled {
		t.Fatalf("expected account disabled, err=%v acc=%+v", err, acc)
	}
	if code, env := runTestCLI(t, h, "account", "clean-invalid"); code != 0 || !env.OK {
		t.Fatalf("clean-invalid preview failed: code=%d env=%+v", code, env)
	}

	// 2. BYOK 服务商连接参数 + 单模型精细更新 + 删除守卫
	upsertRes, err := service.QuickUpsertBYOKProvider(h.svc, model.ControlBYOKUpsertRequest{
		ProviderID: "p_ext",
		Name:       "Ext Provider",
		Protocol:   model.ProtocolOpenAIChatCompletions,
		BaseURL:    "https://api.example.invalid/v1",
		Models:     []model.ControlBYOKModelInput{{ID: "demo-reasoner", DisplayName: "Demo"}},
	})
	if err != nil || len(upsertRes.Provider.Models) != 1 {
		t.Fatalf("seed byok: err=%v res=%+v", err, upsertRes)
	}
	bindingID := upsertRes.Provider.Models[0].BindingID
	code, env := runTestCLI(t, h,
		"byok", "model", "update", bindingID,
		"--name", "Demo Pro",
		"--vendor", "DemoCorp",
		"--context-window", "200000",
		"--output-limit", "16384",
		"--tools=true",
		"--vision=true",
		"--reasoning=true",
		"--reasoning-levels", "low,medium,high",
	)
	if code != 0 || !env.OK {
		t.Fatalf("byok model update failed: code=%d env=%+v", code, env)
	}
	updated := h.configStore.Get().ProviderModelBindings[0]
	if !slices.Equal(updated.Capabilities.InputModalities, []string{"text", "image"}) {
		t.Fatalf("turning on vision lost text input: %v", updated.Capabilities.InputModalities)
	}
	if updated.DisplayName != "Demo Pro" || updated.ProviderVendor != "DemoCorp" || updated.TokenLimits.ContextWindow == nil || *updated.TokenLimits.ContextWindow != 200000 {
		t.Fatalf("unexpected updated binding: %+v", updated)
	}
	// BYOK 绑定清空默认压缩策略后，仍可通过控制面按 max-limit/threshold 重建完整策略
	if code, env := runTestCLI(t, h, "models", "compression", "--target-type", "provider_model_binding", "--target-id", bindingID, "--clear"); code != 0 || !env.OK {
		t.Fatalf("byok compression clear failed: code=%d env=%+v", code, env)
	}
	if code, env := runTestCLI(t, h, "models", "compression", "--target-type", "provider_model_binding", "--target-id", bindingID, "--max-limit", "160000", "--threshold", "110000"); code != 0 || !env.OK {
		t.Fatalf("byok compression recreate failed: code=%d env=%+v", code, env)
	}
	var byokPol *model.ModelCompressionPolicy
	for i := range h.configStore.Get().CompressionPolicyAssignments {
		a := h.configStore.Get().CompressionPolicyAssignments[i]
		if a.TargetType == model.CompressionTargetProviderBinding && a.TargetID == bindingID {
			byokPol = &a.Policy
			break
		}
	}
	if byokPol == nil || byokPol.MaxTokenLimit != 160000 || byokPol.TokenThreshold != 110000 || byokPol.MaxOverheadRatio != "0.30" || !byokPol.IncludeConversationLog {
		t.Fatalf("unexpected recreated byok compression policy: %+v", byokPol)
	}
	if code, env := runTestCLI(t, h, "byok", "model", "remove", bindingID); code == 0 || env.ErrorCode != "CONFIRMATION_REQUIRED" {
		t.Fatalf("expected byok model remove confirmation guard, got code=%d env=%+v", code, env)
	}
	if code, env := runTestCLI(t, h, "byok", "model", "remove", bindingID, "--confirm"); code != 0 || !env.OK || len(h.configStore.Get().ProviderModelBindings) != 0 {
		t.Fatalf("byok model remove failed: code=%d env=%+v", code, env)
	}

	// 3. 官方模型首次创建压缩策略 + 清除
	code, env = runTestCLI(t, h, "models", "compression", "--target-type", "official_catalog_model", "--target-id", "gemini-3-pro", "--max-limit", "500000", "--threshold", "350000")
	if code != 0 || !env.OK {
		t.Fatalf("official compression create failed: code=%d env=%+v", code, env)
	}
	if len(h.configStore.Get().CompressionPolicyAssignments) != 1 || h.configStore.Get().CompressionPolicyAssignments[0].Policy.TokenThreshold != 350000 {
		t.Fatalf("unexpected compression policy: %+v", h.configStore.Get().CompressionPolicyAssignments)
	}
	if code, env := runTestCLI(t, h, "models", "compression", "--target-type", "official_catalog_model", "--target-id", "gemini-3-pro", "--clear"); code != 0 || !env.OK {
		t.Fatalf("official compression clear failed: code=%d env=%+v", code, env)
	}

	// 4. 自定义计价覆盖
	if code, env := runTestCLI(t, h, "pricing", "set", "demo/custom-model", "--mode", "custom", "--input", "2.5", "--output", "10"); code != 0 || !env.OK {
		t.Fatalf("pricing set failed: code=%d env=%+v", code, env)
	}
	if ov, ok := h.configStore.Get().PricingOverrides["demo/custom-model"]; !ok || ov.Mode != "custom" || ov.Input == nil || *ov.Input != 2.5 {
		t.Fatalf("unexpected pricing override: %+v", h.configStore.Get().PricingOverrides)
	}
	if code, env := runTestCLI(t, h, "pricing", "clear", "demo/custom-model"); code != 0 || !env.OK {
		t.Fatalf("pricing clear failed: code=%d env=%+v", code, env)
	}
}

func TestExtendedSyncSecurityConfirmGuardsAndMCPTools(t *testing.T) {
	h := newTestControlHarness(t)
	if err := os.WriteFile(h.paths.PricingCatalogFile(), []byte(`{"google/gemini-2.5-pro":{"input":1.25,"output":10}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. 高风险操作确认守卫全检查
	for _, blocked := range [][]string{
		{"network", "gateway-port", "8329"},
		{"host", "migrate-env"},
		{"session", "delete", "sess_1"},
		{"session", "move", "sess_1", "--workspace", t.TempDir()},
		{"activity", "clear"},
		{"sync", "run"},
	} {
		code, env := runTestCLI(t, h, blocked...)
		if code == 0 || env.OK || env.ErrorCode != "CONFIRMATION_REQUIRED" {
			t.Fatalf("expected CONFIRMATION_REQUIRED for %v, got code=%d env=%+v", blocked, code, env)
		}
	}

	// 2. 同步范围更新与本地加密目标配置
	if code, env := runTestCLI(t, h, "sync", "scope", "--accounts=true", "--byok=false", "--proxy=true", "--browser=false"); code != 0 || !env.OK {
		t.Fatalf("sync scope failed: code=%d env=%+v", code, env)
	}
	syncDir := t.TempDir()
	const syncPass = "super-secret-sync-pass-9981"
	t.Setenv("STUDIO_SYNC_TEST_PASS", syncPass)
	code, env := runTestCLI(t, h, "sync", "target", "--backend", "local", "--local-path", syncDir, "--passphrase-env", "STUDIO_SYNC_TEST_PASS", "--test")
	if code != 0 || !env.OK {
		t.Fatalf("sync target failed: code=%d env=%+v", code, env)
	}
	if strings.Contains(string(env.Data), syncPass) {
		t.Fatalf("sync target response leaked passphrase")
	}

	// 3. MCP 校验：tools/list < 64 KiB、包含全部 12 个扩展工具、环境变量前缀守卫生效
	client := NewClient(WithStatePath(h.paths.ControlStateFile()), WithAutoStart(false))
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"studio_sync","arguments":{"action":"target","backend":"local","local_path":"/tmp","passphrase_env":"HOME"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"studio_system","arguments":{"action":"perf"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"studio_pricing","arguments":{"action":"list","query":"gemini"}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := ServeMCPStdio(context.Background(), client, strings.NewReader(input), &out); err != nil && err != io.EOF {
		t.Fatalf("serve mcp stdio: %v", err)
	}
	var lines []string
	sc := bufio.NewScanner(&out)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("mcp output exceeded default 64KiB scanner buffer: %v", err)
	}
	if len(lines) != 5 {
		t.Fatalf("expected 5 JSON-RPC lines, got %d", len(lines))
	}
	if !strings.Contains(lines[0], "https://github.com/yuzhiqiang1993/antigravity-studio") || !strings.Contains(lines[0], "https://github.com/yuzhiqiang1993/antigravity-themes") {
		t.Fatalf("initialize instructions should include both studio and themes repo guidance: %s", lines[0])
	}
	var listResp struct {
		Result struct {
			Tools []mcpToolSpec `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &listResp); err != nil {
		t.Fatalf("decode tools/list: %v", err)
	}
	registered := make(map[string]bool, len(listResp.Result.Tools))
	for _, tool := range listResp.Result.Tools {
		registered[tool.Name] = true
	}
	for _, want := range []string{
		"studio_account_maintenance", "studio_host_launch", "studio_models_sync", "studio_byok_model",
		"studio_pricing", "studio_network", "studio_sync", "studio_usage_insights",
		"studio_session_manage", "studio_announcements_list", "studio_update", "studio_system",
	} {
		if !registered[want] {
			t.Fatalf("expected MCP tool %s to be registered", want)
		}
	}
	// 非 STUDIO_SYNC_* 环境变量名必须拦截
	if !strings.Contains(lines[2], "STUDIO_SYNC_") || !strings.Contains(lines[2], `"isError":true`) {
		t.Fatalf("expected STUDIO_SYNC_ env prefix rejection, got %s", lines[2])
	}
	// studio_system perf 与 studio_pricing list 应成功返回
	if strings.Contains(lines[3], `"isError":true`) || !strings.Contains(lines[3], "num_goroutine") {
		t.Fatalf("unexpected studio_system perf response: %s", lines[3])
	}
	if strings.Contains(lines[4], `"isError":true`) || !strings.Contains(lines[4], "catalog") {
		t.Fatalf("unexpected studio_pricing list response: %s", lines[4])
	}
}

func TestExtendedUpdateChangelogCLIAndMCP(t *testing.T) {
	model.RegisterEmbeddedChangelog(`# 更新日志

## [` + model.AppVersion + `]

### 🇨🇳 中文
- 新增 AI 控制面版本变更查询入口。

### 🌐 English
- Added AI control plane changelog query entry.

## [1.27.1]

### 🇨🇳 中文
- 增强 Composer HUD 提示词优化。

### 🌐 English
- Enhanced Composer HUD prompt optimization.
`)
	h := newTestControlHarness(t)

	// 1. 默认查当前/最新版本（跟随配置语言，同时验证显式 --lang zh）
	code, env := runTestCLI(t, h, "update", "changelog")
	if code != 0 || !env.OK {
		t.Fatalf("update changelog failed: code=%d env=%+v", code, env)
	}
	var entry model.ReleaseChangelogEntry
	if err := json.Unmarshal(env.Data, &entry); err != nil {
		t.Fatalf("decode changelog entry: %v", err)
	}
	wantNote := "Added AI control plane changelog query entry."
	if model.IsChineseLanguage(h.configStore.Get().Language) {
		wantNote = "版本变更查询入口"
	}
	if entry.Version != model.AppVersion || entry.PreviousVersion != "1.27.1" || !strings.Contains(entry.Notes, wantNote) || !strings.Contains(entry.CompareURL, "/compare/v1.27.1...v"+model.AppVersion) {
		t.Fatalf("unexpected current changelog entry: %+v", entry)
	}

	// 2. 查指定历史版本 + 英文段落
	code, env = runTestCLI(t, h, "update", "changelog", "v1.27.1", "--lang", "en")
	if code != 0 || !env.OK {
		t.Fatalf("update changelog v1.27.1 failed: code=%d env=%+v", code, env)
	}
	if !strings.Contains(string(env.Data), "Enhanced Composer HUD prompt optimization") || strings.Contains(string(env.Data), "增强 Composer HUD") {
		t.Fatalf("unexpected en changelog output: %s", string(env.Data))
	}

	// 3. 列出版本清单
	code, env = runTestCLI(t, h, "update", "changelog", "--list", "--limit", "2")
	if code != 0 || !env.OK {
		t.Fatalf("update changelog --list failed: code=%d env=%+v", code, env)
	}
	var list model.ReleaseChangelogListResult
	if err := json.Unmarshal(env.Data, &list); err != nil {
		t.Fatalf("decode changelog list: %v", err)
	}
	if len(list.Versions) != 2 || list.Versions[0].Version != model.AppVersion || list.Versions[1].Version != "1.27.1" {
		t.Fatalf("unexpected changelog list: %+v", list)
	}

	// 4. 非法版本号必须被拒绝
	if code, env = runTestCLI(t, h, "update", "changelog", "../../etc/passwd"); code == 0 || env.ErrorCode != "INVALID_VERSION" {
		t.Fatalf("expected INVALID_VERSION guard, got code=%d env=%+v", code, env)
	}

	// 5. MCP studio_update action=changelog
	client := NewClient(WithStatePath(h.paths.ControlStateFile()), WithAutoStart(false))
	mcpInput := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"studio_update","arguments":{"action":"changelog","version":"1.27.1","lang":"zh"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"studio_update","arguments":{"action":"changelog","list":true,"limit":2}}}`,
	}, "\n") + "\n"
	var out bytes.Buffer
	if err := ServeMCPStdio(context.Background(), client, strings.NewReader(mcpInput), &out); err != nil && err != io.EOF {
		t.Fatalf("serve mcp stdio: %v", err)
	}
	if !strings.Contains(out.String(), "增强 Composer HUD 提示词优化") || !strings.Contains(out.String(), `\"versions\"`) || strings.Contains(out.String(), `"isError":true`) {
		t.Fatalf("unexpected mcp changelog output: %s", out.String())
	}
}

func TestGeneralSettingsCommitBeforeWindowSwitch(t *testing.T) {
	h := newTestControlHarness(t)
	var switches atomic.Int32
	service.SetDesktopHostBridge(h.svc, service.DesktopHostBridge{
		IsTrayAvailable:    func() bool { return true },
		SetLightweightMode: func(bool) { switches.Add(1) },
	})
	const window = "CmdOrCtrl+Shift+Space"
	if code, env := runTestCLI(t, h, "settings", "--window-shortcut", window); code != 0 || !env.OK {
		t.Fatal(env.ErrorCode)
	}
	before := h.configStore.Get()
	for _, option := range []string{"--preset=light", "--lightweight-mode=true"} {
		code, env := runTestCLI(t, h, "settings", option, "--tray-shortcut", window)
		if code == 0 || env.ErrorCode != "GENERAL_SETTINGS_FAILED" {
			t.Fatalf("%s 应拒绝与现有主窗口快捷键冲突的设置，返回 %d %s", option, code, env.ErrorCode)
		}
		cfg := h.configStore.Get()
		if cfg.ConfigRevision != before.ConfigRevision || cfg.LightweightMode || switches.Load() != 0 {
			t.Fatalf("%s 校验失败后仍保存了配置或切换了窗口", option)
		}
	}
	if code, env := runTestCLI(t, h, "settings", "--preset=light", "--session-refresh=45"); code != 0 || !env.OK {
		t.Fatal(env.ErrorCode)
	}
	saved := h.configStore.Get()
	if saved.ConfigRevision != before.ConfigRevision+1 || !saved.LightweightMode || saved.SessionAutoRefreshSeconds != 45 || switches.Load() != 1 {
		t.Fatal("预设和显式参数应合并保存一次，再切换一次窗口")
	}
	if code, env := runTestCLI(t, h, "settings", "--retry-shortcuts"); code != 0 || !env.OK || h.configStore.Get().ConfigRevision != saved.ConfigRevision {
		t.Fatal("单独重试快捷键注册不应保存配置")
	}
	if code, env := runTestCLI(t, h, "settings", "--preset=saver", "--lightweight-mode=false"); code != 0 || !env.OK {
		t.Fatal(env.ErrorCode)
	}
	if cfg := h.configStore.Get(); cfg.LightweightMode || cfg.SubagentModelPolicy.Mode != model.SubagentModelModeInherit || switches.Load() != 2 {
		t.Fatal("显式关闭轻量模式应优先于预设，并保留其他预设项")
	}
}

func TestExtendedSettingsPresetsAndGlobalShortcuts(t *testing.T) {
	h := newTestControlHarness(t)
	var syncedWin, syncedTray string
	var retryCalls int
	service.SetDesktopHostBridge(h.svc, service.DesktopHostBridge{
		IsTrayAvailable: func() bool { return true },
		SyncGlobalShortcuts: func(win, tray, _ string) model.GlobalShortcutsStatus {
			syncedWin, syncedTray = win, tray
			return model.GlobalShortcutsStatus{TrayAvailable: true}
		},
		GetGlobalShortcutsStatus: func() model.GlobalShortcutsStatus {
			winState := model.GlobalShortcutStateDisabled
			if syncedWin != "" {
				winState = model.GlobalShortcutStateActive
			}
			trayState := model.GlobalShortcutStateDisabled
			if syncedTray != "" {
				trayState = model.GlobalShortcutStateActive
			}
			return model.GlobalShortcutsStatus{
				TrayAvailable: true,
				Window:        model.GlobalShortcutSlotStatus{ID: model.GlobalShortcutIDToggleWindow, Configured: syncedWin, State: winState},
				Tray:          model.GlobalShortcutSlotStatus{ID: model.GlobalShortcutIDToggleTray, Configured: syncedTray, State: trayState},
			}
		},
		RetryGlobalShortcuts: func() model.GlobalShortcutsStatus {
			retryCalls++
			return model.GlobalShortcutsStatus{TrayAvailable: true}
		},
	})

	// 1. 场景预设：saver -> default（以及无效预设拦截）
	if code, env := runTestCLI(t, h, "settings", "--preset", "unknown"); code == 0 || env.OK {
		t.Fatalf("expected invalid preset rejection, got code=%d env=%+v", code, env)
	}
	if code, env := runTestCLI(t, h, "settings", "--preset", "saver"); code != 0 || !env.OK {
		t.Fatalf("preset saver failed: code=%d env=%+v", code, env)
	}
	cfg := h.configStore.Get()
	if !cfg.LightweightMode || cfg.SubagentModelPolicy.Mode != model.SubagentModelModeInherit || cfg.PolicyGuardianModelPolicy.Mode != model.SubagentModelModeInherit {
		t.Fatalf("unexpected saver preset config: %+v", cfg)
	}
	if code, env := runTestCLI(t, h, "settings", "--preset", "default"); code != 0 || !env.OK {
		t.Fatalf("preset default failed: code=%d env=%+v", code, env)
	}
	cfg = h.configStore.Get()
	if cfg.LightweightMode || cfg.SubagentModelPolicy.Mode != model.SubagentModelModeOfficialDefault || cfg.ActivityRetentionDays != 7 || cfg.CollectNonChatLogs {
		t.Fatalf("unexpected default preset config: %+v", cfg)
	}

	// 2. 全局快捷键配置、系统同步、回读与校验拦截
	code, setEnv := runTestCLI(t, h, "settings", "--window-shortcut", "CmdOrCtrl+Shift+Space", "--tray-shortcut", "CmdOrCtrl+Shift+T")
	if code != 0 || !setEnv.OK {
		t.Fatalf("global shortcuts set failed: code=%d env=%+v", code, setEnv)
	}
	if syncedWin != "CmdOrCtrl+Shift+Space" || syncedTray != "CmdOrCtrl+Shift+T" {
		t.Fatalf("desktop bridge not synced: win=%q tray=%q", syncedWin, syncedTray)
	}
	var got settingsSummary
	if err := json.Unmarshal(setEnv.Data, &got); err != nil {
		t.Fatalf("decode settings summary: %v", err)
	}
	if got.GlobalShowWindowShortcut != "CmdOrCtrl+Shift+Space" || got.GlobalToggleTrayShortcut != "CmdOrCtrl+Shift+T" || got.GlobalShortcuts == nil || got.GlobalShortcuts.Window.State != model.GlobalShortcutStateActive {
		t.Fatalf("unexpected global shortcuts summary: %+v", got)
	}
	// 重复与保留热键均须拒绝
	if code, env := runTestCLI(t, h, "settings", "--tray-shortcut", "CmdOrCtrl+Shift+Space"); code == 0 || env.OK {
		t.Fatalf("expected duplicate shortcut rejection, got code=%d env=%+v", code, env)
	}
	if code, env := runTestCLI(t, h, "settings", "--window-shortcut", "CmdOrCtrl+C"); code == 0 || env.OK {
		t.Fatalf("expected reserved shortcut rejection, got code=%d env=%+v", code, env)
	}
	// 清空与重试
	if code, env := runTestCLI(t, h, "settings", "--window-shortcut", "", "--retry-shortcuts"); code != 0 || !env.OK {
		t.Fatalf("clear/retry shortcuts failed: code=%d env=%+v", code, env)
	}
	if syncedWin != "" || syncedTray != "CmdOrCtrl+Shift+T" || retryCalls != 1 {
		t.Fatalf("unexpected clear/retry state: win=%q tray=%q retry=%d", syncedWin, syncedTray, retryCalls)
	}
}

func TestNetworkAssessmentRegionMismatchAndErrors(t *testing.T) {
	healthyUpstream := &sanitizedUpstreamHealth{Status: model.UpstreamStatusHealthy}

	// 1. 典型焦虑场景：网关正常 + Antigravity 可达 + Cloudflare=US 与 Google 条款=CN 不一致 -> 可安全忽略
	mismatch := assessNetworkState(true, &model.CurrentNetworkStatus{
		Status:            model.CurrentNetworkRegionMismatch,
		GatewayOK:         true,
		AntigravityStatus: model.AntigravityReachable,
		PublicRegionCode:  "US",
		Egress:            &model.EgressRegionResult{RegionCode: "CN"},
		RegionStatus:      model.RegionStatusUnlisted,
	}, healthyUpstream, nil)
	if mismatch == nil || !mismatch.CanIgnore || mismatch.Severity != "info" || mismatch.ReasonCode != "region_mismatch_split_routing" || len(mismatch.LikelyCauses) == 0 || len(mismatch.SafeWhen) == 0 {
		t.Fatalf("unexpected region_mismatch assessment: %+v", mismatch)
	}

	// 2. 同样地区不一致，但上游已明确报 location_unsupported -> 不可忽略
	blocked := assessNetworkState(true, &model.CurrentNetworkStatus{
		Status:            model.CurrentNetworkRegionMismatch,
		GatewayOK:         true,
		AntigravityStatus: model.AntigravityReachable,
	}, &sanitizedUpstreamHealth{Status: model.UpstreamStatusUnhealthy, Kind: model.UpstreamHealthLocationUnsupported}, nil)
	if blocked == nil || blocked.CanIgnore || blocked.ReasonCode != "location_unsupported" {
		t.Fatalf("expected non-ignorable location_unsupported, got %+v", blocked)
	}

	// 3. Antigravity 不可达 -> error 且不可忽略
	unreachable := assessNetworkState(true, &model.CurrentNetworkStatus{
		Status:            model.CurrentNetworkUnavailable,
		GatewayOK:         true,
		AntigravityStatus: model.AntigravityUnreachable,
	}, healthyUpstream, nil)
	if unreachable == nil || unreachable.CanIgnore || unreachable.Severity != "error" || unreachable.ReasonCode != "antigravity_unreachable" {
		t.Fatalf("expected antigravity_unreachable error, got %+v", unreachable)
	}

	// 4. 网关未运行 -> gateway_down
	down := assessNetworkState(false, nil, healthyUpstream, nil)
	if down == nil || down.CanIgnore || down.ReasonCode != "gateway_down" {
		t.Fatalf("expected gateway_down, got %+v", down)
	}

	// 5. 全链路健康 -> ok 且可忽略
	ok := assessNetworkState(true, &model.CurrentNetworkStatus{
		Status:            model.CurrentNetworkAvailable,
		GatewayOK:         true,
		AntigravityStatus: model.AntigravityReachable,
	}, healthyUpstream, nil)
	if ok == nil || !ok.CanIgnore || ok.Severity != "ok" || ok.ReasonCode != "healthy" {
		t.Fatalf("expected healthy ok assessment, got %+v", ok)
	}
}
