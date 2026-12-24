package hud

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestHUDPoolQuotaUsesNetWeightedWindows(t *testing.T) {
	cfg := &model.AppConfig{AccountPoolRelayConfig: model.AccountPoolRelayConfig{
		Enabled: true, CandidateMinPercent: 2, ExcludedAccountIDs: []string{"excluded"},
	}}
	accounts := []model.AccountInfo{}
	quotas := map[string]model.AccountQuotaSnapshot{}
	for _, id := range []string{"pro", "ultra", "free", "excluded", "invalid", "locked"} {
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
	ultra := quotas["ultra"]
	ultra.PaidTierID = "g1-ultra-tier"
	ultra.Groups = append(ultra.Groups, model.QuotaGroup{Family: "claude", Buckets: []model.ModelQuotaInfo{{Window: "5h", RemainingFraction: .0201}}})
	quotas["ultra"] = ultra
	quotas["free"] = model.AccountQuotaSnapshot{Models: []model.ModelQuotaInfo{{ID: "gemini-weekly", Window: "weekly", RemainingFraction: 1}}}
	quotas["locked"].Groups[0].Buckets[3].RemainingFraction = .02
	result := summarizeHUDPool(accounts, quotas, cfg, "claude")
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
	result = summarizeHUDPool(accounts, quotas, cfg, "")
	if result.Threshold != 0 || result.Families[0].FiveHour.Remaining != 1760 || result.Families[1].FiveHour.Capacity != 2000 {
		t.Fatalf("disabled scheduling or automatic tier incorrect: %+v", result)
	}
}

func TestHUDPoolQuotaFollowsOfficialRoute(t *testing.T) {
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
	deps := &Deps{ConfigStore: cfg, AccountStore: accounts}
	nowSec := time.Now().Unix()
	official := &model.ComposerHUDRoutingMetrics{
		IsOfficial: true, IsRelayed: true, DisplayModel: "Gemini",
		HostAccountEmail: "host@example.test", AccountEmail: "relay@example.test",
	}
	byok := &model.ComposerHUDRoutingMetrics{
		ProviderName: "Example", DisplayModel: "Gemini",
		HostAccountEmail: "host@example.test",
	}
	for _, route := range []*model.ComposerHUDRoutingMetrics{official, byok, nil, official} {
		metrics := &model.ComposerHUDMetrics{SourceKind: "gateway", Routing: route}
		got := buildHUDPoolQuota(deps, t.Context(), model.HostTypeApp, "fixture", metrics, "gemini", nowSec)
		if got == nil || got.Hidden || got.Sidebar == nil || !got.Sidebar.Expanded {
			t.Fatalf("route change lost display preferences: %+v", got)
		}
		if (len(got.Families) > 0) != (route == official) {
			t.Fatalf("route=%+v unexpected pool data: %+v", route, got.Families)
		}
		if route != nil {
			// 无论官方跨号接力还是 BYOK，左侧始终只下发宿主账号及其本人的真实配额，不混入接力号配额。
			if got.HostAccount != "host@example.test" {
				t.Fatalf("route=%+v HostAccount=%q want host@example.test", route, got.HostAccount)
			}
			if got.HostQuota == nil || got.HostQuota.IsRelayed || got.HostQuota.AccountEmail != "host@example.test" ||
				len(got.HostQuota.Families) != 1 || got.HostQuota.Families[0].FiveHour == nil || got.HostQuota.Families[0].FiveHour.RemainingPercent != 68 {
				t.Fatalf("route=%+v unexpected host quota: %+v", route, got.HostQuota)
			}
		}
	}

	// 隐藏左侧卡片后，官方订阅仍下发账号池聚合供顶栏「账号额度」弹窗展示，同时标记 Hidden=true 且不下发侧栏宿主信息。
	if err := cfg.Update(func(draft *model.AppConfig) error {
		draft.ComposerHUD.HidePoolQuota = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	hiddenOfficial := buildHUDPoolQuota(deps, t.Context(), model.HostTypeApp, "fixture", &model.ComposerHUDMetrics{SourceKind: "gateway", Routing: official}, "gemini", nowSec)
	if hiddenOfficial == nil || !hiddenOfficial.Hidden || len(hiddenOfficial.Families) == 0 || hiddenOfficial.HostAccount != "" || hiddenOfficial.HostQuota != nil {
		t.Fatalf("hidden official pool payload mismatch: %+v", hiddenOfficial)
	}
}
