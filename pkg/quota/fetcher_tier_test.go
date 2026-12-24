package quota

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// 层级判据来自真实上游样本：所有层级的 name 都可能是 "Antigravity"，
// 因此必须读 currentTier.id 与 paidTier.id。

func mustParseLoadCodeAssist(t *testing.T, body string) loadCodeAssistResult {
	t.Helper()
	got, ok := tryParseLoadCodeAssist(body)
	if !ok {
		t.Fatal("valid loadCodeAssist response rejected")
	}
	return got
}

func TestParseLoadCodeAssistPaidPro(t *testing.T) {
	body := `{
	  "currentTier": {"id": "free-tier", "name": "Antigravity"},
	  "paidTier": {"id": "g1-pro-tier", "name": "Google AI Pro", "availableCredits": [{"creditType": "GOOGLE_ONE_AI"}]},
	  "cloudaicompanionProject": "aicode-consumers"
	}`
	got := mustParseLoadCodeAssist(t, body)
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
	got := mustParseLoadCodeAssist(t, body)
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
	got := mustParseLoadCodeAssist(t, body)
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
	got := mustParseLoadCodeAssist(t, body)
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
	got := mustParseLoadCodeAssist(t, body)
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
		got, known := model.TierFromEvidence(c.id, c.name)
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
	t.Setenv(network.EnvCloudCodeURL, server.URL)

	fetcher := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent)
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
	t.Setenv(network.EnvCloudCodeURL, server.URL)

	fetcher := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent)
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

func TestExecuteQuotaFetchIdentifiesToSViolationAndSkipsInferenceProbe(t *testing.T) {
	var streamCalls atomic.Int32
	var summaryForbidden atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			_, _ = w.Write([]byte(`{"currentTier":{"id":"free-tier","name":"Antigravity"},"paidTier":{"id":"g1-pro-tier","name":"Google AI Pro"},"cloudaicompanionProject":"aicode-consumers"}`))
		case "/v1internal:retrieveUserQuotaSummary":
			if summaryForbidden.Load() {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`[{"error":{"code":403,"message":"This service has been disabled in this account for violation of Terms of Service.","details":[{"reason":"TOS_VIOLATION"}]}}]`))
				return
			}
			_, _ = w.Write([]byte(`{"quotaSummary":{"groups":{"gemini":{"buckets":[{"window":"5h","remainingFraction":1.0}]}}}}`))
		case "/v1internal:fetchAvailableModels":
			_, _ = w.Write([]byte(`{"models":{"gemini-2.5-flash":{"displayName":"Gemini Flash"}}}`))
		case "/v1internal:streamGenerateContent":
			streamCalls.Add(1)
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	t.Setenv(network.EnvCloudCodeURL, server.URL)

	fetcher := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent)
	okSnap, err := fetcher.FetchAccountQuota(model.AccountInfo{
		ID:     "acc-ok",
		Tokens: model.OAuthTokens{AccessToken: "token"},
	})
	if err != nil || okSnap == nil || okSnap.IsForbidden || len(okSnap.Models) != 1 {
		t.Fatalf("healthy quota fetch unexpected: snap=%+v err=%v", okSnap, err)
	}
	if streamCalls.Load() != 0 {
		t.Fatalf("quota fetch must not send synthetic streamGenerateContent ping, got %d calls", streamCalls.Load())
	}

	summaryForbidden.Store(true)
	snapshot, err := fetcher.FetchAccountQuota(model.AccountInfo{
		ID:     "acc-tos",
		Tokens: model.OAuthTokens{AccessToken: "token"},
	})
	if err != nil {
		t.Fatalf("FetchAccountQuota should not return hard transport error on 403 ToS, got: %v", err)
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

func TestSelectProbeModelDynamicScoringAndExclusions(t *testing.T) {
	reg := store.NewOfficialIdentityRegistry("")
	reg.LearnFromCatalogModels([]model.OfficialCatalogModel{
		{CatalogModelID: "gemini-4-argon-low", CanonicalModelID: "gemini-4-argon-low", RuntimeModelID: "MODEL_PLACEHOLDER_M417"},
	})

	got := selectProbeModel(reg, []model.ModelQuotaInfo{
		{ID: "gemini-3.9-flash", Disabled: true},
		{ID: "tab_jump_flash_lite_preview"},
		{ID: "chat_20706"},
		{ID: "gemini-4-argon-high"},
		{ID: "MODEL_PLACEHOLDER_M417"},
		{ID: "gemini-3.1-flash-image"},
		{ID: "gpt-oss-120b"},
		{ID: "gemini-2.5-flash"},
		{ID: "gemini-3-flash"},
		{ID: "gemini-3.5-flash-lite"},
		{ID: "gemini-3.8-flash"},
	})
	if got != "gemini-3.8-flash" {
		t.Fatalf("selectProbeModel(reg) = %q, want %q", got, "gemini-3.8-flash")
	}

	emptyGot := selectProbeModel(reg, []model.ModelQuotaInfo{
		{ID: "tab_flash_lite_preview"},
		{ID: "gemini-3.8-flash-disabled", Disabled: true},
		{ID: "gemini-3.1-flash-image"},
	})
	if emptyGot != "" {
		t.Fatalf("selectProbeModel(reg, no eligible text model) = %q, want empty", emptyGot)
	}

	// IsInternal / recommended=false / agentModelSorts 存在时未排序模型均应被探针排除
	sortZero := 0
	recFalse := false
	gotFiltered := selectProbeModel(reg, []model.ModelQuotaInfo{
		{ID: "gemini-5-internal", IsInternal: true},
		{ID: "gemini-5-unrec", IsRecommended: &recFalse},
		{ID: "gemini-5-unsorted"},
		{ID: "gemini-3-flash", AgentSortOrder: &sortZero},
	})
	if gotFiltered != "gemini-3-flash" {
		t.Fatalf("selectProbeModel filtered = %q, want gemini-3-flash", gotFiltered)
	}
}

func TestFetchAccountQuotaLearnsIdentitySnapshot(t *testing.T) {
	reg := store.NewOfficialIdentityRegistry("")

	var streamCalls atomic.Int32
	var fetchModelsReq map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			_, _ = w.Write([]byte(`{"currentTier":{"id":"free-tier"},"cloudaicompanionProject":"p"}`))
		case "/v1internal:retrieveUserQuotaSummary":
			_, _ = w.Write([]byte(`{"groups":[{"id":"gemini_argon","family":"gemini","buckets":[{"bucketId":"gemini-argon-weekly","window":"weekly","remainingFraction":0.5}]}]}`))
		case "/v1internal:fetchAvailableModels":
			_ = json.NewDecoder(r.Body).Decode(&fetchModelsReq)
			_, _ = w.Write([]byte(`{"models":{"gemini-5-argon-pro":{"model":"models/MODEL_PLACEHOLDER_M801","quotaInfo":{"remainingFraction":0.5}}}}`))
		case "/v1internal:streamGenerateContent":
			streamCalls.Add(1)
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	t.Setenv(network.EnvCloudCodeURL, server.URL)

	snapshot, err := NewFetcher(reg, nil, network.NewRegistry(), fixtureUserAgent).FetchAccountQuota(model.AccountInfo{
		ID:     "acc-learn",
		Tokens: model.OAuthTokens{AccessToken: "token"},
	})
	if err != nil {
		t.Fatalf("FetchAccountQuota failed: %v", err)
	}
	if fetchModelsReq["project"] != "p" || len(fetchModelsReq) != 1 {
		t.Fatalf("fetchAvailableModels payload = %+v, want strictly {project: p}", fetchModelsReq)
	}
	if len(snapshot.Models) != 1 {
		t.Fatalf("expected 1 model quota, got %d", len(snapshot.Models))
	}
	if streamCalls.Load() != 0 {
		t.Fatalf("expected default quota fetch not to burn inference probe, got %d calls", streamCalls.Load())
	}
	if len(snapshot.Groups) != 1 || snapshot.Groups[0].ID != "gemini" || snapshot.Groups[0].Family != "gemini" {
		t.Fatalf("expected unified gemini group, got %+v", snapshot.Groups)
	}
	if canon, ok := reg.LookupPlaceholder("MODEL_PLACEHOLDER_M801"); !ok || canon != "gemini-5-argon-pro" {
		t.Fatalf("LookupPlaceholder(M801) = (%q, %v), want gemini-5-argon-pro", canon, ok)
	}
}

func TestExecuteQuotaFetchPreservesModelsOnStage3Failure(t *testing.T) {
	t.Run("persistent stage 3 failure does not overwrite confirmed models", func(t *testing.T) {
		for _, mode := range []string{"http400", "invalid_json"} {
			t.Run(mode, func(t *testing.T) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					switch r.URL.Path {
					case "/v1internal:loadCodeAssist":
						_, _ = w.Write([]byte(`{"currentTier":{"id":"free-tier"},"cloudaicompanionProject":"p-fail"}`))
					case "/v1internal:retrieveUserQuotaSummary":
						_, _ = w.Write([]byte(`{"groups":[{"id":"gemini","family":"gemini","buckets":[{"bucketId":"gemini-weekly","window":"weekly","remainingFraction":0.9}]}]}`))
					case "/v1internal:fetchAvailableModels":
						if mode == "http400" {
							w.WriteHeader(http.StatusBadRequest)
							_, _ = w.Write([]byte(`{"error":{"code":400,"message":"rejected"}}`))
							return
						}
						_, _ = w.Write([]byte(`{"unexpected":"envelope"}`))
					default:
						w.WriteHeader(http.StatusNotFound)
					}
				}))
				defer server.Close()
				t.Setenv(network.EnvCloudCodeURL, server.URL)

				accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
				if err != nil {
					t.Fatalf("NewAccountStore: %v", err)
				}
				acc := model.AccountInfo{
					ID:      "acc-keep",
					Profile: model.AccountProfile{Email: "keep@example.com"},
					Tokens:  model.OAuthTokens{AccessToken: "token"},
				}
				if err := accountStore.SaveAccount(acc); err != nil {
					t.Fatalf("SaveAccount: %v", err)
				}
				existing := model.AccountQuotaSnapshot{
					AccountID: acc.ID,
					FetchedAt: 1000,
					Tier:      model.TierPro,
					IsPro:     true,
					Models:    []model.ModelQuotaInfo{{ID: "gemini-4-hydrogen-xhigh", RemainingFraction: 0.75}},
					Groups:    []model.QuotaGroup{{ID: "gemini", Family: "gemini"}},
				}
				if err := accountStore.SaveQuotaSnapshot(acc.ID, existing); err != nil {
					t.Fatalf("SaveQuotaSnapshot: %v", err)
				}

				refresher := NewRefresher(NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent), accountStore, nil)
				if _, err := refresher.RefreshAccount(context.Background(), acc); err == nil {
					t.Fatal("expected Stage 3 failure to return error rather than committing nil models")
				}
				got, ok := accountStore.GetQuotaSnapshot(acc.ID)
				if !ok || len(got.Models) != 1 || got.Models[0].ID != "gemini-4-hydrogen-xhigh" {
					t.Fatalf("confirmed models overwritten on Stage 3 failure: ok=%v snap=%+v", ok, got)
				}
			})
		}
	})
}

func TestPreserveHistoricalCohortEvidenceAcrossSuspension(t *testing.T) {
	advancedExisting := model.AccountQuotaSnapshot{
		Tier:           model.TierPro,
		IsPro:          true,
		ProChannelTier: model.ProChannelCommercialPaid,
		PaidTierID:     "g1-pro-tier",
		PaidTierName:   "Google AI Pro",
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-4-argon-high"},
			{ID: "claude-opus-5-5-high"},
		},
	}
	if !advancedExisting.DetectAdvancedModelsCohort() {
		t.Fatal("expected Argon + Opus 5.5 snapshot to detect advanced cohort")
	}

	partialExisting := model.AccountQuotaSnapshot{
		Tier:           model.TierPro,
		IsPro:          true,
		ProChannelTier: model.ProChannelCommercialPaid,
		PaidTierID:     "g1-pro-tier",
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-4-argon-high"},
			{ID: "claude-sonnet-5-5-high"},
		},
	}
	if partialExisting.DetectAdvancedModelsCohort() {
		t.Fatal("Sonnet 5.5 without Opus should not qualify as advanced cohort")
	}

	// 场景 1：阶段 1 正常、阶段 2/3 返回 403 封禁时，应继承旧快照的高级 Pro 标记。
	stage2Forbidden := &model.AccountQuotaSnapshot{
		Tier:           model.TierPro,
		IsPro:          true,
		ProChannelTier: model.ProChannelCommercialPaid,
		PaidTierID:     "g1-pro-tier",
		IsForbidden:    true,
	}
	preserveHistoricalCohortEvidence(stage2Forbidden, advancedExisting)
	if !stage2Forbidden.HasAdvancedModelsCohort {
		t.Fatal("expected forbidden snapshot to inherit HasAdvancedModelsCohort from prior models")
	}

	// 场景 2：阶段 1 loadCodeAssist 直接 403 时，同时沿用旧快照的订阅层级和高级 Pro 标记。
	stage1Forbidden := &model.AccountQuotaSnapshot{IsForbidden: true}
	preserveHistoricalCohortEvidence(stage1Forbidden, advancedExisting)
	if stage1Forbidden.Tier != model.TierPro || !stage1Forbidden.IsPro || stage1Forbidden.PaidTierID != "g1-pro-tier" || !stage1Forbidden.HasAdvancedModelsCohort {
		t.Fatalf("expected stage-1 forbidden snapshot to preserve tier & cohort evidence, got %+v", stage1Forbidden)
	}

	// 场景 3：普通 Pro 封禁时不应伪造金色高级 Pro 标记。
	ordinaryForbidden := &model.AccountQuotaSnapshot{Tier: model.TierPro, IsPro: true, PaidTierID: "g1-pro-tier", IsForbidden: true}
	preserveHistoricalCohortEvidence(ordinaryForbidden, partialExisting)
	if ordinaryForbidden.HasAdvancedModelsCohort {
		t.Fatal("ordinary Pro suspension must not fabricate HasAdvancedModelsCohort")
	}
}

func TestManualRefreshBackfillsCohortWithoutClearingConfirmedSuspension(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			_, _ = w.Write([]byte(`{"currentTier":{"id":"free-tier"},"paidTier":{"id":"g1-pro-tier","name":"Google AI Pro"},"cloudaicompanionProject":"aicode-consumers"}`))
		case "/v1internal:retrieveUserQuotaSummary":
			_, _ = w.Write([]byte(`{"quotaSummary":{"groups":{"gemini":{"buckets":[{"window":"5h","remainingFraction":1.0}]}}}}`))
		case "/v1internal:fetchAvailableModels":
			_, _ = w.Write([]byte(`{"models":{"gemini-4-argon-high":{"displayName":"Gemini 4 Argon"},"claude-opus-5-5-high":{"displayName":"Claude Opus 5.5"}}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	t.Setenv(network.EnvCloudCodeURL, server.URL)

	accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("NewAccountStore: %v", err)
	}
	tosMsg := `[{"error":{"code":403,"message":"This service has been disabled in this account for violation of Terms of Service.","details":[{"reason":"TOS_VIOLATION"}]}}]`
	acc := model.AccountInfo{
		ID:               "acc-banned-gold",
		Profile:          model.AccountProfile{Email: "banned-gold@example.com"},
		Status:           model.AccountStatusError,
		LastErrorMessage: &tosMsg,
		Tokens:           model.OAuthTokens{AccessToken: "token"},
	}
	if err := accountStore.SaveAccounts([]model.AccountInfo{acc}); err != nil {
		t.Fatalf("SaveAccounts: %v", err)
	}
	if err := accountStore.SaveQuotaSnapshot(acc.ID, model.AccountQuotaSnapshot{
		AccountID:    acc.ID,
		Tier:         model.TierPro,
		IsPro:        true,
		PaidTierID:   "g1-pro-tier",
		IsForbidden:  true,
		ErrorMessage: &tosMsg,
	}); err != nil {
		t.Fatalf("SaveQuotaSnapshot: %v", err)
	}

	refresher := NewRefresher(NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent), accountStore, nil)
	snap, err := refresher.RefreshAccount(context.Background(), acc)
	if err != nil {
		t.Fatalf("RefreshAccount: %v", err)
	}
	if !snap.HasAdvancedModelsCohort {
		t.Fatal("expected manual refresh to backfill HasAdvancedModelsCohort from fetchAvailableModels")
	}
	if !snap.IsForbidden || len(snap.Models) != 0 || len(snap.Groups) != 0 {
		t.Fatalf("confirmed suspension must not be cleared by control-plane 200: %+v", snap)
	}
	if snap.ErrorMessage == nil || !strings.Contains(*snap.ErrorMessage, "TOS_VIOLATION") {
		t.Fatalf("expected ToS error message to be preserved, got: %v", snap.ErrorMessage)
	}

	// 重新登录即使清除了账号错误，控制面也不能洗掉已有封禁快照。
	reauthed := model.AccountInfo{
		ID:      acc.ID,
		Profile: acc.Profile,
		Tokens:  model.OAuthTokens{AccessToken: "new-token"},
	}
	if err := accountStore.SaveAccount(reauthed); err != nil {
		t.Fatalf("SaveAccount: %v", err)
	}
	restored, err := refresher.RefreshAccount(context.Background(), reauthed)
	if err != nil {
		t.Fatalf("RefreshAccount after reauth: %v", err)
	}
	if !restored.IsForbidden || !restored.HasAdvancedModelsCohort || len(restored.Models) != 0 {
		t.Fatalf("reauth must not clear the restriction without an inference recheck: %+v", restored)
	}
}

func TestManualRefreshWithInferenceProbeDetectsAndRecoversToSSuspension(t *testing.T) {
	var inferenceSuspended atomic.Bool
	inferenceSuspended.Store(true)
	var probeBody atomic.Value
	var truncated atomic.Bool
	probeBody.Store("")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			_, _ = w.Write([]byte(`{"currentTier":{"id":"free-tier"},"paidTier":{"id":"g1-pro-tier","name":"Google AI Pro"},"cloudaicompanionProject":"aicode-consumers"}`))
		case "/v1internal:retrieveUserQuotaSummary":
			_, _ = w.Write([]byte(`{"quotaSummary":{"groups":{"gemini":{"buckets":[{"window":"5h","remainingFraction":1.0}]}}}}`))
		case "/v1internal:fetchAvailableModels":
			_, _ = w.Write([]byte(`{"models":{"gemini-4-argon-high":{"displayName":"Gemini 4 Argon"},"claude-opus-5-5-high":{"displayName":"Claude Opus 5.5"}}}`))
		case "/v1internal:streamGenerateContent":
			if inferenceSuspended.Load() {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`[{"error":{"code":403,"message":"This service has been disabled in this account for violation of Terms of Service.","details":[{"reason":"TOS_VIOLATION"}]}}]`))
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			if truncated.Load() {
				w.Header().Set("Content-Length", "4096") // io.ErrUnexpectedEOF even after a complete terminal frame
			}
			_, _ = w.Write([]byte(probeBody.Load().(string)))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	t.Setenv(network.EnvCloudCodeURL, server.URL)

	accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("NewAccountStore: %v", err)
	}
	acc := model.AccountInfo{
		ID:      "acc-manual-probe",
		Profile: model.AccountProfile{Email: "manual-probe@example.com"},
		Status:  model.AccountStatusActive,
		Tokens:  model.OAuthTokens{AccessToken: "token"},
	}
	if err := accountStore.SaveAccounts([]model.AccountInfo{acc}); err != nil {
		t.Fatalf("SaveAccounts: %v", err)
	}

	refresher := NewRefresher(NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent), accountStore, nil)
	snap, err := refresher.RefreshAccount(WithInferenceProbe(context.Background()), acc)
	if err != nil {
		t.Fatalf("RefreshAccount with inference probe (banned): %v", err)
	}
	if !snap.IsForbidden || !snap.HasAdvancedModelsCohort || len(snap.Models) != 0 || len(snap.Groups) != 0 {
		t.Fatalf("expected forbidden snapshot with cohort preserved and cleared models/groups, got: %+v", snap)
	}
	gotAcc, err := accountStore.GetAccount(context.Background(), acc.ID)
	if err != nil {
		t.Fatalf("GetAccount after ban detection: %v", err)
	}
	if gotAcc.Status != model.AccountStatusError || gotAcc.LastErrorMessage == nil || !strings.Contains(*gotAcc.LastErrorMessage, "TOS_VIOLATION") {
		t.Fatalf("expected account marked ERROR with TOS_VIOLATION, got status=%q err=%v", gotAcc.Status, gotAcc.LastErrorMessage)
	}

	inferenceSuspended.Store(false)
	text := `data: {"response":{"candidates":[{"content":{"parts":[{"text":"ok"}]}}]}}` + "\n\n"
	for _, body := range []string{"", "data: [DONE]\n\n", text, text + `data: {"error":{"code":403}}` + "\n\ndata: [DONE]\n\n", text + "event: error\ndata: {}\n\n", text + "data: [DONE]\n"} {
		probeBody.Store(body)
		snap, err := refresher.RefreshAccount(WithInferenceProbe(context.Background()), *gotAcc)
		stored, _ := accountStore.GetAccount(context.Background(), acc.ID)
		if err != nil || !snap.IsForbidden || !stored.IsSuspended() {
			t.Fatalf("inconclusive stream %q changed restriction: snap=%+v account=%v err=%v", body, snap, stored.Status, err)
		}
	}
	probeBody.Store(text + "data: [DONE]\n\n")
	truncated.Store(true)
	partial, err := refresher.RefreshAccount(WithInferenceProbe(context.Background()), *gotAcc)
	if err != nil || !partial.IsForbidden {
		t.Fatalf("transport truncation cleared the ban: snapshot=%+v err=%v", partial, err)
	}
	truncated.Store(false)
	restored, err := refresher.RefreshAccount(WithInferenceProbe(context.Background()), *gotAcc)
	if err != nil {
		t.Fatalf("RefreshAccount with inference probe (recovered): %v", err)
	}
	if restored.IsForbidden || len(restored.Models) != 2 {
		t.Fatalf("expected restored non-forbidden snapshot with 2 models, got: %+v", restored)
	}
	gotRecovered, err := accountStore.GetAccount(context.Background(), acc.ID)
	if err != nil {
		t.Fatalf("GetAccount after recovery: %v", err)
	}
	if gotRecovered.Status != model.AccountStatusActive || gotRecovered.LastErrorMessage != nil {
		t.Fatalf("expected account restored to ACTIVE with nil LastErrorMessage, got status=%q err=%v", gotRecovered.Status, gotRecovered.LastErrorMessage)
	}
}

func TestRefreshAccountSyncsUltraTierToAccountProfileAndPreservesAcrossHostSync(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			_, _ = w.Write([]byte(`{
				"currentTier":{"id":"free-tier","name":"Antigravity"},
				"paidTier":{
					"id":"g1-ultra-lite-tier",
					"name":"Google AI Ultra",
					"availableCredits":[{"creditType":"GOOGLE_ONE_AI","minimumCreditAmountForUsage":"50"}]
				},
				"cloudaicompanionProject":"ultra-project-id"
			}`))
		case "/v1internal:retrieveUserQuotaSummary":
			_, _ = w.Write([]byte(`{"groups":[{"id":"gemini","family":"gemini","buckets":[{"bucketId":"gemini-5h","window":"5h","remainingFraction":1},{"bucketId":"gemini-weekly","window":"weekly","remainingFraction":1}]}]}`))
		case "/v1internal:fetchAvailableModels":
			_, _ = w.Write([]byte(`{"models":{"gemini-4-carbon-high":{"displayName":"Gemini 4 Carbon (High)","model":"MODEL_PLACEHOLDER_M665","quotaInfo":{"remainingFraction":1}}}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	t.Setenv(network.EnvCloudCodeURL, server.URL)

	accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("NewAccountStore: %v", err)
	}
	acc := model.AccountInfo{
		ID:      "acc-ultra-test",
		Profile: model.AccountProfile{Email: "ultra-fixture@example.com", Tier: model.TierPro},
		Status:  model.AccountStatusActive,
		Tokens:  model.OAuthTokens{AccessToken: "token", RefreshToken: "rt"},
	}
	if err := accountStore.SaveAccount(acc); err != nil {
		t.Fatalf("SaveAccount: %v", err)
	}

	refresher := NewRefresher(NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent), accountStore, nil)
	snap, err := refresher.RefreshAccount(context.Background(), acc)
	if err != nil {
		t.Fatalf("RefreshAccount(Ultra): %v", err)
	}
	if snap.Tier != model.TierUltra || !snap.IsPro || snap.PaidTierID != "g1-ultra-lite-tier" {
		t.Fatalf("unexpected Ultra snapshot tier evidence: %+v", snap)
	}
	if snap.AICredits != nil {
		t.Fatalf("minimumCreditAmountForUsage must not be parsed as remaining AI credits: %+v", *snap.AICredits)
	}

	stored, err := accountStore.GetAccount(context.Background(), acc.ID)
	if err != nil {
		t.Fatalf("GetAccount: %v", err)
	}
	if stored.Profile.Tier != model.TierUltra || stored.Profile.PlanName == nil || *stored.Profile.PlanName != "Google AI Ultra" {
		t.Fatalf("expected Profile.Tier=ULTRA & PlanName=Google AI Ultra, got %+v", stored.Profile)
	}

	// 宿主周期同步仅携带默认未验证 PRO 时，不得覆盖已确认的 ULTRA 层级
	hostIncoming := model.AccountInfo{
		ID:      acc.ID,
		Profile: model.AccountProfile{Email: acc.Profile.Email, Name: "Ultra User", Tier: model.TierPro},
		Tokens:  model.OAuthTokens{AccessToken: "token-2", RefreshToken: "rt"},
		Status:  model.AccountStatusActive,
	}
	if _, err := accountStore.ImportHostSyncedAccount(hostIncoming); err != nil {
		t.Fatalf("ImportHostSyncedAccount: %v", err)
	}
	afterHostSync, err := accountStore.GetAccount(context.Background(), acc.ID)
	if err != nil {
		t.Fatalf("GetAccount after host sync: %v", err)
	}
	if afterHostSync.Profile.Tier != model.TierUltra || afterHostSync.Profile.PlanName == nil || *afterHostSync.Profile.PlanName != "Google AI Ultra" {
		t.Fatalf("host sync overwrote authoritative ULTRA tier: %+v", afterHostSync.Profile)
	}
}

func TestInsufficientScope403IsNotTreatedAsForbiddenChallenge(t *testing.T) {
	const reasonBody = `{"error":{"status":"PERMISSION_DENIED","details":[{"@type":"type.googleapis.com/google.rpc.ErrorInfo","reason":"ACCESS_TOKEN_SCOPE_INSUFFICIENT"}]}}`
	const textBody = `{"error":{"status":"PERMISSION_DENIED","message":"Request had insufficient authentication scopes."}}`
	for _, tc := range []struct {
		body string
		want bool
	}{
		{reasonBody, true}, {"[" + reasonBody + "]", true}, {textBody, true},
		{"Request had insufficient authentication scopes.", true},
		{`{"error":{"status":"PERMISSION_DENIED"}}`, false},
		{`{"error":{"message":"Verify your account","metadata":{"reason":"ACCESS_TOKEN_SCOPE_INSUFFICIENT"}}}`, false},
		{`{"error":{"message":"Request had insufficient authentication scopes.","details":[{"reason":"CREDENTIALS_REVOKED"}]}}`, false},
		{`{"error":{"message":"This service has been disabled","details":[{"reason":"ACCESS_TOKEN_SCOPE_INSUFFICIENT"}]}}`, false},
	} {
		if got := network.IsCloudCodeInsufficientScope(tc.body); got != tc.want {
			t.Errorf("IsCloudCodeInsufficientScope(%s) = %t, want %t", tc.body, got, tc.want)
		}
		if tc.want && network.DescribeUpstreamHTTPFailure("quota", http.StatusForbidden, tc.body) != nil {
			t.Errorf("scope response attributed to upstream node: %s", tc.body)
		}
	}

	paths := store.NewAppDataPaths(t.TempDir())
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("NewAccountStore: %v", err)
	}
	acc := model.AccountInfo{
		ID:      "acc-scope",
		Profile: model.AccountProfile{Email: "scope@example.invalid"},
		Status:  model.AccountStatusActive,
		Tokens:  model.OAuthTokens{AccessToken: "tok", RefreshToken: "rt", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()},
	}
	if err := accountStore.SaveAccount(acc); err != nil {
		t.Fatalf("SaveAccount: %v", err)
	}

	reset := time.Now().Add(48 * time.Hour).Unix()
	previous := model.AccountQuotaSnapshot{AccountID: acc.ID, FetchedAt: time.Now().Add(-time.Hour).UnixMilli(),
		Groups: []model.QuotaGroup{{ID: "gemini", Family: "gemini", Buckets: []model.ModelQuotaInfo{{
			ID: "gemini-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.73, ResetTimeEpochSeconds: &reset,
		}}}},
	}
	if err := accountStore.SaveQuotaSnapshot(acc.ID, previous); err != nil {
		t.Fatal(err)
	}
	for _, stage := range []string{"loadCodeAssist", "retrieveUserQuotaSummary", "fetchAvailableModels", "streamGenerateContent"} {
		t.Run(stage, func(t *testing.T) {
			var denied atomic.Bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				endpoint := strings.TrimPrefix(r.URL.Path, "/v1internal:")
				if endpoint == stage {
					denied.Store(true)
					w.WriteHeader(http.StatusForbidden)
					if stage == "retrieveUserQuotaSummary" {
						_, _ = w.Write([]byte(textBody))
					} else {
						_, _ = w.Write([]byte(reasonBody))
					}
					return
				}
				switch endpoint {
				case "loadCodeAssist":
					_, _ = w.Write([]byte(`{"cloudaicompanionProject":"fixture"}`))
				case "retrieveUserQuotaSummary":
					if stage == "streamGenerateContent" {
						_, _ = w.Write([]byte(`{"groups":[]}`))
						return
					}
					_, _ = w.Write([]byte(`{"groups":[` + ordinaryGeminiSummary + `]}`))
				case "fetchAvailableModels":
					_, _ = w.Write([]byte(`{"models":{"gemini-2.5-flash":{"displayName":"Gemini Flash"}}}`))
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			t.Setenv(network.EnvCloudCodeURL, server.URL)
			ctx := WithInferenceProbe(t.Context())
			snap, err := NewRefresher(NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent), accountStore, nil).RefreshAccount(ctx, acc)
			if !denied.Load() {
				t.Fatalf("did not reach %s", stage)
			}
			if stage == "streamGenerateContent" {
				if err != nil || snap == nil || snap.IsForbidden || len(snap.Groups) != 0 || len(snap.Models) != 1 || isInferenceProbeVerified(ctx) {
					t.Fatalf("empty 200 summary and optional probe denial: snap=%+v err=%v", snap, err)
				}
				return
			}
			if snap != nil || !errors.Is(err, network.ErrCloudCodeInsufficientScope) || !strings.Contains(err.Error(), stage) {
				t.Fatalf("expected %s scope error without snapshot, got snap=%+v err=%v", stage, snap, err)
			}
			if kind, ok := network.ClassifyUpstreamError(err); ok || !network.IsAccountAuthOrPermissionError(err) {
				t.Fatalf("expected permission error rather than node failure: kind=%q err=%v", kind, err)
			}
			reopened, err := store.NewAccountStore(paths)
			if err != nil {
				t.Fatal(err)
			}
			got, ok := reopened.GetQuotaSnapshot(acc.ID)
			if !ok || got.IsForbidden || got.IsError || got.FetchedAt != previous.FetchedAt || !reflect.DeepEqual(got.Groups, previous.Groups) {
				t.Fatalf("persisted weekly quota changed after scope denial: %+v", got)
			}
		})
	}
}

func TestFetchQuotaPreservesValidationURLFromIneligibleTiersAndOnboard403(t *testing.T) {
	t.Run("loadCodeAssist 200 multi-tier picks validationUrl and skips learn-more link", func(t *testing.T) {
		const expectedURL = "https://accounts.google.com/signin/continue?sarp=1&scc=1&continue=https://example.invalid/auth\\u0026hl=en"
		const wantNormalized = "https://accounts.google.com/signin/continue?sarp=1&scc=1&continue=https://example.invalid/auth&hl=en"
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v1internal:loadCodeAssist" {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte(`{
			  "ineligibleTiers": [
			    {
			      "tierId": "legacy-tier",
			      "reasonCode": "INELIGIBLE_ACCOUNT",
			      "reasonMessage": "Legacy tier unavailable."
			    },
			    {
			      "tierId": "free-tier",
			      "reasonCode": "VALIDATION_REQUIRED",
			      "reasonMessage": "Your current account is not eligible for Antigravity. Verify your account to continue.",
			      "validationLearnMoreUrl": "https://support.google.com/accounts?p=al_alert",
			      "validationUrl": "` + expectedURL + `"
			    }
			  ]
			}`))
		}))
		defer srv.Close()
		t.Setenv(network.EnvCloudCodeURL, srv.URL)

		snap, err := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent).FetchAccountQuota(model.AccountInfo{
			ID:      "acc-validation-url",
			Profile: model.AccountProfile{Email: "verify@example.invalid", Tier: model.TierFree},
			Tokens:  model.OAuthTokens{AccessToken: "tok-verify"},
		})
		if err != nil || snap == nil || !snap.IsForbidden {
			t.Fatalf("expected forbidden snapshot, got snap=%+v err=%v", snap, err)
		}
		if snap.ValidationURL != wantNormalized {
			t.Fatalf("ValidationURL = %q, want %q", snap.ValidationURL, wantNormalized)
		}
		if snap.IneligibleReason != "VALIDATION_REQUIRED" || snap.ErrorMessage == nil || !strings.Contains(*snap.ErrorMessage, "Verify your account to continue.") {
			t.Fatalf("expected VALIDATION_REQUIRED and readable ErrorMessage, got snap=%+v", snap)
		}
	})

	t.Run("loadCodeAssist 200 ineligibleTiers without validationUrl keeps empty ValidationURL", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{
			  "ineligibleTiers": [{
			    "tierId": "free-tier",
			    "reasonCode": "VALIDATION_REQUIRED",
			    "reasonMessage": "Your current account is not eligible for Antigravity. Verify your account to continue."
			  }]
			}`))
		}))
		defer srv.Close()
		t.Setenv(network.EnvCloudCodeURL, srv.URL)

		snap, err := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent).FetchAccountQuota(model.AccountInfo{
			ID:      "acc-validation-nourl",
			Profile: model.AccountProfile{Email: "nourl@example.invalid", Tier: model.TierFree},
			Tokens:  model.OAuthTokens{AccessToken: "tok-nourl"},
		})
		if err != nil || snap == nil || !snap.IsForbidden {
			t.Fatalf("expected forbidden snapshot, got snap=%+v err=%v", snap, err)
		}
		if snap.ValidationURL != "" {
			t.Fatalf("ValidationURL = %q, want empty", snap.ValidationURL)
		}
		if snap.ErrorMessage == nil || !strings.Contains(*snap.ErrorMessage, "Verify your account to continue.") {
			t.Fatalf("expected readable ErrorMessage, got %v", snap.ErrorMessage)
		}
	})

	t.Run("onboardUser 403 over 200 bytes keeps full validation_url", func(t *testing.T) {
		const validationURL = "https://accounts.google.com/v3/signin/challenge/verify?flow=antigravity&token=long-opaque-payload-1234567890"
		longPadding := strings.Repeat("A", 220)
		onboard403 := `{"error":{"code":403,"status":"PERMISSION_DENIED","message":"Verify your account to continue. ` + longPadding + `","details":[{"@type":"type.googleapis.com/google.rpc.ErrorInfo","reason":"VALIDATION_REQUIRED","metadata":{"validation_url":"` + validationURL + `"}}]}}`

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v1internal:loadCodeAssist":
				_, _ = w.Write([]byte(`{"allowedTiers":[{"id":"free-tier","isDefault":true}]}`))
			case "/v1internal:onboardUser":
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(onboard403))
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()
		t.Setenv(network.EnvCloudCodeURL, srv.URL)

		snap, err := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent).FetchAccountQuota(model.AccountInfo{
			ID:      "acc-onboard-403",
			Profile: model.AccountProfile{Email: "onboard403@example.invalid", Tier: model.TierFree},
			Tokens:  model.OAuthTokens{AccessToken: "tok-onboard"},
		})
		if err != nil || snap == nil || !snap.IsForbidden {
			t.Fatalf("expected forbidden snapshot from onboardUser 403, got snap=%+v err=%v", snap, err)
		}
		if snap.ValidationURL != validationURL {
			t.Fatalf("ValidationURL = %q, want %q", snap.ValidationURL, validationURL)
		}
		if snap.ErrorMessage == nil || !strings.Contains(*snap.ErrorMessage, validationURL) {
			t.Fatalf("expected full JSON ErrorMessage containing validationURL, got %v", snap.ErrorMessage)
		}
	})
}

func TestForbidden403ExtractsReasonAndClearsNonSuspensionOnRecovery(t *testing.T) {
	const location403 = `{"error":{"code":403,"message":"Your current account is not eligible for Gemini Code Assist for individuals because it is not currently available in your location.","status":"PERMISSION_DENIED","details":[{"@type":"type.googleapis.com/google.rpc.ErrorInfo","reason":"UNSUPPORTED_LOCATION"}]}}`

	t.Run("403 UNSUPPORTED_LOCATION extracts IneligibleReason and preserves Pro cohort evidence", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(location403))
		}))
		defer srv.Close()
		t.Setenv(network.EnvCloudCodeURL, srv.URL)

		accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
		if err != nil {
			t.Fatalf("NewAccountStore: %v", err)
		}
		acc := model.AccountInfo{
			ID:      "acc-loc-pro",
			Profile: model.AccountProfile{Email: "loc-pro@example.invalid", Tier: model.TierPro},
			Status:  model.AccountStatusActive,
			Tokens:  model.OAuthTokens{AccessToken: "tok-loc"},
		}
		if err := accountStore.SaveAccounts([]model.AccountInfo{acc}); err != nil {
			t.Fatalf("SaveAccounts: %v", err)
		}
		if err := accountStore.SaveQuotaSnapshot(acc.ID, model.AccountQuotaSnapshot{
			AccountID:               acc.ID,
			Tier:                    model.TierPro,
			IsPro:                   true,
			PaidTierID:              "g1-pro-tier",
			HasAdvancedModelsCohort: true,
		}); err != nil {
			t.Fatalf("SaveQuotaSnapshot: %v", err)
		}

		refresher := NewRefresher(NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent), accountStore, nil)
		snap, err := refresher.RefreshAccount(context.Background(), acc)
		if err != nil || snap == nil || !snap.IsForbidden {
			t.Fatalf("expected forbidden snapshot, got snap=%+v err=%v", snap, err)
		}
		if snap.IneligibleReason != "UNSUPPORTED_LOCATION" {
			t.Fatalf("IneligibleReason = %q, want UNSUPPORTED_LOCATION", snap.IneligibleReason)
		}
		if snap.Tier != model.TierPro || !snap.IsPro || snap.PaidTierID != "g1-pro-tier" || !snap.HasAdvancedModelsCohort {
			t.Fatalf("expected Pro tier and cohort preserved across stage-1 403, got %+v", snap)
		}
	})

	t.Run("non-ToS 403 snapshots clear on ordinary control-plane 200 while ToS suspension stays locked", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v1internal:loadCodeAssist":
				_, _ = w.Write([]byte(`{"currentTier":{"id":"free-tier"},"cloudaicompanionProject":"proj-ok"}`))
			case "/v1internal:retrieveUserQuotaSummary":
				_, _ = w.Write([]byte(`{"quotaSummary":{"groups":{"gemini":{"buckets":[{"window":"weekly","remainingFraction":0.9}]}}}}`))
			case "/v1internal:fetchAvailableModels":
				_, _ = w.Write([]byte(`{"models":{"gemini-2.5-flash":{"quotaInfo":{"remainingFraction":0.9}}}}`))
			case "/v1internal:streamGenerateContent":
				http.Error(w, "ordinary refresh must not probe inference", http.StatusInternalServerError)
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()
		t.Setenv(network.EnvCloudCodeURL, srv.URL)

		accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
		if err != nil {
			t.Fatalf("NewAccountStore: %v", err)
		}
		locAcc := model.AccountInfo{ID: "acc-loc", Profile: model.AccountProfile{Email: "loc@example.invalid"}, Status: model.AccountStatusActive, Tokens: model.OAuthTokens{AccessToken: "tok1"}}
		valAcc := model.AccountInfo{ID: "acc-val", Profile: model.AccountProfile{Email: "val@example.invalid"}, Status: model.AccountStatusActive, Tokens: model.OAuthTokens{AccessToken: "tok2"}}
		tosMsg := `{"error":{"code":403,"message":"This service has been disabled in this account for violation of Terms of Service.","details":[{"reason":"TOS_VIOLATION"}]}}`
		tosAcc := model.AccountInfo{ID: "acc-tos", Profile: model.AccountProfile{Email: "tos@example.invalid"}, Status: model.AccountStatusError, LastErrorMessage: &tosMsg, Tokens: model.OAuthTokens{AccessToken: "tok3"}}
		if err := accountStore.SaveAccounts([]model.AccountInfo{locAcc, valAcc, tosAcc}); err != nil {
			t.Fatalf("SaveAccounts: %v", err)
		}
		locErr := location403
		valErr := `{"error":{"code":403,"message":"Verify your account to continue.","details":[{"reason":"VALIDATION_REQUIRED"}]}}`
		for _, snap := range []model.AccountQuotaSnapshot{
			{AccountID: locAcc.ID, IsForbidden: true, ErrorMessage: &locErr},
			{AccountID: valAcc.ID, IsForbidden: true, IneligibleReason: "VALIDATION_REQUIRED", ErrorMessage: &valErr},
			{AccountID: tosAcc.ID, IsForbidden: true, ErrorMessage: &tosMsg},
		} {
			if err := accountStore.SaveQuotaSnapshot(snap.AccountID, snap); err != nil {
				t.Fatalf("SaveQuotaSnapshot(%s): %v", snap.AccountID, err)
			}
		}

		refresher := NewRefresher(NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent), accountStore, nil)
		for _, acc := range []model.AccountInfo{locAcc, valAcc} {
			got, err := refresher.RefreshAccount(context.Background(), acc)
			if err != nil || got == nil || got.IsForbidden || len(got.Models) == 0 {
				t.Fatalf("expected non-ToS 403 (%s) to clear on 200 control-plane refresh, got snap=%+v err=%v", acc.ID, got, err)
			}
		}
		gotTos, err := refresher.RefreshAccount(context.Background(), tosAcc)
		if err != nil || gotTos == nil || !gotTos.IsForbidden || len(gotTos.Models) != 0 {
			t.Fatalf("expected ToS suspension to stay locked on ordinary refresh, got snap=%+v err=%v", gotTos, err)
		}
	})
}

func TestIneligibleTierPriorityAndFallbackExtractors(t *testing.T) {
	parsed := mustParseLoadCodeAssist(t, `{
	  "ineligibleTiers": [
	    {"tierId": "legacy-tier", "reasonCode": "INELIGIBLE_ACCOUNT", "reasonMessage": "Not eligible"},
	    {"tierId": "free-tier", "reasonCode": "UNSUPPORTED_LOCATION", "reasonMessage": "Region blocked"},
	    {"tierId": "pro-tier", "reasonCode": "TOS_VIOLATION", "reasonMessage": "Disabled for ToS"}
	  ]
	}`)
	tier, ok := primaryIneligibleTier(parsed.IneligibleTiers)
	if !ok || tier.ReasonCode != "TOS_VIOLATION" {
		t.Fatalf("expected TOS_VIOLATION to outrank region/ineligible tiers, got ok=%v tier=%+v", ok, tier)
	}

	if got := extractValidationURLFromErrorBody("Verify at https://g.co/verify/8PDZP4mg."); got != "https://g.co/verify/8PDZP4mg" {
		t.Fatalf("expected g.co verify url extracted, got %q", got)
	}
	if got := extractValidationURLFromErrorBody(`{"error":{"message":"Appeal at https://forms.gle/abc123"}}`); got != "" {
		t.Fatalf("must not extract appeal url as validation url, got %q", got)
	}
	if got := extractErrorReasonFromErrorBody("Account requires AGE_VERIFICATION_REQUIRED to proceed"); got != "AGE_VERIFICATION_REQUIRED" {
		t.Fatalf("expected AGE_VERIFICATION_REQUIRED, got %q", got)
	}
	if got := classifyForbiddenProbeReason("WORKSPACE_ADMIN_DISABLED", "Admin disabled"); got != model.AvailabilityProbeRestricted {
		t.Fatalf("expected restricted for WORKSPACE_ADMIN_DISABLED, got %q", got)
	}
	if got := classifyForbiddenProbeReason("", "Open https://g.co/verify/9XAB34CD to verify"); got != model.AvailabilityProbeVerificationRequired {
		t.Fatalf("expected verification_required for g.co/verify url, got %q", got)
	}
}
