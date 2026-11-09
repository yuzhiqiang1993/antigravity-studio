package service

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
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

	runner := newAccountWakeRunner(
		accountStore,
		nil,
		nil,
		func() []model.OfficialCatalogModel { return officialModels },
		nil,
		nil,
	)

	// Case 1: 账号 A 拥有全部三个模型族的权限
	accA := model.AccountInfo{
		ID:      "acc-a",
		Profile: model.AccountProfile{Email: "a@test.com", Tier: "PRO"},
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

	// 验证 Gemini 候选：按 agent_sort_order 排序
	geminiCandidates := runner.resolveAccountWakeCandidates(accA, model.AccountWakeTargetGemini)
	wantGemini := []string{"gemini-3.8-flash-high", "gemini-3.8-pro"}
	if !reflect.DeepEqual(geminiCandidates, wantGemini) {
		t.Fatalf("accA Gemini candidates = %v, want %v", geminiCandidates, wantGemini)
	}

	// 验证 Argon 候选：成功提取
	argonCandidates := runner.resolveAccountWakeCandidates(accA, model.AccountWakeTargetArgon)
	wantArgon := []string{"gemini-4-argon"}
	if !reflect.DeepEqual(argonCandidates, wantArgon) {
		t.Fatalf("accA Argon candidates = %v, want %v", argonCandidates, wantArgon)
	}

	// 验证 Claude 候选：按官方顺序提取
	claudeCandidates := runner.resolveAccountWakeCandidates(accA, model.AccountWakeTargetClaude)
	wantClaude := []string{"claude-sonnet-4-6", "claude-opus-5-5"}
	if !reflect.DeepEqual(claudeCandidates, wantClaude) {
		t.Fatalf("accA Claude candidates = %v, want %v", claudeCandidates, wantClaude)
	}

	// Case 2: 账号 B 无 Argon 权限（快照中 Argon 为 disabled，无独立 Argon 组）
	accB := model.AccountInfo{
		ID:      "acc-b",
		Profile: model.AccountProfile{Email: "b@test.com", Tier: "PRO"},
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

	argonB := runner.resolveAccountWakeCandidates(accB, model.AccountWakeTargetArgon)
	if len(argonB) != 0 {
		t.Fatalf("accB should have empty Argon candidates, got %v", argonB)
	}

	// Case 3: 账号 C 无 Claude 权限（且无 Argon 权限）
	accC := model.AccountInfo{
		ID:           "acc-c",
		ClaudeStatus: model.ProviderStatusRestricted,
		Profile:      model.AccountProfile{Email: "c@test.com", Tier: "FREE"},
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
	argonC := runner.resolveAccountWakeCandidates(accC, model.AccountWakeTargetArgon)
	if len(argonC) != 0 {
		t.Fatalf("accC should have empty Argon candidates, got %v", argonC)
	}
}

func TestWakeSingleAccount(t *testing.T) {
	tmpDir := t.TempDir()
	paths := store.NewAppDataPaths(tmpDir)
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}

	acc := model.AccountInfo{
		ID:      "acc-single",
		Profile: model.AccountProfile{Email: "single@test.com", Tier: "PRO"},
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
	_ = accountStore.SaveQuotaSnapshot(acc.ID, snap)

	officialModels := []model.OfficialCatalogModel{
		{CatalogModelID: "gemini-3.8-flash-high", Roles: []string{"agent"}},
		{CatalogModelID: "claude-sonnet-4-6", Roles: []string{"agent"}},
	}

	runner := newAccountWakeRunner(
		accountStore,
		nil,
		nil,
		func() []model.OfficialCatalogModel { return officialModels },
		nil,
		nil,
	)

	// mock runner 的 wake 函数
	runner.wake = func(
		ctx context.Context,
		account *model.AccountInfo,
		token string,
		candidates []string,
		prompt string,
		registry *network.Registry,
	) (*auth.AccountWakeResult, error) {
		return &auth.AccountWakeResult{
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
		model.AccountWakeTargetArgon, // 快照中没有 Argon，应该被自动跳过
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
	if res.ArgonSkipped == nil || !*res.ArgonSkipped {
		t.Fatalf("Argon should be skipped")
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
		Profile:      model.AccountProfile{Email: "status@test.com", Tier: "PRO"},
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

	runner := newAccountWakeRunner(
		accountStore,
		nil,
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
	) (*auth.AccountWakeResult, error) {
		if candidates[0] == "gemini-3.8-flash-high" {
			return &auth.AccountWakeResult{
				AccountID:       account.ID,
				ModelID:         candidates[0],
				ExecutedModelID: "gemini-3.8-pro",
				Success:         false,
				ErrorMessage:    "HTTP 503: upstream unavailable",
			}, nil
		}
		return &auth.AccountWakeResult{
			AccountID:       account.ID,
			ModelID:         candidates[0],
			ExecutedModelID: candidates[0],
			Success:         false,
			ErrorMessage:    "HTTP 403: PERMISSION_DENIED",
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
	) (*auth.AccountWakeResult, error) {
		return &auth.AccountWakeResult{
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
