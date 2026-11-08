package service

import (
	"context"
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
