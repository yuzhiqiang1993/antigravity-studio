package hud

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/cdp"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/inflight"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestRetainBoundedCacheInitializesAndEvictsOnlyNewKeys(t *testing.T) {
	cache := retainBoundedCache[hudWorkingWindow](nil, "a", 2)
	if cache == nil {
		t.Fatal("nil cache was not initialized")
	}
	cache["a"] = hudWorkingWindow{limit: 1}
	cache["b"] = hudWorkingWindow{limit: 2}

	kept := retainBoundedCache(cache, "a", 2)
	kept["a"] = hudWorkingWindow{limit: 3}
	if len(kept) != 2 || kept["a"].limit != 3 || kept["b"].limit != 2 {
		t.Fatalf("overwriting an existing key cleared the cache: %#v", kept)
	}

	evicted := retainBoundedCache(kept, "c", 2)
	if len(evicted) != 0 {
		t.Fatalf("new key at capacity did not clear the cache: %#v", evicted)
	}
	evicted["c"] = hudWorkingWindow{limit: 4}
	if len(evicted) != 1 || evicted["c"].limit != 4 {
		t.Fatalf("cache after eviction = %#v", evicted)
	}
}

func TestInFlightBYOKRoutingModelLabel(t *testing.T) {
	sess := model.ActiveSessionNodeState{
		ModelName: "GPT-6.2-Astra (Max)",
		SessionAttribution: model.SessionAttribution{
			RequestedModelID: "byok-gpt-6-2-astra-db498837-max",
			RuntimeModelID:   "MODEL_PLACEHOLDER_M999",
			UpstreamModelID:  "gpt-6.2-astra",
		},
	}
	if got := BuildRoutingFromSession(nil, &sess, "", "").DisplayModel; got != sess.ModelName {
		t.Fatalf("display model = %q, want %q", got, sess.ModelName)
	}
	sess.ModelName = sess.RequestedModelID
	if got := BuildRoutingFromSession(nil, &sess, "", "").DisplayModel; got != "" {
		t.Fatalf("upstream evidence incorrectly used as the called model: %q", got)
	}
	sess.UpstreamModelID = ""
	if got := BuildRoutingFromSession(nil, &sess, "", "").DisplayModel; got != "" {
		t.Fatalf("only internal identifiers available, got %q", got)
	}
}

func TestHistoricalRoutingKeepsModelEvidenceOnLatestRequest(t *testing.T) {
	name := "new-model"
	provider := "Provider"
	reported := `{"upstream_model_id":"old-target","response_model_id":"old-response"}`
	previous := model.ActivityLog{ID: "previous", ProviderName: &provider, ModelIdentityJSON: &reported}
	latest := model.ActivityLog{ID: "latest", ModelID: &name}
	route := buildComposerHUDRoutingFromActivity(&Deps{}, latest, previous, nil, "", "en")
	if route.DisplayModel != name || route.UpstreamModelID != "" || route.ResponseModelID != "" {
		t.Fatalf("prior request's evidence leaked into latest model: %+v", route)
	}
}

func TestCalledModelNeverFallsBackToResponseEvidence(t *testing.T) {
	const reported = "provider-response-only"
	sess := model.ActiveSessionNodeState{SessionAttribution: model.SessionAttribution{ResponseModelID: reported}}
	json := `{"response_model_id":"provider-response-only","provider_model_id":"configured-target"}`
	row := model.ActivityLog{ModelIdentityJSON: &json}
	for _, route := range []*model.ComposerHUDRoutingMetrics{
		BuildRoutingFromSession(nil, &sess, "", "en"),
		buildComposerHUDRoutingFromActivity(&Deps{}, row, row, nil, "", "en"),
	} {
		if route.DisplayModel != "" || route.RequestedModelID != "" || route.UpstreamModelID != "" || route.ResponseModelID != reported {
			t.Fatalf("response used as called or sent model: %+v", route)
		}
	}
}

func TestHUDContextPreservesWorkingLimitOverPhysicalFallback(t *testing.T) {
	phys := int64(1_048_576)
	reg := store.NewOfficialIdentityRegistry("")
	reg.LearnFromCatalogModels([]model.OfficialCatalogModel{{
		CatalogModelID: "gemini-4-neon-high",
		DisplayName:    "Gemini 4 Neon (High)",
		MaxTokens:      &phys,
		ContextWindow:  &phys,
	}})

	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	probe := &catalog.Probe{}

	// 1. L1 在 CatalogProbe 缺席退回物理窗口(1048576)时，保留网关落盘的 official_compression 工作窗口
	cb := &model.ContextBreakdown{
		ContextLimit:         896_000,
		PhysicalContextLimit: phys,
		CompressionThreshold: 120_000,
		LimitKind:            requestctx.LimitKindOfficialCompression,
	}
	l1Ctx := buildGatewayContextMetricsWithCandidates(reg, cfgStore, probe, "gemini-4-neon-high", nil, "本地记录", 92_700, cb, 47, 1_000_000)
	if l1Ctx.LimitTokens != 896_000 || l1Ctx.PhysicalContextLimit != phys ||
		l1Ctx.CompressionThreshold != 120_000 || l1Ctx.LimitKind != requestctx.LimitKindOfficialCompression {
		t.Fatalf("L1 fallback overwrote working limit with physical: %+v", l1Ctx)
	}

	// 若历史是 custom_compression 但当前配置已移除该自定义策略，则仅保留物理容量
	cbRemovedCustom := &model.ContextBreakdown{
		ContextLimit:         500_000,
		PhysicalContextLimit: phys,
		CompressionThreshold: 100_000,
		LimitKind:            requestctx.LimitKindCustomCompression,
	}
	removedCtx := buildGatewayContextMetricsWithCandidates(reg, cfgStore, probe, "gemini-4-neon-high", nil, "本地记录", 92_700, cbRemovedCustom, 47, 0)
	if removedCtx.LimitTokens != 0 || removedCtx.PhysicalContextLimit != phys || removedCtx.LimitKind != "" || removedCtx.CompressionThreshold != 0 {
		t.Fatalf("stale custom_compression should not survive config removal: %+v", removedCtx)
	}

	// 2. L2a 宿主语言服务回报更小的 MaxContextTokens 时，不因物理窗口退化而被丢弃
	l2aLimit, l2aPhys, _, l2aKind := resolveHUDContextProfile(reg, cfgStore, probe, "gemini-4-neon-high", 896_000, 1_000_000)
	if l2aLimit != 896_000 || l2aPhys != phys || l2aKind != "host_reported" {
		t.Fatalf("L2a MaxContextTokens lost to physical fallback: limit=%d phys=%d kind=%q", l2aLimit, l2aPhys, l2aKind)
	}

	// 3. L2b (session_db) 在同官方模型下仅解析出 physical 时，继承 L1 的工作窗口与阈值
	l1Metrics := &model.ComposerHUDMetrics{
		Routing: &model.ComposerHUDRoutingMetrics{IsOfficial: true, DisplayModel: "gemini-4-neon-high"},
		Context: l1Ctx,
	}
	dbLimit, dbPhys, dbThresh, dbKind := resolveHUDContextProfile(reg, cfgStore, probe, "gemini-4-neon-high", 0, 1_000_000)
	dbRem, dbPct := computeHUDContextPercent(92_700, dbLimit)
	dbMetrics := &model.ComposerHUDMetrics{
		Context: &model.ComposerHUDContextMetrics{
			UsedTokens:           92_700,
			LimitTokens:          dbLimit,
			RemainingTokens:      dbRem,
			UsedPercent:          dbPct,
			PhysicalContextLimit: dbPhys,
			CompressionThreshold: dbThresh,
			LimitKind:            dbKind,
			ModelID:              "gemini-4-neon-high",
		},
	}
	applyDBRouteAttribution(dbMetrics, l1Metrics)
	if dbMetrics.Context.LimitTokens != 896_000 || dbMetrics.Context.CompressionThreshold != 120_000 ||
		dbMetrics.Context.LimitKind != requestctx.LimitKindOfficialCompression {
		t.Fatalf("L2b failed to inherit official working limit from L1: %+v", dbMetrics.Context)
	}

	// 3b. mergeCascadeHUDMetrics (L2a 胜出但仅拿到物理窗口时) 继承同模型 L1 的工作窗口
	l2aFallback := &model.ComposerHUDMetrics{
		Context: &model.ComposerHUDContextMetrics{
			UsedTokens:           92_700,
			PhysicalContextLimit: phys,
			ModelID:              "gemini-4-neon-high",
		},
		Performance: &model.ComposerHUDPerfMetrics{ModelID: "gemini-4-neon-high"},
	}
	mergedL2a := mergeCascadeHUDMetrics(l1Metrics, l2aFallback, true, false, hudSessionAggregates{}, session.SessionDBHUDDetail{}, false, 0, false)
	if mergedL2a.Context.LimitTokens != 896_000 || mergedL2a.Context.CompressionThreshold != 120_000 ||
		mergedL2a.Context.LimitKind != requestctx.LimitKindOfficialCompression {
		t.Fatalf("mergeCascadeHUDMetrics failed to inherit official working limit from L1: %+v", mergedL2a.Context)
	}

	// 4. 直连覆写带有 "Orchestrator " 前缀与粗糙 "1M" DOM 标签时，同模型不得抹除压缩工作窗口
	directMetrics := &model.ComposerHUDMetrics{
		SourceKind: "gateway",
		Context: &model.ComposerHUDContextMetrics{
			UsedTokens:           92_700,
			LimitTokens:          896_000,
			PhysicalContextLimit: phys,
			CompressionThreshold: 120_000,
			LimitKind:            requestctx.LimitKindOfficialCompression,
			ModelID:              "gemini-4-neon-high",
		},
	}
	applyDirectHostHUDOverride(&Deps{Sessions: session.NewReader(), ConfigStore: cfgStore, CatalogProbe: probe}, context.Background(), model.HostTypeIDE, "conv-1", directMetrics, "Orchestrator Gemini 4 Neon High", 1_000_000, "zh-CN")
	if directMetrics.Context.LimitTokens != 896_000 || directMetrics.Context.LimitKind != requestctx.LimitKindOfficialCompression {
		t.Fatalf("direct host override clobbered working limit with dom/physical: %+v", directMetrics.Context)
	}
}

func TestHUDDirectHostOfflineBlocksCredentialFallback(t *testing.T) {
	deps := &Deps{}
	if isHUDHostDirect(deps, t.Context(), model.HostTypeApp, "") {
		t.Fatal("缺少宿主观测时不应假定直连")
	}
	deps.ObservedHosts = func() []model.HostDetailedStatus {
		return []model.HostDetailedStatus{{Type: model.HostTypeApp, ActiveEmail: new("stale@example.test")}}
	}
	deps.ReadConfiguredHostEmail = func(context.Context, model.HostType) string {
		t.Fatal("已观测到宿主离线，不应回退读取本地凭据")
		return ""
	}
	if email, acc := resolveDirectHostHUDAccount(deps, t.Context(), model.HostTypeApp, ""); email != "" || acc != nil {
		t.Fatal("离线宿主不应使用上次观测到的邮箱")
	}
}

func TestHUDWorkingWindowAcrossSnapshots(t *testing.T) {
	const id = "gemini-test[1m]"
	const physical = int64(1_048_576)
	const working = int64(896_000)
	reg := store.NewOfficialIdentityRegistry("")
	capacity := physical
	reg.LearnFromCatalogModels([]model.OfficialCatalogModel{{CatalogModelID: id, ContextWindow: &capacity}})
	coordinator := NewCoordinator()
	now := time.Now()
	frame := func(conversation, modelID string, revision, reported, used int64) *model.ComposerHUDContextMetrics {
		limit, phys, threshold, kind := resolveHUDContextProfile(reg, nil, nil, modelID, reported, 1_000_000)
		ctx := &model.ComposerHUDContextMetrics{ModelID: modelID, UsedTokens: used, LimitTokens: limit, PhysicalContextLimit: phys, CompressionThreshold: threshold, LimitKind: kind}
		ctx.RemainingTokens, ctx.UsedPercent = computeHUDContextPercent(used, limit)
		now = now.Add(time.Millisecond)
		coordinator.reconcileWorkingWindow(conversation, ctx, revision, now)
		return ctx
	}
	if ctx := frame("a", id, 1, physical, 40_000); ctx.LimitTokens != 0 || ctx.PhysicalContextLimit != physical {
		t.Fatalf("cold capacity-only frame = %+v", ctx)
	}
	frame("a", id, 1, working, 75_000)
	for _, reported := range []int64{0, physical} {
		ctx := frame("a", id, 1, reported, 89_600)
		if ctx.LimitTokens != working || ctx.UsedPercent != 10 || ctx.RemainingTokens != working-89_600 {
			t.Fatalf("working window after host reported %d = %+v", reported, ctx)
		}
	}
	if ctx := frame("b", id, 1, 0, 90_000); ctx.LimitTokens != 0 {
		t.Fatalf("cross-session inheritance = %+v", ctx)
	}
	if ctx := frame("a", id, 2, 0, 90_000); ctx.LimitTokens != 0 {
		t.Fatalf("cross-config inheritance = %+v", ctx)
	}
	frame("a", id, 2, working, 90_000)
	if ctx := frame("a", "gemini-test[128k]", 2, 0, 90_000); ctx.LimitTokens != 0 {
		t.Fatalf("cross-model inheritance = %+v", ctx)
	}
	frame("a", id, 2, working, 90_000)
	smaller := &model.ComposerHUDContextMetrics{ModelID: id, PhysicalContextLimit: 128_000}
	coordinator.reconcileWorkingWindow("a", smaller, 2, now.Add(time.Millisecond))
	if smaller.LimitTokens != 0 || smaller.PhysicalContextLimit != 128_000 {
		t.Fatalf("working window exceeds new capacity: %+v", smaller)
	}
	cb := &model.ContextBreakdown{ContextLimit: physical, PhysicalContextLimit: physical, LimitKind: requestctx.LimitKindPhysical}
	if ctx := buildGatewayContextMetricsWithCandidates(reg, nil, nil, id, nil, "", 89_600, cb, 0, 0); ctx.LimitTokens != 0 || ctx.PhysicalContextLimit != physical {
		t.Fatalf("unverified gateway physical limit used as working limit: %+v", ctx)
	}
}

func TestInFlightHUDContextPreservesBYOKAliasAndRecalculatesOnModelSwitch(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	byokWindow := int64(400_000)
	if err := cfgStore.Update(func(cfg *model.AppConfig) error {
		cfg.ProviderModelBindings = append(cfg.ProviderModelBindings, model.ProviderModelBinding{
			BindingID:        "bind-sol",
			ProviderConfigID: "prov-magpie",
			Source:           "byok",
			ProviderModelID:  "gpt-6.2-sol",
			DisplayName:      "GPT-6.2-Sol (MAX)",
			TokenLimits:      model.ModelTokenLimits{ContextWindow: &byokWindow},
		})
		bindingID := "bind-sol"
		cfg.ModelRouteVariants = append(cfg.ModelRouteVariants, model.ModelRouteVariant{
			VariantID:      "var-sol",
			CatalogModelID: "MODEL_PLACEHOLDER_M995",
			RuntimeModelID: "custom-gpt-6.2-sol-max",
			DisplayName:    "GPT-6.2-Sol (MAX)",
			BindingID:      &bindingID,
		})
		return nil
	}); err != nil {
		t.Fatalf("cfgStore.Update: %v", err)
	}
	deps := &Deps{Sessions: session.NewReader(), ConfigStore: cfgStore}

	// 1. BYOK 同模型在途流式尚未返回 usage 时，anchor.ModelID（请求占位 ID）与 sess.RuntimeModelID 不同，
	//    仍应识别为同一模型并完整保留上下文，不得置空隐藏。
	baseSame := &model.ComposerHUDMetrics{
		ConversationID: "conv-byok",
		SourceKind:     "gateway",
		Context: &model.ComposerHUDContextMetrics{
			ModelID:       "MODEL_PLACEHOLDER_M995",
			UsedTokens:    299_000,
			LimitTokens:   400_000,
			UsedPercent:   74.8,
			LimitKind:     requestctx.LimitKindPhysical,
			BreakdownKind: "gateway_5",
			StepsCount:    79,
		},
		Routing: &model.ComposerHUDRoutingMetrics{
			IsOfficial:       false,
			RequestedModelID: "MODEL_PLACEHOLDER_M995",
			RuntimeModelID:   "custom-gpt-6.2-sol-max",
			UpstreamModelID:  "gpt-6.2-sol",
			DisplayModel:     "GPT-6.2-Sol (MAX)",
		},
	}
	sessSame := &model.ActiveSessionNodeState{
		SessionID:        "conv-byok",
		ModelName:        "GPT-6.2-Sol (MAX)",
		RequestedModelID: "MODEL_PLACEHOLDER_M995",
		RuntimeModelID:   "custom-gpt-6.2-sol-max",
		UpstreamModelID:  "gpt-6.2-sol",
		ActionKind:       "responding",
		ActionLabel:      "生成回复",
	}
	outSame := applyInFlightHUDMetrics(deps, baseSame, hudSessionAggregates{}, sessSame, "conv-byok", model.PromptOptimizeStyleConcise, 0, "zh-CN", time.Now().UnixMilli())
	if outSame.Context == nil {
		t.Fatal("in-flight BYOK same-model snapshot hid context")
	}
	if outSame.Context.UsedTokens != 299_000 || outSame.Context.LimitTokens != 400_000 || outSame.Context.BreakdownKind != "gateway_5" {
		t.Fatalf("unexpected same-model in-flight context: %+v", outSame.Context)
	}

	// 2. 同会话切换到新模型且本轮尚未返回 usage：不隐藏上下文，保留已用 token 并按新模型重算分母。
	baseOther := &model.ComposerHUDMetrics{
		ConversationID: "conv-switch",
		SourceKind:     "gateway",
		Context: &model.ComposerHUDContextMetrics{
			ModelID:       "gemini-4-hydrogen-high",
			UsedTokens:    299_000,
			LimitTokens:   896_000,
			UsedPercent:   33.4,
			LimitKind:     requestctx.LimitKindOfficialCompression,
			BreakdownKind: "gateway_5",
			StepsCount:    20,
		},
		Routing: &model.ComposerHUDRoutingMetrics{
			IsOfficial:       true,
			RequestedModelID: "gemini-4-hydrogen-high",
			RuntimeModelID:   "gemini-4-hydrogen-high",
		},
	}
	outSwitchBYOK := applyInFlightHUDMetrics(deps, baseOther, hudSessionAggregates{}, sessSame, "conv-switch", model.PromptOptimizeStyleConcise, 0, "zh-CN", time.Now().UnixMilli())
	if outSwitchBYOK.Context == nil {
		t.Fatal("in-flight model-switch snapshot hid context")
	}
	if outSwitchBYOK.Context.UsedTokens != 299_000 || outSwitchBYOK.Context.LimitTokens != 400_000 || outSwitchBYOK.Context.BreakdownKind != "total_only" {
		t.Fatalf("model switch should recalculate new working window without hiding context: %+v", outSwitchBYOK.Context)
	}

	// 3. 切换到冷启动未知工作窗口的官方模型：保留已用 token 且分母清零（不泄露旧模型 896K 分母）。
	sessUnknown := &model.ActiveSessionNodeState{
		SessionID:        "conv-switch",
		RequestedModelID: "unseen-official-model",
		RuntimeModelID:   "unseen-official-model",
		ActionKind:       "thinking",
	}
	outSwitchUnknown := applyInFlightHUDMetrics(deps, baseOther, hudSessionAggregates{}, sessUnknown, "conv-switch", model.PromptOptimizeStyleConcise, 0, "zh-CN", time.Now().UnixMilli())
	if outSwitchUnknown.Context == nil || outSwitchUnknown.Context.UsedTokens != 299_000 || outSwitchUnknown.Context.LimitTokens != 0 {
		t.Fatalf("switch to unknown-limit model should keep used tokens with zero limit: %+v", outSwitchUnknown.Context)
	}
}

func appendTestProtoVarint(dst []byte, fieldNum uint64, v uint64) []byte {
	dst = appendProtoVarintRaw(dst, fieldNum<<3) // varint 的线类型为 0。
	return appendProtoVarintRaw(dst, v)
}

func appendTestProtoBytes(dst []byte, fieldNum uint64, data []byte) []byte {
	dst = appendProtoVarintRaw(dst, (fieldNum<<3)|2)
	dst = appendProtoVarintRaw(dst, uint64(len(data)))
	return append(dst, data...)
}

func appendProtoVarintRaw(dst []byte, v uint64) []byte {
	for v >= 0x80 {
		dst = append(dst, byte(v)|0x80)
		v >>= 7
	}
	return append(dst, byte(v))
}

func encodeTestLiveToolMetadata(toolName, argsJSON string, started time.Time) []byte {
	var ts []byte
	ts = appendTestProtoVarint(ts, 1, uint64(started.Unix()))
	ts = appendTestProtoVarint(ts, 2, uint64(started.Nanosecond()))
	var call []byte
	call = appendTestProtoBytes(call, 2, []byte(toolName))
	call = appendTestProtoBytes(call, 3, []byte(argsJSON))
	var meta []byte
	meta = appendTestProtoBytes(meta, 1, ts)
	meta = appendTestProtoBytes(meta, 4, call)
	meta = appendTestProtoBytes(meta, 32, ts)
	return meta
}

func TestBuildMetricsOverlaysLocalToolDuringRetiringAndWatcherPushesChange(t *testing.T) {
	t.Setenv("LC_ALL", "zh_CN.UTF-8")
	convID := "12345678-1234-4123-8123-1234567890ab"
	rootDir := t.TempDir()
	dbPath := session.ConversationDBPath(rootDir, convID)
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		CREATE TABLE steps (idx INTEGER PRIMARY KEY, step_type INTEGER, status INTEGER, metadata BLOB);
		CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB);
	`); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	meta := encodeTestLiveToolMetadata("edit_file", `{"file_path":"/repo/pkg/main.go"}`, now)
	if _, err := db.Exec(`INSERT INTO steps VALUES (1, 132, 2, ?)`, meta); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	proxyServer := proxy.NewServer(nil, nil, nil, nil, nil, nil)
	reg := proxyServer.GetInFlightRegistry()
	defer reg.Close()
	reqID := reg.RegisterSessionWithParams(inflight.RegisterSessionParams{
		SessionID:  convID,
		Host:       "app",
		Email:      "dev@example.com",
		ModelName:  "gemini-4-neon-xhigh",
		IsOfficial: true,
	})
	reg.SetLiveAction(reqID, "tool_call", "edit_file", "main.go", false)
	reg.CompleteSession(reqID, 320, 4800)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	coord := NewCoordinator()
	deps := &Deps{
		Sessions:    session.NewReader(),
		HUD:         coord,
		ProxyServer: proxyServer,
		CDPManager:  cdp.NewCDPManager(),
		SessionRootsList: func() []session.Root {
			return []session.Root{{RootDir: rootDir, SourceType: model.SessionSourceStandaloneApp}}
		},
		OpContext: func() context.Context { return ctx },
		GoTracked: func(fn func()) { go fn() },
	}

	// 1. Retiring 300ms 窗口内，已启动的本地工具步骤应直接叠加展示，同时保留 4800 终态上下文。
	metrics := BuildMetrics(deps, ctx, model.HostTypeApp, convID, "", "")
	if metrics == nil || metrics.Performance == nil {
		t.Fatalf("expected HUD metrics, got %+v", metrics)
	}
	if metrics.Context == nil || metrics.Context.UsedTokens != 4800 {
		t.Fatalf("retiring context lost: %+v", metrics.Context)
	}
	if metrics.Performance.Status != "streaming" || metrics.Performance.ActionLabel != "编辑文件" || metrics.Performance.ActionTarget != "main.go" {
		t.Fatalf("expected local tool overlay during retiring, got %+v", metrics.Performance)
	}

	// 2. 本地步骤监视器在 120ms 级别探测到步骤变化后主动推入 HUD pushCh，并可随 ctx 取消退出。
	WatchLocalStepsForConversation(deps, convID, now.UnixMilli()-500, now.UnixMilli())
	select {
	case pushedID := <-coord.PushCh():
		if pushedID != convID {
			t.Fatalf("pushed convID = %q, want %q", pushedID, convID)
		}
	case <-time.After(time.Second):
		t.Fatal("expected local step watcher to enqueue HUD push")
	}
	cancel()
}

func TestLocalStepTopologyNodePrefersDisplayNameOverRuntimePlaceholder(t *testing.T) {
	const slot = "MODEL_PLACEHOLDER_M981"
	cfg, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Update(func(c *model.AppConfig) error {
		c.ModelRouteVariants = []model.ModelRouteVariant{{
			VariantID: "v-grok", RuntimeModelID: slot, DisplayName: "Grok 4.7",
		}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	step := &session.SessionDBLiveStep{StepIndex: 7, StepType: 132, Status: 2, ToolName: "run_command"}
	build := func(t *testing.T, deps *Deps, row store.LocalStepActivityRow) model.ActiveSessionNodeState {
		t.Helper()
		row.SessionID = "11111111-2222-3333-4444-555555555555"
		row.StatusCode = 200
		_, ok, cand := parseLocalStepCandidateRow(row)
		if !ok {
			t.Fatal("expected valid candidate")
		}
		return buildLocalRunningTopologyNode(deps, &cand, step, "app", "Antigravity App", "", 0)
	}

	t.Run("byok with display_name and reasoning_profile", func(t *testing.T) {
		node := build(t, &Deps{ConfigStore: cfg}, store.LocalStepActivityRow{
			ModelID: slot, ProviderName: "ThirdParty",
			ModelIdentityJSON: `{
				"requested_model_id":"MODEL_PLACEHOLDER_M981",
				"catalog_model_id":"byok-grok-4-7-12345678-xhigh",
				"runtime_model_id":"MODEL_PLACEHOLDER_M981",
				"provider_model_id":"grok/grok-4.7",
				"upstream_model_id":"grok/grok-4.7",
				"response_model_id":"grok-4.7-release",
				"display_name":"Grok 4.7 (Extra High)",
				"reasoning_profile":{"level":"x_high"}
			}`,
		})
		if node.RequestedModelID != slot || node.RuntimeModelID != slot || node.UpstreamModelID != "grok/grok-4.7" || node.ResponseModelID != "grok-4.7-release" {
			t.Fatalf("model IDs changed: %+v", node.SessionAttribution)
		}
		route := BuildRoutingFromSession(nil, &node, "", "zh-CN")
		if node.ModelName != "Grok 4.7 (Extra High)" || route.DisplayModel != node.ModelName {
			t.Fatalf("expected recorded name and reasoning level, got node=%q route=%q", node.ModelName, route.DisplayModel)
		}
	})

	t.Run("byok missing display_name falls back to config then upstream", func(t *testing.T) {
		row := store.LocalStepActivityRow{
			ModelID: slot, ProviderName: "ThirdParty",
			ModelIdentityJSON: `{
				"requested_model_id":"MODEL_PLACEHOLDER_M981",
				"runtime_model_id":"MODEL_PLACEHOLDER_M981",
				"upstream_model_id":"grok/grok-4.7",
				"reasoning_profile":{"level":"x_high"}
			}`,
		}
		deps := &Deps{ConfigStore: cfg}
		node := build(t, deps, row)
		log := model.ActivityLog{ModelID: &row.ModelID, ModelIdentityJSON: &row.ModelIdentityJSON, ProviderName: &row.ProviderName}
		route := buildComposerHUDRoutingFromActivity(deps, log, log, nil, "", "en")
		if node.ModelName != "Grok 4.7 (X-High)" || route.DisplayModel != node.ModelName || route.RuntimeModelID != slot {
			t.Fatalf("configured model mismatch: node=%q route=%+v", node.ModelName, route)
		}
		if got := build(t, &Deps{}, row).ModelName; got != "grok/grok-4.7" {
			t.Fatalf("upstream fallback = %q", got)
		}
		if route := buildComposerHUDRoutingFromActivity(&Deps{}, log, log, nil, "", "en"); route.DisplayModel != "" || route.UpstreamModelID != "grok/grok-4.7" {
			t.Fatalf("upstream target was used as the called model: %+v", route)
		}
	})

	t.Run("official keeps model id or resolves placeholder", func(t *testing.T) {
		reg := store.NewOfficialIdentityRegistry("")
		reg.LearnFromCatalogModels([]model.OfficialCatalogModel{{
			CanonicalModelID: "claude-sonnet-4-6", RuntimeModelID: "MODEL_PLACEHOLDER_M403",
		}})
		for _, tc := range []struct{ id, want string }{
			{"gemini-4-neon-xhigh", "gemini-4-neon-xhigh"},
			{"MODEL_PLACEHOLDER_M403", "claude-sonnet-4-6"},
		} {
			row := store.LocalStepActivityRow{ModelID: tc.id, IsOfficialPassthrough: true}
			if got := build(t, &Deps{Identities: reg}, row).ModelName; got != tc.want {
				t.Errorf("model %q: got %q, want %q", tc.id, got, tc.want)
			}
		}
	})
}
