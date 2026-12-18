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

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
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
