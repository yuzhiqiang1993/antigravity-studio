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

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/account"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/inflight"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hud"
)

func TestComposerHUDInFlightLiveStreamingAndCompletionOverlay(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)
	proxySrv := proxy.NewServer(svc.configStore, svc.accountStore, svc.activityStore, svc.accountPool, svc.pricing.Catalog, nil)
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
			PricingCatalog: svc.pricing.Catalog,
		},
	)
	isolateTestHostProcesses(svcWithProxy.hostManager)
	t.Cleanup(func() { CloseStudioService(svcWithProxy) })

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
			first_token_ms, tokens_per_second, speed_metrics_version,
			input_tokens, output_tokens, cache_read_tokens,
			model_id, is_official_passthrough, session_id, is_subagent, extra_metadata_json
		) VALUES ('prior-turn', 1000, 'POST', '/v1/generateContent', 200, 500, 180, 50.0, 5, 900, 100, 100, 'gemini-3-flash', 1, ?, 0, '{"cost_usd":0.0042}')
	`, convLive); err != nil {
		t.Fatalf("insert prior turn: %v", err)
	}

	reg := proxySrv.GetInFlightRegistry()
	reqID := reg.RegisterSessionWithParams(inflight.RegisterSessionParams{
		SessionID:  convLive,
		Host:       "app",
		Email:      "a@example.com",
		ModelName:  "gemini-3-flash",
		IsOfficial: true,
		AccountID:  "acc-1",
		Attribution: model.SessionAttribution{
			RuntimeModelID: "gemini-3-flash",
		},
	})
	reg.SetContextWeights(reqID, requestctx.ContextWeights{
		SystemPromptLen: 200,
		ToolsLen:        300,
		MessagesLen:     500,
	})
	reg.SetContextTokens(reqID, 4500)
	// 首包到达前的思考阶段：TTFT 未产生前保持 nil（前端显示 -），耗时从 0 开始实时计时，速率保留会话均值参考
	preJSON, err := svcWithProxy.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convLive+`"}`)
	if err != nil {
		t.Fatalf("get_metrics pre-chunk: %v", err)
	}
	var mPre model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(preJSON), &mPre); err != nil {
		t.Fatalf("unmarshal mPre: %v", err)
	}
	if mPre.Performance == nil ||
		mPre.Performance.FirstTokenFallbackUsed || mPre.Performance.FirstTokenMs != nil ||
		mPre.Performance.DurationFallbackUsed || mPre.Performance.DurationMs == nil || *mPre.Performance.DurationMs < 0 || *mPre.Performance.DurationMs >= 200 || mPre.Performance.StartedAtMs <= 0 ||
		!mPre.Performance.TpsFallbackUsed || mPre.Performance.TokensPerSecond == nil || math.Abs(*mPre.Performance.TokensPerSecond-50.0) > 0.01 {
		t.Fatalf("expected nil TTFT, live zero-start duration & session avg fallback for TPS before first token chunk, got %+v", mPre.Performance)
	}

	reg.RecordChunk(reqID, 120, true, 240)
	reg.RecordChunk(reqID, 120, false, 1200)

	// 验证流式在途阶段无需等待 SQLite 终态落盘即可返回实时 5 桶、TTFT、TPS 与规范动作文案
	liveJSON, err := svcWithProxy.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convLive+`"}`)
	if err != nil {
		t.Fatalf("get_metrics live: %v", err)
	}
	var mLive model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(liveJSON), &mLive); err != nil {
		t.Fatalf("unmarshal mLive: %v", err)
	}
	if mLive.SourceLabel != "生成回复" || mLive.Context == nil || mLive.Context.UsedTokens != 4500 ||
		mLive.Context.BreakdownKind != "gateway_5" || mLive.Context.StepsCount != 1 {
		t.Fatalf("unexpected live streaming context: label=%q ctx=%+v", mLive.SourceLabel, mLive.Context)
	}
	if mLive.Performance == nil || mLive.Performance.Status != "streaming" || mLive.Performance.SourceLabel != "生成回复" ||
		mLive.Performance.ActionLabel != "生成回复" ||
		mLive.Performance.FirstTokenFallbackUsed || mLive.Performance.FirstTokenMs == nil || *mLive.Performance.FirstTokenMs != 240 ||
		mLive.Performance.TpsFallbackUsed || mLive.Performance.TokensPerSecond == nil || *mLive.Performance.TokensPerSecond <= 0 ||
		mLive.Performance.DurationFallbackUsed || mLive.Performance.DurationMs == nil || *mLive.Performance.DurationMs < 0 || mLive.Performance.StartedAtMs != mPre.Performance.StartedAtMs ||
		mLive.Performance.SessionTotalTokens != 1340 || mLive.Performance.QuotaBadge != "5h 98.00%" ||
		mLive.Performance.SessionInputTokens != 900 || mLive.Performance.SessionCacheReadTokens != 100 ||
		mLive.Performance.SessionOutputTokens != 340 ||
		mLive.Performance.SessionRequestCount != 1 ||
		mLive.Performance.SessionAvgFirstTokenMs == nil || *mLive.Performance.SessionAvgFirstTokenMs != 180 ||
		mLive.Performance.SessionAvgDurationMs == nil || *mLive.Performance.SessionAvgDurationMs != 500 ||
		mLive.Performance.SessionAvgTokensPerSecond == nil || math.Abs(*mLive.Performance.SessionAvgTokensPerSecond-50.0) > 0.01 ||
		math.Abs(mLive.Performance.SessionCostUsd-0.0042) > 1e-6 {
		t.Fatalf("unexpected live streaming perf: %+v", mLive.Performance)
	}

	// 工具调用实时动作映射（查看文件 / 执行命令 / 创建文件 / 浏览 / 子代理 / 辅助审查 / 未知工具兜底）
	toolCases := []struct {
		kind, tool, target, wantLabel, wantTarget string
	}{
		{"waiting", "", "", "等待响应", ""},
		{"retrying", "", "", "重试中", ""},
		{"thinking", "", "", "模型思考", ""},
		{"responding", "", "", "生成回复", ""},
		{"agent_monitoring", "run_command", "git status", "安全审查", "git status"},
		{"agent_review", "run_command", "rm -rf /tmp/x", "安全复审", "rm -rf /tmp/x"},
		{"chapter_title", "", "", "章节标题", ""},
		{"tool_call", "view_file", "composer_hud.js (L1-50)", "查看文件", "composer_hud.js (L1-50)"},
		{"tool_call", "run_command", "", "执行命令", ""},
		{"tool_call", "command_status", "", "查看终端", ""},
		{"tool_call", "write_to_file", "new.go", "创建文件", "new.go"},
		{"tool_call", "replace_file_content", "edit.go", "编辑文件", "edit.go"},
		{"tool_call", "delete_file", "old.go", "删除文件", "old.go"},
		{"tool_call", "open_browser_url", "https://example.com", "操作浏览器", "https://example.com"},
		{"tool_call", "ask_question", "", "等待确认", ""},
		{"tool_call", "invoke_subagent", "", "唤起子代理", ""},
		{"tool_call", "swarm", "", "蜂群调度", ""},
		{"tool_call", "mcp_custom_lookup", "", "调用工具", "mcp_custom_lookup"},
	}
	for _, tc := range toolCases {
		reg.SetLiveAction(reqID, tc.kind, tc.tool, tc.target, false)
		rawJSON, err := svcWithProxy.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convLive+`"}`)
		if err != nil {
			t.Fatalf("get_metrics(%s): %v", tc.tool, err)
		}
		var mTool model.ComposerHUDMetrics
		if err := json.Unmarshal([]byte(rawJSON), &mTool); err != nil {
			t.Fatalf("unmarshal mTool: %v", err)
		}
		if mTool.SourceLabel != tc.wantLabel || mTool.Performance == nil || mTool.Performance.ActionLabel != tc.wantLabel || mTool.Performance.ActionTarget != tc.wantTarget {
			t.Fatalf("tool(%s) = label:%q target:%q, want %q / %q", tc.tool, mTool.SourceLabel, mTool.Performance.ActionTarget, tc.wantLabel, tc.wantTarget)
		}
		// 同步核对 ActiveSessionNodeState 下发给 Studio 前端的 ActionLabel 一致性
		var matchedSess *model.ActiveSessionNodeState
		for _, item := range reg.GetActiveSessions() {
			if item.RequestID == reqID {
				copyItem := item
				matchedSess = &copyItem
				break
			}
		}
		if matchedSess == nil || matchedSess.ActionLabel != tc.wantLabel {
			t.Fatalf("ActiveSessionNodeState(%s/%s).ActionLabel = %v, want %q", tc.kind, tc.tool, matchedSess, tc.wantLabel)
		}
	}

	// 通知限流节流函数覆盖（正常入队，不因空队列/子代理异常）
	hud.NotifyInFlightHUD(svcWithProxy.hudDeps(), reg.GetActiveSessions())

	// 完成请求后（即使 activity_logs 尚未 flush），PhaseCompleted 阶段即刻反映终态 4800 上下文
	reg.CompleteSession(reqID, 320, 4800)
	doneJSON, err := svcWithProxy.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convLive+`"}`)
	if err != nil {
		t.Fatalf("get_metrics completed retiring: %v", err)
	}
	var mDone model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(doneJSON), &mDone); err != nil {
		t.Fatalf("unmarshal mDone: %v", err)
	}
	if mDone.SourceLabel != "网关实时" || mDone.Context == nil || mDone.Context.UsedTokens != 4800 ||
		mDone.Performance == nil || mDone.Performance.Status != "ok" ||
		!mDone.Performance.FirstTokenFallbackUsed || mDone.Performance.FirstTokenMs == nil || *mDone.Performance.FirstTokenMs != 180 ||
		!mDone.Performance.DurationFallbackUsed || mDone.Performance.DurationMs == nil || *mDone.Performance.DurationMs != 500 {
		t.Fatalf("unexpected completed retiring overlay: %+v", mDone)
	}

	// 上下文压缩任务即使在主会话名下流式返回摘要，也必须显示“上下文压缩”并保持主会话已提交上下文，退场后平滑回归“网关实时”
	reqComp := reg.RegisterSessionWithParams(inflight.RegisterSessionParams{
		SessionID:  convLive,
		Host:       "app",
		Email:      "a@example.com",
		ModelName:  "gemini-3-flash",
		IsOfficial: true,
		AccountID:  "acc-1",
	})
	reg.SetLiveAction(reqComp, "compression_task", "", "", true)
	reg.RecordChunk(reqComp, 15, true, 52130)
	compJSON, err := svcWithProxy.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convLive+`"}`)
	if err != nil {
		t.Fatalf("get_metrics compression: %v", err)
	}
	var mComp model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(compJSON), &mComp); err != nil {
		t.Fatalf("unmarshal mComp: %v", err)
	}
	if mComp.SourceLabel != "上下文压缩" || mComp.Performance == nil || mComp.Performance.ActionLabel != "上下文压缩" || mComp.Performance.Status != "streaming" ||
		mComp.Performance.DurationFallbackUsed || mComp.Performance.DurationMs == nil || mComp.Performance.StartedAtMs <= 0 {
		t.Fatalf("expected 上下文压缩 during compaction task with live 0-start timer, got %+v / %+v", mComp, mComp.Performance)
	}
	if mComp.Context == nil || mComp.Context.UsedTokens != 1000 {
		t.Fatalf("expected prior committed conversation context preserved during compaction, got %+v", mComp.Context)
	}
	reg.CompleteSession(reqComp, 15, 509000)
	compDoneJSON, err := svcWithProxy.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convLive+`"}`)
	if err != nil {
		t.Fatalf("get_metrics compression done: %v", err)
	}
	var mCompDone model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(compDoneJSON), &mCompDone); err != nil {
		t.Fatalf("unmarshal mCompDone: %v", err)
	}
	if mCompDone.SourceLabel != "网关实时" || mCompDone.Performance == nil || mCompDone.Performance.Status != "ok" || mCompDone.Performance.StartedAtMs != 0 {
		t.Fatalf("expected clean fallback to committed state after compaction retires, got %+v", mCompDone)
	}
}

func TestComposerHUDRoutingAndLongTurnL1Preservation(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)
	db := svc.activityStore.DB()

	// 1. L1 官方接力重试轮次提取 + 长耗时请求 (.db 延后落盘不误判 L1 过期)
	const convRelay = "conv-routing-relay-01"
	startTS := time.Now().Add(-28 * time.Second).UnixMilli()
	identityJSON := `{"requested_model_id":"gemini-3-pro","runtime_model_id":"gemini-3-pro-high","upstream_model_id":"gemini-3-pro-preview-05","response_model_id":"gemini-3-pro-preview-05"}`
	extraJSON := `{"cost_usd":0.012,"decision_reason":"Primary unavailable; failover relayed to optimal backup account"}`
	if _, err := db.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			first_token_ms, tokens_per_second, speed_metrics_version,
			input_tokens, output_tokens, cache_read_tokens,
			model_id, is_official_passthrough, session_id, is_subagent,
			routed_account_id, routed_account_email, host_account_email,
			routing_strategy, is_relayed, retry_count,
			model_identity_json, extra_metadata_json
		) VALUES (
			'relay-turn-1', ?, 'POST', '/v1/generateContent', 200, 23000,
			10680, 140.0, 5,
			5000, 3100, 270000,
			'gemini-3-pro-high', 1, ?, 0,
			'acc-backup', 'backup@example.com', 'primary@example.com',
			'FAILOVER_RELAY', 1, 1,
			?, ?
		)
	`, startTS, convRelay, identityJSON, extraJSON); err != nil {
		t.Fatalf("insert relay row: %v", err)
	}

	// 模拟宿主在长耗时轮次结束后 500ms 才落盘 sessions DB（晚于请求 startTS+2500ms），且本地估算上下文与网关偏差 150 token
	relayDBPath := filepath.Join(paths.SharedRuntimeDir(), "conversations", convRelay+".db")
	createTestSessionDB(t, relayDBPath, [][]byte{
		encodeTestGenMetadataBlob("gemini-3-pro-high", 5150, 0, 270000, 0, 3100),
	}, 1)

	relayJSON, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "t-relay", `{"action":"get_metrics","conversationId":"`+convRelay+`"}`)
	if err != nil {
		t.Fatalf("get_metrics convRelay: %v", err)
	}
	var mRelay model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(relayJSON), &mRelay); err != nil {
		t.Fatalf("unmarshal mRelay: %v", err)
	}
	if mRelay.SourceKind != "gateway" || mRelay.SourceLabel != "网关实时" {
		t.Fatalf("expected long turn to preserve L1 gateway source instead of false stale fallback, got %+v", mRelay)
	}
	if mRelay.Routing == nil {
		t.Fatalf("expected Routing populated on mRelay")
	}
	if mRelay.Routing.StrategyLabel != "故障转移" || !mRelay.Routing.IsRelayed ||
		mRelay.Routing.AccountEmail != "backup@example.com" || mRelay.Routing.HostAccountEmail != "primary@example.com" ||
		mRelay.Routing.UpstreamModelID != "gemini-3-pro-preview-05" || mRelay.Routing.DisplayModel != "gemini-3-pro" ||
		mRelay.Routing.RetryCount != 1 {
		t.Fatalf("unexpected relay routing metrics: %+v", mRelay.Routing)
	}
	if !strings.Contains(mRelay.Routing.DecisionReason, "备用账号") || !strings.Contains(mRelay.Routing.DecisionReason, "重试 1 次") {
		t.Fatalf("expected translated Chinese failover reason with retry count, got %q", mRelay.Routing.DecisionReason)
	}

	// 2. BYOK 路由归因：展示服务商名与上游实际模型
	const convBYOK = "conv-routing-byok-01"
	byokIdentity := `{"requested_model_id":"byok-sonnet","provider_model_id":"anthropic/claude-sonnet-4.5","display_name":"Claude Sonnet 4.5 (High)","reasoning_profile":{"level":"max"}}`
	if _, err := db.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			input_tokens, output_tokens, model_id, is_official_passthrough,
			session_id, is_subagent, provider_name, model_identity_json
		) VALUES (
			'byok-turn-1', ?, 'POST', '/v1/messages', 200, 900,
			1200, 320, 'byok-sonnet', 0,
			?, 0, 'OpenRouter', ?
		)
	`, time.Now().UnixMilli(), convBYOK, byokIdentity); err != nil {
		t.Fatalf("insert byok row: %v", err)
	}
	byokJSON, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "t-byok", `{"action":"get_metrics","conversationId":"`+convBYOK+`"}`)
	if err != nil {
		t.Fatalf("get_metrics convBYOK: %v", err)
	}
	var mBYOK model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(byokJSON), &mBYOK); err != nil {
		t.Fatalf("unmarshal mBYOK: %v", err)
	}
	if mBYOK.Routing == nil || mBYOK.Routing.StrategyLabel != "BYOK" ||
		mBYOK.Routing.ProviderName != "OpenRouter" || mBYOK.Routing.UpstreamModelID != "" || mBYOK.Routing.ResponseModelID != "" || mBYOK.Routing.DisplayModel != "Claude Sonnet 4.5 (Max)" {
		t.Fatalf("unexpected BYOK routing metrics: %+v", mBYOK.Routing)
	}

	// 3. 在途路由/上游切换时，notifyInFlightHUD 无需等待节流间隔即刻入队推送
	hud.NotifyInFlightHUD(svc.hudDeps(), []model.ActiveSessionNodeState{{
		SessionID:          convRelay,
		RequestID:          "req-rt-1",
		FlowPhase:          model.PhaseStreamingBack,
		AccountID:          "acc-primary",
		AccountEmail:       "primary@example.com",
		IsOfficial:         true,
		SessionAttribution: model.SessionAttribution{RoutingStrategy: "FAILOVER_RELAY", UpstreamModelID: "gemini-3-pro"},
	}})
	select {
	case got := <-svc.hud.PushCh():
		if got != convRelay {
			t.Fatalf("first push = %q, want %q", got, convRelay)
		}
	default:
		t.Fatalf("expected immediate first in-flight push")
	}
	hud.NotifyInFlightHUD(svc.hudDeps(), []model.ActiveSessionNodeState{{
		SessionID:    convRelay,
		RequestID:    "req-rt-1",
		FlowPhase:    model.PhaseStreamingBack,
		AccountID:    "acc-backup",
		AccountEmail: "backup@example.com",
		IsOfficial:   true,
		SessionAttribution: model.SessionAttribution{
			RoutingStrategy: "FAILOVER_RELAY",
			IsRelayed:       true,
			UpstreamModelID: "gemini-3-pro-preview-05",
			DecisionReason:  "Primary unavailable; failover relayed to optimal backup account",
		},
	}})
	select {
	case got := <-svc.hud.PushCh():
		if got != convRelay {
			t.Fatalf("failover push = %q, want %q", got, convRelay)
		}
	default:
		t.Fatalf("expected immediate push when routing carrier or upstream model changes within throttle window")
	}
}

func TestComposerHUDDisconnectClearsStalePoolRoutingAndSyncsDirectTurns(t *testing.T) {
	baseSvc, paths := newTestStudioServiceForCDP(t)
	proxySrv := proxy.NewServer(baseSvc.configStore, baseSvc.accountStore, baseSvc.activityStore, baseSvc.accountPool, baseSvc.pricing.Catalog, nil)
	t.Cleanup(func() { _ = proxySrv.Stop() })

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

	const convID = "77777777-7777-4777-8777-777777777777"
	actDB := svc.activityStore.DB()
	baseTs := time.Now().Add(-30 * time.Second).UnixMilli()

	// 1. 构造超长历史会话（累计 255M+ Token）与最新一轮网关账号池接力记录
	if _, err := actDB.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			input_tokens, output_tokens, cache_read_tokens,
			model_id, is_official_passthrough, session_id, is_subagent, client_source
		) VALUES ('gw-bulk-hist', ?, 'POST', '/v1/generateContent', 200, 5000,
			5000000, 200000, 250000000, 'gemini-4-hydrogen-xhigh', 1, ?, 0, 'antigravity_app')
	`, baseTs-60000, convID); err != nil {
		t.Fatalf("insert bulk history: %v", err)
	}
	extraJSON := `{"requested_model_id":"gemini-4-hydrogen-xhigh","routing_strategy":"RESET_FIRST","decision_reason":"Selected by earliest weekly reset priority"}`
	if _, err := actDB.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms, first_token_ms, tokens_per_second, speed_metrics_version,
			input_tokens, output_tokens, cache_read_tokens,
			routed_account_id, routed_account_email, host_account_email, routing_strategy, is_relayed,
			model_id, extra_metadata_json, is_official_passthrough, session_id, is_subagent, client_source
		) VALUES ('gw-latest-relay', ?, 'POST', '/v1/generateContent', 200, 12000, 7740, 285.0, 5,
			7000, 10900, 273000,
			'acc-pool-1', 'pool-account@example.test', 'host-owner@example.test', 'RESET_FIRST', 1,
			'gemini-4-hydrogen-xhigh', ?, 1, ?, 0, 'antigravity_app')
	`, baseTs, extraJSON, convID); err != nil {
		t.Fatalf("insert latest relay row: %v", err)
	}

	svc.hud.MarkHostIntegrationState(model.HostTypeApp, model.IntegrationManaged, svc.proxyServer, svc.cdpManager)
	drainHUDPushChan(svc.hud.PushCh())

	rawManaged, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1",
		`{"action":"get_metrics","conversationId":"`+convID+`","domContextWindow":"1M","domModelLabel":"Gemini 4 Hydrogen XHigh"}`)
	if err != nil {
		t.Fatalf("get_metrics managed: %v", err)
	}
	var mManaged model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawManaged), &mManaged); err != nil {
		t.Fatalf("unmarshal managed: %v", err)
	}
	if mManaged.Routing == nil || mManaged.Routing.StrategyLabel != "重置优先" ||
		mManaged.Routing.AccountEmail != "pool-account@example.test" || !mManaged.Routing.IsRelayed ||
		mManaged.Routing.DisplayModel != "gemini-4-hydrogen-xhigh" {
		t.Fatalf("expected managed pool routing before disconnect, got %+v", mManaged.Routing)
	}

	// 2. 从 Studio 断开连接（恢复直连）并在宿主切换模型为 Gemini 4 Carbon High：
	// 应立即触发刷新信标，清除残留策略/池账号/配额，并同步当前选中的模型
	svc.hud.MarkHostIntegrationState(model.HostTypeApp, model.IntegrationDirect, svc.proxyServer, svc.cdpManager)
	select {
	case sig := <-svc.hud.PushCh():
		if sig != "" {
			t.Fatalf("expected empty refresh signal on host disconnect, got %q", sig)
		}
	case <-time.After(300 * time.Millisecond):
		t.Fatal("expected markHostIntegrationState(DIRECT) to enqueue HUD refresh push")
	}

	rawDirectIdle, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1",
		`{"action":"get_metrics","conversationId":"`+convID+`","domContextWindow":"512K","domModelLabel":"Gemini 4 Carbon High"}`)
	if err != nil {
		t.Fatalf("get_metrics direct after disconnect: %v", err)
	}
	var mDirectIdle model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawDirectIdle), &mDirectIdle); err != nil {
		t.Fatalf("unmarshal mDirectIdle: %v", err)
	}
	if mDirectIdle.Routing == nil ||
		mDirectIdle.Routing.Strategy != "" ||
		mDirectIdle.Routing.StrategyLabel != "" ||
		mDirectIdle.Routing.AccountEmail != "" ||
		mDirectIdle.Routing.QuotaBadge != "" ||
		mDirectIdle.Routing.IsRelayed ||
		mDirectIdle.Routing.DisplayModel != "gemini-4-carbon-high" {
		t.Fatalf("expected stale pool account/strategy cleared and DOM model synced after disconnect, got %+v", mDirectIdle.Routing)
	}
	if mDirectIdle.Performance == nil || mDirectIdle.Performance.QuotaBadge != "" || mDirectIdle.Performance.ModelID != "gemini-4-carbon-high" {
		t.Fatalf("expected performance quota_badge cleared and model updated, got %+v", mDirectIdle.Performance)
	}
	if mDirectIdle.SourceKind == "gateway" || mDirectIdle.SourceLabel == "网关实时" {
		t.Fatalf("expected source kind/label not to claim Gateway Live after disconnect, got %s/%s", mDirectIdle.SourceKind, mDirectIdle.SourceLabel)
	}

	// 3. 断开后发起单轮直连对话落盘 conversations/<id>.db（单轮仅 +295K Token，远小于 255M/20=12.7M）：
	// 即便在未收到宿主观测状态时，l1Stale 也必须准确检出新直连轮次而非卡死在旧 L1
	dbPath := filepath.Join(paths.SharedRuntimeDir(), "conversations", convID+".db")
	createTestSessionDB(t, dbPath, [][]byte{
		encodeTestGenMetadataBlob("gemini-4-hydrogen-xhigh", 7000, 0, 273000, 0, 10900),
		encodeTestGenMetadataBlob("gemini-4-carbon-high", 12000, 0, 273000, 0, 4200),
	}, 47)

	// 清除宿主显式状态以同时验证纯 l1Stale 在 255M 会话下的检测能力
	svc.hud.ClearObservedHostStateForTest(model.HostTypeApp)

	rawAfterDirectTurn, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1",
		`{"action":"get_metrics","conversationId":"`+convID+`","domContextWindow":"512K"}`)
	if err != nil {
		t.Fatalf("get_metrics after direct turn in 255M session: %v", err)
	}
	var mAfterDirect model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawAfterDirectTurn), &mAfterDirect); err != nil {
		t.Fatalf("unmarshal mAfterDirect: %v", err)
	}
	if mAfterDirect.SourceKind != "session_db" || mAfterDirect.Routing == nil ||
		mAfterDirect.Routing.AccountEmail != "" || mAfterDirect.Routing.StrategyLabel != "" ||
		mAfterDirect.Routing.DisplayModel != "gemini-4-carbon-high" {
		t.Fatalf("expected 255M session to switch from stale L1 to latest direct session_db turn, got source=%q routing=%+v", mAfterDirect.SourceKind, mAfterDirect.Routing)
	}

	// 4. 未接入 Studio 服务但宿主已登录账号时：展示宿主当前登录邮箱与对应模型池额度，
	// 切换模型时实时联动配额池，并在直连新轮次完成时按节流触发异步配额刷新与落盘唤醒。
	hostOwner := model.AccountInfo{
		ID:      "acc-host-owner",
		Profile: model.AccountProfile{Email: "host-owner@example.com", Name: "Host Owner", Tier: model.TierPro},
		Tokens:  model.OAuthTokens{AccessToken: "at-owner", RefreshToken: "rt-owner", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()},
		Status:  model.AccountStatusActive,
	}
	if err := svc.accountStore.SaveAccount(hostOwner); err != nil {
		t.Fatalf("SaveAccount hostOwner: %v", err)
	}
	geminiFam := "gemini"
	claudeFam := "claude"
	if err := svc.accountStore.SaveQuotaSnapshot(hostOwner.ID, model.AccountQuotaSnapshot{
		AccountID: hostOwner.ID,
		Groups: []model.QuotaGroup{
			{
				ID:     "gemini",
				Family: geminiFam,
				Buckets: []model.ModelQuotaInfo{
					{ID: "gemini-5h", Family: &geminiFam, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.824},
				},
			},
			{
				ID:          "claude",
				DisplayName: "Claude",
				Family:      claudeFam,
				Buckets: []model.ModelQuotaInfo{
					{ID: "claude-5h", DisplayName: "Claude", Family: &claudeFam, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.355},
				},
			},
		},
	}); err != nil {
		t.Fatalf("SaveQuotaSnapshot hostOwner: %v", err)
	}
	svc.hostAccountSync.RecordObservedHostEmail(model.HostTypeApp, "host-owner@example.com")

	var refreshTriggered []string
	svc.hud.SetDirectQuotaHookForTest(func(accountID string, _ time.Time) {
		refreshTriggered = append(refreshTriggered, accountID)
	})

	const pureDirectConv = "88888888-8888-4888-8888-888888888888"
	pureDBPath := filepath.Join(paths.SharedRuntimeDir(), "conversations", pureDirectConv+".db")
	createTestSessionDB(t, pureDBPath, [][]byte{
		encodeTestGenMetadataBlob("gemini-4-carbon-high", 357000, 0, 355000, 0, 995),
	}, 5)

	// 首次加载纯直连会话：展示当前登录账号与 Carbon(Gemini 池) 5h 82.40%，不触发额外上游刷新
	rawDirectCarbon, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1",
		`{"action":"get_metrics","conversationId":"`+pureDirectConv+`","domContextWindow":"512K","domModelLabel":"Gemini 4 Carbon High"}`)
	if err != nil {
		t.Fatalf("get_metrics pureDirectConv carbon: %v", err)
	}
	var mDirectCarbon model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawDirectCarbon), &mDirectCarbon); err != nil {
		t.Fatalf("unmarshal mDirectCarbon: %v", err)
	}
	if mDirectCarbon.Routing == nil ||
		mDirectCarbon.Routing.Strategy != "" ||
		mDirectCarbon.Routing.StrategyLabel != "" ||
		mDirectCarbon.Routing.IsRelayed ||
		mDirectCarbon.Routing.AccountEmail != "host-owner@example.com" ||
		mDirectCarbon.Routing.QuotaBadge != "5h 82.40%" ||
		mDirectCarbon.Routing.DisplayModel != "gemini-4-carbon-high" {
		t.Fatalf("expected direct host account + 5h 82.40%% + carbon model without strategy tag, got %+v", mDirectCarbon.Routing)
	}
	if len(refreshTriggered) != 0 {
		t.Fatalf("opening existing session must not trigger upstream quota refresh, got %v", refreshTriggered)
	}

	// 直连状态下切换左下角模型为 Claude Sonnet 4 High：额度实时联动至 Claude 池 5h 35.50%
	rawDirectClaude, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1",
		`{"action":"get_metrics","conversationId":"`+pureDirectConv+`","domContextWindow":"512K","domModelLabel":"Claude Sonnet 4 High"}`)
	if err != nil {
		t.Fatalf("get_metrics pureDirectConv claude: %v", err)
	}
	var mDirectClaude model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawDirectClaude), &mDirectClaude); err != nil {
		t.Fatalf("unmarshal mDirectClaude: %v", err)
	}
	if mDirectClaude.Routing == nil ||
		mDirectClaude.Routing.AccountEmail != "host-owner@example.com" ||
		mDirectClaude.Routing.QuotaBadge != "5h 35.50%" ||
		mDirectClaude.Routing.DisplayModel != "claude-sonnet-4-high" {
		t.Fatalf("expected Claude pool quota 5h 35.50%% on model switch, got %+v", mDirectClaude.Routing)
	}
	if len(refreshTriggered) != 0 {
		t.Fatalf("switching model selector must not trigger upstream quota refresh, got %v", refreshTriggered)
	}

	// 直连新增一轮完成生成（1 轮 -> 2 轮）：触发 1 次按需配额刷新，且 60s 冷却内不重复触发
	time.Sleep(15 * time.Millisecond)
	_ = os.Remove(pureDBPath)
	createTestSessionDB(t, pureDBPath, [][]byte{
		encodeTestGenMetadataBlob("claude-sonnet-4-high", 357000, 0, 355000, 0, 995),
		encodeTestGenMetadataBlob("claude-sonnet-4-high", 362000, 0, 358000, 0, 1200),
	}, 6)
	if _, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1",
		`{"action":"get_metrics","conversationId":"`+pureDirectConv+`","domContextWindow":"512K","domModelLabel":"Claude Sonnet 4 High"}`); err != nil {
		t.Fatalf("get_metrics after new direct turn: %v", err)
	}
	if len(refreshTriggered) != 1 || refreshTriggered[0] != hostOwner.ID {
		t.Fatalf("expected exactly 1 on-demand quota refresh for %s after new direct turn, got %v", hostOwner.ID, refreshTriggered)
	}
	// 冷却期内再次拉取不重复触发
	_, _ = svc.composer().Handle(context.Background(), model.HostTypeApp, "t1",
		`{"action":"get_metrics","conversationId":"`+pureDirectConv+`","domContextWindow":"512K"}`)
	if len(refreshTriggered) != 1 {
		t.Fatalf("expected cooldown to suppress duplicate direct quota refresh, got %v", refreshTriggered)
	}

	// 配额刷新提交后自动向 HUD 广播刷新信标
	drainHUDPushChan(svc.hud.PushCh())
	svc.quotaService.EmitQuotaUpdated(model.QuotaUpdateEvent{
		AccountID: hostOwner.ID,
		Email:     hostOwner.Profile.Email,
	})
	if !waitForHUDPush(svc.hud.PushCh(), "", 300*time.Millisecond) {
		t.Fatal("expected EmitQuotaUpdated to enqueue HUD refresh beacon")
	}

	// 5. Antigravity App 2.34+ 从未经过网关（无 ObservedHostEmail、无 state.vscdb），
	// 仅在系统凭据库（Keychain / Credential Manager）持有登录凭据时，同样能识别当前账号与额度
	svc2, paths2 := newTestStudioServiceForCDP(t)
	proxySrv2 := proxy.NewServer(svc2.configStore, svc2.accountStore, svc2.activityStore, svc2.accountPool, svc2.pricing.Catalog, nil)
	t.Cleanup(func() { _ = proxySrv2.Stop() })
	appSvc := NewStudioServiceWithDependencies(
		svc2.configStore,
		svc2.accountStore,
		svc2.activityStore,
		svc2.accountPool,
		proxySrv2,
		StudioServiceDependencies{
			Paths:                 paths2,
			SystemCredentialStore: fakeSystemCredStoreForTest{payload: []byte(account.BuildCredentialPayload(hostOwner, true))},
			EventBus:              svc2.eventBus,
			PricingCatalog:        svc2.pricing.Catalog,
		},
	)
	isolateTestHostProcesses(appSvc.hostManager)
	t.Cleanup(func() { CloseStudioService(appSvc) })

	if err := appSvc.accountStore.SaveAccount(hostOwner); err != nil {
		t.Fatalf("appSvc SaveAccount: %v", err)
	}
	if err := appSvc.accountStore.SaveQuotaSnapshot(hostOwner.ID, model.AccountQuotaSnapshot{
		AccountID: hostOwner.ID,
		Groups: []model.QuotaGroup{{
			ID:     "gemini",
			Family: geminiFam,
			Buckets: []model.ModelQuotaInfo{
				{ID: "gemini-5h", Family: &geminiFam, Window: model.QuotaWindowFiveHour, RemainingFraction: 0.7615},
			},
		}},
	}); err != nil {
		t.Fatalf("appSvc SaveQuotaSnapshot: %v", err)
	}

	appDBPath := filepath.Join(paths2.SharedRuntimeDir(), "conversations", pureDirectConv+".db")
	createTestSessionDB(t, appDBPath, [][]byte{
		encodeTestGenMetadataBlob("gemini-4-carbon-high", 120000, 0, 110000, 0, 600),
	}, 2)

	rawAppKeychain, err := appSvc.composer().Handle(context.Background(), model.HostTypeApp, "t1",
		`{"action":"get_metrics","conversationId":"`+pureDirectConv+`","domContextWindow":"512K","domModelLabel":"Gemini 4 Carbon High"}`)
	if err != nil {
		t.Fatalf("get_metrics keychain app: %v", err)
	}
	var mAppKeychain model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawAppKeychain), &mAppKeychain); err != nil {
		t.Fatalf("unmarshal mAppKeychain: %v", err)
	}
	if mAppKeychain.Routing == nil ||
		mAppKeychain.Routing.AccountEmail != "host-owner@example.com" ||
		mAppKeychain.Routing.QuotaBadge != "5h 76.15%" ||
		mAppKeychain.Routing.DisplayModel != "gemini-4-carbon-high" {
		t.Fatalf("expected Antigravity App keychain credential fallback to show host-owner@example.com + 5h 76.15%%, got %+v", mAppKeychain.Routing)
	}
}

func TestComposerHUDDecisionReasonCodePriority(t *testing.T) {
	svc, _ := newTestStudioServiceForCDP(t)

	// 1. 携带自定义前缀且同时带 decision_reason_code 时，应优先按 ReasonCode 翻译
	zhReason, zhKey := hud.FormatDecisionReason(
		model.ReasonPrimaryUnavailableFailover,
		"[custom-prefix] Primary unavailable; failover relayed to optimal backup account",
		"backup@example.com",
		true,
		"",
		0,
		true,
		"zh-CN",
	)
	if zhReason != "主账号暂不可用，切至备用账号：backup@example.com" {
		t.Fatalf("zhReason = %q", zhReason)
	}
	enReason, enKey := hud.FormatDecisionReason(
		model.ReasonPrimaryUnavailableFailover,
		"[custom-prefix] arbitrary changed raw reason",
		"backup@example.com",
		true,
		"",
		1,
		true,
		"en-US",
	)
	if enKey != "routeFailover" || zhKey != enKey {
		t.Fatalf("inconsistent HUD decision keys %q and %q", zhKey, enKey)
	}
	if enReason != "Primary unavailable, failed over to: backup@example.com (retried 1 time)" {
		t.Fatalf("enReason = %q", enReason)
	}

	// 2. ReasonRelayDisabledKeepHost 应识别为官方直连（不依赖英文前缀）
	if label := hud.FormatRoutingStrategyLabel("", true, "", model.ReasonRelayDisabledKeepHost, "custom raw", "zh-CN"); label != "官方直连" {
		t.Fatalf("relay disabled zh label = %q", label)
	}
	if label := hud.FormatRoutingStrategyLabel("", false, "", model.ReasonRelayDisabledKeepHost, "custom raw", "en-US"); label != "Official Direct" {
		t.Fatalf("relay disabled en label = %q", label)
	}

	// 3. 在途会话结构化 DecisionReasonCode 透传到 buildComposerHUDRoutingFromSession
	sessRouting := hud.BuildRoutingFromSession(nil, &model.ActiveSessionNodeState{
		AccountEmail: "pref@example.com",
		IsOfficial:   true,
		SessionAttribution: model.SessionAttribution{
			IsRelayed:          true,
			RoutingStrategy:    model.StrategyStickySession,
			DecisionReasonCode: model.ReasonStickyTempModelPermission,
			DecisionReason:     "[custom-prefix] Temporary account for model-scoped permission; sticky binding preserved",
		},
	}, "", "zh-CN")
	if sessRouting == nil || sessRouting.DecisionReason != "当前模型权限临时切号（保留原绑定）：pref@example.com" {
		t.Fatalf("unexpected session routing: %+v", sessRouting)
	}

	// 4. Activity JSON 中同时包含 decision_reason_code 与前缀文案时，优先按 code 映射
	const convCode = "conv-reason-code-01"
	extraJSON := `{"decision_reason_code":"RESET_FIRST_EARLIEST_WEEKLY","decision_reason":"[custom-prefix] Selected by earliest weekly reset priority"}`
	if _, err := svc.activityStore.DB().Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			model_id, is_official_passthrough, session_id, is_subagent,
			routed_account_id, routed_account_email, routing_strategy, is_relayed,
			extra_metadata_json
		) VALUES (
			'reason-code-turn-1', ?, 'POST', '/v1/generateContent', 200, 1200,
			'gemini-3-pro', 1, ?, 0,
			'acc-1', 'urgent@example.com', 'RESET_FIRST', 1, ?
		)
	`, time.Now().UnixMilli(), convCode, extraJSON); err != nil {
		t.Fatalf("insert reason code row: %v", err)
	}
	rawResp, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "t-code", `{"action":"get_metrics","conversationId":"`+convCode+`"}`)
	if err != nil {
		t.Fatalf("get_metrics convCode: %v", err)
	}
	var mCode model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawResp), &mCode); err != nil {
		t.Fatalf("unmarshal mCode: %v", err)
	}
	if mCode.Routing == nil || mCode.Routing.DecisionReason != "按周额度重置时间优先分配给 urgent@example.com" {
		t.Fatalf("unexpected activity reason-code routing: %+v", mCode.Routing)
	}
}
