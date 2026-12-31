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
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/sqliteutil"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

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
	svc.pricing.Catalog = store.NewPricingCatalogFromJSON([]byte(pricingJSON))

	// 1. L1 多轮整体均值兜底：第 3 轮缺失 TTFT/耗时/TPS 且存在限流失败记录时，只取有效成功轮次的会话均值（不被 429 短延迟拉低）
	const convTPS = "conv-tps-backtrack-01"
	db := svc.activityStore.DB()
	for _, row := range []struct {
		id     string
		ts     int64
		status int
		dur    int64
		ttft   int64
		tps    float64
		inTok  int
		crTok  int
		outTok int
	}{
		{"turn-a", 1000, 200, 1000, 200, 60.0, 1000, 200, 120},
		{"turn-a2", 1500, 200, 3000, 400, 100.0, 1800, 400, 180},
		{"turn-b", 2000, 200, 0, 0, 0.0, 2200, 800, 5},
		{"turn-err", 2500, 429, 20, 0, 0.0, 2200, 800, 0},
	} {
		ttftVal := &row.ttft
		if row.ttft == 0 {
			ttftVal = nil
		}
		var speedVer *int
		if row.tps > 0 {
			speedVer = new(5)
		}
		if _, err := db.Exec(`
			INSERT INTO activity_logs (
				id, timestamp, method, path, status_code, duration_ms,
				first_token_ms, tokens_per_second, speed_metrics_version,
				input_tokens, output_tokens, cache_read_tokens,
				model_id, is_official_passthrough, session_id, is_subagent
			) VALUES (?, ?, 'POST', '/v1/generateContent', ?, ?, ?, ?, ?, ?, ?, ?, 'gemini-3-flash', 1, ?, 0)
		`, row.id, row.ts, row.status, row.dur, ttftVal, row.tps, speedVer, row.inTok, row.outTok, row.crTok, convTPS); err != nil {
			t.Fatalf("insert %s: %v", row.id, err)
		}
	}
	resJSON, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convTPS+`"}`)
	if err != nil {
		t.Fatalf("get_metrics convTPS: %v", err)
	}
	var mTPS model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(resJSON), &mTPS); err != nil {
		t.Fatalf("unmarshal mTPS: %v", err)
	}
	if mTPS.Performance == nil || mTPS.Performance.LogID != "turn-b" ||
		!mTPS.Performance.FirstTokenFallbackUsed || mTPS.Performance.FirstTokenMs == nil || *mTPS.Performance.FirstTokenMs != 300 ||
		!mTPS.Performance.DurationFallbackUsed || mTPS.Performance.DurationMs == nil || *mTPS.Performance.DurationMs != 2000 ||
		!mTPS.Performance.TpsFallbackUsed || mTPS.Performance.TokensPerSecond == nil || math.Abs(*mTPS.Performance.TokensPerSecond-80.0) > 0.01 {
		t.Fatalf("expected session averages (ttft=300 dur=2000 tps=80.0) with all fallback flags=true, got %+v", mTPS.Performance)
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

	dbResJSON, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "t2", `{"action":"get_metrics","conversationId":"`+convDB+`","domContextWindow":"900K"}`)
	if err != nil {
		t.Fatalf("get_metrics convDB: %v", err)
	}
	var mDB model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(dbResJSON), &mDB); err != nil {
		t.Fatalf("unmarshal mDB: %v", err)
	}
	if mDB.SourceKind != "session_db" || mDB.SourceLabel != "本地记录" || mDB.Context == nil {
		t.Fatalf("expected session_db source, got %+v", mDB)
	}
	if mDB.Context.UsedTokens != 6650 || mDB.Context.LimitTokens != 0 || mDB.Context.PhysicalContextLimit != 900000 || mDB.Context.StepsCount != 2 {
		t.Fatalf("unexpected L2b context metrics: %+v", mDB.Context)
	}
	// 精确校验 L2b session_db 费用（不得对 Reasoning Token 双重计费）：
	// Turn1: (1000*2 + 500*0.2 + 100*10) / 1e6 = 0.0031
	// Turn2: (2000*2 + 500*0.5 + 4000*0.2 + 150*10 + 50*10) / 1e6 = 0.00705
	// Total: 0.01015
	if mDB.Performance == nil ||
		math.Abs(mDB.Performance.EstimatedCostUsd-0.00705) > 1e-9 ||
		math.Abs(mDB.Performance.SessionCostUsd-0.01015) > 1e-9 ||
		mDB.Performance.SessionTotalTokens <= 0 || mDB.Performance.SessionStepsCount != 2 ||
		mDB.Performance.SessionInputTokens != 3000 || mDB.Performance.SessionCacheWriteTokens != 500 ||
		mDB.Performance.SessionCacheReadTokens != 4500 || mDB.Performance.SessionReasoningTokens != 50 ||
		mDB.Performance.SessionOutputTokens != 300 {
		t.Fatalf("expected exact non-double-counted pricing cost (0.00705 / 0.01015), session token breakdown and steps_count=2 for L2b session_db, got %+v", mDB.Performance)
	}
	if mDB.Routing != nil && (mDB.Routing.Strategy != "" || mDB.Routing.StrategyLabel != "" || strings.Contains(mDB.Routing.DecisionReason, "未经")) {
		t.Fatalf("expected no bypass/未经网关 routing hint on L2b session_db, got %+v", mDB.Routing)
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

	staleJSON, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "t3", `{"action":"get_metrics","conversationId":"`+convStale+`"}`)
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

	// 4. Magpie 的物理库只含响应模型名，网关记录携带真实 BYOK 上限与压缩阈值；
	// 会话完成后回退至 L2b 时仍须使用该上限，而非按响应名称推断为 128K。
	const convMagpie = "conv-magpie-response-01"
	const requestedModel = "byok-group-auto-deepseek-test-max"
	const responseModel = "raccoon/sn-deepseek-v4-1-flash"
	bindingID := "magpie-binding"
	physicalLimit := int64(1_000_000)
	if err := svc.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.ModelRouteVariants = []model.ModelRouteVariant{{
			VariantID: "magpie-variant", BindingID: &bindingID, CatalogModelID: requestedModel,
			RuntimeModelID: "MODEL_PLACEHOLDER_M870", Enabled: true,
		}}
		cfg.ProviderModelBindings = []model.ProviderModelBinding{{
			BindingID: bindingID, ProviderModelID: "group/auto-deepseek", Source: "byok",
			TokenLimits: model.ModelTokenLimits{ContextWindow: &physicalLimit}, Enabled: true,
		}}
		cfg.CompressionPolicyAssignments = []model.ModelCompressionPolicyAssignment{{
			TargetType: model.CompressionTargetProviderBinding, TargetID: bindingID,
			Policy: model.ModelCompressionPolicy{Enabled: true, MaxTokenLimit: 500_000, TokenThreshold: 270_000, MaxOutputTokens: 16_384},
		}}
		return nil
	}); err != nil {
		t.Fatalf("configure Magpie BYOK fixture: %v", err)
	}

	magpieOldTs := time.Now().Add(-2 * time.Minute).UnixMilli()
	identityJSON := `{"requested_model_id":"` + requestedModel + `","response_model_id":"` + responseModel + `"}`
	if _, err := db.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			input_tokens, output_tokens, cache_read_tokens,
			model_id, model_identity_json, provider_name, is_official_passthrough, session_id, is_subagent
		) VALUES ('magpie-gateway-turn', ?, 'POST', '/v1internal:streamGenerateContent', 200, 300,
			3000, 50, 297000, ?, ?, 'Magpie', 0, ?, 0)
	`, magpieOldTs, requestedModel, identityJSON, convMagpie); err != nil {
		t.Fatalf("insert Magpie gateway row: %v", err)
	}
	magpieDBPath := filepath.Join(paths.SharedRuntimeDir(), "conversations", convMagpie+".db")
	createTestSessionDB(t, magpieDBPath, [][]byte{
		encodeTestGenMetadataBlob(responseModel, 50000, 0, 300000, 0, 200),
	}, 1)
	magpieJSON, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "t4", `{"action":"get_metrics","conversationId":"`+convMagpie+`"}`)
	if err != nil {
		t.Fatalf("get_metrics Magpie: %v", err)
	}
	var mMagpie model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(magpieJSON), &mMagpie); err != nil {
		t.Fatalf("unmarshal Magpie HUD: %v", err)
	}
	if mMagpie.SourceKind != "session_db" || mMagpie.Context == nil || mMagpie.Context.UsedTokens != 350200 ||
		mMagpie.Context.LimitTokens != 500000 || mMagpie.Context.PhysicalContextLimit != 1000000 ||
		mMagpie.Context.CompressionThreshold != 270000 || mMagpie.Context.LimitKind != "custom_compression" ||
		mMagpie.Context.UsedPercent != 70 {
		t.Fatalf("expected Magpie L2b 350.2K/500K with 270K threshold instead of generic 128K, got ctx=%+v source=%q", mMagpie.Context, mMagpie.SourceKind)
	}
	// 路由归因与展示模型同样必须沿用网关记录，不能退化为上游响应名。
	if mMagpie.Routing == nil || mMagpie.Routing.IsOfficial ||
		mMagpie.Routing.RequestedModelID != requestedModel || mMagpie.Routing.ProviderName != "Magpie" {
		t.Fatalf("expected Magpie gateway routing to be inherited on L2b fallback, got %+v", mMagpie.Routing)
	}
	if mMagpie.Context.ModelID != requestedModel || mMagpie.Performance == nil || mMagpie.Performance.ModelID != requestedModel {
		t.Fatalf("expected Studio model identity to replace upstream response name, got ctx=%q perf=%+v", mMagpie.Context.ModelID, mMagpie.Performance)
	}
}

func TestComposerHUDSessionDBTimingIncrementalAndUndo(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)
	const convID = "conv-db-inc-001"
	dbPath := filepath.Join(paths.SharedRuntimeDir(), "conversations", convID+".db")

	// 第 1 轮 500ms TTFT + 2000ms 流输出 200 tokens (100 tok/s)；第 2 轮极短流 100ms 应回落会话均值 100 tok/s
	createTestSessionDB(t, dbPath, [][]byte{
		encodeTestGenMetadataBlobWithTiming("custom-db-model", 1000, 0, 500, 0, 200, 500, 2000),
		encodeTestGenMetadataBlobWithTiming("custom-db-model", 2000, 0, 500, 0, 20, 300, 100),
	}, 2)

	res1, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "t-db1", `{"action":"get_metrics","conversationId":"`+convID+`"}`)
	if err != nil {
		t.Fatalf("get_metrics db1: %v", err)
	}
	var m1 model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(res1), &m1); err != nil {
		t.Fatalf("unmarshal m1: %v", err)
	}
	if m1.Performance == nil || m1.Performance.FirstTokenMs == nil || *m1.Performance.FirstTokenMs != 400 {
		t.Fatalf("expected L2b avg TTFT=400ms, got %+v", m1.Performance)
	}
	if m1.Performance.TokensPerSecond == nil || math.Abs(*m1.Performance.TokensPerSecond-100.0) > 0.1 || !m1.Performance.TpsFallbackUsed {
		t.Fatalf("expected <250ms burst filtered and fallback TPS=100.0, got %+v", m1.Performance)
	}

	// 追加第 3 轮验证增量游标合并
	rawDB, err := sqliteutil.Open(dbPath, sqliteutil.WriteTimeout)
	if err != nil {
		t.Fatalf("open raw db append: %v", err)
	}
	blob3 := encodeTestGenMetadataBlobWithTiming("custom-db-model", 3000, 0, 1000, 0, 400, 600, 2000)
	if _, err := rawDB.Exec(`INSERT INTO gen_metadata (idx, data) VALUES (2, ?)`, blob3); err != nil {
		t.Fatalf("insert row 2: %v", err)
	}
	_ = rawDB.Close()

	res2, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "t-db2", `{"action":"get_metrics","conversationId":"`+convID+`"}`)
	if err != nil {
		t.Fatalf("get_metrics db2: %v", err)
	}
	var m2 model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(res2), &m2); err != nil {
		t.Fatalf("unmarshal m2: %v", err)
	}
	if m2.Context == nil || m2.Context.UsedTokens != 4400 {
		t.Fatalf("expected incremental context 4400, got %+v", m2.Context)
	}
	if m2.Performance == nil || m2.Performance.TokensPerSecond == nil || math.Abs(*m2.Performance.TokensPerSecond-200.0) > 0.1 || m2.Performance.TpsFallbackUsed {
		t.Fatalf("expected latest turn TPS=200.0 with TpsFallbackUsed=false, got %+v", m2.Performance)
	}
	if m2.Performance.FirstTokenMs == nil || *m2.Performance.FirstTokenMs != 467 || !m2.Performance.FirstTokenFallbackUsed {
		t.Fatalf("expected incremental 3-turn avg TTFT=467ms with FirstTokenFallbackUsed=true, got %+v", m2.Performance)
	}

	// 追加第 3 条有效之后再追加极短流，验证增量累计后 AvgTPS = (100+200)/2 = 150.0 回退
	rawDBBurst, err := sqliteutil.Open(dbPath, sqliteutil.WriteTimeout)
	if err != nil {
		t.Fatalf("open raw db burst: %v", err)
	}
	blobBurst := encodeTestGenMetadataBlobWithTiming("custom-db-model", 3200, 0, 1000, 0, 15, 200, 80)
	if _, err := rawDBBurst.Exec(`INSERT INTO gen_metadata (idx, data) VALUES (3, ?)`, blobBurst); err != nil {
		t.Fatalf("insert row 3: %v", err)
	}
	_ = rawDBBurst.Close()

	resBurst, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "t-db-burst", `{"action":"get_metrics","conversationId":"`+convID+`"}`)
	if err != nil {
		t.Fatalf("get_metrics dbBurst: %v", err)
	}
	var mBurst model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(resBurst), &mBurst); err != nil {
		t.Fatalf("unmarshal mBurst: %v", err)
	}
	if mBurst.Performance == nil || mBurst.Performance.TokensPerSecond == nil || math.Abs(*mBurst.Performance.TokensPerSecond-150.0) > 0.1 || !mBurst.Performance.TpsFallbackUsed {
		t.Fatalf("expected incremental avg fallback TPS=150.0, got %+v", mBurst.Performance)
	}

	// 模拟 Undo 回滚删掉最后两行：游标检测到 MAX(idx) 缩小后自动重置全扫
	rawDB2, err := sqliteutil.Open(dbPath, sqliteutil.WriteTimeout)
	if err != nil {
		t.Fatalf("open raw db undo: %v", err)
	}
	if _, err := rawDB2.Exec(`DELETE FROM gen_metadata WHERE idx >= 1`); err != nil {
		t.Fatalf("delete rows for undo: %v", err)
	}
	_ = rawDB2.Close()

	res3, err := svc.composer().Handle(context.Background(), model.HostTypeIDE, "t-db3", `{"action":"get_metrics","conversationId":"`+convID+`"}`)
	if err != nil {
		t.Fatalf("get_metrics db3: %v", err)
	}
	var m3 model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(res3), &m3); err != nil {
		t.Fatalf("unmarshal m3: %v", err)
	}
	if m3.Context == nil || m3.Context.UsedTokens != 1700 {
		t.Fatalf("expected reset context 1700 after undo, got %+v", m3.Context)
	}
}

func TestSessionAndHUDStepCountUnified(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)
	runtimeDir := paths.SharedRuntimeDir()
	svc.sessionRootsOverride = []session.Root{{
		SourceType: model.SessionSourceStandaloneApp,
		RootDir:    runtimeDir,
	}}

	const convID = "12345678-1234-4234-8234-123456789012"
	sessionDBPath := filepath.Join(runtimeDir, "conversations", convID+".db")
	blobs := make([][]byte, 6)
	for i := range blobs {
		blobs[i] = encodeTestGenMetadataBlob("gemini-4-hydrogen", 1200, 0, 180, 0, 100)
	}
	createTestSessionDB(t, sessionDBPath, blobs, 3)

	// 追加非用户输入内部步骤（step_type=15 模型生成、132 工具执行），验证不会污染步数口径
	sessDB, err := sqliteutil.Open(sessionDBPath, sqliteutil.WriteTimeout)
	if err != nil {
		t.Fatalf("open session db for internal steps: %v", err)
	}
	for i := 3; i < 23; i++ {
		stType := 15
		if i%2 == 0 {
			stType = 132
		}
		if _, err := sessDB.Exec(`INSERT INTO steps (idx, step_type) VALUES (?, ?)`, i, stType); err != nil {
			sessDB.Close()
			t.Fatalf("insert internal step %d: %v", i, err)
		}
	}
	sessDB.Close()

	// 写入膨胀的宿主摘要步数（420 步），网关只补抓其中 2 条主请求（验证会话列表与 HUD 均能补齐 .db 的 6 次模型调用）
	sumDB, err := sqliteutil.Open(filepath.Join(runtimeDir, "conversation_summaries.db"), sqliteutil.WriteTimeout)
	if err != nil {
		t.Fatalf("open conversation_summaries.db: %v", err)
	}
	if _, err := sumDB.Exec(`CREATE TABLE conversation_summaries (conversation_id TEXT, title TEXT, preview TEXT, step_count INTEGER, last_modified_time TEXT, workspace_uris TEXT, source TEXT);
		INSERT INTO conversation_summaries VALUES (?, 'Unified Steps Test', '', 420, '2026-11-14T08:00:00Z', '["file:///tmp/ws"]', 'antigravity')`, convID); err != nil {
		sumDB.Close()
		t.Fatalf("insert summary row: %v", err)
	}
	sumDB.Close()

	actDB := svc.activityStore.DB()
	nowMs := time.Now().UnixMilli()
	for i := 0; i < 2; i++ {
		if _, err := actDB.Exec(`
			INSERT INTO activity_logs (
				id, timestamp, method, path, status_code, duration_ms,
				input_tokens, output_tokens, cache_read_tokens,
				model_id, is_official_passthrough, session_id, is_subagent
			) VALUES (?, ?, 'POST', '/v1/generateContent', 200, 1200, 1200, 180, 0, 'gemini-4-hydrogen', 1, ?, 0)
		`, fmtID("req", i), nowMs+int64(i), convID); err != nil {
			t.Fatalf("insert activity_logs row %d: %v", i, err)
		}
	}

	items, err := svc.GetSessions(model.SessionFilter{SortOrder: model.SessionSortOrderRecent})
	if err != nil || len(items) != 1 {
		t.Fatalf("GetSessions = %+v, %v", items, err)
	}
	if items[0].StepCount != 3 || items[0].ModelCallCount != 6 {
		t.Fatalf("expected Sessions list StepCount=3 & ModelCallCount=6, got step=%d calls=%d", items[0].StepCount, items[0].ModelCallCount)
	}

	rawHUD, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+convID+`"}`)
	if err != nil {
		t.Fatalf("get_metrics unified steps: %v", err)
	}
	var mHUD model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawHUD), &mHUD); err != nil {
		t.Fatalf("unmarshal mHUD: %v", err)
	}
	if mHUD.Context == nil || mHUD.Context.StepsCount != 3 {
		t.Fatalf("expected HUD Context.StepsCount=3, got %+v", mHUD.Context)
	}
	if mHUD.Performance == nil || mHUD.Performance.SessionStepsCount != 3 || mHUD.Performance.SessionRequestCount != 6 {
		t.Fatalf("expected HUD SessionStepsCount=3 & SessionRequestCount=6, got %+v", mHUD.Performance)
	}
}

func TestStudioOverviewIgnoresUnproxiedSessions(t *testing.T) {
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

	convDir := filepath.Join(paths.SharedRuntimeDir(), "conversations")
	if err := os.MkdirAll(convDir, 0o755); err != nil {
		t.Fatalf("mkdir conversations dir: %v", err)
	}
	createStepsDB := func(convID string, rows []struct {
		idx      int
		stepType int
		status   int
		meta     []byte
	}) {
		t.Helper()
		dbPath := filepath.Join(convDir, convID+".db")
		db, err := sqliteutil.Open(dbPath, sqliteutil.WriteTimeout)
		if err != nil {
			t.Fatalf("open db %s: %v", convID, err)
		}
		defer db.Close()
		for _, stmt := range []string{
			`CREATE TABLE steps (idx INTEGER PRIMARY KEY, step_type INTEGER NOT NULL DEFAULT 0, status INTEGER NOT NULL DEFAULT 0, metadata BLOB)`,
			`CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB, size INTEGER NOT NULL DEFAULT 0)`,
		} {
			if _, err := db.Exec(stmt); err != nil {
				t.Fatalf("init db schema %s: %v", convID, err)
			}
		}
		for _, r := range rows {
			if _, err := db.Exec(`INSERT INTO steps (idx, step_type, status, metadata) VALUES (?, ?, ?, ?)`, r.idx, r.stepType, r.status, r.meta); err != nil {
				t.Fatalf("insert step %s/%d: %v", convID, r.idx, err)
			}
		}
	}

	nowMs := time.Now().UnixMilli()
	actDB := svc.activityStore.DB()

	// 1. 从未走过网关的直连会话，Studio Overview 不得有任何活跃响应
	const pureDirectConv = "11111111-1111-4111-8111-111111111111"
	createStepsDB(pureDirectConv, []struct {
		idx      int
		stepType int
		status   int
		meta     []byte
	}{
		{1, 14, 3, makeStepMetadataProto(nowMs-5000, "")},
		{2, 15, 3, makeStepMetadataProto(nowMs-4000, "")},
		{3, 132, 2, makeStepMetadataProto(nowMs-1000, "edit_file")},
	})

	// 2. 老 200 请求后接了一个新的绕过网关的模型轮次（step_type=15 在老网关请求结束后才发起）
	const bypassedTurnConv = "22222222-2222-4222-8222-222222222222"
	if _, err := actDB.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			model_id, is_official_passthrough, session_id, is_subagent, client_source
		) VALUES ('gw-old-200', ?, 'POST', '/v1/generateContent', 200, 1500, 'gemini-4-argon-high', 1, ?, 0, 'antigravity_app')
	`, nowMs-60000, bypassedTurnConv); err != nil {
		t.Fatalf("insert gw-old-200: %v", err)
	}
	createStepsDB(bypassedTurnConv, []struct {
		idx      int
		stepType int
		status   int
		meta     []byte
	}{
		{1, 15, 3, makeStepMetadataProto(nowMs-60000, "")},
		{2, 15, 3, makeStepMetadataProto(nowMs-2000, "")},
		{3, 132, 2, makeStepMetadataProto(nowMs-500, "edit_file")},
	})

	// 3. 老 200 请求之后最新一条网关记录为 429 限流失败，不得跨越失败记录沿用老 200
	const failedAfterConv = "33333333-3333-4333-8333-333333333333"
	if _, err := actDB.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			model_id, is_official_passthrough, session_id, is_subagent, client_source
		) VALUES
		('gw-earlier-200', ?, 'POST', '/v1/generateContent', 200, 1000, 'gemini-4-argon-high', 1, ?, 0, 'antigravity_app'),
		('gw-latest-429', ?, 'POST', '/v1/generateContent', 429, 20, 'gemini-4-argon-high', 1, ?, 0, 'antigravity_app')
	`, nowMs-60000, failedAfterConv, nowMs-5000, failedAfterConv); err != nil {
		t.Fatalf("insert failedAfterConv logs: %v", err)
	}
	createStepsDB(failedAfterConv, []struct {
		idx      int
		stepType int
		status   int
		meta     []byte
	}{
		{1, 15, 3, nil},
		{2, 132, 2, makeStepMetadataProto(nowMs-500, "edit_file")},
	})

	// 4. 当前未进 InFlightRegistry 的 step_type=15（模型思考）表明走直连，不得在 Overview 冒出
	const unproxiedThinkingConv = "44444444-4444-4444-8444-444444444444"
	if _, err := actDB.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			model_id, is_official_passthrough, session_id, is_subagent, client_source
		) VALUES ('gw-prev-200', ?, 'POST', '/v1/generateContent', 200, 1000, 'gemini-4-argon-high', 1, ?, 0, 'antigravity_app')
	`, nowMs-10000, unproxiedThinkingConv); err != nil {
		t.Fatalf("insert gw-prev-200: %v", err)
	}
	createStepsDB(unproxiedThinkingConv, []struct {
		idx      int
		stepType int
		status   int
		meta     []byte
	}{
		{1, 15, 2, makeStepMetadataProto(nowMs-1000, "")},
	})

	svc.hud.InvalidateLocalStepCandidates()
	ov, err := svc.GetOverviewData()
	if err != nil {
		t.Fatalf("GetOverviewData: %v", err)
	}
	if len(ov.TopologySessions) != 0 || ov.ActiveChannelsCount != 0 {
		t.Fatalf("expected zero Studio UI active sessions for unproxied activity, got count=%d sessions=%+v", ov.ActiveChannelsCount, ov.TopologySessions)
	}

	// 5. 合法走代理的续跑工具在 Host 为 MANAGED 时可显示；Host 切回 DIRECT（断开）后立即消失
	const managedConv = "55555555-5555-4555-8555-555555555555"
	if _, err := actDB.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			model_id, is_official_passthrough, session_id, is_subagent, client_source
		) VALUES ('gw-managed-200', ?, 'POST', '/v1/generateContent', 200, 1200, 'gemini-4-hydrogen', 1, ?, 0, 'antigravity_app')
	`, nowMs-3000, managedConv); err != nil {
		t.Fatalf("insert gw-managed-200: %v", err)
	}
	createStepsDB(managedConv, []struct {
		idx      int
		stepType int
		status   int
		meta     []byte
	}{
		{1, 15, 3, makeStepMetadataProto(nowMs-3050, "")},
		{2, 132, 2, makeStepMetadataProto(nowMs-1000, "edit_file")},
	})

	svc.hud.MarkHostIntegrationState(model.HostTypeApp, model.IntegrationManaged, svc.proxyServer, svc.cdpManager)
	ovManaged, err := svc.GetOverviewData()
	if err != nil {
		t.Fatalf("GetOverviewData managed: %v", err)
	}
	if len(ovManaged.TopologySessions) != 1 || ovManaged.TopologySessions[0].SessionID != managedConv {
		t.Fatalf("expected managed proxied follow-up tool session %s, got %+v", managedConv, ovManaged.TopologySessions)
	}

	svc.hud.MarkHostIntegrationState(model.HostTypeApp, model.IntegrationDirect, svc.proxyServer, svc.cdpManager)
	ovDirect, err := svc.GetOverviewData()
	if err != nil {
		t.Fatalf("GetOverviewData direct: %v", err)
	}
	if len(ovDirect.TopologySessions) != 0 || ovDirect.ActiveChannelsCount != 0 {
		t.Fatalf("expected Overview to clear immediately once host returns to DIRECT, got count=%d sessions=%+v", ovDirect.ActiveChannelsCount, ovDirect.TopologySessions)
	}
}
