package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/inflight"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hud"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/sqliteutil"
)

func buildTestBgTaskStepPayloads(toolName string, startedMs, bgMs int64, taskID, logPath, cmd string, isDaemon bool, summary string) ([]byte, []byte) {
	var tsStart []byte
	tsStart = appendProtoVarintField(tsStart, 1, uint64(startedMs/1000))
	tsStart = appendProtoVarintField(tsStart, 2, uint64((startedMs%1000)*1_000_000))
	var toolProto []byte
	toolProto = appendProtoBytesField(toolProto, 2, []byte(toolName))
	var meta []byte
	meta = appendProtoBytesField(meta, 1, tsStart)
	meta = appendProtoBytesField(meta, 4, toolProto)
	meta = appendProtoBytesField(meta, 32, tsStart)

	var tsBg []byte
	tsBg = appendProtoVarintField(tsBg, 1, uint64(bgMs/1000))
	tsBg = appendProtoVarintField(tsBg, 2, uint64((bgMs%1000)*1_000_000))
	var td []byte
	td = appendProtoBytesField(td, 1, []byte(taskID))
	if logPath != "" {
		td = appendProtoBytesField(td, 2, []byte("file://"+filepath.ToSlash(logPath)))
	}
	td = appendProtoBytesField(td, 4, []byte(cmd))
	if isDaemon {
		td = appendProtoVarintField(td, 6, 1)
	}
	td = appendProtoBytesField(td, 7, []byte(summary))
	td = appendProtoBytesField(td, 8, tsBg)
	return meta, td
}

func createTestBgConversationDB(t *testing.T, dbPath string) *sql.DB {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		t.Fatal(err)
	}
	db, err := sqliteutil.Open(dbPath, sqliteutil.WriteTimeout)
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`CREATE TABLE steps (idx INTEGER PRIMARY KEY, step_type INTEGER NOT NULL DEFAULT 0, status INTEGER NOT NULL DEFAULT 0, metadata BLOB, task_details BLOB)`,
		`CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB, size INTEGER NOT NULL DEFAULT 0)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			db.Close()
			t.Fatal(err)
		}
	}
	return db
}

func TestBackgroundTaskOverviewHUDTrayAndIsolation(t *testing.T) {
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

	runtimeDir := paths.SharedRuntimeDir()
	svc.sessionRootsOverride = []session.Root{{
		SourceType: model.SessionSourceStandaloneApp,
		RootDir:    runtimeDir,
	}}
	if err := svc.accountStore.SaveAccount(model.AccountInfo{
		ID:       "acc-bg-1",
		Status:   model.AccountStatusActive,
		IsActive: true,
		Profile:  model.AccountProfile{Email: "bg@example.com"},
		Tokens: model.OAuthTokens{
			AccessToken:     "test-access-token",
			ExpiryTimestamp: time.Now().Add(time.Hour).UnixMilli(),
		},
	}); err != nil {
		t.Fatalf("save account: %v", err)
	}
	if err := svc.accountStore.SaveQuotaSnapshot("acc-bg-1", model.AccountQuotaSnapshot{
		AccountID: "acc-bg-1",
		Groups: []model.QuotaGroup{
			{Family: "gemini", Buckets: []model.ModelQuotaInfo{{ID: "gemini-5h", Window: "5h", RemainingFraction: .82}}},
			{Family: "claude", Buckets: []model.ModelQuotaInfo{{ID: "claude-5h", Window: "5h", RemainingFraction: .16}}},
		},
	}); err != nil {
		t.Fatal(err)
	}

	const (
		proxyConv  = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
		directConv = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		bypassConv = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	)

	nowMs := time.Now().UnixMilli()
	// 故意让代理请求早于 15 分钟 cutoff（25 分钟前），验证 not_fully_idle 突破 15 分钟限制
	proxyTurnMs := nowMs - 25*60*1000
	proxyDurMs := int64(2000)
	if _, err := svc.activityStore.DB().Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			model_id, model_identity_json, is_official_passthrough, session_id, is_subagent,
			routed_account_id, routed_account_email, client_source,
			input_tokens, output_tokens
		) VALUES
			('bg-proxy-1', ?, 'POST', '/v1/generateContent', 200, ?, 'MODEL_PLACEHOLDER_M403',
			 '{"requested_model_id":"MODEL_PLACEHOLDER_M403","response_model_id":"claude-sonnet-4-6"}',
			 1, ?, 0, 'acc-bg-1', 'bg@example.com', 'Antigravity App', 0, 260),
			('bg-bypass-1', ?, 'POST', '/v1/generateContent', 200, ?, 'gemini-3-pro', NULL, 1, ?, 0, 'acc-bg-1', 'bg@example.com', 'Antigravity App', 1200, 180)
	`, proxyTurnMs, proxyDurMs, proxyConv, proxyTurnMs, proxyDurMs, bypassConv); err != nil {
		t.Fatalf("insert activity logs: %v", err)
	}

	sumPath := filepath.Join(runtimeDir, "conversation_summaries.db")
	sumDB, err := sqliteutil.Open(sumPath, sqliteutil.WriteTimeout)
	if err != nil {
		t.Fatal(err)
	}
	defer sumDB.Close()
	if _, err := sumDB.Exec(`
		CREATE TABLE conversation_summaries (
			conversation_id TEXT PRIMARY KEY,
			parent_conversation_id TEXT DEFAULT '',
			status TEXT DEFAULT '',
			not_fully_idle INTEGER DEFAULT 0,
			killed INTEGER DEFAULT 0,
			agent_name TEXT DEFAULT '',
			last_modified_time TEXT DEFAULT ''
		)
	`); err != nil {
		t.Fatal(err)
	}
	for _, cid := range []string{proxyConv, directConv, bypassConv} {
		if _, err := sumDB.Exec(
			`INSERT INTO conversation_summaries VALUES (?, '', 'CASCADE_RUN_STATUS_IDLE', 1, 0, '', ?)`,
			cid, time.Now().UTC().Format(time.RFC3339),
		); err != nil {
			t.Fatal(err)
		}
	}

	log1 := filepath.Join(runtimeDir, "task-3.log")
	log2 := filepath.Join(runtimeDir, "task-5.log")
	if err := os.WriteFile(log1, []byte("compiling...\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(log2, []byte("watching ci...\n"), 0644); err != nil {
		t.Fatal(err)
	}

	userTurnMeta := func(tsMs int64) []byte {
		var ts []byte
		ts = appendProtoVarintField(ts, 1, uint64(tsMs/1000))
		ts = appendProtoVarintField(ts, 2, uint64((tsMs%1000)*1_000_000))
		return appendProtoBytesField(nil, 1, ts)
	}

	// 1. 代理会话：运行中的后台任务 + 转后台后的 step_type=15 模型汇报回复
	proxyDBPath := filepath.Join(runtimeDir, "conversations", proxyConv+".db")
	proxyDB := createTestBgConversationDB(t, proxyDBPath)
	defer proxyDB.Close()
	// 后台任务仍在写库，但 gen_metadata 只记到了上一轮 Gemini。
	if _, err := proxyDB.Exec("INSERT INTO gen_metadata (idx, data) VALUES (1, ?)",
		encodeTestGenMetadataBlob("gemini-3-pro", 150, 0, 0, 0, 0)); err != nil {
		t.Fatal(err)
	}
	meta1, td1 := buildTestBgTaskStepPayloads("run_command", proxyTurnMs+500, proxyTurnMs+1500, proxyConv+"/task-3", log1, "task build", false, "Build macOS package")
	if _, err := proxyDB.Exec(
		`INSERT INTO steps (idx, step_type, status, metadata, task_details) VALUES (1, 14, 3, ?, NULL), (2, 15, 3, NULL, NULL), (3, 132, 2, ?, ?), (4, 15, 3, NULL, NULL)`,
		userTurnMeta(proxyTurnMs-1000), meta1, td1,
	); err != nil {
		t.Fatal(err)
	}

	// 2. 纯直连会话（无 activity_logs，且无 gen_metadata，验证 SourceKind="empty" 不会丢 HUD 芯片且绝不进 Overview）
	directDBPath := filepath.Join(runtimeDir, "conversations", directConv+".db")
	directDB := createTestBgConversationDB(t, directDBPath)
	defer directDB.Close()
	dMeta, dTD := buildTestBgTaskStepPayloads("run_command", nowMs-30_000, nowMs-25_000, directConv+"/task-3", log1, "cargo build", false, "Direct cargo build")
	if _, err := directDB.Exec(
		`INSERT INTO steps (idx, step_type, status, metadata, task_details) VALUES (1, 14, 3, ?, NULL), (3, 132, 2, ?, ?), (4, 15, 3, NULL, NULL)`,
		userTurnMeta(nowMs-35_000), dMeta, dTD,
	); err != nil {
		t.Fatal(err)
	}

	// 3. 代理后切直连绕过会话：新 step_type=14 晚于旧代理记录 >15s
	bypassDBPath := filepath.Join(runtimeDir, "conversations", bypassConv+".db")
	bypassDB := createTestBgConversationDB(t, bypassDBPath)
	defer bypassDB.Close()
	bMeta, bTD := buildTestBgTaskStepPayloads("run_command", nowMs-10_000, nowMs-8_000, bypassConv+"/task-3", log1, "make all", false, "Direct bypass build")
	if _, err := bypassDB.Exec(
		`INSERT INTO steps (idx, step_type, status, metadata, task_details) VALUES (1, 14, 3, ?, NULL), (3, 132, 2, ?, ?), (4, 15, 3, NULL, NULL)`,
		userTurnMeta(nowMs-15_000), bMeta, bTD,
	); err != nil {
		t.Fatal(err)
	}

	svc.hud.InvalidateLocalStepCandidates()
	ov, err := svc.GetOverviewData()
	if err != nil {
		t.Fatalf("GetOverviewData: %v", err)
	}
	if len(ov.TopologySessions) != 1 {
		t.Fatalf("expected only 1 proxied bg task node in Overview (direct & bypass excluded), got %+v", ov.TopologySessions)
	}
	node := ov.TopologySessions[0]
	if node.SessionID != proxyConv || node.ActionKind != "background_task" || node.ActionLabel != "后台任务" ||
		node.BackgroundTaskCount != 1 || node.ToolCallName != "" || node.ActionTarget != "Build macOS package" ||
		node.RequestID != "local_bg_"+proxyConv || node.AccountID != "acc-bg-1" || node.AccountEmail != "bg@example.com" ||
		!node.IsOfficial || node.FlowPhase != model.PhaseStreamingBack {
		t.Fatalf("unexpected overview bg node: %+v", node)
	}
	summary := svc.GetSummary()
	if ov.ActiveChannelsCount != 1 || summary.ActiveReqs != ov.ActiveChannelsCount {
		t.Fatalf("expected one active background task, got %d / %d", ov.ActiveChannelsCount, summary.ActiveReqs)
	}
	if summary.TodayRequests != ov.TotalRequestsToday || summary.AvgLatency != ov.AvgLatencyText ||
		summary.ProxyPort != ov.GatewayPort || summary.IsRunning != ov.IsGatewayRunning || summary.Strategy != ov.RoutingStrategyName {
		t.Fatal("summary and overview disagree on the same gateway state")
	}
	if quotaAccs := inflight.SessionActivity(ov.TopologySessions).IDs(svc.accountStore.AccountsSnapshotReadOnly()); len(quotaAccs) != 0 {
		t.Fatalf("expected background_task not to trigger quota polling, got %+v", quotaAccs)
	}

	// HUD 代理会话断言
	rawProxyHUD, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t-bg", `{"action":"get_metrics","conversationId":"`+proxyConv+`"}`)
	if err != nil {
		t.Fatalf("get_metrics proxyConv: %v", err)
	}
	var mProxy model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawProxyHUD), &mProxy); err != nil {
		t.Fatal(err)
	}
	if mProxy.Performance == nil || mProxy.Performance.Status != "streaming" || mProxy.Performance.ActionKind != "background_task" ||
		mProxy.Performance.ActionLabel != "后台任务" || mProxy.Performance.BackgroundTaskCount != 1 ||
		mProxy.Performance.ActionTarget != "Build macOS package" || mProxy.SourceKind == "empty" {
		t.Fatalf("unexpected proxy HUD metrics: %+v / %+v", mProxy, mProxy.Performance)
	}
	// 官方占位符尚未收录时，响应中的 Claude 型号仍能确定额度池。
	const wantBadge = "5h 16.00%"
	if node.QuotaBadgeText != wantBadge || mProxy.Performance.QuotaBadge != wantBadge ||
		mProxy.Routing == nil || mProxy.Routing.QuotaBadge != wantBadge {
		t.Errorf("want Claude quota %q, got overview=%q performance=%q routing=%+v", wantBadge, node.QuotaBadgeText, mProxy.Performance.QuotaBadge, mProxy.Routing)
	}
	if mProxy.Quota == nil || mProxy.Quota.ActiveFamily != "claude" || mProxy.PoolQuota == nil || mProxy.PoolQuota.ActiveFamily != "claude" {
		t.Errorf("expected Claude in both quota views, got account=%+v pool=%+v", mProxy.Quota, mProxy.PoolQuota)
	}
	if node.ModelName != "claude-sonnet-4-6" || mProxy.Routing == nil || mProxy.Routing.ResponseModelID != node.ModelName ||
		mProxy.Performance.ModelID != "MODEL_PLACEHOLDER_M403" || mProxy.Context == nil || mProxy.Context.ModelID != mProxy.Performance.ModelID ||
		node.ContextTokens != 150 || mProxy.Context.UsedTokens != node.ContextTokens {
		t.Errorf("expected current gateway model and 150 context tokens, got node=%q performance=%q routing=%+v context=%+v",
			node.ModelName, mProxy.Performance.ModelID, mProxy.Routing, mProxy.Context)
	}

	// HUD 直连新会话（空 L1/L2b 历史）仍展示后台任务芯片，且 SourceKind != "empty"
	rawDirectHUD, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t-direct", `{"action":"get_metrics","conversationId":"`+directConv+`"}`)
	if err != nil {
		t.Fatalf("get_metrics directConv: %v", err)
	}
	var mDirect model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawDirectHUD), &mDirect); err != nil {
		t.Fatal(err)
	}
	if mDirect.SourceKind != "session_db" || mDirect.Performance == nil || mDirect.Performance.Status != "streaming" ||
		mDirect.Performance.ActionKind != "background_task" || mDirect.Performance.ActionLabel != "后台任务" ||
		mDirect.Performance.BackgroundTaskCount != 1 || mDirect.Performance.ActionTarget != "Direct cargo build" {
		t.Fatalf("unexpected direct HUD metrics: %+v / %+v", mDirect, mDirect.Performance)
	}

	// 4. 多任务聚合 + 过滤 IsDaemon 与 schedule
	meta2, td2 := buildTestBgTaskStepPayloads("run_command", proxyTurnMs+1200, proxyTurnMs+1800, proxyConv+"/task-5", log2, "gh run watch", false, "Watch release CI")
	metaDaemon, tdDaemon := buildTestBgTaskStepPayloads("run_command", proxyTurnMs+1300, proxyTurnMs+1900, proxyConv+"/task-6", log2, "vite dev", true, "Dev server")
	metaCron, tdCron := buildTestBgTaskStepPayloads("schedule", proxyTurnMs+1400, proxyTurnMs+2000, proxyConv+"/task-7", log2, "Cron: */3 * * * *", false, "cron (every 3 minutes)")
	if _, err := proxyDB.Exec(
		`INSERT INTO steps (idx, step_type, status, metadata, task_details) VALUES (5, 132, 2, ?, ?), (6, 132, 2, ?, ?), (7, 132, 2, ?, ?)`,
		meta2, td2, metaDaemon, tdDaemon, metaCron, tdCron,
	); err != nil {
		t.Fatal(err)
	}
	touch := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(proxyDBPath, touch, touch)

	ov2, err := svc.GetOverviewData()
	if err != nil {
		t.Fatal(err)
	}
	if len(ov2.TopologySessions) != 1 || ov2.TopologySessions[0].BackgroundTaskCount != 2 || ov2.TopologySessions[0].ActionLabel != "2 后台任务" {
		t.Fatalf("expected 2 aggregated background tasks (excluding daemon/schedule), got %+v", ov2.TopologySessions)
	}

	// 验证英文 HUD 本地化多任务文案
	if err := svc.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.Language = "en-US"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	rawProxyHUDEN, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t-bg-en", `{"action":"get_metrics","conversationId":"`+proxyConv+`"}`)
	if err != nil {
		t.Fatalf("get_metrics proxyConv en: %v", err)
	}
	var mProxyEN model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawProxyHUDEN), &mProxyEN); err != nil {
		t.Fatal(err)
	}
	if mProxyEN.Performance == nil || mProxyEN.Performance.ActionLabel != "2 Background Tasks" || mProxyEN.Performance.BackgroundTaskCount != 2 {
		t.Fatalf("expected en-US HUD 2 Background Tasks, got %+v", mProxyEN.Performance)
	}

	// 验证 host_cdp_hud_push 在 1 -> 2 数量变更时不被去重吞掉
	svc.hud.EnsureChannels()
	drainCh := func() []string {
		var out []string
		for {
			select {
			case id := <-svc.hud.PushCh():
				out = append(out, id)
			default:
				return out
			}
		}
	}
	drainCh()
	hud.NotifyInFlightHUD(svc.hudDeps(), ov.TopologySessions)
	if pushed := drainCh(); len(pushed) != 1 || pushed[0] != proxyConv {
		t.Fatalf("expected initial bg task push for %s, got %+v", proxyConv, pushed)
	}
	hud.NotifyInFlightHUD(svc.hudDeps(), ov2.TopologySessions)
	if pushed := drainCh(); len(pushed) != 1 || pushed[0] != proxyConv {
		t.Fatalf("expected 1->2 bg task count change to trigger immediate HUD push, got %+v", pushed)
	}

	// 5. not_fully_idle 归 0 立即拦截脏 status=2（防僵尸）
	if _, err := sumDB.Exec(`UPDATE conversation_summaries SET not_fully_idle = 0 WHERE conversation_id = ?`, proxyConv); err != nil {
		t.Fatal(err)
	}
	touchSum := time.Now().Add(4 * time.Second)
	_ = os.Chtimes(sumPath, touchSum, touchSum)

	ovZombie, err := svc.GetOverviewData()
	if err != nil {
		t.Fatal(err)
	}
	if len(ovZombie.TopologySessions) != 0 || svc.GetSummary().ActiveReqs != 0 {
		t.Fatalf("expected not_fully_idle=0 to clear dirty status=2 bg tasks, got %+v (activeReqs=%d)", ovZombie.TopologySessions, svc.GetSummary().ActiveReqs)
	}

	// 6. 恢复 not_fully_idle=1 后将步骤置为完成 (status=3)，验证正常回归空闲
	if _, err := sumDB.Exec(`UPDATE conversation_summaries SET not_fully_idle = 1 WHERE conversation_id = ?`, proxyConv); err != nil {
		t.Fatal(err)
	}
	touchSum2 := time.Now().Add(6 * time.Second)
	_ = os.Chtimes(sumPath, touchSum2, touchSum2)
	if _, err := proxyDB.Exec(`UPDATE steps SET status = 3 WHERE idx IN (3, 5)`); err != nil {
		t.Fatal(err)
	}
	touchDB2 := time.Now().Add(6 * time.Second)
	_ = os.Chtimes(proxyDBPath, touchDB2, touchDB2)

	ovDone, err := svc.GetOverviewData()
	if err != nil {
		t.Fatal(err)
	}
	if len(ovDone.TopologySessions) != 0 {
		t.Fatalf("expected Overview idle after bg tasks complete, got %+v", ovDone.TopologySessions)
	}
}
