package auth

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestResolveAccountWakeCandidatesDynamic(t *testing.T) {
	tmpDir := t.TempDir()
	paths := store.NewAppDataPaths(tmpDir)
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}

	order1 := int64(1)
	order2 := int64(2)
	order3 := int64(3)

	officialModels := []model.OfficialCatalogModel{
		{
			CatalogModelID: "gemini-3.8-pro",
			Roles:          []string{"agent"},
			AgentSortOrder: &order2,
		},
		{
			CatalogModelID: "gemini-3.8-flash-high",
			Roles:          []string{"agent"},
			AgentSortOrder: &order1,
		},
		{
			CatalogModelID: "claude-sonnet-4-6",
			Roles:          []string{"agent"},
			AgentSortOrder: &order1,
		},
		{
			CatalogModelID: "claude-opus-5-5",
			Roles:          []string{"agent"},
			AgentSortOrder: &order3,
		},
		{
			CatalogModelID: "gemini-4-argon",
			Roles:          []string{"agent"},
			AgentSortOrder: &order1,
		},
		{
			CatalogModelID: "gpt-4o",
			Roles:          []string{"agent"},
			AgentSortOrder: &order1,
		},
		{
			CatalogModelID: "gemini-3.1-flash-image",
			Roles:          []string{"image_generation"},
		},
		{
			CatalogModelID: "gemini-2.5-flash-tab",
			Roles:          []string{"tab"},
		},
	}

	runner := NewAccountWakeRunner(nil,
		accountStore,
		network.NewRegistry(),
		nil,
		func() []model.OfficialCatalogModel { return officialModels },
		nil,
		nil,
	)

	// Case 1: 账号 A 拥有 Gemini 与 Claude 两个模型族的权限
	accA := model.AccountInfo{
		ID:      "acc-a",
		Profile: model.AccountProfile{Email: "a@example.com", Tier: "PRO"},
	}
	snapA := model.AccountQuotaSnapshot{
		AccountID: "acc-a",
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-3.8-flash-high"},
			{ID: "gemini-3.8-pro"},
			{ID: "gemini-3.1-flash-image"},
			{ID: "gemini-2.5-flash-tab"},
			{ID: "gpt-4o"},
			{ID: "gemini-4-argon"},
			{ID: "claude-sonnet-4-6"},
			{ID: "claude-opus-5-5"},
		},
	}
	_ = accountStore.SaveQuotaSnapshot(accA.ID, snapA)

	// 验证 Gemini 候选：按 agent_sort_order 排序，包含普通与 Gemini 4 模型
	geminiCandidates := runner.resolveAccountWakeCandidates(accA, model.AccountWakeTargetGemini)
	wantGemini := []string{"gemini-3.8-flash-high", "gemini-4-argon", "gemini-3.8-pro"}
	if !reflect.DeepEqual(geminiCandidates, wantGemini) {
		t.Fatalf("accA Gemini candidates = %v, want %v", geminiCandidates, wantGemini)
	}

	// 验证 Claude 候选：按官方顺序提取
	claudeCandidates := runner.resolveAccountWakeCandidates(accA, model.AccountWakeTargetClaude)
	wantClaude := []string{"claude-sonnet-4-6", "claude-opus-5-5"}
	if !reflect.DeepEqual(claudeCandidates, wantClaude) {
		t.Fatalf("accA Claude candidates = %v, want %v", claudeCandidates, wantClaude)
	}

	// Case 2: 账号 B 中禁用模型被排除，可用 Gemini 模型正常保留
	accB := model.AccountInfo{
		ID:      "acc-b",
		Profile: model.AccountProfile{Email: "b@example.com", Tier: "PRO"},
	}
	snapB := model.AccountQuotaSnapshot{
		AccountID: "acc-b",
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-3.8-flash-high"},
			{ID: "gemini-4-argon-disabled", Disabled: true},
			{ID: "claude-sonnet-4-6"},
		},
	}
	_ = accountStore.SaveQuotaSnapshot(accB.ID, snapB)

	geminiB := runner.resolveAccountWakeCandidates(accB, model.AccountWakeTargetGemini)
	if !reflect.DeepEqual(geminiB, []string{"gemini-3.8-flash-high"}) {
		t.Fatalf("accB Gemini candidates = %v, want [gemini-3.8-flash-high]", geminiB)
	}

	// Case 3: 账号 C 无 Claude 权限
	accC := model.AccountInfo{
		ID:           "acc-c",
		ClaudeStatus: model.ProviderStatusRestricted,
		Profile:      model.AccountProfile{Email: "c@example.com", Tier: "FREE"},
	}
	snapC := model.AccountQuotaSnapshot{
		AccountID: "acc-c",
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-3.8-flash-high"},
		},
	}
	_ = accountStore.SaveQuotaSnapshot(accC.ID, snapC)

	claudeC := runner.resolveAccountWakeCandidates(accC, model.AccountWakeTargetClaude)
	if len(claudeC) != 0 {
		t.Fatalf("accC should have empty Claude candidates, got %v", claudeC)
	}
}

func newSingleWakeTestRunner(t *testing.T) (*AccountWakeRunner, model.AccountInfo) {
	t.Helper()
	tmpDir := t.TempDir()
	paths := store.NewAppDataPaths(tmpDir)
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}

	acc := model.AccountInfo{
		ID:      "acc-single",
		Profile: model.AccountProfile{Email: "single@example.com", Tier: "PRO"},
		Tokens: model.OAuthTokens{
			AccessToken: "test-token",
		},
	}
	if err := accountStore.SaveAccount(acc); err != nil {
		t.Fatal(err)
	}

	snap := model.AccountQuotaSnapshot{
		AccountID: "acc-single",
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-3.8-flash-high"},
			{ID: "claude-sonnet-4-6"},
		},
	}
	if err := accountStore.SaveQuotaSnapshot(acc.ID, snap); err != nil {
		t.Fatal(err)
	}

	officialModels := []model.OfficialCatalogModel{
		{CatalogModelID: "gemini-3.8-flash-high", Roles: []string{"agent"}},
		{CatalogModelID: "claude-sonnet-4-6", Roles: []string{"agent"}},
	}

	runner := NewAccountWakeRunner(nil,
		accountStore,
		network.NewRegistry(),
		nil,
		func() []model.OfficialCatalogModel { return officialModels },
		nil,
		nil,
	)

	return runner, acc
}

func TestWakeSingleReplacementKeepsCancellation(t *testing.T) {
	runner, acc := newSingleWakeTestRunner(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	entered := make(chan context.Context)
	runner.wake = func(ctx context.Context, _ *model.AccountInfo, _ string, _ []string, _ string, _ *network.Registry, _ network.ProjectIDWriter) (*AccountWakeResult, error) {
		entered <- ctx
		<-ctx.Done()
		// 模拟取消与成功响应交错，旧任务仍拿到了结果。
		return &AccountWakeResult{Success: true, ExecutedModelID: "gemini-3.8-flash-high"}, nil
	}
	start := func() (context.Context, <-chan error) {
		done := make(chan error, 1)
		go func() {
			_, err := runner.WakeSingle(ctx, acc.ID, []model.AccountWakeTarget{model.AccountWakeTargetGemini}, "ping")
			done <- err
		}()
		select {
		case started := <-entered:
			return started, done
		case err := <-done:
			t.Fatalf("wake ended before reaching the fake transport: %v", err)
			return nil, nil
		}
	}

	first, firstDone := start()
	second, secondDone := start()
	if first.Err() == nil || second.Err() != nil {
		t.Fatal("replacement must cancel only the first wake")
	}
	if err := <-firstDone; err != nil {
		t.Fatal(err)
	}
	if saved, err := runner.account.GetAccount(ctx, acc.ID); err != nil || saved.GeminiStatus == model.ProviderStatusAvailable {
		t.Errorf("superseded wake must not update the account: %v", err)
	}
	runner.StopSingle(acc.ID)
	if second.Err() == nil {
		t.Error("first wake cleanup removed the replacement's cancellation")
	}
	cancel()
	if err := <-secondDone; err != nil {
		t.Fatal(err)
	}
}

func TestBatchStopLeavesQuickWakeRunning(t *testing.T) {
	runner, acc := newSingleWakeTestRunner(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	entered := make(chan context.Context, 1)
	runner.wake = func(probe context.Context, _ *model.AccountInfo, _ string, _ []string, _ string, _ *network.Registry, _ network.ProjectIDWriter) (*AccountWakeResult, error) {
		entered <- probe
		<-probe.Done()
		return &AccountWakeResult{Success: false}, probe.Err()
	}
	done := make(chan error, 1)
	go func() {
		_, err := runner.WakeSingle(ctx, acc.ID, []model.AccountWakeTarget{model.AccountWakeTargetGemini}, "ping")
		done <- err
	}()
	var probe context.Context
	select {
	case probe = <-entered:
	case err := <-done:
		t.Fatalf("wake ended before the probe: %v", err)
	}
	runner.Stop()
	if probe.Err() != nil {
		t.Fatal("batch stop canceled the quick wake")
	}
	runner.StopSingle(acc.ID)
	if probe.Err() == nil {
		t.Fatal("StopSingle did not cancel the quick wake")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestStaleWakeProgressIsDropped(t *testing.T) {
	runner, _ := newSingleWakeTestRunner(t)
	var seen []bool
	runner.onProgress = func(progress model.AccountWakeProgress) {
		seen = append(seen, progress.IsRunning)
	}
	runner.emitProgress(model.AccountWakeProgress{IsRunning: true}, 2)
	runner.emitProgress(model.AccountWakeProgress{IsRunning: false}, 1)
	if len(seen) != 1 || !seen[0] {
		t.Fatalf("progress events=%v, want only the newer running snapshot", seen)
	}
}

func TestWakeSingleAccount(t *testing.T) {
	runner, acc := newSingleWakeTestRunner(t)
	// mock runner 的 wake 函数
	runner.wake = func(
		ctx context.Context,
		account *model.AccountInfo,
		token string,
		candidates []string,
		prompt string,
		registry *network.Registry,
		_ network.ProjectIDWriter,
	) (*AccountWakeResult, error) {
		return &AccountWakeResult{
			AccountID:       account.ID,
			Email:           account.Profile.Email,
			ModelID:         candidates[0],
			ExecutedModelID: candidates[0],
			Success:         true,
			ResponseText:    "pong",
		}, nil
	}

	targets := []model.AccountWakeTarget{
		model.AccountWakeTargetGemini,
		model.AccountWakeTargetClaude,
	}

	res, err := runner.WakeSingle(context.Background(), acc.ID, targets, "ping")
	if err != nil {
		t.Fatalf("WakeSingle failed: %v", err)
	}
	if res.Status != model.AccountWakeStatusSuccess {
		t.Fatalf("res.Status = %v, want SUCCESS", res.Status)
	}
	if res.GeminiSuccess == nil || !*res.GeminiSuccess {
		t.Fatalf("Gemini should be success")
	}
	if res.ClaudeSuccess == nil || !*res.ClaudeSuccess {
		t.Fatalf("Claude should be success")
	}
}

func TestWakeAssignedStatusAndErrorModelSync(t *testing.T) {
	tmpDir := t.TempDir()
	paths := store.NewAppDataPaths(tmpDir)
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}

	acc := model.AccountInfo{
		ID:           "acc-status",
		GeminiStatus: model.ProviderStatusAvailable,
		ClaudeStatus: model.ProviderStatusAvailable,
		Profile:      model.AccountProfile{Email: "status@example.com", Tier: "PRO"},
		Tokens:       model.OAuthTokens{AccessToken: "test-token"},
	}
	if err := accountStore.SaveAccount(acc); err != nil {
		t.Fatal(err)
	}
	_ = accountStore.SaveQuotaSnapshot(acc.ID, model.AccountQuotaSnapshot{
		AccountID: acc.ID,
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-3.8-flash-high"},
			{ID: "gemini-3.8-pro"},
			{ID: "claude-sonnet-4-6"},
		},
	})

	officialModels := []model.OfficialCatalogModel{
		{CatalogModelID: "gemini-3.8-flash-high", Roles: []string{"agent"}},
		{CatalogModelID: "gemini-3.8-pro", Roles: []string{"agent"}},
		{CatalogModelID: "claude-sonnet-4-6", Roles: []string{"agent"}},
	}

	runner := NewAccountWakeRunner(nil,
		accountStore,
		network.NewRegistry(),
		nil,
		func() []model.OfficialCatalogModel { return officialModels },
		nil,
		nil,
	)

	// 1. Gemini 500 服务端错误不应标记为 RESTRICTED；Claude 403 明确权限拒绝应标记为 RESTRICTED
	runner.wake = func(
		ctx context.Context,
		account *model.AccountInfo,
		token string,
		candidates []string,
		prompt string,
		registry *network.Registry,
		_ network.ProjectIDWriter,
	) (*AccountWakeResult, error) {
		if candidates[0] == "gemini-3.8-flash-high" {
			return &AccountWakeResult{
				AccountID:       account.ID,
				ModelID:         candidates[0],
				ExecutedModelID: "gemini-3.8-pro",
				Success:         false,
				ErrorMessage:    "HTTP 503: upstream unavailable",
			}, nil
		}
		return &AccountWakeResult{
			AccountID:       account.ID,
			ModelID:         candidates[0],
			ExecutedModelID: candidates[0],
			Success:         false,
			responseStatus:  403, responseBody: "PERMISSION_DENIED",
			ErrorMessage: "HTTP 403: PERMISSION_DENIED",
		}, nil
	}

	res, err := runner.WakeSingle(
		context.Background(),
		acc.ID,
		[]model.AccountWakeTarget{model.AccountWakeTargetGemini, model.AccountWakeTargetClaude},
		"ping",
	)
	if err != nil {
		t.Fatalf("WakeSingle failed: %v", err)
	}
	if res.GeminiAssignedStatus != nil {
		t.Fatalf("expected nil GeminiAssignedStatus on HTTP 503, got %v", *res.GeminiAssignedStatus)
	}
	if res.GeminiModel == nil || *res.GeminiModel != "gemini-3.8-pro" {
		t.Fatalf("expected GeminiModel=gemini-3.8-pro, got %v", res.GeminiModel)
	}
	if res.ClaudeAssignedStatus == nil || *res.ClaudeAssignedStatus != model.ProviderStatusRestricted {
		t.Fatalf("expected ClaudeAssignedStatus=RESTRICTED on HTTP 403, got %v", res.ClaudeAssignedStatus)
	}

	// 2. wake 返回 error 且附带 ExecutedModelID 时，错误分支也必须同步模型名称
	runner.wake = func(
		ctx context.Context,
		account *model.AccountInfo,
		token string,
		candidates []string,
		prompt string,
		registry *network.Registry,
		_ network.ProjectIDWriter,
	) (*AccountWakeResult, error) {
		return &AccountWakeResult{
			AccountID:       account.ID,
			ModelID:         candidates[0],
			ExecutedModelID: "gemini-3.8-pro",
		}, errors.New("context deadline exceeded")
	}
	errRes, err := runner.WakeSingle(context.Background(), acc.ID, []model.AccountWakeTarget{model.AccountWakeTargetGemini}, "ping")
	if err != nil {
		t.Fatalf("WakeSingle failed: %v", err)
	}
	if errRes.GeminiModel == nil || *errRes.GeminiModel != "gemini-3.8-pro" {
		t.Fatalf("expected GeminiModel updated to gemini-3.8-pro on error, got %v", errRes.GeminiModel)
	}
}

func TestWakeFallbackOrderModelDenialAndRuntimeFallback(t *testing.T) {
	accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	order1, order2 := int64(1), int64(2)
	officialModels := []model.OfficialCatalogModel{
		{CatalogModelID: "gemini-4-neon", RuntimeModelID: "gemini-4-neon-rt", Roles: []string{"agent"}, AgentSortOrder: &order1},
		{CatalogModelID: "gemini-3.8-flash", RuntimeModelID: "gemini-3.8-flash-rt", Roles: []string{"agent"}, AgentSortOrder: &order2},
		{CatalogModelID: "claude-opus-5-5", Roles: []string{"agent"}, AgentSortOrder: &order1},
		{CatalogModelID: "claude-sonnet-4-6", Roles: []string{"agent"}, AgentSortOrder: &order2},
		{CatalogModelID: "gemini-4-argon", RuntimeModelID: "gemini-4-argon", Roles: []string{"agent"}, AgentSortOrder: &order1},
	}

	blindAcc := model.AccountInfo{
		ID:      "blind-acc",
		Profile: model.AccountProfile{Email: "blind@example.com", Tier: model.TierPro},
		Tokens:  model.OAuthTokens{AccessToken: "tok"},
	}
	sharedAcc := model.AccountInfo{
		ID:      "shared-acc",
		Profile: model.AccountProfile{Email: "shared@example.com", Tier: model.TierPro},
		Tokens:  model.OAuthTokens{AccessToken: "tok"},
	}
	if err := accountStore.SaveAccounts([]model.AccountInfo{blindAcc, sharedAcc}); err != nil {
		t.Fatal(err)
	}
	_ = accountStore.SaveQuotaSnapshot(sharedAcc.ID, model.AccountQuotaSnapshot{
		AccountID: sharedAcc.ID,
		Groups:    []model.QuotaGroup{{ID: "gemini", Family: "gemini", Buckets: []model.ModelQuotaInfo{{ID: "gemini-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 1}}}},
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-3.8-flash", RuntimeModelID: "gemini-3.8-flash-rt"},
			{ID: "gemini-4-argon"},
			{ID: "claude-sonnet-4-6"},
		},
	})

	runner := NewAccountWakeRunner(nil, accountStore, network.NewRegistry(), nil, func() []model.OfficialCatalogModel { return officialModels }, nil, nil)

	// 1. 无快照盲测优先基础通用模型（flash 先于 argon/neon，sonnet 先于 opus），并在每个 CatalogModelID 紧随其后追加 RuntimeModelID
	gotGeminiBlind := runner.resolveAccountWakeCandidates(blindAcc, model.AccountWakeTargetGemini)
	wantGeminiBlind := []string{"gemini-3.8-flash", "gemini-3.8-flash-rt", "gemini-4-argon", "gemini-4-neon", "gemini-4-neon-rt"}
	if !reflect.DeepEqual(gotGeminiBlind, wantGeminiBlind) {
		t.Fatalf("blind Gemini candidates = %v, want %v", gotGeminiBlind, wantGeminiBlind)
	}
	gotClaudeBlind := runner.resolveAccountWakeCandidates(blindAcc, model.AccountWakeTargetClaude)
	wantClaudeBlind := []string{"claude-sonnet-4-6", "claude-opus-5-5"}
	if !reflect.DeepEqual(gotClaudeBlind, wantClaudeBlind) {
		t.Fatalf("blind Claude candidates = %v, want %v", gotClaudeBlind, wantClaudeBlind)
	}
	gotSharedGemini := runner.resolveAccountWakeCandidates(sharedAcc, model.AccountWakeTargetGemini)
	if !reflect.DeepEqual(gotSharedGemini, []string{"gemini-4-argon", "gemini-3.8-flash", "gemini-3.8-flash-rt"}) {
		t.Fatalf("shared Gemini candidates with RuntimeModelID fallback = %v", gotSharedGemini)
	}

	// 2. 无快照盲测 403 与有快照单模型 MODEL_ACCESS_DENIED 403 均不写死族级 RESTRICTED
	runner.wake = func(_ context.Context, acc *model.AccountInfo, _ string, cands []string, _ string, _ *network.Registry, _ network.ProjectIDWriter) (*AccountWakeResult, error) {
		return &AccountWakeResult{
			AccountID: acc.ID, ModelID: cands[0], ExecutedModelID: cands[0],
			responseStatus: 403, responseBody: "MODEL_ACCESS_DENIED",
			ErrorMessage: `HTTP 403: {"error":{"message":"You do not have access to this model.","details":[{"reason":"MODEL_ACCESS_DENIED"}]}}`,
		}, nil
	}
	blindRes, err := runner.WakeSingle(context.Background(), blindAcc.ID, []model.AccountWakeTarget{model.AccountWakeTargetGemini}, "hi")
	if err != nil || blindRes.GeminiAssignedStatus != nil {
		t.Fatalf("blind 403 must not assign RESTRICTED: err=%v assigned=%v", err, blindRes.GeminiAssignedStatus)
	}
	modelDenyRes, err := runner.WakeSingle(context.Background(), sharedAcc.ID, []model.AccountWakeTarget{model.AccountWakeTargetClaude}, "hi")
	if err != nil || modelDenyRes.ClaudeAssignedStatus != nil {
		t.Fatalf("single-model 403 MODEL_ACCESS_DENIED must not assign RESTRICTED: err=%v assigned=%v", err, modelDenyRes.ClaudeAssignedStatus)
	}

	// 3. 未知/废弃目标不会被 parseWakeTargets 接受
	if _, err := parseWakeTargets([]model.AccountWakeTarget{"ARGON"}); err == nil {
		t.Fatal("expected legacy ARGON wake target to be rejected")
	}

	// 4. 只有真实上游响应才是暂停账号的依据。
	msg := "HTTP 403: billing_disabled on project"
	var outcome wakeOutcome
	outcome.observeResponse(0, "", msg)
	if outcome.suspended != nil {
		t.Fatal("a transport message marked the account suspended")
	}
	outcome.observeResponse(403, "billing_disabled on project", msg)
	if outcome.suspended == nil || *outcome.suspended != msg {
		t.Fatal("missing suspension evidence")
	}
}

func TestClaudeScreeningPerAccountSnapshotAndDescriptionGuard(t *testing.T) {
	if IsClaudeModel(model.OfficialCatalogModel{
		CatalogModelID: "gemini-4-neon",
		DisplayName:    "Gemini 4 Neon",
		Tags:           &model.OfficialModelTags{Title: "New", Description: "Performance comparable to Claude Opus"},
	}) {
		t.Fatal("IsClaudeModel must not match Tags.Description mentioning Claude/Opus")
	}

	snaps := map[string]model.AccountQuotaSnapshot{
		"pro-acc": {
			AccountID: "pro-acc",
			Models: []model.ModelQuotaInfo{
				{ID: "claude-sonnet-4-6", Disabled: false},
				{ID: "claude-opus-5-5", Disabled: true},
			},
		},
		"ultra-acc": {
			AccountID: "ultra-acc",
			Models: []model.ModelQuotaInfo{
				{ID: "claude-opus-5-5", Disabled: false},
			},
		},
	}
	executed := map[string][]string{}
	statuses := map[string]model.ProviderStatus{}
	svc := NewClaudeScreeningService(ClaudeScreeningDeps{
		ClientRegistry:    network.NewRegistry(),
		UserAgentProvider: fixtureUserAgent,
		GetQuotaSnapshot: func(id string) (model.AccountQuotaSnapshot, bool) {
			s, ok := snaps[id]
			return s, ok
		},
		ScreenAccount: func(_ context.Context, acc model.AccountInfo, models []ClaudeModelOption, _ int, _ func(int, int, string)) error {
			for _, m := range models {
				executed[acc.ID] = append(executed[acc.ID], m.ID)
			}
			return nil
		},
		UpdateClaudeStatus: func(id string, status model.ProviderStatus) error {
			statuses[id] = status
			return nil
		},
	})
	accounts := []model.AccountInfo{
		{ID: "pro-acc", Profile: model.AccountProfile{Email: "pro@example.com"}, Tokens: model.OAuthTokens{RefreshToken: "rt-1"}},
		{ID: "ultra-acc", Profile: model.AccountProfile{Email: "ultra@example.com"}, Tokens: model.OAuthTokens{RefreshToken: "rt-2"}},
	}
	svc.PrepareScreening(accounts, 1, 1)
	if err := svc.StartScreening(context.Background(), accounts, ScreeningOptions{
		Models:      []ClaudeModelOption{{ID: "claude-opus-5-5", DisplayName: "Claude Opus 5.5", CandidateIDs: []string{"claude-opus-5-5"}}},
		Rounds:      1,
		Concurrency: 1,
	}); err != nil {
		t.Fatalf("StartScreening: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for svc.GetProgress().IsRunning && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !reflect.DeepEqual(executed["pro-acc"], []string{"claude-sonnet-4-6"}) {
		t.Fatalf("pro-acc executed models = %v, want [claude-sonnet-4-6]", executed["pro-acc"])
	}
	if !reflect.DeepEqual(executed["ultra-acc"], []string{"claude-opus-5-5"}) {
		t.Fatalf("ultra-acc executed models = %v, want [claude-opus-5-5]", executed["ultra-acc"])
	}
	if statuses["pro-acc"] != model.ProviderStatusAvailable || statuses["ultra-acc"] != model.ProviderStatusAvailable {
		t.Fatalf("statuses = %+v, want both AVAILABLE", statuses)
	}
}
