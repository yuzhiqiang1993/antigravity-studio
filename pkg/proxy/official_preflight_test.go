package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestOfficialPreflightErrorProtocol(t *testing.T) {
	for _, tc := range []struct {
		name      string
		path      string
		streaming bool
		cloudCode bool
	}{
		{"CloudCodeStream", "/v1internal:streamGenerateContent", true, true},
		{"GeminiStream", "/v1beta/models/gemini-2.5-pro:streamGenerateContent", true, false},
		{"CloudCodeJSON", "/v1internal:generateContent", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			paths := store.NewAppDataPaths(t.TempDir())
			cfg, err := store.NewConfigStore(paths)
			if err != nil {
				t.Fatal(err)
			}
			accounts, err := store.NewAccountStore(paths)
			if err != nil {
				t.Fatal(err)
			}
			registry := NewInFlightRegistry()
			t.Cleanup(registry.Close)
			server := &Server{
				configStore: cfg, accountStore: accounts,
				accountPool: pool.NewAccountPool(accounts), inFlightRegistry: registry,
			}
			server.accountPool.SetConfigStore(cfg)
			request := httptest.NewRequest(http.MethodPost, tc.path,
				strings.NewReader(`{"model":"gemini-2.5-pro","request":{"contents":[]}}`))
			if tc.streaming {
				request.Header.Set("Accept", "text/event-stream")
			}
			recorder := httptest.NewRecorder()
			// Empty sandbox accounts force preflight; no listener or upstream client is created.
			server.handleOfficialRequest(recorder, request)
			body := recorder.Body.String()
			if tc.streaming {
				if recorder.Code != http.StatusOK || !strings.HasPrefix(recorder.Header().Get("Content-Type"), "text/event-stream") {
					t.Fatalf("unexpected stream response: %d %s", recorder.Code, body)
				}
				frames := 0
				for _, line := range strings.Split(body, "\n") {
					if !strings.HasPrefix(line, "data: ") {
						continue
					}
					data := strings.TrimPrefix(line, "data: ")
					if !tc.cloudCode && data == "[DONE]" {
						continue
					}
					var payload map[string]any
					if err := json.Unmarshal([]byte(data), &payload); err != nil {
						t.Fatalf("client cannot parse SSE data as a JSON object: %q: %v", data, err)
					}
					if tc.cloudCode {
						var ok bool
						payload, ok = payload["response"].(map[string]any)
						if !ok {
							t.Fatalf("missing Cloud Code response envelope: %s", data)
						}
					}
					if payload["error"].(map[string]any)["code"] != float64(http.StatusTooManyRequests) {
						t.Fatalf("missing quota error: %s", data)
					}
					frames++
				}
				if frames != 1 {
					t.Fatalf("error frame count = %d, want 1: %s", frames, body)
				}
			} else {
				if recorder.Code != http.StatusTooManyRequests || !json.Valid(recorder.Body.Bytes()) {
					t.Fatalf("unexpected JSON error: %d %s", recorder.Code, body)
				}
			}
			states := registry.GetActiveSessions()
			if len(states) != 1 || states[0].StatusCode != http.StatusTooManyRequests {
				t.Fatalf("logical preflight status must remain 429, got %+v", states)
			}
		})
	}
}
