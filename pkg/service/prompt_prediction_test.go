package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
)

func TestPromptPredictionAppBridge(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)
	const id = "prediction-session"
	root := paths.SharedRuntimeDir()
	svc.sessionRootsOverride = []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: root}}
	file := filepath.Join(root, "brain", id, ".system_generated", "logs", "transcript.jsonl")
	const user = `{"step_index":0,"type":"USER_INPUT","source":"USER_EXPLICIT","content":"<USER_REQUEST>对比两种方案</USER_REQUEST><ADDITIONAL_METADATA>private-host</ADDITIONAL_METADATA>"}` + "\n"
	const tool = `{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","content":"中间进度","tool_calls":[{"name":"read_file","args":{"Path":"private-path"}}]}` + "\n"
	const final = `{"step_index":2,"type":"PLANNER_RESPONSE","status":"DONE","content":"两种方案都支持，耗时还没测。"}` + "\n"
	const next = `{"step_index":3,"type":"USER_INPUT","content":"继续"}` + "\n"
	provider := newOptimizeTestProvider(t, "prediction-provider", `{"data":[{"id":"fixture-model"}]}`)
	svc.proxyServer = proxy.NewServer(nil, nil, nil, nil, nil, nil)
	svc.initCachedSubServices()
	startAuxiliaryTestProxy(t, svc.proxyServer)
	if err := svc.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.ComposerHUD.OptimizeModel = "predict-light"
		cfg.Providers = []model.Provider{provider}
		cfg.ProviderModelBindings = []model.ProviderModelBinding{{BindingID: "binding", ProviderConfigID: provider.ID, ProviderModelID: "fixture-model", Enabled: true}}
		cfg.ModelRouteVariants = []model.ModelRouteVariant{{VariantID: "variant", CatalogModelID: "predict-light", BindingID: new("binding"), Enabled: true}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if res := svc.FetchProviderModels(provider); res.ErrorMessage != "" {
		t.Fatal(res.ErrorMessage)
	}
	var requests atomic.Int32
	started := make(chan struct{})
	svc.clientRegistry.GlobalAPIClient().Transport = serviceRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Header.Get(model.HeaderStudioRequestPurpose) != "prompt_prediction" || req.Header.Get(model.HeaderSessionID) != id {
			t.Error("wrong activity attribution")
		}
		var payload struct {
			Model    string                     `json:"model"`
			Limit    int                        `json:"max_tokens"`
			Messages []struct{ Content string } `json:"messages"`
		}
		if err := json.NewDecoder(req.Body).Decode(&payload); err != nil || payload.Model != "predict-light" || payload.Limit != 256 || len(payload.Messages) != 2 {
			t.Errorf("invalid prediction input: limit=%d err=%v", payload.Limit, err)
			return nil, fmt.Errorf("bad request")
		}
		input := payload.Messages[1].Content
		if strings.Contains(input, "private-") || strings.Contains(input, "中间进度") || !strings.Contains(input, "耗时还没测") {
			t.Error("wrong transcript excerpts")
		}
		if requests.Add(1) == 2 {
			close(started)
			<-req.Context().Done()
			return nil, req.Context().Err()
		}
		// 模拟模型用 markdown 代码块包裹 JSON 的真实输出形态。
		body := `{"choices":[{"message":{"content":"` + "```json\\n{\\\"text\\\":\\\"测下耗时\\\"}\\n```" + `"}}]}`
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
	})
	call := func(ctx context.Context, host model.HostType) string {
		now := time.Now().UnixMilli()
		payload := fmt.Sprintf(`{"action":"predict_prompt","conversationId":"%s","sinceMs":%d,"endedMs":%d,"modelId":"private-supplied-model","text":"private-page"}`, id, now-500, now)
		out, err := svc.composer().Handle(ctx, host, "mock-target", payload)
		if err != nil {
			t.Error(err)
		}
		return out
	}
	// 末尾尚在工具步骤时返回 pending，且不调模型。
	writeSessionFixture(t, file, user+tool)
	if out := call(t.Context(), model.HostTypeApp); out != `{"pending":true}` || requests.Load() != 0 {
		t.Fatalf("expected pending without calling model between tool steps, got %s calls=%d", out, requests.Load())
	}
	// 存在排队用户消息（step_type=14, status=1）时直接跳过，不调模型。
	writeSessionFixture(t, file, user+tool+final)
	dbPath := session.ConversationDBPath(root, id)
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE steps (idx INTEGER PRIMARY KEY, step_type INTEGER, status INTEGER, metadata BLOB); INSERT INTO steps VALUES (10, 14, 1, X'');`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	if out := call(t.Context(), model.HostTypeApp); out != "{}" || requests.Load() != 0 {
		t.Fatalf("queued user message must block prediction, got %s calls=%d", out, requests.Load())
	}
	// 模型仍在流式生成(step_type=15, status=8)或本地工具尚未落盘终态(step_type=10, status=2)时返回 pending，不永久放弃本轮。
	for _, rowSQL := range []string{
		`DELETE FROM steps; INSERT INTO steps VALUES (11, 15, 8, X'');`,
		`DELETE FROM steps; INSERT INTO steps VALUES (12, 10, 2, X'');`,
	} {
		db, err = sql.Open("sqlite", dbPath)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(rowSQL); err != nil {
			t.Fatal(err)
		}
		_ = db.Close()
		if out := call(t.Context(), model.HostTypeApp); out != `{"pending":true}` || requests.Load() != 0 {
			t.Fatalf("live step %q must return pending instead of dropping turn, got %s calls=%d", rowSQL, out, requests.Load())
		}
	}
	_ = os.Remove(dbPath)

	if call(t.Context(), model.HostTypeIDE) != "{}" || call(t.Context(), model.HostTypeApp) != `{"text":"测下耗时"}` {
		t.Fatal("expected only App to predict by default, following the optimize model")
	}
	if call(t.Context(), model.HostTypeApp) != "{}" || requests.Load() != 1 {
		t.Fatal("same user turn must not trigger twice")
	}
	writeSessionFixture(t, file, user+tool+final+next+final)
	done := make(chan string, 1)
	go func() { done <- call(t.Context(), model.HostTypeApp) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("no prediction started")
	}
	cfg, _ := svc.GetComposerConfig()
	cfg.DisablePromptPrediction = true
	if err := svc.SaveComposerConfig(cfg); err != nil {
		t.Fatal(err)
	}
	select {
	case text := <-done:
		if text != "{}" {
			t.Fatal("canceled response was returned")
		}
	case <-time.After(time.Second):
		t.Fatal("disabling did not cancel the transport")
	}
	// 被取消的轮次释放去重锁：重新开启后，同一轮次仍可恢复补触发。
	cfg.DisablePromptPrediction = false
	if err := svc.SaveComposerConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if out := call(t.Context(), model.HostTypeApp); out != `{"text":"测下耗时"}` || requests.Load() != 3 {
		t.Fatalf("canceled turn must release dedup guard for retry, got %s calls=%d", out, requests.Load())
	}
	cfg.DisablePromptPrediction = true
	if err := svc.SaveComposerConfig(cfg); err != nil {
		t.Fatal(err)
	}
	writeSessionFixture(t, file, user+next+final+strings.Replace(next, "3", "4", 1)+final)
	if call(t.Context(), model.HostTypeApp) != "{}" || requests.Load() != 3 {
		t.Fatal("disabled prediction still calls model")
	}
}
