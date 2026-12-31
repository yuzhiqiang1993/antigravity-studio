package control

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

type testControlHarness struct {
	paths        *store.AppDataPaths
	configStore  *store.ConfigStore
	accountStore *store.AccountStore
	svc          *service.StudioService
	server       *Server
}

func newTestControlHarness(t *testing.T) *testControlHarness {
	t.Helper()
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", t.TempDir())
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("new config store: %v", err)
	}
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("new account store: %v", err)
	}
	svc := service.NewStudioService(cfgStore, accStore, nil, nil, nil, paths)
	t.Cleanup(func() { service.CloseStudioService(svc) })

	srv := NewServer(svc, paths.ControlStateFile(), paths.RootDir())
	if err := srv.Start(); err != nil {
		t.Fatalf("start control server: %v", err)
	}
	t.Cleanup(func() { srv.Stop() })

	return &testControlHarness{
		paths:        paths,
		configStore:  cfgStore,
		accountStore: accStore,
		svc:          svc,
		server:       srv,
	}
}

func TestControlServerSecurityBoundaries(t *testing.T) {
	h := newTestControlHarness(t)
	running, port := h.server.Status()
	if !running || port <= 0 {
		t.Fatalf("expected running server with bound port, got running=%v port=%d", running, port)
	}

	if runtime.GOOS != "windows" {
		fi, err := os.Stat(h.paths.ControlStateFile())
		if err != nil {
			t.Fatalf("stat control.json: %v", err)
		}
		if perm := fi.Mode().Perm(); perm != 0o600 {
			t.Fatalf("expected control.json perm 0600, got %04o", perm)
		}
	}

	client := &http.Client{Transport: &http.Transport{Proxy: nil}}
	endpoint := fmt.Sprintf("http://127.0.0.1:%d/v1/ping", port)

	// 1. 缺令牌必须 401
	resp, err := client.Get(endpoint)
	if err != nil {
		t.Fatalf("ping without auth: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", resp.StatusCode)
	}

	// 2. 带任意 Origin 头的请求即使携带正确令牌也必须 403
	token := h.server.Token()
	req, _ := http.NewRequest(http.MethodGet, endpoint, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Origin", "http://localhost:3000")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("ping with origin: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 with Origin header, got %d", resp.StatusCode)
	}

	// 3. 令牌轮换后旧令牌立即失效，新令牌生效
	if err := h.server.RotateToken(); err != nil {
		t.Fatalf("rotate token: %v", err)
	}
	newToken := h.server.Token()
	if newToken == "" || newToken == token {
		t.Fatalf("expected new distinct token")
	}
	reqOld, _ := http.NewRequest(http.MethodGet, endpoint, nil)
	reqOld.Header.Set("Authorization", "Bearer "+token)
	resp, err = client.Do(reqOld)
	if err != nil {
		t.Fatalf("ping with old token: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for rotated old token, got %d", resp.StatusCode)
	}

	reqNew, _ := http.NewRequest(http.MethodGet, endpoint, nil)
	reqNew.Header.Set("Authorization", "Bearer "+newToken)
	resp, err = client.Do(reqNew)
	if err != nil {
		t.Fatalf("ping with new token: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for rotated new token, got %d", resp.StatusCode)
	}

	// 4. Stop 后清理 control.json
	h.server.Stop()
	if _, err := os.Stat(h.paths.ControlStateFile()); !os.IsNotExist(err) {
		t.Fatalf("expected control.json removed on stop, err=%v", err)
	}
}

func TestControlSecretRedactionAndBYOKUpsert(t *testing.T) {
	h := newTestControlHarness(t)

	const secretRefresh = "1//super-secret-refresh-token-xyz987"
	const secretAccess = "ya29.super-secret-access-token-abc123"
	const secretAPIKey = "sk-deepseek-super-secret-99887766"

	if err := h.accountStore.SaveAccount(model.AccountInfo{
		ID: "acc_test_1",
		Profile: model.AccountProfile{
			Email: "alice@example.com",
			Name:  "Alice",
			Tier:  model.TierPro,
		},
		Tokens: model.OAuthTokens{
			AccessToken:  secretAccess,
			RefreshToken: secretRefresh,
		},
		Status:   model.AccountStatusActive,
		IsActive: true,
	}); err != nil {
		t.Fatalf("save test account: %v", err)
	}

	// 通过 CLI + stdin 写入 BYOK 服务商及两个模型（自动联动生成 bindings/variants/slots/compression）
	var stdout, stderr bytes.Buffer
	code := RunCLI(
		[]string{
			"byok", "add",
			"--preset", "deepseek",
			"--base-url", "http://127.0.0.1:1/v1", // 避免触网拉目录，验证显式模型路径也能优雅落盘
			"--api-key-stdin",
			"--models", "deepseek-chat,deepseek-reasoner",
			"--json",
		},
		&stdout,
		&stderr,
		strings.NewReader(secretAPIKey+"\n"),
		WithStatePath(h.paths.ControlStateFile()),
		WithAutoStart(false),
	)
	if code != 0 {
		t.Fatalf("byok add failed (code=%d)\nstdout=%s\nstderr=%s", code, stdout.String(), stderr.String())
	}
	if strings.Contains(stdout.String(), secretAPIKey) {
		t.Fatalf("byok add output leaked plaintext api_key: %s", stdout.String())
	}

	// 校验后端 5 处配置联动落盘完整
	cfg := h.configStore.Get()
	if len(cfg.Providers) != 1 {
		t.Fatalf("expected 1 provider, got %d", len(cfg.Providers))
	}
	if len(cfg.ProviderModelBindings) != 2 {
		t.Fatalf("expected 2 bindings, got %d", len(cfg.ProviderModelBindings))
	}
	if len(cfg.ModelRouteVariants) < 2 {
		t.Fatalf("expected at least 2 route variants, got %d", len(cfg.ModelRouteVariants))
	}
	if len(cfg.CompressionPolicyAssignments) < 2 {
		t.Fatalf("expected default compression policy assignments, got %d", len(cfg.CompressionPolicyAssignments))
	}

	// 校验所有只读查询绝不泄露任何凭据明文
	for _, cmdArgs := range [][]string{
		{"status", "--json"},
		{"account", "list", "--json"},
		{"byok", "list", "--json"},
	} {
		stdout.Reset()
		stderr.Reset()
		exitCode := RunCLI(
			cmdArgs,
			&stdout,
			&stderr,
			strings.NewReader(""),
			WithStatePath(h.paths.ControlStateFile()),
			WithAutoStart(false),
		)
		if exitCode != 0 {
			t.Fatalf("cmd %v failed: stdout=%s stderr=%s", cmdArgs, stdout.String(), stderr.String())
		}
		outText := stdout.String()
		for _, forbidden := range []string{secretRefresh, secretAccess, secretAPIKey} {
			if strings.Contains(outText, forbidden) {
				t.Fatalf("cmd %v leaked secret %q", cmdArgs, forbidden)
			}
		}
	}
}

func TestControlDestructiveConfirmationGuard(t *testing.T) {
	h := newTestControlHarness(t)
	if _, err := service.QuickUpsertBYOKProvider(h.svc, model.ControlBYOKUpsertRequest{
		ProviderID: "p_guard",
		Name:       "Guard Provider",
		Protocol:   model.ProtocolOpenAIChatCompletions,
		BaseURL:    "http://127.0.0.1:1/v1",
		Models:     []model.ControlBYOKModelInput{{ID: "test-model"}},
	}); err != nil {
		t.Fatalf("seed provider: %v", err)
	}

	run := func(args ...string) (int, Envelope) {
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
			t.Fatalf("decode envelope for %v: %v (raw=%s)", args, err, stdout.String())
		}
		return code, env
	}

	// 未传 --confirm 必须全部拦截
	for _, blocked := range [][]string{
		{"byok", "remove", "p_guard"},
		{"account", "delete", "missing@example.com"},
		{"host", "restart", "ide"},
	} {
		code, env := run(blocked...)
		if code == 0 || env.OK || env.ErrorCode != "CONFIRMATION_REQUIRED" {
			t.Fatalf("expected CONFIRMATION_REQUIRED for %v, got code=%d env=%+v", blocked, code, env)
		}
	}

	// 传入 --confirm 后删除成功
	code, env := run("byok", "remove", "p_guard", "--confirm")
	if code != 0 || !env.OK {
		t.Fatalf("expected confirmed removal to succeed, got code=%d env=%+v", code, env)
	}
	if len(h.configStore.Get().Providers) != 0 {
		t.Fatalf("expected provider removed")
	}
}

func TestMCPStdioInitializeListAndCall(t *testing.T) {
	h := newTestControlHarness(t)
	client := NewClient(WithStatePath(h.paths.ControlStateFile()), WithAutoStart(false))

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"studio_byok_presets","arguments":{}}}`,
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
	if len(lines) != 3 {
		t.Fatalf("expected 3 JSON-RPC responses (notification ignored), got %d:\n%s", len(lines), out.String())
	}

	var listResp struct {
		ID     int `json:"id"`
		Result struct {
			Tools []mcpToolSpec `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &listResp); err != nil {
		t.Fatalf("decode tools/list: %v", err)
	}
	if len(listResp.Result.Tools) < 10 {
		t.Fatalf("expected >=10 MCP tools, got %d", len(listResp.Result.Tools))
	}

	var callResp struct {
		ID     int `json:"id"`
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[2]), &callResp); err != nil {
		t.Fatalf("decode tools/call: %v", err)
	}
	if callResp.Result.IsError || len(callResp.Result.Content) == 0 || !strings.Contains(callResp.Result.Content[0].Text, "deepseek") {
		t.Fatalf("unexpected tools/call response: %s", lines[2])
	}
}

func TestControlThemeCLIAndMCPWorkflow(t *testing.T) {
	h := newTestControlHarness(t)
	runCLI := func(stdin string, args ...string) (int, Envelope) {
		var stdout, stderr bytes.Buffer
		code := RunCLI(
			append(args, "--json"),
			&stdout,
			&stderr,
			strings.NewReader(stdin),
			WithStatePath(h.paths.ControlStateFile()),
			WithAutoStart(false),
		)
		var env Envelope
		if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
			t.Fatalf("decode envelope for %v: %v (raw=%s)", args, err, stdout.String())
		}
		return code, env
	}

	// 1. 切换 Studio 自身模式和内置色板，并通过 status 摘要确认同步可见
	code, env := runCLI("", "theme", "apply", "--mode", "light", "--palette", "blue")
	if code != 0 || !env.OK {
		t.Fatalf("theme apply failed: code=%d env=%+v", code, env)
	}
	code, statusEnv := runCLI("", "status")
	if code != 0 || !statusEnv.OK {
		t.Fatalf("status failed: code=%d env=%+v", code, statusEnv)
	}
	var statusSnap model.ControlStatusSnapshot
	if err := json.Unmarshal(statusEnv.Data, &statusSnap); err != nil {
		t.Fatalf("unmarshal status: %v", err)
	}
	if statusSnap.Theme.ThemeMode != "light" || statusSnap.Theme.ThemePalette != "blue" {
		t.Fatalf("unexpected theme summary in status: %+v", statusSnap.Theme)
	}

	// 2. 通过结构化草稿 JSON (stdin) 直接创建双模式宿主主题并立即激活
	draft := model.SaveThemePackDraftRequest{
		PackID: "ai-ocean-test",
		Target: model.ThemeSourceAntigravityPlugin,
		Apply:  true,
		Manifest: model.ThemePackManifest{
			Name:        "ai-ocean-test",
			DisplayName: "AI Ocean Test",
			Version:     "1.0.0",
			Description: "Created by external AI",
		},
		Variants: []model.EditableThemeVariant{
			{
				ID:    "ai-ocean-light",
				Label: "AI Ocean",
				Mode:  "light",
				Seeds: model.ThemeSeeds{Background: "#F7FAFC", Foreground: "#0F172A", Primary: "#0284C7"},
			},
			{
				ID:    "ai-ocean-dark",
				Label: "AI Ocean",
				Mode:  "dark",
				Seeds: model.ThemeSeeds{Background: "#0B132B", Foreground: "#F8FAFC", Primary: "#38BDF8"},
			},
		},
	}
	draftBytes, _ := json.Marshal(draft)
	code, saveEnv := runCLI(string(draftBytes), "theme", "save", "--stdin")
	if code != 0 || !saveEnv.OK {
		t.Fatalf("theme save failed: code=%d env=%+v", code, saveEnv)
	}

	// 3. 显式激活暗色变体，并检查 list 输出已剥离 cover_data_url
	code, actEnv := runCLI("", "theme", "activate", "ai-ocean-test", "--mode", "dark")
	if code != 0 || !actEnv.OK {
		t.Fatalf("theme activate failed: code=%d env=%+v", code, actEnv)
	}
	var actRes model.ThemeActivateHostResult
	if err := json.Unmarshal(actEnv.Data, &actRes); err != nil {
		t.Fatalf("unmarshal activate result: %v", err)
	}
	if actRes.AppliedThemeMode != "dark" || actRes.AppliedDarkLabel != "AI Ocean" {
		t.Fatalf("unexpected activate result: %+v", actRes)
	}
	code, listEnv := runCLI("", "theme", "list")
	if code != 0 || !listEnv.OK {
		t.Fatalf("theme list failed: code=%d env=%+v", code, listEnv)
	}
	var listRes themesListResponse
	if err := json.Unmarshal(listEnv.Data, &listRes); err != nil {
		t.Fatalf("unmarshal theme list: %v", err)
	}
	foundCreated := false
	for _, p := range listRes.Catalog.Packs {
		if p.CoverDataURL != "" {
			t.Fatalf("expected CoverDataURL stripped in control response for pack %q", p.PackID)
		}
		if p.PackID == "ai-ocean-test" && p.ActiveInHost {
			foundCreated = true
		}
	}
	if !foundCreated {
		t.Fatalf("expected ai-ocean-test active in host theme list")
	}

	// 4. 卸载宿主主题必须有 --confirm 保护
	code, guardEnv := runCLI("", "theme", "uninstall", "--target", "host", "ai-ocean-test")
	if code == 0 || guardEnv.OK || guardEnv.ErrorCode != "CONFIRMATION_REQUIRED" {
		t.Fatalf("expected CONFIRMATION_REQUIRED, got code=%d env=%+v", code, guardEnv)
	}
	code, rmEnv := runCLI("", "theme", "uninstall", "--target", "host", "ai-ocean-test", "--confirm")
	if code != 0 || !rmEnv.OK {
		t.Fatalf("expected confirmed host theme uninstall to succeed: code=%d env=%+v", code, rmEnv)
	}

	// 5. MCP tools/list 包含全部主题扩展工具
	expectedTools := map[string]bool{
		"studio_theme_list":              false,
		"studio_theme_community_list":    false,
		"studio_theme_community_install": false,
		"studio_theme_activate_host":     false,
		"studio_theme_save":              false,
		"studio_theme_uninstall":         false,
	}
	for _, def := range mcpToolDefinitions() {
		if _, ok := expectedTools[def.Name]; ok {
			expectedTools[def.Name] = true
		}
	}
	for name, seen := range expectedTools {
		if !seen {
			t.Fatalf("missing expected MCP theme tool %q", name)
		}
	}
}

func TestControlStatusAndDoctorRedactionUnification(t *testing.T) {
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", t.TempDir())
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("new config store: %v", err)
	}
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("new account store: %v", err)
	}
	actStore, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatalf("new activity store: %v", err)
	}
	t.Cleanup(func() { _ = actStore.Close() })

	const leakedKey = "sk-provider-secret-99887766"
	if err := cfgStore.Update(func(c *model.AppConfig) error {
		key := leakedKey
		c.Providers = []model.Provider{{
			ID:       "p_leak_test",
			Name:     "LeakTestProvider",
			Protocol: model.ProtocolOpenAIChatCompletions,
			BaseURL:  "https://user:pass@api.example.com/v1?api_key=topsecret#frag",
			APIKey:   &key,
			Enabled:  true,
		}}
		return nil
	}); err != nil {
		t.Fatalf("seed provider: %v", err)
	}

	svc := service.NewStudioService(cfgStore, accStore, actStore, nil, nil, paths)
	t.Cleanup(func() { service.CloseStudioService(svc) })

	// 写入携带误粘密钥与供应商 APIKey 的失败活动日志记录
	badModel := "gpt-4o?api_key=sk-inline-leak-123456"
	badProvider := "Leak-" + leakedKey
	if _, err := actStore.DB().Exec(`
		INSERT INTO activity_logs (id, timestamp, method, path, status_code, duration_ms, model_id, provider_name)
		VALUES ('fail-leak-1', 1700000000000, 'POST', '/v1/chat/completions', 502, 120, ?, ?)`,
		badModel, badProvider,
	); err != nil {
		t.Fatalf("seed failed log: %v", err)
	}

	// 1. 直接验证统一脱敏原语对 HostCDPStatus / UpstreamHealth / Endpoint 的清洗
	sanitizedHosts := service.SanitizeHostCDPStatuses([]model.HostCDPStatus{{
		HostType:  model.HostTypeApp,
		ArgvPath:  "/Users/private-user/.antigravity/argv.json",
		LastError: "Runtime.evaluate failed at ws://127.0.0.1:9222/devtools/page/SECRET_TOKEN: connection refused",
	}})
	if sanitizedHosts[0].ArgvPath != "" || strings.Contains(sanitizedHosts[0].LastError, "SECRET_TOKEN") || sanitizedHosts[0].LastError != "Runtime.evaluate: connection refused" {
		t.Fatalf("unexpected sanitized CDP status: %+v", sanitizedHosts[0])
	}

	sanitizedUpstream := service.SanitizeUpstreamHealth(model.UpstreamHealthStatus{
		Status:              model.UpstreamStatusDegraded,
		Kind:                model.UpstreamHealthNetworkUnreachable,
		Source:              "internal-probe-detail",
		Message:             "dial tcp 10.0.0.8:7890: Bearer secret-token",
		CatalogAccountID:    "acc-internal-uuid",
		CatalogAccountEmail: "alice@example.com",
	})
	if sanitizedUpstream.Message != "" || sanitizedUpstream.Source != "" || sanitizedUpstream.CatalogAccountID != "" || sanitizedUpstream.CatalogAccountEmail != "a***@example.com" {
		t.Fatalf("unexpected sanitized upstream health: %+v", sanitizedUpstream)
	}
	if got := service.SanitizeControlEndpoint("ftp://user:secret@files.example.com/vault"); got != "[已隐藏]" {
		t.Fatalf("expected non-http scheme hidden, got %q", got)
	}

	// 2. 通过 HTTP 控制面验证 /v1/status 与 /v1/doctor 输出
	srv := NewServer(svc, paths.ControlStateFile(), paths.RootDir())
	if err := srv.Start(); err != nil {
		t.Fatalf("start server: %v", err)
	}
	t.Cleanup(func() { srv.Stop() })

	client := NewClient(WithStatePath(paths.ControlStateFile()), WithAutoStart(false))
	statusEnv, code, err := client.Do(t.Context(), http.MethodGet, wire.PathStatus, nil)
	if err != nil || code != http.StatusOK || !statusEnv.OK {
		t.Fatalf("GET /v1/status failed: code=%d err=%v env=%+v", code, err, statusEnv)
	}
	statusBody := string(statusEnv.Data)
	for _, forbidden := range []string{leakedKey, "user:pass", "topsecret", "argv.json"} {
		if strings.Contains(statusBody, forbidden) {
			t.Fatalf("/v1/status leaked %q: %s", forbidden, statusBody)
		}
	}

	doctorEnv, code, err := client.Do(t.Context(), http.MethodGet, wire.PathDoctor, nil)
	if err != nil || code != http.StatusOK || !doctorEnv.OK {
		t.Fatalf("GET /v1/doctor failed: code=%d err=%v env=%+v", code, err, doctorEnv)
	}
	doctorBody := string(doctorEnv.Data)
	for _, forbidden := range []string{leakedKey, "sk-inline-leak", "topsecret"} {
		if strings.Contains(doctorBody, forbidden) {
			t.Fatalf("/v1/doctor leaked %q: %s", forbidden, doctorBody)
		}
	}
	var report model.ControlDoctorReport
	if err := json.Unmarshal(doctorEnv.Data, &report); err != nil {
		t.Fatalf("decode doctor report: %v", err)
	}
	if len(report.RecentErrors) != 1 || report.RecentErrors[0].ModelID != "" || report.RecentErrors[0].ProviderName != "" {
		t.Fatalf("expected tainted recent error labels cleared, got %+v", report.RecentErrors)
	}
}
