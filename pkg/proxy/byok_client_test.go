package proxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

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
				var source, message *string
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
					prepared := prepareBYOKRequest(s.configStore.Get(), body, "custom", ExtractSessionID(req, body), s.officialRuntimeModelIDs())
					status, _ = s.forwardBYOK(recorder, req, body, "custom", stream, "test", "", &source, &message, time.Now(), prepared)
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
