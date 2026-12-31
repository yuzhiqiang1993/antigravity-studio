package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/account"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/inflight"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/accountmgr"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hud"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/providers"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/reports"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/usage"
)

type serviceRoundTripFunc func(*http.Request) (*http.Response, error)

func (f serviceRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func isolateTestHostProcesses(manager *host.HostManager) {
	manager.SetProcessScanner(func(ctx context.Context) ([]host.ProcessSnapshot, error) {
		return nil, ctx.Err()
	})
}

func TestRestartProxyCommitsOnlyBoundPortAndPreservesOldListenerOnFailure(t *testing.T) {
	svc, paths := newRelayConfigService(t)
	server := proxy.NewServer(svc.configStore, svc.accountStore, nil, svc.accountPool, nil, nil)
	svc.proxyServer = server
	t.Cleanup(func() { _ = server.Stop() })

	// 仅占用测试自己的回环端口。目标端口已被占用时应保存顺延后的实际端口。
	occupied := httptest.NewServer(http.NotFoundHandler())
	defer occupied.Close()
	desired := occupied.Listener.Addr().(*net.TCPAddr).Port
	if desired == 65535 {
		t.Skip("no higher fallback port")
	}
	actual, err := svc.RestartProxy(desired)
	if err != nil || actual <= desired || actual > desired+20 || !proxy.IsStudioProxyServing(actual) {
		t.Fatalf("cannot acquire fallback port: desired=%d actual=%d err=%v", desired, actual, err)
	}
	reloaded, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if saved := reloaded.Get().GoProxyPort; saved != actual {
		t.Errorf("saved port %d, want actual listener %d", saved, actual)
	}

	before := svc.GetConfig()
	if err := os.Rename(paths.ConfigFile(), paths.ConfigFile()+".bak"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(paths.ConfigFile(), 0o700); err != nil {
		t.Fatal(err)
	}
	occupied.Close()
	if _, err := svc.RestartProxy(desired); err == nil {
		t.Error("config write failure was reported as success")
	}
	if !proxy.IsStudioProxyServing(actual) || server.GetActualPort() != actual || !reflect.DeepEqual(before, svc.GetConfig()) {
		t.Fatal("failed rebind changed the live gateway or committed config")
	}
	released, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", desired))
	if err != nil {
		t.Fatalf("failed rebind leaked listener: %v", err)
	}
	_ = released.Close()
}

func TestAccountIPCProjectionCredentials(t *testing.T) {
	now := time.Now().Unix()
	cases := []struct {
		name       string
		tokens     model.OAuthTokens
		usable     bool
		hasRefresh bool
	}{
		{"refresh", model.OAuthTokens{RefreshToken: " fixture-refresh ", ExpiryTimestamp: now - 1}, true, true},
		{"access-only", model.OAuthTokens{AccessToken: "fixture-access", ExpiryTimestamp: now + 3600}, true, false},
		{"access-no-expiry", model.OAuthTokens{AccessToken: "fixture-access"}, true, false},
		{"expired-access", model.OAuthTokens{AccessToken: "fixture-access", ExpiryTimestamp: now - 1}, false, false},
		{"host-placeholder", model.OAuthTokens{AccessToken: " host:identity ", ExpiryTimestamp: now + 3600}, false, false},
		{"host-with-refresh", model.OAuthTokens{AccessToken: "host:identity", RefreshToken: "fixture-refresh", ExpiryTimestamp: now + 3600}, true, true},
		{"whitespace", model.OAuthTokens{AccessToken: " \t", RefreshToken: " \n"}, false, false},
		{"missing", model.OAuthTokens{}, false, false},
	}
	paths := store.NewAppDataPaths(t.TempDir())
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accounts := make([]model.AccountInfo, len(cases))
	idToken := "fixture-id-token"
	for i, tc := range cases {
		tokens := tc.tokens
		tokens.IDToken, tokens.TokenType = &idToken, "Bearer"
		accounts[i] = model.AccountInfo{
			ID: tc.name, Profile: model.AccountProfile{Email: tc.name + "@example.invalid"},
			Tags: []string{"fixture"}, Tokens: tokens, HasUsableCredential: !tc.usable, HasRefreshToken: !tc.hasRefresh,
		}
	}
	if err := accountStore.SaveAccounts(accounts); err != nil {
		t.Fatal(err)
	}
	// Reload deliberately stale flags to prove disk state is not the source of truth.
	accountStore, err = store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	svc := &StudioService{accountStore: accountStore, eventBus: NewEventBus()}
	before := accountStore.GetAccounts()
	for name, project := range map[string]func() []model.AccountInfo{
		"get":           svc.GetAccounts,
		"sync":          svc.SyncHostAccounts,
		"event-payload": func() []model.AccountInfo { return accountmgr.ListForIPC(before) },
	} {
		t.Run(name, func(t *testing.T) {
			got := project()
			if len(got) != len(cases) {
				t.Fatalf("accounts=%d, want %d", len(got), len(cases))
			}
			for i, tc := range cases {
				if got[i].HasUsableCredential != tc.usable || got[i].HasUsableCredential != pool.HasUsableCredential(before[i]) {
					t.Errorf("%s: credential projection differs from pool", tc.name)
				}
				if got[i].HasRefreshToken != tc.hasRefresh {
					t.Errorf("%s: refresh-token projection used stale state or untrimmed token", tc.name)
				}
				if got[i].Tokens != (model.OAuthTokens{}) {
					t.Errorf("%s: tokens not redacted", tc.name)
				}
			}
			got[0].Tags[0] = "changed"
			if before[0].Tags[0] != "fixture" || accountStore.GetAccounts()[0].Tags[0] != "fixture" {
				t.Fatal("IPC projection shared caller-owned tags")
			}
			data, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			var payload []struct {
				Usable  *bool `json:"has_usable_credential"`
				Refresh *bool `json:"has_refresh_token"`
			}
			if err := json.Unmarshal(data, &payload); err != nil {
				t.Fatal(err)
			}
			for i, tc := range cases {
				if payload[i].Usable == nil || *payload[i].Usable != tc.usable {
					t.Errorf("%s: missing or incorrect JSON credential flag", tc.name)
				}
				if payload[i].Refresh == nil || *payload[i].Refresh != tc.hasRefresh {
					t.Errorf("%s: missing or incorrect JSON refresh-token flag", tc.name)
				}
			}
			if strings.Contains(string(data), "fixture-") {
				t.Fatal("serialized IPC payload leaked a token")
			}
		})
	}
	for i, tc := range cases {
		t.Run("copy-token/"+tc.name, func(t *testing.T) {
			token, err := svc.GetAccountToken(before[i].ID)
			if !tc.usable {
				if err == nil || token != "" {
					t.Fatalf("unusable credential returned token=%q err=%v", token, err)
				}
				return
			}
			want := strings.TrimSpace(tc.tokens.RefreshToken)
			if want == "" {
				want = strings.TrimSpace(tc.tokens.AccessToken)
			}
			if err != nil || token != want {
				t.Fatalf("copy token=%q want=%q err=%v", token, want, err)
			}
		})
	}
	if token, err := svc.GetAccountToken("unknown"); err == nil || token != "" {
		t.Fatalf("unknown account returned token=%q err=%v", token, err)
	}
	svc.eventBus.EmitAccountListChanged(before)
	svc.eventBus.EmitOAuthCompleted(model.OAuthCompletedEvent{Success: true, Account: &before[0]})
	if !reflect.DeepEqual(before, accounts) || !reflect.DeepEqual(before, accountStore.GetAccounts()) {
		t.Fatal("IPC projection or event modified original accounts")
	}
}

func TestSwitchAccountCloseCancelsWaitingTransaction(t *testing.T) {
	syncer := account.NewHostAccountSyncService(account.NewSystemCredentials(nil), nil, nil, nil)
	if err := syncer.BeginSwitch(context.Background(), true, true); err != nil {
		t.Fatal(err)
	}
	defer syncer.EndSwitch()
	svc := &StudioService{hostAccountSync: syncer}
	result := make(chan error, 1)
	go func() {
		_, err := svc.SwitchAccount(model.AccountSwitchRequest{ApplyToIDE: true})
		result <- err
	}()
	deadline := time.After(time.Second)
	for {
		_, ctx := svc.lifecycle.IsClosedAndContext()
		if ctx != nil {
			break
		}
		select {
		case <-deadline:
			t.Fatal("switch did not register its lifecycle")
		case <-time.After(time.Millisecond):
		}
	}
	closed := make(chan struct{})
	go func() {
		CloseStudioService(svc)
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("Close did not cancel and join the waiting switch")
	}
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatalf("switch lost cancellation: %v", err)
	}
	if _, err := svc.SwitchAccount(model.AccountSwitchRequest{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("closed service accepted a new switch: %v", err)
	}
}

func TestNewStudioServiceConstructionIsInert(t *testing.T) {

	paths := store.NewAppDataPaths(t.TempDir())
	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accountPool := pool.NewAccountPool(
		accountStore,
		pool.WithConfigStore(configStore),
		pool.WithQuotaStore(store.NewAccountQuotaStore(accountStore)),
	)
	bus := NewEventBus()
	pricing := store.NewPricingCatalogFromJSON(nil)
	pricingPath := filepath.Join(paths.RootDir(), "custom-pricing.json")
	if err := os.WriteFile(pricingPath, []byte(`{"vendor/model":{"input":2}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := configStore.Update(func(cfg *model.AppConfig) error {
		cfg.CustomPricingPath = &pricingPath
		cfg.CanonicalModels = []model.CanonicalModel{{CanonicalModelID: "test-model", PricingAliases: []string{"vendor/model"}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	server := &proxy.Server{}

	svc := NewStudioServiceWithDependencies(
		configStore,
		accountStore,
		nil,
		accountPool,
		server,
		StudioServiceDependencies{Paths: paths, EventBus: bus, PricingCatalog: pricing},
	)
	if snapshot := server.GetPricingCatalog(); snapshot == nil {
		t.Fatal("constructor did not publish pricing before proxy startup")
	} else if rate, ok := snapshot.LookupRate("test-model"); !ok || rate.Input != 2 {
		t.Fatalf("constructor ignored configured path/aliases: %+v, %v", rate, ok)
	}
	if closed, ctx := svc.lifecycle.IsClosedAndContext(); closed || ctx != nil || svc.lifecycle.Spawn(true, true, func(context.Context) {}) {
		t.Fatalf("constructor changed lifecycle state: closed=%v ctx=%v", closed, ctx)
	}
	if svc.hostSup.Watcher != nil || svc.hostSup.ReconcilerStop != nil {
		t.Fatal("constructor started host background work")
	}
	if svc.paths != paths || svc.eventBus != bus || svc.pricing.Catalog != pricing {
		t.Fatal("constructor did not retain injected process dependencies")
	}
	if svc.quotaService == nil || svc.quotaService.Refresher == nil || svc.quotaPoller == nil {
		t.Fatal("constructor did not assemble the shared quota refresh pipeline")
	}

	CloseStudioService(svc)

	legacy := NewStudioService(configStore, nil, nil, nil, nil, paths)
	if legacy.paths != paths || legacy.reports.Repository != nil {
		t.Fatal("legacy constructor compatibility or inert construction regressed")
	}
	CloseStudioService(legacy)
}

func TestCustomRuntimeSlotSurvivesRemovalAndRestart(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	svc := &StudioService{configStore: configStore}
	provider := model.Provider{ID: "provider", Protocol: model.ProtocolOpenAIChatCompletions, Enabled: true}
	original := model.ProviderModelBinding{BindingID: "first-binding", ProviderModelID: "original", Enabled: true}
	if err := svc.SaveProviderWithBindings(provider, []model.ProviderModelBinding{original}); err != nil {
		t.Fatal(err)
	}
	first := svc.GetConfig()
	slot := first.ModelRouteVariants[0].RuntimeModelID
	if err := svc.DeleteSingleModel(original.BindingID); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveConfig(first); !errors.Is(err, ErrConfigConflict) {
		t.Fatalf("stale settings save returned %v", err)
	}
	settings := svc.GetConfig()
	settings.CustomRuntimeModelSlots = nil
	if err := svc.SaveConfig(settings); err != nil {
		t.Fatal(err)
	}
	svc.configStore, err = store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	removed := svc.GetConfig()
	if removed.CustomRuntimeModelSlots[slot].ProviderModelID != original.ProviderModelID || len(removed.ModelRouteVariants) != 0 {
		t.Fatalf("removed model or its slot was not restored correctly from disk: %+v", removed.CustomRuntimeModelSlots)
	}

	// 选择与原模型落入同一首选槽位的另一个上游模型。
	hash := model.FNV1a32(provider.ID+"\x00"+original.ProviderModelID) % 200
	other := model.ProviderModelBinding{BindingID: "other-binding", Enabled: true}
	for n := 0; ; n++ {
		other.ProviderModelID = fmt.Sprintf("other-%d", n)
		if model.FNV1a32(provider.ID+"\x00"+other.ProviderModelID)%200 == hash {
			break
		}
	}
	if err := svc.SaveProviderWithBindings(provider, []model.ProviderModelBinding{other}); err != nil {
		t.Fatal(err)
	}
	collision := svc.GetConfig()
	if collision.ModelRouteVariants[0].RuntimeModelID == slot {
		t.Fatalf("another model reused removed slot %q", slot)
	}
	if route, ok := byok.ResolveBYOKRouteWithIntent(collision, slot, true); ok {
		t.Fatalf("removed slot unexpectedly resolved to %+v", route)
	}

	original.BindingID = "new-binding"
	if err := svc.SaveProviderWithBindings(provider, []model.ProviderModelBinding{other, original}); err != nil {
		t.Fatal(err)
	}
	current := svc.GetConfig()
	route, ok := byok.ResolveBYOKRouteWithIntent(current, slot, false)
	if !ok || route.BindingID != original.BindingID || route.ProviderModelID != original.ProviderModelID {
		t.Fatalf("restored slot %q resolved to %+v", slot, route)
	}
}

func TestSaveConfigPublishesMigratedCustomRuntimeSlot(t *testing.T) {
	for _, initialID := range []string{"", "MODEL_PLACEHOLDER_M400", "MODEL_PLACEHOLDER_M990"} {
		t.Run(initialID, func(t *testing.T) {
			paths := store.NewAppDataPaths(t.TempDir())
			cs, err := store.NewConfigStore(paths)
			if err != nil {
				t.Fatal(err)
			}
			svc := &StudioService{configStore: cs}
			cfg := svc.GetConfig()
			binding := model.ProviderModelBinding{BindingID: "b", ProviderConfigID: "p", ProviderModelID: "before", Enabled: true}
			cfg.Providers = []model.Provider{{ID: "p", Protocol: model.ProtocolOpenAIChatCompletions, Enabled: true}}
			cfg.ProviderModelBindings = []model.ProviderModelBinding{binding}
			cfg.ModelRouteVariants = []model.ModelRouteVariant{{
				VariantID: "v", CatalogModelID: "byok-custom", RuntimeModelID: initialID, Kind: model.ModelVariantDirect,
				BindingID: &binding.BindingID, Enabled: true,
			}}
			if err := svc.SaveConfig(cfg); err != nil {
				t.Fatal(err)
			}
			committed := svc.GetConfig()
			if cfg.ModelRouteVariants[0].RuntimeModelID != initialID {
				t.Fatal("save mutated caller's snapshot")
			}
			before := committed.ModelRouteVariants[0].RuntimeModelID
			if before == "" || before == "MODEL_PLACEHOLDER_M400" {
				t.Fatalf("save published unusable runtime ID %q", before)
			}
			committed.ProviderModelBindings[0].ProviderModelID = "after"
			if err := svc.SaveConfig(committed); err != nil {
				t.Fatal(err)
			}
			got := svc.GetConfig()
			after := got.ModelRouteVariants[0].RuntimeModelID
			body, err := catalog.BuildLocalCatalogResponse(&got)
			if err != nil || after == before || !strings.Contains(body, after) || got.CustomRuntimeModelSlots[before].ProviderModelID != "before" {
				t.Fatalf("old=%q new=%q slots=%+v directory=%s err=%v", before, after, got.CustomRuntimeModelSlots, body, err)
			}
			if route, ok := byok.ResolveBYOKRouteWithIntent(got, after, false); !ok || route.ProviderModelID != "after" {
				t.Fatalf("published slot points to %+v", route)
			}
			reopened, err := store.NewConfigStore(paths)
			if err != nil || !reflect.DeepEqual(reopened.Get(), got) {
				t.Fatalf("saved migration changed on reopen: %v", err)
			}
		})
	}
}

func TestSaveSingleProviderModelPreservesSiblingToggleState(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	svc := &StudioService{configStore: configStore}
	provider := model.Provider{ID: "prov-1", Name: "P1", Protocol: model.ProtocolOpenAIChatCompletions, BaseURL: "https://api.example.com/v1", Enabled: true}
	window := int64(128000)
	bindingA := model.ProviderModelBinding{
		BindingID: "bind-a", ProviderConfigID: provider.ID, ProviderModelID: "model-a", DisplayName: "Model A",
		Enabled: true, TokenLimits: model.ModelTokenLimits{ContextWindow: &window},
	}
	bindingB := model.ProviderModelBinding{
		BindingID: "bind-b", ProviderConfigID: provider.ID, ProviderModelID: "model-b", DisplayName: "Model B",
		Enabled: true, TokenLimits: model.ModelTokenLimits{ContextWindow: &window},
	}
	if err := svc.SaveProviderWithBindings(provider, []model.ProviderModelBinding{bindingA, bindingB}); err != nil {
		t.Fatal(err)
	}
	// 后端停用兄弟模型 B（模拟前端尚未收到新快照时即保存模型 A）。
	if err := svc.ToggleCustomModel(bindingB.BindingID); err != nil {
		t.Fatal(err)
	}

	if err := configStore.Update(func(cfg *model.AppConfig) error {
		cfg.Providers[0].Name = "New provider name"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	editedA := bindingA
	editedA.DisplayName = "Model A Renamed"
	if err := svc.SaveSingleProviderModel(editedA); err != nil {
		t.Fatalf("SaveSingleProviderModel: %v", err)
	}
	after := configStore.Get()
	if got := after.Providers[0].Name; got != "New provider name" {
		t.Fatalf("single-model edit overwrote provider: got %q", got)
	}
	var gotA, gotB *model.ProviderModelBinding
	for i := range after.ProviderModelBindings {
		b := &after.ProviderModelBindings[i]
		if b.BindingID == bindingA.BindingID {
			gotA = b
		}
		if b.BindingID == bindingB.BindingID {
			gotB = b
		}
	}
	if gotA == nil || gotA.DisplayName != "Model A Renamed" || !gotA.Enabled {
		t.Fatalf("target binding A not updated properly: %+v", gotA)
	}
	if gotB == nil || gotB.Enabled {
		t.Fatalf("sibling binding B was re-enabled by single-model save: %+v", gotB)
	}
	for _, v := range after.ModelRouteVariants {
		if v.BindingID != nil && *v.BindingID == bindingB.BindingID && v.Enabled {
			t.Fatalf("sibling route variant B was re-enabled: %+v", v)
		}
	}
}

func TestBYOKCompressionDefaultsFollowBindingAndRestore(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	svc := &StudioService{configStore: configStore}
	provider := model.Provider{ID: "provider", Name: "Provider", Protocol: model.ProtocolOpenAIChatCompletions, Enabled: true}
	window := int64(128000)
	binding := model.ProviderModelBinding{
		BindingID: "binding", ProviderConfigID: provider.ID, ProviderModelID: "test-model", DisplayName: "Demo model",
		Enabled: true, TokenLimits: model.ModelTokenLimits{ContextWindow: &window},
	}
	save := func() model.AppConfig {
		t.Helper()
		if err := svc.SaveProviderWithBindings(provider, []model.ProviderModelBinding{binding}); err != nil {
			t.Fatal(err)
		}
		return configStore.Get()
	}
	assignment := func(cfg model.AppConfig) model.ModelCompressionPolicy {
		t.Helper()
		for _, a := range cfg.CompressionPolicyAssignments {
			if a.TargetType == model.CompressionTargetProviderBinding && a.TargetID == binding.BindingID {
				return a.Policy
			}
		}
		t.Fatal("binding compression assignment missing")
		return model.ModelCompressionPolicy{}
	}
	assertCatalog := func(cfg model.AppConfig, want model.ModelCompressionPolicy) {
		t.Helper()
		raw, err := catalog.BuildLocalCatalogResponse(&cfg)
		if err != nil {
			t.Fatal(err)
		}
		var decoded struct {
			Models []struct {
				ModelExperiments struct {
					Experiments map[string]struct {
						StringValue string `json:"stringValue"`
					} `json:"experiments"`
				} `json:"modelExperiments"`
			} `json:"models"`
		}
		if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
			t.Fatal(err)
		}
		if len(decoded.Models) == 0 {
			t.Fatalf("BYOK catalog entry missing: %s", raw)
		}
		payload := decoded.Models[0].ModelExperiments.Experiments["CASCADE_USE_EXPERIMENT_CHECKPOINTER"].StringValue
		var values struct {
			MaxTokenLimit  string `json:"max_token_limit"`
			TokenThreshold string `json:"token_threshold"`
		}
		if err := json.Unmarshal([]byte(payload), &values); err != nil {
			t.Fatalf("catalog checkpoint missing: %s: %v", raw, err)
		}
		if values.MaxTokenLimit != fmt.Sprint(want.MaxTokenLimit) || values.TokenThreshold != fmt.Sprint(want.TokenThreshold) {
			t.Fatalf("catalog policy = %+v, want %+v", values, want)
		}
	}

	cfg := save()
	if got, want := assignment(cfg), *providers.DefaultCompressionPolicy(binding); got != want {
		t.Fatalf("initial default = %+v, want %+v", got, want)
	}
	window = 256000
	cfg = save()
	if got, want := assignment(cfg), *providers.DefaultCompressionPolicy(binding); got != want {
		t.Fatalf("resaved default = %+v, want %+v", got, want)
	}
	assertCatalog(cfg, *providers.DefaultCompressionPolicy(binding))

	// 旧策略超过主模型扣除最大输出后的可用窗口时，仅收敛下发值，保留原配置。
	generationLimit := int64(128000)
	binding.TokenLimits.OutputTokenLimit = &generationLimit
	large := *providers.DefaultCompressionPolicy(binding)
	large.MaxTokenLimit, large.TokenThreshold = 224000, 200000
	if err := svc.SaveCompressionPolicy(model.CompressionTargetProviderBinding, binding.BindingID, &large); err != nil {
		t.Fatal(err)
	}
	cfg = save()
	if got := assignment(cfg); got != large {
		t.Fatalf("existing custom policy overwritten: %+v", got)
	}
	effective := large
	effective.MaxTokenLimit, effective.TokenThreshold = 128000, 111616
	assertCatalog(cfg, effective)
	binding.TokenLimits.OutputTokenLimit = nil

	custom := *providers.DefaultCompressionPolicy(binding)
	custom.TokenThreshold = 9000
	if err := svc.SaveCompressionPolicy(model.CompressionTargetProviderBinding, binding.BindingID, &custom); err != nil {
		t.Fatal(err)
	}
	window = 512000
	cfg = save()
	if got := assignment(cfg); got != custom {
		t.Fatalf("custom policy changed on resave: %+v", got)
	}

	before := configStore.Get()
	window = 110000 // 自定义上限 128000 + 预留 16384，已超出新窗口。
	provider.Name = "unsaved provider"
	err = svc.SaveProviderWithBindings(provider, []model.ProviderModelBinding{binding})
	if err == nil || !strings.Contains(err.Error(), "Demo model") || !strings.Contains(err.Error(), "先调整压缩策略") {
		t.Fatalf("expected actionable model-specific error, got %v", err)
	}
	if got := configStore.Get(); !reflect.DeepEqual(got, before) {
		t.Fatal("rejected save changed in-memory config")
	}
	reloaded, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.Get(); !reflect.DeepEqual(got, before) {
		t.Fatal("rejected save changed persisted config")
	}
	provider.Name = "Provider"
	window = 160000 // 同一自定义策略仍可容纳。
	cfg = save()
	if got := assignment(cfg); got != custom {
		t.Fatalf("valid custom policy changed on window shrink: %+v", got)
	}
	custom.MaxTokenLimit = 200000 // 已存在的越界配置，未变动窗口时不能阻止保存。
	if err := svc.SaveCompressionPolicy(model.CompressionTargetProviderBinding, binding.BindingID, &custom); err != nil {
		t.Fatal(err)
	}
	cfg = save()
	if got := assignment(cfg); got != custom {
		t.Fatalf("unchanged-window policy changed: %+v", got)
	}

	// 旧配置只在绑定内保存策略时，恢复默认必须清理该回落路径。
	if err := configStore.Update(func(c *model.AppConfig) error {
		c.ProviderModelBindings[0].CompressionPolicy = &custom
		c.CompressionPolicyAssignments = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveCompressionPolicy(model.CompressionTargetProviderBinding, binding.BindingID, nil); err != nil {
		t.Fatal(err)
	}
	cfg = configStore.Get()
	if cfg.ProviderModelBindings[0].CompressionPolicy != nil {
		t.Fatal("legacy binding policy still shadows default")
	}
	if got, want := assignment(cfg), *providers.DefaultCompressionPolicy(binding); got != want {
		t.Fatalf("restored default = %+v, want %+v", got, want)
	}
	assertCatalog(cfg, *providers.DefaultCompressionPolicy(binding))
	window = 80000 // 默认值可重算，不应被旧的较大窗口所阻止。
	cfg = save()
	if got, want := assignment(cfg), *providers.DefaultCompressionPolicy(binding); got != want {
		t.Fatalf("restored default did not follow smaller window: %+v, want %+v", got, want)
	}
	assertCatalog(cfg, *providers.DefaultCompressionPolicy(binding))

	// 旧配置仅在绑定字段存自定义策略、尚无指派时也必须拦截越界的缩窗。
	custom.MaxTokenLimit = 60000
	binding.CompressionPolicy = &custom
	if err := configStore.Update(func(c *model.AppConfig) error {
		c.ProviderModelBindings[0].CompressionPolicy = &custom
		c.CompressionPolicyAssignments = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	window = 60000
	if err := svc.SaveProviderWithBindings(provider, []model.ProviderModelBinding{binding}); err == nil || !strings.Contains(err.Error(), "先调整压缩策略") {
		t.Fatalf("expected legacy custom policy window error, got %v", err)
	}
}

func TestStudioServiceStartCloseIdempotent(t *testing.T) {

	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(home, ".gemini", "antigravity"))
	paths := store.NewAppDataPaths(home)
	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewStudioServiceWithDependencies(
		configStore,
		nil,
		nil,
		nil,
		nil,
		StudioServiceDependencies{
			Paths:          paths,
			EventBus:       NewEventBus(),
			PricingCatalog: store.NewPricingCatalogFromJSON(nil),
		},
	)

	isolateTestHostProcesses(svc.hostManager)
	svc.proxyServer = &proxy.Server{}
	if err := configStore.Update(func(cfg *model.AppConfig) error {
		path := filepath.Join(paths.RootDir(), "missing-pricing.json")
		cfg.CustomPricingPath = &path
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	svc.proxyServer.SetPricingCatalog(store.NewPricingCatalogFromJSON([]byte(`{"old":{"input":99}}`)))
	StartStudioService(svc)
	if svc.proxyServer.GetPricingCatalog() != nil {
		t.Fatal("startup kept old proxy pricing after explicit source failure")
	}
	alreadyClosed, firstCtx := svc.lifecycle.IsClosedAndContext()
	if alreadyClosed || firstCtx == nil || !svc.lifecycle.Spawn(true, false, func(context.Context) {}) {
		t.Fatal("Start did not initialize lifecycle")
	}
	StartStudioService(svc)
	if svc.operationContext() != firstCtx {
		t.Fatal("second Start replaced lifecycle context")
	}

	closed := make(chan struct{}, 2)
	for range 2 {
		go func() {
			CloseStudioService(svc)
			closed <- struct{}{}
		}()
	}
	for range 2 {
		select {
		case <-closed:
		case <-time.After(2 * time.Second):
			t.Fatal("Close did not complete")
		}
	}
	select {
	case <-firstCtx.Done():
	default:
		t.Fatal("Close did not cancel lifecycle context")
	}

	StartStudioService(svc)
	if svc.operationContext() != firstCtx {
		t.Fatal("Start after Close restarted service")
	}
}

func TestStudioServiceCoreAccountLifecycle(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accountPool := pool.NewAccountPool(accountStore)
	accountPool.SetConfigStore(configStore)
	svc := &StudioService{
		configStore:  configStore,
		accountStore: accountStore,
		accountPool:  accountPool,
		eventBus:     NewEventBus(),
		paths:        paths,
	}

	accounts := []model.AccountInfo{
		{
			ID:       "primary",
			Profile:  model.AccountProfile{Email: "primary@example.com", Tier: "PRO"},
			Tokens:   model.OAuthTokens{AccessToken: "primary-at", RefreshToken: "primary-rt"},
			Status:   model.AccountStatusActive,
			IsActive: true,
		},
		{
			ID:      "backup",
			Profile: model.AccountProfile{Email: "backup@example.com", Tier: "FREE"},
			Tokens:  model.OAuthTokens{AccessToken: "backup-at", RefreshToken: "backup-rt"},
			Status:  model.AccountStatusStandby,
		},
	}
	for _, account := range accounts {
		if err := svc.SaveAccount(account); err != nil {
			t.Fatalf("SaveAccount(%s): %v", account.ID, err)
		}
	}

	cfg := svc.GetConfig()
	cfg.Language = "zh-CN"
	cfg.AccountPoolRelayConfig = model.AccountPoolRelayConfig{
		Enabled:                  true,
		Strategy:                 model.StrategyResetFirst,
		RateLimitCooldownSeconds: 45,
	}
	if err := svc.SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	if err := svc.SetPrimaryAccount("backup"); err != nil {
		t.Fatalf("SetPrimaryAccount: %v", err)
	}
	if err := svc.UpdateAccountTags("backup", []string{" work ", "work", "fallback"}, "standby"); err != nil {
		t.Fatalf("UpdateAccountTags: %v", err)
	}
	if err := svc.DeleteAccount("primary"); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}

	got := svc.GetAccounts()
	if len(got) != 1 || got[0].ID != "backup" || !got[0].IsActive || !got[0].IsPinned {
		t.Fatalf("unexpected active account: %+v", got)
	}
	if len(got[0].Tags) != 2 || got[0].CustomNote == nil || *got[0].CustomNote != "standby" {
		t.Fatalf("unexpected account metadata: %+v", got[0])
	}
	if err := svc.UpdateAccountNote("backup", "  claude-primary  "); err != nil {
		t.Fatalf("UpdateAccountNote: %v", err)
	}
	got = svc.GetAccounts()
	if len(got[0].Tags) != 2 || got[0].CustomNote == nil || *got[0].CustomNote != "claude-primary" {
		t.Fatalf("UpdateAccountNote should preserve tags and trim note: %+v", got[0])
	}
	if err := svc.UpdateAccountNote("backup", "   "); err != nil {
		t.Fatalf("UpdateAccountNote clear: %v", err)
	}
	got = svc.GetAccounts()
	if len(got[0].Tags) != 2 || got[0].CustomNote != nil {
		t.Fatalf("UpdateAccountNote clear should unset note and keep tags: %+v", got[0])
	}

	if err := svc.UpdateAccountUltraTier("backup", "10x"); err == nil {
		t.Fatal("UpdateAccountUltraTier should reject unsupported multiplier")
	}
	if err := svc.UpdateAccountUltraTier("backup", " 20X "); err != nil {
		t.Fatalf("UpdateAccountUltraTier(20x): %v", err)
	}
	if got := svc.GetAccounts(); got[0].UltraTier != model.UltraTier20x {
		t.Fatalf("UpdateAccountUltraTier should normalize and persist 20x: %+v", got[0])
	}
	if _, err := accountStore.ImportHostSyncedAccount(model.AccountInfo{
		ID:      "backup",
		Profile: model.AccountProfile{Email: got[0].Profile.Email, Tier: model.TierPro},
		Tokens:  model.OAuthTokens{AccessToken: "fresh-at", RefreshToken: "fresh-rt"},
		Status:  model.AccountStatusActive,
	}); err != nil {
		t.Fatalf("ImportHostSyncedAccount: %v", err)
	}
	if got := svc.GetAccounts(); got[0].UltraTier != model.UltraTier20x {
		t.Fatalf("host sync should preserve manual ultra_tier: %+v", got[0])
	}
	if err := svc.UpdateAccountUltraTier("backup", "5x"); err != nil {
		t.Fatalf("UpdateAccountUltraTier(5x): %v", err)
	}
	if err := svc.UpdateAccountUltraTier("backup", ""); err != nil {
		t.Fatalf("UpdateAccountUltraTier(auto): %v", err)
	}
	if got := svc.GetAccounts(); got[0].UltraTier != model.UltraTierAuto {
		t.Fatalf("UpdateAccountUltraTier('') should reset to auto: %+v", got[0])
	}
	if err := svc.UpdateAccountUltraTier("backup", "20x"); err != nil {
		t.Fatalf("UpdateAccountUltraTier(20x before reload): %v", err)
	}

	reloadedConfig, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if persisted := reloadedConfig.Get(); persisted.Language != "zh-CN" || persisted.AccountPoolRelayConfig.Strategy != model.StrategyResetFirst {
		t.Fatalf("config was not persisted: %+v", persisted)
	}
	reloadedAccounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if persisted := reloadedAccounts.GetAccounts(); len(persisted) != 1 || persisted[0].ID != "backup" || !persisted[0].IsActive || persisted[0].UltraTier != model.UltraTier20x {
		t.Fatalf("accounts were not persisted: %+v", persisted)
	}
}

func newUsagePricingService(t *testing.T, pricing *store.PricingCatalog) *StudioService {
	t.Helper()
	paths := store.NewAppDataPaths(t.TempDir())
	config, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	activity, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = activity.Close() })
	_, err = activity.DB().Exec(`INSERT INTO activity_logs
		(id, timestamp, method, path, status_code, duration_ms, session_id, model_id, input_tokens, output_tokens, total_tokens, extra_metadata_json)
		VALUES ('usage', ?, 'POST', '/generate', 200, 1, 'test-session', 'test-model', 1000000, 0, 1000000,
		'{"usage_semantics_version":1,"usage_complete":true}')`, time.Now().UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	repo := usage.NewUsageRepository(session.NewReader(), paths, pricing, nil)
	repo.SetDB(activity.DB())
	t.Cleanup(func() { _ = repo.Close() })
	svc := &StudioService{paths: paths, configStore: config, activityStore: activity, reports: reports.State{Repository: repo}, proxyServer: &proxy.Server{}}
	svc.pricing = newPriceBook(svc, pricing)
	return svc
}

func TestStudioServiceUsageManualRefreshBypassesSummary(t *testing.T) {
	svc := newUsagePricingService(t, store.NewPricingCatalogFromJSON([]byte(`{"test-model":{"input":1}}`)))
	first, err := svc.GetUsageStats("today", nil, nil)
	if err != nil || first.TotalTokens != 1000000 {
		t.Fatalf("initial usage: %+v, %v", first, err)
	}
	if _, err := svc.activityStore.DB().Exec(`UPDATE activity_logs SET input_tokens = 2000000, total_tokens = 2000000 WHERE id = 'usage'`); err != nil {
		t.Fatal(err)
	}
	cached, err := svc.GetUsageStats("today", nil, nil)
	if err != nil || cached.TotalTokens != first.TotalTokens {
		t.Fatalf("ordinary query should reuse the recent summary: %+v, %v", cached, err)
	}
	fresh, err := svc.RefreshUsageStats("today", nil, nil)
	if err != nil || fresh.TotalTokens != 2000000 || fresh.EstimatedCostUsd != 2 {
		t.Fatalf("manual refresh did not bypass summary: %+v, %v", fresh, err)
	}
	cached, err = svc.GetUsageStats("today", nil, nil)
	if err != nil || cached.TotalTokens != fresh.TotalTokens {
		t.Fatalf("manual result not reused: %+v, %v", cached, err)
	}
}

func TestStudioServiceUsagePricingReload(t *testing.T) {
	svc := newUsagePricingService(t, store.NewPricingCatalogFromJSON([]byte(`{"test-model":{"input":1}}`)))
	path := filepath.Join(svc.paths.RootDir(), "custom-pricing.json")
	writePrice := func(input int) {
		t.Helper()
		data := fmt.Sprintf(`{"vendor/model":{"input":%d},"vendor/other":{"input":9}}`, input)
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	writePrice(2)
	cfg := svc.GetConfig()
	cfg.CustomPricingPath = &path
	cfg.CanonicalModels = []model.CanonicalModel{{CanonicalModelID: "test-model", PricingAliases: []string{"vendor/model"}}}
	if err := svc.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	first := svc.proxyServer.GetPricingCatalog()
	if first == nil {
		t.Fatal("save did not publish pricing without opening usage")
	}
	if rate, ok := first.LookupRate("test-model"); !ok || rate.Input != 2 {
		t.Fatalf("save ignored canonical pricing alias: %+v, %v", rate, ok)
	}
	custom := &model.CustomDateRange{
		StartDate: time.Now().Add(-time.Minute).Format(time.RFC3339Nano),
		EndDate:   time.Now().Add(time.Minute).Format(time.RFC3339Nano),
	}
	query := func(cost float64, lowerBound bool) *model.UsageStats {
		t.Helper()
		stats, err := svc.GetUsageStats("custom", custom, nil)
		if err != nil {
			t.Fatal(err)
		}
		if stats.TotalCalls != 1 || stats.EstimatedCostUsd != cost || stats.CostLowerBound != lowerBound {
			t.Fatalf("unexpected stats: %+v", stats)
		}
		if stats.PricingRevision != svc.proxyServer.GetPricingCatalog().Revision() {
			t.Fatal("query and proxy used different price revisions")
		}
		return stats
	}
	query(2, false)
	writePrice(7)
	if got := query(7, false); got.PricingRevision == first.Revision() {
		t.Fatal("same-length file rewrite did not change revision")
	}
	if rate, _ := first.LookupRate("test-model"); rate.Input != 2 {
		t.Fatal("previous proxy snapshot changed during reload")
	}
	if _, err := svc.updateConfig(func(cfg *model.AppConfig) error {
		cfg.CanonicalModels[0].PricingAliases = []string{"vendor/other"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	query(9, false)
	if _, err := svc.updateConfig(func(cfg *model.AppConfig) error {
		cfg.CanonicalModels = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	query(0, true)
	cfg = svc.GetConfig()
	cfg.CustomPricingPath = nil
	if err := svc.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	query(1, false)

	missing := filepath.Join(svc.paths.RootDir(), "missing.json")
	cfg = svc.GetConfig()
	cfg.CustomPricingPath = &missing
	if err := svc.SaveConfig(cfg); !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), "configuration saved") {
		t.Fatalf("save must report committed-but-unavailable pricing: %v", err)
	}
	if svc.proxyServer.GetPricingCatalog() != nil {
		t.Fatal("save retained stale proxy pricing")
	}
	if stats, err := svc.GetUsageStats("custom", custom, nil); stats != nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("explicit missing source silently fell back: stats=%+v err=%v", stats, err)
	}
	if err := os.WriteFile(missing, []byte(`{"test-model":{"input":4}}`), 0600); err != nil {
		t.Fatal(err)
	}
	query(4, false)
	if err := os.WriteFile(missing, []byte(`invalid`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetUsageStats("custom", custom, nil); err == nil || !strings.Contains(err.Error(), missing) {
		t.Fatalf("invalid price JSON was not reported with its path: %v", err)
	}
	if svc.proxyServer.GetPricingCatalog() != nil {
		t.Fatal("failed reload retained stale proxy pricing")
	}
}

func TestStudioServiceMissingDefaultPricing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "default-pricing.json")
	svc := newUsagePricingService(t, store.NewPricingCatalogFromFile(path))
	for _, price := range []string{"", `{"test-model":{"input":3}}`, ""} {
		if price != "" {
			if err := os.WriteFile(path, []byte(price), 0600); err != nil {
				t.Fatal(err)
			}
		} else if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		stats, err := svc.GetUsageStats("24h", nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if stats.TotalCalls != 1 || stats.CostLowerBound != (price == "") || (price == "" && stats.EstimatedCostUsd != 0) || (price != "" && stats.EstimatedCostUsd != 3) {
			t.Fatalf("default source disappearance/recovery: %+v", stats)
		}
		if snapshot := svc.proxyServer.GetPricingCatalog(); snapshot == nil || snapshot.Revision() != stats.PricingRevision {
			t.Fatal("default source did not publish the same (possibly empty) snapshot")
		}
	}
	if err := os.WriteFile(path, []byte(`invalid`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetUsageStats("24h", nil, nil); err == nil || svc.proxyServer.GetPricingCatalog() != nil {
		t.Fatal("malformed default source must not be treated as a missing file")
	}
}

func TestStudioServiceConcurrentPricingSnapshots(t *testing.T) {
	svc := newUsagePricingService(t, store.NewPricingCatalogFromJSON(nil))
	paths := [2]string{}
	revisions := [2]string{}
	for i := range paths {
		paths[i] = filepath.Join(svc.paths.RootDir(), fmt.Sprintf("pricing-%d.json", i))
		data := []byte(fmt.Sprintf(`{"vendor/model-%d":{"input":%d}}`, i, i+1))
		if err := os.WriteFile(paths[i], data, 0600); err != nil {
			t.Fatal(err)
		}
		catalog := store.NewPricingCatalogFromJSON(data)
		if err := catalog.Configure("", map[string][]string{"test-model": {fmt.Sprintf("vendor/model-%d", i)}}); err != nil {
			t.Fatal(err)
		}
		revisions[i] = catalog.Revision()
	}
	save := func(i int) error {
		cfg := svc.GetConfig()
		cfg.CustomPricingPath = &paths[i]
		cfg.CanonicalModels = []model.CanonicalModel{{CanonicalModelID: "test-model", PricingAliases: []string{fmt.Sprintf("vendor/model-%d", i)}}}
		return svc.SaveConfig(cfg)
	}
	if err := save(0); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for worker := range 3 {
		wg.Go(func() {
			for i := range 32 {
				if worker == 0 {
					if err := save(i % 2); err != nil {
						t.Error(err)
						return
					}
					continue
				}
				stats, err := svc.GetUsageStats("24h", nil, nil)
				if err != nil {
					t.Error(err)
					return
				}
				if stats.PricingRevision != revisions[0] && stats.PricingRevision != revisions[1] {
					t.Errorf("mixed path/alias revision: %s", stats.PricingRevision)
				}
				want := float64(1)
				if stats.PricingRevision == revisions[1] {
					want = 2
				}
				if stats.EstimatedCostUsd != want || stats.CostLowerBound {
					t.Errorf("query mixed price snapshots: cost=%v want=%v lowerBound=%v revision=%s", stats.EstimatedCostUsd, want, stats.CostLowerBound, stats.PricingRevision)
					return
				}
			}
		})
	}
	wg.Wait()
	if got := svc.proxyServer.GetPricingCatalog(); got == nil || got.Revision() != revisions[1] {
		t.Fatal("an older query overwrote the final saved pricing configuration")
	}
}

func TestStudioServiceSearchAndSetModelPricingOverride(t *testing.T) {
	svc := newUsagePricingService(t, store.NewPricingCatalogFromJSON(nil))
	pricingPath := filepath.Join(svc.paths.RootDir(), "catalog.json")
	if err := os.WriteFile(pricingPath, []byte(`{
		"deepseek":{"models":{"deepseek-v4-flash":{"cost":{"input":0.15,"output":0.6,"cache_read":0.003}}}}
	}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := svc.GetConfig()
	cfg.CustomPricingPath = &pricingPath
	if err := svc.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}

	hits, err := svc.SearchPricingCatalog("deepseek", 10)
	if err != nil || len(hits) != 1 || hits[0].Key != "deepseek/deepseek-v4-flash" {
		t.Fatalf("SearchPricingCatalog = %+v, %v", hits, err)
	}

	// 测试数据里有一条 model_id = "test-model"，1M input tokens
	if err := svc.SetModelPricingOverride("test-model", &model.ModelPricingOverride{
		Mode:     "alias",
		AliasKey: "deepseek/deepseek-v4-flash",
	}); err != nil {
		t.Fatal(err)
	}
	stats, err := svc.GetUsageStats("24h", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if stats.EstimatedCostUsd != 0.15 || stats.CostLowerBound {
		t.Fatalf("expected override cost 0.15, got %+v", stats)
	}

	// 活动日志读时投影也应同步重算为 0.15
	page, err := svc.GetActivityLogs(&model.ActivityQuery{Page: 1, PageSize: 10})
	if err != nil || len(page.Items) != 1 || page.Items[0].ExtraMetadataJSON == nil {
		t.Fatalf("GetActivityLogs = %+v, %v", page, err)
	}
	var meta jsonwire.Object
	if err := json.Unmarshal([]byte(*page.Items[0].ExtraMetadataJSON), &meta); err != nil {
		t.Fatal(err)
	}
	if cost, ok := meta.Float("cost_usd"); !ok || string(meta["pricing_matched"]) != "true" || math.Abs(cost-0.15) > 1e-9 {
		t.Fatalf("expected activity log repriced to 0.15, got %v", meta)
	}

	// 清除覆盖后应立刻恢复未定价
	if err := svc.SetModelPricingOverride("test-model", nil); err != nil {
		t.Fatal(err)
	}
	stats, err = svc.GetUsageStats("24h", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if stats.EstimatedCostUsd != 0 || !stats.CostLowerBound {
		t.Fatalf("expected unpriced after clearing override, got %+v", stats)
	}
}

func TestStudioServiceSyncPricingCatalogAndExchangeRate(t *testing.T) {

	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	paths := store.NewAppDataPaths(filepath.Join(fakeHome, "studio"))
	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	activityStore, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer activityStore.Close()
	if _, err := activityStore.DB().Exec(`INSERT INTO activity_logs (
		id, timestamp, method, path, status_code, duration_ms, session_id, client_source,
		input_tokens, output_tokens, cache_read_tokens, total_tokens,
		model_id, is_official_passthrough, extra_metadata_json
	) VALUES ('neon-1', ?, 'POST', '/v1/generateContent', 200, 10, 'sess-1', 'ide',
		1000000, 1000000, 1000000, 3000000,
		'gemini-4-neon-xhigh', 1, '{"usage_semantics_version":1,"usage_complete":true,"pricing_matched":false}')`,
		time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}

	var bodyMu sync.RWMutex
	var catalogBody string
	setCatalogBody := func(s string) {
		bodyMu.Lock()
		catalogBody = s
		bodyMu.Unlock()
	}
	catalogServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bodyMu.RLock()
		body := catalogBody
		bodyMu.RUnlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	defer catalogServer.Close()

	fxServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":"success","rates":{"CNY":7.12}}`))
	}))
	defer fxServer.Close()

	pricing := store.NewPricingCatalog(paths, nil)
	svc := NewStudioServiceWithDependencies(
		configStore, accountStore, activityStore, nil, &proxy.Server{},
		StudioServiceDependencies{Paths: paths, PricingCatalog: pricing},
	)
	defer CloseStudioService(svc)
	svc.pricing.CatalogURL = catalogServer.URL
	svc.pricing.ExchangeURLs = []string{fxServer.URL}

	// 同步前本地无目录，gemini-4-neon-xhigh 未定价，汇率使用默认 7.25
	before, err := svc.GetUsageStats("24h", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if before.EstimatedCostUsd != 0 || before.UnpricedCalls != 1 || math.Abs(before.CnyRate-7.25) > 1e-9 {
		t.Fatalf("unexpected pre-sync stats: %+v", before)
	}

	// 1. 远端同步最新 models.dev 费率目录（含 google/gemini-4-neon）与汇率
	setCatalogBody(`{"google":{"models":{"gemini-4-neon":{"cost":{"input":3,"output":15,"cache_read":0.15}}}}}`)
	updated, err := svc.pricing.SyncCatalog(context.Background(), false)
	if err != nil || !updated {
		t.Fatalf("syncPricingCatalog = (%v, %v), want (true, nil)", updated, err)
	}
	if rate, err := svc.pricing.SyncExchangeRate(context.Background(), false); err != nil || math.Abs(rate-7.12) > 1e-9 {
		t.Fatalf("syncExchangeRate = (%v, %v), want (7.12, nil)", rate, err)
	}

	after, err := svc.GetUsageStats("24h", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// 1M*3 + 1M*15 + 1M*0.15 = 18.15
	if math.Abs(after.EstimatedCostUsd-18.15) > 1e-9 || after.UnpricedCalls != 0 || math.Abs(after.CnyRate-7.12) > 1e-9 {
		t.Fatalf("unexpected post-sync stats: %+v", after)
	}

	// 2. 损坏的远端 JSON 必须被拒绝且不得污染本地已落盘的有效目录
	setCatalogBody(`{"google":{"models":{"bad":{"cost":{"input":-5}}}}}`)
	if _, err := svc.pricing.SyncCatalog(context.Background(), true); err == nil {
		t.Fatal("expected invalid remote catalog to fail validation")
	}
	stillValid, err := svc.GetUsageStats("24h", nil, nil)
	if err != nil || math.Abs(stillValid.EstimatedCostUsd-18.15) > 1e-9 {
		t.Fatalf("invalid sync corrupted valid catalog: %+v, %v", stillValid, err)
	}

	// 3. 文件未过期但超过 30 分钟时，手动刷新应无死锁异步拉新
	stale := time.Now().Add(-time.Hour)
	if err := os.Chtimes(paths.PricingCatalogFile(), stale, stale); err != nil {
		t.Fatal(err)
	}
	setCatalogBody(`{"google":{"models":{"gemini-4-neon":{"cost":{"input":4,"output":16,"cache_read":0.2}}}}}`)
	if _, err := svc.RefreshUsageStats("24h", nil, nil); err != nil {
		t.Fatal(err)
	}
	svc.lifecycle.Wait()
	refreshed, err := svc.GetUsageStats("24h", nil, nil)
	if err != nil || math.Abs(refreshed.EstimatedCostUsd-20.2) > 1e-9 {
		t.Fatalf("expected async manual refresh to update catalog to 20.2, got %+v, %v", refreshed, err)
	}
}

func TestResolveLocalCandidateHostCanonicalDisplayNames(t *testing.T) {
	cases := []struct {
		clientSource string
		srcType      model.SessionSourceType
		wantHost     string
		wantClient   string
	}{
		{"VS Code", model.SessionSourceVSCode, "vscode", "VS Code"},
		{"Antigravity for VS Code", model.SessionSourceStandaloneApp, "vscode", "VS Code"},
		{"", model.SessionSourceVSCode, "vscode", "VS Code"},
		{"Antigravity App", model.SessionSourceStandaloneApp, "app", "Antigravity App"},
		{"Antigravity IDE", model.SessionSourceIDE, "ide", "Antigravity IDE"},
		{"Antigravity CLI", model.SessionSourceCLI, "cli", "Antigravity CLI"},
	}
	for _, tc := range cases {
		gotHost, gotClient := hud.ResolveLocalCandidateHost(tc.clientSource, tc.srcType)
		if gotHost != tc.wantHost || gotClient != tc.wantClient {
			t.Fatalf("hud.ResolveLocalCandidateHost(%q, %q) = (%q, %q), want (%q, %q)",
				tc.clientSource, tc.srcType, gotHost, gotClient, tc.wantHost, tc.wantClient)
		}
	}
}

func TestDeleteProviderRetiresSlotsWithoutCrossOwnerReuse(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	svc := &StudioService{configStore: configStore}
	provider := model.Provider{ID: "prov-del", Protocol: model.ProtocolOpenAIChatCompletions, Enabled: true}
	binding := model.ProviderModelBinding{BindingID: "b-del", ProviderModelID: "m-del", Enabled: true}
	if err := svc.SaveProviderWithBindings(provider, []model.ProviderModelBinding{binding}); err != nil {
		t.Fatal(err)
	}
	slot := svc.GetConfig().ModelRouteVariants[0].RuntimeModelID

	if err := svc.DeleteProviderConfig(provider.ID); err != nil {
		t.Fatalf("DeleteProviderConfig: %v", err)
	}
	after := svc.GetConfig()
	retiredSlot, exists := after.CustomRuntimeModelSlots[slot]
	if !exists || !retiredSlot.Retired || retiredSlot.RetiredAt == 0 || retiredSlot.ProviderConfigID != provider.ID {
		t.Fatalf("deleted provider slot not retained as retired with timestamp: exists=%v slot=%+v", exists, retiredSlot)
	}

	reloaded, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.Get().CustomRuntimeModelSlots[slot]; !got.Retired || got.RetiredAt != retiredSlot.RetiredAt {
		t.Fatalf("retired slot did not persist across restart: %+v", got)
	}

	// 只留 M799 未发放，旧供应商的高位槽是唯一退役槽。
	other := model.Provider{ID: "prov-alive", Protocol: model.ProtocolOpenAIChatCompletions, Enabled: true}
	if err := configStore.Update(func(cfg *model.AppConfig) error {
		cfg.Providers = []model.Provider{other}
		for i := 51; i <= 1650; i++ {
			id := fmt.Sprintf("MODEL_PLACEHOLDER_M%d", i)
			if id == slot || i == 799 {
				continue
			}
			cfg.CustomRuntimeModelSlots[id] = model.CustomRuntimeModelSlot{
				ProviderConfigID: other.ID,
				ProviderModelID:  fmt.Sprintf("existing-%d", i),
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	newBinding := model.ProviderModelBinding{BindingID: "b-new", ProviderModelID: "brand-new", Enabled: true}
	if err := svc.SaveProviderWithBindings(other, []model.ProviderModelBinding{newBinding}); err != nil {
		t.Fatalf("SaveProviderWithBindings should use free low slot: %v", err)
	}
	committed := svc.GetConfig()
	if route, ok := byok.ResolveBYOKRouteWithIntent(committed, "MODEL_PLACEHOLDER_M799", false); !ok || route.ProviderModelID != newBinding.ProviderModelID {
		t.Fatalf("expected new model on M799, got %+v", route)
	}
	if owner := committed.CustomRuntimeModelSlots[slot]; owner != retiredSlot {
		t.Fatalf("deleted provider slot changed: %+v, want %+v", owner, retiredSlot)
	}
	if route, ok := byok.ResolveBYOKRouteWithIntent(committed, slot, false); ok {
		t.Fatalf("retired slot %q unexpectedly routed to %+v", slot, route)
	}

	extra := model.ProviderModelBinding{BindingID: "b-extra", ProviderModelID: "extra-model", Enabled: true}
	if err := svc.SaveProviderWithBindings(other, []model.ProviderModelBinding{newBinding, extra}); err == nil || !strings.Contains(err.Error(), "槽位已耗尽") {
		t.Fatalf("expected exhaustion error on full pool, got %v", err)
	}
	if !reflect.DeepEqual(svc.GetConfig(), committed) {
		t.Fatal("exhausted SaveProviderWithBindings modified committed config")
	}
}

func TestCloseDrainsControlOAuthWaiter(t *testing.T) {
	clients, oauth := NewStudioClients()
	svc := &StudioService{oauthManager: oauth, clientRegistry: clients}
	defer CloseStudioService(svc)
	status, err := StartControlOAuth(svc, false, 0)
	if err != nil || status.State != "pending" {
		t.Fatalf("begin local OAuth: %s, %v", status.State, err)
	}
	closed := make(chan struct{})
	go func() {
		CloseStudioService(svc)
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown waited for OAuth timeout")
	}
	if GetControlOAuthStatus(svc).State == "pending" {
		t.Fatal("shutdown returned with a pending OAuth waiter")
	}
}

func BenchmarkAccountIPCProjection(b *testing.B) {
	accounts, err := store.NewAccountStore(store.NewAppDataPaths(b.TempDir()))
	if err != nil {
		b.Fatal(err)
	}
	batch := make([]model.AccountInfo, 128)
	for i := range batch {
		id := fmt.Sprintf("account-%03d", i)
		token := "fixture-" + id
		batch[i] = model.AccountInfo{
			ID: id, Profile: model.AccountProfile{Email: id + "@example.com", Name: id},
			Tokens: model.OAuthTokens{RefreshToken: token, IDToken: &token},
			Tags:   []string{"work", "active"}, CustomNote: &id, Status: model.AccountStatusActive,
		}
	}
	if count, err := accounts.SaveAccountsBatch(batch); err != nil || count != len(batch) {
		b.Fatalf("inserted %d accounts: %v", count, err)
	}
	svc := &StudioService{accountStore: accounts}
	b.ReportAllocs()
	for b.Loop() {
		rows := svc.GetAccounts()
		if len(rows) != len(batch) || !rows[0].HasRefreshToken || rows[0].Tokens.RefreshToken != "" || rows[0].Tokens.IDToken != nil {
			b.Fatal("invalid projection")
		}
	}
}

func BenchmarkActiveQuotaAccountIDs(b *testing.B) {
	accounts, err := store.NewAccountStore(store.NewAppDataPaths(b.TempDir()))
	if err != nil {
		b.Fatal(err)
	}
	batch := make([]model.AccountInfo, 64)
	sessions := make([]model.ActiveSessionNodeState, 0, 32)
	for i := range batch {
		id := fmt.Sprintf("account-%d", i)
		email := id + "@example.com"
		batch[i] = model.AccountInfo{ID: id, Profile: model.AccountProfile{Email: email}, Tags: []string{"primary"}, Status: model.AccountStatusActive}
		if i < 16 {
			sessions = append(sessions, model.ActiveSessionNodeState{IsOfficial: true, AccountID: id, AccountEmail: email})
		}
		if i < 8 {
			sessions = append(sessions, model.ActiveSessionNodeState{IsOfficial: true, AccountID: id, IsRetiring: true})
		}
	}
	if err := accounts.SaveAccounts(batch); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		ids := inflight.SessionActivity(sessions).IDs(accounts.AccountsSnapshotReadOnly())
		if len(ids) != 16 {
			b.Fatalf("expected 16 accounts, got %d", len(ids))
		}
	}
}

func TestDesktopUsageRefreshOnlyFetchesPricesManually(t *testing.T) {
	svc := newUsagePricingService(t, store.NewPricingCatalogFromJSON([]byte(`{"test-model":{"input":1}}`)))
	svc.pricing.Clients = network.NewRegistry()
	defer svc.pricing.Clients.CloseAll()
	var calls atomic.Int32
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			cancel()
			select {
			case <-r.Context().Done():
			case <-time.After(3 * time.Second):
				t.Error("页面关闭没有中止正在进行的费率请求")
			}
			return
		}
		_, _ = w.Write([]byte(`{"vendor":{"models":{"test-model":{"cost":{"input":2,"output":1}}}}}`))
	}))
	defer srv.Close()
	svc.pricing.CatalogURL = srv.URL
	if stats, err := DesktopUsageStats(svc, ctx, "today", nil, nil, model.UsageAutoRefresh); err != nil || stats.TotalCalls != 1 || calls.Load() != 0 {
		t.Fatal("自动刷新应只读本地数据", calls.Load(), err)
	}
	if stats, err := DesktopUsageStats(svc, ctx, "today", nil, nil, model.UsageManualRefresh); !errors.Is(err, context.Canceled) || stats != nil {
		t.Fatal("离开页面后仍交付旧查询", calls.Load(), err)
	}
	if _, err := svc.RefreshUsageStats("today", nil, nil); err != nil || calls.Load() != 2 {
		t.Fatal("页面取消不应阻止再次手动刷新", calls.Load(), err)
	}
}

func TestUsageForegroundInterruptsWarmup(t *testing.T) {
	svc := newUsagePricingService(t, store.NewPricingCatalogFromJSON(nil))
	if _, err := svc.activityStore.DB().Exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i < 4097)
		INSERT INTO activity_logs (id,timestamp,method,path,status_code,duration_ms,session_id,client_source,model_id,input_tokens,total_tokens)
		SELECT 'warm-' || i, ?, 'POST','/generate',200,1,'session','ide','m',1,1 FROM n`, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	svc.usageSvc = svc.buildUsageReports()
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	resume := sync.OnceFunc(func() { close(release) })
	defer resume()
	var batches atomic.Int32
	svc.usageSvc.GatewayBusy = func() bool {
		if batches.Add(1) == 1 {
			close(entered)
			<-release
		}
		return false
	}
	go func() { svc.usageSvc.WarmToday(t.Context()); close(done) }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("预热未进入分批读取")
	}
	// 费率请求在仓储排队之前开始，此时预热已收到取消信号。
	svc.pricing.Clients = network.NewRegistry()
	defer svc.pricing.Clients.CloseAll()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resume()
		_, _ = w.Write([]byte(`{"vendor":{"models":{"m":{"cost":{"input":2,"output":1}}}}}`))
	}))
	defer srv.Close()
	svc.pricing.CatalogURL = srv.URL
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	stop := context.AfterFunc(ctx, resume)
	defer stop()
	stats, err := DesktopUsageStats(svc, ctx, "custom", &model.CustomDateRange{StartDate: "2020-01-01", EndDate: "2020-01-01"}, nil, model.UsageManualRefresh)
	<-done
	if err != nil || stats.TotalCalls != 0 || batches.Load() != 1 {
		t.Fatal("前台查询没有及时接替预热", batches.Load(), err)
	}
	svc.usageSvc.WarmToday(t.Context())
	if batches.Load() != 1 {
		t.Fatal("前台已有查询仍重复预热")
	}
}
