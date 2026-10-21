package service

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"sync"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestProviderModels_IncludesDisabledWithoutChangingRouting(t *testing.T) {
	for _, tc := range []struct {
		name     string
		enabledA bool
	}{
		{name: "mixed", enabledA: true},
		{name: "all disabled", enabledA: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			calls := map[string]int{}
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
					t.Errorf("unexpected probe: %s %s", r.Method, r.URL.Path)
					http.Error(w, "unexpected probe", http.StatusBadRequest)
					return
				}
				var request struct {
					Model string `json:"model"`
				}
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Errorf("decode probe: %v", err)
					http.Error(w, "invalid probe", http.StatusBadRequest)
					return
				}
				mu.Lock()
				calls[request.Model]++
				mu.Unlock()
				if request.Model == "model-b" {
					http.Error(w, "fake provider failure", http.StatusServiceUnavailable)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"choices":[]}`))
			}))
			defer upstream.Close()

			paths := store.NewAppDataPaths(t.TempDir())
			configStore, err := store.NewConfigStore(paths)
			if err != nil {
				t.Fatal(err)
			}
			bindings := []model.ProviderModelBinding{
				{BindingID: "a", ProviderConfigID: "p", ProviderModelID: "model-a", Enabled: tc.enabledA},
				{BindingID: "b", ProviderConfigID: "p", ProviderModelID: "model-b", Enabled: false},
				{BindingID: "c", ProviderConfigID: "other", ProviderModelID: "model-c", Enabled: true},
			}
			cfg := model.AppConfig{
				Providers: []model.Provider{
					{ID: "p", Protocol: model.ProtocolOpenAIChatCompletions, BaseURL: upstream.URL, Enabled: true},
					{ID: "other", Protocol: model.ProtocolOpenAIChatCompletions, BaseURL: upstream.URL, Enabled: true},
					{ID: "empty", Protocol: model.ProtocolOpenAIChatCompletions, BaseURL: upstream.URL, Enabled: true},
				},
				ProviderModelBindings: bindings,
				CompressionPolicyAssignments: []model.ModelCompressionPolicyAssignment{{
					TargetType: model.CompressionTargetProviderBinding, TargetID: "b",
					Policy: model.ModelCompressionPolicy{Enabled: true, TokenThreshold: 32000, MaxTokenLimit: 64000, MaxOutputTokens: 4096},
				}},
			}
			for i := range bindings {
				cfg.ModelRouteVariants = append(cfg.ModelRouteVariants, model.ModelRouteVariant{
					VariantID: "variant-" + bindings[i].BindingID, BindingID: &bindings[i].BindingID,
					CatalogModelID: "catalog-" + bindings[i].BindingID, RuntimeModelID: "runtime-" + bindings[i].BindingID,
					Kind: model.ModelVariantDirect, Enabled: true,
				})
			}
			if err := configStore.Save(cfg); err != nil {
				t.Fatal(err)
			}
			beforeMemory, err := json.Marshal(configStore.Get())
			if err != nil {
				t.Fatal(err)
			}
			beforeFile, err := os.ReadFile(paths.ConfigFile())
			if err != nil {
				t.Fatal(err)
			}
			// Avoid NewStudioService: no host discovery, pollers or desktop runtime in this test.
			svc := &StudioService{configStore: configStore}
			results, err := svc.TestProviderModels("p")
			if err != nil {
				t.Fatal(err)
			}
			ids := make([]string, 0, len(results))
			for _, result := range results {
				ids = append(ids, result.BindingID)
				if result.BindingID == "a" && (result.Status != "success" || result.StatusCode != http.StatusOK) {
					t.Errorf("successful probe result = %+v", result)
				}
				if result.BindingID == "b" && (result.Status != "error" || result.StatusCode != http.StatusServiceUnavailable || result.Error == "") {
					t.Errorf("disabled binding failure result = %+v", result)
				}
			}
			if !reflect.DeepEqual(ids, []string{"a", "b"}) {
				t.Errorf("batch binding IDs = %v, want [a b]", ids)
			}
			mu.Lock()
			if !reflect.DeepEqual(calls, map[string]int{"model-a": 1, "model-b": 1}) {
				t.Errorf("upstream calls = %v, want one per binding of p only", calls)
			}
			mu.Unlock()

			for _, providerID := range []string{"empty", "missing"} {
				empty, err := svc.TestProviderModels(providerID)
				if err != nil || empty == nil || len(empty) != 0 {
					t.Errorf("empty batch %q = %v, %v; want non-nil empty results", providerID, empty, err)
				}
			}
			after := configStore.Get()
			afterMemory, err := json.Marshal(after)
			if err != nil {
				t.Fatal(err)
			}
			afterFile, err := os.ReadFile(paths.ConfigFile())
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(beforeMemory, afterMemory) || !bytes.Equal(beforeFile, afterFile) {
				t.Error("probing changed persisted config, binding/route enabled states, IDs or policy assignments")
			}
			for i, wantRoutable := range []bool{tc.enabledA, false, true} {
				_, routeErr := proxy.ResolveExecution(after, &after.ModelRouteVariants[i], proxy.RequestParameterOverrides{})
				if (routeErr == nil) != wantRoutable {
					t.Errorf("binding %s routable = %v, want %v (error: %v)", bindings[i].BindingID, routeErr == nil, wantRoutable, routeErr)
				}
			}
		})
	}
}
