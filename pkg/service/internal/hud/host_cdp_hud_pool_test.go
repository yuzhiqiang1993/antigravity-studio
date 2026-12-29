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
