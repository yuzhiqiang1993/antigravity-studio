package store_test

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func newFilterFixture(t *testing.T) (*store.ActivityStore, time.Time) {
	t.Helper()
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

	return persistedActivityLogs(t, &official, &byokRedirect, &byokFailed, &title, &anthropic, &subagent), now
}

func TestActivityExcludingMonitoringKeepsUnclassifiedLogs(t *testing.T) {
	var rows []*model.ActivityLog
	for i, state := range []*string{nil, new(""), new("agent_monitoring"), new("title_generation")} {
		rows = append(rows, &model.ActivityLog{ID: fmt.Sprint(i), Timestamp: 1000 + int64(i), Method: "POST", Path: "/v1/messages", StatusCode: 200, CompressionState: state})
	}
	db := persistedActivityLogs(t, rows...)
	for _, tc := range []struct {
		exclude, want []string
	}{
		{[]string{"agent_monitoring"}, []string{"3", "1", "0"}},
		{[]string{"agent_monitoring", ""}, []string{"3"}},
	} {
		page, err := db.QueryLogsFilter(model.ActivityLogFilter{Page: 1, PageSize: 20, ExcludeCompressionStates: tc.exclude})
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, row := range page.Items {
			ids = append(ids, row.ID)
		}
		if !reflect.DeepEqual(ids, tc.want) || int(page.Total) != len(tc.want) || int(page.Statistics.TotalCount) != len(tc.want) {
			t.Errorf("排除 %q 后得到 %v，总数 %d，统计 %d", tc.exclude, ids, page.Total, page.Statistics.TotalCount)
		}
	}
}

func TestRecentSessionActivityFiltersAndOrdering(t *testing.T) {
	reader, _ := newFilterFixture(t)
	const sessionID = "recent-session"
	insert := func(id string, timestamp int64, session, state string, subagent bool, extra *string) {
		t.Helper()
		_, err := reader.DB().Exec(`
			INSERT INTO activity_logs (
				id, timestamp, method, path, status_code, duration_ms,
				session_id, compression_state, is_subagent, extra_metadata_json, input_tokens
			) VALUES (?, ?, 'POST', '/v1/messages', 200, 1000, ?, ?, ?, ?, 0)
		`, id, timestamp, session, state, subagent, extra)
		if err != nil {
			t.Fatal(err)
		}
	}
	for i := range 32 {
		insert(fmt.Sprintf("main-%02d", i), int64(i/2), sessionID, "", false, nil)
	}
	for _, state := range []string{"TITLE_GENERATION", "chapter_title", "agent_monitoring", "web_search", "terminal_classifier", "compression_task", "prompt_optimize", "prompt_prediction"} {
		insert(state, 100, sessionID, state, false, nil)
	}
	insert("linked-subagent", 100, sessionID, "", true, new(`{"parent_session_id":"parent"}`))
	insert("foreign-session", 100, "other-session", "", false, nil)
	insert("unlinked-subagent", 100, sessionID, "", true, nil)

	logs, err := reader.ListRecentSessionActivity(context.Background(), sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 30 {
		t.Fatalf("recent logs count = %d, want 30", len(logs))
	}
	for i, log := range logs {
		want := "unlinked-subagent"
		if i > 0 {
			want = fmt.Sprintf("main-%02d", 32-i)
		}
		if log.ID != want {
			t.Fatalf("recent logs[%d] = %q, want %q", i, log.ID, want)
		}
	}
	if _, err := reader.DB().Exec("UPDATE activity_logs SET client_source = id WHERE session_id = ?", sessionID); err != nil {
		t.Fatal(err)
	}
	if source, err := reader.LatestSessionClientSource(t.Context(), sessionID); err != nil || source != logs[0].ID {
		t.Fatalf("latest source = %q, %v, want %q", source, err, logs[0].ID)
	}
	if _, err := reader.DB().Exec("UPDATE activity_logs SET client_source = NULL WHERE id = ?", logs[0].ID); err != nil {
		t.Fatal(err)
	}
	if source, err := reader.LatestSessionClientSource(t.Context(), sessionID); err != nil || source != "" {
		t.Fatalf("latest NULL source must not inherit another host: %q, %v", source, err)
	}
	latest := logs[0]
	if latest.InputTokens == nil || *latest.InputTokens != 0 || latest.OutputTokens != nil || latest.ModelID != nil || latest.RoutedAccountEmail != nil {
		t.Fatalf("recent log lost explicit zero or NULL fields: %+v", latest)
	}
}

func TestActivitySearchIncludesPromptOptimization(t *testing.T) {
	reader, _ := newFilterFixture(t)
	insert := func(id string, timestamp int64, session, client, state, path string) {
		t.Helper()
		_, err := reader.DB().Exec(`INSERT INTO activity_logs
			(id, timestamp, method, path, status_code, duration_ms, session_id, client_source, compression_state, input_tokens, extra_metadata_json)
			VALUES (?, ?, 'POST', ?, 200, 1000, ?, ?, ?, 0, json_object('purpose_subtype', ?))`,
			id, timestamp, path, session, client, state, state)
		if err != nil {
			t.Fatal(err)
		}
	}
	insert("official", 100, "session", "ide", "prompt_optimize", "/studio/prompt-optimize")
	insert("byok", 101, "session", "app", "prompt_optimize", "/v1/chat/completions")
	insert("main-chat", 102, "session", "ide", "", "/v1/chat/completions")
	page, err := reader.QueryLogsMulti(1, 50, "提示词优化", "", 0, &model.ActivityLogFilter{OnlyAiChat: true})
	if err != nil || page.Total != 2 || len(page.Items) != 2 || page.Items[0].ID != "byok" || page.Items[1].ID != "official" {
		t.Fatalf("default AI search lost optimization logs: %+v, %v", page, err)
	}

	insert("prediction-official", 103, "session", "app", "prompt_prediction", "/studio/prompt-prediction")
	insert("prediction-byok", 104, "session", "app", "prompt_prediction", "/v1/chat/completions")
	predictions, err := reader.QueryLogsMulti(1, 50, "下一句预测", "", 0, &model.ActivityLogFilter{OnlyAiChat: true})
	if err != nil || predictions.Total != 2 || predictions.Statistics.DurationSamples != 0 {
		t.Fatalf("预测记录须可独立搜索且不计入主会话耗时: %+v, %v", predictions, err)
	}

	// Studio 主动发起的会话标题生成（官方直连与 BYOK）对齐提示词优化：在 OnlyAiChat 中可见，同时宿主普通 title-gen 仍排除。
	insertTitle := func(id string, timestamp int64, path, extra string) {
		t.Helper()
		_, err := reader.DB().Exec(`INSERT INTO activity_logs
			(id, timestamp, method, path, status_code, duration_ms, session_id, client_source, compression_state, input_tokens, extra_metadata_json)
			VALUES (?, ?, 'POST', ?, 200, 1000, 'session', 'Studio', 'title_generation', 0, ?)`,
			id, timestamp, path, extra)
		if err != nil {
			t.Fatal(err)
		}
	}
	insertTitle("studio-title-official", 200, "/studio/session-title", `{"purpose_subtype":"studio_session_title","title_generation_operation_id":"title-op-1"}`)
	insertTitle("studio-title-byok", 201, "/v1/chat/completions", `{"purpose_subtype":"studio_session_title","title_generation_operation_id":"title-op-2"}`)
	titlePage, err := reader.QueryLogsMulti(1, 50, "生成标题", "", 0, &model.ActivityLogFilter{OnlyAiChat: true})
	if err != nil || titlePage.Total != 2 || len(titlePage.Items) != 2 || titlePage.Items[0].ID != "studio-title-byok" || titlePage.Items[1].ID != "studio-title-official" {
		t.Fatalf("default AI search lost studio title logs: %+v, %v", titlePage, err)
	}
	if titlePage.Statistics.DurationSamples != 0 {
		t.Fatalf("studio title logs should not enter duration samples: %+v", titlePage.Statistics)
	}
	if steps, err := reader.CountHUDCompletedSteps(t.Context(), "session"); err != nil || steps != 1 {
		t.Fatalf("主会话只有一步，HUD 统计为 %d，错误 %v", steps, err)
	}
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
	if _, _, err := reader.GetSummary(); err == nil {
		t.Fatal("summary hid database failure")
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

func timeRangeLogs(at time.Time) []*model.ActivityLog {
	var logs []*model.ActivityLog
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
		logs = append(logs, item)
	}
	return logs
}

func TestActivityTimeRangeScopesQueriesAndFacets(t *testing.T) {
	at := time.Date(2026, 10, 20, 12, 30, 0, 0, time.Local)
	reader := persistedActivityLogs(t, timeRangeLogs(at)...)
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

func TestCorruptExtraMetadataJSONDoesNotBreakQueriesOrIndexes(t *testing.T) {
	corrupt := "{corrupt-json"
	validMeta := `{"parent_session_id":"parent-conv"}`
	sessMain := "parent-conv"
	sessSub := "parent-conv::sub-1"
	modelID := "gemini-2.5-pro"
	reader := persistedActivityLogs(t,
		&model.ActivityLog{ID: "bad-row", Timestamp: 1000, Method: "POST", Path: "/v1/messages", StatusCode: 200, SessionID: &sessMain, ModelID: &modelID, IsSubagent: true, ExtraMetadataJSON: &corrupt},
		&model.ActivityLog{ID: "sub-row", Timestamp: 2000, Method: "POST", Path: "/v1/messages", StatusCode: 200, SessionID: &sessSub, ModelID: &modelID, IsSubagent: true, ExtraMetadataJSON: &validMeta},
	)
	if _, err := reader.ActivityFilterFacetsForQuery(50, nil); err != nil {
		t.Fatalf("facets failed on corrupt extra_metadata_json: %v", err)
	}
	page, err := reader.QueryLogsFilter(model.ActivityLogFilter{Page: 1, PageSize: 20, Sessions: []string{"parent-conv"}, Models: []string{modelID}})
	if err != nil || page.Total != 2 {
		t.Fatalf("session+model filter failed on corrupt extra_metadata_json: page=%+v err=%v", page, err)
	}
	if _, err := reader.ListRecentSessionActivity(t.Context(), "parent-conv"); err != nil {
		t.Fatalf("ListRecentSessionActivity failed on corrupt extra_metadata_json: %v", err)
	}
	subs, err := reader.ListSubagentActivities(t.Context(), "parent-conv", "")
	if err != nil || len(subs) != 1 || subs[0].SessionID != sessSub {
		t.Fatalf("ListSubagentActivities unexpected result: subs=%+v err=%v", subs, err)
	}
}

func BenchmarkActivityStatusPage(b *testing.B) {
	db, err := store.NewActivityStore(store.NewAppDataPaths(b.TempDir()), nil)
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	_, err = db.DB().Exec(`WITH RECURSIVE ids(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM ids WHERE n<1024)
 INSERT INTO activity_logs(id,timestamp,method,path,status_code,duration_ms,model_id,session_id,client_source)
 SELECT 'a-'||n,n,'POST','/v1/messages',CASE WHEN n%4=0 THEN 429 ELSE 200 END,1000,'chat-test','s-'||(n%40),'app' FROM ids`)
	if err != nil {
		b.Fatal(err)
	}
	q := model.ActivityLogFilter{Search: "chat-test", PageSize: 20, Statuses: []string{"failed"}, Models: []string{"chat-test", "other"}}
	b.ReportAllocs()
	for b.Loop() {
		page, err := db.QueryLogsFilter(q)
		if err != nil || page.Total != 256 || page.Statistics.TotalCount != 1024 || len(page.Items) != 20 {
			b.Fatalf("bad count %d/%d %v", page.Total, page.Statistics.TotalCount, err)
		}
	}
}

func BenchmarkLatestLocalStepBatch(b *testing.B) {
	db, err := store.NewActivityStore(store.NewAppDataPaths(b.TempDir()), nil)
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	_, err = db.DB().Exec(`WITH RECURSIVE ids(n) AS (VALUES(0) UNION ALL SELECT n+1 FROM ids WHERE n<1023)
 INSERT INTO activity_logs(id,timestamp,method,path,status_code,duration_ms,session_id)
 SELECT 'a-'||n,n,'POST','/v1/messages',200,1000,'s-'||(n%64) FROM ids`)
	if err != nil {
		b.Fatal(err)
	}
	sessions := make([]string, 64)
	for i := range sessions {
		sessions[i] = fmt.Sprintf("s-%d", i)
	}
	b.ReportAllocs()
	for b.Loop() {
		rows, err := db.ListLatestLocalStepCandidatesBySessions(b.Context(), sessions)
		if err != nil || len(rows) != len(sessions) || rows[0].Timestamp != 960 {
			b.Fatalf("latest rows %d: %v", len(rows), err)
		}
	}
}

func TestLocalStepBatchSkipsAuxiliaryAndKeepsInputOrder(t *testing.T) {
	db, _ := newFilterFixture(t)
	_, err := db.DB().Exec(`INSERT INTO activity_logs(id,timestamp,method,path,status_code,duration_ms,session_id,compression_state) VALUES
 ('first',1,'POST','/v1/messages',200,1,'a',NULL),
 ('last',1,'POST','/v1/messages',302,1,'a',NULL),
 ('helper',2,'POST','/v1/messages',429,1,'a','title_generation'),
 ('other',3,'POST','/v1/messages',200,1,'b',NULL)`)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := db.ListLatestLocalStepCandidatesBySessions(t.Context(), []string{"b", "", "missing", "b", "a"})
	if err != nil || len(rows) != 2 || rows[0].SessionID != "b" || rows[1].SessionID != "a" || rows[1].StatusCode != 302 {
		t.Fatalf("latest candidates %+v, %v", rows, err)
	}
}
