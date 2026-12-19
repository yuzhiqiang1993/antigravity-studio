package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

func TestPromptOptimizeOptionsMergeCatalogAndQuota(t *testing.T) {
	s, _ := newRelayConfigService(t)
	s.catalogProbe = catalog.NewProbe(network.NewRegistry())
	if err := s.catalogProbe.SetRawCatalog(`{"response":{"models":{
		"models/gemini-3-flash-low":{}, "claude-opus":{"recommended":false,"model":"MODEL_PLACEHOLDER_M12"},
		"argon":{"displayName":"Argon"}, "vision-chat":{"inputModalities":["TEXT","IMAGE"],"outputModalities":["TEXT"]},
		"old":{"replacement":"argon"}, "hidden":{"isInternal":true}, "blocked":{"disabled":true},
		"voice":{"outputModalities":["AUDIO"]}, "vectors":{"supportedGenerationMethods":["embedContent"]},
		"draw":{"roles":["image_generation"]}, "opted-out":{}, "no-account":{}
	},"deprecatedModelIds":{"legacy":"argon"}}}`, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.configStore.Update(func(c *model.AppConfig) error {
		c.DisabledOfficialCatalogModelIDs = []string{"models/opted-out"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for id, snap := range map[string]model.AccountQuotaSnapshot{
		"account-a": {Models: []model.ModelQuotaInfo{
			{ID: "claude-opus", Disabled: true}, {ID: "no-account", Disabled: true}, {ID: "quota-only", RuntimeModelID: "wrong-alias"},
			{ID: "old"}, {ID: "hidden"}, {ID: "blocked"}, {ID: "voice"}, {ID: "draw"}, {ID: "legacy"}, {ID: "vectors"},
			{ID: "models/M12"}, {ID: "gemini-4-tiered"}, {ID: "tts-mini"}, {ID: "q-old", IsDeprecated: true},
		}},
		"account-b": {Models: []model.ModelQuotaInfo{{ID: "claude-opus"}}},
		"error":     {IsError: true, Models: []model.ModelQuotaInfo{{ID: "error-only"}, {ID: "argon", Disabled: true}}},
		"forbidden": {IsForbidden: true, Models: []model.ModelQuotaInfo{{ID: "forbidden-only"}}},
	} {
		if err := s.accountStore.SaveQuotaSnapshot(id, snap); err != nil {
			t.Fatal(err)
		}
	}
	opts := s.GetPromptOptimizeModelOptions()

	got := map[string]bool{}
	for _, opt := range opts {
		if got[opt.ID] || opt.GroupName == "BYOK" {
			t.Fatalf("duplicate/non-official option: %+v", opt)
		}
		got[opt.ID] = true
	}
	want := map[string]bool{"gemini-3-flash-low": true, "claude-opus": true, "argon": true, "vision-chat": true, "quota-only": true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", opts, want)
	}
}

func TestPromptOptimizeDefaultByCatalogRole(t *testing.T) {
	s := &StudioService{catalogProbe: catalog.NewProbe(network.NewRegistry())}
	if err := s.catalogProbe.SetRawCatalog(`{"response":{
		"models":{"z-first":{},"z-second":{},"c-query":{},"b-command":{},"a-search":{},"ordinary":{},
			"a-media":{"outputModalities":["IMAGE"]},"a-empty":{"quotaInfo":{"remainingFraction":0}}},
		"commitMessageModelIds":["a-media","a-empty","z-second","z-first"],"mqueryModelIds":["c-query"],
		"commandModelIds":["b-command"],"webSearchModelIds":["a-search"],
		"agentModelSorts":[{"groups":[{"modelIds":["z-second","ordinary"]}]}]
	}}`, nil); err != nil {
		t.Fatal(err)
	}
	// 逐次禁用上一个默认项；最后仍有普通文本项，但不应打上默认标记。
	var cfg model.AppConfig
	for _, want := range [][]string{{"z-first"}, {"z-second"}, {"c-query"}, {"b-command"}, {"a-search"}, nil} {
		var got []string
		for _, opt := range auxiliaryModelOptions(s, cfg) {
			if opt.IsDefault {
				got = append(got, opt.ID)
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("disabled=%v: default IDs=%v, want %v", cfg.DisabledOfficialCatalogModelIDs, got, want)
		}
		cfg.DisabledOfficialCatalogModelIDs = append(cfg.DisabledOfficialCatalogModelIDs, want...)
	}
}

func newOptimizeTestProvider(t *testing.T, id, catalogBody string) model.Provider {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/models" {
			t.Errorf("unexpected BYOK request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, catalogBody)
	}))
	t.Cleanup(srv.Close)
	return model.Provider{ID: id, Enabled: true, Protocol: model.ProtocolOpenAIChatCompletions, BaseURL: srv.URL + "/v1"}
}

func TestPromptOptimizeOptionsUseOnlyAddressableBYOKIDs(t *testing.T) {
	s, _ := newRelayConfigService(t)
	s.catalogProbe = catalog.NewProbe(network.NewRegistry())
	if err := s.catalogProbe.SetRawCatalog(`{"models":{"official":{"displayName":"BYOK (High)"}}}`, nil); err != nil {
		t.Fatal(err)
	}
	provider := newOptimizeTestProvider(t, "on", `{"data":[{"id":"official","display_name":"manual"},{"id":"paint"}]}`)
	other := provider
	other.ID = "other"
	if err := s.configStore.Update(func(c *model.AppConfig) error {
		c.Providers = []model.Provider{provider, other, {ID: "off"}, {ID: "no-url", Enabled: true}}
		c.ProviderModelBindings = []model.ProviderModelBinding{
			{BindingID: "chat", Enabled: true, ProviderConfigID: "on", ProviderModelID: "official"},
			{BindingID: "image", Enabled: true, ProviderConfigID: "on", ProviderModelID: "paint", Capabilities: model.ModelCapabilities{OutputModalities: []string{"IMAGE"}}},
			{BindingID: "off", Enabled: true, ProviderConfigID: "off", ProviderModelID: "provider-off"},
			{BindingID: "unbound", Enabled: true, ProviderConfigID: "on", ProviderModelID: "no-variant"},
			{BindingID: "broken", Enabled: true, ProviderConfigID: "no-url", ProviderModelID: "chat"},
			{BindingID: "manual", Enabled: true, ProviderConfigID: "on", ProviderModelID: "manual"},
			{BindingID: "other", Enabled: true, ProviderConfigID: "other", ProviderModelID: "official"},
		}
		c.ModelRouteVariants = []model.ModelRouteVariant{
			{VariantID: "v1", CatalogModelID: "models/byok-chat", RuntimeModelID: "runtime", BindingID: new("chat"), Enabled: true},
			{VariantID: "collision", CatalogModelID: "official", BindingID: new("chat"), Enabled: true},
			{VariantID: "v2", CatalogModelID: "art", BindingID: new("image"), Enabled: true},
			{VariantID: "v3", CatalogModelID: "missing-provider", BindingID: new("off"), Enabled: true},
			{VariantID: "v4", CatalogModelID: "missing-binding", Enabled: true},
			{VariantID: "v5", CatalogModelID: "missing-upstream", BindingID: new("broken"), Enabled: true},
			{VariantID: "v6", CatalogModelID: "manual", BindingID: new("manual"), Enabled: true},
			{VariantID: "v7", CatalogModelID: "other-provider", BindingID: new("other"), Enabled: true},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if opts := s.GetPromptOptimizeModelOptions(); len(opts) != 1 || opts[0].ID != "official" {
		t.Fatalf("manual bindings should not produce BYOK options: %+v", opts)
	}
	if res := s.FetchProviderModels(provider); res.ErrorMessage != "" {
		t.Fatal(res.ErrorMessage)
	}
	opts := s.GetPromptOptimizeModelOptions()
	if len(opts) != 2 || opts[0].ID != "official" || opts[0].GroupName == "BYOK" || opts[1].ID != "byok-chat" || opts[1].GroupName != "BYOK" {
		t.Fatalf("unexpected options: %+v", opts)
	}
	cfg := s.configStore.Get()
	for _, id := range []string{"byok-chat", "official", "v1", "runtime", "BYOK-CHAT", "no-variant", "manual", "other-provider"} {
		opt, err := selectedOptimizeOption(s, cfg, id)
		if (err == nil) != (id == "official" || id == "byok-chat") || (opt.GroupName == "BYOK") != (id == "byok-chat") {
			t.Errorf("wrong selection for %q: opt=%+v, err=%v", id, opt, err)
		}
	}
	// 同一配置存储，新服务实例不能从 binding 恢复证据。
	restarted := &StudioService{clientRegistry: s.clientRegistry, configStore: s.configStore, accountStore: s.accountStore, catalogProbe: s.catalogProbe}
	for lang, hint := range map[string]string{"zh-CN": "重新获取模型列表", "en-US": "fetch the model list again"} {
		cfg.Language = lang
		if _, err := selectedOptimizeOption(restarted, cfg, "byok-chat"); err == nil || !strings.Contains(err.Error(), hint) || !strings.Contains(err.Error(), `"on"`) {
			t.Fatalf("restart (%s): want provider recovery hint, got %v", lang, err)
		}
	}
	if res := restarted.FetchProviderModels(provider); res.ErrorMessage != "" {
		t.Fatal(res.ErrorMessage)
	}
	if _, err := selectedOptimizeOption(restarted, cfg, "byok-chat"); err != nil {
		t.Fatalf("fresh listing did not restore the saved selection: %v", err)
	}
	for name, change := range map[string]func(*model.Provider){
		"base URL":          func(p *model.Provider) { p.BaseURL += "/new" },
		"models endpoint":   func(p *model.Provider) { p.ModelsEndpoint = new(p.BaseURL + "/other-list") },
		"generate endpoint": func(p *model.Provider) { p.GenerateEndpoint = new(p.BaseURL + "/other-generation") },
		"key":               func(p *model.Provider) { p.APIKey = new("rotated-test-key") },
		"headers":           func(p *model.Provider) { p.HeaderOverrides = map[string]string{"Authorization": "test override"} },
		"protocol":          func(p *model.Provider) { p.Protocol = model.ProtocolAnthropicMessages },
	} {
		t.Run(name, func(t *testing.T) {
			changed := s.configStore.Get()
			change(&changed.Providers[0])
			if _, err := selectedOptimizeOption(s, changed, "byok-chat"); err == nil {
				t.Fatal("BYOK selection accepted after changing catalog source")
			}
		})
	}
}

func TestPromptOptimizeBYOKReportedModalities(t *testing.T) {
	s, _ := newRelayConfigService(t)
	p := newOptimizeTestProvider(t, "p", `{"data":[
		{"id":"one","architecture":{"output_modalities":[" IMAGE "]}},
		{"id":"two","inputModalities":["IMAGE"],"outputModalities":["TEXT"]},
		{"id":"three","modalities":{"input":["text","image"],"output":["text"]}},
		{"id":"four"},{"id":"five","output_modalities":["text"]},
		{"id":"image-captioner","output_modalities":["text"]}]}`)
	cfg := s.configStore.Get()
	cfg.Language = "en-US"
	cfg.Providers = []model.Provider{p}
	for _, id := range []string{"one", "two", "three", "four", "five", "image-captioner"} {
		caps := model.ModelCapabilities{Roles: []string{"agent"}, InputModalities: []string{"text"}, OutputModalities: []string{"text"}}
		switch id {
		case "five":
			caps.OutputModalities = []string{"audio"} // 接口不能放宽手动限制
		case "image-captioner":
			caps.OutputModalities = nil // 明确的输出不靠名字判断
		}
		cfg.ProviderModelBindings = append(cfg.ProviderModelBindings, model.ProviderModelBinding{BindingID: id, ProviderConfigID: p.ID, ProviderModelID: id, Enabled: true, Capabilities: caps})
		cfg.ModelRouteVariants = append(cfg.ModelRouteVariants, model.ModelRouteVariant{VariantID: "v-" + id, CatalogModelID: id, BindingID: new(id), Enabled: true})
	}
	if err := s.configStore.Save(cfg); err != nil {
		t.Fatal(err)
	}
	if res := s.FetchProviderModels(p); res.ErrorMessage != "" {
		t.Fatal(res.ErrorMessage)
	}
	var ids []string
	for _, opt := range s.GetPromptOptimizeModelOptions() {
		ids = append(ids, opt.ID)
	}
	if !slices.Equal(ids, []string{"three", "four", "image-captioner"}) {
		t.Fatalf("unexpected options %v", ids)
	}
	for _, id := range []string{"one", "two", "five"} {
		_, err := s.OptimizePrompt(model.PromptOptimizeRequest{Text: "fixture", ModelID: id})
		if err == nil || !strings.Contains(err.Error(), "no longer available") {
			t.Errorf("%s: want execution rejected by selection, not a refresh hint or upstream error: %v", id, err)
		}
	}
}

func TestPromptOptimizeBYOKRefreshFailsClosed(t *testing.T) {
	s := &StudioService{clientRegistry: network.NewRegistry()}
	t.Cleanup(s.clientRegistry.Close)
	var calls atomic.Int32
	slow, release := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 2:
			close(slow)
			select {
			case <-release:
			case <-r.Context().Done():
			}
		case 3:
			http.Error(w, "denied", http.StatusForbidden)
			return
		case 4:
			_, _ = io.WriteString(w, `{"data":[{"id":"new"}]}`)
			return
		case 5:
			_, _ = io.WriteString(w, `{"data":[]}`)
			return
		}
		_, _ = io.WriteString(w, `{"data":[{"id":"old"}]}`)
	}))
	defer srv.Close()
	p := model.Provider{ID: "p", BaseURL: srv.URL, Protocol: model.ProtocolOpenAIChatCompletions}
	if result := s.FetchProviderModels(p); result.ErrorMessage != "" || !reflect.DeepEqual(s.catalogState.listedProviderModels(p), map[string]listedModel{"old": {}}) {
		t.Fatal("expected initial listing")
	}
	done := make(chan model.ProviderModelCatalogResult, 1)
	go func() { done <- s.FetchProviderModels(p) }()
	<-slow
	failed := s.FetchProviderModels(p)
	close(release)
	if older := <-done; older.ErrorMessage != "" || failed.ErrorMessage == "" || len(s.catalogState.listedProviderModels(p)) != 0 {
		t.Fatal("an older success must not restore the listing after a failed refresh")
	}
	if fresh := s.FetchProviderModels(p); fresh.ErrorMessage != "" || !reflect.DeepEqual(s.catalogState.listedProviderModels(p), map[string]listedModel{"new": {}}) {
		t.Fatal("fresh catalog should replace old IDs")
	}
	if empty := s.FetchProviderModels(p); empty.ErrorMessage == "" || len(s.catalogState.listedProviderModels(p)) != 0 {
		t.Fatal("empty catalog should withdraw all IDs")
	}
}

func TestPromptOptimizeBYOKCredentialsFileRotation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.json")
	p := model.Provider{ID: "file-backed", CredentialsFile: &path}
	if err := os.WriteFile(path, []byte("fixture-a"), 0600); err != nil {
		t.Fatal(err)
	}
	before, ok := providerListingSource(p)
	if !ok {
		t.Fatal("missing initial source")
	}
	if err := os.WriteFile(path, []byte("fixture-b"), 0600); err != nil {
		t.Fatal(err)
	}
	if after, ok := providerListingSource(p); !ok || after == before {
		t.Fatal("in-place credential replacement reused the original source")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, ok := providerListingSource(p); ok {
		t.Fatal("unreadable credentials should not produce a usable source")
	}
}
