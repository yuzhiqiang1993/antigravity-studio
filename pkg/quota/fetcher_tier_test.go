package quota

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 层级判据来自真实上游样本：所有层级的 name 都可能是 "Antigravity"，
// 因此必须读 currentTier.id 与 paidTier.id。

func TestParseLoadCodeAssistPaidPro(t *testing.T) {
	body := `{
	  "currentTier": {"id": "free-tier", "name": "Antigravity"},
	  "paidTier": {"id": "g1-pro-tier", "name": "Google AI Pro", "availableCredits": [{"creditType": "GOOGLE_ONE_AI"}]},
	  "cloudaicompanionProject": "aicode-consumers"
	}`
	got := parseLoadCodeAssist(body)
	if got.CurrentTierID != "free-tier" || got.PaidTierID != "g1-pro-tier" || got.PaidTierName != "Google AI Pro" {
		t.Fatalf("tier evidence: %+v", got)
	}
	if got.Tier != model.TierPro || !got.IsPro {
		t.Fatalf("paid plan must classify as PRO: tier=%s isPro=%v", got.Tier, got.IsPro)
	}
	if got.ProjectID != "aicode-consumers" {
		t.Fatalf("project: %q", got.ProjectID)
	}
}

func TestParseLoadCodeAssistStandardWithPaidPro(t *testing.T) {
	body := `{
	  "currentTier": {"id": "standard-tier", "name": "Antigravity"},
	  "paidTier": {"id": "g1-pro-tier", "name": "Google AI Pro"},
	  "cloudaicompanionProject": {"id": "custom-project"}
	}`
	got := parseLoadCodeAssist(body)
	if got.Tier != model.TierPro || !got.IsPro {
		t.Fatalf("standard + paid pro: %+v", got)
	}
	if got.ProjectID != "custom-project" {
		t.Fatalf("object project form: %q", got.ProjectID)
	}
}

func TestParseLoadCodeAssistFreeTier(t *testing.T) {
	body := `{
	  "currentTier": {"id": "free-tier", "name": "Antigravity"},
	  "paidTier": {"id": "free-tier", "name": "Antigravity Starter Quota"},
	  "cloudaicompanionProject": "aicode-consumers"
	}`
	got := parseLoadCodeAssist(body)
	if got.Tier != model.TierFree || got.IsPro {
		t.Fatalf("free plan must not be PRO: %+v", got)
	}
	if got.PaidTierID != "free-tier" {
		t.Fatalf("paid tier id: %q", got.PaidTierID)
	}
}

func TestParseLoadCodeAssistNoEntitlement(t *testing.T) {
	body := `{
	  "allowedTiers": [{"id": "standard-tier", "name": "Antigravity", "isDefault": true}],
	  "ineligibleTiers": [{
	    "tierId": "free-tier",
	    "tierName": "Antigravity",
	    "reasonCode": "UNSUPPORTED_LOCATION",
	    "reasonMessage": "Your current account is not eligible for Antigravity, because it is not currently available in your location."
	  }]
	}`
	got := parseLoadCodeAssist(body)
	if got.CurrentTierID != "" || got.PaidTierID != "" {
		t.Fatalf("must not invent a tier from allowedTiers: %+v", got)
	}
	if got.Tier != model.TierFree || got.IsPro {
		t.Fatalf("no entitlement must be FREE: %+v", got)
	}
	if len(got.IneligibleTiers) != 1 || got.IneligibleTiers[0].ReasonCode != "UNSUPPORTED_LOCATION" {
		t.Fatalf("ineligible tiers: %+v", got.IneligibleTiers)
	}

	snapshot := &model.AccountQuotaSnapshot{IsForbidden: true}
	applyTierEvidence(snapshot, got)
	if snapshot.IneligibleReason != "UNSUPPORTED_LOCATION" || snapshot.IneligibleTierID != "free-tier" {
		t.Fatalf("snapshot must carry ineligible evidence: %+v", snapshot)
	}
	if snapshot.PaidTierID != "" || snapshot.CurrentTierID != "" {
		t.Fatalf("snapshot must not claim a tier: %+v", snapshot)
	}
}

func TestParseLoadCodeAssistLegacyNameOnlyIsNotPro(t *testing.T) {
	// 旧报文只有 name="Antigravity"，没有任何套餐证据：不能判定为 PRO。
	body := `{"currentTier": {"name": "Antigravity"}, "cloudaicompanionProject": "p"}`
	got := parseLoadCodeAssist(body)
	if got.Tier != model.TierFree || got.IsPro {
		t.Fatalf("name-only payload must not be PRO: %+v", got)
	}
}

func TestTierFromEvidence(t *testing.T) {
	cases := []struct {
		id, name string
		want     model.AccountTier
		known    bool
	}{
		{"g1-pro-tier", "Google AI Pro", model.TierPro, true},
		{"g1-ultra-tier", "Google AI Ultra", model.TierUltra, true},
		{"free-tier", "Antigravity Starter Quota", model.TierFree, true},
		{"standard-tier", "Antigravity", model.TierPro, true},
		{"enterprise-tier", "Antigravity Enterprise", model.TierEnterprise, true},
		{"", "Antigravity", model.TierFree, false},
		{"", "", model.TierFree, false},
	}
	for _, c := range cases {
		got, known := tierFromEvidence(c.id, c.name)
		if got != c.want || known != c.known {
			t.Fatalf("tierFromEvidence(%q,%q) = %s,%v want %s,%v", c.id, c.name, got, known, c.want, c.known)
		}
	}
}
