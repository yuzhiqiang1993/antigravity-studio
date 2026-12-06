package proxy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestOfficialCatalogSelectedSourceColdStartAndPassthrough(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
	probe := catalog.NewProbe()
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
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := request()
			if rec.Code != 200 || !strings.Contains(rec.Body.String(), "other-model") || strings.Contains(rec.Body.String(), "primary-model") {
				t.Errorf("selected catalog: %d %s", rec.Code, rec.Body.String())
			}
		}()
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
	t.Cleanup(store.SetDefaultOfficialIdentityRegistry(reg))

	// 1. 通道 2：handleOfficialCatalog 与 handleOfficialCatalogRequest 2xx 时写入身份注册表（含 isInternal），同时保留 !probe.HasData() 保护。
	for _, path := range []string{"/v1internal:fetchAvailableModels", "/v1internal:getAvailableModels", "/v1internal:listAvailableModels"} {
		t.Run("channel2_"+path, func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
			if err := s.configStore.Update(func(cfg *model.AppConfig) error {
				cfg.AccountPoolRelayConfig.Enabled = false
				return nil
			}); err != nil {
				t.Fatal(err)
			}

			probe := catalog.NewProbe()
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
	probe := catalog.NewProbe()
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
	t.Cleanup(store.SetDefaultOfficialIdentityRegistry(reg))
	origVer, origCL := network.CloudCodeHostBuild()
	t.Cleanup(func() {
		network.SetCloudCodeHostVersion(origVer)
		if origCL != "" {
			network.AdvanceCloudCodeHostBuild(origVer, origCL)
		}
	})
	network.SetCloudCodeHostVersion("2.28.0")

	s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
	probe := catalog.NewProbe()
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
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(freshCatalog)),
			Request:    r,
		}, nil
	})}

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
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"models":{"legacy-subset":{"displayName":"Legacy Subset"}}}`)),
			Request:    r,
		}, nil
	})}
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
	s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"models":{"cli-synth":{"displayName":"CLI Synth"}}}`)),
			Request:    r,
		}, nil
	})}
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

func TestOfficialCatalogBootstrapPassthroughBreaksLoginDeadlock(t *testing.T) {
	s := newOfficialRecoverySandbox(t, model.StrategyRoundRobin)
	probe := catalog.NewProbe()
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
	probe := catalog.NewProbe()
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
