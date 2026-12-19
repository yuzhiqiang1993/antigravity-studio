package quota

import (
	"context"
	"encoding/json"
	"errors"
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

func TestMain(m *testing.M) {
	network.SetCloudCodeHostVersion("2.34.0")
	pollerBgJitterFn = nil
	os.Exit(m.Run())
}

func TestQuotaTransportMessageCannotTriggerAuthRetry(t *testing.T) {
	registry := network.NewRegistry()
	defer registry.Close()
	cause := errors.New("proxy on port 4010 reports UNAUTHENTICATED in its log")
	registry.GlobalAPIClient().Transport = quotaRoundTripFunc(func(*http.Request) (*http.Response, error) { return nil, cause })
	f := NewFetcher(nil, func(context.Context, string) (string, error) {
		t.Fatal("transport message triggered a token refresh")
		return "", nil
	}, registry, func() string { return "fixture" })
	_, err := f.FetchAccountQuotaContext(t.Context(), model.AccountInfo{ID: "test", Tokens: model.OAuthTokens{AccessToken: "access", RefreshToken: "refresh", ExpiryTimestamp: time.Now().Add(time.Hour).UnixMilli()}})
	if !errors.Is(err, cause) {
		t.Fatalf("lost upstream error: %v", err)
	}
}

func TestQuotaProjectWriteFailureStopsFetch(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	account := model.AccountInfo{ID: "fixture", Profile: model.AccountProfile{Email: "fixture@example.invalid"}, Tokens: model.OAuthTokens{AccessToken: "access", RefreshToken: "refresh"}}
	if err := accounts.SaveAccount(account); err != nil {
		t.Fatal(err)
	}
	if err := accounts.UpdateCloudCodeProjectID(account, "before"); err != nil {
		t.Fatal(err)
	}
	account = *accounts.GetAccountByEmail(account.Profile.Email)
	if err := os.Remove(paths.AccountsFile()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(paths.AccountsFile(), 0700); err != nil {
		t.Fatal(err)
	}
	f := NewFetcher(nil, func(context.Context, string) (string, error) {
		t.Fatal("retried authentication after a storage error")
		return "", nil
	}, nil, func() string { return "fixture" })
	f.SetProjectIDResolvedCallback(accounts.UpdateCloudCodeProjectID)
	calls := 0
	f.clientRegistry.GlobalAPIClient().Transport = quotaRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.Path != "/v1internal:loadCodeAssist" {
			t.Fatalf("continued after write failed: %s", req.URL.Path)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"cloudaicompanionProject":"after"}`))}, nil
	})
	snap, err := NewRefresher(f, accounts, nil).RefreshAccount(t.Context(), account)
	if snap != nil || !errors.Is(err, errProjectWrite) || !strings.Contains(err.Error(), "directory") || calls != 1 {
		t.Fatalf("result = %v, %v, calls=%d", snap, err, calls)
	}
	if p, err := accounts.GetCloudCodeProjectID(account); err != nil || p != "before" {
		t.Fatalf("published failed project: %q, %v", p, err)
	}
	if _, ok := accounts.GetQuotaSnapshot(account.ID); ok {
		t.Fatal("committed quota despite project write failure")
	}
}

func TestFetcherStrictUserAgentMissingProjectAndFreeNoDoubleCall(t *testing.T) {
	t.Run("rejects empty user-agent without spoofing", func(t *testing.T) {
		origProfiles := network.HostBuildProfileSnapshot()
		t.Cleanup(func() {
			network.ResetCloudCodeHostProfilesForTest()
			for k, p := range origProfiles {
				network.AdvanceHostBuildProfile(k, p.Subclient, p.Version, p.BuildCL)
			}
		})
		network.ResetCloudCodeHostProfilesForTest()

		var hit atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			hit.Add(1)
		}))
		defer srv.Close()
		t.Setenv(network.EnvCloudCodeURL, srv.URL)

		fetcher := NewFetcher(nil, nil, nil)
		_, err := fetcher.FetchAccountQuota(model.AccountInfo{
			ID:     "acc-no-ua",
			Tokens: model.OAuthTokens{AccessToken: "tok"},
		})
		if !errors.Is(err, network.ErrCloudCodeUserAgentUnavailable) {
			t.Fatalf("expected ErrCloudCodeUserAgentUnavailable, got %v", err)
		}
		if hit.Load() != 0 {
			t.Fatalf("expected zero upstream requests when UA is unavailable, got %d", hit.Load())
		}
	})

	t.Run("missing project aborts without synthetic fallback, preserves ineligibleTiers, and auto-onboards new consumer", func(t *testing.T) {
		t.Cleanup(network.ResetOnboardPacingForTest(nil, nil))
		var stage2Or3Calls atomic.Int32
		var onboardCalls atomic.Int32
		var seenSummaryProj, seenModelsProj, persistedProj string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			auth := r.Header.Get("Authorization")
			switch r.URL.Path {
			case "/v1internal:loadCodeAssist":
				switch auth {
				case "Bearer tok-missing":
					_, _ = io.WriteString(w, `{"currentTier":{"id":"free-tier"}}`)
				case "Bearer tok-ineligible":
					_, _ = io.WriteString(w, `{"ineligibleTiers":[{"tierId":"free-tier","reasonCode":"UNSUPPORTED_LOCATION","reasonMessage":"region not supported"}]}`)
				case "Bearer tok-new":
					_, _ = io.WriteString(w, `{"allowedTiers":[{"id":"free-tier","isDefault":true}]}`)
				}
			case "/v1internal:onboardUser":
				onboardCalls.Add(1)
				_, _ = io.WriteString(w, `{"done":true,"response":{"cloudaicompanionProject":{"id":"proj-onboarded-quota"}}}`)
			case "/v1internal:retrieveUserQuotaSummary":
				stage2Or3Calls.Add(1)
				seenSummaryProj, _ = body["project"].(string)
				_, _ = io.WriteString(w, `{"groups":[{"displayName":"Gemini","buckets":[{"bucketId":"gemini-5h","remainingFraction":0.85}]}]}`)
			case "/v1internal:fetchAvailableModels":
				stage2Or3Calls.Add(1)
				seenModelsProj, _ = body["project"].(string)
				_, _ = io.WriteString(w, `{"models":{"gemini-2.5-flash":{"displayName":"Gemini Flash"}}}`)
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()
		t.Setenv(network.EnvCloudCodeURL, srv.URL)

		fetcher := NewFetcher(nil, nil, nil)
		fetcher.SetProjectIDResolvedCallback(func(_ model.AccountInfo, pid string) error {
			persistedProj = pid
			return nil
		})

		// 1) 无 project 且无 allowedTiers：明确报错，绝不发阶段 2/3 或编造项目 ID
		if snap, err := fetcher.FetchAccountQuota(model.AccountInfo{
			ID:      "acc-no-proj",
			Profile: model.AccountProfile{Tier: model.TierFree},
			Tokens:  model.OAuthTokens{AccessToken: "tok-missing"},
		}); !errors.Is(err, network.ErrMissingCloudCodeProjectID) || snap != nil {
			t.Fatalf("expected ErrMissingCloudCodeProjectID, got snap=%+v err=%v", snap, err)
		}

		// 2) ineligibleTiers 受限号：阶段 1 直接落盘 IsForbidden 并保留原因，不调用 onboardUser 和阶段 2/3
		ineligSnap, err := fetcher.FetchAccountQuota(model.AccountInfo{
			ID:      "acc-ineligible",
			Profile: model.AccountProfile{Tier: model.TierFree},
			Tokens:  model.OAuthTokens{AccessToken: "tok-ineligible"},
		})
		if err != nil || ineligSnap == nil || !ineligSnap.IsForbidden || ineligSnap.ErrorMessage == nil || !strings.Contains(*ineligSnap.ErrorMessage, "region not supported") {
			t.Fatalf("expected forbidden snapshot with ineligible reason, got snap=%+v err=%v", ineligSnap, err)
		}
		if onboardCalls.Load() != 0 || stage2Or3Calls.Load() != 0 || persistedProj != "" {
			t.Fatalf("expected 0 onboard/stage2-3 calls for missing/ineligible accounts, got onboard=%d stage23=%d persisted=%q", onboardCalls.Load(), stage2Or3Calls.Load(), persistedProj)
		}

		// 3) 未初始化新号（带 allowedTiers）：自动 onboardUser 拿到真实项目 ID 并完成配额抓取
		snap, err := fetcher.FetchAccountQuota(model.AccountInfo{
			ID:      "acc-new-onboard",
			Profile: model.AccountProfile{Tier: model.TierFree},
			Tokens:  model.OAuthTokens{AccessToken: "tok-new"},
		})
		if err != nil || snap == nil || snap.IsForbidden || len(snap.Models) != 1 {
			t.Fatalf("expected successful quota fetch after onboardUser, got snap=%+v err=%v", snap, err)
		}
		if onboardCalls.Load() != 1 || persistedProj != "proj-onboarded-quota" || seenSummaryProj != persistedProj || seenModelsProj != persistedProj {
			t.Fatalf("expected onboarded project across stages: calls=%d persisted=%q summary=%q models=%q", onboardCalls.Load(), persistedProj, seenSummaryProj, seenModelsProj)
		}
	})

	t.Run("known free account does not double-send loadCodeAssist and inference probe uses full envelope", func(t *testing.T) {
		var loadCount atomic.Int32
		var streamEnvelope map[string]any
		var streamQuery string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/v1internal:loadCodeAssist":
				loadCount.Add(1)
				_, _ = io.WriteString(w, `{"currentTier":{"id":"free-tier"},"cloudaicompanionProject":"proj-free-real"}`)
			case "/v1internal:retrieveUserQuotaSummary":
				_, _ = io.WriteString(w, `{"groups":[{"displayName":"Gemini","buckets":[{"bucketId":"gemini-5h","remainingFraction":1}]}]}`)
			case "/v1internal:fetchAvailableModels":
				_, _ = io.WriteString(w, `{"models":{"gemini-2.5-flash":{"displayName":"Gemini Flash"}}}`)
			case "/v1internal:streamGenerateContent":
				streamQuery = r.URL.RawQuery
				body, _ := io.ReadAll(r.Body)
				_ = json.Unmarshal(body, &streamEnvelope)
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, "data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"hi\"}]}}]}}\n\n")
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()
		t.Setenv(network.EnvCloudCodeURL, srv.URL)

		var resolvedID, resolvedProj string
		fetcher := NewFetcher(nil, nil, nil)
		fetcher.SetProjectIDResolvedCallback(func(a model.AccountInfo, projectID string) error {
			resolvedID, resolvedProj = a.ID, projectID
			return nil
		})
		snap, err := fetcher.FetchAccountQuotaContext(WithInferenceProbe(context.Background()), model.AccountInfo{
			ID:      "acc-free",
			Profile: model.AccountProfile{Tier: model.TierFree},
			Tokens:  model.OAuthTokens{AccessToken: "tok"},
		})
		if err != nil || snap == nil {
			t.Fatalf("FetchAccountQuotaContext err=%v snap=%+v", err, snap)
		}
		if loadCount.Load() != 1 {
			t.Fatalf("known Free tier loadCodeAssist calls=%d, want 1", loadCount.Load())
		}
		if resolvedID != "acc-free" || resolvedProj != "proj-free-real" {
			t.Fatalf("resolved callback=(%q,%q), want (acc-free,proj-free-real)", resolvedID, resolvedProj)
		}
		if streamQuery != "alt=sse" {
			t.Fatalf("stream query=%q, want alt=sse", streamQuery)
		}
		for _, k := range []string{"project", "model", "userAgent", "requestType", "requestId", "request"} {
			if _, ok := streamEnvelope[k]; !ok {
				t.Fatalf("stream envelope missing %q: %+v", k, streamEnvelope)
			}
		}
		if streamEnvelope["project"] != "proj-free-real" || streamEnvelope["requestType"] != "agent" {
			t.Fatalf("unexpected envelope metadata: %+v", streamEnvelope)
		}
	})

	t.Run("business error 429 does not replay across fallback cloudcode hosts", func(t *testing.T) {
		var calls atomic.Int32
		oldTransport := http.DefaultTransport
		defer func() {
			t.Setenv(network.EnvCloudCodeURL, "")
			_ = oldTransport
		}()
		t.Setenv(network.EnvCloudCodeURL, "")
		fetcher := NewFetcher(nil, nil, nil)
		fetcher.clientRegistry.GlobalAPIClient().Transport = quotaRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls.Add(1)
			return &http.Response{
				StatusCode: http.StatusTooManyRequests,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"error":"rate limited"}`)),
			}, nil
		})
		_, err := fetcher.FetchAccountQuota(model.AccountInfo{
			ID:     "acc-429",
			Tokens: model.OAuthTokens{AccessToken: "tok"},
		})
		if err == nil {
			t.Fatal("expected 429 error")
		}
		if calls.Load() != 1 {
			t.Fatalf("expected 429 loadCodeAssist to abort immediately without host fallback, got %d calls", calls.Load())
		}
	})

	t.Run("transient fetchAvailableModels failure retries same daily host without switching host", func(t *testing.T) {
		t.Setenv(network.EnvCloudCodeURL, "")
		okResp := func(body string) *http.Response {
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
		}
		var modelCalls atomic.Int32
		fetcher := NewFetcher(nil, nil, nil)
		fetcher.clientRegistry.GlobalAPIClient().Transport = quotaRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host != network.DefaultCloudCodeHost {
				t.Fatalf("unexpected upstream host %q, want %q", r.URL.Host, network.DefaultCloudCodeHost)
			}
			switch r.URL.Path {
			case "/v1internal:loadCodeAssist":
				return okResp(`{"cloudaicompanionProject":"proj-daily","paidTier":{"id":"g1-ultra-tier"}}`), nil
			case "/v1internal:retrieveUserQuotaSummary":
				return okResp(`{"groups":[` + ordinaryGeminiSummary + `]}`), nil
			case "/v1internal:fetchAvailableModels":
				if modelCalls.Add(1) == 1 {
					return nil, io.ErrUnexpectedEOF
				}
				return okResp(`{"models":{"gemini-4-neon-xhigh":{"displayName":"Gemini 4 Neon (XHigh)","quotaInfo":{"remainingFraction":0.8,"resetTimeEpochSeconds":4102444800}},"gemini-3.5-flash-lite":{"displayName":"Gemini 3.5 Flash Lite","quotaInfo":{"remainingFraction":0.8,"resetTimeEpochSeconds":4102444800}}}}`), nil
			default:
				t.Fatalf("unexpected path %q", r.URL.Path)
				return nil, nil
			}
		})
		snap, err := fetcher.FetchAccountQuota(model.AccountInfo{
			ID:     "acc-daily-retry",
			Tokens: model.OAuthTokens{AccessToken: "tok"},
		})
		if err != nil || snap == nil || len(snap.Models) != 2 || modelCalls.Load() != 2 {
			t.Fatalf("expected same-host retry to recover 2 models in 2 attempts, got snap=%+v err=%v calls=%d", snap, err, modelCalls.Load())
		}
	})
}
