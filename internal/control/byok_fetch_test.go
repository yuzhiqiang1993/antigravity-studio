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
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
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

func TestBYOKReasoningValidatedBeforeBatchSave(t *testing.T) {
	h := newTestControlHarness(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"id":"first","type":"model"},{"id":"second","type":"model"}],"has_more":false}`)
	}))
	defer upstream.Close()
	upsert := func(fields string) Envelope {
		return h.mcpResult(t, "studio_byok_upsert", fmt.Sprintf(`{"name":"reasoning-local","protocol":"anthropic_messages","base_url":%q,"models":[{"id":"first"},{"id":"second","reasoning":true,"output_limit":4096,%s}]}`, upstream.URL, fields))
	}
	read := func() model.AppConfig {
		t.Helper()
		disk, err := store.NewConfigStore(h.paths)
		if err != nil {
			t.Fatal(err)
		}
		return disk.Get()
	}
	invalid := []struct{ field, json, flag, value string }{
		{"reasoning_levels", `"reasoning_levels":["unsupported"]`, "--reasoning-levels", "unsupported"},
		{"auto_reasoning", `"auto_reasoning":"512"`, "--auto-reasoning", "512"},
		{"auto_reasoning", `"auto_reasoning":"4096"`, "--auto-reasoning", "4096"},
	}
	for _, tc := range invalid {
		env := upsert(tc.json)
		if env.OK || env.ErrorCode != "BYOK_UPSERT_FAILED" || !strings.Contains(env.Error, "second") || !strings.Contains(env.Error, tc.field) {
			t.Fatalf("%s 未定位到具体模型和字段：%+v", tc.field, env)
		}
		if cfg := read(); len(cfg.Providers) != 0 || len(cfg.ProviderModelBindings) != 0 {
			t.Fatal("无效批次写入了服务商或部分模型")
		}
	}
	if env := upsert(`"reasoning_levels":["low"],"auto_reasoning":"2048"`); !env.OK {
		t.Fatal(env.Error)
	}
	cfg := read()
	if len(cfg.ProviderModelBindings) != 2 {
		t.Fatal("合法批次未保存两条绑定")
	}
	b := cfg.ProviderModelBindings[1]
	if _, ok := b.Capabilities.Reasoning.Levels["auto"]; b.ProviderModelID != "second" || !ok {
		t.Fatal("未保存合法的 auto 映射")
	}
	for _, tc := range invalid {
		if env := h.cliResult(t, "byok", "model", "update", b.BindingID, tc.flag, tc.value); env.OK || env.ErrorCode != "BYOK_MODEL_UPDATE_FAILED" {
			t.Fatalf("单模型校验与批量不一致：%+v", env)
		}
	}
	if !reflect.DeepEqual(read().ProviderModelBindings, cfg.ProviderModelBindings) {
		t.Fatal("失败的单模型更新改动了绑定")
	}
	if env := h.cliResult(t, "byok", "model", "update", b.BindingID, "--auto-reasoning="); !env.OK {
		t.Fatal(env.Error)
	}
	levels := read().ProviderModelBindings[1].Capabilities.Reasoning.Levels
	if levels["low"] == "" || levels["low"] != b.Capabilities.Reasoning.Levels["low"] {
		t.Fatal("清除 auto 改动了已有档位")
	}
	if _, ok := levels["auto"]; ok {
		t.Fatal("显式空字符串未清除 auto 映射")
	}
}
