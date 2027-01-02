package hud

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestHUDPoolQuotaUsesEachWindowThreshold(t *testing.T) {
	accounts := []model.AccountInfo{{ID: "pro", Tokens: model.OAuthTokens{RefreshToken: "fixture"}}}
	for _, tc := range []struct {
		name                  string
		five, week            float64
		enabled               bool
		fiveThreshold         int
		fiveLeft, weekLeft    float64
		fiveCapacity, weekCap float64
		available             int
	}{
		{"separate reserves", .12, .08, true, 10, 2, 6, 90, 98, 1},
		{"weekly equality locks both", .12, .02, true, 10, 0, 0, 90, 98, 0},
		{"five hour equality retains weekly", .10, .08, true, 10, 0, 6, 90, 98, 0},
		{"below both reserves", .03, .01, true, 10, 0, 0, 90, 98, 0},
		{"paused keeps raw balances", .12, .08, false, 10, 12, 8, 100, 100, 1},
		{"full reserve", 1, .08, true, 100, 0, 6, 0, 98, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &model.AppConfig{AccountPoolRelayConfig: model.AccountPoolRelayConfig{
				Enabled: tc.enabled, CandidateMinPercent: 5, FiveHourMinPercent: tc.fiveThreshold, WeeklyMinPercent: 2,
			}}
			quotas := map[string]model.AccountQuotaSnapshot{"pro": {Tier: model.TierPro, Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{
				{Window: model.QuotaWindowFiveHour, RemainingFraction: tc.five},
				{Window: model.QuotaWindowWeekly, RemainingFraction: tc.week},
			}}}}}
			summary := SummarizeHUDPool(accounts, quotas, cfg, "gemini")
			wantFive, wantWeek := tc.fiveThreshold, 2
			if !tc.enabled {
				wantFive, wantWeek = 0, 0
			}
			if summary.FiveHourThreshold != wantFive || summary.WeeklyThreshold != wantWeek {
				t.Fatalf("threshold summary = %d/%d, want %d/%d", summary.FiveHourThreshold, summary.WeeklyThreshold, wantFive, wantWeek)
			}
			got := summary.Families[0]
			if math.Abs(got.FiveHour.ActualRemaining()-tc.five*100) > 1e-9 || math.Abs(got.Weekly.ActualRemaining()-tc.week*100) > 1e-9 ||
				got.FiveHour.Reserved != min(tc.five*100, float64(wantFive)) || got.Weekly.Reserved != min(tc.week*100, float64(wantWeek)) {
				t.Fatalf("incorrect quota breakdown: 5h=%+v weekly=%+v", got.FiveHour, got.Weekly)
			}
			if got.Available != tc.available || math.Abs(got.FiveHour.Remaining-tc.fiveLeft) > 1e-9 ||
				math.Abs(got.Weekly.Remaining-tc.weekLeft) > 1e-9 || got.FiveHour.Capacity != tc.fiveCapacity || got.Weekly.Capacity != tc.weekCap {
				t.Fatalf("incorrect reserves: available=%d, 5h=%+v weekly=%+v", got.Available, got.FiveHour, got.Weekly)
			}
		})
	}
}

func TestHUDPoolQuotaUsesNetWeightedWindows(t *testing.T) {
	cfg := &model.AppConfig{AccountPoolRelayConfig: model.AccountPoolRelayConfig{
		Enabled: true, CandidateMinPercent: 2, ExcludedAccountIDs: []string{"excluded"},
	}}
	accounts := []model.AccountInfo{}
	quotas := map[string]model.AccountQuotaSnapshot{}
	for _, id := range []string{"pro", "ultra", "free", "excluded", "invalid", "locked", "disabled"} {
		accounts = append(accounts, model.AccountInfo{ID: id, Profile: model.AccountProfile{Email: id + "@example.test"}, Tokens: model.OAuthTokens{RefreshToken: "private"}})
		quotas[id] = model.AccountQuotaSnapshot{Tier: model.TierPro, Groups: []model.QuotaGroup{
			{Family: "gemini", Buckets: []model.ModelQuotaInfo{
				{Window: "5h", ID: "disabled", Disabled: true},
				{Window: "5h", ID: "high", RemainingFraction: 1},
				{Window: "5h", ID: "low", RemainingFraction: .8},
				{Window: "weekly", RemainingFraction: .5},
			}},
		}}
	}
	accounts[1].UltraTier = "5x"
	accounts[4].Tokens = model.OAuthTokens{}
	accounts[6].Disabled = true
	ultra := quotas["ultra"]
	ultra.PaidTierID = "g1-ultra-tier"
	ultra.Groups = append(ultra.Groups, model.QuotaGroup{Family: "claude", Buckets: []model.ModelQuotaInfo{{Window: "5h", RemainingFraction: .0201}}})
	quotas["ultra"] = ultra
	quotas["free"] = model.AccountQuotaSnapshot{Models: []model.ModelQuotaInfo{{ID: "gemini-weekly", Window: "weekly", RemainingFraction: 1}}}
	quotas["locked"].Groups[0].Buckets[3].RemainingFraction = .02
	result := SummarizeHUDPool(accounts, quotas, cfg, "claude")
	if result == nil || len(result.Families) != 2 || result.Sidebar == nil || !result.Sidebar.Enabled || result.Sidebar.PoolFamily != "both" || result.ActiveFamily != "claude" {
		t.Fatalf("unexpected HUD pool result: %+v", result)
	}
	gem, claude := result.Families[0], result.Families[1]
	if gem.Available != 3 || gem.Members != 4 || gem.FiveHour.Remaining != 468 || gem.FiveHour.Capacity != 686 || gem.Weekly.Remaining != 312.5 {
		t.Fatalf("unexpected net windows: %+v, 5h=%+v week=%+v", gem, gem.FiveHour, gem.Weekly)
	}
	if gem.FiveHour.ActualRemaining() != 560 || gem.FiveHour.Reserved != 14 || gem.FiveHour.WeeklyBlocked != 78 ||
		gem.Weekly.ActualRemaining() != 327 || gem.Weekly.Reserved != 14.5 || gem.Weekly.WeeklyBlocked != 0 {
		t.Fatalf("weighted pre-reserve balances: 5h=%+v weekly=%+v", gem.FiveHour, gem.Weekly)
	}
	if claude.Members != 1 || claude.Available != 1 || claude.Weekly != nil || claude.FiveHour.Remaining <= 0 || claude.FiveHour.Capacity != 490 {
		t.Fatalf("single real window: %+v", claude)
	}
	if !quotas["pro"].Groups[0].Buckets[0].Disabled {
		t.Fatal("shared quota was mutated")
	}
	raw, err := json.Marshal(result)
	if err != nil || strings.Contains(string(raw), "@") || strings.Contains(string(raw), "private") {
		t.Fatal("invalid or sensitive HUD payload")
	}
	cfg.AccountPoolRelayConfig.Enabled = false
	accounts[1].UltraTier = ""
	result = SummarizeHUDPool(accounts, quotas, cfg, "")
	if result.Threshold != 0 || result.Families[0].FiveHour.Remaining != 1760 || result.Families[1].FiveHour.Capacity != 2000 {
		t.Fatalf("disabled scheduling or automatic tier incorrect: %+v", result)
	}
}

func TestHUDPoolQuotaAvailableAcrossAllRoutes(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Update(func(draft *model.AppConfig) error {
		draft.ComposerHUD.PoolSidebar = &model.ComposerHUDSidebarConfig{
			Enabled:          true,
			Expanded:         true,
			ShowPoolQuota:    true,
			ShowHostAccount:  true,
			ShowAccountQuota: true,
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := accounts.SaveAccount(model.AccountInfo{ID: "host", Status: model.AccountStatusActive,
		Profile: model.AccountProfile{Email: "host@example.test"}, Tokens: model.OAuthTokens{RefreshToken: "host-tok"}}); err != nil {
		t.Fatal(err)
	}
	if err := accounts.SaveAccount(model.AccountInfo{ID: "relay", Status: model.AccountStatusActive,
		Profile: model.AccountProfile{Email: "relay@example.test"}, Tokens: model.OAuthTokens{RefreshToken: "relay-tok"}}); err != nil {
		t.Fatal(err)
	}
	if err := accounts.SaveQuotaSnapshot("host", model.AccountQuotaSnapshot{AccountID: "host", Tier: model.TierPro,
		Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{{ID: "gemini-5h", Window: "5h", RemainingFraction: .68}}}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := accounts.SaveQuotaSnapshot("relay", model.AccountQuotaSnapshot{AccountID: "relay", Tier: model.TierPro,
		Groups: []model.QuotaGroup{{Family: "gemini", Buckets: []model.ModelQuotaInfo{{ID: "gemini-5h", Window: "5h", RemainingFraction: .26}}}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := accounts.SetAccountDisabled("host", true); err != nil {
		t.Fatal(err)
	}
	deps := &Deps{ConfigStore: cfg, AccountStore: accounts}
	nowSec := time.Now().Unix()
	official := &model.ComposerHUDRoutingMetrics{
		IsOfficial: true, IsRelayed: true, DisplayModel: "Gemini",
		HostAccountEmail: "host@example.test", AccountEmail: "relay@example.test",
	}
	byok := &model.ComposerHUDRoutingMetrics{
		ProviderName: "Example", DisplayModel: "GPT",
		HostAccountEmail: "host@example.test",
	}
	cases := []struct {
		name    string
		metrics *model.ComposerHUDMetrics
		hasHost bool
	}{
		{"official", &model.ComposerHUDMetrics{SourceKind: "gateway", Routing: official}, true},
		{"byok", &model.ComposerHUDMetrics{SourceKind: "gateway", Routing: byok}, true},
		{"no-route", &model.ComposerHUDMetrics{SourceKind: "gateway"}, false},
		{"empty-chat", &model.ComposerHUDMetrics{SourceKind: "empty"}, false},
	}
	for _, tc := range cases {
		got := buildHUDPoolQuota(deps, t.Context(), model.HostTypeApp, "fixture", tc.metrics, "gemini", nowSec)
		if got == nil || got.Hidden || got.Sidebar == nil || !got.Sidebar.Expanded {
			t.Fatalf("%s lost display preferences: %+v", tc.name, got)
		}
		if len(got.Families) == 0 {
			t.Fatalf("%s expected pool families to stay populated: %+v", tc.name, got)
		}
		if tc.hasHost {
			// 无论官方跨号接力还是 BYOK，左侧始终只下发宿主账号及其本人的真实配额，不混入接力号配额。
			if !got.HostDisabled || got.HostExcluded || got.HostAccount != "host@example.test" || got.Families[0].Members != 1 {
				t.Fatalf("%s HostAccount=%q want host@example.test", tc.name, got.HostAccount)
			}
			if got.HostQuota == nil || got.HostQuota.IsRelayed || got.HostQuota.AccountEmail != "host@example.test" ||
				len(got.HostQuota.Families) != 1 || got.HostQuota.Families[0].FiveHour == nil || got.HostQuota.Families[0].FiveHour.RemainingPercent != 68 {
				t.Fatalf("%s unexpected host quota: %+v", tc.name, got.HostQuota)
			}
		}
	}

	// 隐藏左侧卡片后，仍下发账号池聚合供顶栏「账号额度」弹窗展示，同时标记 Hidden=true 且不下发侧栏宿主信息。
	if err := cfg.Update(func(draft *model.AppConfig) error {
		draft.ComposerHUD.HidePoolQuota = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	hiddenPayload := buildHUDPoolQuota(deps, t.Context(), model.HostTypeApp, "fixture", &model.ComposerHUDMetrics{SourceKind: "gateway", Routing: byok}, "gemini", nowSec)
	if hiddenPayload == nil || !hiddenPayload.Hidden || len(hiddenPayload.Families) == 0 || hiddenPayload.HostAccount != "" || hiddenPayload.HostQuota != nil {
		t.Fatalf("hidden pool payload mismatch: %+v", hiddenPayload)
	}
}

func TestHUDPoolSummaryCacheInvalidatesOnStoreAndConfigChanges(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := accounts.SaveAccount(model.AccountInfo{
		ID:      "acc-1",
		Status:  model.AccountStatusActive,
		Profile: model.AccountProfile{Email: "acc1@example.test"},
		Tokens:  model.OAuthTokens{RefreshToken: "tok-1"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := accounts.SaveQuotaSnapshot("acc-1", model.AccountQuotaSnapshot{
		AccountID: "acc-1",
		Tier:      model.TierPro,
		Groups: []model.QuotaGroup{{
			Family:  "gemini",
			Buckets: []model.ModelQuotaInfo{{ID: "g-5h", Window: "5h", RemainingFraction: 0.80}},
		}},
	}); err != nil {
		t.Fatal(err)
	}

	hudCoord := NewCoordinator()
	deps := &Deps{ConfigStore: cfg, AccountStore: accounts, HUD: hudCoord}
	nowSec := time.Now().Unix()
	metrics := &model.ComposerHUDMetrics{SourceKind: "empty"}

	first := buildHUDPoolQuota(deps, t.Context(), model.HostTypeApp, "", metrics, "gemini", nowSec)
	if first == nil || len(first.Families) != 1 || math.Abs(first.Families[0].FiveHour.Remaining-75) > 1e-6 {
		t.Fatalf("unexpected initial cached summary: %+v", first)
	}
	// 调用方原地篡改返回结果不应污染缓存副本
	first.Hidden = true
	first.HostAccount = "tampered@example.test"
	first.Families[0].FiveHour.Remaining = 0

	second := buildHUDPoolQuota(deps, t.Context(), model.HostTypeApp, "", metrics, "gemini", nowSec)
	if second == nil || second.Hidden || second.HostAccount != "" || math.Abs(second.Families[0].FiveHour.Remaining-75) > 1e-6 {
		t.Fatalf("cache was polluted by caller mutation: %+v", second)
	}

	// 配额变更后必须立即失效
	if err := accounts.SaveQuotaSnapshot("acc-1", model.AccountQuotaSnapshot{
		AccountID: "acc-1",
		Tier:      model.TierPro,
		Groups: []model.QuotaGroup{{
			Family:  "gemini",
			Buckets: []model.ModelQuotaInfo{{ID: "g-5h", Window: "5h", RemainingFraction: 0.50}},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	afterQuota := buildHUDPoolQuota(deps, t.Context(), model.HostTypeApp, "", metrics, "gemini", nowSec)
	if afterQuota == nil || len(afterQuota.Families) != 1 || math.Abs(afterQuota.Families[0].FiveHour.Remaining-45) > 1e-6 {
		t.Fatalf("pool cache did not invalidate after quota update: %+v", afterQuota)
	}

	// 配置门槛变更后必须立即失效
	if err := cfg.Update(func(draft *model.AppConfig) error {
		draft.AccountPoolRelayConfig.Enabled = false
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	afterCfg := buildHUDPoolQuota(deps, t.Context(), model.HostTypeApp, "", metrics, "gemini", nowSec)
	if afterCfg == nil || len(afterCfg.Families) != 1 || math.Abs(afterCfg.Families[0].FiveHour.Remaining-50) > 1e-6 {
		t.Fatalf("pool cache did not invalidate after config update: %+v", afterCfg)
	}

	// 账号禁用后必须立即失效
	if err := accounts.SetAccountDisabled("acc-1", true); err != nil {
		t.Fatal(err)
	}
	afterDisable := buildHUDPoolQuota(deps, t.Context(), model.HostTypeApp, "", metrics, "gemini", nowSec)
	if afterDisable == nil || len(afterDisable.Families) != 0 {
		t.Fatalf("pool cache did not invalidate after disabling account: %+v", afterDisable)
	}
}

func TestPrepareBroadcastPayloadDeduplicatesIdenticalMetrics(t *testing.T) {
	coord := NewCoordinator()
	baseTime := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	mk := func(outTokens int, updatedAt int64) *model.ComposerHUDMetrics {
		return &model.ComposerHUDMetrics{
			ConversationID: "conv-1",
			SourceKind:     "gateway",
			OptimizeStyle:  model.PromptOptimizeStyleConcise,
			Performance:    &model.ComposerHUDPerfMetrics{OutputTokens: &outTokens},
			UpdatedAt:      updatedAt,
		}
	}

	payload1, ok1 := coord.prepareBroadcastPayload("conv-1", mk(100, 1000), baseTime)
	if !ok1 || payload1 == "" {
		t.Fatal("first broadcast should be emitted")
	}
	var decoded model.ComposerHUDMetrics
	if err := json.Unmarshal([]byte(payload1), &decoded); err != nil {
		t.Fatalf("broadcast payload is invalid JSON: %v", err)
	}
	if decoded.UpdatedAt != 1000 || decoded.Performance == nil || decoded.Performance.OutputTokens == nil || *decoded.Performance.OutputTokens != 100 {
		t.Fatalf("decoded payload mismatch: %+v", decoded)
	}

	// 仅 UpdatedAt 变化且在 TTL 内应跳过重复广播
	if _, ok := coord.prepareBroadcastPayload("conv-1", mk(100, 1200), baseTime.Add(300*time.Millisecond)); ok {
		t.Fatal("identical payload within TTL should be deduplicated")
	}

	// 业务字段变化立即放行并携带最新 UpdatedAt
	payload2, ok2 := coord.prepareBroadcastPayload("conv-1", mk(120, 1400), baseTime.Add(400*time.Millisecond))
	if !ok2 || !strings.Contains(payload2, `"updated_at":1400`) {
		t.Fatalf("changed payload should be emitted with updated_at=1400, got ok=%v payload=%s", ok2, payload2)
	}

	// TTL 过期后相同内容重新放行
	if _, ok := coord.prepareBroadcastPayload("conv-1", mk(120, 4000), baseTime.Add(hudPushDedupTTL+time.Second)); !ok {
		t.Fatal("payload after TTL expiration should be emitted")
	}

	// 清理去重缓存后立即放行
	coord.clearPushDedupCache()
	if _, ok := coord.prepareBroadcastPayload("conv-1", mk(120, 4100), baseTime.Add(hudPushDedupTTL+1100*time.Millisecond)); !ok {
		t.Fatal("payload after clearing dedup cache should be emitted")
	}
}

func TestHUDPoolQuotaLegacyClaudeGroup(t *testing.T) {
	accounts := []model.AccountInfo{{ID: "pro", Tokens: model.OAuthTokens{RefreshToken: "fixture"}}}
	quotas := map[string]model.AccountQuotaSnapshot{"pro": {
		Tier: model.TierPro,
		Groups: []model.QuotaGroup{{ID: "claude-pro", Buckets: []model.ModelQuotaInfo{
			{ID: "short", Window: "5h", RemainingFraction: .42},
		}}},
		Models: []model.ModelQuotaInfo{{ID: "weekly", Family: new("claude"), Window: "weekly", RemainingFraction: .17}},
	}}
	check := func(weekly bool) {
		t.Helper()
		result := SummarizeHUDPool(accounts, quotas, &model.AppConfig{}, "claude")
		if len(result.Families) != 1 {
			t.Fatalf("应只包含 Claude，得到 %+v", result.Families)
		}
		c := result.Families[0]
		if c.Family != "claude" || c.FiveHour == nil || c.FiveHour.Remaining != 42 || (c.Weekly != nil) != weekly || weekly && c.Weekly.Remaining != 17 {
			t.Fatalf("旧快照未按窗口回退：%+v", c)
		}
	}
	check(true)
	snap := quotas["pro"]
	snap.Models = nil
	quotas["pro"] = snap
	check(false)
	accounts[0].ClaudeStatus = model.ProviderStatusRestricted
	if result := SummarizeHUDPool(accounts, quotas, &model.AppConfig{}, "claude"); len(result.Families) != 0 {
		t.Fatal("受限账号不应显示 Claude 可用容量")
	}
}
