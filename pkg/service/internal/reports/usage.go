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
	return s.Query(context.Background(), timeRange, customRange, filters, model.UsageCached)
}

// RefreshUsageStats 绕过汇总缓存及扫描间隔，供用量页手动刷新。
func (s *Usage) RefreshUsageStats(timeRange string, customRange *model.CustomDateRange, filters *model.UsageFilter) (*model.UsageStats, error) {
	return s.Query(context.Background(), timeRange, customRange, filters, model.UsageManualRefresh)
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

// Query 将页面和服务生命周期一并传给扫描、读库与手动查价。
func (s *Usage) Query(ctx context.Context, timeRange string, customRange *model.CustomDateRange, filters *model.UsageFilter, mode model.UsageRefresh) (*model.UsageStats, error) {
	if s.Tasks != nil {
		owner := s.Tasks.OperationContext()
		if err := owner.Err(); err != nil {
			return nil, err
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		defer cancel()
		stop := context.AfterFunc(owner, cancel)
		defer stop()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.maintenance.stopWarmup()
	if mode == model.UsageManualRefresh {
		s.Prices.RefreshOnDemand(ctx)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	stats, err := s.queryLocal(ctx, timeRange, customRange, filters, mode)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.Sessions().EnrichUsage(stats)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return stats, nil
}

func (s *Usage) queryLocal(ctx context.Context, timeRange string, customRange *model.CustomDateRange, filters *model.UsageFilter, mode model.UsageRefresh) (*model.UsageStats, error) {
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
	return repo.QueryUsageStatsContext(ctx, timeRange, customRange, filters, pricing, mode, s.yieldMaintenance)
}
