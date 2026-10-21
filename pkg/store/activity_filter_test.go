package store

import (
	"fmt"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func seedActivityLogs(t *testing.T, s *ActivityStore) {
	t.Helper()
	now := time.Now()
	client := "antigravity"
	streamPath := "/v1internal/abc:streamGenerateContent"
	quotaPath := "/v1internal:retrieveUserQuotaSummary"

	cases := []struct {
		id          string
		path        string
		status      int
		modelID     string
		compression *string
	}{
		{"l-1", streamPath, 200, "gemini-2.5-pro", nil},
		{"l-2", streamPath, 429, "gemini-2.5-pro", nil},
		{"l-3", streamPath, 500, "claude-3-7-sonnet", strPtrLocal("compression_task")},
		{"l-4", quotaPath, 200, "", nil},
	}
	for _, c := range cases {
		s.Enqueue(&model.ActivityLog{
			ID:               c.id,
			Timestamp:        now.UnixMilli(),
			Method:           "POST",
			Path:             c.path,
			StatusCode:       c.status,
			DurationMs:       100,
			ModelID:          ptrOrNil(c.modelID),
			ClientSource:     &client,
			CompressionState: c.compression,
		}, nil)
	}

	// 等待异步落库
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if rows, _ := s.QueryLogs(1, 100, "", "", 0); len(rows.Items) >= len(cases) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("种子日志未全部落库")
}

func strPtrLocal(v string) *string { return &v }

func ptrOrNil(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

func newSeededStore(t *testing.T) (*ActivityStore, func()) {
	t.Helper()
	paths := NewAppDataPaths(t.TempDir())
	s, err := NewActivityStore(paths)
	if err != nil {
		t.Fatalf("init activity store: %v", err)
	}
	seedActivityLogs(t, s)
	return s, func() { _ = s.Close() }
}

// 无过滤条件时必须返回全部日志（向后兼容）。
func TestQueryLogsFilterNoConstraints(t *testing.T) {
	s, cleanup := newSeededStore(t)
	defer cleanup()

	page, err := s.QueryLogsFilter(model.ActivityLogFilter{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if page.Statistics.TotalCount != 4 {
		t.Fatalf("应返回 4 条，实际 %d", page.Statistics.TotalCount)
	}
}

// 状态码分档过滤必须正确聚合。
func TestQueryLogsFilterStatusBands(t *testing.T) {
	s, cleanup := newSeededStore(t)
	defer cleanup()

	cases := []struct {
		statuses []string
		want     int
	}{
		{[]string{"2xx"}, 2},
		{[]string{"4xx"}, 1},
		{[]string{"5xx"}, 1},
		{[]string{"4xx", "5xx"}, 2},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("%v", c.statuses), func(t *testing.T) {
			page, err := s.QueryLogsFilter(model.ActivityLogFilter{
				Page:     1,
				PageSize: 20,
				Statuses: c.statuses,
			})
			if err != nil {
				t.Fatalf("查询失败: %v", err)
			}
			if int(page.Statistics.TotalCount) != c.want {
				t.Errorf("状态 %v 应命中 %d 条，实际 %d", c.statuses, c.want, page.Statistics.TotalCount)
			}
		})
	}
}

// 端点与路由过滤必须按真实数据生效。
func TestQueryLogsFilterEndpointsAndRoutes(t *testing.T) {
	s, cleanup := newSeededStore(t)
	defer cleanup()

	streamPath := "/v1internal/abc:streamGenerateContent"
	page, err := s.QueryLogsFilter(model.ActivityLogFilter{
		Page:      1,
		PageSize:  20,
		Endpoints: []string{streamPath},
	})
	if err != nil {
		t.Fatalf("端点过滤失败: %v", err)
	}
	if page.Statistics.TotalCount != 3 {
		t.Errorf("端点过滤应命中 3 条，实际 %d", page.Statistics.TotalCount)
	}

	page2, err := s.QueryLogsFilter(model.ActivityLogFilter{
		Page:     1,
		PageSize: 20,
		Routes:   []string{"claude-3-7-sonnet"},
	})
	if err != nil {
		t.Fatalf("路由过滤失败: %v", err)
	}
	if page2.Statistics.TotalCount != 1 {
		t.Errorf("路由过滤应命中 1 条，实际 %d", page2.Statistics.TotalCount)
	}
}

// 压缩状态过滤必须只保留指定状态。
func TestQueryLogsFilterCompressionStates(t *testing.T) {
	s, cleanup := newSeededStore(t)
	defer cleanup()

	page, err := s.QueryLogsFilter(model.ActivityLogFilter{
		Page:              1,
		PageSize:          20,
		CompressionStates: []string{"compression_task"},
	})
	if err != nil {
		t.Fatalf("压缩状态过滤失败: %v", err)
	}
	if page.Statistics.TotalCount != 1 {
		t.Errorf("压缩任务应命中 1 条，实际 %d", page.Statistics.TotalCount)
	}
}

// onlyAiChat 必须排除非生成类端点。
func TestQueryLogsFilterOnlyAiChat(t *testing.T) {
	s, cleanup := newSeededStore(t)
	defer cleanup()

	page, err := s.QueryLogsFilter(model.ActivityLogFilter{
		Page:       1,
		PageSize:   20,
		OnlyAiChat: true,
	})
	if err != nil {
		t.Fatalf("onlyAiChat 过滤失败: %v", err)
	}
	// 3 条 streamGenerateContent 命中，1 条配额同步被排除
	if page.Statistics.TotalCount != 3 {
		t.Errorf("onlyAiChat 应命中 3 条，实际 %d", page.Statistics.TotalCount)
	}
}

// 多维度叠加过滤必须取交集。
func TestQueryLogsFilterCombined(t *testing.T) {
	s, cleanup := newSeededStore(t)
	defer cleanup()

	page, err := s.QueryLogsFilter(model.ActivityLogFilter{
		Page:       1,
		PageSize:   20,
		Statuses:   []string{"2xx"},
		OnlyAiChat: true,
		Routes:     []string{"gemini-2.5-pro"},
	})
	if err != nil {
		t.Fatalf("组合过滤失败: %v", err)
	}
	if page.Statistics.TotalCount != 1 {
		t.Errorf("组合过滤应命中 1 条，实际 %d", page.Statistics.TotalCount)
	}
}

// 客户端过滤必须按真实 client_source 生效。
func TestQueryLogsFilterClients(t *testing.T) {
	s, cleanup := newSeededStore(t)
	defer cleanup()

	page, err := s.QueryLogsFilter(model.ActivityLogFilter{
		Page:     1,
		PageSize: 20,
		Clients:  []string{"antigravity"},
	})
	if err != nil {
		t.Fatalf("客户端过滤失败: %v", err)
	}
	if page.Statistics.TotalCount != 4 {
		t.Errorf("客户端过滤应命中 4 条，实际 %d", page.Statistics.TotalCount)
	}

	page2, err := s.QueryLogsFilter(model.ActivityLogFilter{
		Page:     1,
		PageSize: 20,
		Clients:  []string{"nonexistent"},
	})
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if page2.Statistics.TotalCount != 0 {
		t.Errorf("不存在的客户端应命中 0 条，实际 %d", page2.Statistics.TotalCount)
	}
}

// 维度候选与计数必须来自真实数据。
func TestActivityFilterFacets(t *testing.T) {
	s, cleanup := newSeededStore(t)
	defer cleanup()

	facets, err := s.ActivityFilterFacets(50)
	if err != nil {
		t.Fatalf("获取维度失败: %v", err)
	}

	// 状态码分档
	statusCounts := map[string]int64{}
	for _, f := range facets.Statuses {
		statusCounts[f.Key] = f.Count
	}
	if statusCounts["2xx"] != 2 || statusCounts["4xx"] != 1 || statusCounts["5xx"] != 1 {
		t.Errorf("状态分档计数错误: %v", statusCounts)
	}

	// 客户端：antigravity 归并为 app（1:1 对齐 CMP SessionSourceType 语义归并）
	if len(facets.Clients) != 1 || facets.Clients[0].Key != "app" || facets.Clients[0].Count != 4 {
		t.Errorf("客户端维度错误: %+v", facets.Clients)
	}

	// 端点：两个不同路径
	if len(facets.Endpoints) != 2 {
		t.Errorf("端点维度应有 2 项，实际 %d: %+v", len(facets.Endpoints), facets.Endpoints)
	}

	// 路由：两个模型
	if len(facets.Routes) != 2 {
		t.Errorf("路由维度应有 2 项，实际 %d: %+v", len(facets.Routes), facets.Routes)
	}

	// 压缩状态：仅 compression_task
	found := false
	for _, f := range facets.CompressionStates {
		if f.Key == "compression_task" && f.Count == 1 {
			found = true
		}
	}
	if !found {
		t.Errorf("压缩状态维度缺少 compression_task=1: %+v", facets.CompressionStates)
	}
}

// 旧签名必须保持可用（向后兼容）。
func TestQueryLogsLegacySignatureStillWorks(t *testing.T) {
	s, cleanup := newSeededStore(t)
	defer cleanup()

	page, err := s.QueryLogs(1, 20, "", "", 0)
	if err != nil {
		t.Fatalf("旧签名查询失败: %v", err)
	}
	if page.Statistics.TotalCount != 4 {
		t.Errorf("旧签名应返回 4 条，实际 %d", page.Statistics.TotalCount)
	}

	page2, err := s.QueryLogs(1, 20, "", "gemini-2.5-pro", 0)
	if err != nil {
		t.Fatalf("旧签名带模型过滤失败: %v", err)
	}
	if page2.Statistics.TotalCount != 2 {
		t.Errorf("旧签名模型过滤应返回 2 条，实际 %d", page2.Statistics.TotalCount)
	}
}
