package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/inflight"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hud"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/sqliteutil"
)

func TestComposerHUDSubagentsAggregationAndWakeup(t *testing.T) {
	baseSvc, paths := newTestStudioServiceForCDP(t)
	proxySrv := proxy.NewServer(baseSvc.configStore, baseSvc.accountStore, baseSvc.activityStore, baseSvc.accountPool, baseSvc.pricing.Catalog, nil)
	t.Cleanup(func() {
		_ = proxySrv.Stop()
	})

	parentByChild := map[string]string{
		"sub-research-alive-1": "conv-sub-parent-01",
		"sub-worker-swarm-2":   "conv-sub-parent-01",
		"sub-live-gateway-3":   "conv-sub-parent-01",
	}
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
			ParentSessionResolver: func(id string) string {
				return parentByChild[id]
			},
		},
	)
	isolateTestHostProcesses(svc.hostManager)
	t.Cleanup(func() { CloseStudioService(svc) })

	const parentConv = "conv-sub-parent-01"
	db := svc.activityStore.DB()
	nowMs := time.Now().UnixMilli()

	// 1. 父会话自身已结束并有历史轮次；另插入已结束子代理、遗留未闭环的 status_code=0 孤立记录及辅助任务
	if _, err := db.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			input_tokens, output_tokens, cache_read_tokens,
			model_id, is_official_passthrough, session_id, is_subagent,
			compression_state, extra_metadata_json
		) VALUES
		('p-turn-1', ?, 'POST', '/v1/generateContent', 200, 1200, 2000, 300, 1000, 'gemini-4-hydrogen', 1, ?, 0, '', '{"cost_usd":0.012}'),
		('sub-done-1', ?, 'POST', '/v1/generateContent', 200, 900, 800, 150, 0, 'gemini-3-flash', 1, 'sub-research-alive-1', 1, '', '{"parent_session_id":"conv-sub-parent-01","cost_usd":0.002}'),
		('sub-orphan-pending', ?, 'POST', '/v1/generateContent', 0, 0, 0, 0, 0, 'gemini-3-flash', 1, 'sub-research-alive-1', 1, '', '{"parent_session_id":"conv-sub-parent-01"}'),
		('aux-title-1', ?, 'POST', '/v1/generateContent', 200, 180, 120, 20, 0, 'gemini-3-flash-lite', 1, 'aux-title-session', 0, 'title_generation', '{"parent_session_id":"conv-sub-parent-01","cost_usd":0.0001}')
	`, nowMs-4000, parentConv, nowMs-2000, nowMs-1500, nowMs-1000); err != nil {
		t.Fatalf("insert baseline rows: %v", err)
	}

	// 两个子代理的历史回报不同，下一轮开始后不得沿用旧响应。
	for _, child := range []string{"sub-live-gateway-3", "sub-worker-swarm-2"} {
		if _, err := db.Exec(`INSERT INTO activity_logs (id,timestamp,method,path,status_code,duration_ms,model_id,session_id,is_subagent,model_identity_json,extra_metadata_json)
			VALUES (?,?,'POST','/v1/messages',200,5,'MODEL_PLACEHOLDER_M995',?,1,?,?)`, "history-"+child, nowMs-5000, child,
			`{"requested_model_id":"child-choice","display_name":"Child Model (High)","reasoning_profile":{"level":"low"},"upstream_model_id":"sent-child","response_model_id":"reported-child"}`,
			`{"parent_session_id":"conv-sub-parent-01"}`); err != nil {
			t.Fatal(err)
		}
	}

	// 2. 磁盘写入静态 SUBAGENT_STATE_ALIVE（真实宿主完成子代理后仍保持 ALIVE）以及 Swarm members.json
	subagentsDir := filepath.Join(paths.SharedRuntimeDir(), "brain", parentConv, ".system_generated", "subagents")
	if err := os.MkdirAll(subagentsDir, 0o755); err != nil {
		t.Fatalf("mkdir subagentsDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(subagentsDir, "sub-research-alive-1.json"), []byte(
		`{"conversationId":"sub-research-alive-1","subagentDescriptor":{"typeName":"research","role":"UI Visual Reviewer"},"state":"SUBAGENT_STATE_ALIVE","spawnStepIndex":12}`,
	), 0o600); err != nil {
		t.Fatalf("write finished subagent json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(subagentsDir, "sub-worker-swarm-2.json"), []byte(
		`{"conversationId":"sub-worker-swarm-2","subagentDescriptor":{"typeName":"worker","role":"Swarm Worker (cdp-engine)"},"state":"SUBAGENT_STATE_ALIVE","spawnStepIndex":14}`,
	), 0o600); err != nil {
		t.Fatalf("write swarm worker json: %v", err)
	}

	swarmDir := filepath.Join(paths.SharedRuntimeDir(), "brain", parentConv, ".system_generated", "swarm")
	if err := os.MkdirAll(swarmDir, 0o755); err != nil {
		t.Fatalf("mkdir swarmDir: %v", err)
	}
	// 初始仅 Swarm worker 为 mentions（待命），静态 SUBAGENT_STATE_ALIVE 绝不能被误判为运行中
	swarmIdleJSON := `{
		"title":"Swarm Test",
		"members":{
			"coordinator":{"conversation_id":"conv-sub-parent-01","role":"coordinator","phase":"RUNNING","wake_mode":"working","killed":false,"model":"gemini-4-hydrogen"},
			"cdp-engine":{"conversation_id":"sub-worker-swarm-2","role":"worker","phase":"RUNNING","wake_mode":"mentions","killed":false,"model":"gemini-4-hydrogen-xhigh"}
		}
	}`
	if err := os.WriteFile(filepath.Join(swarmDir, "members.json"), []byte(swarmIdleJSON), 0o600); err != nil {
		t.Fatalf("write swarm idle json: %v", err)
	}

	rawIdle, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+parentConv+`"}`)
	if err != nil {
		t.Fatalf("get_metrics idle subagents: %v", err)
	}
	var mIdle model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawIdle), &mIdle); err != nil {
		t.Fatalf("unmarshal mIdle: %v", err)
	}
	if mIdle.Subagents != nil {
		t.Fatalf("expected nil Subagents when zero active despite SUBAGENT_STATE_ALIVE/mentions/orphan pending row, got %+v", mIdle.Subagents)
	}
	if mIdle.Performance == nil || mIdle.Performance.LogID != "p-turn-1" || mIdle.Performance.Status != "ok" {
		t.Fatalf("expected parent performance row intact, got %+v", mIdle.Performance)
	}

	// 3. 将 Swarm cdp-engine 切换为 working + 在 InFlightRegistry 注册一个活跃子代理工具调用
	swarmWorkingJSON := strings.Replace(swarmIdleJSON, `"wake_mode":"mentions"`, `"wake_mode":"working"`, 1)
	if err := os.WriteFile(filepath.Join(swarmDir, "members.json"), []byte(swarmWorkingJSON), 0o600); err != nil {
		t.Fatalf("write swarm working json: %v", err)
	}

	drainHUDPushChan(svc.hud.PushCh())
	reg := proxySrv.GetInFlightRegistry()
	subReqID := reg.RegisterSessionWithParams(inflight.RegisterSessionParams{
		SessionID:  "sub-live-gateway-3",
		Host:       "app",
		ModelName:  "GPT-6.2-Astra (Max)",
		IsSubagent: true,
		Attribution: model.SessionAttribution{
			RequestedModelID: "byok-gpt-6-2-astra-ed9e8edc-max",
			RuntimeModelID:   "MODEL_PLACEHOLDER_M995",
			UpstreamModelID:  "provider/actual-target",
			ProviderName:     "Magpie",
		},
	})
	reg.SetLiveAction(subReqID, "tool_call", "replace_file_content", "/repo/pkg/service/host_cdp_rpc.go", false)
	reg.RecordChunk(subReqID, 240, true, 180)
	reg.RecordChunk(subReqID, 160, false, 1000)

	// notifyInFlightHUD 对子代理变化必须唤醒父会话推送
	hud.NotifyInFlightHUD(svc.hudDeps(), reg.GetActiveSessions())
	if !waitForHUDPush(svc.hud.PushCh(), parentConv, 500*time.Millisecond) {
		t.Fatalf("expected in-flight subagent activity to enqueue parent HUD push %q", parentConv)
	}

	rawLive, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+parentConv+`"}`)
	if err != nil {
		t.Fatalf("get_metrics live subagents: %v", err)
	}
	var mLive model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawLive), &mLive); err != nil {
		t.Fatalf("unmarshal mLive: %v", err)
	}
	if mLive.Subagents == nil || mLive.Subagents.TotalCount != 2 || mLive.Subagents.ActiveCount != 2 || mLive.Subagents.DoneCount != 0 || len(mLive.Subagents.Items) != 2 {
		t.Fatalf("expected strictly 2 active subagents (1 gateway + 1 swarm working) with finished ones excluded, got %+v", mLive.Subagents)
	}
	if mLive.Subagents.TotalTokens != 400 {
		t.Fatalf("expected active-only Subagents.TotalTokens=400, got %d", mLive.Subagents.TotalTokens)
	}
	if mLive.Performance == nil || mLive.Performance.SessionTotalTokens != 4390+400 ||
		mLive.Performance.SessionInputTokens != 2920 || mLive.Performance.SessionCacheReadTokens != 1000 ||
		mLive.Performance.SessionOutputTokens != 470+400 {
		t.Fatalf("expected parent SessionTotalTokens (4390+400) & breakdown (in=2920, cr=1000, out=870), got %+v", mLive.Performance)
	}
	byID := make(map[string]model.ComposerHUDSubagentItem, len(mLive.Subagents.Items))
	for _, item := range mLive.Subagents.Items {
		byID[item.ID] = item
		if item.ID == "conv-sub-parent-01" || item.ID == "aux-title-session" {
			t.Fatalf("unexpected coordinator or aux task in subagent items: %+v", item)
		}
	}
	if got := byID["sub-live-gateway-3"]; got.Status != "streaming" || got.ActionLabel != "编辑文件" || got.ActionTarget != "/repo/pkg/service/host_cdp_rpc.go" || got.TokensPerSecond == nil || *got.TokensPerSecond <= 0 {
		t.Fatalf("unexpected live gateway subagent item: %+v", got)
	}
	if got := byID["sub-worker-swarm-2"]; got.Status != "streaming" || got.Role != "cdp-engine" || got.SourceKind != "swarm" {
		t.Fatalf("unexpected swarm working item: %+v", got)
	}
	if got := byID["sub-live-gateway-3"]; got.DisplayModel != "GPT-6.2-Astra (Max)" || got.RequestedModelID != "byok-gpt-6-2-astra-ed9e8edc-max" || got.UpstreamModelID != "provider/actual-target" || got.ResponseModelID != "" {
		t.Fatalf("unexpected live child model evidence: %+v", got)
	}
	if got := byID["sub-worker-swarm-2"]; got.DisplayModel != "Child Model (Low)" || got.RequestedModelID != "child-choice" || got.UpstreamModelID != "sent-child" || got.ResponseModelID != "reported-child" {
		t.Fatalf("unexpected historical child model evidence: %+v", got)
	}
	if _, hasDone := byID["sub-research-alive-1"]; hasDone {
		t.Fatalf("expected finished subagent sub-research-alive-1 to be excluded, got %+v", byID["sub-research-alive-1"])
	}

	// 4. 完成子代理 + 通知活动日志落库，均应唤醒父会话并恢复空闲计数
	drainHUDPushChan(svc.hud.PushCh())
	reg.CompleteSession(subReqID, 400, 2200)
	hud.NotifyInFlightHUD(svc.hudDeps(), reg.GetActiveSessions())
	if !waitForHUDPush(svc.hud.PushCh(), parentConv, 500*time.Millisecond) {
		t.Fatalf("expected completing subagent to enqueue parent HUD push %q", parentConv)
	}

	subSessionID := "sub-live-gateway-3"
	extraSub := `{"parent_session_id":"conv-sub-parent-01"}`
	NotifyActivityLogged(svc, &model.ActivityLog{
		ID:                "sub-log-done",
		SessionID:         &subSessionID,
		IsSubagent:        true,
		StatusCode:        200,
		ExtraMetadataJSON: &extraSub,
	})
	pushesAfterLog := drainHUDPushChan(svc.hud.PushCh())
	if len(pushesAfterLog) == 0 || pushesAfterLog[0] != parentConv {
		t.Fatalf("expected notifyActivityLogged for subagent to enqueue %q, got %v", parentConv, pushesAfterLog)
	}

	// 5. 主会话自身历史轮次/在途请求误标 is_subagent=1（无 parent_session_id）时，绝不丢弃其网关流水与实时运行态
	const compactedRootConv = "conv-compacted-root-99"
	if _, err := db.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			input_tokens, output_tokens, cache_read_tokens,
			model_id, is_official_passthrough, session_id, is_subagent,
			routed_account_email, routing_strategy, compression_state, extra_metadata_json
		) VALUES (
			'compacted-turn-1', ?, 'POST', '/v1/generateContent', 200, 1400,
			4200, 210, 20000, 'gemini-4-hydrogen-xhigh', 1, ?, 1,
			'acc@example.com', 'STICKY_SESSION', 'compressed', '{"cost_usd":0.015}'
		)
	`, time.Now().UnixMilli(), compactedRootConv); err != nil {
		t.Fatalf("insert misclassified root row: %v", err)
	}
	rawCompRoot, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+compactedRootConv+`"}`)
	if err != nil {
		t.Fatalf("get_metrics compacted root: %v", err)
	}
	var mCompRoot model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawCompRoot), &mCompRoot); err != nil {
		t.Fatalf("unmarshal mCompRoot: %v", err)
	}
	if mCompRoot.SourceKind != "gateway" || mCompRoot.Performance == nil || mCompRoot.Performance.LogID != "compacted-turn-1" || mCompRoot.Routing == nil || mCompRoot.Routing.AccountEmail != "acc@example.com" {
		t.Fatalf("expected misclassified unparented root session to preserve gateway telemetry, got %+v", mCompRoot)
	}

	drainHUDPushChan(svc.hud.PushCh())
	rootInFlightID := reg.RegisterSessionWithParams(inflight.RegisterSessionParams{
		SessionID:  compactedRootConv,
		Host:       "app",
		Email:      "acc@example.com",
		ModelName:  "gemini-4-hydrogen",
		IsSubagent: true,
		IsOfficial: true,
		AccountID:  "acc-1",
	})
	reg.SetLiveAction(rootInFlightID, "tool_call", "run_command", "go test", false)
	hud.NotifyInFlightHUD(svc.hudDeps(), reg.GetActiveSessions())
	if !waitForHUDPush(svc.hud.PushCh(), compactedRootConv, 500*time.Millisecond) {
		t.Fatalf("expected unparented in-flight session marked is_subagent=true to still push to %q", compactedRootConv)
	}
	rawRootLive, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+compactedRootConv+`"}`)
	if err != nil {
		t.Fatalf("get_metrics compacted root live: %v", err)
	}
	var mRootLive model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawRootLive), &mRootLive); err != nil {
		t.Fatalf("unmarshal mRootLive: %v", err)
	}
	if mRootLive.Performance == nil || mRootLive.Performance.Status != "streaming" || mRootLive.Performance.ActionLabel != "执行命令" {
		t.Fatalf("expected unparented in-flight session to show streaming/执行命令 instead of 空闲中, got %+v", mRootLive.Performance)
	}
	reg.CompleteSession(rootInFlightID, 0)

	// 6. 本地命令执行期间（无 HTTP 流在途，但 conversations/<id>.db steps 尾部 status=2 运行中）：
	//    HUD 与 Studio Overview 均须识别为“执行命令”活跃态，且不触发额外配额轮询；步骤完成后立即恢复空闲。
	parentDBPath := filepath.Join(paths.SharedRuntimeDir(), "conversations", parentConv+".db")
	if err := os.MkdirAll(filepath.Dir(parentDBPath), 0o755); err != nil {
		t.Fatalf("mkdir conversations dir: %v", err)
	}
	parentSQLDB, err := sqliteutil.Open(parentDBPath, sqliteutil.WriteTimeout)
	if err != nil {
		t.Fatalf("open parent session db: %v", err)
	}
	defer parentSQLDB.Close()
	// 结束请求会异步触发拓扑读取。一次提交整张会话表和首个运行步骤，避免读到半初始化状态。
	tx, err := parentSQLDB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, stmt := range []string{
		`CREATE TABLE steps (idx INTEGER PRIMARY KEY, step_type INTEGER NOT NULL DEFAULT 0, status INTEGER NOT NULL DEFAULT 0, metadata BLOB)`,
		`CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB, size INTEGER NOT NULL DEFAULT 0)`,
	} {
		if _, err := tx.Exec(stmt); err != nil {
			t.Fatalf("init parent session db schema: %v", err)
		}
	}

	stepStartMs := time.Now().UnixMilli() - 1200
	var tsProto []byte
	tsProto = appendProtoVarintField(tsProto, 1, uint64(stepStartMs/1000))
	tsProto = appendProtoVarintField(tsProto, 2, uint64((stepStartMs%1000)*1_000_000))
	var toolProto []byte
	toolProto = appendProtoBytesField(toolProto, 1, []byte("call_local_cmd_1"))
	toolProto = appendProtoBytesField(toolProto, 2, []byte("run_command"))
	toolProto = appendProtoBytesField(toolProto, 3, []byte(`{"CommandLine":"go test ./..."}`))
	var stepMeta []byte
	stepMeta = appendProtoBytesField(stepMeta, 1, tsProto)
	stepMeta = appendProtoBytesField(stepMeta, 4, toolProto)
	stepMeta = appendProtoBytesField(stepMeta, 32, tsProto)

	if _, err := tx.Exec(`INSERT INTO steps (idx, step_type, status, metadata) VALUES (1, 14, 3, NULL), (2, 15, 3, NULL), (3, 132, 2, ?)`, stepMeta); err != nil {
		t.Fatalf("insert running command step: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit running command fixture: %v", err)
	}
	svc.hud.InvalidateLocalStepCandidates()

	ovLive, err := svc.GetOverviewData()
	if err != nil {
		t.Fatalf("GetOverviewData during local command: %v", err)
	}
	foundLocalTopo := false
	for _, ts := range ovLive.TopologySessions {
		if ts.SessionID == parentConv && ts.ActionKind == "local_tool" && ts.ToolCallName == "run_command" {
			foundLocalTopo = true
			break
		}
	}
	if !foundLocalTopo || ovLive.ActiveChannelsCount < 1 {
		t.Fatalf("expected Overview TopologySessions to include local running command for %s, got %+v (activeReqs=%d)", parentConv, ovLive.TopologySessions, ovLive.ActiveChannelsCount)
	}
	if quotaAccs := inflight.SessionActivity(ovLive.TopologySessions).IDs(svc.accountStore.AccountsSnapshotReadOnly()); len(quotaAccs) != 0 {
		t.Fatalf("expected local_tool sessions not to trigger quota polling accounts, got %+v", quotaAccs)
	}

	rawLocalHUD, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+parentConv+`"}`)
	if err != nil {
		t.Fatalf("get_metrics during local command: %v", err)
	}
	var mLocalHUD model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawLocalHUD), &mLocalHUD); err != nil {
		t.Fatalf("unmarshal mLocalHUD: %v", err)
	}
	if mLocalHUD.Performance == nil || mLocalHUD.Performance.Status != "streaming" || mLocalHUD.Performance.ActionLabel != "执行命令" || mLocalHUD.SourceLabel != "执行命令" {
		t.Fatalf("expected HUD to display streaming/执行命令 during local command step, got %+v / %+v", mLocalHUD, mLocalHUD.Performance)
	}
	if mLocalHUD.Performance.InputTokens == nil || *mLocalHUD.Performance.InputTokens != 2000 || mLocalHUD.Performance.OutputTokens == nil || *mLocalHUD.Performance.OutputTokens != 300 {
		t.Fatalf("expected HUD to preserve committed turn tokens during local command step, got %+v", mLocalHUD.Performance)
	}

	// 命令步骤变为 status=3 (DONE) 后，Overview 与 HUD 均立即回归空闲态
	if _, err := parentSQLDB.Exec(`UPDATE steps SET status = 3 WHERE idx = 3`); err != nil {
		t.Fatalf("complete running command step: %v", err)
	}
	// 更新文件 mtime 触发签名刷新
	nowTouch := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(parentDBPath, nowTouch, nowTouch)

	rawAfterCmd, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":"`+parentConv+`"}`)
	if err != nil {
		t.Fatalf("get_metrics after local command done: %v", err)
	}
	var mAfterCmd model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawAfterCmd), &mAfterCmd); err != nil {
		t.Fatalf("unmarshal mAfterCmd: %v", err)
	}
	if mAfterCmd.Performance == nil || mAfterCmd.Performance.Status != "ok" || mAfterCmd.SourceLabel != "网关实时" {
		t.Fatalf("expected HUD to return to idle ok/网关实时 after local command completes, got %+v / %+v", mAfterCmd, mAfterCmd.Performance)
	}
}

func TestComposerHUDDirectUnproxiedSubagentsDetection(t *testing.T) {
	svc, paths := newTestStudioServiceForCDP(t)
	isolateTestHostProcesses(svc.hostManager)

	const (
		parentConv = "conv-direct-parent-01"
		subGen     = "sub-direct-gen-status8"
		subGap     = "sub-direct-summary-gap"
		subStale   = "sub-direct-stale-crash"
		subIdle    = "sub-direct-finished-idle"
	)

	if err := svc.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.ModelRouteVariants = []model.ModelRouteVariant{{VariantID: "child-max", CatalogModelID: "byok-gpt-6-2-astra-ed9e8edc-max", RuntimeModelID: "MODEL_PLACEHOLDER_M995", DisplayName: "GPT-6.2-Astra (Max)", Enabled: true}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	nowMs := now.UnixMilli()
	sharedDir := paths.SharedRuntimeDir()
	convDir := filepath.Join(sharedDir, "conversations")

	// 父会话本身直连且已结束当前 turn（无网关流水、无 InFlightRegistry）
	createTestSessionDBWithSteps(t, filepath.Join(convDir, parentConv+".db"), [][]byte{
		encodeTestGenMetadataBlob("gemini-4-carbon-high", 145000, 0, 124000, 0, 468),
	}, [][3]int64{{0, 14, 3}, {1, 15, 3}}, nil)

	// 子代理 A：处于模型流式生成阶段 (step_type=15, status=8)，未走 Studio 代理
	subGenDB := filepath.Join(convDir, subGen+".db")
	createTestSessionDBWithSteps(t, subGenDB, [][]byte{
		encodeTestGenMetadataBlob("MODEL_PLACEHOLDER_M995", 32000, 0, 28000, 0, 520),
	}, [][3]int64{
		{0, 132, 3},
		{1, 15, 8},
	}, map[int64][]byte{
		1: append(encodeTestProtoTimestampField(1, nowMs-4500), encodeTestProtoTimestampField(6, nowMs-4000)...),
	})

	// 子代理 B：刚处两步切换间隙（steps 末尾均为 status=3），且缺少 subagents/*.json，仅由 conversation_summaries.db 标为 RUNNING
	subGapDB := filepath.Join(convDir, subGap+".db")
	createTestSessionDBWithSteps(t, subGapDB, [][]byte{
		encodeTestGenMetadataBlob("MODEL_PLACEHOLDER_M996", 18000, 0, 12000, 0, 240),
	}, [][3]int64{{0, 132, 3}, {1, 15, 3}}, nil)

	// 子代理 C：宿主异常崩溃遗留的 2 小时前僵尸 RUNNING（steps 全已完成且 .db 2 小时未改）
	subStaleDB := filepath.Join(convDir, subStale+".db")
	createTestSessionDBWithSteps(t, subStaleDB, nil, [][3]int64{{0, 15, 3}}, nil)
	staleTime := now.Add(-2 * time.Hour)
	if err := os.Chtimes(subStaleDB, staleTime, staleTime); err != nil {
		t.Fatalf("chtimes stale db: %v", err)
	}

	// 子代理 D：已完成（json 保持静态 SUBAGENT_STATE_ALIVE，但 summary 已置 IDLE）
	subIdleDB := filepath.Join(convDir, subIdle+".db")
	createTestSessionDBWithSteps(t, subIdleDB, nil, [][3]int64{{0, 15, 3}}, nil)

	// 写入 subagents/*.json（刻意不包含 subGap，验证 summary DB 兜底发现能力）
	subagentsDir := filepath.Join(sharedDir, "brain", parentConv, ".system_generated", "subagents")
	if err := os.MkdirAll(subagentsDir, 0o755); err != nil {
		t.Fatalf("mkdir subagentsDir: %v", err)
	}
	for id, role := range map[string]string{
		subGen:  "Gateway & Host Go Auditor",
		subIdle: "Frontend Architecture Auditor",
	} {
		payload := fmt.Sprintf(`{"conversationId":%q,"subagentDescriptor":{"typeName":"research","role":%q},"state":"SUBAGENT_STATE_ALIVE","spawnStepIndex":43}`, id, role)
		if err := os.WriteFile(filepath.Join(subagentsDir, id+".json"), []byte(payload), 0o600); err != nil {
			t.Fatalf("write subagent json %s: %v", id, err)
		}
	}

	// 写入宿主 conversation_summaries.db
	summaryDBPath := filepath.Join(sharedDir, "conversation_summaries.db")
	sdb, err := sqliteutil.Open(summaryDBPath, sqliteutil.WriteTimeout)
	if err != nil {
		t.Fatalf("open summary db: %v", err)
	}
	if _, err := sdb.Exec(`
		CREATE TABLE conversation_summaries (
			conversation_id TEXT PRIMARY KEY,
			parent_conversation_id TEXT,
			status TEXT,
			not_fully_idle INTEGER,
			killed INTEGER,
			agent_name TEXT,
			last_modified_time TEXT
		)`); err != nil {
		t.Fatalf("create summary schema: %v", err)
	}
	recentUTC := now.Add(-6 * time.Minute).UTC().Format("2006-01-02 15:04:05.000000+00:00")
	staleUTC := staleTime.UTC().Format("2006-01-02 15:04:05.000000+00:00")
	if _, err := sdb.Exec(`
		INSERT INTO conversation_summaries (conversation_id, parent_conversation_id, status, not_fully_idle, killed, agent_name, last_modified_time) VALUES
		(?, '', 'CASCADE_RUN_STATUS_IDLE', 1, 0, '', ?),
		(?, ?, 'CASCADE_RUN_STATUS_RUNNING', 1, 0, 'research', ?),
		(?, ?, 'CASCADE_RUN_STATUS_RUNNING', 1, 0, 'research', ?),
		(?, ?, 'CASCADE_RUN_STATUS_RUNNING', 1, 0, 'research', ?),
		(?, ?, 'CASCADE_RUN_STATUS_IDLE', 0, 0, 'research', ?)
	`, parentConv, recentUTC, subGen, parentConv, recentUTC, subGap, parentConv, recentUTC, subStale, parentConv, staleUTC, subIdle, parentConv, recentUTC); err != nil {
		t.Fatalf("insert summary rows: %v", err)
	}
	_ = sdb.Close()

	// 1. 验证 HUD get_metrics 准确识别 subGen (status=8 模型思考) 与 subGap (summary RUNNING 间隙)，排除僵尸与已完成子代理
	raw, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1",
		`{"action":"get_metrics","conversationId":"`+parentConv+`","domContextWindow":"512K"}`)
	if err != nil {
		t.Fatalf("get_metrics direct subagents: %v", err)
	}
	var m model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("unmarshal direct metrics: %v", err)
	}
	if m.Subagents == nil || m.Subagents.ActiveCount != 2 || len(m.Subagents.Items) != 2 {
		t.Fatalf("expected strictly 2 active direct subagents (status=8 + summary gap), got %+v", m.Subagents)
	}
	hudByID := make(map[string]model.ComposerHUDSubagentItem, len(m.Subagents.Items))
	for _, it := range m.Subagents.Items {
		hudByID[it.ID] = it
	}
	if got := hudByID[subGen]; got.Status != "streaming" || got.ActionKind != "thinking" || got.ActionLabel != "模型思考" || got.Role != "Gateway & Host Go Auditor" || got.TotalTokens <= 0 {
		t.Fatalf("unexpected status=8 generating subagent HUD item: %+v", got)
	}
	if got := hudByID[subGap]; got.Status != "streaming" || got.ActionLabel != "运行中" || got.TypeName != "research" || got.TotalTokens <= 0 {
		t.Fatalf("unexpected summary-running gap subagent HUD item: %+v", got)
	}
	if got := hudByID[subGen]; got.DisplayModel != "GPT-6.2-Astra (Max)" || got.UpstreamModelID != "" || got.ResponseModelID != "" {
		t.Fatalf("child DB slot must resolve without inventing transport evidence: %+v", got)
	}
	if got := hudByID[subGap]; got.DisplayModel != "" || got.UpstreamModelID != "" || got.ResponseModelID != "" {
		t.Fatalf("unmapped child slot must not inherit another child's model: %+v", got)
	}
	if _, bad := hudByID[subStale]; bad {
		t.Fatalf("stale crashed summary RUNNING row must be filtered out: %+v", hudByID[subStale])
	}
	if _, bad := hudByID[subIdle]; bad {
		t.Fatalf("idle finished subagent must be filtered out: %+v", hudByID[subIdle])
	}

	// 2. 验证会话详情页子代理谱系树 GetSessionSubagents 同样能识别未接管直连运行态
	tree, err := svc.GetSessionSubagents(parentConv)
	if err != nil {
		t.Fatalf("GetSessionSubagents: %v", err)
	}
	if tree.ActiveCount != 2 {
		t.Fatalf("expected tree.ActiveCount=2, got %d (%+v)", tree.ActiveCount, tree.Nodes)
	}
	treeByID := make(map[string]model.SessionSubagentNode, len(tree.Nodes))
	for _, n := range tree.Nodes {
		treeByID[n.ID] = n
	}
	if treeByID[subGen].Status != "streaming" || treeByID[subGen].ActionLabel != "模型思考" {
		t.Fatalf("unexpected tree node for subGen: %+v", treeByID[subGen])
	}
	if treeByID[subGap].Status != "streaming" || treeByID[subGap].ActionLabel != "运行中" {
		t.Fatalf("unexpected tree node for subGap: %+v", treeByID[subGap])
	}
	if treeByID[subStale].Status != "done" || treeByID[subIdle].Status != "done" {
		t.Fatalf("expected stale and idle nodes to be done, got stale=%+v idle=%+v", treeByID[subStale], treeByID[subIdle])
	}

	// 3. 模拟两个活跃子代理结束（step 15 status 8->3 且 summary 翻回 IDLE），缓存必须自动失效并清空 HUD Subagents
	time.Sleep(15 * time.Millisecond)
	if gDB, err := sqliteutil.Open(subGenDB, sqliteutil.WriteTimeout); err == nil {
		_, _ = gDB.Exec(`UPDATE steps SET status = 3 WHERE idx = 1`)
		_ = gDB.Close()
	}
	if sdb2, err := sqliteutil.Open(summaryDBPath, sqliteutil.WriteTimeout); err == nil {
		_, _ = sdb2.Exec(`UPDATE conversation_summaries SET status = 'CASCADE_RUN_STATUS_IDLE', not_fully_idle = 0 WHERE conversation_id IN (?, ?)`, subGen, subGap)
		_ = sdb2.Close()
	}
	rawDone, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t1",
		`{"action":"get_metrics","conversationId":"`+parentConv+`","domContextWindow":"512K"}`)
	if err != nil {
		t.Fatalf("get_metrics after direct subagents done: %v", err)
	}
	var mDone model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(rawDone), &mDone); err != nil {
		t.Fatalf("unmarshal mDone: %v", err)
	}
	if mDone.Subagents != nil {
		t.Fatalf("expected nil Subagents once direct subagents finish, got %+v", mDone.Subagents)
	}
}

func TestComposerHUDSubagentQuotaAndStalePreservation(t *testing.T) {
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

	hostEmail := "testhost.qa.main@example.com"
	poolEmail := "poolagent@example.com"
	subWorkerEmail := "sub-worker@example.com"
	nowExp := time.Now().Add(time.Hour).UnixMilli()
	fiveHReset := time.Now().Add(4 * time.Hour).Unix()
	geminiFam := "gemini"

	seedAcc := func(id, email string, frac float64) {
		t.Helper()
		if err := svc.accountStore.SaveAccount(model.AccountInfo{
			ID:      id,
			Status:  model.AccountStatusActive,
			Profile: model.AccountProfile{Email: email},
			Tokens:  model.OAuthTokens{AccessToken: "tok-" + id, ExpiryTimestamp: nowExp},
		}); err != nil {
			t.Fatalf("SaveAccount(%s): %v", id, err)
		}
		if err := svc.accountStore.SaveQuotaSnapshot(id, model.AccountQuotaSnapshot{
			AccountID: id,
			Groups: []model.QuotaGroup{{
				ID:     "gemini",
				Family: "gemini",
				Buckets: []model.ModelQuotaInfo{{
					ID:                    "gemini-5h",
					Family:                &geminiFam,
					Window:                model.QuotaWindowFiveHour,
					RemainingFraction:     frac,
					Percentage:            int(math.Round(frac * 100)),
					ResetTimeEpochSeconds: &fiveHReset,
				}},
			}},
		}); err != nil {
			t.Fatalf("SaveQuotaSnapshot(%s): %v", id, err)
		}
	}
	seedAcc("acc-host", hostEmail, 1.0)
	seedAcc("acc-pool", poolEmail, 0.824)
	seedAcc("acc-sub", subWorkerEmail, 0.385)

	svc.hostEnv().Observe([]model.HostDetailedStatus{{
		Type:        model.HostTypeApp,
		IsInstalled: true,
		IsRunning:   true,
		Version:     "1.0.0",
		ActiveEmail: &hostEmail,
	}})
	svc.hud.MarkHostIntegrationState(model.HostTypeApp, model.IntegrationManaged, svc.proxyServer, svc.cdpManager)

	now := time.Now()
	nowMs := now.UnixMilli()
	sharedDir := paths.SharedRuntimeDir()
	convDir := filepath.Join(sharedDir, "conversations")

	// 场景 1：父会话历史含未走代理轮次（DB TotalTokens > L1 SessionTotalTokens），最新一轮经 Studio RESET_FIRST 接力到 acc-pool，
	// 子代理运行期间父会话 .db mtime 更新（晚于 L1 30s），且 DB LastContextTokens = l1UsedTok + outText。
	// 验证：不得误判 L1 过期而回退显示宿主账号 5h 100%，且子代理项完整携带真实路由账号与额度。
	const (
		parentConv1 = "470a9da1-b581-48ea-9f61-6a7556349158"
		subConv1    = "0adcf4a1-b3c8-43e2-a0d5-c40f6d05eed0"
	)
	parentDB1 := filepath.Join(convDir, parentConv1+".db")
	createTestSessionDBWithSteps(t, parentDB1, [][]byte{
		encodeTestGenMetadataBlob("gemini-4-neon-xhigh", 900000, 0, 0, 0, 500),
		encodeTestGenMetadataBlob("gemini-4-neon-xhigh", 2504, 0, 367000, 0, 84),
	}, [][3]int64{{0, 14, 3}, {1, 15, 3}}, nil)
	laterTime := now.Add(30 * time.Second)
	if err := os.Chtimes(parentDB1, laterTime, laterTime); err != nil {
		t.Fatalf("chtimes parentDB1: %v", err)
	}

	actDB := svc.activityStore.DB()
	if _, err := actDB.Exec(`
		INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms,
			input_tokens, output_tokens, cache_read_tokens, reasoning_tokens,
			model_id, is_official_passthrough, routed_account_id, routed_account_email, host_account_email,
			routing_strategy, is_relayed, session_id, is_subagent, client_source
		) VALUES (
			'p1-turn-latest', ?, 'POST', '/v1/generateContent', 200, 14200,
			2504, 84, 367000, 30,
			'gemini-4-neon-xhigh', 1, 'acc-pool', ?, ?,
			'RESET_FIRST', 1, ?, 0, 'antigravity_app'
		)
	`, nowMs-45000, poolEmail, hostEmail, parentConv1); err != nil {
		t.Fatalf("insert parent1 activity: %v", err)
	}

	subDir1 := filepath.Join(sharedDir, "brain", parentConv1, ".system_generated", "subagents")
	if err := os.MkdirAll(subDir1, 0o755); err != nil {
		t.Fatalf("mkdir subDir1: %v", err)
	}
	subDesc1 := fmt.Sprintf(`{"conversationId":%q,"subagentDescriptor":{"typeName":"browser","role":"Tencent Cloud Browser Navigator"},"state":"SUBAGENT_STATE_ALIVE","spawnStepIndex":12}`, subConv1)
	if err := os.WriteFile(filepath.Join(subDir1, subConv1+".json"), []byte(subDesc1), 0o600); err != nil {
		t.Fatalf("write subDesc1: %v", err)
	}

	reg := proxySrv.GetInFlightRegistry()
	reg.RegisterSessionWithParams(inflight.RegisterSessionParams{
		SessionID:  parentConv1 + "::" + subConv1,
		Host:       "app",
		Email:      poolEmail,
		ModelName:  "gemini-4-hydrogen-tiered-high",
		IsSubagent: true,
		IsOfficial: true,
		AccountID:  "acc-pool",
		Attribution: model.SessionAttribution{
			HostAccountEmail: hostEmail,
			IsRelayed:        true,
			RoutingStrategy:  model.StrategyResetFirst,
		},
	})

	raw1, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t-sub1",
		`{"action":"get_metrics","conversationId":"`+parentConv1+`","domContextWindow":"512K"}`)
	if err != nil {
		t.Fatalf("get_metrics parentConv1: %v", err)
	}
	var m1 model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(raw1), &m1); err != nil {
		t.Fatalf("unmarshal m1: %v", err)
	}
	if m1.Routing == nil || m1.Routing.AccountEmail != poolEmail || !m1.Routing.IsRelayed || m1.Routing.StrategyLabel != "重置优先" {
		t.Fatalf("expected top bar to keep Studio routed account %s (not host %s), got %+v", poolEmail, hostEmail, m1.Routing)
	}
	if m1.Routing.QuotaBadge != "5h 82.40%" {
		t.Fatalf("expected top bar quota '5h 82.40%%', got %q", m1.Routing.QuotaBadge)
	}
	if m1.Subagents == nil || len(m1.Subagents.Items) != 1 {
		t.Fatalf("expected 1 active subagent item, got %+v", m1.Subagents)
	}
	subItem1 := m1.Subagents.Items[0]
	if subItem1.AccountEmail != poolEmail || subItem1.HostAccountEmail != hostEmail || !subItem1.IsRelayed || subItem1.StrategyLabel != "重置优先" || subItem1.QuotaBadge != "5h 82.40%" {
		t.Fatalf("expected subagent item routing & quota for %s, got %+v", poolEmail, subItem1)
	}

	// 场景 2：父会话仅有本地被动快照（无网关记录），Studio 代理开启态下活跃子代理消耗 acc-sub (38.50%)，
	// 顶栏应覆写为子代理实际消耗的账号与额度，而不回退宿主账号 100%；切回 DIRECT 后再显示宿主账号。
	const (
		parentConv2 = "570a9da1-b581-48ea-9f61-6a7556349159"
		subConv2    = "1adcf4a1-b3c8-43e2-a0d5-c40f6d05eed1"
	)
	createTestSessionDBWithSteps(t, filepath.Join(convDir, parentConv2+".db"), [][]byte{
		encodeTestGenMetadataBlob("gemini-4-neon-xhigh", 12000, 0, 8000, 0, 120),
	}, [][3]int64{{0, 14, 3}, {1, 15, 3}}, nil)
	reg.RegisterSessionWithParams(inflight.RegisterSessionParams{
		SessionID:  parentConv2 + "::" + subConv2,
		Host:       "app",
		Email:      subWorkerEmail,
		ModelName:  "gemini-4-hydrogen-tiered-high",
		IsSubagent: true,
		IsOfficial: true,
		AccountID:  "acc-sub",
		Attribution: model.SessionAttribution{
			HostAccountEmail: hostEmail,
			IsRelayed:        true,
			RoutingStrategy:  model.StrategyFailoverRelay,
		},
	})

	raw2, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t-sub2",
		`{"action":"get_metrics","conversationId":"`+parentConv2+`","domContextWindow":"512K"}`)
	if err != nil {
		t.Fatalf("get_metrics parentConv2: %v", err)
	}
	var m2 model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(raw2), &m2); err != nil {
		t.Fatalf("unmarshal m2: %v", err)
	}
	if m2.Routing == nil || m2.Routing.AccountEmail != subWorkerEmail || m2.Routing.QuotaBadge != "5h 38.50%" || !m2.Routing.IsRelayed || m2.Routing.StrategyLabel != "故障转移" {
		t.Fatalf("expected top bar overlaid with active subagent account %s (5h 38.50%%), got %+v", subWorkerEmail, m2.Routing)
	}
	if m2.Performance == nil || m2.Performance.QuotaBadge != "5h 38.50%" {
		t.Fatalf("expected performance quota badge synced to '5h 38.50%%', got %+v", m2.Performance)
	}

	// 宿主切回 DIRECT（关闭 Studio 代理）后，顶栏应恢复为宿主登录账号与宿主额度
	svc.hud.MarkHostIntegrationState(model.HostTypeApp, model.IntegrationDirect, svc.proxyServer, svc.cdpManager)
	raw2Direct, err := svc.composer().Handle(context.Background(), model.HostTypeApp, "t-sub2-direct",
		`{"action":"get_metrics","conversationId":"`+parentConv2+`","domContextWindow":"512K"}`)
	if err != nil {
		t.Fatalf("get_metrics parentConv2 direct: %v", err)
	}
	var m2Direct model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(raw2Direct), &m2Direct); err != nil {
		t.Fatalf("unmarshal m2Direct: %v", err)
	}
	if m2Direct.Routing == nil || m2Direct.Routing.AccountEmail != hostEmail || m2Direct.Routing.QuotaBadge != "5h 100%" {
		t.Fatalf("expected direct host mode to display host account %s (5h 100%%), got %+v", hostEmail, m2Direct.Routing)
	}

	// 场景 3：isHUDL2aSameLatestTurn 应将 L1 OutputTokens + ReasoningTokens 视为与 L2a OutputTokens 同一轮
	out84, reas30, out114 := 84, 30, 114
	l1Turn := &model.ComposerHUDMetrics{
		Context:     &model.ComposerHUDContextMetrics{UsedTokens: 369504},
		Performance: &model.ComposerHUDPerfMetrics{ModelID: "gemini-4-neon-xhigh", OutputTokens: &out84, ReasoningTokens: &reas30},
	}
	l2aTurn := &model.ComposerHUDMetrics{
		Context:     &model.ComposerHUDContextMetrics{UsedTokens: 369588},
		Performance: &model.ComposerHUDPerfMetrics{ModelID: "gemini-4-neon-xhigh", OutputTokens: &out114},
	}
	if !hud.IsL2aSameLatestTurn(l1Turn, l2aTurn) {
		t.Fatal("expected isHUDL2aSameLatestTurn to match when L1 output+reasoning equals L2a output")
	}
}
