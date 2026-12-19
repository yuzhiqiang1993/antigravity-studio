package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/usage"
)

// startActivityLogPruner 启动活动日志保留清理循环：启动即清理一轮，随后每小时一次。
func startActivityLogPruner(s *StudioService, ctx context.Context) {
	if s.activityStore == nil {
		return
	}
	s.lifecycle.goTracked(func() {
		pruneActivityLogsNowContext(s, ctx)
		if !s.automaticTasks {
			return
		}
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				pruneActivityLogsNowContext(s, ctx)
			}
		}
	})
}

func activityRetentionDays(configStore *store.ConfigStore) int {
	if configStore != nil {
		if days := configStore.Get().ActivityRetentionDays; days > 0 {
			return days
		}
	}
	return 30
}

// pruneActivityLogsNow 使用当前配置立即清理一次，保证保留周期修改无需重启即可生效。
func pruneActivityLogsNow(s *StudioService) {
	pruneActivityLogsNowContext(s, s.operationContext())
}

func pruneActivityLogsNowContext(s *StudioService, ctx context.Context) {
	if s.activityStore == nil {
		return
	}
	retentionDays := activityRetentionDays(s.configStore)
	removed, err := s.activityStore.PruneLogs(ctx, retentionDays)
	if err != nil {
		log.Printf("[ActivityStore] 日志清理失败: %v", err)
		return
	}
	if removed > 0 {
		log.Printf("[ActivityStore] 已清理 %d 条过期日志（保留 %d 天）", removed, retentionDays)
	}
}

// =========================================================================
// 6. 用量统计走势 (Usage Analytics & Trends)
// =========================================================================

// GetUsageStats 聚合指定时间跨度的用量统计实体。
//
// timeRange 为 "custom" 时必须提供 customRange，否则按无效区间返回零值统计。
// filters 为 nil 表示不做来源/模型筛选；支持 sources / models 多选集合过滤（兼容单值 model）。
func (s *StudioService) GetUsageStats(timeRange string, customRange *model.CustomDateRange, filters *model.UsageFilter) (*model.UsageStats, error) {
	return queryUsageStats(s, timeRange, customRange, filters, false)
}

// RefreshUsageStats 绕过汇总缓存及扫描间隔，供用量页手动刷新。
func (s *StudioService) RefreshUsageStats(timeRange string, customRange *model.CustomDateRange, filters *model.UsageFilter) (*model.UsageStats, error) {
	maybeSyncPricingOnManualRefresh(s)
	return queryUsageStats(s, timeRange, customRange, filters, true)
}

func newUsageRepository(s *StudioService, pricing *store.PricingCatalog) *usage.UsageRepository {
	repo := usage.NewUsageRepository(s.sessionMgr.Reader(), s.paths, pricing, s.identities)
	if s.activityStore != nil && s.activityStore.DB() != nil {
		repo.SetActivityStore(s.activityStore)
	}
	return repo
}

func queryUsageStats(s *StudioService, timeRange string, customRange *model.CustomDateRange, filters *model.UsageFilter, force bool) (*model.UsageStats, error) {
	s.pricing.commitMu.Lock()
	pricing, err := pricingSnapshotLocked(s)
	repo := s.usageRepo
	s.pricing.commitMu.Unlock()
	if err != nil {
		return nil, err
	}
	if repo == nil {
		repo = newUsageRepository(s, pricing)
		defer repo.Close()
	}
	stats, err := repo.QueryUsageStatsWithPricing(timeRange, customRange, filters, pricing, force)
	if err != nil {
		return nil, err
	}
	enrichUsageSessionAndProjectBuckets(s, stats)
	return stats, nil
}

func pricingSnapshot(s *StudioService) (*store.PricingCatalog, error) {
	s.pricing.commitMu.Lock()
	defer s.pricing.commitMu.Unlock()
	return pricingSnapshotLocked(s)
}

// 调用方持有 pricing.commitMu；配置必须在锁内读取，不能发布并发保存前的旧配置。
func pricingSnapshotLocked(s *StudioService) (*store.PricingCatalog, error) {
	var cfg model.AppConfig
	if s.configStore != nil {
		cfg = s.configStore.Get()
	}
	path := ""
	if cfg.CustomPricingPath != nil {
		path = *cfg.CustomPricingPath
	}
	aliases := make(map[string][]string)
	for _, canonical := range cfg.CanonicalModels {
		if len(canonical.PricingAliases) > 0 {
			aliases[canonical.CanonicalModelID] = canonical.PricingAliases
		}
	}
	providerNamespaces := store.BuildProviderPricingNamespaces(cfg.Providers)
	if s.pricing.catalog == nil {
		s.pricing.catalog = store.NewPricingCatalog(s.paths, s.identities)
	}
	catalog := s.pricing.catalog
	if err := catalog.ConfigureWithOverrides(path, aliases, cfg.PricingOverrides, providerNamespaces); err != nil {
		if path != "" || !errors.Is(err, os.ErrNotExist) {
			if s.proxyServer != nil {
				s.proxyServer.SetPricingCatalog(nil)
			}
			return nil, fmt.Errorf("configure usage pricing: %w", err)
		}
		// 默认文件缺失不复用上次的价格，也不替换目录，以便下次查询重试原路径；
		// 仍保留显式别名与用户自定义/免费覆盖规则。
		catalog = store.NewPricingCatalogFromJSON(nil)
		if cfgErr := catalog.ConfigureWithOverrides("", aliases, cfg.PricingOverrides, providerNamespaces); cfgErr != nil {
			if s.proxyServer != nil {
				s.proxyServer.SetPricingCatalog(nil)
			}
			return nil, fmt.Errorf("configure usage pricing: %w", cfgErr)
		}
	}
	snapshot := catalog.Snapshot()
	if s.proxyServer != nil {
		s.proxyServer.SetPricingCatalog(snapshot)
	}
	return snapshot, nil
}

// SearchPricingCatalog 在当前生效的费率目录中搜索参考模型单价，供计费覆盖配置弹窗筛选。
func (s *StudioService) SearchPricingCatalog(query string, limit int) ([]model.PricingCatalogCandidate, error) {
	snapshot, err := pricingSnapshot(s)
	if err != nil {
		return nil, err
	}
	if snapshot == nil {
		return []model.PricingCatalogCandidate{}, nil
	}
	results := snapshot.SearchRates(query, limit)
	if results == nil {
		return []model.PricingCatalogCandidate{}, nil
	}
	return results, nil
}

// SetModelPricingOverride 为指定计价键保存或清除（override == nil）自定义计费覆盖规则，
// 并立即发布新费率快照以重算历史与实时用量成本。
func (s *StudioService) SetModelPricingOverride(targetKey string, override *model.ModelPricingOverride) error {
	cleanKey := strings.ToLower(strings.TrimSpace(targetKey))
	if cleanKey == "" {
		return fmt.Errorf("计价键不能为空")
	}
	var normalized model.ModelPricingOverride
	if override != nil {
		var err error
		normalized, _, err = store.NormalizePricingOverride(*override)
		if err != nil {
			return fmt.Errorf("计费配置无效: %w", err)
		}
	}
	if _, err := s.updateConfig(func(cfg *model.AppConfig) error {
		if override == nil {
			if len(cfg.PricingOverrides) > 0 {
				delete(cfg.PricingOverrides, cleanKey)
			}
			return nil
		}
		if cfg.PricingOverrides == nil {
			cfg.PricingOverrides = make(map[string]model.ModelPricingOverride)
		}
		cfg.PricingOverrides[cleanKey] = normalized
		return nil
	}); err != nil {
		return err
	}
	if _, err := pricingSnapshot(s); err != nil {
		return err
	}
	return nil
}

// =========================================================================
// 7. 调用日志与审计 (Activity Logs & Auditing)
// =========================================================================

// GetRecentLogs 获取概览最近已结束的调用日志；在途请求由会话事件提供。
func (s *StudioService) GetRecentLogs(limit int) ([]model.ActivityLog, error) {
	logs, err := s.activityStore.ListRecentCompleted(limit)
	if err != nil {
		return nil, err
	}
	enrichActivityLogsSessionTitles(s, logs)
	enrichActivityLogsPricing(&s.pricing, logs)
	return logs, nil
}

// GetActivityLogs 结构化分页查询调用日志（支持时间范围与六个维度过滤）。
func (s *StudioService) GetActivityLogs(query *model.ActivityQuery) (*model.ActivityPage, error) {
	if query == nil {
		query = &model.ActivityQuery{Page: 1, PageSize: 20}
	}
	res, err := s.activityStore.QueryLogsFilter(*query)
	if err != nil {
		return nil, err
	}
	enrichActivityLogsSessionTitles(s, res.Items)
	enrichActivityLogsPricing(&s.pricing, res.Items)
	return &res, nil
}

// enrichActivityLogsPricing 读时按当前最新费率快照（含刚同步的新目录与用户 PricingOverrides）
// 重算过期或未定价的日志费用投影，使活动日志页与用量大盘/HUD 保持一致。
func enrichActivityLogsPricing(pricing *pricingCoordinator, logs []model.ActivityLog) {
	if pricing == nil || len(logs) == 0 {
		return
	}
	snapshot := pricing.currentSnapshot()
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
		if row.ExtraMetadataJSON != nil && strings.TrimSpace(*row.ExtraMetadataJSON) != "" {
			if err := json.Unmarshal([]byte(*row.ExtraMetadataJSON), &meta); err != nil {
				continue
			}
		}
		if meta == nil {
			meta = make(jsonwire.Object)
		}
		oldRev, hasOldRev := meta.String("pricing_revision")
		if hasOldRev && oldRev == rev {
			continue
		}

		modelID := ""
		if row.ModelID != nil {
			modelID = strings.TrimSpace(*row.ModelID)
		}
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
func (s *StudioService) GetModelLatencyStats(query *model.ActivityQuery) (*model.ModelLatencyOverview, error) {
	if s.activityStore == nil {
		return nil, fmt.Errorf("活动存储未初始化")
	}
	var filter model.ActivityLogFilter
	if query != nil {
		filter = *query
	}
	overview, err := s.activityStore.GetModelLatencyOverview(filter)
	if err != nil {
		return nil, err
	}
	return &overview, nil
}

// GetActivityDbDirectory 返回调用日志数据库所在目录，供前端"打开目录"使用。
func (s *StudioService) GetActivityDbDirectory() (string, error) {
	if s.paths == nil {
		return "", fmt.Errorf("存储路径未初始化")
	}
	dbPath := s.paths.ActivityDBPath()
	if strings.TrimSpace(dbPath) == "" {
		return "", fmt.Errorf("未配置数据库路径")
	}
	return filepath.Dir(dbPath), nil
}

// GetActivityFilterFacets 返回时间范围内的候选维度与真实计数；query 仅取时间字段，nil 表示全量。
func (s *StudioService) GetActivityFilterFacets(limit int, query *model.ActivityQuery) (*model.ActivityFilterFacets, error) {
	if s.activityStore == nil {
		return &model.ActivityFilterFacets{}, fmt.Errorf("活动存储未初始化")
	}
	facets, err := s.activityStore.ActivityFilterFacetsForQuery(limit, query)
	if err != nil {
		return nil, err
	}
	if len(facets.Sessions) > 0 {
		reqs := make(map[string]string, len(facets.Sessions))
		for _, sf := range facets.Sessions {
			reqs[sf.Key] = sf.Key
		}
		titleMap := resolveSessionTitleMap(s, reqs)
		for i := range facets.Sessions {
			if title, ok := titleMap[facets.Sessions[i].Key]; ok && strings.TrimSpace(title) != "" {
				facets.Sessions[i].Label = strings.TrimSpace(title)
			}
		}
	}
	return &facets, nil
}

// GetLogPayload 获取请求与响应详细数据
func (s *StudioService) GetLogPayload(logID string) (*model.ActivityPayload, error) {
	return s.activityStore.GetPayload(logID)
}

// ClearLogs 清空历史日志与报文
func (s *StudioService) ClearLogs() error {
	return s.activityStore.ClearLogs()
}

// GetActivityDbSizeBytes 返回活动日志库的物理占用（db + wal + shm），供设置页展示。
func (s *StudioService) GetActivityDbSizeBytes() int64 {
	if s.activityStore == nil {
		return 0
	}
	size, err := s.activityStore.DatabaseSizeBytes()
	if err != nil {
		log.Printf("[ActivityStore] 统计数据库体积失败: %v", err)
		return 0
	}
	return size
}
