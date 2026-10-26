package store_test

import (
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func newFilterFixture(t *testing.T) (*store.ActivityStore, time.Time) {
	t.Helper()
	paths := store.NewAppDataPaths(t.TempDir())
	writer, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatalf("new activity store: %v", err)
	}
	strPtr := func(value string) *string { return &value }
	now := time.Now()
	base := func(id, path string, status int) model.ActivityLog {
		return model.ActivityLog{
			ID: id, Timestamp: now.Add(-time.Minute).UnixMilli(),
			Method: "POST", Path: path, StatusCode: status, DurationMs: 1000,
		}
	}

	official := base("official-ok", "/v1internal:streamGenerateContent", 200)
	official.IsOfficialPassthrough = true

	// 302 属于成功；429 属于失败。
	byokRedirect := base("byok-redirect", "/v1/chat/completions", 302)
	byokRedirect.ProviderName = strPtr("Magpie")

	byokFailed := base("byok-failed", "/v1/chat/completions", 429)
	byokFailed.ProviderName = strPtr("Magpie")

	// 标题生成不算“仅看会话”，且没有服务商，应归入未知服务商。
	title := base("title-gen", "/v1/chat/completions", 200)
	title.CompressionState = strPtr("title_generation")

	anthropic := base("anthropic-ok", "/v1/messages", 200)
	anthropic.ProviderName = strPtr("Magpie")

	subagent := base("subagent-grep", "/v1/chat/completions", 200)
	subagent.ProviderName = strPtr("Magpie")
	subagent.IsSubagent = true
	subagent.ToolCallName = strPtr("grep_search")
	subagent.ModelIdentityJSON = strPtr(`{"display_name":"Claude Sonnet 4","runtime_model_id":"claude-sonnet-4"}`)

	for _, item := range []*model.ActivityLog{&official, &byokRedirect, &byokFailed, &title, &anthropic, &subagent} {
		writer.Enqueue(item, nil)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("flush activity store: %v", err)
	}
	reader, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatalf("reopen activity store: %v", err)
	}
	t.Cleanup(func() { _ = reader.Close() })
	return reader, now
}

func TestActivityQueriesReportClosedDatabase(t *testing.T) {
	reader, _ := newFilterFixture(t)
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.ActivityFilterFacets(50); err == nil {
		t.Fatal("facets hid database failure")
	}
	if _, _, err := reader.GetTodayStats(); err == nil {
		t.Fatal("today stats hid database failure")
	}
	if _, err := reader.GetUsageMetrics(); err == nil {
		t.Fatal("usage metrics hid database failure")
	}
}

func TestActivityFacetsUseCMPStatusAndRouteSemantics(t *testing.T) {
	reader, _ := newFilterFixture(t)

	facets, err := reader.ActivityFilterFacets(50)
	if err != nil {
		t.Fatalf("facets: %v", err)
	}
	statusCounts := map[string]int64{}
	for _, facet := range facets.Statuses {
		statusCounts[facet.Key] = facet.Count
	}
	if statusCounts["success"] != 5 || statusCounts["failed"] != 1 || statusCounts["pending"] != 0 || statusCounts["retried"] != 0 {
		t.Fatalf("status facets = %+v", facets.Statuses)
	}

	routeCounts := map[string]int64{}
	for _, facet := range facets.Routes {
		routeCounts[facet.Key] = facet.Count
	}
	if routeCounts["__official_passthrough__"] != 1 || routeCounts["__unknown_provider__"] != 1 ||
		routeCounts["Magpie"] != 4 {
		t.Fatalf("route facets = %+v", facets.Routes)
	}
}

func TestActivityFiltersUseSuccessAndProviderKeys(t *testing.T) {
	reader, _ := newFilterFixture(t)

	query := func(filter model.ActivityLogFilter) model.ActivityLogPage {
		t.Helper()
		page, err := reader.QueryLogsMulti(1, 50, filter.Search, "", 0, &filter)
		if err != nil {
			t.Fatalf("query: %v", err)
		}
		return page
	}

	if page := query(model.ActivityLogFilter{Statuses: []string{"success"}}); page.Total != 5 {
		t.Fatalf("success total = %d, want 5", page.Total)
	}
	if page := query(model.ActivityLogFilter{Statuses: []string{"failed"}}); page.Total != 1 {
		t.Fatalf("failed total = %d, want 1", page.Total)
	}
	if page := query(model.ActivityLogFilter{Routes: []string{"__official_passthrough__"}}); page.Total != 1 ||
		page.Items[0].ID != "official-ok" {
		t.Fatalf("official route page = %+v", page.Items)
	}
	if page := query(model.ActivityLogFilter{OnlyAiChat: true}); page.Total != 5 {
		t.Fatalf("onlyAiChat total = %d, want 5", page.Total)
	}
}

func TestActivitySearchCoversStatusSemanticsAndToolMetadata(t *testing.T) {
	reader, _ := newFilterFixture(t)

	for _, tc := range []struct {
		search string
		want   int
	}{
		{"429", 1},
		{"会话标题", 1},
		{"代码搜索", 1},
		{"子代理", 1},
		{"claude sonnet", 1},
		{"Magpie", 4},
	} {
		page, err := reader.QueryLogsMulti(1, 50, tc.search, "", 0, nil)
		if err != nil {
			t.Fatalf("search %q: %v", tc.search, err)
		}
		if page.Total != tc.want {
			t.Fatalf("search %q total = %d, want %d", tc.search, page.Total, tc.want)
		}
	}
}
