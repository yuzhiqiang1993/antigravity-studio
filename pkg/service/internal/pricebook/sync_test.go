package pricebook

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/lifecycle"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func newTestCoordinator(t *testing.T) (*Coordinator, *store.ConfigStore, *store.AppDataPaths) {
	t.Helper()
	paths := store.NewAppDataPaths(t.TempDir())
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	identities := store.NewOfficialIdentityRegistry(paths.ModelIdentityCacheFile())
	tasks := &lifecycle.Group{}
	t.Cleanup(func() {
		if cancel, done, first := tasks.BeginClose(); first {
			if cancel != nil {
				cancel()
			}
			tasks.Wait()
			close(done)
		}
	})
	clients := network.NewRegistry()
	clients.SetOutboundProxyProvider(cfg.GetOutboundProxy)
	c := &Coordinator{
		Paths:      paths,
		Config:     cfg,
		Clients:    clients,
		Identities: identities,
		Tasks:      tasks,
		UpdateConfig: func(mutator func(*model.AppConfig) error) (model.AppConfig, error) {
			if err := cfg.Update(mutator); err != nil {
				return model.AppConfig{}, err
			}
			return cfg.Get(), nil
		},
	}
	return c, cfg, paths
}

func TestCoordinatorSyncCatalogAndTTL(t *testing.T) {
	c, _, paths := newTestCoordinator(t)
	var hits atomic.Int32
	payload := `{"gemini-2.5-flash":{"input":0.3,"output":2.5}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(payload))
	}))
	defer srv.Close()

	var published atomic.Int32
	c.CatalogURL = srv.URL
	c.Publish = func(snap *store.PricingCatalog) {
		if snap != nil {
			published.Add(1)
		}
	}

	changed, err := c.SyncCatalog(t.Context(), false)
	if err != nil || !changed {
		t.Fatalf("first SyncCatalog = (%v, %v), want (true, nil)", changed, err)
	}
	if hits.Load() != 1 || published.Load() != 1 {
		t.Fatalf("hits=%d published=%d, want 1/1", hits.Load(), published.Load())
	}
	if _, err := os.Stat(paths.PricingCatalogFile()); err != nil {
		t.Fatalf("pricing catalog file not written: %v", err)
	}

	// TTL 内非强制刷新应跳过远端请求。
	changed, err = c.SyncCatalog(t.Context(), false)
	if err != nil || changed || hits.Load() != 1 {
		t.Fatalf("TTL SyncCatalog should skip network: changed=%v err=%v hits=%d", changed, err, hits.Load())
	}

	// 强制刷新内容一致时返回 changed=false，但不报错。
	changed, err = c.SyncCatalog(t.Context(), true)
	if err != nil || changed || hits.Load() != 2 {
		t.Fatalf("force same SyncCatalog = (%v, %v, hits=%d), want (false, nil, 2)", changed, err, hits.Load())
	}

	// 上游返回空/无效费率时应返回错误并进入冷却期。
	payload = `{}`
	if _, err := c.SyncCatalog(t.Context(), true); err == nil {
		t.Fatal("empty catalog payload should fail validation")
	}
	if c.syncLastFail.IsZero() {
		t.Fatal("failed sync should record syncLastFail")
	}
}

func TestCoordinatorSyncExchangeRateFallbackAndBounds(t *testing.T) {
	c, _, paths := newTestCoordinator(t)
	if got := c.USDToCNYRate(); got != defaultPricebookUSDToCNY {
		t.Fatalf("missing cache USDToCNYRate = %v, want %v", got, defaultPricebookUSDToCNY)
	}

	badPrimary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"rates":{"CNY":999.0}}`)) // 越界汇率必须被拒绝
	}))
	defer badPrimary.Close()

	goodFallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"rates":{"CNY":7.18}}`))
	}))
	defer goodFallback.Close()

	c.ExchangeURLs = []string{badPrimary.URL, goodFallback.URL}
	rate, err := c.SyncExchangeRate(t.Context(), true)
	if err != nil || rate != 7.18 {
		t.Fatalf("SyncExchangeRate = (%v, %v), want (7.18, nil)", rate, err)
	}
	if got := c.USDToCNYRate(); got != 7.18 {
		t.Fatalf("cached USDToCNYRate = %v, want 7.18", got)
	}

	// 破坏缓存文件应优雅回退默认汇率。
	if err := os.WriteFile(paths.ExchangeRateCacheFile(), []byte("not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := c.USDToCNYRate(); got != defaultPricebookUSDToCNY {
		t.Fatalf("corrupted cache USDToCNYRate = %v, want %v", got, defaultPricebookUSDToCNY)
	}
}

func TestCoordinatorPricingOverrideAndStandardSnapshotIsolation(t *testing.T) {
	c, cfg, paths := newTestCoordinator(t)

	// 写入标准公共目录和用户自定义目录。
	if err := os.WriteFile(paths.PricingCatalogFile(), []byte(`{"gemini-2.5-flash":{"input":1.0,"output":2.0}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	customFile := filepath.Join(t.TempDir(), "custom_pricing.json")
	if err := os.WriteFile(customFile, []byte(`{"gemini-2.5-flash":{"input":99.0,"output":199.0}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Update(func(draft *model.AppConfig) error {
		draft.CustomPricingPath = &customFile
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := c.SetModelPricingOverride("", &model.ModelPricingOverride{}); err == nil {
		t.Fatal("empty targetKey should be rejected")
	}
	inputRate := 3.5
	if err := c.SetModelPricingOverride("  Gemini-2.5-Flash  ", &model.ModelPricingOverride{
		Mode:  "custom",
		Input: &inputRate,
	}); err != nil {
		t.Fatalf("SetModelPricingOverride: %v", err)
	}
	if _, ok := cfg.Get().PricingOverrides["gemini-2.5-flash"]; !ok {
		t.Fatal("override key was not normalized and persisted")
	}

	// StandardPublicCatalogSnapshot 必须隔离 CustomPricingPath。
	stdSnap := c.StandardPublicCatalogSnapshot()
	if stdSnap == nil {
		t.Fatal("StandardPublicCatalogSnapshot returned nil")
	}
	rates := stdSnap.SearchRates("gemini-2.5-flash", 5)
	if len(rates) == 0 || rates[0].Input != 1.0 {
		t.Fatalf("StandardPublicCatalogSnapshot leaked custom rate: %+v", rates)
	}

	// 清除覆盖后应从配置中移除。
	if err := c.SetModelPricingOverride("gemini-2.5-flash", nil); err != nil {
		t.Fatalf("clear override: %v", err)
	}
	if _, ok := cfg.Get().PricingOverrides["gemini-2.5-flash"]; ok {
		t.Fatal("override was not cleared")
	}

	// 验证 SyncCatalog 在配置了 CustomPricingPath 时主动跳过。
	c.CatalogURL = "http://127.0.0.1:1/never-called"
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	changed, err := c.SyncCatalog(ctx, true)
	if err != nil || changed {
		t.Fatalf("SyncCatalog with custom path = (%v, %v), want (false, nil)", changed, err)
	}
}
