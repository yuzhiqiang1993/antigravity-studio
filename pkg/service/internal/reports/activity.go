package reports

import (
	"fmt"
	"log"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// GetRecentLogs 获取概览最近已结束的调用日志；在途请求由会话事件提供。
func (s *Usage) GetRecentLogs(limit int) ([]model.ActivityLog, error) {
	logs, err := s.Activity.ListRecentCompleted(limit)
	if err != nil {
		return nil, err
	}
	s.enrichActivityLogs(logs)
	return logs, nil
}

// GetActivityLogs 结构化分页查询调用日志（支持时间范围与六个维度过滤）。
func (s *Usage) GetActivityLogs(query *model.ActivityQuery) (*model.ActivityPage, error) {
	if s.Activity == nil {
		return nil, fmt.Errorf("活动存储未初始化")
	}
	if query == nil {
		query = &model.ActivityQuery{Page: 1, PageSize: 20}
	}
	res, err := s.Activity.QueryLogsFilter(*query)
	if err != nil {
		return nil, err
	}
	s.enrichActivityLogs(res.Items)
	return &res, nil
}

func (s *Usage) enrichActivityLogs(logs []model.ActivityLog) {
	if len(logs) == 0 {
		return
	}
	s.Sessions().EnrichActivityLogs(logs)
	if s.Prices != nil {
		s.Prices.CurrentSnapshot().RepriceActivityLogs(logs)
	}
}

// GetModelLatencyStats 结构化查询当前筛选范围内的全量模型耗时与生成速率统计。
func (s *Usage) GetModelLatencyStats(query *model.ActivityQuery) (*model.ModelLatencyOverview, error) {
	if s.Activity == nil {
		return nil, fmt.Errorf("活动存储未初始化")
	}
	var filter model.ActivityLogFilter
	if query != nil {
		filter = *query
	}
	overview, err := s.Activity.GetModelLatencyOverview(filter)
	if err != nil {
		return nil, err
	}
	return &overview, nil
}

// GetActivityDbDirectory 返回调用日志数据库所在目录，供前端"打开目录"使用。
func (s *Usage) GetActivityDbDirectory() (string, error) {
	if s.Paths == nil {
		return "", fmt.Errorf("存储路径未初始化")
	}
	dbPath := s.Paths.ActivityDBPath()
	if strings.TrimSpace(dbPath) == "" {
		return "", fmt.Errorf("未配置数据库路径")
	}
	return filepath.Dir(dbPath), nil
}

// GetActivityFilterFacets 返回时间范围内的候选维度与真实计数；query 仅取时间字段，nil 表示全量。
func (s *Usage) GetActivityFilterFacets(limit int, query *model.ActivityQuery) (*model.ActivityFilterFacets, error) {
	if s.Activity == nil {
		return &model.ActivityFilterFacets{}, fmt.Errorf("活动存储未初始化")
	}
	facets, err := s.Activity.ActivityFilterFacetsForQuery(limit, query)
	if err != nil {
		return nil, err
	}
	if len(facets.Sessions) > 0 {
		reqs := make(map[string]string, len(facets.Sessions))
		for _, sf := range facets.Sessions {
			reqs[sf.Key] = sf.Key
		}
		titleMap := s.Sessions().ResolveTitles(reqs)
		for i := range facets.Sessions {
			if title, ok := titleMap[facets.Sessions[i].Key]; ok && strings.TrimSpace(title) != "" {
				facets.Sessions[i].Label = strings.TrimSpace(title)
			}
		}
	}
	return &facets, nil
}

// GetLogPayload 获取请求与响应详细数据
func (s *Usage) GetLogPayload(logID string) (*model.ActivityPayload, error) {
	return s.Activity.GetPayload(logID)
}

// ClearLogs 清空历史日志与报文
func (s *Usage) ClearLogs() error {
	return s.Activity.ClearLogs()
}

// GetActivityDbSizeBytes 返回活动日志库的物理占用（db + wal + shm），供设置页展示。
func (s *Usage) GetActivityDbSizeBytes() int64 {
	if s.Activity == nil {
		return 0
	}
	size, err := s.Activity.DatabaseSizeBytes()
	if err != nil {
		log.Printf("[ActivityStore] 统计数据库体积失败: %v", err)
		return 0
	}
	return size
}
