package store_test

import (
	"reflect"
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

func TestActivityTimeRangeScopesQueriesAndFacets(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	writer, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = writer.Close() })
	at := time.Date(2026, 10, 20, 12, 30, 0, 0, time.Local)
	modelID, provider, title, compressed, version := "range-model", "Inside", "title_generation", "compressed", 5
	for _, row := range []struct {
		id           string
		offset       time.Duration
		status       int
		duration     int64
		source, path string
	}{
		{"before", -time.Millisecond, 200, 9000, "outside", "/outside"},
		{"start", 0, 200, 1000, "cli", "/v1/chat/completions"},
		{"middle", time.Second, 302, 2000, "ide", "/v1/messages"},
		{"pending", 30 * time.Second, 0, 0, "cli", "/v1/chat/completions"},
		{"end", time.Minute - time.Millisecond, 500, 9000, "app", "/v1/chat/completions"},
		{"after", time.Minute, 500, 9000, "outside", "/outside"},
	} {
		ttft, tps := row.duration/10, float64(row.duration)/100
		item := &model.ActivityLog{
			ID: row.id, Timestamp: at.Add(row.offset).UnixMilli(), Method: "POST", Path: row.path,
			StatusCode: row.status, DurationMs: row.duration, FirstTokenMs: &ttft,
			TokensPerSecond: &tps, SpeedMetricsVersion: &version, ModelID: &modelID, ClientSource: &row.source,
		}
		if row.id == "start" {
			item.IsOfficialPassthrough = true
		} else if row.id != "pending" {
			item.ProviderName = &provider
		}
		if row.id == "middle" {
			item.CompressionState, item.RetryCount = &title, 1
		} else if row.id == "end" {
			item.CompressionState = &compressed
		}
		writer.Enqueue(item, nil)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	reader, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	filter := model.ActivityLogFilter{
		Page: 1, PageSize: 1, TimeRange: "custom", Statuses: []string{"failed"},
		CustomRange: &model.CustomDateRange{
			StartDate: at.Format("2006-01-02"), EndDate: at.Format("2006-01-02"), StartTime: "12:30", EndTime: "12:30",
		},
	}
	page, err := reader.QueryLogsFilter(filter)
	if err != nil || page.Total != 1 || page.TotalPages != 1 || len(page.Items) != 1 || page.Items[0].ID != "end" {
		t.Fatalf("failed page: %+v, %v", page, err)
	}
	stats := page.Statistics
	if stats.TotalCount != 4 || stats.FailedCount != 1 || stats.FirstTokenSamples != 2 || stats.AverageFirstTokenMs != 150 ||
		stats.TpsSamples != 2 || stats.AverageTps != 15 || stats.DurationSamples != 2 || stats.AverageDuration != 1500 {
		t.Fatalf("time-scoped, status-independent KPI: %+v", stats)
	}
	successFilter := filter
	successFilter.Statuses, successFilter.Page = []string{"success"}, 2
	page, err = reader.QueryLogsFilter(successFilter)
	if err != nil || page.Total != 2 || page.TotalPages != 2 || len(page.Items) != 1 || page.Items[0].ID != "start" || page.Statistics != stats {
		t.Fatalf("second success page: %+v, %v", page, err)
	}
	allStatuses := filter
	allStatuses.Statuses = nil
	exactStatus := allStatuses
	exactStatus.StatusCode = 302
	page, err = reader.QueryLogsFilter(exactStatus)
	if err != nil || page.Total != 1 || page.Statistics.TotalCount != 1 || page.Statistics.FailedCount != 0 {
		t.Fatalf("exact status must still constrain KPI: %+v, %v", page, err)
	}
	overview, err := reader.GetModelLatencyOverview(allStatuses)
	if err != nil || len(overview.Models) != 1 || overview.Models[0].TotalRequests != 4 || overview.TotalCompletedRequests != 2 ||
		overview.OverallAvgTtft == nil || *overview.OverallAvgTtft != 150 || overview.OverallAvgTps == nil || *overview.OverallAvgTps != 15 || overview.OverallAvgDuration != 1500 {
		t.Fatalf("time-scoped overview: %+v, %v", overview, err)
	}
	overview, err = reader.GetModelLatencyOverview(filter)
	if err != nil || len(overview.Models) != 1 || overview.Models[0].TotalRequests != 1 || overview.TotalCompletedRequests != 0 || overview.OverallAvgTtft != nil || overview.OverallAvgTps != nil {
		t.Fatalf("overview must retain status filtering and success-only samples: %+v, %v", overview, err)
	}

	facetQuery := filter
	facetQuery.Search, facetQuery.ModelID, facetQuery.StatusCode = "missing", "missing", 418
	facetQuery.Clients, facetQuery.Endpoints, facetQuery.Routes = []string{"missing"}, []string{"missing"}, []string{"missing"}
	facetQuery.CompressionStates, facetQuery.OnlyAiChat = []string{"missing"}, true
	facets, err := reader.ActivityFilterFacetsForQuery(50, &facetQuery)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		facets []model.ActivityFilterFacet
		want   map[string]int64
	}{
		{"clients", facets.Clients, map[string]int64{"cli": 2, "ide": 1, "app": 1}},
		{"endpoints", facets.Endpoints, map[string]int64{"/v1/chat/completions": 3, "/v1/messages": 1}},
		{"routes", facets.Routes, map[string]int64{"__official_passthrough__": 1, "__unknown_provider__": 1, "Inside": 2}},
		{"compression", facets.CompressionStates, map[string]int64{"title_generation": 1, "compressed": 1}},
		{"statuses", facets.Statuses, map[string]int64{"success": 2, "failed": 1, "pending": 1, "retried": 1}},
	} {
		counts := map[string]int64{}
		for _, facet := range tc.facets {
			counts[facet.Key] = facet.Count
		}
		if !reflect.DeepEqual(counts, tc.want) {
			t.Errorf("%s facets = %v, want %v", tc.name, counts, tc.want)
		}
	}
	legacy, err := reader.ActivityFilterFacets(50)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"", "all"} {
		query := model.ActivityLogFilter{TimeRange: kind, CustomRange: &model.CustomDateRange{StartDate: "invalid"}}
		page, err := reader.QueryLogsFilter(query)
		if err != nil || page.Total != 6 || page.Statistics.TotalCount != 6 {
			t.Fatalf("%q must retain all history: %+v, %v", kind, page, err)
		}
		allFacets, err := reader.ActivityFilterFacetsForQuery(50, &query)
		if err != nil || !reflect.DeepEqual(allFacets, legacy) {
			t.Fatalf("%q facets differ from legacy: %+v, %v", kind, allFacets, err)
		}
	}
}

func TestActivityTimeRangesRejectInvalidFilters(t *testing.T) {
	reader, _ := newFilterFixture(t)
	for _, filter := range []model.ActivityLogFilter{
		{TimeRange: "unknown"},
		{TimeRange: "custom"},
		{TimeRange: "custom", CustomRange: &model.CustomDateRange{}},
		{TimeRange: "custom", CustomRange: &model.CustomDateRange{StartDate: "invalid"}},
		{TimeRange: "custom", CustomRange: &model.CustomDateRange{StartDate: "2026-10-20", EndDate: "invalid"}},
		{TimeRange: "custom", CustomRange: &model.CustomDateRange{StartDate: "2026-10-20", StartTime: "invalid"}},
		{TimeRange: "custom", CustomRange: &model.CustomDateRange{StartDate: "2026-10-20", EndDate: "2026-10-20", EndTime: "invalid"}},
		{TimeRange: "custom", CustomRange: &model.CustomDateRange{StartDate: "2026-10-21", EndDate: "2026-10-20"}},
		{TimeRange: "custom", CustomRange: &model.CustomDateRange{StartDate: "2026-10-20T12:00:00Z", EndDate: "2026-10-20T12:00:00Z"}},
	} {
		if _, err := reader.QueryLogsFilter(filter); err == nil || err.Error() == "" {
			t.Errorf("page accepted invalid filter: %+v", filter)
		}
		if _, err := reader.GetModelLatencyOverview(filter); err == nil || err.Error() == "" {
			t.Errorf("overview accepted invalid filter: %+v", filter)
		}
		if _, err := reader.ActivityFilterFacetsForQuery(50, &filter); err == nil || err.Error() == "" {
			t.Errorf("facets accepted invalid filter: %+v", filter)
		}
	}
}
