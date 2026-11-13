package service

import (
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func newTestStudioServiceForCDP(t *testing.T) (*StudioService, *store.AppDataPaths) {
	t.Helper()
	tmp := t.TempDir()
	fakeHome := filepath.Join(tmp, "home")
	fakeAppData := filepath.Join(fakeHome, ".gemini", "antigravity")
	if err := os.MkdirAll(fakeAppData, 0o755); err != nil {
		t.Fatalf("create fake app data dir: %v", err)
	}
	t.Setenv("HOME", fakeHome)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", fakeAppData)

	paths := store.NewAppDataPaths(filepath.Join(tmp, "studio-root"))
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("NewAccountStore: %v", err)
	}
	actStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatalf("NewActivityStore: %v", err)
	}
	t.Cleanup(func() {
		_ = actStore.Close()
	})
	accountPool := pool.NewAccountPool(accStore)

	svc := NewStudioServiceWithDependencies(
		cfgStore,
		accStore,
		actStore,
		accountPool,
		nil,
		StudioServiceDependencies{
			Paths:          paths,
			EventBus:       NewEventBus(),
			PricingCatalog: store.NewPricingCatalogFromJSON([]byte(`{}`)),
		},
	)
	t.Cleanup(svc.Close)
	return svc, paths
}

func TestComposerConfigLifecycleAndNormalization(t *testing.T) {
	svc, _ := newTestStudioServiceForCDP(t)

	initial, err := svc.GetComposerConfig()
	if err != nil {
		t.Fatalf("GetComposerConfig initial: %v", err)
	}
	if initial.AutoInject || initial.OptimizeStyle != model.PromptOptimizeStyleConcise || initial.OptimizeModel != "" {
		t.Fatalf("unexpected initial composer config: %+v", initial)
	}

	revBefore := svc.GetConfig().ConfigRevision
	err = svc.SaveComposerConfig(model.ComposerHUDConfig{
		AutoInject:    true,
		OptimizeStyle: model.PromptOptimizeStyleStructured,
		OptimizeModel: "  gemini-3-flash  ",
	})
	if err != nil {
		t.Fatalf("SaveComposerConfig: %v", err)
	}

	saved, err := svc.GetComposerConfig()
	if err != nil {
		t.Fatalf("GetComposerConfig saved: %v", err)
	}
	if !saved.AutoInject || saved.OptimizeStyle != model.PromptOptimizeStyleStructured || saved.OptimizeModel != "gemini-3-flash" {
		t.Fatalf("unexpected saved composer config: %+v", saved)
	}

	appCfg := svc.GetConfig()
	if appCfg.ConfigRevision <= revBefore {
		t.Fatalf("expected ConfigRevision to increment: before=%d after=%d", revBefore, appCfg.ConfigRevision)
	}
	if appCfg.ComposerHUD != saved {
		t.Fatalf("GetConfig().ComposerHUD=%+v want %+v", appCfg.ComposerHUD, saved)
	}

	// 无效风格应回退为 concise，同时保留已有配置字段
	if err := svc.SaveComposerConfig(model.ComposerHUDConfig{
		AutoInject:    false,
		OptimizeStyle: "unknown-style",
		OptimizeModel: "deepseek-chat",
	}); err != nil {
		t.Fatalf("SaveComposerConfig invalid style normalization: %v", err)
	}
	normalized, err := svc.GetComposerConfig()
	if err != nil {
		t.Fatalf("GetComposerConfig normalized: %v", err)
	}
	if normalized.OptimizeStyle != model.PromptOptimizeStyleConcise || normalized.OptimizeModel != "deepseek-chat" {
		t.Fatalf("unexpected normalized composer config: %+v", normalized)
	}
}

func TestHostCDPRPCValidationAndProbe(t *testing.T) {
	svc, _ := newTestStudioServiceForCDP(t)

	statuses, err := svc.GetHostCDPStatus()
	if err != nil {
		t.Fatalf("GetHostCDPStatus: %v", err)
	}
	if len(statuses) != 3 {
		t.Fatalf("expected 3 CDP host statuses, got %d (%+v)", len(statuses), statuses)
	}

	if err := svc.EnableHostCDPDebug("app"); err == nil {
		t.Fatal("expected EnableHostCDPDebug(\"app\") to fail")
	}
	if err := svc.EnableHostCDPDebug("unknown_editor"); err == nil {
		t.Fatal("expected EnableHostCDPDebug(\"unknown_editor\") to fail")
	}
	if err := svc.InjectHostComposer("unknown_editor"); err == nil {
		t.Fatal("expected InjectHostComposer(\"unknown_editor\") to fail")
	}
	if err := svc.StopHostComposer("unknown_editor"); err == nil {
		t.Fatal("expected StopHostComposer(\"unknown_editor\") to fail")
	}
	if err := svc.StopHostComposer("vscode"); err != nil {
		t.Fatalf("StopHostComposer(\"vscode\") unexpected error: %v", err)
	}
}

func TestBridgeGetMetricsAndRealTimePush(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)

	if err := svc.SaveComposerConfig(model.ComposerHUDConfig{
		OptimizeStyle: model.PromptOptimizeStyleCoding,
	}); err != nil {
		t.Fatalf("SaveComposerConfig: %v", err)
	}

	const convID = "conv-cdp-metrics-001"
	transcriptPath := filepath.Join(paths.SharedRuntimeDir(), "brain", convID, ".system_generated", "logs", "transcript.jsonl")
	if err := os.MkdirAll(filepath.Dir(transcriptPath), 0o755); err != nil {
		t.Fatalf("mkdir transcript dir: %v", err)
	}
	transcriptLines := strings.Join([]string{
		`{"step_index":0,"type":"USER_INPUT","content":"请排查这段 Go 并发竞态问题，并给出最小修复方案。","metadata":{"model":"gemini-3-flash"}}`,
		`{"step_index":1,"type":"PLANNER_RESPONSE","thinking":"先检查锁保护与 WaitGroup 时序是否存在竞争条件。","content":"我已经定位到问题根因。","tool_calls":[{"name":"read_file","arguments":{"path":"pkg/service/host_cdp_rpc.go"}}]}`,
		`{"step_index":2,"type":"TOOL_RESULT","content":"package service // 模拟工具输出文本内容"}`,
	}, "\n") + "\n"
	if err := os.WriteFile(transcriptPath, []byte(transcriptLines), 0o600); err != nil {
		t.Fatalf("write transcript fixture: %v", err)
	}

	db := svc.activityStore.DB()
	if db == nil {
		t.Fatal("expected non-nil activityStore DB")
	}

	insertRow := func(
		id string,
		ts int64,
		statusCode int,
		durMs int64,
		firstTokenMs *int64,
		tps *float64,
		inTok, outTok, cacheRead int,
		sessionID string,
		compState string,
		isSubagent bool,
		extraJSON string,
	) {
		t.Helper()
		subVal := 0
		if isSubagent {
			subVal = 1
		}
		var errSrc, errMsg any
		if statusCode >= 400 {
			errSrc = "upstream"
			errMsg = "rate limited"
		}
		if _, err := db.Exec(`
			INSERT INTO activity_logs (
				id, timestamp, method, path, status_code, duration_ms,
				first_token_ms, tokens_per_second,
				input_tokens, output_tokens, cache_read_tokens,
				model_id, is_official_passthrough, session_id,
				error_source, error_message, compression_state,
				extra_metadata_json, is_subagent
			) VALUES (?, ?, 'POST', '/v1/generateContent', ?, ?, ?, ?, ?, ?, ?, 'gemini-3-flash', 1, ?, ?, ?, ?, ?, ?)
		`, id, ts, statusCode, durMs, firstTokenMs, tps, inTok, outTok, cacheRead, sessionID, errSrc, errMsg, compState, extraJSON, subVal); err != nil {
			t.Fatalf("insert activity_log %s: %v", id, err)
		}
	}

	ttft1 := int64(510)
	tps1 := 48.0
	insertRow("log-turn-1", 1000, 200, 1200, &ttft1, &tps1, 800, 180, 200, convID, "", false, `{"cost_usd":0.0040}`)

	ttftSub := int64(15)
	tpsSub := 120.0
	insertRow("log-sub-1", 2000, 200, 300, &ttftSub, &tpsSub, 300, 90, 0, "sub-conv-9", "", true, `{"parent_session_id":"`+convID+`","cost_usd":0.0010}`)

	ttft2 := int64(320)
	tps2 := 82.5
	insertRow("log-turn-2", 3000, 200, 1450, &ttft2, &tps2, 1000, 250, 400, convID, "", false, `{"cost_usd":0.0060,"context_breakdown":{"system_prompt_tokens":350,"tools_tokens":450,"mcp_tokens":100,"skills_tokens":100,"messages_tokens":400,"context_limit":256000,"physical_context_limit":1048576,"compression_threshold":50000,"limit_kind":"official_compression"}}`)

	// 更新时间更晚的辅助任务与失败请求：辅助任务不覆盖，429 保留最近有效上下文/TPS 并附带限流状态提示
	ttftAux := int64(18)
	tpsAux := 150.0
	insertRow("log-aux-title", 4000, 200, 210, &ttftAux, &tpsAux, 150, 20, 0, convID, "title_generation", false, `{"cost_usd":0.0005}`)
	insertRow("log-err-429", 5000, 429, 90, nil, nil, 0, 0, 0, convID, "", false, `{}`)

	resJSON, err := svc.handleCDPBridgeRequest(context.Background(), model.HostTypeIDE, "target-1", `{"reqId":"r1","action":"get_metrics","conversationId":"`+convID+`"}`)
	if err != nil {
		t.Fatalf("handleCDPBridgeRequest get_metrics: %v", err)
	}

	var metrics model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(resJSON), &metrics); err != nil {
		t.Fatalf("unmarshal ComposerHUDMetrics: %v", err)
	}
	if metrics.ConversationID != convID {
		t.Fatalf("ConversationID=%q want %q", metrics.ConversationID, convID)
	}
	if metrics.OptimizeStyle != model.PromptOptimizeStyleCoding {
		t.Fatalf("OptimizeStyle=%q want coding", metrics.OptimizeStyle)
	}
	if metrics.SourceKind != "gateway" || metrics.SourceLabel != "网关实时" {
		t.Fatalf("expected gateway source, got kind=%q label=%q", metrics.SourceKind, metrics.SourceLabel)
	}
	if metrics.Context == nil || metrics.Context.BreakdownKind != "gateway_5" ||
		metrics.Context.SystemPromptTokens != 350 || metrics.Context.ToolsTokens != 450 ||
		metrics.Context.McpTokens != 100 || metrics.Context.SkillsTokens != 100 || metrics.Context.MessagesTokens != 400 ||
		metrics.Context.CompressionThreshold != 50000 || metrics.Context.PhysicalContextLimit != 1048576 ||
		metrics.Context.LimitKind != "official_compression" {
		t.Fatalf("expected L1 gateway_5 context breakdown with Plan A bounds, got %+v", metrics.Context)
	}
	if metrics.Performance == nil {
		t.Fatal("expected non-nil performance metrics")
	}
	if metrics.Performance.Scope != "conversation" || metrics.Performance.LogID != "log-turn-2" {
		t.Fatalf("unexpected performance selection: %+v", metrics.Performance)
	}
	if metrics.Performance.Status != "rate_limited" || !strings.Contains(metrics.Performance.ErrorHint, "rate limited") {
		t.Fatalf("expected rate_limited status preserved alongside valid turn telemetry, got %+v", metrics.Performance)
	}
	if metrics.Performance.FirstTokenMs == nil || *metrics.Performance.FirstTokenMs != 320 {
		t.Fatalf("FirstTokenMs=%v want 320", metrics.Performance.FirstTokenMs)
	}
	if metrics.Performance.TokensPerSecond == nil || math.Abs(*metrics.Performance.TokensPerSecond-82.5) > 0.001 {
		t.Fatalf("TokensPerSecond=%v want 82.5", metrics.Performance.TokensPerSecond)
	}
	if math.Abs(metrics.Performance.EstimatedCostUsd-0.0060) > 1e-6 {
		t.Fatalf("EstimatedCostUsd=%v want 0.0060", metrics.Performance.EstimatedCostUsd)
	}
	if math.Abs(metrics.Performance.SessionCostUsd-0.0115) > 1e-6 {
		t.Fatalf("SessionCostUsd=%v want 0.0115 (all completed requests of conversation, excluding 429 error)", metrics.Performance.SessionCostUsd)
	}
	if metrics.Performance.SessionTotalTokens != 3390 {
		t.Fatalf("SessionTotalTokens=%d want 3390", metrics.Performance.SessionTotalTokens)
	}

	// L3 纯 transcript 会话验证（无 activity_logs 与 .db 时精准标明“本地估算”）
	const convTranscriptOnly = "conv-cdp-transcript-001"
	l3Path := filepath.Join(paths.SharedRuntimeDir(), "brain", convTranscriptOnly, ".system_generated", "logs", "transcript.jsonl")
	if err := os.MkdirAll(filepath.Dir(l3Path), 0o755); err != nil {
		t.Fatalf("mkdir l3 dir: %v", err)
	}
	if err := os.WriteFile(l3Path, []byte(transcriptLines), 0o600); err != nil {
		t.Fatalf("write l3 transcript: %v", err)
	}
	l3JSON, err := svc.handleCDPBridgeRequest(context.Background(), model.HostTypeApp, "target-l3", `{"action":"get_metrics","conversationId":"`+convTranscriptOnly+`"}`)
	if err != nil {
		t.Fatalf("handleCDPBridgeRequest L3: %v", err)
	}
	var l3Metrics model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(l3JSON), &l3Metrics); err != nil {
		t.Fatalf("unmarshal L3 metrics: %v", err)
	}
	if l3Metrics.SourceKind != "transcript" || l3Metrics.SourceLabel != "本地估算" ||
		l3Metrics.Context == nil || l3Metrics.Context.BreakdownKind != "conversation_6" ||
		l3Metrics.Context.UserTokens == 0 || l3Metrics.Context.AssistantTokens == 0 ||
		l3Metrics.Context.ThinkingTokens == 0 || l3Metrics.Context.ToolsTokens == 0 {
		t.Fatalf("expected L3 transcript breakdown, got %+v", l3Metrics)
	}

	// 严格会话隔离：未知会话 ID 与空白占位符 "conversation" 严禁串读全局最近请求（no scope=latest）
	for _, emptyID := range []string{"conv-not-exist", "conversation", ""} {
		emptyJSON, err := svc.handleCDPBridgeRequest(context.Background(), model.HostTypeIDE, "target-1", `{"action":"get_metrics","conversationId":"`+emptyID+`"}`)
		if err != nil {
			t.Fatalf("handleCDPBridgeRequest(%q): %v", emptyID, err)
		}
		var emptyMetrics model.ComposerHUDMetrics
		if err := json.Unmarshal([]byte(emptyJSON), &emptyMetrics); err != nil {
			t.Fatalf("unmarshal empty metrics(%q): %v", emptyID, err)
		}
		if emptyMetrics.SourceKind != "empty" || emptyMetrics.Context != nil || emptyMetrics.Performance != nil {
			t.Fatalf("expected strict isolated empty metrics for %q, got %+v", emptyID, emptyMetrics)
		}
	}

	// 安全校验：包含路径穿越或分隔符的恶意 conversationId 必须立即拒绝
	if _, err := svc.handleCDPBridgeRequest(context.Background(), model.HostTypeIDE, "target-1", `{"action":"get_metrics","conversationId":"../etc/passwd"}`); err == nil {
		t.Fatal("expected traversal conversationId to be rejected")
	}

	// 启动后台推送 worker，验证 NotifyActivityLogged 与空白刷新信标在并发与关闭期间无竞态
	StartStudioService(svc)
	auxComp := "title_generation"
	sid := convID
	NotifyActivityLogged(svc, &model.ActivityLog{ID: "ignored-aux", StatusCode: 200, SessionID: &sid, CompressionState: &auxComp})
	NotifyActivityLogged(svc, &model.ActivityLog{ID: "ignored-sub", StatusCode: 200, SessionID: &sid, IsSubagent: true})
	NotifyActivityLogged(svc, &model.ActivityLog{ID: "err-notify", StatusCode: 429, SessionID: &sid})
	NotifyActivityLogged(svc, &model.ActivityLog{ID: "log-turn-2", StatusCode: 200, SessionID: &sid})
	svc.enqueueHUDPush("")
}

func TestOptimizePromptViaService(t *testing.T) {
	svc, _ := newTestStudioServiceForCDP(t)

	// 无文本与不支持 Bridge action 校验
	if _, err := svc.OptimizePrompt(model.PromptOptimizeRequest{Text: "   "}); err == nil {
		t.Fatal("expected OptimizePrompt on empty text to fail")
	}
	if _, err := svc.handleCDPBridgeRequest(context.Background(), model.HostTypeApp, "t1", `{"action":"invalid_op"}`); err == nil {
		t.Fatal("expected unknown bridge action to fail")
	}

	// 保存默认提示词优化配置
	if err := svc.SaveComposerConfig(model.ComposerHUDConfig{
		OptimizeStyle: model.PromptOptimizeStyleCoding,
		OptimizeModel: "gemini-3-flash",
	}); err != nil {
		t.Fatalf("SaveComposerConfig: %v", err)
	}

	// 写入测试账号以验证 StudioService 凭据装配与官方通道调用
	err := svc.accountStore.SaveAccount(model.AccountInfo{
		ID:       "acc-opt-1",
		Status:   model.AccountStatusActive,
		IsActive: true,
		Profile: model.AccountProfile{
			Email: "opt@example.com",
		},
		Tokens: model.OAuthTokens{
			AccessToken:     "test-access-token",
			ExpiryTimestamp: time.Now().Add(time.Hour).UnixMilli(),
		},
	})
	if err != nil {
		t.Fatalf("SaveAccount: %v", err)
	}

	var capturedAuth string
	var capturedBody string
	mockUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedAuth = r.Header.Get("Authorization")
		bodyBytes, _ := io.ReadAll(r.Body)
		capturedBody = string(bodyBytes)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"response":{"candidates":[{"content":{"parts":[{"text":"优化后的编码任务提示词：请检查并发安全并提供修复补丁。"}]}}]}}`))
	}))
	defer mockUpstream.Close()

	res, err := svc.optimizePromptWithEndpoint(context.Background(), model.PromptOptimizeRequest{
		Text: "帮我查一下竞态问题并修掉",
	}, mockUpstream.URL)
	if err != nil {
		t.Fatalf("optimizePromptWithEndpoint: %v", err)
	}
	if capturedAuth != "Bearer test-access-token" {
		t.Fatalf("unexpected Authorization header: %q", capturedAuth)
	}
	if !strings.Contains(capturedBody, "帮我查一下竞态问题并修掉") {
		t.Fatalf("expected original prompt in upstream body, got: %s", capturedBody)
	}
	if res.Style != model.PromptOptimizeStyleCoding {
		t.Fatalf("Style=%q want coding (from ComposerHUDConfig default)", res.Style)
	}
	if res.ModelID != "gemini-3-flash" {
		t.Fatalf("ModelID=%q want gemini-3-flash", res.ModelID)
	}
	if res.OptimizedText == "" || !strings.Contains(res.OptimizedText, "优化后的编码任务提示词") {
		t.Fatalf("unexpected OptimizedText: %+v", res)
	}

	// 非法路径穿越会话 ID 在提示词优化路径同样拦截
	if _, err := svc.optimizePromptWithEndpoint(context.Background(), model.PromptOptimizeRequest{
		Text:           "hello",
		ConversationID: "../bad-conv",
	}, mockUpstream.URL); err == nil {
		t.Fatal("expected optimizePromptWithEndpoint with traversal ID to fail")
	}
}

func appendProtoVarintField(dst []byte, num int, val uint64) []byte {
	dst = binary.AppendUvarint(dst, uint64(num<<3))
	return binary.AppendUvarint(dst, val)
}

func appendProtoBytesField(dst []byte, num int, payload []byte) []byte {
	dst = binary.AppendUvarint(dst, uint64((num<<3)|2))
	dst = binary.AppendUvarint(dst, uint64(len(payload)))
	return append(dst, payload...)
}

func encodeTestGenMetadataBlob(modelID string, in, cw, cr, reas, outText int64) []byte {
	var usage []byte
	usage = appendProtoVarintField(usage, 2, uint64(in))
	usage = appendProtoVarintField(usage, 4, uint64(cw))
	usage = appendProtoVarintField(usage, 5, uint64(cr))
	usage = appendProtoVarintField(usage, 9, uint64(reas))
	usage = appendProtoVarintField(usage, 10, uint64(outText))

	var chat []byte
	chat = appendProtoBytesField(chat, 19, []byte(modelID))
	chat = appendProtoBytesField(chat, 4, usage)
	return appendProtoBytesField(nil, 1, chat)
}

func createTestSessionDB(t *testing.T, dbPath string, blobs [][]byte, stepCount int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatalf("mkdir session db dir: %v", err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open session db: %v", err)
	}
	defer db.Close()

	for _, stmt := range []string{
		`CREATE TABLE steps (idx INTEGER PRIMARY KEY, step_type INTEGER)`,
		`CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("create schema: %v", err)
		}
	}
	for i := 0; i < stepCount; i++ {
		if _, err := db.Exec(`INSERT INTO steps (idx, step_type) VALUES (?, 14)`, i); err != nil {
			t.Fatalf("insert step %d: %v", i, err)
		}
	}
	for i, blob := range blobs {
		if _, err := db.Exec(`INSERT INTO gen_metadata (idx, data) VALUES (?, ?)`, i, blob); err != nil {
			t.Fatalf("insert gen_metadata %d: %v", i, err)
		}
	}
}

func TestComposerHUDFourTierTPSFallbackAndSessionDB(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)
	pricingJSON := `{
		"custom-db-model": {
			"input": 2.0,
			"output": 10.0,
			"cache_read": 0.2,
			"cache_write": 0.5,
			"reasoning": 10.0
		}
	}`
	svc.pricingCatalog = store.NewPricingCatalogFromJSON([]byte(pricingJSON))

	// 1. L1 TPS=0 同会话回溯：第 2 轮输出极短导致 tps=0.0 时，复用同会话上一轮正速率并标记 TpsFallbackUsed=true
	const convTPS = "conv-tps-backtrack-01"
	db := svc.activityStore.DB()
	for _, row := range []struct {
		id     string
		ts     int64
		tps    float64
		inTok  int
		crTok  int
		outTok int
	}{
		{"turn-a", 1000, 64.5, 1000, 200, 120},
		{"turn-b", 2000, 0.0, 2200, 800, 5},
	} {
		if _, err := db.Exec(`
			INSERT INTO activity_logs (
				id, timestamp, method, path, status_code, duration_ms,
				first_token_ms, tokens_per_second,
				input_tokens, output_tokens, cache_read_tokens,
				model_id, is_official_passthrough, session_id, is_subagent
			) VALUES (?, ?, 'POST', '/v1/generateContent', 200, 400, 180, ?, ?, ?, ?, 'gemini-3-flash', 1, ?, 0)
		`, row.id, row.ts, row.tps, row.inTok, row.outTok, row.crTok, convTPS); err != nil {
			t.Fatalf("insert %s: %v", row.id, err)
		}
	}
	resJSON, err := svc.handleCDPBridgeRequest(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convTPS+`"}`)
	if err != nil {
		t.Fatalf("get_metrics convTPS: %v", err)
	}
	var mTPS model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(resJSON), &mTPS); err != nil {
		t.Fatalf("unmarshal mTPS: %v", err)
	}
	if mTPS.Performance == nil || mTPS.Performance.LogID != "turn-b" || !mTPS.Performance.TpsFallbackUsed ||
		mTPS.Performance.TokensPerSecond == nil || math.Abs(*mTPS.Performance.TokensPerSecond-64.5) > 0.01 {
		t.Fatalf("expected TPS backtrack=64.5 from turn-a with TpsFallbackUsed=true, got %+v", mTPS.Performance)
	}
	if mTPS.Context == nil || mTPS.Context.UsedTokens != 3000 {
		t.Fatalf("expected UsedTokens=3000 from turn-b, got %+v", mTPS.Context)
	}

	// 2. L2b 宿主物理库 (.db) + DOM 上下文容量提示（domContextWindow="900K"）
	const convDB = "conv-session-db-01"
	sessionDBPath := filepath.Join(paths.SharedRuntimeDir(), "conversations", convDB+".db")
	createTestSessionDB(t, sessionDBPath, [][]byte{
		encodeTestGenMetadataBlob("custom-db-model", 1000, 0, 500, 0, 100),
		encodeTestGenMetadataBlob("custom-db-model", 2000, 500, 4000, 50, 150),
	}, 2)

	dbResJSON, err := svc.handleCDPBridgeRequest(context.Background(), model.HostTypeIDE, "t2", `{"action":"get_metrics","conversationId":"`+convDB+`","domContextWindow":"900K"}`)
	if err != nil {
		t.Fatalf("get_metrics convDB: %v", err)
	}
	var mDB model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(dbResJSON), &mDB); err != nil {
		t.Fatalf("unmarshal mDB: %v", err)
	}
	if mDB.SourceKind != "session_db" || mDB.SourceLabel != "物理库" || mDB.Context == nil {
		t.Fatalf("expected session_db source, got %+v", mDB)
	}
	if mDB.Context.UsedTokens != 6650 || mDB.Context.LimitTokens != 900000 || mDB.Context.LimitKind != "dom" || mDB.Context.StepsCount != 2 {
		t.Fatalf("unexpected L2b context metrics: %+v", mDB.Context)
	}
	if mDB.Performance == nil || mDB.Performance.SessionCostUsd <= 0 || mDB.Performance.EstimatedCostUsd <= 0 || mDB.Performance.SessionTotalTokens <= 0 {
		t.Fatalf("expected positive pricing cost and session total tokens for L2b session_db, got %+v", mDB.Performance)
	}

	// 3. L1 过期探测：当会话后续脱离网关直连，.db 更新时间明显晚于旧网关日志且水位变化时，切换为实时物理库数据
	const convStale = "conv-stale-gateway-01"
	oldTS := time.Now().Add(-2 * time.Minute).UnixMilli()
	if _, err := db.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			input_tokens, output_tokens, cache_read_tokens,
			model_id, is_official_passthrough, session_id, is_subagent
		) VALUES ('stale-turn', ?, 'POST', '/v1/generateContent', 200, 300, 500, 50, 0, 'custom-db-model', 1, ?, 0)
	`, oldTS, convStale); err != nil {
		t.Fatalf("insert stale gateway row: %v", err)
	}
	staleDBPath := filepath.Join(paths.SharedRuntimeDir(), "conversations", convStale+".db")
	createTestSessionDB(t, staleDBPath, [][]byte{
		encodeTestGenMetadataBlob("custom-db-model", 8000, 0, 400, 0, 200),
	}, 3)

	staleJSON, err := svc.handleCDPBridgeRequest(context.Background(), model.HostTypeIDE, "t3", `{"action":"get_metrics","conversationId":"`+convStale+`"}`)
	if err != nil {
		t.Fatalf("get_metrics convStale: %v", err)
	}
	var mStale model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(staleJSON), &mStale); err != nil {
		t.Fatalf("unmarshal mStale: %v", err)
	}
	if mStale.SourceKind != "session_db" || mStale.Context == nil || mStale.Context.UsedTokens != 8600 {
		t.Fatalf("expected stale L1 to yield to newer L2b session_db (8600 tok), got %+v", mStale)
	}
}

func TestComposerHUDInFlightLiveStreamingAndCompletionOverlay(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)
	proxySrv := proxy.NewServer(svc.configStore, svc.accountStore, svc.activityStore, svc.accountPool, svc.pricingCatalog, nil)
	t.Cleanup(func() {
		_ = proxySrv.Stop()
	})
	svcWithProxy := NewStudioServiceWithDependencies(
		svc.configStore,
		svc.accountStore,
		svc.activityStore,
		svc.accountPool,
		proxySrv,
		StudioServiceDependencies{
			Paths:          paths,
			EventBus:       svc.eventBus,
			PricingCatalog: svc.pricingCatalog,
		},
	)
	t.Cleanup(svcWithProxy.Close)

	const convLive = "conv-live-stream-01"
	geminiFamily := "gemini"
	if err := svcWithProxy.accountStore.SaveQuotaSnapshot("acc-1", model.AccountQuotaSnapshot{
		AccountID: "acc-1",
		Groups: []model.QuotaGroup{
			{
				ID:     "gemini",
				Family: geminiFamily,
				Buckets: []model.ModelQuotaInfo{
					{ID: "gemini-5h", Family: &geminiFamily, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.98, Percentage: 98},
				},
			},
		},
	}); err != nil {
		t.Fatalf("SaveQuotaSnapshot: %v", err)
	}
	db := svcWithProxy.activityStore.DB()
	if _, err := db.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			first_token_ms, tokens_per_second,
			input_tokens, output_tokens, cache_read_tokens,
			model_id, is_official_passthrough, session_id, is_subagent, extra_metadata_json
		) VALUES ('prior-turn', 1000, 'POST', '/v1/generateContent', 200, 500, 180, 50.0, 900, 100, 100, 'gemini-3-flash', 1, ?, 0, '{"cost_usd":0.0042}')
	`, convLive); err != nil {
		t.Fatalf("insert prior turn: %v", err)
	}

	reg := proxySrv.GetInFlightRegistry()
	reqID := reg.RegisterSession(nil, convLive, "app", "a@test.com", "gemini-3-flash", false, true, "acc-1", model.SessionAttribution{
		RuntimeModelID: "gemini-3-flash",
	})
	reg.SetContextWeights(reqID, proxy.ContextWeights{
		SystemPromptLen: 200,
		ToolsLen:        300,
		MessagesLen:     500,
	})
	reg.SetContextTokens(reqID, 4500)
	reg.RecordChunk(reqID, 120, true, 240)
	reg.RecordChunk(reqID, 120, false, 1200)

	// 验证流式在途阶段无需等待 SQLite 终态落盘即可返回实时 5 桶、TTFT、TPS 与“生成中”状态
	liveJSON, err := svcWithProxy.handleCDPBridgeRequest(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convLive+`"}`)
	if err != nil {
		t.Fatalf("get_metrics live: %v", err)
	}
	var mLive model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(liveJSON), &mLive); err != nil {
		t.Fatalf("unmarshal mLive: %v", err)
	}
	if mLive.SourceLabel != "生成中" || mLive.Context == nil || mLive.Context.UsedTokens != 4500 ||
		mLive.Context.BreakdownKind != "gateway_5" || mLive.Context.StepsCount != 1 {
		t.Fatalf("unexpected live streaming context: %+v", mLive.Context)
	}
	if mLive.Performance == nil || mLive.Performance.Status != "streaming" || mLive.Performance.SourceLabel != "生成中" ||
		mLive.Performance.FirstTokenMs == nil || *mLive.Performance.FirstTokenMs != 240 ||
		mLive.Performance.TokensPerSecond == nil || *mLive.Performance.TokensPerSecond <= 0 ||
		mLive.Performance.SessionTotalTokens != 1340 || mLive.Performance.QuotaBadge != "5h 98.00%" ||
		math.Abs(mLive.Performance.SessionCostUsd-0.0042) > 1e-6 {
		t.Fatalf("unexpected live streaming perf: %+v", mLive.Performance)
	}

	// 通知限流节流函数覆盖（正常入队，不因空队列/子代理异常）
	svcWithProxy.notifyInFlightHUD(reg.GetActiveSessions())

	// 完成请求后（即使 activity_logs 尚未 flush），PhaseCompleted 阶段即刻反映终态 4800 上下文
	reg.CompleteSession(reqID, 320, 4800)
	doneJSON, err := svcWithProxy.handleCDPBridgeRequest(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convLive+`"}`)
	if err != nil {
		t.Fatalf("get_metrics completed retiring: %v", err)
	}
	var mDone model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(doneJSON), &mDone); err != nil {
		t.Fatalf("unmarshal mDone: %v", err)
	}
	if mDone.SourceLabel != "网关实时" || mDone.Context == nil || mDone.Context.UsedTokens != 4800 ||
		mDone.Performance == nil || mDone.Performance.Status != "ok" {
		t.Fatalf("unexpected completed retiring overlay: %+v", mDone)
	}
}
