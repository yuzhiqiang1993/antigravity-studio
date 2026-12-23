package reports

import (
	"encoding/json"
	"fmt"
	"log"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/pricebook"
)

// GetRecentLogs 获取概览最近已结束的调用日志；在途请求由会话事件提供。
func (s *Usage) GetRecentLogs(limit int) ([]model.ActivityLog, error) {
	logs, err := s.Activity.ListRecentCompleted(limit)
	if err != nil {
		return nil, err
	}
	s.Sessions().EnrichActivityLogs(logs)
	enrichActivityLogsPricing(s.Prices, logs)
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
	s.Sessions().EnrichActivityLogs(res.Items)
	enrichActivityLogsPricing(s.Prices, res.Items)
	return &res, nil
}

// enrichActivityLogsPricing 读时按当前最新费率快照（含刚同步的新目录与用户 PricingOverrides）
// 重算过期或未定价的日志费用投影，使活动日志页与用量大盘/HUD 保持一致。
func enrichActivityLogsPricing(pricing *pricebook.Coordinator, logs []model.ActivityLog) {
	if pricing == nil || len(logs) == 0 {
		return
	}
	snapshot := pricing.CurrentSnapshot()
	if snapshot == nil {
		return
	}
	rev := snapshot.Revision()
	for i := range logs {
		row := &logs[i]
		if row.StatusCode < 200 || row.StatusCode >= 400 {
			continue
		}
		if row.InputTokens == nil && row.OutputTokens == nil &&
			row.CacheReadTokens == nil && row.CacheWriteTokens == nil && row.ReasoningTokens == nil {
			continue
		}
		var meta jsonwire.Object
		if row.ExtraMetadataJSON != nil {
			source := *row.ExtraMetadataJSON
			if strings.TrimSpace(source) != "" && strings.Trim(source, " \r\t\n") != "null" {
				meta = jsonwire.ParseObject([]byte(source))
				if meta == nil {
					continue
				}
			}
		}
		if meta == nil {
			meta = make(jsonwire.Object)
		}
		oldRev, hasOldRev := meta.String("pricing_revision")
		if hasOldRev && oldRev == rev {
			continue
		}

		modelID := strings.TrimSpace(model.StringOrEmpty(row.ModelID))
		var identity *model.ActivityModelIdentity
		if row.ModelIdentityJSON != nil && strings.TrimSpace(*row.ModelIdentityJSON) != "" {
			var parsed model.ActivityModelIdentity
			if json.Unmarshal([]byte(*row.ModelIdentityJSON), &parsed) == nil {
				identity = &parsed
			}
		}
		keys := snapshot.ModelIdentities().UsagePriceKeys(modelID, row.IsOfficialPassthrough, identity)
		if len(keys) == 0 {
			continue
		}
		est := snapshot.EstimateActivityCost(keys, row)
		if !est.Matched && !hasOldRev {
			continue
		}
		usageComplete, _ := meta.Bool("usage_complete")
		meta["pricing_revision"] = jsonwire.Scalar(rev)
		meta["pricing_matched"] = jsonwire.Scalar(est.Matched)
		meta["cost_lower_bound"] = jsonwire.Scalar(!est.Matched || !usageComplete || !est.Complete)
		if est.Matched {
			cost, err := json.Marshal(est.CostUSD)
			if err != nil {
				continue
			}
			savings, err := json.Marshal(est.SavingsUSD)
			if err != nil {
				continue
			}
			meta["pricing_key"] = jsonwire.Scalar(est.Key)
			meta["cost_usd"], meta["savings_usd"] = cost, savings
		} else {
			delete(meta, "pricing_key")
			delete(meta, "cost_usd")
			delete(meta, "savings_usd")
		}
		if encoded, err := json.Marshal(meta); err == nil {
			s := string(encoded)
			row.ExtraMetadataJSON = &s
		}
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
