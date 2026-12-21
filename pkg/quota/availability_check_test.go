package quota

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

type probeTestBroadcaster struct {
	quotaEvents  []model.QuotaUpdateEvent
	statusEvents int
}

func (b *probeTestBroadcaster) EmitQuotaUpdated(event model.QuotaUpdateEvent) {
	b.quotaEvents = append(b.quotaEvents, event)
}

func (b *probeTestBroadcaster) EmitAccountStatusChanged() {
	b.statusEvents++
}

func probeTestUserAgent() string {
	return "antigravity/1.15.8 darwin/arm64"
}

func seedHealthyUltraAccount(t *testing.T, accStore *store.AccountStore, id, email string) model.AccountInfo {
	t.Helper()
	planName := "Google AI Ultra"
	acc := model.AccountInfo{
		ID:                 id,
		Status:             model.AccountStatusActive,
		CloudCodeProjectID: "proj-" + id,
		Profile:            model.AccountProfile{Email: email, Tier: model.TierUltra, PlanName: &planName},
		Tokens:             model.OAuthTokens{AccessToken: "tok-" + id, RefreshToken: "rt-" + id, ExpiryTimestamp: time.Now().Add(time.Hour).UnixMilli()},
	}
	if err := accStore.SaveAccount(acc); err != nil {
		t.Fatalf("save account: %v", err)
	}
	if stored, err := accStore.GetAccount(context.Background(), id); err == nil && stored != nil {
		acc = *stored
		if err := accStore.UpdateCloudCodeProjectID(acc, "proj-"+id); err != nil {
			t.Fatalf("update project id: %v", err)
		}
		acc.CloudCodeProjectID = "proj-" + id
	}
	snap := model.AccountQuotaSnapshot{
		AccountID:               id,
		Email:                   email,
		FetchedAt:               time.Now().UnixMilli(),
		Tier:                    model.TierUltra,
		IsPro:                   true,
		PaidTierID:              "g1-ultra-tier",
		PaidTierName:            "Google AI Ultra",
		HasAdvancedModelsCohort: true,
		Groups:                  []model.QuotaGroup{{ID: "gemini", Family: "gemini", Buckets: []model.ModelQuotaInfo{{ID: "gemini-5h", Window: "5h", RemainingFraction: 0.9, Percentage: 90}}}},
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-2.5-flash", DisplayName: "Gemini 2.5 Flash", RemainingFraction: 0.9, Percentage: 90},
			{ID: "gemini-4-neon-high", DisplayName: "Gemini 4 Neon (High)", RemainingFraction: 0.9, Percentage: 90},
			{ID: "claude-opus-5-5-high", DisplayName: "Claude Opus 5.5 (High)", RemainingFraction: 1, Percentage: 100},
		},
	}
	if err := accStore.SaveQuotaSnapshot(id, snap); err != nil {
		t.Fatalf("save snapshot: %v", err)
	}
	return acc
}

func TestCheckAccountAvailabilityFastPathSuspended(t *testing.T) {
	var controlCalls, streamCalls atomic.Int32
	tosBody := `{"error":{"code":403,"message":"This service has been disabled in this account for violation of Terms of Service.","status":"PERMISSION_DENIED","details":[{"reason":"TOS_VIOLATION"}]}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1internal:streamGenerateContent" {
			streamCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, tosBody)
			return
		}
		controlCalls.Add(1)
		http.Error(w, "unexpected control plane call: "+r.URL.Path, http.StatusInternalServerError)
	}))
	defer server.Close()
	t.Setenv(network.EnvCloudCodeURL, server.URL)

	accStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	acc := seedHealthyUltraAccount(t, accStore, "acc-dark-ban", "darkban@example.com")
	broadcaster := &probeTestBroadcaster{}
	refresher := NewRefresher(NewFetcher(nil, nil, network.NewRegistry(), probeTestUserAgent), accStore, broadcaster)

	res, err := refresher.CheckAccountAvailability(context.Background(), acc)
	if err != nil {
		t.Fatalf("CheckAccountAvailability: %v", err)
	}
	if res.Status != model.AvailabilityProbeSuspended {
		t.Fatalf("status = %q, want %q (res=%+v)", res.Status, model.AvailabilityProbeSuspended, res)
	}
	if controlCalls.Load() != 0 || streamCalls.Load() != 1 {
		t.Fatalf("expected 0 control plane calls and 1 stream call, got control=%d stream=%d", controlCalls.Load(), streamCalls.Load())
	}
	gotAcc, err := accStore.GetAccount(context.Background(), acc.ID)
	if err != nil || gotAcc.Status != model.AccountStatusError || !gotAcc.IsSuspended() {
		t.Fatalf("account should be marked ERROR & suspended, got %+v err=%v", gotAcc, err)
	}
	gotSnap, ok := accStore.GetQuotaSnapshot(acc.ID)
	if !ok || !gotSnap.IsForbidden || !gotSnap.HasAdvancedModelsCohort || gotSnap.Tier != model.TierUltra || len(gotSnap.Models) != 0 {
		t.Fatalf("snapshot should be closed as forbidden while keeping tier/cohort, got ok=%v snap=%+v", ok, gotSnap)
	}
	if len(broadcaster.quotaEvents) != 1 || broadcaster.statusEvents != 1 {
		t.Fatalf("expected 1 quota event and 1 status event, got quota=%d status=%d", len(broadcaster.quotaEvents), broadcaster.statusEvents)
	}
}

func TestCheckAccountAvailabilityFastPathAvailableAndInconclusive(t *testing.T) {
	var mode atomic.Int32 // 0 = 200 OK, 1 = 429 TooManyRequests
	var controlCalls, streamCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1internal:streamGenerateContent" {
			controlCalls.Add(1)
			http.Error(w, "unexpected control plane call", http.StatusInternalServerError)
			return
		}
		streamCalls.Add(1)
		if mode.Load() == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":{"code":429,"message":"rate limited"}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"response\":{\"candidates\":[{\"finishReason\":\"STOP\",\"content\":{\"parts\":[{\"text\":\"ok\"}]}}]}}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	t.Setenv(network.EnvCloudCodeURL, server.URL)

	accStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	acc := seedHealthyUltraAccount(t, accStore, "acc-ok", "ok@example.com")
	refresher := NewRefresher(NewFetcher(nil, nil, network.NewRegistry(), probeTestUserAgent), accStore, &probeTestBroadcaster{})

	res, err := refresher.CheckAccountAvailability(context.Background(), acc)
	if err != nil || res.Status != model.AvailabilityProbeAvailable {
		t.Fatalf("expected available, got res=%+v err=%v", res, err)
	}
	if controlCalls.Load() != 0 || streamCalls.Load() != 1 {
		t.Fatalf("expected 0 control calls and 1 stream call, got control=%d stream=%d", controlCalls.Load(), streamCalls.Load())
	}

	mode.Store(1)
	res2, err := refresher.CheckAccountAvailability(context.Background(), acc)
	if err != nil || res2.Status != model.AvailabilityProbeInconclusive {
		t.Fatalf("expected inconclusive on 429, got res=%+v err=%v", res2, err)
	}
	gotAcc, _ := accStore.GetAccount(context.Background(), acc.ID)
	gotSnap, ok := accStore.GetQuotaSnapshot(acc.ID)
	if gotAcc.Status != model.AccountStatusActive || !ok || gotSnap.IsForbidden || len(gotSnap.Models) == 0 {
		t.Fatalf("429 must keep ACTIVE and original quota snapshot, got acc=%+v snap=%+v", gotAcc, gotSnap)
	}
}

func TestAvailabilityProbeErrorClassification(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		body string
		want model.AvailabilityProbeStatus
	}{
		{"stream suspension", 200, "event: error\r\ndata: " + `{"error":{"code":403,"details":[{"reason":"TOS_VIOLATION"}]}}` + "\r\n\r\n", model.AvailabilityProbeSuspended},
		{"nested verification", 200, "data: " + `{"response":{"error":{"code":403,"details":[{"reason":"VALIDATION_REQUIRED"}]}}}` + "\n\n", model.AvailabilityProbeVerificationRequired},
		{"incomplete event", 200, "data: " + `{"error":{"code":403,"message":"TOS_VIOLATION"}}` + "\n", model.AvailabilityProbeInconclusive},
		{"model only", 403, `{"error":{"code":403,"status":"PERMISSION_DENIED","message":"You do not have access to this model"}}`, model.AvailabilityProbeInconclusive},
		{"generated text", 200, "data: " + `{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"TOS_VIOLATION"}]}}]}` + "\n\n", model.AvailabilityProbeAvailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			accounts, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
			if err != nil {
				t.Fatal(err)
			}
			acc := seedHealthyUltraAccount(t, accounts, "probe", "probe@example.com")
			fetcher := NewFetcher(nil, nil, network.NewRegistry(), probeTestUserAgent)
			fetcher.clientRegistry.GlobalAPIClient().Transport = quotaRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.code, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})
			ref := NewRefresher(fetcher, accounts, nil)
			result, err := ref.CheckAccountAvailability(t.Context(), acc)
			if err != nil || result.Status != tc.want {
				t.Fatalf("探测结果 %v, %v，期望 %s", result, err, tc.want)
			}
			snap, _ := accounts.GetQuotaSnapshot(acc.ID)
			stored, _ := accounts.GetAccount(t.Context(), acc.ID)
			if stored.IsSuspended() != (tc.want == model.AvailabilityProbeSuspended) || snap.IsForbidden != (tc.want == model.AvailabilityProbeSuspended || tc.want == model.AvailabilityProbeVerificationRequired) {
				t.Fatalf("探测和持久化状态不一致，status=%s forbidden=%t", stored.Status, snap.IsForbidden)
			}
		})
	}
}

func TestAvailabilityProbeExcludesConcurrentRefresh(t *testing.T) {
	accounts, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	acc := seedHealthyUltraAccount(t, accounts, "probe", "probe@example.com")
	fetcher := NewFetcher(nil, nil, network.NewRegistry(), probeTestUserAgent)
	ref := NewRefresher(fetcher, accounts, nil)
	ctx := t.Context()
	fetcher.clientRegistry.GlobalAPIClient().Transport = quotaRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != "/v1internal:streamGenerateContent" {
			t.Fatal("独立检测还未完成，同号后台刷新就开始了")
		}
		if snap, err := ref.RefreshAccountIfDue(ctx, acc, time.Nanosecond); snap != nil || err != nil {
			t.Fatalf("同号后台刷新应跳过，结果 %v, %v", snap, err)
		}
		return &http.Response{StatusCode: http.StatusForbidden, Body: io.NopCloser(strings.NewReader(`{"error":{"code":403,"message":"TOS_VIOLATION"}}`))}, nil
	})
	result, err := ref.CheckAccountAvailability(ctx, acc)
	if err != nil || result.Status != model.AvailabilityProbeSuspended || ref.RefreshState(acc.ID, time.Minute, time.Now()).IsRefreshing {
		t.Fatalf("检测未正确结束，结果 %v，错误 %v", result, err)
	}
}

func TestAvailabilitySuspensionReasonSurvivesPlainRefresh(t *testing.T) {
	accounts, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	acc := model.AccountInfo{ID: "reason", Profile: model.AccountProfile{Email: "reason@example.com"}, Tokens: model.OAuthTokens{AccessToken: "test"}}
	if err := accounts.SaveAccount(acc); err != nil {
		t.Fatal(err)
	}
	fetcher := NewFetcher(nil, nil, network.NewRegistry(), probeTestUserAgent)
	first := true
	fetcher.clientRegistry.GlobalAPIClient().Transport = quotaRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		body := `{}`
		switch req.URL.Path {
		case "/v1internal:loadCodeAssist":
			body = `{"cloudaicompanionProject":"project"}`
			if first {
				first = false
				body = `{"ineligibleTiers":[{"reasonCode":"TOS_VIOLATION","reasonMessage":"服务已停用"}]}`
			}
		case "/v1internal:fetchAvailableModels":
			body = `{"models":{"gemini-flash":{}}}`
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	ref := NewRefresher(fetcher, accounts, nil)
	res, err := ref.CheckAccountAvailability(t.Context(), acc)
	if err != nil || res.Status != model.AvailabilityProbeSuspended {
		t.Fatalf("未识别封禁原因码 %v %v", res, err)
	}
	snap, err := ref.RefreshAccount(t.Context(), acc)
	stored, _ := accounts.GetAccount(t.Context(), acc.ID)
	if err != nil || !stored.IsSuspended() || !IsConfirmedSuspensionSnapshot(snap) || len(snap.Models) != 0 {
		t.Fatalf("普通刷新丢失了已确认的封禁，status=%s err=%v", stored.Status, err)
	}
}

func TestCheckAccountAvailabilityFastPathValidationRequired(t *testing.T) {
	valBody := `{"error":{"code":403,"message":"Verify your account to continue.","status":"PERMISSION_DENIED","details":[{"reason":"VALIDATION_REQUIRED","metadata":{"validation_url":"https://accounts.google.com/v3/signin/continue?plt=xyz"}}]}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, valBody)
	}))
	defer server.Close()
	t.Setenv(network.EnvCloudCodeURL, server.URL)

	accStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	acc := seedHealthyUltraAccount(t, accStore, "acc-val", "val@example.com")
	broadcaster := &probeTestBroadcaster{}
	refresher := NewRefresher(NewFetcher(nil, nil, network.NewRegistry(), probeTestUserAgent), accStore, broadcaster)

	res, err := refresher.CheckAccountAvailability(context.Background(), acc)
	if err != nil || res.Status != model.AvailabilityProbeVerificationRequired {
		t.Fatalf("expected verification_required, got res=%+v err=%v", res, err)
	}
	gotSnap, ok := accStore.GetQuotaSnapshot(acc.ID)
	if !ok || !gotSnap.IsForbidden || gotSnap.IneligibleReason != "VALIDATION_REQUIRED" || gotSnap.ValidationURL == "" {
		t.Fatalf("expected verification 403 snapshot saved, got ok=%v snap=%+v", ok, gotSnap)
	}
	gotAcc, _ := accStore.GetAccount(context.Background(), acc.ID)
	if gotAcc.IsSuspended() {
		t.Fatalf("VALIDATION_REQUIRED must not mark account ToS suspended, got %+v", gotAcc)
	}
}

func TestCheckAccountAvailabilitySuspendedAccountRecovery(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			_, _ = io.WriteString(w, `{"cloudaicompanionProject":"proj-rec"}`)
		case "/v1internal:retrieveUserQuotaSummary":
			_, _ = io.WriteString(w, `{"groups":[{"displayName":"Gemini","buckets":[{"bucketId":"gemini-5h","remainingFraction":1,"resetTime":"2030-01-02T03:04:05Z"}]}]}`)
		case "/v1internal:fetchAvailableModels":
			_, _ = io.WriteString(w, `{"models":{"gemini-2.5-flash":{"quotaInfo":{"remainingFraction":1}}}}`)
		case "/v1internal:streamGenerateContent":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: {\"response\":{\"candidates\":[{\"finishReason\":\"STOP\",\"content\":{\"parts\":[{\"text\":\"ok\"}]}}]}}\n\n")
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv(network.EnvCloudCodeURL, server.URL)

	paths := store.NewAppDataPaths(t.TempDir())
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	tosMsg := "TOS_VIOLATION: suspended"
	acc := model.AccountInfo{
		ID:               "acc-rec",
		Status:           model.AccountStatusError,
		LastErrorMessage: &tosMsg,
		Profile:          model.AccountProfile{Email: "rec@example.com"},
		Tokens:           model.OAuthTokens{AccessToken: "tok-rec"},
	}
	if err := accStore.SaveAccount(acc); err != nil {
		t.Fatal(err)
	}
	refresher := NewRefresher(NewFetcher(nil, nil, network.NewRegistry(), probeTestUserAgent), accStore, &probeTestBroadcaster{})

	res, err := refresher.CheckAccountAvailability(context.Background(), acc)
	if err != nil {
		t.Fatalf("CheckAccountAvailability: %v", err)
	}
	if res.Status != model.AvailabilityProbeAvailable || !res.RestoredFromSuspension {
		t.Fatalf("expected available with RestoredFromSuspension=true, got %+v", res)
	}
	gotAcc, _ := accStore.GetAccount(context.Background(), acc.ID)
	if gotAcc.Status != model.AccountStatusActive || gotAcc.LastErrorMessage != nil {
		t.Fatalf("expected recovered ACTIVE account, got %+v", gotAcc)
	}
	for _, status := range []model.AccountStatus{model.AccountStatusExpired, model.AccountStatusActive} {
		t.Run(status, func(t *testing.T) {
			// 401 会保留之前的封禁原因，重新登录也可能只留下封禁快照。
			var reason *string
			if status == model.AccountStatusExpired {
				reason = &tosMsg
			}
			if err := accStore.MarkAccountStatus(acc.ID, status, reason); err != nil {
				t.Fatal(err)
			}
			if err := accStore.SaveQuotaSnapshot(acc.ID, model.AccountQuotaSnapshot{AccountID: acc.ID, IsForbidden: true, ErrorMessage: &tosMsg}); err != nil {
				t.Fatal(err)
			}
			res, err := refresher.CheckAccountAvailability(t.Context(), acc)
			got, _ := accStore.GetAccount(t.Context(), acc.ID)
			if err != nil || res.Status != model.AvailabilityProbeAvailable || !res.RestoredFromSuspension || got.Status != model.AccountStatusActive || got.LastErrorMessage != nil {
				t.Fatalf("复核成功后仍残留旧状态或未报告恢复，结果 %v，账号 %s，错误 %v", res, got.Status, err)
			}
		})
	}
	t.Run("write failure", func(t *testing.T) {
		if err := accStore.MarkAccountStatus(acc.ID, model.AccountStatusError, &tosMsg); err != nil {
			t.Fatal(err)
		}
		path := paths.AccountsFile()
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		res, err := refresher.CheckAccountAvailability(t.Context(), acc)
		if err == nil && res.Status == model.AvailabilityProbeAvailable {
			t.Fatal("账号落盘失败仍报告已可用")
		}
	})
}

func TestRefreshWithProbeStage4ValidationRequired(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			_, _ = io.WriteString(w, `{"cloudaicompanionProject":"proj-stage4"}`)
		case "/v1internal:retrieveUserQuotaSummary":
			_, _ = io.WriteString(w, `{"groups":[{"displayName":"Gemini","buckets":[{"bucketId":"gemini-5h","remainingFraction":1,"resetTime":"2030-01-02T03:04:05Z"}]}]}`)
		case "/v1internal:fetchAvailableModels":
			_, _ = io.WriteString(w, `{"models":{"gemini-2.5-flash":{"quotaInfo":{"remainingFraction":1}}}}`)
		case "/v1internal:streamGenerateContent":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"error":{"code":403,"message":"Verify your account to continue.","status":"PERMISSION_DENIED","details":[{"reason":"VALIDATION_REQUIRED","metadata":{"validation_url":"https://accounts.google.com/v3/signin/continue?plt=abc"}}]}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv(network.EnvCloudCodeURL, server.URL)

	accStore, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	acc := model.AccountInfo{
		ID:      "acc-stage4",
		Status:  model.AccountStatusActive,
		Profile: model.AccountProfile{Email: "stage4@example.com"},
		Tokens:  model.OAuthTokens{AccessToken: "tok-stage4"},
	}
	if err := accStore.SaveAccount(acc); err != nil {
		t.Fatal(err)
	}
	refresher := NewRefresher(NewFetcher(nil, nil, network.NewRegistry(), probeTestUserAgent), accStore, nil)
	snap, outcome, _, err := refresher.RefreshAccountSinceWithProbe(WithInferenceProbe(context.Background()), acc, time.Now())
	if err != nil {
		t.Fatalf("RefreshAccountSinceWithProbe: %v", err)
	}
	if snap == nil || !snap.IsForbidden || outcome.Status != model.AvailabilityProbeVerificationRequired {
		t.Fatalf("expected forbidden snapshot with verification_required outcome, got snap=%+v outcome=%+v", snap, outcome)
	}
	if !strings.Contains(snap.ValidationURL, "accounts.google.com") {
		t.Fatalf("expected validation URL preserved on snapshot, got %q", snap.ValidationURL)
	}
}
