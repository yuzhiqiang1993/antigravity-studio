package proxy

import (
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestBYOKThinkingOverridePrecedence(t *testing.T) {
	for _, tc := range []struct {
		name        string
		body        string
		root        map[string]any
		wantLevel   model.ReasoningLevel
		wantBudget  int
		wantInclude bool
	}{
		{
			name:      "generation config before payload and root",
			body:      `{"thinkingConfig":{"thinkingLevel":"low","thinkingBudget":10,"includeThoughts":true},"request":{"thinkingConfig":{"thinkingLevel":"medium","thinkingBudget":20,"includeThoughts":true},"generationConfig":{"thinkingConfig":{"thinkingLevel":"high","thinkingBudget":30,"includeThoughts":false}}}}`,
			wantLevel: model.ReasoningLevelHigh, wantBudget: 30, wantInclude: false,
		},
		{
			name:      "camel key before snake key across containers",
			body:      `{"thinkingConfig":{"thinkingLevel":"low","thinkingBudget":10,"includeThoughts":true},"request":{"generationConfig":{"thinking_config":{"thinking_level":"high","thinking_budget":30,"include_thoughts":false}}}}`,
			wantLevel: model.ReasoningLevelLow, wantBudget: 10, wantInclude: true,
		},
		{
			name:      "snake case nested config",
			body:      `{"request":{"generation_config":{"thinking_config":{"thinking_level":"medium","thinking_budget":"42","include_thoughts":"on"}}}}`,
			wantLevel: model.ReasoningLevelMedium, wantBudget: 42, wantInclude: true,
		},
		{
			name:      "direct fields before nested config",
			body:      `{"reasoningLevel":"low","reasoningBudgetTokens":5,"includeThoughts":false,"request":{"generationConfig":{"thinkingConfig":{"thinkingLevel":"high","thinkingBudget":30,"includeThoughts":true}}}}`,
			wantLevel: model.ReasoningLevelLow, wantBudget: 5, wantInclude: false,
		},
		{
			name: "typed nil config falls back to generation snake key",
			root: map[string]any{"generationConfig": map[string]any{
				"thinkingConfig":  map[string]any(nil),
				"thinking_config": map[string]any{"thinkingLevel": "high", "thinkingBudget": "32", "includeThoughts": true},
			}},
			wantLevel: model.ReasoningLevelHigh, wantBudget: 32, wantInclude: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got codec.RequestParameterOverrides
			if tc.root != nil {
				got = byok.ExtractParameterOverridesFromRoot(tc.root, false)
			} else {
				got = byok.ExtractParameterOverrides([]byte(tc.body))
			}
			if got.ReasoningLevel == nil || got.ReasoningBudget == nil || got.IncludeThoughts == nil {
				t.Fatalf("missing thinking overrides: %+v", got)
			}
			if *got.ReasoningLevel != tc.wantLevel || *got.ReasoningBudget != tc.wantBudget || *got.IncludeThoughts != tc.wantInclude {
				t.Fatalf("thinking overrides = %s, %d, %t; want %s, %d, %t", *got.ReasoningLevel, *got.ReasoningBudget, *got.IncludeThoughts, tc.wantLevel, tc.wantBudget, tc.wantInclude)
			}
		})
	}

	got := byok.ExtractParameterOverrides([]byte(`{"reasoning":{"effort":"high","includeThoughts":true}}`))
	if got.ReasoningLevel == nil || *got.ReasoningLevel != model.ReasoningLevelHigh || got.ReasoningBudget != nil ||
		got.IncludeThoughts == nil || !*got.IncludeThoughts {
		t.Fatalf("reasoning fallback = %+v", got)
	}
}

func TestGenerationUsesGatewayTimeout(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		registered, official bool
	}{
		{"byok/registry", true, false},
		{"byok/fallback", false, false},
		{"official-unmatched-host/registry", true, true},
		{"official-unmatched-host/fallback", false, true},
	} {
		for _, stream := range []bool{true, false} {
			name := tc.name
			if stream {
				name += "/stream"
			} else {
				name += "/non-stream"
			}
			t.Run(name, func(t *testing.T) {
				cfg, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
				if err != nil {
					t.Fatal(err)
				}
				bindingID := "binding"
				if err := cfg.Update(func(c *model.AppConfig) error {
					c.Providers = []model.Provider{{ID: "provider", Protocol: model.ProtocolOpenAIChatCompletions, BaseURL: "http://upstream.invalid/v1", Enabled: true}}
					c.ProviderModelBindings = []model.ProviderModelBinding{{BindingID: bindingID, ProviderConfigID: "provider", ProviderModelID: "upstream-model", Enabled: true}}
					c.ModelRouteVariants = []model.ModelRouteVariant{{VariantID: "custom", BindingID: &bindingID, Kind: model.ModelVariantDirect, Enabled: true}}
					c.AccountPoolRelayConfig.Enabled = false
					return nil
				}); err != nil {
					t.Fatal(err)
				}

				calls := 0
				transport := recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
					calls++
					deadline, ok := r.Context().Deadline()
					if remaining := time.Until(deadline); !ok || remaining < network.GatewayTimeout-time.Second || remaining > network.GatewayTimeout {
						t.Errorf("generation timeout = %s (deadline present: %v), want %s", remaining, ok, network.GatewayTimeout)
					}
					contentType, body := "application/json", `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`
					if tc.official {
						body = `{"response":{"candidates":[{"content":{"parts":[{"text":"ok"}]},"finishReason":"STOP"}]}}`
					}
					if stream {
						contentType = "text/event-stream"
						if tc.official {
							body = "data: " + body + "\n\n"
						} else {
							body = "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\ndata: [DONE]\n\n"
						}
					}
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {contentType}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
				})
				s := &Server{configStore: cfg, httpClient: &http.Client{Timeout: network.APITimeout, Transport: transport}}
				if tc.registered {
					s.clientRegistry = network.NewRegistry()
					t.Cleanup(s.clientRegistry.CloseAll)
					s.clientRegistry.GlobalAPIClient().Transport = transport
					s.clientRegistry.GetGatewayClient(nil).Transport = transport
					s.httpClient = s.clientRegistry.GlobalAPIClient()
				}
				apiClient := s.httpClient
				recorder := httptest.NewRecorder()
				var source *string
				var status int
				if tc.official {
					path := "/v1internal:generateContent"
					if stream {
						path = "/v1internal:streamGenerateContent"
					}
					req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"model":"gemini-3.8-flash-high"}`))
					req.Header.Set("Authorization", "Bearer untracked-host-token")
					s.handleOfficialRequest(recorder, req)
					status = recorder.Code
				} else {
					req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
					body := []byte(`{"model":"custom","messages":[{"role":"user","content":"hi"}]}`)
					prepared := prepareBYOKRequest(s.configStore.Get(), body, "custom", requestctx.ExtractSessionID(req, body), s.officialRuntimeModelIDs())
					res := s.runBYOKPipeline(byokForwardInput{
						w: recorder, r: req, bodyBytes: body, requestedModelID: "custom",
						stream: stream, reqID: "test", start: time.Now(), prepared: prepared,
					})
					status, source = res.statusCode, res.errorSource
				}
				if calls != 1 || status != http.StatusOK || source != nil || !strings.Contains(recorder.Body.String(), "ok") {
					t.Fatalf("forwarding: calls=%d status=%d source=%v body=%s", calls, status, source, recorder.Body.String())
				}
				if stream && !tc.official && !strings.Contains(recorder.Body.String(), "[DONE]") {
					t.Fatal("stream missing terminal event")
				}
				if s.httpClient != apiClient || apiClient.Timeout != network.APITimeout {
					t.Fatal("generation forwarding changed the shared short-request client")
				}
			})
		}
	}
}

func TestBYOKRetriesCloseBeforeSendAndRestoreErrors(t *testing.T) {
	mediaRequest := `{"messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"data:image/png;base64,` + strings.Repeat("B", 8192) + `"}}]},{"role":"assistant","content":"ack"},{"role":"user","content":"hi"}]}`
	for _, tc := range []struct {
		name     string
		status   int
		protocol model.ProviderProtocol
		request  string
		message  string
	}{
		{"413", http.StatusRequestEntityTooLarge, model.ProtocolOpenAIChatCompletions, mediaRequest, "Request Entity Too Large"},

		{"signature", http.StatusBadRequest, model.ProtocolGeminiGenerateContent, `{"contents":[{"role":"user","parts":[{"text":"old"}]},{"role":"model","parts":[{"thought":true,"text":"thinking","thoughtSignature":"foreign-signature"},{"text":"ack"}]},{"role":"user","parts":[{"text":"hi"}]}]}`, "Invalid thought signature."},
		{"parameter", http.StatusUnprocessableEntity, model.ProtocolOpenAIChatCompletions, `{"reasoning_effort":"high","messages":[{"role":"user","content":"hi"}]}`, "Unrecognized request argument supplied: reasoning_effort"},
	} {
		for _, outcome := range []string{"success", "transport-error", "optimize-transport-error"} {
			t.Run(tc.name+"/"+outcome, func(t *testing.T) {
				logFile, err := os.CreateTemp(t.TempDir(), "retry-log")
				if err != nil {
					t.Fatal(err)
				}
				defer logFile.Close()
				previousOutput := log.Writer()
				log.SetOutput(logFile)
				defer log.SetOutput(previousOutput)
				req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
				if outcome == "optimize-transport-error" {
					req.Header.Set("X-Studio-Request-Purpose", "prompt_optimize")
				}
				// 超过探测用的 4096 字节，确保失败回退保留的是完整正文而非片段。
				errorBody := `{"error":{"message":"` + tc.message + `"}}` + strings.Repeat(" ", 4096)
				previous := &trackingReadCloser{readFn: strings.NewReader(errorBody).Read}
				original := &http.Response{StatusCode: tc.status, Header: http.Header{"Content-Type": {"application/json"}}, Body: previous}
				retryBody := &trackingReadCloser{readFn: strings.NewReader("ok").Read}
				retry := &http.Response{StatusCode: http.StatusOK, Body: retryBody}
				route := &byok.BYOKRoute{Provider: model.Provider{ID: "provider", Protocol: tc.protocol}}
				calls := 0
				var nextBody []byte
				resp, body := (&Server{}).executeBYOKWithRetries(req, original, []byte(tc.request), route, "model", "session", "scope", func(next []byte, reason string) (*http.Response, *byokSendError) {
					want := map[string]string{"413": "historical_media", "signature": "thought_signature", "parameter": "unsupported_parameters"}
					if reason != want[tc.name] {
						t.Fatalf("retry reason = %q, want %q", reason, want[tc.name])
					}
					calls++
					if !previous.closed {
						t.Fatal("previous response body is still open when retry starts")
					}
					nextBody = next

					if outcome != "success" {
						return retry, &byokSendError{kind: upstreamErrTransport, err: errors.New("isolated transport failure")}
					}
					return retry, nil
				})
				defer resp.Body.Close()
				if calls != 1 || string(nextBody) == tc.request {
					t.Fatalf("retry calls=%d, request rewritten=%t", calls, string(nextBody) != tc.request)
				}
				wantBody := "ok"
				if outcome == "success" {
					if resp != retry || string(body) != string(nextBody) || retryBody.closed {
						t.Fatal("successful retry was not returned with its open body and rewritten request")
					}
				} else {
					wantBody = errorBody
					if resp != original || resp.StatusCode != tc.status || string(body) != tc.request || !retryBody.closed {
						t.Fatal("failed retry did not release its response and preserve the original response/request")
					}
				}
				raw, err := io.ReadAll(resp.Body)
				if err != nil || string(raw) != wantBody {
					t.Fatalf("response body changed: length=%d want=%d err=%v", len(raw), len(wantBody), err)
				}
				logged, err := os.ReadFile(logFile.Name())
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(string(logged), "isolated transport failure") != (outcome == "transport-error") {
					t.Fatal("retry error logging did not respect request purpose")
				}
			})
		}
	}
}
