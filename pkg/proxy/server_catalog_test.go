package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestOfficialCatalogPersistsBYOKSlotBeforePublishing(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
	s.SetCatalogProbe(catalog.NewProbe(network.NewRegistry()))
	const oldSlot = "MODEL_PLACEHOLDER_M990"
	binding := model.ProviderModelBinding{BindingID: "b", ProviderConfigID: "p", ProviderModelID: "custom", Enabled: true}
	if err := s.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.Providers = []model.Provider{{ID: "p", Enabled: true}}
		cfg.ProviderModelBindings = []model.ProviderModelBinding{binding}
		cfg.ModelRouteVariants = []model.ModelRouteVariant{{
			VariantID: "v", BindingID: &binding.BindingID, CatalogModelID: "byok-custom", RuntimeModelID: oldSlot, Enabled: true,
		}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	const raw = `{"response":{"models":{"official-new":{"model":"MODEL_PLACEHOLDER_M990","displayName":"Official New","roles":["agent"]}}}}`
	r := httptest.NewRequest(http.MethodPost, "/v1internal:fetchAvailableModels", nil)
	rec := httptest.NewRecorder()
	before := s.configStore.Get()
	s.writeOfficialCatalogSuccess(rec, r, &before, 8321, r.URL.Path, []byte(raw), http.StatusOK, false, catalog.Source{}, nil, nil, false, "")
	after := s.configStore.Get()
	newSlot := after.ModelRouteVariants[0].RuntimeModelID
	if newSlot == oldSlot || !after.CustomRuntimeModelSlots[oldSlot].Retired ||
		after.CustomRuntimeModelSlots[newSlot].ProviderModelID != binding.ProviderModelID {
		t.Fatalf("unexpected stored slot %q with reservations %+v", newSlot, after.CustomRuntimeModelSlots)
	}
	var doc struct {
		Response struct {
			Models map[string]struct{ Model string } `json:"models"`
		} `json:"response"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Response.Models["official-new"].Model != oldSlot || doc.Response.Models["byok-custom"].Model != newSlot {
		t.Fatalf("directory did not publish the committed slots: %s", rec.Body.String())
	}
	s.SetCatalogProbe(catalog.NewProbe(network.NewRegistry())) // 切换来源后也不能恢复被官方占用过的旧槽位。
	if route, ok := byok.ResolveBYOKRouteWithIntent(after, oldSlot, false); ok {
		t.Fatalf("retired slot unexpectedly resolved to %+v", route)
	}
	if route, ok := byok.ResolveBYOKRouteWithIntent(after, newSlot, false); !ok || route.ProviderModelID != binding.ProviderModelID {
		t.Fatalf("published slot unexpectedly resolved to %+v", route)
	}
}

func TestOfficialCatalogSelectedSourceColdStartAndPassthrough(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
	probe := catalog.NewProbe(network.NewRegistry())
	s.SetCatalogProbe(probe)
	source := catalog.Source{Host: "app", AccountID: "other"}
	provider := func() catalog.Source { return source }
	probe.SetSourceProvider(provider)
	s.SetOfficialCatalogSourceProvider(provider)
	status := http.StatusOK
	const upstream = `{"models":{"primary-model":{"displayName":"Primary"}}}`
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Bearer primary-token" {
			t.Error("UI selection changed upstream identity")
		}
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(upstream))}, nil
	})}
	request := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1internal:fetchAvailableModels", strings.NewReader(`{}`))
		req.Header.Set("Authorization", "Bearer primary-token")
		req.Header.Set("User-Agent", "antigravity/hub/2.32.1 (aidev_client)")
		rec := httptest.NewRecorder()
		s.handleOfficialCatalogRequest(rec, req, req.URL.Path)
		return rec
	}
	if rec := request(); rec.Code != http.StatusBadGateway {
		t.Fatal("missing synchronizer must fail explicitly")
	}
	const selected = `{"models":{"other-model":{"displayName":"Other"}}}`
	var syncCalls atomic.Int32
	s.SetOfficialCatalogSync(func(ctx context.Context) error {
		syncCalls.Add(1)
		_, err := probe.ApplyRawCatalogForSource(selected, nil, source)
		return err
	})
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			rec := request()
			if rec.Code != 200 || !strings.Contains(rec.Body.String(), "other-model") || strings.Contains(rec.Body.String(), "primary-model") {
				t.Errorf("selected catalog: %d %s", rec.Code, rec.Body.String())
			}
		})
	}
	wg.Wait()
	if syncCalls.Load() != 1 {
		t.Fatalf("cold starts=%d, want 1", syncCalls.Load())
	}
	request()
	if syncCalls.Load() != 1 {
		t.Fatal("warm cache fetched upstream")
	}
	probe.Clear()
	s.SetOfficialCatalogSync(func(context.Context) error { return errors.New("isolated sync failure") })
	if rec := request(); rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "isolated sync failure") {
		t.Fatalf("failure was hidden: %d %s", rec.Code, rec.Body.String())
	}
	s.SetOfficialCatalogSync(func(context.Context) error {
		if _, err := probe.ApplyRawCatalogForSource(selected, nil, source); err != nil {
			return err
		}
		source = catalog.Source{Host: "cli", AccountID: "new", Generation: 1}
		return nil
	})
	if rec := request(); rec.Code == 200 || strings.Contains(rec.Body.String(), "other-model") {
		t.Fatal("source switch served old catalog")
	}
	// 调度关闭：不调用 Studio 同步，仍以宿主 token 直通；失败不借用选定目录。
	if _, err := probe.ApplyRawCatalogForSource(selected, nil, source); err != nil {
		t.Fatal(err)
	}
	s.SetOfficialCatalogSync(func(context.Context) error { t.Error("disabled relay called selected sync"); return nil })
	if err := s.configStore.Update(func(c *model.AppConfig) error { c.AccountPoolRelayConfig.Enabled = false; return nil }); err != nil {
		t.Fatal(err)
	}
	if rec := request(); rec.Code != 200 || !strings.Contains(rec.Body.String(), "primary-model") {
		t.Fatalf("passthrough: %d %s", rec.Code, rec.Body.String())
	}
	status = http.StatusForbidden
	if rec := request(); rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "other-model") {
		t.Fatal("disabled relay borrowed selected catalog")
	}
}

func TestOfficialCatalogLearningPreservesProbeAndResolvesEmptyModels(t *testing.T) {
	reg := store.NewOfficialIdentityRegistry("")

	// 1. 通道 2：handleOfficialCatalog 与 handleOfficialCatalogRequest 2xx 时写入身份注册表（含 isInternal），同时保留 !probe.HasData() 保护。
	for _, path := range []string{"/v1internal:fetchAvailableModels", "/v1internal:getAvailableModels", "/v1internal:listAvailableModels"} {
		t.Run("channel2_"+path, func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
			s.identities = reg
			if err := s.configStore.Update(func(cfg *model.AppConfig) error {
				cfg.AccountPoolRelayConfig.Enabled = false
				return nil
			}); err != nil {
				t.Fatal(err)
			}

			probe := catalog.NewProbe(network.NewRegistry())
			const existingRaw = `{"models":{"app-existing":{"model":"MODEL_PLACEHOLDER_M90","displayName":"App Existing"}}}`
			if err := probe.SetRawCatalog(existingRaw, nil); err != nil {
				t.Fatal(err)
			}
			s.SetCatalogProbe(probe)

			const upstreamCatalog = `{"response":{"models":{
				"gemini-4-argon-medium":{"model":"MODEL_PLACEHOLDER_M418","displayName":"Gemini 4 Argon (Medium)","maxContextWindow":300000},
				"chat_20706":{"model":"MODEL_PLACEHOLDER_M1","canonicalModelId":"gemini-3-flash","displayName":"Internal Chat","isInternal":true}
			}}}`
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": {"application/json"}},
					Body:       io.NopCloser(strings.NewReader(upstreamCatalog)),
					Request:    r,
				}, nil
			})}

			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
			req.Header.Set("Authorization", "Bearer primary-token")
			rec := httptest.NewRecorder()
			if strings.Contains(path, "fetch") {
				s.handleOfficialRequest(rec, req)
			} else {
				s.handleOfficialCatalogRequest(rec, req, path)
			}
			if rec.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if probe.RawBody() != existingRaw {
				t.Fatalf("existing probe cache overwritten: got %s", probe.RawBody())
			}
			if got, ok := reg.LookupPlaceholder("MODEL_PLACEHOLDER_M418"); !ok || got != "gemini-4-argon" {
				t.Fatalf("expected registry to learn M418 -> gemini-4-argon, got %q (ok=%v)", got, ok)
			}
			if got, ok := reg.LookupPlaceholder("MODEL_PLACEHOLDER_M1"); !ok || got != "gemini-3-flash" {
				t.Fatalf("expected registry to learn internal M1 -> gemini-3-flash, got %q (ok=%v)", got, ok)
			}
		})
	}
}

func TestEmptyModelRequestHandlingD3(t *testing.T) {
	// 1. BYOK 缺失 model 且路径无法推断时，直接返回 HTTP 400 model is required。
	s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"messages":[{"role":"user","content":"hi"}]}`))
	rec := httptest.NewRecorder()
	s.handleChatCompletions(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "model is required") {
		t.Fatalf("BYOK empty model = (%d, %q), want 400 model is required", rec.Code, rec.Body.String())
	}

	// 2. 官方链路目录全空时，isAiChat && modelID=="" 返回 HTTP 400。
	offReq := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`))
	offReq.Header.Set("Authorization", "Bearer primary-token")
	offRec := httptest.NewRecorder()
	s.handleOfficialRequest(offRec, offReq)
	if offRec.Code != http.StatusBadRequest || !strings.Contains(offRec.Body.String(), "model is required") {
		t.Fatalf("Official empty catalog/model = (%d, %q), want 400 model is required", offRec.Code, offRec.Body.String())
	}

	// 3. 官方动态默认模型解析顺序：DefaultAgentModelID -> TierGroups 首可用文本模型 -> 最高分非内部文本模型。
	probe := catalog.NewProbe(network.NewRegistry())
	s.SetCatalogProbe(probe)

	if err := probe.SetRawCatalog(`{
		"models":{
			"def-agent":{"displayName":"Default Agent","roles":["agent"]},
			"tier-pro":{"displayName":"Tier Pro","roles":["agent"]}
		},
		"defaultAgentModelId":"def-agent",
		"tieredModelIds":{"pro":["tier-pro"]}
	}`, nil); err != nil {
		t.Fatal(err)
	}
	if got := s.resolveOfficialDefaultModelID(nil); got != "def-agent" {
		t.Fatalf("DefaultAgentModelID priority got %q, want def-agent", got)
	}

	if err := probe.SetRawCatalog(`{
		"models":{
			"model-v1-low":{"displayName":"Model v1 Low","roles":["agent"]},
			"tier-pro":{"displayName":"Tier Pro","roles":["agent"]}
		},
		"tieredModelIds":{"pro":["tier-pro"]}
	}`, nil); err != nil {
		t.Fatal(err)
	}
	if got := s.resolveOfficialDefaultModelID(nil); got != "tier-pro" {
		t.Fatalf("TierGroups priority got %q, want tier-pro", got)
	}

	if err := probe.SetRawCatalog(`{
		"models":{
			"chat_20706":{"displayName":"Internal","isInternal":true,"roles":["agent"]},
			"model-3-image":{"displayName":"Image Only","roles":["image_generation"]},
			"model-2.5-text":{"displayName":"Text 2.5","recommended":true,"roles":["agent"]},
			"model-3.8-text":{"displayName":"Text 3.8","recommended":true,"roles":["agent"]}
		}
	}`, nil); err != nil {
		t.Fatal(err)
	}
	if got := s.resolveOfficialDefaultModelID(nil); got != "model-3.8-text" {
		t.Fatalf("Highest-scored text model got %q, want model-3.8-text", got)
	}
}

func TestOfficialCatalogAuthoritativeOverwriteAndCallback(t *testing.T) {
	reg := store.NewOfficialIdentityRegistry("")

	s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
	s.identities = reg
	clients := network.NewRegistry()
	t.Cleanup(clients.Close)
	clients.Hosts().AdvanceCloudCodeHostBuild("2.28.0", "")
	s.SetClientRegistry(clients)
	setTransport := func(transport http.RoundTripper) {
		clients.GetAPIClient(nil).Transport = transport
		clients.GetGatewayClient(nil).Transport = transport
	}
	probe := catalog.NewProbe(network.NewRegistry())
	if err := probe.SetRawCatalog(`{"models":{"stale-model":{"model":"MODEL_PLACEHOLDER_M90","displayName":"Stale Model"}}}`, nil); err != nil {
		t.Fatal(err)
	}
	s.SetCatalogProbe(probe)

	var callbackBody, callbackAccount string
	s.SetOnOfficialCatalogUpdated(func(rawBody, accountID string) {
		callbackBody = rawBody
		callbackAccount = accountID
	})
	var observedVer, observedCL string
	s.SetOnOfficialHostBuildUpdated(func(version, buildCL string) {
		observedVer = version
		observedCL = buildCL
	})

	const freshCatalog = `{"response":{"models":{"agent-synth-argon":{"model":"MODEL_PLACEHOLDER_M990","displayName":"Agent Synth (Argon)","roles":["agent"]}}}}`
	setTransport(recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(freshCatalog)),
			Request:    r,
		}, nil
	}))

	req := httptest.NewRequest(http.MethodPost, "/v1internal:fetchAvailableModels", strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer primary-token")
	req.Header.Set("User-Agent", "antigravity/hub/2.32.1 (aidev_client; os_type=darwin; arch=arm64; cl=900123456)")
	rec := httptest.NewRecorder()
	s.handleOfficialRequest(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if observedVer != "2.32.1" || observedCL != "900123456" {
		t.Fatalf("observed host build = (%q, %q), want (2.32.1, 900123456)", observedVer, observedCL)
	}
	if regVer, regCL := reg.CloudCodeHostBuild(); regVer != "2.32.1" || regCL != "900123456" {
		t.Fatalf("registry host build = (%q, %q), want (2.32.1, 900123456)", regVer, regCL)
	}
	models := probe.Models()
	if len(models) != 1 || models[0].CatalogModelID != "agent-synth-argon" {
		t.Fatalf("probe not authoritatively overwritten: %+v", models)
	}
	if callbackAccount != "primary" || callbackBody != freshCatalog {
		t.Fatalf("callback=(%q, %q), want (primary, freshCatalog)", callbackAccount, callbackBody)
	}

	// 非 App 客户端（如旧版 Antigravity IDE）不得覆写权威 App 目录快照或触发回调。
	callbackBody, callbackAccount = "", ""
	setTransport(recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"models":{"legacy-subset":{"displayName":"Legacy Subset"}}}`)),
			Request:    r,
		}, nil
	}))
	ideReq := httptest.NewRequest(http.MethodPost, "/v1internal:fetchAvailableModels", strings.NewReader(`{}`))
	ideReq.Header.Set("Authorization", "Bearer primary-token")
	ideReq.Header.Set("User-Agent", "antigravity/2.7.0 google-api-nodejs-client/9.0.0")
	ideRec := httptest.NewRecorder()
	s.handleOfficialRequest(ideRec, ideReq)
	if ideRec.Code != http.StatusOK {
		t.Fatalf("ide status=%d body=%s", ideRec.Code, ideRec.Body.String())
	}
	modelsAfterIDE := probe.Models()
	if len(modelsAfterIDE) != 1 || modelsAfterIDE[0].CatalogModelID != "agent-synth-argon" {
		t.Fatalf("IDE subset unexpectedly overwrote authoritative catalog: %+v", modelsAfterIDE)
	}
	if callbackAccount != "" || callbackBody != "" {
		t.Fatalf("IDE request should not trigger authoritative catalog callback: (%q, %q)", callbackAccount, callbackBody)
	}

	// 当允许 CLI 作为当前生效宿主时，Antigravity CLI（antigravity/cli/...）应可学习 cl= 并权威刷新目录。
	s.SetOfficialCatalogHostProvider(func() model.HostType { return model.HostTypeCLI })
	cliReq := httptest.NewRequest(http.MethodPost, "/v1internal:fetchAvailableModels", strings.NewReader(`{}`))
	cliReq.Header.Set("Authorization", "Bearer primary-token")
	cliReq.Header.Set("User-Agent", "antigravity/cli/1.5.9 (aidev_client; cl=900333444)")
	setTransport(recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"models":{"cli-synth":{"displayName":"CLI Synth"}}}`)),
			Request:    r,
		}, nil
	}))
	cliRec := httptest.NewRecorder()
	s.handleOfficialRequest(cliRec, cliReq)
	if cliRec.Code != http.StatusOK {
		t.Fatalf("cli status=%d body=%s", cliRec.Code, cliRec.Body.String())
	}
	if modelsAfterCLI := probe.Models(); len(modelsAfterCLI) != 1 || modelsAfterCLI[0].CatalogModelID != "cli-synth" {
		t.Fatalf("CLI authoritative refresh failed: %+v", modelsAfterCLI)
	}
	if builds := reg.CloudCodeHostBuilds(); builds["cli"].BuildCL != "900333444" {
		t.Fatalf("CLI build CL not recorded: %+v", builds)
	}
}

func TestCatalogObservesOnlyMatchingEditorBuild(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
	clients := network.NewRegistry()
	defer clients.CloseAll()
	s.SetClientRegistry(clients)
	owner := ""
	s.SetClientSourceResolver(requestctx.ClientSourceDetectors{ResolveConnClientFn: func(string, string) string { return owner }})
	for _, tc := range []struct{ host, sub, version, other string }{
		{"VS Code", "extension", "1.14.0", "Antigravity IDE"},
		{"Antigravity IDE", "ide", "2.10.0", "VS Code"},
	} {
		ua := network.CloudCodeUserAgentWithBuild(tc.version, tc.sub, "45123")
		r := withTestHostConnection(httptest.NewRequest(http.MethodPost, network.CloudCodeFetchAvailableModelsPath, nil))
		r.Header.Set("User-Agent", ua)
		if got := s.detectClientSource(r); got != tc.host {
			t.Fatalf("source %q, want %q", got, tc.host)
		}
		for _, owner = range []string{"", tc.other, tc.host} {
			s.observeIncomingCloudCodeUserAgent(r)
			if got := clients.Hosts().CloudCodeUserAgentForHost(tc.host, ""); (got == ua) != (owner == tc.host) {
				t.Fatalf("owner=%q client=%q build=%q", owner, tc.host, got)
			}
		}
	}
}

func TestOfficialCatalogBootstrapPassthroughBreaksLoginDeadlock(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
	probe := catalog.NewProbe(network.NewRegistry())
	s.SetCatalogProbe(probe)
	source := catalog.Source{Host: "app", AccountID: ""}
	provider := func() catalog.Source { return source }
	probe.SetSourceProvider(provider)
	s.SetOfficialCatalogSourceProvider(provider)
	s.SetOfficialCatalogSync(func(context.Context) error {
		return errors.New("所选宿主当前未登录账号，请登录或选择已录入账号")
	})

	var seenAuth string
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		seenAuth = r.Header.Get("Authorization")
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"models":{"bootstrap-model":{"displayName":"Bootstrap"}}}`)),
		}, nil
	})}

	// 1. 默认未手动固定官方目录账号且宿主账号尚未解析时，携带客户端自身 Token 应透传而非 502 死锁。
	req := httptest.NewRequest(http.MethodPost, "/v1internal:fetchAvailableModels", strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer brand-new-host-token")
	req.Header.Set("User-Agent", "antigravity/hub/2.33.0 (aidev_client; os_type=windows; arch=amd64)")
	rec := httptest.NewRecorder()
	s.handleOfficialCatalogRequest(rec, req, req.URL.Path)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "bootstrap-model") {
		t.Fatalf("expected bootstrap passthrough 200, got %d %s", rec.Code, rec.Body.String())
	}
	if seenAuth != "Bearer brand-new-host-token" {
		t.Fatalf("bootstrap passthrough must preserve incoming host token, got %q", seenAuth)
	}
	if probe.HasData() {
		t.Fatal("bootstrap passthrough must not overwrite authoritative catalog cache")
	}

	// 2. 若用户显式固定了 OfficialCatalogAccountID（例如已删除的指定账号），仍须明确返回 502，不得静默回落。
	if err := s.configStore.Update(func(c *model.AppConfig) error {
		c.OfficialCatalogAccountID = "deleted-explicit-account"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	explicitRec := httptest.NewRecorder()
	s.handleOfficialCatalogRequest(explicitRec, req, req.URL.Path)
	if explicitRec.Code != http.StatusBadGateway {
		t.Fatalf("explicit OfficialCatalogAccountID must still fail 502, got %d %s", explicitRec.Code, explicitRec.Body.String())
	}
}

func TestOfficialCatalogIncompleteUpstreamFallsBackToHealthyCache(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
	probe := catalog.NewProbe(network.NewRegistry())
	s.SetCatalogProbe(probe)
	source := catalog.Source{Host: "app", AccountID: "primary"}
	provider := func() catalog.Source { return source }
	probe.SetSourceProvider(provider)
	s.SetOfficialCatalogSourceProvider(provider)

	if err := s.configStore.Update(func(cfg *model.AppConfig) error {
		bindingID := "binding"
		apiKey := "test-key"
		cfg.Providers = []model.Provider{{
			ID: "provider", Name: "Test Provider", Protocol: model.ProtocolOpenAIChatCompletions,
			BaseURL: "https://api.example.com/v1", APIKey: &apiKey, Enabled: true,
		}}
		cfg.ProviderModelBindings = []model.ProviderModelBinding{{
			BindingID: bindingID, ProviderConfigID: "provider", ProviderModelID: "deepseek-chat",
			ProviderVendor: "test", DisplayName: "DeepSeek Chat", Enabled: true,
		}}
		cfg.ModelRouteVariants = []model.ModelRouteVariant{{
			VariantID: "custom/deepseek-chat", BindingID: &bindingID,
			CatalogModelID: "custom/deepseek-chat", RuntimeModelID: "custom/deepseek-chat",
			DisplayName: "DeepSeek Chat", Kind: model.ModelVariantDirect, Enabled: true,
		}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	const healthyRaw = `{"models":{
		"gemini-3-flash":{"displayName":"Gemini 3 Flash"},
		"gemini-2.5-pro":{"displayName":"Gemini 2.5 Pro"},
		"gemini-2.5-flash":{"displayName":"Gemini 2.5 Flash"},
		"gemini-2.5-flash-lite":{"displayName":"Gemini 2.5 Flash Lite"},
		"gemini-3-pro-high":{"displayName":"Gemini 3 Pro High"},
		"gemini-3-pro-low":{"displayName":"Gemini 3 Pro Low"},
		"claude-sonnet-4-5":{"displayName":"Claude Sonnet 4.5"},
		"claude-sonnet-4-5-thinking":{"displayName":"Claude Sonnet 4.5 Thinking"},
		"claude-opus-4-5-thinking":{"displayName":"Claude Opus 4.5 Thinking"},
		"claude-opus-4-6-thinking":{"displayName":"Claude Opus 4.6 Thinking"}
	}}`
	s.SetClientSourceResolver(requestctx.ClientSourceDetectors{ResolveConnClientFn: func(string, string) string { return "Antigravity App" }})
	hostEmail := "primary@example.invalid"
	s.SetHostActiveEmailProvider(func(string) string { return hostEmail })
	const emptyRaw = `{"models":{}}`
	const incompleteRaw = `{"models":{"claude-sonnet-4-5":{"displayName":"Claude Sonnet 4.5"}}}`
	upstream := emptyRaw
	calls := 0
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(upstream)), Request: r}, nil
	})}
	var signals []UpstreamHealthSignal
	s.SetOnUpstreamHealthSignal(func(sig UpstreamHealthSignal) { signals = append(signals, sig) })
	request := func() string {
		t.Helper()
		req := withTestHostConnection(httptest.NewRequest(http.MethodPost, "/v1internal:fetchAvailableModels", strings.NewReader(`{}`)))
		req.Header.Set("User-Agent", "antigravity/hub/2.38.0 (aidev_client)")
		rec := httptest.NewRecorder()
		before := calls
		signals = nil
		s.handleFallback(rec, req)
		if rec.Code != http.StatusOK || calls != before+1 {
			t.Fatalf("status=%d upstream calls=%d body=%s", rec.Code, calls-before, rec.Body.String())
		}
		return rec.Body.String()
	}
	if body := request(); strings.Contains(body, "gemini-3-flash") || probe.HasData() || len(signals) != 0 {
		t.Fatalf("empty first response: %s, signals=%+v", body, signals)
	}
	if _, err := probe.LoadDiskCatalogForSource(healthyRaw, nil, source); err != nil {
		t.Fatal(err)
	}
	for raw, observed := range map[string]int{emptyRaw: 0, `{"response":{"models":{}}}`: 0, incompleteRaw: 1} {
		upstream = raw
		body := request()
		if !strings.Contains(body, "gemini-3-flash") || !strings.Contains(body, "custom/deepseek-chat") || probe.RawBodyForSource(source) != healthyRaw {
			t.Fatalf("failed to serve healthy catalog with BYOK: %s", body)
		}
		if len(signals) != 1 || signals[0].Healthy || signals[0].Kind != model.UpstreamHealthCatalogIncomplete || signals[0].ExpectedCount != 10 || signals[0].ObservedCount != observed {
			t.Fatalf("unexpected health signals: %+v", signals)
		}
	}
	upstream = emptyRaw
	hostEmail = "backup@example.invalid"
	if body := request(); strings.Contains(body, "gemini-3-flash") || len(signals) != 0 {
		t.Fatalf("borrowed another account's baseline: %s, signals=%+v", body, signals)
	}
	hostEmail = "primary@example.invalid"
	if err := s.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.Enabled = false; return nil }); err != nil {
		t.Fatal(err)
	}
	if body := request(); strings.Contains(body, "gemini-3-flash") || len(signals) != 0 || probe.RawBodyForSource(source) != healthyRaw {
		t.Fatalf("disabled relay used healthy baseline: %s, signals=%+v", body, signals)
	}
}

func TestOfficialCatalogRelayProjectsLivePoolQuotaInfo(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyResetFirst)
	if err := s.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig.Enabled = true
		cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	probe := catalog.NewProbe(network.NewRegistry())
	s.SetCatalogProbe(probe)
	source := catalog.Source{Host: "app", AccountID: "primary"}
	provider := func() catalog.Source { return source }
	probe.SetSourceProvider(provider)
	s.SetOfficialCatalogSourceProvider(provider)

	now := time.Now().UTC().Truncate(time.Second)
	staleReset := now.Add(20 * time.Minute).Format(time.RFC3339)
	expiredReset := now.Add(-10 * time.Minute).Format(time.RFC3339)
	freshWeekly := now.Add(5 * 24 * time.Hour)
	fresh5h := now.Add(2 * time.Hour)
	claudeEarlier := now.Add(30 * time.Minute)
	claudeLater := now.Add(90 * time.Minute)
	argonReset := now.Add(4 * time.Hour)

	// 冻结缓存中所有模型均带有旧耗尽 quotaInfo（缺失 remainingFraction 或为 0）。
	frozenCatalog := `{"models":{` +
		`"gemini-3-pro":{"displayName":"Gemini 3 Pro","quotaInfo":{"resetTime":"` + staleReset + `"}},` +
		`"gemini-4-argon":{"displayName":"Gemini 4 Argon","quotaInfo":{"remainingFraction":0,"resetTime":"` + staleReset + `"}},` +
		`"claude-sonnet-4-5":{"displayName":"Claude Sonnet 4.5","quotaInfo":{"remainingFraction":0,"resetTime":"` + staleReset + `"}},` +
		`"gemini-2.5-flash":{"displayName":"Gemini 2.5 Flash","quotaInfo":{"resetTime":"` + expiredReset + `"}},` +
		`"gemini-flash-unknown":{"displayName":"Flash Unknown","quotaInfo":{"resetTime":"` + staleReset + `"}}` +
		`}}`
	if _, err := probe.ApplyRawCatalogForSource(frozenCatalog, nil, source); err != nil {
		t.Fatal(err)
	}
	s.SetOfficialCatalogSync(func(context.Context) error {
		t.Error("warm cache must not refetch upstream during quota projection")
		return nil
	})

	strPtr := func(v string) *string { return &v }
	i64Ptr := func(v int64) *int64 { return &v }
	// primary：Gemini 周 56% / 5h 100%（但 gemini-4-argon 单独无权限或耗尽），Claude 确认耗尽至 T+90m
	// backup：支持 gemini-3-pro（10%）、支持 gemini-4-argon（耗尽至 T+4h）、Claude 确认耗尽至 T+30m
	if err := s.accountStore.SaveQuotaSnapshot("primary", model.AccountQuotaSnapshot{
		AccountID: "primary", FetchedAt: now.UnixMilli(),
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-3-pro", Family: strPtr("gemini"), Window: model.QuotaWindowFiveHour, RemainingFraction: 1.0, ResetTimeIso: strPtr(fresh5h.Format(time.RFC3339)), ResetTimeEpochSeconds: i64Ptr(fresh5h.Unix())},
			{ID: "claude-sonnet-4-5", Family: strPtr("claude"), Window: model.QuotaWindowFiveHour, RemainingFraction: 0, IsExhausted: true, ResetTimeIso: strPtr(claudeLater.Format(time.RFC3339)), ResetTimeEpochSeconds: i64Ptr(claudeLater.Unix())},
		},
		Groups: []model.QuotaGroup{
			{ID: "gemini", Family: "gemini", Buckets: []model.ModelQuotaInfo{
				{ID: "gemini-5h", Family: strPtr("gemini"), Window: model.QuotaWindowFiveHour, RemainingFraction: 1.0, ResetTimeIso: strPtr(fresh5h.Format(time.RFC3339)), ResetTimeEpochSeconds: i64Ptr(fresh5h.Unix())},
				{ID: "gemini-weekly", Family: strPtr("gemini"), Window: model.QuotaWindowWeekly, RemainingFraction: 0.56, ResetTimeIso: strPtr(freshWeekly.Format(time.RFC3339)), ResetTimeEpochSeconds: i64Ptr(freshWeekly.Unix())},
			}},
			{ID: "claude", Family: "claude", Buckets: []model.ModelQuotaInfo{
				{ID: "claude-5h", Family: strPtr("claude"), Window: model.QuotaWindowFiveHour, RemainingFraction: 0, IsExhausted: true, ResetTimeIso: strPtr(claudeLater.Format(time.RFC3339)), ResetTimeEpochSeconds: i64Ptr(claudeLater.Unix())},
			}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.accountStore.SaveQuotaSnapshot("backup", model.AccountQuotaSnapshot{
		AccountID: "backup", FetchedAt: now.UnixMilli(),
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-3-pro", Family: strPtr("gemini"), Window: model.QuotaWindowFiveHour, RemainingFraction: 0.1, ResetTimeIso: strPtr(argonReset.Format(time.RFC3339)), ResetTimeEpochSeconds: i64Ptr(argonReset.Unix())},
			{ID: "gemini-4-argon", Family: strPtr("gemini"), Window: model.QuotaWindowFiveHour, RemainingFraction: 0, IsExhausted: true, ResetTimeIso: strPtr(argonReset.Format(time.RFC3339)), ResetTimeEpochSeconds: i64Ptr(argonReset.Unix())},
			{ID: "claude-sonnet-4-5", Family: strPtr("claude"), Window: model.QuotaWindowFiveHour, RemainingFraction: 0, IsExhausted: true, ResetTimeIso: strPtr(claudeEarlier.Format(time.RFC3339)), ResetTimeEpochSeconds: i64Ptr(claudeEarlier.Unix())},
		},
		Groups: []model.QuotaGroup{
			{ID: "claude", Family: "claude", Buckets: []model.ModelQuotaInfo{
				{ID: "claude-5h", Family: strPtr("claude"), Window: model.QuotaWindowFiveHour, RemainingFraction: 0, IsExhausted: true, ResetTimeIso: strPtr(claudeEarlier.Format(time.RFC3339)), ResetTimeEpochSeconds: i64Ptr(claudeEarlier.Unix())},
			}},
		},
	}); err != nil {
		t.Fatal(err)
	}

	fetch := func() map[string]jsonwire.Object {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/v1internal:fetchAvailableModels", strings.NewReader(`{}`))
		req.Header.Set("Authorization", "Bearer primary-token")
		req.Header.Set("User-Agent", "antigravity/hub/2.38.0 (aidev_client)")
		rec := httptest.NewRecorder()
		s.handleOfficialCatalogRequest(rec, req, req.URL.Path)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		var doc struct {
			Models map[string]jsonwire.Object `json:"models"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal: %v body=%s", err, rec.Body.String())
		}
		return doc.Models
	}

	models := fetch()
	// 1. 池内 primary 有 Gemini 56%/5h 100%：解除冻结缓存锁死，下发 0.56 与最新周重置时间，不污染原始 probe 缓存。
	qPro := models["gemini-3-pro"].Object("quotaInfo")
	if got, ok := qPro.Float("remainingFraction"); !ok || math.Abs(got-0.56) > 1e-6 {
		t.Fatalf("gemini-3-pro remainingFraction = %v, want 0.56", qPro)
	}
	if got := qPro.Text("resetTime"); got != freshWeekly.Format(time.RFC3339) {
		t.Fatalf("gemini-3-pro resetTime = %q, want %q", got, freshWeekly.Format(time.RFC3339))
	}
	if probe.RawBodyForSource(source) != frozenCatalog {
		t.Fatal("quota projection must not mutate probe rawBody")
	}

	// 2. 精确模型权限隔离：primary 无 gemini-4-argon 权限，仅 backup 支持且耗尽至 argonReset → 不借用 primary 的 56%。
	qArgon := models["gemini-4-argon"].Object("quotaInfo")
	if got, ok := qArgon.Float("remainingFraction"); !ok || got != 0 {
		t.Fatalf("gemini-4-argon remainingFraction = %v, want 0", qArgon)
	}
	if got := qArgon.Text("resetTime"); got != argonReset.Format(time.RFC3339) {
		t.Fatalf("gemini-4-argon resetTime = %q, want %q", got, argonReset.Format(time.RFC3339))
	}

	// 3. 全池确认耗尽：claude-sonnet-4-5 取全池最早恢复时间（backup 的 T+30m 而非 primary 的 T+90m）。
	qClaude := models["claude-sonnet-4-5"].Object("quotaInfo")
	if got, ok := qClaude.Float("remainingFraction"); !ok || got != 0 {
		t.Fatalf("claude-sonnet-4-5 remainingFraction = %v, want 0", qClaude)
	}
	if got := qClaude.Text("resetTime"); got != claudeEarlier.Format(time.RFC3339) {
		t.Fatalf("claude-sonnet-4-5 resetTime = %q, want earliest %q", got, claudeEarlier.Format(time.RFC3339))
	}

	// 4. 已过重置时刻和缺少有效额度证据都保持未知，且保留模型条目。
	if err := s.accountStore.SaveQuotaSnapshot("backup", model.AccountQuotaSnapshot{
		AccountID: "backup", FetchedAt: now.UnixMilli(),
		Models: []model.ModelQuotaInfo{{ID: "gemini-flash-unknown", Window: model.QuotaWindowUnknown}},
	}); err != nil {
		t.Fatal(err)
	}
	models = fetch()
	for _, id := range []string{"gemini-2.5-flash", "gemini-flash-unknown"} {
		item := models[id]
		if item == nil {
			t.Fatalf("missing model %s", id)
		}
		if q, present := item["quotaInfo"]; present {
			t.Fatalf("%s: expected unknown quota, got %v", id, q)
		}
	}

	// 5. 调度关闭时直通上游原样返回，不做账号池配额投影。
	upstreamExhausted := `{"models":{"gemini-3-pro":{"displayName":"Gemini 3 Pro","quotaInfo":{"resetTime":"` + staleReset + `"}}}}`
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(upstreamExhausted)),
			Request:    r,
		}, nil
	})}
	if err := s.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig.Enabled = false
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	disabledModels := fetch()
	qDisabled := disabledModels["gemini-3-pro"].Object("quotaInfo")
	if _, hasFrac := qDisabled["remainingFraction"]; hasFrac {
		t.Fatalf("disabled relay must passthrough upstream quotaInfo untouched, got %v", qDisabled)
	}
	if got := qDisabled.Text("resetTime"); got != staleReset {
		t.Fatalf("disabled relay resetTime = %q, want %q", got, staleReset)
	}
}

func TestHandleSelectedOfficialCatalogReconcilesBYOKConflictAndPreservesObservedIDsOnSourceSwitch(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
	probe := catalog.NewProbe(network.NewRegistry())
	s.SetCatalogProbe(probe)

	sourceA := catalog.Source{Host: "app", AccountID: "primary", Generation: 1}
	sourceB := catalog.Source{Host: "cli", AccountID: "backup", Generation: 2}
	currentSource := sourceA
	provider := func() catalog.Source { return currentSource }
	probe.SetSourceProvider(provider)
	s.SetOfficialCatalogSourceProvider(provider)

	const conflictSlot = "MODEL_PLACEHOLDER_M990"
	binding := model.ProviderModelBinding{BindingID: "b", ProviderConfigID: "p", ProviderModelID: "custom", Enabled: true}
	if err := s.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig.Enabled = true
		cfg.Providers = []model.Provider{{ID: "p", Enabled: true}}
		cfg.ProviderModelBindings = []model.ProviderModelBinding{binding}
		cfg.ModelRouteVariants = []model.ModelRouteVariant{{
			VariantID: "v", BindingID: &binding.BindingID, CatalogModelID: "byok-custom", RuntimeModelID: conflictSlot, Enabled: true,
		}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// 来源 A 包含占用 M990 的官方模型；走默认调度路径 handleSelectedOfficialCatalog 时应先对账再构建目录
	if _, err := probe.ApplyRawCatalogForSource(
		`{"response":{"models":{"official-a":{"model":"`+conflictSlot+`","displayName":"Official A","roles":["agent"]}}}}`,
		nil, sourceA,
	); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/v1internal:fetchAvailableModels", strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer primary-token")
	req.Header.Set("User-Agent", "antigravity/hub/2.38.0 (aidev_client)")
	rec := httptest.NewRecorder()
	s.handleOfficialCatalogRequest(rec, req, req.URL.Path)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	after := s.configStore.Get()
	migratedSlot := after.ModelRouteVariants[0].RuntimeModelID
	if migratedSlot == "" || migratedSlot == conflictSlot {
		t.Fatalf("selected catalog did not reconcile conflicting BYOK slot: %q", migratedSlot)
	}
	if !strings.Contains(rec.Body.String(), `"byok-custom"`) || !strings.Contains(rec.Body.String(), migratedSlot) {
		t.Fatalf("selected catalog dropped BYOK model instead of publishing reconciled slot %q: %s", migratedSlot, rec.Body.String())
	}

	// 切换到来源 B（仅含 M991）后，历史上已观测到的 M990 仍须保留在 OfficialRuntimeModelIDs 中
	currentSource = sourceB
	if _, err := probe.ApplyRawCatalogForSource(
		`{"response":{"models":{"official-b":{"model":"MODEL_PLACEHOLDER_M991","displayName":"Official B","roles":["agent"]}}}}`,
		nil, sourceB,
	); err != nil {
		t.Fatal(err)
	}
	observed := probe.OfficialRuntimeModelIDs()
	if !observed[conflictSlot] || !observed["MODEL_PLACEHOLDER_M991"] {
		t.Fatalf("source switch cleared historical officialRuntimeIDs: %+v", observed)
	}
}

func TestEditorHubBuildBoundToVerifiedInstallation(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
	cacheFile := store.NewAppDataPaths(t.TempDir()).ModelIdentityCacheFile()
	s.identities = store.NewOfficialIdentityRegistry(cacheFile)
	clients := network.NewRegistry()
	defer clients.CloseAll()
	s.SetClientRegistry(clients)
	h := clients.Hosts()
	editor := model.HostDetailedStatus{Type: model.HostTypeVSCode, IsInstalled: true, Version: "1.14.0"}
	app := model.HostDetailedStatus{Type: model.HostTypeApp, IsInstalled: true, Version: "2.43.1"}
	h.SetInstalledCloudCodeHosts([]model.HostDetailedStatus{app, editor})
	ua := network.CloudCodeUserAgentWithBuild("2.43.1", "hub", "555")
	h.ObserveCloudCodeUserAgentForHost("app", ua)
	r := withTestHostConnection(httptest.NewRequest(http.MethodPost, network.CloudCodeFetchAvailableModelsPath, nil))
	r.Header.Set("User-Agent", ua)
	r.Header.Set("X-Antigravity-Client", "vscode")
	s.observeIncomingCloudCodeUserAgent(r)
	if got := h.CloudCodeUserAgentForHost("extension", ""); got != network.CloudCodeUserAgent(editor.Version, "") {
		t.Fatalf("未经核实的声明改变了客户端 %s", got)
	}
	s.SetClientSourceResolver(requestctx.ClientSourceDetectors{ResolveConnClientFn: func(string, string) string { return "VS Code" }})
	s.observeIncomingCloudCodeUserAgent(r)
	if persisted := store.NewOfficialIdentityRegistry(cacheFile).CloudCodeHostBuilds()["extension"]; persisted.InstalledVersion != editor.Version || persisted.Version != "2.43.1" || persisted.BuildCL != "555" {
		t.Fatalf("已核实的编辑器 Hub 构建未持久化: %+v", persisted)
	}
	h.SetInstalledCloudCodeHosts([]model.HostDetailedStatus{editor, app})
	if got := h.CloudCodeUserAgentForHost("extension", editor.Version); got != ua {
		t.Fatalf("丢失已核实的 Hub 构建 %s", got)
	}
	editor.Version = "1.15.0"
	h.SetInstalledCloudCodeHosts([]model.HostDetailedStatus{editor, app})
	if got := h.CloudCodeUserAgentForHost("extension", ""); got != network.CloudCodeUserAgent(editor.Version, "") || h.CloudCodeUserAgentForHost("app", "") != ua {
		t.Fatalf("升级后串用了旧构建 %s", got)
	}
}

func TestMatchingVersionEditorHubRequiresConnectionOwner(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
	clients := network.NewRegistry()
	defer clients.CloseAll()
	s.SetClientRegistry(clients)
	const version = "2.10.0"
	profiles := clients.Hosts()
	profiles.SetInstalledCloudCodeHosts([]model.HostDetailedStatus{
		{Type: model.HostTypeApp, IsInstalled: true, Version: "2.43.1"},
		{Type: model.HostTypeIDE, IsInstalled: true, Version: version},
	})
	ua := network.CloudCodeUserAgentWithBuild(version, "hub", "7788")
	r := withTestHostConnection(httptest.NewRequest(http.MethodPost, network.CloudCodeFetchAvailableModelsPath, nil))
	r.Header.Set("User-Agent", ua)
	r.Header.Set("X-Antigravity-Client", "ide")
	owner := ""
	s.SetClientSourceResolver(requestctx.ClientSourceDetectors{ResolveConnClientFn: func(string, string) string { return owner }})
	for _, owner = range []string{"", "Antigravity App", "Antigravity IDE"} {
		if owner == "Antigravity IDE" {
			r.Header.Del("X-Antigravity-Client")
		}
		s.observeIncomingCloudCodeUserAgent(r)
		if got := profiles.CloudCodeUserAgentForHost("ide", ""); (got == ua) != (owner == "Antigravity IDE") {
			t.Errorf("连接归属 %q，编辑器构建 %q", owner, got)
		}
	}
}
