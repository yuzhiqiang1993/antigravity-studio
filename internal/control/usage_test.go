package control

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func newActivityControlHarness(t *testing.T) (*testControlHarness, *store.ActivityStore) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", t.TempDir())
	paths := store.NewAppDataPaths(t.TempDir())
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	activity, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = activity.Close() })
	svc := service.NewStudioService(cfg, nil, activity, nil, nil, paths)
	t.Cleanup(func() { service.CloseStudioService(svc) })
	srv := NewServer(svc, paths.ControlStateFile(), paths.RootDir())
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)
	return &testControlHarness{paths: paths, configStore: cfg, svc: svc, server: srv}, activity
}

func TestUsageWindowFiltersAndSamples(t *testing.T) {
	h, activity := newActivityControlHarness(t)
	if err := os.WriteFile(h.paths.PricingCatalogFile(), []byte(`{"vendor/test":{"input":2}}`), 0600); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Add(-time.Minute)
	_, err := activity.DB().Exec(`INSERT INTO activity_logs
		(id, timestamp, method, path, client_source, model_id, status_code, duration_ms, first_token_ms, tokens_per_second, speed_metrics_version, input_tokens, output_tokens, error_message)
		VALUES ('ok', ?1, 'POST', '/v1/messages', 'Antigravity App', 'vendor/test', 200, 4100, 125, 50, 5, 1000000, 0, NULL),
		('other', ?1, 'POST', '/v1/messages', 'app', 'vendor/test', 201, 2100, 375, NULL, NULL, NULL, NULL, NULL),
		('failed', ?1, 'POST', '/v1/messages', 'app', 'vendor/test', 429, 1, 1, 10, 5, NULL, NULL, 'private@example.invalid'),
		('partial', ?1, 'POST', '/v1/messages', 'app', 'vendor/test', 200, 1, 1, 10, 5, NULL, NULL, 'interrupted'),
		('old', ?2, 'POST', '/v1/messages', 'app', 'vendor/test', 200, 1, 1, 10, 5, 1000000, 0, NULL),
		('cli', ?1, 'POST', '/v1/messages', 'cli', 'vendor/test', 200, 1, 1, 10, 5, 1000000, 0, NULL),
		('ext', ?1, 'POST', '/v1/messages', 'extension', 'vendor/test', 429, 1, 1, 10, 5, 500, 0, NULL),
		('unknown', ?1, 'POST', '/v1/messages', 'app', 'other', 200, 1, 1, 10, 5, 250, 0, NULL)`, now.UnixMilli(), now.Add(-48*time.Hour).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	for _, env := range []Envelope{
		h.cliResult(t, "usage", "--days", "1", "--host", "app", "--model", "vendor/test"),
		h.mcpResult(t, "studio_usage", `{"days":1,"host":"app","model":"vendor/test"}`),
	} {
		var out usageResponse
		if !env.OK || json.Unmarshal(env.Data, &out) != nil || out.Usage == nil || out.Activity == nil || strings.Contains(string(env.Data), "private") {
			t.Fatalf("unexpected response: %+v", env)
		}
		start, err := time.Parse(time.RFC3339Nano, out.Start)
		end, endErr := time.Parse(time.RFC3339Nano, out.End)
		if err != nil || endErr != nil || end.Sub(start) != 24*time.Hour || out.Days != 1 || out.Model != "vendor/test" || out.Host != "app" {
			t.Fatalf("wrong window or filter: %+v", out)
		}
		if out.Usage.TotalCalls != 1 || out.Usage.EstimatedCostUSD != 2 || out.Usage.TotalTokens != 1000000 {
			t.Fatalf("unexpected totals: %+v", out.Usage)
		}
		a := out.Activity
		if a.TotalCount != 4 || a.FailedCount != 2 || a.AverageDurationMs != 3100 || a.DurationSamples != 2 || a.AverageFirstTokenMs != 250 || a.FirstTokenSamples != 2 || a.AverageTPS != 50 || a.TPSSamples != 1 {
			t.Fatalf("unexpected full-range samples: %+v", a)
		}
	}
	env := h.cliResult(t, "usage")
	var out usageResponse
	if !env.OK || json.Unmarshal(env.Data, &out) != nil || out.Days != 7 || out.Usage == nil || out.Usage.UnpricedCalls != 1 || out.Usage.UnpricedTokens != 250 || !out.Usage.CostLowerBound {
		t.Fatalf("missing unpriced calls: %s", env.Data)
	}
	env = h.cliResult(t, "usage", "--days", "30", "--host", "vscode")
	var extension usageResponse
	if !env.OK || json.Unmarshal(env.Data, &extension) != nil || extension.Usage == nil || extension.Usage.TotalTokens != 500 || extension.Activity == nil || extension.Activity.FailedCount != 1 || strings.Contains(string(env.Data), "average_") {
		t.Fatalf("expected extension usage and no performance samples: %s", env.Data)
	}
}

func TestUsageRankPrivacyAndLimit(t *testing.T) {
	stats := &model.UsageStats{
		EstimatedCostUsd: 10,
		ModelBuckets:     []model.UsageModelBucket{{ID: "unpriced", TotalTokens: 500}, {ID: "vendor/paid#fast", CostUsd: 10, DisplayName: "private"}, {ID: "private@example.invalid"}, {ID: "sk-private"}},
		SessionBuckets:   []model.UsageSessionBucket{{Title: "private", WorkspacePath: "/private/project"}},
		ProjectBuckets:   []model.UsageProjectBucket{{ID: "/private/project", Name: "project", WorkspacePath: "/private/project", CostUsd: 10}, {Name: `C:\private\home`, CostUsd: 1}, {Name: "private@example.invalid", CostUsd: 2}, {Name: "sk-private", CostUsd: 1}, {}, {}},
	}
	costs := summarizeUsageCosts(stats)
	raw, err := json.Marshal(costs)
	if err != nil || strings.Contains(string(raw), "private") || len(costs.TopProjects) != 5 || costs.TopProjects[0].Name != "project" || costs.TopModels[0].Name != "vendor/paid#fast" || costs.EstimatedCostUSD != 10 {
		t.Fatalf("unexpected rankings: %s", raw)
	}
}

func TestUsageRejectsInvalidFilters(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	h := newTestControlHarness(t)
	for _, arg := range []string{"--days=2", "--days=0", "--host=other", "--host=", "--model=all", "--model=/private/file", "--model=sk-secret", "extra"} {
		if env := h.cliResult(t, "usage", arg); env.OK || env.ErrorCode != "INVALID_ARGUMENTS" {
			t.Fatalf("unexpected result for %q: %+v", arg, env)
		}
	}
	if env := h.mcpResult(t, "studio_usage", `{"days":2}`); env.OK || env.ErrorCode != "INVALID_REQUEST" {
		t.Fatalf("server accepted invalid window: %+v", env)
	}
}

func TestUsageWithoutActivityStore(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	env := newTestControlHarness(t).cliResult(t, "usage")
	var out usageResponse
	if !env.OK || json.Unmarshal(env.Data, &out) != nil || out.Usage == nil || out.Activity != nil || !strings.Contains(strings.Join(env.Warnings, ""), "活动日志不可用") {
		t.Fatalf("unexpected response with no activity store: %+v", env)
	}
}
