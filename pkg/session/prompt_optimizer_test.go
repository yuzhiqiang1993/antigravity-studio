package session

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestPromptOptimizeAttemptsOfficialFailover(t *testing.T) {
	var attempts []PromptOptimizeAttempt
	const selected = "gpt-oss-120b-medium"
	var generated int
	started := time.Now()
	client := &http.Client{Timeout: 30 * time.Second, Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "daily-cloudcode-pa.googleapis.com" {
			t.Fatalf("official model sent to %s", r.URL)
		}
		for _, key := range []string{"X-Session-Id", "X-Client-Source", "X-Studio-Request-Purpose", "X-Studio-Operation-Id", "X-Goog-Api-Client"} {
			if r.Header.Get(key) != "" {
				t.Errorf("internal/third-party header sent directly upstream: %s", key)
			}
		}
		status, body := http.StatusOK, ""
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			body = `{"cloudaicompanionProject":"project"}`
		case "/v1internal:streamGenerateContent":
			var payload struct {
				Model   string
				Request struct{ Model string }
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.Model != selected || payload.Request.Model != selected {
				t.Fatalf("unexpected generation payload: %+v, err=%v", payload, err)
			}
			generated++
			window := 60 * time.Second
			if generated == 1 {
				window = 10 * time.Second
			}
			if d, ok := r.Context().Deadline(); !ok || d.Before(started.Add(window)) || d.After(time.Now().Add(window)) {
				t.Errorf("attempt %d deadline = %v, want %v budget", generated, d, window)
			}
			if generated == 1 {
				status, body = http.StatusTooManyRequests, `{"error":"quota exhausted"}`
			} else {
				body = `{"candidates":[{"content":{"parts":[{"text":"optimized prompt"}]},"finishReason":"STOP"}]}`
			}
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	group := func(family string, remaining float64) model.QuotaGroup {
		return model.QuotaGroup{Family: family, Buckets: []model.ModelQuotaInfo{{Window: model.QuotaWindowFiveHour, RemainingFraction: remaining}}}
	}
	result, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{
		Text: "improve this", ModelID: selected, Language: "en", ConversationID: "conversation", ClientSource: "Antigravity IDE", OperationID: "operation",
		Accounts: []model.AccountInfo{
			{ID: "group-exhausted", IsActive: true, Tokens: model.OAuthTokens{AccessToken: "blocked"}},
			{ID: "model-exhausted", IsActive: true, Tokens: model.OAuthTokens{AccessToken: "blocked"}},
			{ID: "first", IsActive: true, Tokens: model.OAuthTokens{AccessToken: "first", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}},
			{ID: "second", Tokens: model.OAuthTokens{AccessToken: "second", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}},
		},
		Quotas: map[string]model.AccountQuotaSnapshot{
			"group-exhausted": {Groups: []model.QuotaGroup{group("gemini", 1), group("claude", 0)}},
			"model-exhausted": {Groups: []model.QuotaGroup{group("claude", 1)}, Models: []model.ModelQuotaInfo{{ID: selected, IsExhausted: true}}},
			"first":           {Groups: []model.QuotaGroup{group("gemini", 0), group("claude", 0.9)}},
			"second":          {Groups: []model.QuotaGroup{group("gemini", 1), group("claude", 0.8)}},
		},
		HTTPClient: client, LocalProxyBaseURL: "http://proxy.invalid",
		ClientForAccount: func(*model.AccountInfo) *http.Client { return client },
		OnAttempt:        func(a PromptOptimizeAttempt) { attempts = append(attempts, a) },
	})
	if err != nil || result.OptimizedText != "optimized prompt" {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	if client.Timeout != 30*time.Second {
		t.Fatalf("modified shared account client timeout: %v", client.Timeout)
	}
	if generated != 2 || len(attempts) != 2 {
		t.Fatalf("generated=%d callbacks=%d", generated, len(attempts))
	}
	for i, a := range attempts {
		if a.StartedAt.IsZero() || a.DurationMs < 0 || a.ModelID != selected || a.Account == nil || a.LocalProxy || !strings.Contains(string(a.RequestBody), "improve this") {
			t.Fatalf("invalid attempt %d: %+v", i, a)
		}
	}
	if a := attempts[0]; a.Account.ID != "first" || a.StatusCode != 429 || a.Err == nil || string(a.ResponseBody) != `{"error":"quota exhausted"}` {
		t.Fatalf("failed attempt: %+v", a)
	}
	if a := attempts[1]; a.Account.ID != "second" || a.StatusCode != 200 || a.Err != nil || !strings.Contains(string(a.ResponseBody), "optimized prompt") {
		t.Fatalf("successful attempt: %+v", a)
	}
}

type optimizeInterruptedBody struct {
	io.Reader
	err error
}

func (r optimizeInterruptedBody) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err == io.EOF {
		return n, r.err
	}
	return n, err
}

func TestPromptOptimizeAttemptFailureDetails(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		status                int
		body                  string
		transportErr, readErr error
		wantLen               int
	}{
		{name: "http failure bounded", status: 503, body: strings.Repeat("x", 2048), wantLen: 1024},
		{name: "empty parsed response", status: 200, body: `{}`, wantLen: 2},
		{name: "cancelled before headers", transportErr: context.Canceled},
		{name: "timeout before headers", transportErr: context.DeadlineExceeded},
		{name: "cancelled during body", status: 200, body: "partial", readErr: context.Canceled, wantLen: 7},
		{name: "cancelled during error body", status: 503, body: "partial", readErr: context.Canceled, wantLen: 7},
		{name: "timeout during body", status: 200, body: "partial", readErr: context.DeadlineExceeded, wantLen: 7},
		{name: "unexpected EOF", status: 200, body: "partial", readErr: io.ErrUnexpectedEOF, wantLen: 7},
		{name: "success body limit", status: 200, body: strings.Repeat("x", titleResponseMaxBytes+100), wantLen: titleResponseMaxBytes},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var attempts []PromptOptimizeAttempt
			client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				if tc.transportErr != nil {
					return nil, tc.transportErr
				}
				var body io.Reader = strings.NewReader(tc.body)
				if tc.readErr != nil {
					body = optimizeInterruptedBody{Reader: body, err: tc.readErr}
				}
				return &http.Response{StatusCode: tc.status, Header: make(http.Header), Body: io.NopCloser(body)}, nil
			})}
			_, err := callCloudCodeOptimize(context.Background(), "https://optimizer.invalid/generate", &model.AccountInfo{ID: "account"}, "project", "gemini-3-flash", "system", "user", client, PromptOptimizeRequest{
				Language: "en", OnAttempt: func(a PromptOptimizeAttempt) { attempts = append(attempts, a) },
			})
			if err == nil || len(attempts) != 1 {
				t.Fatalf("err=%v attempts=%d", err, len(attempts))
			}
			a := attempts[0]
			if !errors.Is(a.Err, err) || a.StatusCode != tc.status || len(a.ResponseBody) != tc.wantLen || a.LocalProxy {
				t.Fatalf("attempt status=%d bytes=%d err=%v; returned err=%v", a.StatusCode, len(a.ResponseBody), a.Err, err)
			}
			if tc.transportErr != nil && !errors.Is(a.Err, tc.transportErr) {
				t.Fatalf("lost transport error: %v", a.Err)
			}
			if tc.readErr != nil && !errors.Is(a.Err, tc.readErr) {
				t.Fatalf("lost read error: %v", a.Err)
			}
		})
	}
}

func TestPromptOptimizeLocalTimeout(t *testing.T) {
	for _, tc := range []struct {
		name, lang, message string
		parent, wantElapsed time.Duration
		wantErr             error
	}{
		{"overall limit", "en", "60s", time.Minute * 2, time.Minute, context.DeadlineExceeded},
		{"shorter parent", "zh-CN", "60 秒", time.Second, time.Second, context.DeadlineExceeded},
		{"user cancel", "en", "", time.Minute * 2, time.Second, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), tc.parent)
				defer cancel()
				client := &http.Client{Timeout: 30 * time.Second, Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					if tc.wantErr == context.Canceled {
						time.AfterFunc(time.Second, cancel)
					}
					<-r.Context().Done()
					return nil, r.Context().Err()
				})}
				start := time.Now()
				_, err := OptimizePrompt(ctx, PromptOptimizeRequest{
					Text: "prompt", ModelID: "mock", Language: tc.lang, ForceLocalProxy: true,
					LocalProxyBaseURL: "http://proxy.invalid", HTTPClient: client,
				})
				if !errors.Is(err, tc.wantErr) || !strings.Contains(err.Error(), tc.message) || time.Since(start) != tc.wantElapsed {
					t.Fatalf("got %v after %v; want %v after %v", err, time.Since(start), tc.wantErr, tc.wantElapsed)
				}
				if client.Timeout != 30*time.Second {
					t.Fatalf("modified shared client timeout: %v", client.Timeout)
				}
			})
		})
	}
}

func TestPromptOptimizeLocalAttemptHeaders(t *testing.T) {
	for _, status := range []int{200, 429} {
		var attempts []PromptOptimizeAttempt
		const raw = `{"choices":[{"message":{"content":"optimized prompt"}}]}`
		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host != "127.0.0.1:8321" || r.URL.Path != "/v1/chat/completions" {
				t.Fatalf("BYOK model sent to %s", r.URL)
			}
			for key, want := range map[string]string{
				"X-Session-Id": "conversation", "X-Client-Source": "Antigravity IDE",
				"X-Studio-Request-Purpose": "prompt_optimize", "X-Studio-Operation-Id": "operation",
			} {
				if got := r.Header.Get(key); got != want {
					t.Errorf("%s=%q, want %q", key, got, want)
				}
			}
			return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(raw))}, nil
		})}
		_, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{
			Text: "improve", ModelID: "studio-custom-model", ForceLocalProxy: true,
			ConversationID: "conversation", ClientSource: "Antigravity IDE", OperationID: "operation",
			LocalProxyBaseURL: "http://127.0.0.1:8321", HTTPClient: client,
			OfficialEndpoint: "https://official.invalid/generate", Account: &model.AccountInfo{ID: "official", Tokens: model.OAuthTokens{AccessToken: "token"}},
			OnAttempt: func(a PromptOptimizeAttempt) { attempts = append(attempts, a) },
		})
		if (err != nil) != (status != 200) || len(attempts) != 1 {
			t.Fatalf("status=%d err=%v attempts=%d", status, err, len(attempts))
		}
		a := attempts[0]
		if !a.LocalProxy || a.Account != nil || a.StatusCode != status || string(a.ResponseBody) != raw || (a.Err != nil) != (status != 200) {
			t.Fatalf("invalid local attempt: %+v", a)
		}
	}
}

func TestOptimizeModelQuotaIsolation(t *testing.T) {
	snap := model.AccountQuotaSnapshot{Groups: []model.QuotaGroup{
		{ID: "gemini", Family: "gemini", Buckets: []model.ModelQuotaInfo{{RemainingFraction: 0.4}}},
		{ID: model.QuotaGroupGeminiArgon, Family: "gemini", Buckets: []model.ModelQuotaInfo{{IsExhausted: true}}},
	}}
	for _, tc := range []struct {
		id        string
		exhausted bool
		remaining float64
	}{
		{"gemini-3-flash", false, 0.4},
		{"gemini-4-argon", true, 0},
		{"other-official-model", false, 0},
	} {
		if support, remaining := optimizeModelQuota(snap, tc.id, optimizeIsArgon(tc.id, nil)); (support == optimizeDenied) != tc.exhausted || remaining != tc.remaining {
			t.Errorf("%s: got support=%v, remaining=%v", tc.id, support, remaining)
		}
	}
}

// Force every generation to fail so the observed wire order includes every retry.
func checkOptimizeRequestOrder(t *testing.T, id string, order []string, quotas map[string]model.AccountQuotaSnapshot, want ...string) {
	t.Helper()
	var accounts []model.AccountInfo
	for _, key := range order {
		accounts = append(accounts, model.AccountInfo{ID: key, Tokens: model.OAuthTokens{AccessToken: key}})
	}
	var got []string
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		status, body := http.StatusOK, `{"cloudaicompanionProject":"test"}`
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
		case "/generate":
			var p struct {
				Model   string
				Request struct{ Model string }
			}
			if err := json.NewDecoder(r.Body).Decode(&p); err != nil || p.Model != id || p.Request.Model != id {
				t.Fatalf("generation changed model: %+v, err=%v", p, err)
			}
			got = append(got, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
			status, body = http.StatusTooManyRequests, "quota"
		default:
			t.Fatalf("unexpected request %s", r.URL)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	_, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{Text: "test", ModelID: id,
		Account: &accounts[0], Accounts: accounts, Quotas: quotas, HTTPClient: client, OfficialEndpoint: "https://optimizer.invalid/generate"})
	if err == nil || !slices.Equal(got, want) {
		t.Fatalf("generation accounts = %v, want %v (err=%v)", got, want, err)
	}
}

func TestPromptOptimizeSupportBeforeAttemptCap(t *testing.T) {
	const id = "gemini-selected"
	summary := model.AccountQuotaSnapshot{Models: []model.ModelQuotaInfo{{ID: "gemini-sibling"}}, Groups: []model.QuotaGroup{
		{Family: "gemini", Buckets: []model.ModelQuotaInfo{{RemainingFraction: 1}}},
	}}
	quotas := map[string]model.AccountQuotaSnapshot{"primary": summary, "second": summary, "third": summary, "fourth": summary,
		"exact":  {Models: []model.ModelQuotaInfo{{ID: id, Window: model.QuotaWindowUnknown}}}, // listed, no quotaInfo
		"denied": {Models: []model.ModelQuotaInfo{{ID: id, RemainingFraction: 1}, {ID: id, Disabled: true}}},
	}
	checkOptimizeRequestOrder(t, id, []string{"primary", "second", "third", "fourth", "no-snapshot", "denied", "exact"}, quotas,
		"exact", "primary", "second", "third")
	checkOptimizeRequestOrder(t, id, []string{"denied", "no-snapshot", "exact"}, quotas, "exact", "no-snapshot")
}

func TestPromptOptimizeArgonAccountOrder(t *testing.T) {
	family := model.QuotaGroupGeminiArgon
	for _, tc := range []struct {
		name  string
		entry model.ModelQuotaInfo
		argon bool
	}{
		{"catalog ID", model.ModelQuotaInfo{ID: "gemini-argon-variant"}, true},
		{"display name", model.ModelQuotaInfo{ID: "gemini-orchestrator", DisplayName: "Orchestrator (Argon)"}, true},
		{"family", model.ModelQuotaInfo{ID: "opaque", Family: &family}, true},
		{"runtime identity", model.ModelQuotaInfo{ID: "opaque", RuntimeModelID: "runtime-argon"}, true},
		{"ordinary Gemini", model.ModelQuotaInfo{ID: "gemini-ordinary"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap := func(ordinary, argon float64, legacy bool) model.AccountQuotaSnapshot {
				g := model.QuotaGroup{Family: "gemini", Buckets: []model.ModelQuotaInfo{{RemainingFraction: ordinary}}}
				s := model.AccountQuotaSnapshot{Models: []model.ModelQuotaInfo{tc.entry}, Groups: []model.QuotaGroup{g}}
				if argon >= 0 {
					b := model.ModelQuotaInfo{ID: "gemini-argon-wtu-weekly", Window: model.QuotaWindowWeekly, RemainingFraction: argon}
					if legacy { // one family-only group containing both pools
						s.Groups[0].Buckets = append(s.Groups[0].Buckets, b)
					} else {
						s.Groups = append(s.Groups, model.QuotaGroup{ID: family, Family: "gemini", Buckets: []model.ModelQuotaInfo{b}})
					}
				}
				return s
			}
			quotas := map[string]model.AccountQuotaSnapshot{
				"separate": snap(.9, 0, false), "legacy": snap(0, .8, true), "legacy-ordinary": snap(.75, 0, true),
				"shared-empty": snap(0, -1, false), "shared": snap(.5, -1, false),
				"sentinel": {Models: []model.ModelQuotaInfo{{ID: "gemini-argon-disabled", Disabled: true}}},
			}
			want := []string{"separate", "legacy-ordinary", "shared", "sentinel"}
			if tc.argon {
				want = []string{"legacy", "shared"}
			}
			checkOptimizeRequestOrder(t, tc.entry.ID, []string{"sentinel", "separate", "shared-empty", "legacy", "shared", "legacy-ordinary"}, quotas, want...)
		})
	}
}

func TestPromptOptimizeRequiresModelID(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		t.Fatalf("missing ModelID caused a request to %s", r.URL)
		return nil, nil
	})}
	for _, byok := range []bool{false, true} {
		_, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{
			Text: "improve", Language: "en", ModelID: " \t", ForceLocalProxy: byok,
			LocalProxyBaseURL: "http://proxy.invalid", HTTPClient: client,
			Account:         &model.AccountInfo{ID: "account", Tokens: model.OAuthTokens{AccessToken: "token"}},
			CandidateModels: []string{"gemini-3-flash"},
			OnAttempt:       func(PromptOptimizeAttempt) { t.Error("unexpected attempt") },
		})
		if err == nil || !strings.Contains(err.Error(), "model") {
			t.Fatalf("expected a missing-model error (BYOK=%t), got %v", byok, err)
		}
	}
}

func TestPromptOptimizeNoAttemptBeforeGeneration(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, tc := range []struct {
		ctx  context.Context
		text string
	}{{ctx, "prompt"}, {context.Background(), ""}, {context.Background(), "prompt"}} {
		_, err := OptimizePrompt(tc.ctx, PromptOptimizeRequest{Text: tc.text, ModelID: "gemini-3-flash", OnAttempt: func(PromptOptimizeAttempt) { t.Error("unexpected attempt") }})
		if err == nil {
			t.Fatal("expected validation error")
		}
	}
}
