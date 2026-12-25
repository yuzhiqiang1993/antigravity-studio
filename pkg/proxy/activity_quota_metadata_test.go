package proxy

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/sse"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func newQuotaMetadataTestServer(t *testing.T) (*Server, *store.AccountStore, *store.ActivityStore) {
	t.Helper()
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("NewAccountStore: %v", err)
	}
	identities := store.NewOfficialIdentityRegistry("")
	actStore, err := store.NewActivityStore(paths, identities)
	if err != nil {
		t.Fatalf("NewActivityStore: %v", err)
	}
	t.Cleanup(func() { actStore.Close() })

	catalog := store.NewPricingCatalog(paths, identities)
	srv := NewServer(cfgStore, accStore, actStore, nil, catalog, nil)
	t.Cleanup(func() { _ = srv.Stop() })
	return srv, accStore, actStore
}

func saveQuotaMetadataAccount(t *testing.T, accStore *store.AccountStore, id, email string, tier model.AccountTier, ultra model.UltraTier) {
	t.Helper()
	if err := accStore.SaveAccount(model.AccountInfo{
		ID:        id,
		Status:    model.AccountStatusActive,
		UltraTier: ultra,
		Profile:   model.AccountProfile{Email: email, Tier: tier},
		Tokens:    model.OAuthTokens{AccessToken: "tok-" + id, ExpiryTimestamp: time.Now().Add(time.Hour).Unix()},
	}); err != nil {
		t.Fatalf("SaveAccount(%s): %v", id, err)
	}
}

func parseExtraMetadataObject(t *testing.T, raw *string) jsonwire.Object {
	t.Helper()
	if raw == nil {
		t.Fatal("expected non-nil ExtraMetadataJSON")
	}
	var obj jsonwire.Object
	if err := json.Unmarshal([]byte(*raw), &obj); err != nil {
		t.Fatalf("unmarshal ExtraMetadataJSON: %v (raw=%s)", err, *raw)
	}
	return obj
}

func jsonFloat64(obj jsonwire.Object, key string) (float64, bool) {
	raw, ok := obj[key]
	if !ok {
		return 0, false
	}
	var v float64
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, false
	}
	return v, true
}

func jsonInt64(obj jsonwire.Object, key string) (int64, bool) {
	raw, ok := obj[key]
	if !ok {
		return 0, false
	}
	var v int64
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, false
	}
	return v, true
}

func assertNoQuotaSnapshotFields(t *testing.T, obj jsonwire.Object) {
	t.Helper()
	for _, key := range []string{
		"plan_tier",
		"quota_family",
		"quota_5h_remaining",
		"quota_5h_reset",
		"quota_weekly_remaining",
		"quota_weekly_reset",
		"quota_snapshot_at",
	} {
		if _, exists := obj[key]; exists {
			t.Fatalf("unexpected quota snapshot field %q in metadata: %v", key, obj)
		}
	}
}

func TestOfficialActivityLogAttachesMemoryQuotaSnapshotAndSkipsBYOK(t *testing.T) {
	srv, accStore, _ := newQuotaMetadataTestServer(t)

	saveQuotaMetadataAccount(t, accStore, "acc-ultra", "ultra@example.com", model.TierUltra, model.UltraTier20x)
	saveQuotaMetadataAccount(t, accStore, "acc-pro", "pro@example.com", model.TierPro, "")
	saveQuotaMetadataAccount(t, accStore, "acc-free", "free@example.com", model.TierFree, "")
	saveQuotaMetadataAccount(t, accStore, "acc-err", "err@example.com", model.TierPro, "")

	const (
		fetchedAtMS = int64(1_760_000_123_456)
		fetchedSec  = int64(1_760_000_123)
	)
	reset5h := int64(1_760_018_000)
	resetWeekly := int64(1_760_600_000)
	resetSpecial := int64(1_760_050_000)

	// 1. Ultra 20x 账号：同时含 Gemini 5h/weekly 主桶与 argon 特殊子桶（必须忽略特殊子桶）。
	if err := accStore.SaveQuotaSnapshot("acc-ultra", model.AccountQuotaSnapshot{
		AccountID:  "acc-ultra",
		Email:      "ultra@example.com",
		FetchedAt:  fetchedAtMS,
		PaidTierID: "g1-ultra-tier",
		Groups: []model.QuotaGroup{{
			Family: "gemini",
			Buckets: []model.ModelQuotaInfo{
				{ID: "gemini-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.72, ResetTimeEpochSeconds: &reset5h},
				{ID: "gemini-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.85, ResetTimeEpochSeconds: &resetWeekly},
				{ID: "gemini-argon-wtu-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.05, ResetTimeEpochSeconds: &resetSpecial},
			},
		}},
	}); err != nil {
		t.Fatalf("SaveQuotaSnapshot acc-ultra: %v", err)
	}

	// 2. Pro 账号：Claude 5h 已耗尽 (0.0) 且周桶 0.40；FetchedAt 为秒级戳也应正确保留。
	if err := accStore.SaveQuotaSnapshot("acc-pro", model.AccountQuotaSnapshot{
		AccountID:  "acc-pro",
		Email:      "pro@example.com",
		FetchedAt:  fetchedSec,
		PaidTierID: "g1-pro-tier",
		Groups: []model.QuotaGroup{{
			Family: "claude",
			Buckets: []model.ModelQuotaInfo{
				{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.0, IsExhausted: true, ResetTimeEpochSeconds: &reset5h},
				{ID: "claude-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.40, ResetTimeEpochSeconds: &resetWeekly},
			},
		}},
	}); err != nil {
		t.Fatalf("SaveQuotaSnapshot acc-pro: %v", err)
	}

	// 3. Free 账号：仅有 weekly 主桶，无 5h 主桶。
	if err := accStore.SaveQuotaSnapshot("acc-free", model.AccountQuotaSnapshot{
		AccountID:     "acc-free",
		Email:         "free@example.com",
		FetchedAt:     fetchedAtMS,
		CurrentTierID: "free-tier",
		Groups: []model.QuotaGroup{{
			Family: "gemini",
			Buckets: []model.ModelQuotaInfo{
				{ID: "gemini-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.60, ResetTimeEpochSeconds: &resetWeekly},
			},
		}},
	}); err != nil {
		t.Fatalf("SaveQuotaSnapshot acc-free: %v", err)
	}

	// 4. 错误态快照：应静默省略快照字段。
	if err := accStore.SaveQuotaSnapshot("acc-err", model.AccountQuotaSnapshot{
		AccountID: "acc-err",
		Email:     "err@example.com",
		FetchedAt: fetchedAtMS,
		IsError:   true,
	}); err != nil {
		t.Fatalf("SaveQuotaSnapshot acc-err: %v", err)
	}

	buildAndEncode := func(params terminalActivityParams) jsonwire.Object {
		t.Helper()
		meta := srv.terminalActivityMetadata(params)
		entry := buildTerminalActivityLog(params)
		meta.writeTo(entry, params.Attribution)
		return parseExtraMetadataObject(t, entry.ExtraMetadataJSON)
	}

	req := httptest.NewRequest(http.MethodPost, "/v1internal:streamGenerateContent", nil)

	// 场景 A：官方 Ultra 20x + Gemini 5h/weekly 主桶（忽略特殊子桶 0.05，写入主桶 0.85）。
	objUltra := buildAndEncode(terminalActivityParams{
		ReqID:      "req-ultra",
		Request:    req,
		Path:       "/v1internal:streamGenerateContent",
		Start:      time.Now(),
		ModelID:    "gemini-3-pro",
		AccountID:  "acc-ultra",
		IsOfficial: true,
		StatusCode: http.StatusOK,
		Attribution: model.SessionAttribution{
			RequestedModelID: "gemini-3-pro",
			UpstreamModelID:  "gemini-3-pro",
		},
		Metrics: &sse.SSEMetrics{InputTokens: 100, OutputTokens: 20, UsageComplete: true},
	})
	if got := objUltra.FirstString("plan_tier"); got != model.PlanTierUltra20x {
		t.Fatalf("ultra plan_tier = %q, want %q", got, model.PlanTierUltra20x)
	}
	if got := objUltra.FirstString("quota_family"); got != "gemini" {
		t.Fatalf("ultra quota_family = %q, want gemini", got)
	}
	if got, ok := jsonFloat64(objUltra, "quota_5h_remaining"); !ok || math.Abs(got-0.72) > 1e-6 {
		t.Fatalf("ultra quota_5h_remaining = (%v, %v), want 0.72", got, ok)
	}
	if got, ok := jsonInt64(objUltra, "quota_5h_reset"); !ok || got != reset5h {
		t.Fatalf("ultra quota_5h_reset = (%v, %v), want %d", got, ok, reset5h)
	}
	if got, ok := jsonFloat64(objUltra, "quota_weekly_remaining"); !ok || math.Abs(got-0.85) > 1e-6 {
		t.Fatalf("ultra quota_weekly_remaining = (%v, %v), want 0.85 (must ignore argon sub-bucket)", got, ok)
	}
	if got, ok := jsonInt64(objUltra, "quota_weekly_reset"); !ok || got != resetWeekly {
		t.Fatalf("ultra quota_weekly_reset = (%v, %v), want %d", got, ok, resetWeekly)
	}
	if got, ok := jsonInt64(objUltra, "quota_snapshot_at"); !ok || got != fetchedSec {
		t.Fatalf("ultra quota_snapshot_at = (%v, %v), want %d", got, ok, fetchedSec)
	}

	// 场景 B：官方 Pro + Claude 5h 耗尽 (0.0) 也必须显式保留 quota_5h_remaining=0。
	objPro := buildAndEncode(terminalActivityParams{
		ReqID:      "req-pro",
		Request:    req,
		Path:       "/v1internal:streamGenerateContent",
		Start:      time.Now(),
		ModelID:    "claude-sonnet-4-6",
		AccountID:  "acc-pro",
		IsOfficial: true,
		StatusCode: http.StatusOK,
		Attribution: model.SessionAttribution{
			RequestedModelID: "claude-sonnet-4-6",
		},
	})
	if got := objPro.FirstString("plan_tier"); got != model.PlanTierPro {
		t.Fatalf("pro plan_tier = %q, want %q", got, model.PlanTierPro)
	}
	if got := objPro.FirstString("quota_family"); got != "claude" {
		t.Fatalf("pro quota_family = %q, want claude", got)
	}
	if got, ok := jsonFloat64(objPro, "quota_5h_remaining"); !ok || got != 0 {
		t.Fatalf("pro depleted quota_5h_remaining = (%v, %v), want (0, true)", got, ok)
	}
	if got, ok := jsonFloat64(objPro, "quota_weekly_remaining"); !ok || math.Abs(got-0.40) > 1e-6 {
		t.Fatalf("pro quota_weekly_remaining = (%v, %v), want 0.40", got, ok)
	}
	if got, ok := jsonInt64(objPro, "quota_snapshot_at"); !ok || got != fetchedSec {
		t.Fatalf("pro quota_snapshot_at = (%v, %v), want %d", got, ok, fetchedSec)
	}

	// 场景 C：官方 Free 仅含 weekly 主桶，不得补造 quota_5h_remaining / quota_5h_reset。
	objFree := buildAndEncode(terminalActivityParams{
		ReqID:      "req-free",
		Request:    req,
		Path:       "/v1internal:streamGenerateContent",
		Start:      time.Now(),
		ModelID:    "gemini-3-pro",
		AccountID:  "acc-free",
		IsOfficial: true,
		StatusCode: http.StatusOK,
	})
	if got := objFree.FirstString("plan_tier"); got != model.PlanTierFree {
		t.Fatalf("free plan_tier = %q, want %q", got, model.PlanTierFree)
	}
	if _, exists := objFree["quota_5h_remaining"]; exists {
		t.Fatalf("free account without 5h bucket must omit quota_5h_remaining: %v", objFree)
	}
	if _, exists := objFree["quota_5h_reset"]; exists {
		t.Fatalf("free account without 5h bucket must omit quota_5h_reset: %v", objFree)
	}
	if got, ok := jsonFloat64(objFree, "quota_weekly_remaining"); !ok || math.Abs(got-0.60) > 1e-6 {
		t.Fatalf("free quota_weekly_remaining = (%v, %v), want 0.60", got, ok)
	}

	// 场景 D：官方请求但无快照或快照报错态，静默省略快照字段。
	for _, accID := range []string{"", "acc-missing", "acc-err"} {
		obj := buildAndEncode(terminalActivityParams{
			ReqID:      "req-omit-" + accID,
			Request:    req,
			Path:       "/v1internal:streamGenerateContent",
			Start:      time.Now(),
			ModelID:    "gemini-3-pro",
			AccountID:  accID,
			IsOfficial: true,
			StatusCode: http.StatusOK,
		})
		assertNoQuotaSnapshotFields(t, obj)
	}

	// 场景 E：BYOK 请求（即便误传 AccountID）绝不写入官方额度快照字段。
	objBYOK := buildAndEncode(terminalActivityParams{
		ReqID:            "req-byok",
		Request:          req,
		Path:             "/v1/messages",
		Start:            time.Now(),
		ModelID:          "claude-sonnet-4-6",
		AccountID:        "acc-ultra",
		IsOfficial:       false,
		ByokProviderName: "Anthropic",
		DecisionReason:   "byok route",
		StatusCode:       http.StatusOK,
		Metrics:          &sse.SSEMetrics{InputTokens: 500, OutputTokens: 100, UsageComplete: true},
	})
	assertNoQuotaSnapshotFields(t, objBYOK)
}

func TestActivityRecorderPersistsOfficialQuotaSnapshotAndExcludesBYOK(t *testing.T) {
	srv, accStore, actStore := newQuotaMetadataTestServer(t)
	saveQuotaMetadataAccount(t, accStore, "acc-db", "db@example.com", model.TierPro, "")

	reset5h := int64(1_760_020_000)
	resetWeekly := int64(1_760_620_000)
	if err := accStore.SaveQuotaSnapshot("acc-db", model.AccountQuotaSnapshot{
		AccountID:  "acc-db",
		Email:      "db@example.com",
		FetchedAt:  1_760_000_555_000,
		PaidTierID: "g1-pro-tier",
		Groups: []model.QuotaGroup{{
			Family: "claude",
			Buckets: []model.ModelQuotaInfo{
				{ID: "claude-5h", Window: model.QuotaWindowFiveHour, RemainingFraction: 0.65, ResetTimeEpochSeconds: &reset5h},
				{ID: "claude-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: 0.90, ResetTimeEpochSeconds: &resetWeekly},
			},
		}},
	}); err != nil {
		t.Fatalf("SaveQuotaSnapshot: %v", err)
	}

	recorded := make(chan string, 3)
	actStore.SetRecordListener(func(entry *model.ActivityLog) {
		if entry != nil {
			recorded <- entry.ID
		}
	})
	t.Cleanup(func() { actStore.SetRecordListener(nil) })

	req := httptest.NewRequest(http.MethodPost, "/v1internal:streamGenerateContent", nil)
	recorder := srv.activityRecorder()
	recorder.RecordTerminal(terminalActivityParams{
		ReqID:            "db-official-ok",
		Request:          req,
		BodyBytes:        []byte(`{"request":{"generationConfig":{"thinkingConfig":{"thinkingLevel":"HIGH"}}}}`),
		Path:             "/v1internal:streamGenerateContent",
		Start:            time.Now(),
		DurationMs:       120,
		ModelID:          "claude-sonnet-4-6",
		AccountID:        "acc-db",
		AccountEmail:     "db@example.com",
		IsOfficial:       true,
		StatusCode:       http.StatusOK,
		RequestSucceeded: true,
		Attribution:      model.SessionAttribution{RequestedModelID: "claude-sonnet-4-6"},
		Metrics:          &sse.SSEMetrics{InputTokens: 200, OutputTokens: 50, UsageComplete: true},
	})
	recorder.RecordFailure(terminalActivityParams{
		ReqID:        "db-official-fail",
		Request:      req,
		Path:         "/v1internal:streamGenerateContent",
		Start:        time.Now(),
		DurationMs:   30,
		ModelID:      "claude-sonnet-4-6",
		AccountID:    "acc-db",
		AccountEmail: "db@example.com",
		IsOfficial:   true,
		StatusCode:   http.StatusTooManyRequests,
		ErrorMessage: "rate limited",
	})
	recorder.RecordTerminal(terminalActivityParams{
		ReqID:            "db-byok-ok",
		Request:          req,
		Path:             "/v1/messages",
		Start:            time.Now(),
		DurationMs:       90,
		ModelID:          "claude-sonnet-4-6",
		AccountID:        "acc-db",
		IsOfficial:       false,
		ByokProviderName: "Anthropic",
		DecisionReason:   "byok route",
		StatusCode:       http.StatusOK,
		RequestSucceeded: true,
		Metrics:          &sse.SSEMetrics{InputTokens: 200, OutputTokens: 50, UsageComplete: true},
	})

	deadline := time.After(3 * time.Second)
	for i := 0; i < 3; i++ {
		select {
		case <-recorded:
		case <-deadline:
			t.Fatalf("timed out waiting for activity log persistence (%d/3)", i)
		}
	}

	readMetaFromDB := func(id string) jsonwire.Object {
		t.Helper()
		var raw string
		if err := actStore.DB().QueryRow(`SELECT coalesce(extra_metadata_json, '') FROM activity_logs WHERE id = ?`, id).Scan(&raw); err != nil {
			t.Fatalf("query activity_logs(%s): %v", id, err)
		}
		return parseExtraMetadataObject(t, &raw)
	}

	for _, id := range []string{"db-official-ok", "db-official-fail"} {
		obj := readMetaFromDB(id)
		if obj.FirstString("plan_tier") != model.PlanTierPro || obj.FirstString("quota_family") != "claude" {
			t.Fatalf("%s missing plan_tier/quota_family: %v", id, obj)
		}
		if rem, ok := jsonFloat64(obj, "quota_5h_remaining"); !ok || math.Abs(rem-0.65) > 1e-6 {
			t.Fatalf("%s quota_5h_remaining = (%v, %v), want 0.65", id, rem, ok)
		}
		if ts, ok := jsonInt64(obj, "quota_snapshot_at"); !ok || ts != 1_760_000_555 {
			t.Fatalf("%s quota_snapshot_at = (%v, %v), want 1760000555", id, ts, ok)
		}
	}
	if lvl := readMetaFromDB("db-official-ok").FirstString("reasoning_level"); lvl != model.ReasoningLevelHigh {
		t.Fatalf("db-official-ok reasoning_level = %q, want %q", lvl, model.ReasoningLevelHigh)
	}

	assertNoQuotaSnapshotFields(t, readMetaFromDB("db-byok-ok"))
}
