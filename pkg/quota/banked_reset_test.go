package quota

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestParseQuotaSummaryResponseExtractsBankedResetsAndAvailabilities(t *testing.T) {
	body := `{
		"quotaSummary": {
			"groups": [
				{
					"groupId": "g-claude",
					"displayName": "Claude",
					"buckets": [
						{"id": "b1", "window": "five_hour", "remainingFraction": 0.4, "resetTime": "2026-12-05T10:00:00Z"}
					]
				}
			],
			"banked_resets": [
				{
					"reset_id": "voucher-1",
					"display_label": "Weekly Bonus Reset",
					"expire_time": "2026-12-10T00:00:00Z",
					"claimable": false,
					"ineligible_reason": "QUOTA_SUMMARY_BANKED_RESET_INELIGIBLE_REASON_USAGE_BELOW_THRESHOLD",
					"remaining_count": 2,
					"bucket_ids": ["b1", "b1", " b2 "]
				},
				{
					"resetId": "",
					"remainingCount": 1
				}
			],
			"model_availabilities": [
				{"modelId": "claude-sonnet-4-6", "state": "MODEL_AVAILABILITY_STATE_CONGESTED"},
				{"model": "gemini-3-flash", "availability": "HIGH_TRAFFIC"},
				{"model": "unknown-model", "state": "SOMETHING_ELSE"}
			]
		}
	}`

	parsed := parseQuotaSummaryResponse(body)
	if len(parsed.Groups) != 1 {
		t.Fatalf("expected 1 group, got %d", len(parsed.Groups))
	}
	if len(parsed.BankedResets) != 1 {
		t.Fatalf("expected 1 valid banked reset, got %d", len(parsed.BankedResets))
	}
	reset := parsed.BankedResets[0]
	if reset.ResetID != "voucher-1" || reset.DisplayLabel != "Weekly Bonus Reset" || reset.RemainingCount != 2 || reset.Claimable {
		t.Fatalf("unexpected banked reset parsed: %+v", reset)
	}
	if reset.IneligibleReason != "USAGE_BELOW_THRESHOLD" {
		t.Fatalf("expected normalized ineligible reason USAGE_BELOW_THRESHOLD, got %q", reset.IneligibleReason)
	}
	if len(reset.BucketIDs) != 2 || reset.BucketIDs[0] != "b1" || reset.BucketIDs[1] != "b2" {
		t.Fatalf("expected deduplicated trimmed bucketIds [b1 b2], got %v", reset.BucketIDs)
	}
	if parsed.ModelAvailabilities["claude-sonnet-4-6"] != model.ModelAvailabilityCongested {
		t.Fatalf("expected CONGESTED for claude-sonnet-4-6, got %q", parsed.ModelAvailabilities["claude-sonnet-4-6"])
	}
	if parsed.ModelAvailabilities["gemini-3-flash"] != model.ModelAvailabilityHighTraffic {
		t.Fatalf("expected HIGH_TRAFFIC for gemini-3-flash, got %q", parsed.ModelAvailabilities["gemini-3-flash"])
	}
	if _, exists := parsed.ModelAvailabilities["unknown-model"]; exists {
		t.Fatalf("unexpected unknown availability parsed")
	}
}

func TestQuotaSummaryWrapperCompatibility(t *testing.T) {
	const summary = `{
		"buckets":[{"family":"gemini","window":"weekly","remainingFraction":0.6}],
		"bankedResets":[{"resetId":"voucher-1"}]
	}`
	wrapped := `{"response":{"quota_summary":` + summary + `}}`

	// 刷新只对附属数据识别 quota_summary，核销则把它当作显式汇总。
	parsed := parseQuotaSummaryResponse(wrapped)
	if len(parsed.Groups) != 0 || len(parsed.BankedResets) != 1 {
		t.Fatalf("unexpected refresh summary: %+v", parsed)
	}
	claimed := parseClaimBankedResetOutcome(wrapped)
	if !claimed.HasSummary || len(claimed.Groups) != 1 || len(claimed.BankedResets) != 1 {
		t.Fatalf("unexpected claim summary: %+v", claimed)
	}
	if parseClaimBankedResetOutcome(summary).HasSummary {
		t.Fatal("claim without an explicit summary wrapper must not report one")
	}

	if invalid, empty := parseQuotaSummaryResponse(`{`), parseQuotaSummaryResponse(`null`); invalid.Groups != nil || empty.Groups == nil || len(empty.Groups) != 0 {
		t.Fatalf("malformed and null summaries must remain distinguishable: %+v, %+v", invalid, empty)
	}
}

func TestClaimBankedQuotaResetReusesRequestIdAcross401Retry(t *testing.T) {
	var mu sync.Mutex
	var authHeaders []string
	var requestIDs []string
	var paths []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var payload map[string]string
		_ = json.Unmarshal(raw, &payload)

		mu.Lock()
		paths = append(paths, r.URL.Path)
		authHeaders = append(authHeaders, r.Header.Get("Authorization"))
		requestIDs = append(requestIDs, payload["requestId"])
		attempt := len(paths)
		mu.Unlock()

		if attempt == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"quotaSummary": {
				"bankedResets": [
					{"resetId": "r-1", "claimable": false, "remainingCount": 0}
				],
				"modelAvailabilities": {
					"claude-sonnet-4-6": "OPERATIONAL"
				}
			}
		}`))
	}))
	defer srv.Close()
	t.Setenv(network.EnvCloudCodeURL, srv.URL)

	refreshed := false
	fetcher := NewFetcher(nil, func(_ context.Context, refreshToken string) (string, error) {
		if refreshToken != "rt-1" {
			t.Fatalf("unexpected refresh token %q", refreshToken)
		}
		refreshed = true
		return "fresh-token", nil
	}, network.NewRegistry(), fixtureUserAgent)

	account := model.AccountInfo{
		ID:                 "acc-1",
		CloudCodeProjectID: "proj-1",
		Tokens: model.OAuthTokens{
			AccessToken:     "stale-token",
			RefreshToken:    "rt-1",
			ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
		},
	}

	outcome, err := fetcher.ClaimBankedQuotaResetContext(context.Background(), account, "r-1", "")
	if err != nil {
		t.Fatalf("ClaimBankedQuotaResetContext failed: %v", err)
	}
	if !refreshed {
		t.Fatal("expected token refresh after 401")
	}
	if len(paths) != 2 || paths[0] != "/v1internal:claimBankedQuotaReset" || paths[1] != "/v1internal:claimBankedQuotaReset" {
		t.Fatalf("unexpected paths: %v", paths)
	}
	if authHeaders[0] != "Bearer stale-token" || authHeaders[1] != "Bearer fresh-token" {
		t.Fatalf("unexpected auth headers: %v", authHeaders)
	}
	if requestIDs[0] == "" || requestIDs[0] != requestIDs[1] {
		t.Fatalf("expected identical non-empty requestId across retry, got %v", requestIDs)
	}
	if !outcome.HasSummary || len(outcome.BankedResets) != 1 || outcome.ModelAvailabilities["claude-sonnet-4-6"] != model.ModelAvailabilityOperational {
		t.Fatalf("unexpected outcome: %+v", outcome)
	}
}

func TestRefresherClaimBankedQuotaResetUpdatesSnapshotAndRejectsConcurrentClaim(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1internal:claimBankedQuotaReset" {
			select {
			case <-started:
			default:
				close(started)
			}
			<-release
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"quotaSummary": {
					"bankedResets": [
						{"resetId": "r-1", "claimable": false, "remainingCount": 1}
					],
					"modelAvailabilities": {
						"gemini-3-pro": "HIGH_TRAFFIC"
					}
				}
			}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	t.Setenv(network.EnvCloudCodeURL, srv.URL)

	accountStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("new account store: %v", err)
	}
	account := model.AccountInfo{
		ID:                 "acc-claim",
		CloudCodeProjectID: "proj-claim",
		Profile:            model.AccountProfile{Email: "claim@example.com"},
		Tokens: model.OAuthTokens{
			AccessToken:     "tok",
			RefreshToken:    "rt",
			ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
		},
	}
	initial := model.AccountQuotaSnapshot{
		AccountID: "acc-claim",
		Email:     "claim@example.com",
		Tier:      model.TierPro,
		Models:    []model.ModelQuotaInfo{{ID: "gemini-3-pro", Percentage: 40}},
		BankedResets: []model.BankedQuotaReset{
			{ResetID: "r-1", Claimable: true, RemainingCount: 2, BucketIDs: []string{"b1"}},
		},
	}
	if err := accountStore.SaveQuotaSnapshot("acc-claim", initial); err != nil {
		t.Fatalf("save initial snapshot: %v", err)
	}

	fetcher := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent)
	refresher := NewRefresher(fetcher, accountStore, nil)

	type claimRes struct {
		snap      *model.AccountQuotaSnapshot
		needsEmit bool
		err       error
	}
	firstDone := make(chan claimRes, 1)
	go func() {
		snap, needsEmit, claimErr := refresher.ClaimBankedQuotaReset(context.Background(), account, "r-1", "fixed-req")
		firstDone <- claimRes{snap: snap, needsEmit: needsEmit, err: claimErr}
	}()

	<-started
	if _, _, concurrentErr := refresher.ClaimBankedQuotaReset(context.Background(), account, "r-1", "other-req"); concurrentErr == nil {
		t.Fatal("expected concurrent claim on same account to be rejected")
	}
	close(release)

	res := <-firstDone
	if res.err != nil || !res.needsEmit || res.snap == nil {
		t.Fatalf("expected successful first claim with needsEmit=true, got %+v", res)
	}
	if len(res.snap.Models) != 1 || res.snap.Tier != model.TierPro {
		t.Fatalf("expected existing models & tier metadata preserved, got %+v", res.snap)
	}

	// 验证核销返回的快照与仓储内部持久化快照之间互相深拷贝隔离
	res.snap.BankedResets[0].RemainingCount = 99
	res.snap.ModelAvailabilities["gemini-3-pro"] = "MUTATED"

	storedAgain, ok := accountStore.GetQuotaSnapshot("acc-claim")
	if !ok {
		t.Fatal("expected snapshot in store")
	}
	if storedAgain.BankedResets[0].RemainingCount != 1 {
		t.Fatalf("expected deep-cloned BankedResets isolation, got %d", storedAgain.BankedResets[0].RemainingCount)
	}
	if storedAgain.ModelAvailabilities["gemini-3-pro"] != model.ModelAvailabilityHighTraffic {
		t.Fatalf("expected deep-cloned ModelAvailabilities isolation, got %q", storedAgain.ModelAvailabilities["gemini-3-pro"])
	}
}
