package control

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func failureFixture(t *testing.T) (*Server, *store.ActivityStore) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", t.TempDir())
	paths := store.NewAppDataPaths(t.TempDir())
	logs, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = logs.Close() })
	svc := service.NewStudioService(nil, nil, logs, nil, nil, paths)
	t.Cleanup(func() { service.CloseStudioService(svc) })
	return NewServer(svc, paths.ControlStateFile(), paths.RootDir()), logs
}

func TestFailureExactLookupAndLaterSuccess(t *testing.T) {
	s, logs := failureFixture(t)
	const target = "req_1773877542575_6a0eddf70bab0123"
	const modelID = "gemini-3.5-flash"
	old := time.Now().Add(-48 * time.Hour).UnixMilli()
	recent := time.Now().Add(-time.Hour).UnixMilli()
	add := func(id string, ts int64, code int, client, model, source string) {
		t.Helper()
		_, err := logs.DB().Exec(`INSERT INTO activity_logs
			(id, timestamp, status_code, client_source, model_id, error_source, method, path, duration_ms)
			VALUES (?, ?, ?, ?, ?, ?, 'POST', '/private', 100)`, id, ts, code, client, model, source)
		if err != nil {
			t.Fatal(err)
		}
	}
	add(target, old, 429, "Antigravity App", modelID, "UPSTREAM_RESPONSE")
	add("overlap", old+10, 200, "app", modelID, "")
	add("other-model", old+200, 200, "app", "other", "")
	add("other-client", old+300, 200, "cli", modelID, "")
	add("interrupted", old+400, 200, "app", modelID, "UPSTREAM_TRANSPORT")
	for i := range 15 {
		add(fmt.Sprintf("%s-%d", target, i), recent+int64(i), 500, "VS Code", "other", "")
	}
	add("newest", recent+20, 200, "Antigravity CLI", modelID, "UPSTREAM_PROTOCOL")
	add("pending", recent+21, 0, "app", modelID, "")
	add("future", time.Now().Add(time.Hour).UnixMilli(), 403, "app", modelID, "")

	got, err := s.lookupFailure(target, "", "")
	if err != nil || got.ID != target || got.Timestamp != old || got.StatusCode != 429 || got.LaterSuccessAt != 0 ||
		got.ClientSource != "app" || got.ModelID != modelID || !strings.Contains(got.Reason, "无法判断") {
		t.Fatalf("按 ID 查询失败或误报恢复 %+v, %v", got, err)
	}
	for _, q := range [][3]string{{"", "app", ""}, {target, "cli", ""}, {target, "", "other"}, {"overlap", "", ""}, {"pending", "", ""}, {"req_177%", "", ""}} {
		if _, err := s.lookupFailure(q[0], q[1], q[2]); err != errFailureNotFound {
			t.Fatalf("条件 %v 不应回退到其他记录，得到 %v", q, err)
		}
	}
	if got, err := s.lookupFailure("", "", ""); err != nil || got.Timestamp != recent+20 || got.StatusCode != 200 || !strings.Contains(got.Reason, "格式") {
		t.Fatalf("遗漏流式终态错误 %+v, %v", got, err)
	}
	if got, err := s.lookupFailure("", "extension", "other"); err != nil || got.Timestamp != recent+14 || got.ClientSource != "vscode" {
		t.Fatalf("宿主或模型筛选错误 %+v, %v", got, err)
	}
	add("later", recent+30, 200, "standalone", modelID, "")
	if got, err := s.lookupFailure(target, "app", modelID); err != nil || got.LaterSuccessAt != recent+30 {
		t.Fatalf("缺少后续成功证据 %+v, %v", got, err)
	}
}

func TestFailureCLIAndMCP(t *testing.T) {
	s, logs := failureFixture(t)
	_, err := logs.DB().Exec(`INSERT INTO activity_logs
		(id, timestamp, method, path, status_code, duration_ms, client_source, model_id, error_source)
		VALUES ('req_1773877542575_6a0eddf70bab0123', ?, 'POST', '/private', 429, 1, 'Antigravity App', 'vendor/a+b', 'ACCOUNT_POOL_PREFLIGHT')`, time.Now().UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	s.token = "fixture"
	if err := WriteStateFile(s.statePath, wire.StateFile{Port: 1, Token: s.token}); err != nil {
		t.Fatal(err)
	}
	opts := []ClientOption{WithStatePath(s.statePath), WithAutoStart(false), func(c *Client) {
		c.httpClient.Transport = modelsListTransport{s.authMiddleware(s.buildMux())}
	}}
	var out bytes.Buffer
	args := []string{"failure", "--id", "req_1773877542575_6a0eddf70bab0123", "--host", "app", "--model", "vendor/a+b", "--json"}
	var cli Envelope
	if RunCLI(args, &out, &out, nil, opts...) != 0 || json.Unmarshal(out.Bytes(), &cli) != nil || !cli.OK {
		t.Fatalf("CLI 查询失败 %s", out.String())
	}
	mcp, found := executeMCPTool(t.Context(), NewClient(opts...), "studio_failure", map[string]json.RawMessage{
		"host": json.RawMessage(`"app"`), "model": json.RawMessage(`"vendor/a+b"`),
	})
	var a, b failureResponse
	if !found || !mcp.OK || json.Unmarshal(cli.Data, &a) != nil || json.Unmarshal(mcp.Data, &b) != nil || a != b ||
		a.ID != args[2] || a.ModelID != "" || !strings.Contains(a.Reason, "账号池") {
		t.Fatalf("精确 ID 与最近失败结果不符，CLI %+v，MCP %+v", a, b)
	}
}

func TestFailureProjectionAndErrors(t *testing.T) {
	s, logs := failureFixture(t)
	_, err := logs.DB().Exec(`INSERT INTO activity_logs
		(id, timestamp, method, path, status_code, duration_ms, client_source, model_id, error_source, error_message,
		 routed_account_id, routed_account_email, session_id, host_account_email, extra_metadata_json, has_payload)
		VALUES ('private-id', ?, 'POST', '/private/path', 200, 1, 'private-user', 'sk-private', 'private-source',
		 'Bearer private-message', 'private-account', 'private@example.test', 'private-session', 'private@host', 'private-body', 1)`, time.Now().UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	// 无报文表也必须能查。只对临时库操作。
	if _, err := logs.DB().Exec(`DROP TABLE activity_payloads`); err != nil {
		t.Fatal(err)
	}
	check := func(query string, status int, code string) {
		t.Helper()
		w := httptest.NewRecorder()
		s.handleFailure(w, httptest.NewRequest(http.MethodGet, wire.PathFailure+query, nil))
		var env Envelope
		if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil || w.Code != status || env.ErrorCode != code || env.OK != (status == 200) {
			t.Fatalf("响应不符 %d %s, %v", w.Code, w.Body, err)
		}
		if strings.Contains(w.Body.String(), "private") || strings.Contains(w.Body.String(), "@") || strings.Contains(w.Body.String(), "Bearer") {
			t.Fatalf("泄露了日志或过滤参数 %s", w.Body)
		}
		if env.OK && (len(env.NextActions) == 0 || !strings.Contains(w.Body.String(), "重试")) {
			t.Fatalf("缺少复验建议 %s", w.Body)
		}
	}
	check("?id=private-id", 200, "")
	check("?id=missing", 404, "FAILURE_NOT_FOUND")
	check("?host=private", 400, "INVALID_REQUEST")
	check("?id=", 400, "INVALID_REQUEST")
	check("?id=private-id&id=missing", 400, "INVALID_REQUEST")
	if err := logs.Close(); err != nil {
		t.Fatal(err)
	}
	check("", 500, "FAILURE_LOOKUP_FAILED")
}
