package quota

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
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

func TestExecuteQuotaFetchRetriesIncompleteLoadCodeAssistAndRecoversPro(t *testing.T) {
	var loadCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			n := loadCalls.Add(1)
			if n == 1 {
				// 第一次上游偶发漏返 paidTier（仅含基础 currentTier=free-tier）
				_, _ = w.Write([]byte(`{"currentTier":{"id":"free-tier","name":"Antigravity"},"cloudaicompanionProject":"aicode-consumers"}`))
				return
			}
			_, _ = w.Write([]byte(`{"currentTier":{"id":"free-tier","name":"Antigravity"},"paidTier":{"id":"g1-pro-tier","name":"Google AI Pro"},"cloudaicompanionProject":"aicode-consumers"}`))
		case "/v1internal:retrieveUserQuotaSummary":
			_, _ = w.Write([]byte(`{"quotaSummary":{"groups":{"claude":{"buckets":[{"window":"5h","remainingFraction":0.85}]}}}}`))
		case "/v1internal:fetchAvailableModels":
			_, _ = w.Write([]byte(`{"models":{}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	t.Setenv(envCloudCodeURL, server.URL)

	fetcher := NewFetcher(nil, nil)
	snapshot, err := fetcher.FetchAccountQuota(model.AccountInfo{
		ID:     "acc-pro",
		Tokens: model.OAuthTokens{AccessToken: "token"},
	})
	if err != nil {
		t.Fatalf("FetchAccountQuota failed: %v", err)
	}
	if loadCalls.Load() != 2 {
		t.Fatalf("expected 2 loadCodeAssist calls, got %d", loadCalls.Load())
	}
	if snapshot.Tier != model.TierPro || !snapshot.IsPro || snapshot.PaidTierID != "g1-pro-tier" {
		t.Fatalf("expected recovered PRO tier, got tier=%s isPro=%v paidTierId=%q", snapshot.Tier, snapshot.IsPro, snapshot.PaidTierID)
	}
}

func TestExecuteQuotaFetchFailsWhenLoadCodeAssistFailsInsteadOfFabricatingFree(t *testing.T) {
	var loadCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			loadCalls.Add(1)
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`bad gateway`))
		case "/v1internal:retrieveUserQuotaSummary":
			_, _ = w.Write([]byte(`{"quotaSummary":{"groups":{"claude":{"buckets":[{"window":"5h","remainingFraction":0.85}]}}}}`))
		case "/v1internal:fetchAvailableModels":
			_, _ = w.Write([]byte(`{"models":{}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	t.Setenv(envCloudCodeURL, server.URL)

	fetcher := NewFetcher(nil, nil)
	snapshot, err := fetcher.FetchAccountQuota(model.AccountInfo{
		ID:     "acc-pro",
		Tokens: model.OAuthTokens{AccessToken: "token"},
	})
	if err == nil {
		t.Fatalf("expected error when loadCodeAssist fails, got snapshot=%+v", snapshot)
	}
	if loadCalls.Load() != 2 {
		t.Fatalf("expected 2 loadCodeAssist attempts, got %d", loadCalls.Load())
	}
}

func TestPreserveAuthoritativeTierEvidenceKeepsProOnTransientMissingPaidTier(t *testing.T) {
	credits := 150.0
	tierName := "Antigravity"
	existing := model.AccountQuotaSnapshot{
		Tier:           model.TierPro,
		IsPro:          true,
		ProChannelTier: model.TierPro,
		CurrentTierID:  "free-tier",
		TierName:       &tierName,
		PaidTierID:     "g1-pro-tier",
		PaidTierName:   "Google AI Pro",
		AICredits:      &credits,
	}

	// 场景 1：上游偶发漏返 paidTier（PaidTierID 为空，CurrentTierID 为 free-tier），应保留本地已确认的 Pro 证据。
	transient := &model.AccountQuotaSnapshot{
		Tier:          model.TierFree,
		IsPro:         false,
		CurrentTierID: "free-tier",
		TierName:      &tierName,
	}
	preserveAuthoritativeTierEvidence(transient, existing)
	if transient.Tier != model.TierPro || !transient.IsPro || transient.PaidTierID != "g1-pro-tier" || transient.PaidTierName != "Google AI Pro" {
		t.Fatalf("expected preserved PRO evidence, got %+v", transient)
	}
	if transient.AICredits == nil || *transient.AICredits != 150.0 {
		t.Fatalf("expected preserved AI credits, got %+v", transient.AICredits)
	}

	// 场景 2：上游显式返回 paidTier.id=free-tier（真实降级），不应保留旧 Pro 证据。
	downgraded := &model.AccountQuotaSnapshot{
		Tier:          model.TierFree,
		IsPro:         false,
		CurrentTierID: "free-tier",
		TierName:      &tierName,
		PaidTierID:    "free-tier",
		PaidTierName:  "Antigravity Starter Quota",
	}
	preserveAuthoritativeTierEvidence(downgraded, existing)
	if downgraded.Tier != model.TierFree || downgraded.IsPro || downgraded.PaidTierID != "free-tier" {
		t.Fatalf("explicit downgrade must remain FREE, got %+v", downgraded)
	}
}

func TestExecuteQuotaFetchIdentifiesToSViolationProbe(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			_, _ = w.Write([]byte(`{"currentTier":{"id":"free-tier","name":"Antigravity"},"paidTier":{"id":"g1-pro-tier","name":"Google AI Pro"},"cloudaicompanionProject":"aicode-consumers"}`))
		case "/v1internal:retrieveUserQuotaSummary":
			_, _ = w.Write([]byte(`{"quotaSummary":{"groups":{"gemini":{"buckets":[{"window":"5h","remainingFraction":1.0}]}}}}`))
		case "/v1internal:fetchAvailableModels":
			_, _ = w.Write([]byte(`{"models":{"gemini-2.5-flash":{"displayName":"Gemini Flash"}}}`))
		case "/v1internal:streamGenerateContent":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`[{"error":{"code":403,"message":"This service has been disabled in this account for violation of Terms of Service.","details":[{"reason":"TOS_VIOLATION"}]}}]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	t.Setenv(envCloudCodeURL, server.URL)

	fetcher := NewFetcher(nil, nil)
	snapshot, err := fetcher.FetchAccountQuota(model.AccountInfo{
		ID:     "acc-tos",
		Tokens: model.OAuthTokens{AccessToken: "token"},
	})
	if err != nil {
		t.Fatalf("FetchAccountQuota should not return hard transport error on probe forbidden, got: %v", err)
	}
	if !snapshot.IsForbidden {
		t.Fatalf("expected snapshot.IsForbidden=true, got false")
	}
	if snapshot.ErrorMessage == nil || !strings.Contains(*snapshot.ErrorMessage, "TOS_VIOLATION") {
		t.Fatalf("expected ErrorMessage to contain TOS_VIOLATION, got: %v", snapshot.ErrorMessage)
	}
	if len(snapshot.Models) != 0 || len(snapshot.Groups) != 0 {
		t.Fatalf("expected cleared models and groups on forbidden snapshot, got models=%d groups=%d", len(snapshot.Models), len(snapshot.Groups))
	}
	if !snapshot.IsPro || snapshot.PaidTierID != "g1-pro-tier" {
		t.Fatalf("expected preserved tier evidence, got isPro=%v paidTierId=%q", snapshot.IsPro, snapshot.PaidTierID)
	}
}
