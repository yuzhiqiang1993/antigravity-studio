package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auxiliary"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestBYOKPromptOptimizeSingleActivity(t *testing.T) {
	for _, tc := range []optimizeActivityCase{
		{"success", 200, `,"usage":{"prompt_tokens":11,"completion_tokens":7,"total_tokens":18}`, 18, true, false},
		{"missing usage", 200, "", -1, false, false},
		{"empty usage", 200, `,"usage":{}`, -1, false, false},
		{"total only", 200, `,"usage":{"total_tokens":18}`, 18, false, false},
		{"explicit zero", 200, `,"usage":{"prompt_tokens":0,"completion_tokens":0,"total_tokens":0}`, 0, true, false},
		{"error", 429, "", -1, false, false},
		{"developer error", 429, "", -1, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			status := tc.status
			const privateError = "private-optimize-prompt secret-test-key"
			logFile, err := os.CreateTemp(t.TempDir(), "proxy-log")
			if err != nil {
				t.Fatal(err)
			}
			defer logFile.Close()
			previousOutput := log.Writer()
			log.SetOutput(logFile)
			defer log.SetOutput(previousOutput)
			captured := make(chan http.Header, 1)
			release := make(chan struct{})
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				captured <- r.Header.Clone()
				select {
				case <-release:
				case <-r.Context().Done():
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				if status != http.StatusOK {
					_, _ = io.WriteString(w, `{"error":{"message":"`+privateError+`"}}`)
					return
				}
				_, _ = io.WriteString(w, `{"model":"provider-model","choices":[{"message":{"role":"assistant","content":"optimized prompt"},"finish_reason":"stop"}]`+tc.usage+`}`)
			}))
			defer upstream.Close()
			var releaseOnce sync.Once
			defer releaseOnce.Do(func() { close(release) })
			svc, _ := newTestStudioServiceForCDP(t)
			cfgStore, activityStore := svc.configStore, svc.activityStore
			server := proxy.NewServer(cfgStore, svc.accountStore, activityStore, svc.accountPool, nil, nil)
			server.SetClientRegistry(svc.clientRegistry)
			server.SetPricingCatalog(store.NewPricingCatalogFromJSON([]byte(`{"provider-model":{"input":1,"output":2}}`)))
			if err := cfgStore.Update(func(cfg *model.AppConfig) error {
				cfg.DeveloperMode = tc.developer
				cfg.Providers = []model.Provider{{ID: "provider", Name: "Test Provider", Protocol: model.ProtocolOpenAIChatCompletions, BaseURL: upstream.URL, APIKey: new("test-key"), Enabled: true}}
				cfg.ProviderModelBindings = []model.ProviderModelBinding{{BindingID: "binding", ProviderConfigID: "provider", ProviderModelID: "provider-model", Enabled: true}}
				cfg.ModelRouteVariants = []model.ModelRouteVariant{{VariantID: "studio-custom-model", BindingID: new("binding"), CatalogModelID: "studio-custom-model", RuntimeModelID: "studio-custom-model", Kind: model.ModelVariantDirect, Enabled: true}}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			port := startAuxiliaryTestProxy(t, server)
			records := make(chan model.ActivityLog, 4)
			activityStore.SetRecordListener(func(log *model.ActivityLog) {
				select {
				case records <- *log:
				default:
				}
			})
			defer activityStore.SetRecordListener(nil)
			waitRecord := func(code int) model.ActivityLog {
				t.Helper()
				timeout := time.After(5 * time.Second)
				for {
					select {
					case item := <-records:
						if item.StatusCode == code {
							return item
						}
					case <-timeout:
						t.Fatalf("missing optimization activity with status %d", code)
					}
				}
			}
			var attempts []auxiliary.PromptOptimizeAttempt
			done := make(chan error, 1)
			go func() {
				_, err := auxiliary.OptimizePrompt(context.Background(), auxiliary.PromptOptimizeRequest{
					Text: "improve this prompt " + strings.Repeat("x", 20*1024), ModelID: "studio-custom-model", ForceLocalProxy: true,
					ConversationID: "opt-conversation", ClientSource: "Antigravity IDE", OperationID: "opt-operation",
					HTTPClient:        svc.clientRegistry.GlobalAPIClient(),
					LocalProxyBaseURL: fmt.Sprintf("http://127.0.0.1:%d", port),
					OnAttempt:         func(a auxiliary.PromptOptimizeAttempt) { attempts = append(attempts, a) },
				})
				done <- err
			}()
			select {
			case headers := <-captured:
				for _, key := range []string{"X-Session-Id", "X-Client-Source", "X-Studio-Request-Purpose", "X-Studio-Operation-Id"} {
					if headers.Get(key) != "" {
						t.Errorf("internal header leaked upstream: %s", key)
					}
				}
				if headers.Get("Authorization") != "Bearer test-key" {
					t.Errorf("provider authentication lost: %v", headers)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("optimization did not reach upstream")
			}
			pending := waitRecord(0)
			assertPurpose := func(item model.ActivityLog) {
				t.Helper()
				if item.SessionID == nil || *item.SessionID != "opt-conversation" || item.ClientSource == nil || *item.ClientSource != "Antigravity IDE" || item.CompressionState == nil || *item.CompressionState != "prompt_optimize" || item.ExtraMetadataJSON == nil {
					t.Fatalf("incorrect optimization attribution: %+v", item)
				}
				var meta jsonwire.Object
				if err := json.Unmarshal([]byte(*item.ExtraMetadataJSON), &meta); err != nil || meta.Text("purpose_subtype") != "prompt_optimize" || meta.Text("prompt_optimize_operation_id") != "opt-operation" {
					t.Fatalf("incorrect optimization metadata: %v, err=%v", meta, err)
				}
			}
			assertPurpose(pending)
			states := server.GetInFlightRegistry().GetActiveSessions()
			if len(states) != 1 || states[0].ActionKind != "prompt_optimize" || states[0].SessionID != "opt-conversation" {
				t.Fatalf("in-flight attribution: %+v", states)
			}
			releaseOnce.Do(func() { close(release) })
			select {
			case err := <-done:
				if (err != nil) != (status != http.StatusOK) {
					t.Fatalf("status=%d err=%v", status, err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("optimization did not complete")
			}
			if len(attempts) != 1 || !attempts[0].LocalProxy || attempts[0].StatusCode != status {
				t.Fatalf("callbacks: %+v", attempts)
			}
			final := waitRecord(status)
			assertPurpose(final)
			page, err := activityStore.QueryLogs(1, 20, "", "", 0)
			if err != nil || len(page.Items) != 1 || final.ID != pending.ID {
				t.Fatalf("duplicate activity: items=%d err=%v", len(page.Items), err)
			}
			assertOptimizeResult(t, tc, page.Items[0], activityStore, logFile, privateError)
		})
	}
}

type optimizeActivityCase struct {
	name      string
	status    int
	usage     string
	wantTotal int
	wantCost  bool
	developer bool
}

func assertOptimizeResult(t *testing.T, tc optimizeActivityCase, final model.ActivityLog, activityStore *store.ActivityStore, logFile *os.File, privateError string) {
	t.Helper()
	if tc.wantTotal < 0 {
		if final.TotalTokens != nil {
			t.Fatalf("unknown total filled: %+v", final)
		}
	} else if final.TotalTokens == nil || *final.TotalTokens != tc.wantTotal {
		t.Fatalf("unexpected tokens: %+v", final)
	}
	var meta jsonwire.Object
	if err := json.Unmarshal([]byte(*final.ExtraMetadataJSON), &meta); err != nil {
		t.Fatal(err)
	}
	_, hasCost := meta["cost_usd"]
	_, hasSavings := meta["savings_usd"]
	if hasCost != tc.wantCost || hasSavings != tc.wantCost || string(meta["pricing_matched"]) != strconv.FormatBool(tc.wantCost) {
		t.Fatalf("unexpected pricing metadata: %v", meta)
	}
	if cost, ok := meta.Float("cost_usd"); tc.name == "explicit zero" && (!ok || cost != 0 || string(meta["cost_lower_bound"]) != "false" || final.InputTokens == nil || *final.InputTokens != 0 || final.OutputTokens == nil || *final.OutputTokens != 0) {
		t.Fatalf("explicit zero lost: row=%+v meta=%v", final, meta)
	}
	if tc.status >= 400 && (final.ErrorSource == nil || *final.ErrorSource != "UPSTREAM_RESPONSE" || final.ErrorMessage == nil || strings.Contains(*final.ErrorMessage, privateError)) {
		t.Fatalf("unsafe or missing error summary: %+v", final)
	}
	logged, err := os.ReadFile(logFile.Name())
	if err != nil || strings.Contains(string(logged), privateError) {
		t.Fatalf("private upstream error reached process log: err=%v", err)
	}
	if final.HasPayload != tc.developer {
		t.Fatalf("unexpected payload presence: %v", final.HasPayload)
	}
	if tc.developer {
		payload, err := activityStore.GetPayload(final.ID)
		if err != nil || payload == nil || payload.RequestBody == nil || len(*payload.RequestBody) != 16*1024 {
			t.Fatalf("developer payload lost its bound: payload=%+v err=%v", payload, err)
		}
	}

}
