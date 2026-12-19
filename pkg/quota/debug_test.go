package quota

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

func debugTestAccount() model.AccountInfo {
	idToken := "known-id-token-secret"
	return model.AccountInfo{ID: "target-account", Tokens: model.OAuthTokens{
		AccessToken: "known-access-token-secret", RefreshToken: "known-refresh-token-secret", IDToken: &idToken,
	}}
}

func debugTestServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	t.Setenv(network.EnvCloudCodeURL, server.URL)
	return server
}

func TestAccountDebugResponses(t *testing.T) {
	for _, tt := range []struct {
		name      string
		status    int
		body      string
		wantError bool
	}{
		{"json", 200, "{\n  \"currentTier\": {\"id\": \"ultra-tier\"}\n}", false},
		{"forbidden", 403, "{\n  \"error\": \"permission denied\"\n}", true},
		{"nonJSON", 200, "<html>upstream response</html>", false},
		{"nonJSONFailure", 502, "<html>bad gateway</html>", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := debugTestServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/v1internal:loadCodeAssist" {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				if r.Header.Get("Authorization") != "Bearer "+debugTestAccount().Tokens.AccessToken {
					t.Error("wrong account token")
				}
				if r.UserAgent() != fixtureUserAgent() || r.Header.Get("Content-Type") != "application/json" {
					t.Error("missing upstream headers")
				}
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			})
			got := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent).DebugAccountAPI(context.Background(), debugTestAccount(), "loadCodeAssist")
			if (got.Error != "") != tt.wantError || len(got.Attempts) != 1 {
				t.Fatalf("unexpected result: %+v", got)
			}
			a := got.Attempts[0]
			if a.StatusCode != tt.status || a.Body != tt.body || a.Truncated || a.URL != server.URL+"/v1internal:loadCodeAssist" || a.DurationMs < 0 {
				t.Fatalf("unexpected attempt: %+v", a)
			}
			if a.RequestBody != `{"metadata":{"ideType":"ANTIGRAVITY"}}` {
				t.Fatalf("request body: %s", a.RequestBody)
			}
		})
	}
}

func TestAccountDebugProject(t *testing.T) {
	for _, endpoint := range []string{"retrieveUserQuotaSummary", "fetchAvailableModels"} {
		for _, project := range []string{`"real-project"`, `{"id":"real-project"}`} {
			t.Run(endpoint+project, func(t *testing.T) {
				var calls atomic.Int32
				debugTestServer(t, func(w http.ResponseWriter, r *http.Request) {
					calls.Add(1)
					if r.URL.Path == "/v1internal:loadCodeAssist" {
						_, _ = fmt.Fprintf(w, `{"cloudaicompanionProject":%s}`, project)
						return
					}
					if r.URL.Path != "/v1internal:"+endpoint {
						t.Errorf("unexpected target: %s", r.URL.Path)
					}
					var body map[string]string
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["project"] != "real-project" {
						t.Errorf("project body = %v, %v", body, err)
					}
					_, _ = io.WriteString(w, `{"models":{}}`)
				})
				got := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent).DebugAccountAPI(context.Background(), debugTestAccount(), endpoint)
				if got.Error != "" || len(got.Attempts) != 2 || calls.Load() != 2 {
					t.Fatalf("unexpected result: %+v", got)
				}
				if got.Attempts[0].Endpoint != "loadCodeAssist" || got.Attempts[1].Endpoint != endpoint {
					t.Fatalf("attempt order: %+v", got.Attempts)
				}
			})
		}
	}
}

func TestAccountDebugStreamGenerateContent(t *testing.T) {
	t.Run("specifiedModel", func(t *testing.T) {
		var calls atomic.Int32
		debugTestServer(t, func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			if r.URL.Path == "/v1internal:loadCodeAssist" {
				_, _ = io.WriteString(w, `{"cloudaicompanionProject":"probe-project"}`)
				return
			}
			if r.URL.Path != "/v1internal:streamGenerateContent" {
				t.Errorf("unexpected target: %s", r.URL.Path)
			}
			if r.Header.Get("Accept") != "text/event-stream" {
				t.Errorf("missing Accept text/event-stream header, got: %s", r.Header.Get("Accept"))
			}
			var payload struct {
				Project   string `json:"project"`
				Model     string `json:"model"`
				UserAgent string `json:"userAgent"`
				Request   struct {
					Model            string `json:"model"`
					GenerationConfig struct {
						MaxOutputTokens int `json:"maxOutputTokens"`
					} `json:"generationConfig"`
				} `json:"request"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatalf("decode payload error: %v", err)
			}
			if payload.Project != "probe-project" || payload.Model != "gemini-2.5-pro" || payload.Request.GenerationConfig.MaxOutputTokens != 128 {
				t.Errorf("unexpected payload: %+v", payload)
			}
			if payload.UserAgent != r.UserAgent() {
				t.Errorf("envelope userAgent %q != header User-Agent %q", payload.UserAgent, r.UserAgent())
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, `data: {"response":{"candidates":[{"content":{"parts":[{"text":"pong"}]}}]}}`+"\n\n")
		})

		got := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent).DebugAccountAPI(context.Background(), debugTestAccount(), "streamGenerateContent", "gemini-2.5-pro")
		if got.Error != "" || len(got.Attempts) != 2 || calls.Load() != 2 {
			t.Fatalf("unexpected result: %+v", got)
		}
		if got.Attempts[1].Endpoint != "streamGenerateContent" || got.Attempts[1].StatusCode != 200 {
			t.Fatalf("unexpected stream attempt: %+v", got.Attempts[1])
		}
	})

	t.Run("dynamicModelDetection", func(t *testing.T) {
		var calls atomic.Int32
		debugTestServer(t, func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			if r.URL.Path == "/v1internal:loadCodeAssist" {
				_, _ = io.WriteString(w, `{"cloudaicompanionProject":"probe-project"}`)
				return
			}
			if r.URL.Path == "/v1internal:fetchAvailableModels" {
				_, _ = io.WriteString(w, `{"models":{"gemini-1.5-flash":{},"gemini-2.5-flash":{}}}`)
				return
			}
			if r.URL.Path != "/v1internal:streamGenerateContent" {
				t.Errorf("unexpected target: %s", r.URL.Path)
			}
			var payload struct {
				Model string `json:"model"`
			}
			_ = json.NewDecoder(r.Body).Decode(&payload)
			if payload.Model != "gemini-2.5-flash" {
				t.Errorf("expected dynamically selected gemini-2.5-flash, got: %s", payload.Model)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, `data: {"response":{}}`+"\n\n")
		})

		got := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent).DebugAccountAPI(context.Background(), debugTestAccount(), "streamGenerateContent")
		if got.Error != "" || len(got.Attempts) != 3 || calls.Load() != 3 {
			t.Fatalf("unexpected dynamic result: %+v", got)
		}
		if got.Attempts[0].Endpoint != "loadCodeAssist" || got.Attempts[1].Endpoint != "fetchAvailableModels" || got.Attempts[2].Endpoint != "streamGenerateContent" {
			t.Fatalf("unexpected attempt flow: %+v", got.Attempts)
		}
	})

	t.Run("noActiveModelFailsWithoutFabricating", func(t *testing.T) {
		var streamCalls atomic.Int32
		debugTestServer(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/v1internal:loadCodeAssist" {
				_, _ = io.WriteString(w, `{"cloudaicompanionProject":"probe-project"}`)
				return
			}
			if r.URL.Path == "/v1internal:fetchAvailableModels" {
				_, _ = io.WriteString(w, `{"models":{"tab_jump_flash_lite_preview":{},"gemini-3.8-flash-disabled":{"disabled":true},"gemini-3.1-flash-image":{}}}`)
				return
			}
			streamCalls.Add(1)
			w.WriteHeader(http.StatusBadRequest)
		})

		got := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent).DebugAccountAPI(context.Background(), debugTestAccount(), "streamGenerateContent")
		if got.Error == "" || streamCalls.Load() != 0 || len(got.Attempts) != 2 {
			t.Fatalf("expected explicit error without probing fictitious model: got=%+v streamCalls=%d", got, streamCalls.Load())
		}
	})
}

func TestAccountDebugProjectPreflightFailure(t *testing.T) {
	for _, tt := range []struct {
		name    string
		status  int
		body    string
		message string
	}{
		{"forbidden", 403, `{"error":"denied"}`, "loadCodeAssist"},
		{"nonJSON", 200, `<html>not json</html>`, "有效 JSON"},
		{"missing", 200, `{}`, "cloudaicompanionProject"},
		{"blank", 200, `{"cloudaicompanionProject":"  "}`, "cloudaicompanionProject"},
		{"objectMissingID", 200, `{"cloudaicompanionProject":{"name":"not-an-id"}}`, "cloudaicompanionProject"},
		{"invalidID", 200, `{"cloudaicompanionProject":{"id":123}}`, "cloudaicompanionProject"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var calls atomic.Int32
			debugTestServer(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			})
			got := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent).DebugAccountAPI(context.Background(), debugTestAccount(), "fetchAvailableModels")
			if !strings.Contains(got.Error, tt.message) || calls.Load() != 1 || len(got.Attempts) != 1 {
				t.Fatalf("preflight did not stop: %+v", got)
			}
		})
	}
}

func TestAccountDebug401Retry(t *testing.T) {
	for _, unauthorizedEndpoint := range []string{"loadCodeAssist", "fetchAvailableModels"} {
		t.Run(unauthorizedEndpoint, func(t *testing.T) {
			var refreshes atomic.Int32
			debugTestServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/v1internal:"+unauthorizedEndpoint && r.Header.Get("Authorization") != "Bearer renewed-access-token-secret" {
					w.WriteHeader(http.StatusUnauthorized)
					_, _ = io.WriteString(w, `{"error":"first unauthorized response"}`)
					return
				}
				_, _ = io.WriteString(w, `{"cloudaicompanionProject":"real-project"}`)
			})
			fetcher := NewFetcher(nil, func(_ context.Context, refresh string) (string, error) {
				refreshes.Add(1)
				if refresh != debugTestAccount().Tokens.RefreshToken {
					t.Error("wrong refresh token")
				}
				return "renewed-access-token-secret", nil
			}, network.NewRegistry(), fixtureUserAgent)
			got := fetcher.DebugAccountAPI(context.Background(), debugTestAccount(), "fetchAvailableModels")
			if got.Error != "" || refreshes.Load() != 1 || len(got.Attempts) != 3 {
				t.Fatalf("retry result: %+v", got)
			}
			index := 0
			if unauthorizedEndpoint == "fetchAvailableModels" {
				index = 1
			}
			if got.Attempts[index].StatusCode != 401 || got.Attempts[index].Body != `{"error":"first unauthorized response"}` || got.Attempts[index].Error == "" || got.Attempts[index+1].StatusCode != 200 {
				t.Fatalf("lost initial 401: %+v", got.Attempts)
			}
		})
	}
}

func TestAccountDebugRefreshOnlyOnce(t *testing.T) {
	var refreshes atomic.Int32
	debugTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, "still unauthorized")
	})
	fetcher := NewFetcher(nil, func(context.Context, string) (string, error) {
		refreshes.Add(1)
		return "renewed-access-token-secret", nil
	}, network.NewRegistry(), fixtureUserAgent)
	got := fetcher.DebugAccountAPI(context.Background(), debugTestAccount(), "loadCodeAssist")
	if refreshes.Load() != 1 || len(got.Attempts) != 2 || got.Error == "" {
		t.Fatalf("unbounded retry: %+v", got)
	}
	account := debugTestAccount()
	account.Tokens.AccessToken = ""
	got = fetcher.DebugAccountAPI(context.Background(), account, "loadCodeAssist")
	if refreshes.Load() != 2 || len(got.Attempts) != 1 || got.Error == "" {
		t.Fatalf("preflight refresh retried again: %+v", got)
	}
}

func TestQuotaRefreshCancellation(t *testing.T) {
	for _, preflight := range []bool{true, false} {
		t.Run(map[bool]string{true: "preflight", false: "401"}[preflight], func(t *testing.T) {
			var requests atomic.Int32
			debugTestServer(t, func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				w.WriteHeader(http.StatusUnauthorized)
			})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			fetcher := NewFetcher(nil, func(refreshCtx context.Context, _ string) (string, error) {
				if refreshCtx != ctx {
					t.Fatal("refresh context was not propagated")
				}
				cancel()
				return "", refreshCtx.Err()
			}, network.NewRegistry(), fixtureUserAgent)
			account := debugTestAccount()
			wantRequests := int32(1)
			if preflight {
				account.Tokens.AccessToken = ""
				wantRequests = 0
			}
			if _, err := fetcher.FetchAccountQuotaContext(ctx, account); !errors.Is(err, context.Canceled) || requests.Load() != wantRequests {
				t.Fatalf("error/requests = %v/%d, want cancellation/%d", err, requests.Load(), wantRequests)
			}
		})
	}
}

func TestAccountDebugTimeout(t *testing.T) {
	t.Run("http", func(t *testing.T) {
		release := make(chan struct{})
		defer close(release)
		debugTestServer(t, func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-release:
			}
		})
		start := time.Now()
		got := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent).debugAccountAPI(context.Background(), debugTestAccount(), "loadCodeAssist", 30*time.Millisecond)
		if got.Error == "" || len(got.Attempts) != 1 || got.Attempts[0].StatusCode != 0 || time.Since(start) > time.Second {
			t.Fatalf("timeout result: %+v", got)
		}
	})
	t.Run("refresh", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			const timeout = 30 * time.Millisecond
			fetcher := NewFetcher(nil, func(ctx context.Context, _ string) (string, error) {
				<-ctx.Done()
				return "", ctx.Err()
			}, network.NewRegistry(), fixtureUserAgent)
			var calls int
			fetcher.clientRegistry.GlobalAPIClient().Transport = quotaRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: http.StatusUnauthorized, Body: http.NoBody}, nil
			})
			start := time.Now()
			got := fetcher.debugAccountAPI(t.Context(), debugTestAccount(), "loadCodeAssist", timeout)
			if !strings.Contains(got.Error, context.DeadlineExceeded.Error()) || len(got.Attempts) != 1 || time.Since(start) != timeout || calls != 1 {
				t.Fatalf("refresh timeout: attempts=%d calls=%d elapsed=%v err=%s", len(got.Attempts), calls, time.Since(start), got.Error)
			}
		})
	})
	t.Run("wholeChain", func(t *testing.T) {
		// 只让模拟传输推进时钟，排除调度与回环连接耗时，精确断言第二段只剩 25ms。
		synctest.Test(t, func(t *testing.T) {
			const timeout = 65 * time.Millisecond
			const latency = 40 * time.Millisecond
			fetcher := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent)
			fetcher.clientRegistry.GlobalAPIClient().Transport = quotaRoundTripFunc(func(r *http.Request) (*http.Response, error) {
				select {
				case <-time.After(latency):
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"cloudaicompanionProject":"real-project"}`))}, nil
				case <-r.Context().Done():
					return nil, r.Context().Err()
				}
			})
			start := time.Now()
			got := fetcher.debugAccountAPI(t.Context(), debugTestAccount(), "fetchAvailableModels", timeout)
			if got.Error == "" || len(got.Attempts) != 2 || got.Attempts[0].StatusCode != http.StatusOK || got.Attempts[1].StatusCode != 0 ||
				got.Attempts[1].DurationMs != (timeout-latency).Milliseconds() || time.Since(start) != timeout {
				t.Fatalf("timeout reset between requests: attempts=%d elapsed=%v err=%s", len(got.Attempts), time.Since(start), got.Error)
			}
		})
	})
}

func TestAccountDebugBodyLimit(t *testing.T) {
	for _, size := range []int{accountDebugBodyLimit, accountDebugBodyLimit + 1} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			debugTestServer(t, func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, strings.Repeat("x", size)) })
			got := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent).DebugAccountAPI(context.Background(), debugTestAccount(), "loadCodeAssist")
			a := got.Attempts[0]
			if len(a.Body) != accountDebugBodyLimit || a.Truncated != (size > accountDebugBodyLimit) || (got.Error != "") != a.Truncated {
				t.Fatalf("limit result: size=%d length=%d truncated=%v error=%s", size, len(a.Body), a.Truncated, got.Error)
			}
		})
	}
}

func TestAccountDebugPreservesRawCredentials(t *testing.T) {
	account := debugTestAccount()
	body := `{"access_token":"unknown-access-secret","echo":"known-access-token-secret","largeNumber":9007199254740993}`
	debugTestServer(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(403); _, _ = io.WriteString(w, body) })
	got := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent).DebugAccountAPI(context.Background(), account, "loadCodeAssist")
	if len(got.Attempts) != 1 || got.Attempts[0].Body != body {
		t.Fatalf("raw response changed: %+v", got)
	}
	headers := got.Attempts[0].RequestHeaders
	if !strings.Contains(headers, "Authorization: Bearer "+account.Tokens.AccessToken) ||
		!strings.Contains(headers, "User-Agent:") || !strings.Contains(headers, "Content-Type:") ||
		!strings.Contains(headers, "Content-Length:") || !strings.Contains(headers, "Accept-Encoding: gzip") {
		t.Fatalf("raw request headers incomplete: %s", headers)
	}
}

func TestAccountDebugPreservesRefreshErrorCredentials(t *testing.T) {
	debugTestServer(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) })
	fetcher := NewFetcher(nil, func(context.Context, string) (string, error) {
		return "renewed-access-token-secret", errors.New(`known-refresh-token-secret Authorization: Bearer unknown-error-secret; {"access_token":"renewed-access-token-secret","refresh_token":"unknown-refresh-error-secret"}`)
	}, network.NewRegistry(), fixtureUserAgent)
	got := fetcher.DebugAccountAPI(context.Background(), debugTestAccount(), "loadCodeAssist")
	for _, secret := range []string{"known-refresh-token-secret", "renewed-access-token-secret", "unknown-error-secret", "unknown-refresh-error-secret"} {
		if !strings.Contains(got.Error, secret) {
			t.Fatalf("raw error lost %s: %s", secret, got.Error)
		}
	}
	if len(got.Attempts) != 1 || got.Error == "" {
		t.Fatalf("refresh failure result: %+v", got)
	}
}

func TestAccountDebugRejectRedirect(t *testing.T) {
	var leaked atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked.Add(1) }))
	defer target.Close()
	debugTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", target.URL)
		w.WriteHeader(307)
		_, _ = io.WriteString(w, "redirect response")
	})
	fetcher := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent)
	got := fetcher.DebugAccountAPI(context.Background(), debugTestAccount(), "loadCodeAssist")
	if leaked.Load() != 0 || got.Error == "" || len(got.Attempts) != 1 || got.Attempts[0].StatusCode != 307 || got.Attempts[0].Body != "redirect response" {
		t.Fatalf("redirect result: %+v", got)
	}
	if fetcher.clientRegistry.GlobalAPIClient().CheckRedirect != nil {
		t.Fatal("mutated shared client")
	}
}

func TestAccountDebugUsesAccountProxy(t *testing.T) {
	var calls atomic.Int32
	proxy := debugTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Host != "debug.invalid" || r.Header.Get("Authorization") != "Bearer "+debugTestAccount().Tokens.AccessToken {
			t.Error("wrong proxy request")
		}
		_, _ = io.WriteString(w, `{}`)
	})
	u, _ := url.Parse(proxy.URL)
	port, _ := strconv.Atoi(u.Port())
	account := debugTestAccount()
	account.ProxyConfig = &model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: u.Hostname(), Port: port}
	t.Setenv(network.EnvCloudCodeURL, "http://debug.invalid")
	registry := network.NewRegistry()
	got := NewFetcher(nil, nil, registry, fixtureUserAgent).DebugAccountAPI(context.Background(), account, "loadCodeAssist")
	if got.Error != "" || calls.Load() != 1 {
		t.Fatalf("account proxy not used: %+v", got)
	}
	if registry.GetAPIClient(&account).CheckRedirect != nil {
		t.Fatal("mutated registry client")
	}
}

func TestAccountDebugPreservesRenewedTokens(t *testing.T) {
	debugTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer "+debugTestAccount().Tokens.AccessToken {
			w.WriteHeader(401)
		}
		_, _ = io.WriteString(w, `{"message":"renewed-access-token-secret known-access-token-secret"}`)
	})
	fetcher := NewFetcher(nil, func(context.Context, string) (string, error) { return "renewed-access-token-secret", nil }, network.NewRegistry(), fixtureUserAgent)
	got := fetcher.DebugAccountAPI(context.Background(), debugTestAccount(), "loadCodeAssist")
	if got.Error != "" || len(got.Attempts) != 2 ||
		!strings.Contains(got.Attempts[0].RequestHeaders, "Bearer known-access-token-secret") ||
		!strings.Contains(got.Attempts[1].RequestHeaders, "Bearer renewed-access-token-secret") ||
		!strings.Contains(got.Attempts[1].Body, "renewed-access-token-secret known-access-token-secret") {
		t.Fatalf("retry lost raw credentials: %+v", got)
	}
}

func TestAccountDebugTruncatedTokenAndProject(t *testing.T) {
	account := debugTestAccount()
	prefix := account.Tokens.AccessToken[:12]
	var calls atomic.Int32
	debugTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = io.WriteString(w, strings.Repeat("x", accountDebugBodyLimit-len(prefix))+account.Tokens.AccessToken)
	})
	got := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent).DebugAccountAPI(context.Background(), account, "fetchAvailableModels")
	if got.Error == "" || len(got.Attempts) != 1 || calls.Load() != 1 || !got.Attempts[0].Truncated || !strings.Contains(got.Attempts[0].Body, prefix) {
		t.Fatalf("truncated preflight/credential handling: attempts=%d error=%s", len(got.Attempts), got.Error)
	}
}

// 首段正文先到，下一次 Read 才等到请求超时，避免本机负载影响响应头是否已送达。
func debugPartialReadTimeout(t *testing.T, status int, partial string) *model.AccountAPIDebugResult {
	t.Helper()
	var got *model.AccountAPIDebugResult
	synctest.Test(t, func(t *testing.T) {
		const timeout = 40 * time.Millisecond
		clients := network.NewRegistry()
		defer clients.Close()
		clients.GlobalAPIClient().Transport = quotaRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			body, upstream := io.Pipe()
			go func() {
				_, _ = io.WriteString(upstream, partial)
				<-req.Context().Done()
				_ = upstream.CloseWithError(req.Context().Err())
			}()
			return &http.Response{StatusCode: status, Body: body}, nil
		})
		got = NewFetcher(nil, nil, clients, fixtureUserAgent).debugAccountAPI(t.Context(), debugTestAccount(), "loadCodeAssist", timeout)
		if len(got.Attempts) != 1 || got.Attempts[0].DurationMs != timeout.Milliseconds() || !strings.Contains(got.Error, context.DeadlineExceeded.Error()) {
			t.Fatalf("unexpected timeout: attempts=%d error=%q", len(got.Attempts), got.Error)
		}
	})
	return got
}

func TestAccountDebugReadTimeoutPreservesPartialBody(t *testing.T) {
	got := debugPartialReadTimeout(t, http.StatusForbidden, "partial response")
	a := got.Attempts[0]
	if a.StatusCode != http.StatusForbidden || a.Body != "partial response" || a.Error == "" {
		t.Fatalf("partial HTTP response lost: status=%d length=%d error=%q", a.StatusCode, len(a.Body), a.Error)
	}
}

func TestAccountDebugReadFailurePreservesTokenPrefix(t *testing.T) {
	account := debugTestAccount()
	for _, failure := range []string{"timeout", "unexpectedEOF"} {
		for _, secret := range []string{account.Tokens.AccessToken, account.Tokens.RefreshToken, *account.Tokens.IDToken} {
			t.Run(failure+"/"+secret, func(t *testing.T) {
				prefix := strings.TrimSuffix(secret, "secret")
				partial := "echo: " + prefix
				var got *model.AccountAPIDebugResult
				if failure == "timeout" {
					got = debugPartialReadTimeout(t, http.StatusOK, partial)
				} else {
					debugTestServer(t, func(w http.ResponseWriter, r *http.Request) {
						w.Header().Set("Content-Length", strconv.Itoa(len(partial)+len("secret")))
						_, _ = io.WriteString(w, partial)
						w.(http.Flusher).Flush()
					})
					got = NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent).DebugAccountAPI(t.Context(), account, "loadCodeAssist")
				}
				if len(got.Attempts) != 1 {
					t.Fatalf("expected one failed read: %+v", got)
				}
				a := got.Attempts[0]
				wantError := "unexpected EOF"
				if failure == "timeout" {
					wantError = "deadline exceeded"
				}
				if a.StatusCode != 200 || a.Truncated || !strings.Contains(a.Error, wantError) || !strings.Contains(got.Error, wantError) {
					t.Fatalf("read failure incorrectly reported: %+v", got)
				}
				if a.Body != "echo: "+prefix {
					t.Fatalf("partial credential changed: %q", a.Body)
				}
			})
		}
	}
}

func TestAccountDebugEmptyAttempts(t *testing.T) {
	var calls atomic.Int32
	debugTestServer(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1) })
	for _, endpoint := range []string{"", "unknown", "http://debug.invalid", "LoadCodeAssist"} {
		got := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent).DebugAccountAPI(context.Background(), debugTestAccount(), endpoint)
		if got.Error == "" || got.Attempts == nil || len(got.Attempts) != 0 {
			t.Fatalf("invalid endpoint result: %+v", got)
		}
	}
	account := debugTestAccount()
	account.Tokens = model.OAuthTokens{}
	got := NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent).DebugAccountAPI(context.Background(), account, "loadCodeAssist")
	if got.Error == "" || len(got.Attempts) != 0 || calls.Load() != 0 {
		t.Fatalf("missing credentials sent request: %+v", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got = NewFetcher(nil, nil, network.NewRegistry(), fixtureUserAgent).DebugAccountAPI(ctx, debugTestAccount(), "loadCodeAssist")
	if got.Error == "" || len(got.Attempts) != 0 || calls.Load() != 0 {
		t.Fatalf("canceled context sent request: %+v", got)
	}
}
