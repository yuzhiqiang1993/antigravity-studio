package model

import "testing"

func TestResolveEffectivePlanTier(t *testing.T) {
	strPtr := func(s string) *string { return &s }

	cases := []struct {
		name         string
		acc          AccountInfo
		snap         *AccountQuotaSnapshot
		wantTier     string
		wantSource   string
		wantUnambig  bool
		wantBaseTier AccountTier
	}{
		{
			name:         "free from snapshot",
			acc:          AccountInfo{Profile: AccountProfile{Tier: TierPro}},
			snap:         &AccountQuotaSnapshot{CurrentTierID: "free-tier", Tier: TierFree},
			wantTier:     PlanTierFree,
			wantSource:   PlanTierSourceInferred,
			wantUnambig:  false,
			wantBaseTier: TierFree,
		},
		{
			name:         "pro from paidTierId",
			acc:          AccountInfo{Profile: AccountProfile{Tier: TierFree}},
			snap:         &AccountQuotaSnapshot{PaidTierID: "g1-pro-tier", CurrentTierID: "free-tier"},
			wantTier:     PlanTierPro,
			wantSource:   PlanTierSourceInferred,
			wantUnambig:  false,
			wantBaseTier: TierPro,
		},
		{
			name:         "enterprise maps to pro plan tier",
			acc:          AccountInfo{},
			snap:         &AccountQuotaSnapshot{PaidTierID: "enterprise-tier"},
			wantTier:     PlanTierPro,
			wantSource:   PlanTierSourceInferred,
			wantUnambig:  false,
			wantBaseTier: TierEnterprise,
		},
		{
			name:         "ultra manual 20x overrides ambiguous id",
			acc:          AccountInfo{UltraTier: UltraTier20x},
			snap:         &AccountQuotaSnapshot{PaidTierID: "g1-ultra-tier"},
			wantTier:     PlanTierUltra20x,
			wantSource:   PlanTierSourceManual,
			wantUnambig:  true,
			wantBaseTier: TierUltra,
		},
		{
			name:         "ultra manual 5x overrides ambiguous id",
			acc:          AccountInfo{UltraTier: UltraTier5x},
			snap:         &AccountQuotaSnapshot{PaidTierID: "g1-ultra-tier"},
			wantTier:     PlanTierUltra5x,
			wantSource:   PlanTierSourceManual,
			wantUnambig:  true,
			wantBaseTier: TierUltra,
		},
		{
			name:         "ultra lite id is unambiguous 5x",
			acc:          AccountInfo{},
			snap:         &AccountQuotaSnapshot{PaidTierID: "g1-ultra-lite-tier"},
			wantTier:     PlanTierUltra5x,
			wantSource:   PlanTierSourceInferred,
			wantUnambig:  true,
			wantBaseTier: TierUltra,
		},
		{
			name:         "ultra explicit 20x in id is unambiguous",
			acc:          AccountInfo{},
			snap:         &AccountQuotaSnapshot{PaidTierID: "g1-ultra-20x-tier"},
			wantTier:     PlanTierUltra20x,
			wantSource:   PlanTierSourceInferred,
			wantUnambig:  true,
			wantBaseTier: TierUltra,
		},
		{
			name:         "ultra ambiguous g1-ultra-tier defaults 20x with unambiguous false",
			acc:          AccountInfo{},
			snap:         &AccountQuotaSnapshot{PaidTierID: "g1-ultra-tier", PaidTierName: "Google AI Ultra"},
			wantTier:     PlanTierUltra20x,
			wantSource:   PlanTierSourceInferred,
			wantUnambig:  false,
			wantBaseTier: TierUltra,
		},
		{
			name:         "ultra ambiguous id with explicit 20x name upgrades to unambiguous",
			acc:          AccountInfo{},
			snap:         &AccountQuotaSnapshot{PaidTierID: "g1-ultra-tier", TierName: strPtr("Google AI Ultra 20x")},
			wantTier:     PlanTierUltra20x,
			wantSource:   PlanTierSourceInferred,
			wantUnambig:  true,
			wantBaseTier: TierUltra,
		},
		{
			name:         "ultra without any clue falls back to 5x default",
			acc:          AccountInfo{Profile: AccountProfile{Tier: TierUltra}},
			snap:         &AccountQuotaSnapshot{Tier: TierUltra},
			wantTier:     PlanTierUltra5x,
			wantSource:   PlanTierSourceDefault,
			wantUnambig:  false,
			wantBaseTier: TierUltra,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotTier, gotSource, gotUnambig := ResolveEffectivePlanTier(tc.acc, tc.snap)
			if gotTier != tc.wantTier || gotSource != tc.wantSource || gotUnambig != tc.wantUnambig {
				t.Fatalf("ResolveEffectivePlanTier() = (%q, %q, %v), want (%q, %q, %v)",
					gotTier, gotSource, gotUnambig, tc.wantTier, tc.wantSource, tc.wantUnambig)
			}
			if gotBase := ResolveBaseAccountTier(tc.acc, tc.snap); gotBase != tc.wantBaseTier {
				t.Fatalf("ResolveBaseAccountTier() = %q, want %q", gotBase, tc.wantBaseTier)
			}
		})
	}
}

func TestAppConfigCommunityShareDefaultAndExplicitFalse(t *testing.T) {
	var cfg AppConfig
	if !cfg.IsCommunityQuotaBenchmarkShareEnabled() {
		t.Fatal("expected nil CommunityQuotaBenchmarkShareEnabled to default to true")
	}
	disabled := false
	cfg.CommunityQuotaBenchmarkShareEnabled = &disabled
	if cfg.IsCommunityQuotaBenchmarkShareEnabled() {
		t.Fatal("expected explicit false CommunityQuotaBenchmarkShareEnabled to return false")
	}
}
