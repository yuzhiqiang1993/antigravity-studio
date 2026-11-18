package session

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestPromptOptimizeAttemptsOfficialFailover(t *testing.T) {
	var attempts []PromptOptimizeAttempt
	var generated, discovered int
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		for _, key := range []string{"X-Session-Id", "X-Client-Source", "X-Studio-Request-Purpose", "X-Studio-Operation-Id"} {
			if r.Header.Get(key) != "" {
				t.Errorf("internal header sent directly upstream: %s", key)
			}
		}
		status, body := http.StatusOK, ""
		switch r.URL.Path {
		case "/v1internal:loadCodeAssist":
			discovered++
			body = `{"cloudaicompanionProject":"project"}`
		case "/v1internal:fetchAvailableModels":
			discovered++
			body = `{"models":{"gemini-3-flash":{"displayName":"Gemini Flash"}}}`
		case "/v1internal:generateContent":
			generated++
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
	result, err := OptimizePrompt(context.Background(), PromptOptimizeRequest{
		Text: "improve this", Language: "en", ConversationID: "conversation", ClientSource: "Antigravity IDE", OperationID: "operation",
		Accounts: []model.AccountInfo{
			{ID: "first", IsActive: true, Tokens: model.OAuthTokens{AccessToken: "first", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}},
			{ID: "second", Tokens: model.OAuthTokens{AccessToken: "second", ExpiryTimestamp: time.Now().Add(time.Hour).Unix()}},
		},
		HTTPClient: client, OfficialEndpoint: "https://optimizer.invalid/v1internal:generateContent",
		OnAttempt: func(a PromptOptimizeAttempt) { attempts = append(attempts, a) },
	})
	if err != nil || result.OptimizedText != "optimized prompt" {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	if generated != 2 || discovered == 0 || len(attempts) != 2 {
		t.Fatalf("generated=%d discovered=%d callbacks=%d", generated, discovered, len(attempts))
	}
	for i, a := range attempts {
		if a.StartedAt.IsZero() || a.DurationMs < 0 || a.ModelID != "gemini-3-flash" || a.Account == nil || a.LocalProxy || !strings.Contains(string(a.RequestBody), "improve this") {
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

func TestPromptOptimizeLocalAttemptHeaders(t *testing.T) {
	for _, status := range []int{200, 429} {
		var attempts []PromptOptimizeAttempt
		const raw = `{"choices":[{"message":{"content":"optimized prompt"}}]}`
		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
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

func TestPromptOptimizeNoAttemptBeforeGeneration(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, tc := range []struct {
		ctx  context.Context
		text string
	}{{ctx, "prompt"}, {context.Background(), ""}, {context.Background(), "prompt"}} {
		_, err := OptimizePrompt(tc.ctx, PromptOptimizeRequest{Text: tc.text, OnAttempt: func(PromptOptimizeAttempt) { t.Error("unexpected attempt") }})
		if err == nil {
			t.Fatal("expected validation error")
		}
	}
}
