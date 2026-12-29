package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/providers"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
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
		for _, opt := range s.assist().ModelOptions(cfg) {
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

func TestBYOKAuxiliaryModelsAfterRestart(t *testing.T) {
	s, paths := newRelayConfigService(t)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) > 1 {
			http.Error(w, "denied", http.StatusForbidden)
			return
		}
		_, _ = io.WriteString(w, `{"data":[
			{"id":"chat","supports_vision":true},
			{"id":"picture","input_modalities":["image"],"output_modalities":["text"]},
			{"id":"draw","input_modalities":["text"],"output_modalities":["image"]}]}`)
	}))
	defer server.Close()
	_, err := QuickUpsertBYOKProvider(s, model.ControlBYOKUpsertRequest{
		ProviderID: "local", Name: "Local", BaseURL: server.URL + "/v1", Protocol: model.ProtocolOpenAIChatCompletions,
		Models: []model.ControlBYOKModelInput{{ID: "chat"}, {ID: "picture"}, {ID: "draw"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	opts := s.GetAiTitleModelOptions()
	if len(opts) != 1 || opts[0].DisplayName != "chat" {
		t.Fatalf("expected only the text-capable chat route, got %+v", opts)
	}
	chatID := opts[0].ID
	config, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	restarted := &StudioService{configStore: config, accountStore: s.accountStore, clientRegistry: s.clientRegistry}
	if !slices.Equal(opts, restarted.GetAiTitleModelOptions()) || !slices.Equal(opts, restarted.GetPromptOptimizeModelOptions()) {
		t.Fatal("restart changed the available auxiliary models")
	}
	if err := restarted.UpdateAiTitleModel(chatID); err != nil {
		t.Errorf("save title: %v", err)
	}
	hud := config.GetComposerConfig()
	hud.OptimizeModel, hud.PredictionModel = chatID, chatID
	if err := restarted.SaveComposerConfig(hud); err != nil {
		t.Errorf("save HUD: %v", err)
	}
	cfg := config.Get()
	if cfg.AITitleModel != chatID || cfg.ComposerHUD.OptimizeModel != chatID || cfg.ComposerHUD.PredictionModel != chatID {
		t.Fatal("auxiliary model selections were not saved")
	}
	if calls.Load() != 1 {
		t.Fatalf("restart or settings validation requested the catalog again: %d calls", calls.Load())
	}
	// 主动刷新时服务商拒绝了访问，不能再回退到已保存的选择。
	if res := restarted.FetchProviderModels(cfg.Providers[0]); res.ErrorMessage == "" {
		t.Fatal("expected catalog refresh to fail")
	}
	if _, err := restarted.assist().SelectTitle(cfg, chatID); err == nil || len(restarted.GetPromptOptimizeModelOptions()) != 0 {
		t.Fatal("failed refresh must invalidate the saved selection")
	}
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
		opt, err := s.assist().SelectPrompt(cfg, id)
		if (err == nil) != (id == "official" || id == "byok-chat") || (opt.GroupName == "BYOK") != (id == "byok-chat") {
			t.Errorf("wrong selection for %q: opt=%+v, err=%v", id, opt, err)
		}
	}
	// 既没有能力信息也没被选过的手工绑定，仍要提示用户确认服务商目录。
	restarted := &StudioService{clientRegistry: s.clientRegistry, configStore: s.configStore, accountStore: s.accountStore, catalogProbe: s.catalogProbe}
	for lang, hint := range map[string]string{"zh-CN": "重新获取模型列表", "en-US": "fetch the model list again"} {
		cfg.Language = lang
		if _, err := restarted.assist().SelectPrompt(cfg, "byok-chat"); err == nil || !strings.Contains(err.Error(), hint) || !strings.Contains(err.Error(), `"on"`) {
			t.Fatalf("restart (%s): want provider recovery hint, got %v", lang, err)
		}
	}
	cfg.ComposerHUD.OptimizeModel = "byok-chat"
	if opt, err := restarted.assist().SelectPrompt(cfg, "byok-chat"); err != nil || opt.GroupName != "BYOK" {
		t.Fatalf("saved selection lost on restart: %+v, %v", opt, err)
	}
	if res := restarted.FetchProviderModels(provider); res.ErrorMessage != "" {
		t.Fatal(res.ErrorMessage)
	}
	if _, err := restarted.assist().SelectPrompt(cfg, "byok-chat"); err != nil {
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
			if _, err := s.assist().SelectPrompt(changed, "byok-chat"); err == nil {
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
		{"id":"legacy","input_modalities":["text","image"],"output_modalities":["text"]},
		{"id":"restricted","input_modalities":["text","image"],"output_modalities":["text"]},
		{"id":"four"},{"id":"five","output_modalities":["text"]},
		{"id":"image-captioner","output_modalities":["text"]}]}`)
	cfg := s.configStore.Get()
	cfg.Language = "en-US"
	cfg.Providers = []model.Provider{p}
	for _, id := range []string{"one", "two", "three", "four", "five", "image-captioner", "legacy", "restricted"} {
		caps := model.ModelCapabilities{Roles: []string{"agent"}, InputModalities: []string{"text"}, OutputModalities: []string{"text"}}
		switch id {
		case "five":
			caps.OutputModalities = []string{"audio"} // 接口不能放宽手动限制
		case "image-captioner":
			caps.OutputModalities = nil // 明确的输出不靠名字判断
		case "legacy":
			// 旧版控制面给对话模型开启视觉时只写了 image，没写输出模态。
			caps.InputModalities, caps.OutputModalities = []string{"image"}, nil
		case "restricted":
			caps.InputModalities = []string{"image"}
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
	if !slices.Equal(ids, []string{"three", "four", "image-captioner", "legacy"}) {
		t.Fatalf("unexpected options %v", ids)
	}
	for _, id := range []string{"one", "two", "five", "restricted"} {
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
	if result := s.FetchProviderModels(p); result.ErrorMessage != "" || !reflect.DeepEqual(s.listings.Models(p), map[string]providers.ListedModel{"old": {}}) {
		t.Fatal("expected initial listing")
	}
	done := make(chan model.ProviderModelCatalogResult, 1)
	go func() { done <- s.FetchProviderModels(p) }()
	<-slow
	failed := s.FetchProviderModels(p)
	close(release)
	if older := <-done; older.ErrorMessage != "" || failed.ErrorMessage == "" || len(s.listings.Models(p)) != 0 {
		t.Fatal("an older success must not restore the listing after a failed refresh")
	}
	if fresh := s.FetchProviderModels(p); fresh.ErrorMessage != "" || !reflect.DeepEqual(s.listings.Models(p), map[string]providers.ListedModel{"new": {}}) {
		t.Fatal("fresh catalog should replace old IDs")
	}
	if empty := s.FetchProviderModels(p); empty.ErrorMessage == "" || len(s.listings.Models(p)) != 0 {
		t.Fatal("empty catalog should withdraw all IDs")
	}
}
