package quota

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

func TestFetcherDynamicUserAgentAcrossRequests(t *testing.T) {
	for _, mode := range []string{"quota", "debug"} {
		t.Run(mode, func(t *testing.T) {
			var providerCalls, requests atomic.Int32
			provider := func() string {
				return network.CloudCodeUserAgent(fmt.Sprintf("9.0.%d", providerCalls.Add(1)), "hub")
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := requests.Add(1)
				wantUA := network.CloudCodeUserAgent(fmt.Sprintf("9.0.%d", n), "hub")
				if r.UserAgent() != wantUA {
					t.Errorf("request %d UA = %q, want %q", n, r.UserAgent(), wantUA)
				}
				// Both normal and debug chains must reread UA after a token refresh.
				if n == 1 {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				switch r.URL.Path {
				case "/v1internal:loadCodeAssist":
					_, _ = io.WriteString(w, `{"cloudaicompanionProject":"synthetic-project","paidTier":{"id":"g1-pro-tier"}}`)
				case "/v1internal:retrieveUserQuotaSummary":
					_, _ = io.WriteString(w, `{"groups":[`+ordinaryGeminiSummary+`,`+argonSummary+`]}`)
				case "/v1internal:fetchAvailableModels":
					_, _ = io.WriteString(w, argonModels)
				default:
					http.NotFound(w, r)
				}
			}))
			t.Cleanup(server.Close)
			t.Setenv(network.EnvCloudCodeURL, server.URL)
			f := NewFetcher(nil, func(context.Context, string) (string, error) { return "synthetic-refreshed-token", nil }, network.NewRegistry(), provider)
			if mode == "quota" {
				snapshot, err := f.FetchAccountQuotaContext(context.Background(), debugTestAccount())
				if err != nil || snapshot == nil || snapshot.IsError || len(snapshot.Groups) != 1 || len(snapshot.Models) != 7 {
					t.Fatalf("quota chain = %+v, %v", snapshot, err)
				}
				if snapshot.Groups[0].ID != "gemini" || snapshot.Groups[0].Family != "gemini" {
					t.Fatalf("expected unified gemini group, got %+v", snapshot.Groups[0])
				}
			} else {
				result := f.DebugAccountAPI(context.Background(), debugTestAccount(), "fetchAvailableModels")
				if result.Error != "" || len(result.Attempts) != 3 {
					t.Fatalf("debug chain = %+v", result)
				}
			}
			wantCalls := int32(4)
			if mode == "debug" {
				wantCalls = 3
			}
			if requests.Load() != wantCalls || providerCalls.Load() != wantCalls {
				t.Fatalf("request/provider counts = %d/%d, want %d", requests.Load(), providerCalls.Load(), wantCalls)
			}
		})
	}
}

func TestQuotaPostUserAgentFallbackAndDirectDebug(t *testing.T) {
	for _, provider := range []func() string{nil, func() string { return "  " }, func() string { return "synthetic-native-ua" }} {
		wantUA := fixtureUserAgent()
		if provider != nil && provider() == "synthetic-native-ua" {
			wantUA = "synthetic-native-ua"
		}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.UserAgent() != wantUA || r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("headers = %v, want UA %q", r.Header, wantUA)
			}
			_, _ = io.WriteString(w, `{}`)
		}))
		clients := network.NewRegistry()
		t.Cleanup(clients.Close)
		clients.Hosts().AdvanceCloudCodeHostBuild("2.34.0", "")
		f := NewFetcher(nil, nil, clients, provider)
		if _, status, err := f.postJSON(context.Background(), server.Client(), server.URL, "synthetic-token", `{}`); err != nil || status != http.StatusOK {
			t.Fatalf("postJSON = %d, %v", status, err)
		}
		attempt := debugPostJSON(context.Background(), server.Client(), server.URL, "loadCodeAssist", "synthetic-token", `{}`, provider, clients.Hosts().UserAgent)
		if attempt.Error != "" || attempt.StatusCode != http.StatusOK {
			t.Fatalf("direct debugPostJSON = %+v", attempt)
		}
		if provider == nil {
			attempt = debugPostJSON(context.Background(), server.Client(), server.URL, "loadCodeAssist", "synthetic-token", `{}`)
			if attempt.Error == "" {
				t.Fatalf("missing UA was accepted = %+v", attempt)
			}
		}
		server.Close()
	}
}

func TestDebugPostJSONDynamicUserAgent(t *testing.T) {
	version := "9.1.0"
	provider := func() string { return network.CloudCodeUserAgent(version, "hub") }
	client := &http.Client{Transport: quotaRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.UserAgent() != network.CloudCodeUserAgent(version, "hub") {
			t.Errorf("direct debug UA = %q", r.UserAgent())
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(http.NoBody)}, nil
	})}
	for _, next := range []string{"9.1.0", "9.2.0"} {
		version = next
		if attempt := debugPostJSON(context.Background(), client, "https://synthetic.invalid", "loadCodeAssist", "synthetic-token", `{}`, provider); attempt.Error != "" {
			t.Fatal(attempt.Error)
		}
	}
}
