package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/quota"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/catalogmgr"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/quotas"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestOfficialCatalogAccountSelectionAndScopedClient(t *testing.T) {

	paths := store.NewAppDataPaths(t.TempDir())
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []model.AccountInfo{
		{ID: "primary", IsActive: true, Profile: model.AccountProfile{Email: "primary@example.com"}, Tokens: model.OAuthTokens{AccessToken: "primary-token"}},
		{ID: "selected", Profile: model.AccountProfile{Email: "selected@example.com"}, Tokens: model.OAuthTokens{AccessToken: "selected-token"}, ProxyConfig: &model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "unused.invalid", Port: 8080}},
	} {
		if err := accounts.SaveAccount(a); err != nil {
			t.Fatal(err)
		}
	}
	registry := network.NewRegistry()
	defer registry.CloseAll()
	s := &StudioService{configStore: cfg, accountStore: accounts, catalogProbe: catalog.NewProbe(network.NewRegistry(), fixtureQuotaUserAgent), clientRegistry: registry, paths: paths}
	s.catalogProbe.SetSourceProvider(func() catalog.Source { return s.catalogResolver().Source() })
	staleEmail := "primary@example.com"
	app := fixtureInstalledApp()
	app.IsRunning, app.ActiveEmail = true, &staleEmail
	s.hostEnv().Observe([]model.HostDetailedStatus{app})
	if source := s.catalogResolver().Source(); source.AccountID != "" {
		t.Fatal("explicit logout was overridden by observed host or primary account")
	}
	if err := s.SyncOfficialModels(); err == nil || !strings.Contains(err.Error(), "未登录") {
		t.Fatalf("missing login fell back to primary: %v", err)
	}
	if err := s.SetOfficialCatalogAccount("missing"); err == nil {
		t.Fatal("accepted unknown account")
	}
	if cfg.Get().OfficialCatalogAccountID != "" {
		t.Fatal("invalid selection persisted")
	}
	if err := s.SetOfficialCatalogAccount("selected"); err != nil {
		t.Fatal(err)
	}
	a, err := s.catalogResolver().Account("app")
	if err != nil || a.ID != "selected" {
		t.Fatalf("selection: %v %v", a, err)
	}
	calls := 0
	registry.GetAPIClient(a).Transport = serviceRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Header.Get("Authorization") != "Bearer selected-token" {
			t.Error("wrong account token")
		}
		body := `{"models":{"selected-model":{"displayName":"Selected"}}}`
		if strings.HasSuffix(r.URL.Path, "loadCodeAssist") {
			body = `{"cloudaicompanionProject":"selected-project"}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})
	if err := s.SyncOfficialModels(); err != nil {
		t.Fatal(err)
	}
	if calls != 2 || !s.catalogProbe.HasData() {
		t.Fatalf("selected client calls=%d", calls)
	}
	// 新进程代次回到零，磁盘缓存只以宿主/账号匹配，再绑定新代次。
	restarted := &StudioService{configStore: cfg, accountStore: accounts, paths: paths, catalogProbe: catalog.NewProbe(network.NewRegistry(), fixtureQuotaUserAgent)}
	restarted.catalogProbe.SetSourceProvider(func() catalog.Source { return restarted.catalogResolver().Source() })
	if options := restarted.GetAiTitleModelOptions(); len(options) != 1 || options[0].ID != "selected-model" {
		t.Fatalf("title fallback did not unwrap matching cache after restart: %+v", options)
	}
	restarted.upstream().LoadCache()
	if raw := restarted.catalogProbe.RawBodyForSource(restarted.catalogResolver().Source()); raw == "" {
		t.Fatal("disk generation was not rebound on restart")
	}
	if err := restarted.SetOfficialCatalogHost("cli"); err != nil {
		t.Fatal(err)
	}
	if len(restarted.GetAiTitleModelOptions()) != 0 {
		t.Fatal("title fallback borrowed another host cache")
	}
	restarted.upstream().LoadCache()
	if restarted.catalogProbe.HasData() {
		t.Fatal("startup restored another host cache")
	}
	if err := restarted.SetOfficialCatalogHost("app"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetOfficialCatalogAccount("primary"); err != nil {
		t.Fatal(err)
	}
	if s.catalogProbe.HasData() {
		t.Fatal("previous account cache remained visible")
	}
	s.upstream().LoadCache()
	if len(s.GetAiTitleModelOptions()) != 0 {
		t.Fatal("title fallback borrowed another account cache")
	}
	if s.catalogProbe.HasData() {
		t.Fatal("previous account disk cache restored")
	}
	if err := cfg.Update(func(c *model.AppConfig) error { c.OfficialCatalogAccountID = "deleted"; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := s.catalogResolver().Account("app"); err == nil {
		t.Fatal("deleted explicit account fell back")
	}
}

func TestSelectedCatalogGatewayMatchesStudioModifiedCatalog(t *testing.T) {

	paths := store.NewAppDataPaths(t.TempDir())
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []model.AccountInfo{
		{ID: "a", Profile: model.AccountProfile{Email: "a@example.com"}, Tokens: model.OAuthTokens{AccessToken: "a-token"}},
		{ID: "b", IsActive: true, Profile: model.AccountProfile{Email: "b@example.com"}, Tokens: model.OAuthTokens{AccessToken: "b-token"}},
	} {
		if err := accounts.SaveAccount(a); err != nil {
			t.Fatal(err)
		}
	}
	bindingID := "binding"
	if err := cfg.Update(func(c *model.AppConfig) error {
		c.AccountPoolRelayConfig.Enabled = true
		c.OfficialCatalogAccountID = "a"
		c.DisabledOfficialCatalogModelIDs = []string{"disabled"}
		c.Providers = []model.Provider{{ID: "provider", Enabled: true, Protocol: model.ProtocolOpenAIChatCompletions}}
		c.ProviderModelBindings = []model.ProviderModelBinding{{BindingID: bindingID, ProviderConfigID: "provider", ProviderModelID: "custom-model", DisplayName: "Custom", Enabled: true, Capabilities: model.ModelCapabilities{Roles: []model.ModelRole{model.ModelRoleAgent}}}}
		c.ModelRouteVariants = []model.ModelRouteVariant{{VariantID: "variant", BindingID: &bindingID, CatalogModelID: "byok-custom", RuntimeModelID: "MODEL_PLACEHOLDER_M900", DisplayName: "Custom", Kind: model.ModelVariantReasoningVariant, Enabled: true}}
		c.CompressionPolicyAssignments = []model.ModelCompressionPolicyAssignment{{TargetType: model.CompressionTargetOfficialCatalog, TargetID: "a-model", Policy: model.ModelCompressionPolicy{Enabled: true, TokenThreshold: 12345, MaxTokenLimit: 24000, Strategy: "CHECKPOINT_STRATEGY_SAME_MODEL"}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	registry := network.NewRegistry()
	registry.Hosts().SetInstalledCloudCodeHosts([]model.HostDetailedStatus{fixtureInstalledApp()})
	defer registry.CloseAll()
	gateway := proxy.NewServer(cfg, accounts, nil, nil, nil, nil)
	s := &StudioService{paths: paths, configStore: cfg, accountStore: accounts, clientRegistry: registry, catalogProbe: catalog.NewProbe(network.NewRegistry(), fixtureQuotaUserAgent), proxyServer: gateway}
	s.catalogProbe.SetSourceProvider(func() catalog.Source { return s.catalogResolver().Source() })
	gateway.SetOfficialCatalogSourceProvider(func() catalog.Source { return s.catalogResolver().Source() })
	gateway.SetOfficialCatalogSync(func(ctx context.Context) error { return s.upstream().Sync(ctx) })
	gateway.SetCatalogProbe(s.catalogProbe)
	gateway.SetClientRegistry(registry)
	// 仅绑定隔离测试的环回空闲端口，不运行真实宿主或连接真实上游。
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	port, err = gateway.Start(port)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = gateway.Stop() })
	const raw = `{"models":{"a-model":{"displayName":"Account A","model":"MODEL_PLACEHOLDER_M401","endpoint":"https://daily-cloudcode-pa.googleapis.com"},"disabled":{"displayName":"Disabled"}}}`
	account, err := s.catalogResolver().Account("app")
	if err != nil {
		t.Fatal(err)
	}
	for iter, body := range []string{raw, `{"response":` + raw + `}`} {
		s.catalogProbe.Clear()
		loadCalls, fetchCalls := 0, 0
		registry.GetAPIClient(account).Transport = serviceRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("Authorization") != "Bearer a-token" {
				t.Error("host B changed selected fetch identity")
			}
			response := body
			if strings.HasSuffix(r.URL.Path, "loadCodeAssist") {
				loadCalls++
				response = `{"cloudaicompanionProject":"a-project"}`
			} else {
				fetchCalls++
			}
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(response))}, nil
		})
		client := &http.Client{Timeout: 5 * time.Second}
		for range 2 {
			req, err := http.NewRequest(http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/v1internal:fetchAvailableModels", port), strings.NewReader(`{"project":"wrong-host-project"}`))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer b-token")
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != 200 {
				t.Fatalf("gateway: %d %s", resp.StatusCode, got)
			}
			actual, err := jsonwire.NormalizeDocument(string(got))
			if err != nil {
				t.Fatal(err)
			}
			expected, err := jsonwire.NormalizeDocument(s.GetOfficialCatalogModified())
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(actual, expected) {
				t.Fatalf("gateway differs from Studio: %s", got)
			}
			if !strings.Contains(string(got), "byok-custom") || strings.Contains(string(got), `"disabled"`) || !strings.Contains(string(got), "12345") || strings.Contains(string(got), "https://daily-cloudcode-pa.googleapis.com") {
				t.Fatalf("missing transformations: %s", got)
			}
			_, enveloped := jsonwire.ViewObject(actual)["response"]
			if enveloped != strings.HasPrefix(body, `{"response"`) {
				t.Fatal("raw/envelope shape changed")
			}
		}
		if fetchCalls != 1 {
			t.Fatalf("warm request fetched upstream: %d fetch calls", fetchCalls)
		}
		if iter == 0 {
			pid, err := accounts.GetCloudCodeProjectID(model.AccountInfo{ID: "a", Profile: model.AccountProfile{Email: "a@example.com"}})
			if err != nil || loadCalls != 1 || pid != "a-project" {
				t.Fatalf("first cold fetch expected loadCalls=1 & persisted project a-project, got loadCalls=%d project=%q", loadCalls, pid)
			}
		} else if loadCalls != 0 {
			t.Fatalf("subsequent cold fetch must reuse persisted CloudCodeProjectID, got loadCalls=%d", loadCalls)
		}
	}
	// 已配置 BYOK 也不能把同步失败伪装成完整目录成功。
	s.catalogProbe.Clear()
	gateway.SetOfficialCatalogSync(func(context.Context) error { return errors.New("isolated unavailable catalog") })
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Post(fmt.Sprintf("http://127.0.0.1:%d/v1internal:fetchAvailableModels", port), "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	failure, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadGateway || strings.Contains(string(failure), "byok-custom") {
		t.Fatalf("sync failure disguised as BYOK-only success: %d %s", resp.StatusCode, failure)
	}
}

func TestOfficialCatalogHostEmailAliasesAndFallback(t *testing.T) {
	observedEmail := " Observed@Example.com "
	for _, host := range []string{"app", "cli", "ide", "vscode", "extension"} {
		t.Run(host, func(t *testing.T) {
			key := host
			if key == "extension" {
				key = "vscode"
			}
			for _, observedType := range []string{key, host} {
				hosts := []model.HostDetailedStatus{{Type: observedType, IsRunning: true, ActiveEmail: &observedEmail}}
				for _, tc := range []struct {
					name   string
					emails map[string]string
					want   string
				}{
					{"present", map[string]string{key: " Current@Example.com ", "app_cli": "other@example.com"}, "current@example.com"},
					{"logged_out", map[string]string{key: "", "app_cli": "other@example.com"}, ""},
					{"blank", map[string]string{key: "  ", "app_cli": "other@example.com"}, ""},
					{"missing", map[string]string{"app_cli": "other@example.com"}, "observed@example.com"},
				} {
					if got := catalogmgr.HostEmail(host, tc.emails, hosts); got != tc.want {
						t.Fatalf("%s observed=%s: got %q want %q", tc.name, observedType, got, tc.want)
					}
				}
				hosts[0].IsRunning = false
				if got := catalogmgr.HostEmail(host, map[string]string{"app_cli": "other@example.com"}, hosts); got != "" {
					t.Fatal("non-running host supplied login")
				}
				hosts[0].IsRunning = true
				hosts[0].ActiveEmail = nil
				if got := catalogmgr.HostEmail(host, nil, hosts); got != "" {
					t.Fatal("missing active email supplied login")
				}
			}
		})
	}
	if got := catalogmgr.HostEmail("app", map[string]string{"app_cli": "other@example.com"}, []model.HostDetailedStatus{{Type: "cli", IsRunning: true, ActiveEmail: &observedEmail}}); got != "" {
		t.Fatal("App borrowed another host login")
	}
}

func TestEnsureOfficialCatalogSingleFlightDiskFallbackAndHostReconcile(t *testing.T) {

	paths := store.NewAppDataPaths(t.TempDir())
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	account := model.AccountInfo{
		ID:      "selected",
		Profile: model.AccountProfile{Email: "selected@example.com"},
		Tokens:  model.OAuthTokens{AccessToken: "selected-token"},
	}
	if err := accounts.SaveAccount(account); err != nil {
		t.Fatal(err)
	}
	registry := network.NewRegistry()
	defer registry.CloseAll()

	s := &StudioService{
		paths:          paths,
		configStore:    cfg,
		accountStore:   accounts,
		clientRegistry: registry,
		catalogProbe:   catalog.NewProbe(network.NewRegistry(), fixtureQuotaUserAgent),
		eventBus:       NewEventBus(),
	}
	s.catalogProbe.SetSourceProvider(func() catalog.Source { return s.catalogResolver().Source() })
	s.hostEnv().Observe([]model.HostDetailedStatus{fixtureInstalledApp()})
	if err := s.SetOfficialCatalogAccount("selected"); err != nil {
		t.Fatal(err)
	}

	var requests atomic.Int32
	registry.GetAPIClient(&account).Transport = serviceRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests.Add(1)
		body := `{"models":{"selected-model":{"displayName":"Selected"}}}`
		if strings.HasSuffix(r.URL.Path, "loadCodeAssist") {
			body = `{"cloudaicompanionProject":"selected-project"}`
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Go(func() {
			errs <- s.EnsureOfficialCatalog()
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("EnsureOfficialCatalog failed: %v", err)
		}
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("concurrent EnsureOfficialCatalog made %d upstream requests, want 2 (single fetch)", got)
	}

	// 热命中时零网络请求。
	if err := s.EnsureOfficialCatalog(); err != nil {
		t.Fatal(err)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("warm EnsureOfficialCatalog made extra upstream requests: %d", got)
	}

	// 清空内存探针后可从匹配的磁盘缓存零请求恢复。
	s.catalogProbe.Clear()
	if err := s.EnsureOfficialCatalog(); err != nil {
		t.Fatal(err)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("disk cache hit made extra upstream requests: %d", got)
	}
	if snap := s.GetOfficialCatalog(); len(snap.Models) != 1 || snap.Models[0].CatalogModelID != "selected-model" {
		t.Fatalf("disk cache recovery mismatch: %+v", snap)
	}

	// 显式选择账号时，宿主变更改进不会覆盖当前已选目录。
	s.upstream().ReconcileAfterHostChange(context.Background())
	if snap := s.GetOfficialCatalog(); len(snap.Models) != 1 || snap.Models[0].CatalogModelID != "selected-model" {
		t.Fatalf("explicit account was cleared on host change: %+v", snap)
	}

	// 切回跟随宿主（且未登录）后对账，应失效旧目录且 GetOfficialCatalog 返回非 nil 空切片。
	if err := s.SetOfficialCatalogAccount(""); err != nil {
		t.Fatal(err)
	}
	s.upstream().ReconcileAfterHostChange(context.Background())
	if snap := s.GetOfficialCatalog(); snap.Models == nil || len(snap.Models) != 0 {
		t.Fatalf("logged-out host reconcile must return non-nil empty models slice, got %#v", snap.Models)
	}
}

func TestCatalogQuotaBackfillSharesIdleSchedule(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, _ := newRelayConfigService(t)
		if err := svc.configStore.Update(func(cfg *model.AppConfig) error {
			cfg.AccountPoolRelayConfig.Enabled = false
			cfg.OfficialCatalogAccountID = "account-a"
			cfg.QuotaBackgroundAutoRefreshEnabled = new(false)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		for _, acc := range svc.accountStore.AccountsSnapshotReadOnly() {
			// 普通轮询尚未到期，只有目录缺少新模型才需要补查。
			if err := svc.accountStore.SaveQuotaSnapshot(acc.ID, model.AccountQuotaSnapshot{
				AccountID: acc.ID, FetchedAt: time.Now().Add(-time.Minute).UnixMilli(),
				Models: []model.ModelQuotaInfo{{ID: "old-model"}},
			}); err != nil {
				t.Fatal(err)
			}
		}
		const raw = `{"models":{"gemini-2.5-pro":{"displayName":"Gemini 2.5 Pro","roles":["agent"]}}}`
		svc.catalogProbe = catalog.NewProbe(svc.clientRegistry, fixtureQuotaUserAgent)
		if err := svc.catalogProbe.SetRawCatalog(raw, nil); err != nil {
			t.Fatal(err)
		}
		second := make(chan struct{})
		var calls atomic.Int32
		svc.clientRegistry.GlobalAPIClient().Transport = serviceRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			if calls.Add(1) == 2 {
				close(second)
			}
			return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
		})
		svc.quotaService = quotas.New(quota.NewFetcher(nil, nil, svc.clientRegistry, fixtureQuotaUserAgent), svc.accountStore, nil, nil, nil)
		wireQuotaPolling(svc)
		svc.initCachedSubServices()
		ctx, _ := svc.lifecycle.BeginStart()
		svc.quotaPoller.Start(ctx)
		defer CloseStudioService(svc)
		upstream := svc.upstream()
		upstream.HostBuildUpdated("2.34.0", "123456")
		upstream.ProxyCatalogUpdated(raw, "account-a")
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if got := calls.Load(); got != 0 {
			t.Fatalf("idle opt-out allowed %d catalog requests", got)
		}
		if err := svc.UpdateQuotaRefreshConfig(true, 900, 1800, true); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if calls.Load() != 0 {
			t.Fatal("enabling idle polling replayed skipped catalog events")
		}
		upstream.ProxyCatalogUpdated(raw, "account-a")
		synctest.Wait()
		if calls.Load() != 1 || svc.quotaPoller.RefreshState("account-a").LastError == "" {
			t.Fatal("source account did not refresh on catalog change")
		}
		upstream.HostBuildUpdated("2.35.0", "123457")
		time.Sleep(3*time.Second - time.Millisecond)
		synctest.Wait()
		if calls.Load() != 1 {
			t.Fatal("build update bypassed the idle gap")
		}
		select {
		case <-second:
		case <-time.After(5*time.Second + time.Millisecond):
			t.Fatal("catalog backfill did not run within 8 seconds")
		}
		synctest.Wait()
		if calls.Load() != 2 || svc.quotaPoller.RefreshState("account-b").LastError == "" {
			t.Fatal("missing or duplicate catalog refresh for the second account")
		}
		upstream.HostBuildUpdated("2.36.0", "123458")
		synctest.Wait()
		if err := svc.UpdateQuotaRefreshConfig(true, 900, 1800, false); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		time.Sleep(9 * time.Second)
		if err := svc.UpdateQuotaRefreshConfig(false, 900, 1800, true); err != nil {
			t.Fatal(err)
		}
		upstream.HostBuildUpdated("2.37.0", "123459")
		synctest.Wait()
		if calls.Load() != 2 {
			t.Fatal("pending or new backfill ignored the idle or master switch")
		}
	})
}

func BenchmarkOfficialCatalogSource(b *testing.B) {
	paths := store.NewAppDataPaths(b.TempDir())
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		b.Fatal(err)
	}
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		b.Fatal(err)
	}
	if err := accounts.SaveAccount(model.AccountInfo{ID: "selected", Profile: model.AccountProfile{Email: "selected@example.com"}, Tags: []string{"work"}, Tokens: model.OAuthTokens{AccessToken: "fixture"}}); err != nil {
		b.Fatal(err)
	}
	if err := cfg.Update(func(draft *model.AppConfig) error { draft.OfficialCatalogAccountID = "selected"; return nil }); err != nil {
		b.Fatal(err)
	}
	s := &StudioService{accountStore: accounts, configStore: cfg}
	s.hostSup.SetObserved([]model.HostDetailedStatus{
		{Type: model.HostTypeApp, IsInstalled: true},
		{Type: model.HostTypeCLI, IsInstalled: true, IsRunning: true},
		{Type: model.HostTypeExtension, IsInstalled: true},
		{Type: model.HostTypeIDE, IsInstalled: true},
	})
	resolver := s.catalogResolver()
	b.ReportAllocs()
	for b.Loop() {
		source := resolver.Source()
		if source.AccountID != "selected" || source.Host != model.HostTypeCLI {
			b.Fatal("unexpected official catalog source")
		}
	}
}

func TestEditorCatalogRefreshesOnBuildChange(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	a := model.AccountInfo{ID: "selected", Profile: model.AccountProfile{Email: "demo@example.invalid"}, Tokens: model.OAuthTokens{AccessToken: "fixture"}}
	if err := accounts.SaveAccount(a); err != nil {
		t.Fatal(err)
	}
	clients := network.NewRegistry()
	defer clients.CloseAll()
	s := &StudioService{configStore: cfg, accountStore: accounts, clientRegistry: clients, paths: paths}
	s.catalogProbe = catalog.NewProbe(clients, s.officialUserAgentProvider)
	s.catalogProbe.SetSourceProvider(s.catalogResolver().Source)
	s.hostEnv().Observe([]model.HostDetailedStatus{
		{Type: model.HostTypeApp, IsInstalled: true, Version: "2.43.1"}, {Type: model.HostTypeCLI, IsInstalled: true, Version: "1.6.7"},
		{Type: model.HostTypeVSCode, IsInstalled: true, Version: "1.14.0"}, {Type: model.HostTypeIDE, IsInstalled: true, Version: "2.10.0"},
	})
	if err := s.SetOfficialCatalogAccount(a.ID); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ host, sub, version string }{{"extension", "vscode", "1.14.0"}, {"ide", "ide", "2.10.0"}} {
		if err := s.SetOfficialCatalogHost(tc.host); err != nil {
			t.Fatal(err)
		}
		old := s.catalogResolver().Source()
		missing := old
		missing.HostBuild = network.CloudCodeHostBuildProfile{}
		if _, err := s.catalogProbe.Fetch(t.Context(), catalog.FetchOptions{Source: missing, AccessToken: "fixture", HTTPClient: &http.Client{Transport: serviceRoundTripFunc(func(*http.Request) (*http.Response, error) {
			t.Fatal("编辑器缺少构建信息时借用了其他宿主")
			return nil, nil
		})}}); !errors.Is(err, network.ErrCloudCodeUserAgentUnavailable) {
			t.Fatal(err)
		}
		const subset = `{"models":{"claude":{"displayName":"Claude"}},"agentModelSorts":[{"groups":[{"modelIds":["claude"]}]}]}`
		catalogmgr.SaveCache(paths, subset, old)
		s.upstream().LoadCache()
		if !s.catalogProbe.HasData() {
			t.Fatal("未载入同源缓存")
		}
		ua := network.CloudCodeUserAgentWithBuild(tc.version, tc.sub, "112233")
		clients.Hosts().ObserveCloudCodeUserAgentForHost(tc.host, ua)
		calls := 0
		clients.GetAPIClient(&a).Transport = serviceRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.UserAgent() != ua || r.Header.Get("Authorization") != "Bearer fixture" {
				t.Fatalf("目录请求的宿主或账号不匹配 %q", r.UserAgent())
			}
			if r.URL.Path == network.CloudCodeLoadCodeAssistPath {
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"cloudaicompanionProject":"fixture-project"}`))}, nil
			}
			if r.URL.Path != network.CloudCodeFetchAvailableModelsPath {
				t.Fatal(r.URL.Path)
			}
			calls++
			const raw = `{"models":{"claude":{"displayName":"Claude"},"gemini":{"displayName":"Gemini"}},"agentModelSorts":[{"groups":[{"modelIds":["gemini","claude"]}]}]}`
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(raw))}, nil
		})
		if err := s.EnsureOfficialCatalog(); err != nil {
			t.Fatal(err)
		}
		if calls != 1 || len(s.GetOfficialCatalog().RoleModelIDs["agent"]) != 2 {
			t.Fatalf("%s 仍在复用旧的目录，实际请求数 %d", tc.host, calls)
		}
		if _, err := s.catalogProbe.ApplyRawCatalogForSource(subset, nil, old); err == nil {
			t.Fatal("接受了过去构建的迟到响应")
		}
		s.catalogProbe.Clear()
		if err := s.EnsureOfficialCatalog(); err != nil || calls != 1 {
			t.Fatal("相同构建未复用缓存", calls, err)
		}
	}
}

func TestCLICatalogRefreshesWhenBuildCLAppearsAndEditorHubPersistsAcrossRestart(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	a := model.AccountInfo{ID: "selected", Profile: model.AccountProfile{Email: "cli@example.invalid"}, Tokens: model.OAuthTokens{AccessToken: "fixture"}}
	if err := accounts.SaveAccount(a); err != nil {
		t.Fatal(err)
	}

	// 1. CLI 原本缺 CL 时缓存了残缺目录，一旦获得本地二进制 CL，必须自动失效旧缓存并用带 cl= 的 UA 重拉。
	clients := network.NewRegistry()
	defer clients.CloseAll()
	s := &StudioService{configStore: cfg, accountStore: accounts, clientRegistry: clients, paths: paths}
	s.catalogProbe = catalog.NewProbe(clients, s.officialUserAgentProvider)
	s.catalogProbe.SetSourceProvider(s.catalogResolver().Source)
	s.hostEnv().Observe([]model.HostDetailedStatus{
		{Type: model.HostTypeCLI, IsInstalled: true, Version: "1.6.7"},
	})
	if err := s.SetOfficialCatalogAccount(a.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.SetOfficialCatalogHost("cli"); err != nil {
		t.Fatal(err)
	}
	staleSource := s.catalogResolver().Source()
	const subset = `{"models":{"claude":{"displayName":"Claude"}},"agentModelSorts":[{"groups":[{"modelIds":["claude"]}]}]}`
	catalogmgr.SaveCache(paths, subset, staleSource)
	s.upstream().LoadCache()
	if !s.catalogProbe.HasData() {
		t.Fatal("未载入旧 CLI 磁盘缓存")
	}

	s.hostEnv().Observe([]model.HostDetailedStatus{
		{
			Type: model.HostTypeCLI, IsInstalled: true, Version: "1.6.7",
			CloudCodeBuild: model.HostCloudCodeBuild{Subclient: "cli", Version: "1.6.7", BuildCL: "1055525670"},
		},
	})
	if s.catalogProbe.HasData() {
		t.Fatal("CLI 补齐 BuildCL 后仍沿用旧残缺内存缓存")
	}
	wantCLIUA := network.CloudCodeUserAgentWithBuild("1.6.7", "cli", "1055525670")
	calls := 0
	clients.GetAPIClient(&a).Transport = serviceRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.UserAgent() != wantCLIUA {
			t.Fatalf("CLI 拉取目录 UA = %q, want %q", r.UserAgent(), wantCLIUA)
		}
		if r.URL.Path == network.CloudCodeLoadCodeAssistPath {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"cloudaicompanionProject":"cli-proj"}`))}, nil
		}
		calls++
		const full = `{"models":{"claude":{"displayName":"Claude"},"gemini-neon":{"displayName":"Gemini Neon"}},"agentModelSorts":[{"groups":[{"modelIds":["gemini-neon","claude"]}]}]}`
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(full))}, nil
	})
	if err := s.EnsureOfficialCatalog(); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || len(s.GetOfficialCatalog().RoleModelIDs["agent"]) != 2 {
		t.Fatalf("CLI 未在补齐 CL 后刷新完整目录: calls=%d", calls)
	}

	// 2. 编辑器 Hub 构建持久化跨重启恢复：安装壳版本匹配时恢复，升级壳版本后自动丢弃。
	reg := store.NewOfficialIdentityRegistry(paths.ModelIdentityCacheFile())
	if !reg.RecordEditorHubBuild("ide", "2.10.0", "hub", "2.43.0", "1055525670") {
		t.Fatal("RecordEditorHubBuild failed")
	}
	restarted := &StudioService{configStore: cfg, accountStore: accounts, clientRegistry: network.NewRegistry(), identities: reg, paths: paths}
	defer restarted.clientRegistry.CloseAll()
	restarted.hostEnv().Observe([]model.HostDetailedStatus{
		{Type: model.HostTypeIDE, IsInstalled: true, Version: "2.10.0"},
	})
	restarted.hostEnv().LoadCachedVersions(store.NewOfficialIdentityRegistry(paths.ModelIdentityCacheFile()))
	wantIDEUA := network.CloudCodeUserAgentWithBuild("2.43.0", "hub", "1055525670")
	if got := restarted.clientRegistry.Hosts().CloudCodeUserAgentForHost("ide", "2.10.0"); got != wantIDEUA {
		t.Fatalf("restarted IDE UA = %q, want %q", got, wantIDEUA)
	}

	upgraded := &StudioService{configStore: cfg, accountStore: accounts, clientRegistry: network.NewRegistry(), identities: reg, paths: paths}
	defer upgraded.clientRegistry.CloseAll()
	upgraded.hostEnv().Observe([]model.HostDetailedStatus{
		{Type: model.HostTypeIDE, IsInstalled: true, Version: "2.11.0"},
	})
	upgraded.hostEnv().LoadCachedVersions(store.NewOfficialIdentityRegistry(paths.ModelIdentityCacheFile()))
	if got := upgraded.clientRegistry.Hosts().CloudCodeUserAgentForHost("ide", "2.11.0"); got != network.CloudCodeUserAgent("2.11.0", "") {
		t.Fatalf("upgraded IDE reused stale hub build: %q", got)
	}
}
