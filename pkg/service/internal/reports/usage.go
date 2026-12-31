// Package reports 汇总网关概览、活动日志和会话用量。
package reports

import (
	"context"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/lifecycle"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/pricebook"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/sessions"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/usage"
)

// Usage 统一用量查询和日志保留、计价及会话标题回填。
type Usage struct {
	State       *State
	Activity    *store.ActivityStore
	Prices      *pricebook.Coordinator
	Sessions    func() *sessions.Service
	Tasks       *lifecycle.Group
	Automatic   bool
	GatewayBusy func() bool
	maintenance maintenance
	Config      *store.ConfigStore
	Paths       *store.AppDataPaths
	Identities  *store.OfficialIdentityRegistry
}

// GetUsageStats 聚合指定时间跨度的用量统计实体。
//
// timeRange 为 "custom" 时必须提供 customRange，否则按无效区间返回零值统计。
// filters 为 nil 表示不做来源/模型筛选；支持 sources / models 多选集合过滤（兼容单值 model）。
func (s *Usage) GetUsageStats(timeRange string, customRange *model.CustomDateRange, filters *model.UsageFilter) (*model.UsageStats, error) {
	return s.query(timeRange, customRange, filters, false)
}

// RefreshUsageStats 绕过汇总缓存及扫描间隔，供用量页手动刷新。
func (s *Usage) RefreshUsageStats(timeRange string, customRange *model.CustomDateRange, filters *model.UsageFilter) (*model.UsageStats, error) {
	s.Prices.RefreshOnDemand()
	return s.query(timeRange, customRange, filters, true)
}

// GetQuotaValueEstimates 返回各套餐档位 5h/周额度的本地实测与社区匿名汇总估值报告。
func (s *Usage) GetQuotaValueEstimates(forceRefresh bool) (*model.QuotaValueEstimateReport, error) {
	if s == nil || s.State == nil || s.State.QuotaValue == nil {
		shareEnabled := true
		if s != nil && s.Config != nil {
			if snap := s.Config.ReadOnlySnapshot(); snap != nil {
				shareEnabled = snap.IsCommunityQuotaBenchmarkShareEnabled()
			}
		}
		return &model.QuotaValueEstimateReport{
			CommunityMeta: model.QuotaValueCommunityMeta{ShareEnabled: shareEnabled},
			Families:      []model.QuotaValueFamilyReport{},
		}, nil
	}
	ctx := context.Background()
	if s.Tasks != nil {
		ctx = s.Tasks.OperationContext()
	}
	return s.State.QuotaValue.BuildReport(ctx, forceRefresh)
}

func (s *Usage) NewRepository(pricing *store.PricingCatalog) *usage.UsageRepository {
	repo := usage.NewUsageRepository(s.Sessions().State.Reader(), s.Paths, pricing, s.Identities)
	if s.Activity != nil && s.Activity.DB() != nil {
		repo.SetActivityStore(s.Activity)
	}
	return repo
}

func (s *Usage) query(timeRange string, customRange *model.CustomDateRange, filters *model.UsageFilter, force bool) (*model.UsageStats, error) {
	s.Prices.CommitMu.Lock()
	pricing, err := s.Prices.ReloadLocked()
	repo := s.State.Repository
	s.Prices.CommitMu.Unlock()
	if err != nil {
		return nil, err
	}
	if repo == nil {
		repo = s.NewRepository(pricing)
		defer repo.Close()
	}
	ctx := context.Background()
	if s.Tasks != nil {
		ctx = s.Tasks.OperationContext()
	}
	stats, err := repo.QueryUsageStatsContext(ctx, timeRange, customRange, filters, pricing, force, s.yieldMaintenance)
	if err != nil {
		return nil, err
	}
	s.Sessions().EnrichUsage(stats)
	return stats, nil
}
