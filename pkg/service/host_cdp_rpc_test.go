package service

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/inflight"
)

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
		OptimizeStyle: "coding",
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
		var errSrc, errMsg *string
		if statusCode >= 400 {
			errSrc = new("upstream")
			errMsg = new("rate limited")
		}
		var speedVer *int
		if tps != nil && *tps > 0 {
			speedVer = new(5)
		}
		if _, err := db.Exec(`
			INSERT INTO activity_logs (
				id, timestamp, method, path, status_code, duration_ms,
				first_token_ms, tokens_per_second, speed_metrics_version,
				input_tokens, output_tokens, cache_read_tokens,
				model_id, is_official_passthrough, session_id,
				error_source, error_message, compression_state,
				extra_metadata_json, is_subagent
			) VALUES (?, ?, 'POST', '/v1/generateContent', ?, ?, ?, ?, ?, ?, ?, ?, 'gemini-3-flash', 1, ?, ?, ?, ?, ?, ?)
		`, id, ts, statusCode, durMs, firstTokenMs, tps, speedVer, inTok, outTok, cacheRead, sessionID, errSrc, errMsg, compState, extraJSON, subVal); err != nil {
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

	resJSON, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "target-1", `{"reqId":"r1","action":"get_metrics","conversationId":"`+convID+`"}`)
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
	if metrics.OptimizeStyle != model.PromptOptimizeStyleConcise {
		t.Fatalf("OptimizeStyle=%q want concise", metrics.OptimizeStyle)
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
	if metrics.Performance.FirstTokenMs == nil || *metrics.Performance.FirstTokenMs != 415 || !metrics.Performance.FirstTokenFallbackUsed {
		t.Fatalf("FirstTokenMs=%v fallback=%v want session avg 415 (fallback=true)", metrics.Performance.FirstTokenMs, metrics.Performance.FirstTokenFallbackUsed)
	}
	if metrics.Performance.DurationMs == nil || *metrics.Performance.DurationMs != 1325 || !metrics.Performance.DurationFallbackUsed {
		t.Fatalf("DurationMs=%v fallback=%v want session avg 1325 (fallback=true)", metrics.Performance.DurationMs, metrics.Performance.DurationFallbackUsed)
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
	if metrics.Performance.SessionTotalTokens != 3390 ||
		metrics.Performance.SessionInputTokens != 2250 ||
		metrics.Performance.SessionCacheReadTokens != 600 ||
		metrics.Performance.SessionOutputTokens != 540 {
		t.Fatalf("unexpected session token breakdown: %+v", metrics.Performance)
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
	l3JSON, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "target-l3", `{"action":"get_metrics","conversationId":"`+convTranscriptOnly+`"}`)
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
		emptyJSON, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "target-1", `{"action":"get_metrics","conversationId":"`+emptyID+`"}`)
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
	if _, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "target-1", `{"action":"get_metrics","conversationId":"../etc/passwd"}`); err == nil {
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
	svc.hud.EnqueuePush(svc.cdpManager, "")
}

func TestComposerHUDLocalizationAndHotLanguageSwitch(t *testing.T) {
	baseSvc, paths := newTestStudioServiceForCDP(t)
	proxySrv := proxy.NewServer(baseSvc.configStore, baseSvc.accountStore, baseSvc.activityStore, baseSvc.accountPool, baseSvc.pricing.Catalog, nil)
	t.Cleanup(func() {
		_ = proxySrv.Stop()
	})
	svc := NewStudioServiceWithDependencies(
		baseSvc.configStore,
		baseSvc.accountStore,
		baseSvc.activityStore,
		baseSvc.accountPool,
		proxySrv,
		StudioServiceDependencies{
			Paths:          paths,
			EventBus:       baseSvc.eventBus,
			PricingCatalog: baseSvc.pricing.Catalog,
		},
	)
	isolateTestHostProcesses(svc.hostManager)
	t.Cleanup(func() { CloseStudioService(svc) })

	// 1. 切换语言至 en-US 应触发 HUD 热刷新信标并更新注入语言
	drainHUDPushChan(svc.hud.PushCh())
	if err := svc.UpdateLanguage("en-US"); err != nil {
		t.Fatalf("UpdateLanguage(en-US): %v", err)
	}
	select {
	case pushed := <-svc.hud.PushCh():
		if pushed != "" {
			t.Fatalf("expected empty convID config refresh push on language switch, got %q", pushed)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected UpdateLanguage(en-US) to enqueue HUD refresh push")
	}

	// 2. 空会话应返回 en-US 与 New Chat
	rawEmpty, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":""}`)
	if err != nil {
		t.Fatalf("get_metrics empty: %v", err)
	}
	var mEmpty model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawEmpty), &mEmpty); err != nil {
		t.Fatalf("unmarshal mEmpty: %v", err)
	}
	if mEmpty.Language != "en-US" || mEmpty.SourceLabel != "New Chat" {
		t.Fatalf("expected en-US / New Chat for empty conversation, got %+v", mEmpty)
	}

	// 3. 网关记录（429 + FAILOVER_RELAY）应返回英文来源、策略与错误提示
	const convID = "99999999-9999-4999-8999-999999999999"
	db := svc.activityStore.DB()
	if _, err := db.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			model_id, is_official_passthrough, routed_account_email, routing_strategy,
			is_relayed, session_id, extra_metadata_json
		) VALUES (
			'en-429-1', 5000, 'POST', '/v1/generateContent', 429, 45,
			'gemini-4-hydrogen', 1, 'backup@example.com', 'FAILOVER_RELAY',
			1, ?, '{"decision_reason":"Primary unavailable; failover relayed to optimal backup account"}'
		)
	`, convID); err != nil {
		t.Fatalf("insert 429 activity log: %v", err)
	}

	raw429, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convID+`"}`)
	if err != nil {
		t.Fatalf("get_metrics 429: %v", err)
	}
	var m429 model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(raw429), &m429); err != nil {
		t.Fatalf("unmarshal m429: %v", err)
	}
	if m429.Language != "en-US" || m429.SourceLabel != "Gateway Live" {
		t.Fatalf("expected en-US / Gateway Live, got %+v", m429)
	}
	if m429.Performance == nil || m429.Performance.ErrorHint != "Rate limited (429)" {
		t.Fatalf("expected English ErrorHint 'Rate limited (429)', got %+v", m429.Performance)
	}
	if m429.Routing == nil || m429.Routing.StrategyLabel != "Failover" || !strings.Contains(m429.Routing.DecisionReason, "Primary unavailable, failed over to") {
		t.Fatalf("expected English routing labels, got %+v", m429.Routing)
	}

	// 4. 在途工具调用应返回英文动作标签
	reg := svc.proxyServer.GetInFlightRegistry()
	reqID := reg.RegisterSessionWithParams(inflight.RegisterSessionParams{
		SessionID:  convID,
		Host:       "app",
		Email:      "acc@example.com",
		ModelName:  "gemini-4-hydrogen",
		IsSubagent: true,
		AccountID:  "acc-1",
	})
	reg.SetLiveAction(reqID, "tool_call", "run_command", "go test", false)
	rawLive, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convID+`"}`)
	if err != nil {
		t.Fatalf("get_metrics live: %v", err)
	}
	var mLive model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawLive), &mLive); err != nil {
		t.Fatalf("unmarshal mLive: %v", err)
	}
	if mLive.Performance == nil || mLive.Performance.ActionLabel != "Run Command" || mLive.SourceLabel != "Run Command" {
		t.Fatalf("expected English ActionLabel 'Run Command', got %+v / %+v", mLive.SourceLabel, mLive.Performance)
	}
	reg.CompleteSession(reqID, 0)

	// 5. Bridge 非法会话 ID 错误及空提示词错误应返回英文
	if _, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"../bad"}`); err == nil || !strings.Contains(err.Error(), "Invalid conversation ID") {
		t.Fatalf("expected English invalid conversation error, got %v", err)
	}
	if _, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"optimize_prompt","text":"   "}`); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("expected English empty prompt error, got %v", err)
	}

	// 6. 通过 SaveConfig 切回 zh-CN 同样应入队热刷新信标并恢复中文输出
	drainHUDPushChan(svc.hud.PushCh())
	cfg := svc.GetConfig()
	cfg.Language = "zh-CN"
	if err := svc.SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig(zh-CN): %v", err)
	}
	if !waitForHUDPush(svc.hud.PushCh(), "", 500*time.Millisecond) {
		t.Fatal("expected SaveConfig language change to enqueue HUD refresh push")
	}
	rawZh, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":""}`)
	if err != nil {
		t.Fatalf("get_metrics zh: %v", err)
	}
	var mZh model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawZh), &mZh); err != nil {
		t.Fatalf("unmarshal mZh: %v", err)
	}
	if mZh.Language != "zh-CN" || mZh.SourceLabel != "新会话" {
		t.Fatalf("expected zh-CN / 新会话 after SaveConfig, got %+v", mZh)
	}
}
