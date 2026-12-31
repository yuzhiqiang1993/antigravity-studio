package control

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func TestBYOKFetchCatalogWithoutSavingBindings(t *testing.T) {
	h := fixtureControls(t)
	const secret = "fixture-provider-secret"
	var requests, status atomic.Int32
	status.Store(http.StatusOK)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer "+secret {
			t.Error("catalog request did not use the saved provider endpoint and credential")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(int(status.Load()))
		fmt.Fprintf(w, `{"data":[{"id":"new-model"}],"debug":%q}`, secret)
	}))
	t.Cleanup(upstream.Close)
	provider := model.Provider{ID: "fetch-provider", Name: "Fixture", BaseURL: upstream.URL + "/v1", Protocol: model.ProtocolOpenAIChatCompletions, APIKey: new(secret), Enabled: true}
	bindings := []model.ProviderModelBinding{{BindingID: "existing-binding", ProviderConfigID: provider.ID, ProviderModelID: "saved-model", Enabled: true}}
	if err := h.svc.SaveProviderWithBindings(provider, bindings); err != nil {
		t.Fatal(err)
	}
	before := h.svc.GetConfig()
	if len(before.ProviderModelBindings) != 1 {
		t.Fatal("fixture binding was not saved")
	}
	for _, call := range []func() Envelope{
		func() Envelope { return h.cliResult(t, "byok", "fetch", provider.ID) },
		func() Envelope { return h.mcpResult(t, "studio_byok_fetch", `{"provider_id":"fetch-provider"}`) },
	} {
		status.Store(http.StatusOK)
		env := call()
		var models []model.DiscoveredModelInfo
		if !env.OK || json.Unmarshal(env.Data, &models) != nil || len(models) != 1 || models[0].ID != "new-model" {
			t.Fatalf("catalog fetch failed: %+v", env)
		}
		data, err := json.Marshal(env)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), secret) || strings.Contains(string(data), "raw_body") || strings.Contains(string(data), upstream.URL) {
			t.Fatal("catalog response exposed raw upstream information")
		}
		status.Store(http.StatusUnauthorized)
		env = call()
		data, err = json.Marshal(env)
		if err != nil {
			t.Fatal(err)
		}
		if env.OK || env.ErrorCode != "BYOK_FETCH_FAILED" || strings.Contains(string(data), secret) || strings.Contains(string(data), upstream.URL) {
			t.Fatalf("catalog failure was not reported safely: %+v", env)
		}
	}
	if requests.Load() != 4 || !reflect.DeepEqual(before, h.svc.GetConfig()) {
		t.Fatal("refresh changed saved providers or bindings, or made unexpected requests")
	}
	for _, env := range []Envelope{
		h.cliResult(t, "byok", "fetch"),
		h.cliResult(t, "byok", "fetch", provider.ID, "extra"),
		h.mcpResult(t, "studio_byok_fetch", `{}`),
		h.mcpResult(t, "studio_byok_fetch", `{"provider_id":"missing"}`),
	} {
		if env.OK {
			t.Fatal("catalog fetch accepted an invalid provider selection")
		}
	}
	if requests.Load() != 4 {
		t.Fatal("invalid provider selection reached the upstream")
	}
}

func TestBYOKUpsertRejectsChangesDuringDiscovery(t *testing.T) {
	h := newTestControlHarness(t)
	var changed atomic.Bool
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !changed.Swap(true) {
			if err := h.svc.ToggleCustomModel("existing"); err != nil {
				t.Error(err)
			}
		}
		fmt.Fprint(w, `{"data":[{"id":"new-model"}]}`)
	}))
	defer upstream.Close()
	p := model.Provider{ID: "local", Name: "Local", BaseURL: upstream.URL, Protocol: model.ProtocolOpenAIChatCompletions, Enabled: true}
	b := model.ProviderModelBinding{BindingID: "existing", ProviderConfigID: p.ID, ProviderModelID: "saved-model", Enabled: true}
	if err := h.svc.SaveProviderWithBindings(p, []model.ProviderModelBinding{b}); err != nil {
		t.Fatal(err)
	}
	req := model.ControlBYOKUpsertRequest{ProviderID: p.ID, Models: []model.ControlBYOKModelInput{{ID: "new-model"}}}
	if _, err := service.QuickUpsertBYOKProvider(h.svc, req); !errors.Is(err, service.ErrProviderChanged) {
		t.Fatalf("expected stale provider conflict, got %v", err)
	}
	if got := h.configStore.Get().ProviderModelBindings; len(got) != 1 || got[0].Enabled {
		t.Fatal("stale update overwrote the disabled model or partially saved a new one")
	}
	if _, err := service.QuickUpsertBYOKProvider(h.svc, req); err != nil {
		t.Fatalf("fresh attempt: %v", err)
	}
	if got := h.configStore.Get().ProviderModelBindings; len(got) != 2 || got[0].Enabled {
		t.Fatal("new binding was not appended to the current set")
	}
}
