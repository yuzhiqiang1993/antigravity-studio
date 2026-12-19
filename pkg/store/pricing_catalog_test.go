package store

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func pricingTestCatalog(t *testing.T, raw string) *PricingCatalog {
	t.Helper()
	if _, err := parsePricingJSON([]byte(raw)); err != nil {
		t.Fatal(err)
	}
	return NewPricingCatalogFromJSON([]byte(raw))
}

func assertPricingAmount(t *testing.T, got, want float64) {
	t.Helper()
	if math.IsNaN(got) || math.IsInf(got, 0) || math.Abs(got-want) > 1e-10*math.Max(1, math.Abs(want)) {
		t.Fatalf("amount = %.12g, want %.12g", got, want)
	}
}

func writePricingTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestPricingExactKeysAndExplicitAliases(t *testing.T) {
	pc := pricingTestCatalog(t, `{
		"gemini-2.5-flash":{"input":1},
		"google/gemini-2.5-flash":{"input":2},
		"vendor/gemini-2.5-flash":{"input":0},
		"models/gemini-1.5-flash":{"input":3},
		"anthropic/claude-opus-4.6":{"input":4},
		"qwen3.6-plus":{"input":5},
		"model-2026-04-24":{"input":6},
		"deployment-1.2":{"input":7}
	}`)
	aliases := map[string][]string{
		"canonical":               {"missing", "google/gemini-2.5-flash", "gemini-2.5-flash"},
		"gemini-2.5-flash":        {"google/gemini-2.5-flash"},
		"custom/gemini-3.8-flash": {"vendor/gemini-2.5-flash"},
		"chain":                   {"canonical"},
		"not-exact":               {"qwen3-6-plus"},
	}
	if err := pc.Configure("", aliases); err != nil {
		t.Fatal(err)
	}
	aliases["canonical"][1] = "gemini-2.5-flash"
	for _, tc := range []struct {
		model, key string
		price      float64
	}{
		{" GEMINI-2.5-FLASH ", "gemini-2.5-flash", 1},
		{"models/gemini-2.5-flash", "gemini-2.5-flash", 1},
		{"gemini-2-5-flash", "gemini-2.5-flash", 1},
		{"google/gemini-2-5-flash", "google/gemini-2.5-flash", 2},
		{"vendor/gemini-2.5-flash", "vendor/gemini-2.5-flash", 0},
		{"gemini-1-5-flash", "models/gemini-1.5-flash", 3},
		{"anthropic/claude-opus-4-6", "anthropic/claude-opus-4.6", 4},
		{"qwen3-6-plus", "qwen3.6-plus", 5},
		{"canonical", "google/gemini-2.5-flash", 2},
		{"models/canonical", "google/gemini-2.5-flash", 2},
		{"custom/gemini-3.8-flash", "vendor/gemini-2.5-flash", 0},
	} {
		t.Run(tc.model, func(t *testing.T) {
			est := pc.EstimateCost(tc.model, 1_000_000, 0, 0, 0, 0)
			if !est.Matched || !est.Complete || est.Key != tc.key {
				t.Fatalf("unexpected estimate: %+v", est)
			}
			assertPricingAmount(t, est.CostUSD, tc.price)
		})
	}
	for _, model := range []string{
		"gemini-3.8-flash", "gemini-3.8-pro", "other/gemini-2.5-flash",
		"claude-opus-4.6", "gemini-2.5-flash-thinking", "gemini-2.5-flash-n",
		"gemini-2.5-flash-tiered", "gemini-2.5-flash@default-20260424",
		"gemini-2.5-flash-20260424", "model-2026.04-24", "deployment-1-2",
		"models/other/gemini-2.5-flash", "chain", "not-exact", "",
	} {
		if est := pc.EstimateCost(model, 1, 0, 0, 0, 0); est != (PricingEstimate{}) {
			t.Errorf("unsafe match for %q: %+v", model, est)
		}
	}
}

func TestPricingProviderCatalogDoesNotBorrowBareKeys(t *testing.T) {
	pc := pricingTestCatalog(t, `{
		"a":{"id":"provider-a","models":{
			"model":{"id":"deployment","canonical_model_id":"ambiguous","cost":{"input":1}},
			"unique":{"canonical_model_id":"canonical","cost":{"input":3}}
		}},
		"b":{"models":{"model":{"canonical_model_id":"ambiguous","cost":{"input":0}}}}
	}`)
	for key, want := range map[string]float64{
		"provider-a/model": 1, "provider-a/deployment": 1, "b/model": 0,
		"provider-a/unique": 3, "canonical": 3,
	} {
		rate, ok := pc.LookupRate(key)
		if !ok || rate.Input != want {
			t.Errorf("%s = %+v, %v", key, rate, ok)
		}
	}
	for _, key := range []string{"model", "deployment", "unique", "ambiguous", "a/model", "other/model"} {
		if _, ok := pc.LookupRate(key); ok {
			t.Errorf("provider price leaked into %q", key)
		}
	}
}

func TestPricingDimensionPresenceAndLegacyWrappers(t *testing.T) {
	pc := pricingTestCatalog(t, `{
		"full":{"input":1,"output":2,"cache_read":0.1,"cache_write":3,"reasoning":4},
		"free":{"input":0,"output":0,"cache_read":0,"cache_write":0,"reasoning":0},
		"partial":{"input":1,"output":2},
		"nested":{"cost":{"input":1,"output":2}},
		"cache-only":{"cache_read":0},
		"null":{"input":1,"output":null},
		"free-cache":{"input":2,"cache_read":0}
	}`)
	for _, tc := range []struct {
		name     string
		tokens   [5]int64
		cost     float64
		savings  float64
		complete bool
	}{
		{"full", [5]int64{1e6, 1e6, 1e6, 1e6, 1e6}, 10.1, 0.9, true},
		{"free", [5]int64{1e6, 1e6, 1e6, 1e6, 1e6}, 0, 0, true},
		{"partial", [5]int64{1e6, 1e6, 1e6, 1e6, 1e6}, 3, 0, false},
		{"partial", [5]int64{1e6, 1e6}, 3, 0, true},
		{"nested", [5]int64{1e6, 1e6, 0, 0, 1e6}, 5, 0, true},
		{"nested", [5]int64{1e6, 0, 0, 1e6}, 1, 0, false},
		{"cache-only", [5]int64{0, 0, 1e6}, 0, 0, true},
		{"null", [5]int64{1e6, 1}, 1, 0, false},
		{"free-cache", [5]int64{1e6, 0, 1e6}, 2, 2, true},
		{"partial", [5]int64{}, 0, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := tc.tokens
			est := pc.EstimateCost(tc.name, a[0], a[1], a[2], a[3], a[4])
			if !est.Matched || est.Complete != tc.complete || est.Key != tc.name {
				t.Fatalf("estimate = %+v", est)
			}
			assertPricingAmount(t, est.CostUSD, tc.cost)
			assertPricingAmount(t, est.SavingsUSD, tc.savings)
			cost, savings := pc.CalculateCostAndSavings(tc.name, a[0], a[1], a[2], a[3], a[4])
			assertPricingAmount(t, cost, est.CostUSD)
			assertPricingAmount(t, savings, est.SavingsUSD)
		})
	}
	assertPricingAmount(t, pc.CalculateCost("full", 1e6, 1e6, 1e6), 3.1)
	for i := range 5 {
		a := [5]int64{1, 1, 1, 1, 1}
		a[i] = -1
		est := pc.EstimateCost("full", a[0], a[1], a[2], a[3], a[4])
		if !est.Matched || est.Complete || est.CostUSD != 0 || est.SavingsUSD != 0 {
			t.Errorf("negative usage was accepted: %+v", est)
		}
	}
}

func TestPricingRequestTiersAndExplicitZeroOverrides(t *testing.T) {
	pc := pricingTestCatalog(t, `{
		"tiered":{"cost":{"input":1,"output":2,"cache_read":3,"cache_write":4,"reasoning":5,
			"tiers":[{"tier":{"size":200},"input":30},
			{"tier":{"size":100},"input":10,"output":20,"cache_read":0,"cache_write":0,"reasoning":0}]}},
		"nested":{"cost":{"input":1,"output":2,"context_over_200k":{"output":4}}},
		"flat":{"input":1,"output":2,"tiers":[{"threshold_tokens":100,"output":4}]},
		"tier-only":{"tiers":[{"threshold_tokens":100,"input":2}]},
		"huge":{"input":0,"cache_read":0,"cache_write":0,
			"tiers":[{"threshold_tokens":9223372036854775807,"input":1}]}
	}`)
	boundary := pc.EstimateCost("tiered", 80, 10, 10, 10, 10)
	assertPricingAmount(t, boundary.CostUSD, 0.00022)
	est := pc.EstimateCost("tiered", 81, 10, 10, 10, 10)
	if !est.Complete {
		t.Fatal(est)
	}
	assertPricingAmount(t, est.CostUSD, 0.00101)
	assertPricingAmount(t, est.SavingsUSD, 0.0001)
	assertPricingAmount(t, pc.EstimateCost("tiered", 201, 10, 10, 10, 10).CostUSD, 0.00623)
	// Two short requests are not one long request, even on the same snapshot.
	snapshot := pc.Snapshot()
	assertPricingAmount(t, snapshot.EstimateCost("tiered", 60, 0, 0, 0, 0).CostUSD*2, 0.00012)
	assertPricingAmount(t, snapshot.EstimateCost("tiered", 120, 0, 0, 0, 0).CostUSD, 0.0012)
	assertPricingAmount(t, pc.EstimateCost("nested", 200000, 0, 0, 0, 1e6).CostUSD, 2.2)
	assertPricingAmount(t, pc.EstimateCost("nested", 200001, 0, 0, 0, 1e6).CostUSD, 4.200001)
	if est := pc.EstimateCost("flat", 101, 0, 0, 0, 1); est.Complete {
		t.Fatal("flat tier must not infer reasoning from output")
	}
	if est := pc.EstimateCost("tier-only", 100, 0, 0, 0, 0); !est.Matched || est.Complete {
		t.Fatal(est)
	}
	if est := pc.EstimateCost("tier-only", 101, 0, 0, 0, 0); !est.Complete {
		t.Fatal(est)
	}
	est = pc.EstimateCost("huge", math.MaxInt64, 0, math.MaxInt64, math.MaxInt64, 0)
	if !est.Complete || est.CostUSD <= 0 {
		t.Fatalf("overflow in prompt token sum: %+v", est)
	}
}

func TestPricingLiteLLMPerTokenFormat(t *testing.T) {
	pc := pricingTestCatalog(t, `{
		"sample_spec":{"input_cost_per_token":"float","output_cost_per_token":"float"},
		"litellm":{"input_cost_per_token":0.000001,"output_cost_per_token":0.000002,
			"cache_read_input_token_cost":0.0000001,"cache_creation_input_token_cost":0.000003,
			"output_cost_per_reasoning_token":0.000004,
			"input_cost_per_token_above_200k_tokens":0.000005,
			"cache_read_input_token_cost_above_200k_tokens":0,
			"output_cost_per_reasoning_token_above_200k_tokens":0},
		"unknown-reasoning":{"input_cost_per_token":0.000001,"output_cost_per_token":0.000002},
		"metadata":{"max_tokens":8192,"supports_reasoning":true}
	}`)
	if pc.Count() != 2 {
		t.Fatalf("count = %d", pc.Count())
	}
	rate, ok := pc.LookupRate("litellm")
	if !ok {
		t.Fatal("LiteLLM rate missing")
	}
	assertPricingAmount(t, rate.Input, 1)
	assertPricingAmount(t, rate.Output, 2)
	assertPricingAmount(t, rate.CacheRead, 0.1)
	assertPricingAmount(t, rate.CacheWrite, 3)
	assertPricingAmount(t, rate.Reasoning, 4)
	est := pc.EstimateCost("litellm", 1000, 1000, 1000, 1000, 1000)
	if !est.Complete {
		t.Fatal(est)
	}
	assertPricingAmount(t, est.CostUSD, 0.0101)
	est = pc.EstimateCost("litellm", 200001, 0, 1e6, 0, 1e6)
	assertPricingAmount(t, est.CostUSD, 1.000005)
	assertPricingAmount(t, est.SavingsUSD, 5)
	if pc.EstimateCost("unknown-reasoning", 1, 1, 0, 0, 1).Complete {
		t.Fatal("LiteLLM reasoning rate was guessed")
	}
}

func TestPricingRejectsDuplicateNormalizedTokenTierDimensions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pricing.json")
	writePricingTestFile(t, path, `{"m":{"input":1}}`)
	pc := NewPricingCatalogFromFile(path)
	if err := pc.Configure("", map[string][]string{"canonical": {"m"}}); err != nil {
		t.Fatal(err)
	}
	snapshot := pc.Snapshot()
	revision := snapshot.Revision()
	want := snapshot.EstimateCost("canonical", 1e6, 0, 0, 0, 0)
	for _, tc := range []struct {
		name, raw string
	}{
		{"different values", `{"m":{"input_cost_per_token_above_200k_tokens":0.000002,"input_cost_per_token_above_200000_tokens":0.000003}}`},
		{"reversed fields", `{"m":{"input_cost_per_token_above_200000_tokens":0.000003,"input_cost_per_token_above_200k_tokens":0.000002}}`},
		{"equal values", `{"m":{"input_cost_per_token_above_200k_tokens":0,"input_cost_per_token_above_200000_tokens":0}}`},
		{"null value", `{"m":{"input_cost_per_token_above_200k_tokens":null,"input_cost_per_token_above_200000_tokens":0}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writePricingTestFile(t, path, tc.raw)
			// Re-read the identical file to exercise different Go map iteration orders.
			for attempt := range 100 {
				err := pc.Configure(path, nil)
				if err == nil || !strings.Contains(err.Error(), `duplicate tier dimension "input_cost_per_token" at threshold 200000`) {
					t.Fatalf("attempt %d: expected normalized duplicate error, got %v", attempt, err)
				}
				for _, view := range []*PricingCatalog{pc, snapshot, pc.Snapshot()} {
					if view.Revision() != revision || view.EstimateCost("canonical", 1e6, 0, 0, 0, 0) != want {
						t.Fatalf("attempt %d: rejected Configure changed rates, aliases or snapshot", attempt)
					}
				}
			}
		})
	}
	// Equivalent thresholds may still provide different dimensions of one tier.
	valid := pricingTestCatalog(t, `{"m":{"input_cost_per_token_above_200k_tokens":0.000002,"output_cost_per_token_above_200000_tokens":0.000003}}`)
	estimate := valid.EstimateCost("m", 200001, 1e6, 0, 0, 0)
	if !estimate.Complete {
		t.Fatal(estimate)
	}
	assertPricingAmount(t, estimate.CostUSD, 3.400002)
}

func TestPricingRejectsInvalidCatalogWithoutReplacingValidState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pricing.json")
	writePricingTestFile(t, path, `{"m":{"input":1}}`)
	pc := NewPricingCatalogFromFile(path)
	if err := pc.Configure("", map[string][]string{"canonical": {"m"}}); err != nil {
		t.Fatal(err)
	}
	revision := pc.Revision()
	for _, raw := range []string{
		`{`, `null`, `[]`, `{} {}`, `{"m":{"input":-1}}`,
		`{"m":{"input":1e999}}`, `{"m":{"input":NaN}}`, `{"m":{"input":Infinity}}`,
		`{"m":{"input":"NaN"}}`, `{"m":{"input":"Inf"}}`, `{"m":{"input":-1e-999}}`,
		`{"m":{"input":1,"cache_write":-1}}`, `{"m":{"input":1,"reasoning":-1}}`,
		`{"m":{"input_cost_per_token":1e308}}`, `{"m":{"cost":1}}`,
		`{"m":{"cost":{"input":1,"tiers":[{"input":2}]}}}`,
		`{"m":{"input":1,"tiers":[{"threshold_tokens":1.5,"input":2}]}}`,
		`{"m":{"cost":{"input":1,"context_over_200k":{"cache_read":-1}}}}`,
		`{"m":{"input":1,"input_cost_per_token":0.000002}}`,
		`{"m":{"input":1}," M ":{"input":2}}`,
	} {
		writePricingTestFile(t, path, raw)
		if err := pc.Reload(); err == nil {
			t.Errorf("accepted invalid catalog %s", raw)
		}
		if pc.Revision() != revision || pc.EstimateCost("canonical", 1e6, 0, 0, 0, 0).CostUSD != 1 {
			t.Fatalf("bad load replaced valid catalog: %s", raw)
		}
	}
	for _, value := range []string{"-1", "NaN", "+Inf", "-Inf", "-1e-999", "1e999", `"1"`, "false", "null"} {
		if _, ok := parsePricingRate(json.RawMessage(value)); ok {
			t.Errorf("invalid numeric rate accepted: %v", value)
		}
	}
	// Arithmetic overflow must not leak Inf into persisted/JSON usage results.
	huge := pricingTestCatalog(t, `{"m":{"input":1e308}}`)
	est := huge.EstimateCost("m", math.MaxInt64, 0, 0, 0, 0)
	if est.Complete || math.IsInf(est.CostUSD, 0) || math.IsNaN(est.CostUSD) {
		t.Fatal(est)
	}
}

func TestPricingConfigureRefreshRevisionAndSnapshots(t *testing.T) {
	dir := t.TempDir()
	defaultPath, otherPath := filepath.Join(dir, "default.json"), filepath.Join(dir, "other.json")
	first := `{"m":{"input":1,"tiers":[{"threshold_tokens":100,"input":2}]},"n":{"input":9}}`
	second := `{"m":{"input":3,"tiers":[{"threshold_tokens":100,"input":4}]},"n":{"input":9}}`
	writePricingTestFile(t, defaultPath, first)
	pc := NewPricingCatalogFromFile(defaultPath)
	aliases := map[string][]string{"canonical": {"m", "n"}}
	if err := pc.Configure("", aliases); err != nil {
		t.Fatal(err)
	}
	old := pc.Snapshot()
	revision := old.Revision()
	info, err := os.Stat(defaultPath)
	if err != nil {
		t.Fatal(err)
	}
	// Same length and mtime, different content: hash refresh must catch it.
	writePricingTestFile(t, defaultPath, second)
	if err := os.Chtimes(defaultPath, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := pc.Configure("", aliases); err != nil {
		t.Fatal(err)
	}
	if pc.Revision() == revision || old.Revision() != revision {
		t.Fatal("revision did not isolate changed content")
	}
	assertPricingAmount(t, old.EstimateCost("canonical", 100, 0, 0, 0, 0).CostUSD, 0.0001)
	assertPricingAmount(t, pc.EstimateCost("canonical", 100, 0, 0, 0, 0).CostUSD, 0.0003)
	rate, _ := old.LookupRate("m")
	rate.AboveTier.Input = 999
	rate.tiers[0].Input = 999
	assertPricingAmount(t, old.EstimateCost("canonical", 101, 0, 0, 0, 0).CostUSD, 0.000202)
	if old.Reload() == nil || old.Configure("", nil) == nil {
		t.Fatal("snapshot allowed mutation")
	}
	writePricingTestFile(t, otherPath, second)
	changedRevision := pc.Revision()
	if err := pc.Configure(otherPath, aliases); err != nil {
		t.Fatal(err)
	}
	if pc.Revision() != changedRevision {
		t.Fatal("same contents at a different path changed revision")
	}
	for _, badPath := range []string{filepath.Join(dir, "missing.json"), dir} {
		if err := pc.Configure(badPath, nil); err == nil {
			t.Fatalf("invalid explicit path accepted: %q", badPath)
		}
		if pc.Revision() != changedRevision {
			t.Fatal("failed Configure changed aliases or rates")
		}
	}
	writePricingTestFile(t, otherPath, `{`)
	if pc.Configure(otherPath, nil) == nil {
		t.Fatal("malformed explicit file did not fail")
	}
	if pc.Configure("", map[string][]string{"canonical": {""}}) == nil || pc.Revision() != changedRevision {
		t.Fatal("invalid aliases were published")
	}
	if err := pc.Configure("", map[string][]string{"canonical": {"n", "m"}}); err != nil {
		t.Fatal(err)
	}
	if pc.Revision() == changedRevision {
		t.Fatal("alias order did not affect revision")
	}
	assertPricingAmount(t, pc.EstimateCost("canonical", 1e6, 0, 0, 0, 0).CostUSD, 9)
	if err := pc.Configure("", nil); err != nil {
		t.Fatal(err)
	}
	if pc.EstimateCost("canonical", 1, 0, 0, 0, 0).Matched {
		t.Fatal("nil aliases did not clear old aliases")
	}
}

func TestPricingMemoryDefaultAndConstructorIsolation(t *testing.T) {
	pc := pricingTestCatalog(t, `{"memory":{"input":1}}`)
	dir := t.TempDir()
	path := filepath.Join(dir, "pricing_catalog.json")
	writePricingTestFile(t, path, `{"disk":{"input":2}}`)
	if err := pc.Configure(path, nil); err != nil {
		t.Fatal(err)
	}
	if err := pc.Configure("", map[string][]string{"canonical": {"memory"}}); err != nil {
		t.Fatal(err)
	}
	assertPricingAmount(t, pc.EstimateCost("canonical", 1e6, 0, 0, 0, 0).CostUSD, 1)
	if pc.EstimateCost("disk", 1, 0, 0, 0, 0).Matched {
		t.Fatal("memory default was replaced by a file")
	}
	// An existing isolated default prevents host-directory probing.
	fromDefault := NewPricingCatalog(NewAppDataPaths(dir), nil)
	assertPricingAmount(t, fromDefault.EstimateCost("disk", 1e6, 0, 0, 0, 0).CostUSD, 2)
	if NewPricingCatalogFromJSON(nil).Count() != 0 {
		t.Fatal("nil JSON should retain legacy empty-constructor behavior")
	}
}

func TestPricingConcurrentConfigureAndSnapshot(t *testing.T) {
	pc := pricingTestCatalog(t, `{"a":{"input":1},"b":{"input":2}}`)
	if err := pc.Configure("", map[string][]string{"canonical": {"a"}}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for worker := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 100 {
				if worker == 0 {
					key := []string{"a", "b"}[i%2]
					if err := pc.Configure("", map[string][]string{"canonical": {key}}); err != nil {
						t.Error(err)
					}
					continue
				}
				snapshot := pc.Snapshot()
				first := snapshot.EstimateCost("canonical", 1e6, 0, 0, 0, 0)
				revision := snapshot.Revision()
				if !first.Complete || !first.Matched || (first.CostUSD != 1 && first.CostUSD != 2) {
					t.Errorf("incoherent snapshot: %+v", first)
				}
				if second := snapshot.EstimateCost("canonical", 1e6, 0, 0, 0, 0); second != first || snapshot.Revision() != revision {
					t.Error("snapshot changed during query")
				}
			}
		}()
	}
	wg.Wait()
}

func TestPricingOverridesProviderNamespacesAndSearchRates(t *testing.T) {
	pc := pricingTestCatalog(t, `{
		"google":{"models":{"gemini-4-hydrogen":{"cost":{"input":1.5,"output":7.5,"cache_read":0.075}}}},
		"google-vertex":{"models":{"gemini-4-carbon":{"cost":{"input":2,"output":10,"cache_read":0.1}}}},
		"deepseek":{"models":{"deepseek-v4-flash":{"cost":{"input":0.15,"output":0.6,"reasoning":0.6,"cache_read":0.003}}}},
		"openrouter":{"models":{"deepseek/deepseek-v4.1-flash":{"cost":{"input":0.3,"output":1.2,"cache_read":0.006}}}}
	}`)

	providers := []model.Provider{
		{ID: "p_vertex", BaseURL: "https://aiplatform.googleapis.com/v1/publishers/google"},
		{ID: "p_magpie", BaseURL: "http://127.0.0.1:3425/v1"},
	}
	ns := BuildProviderPricingNamespaces(providers)
	if len(ns["p_vertex"]) == 0 || len(ns["p_magpie"]) != 0 {
		t.Fatalf("unexpected provider namespaces: %+v", ns)
	}

	inPrice, outPrice, crPrice := 0.25, 1.0, 0.01
	overrides := map[string]model.ModelPricingOverride{
		"p_magpie/group/auto-deepseek":            {Mode: "alias", AliasKey: "deepseek/deepseek-v4-flash"},
		"p_magpie/raccoon/sn-deepseek-v4-1-flash": {Mode: "free"},
		"google/gemini-4-hydrogen":                {Mode: "custom", Input: &inPrice, Output: &outPrice, CacheRead: &crPrice},
	}
	if err := pc.ConfigureWithOverrides("", nil, overrides, ns); err != nil {
		t.Fatal(err)
	}
	rev1 := pc.Revision()

	// 公网确认服务商自动命中 google-vertex 命名空间
	estVertex := pc.EstimateCostWithKeys([]string{"p_vertex/gemini-4-carbon"}, 1e6, 1e6, 0, 0, 0)
	if !estVertex.Matched || !estVertex.Complete || estVertex.Key != "google-vertex/gemini-4-carbon" {
		t.Fatalf("vertex namespace lookup failed: %+v", estVertex)
	}
	assertPricingAmount(t, estVertex.CostUSD, 12)

	// 本地网关绑定级 alias 覆盖生效，且响应级 free 覆盖优先级更高
	estWorkbuddy := pc.EstimateCostWithKeys([]string{"p_magpie/workbuddy/deepseek-v4.1-flash", "p_magpie/group/auto-deepseek"}, 1e6, 0, 0, 0, 1e6)
	if !estWorkbuddy.Matched || !estWorkbuddy.Complete || !estWorkbuddy.FromOverride || estWorkbuddy.OverrideKey != "p_magpie/group/auto-deepseek" {
		t.Fatalf("binding alias override failed: %+v", estWorkbuddy)
	}
	assertPricingAmount(t, estWorkbuddy.CostUSD, 0.75)

	estRaccoon := pc.EstimateCostWithKeys([]string{"p_magpie/raccoon/sn-deepseek-v4-1-flash", "p_magpie/group/auto-deepseek"}, 1e6, 1e6, 1e6, 1e6, 1e6)
	if !estRaccoon.Matched || !estRaccoon.Complete || !estRaccoon.FromOverride || estRaccoon.OverrideKey != "p_magpie/raccoon/sn-deepseek-v4-1-flash" {
		t.Fatalf("response free override failed: %+v", estRaccoon)
	}
	assertPricingAmount(t, estRaccoon.CostUSD, 0)

	// 自定义单价覆盖原本已有目录价，且未填 reasoning 时默认沿用 output 单价
	estCustom := pc.EstimateCostWithKeys([]string{"gemini-4-hydrogen", "google/gemini-4-hydrogen"}, 1e6, 1e6, 1e6, 0, 1e6)
	if !estCustom.Matched || !estCustom.Complete || !estCustom.FromOverride {
		t.Fatalf("custom override failed: %+v", estCustom)
	}
	assertPricingAmount(t, estCustom.CostUSD, 2.26)

	// 检索支持 "-" 与 "." 版本分隔兼容，且主流官方提供商排在前列
	hits := pc.SearchRates("deepseek-v4-1-flash", 10)
	if len(hits) == 0 || hits[0].Key != "openrouter/deepseek/deepseek-v4.1-flash" {
		t.Fatalf("unexpected search hits: %+v", hits)
	}

	// 修改覆盖规则必须改变 Revision，保证查询缓存失效
	if err := pc.ConfigureWithOverrides("", nil, map[string]model.ModelPricingOverride{
		"p_magpie/group/auto-deepseek": {Mode: "free"},
	}, ns); err != nil {
		t.Fatal(err)
	}
	if pc.Revision() == rev1 {
		t.Fatal("override change did not invalidate pricing revision")
	}

	// 非法覆盖规则必须被拒绝
	neg := -0.1
	for _, bad := range []model.ModelPricingOverride{
		{Mode: "unknown"},
		{Mode: "alias", AliasKey: ""},
		{Mode: "custom"},
		{Mode: "custom", Input: &neg},
	} {
		if _, _, err := NormalizePricingOverride(bad); err == nil {
			t.Errorf("expected error for invalid override %+v", bad)
		}
	}
}

func TestPricingSearchDoesNotCrossMatchProviderAndModel(t *testing.T) {
	// 旧目录不含 gemini-4-neon，但有 provider="neon" 挂载 gemini-4-argon：
	// 搜索连字符模型名 "gemini-4-neon" 不得误匹配 "neon/gemini-4-argon"。
	oldCatalog := pricingTestCatalog(t, `{
		"google":{"models":{"gemini-4-argon":{"cost":{"input":2,"output":10,"cache_read":0.1}}}},
		"neon":{"models":{"gemini-4-argon":{"cost":{"input":4,"output":20,"cache_read":0.2}}}}
	}`)
	if hits := oldCatalog.SearchRates("gemini-4-neon", 10); len(hits) != 0 {
		t.Fatalf("expected no cross-field match for gemini-4-neon, got %+v", hits)
	}
	// 空格分隔「服务商 + 模型」或单服务商关键词仍可正常检索。
	if hits := oldCatalog.SearchRates("neon gemini 4", 10); len(hits) != 1 || hits[0].Key != "neon/gemini-4-argon" {
		t.Fatalf("expected provider+model query to match neon/gemini-4-argon, got %+v", hits)
	}
	if hits := oldCatalog.SearchRates("neon", 10); len(hits) != 1 || hits[0].Key != "neon/gemini-4-argon" {
		t.Fatalf("expected single provider token query to match neon, got %+v", hits)
	}

	// 新目录收录 google/gemini-4-neon 后，搜索 gemini-4-neon 应优先命中官方 google/gemini-4-neon 且不混入 neon/gemini-4-argon。
	newCatalog := pricingTestCatalog(t, `{
		"google":{"models":{"gemini-4-neon":{"cost":{"input":3,"output":15,"cache_read":0.15}}}},
		"neon":{"models":{"gemini-4-argon":{"cost":{"input":4,"output":20,"cache_read":0.2}}}}
	}`)
	hits := newCatalog.SearchRates("gemini-4-neon", 10)
	if len(hits) != 1 || hits[0].Key != "google/gemini-4-neon" {
		t.Fatalf("expected only google/gemini-4-neon, got %+v", hits)
	}
}

func TestPricingCatalogPromotesPrimaryFileOverHostFallback(t *testing.T) {
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	hostCatalog := filepath.Join(fakeHome, ".gemini", "antigravity-ide", "pricing_catalog.json")
	if err := os.MkdirAll(filepath.Dir(hostCatalog), 0o700); err != nil {
		t.Fatal(err)
	}
	writePricingTestFile(t, hostCatalog, `{"google":{"models":{"gemini-4-argon":{"cost":{"input":2,"output":10}}}}}`)

	studioDir := filepath.Join(fakeHome, "studio")
	if err := os.MkdirAll(studioDir, 0o700); err != nil {
		t.Fatal(err)
	}
	paths := NewAppDataPaths(studioDir)

	// 启动时主目录缺失，应先复用宿主旧目录
	pc := NewPricingCatalog(paths, nil)
	if !pc.EstimateCost("google/gemini-4-argon", 1e6, 0, 0, 0, 0).Matched {
		t.Fatal("expected initial fallback to host catalog")
	}
	if pc.EstimateCost("google/gemini-4-neon", 1e6, 0, 0, 0, 0).Matched {
		t.Fatal("host fallback should not contain gemini-4-neon yet")
	}

	// 运行期主目录同步写入最新目录后，ConfigureWithOverrides("") 应无需重启自动切回主目录
	writePricingTestFile(t, paths.PricingCatalogFile(), `{"google":{"models":{"gemini-4-neon":{"cost":{"input":3,"output":15}}}}}`)
	if err := pc.ConfigureWithOverrides("", nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	est := pc.EstimateCost("google/gemini-4-neon", 1e6, 1e6, 0, 0, 0)
	if !est.Matched || !est.Complete {
		t.Fatalf("expected promoted primary catalog to price gemini-4-neon, got %+v", est)
	}
	assertPricingAmount(t, est.CostUSD, 18)
}

func TestOfficialNanoBananaPricingFallbackAndDirectPreference(t *testing.T) {
	reg := NewOfficialIdentityRegistry("")
	keys := reg.UsagePriceKeys("gemini-nano-banana-3", true, nil)
	if !reg.ResolveModelIdentity("gemini-nano-banana-3").IsOfficial {
		t.Fatal("expected gemini-nano-banana-3 to match official grammar without cache")
	}

	// 官方 google 节点尚未收录时，按确定顺序命中 vercel/google 镜像费率（含 cache_read）。
	fallbackCat := pricingTestCatalog(t, `{
		"vercel":{"models":{"google/gemini-nano-banana-3":{"cost":{"input":1.5,"output":7.5,"cache_read":0.15}}}},
		"openrouter":{"models":{"google/gemini-nano-banana-3":{"cost":{"input":1.5,"output":7.5}}}}
	}`)
	est := fallbackCat.EstimateCostWithKeys(keys, 1e6, 1e6, 1e6, 0, 0)
	if !est.Matched || !est.Complete || est.Key != "vercel/google/gemini-nano-banana-3" {
		t.Fatalf("expected vercel mirror fallback, got %+v", est)
	}
	assertPricingAmount(t, est.CostUSD, 9.15)

	// 官方 google 节点收录后，必须优先命中官方直连键。
	directCat := pricingTestCatalog(t, `{
		"google":{"models":{"gemini-nano-banana-3":{"cost":{"input":1.2,"output":6.0,"cache_read":0.12}}}},
		"vercel":{"models":{"google/gemini-nano-banana-3":{"cost":{"input":1.5,"output":7.5,"cache_read":0.15}}}}
	}`)
	estDirect := directCat.EstimateCostWithKeys(keys, 1e6, 1e6, 0, 0, 0)
	if !estDirect.Matched || !estDirect.Complete || estDirect.Key != "google/gemini-nano-banana-3" {
		t.Fatalf("expected direct google rate to take priority, got %+v", estDirect)
	}
	assertPricingAmount(t, estDirect.CostUSD, 7.2)
}
