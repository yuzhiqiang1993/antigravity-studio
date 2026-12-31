package service

import (
	"context"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/reports"
)

func (s *StudioService) usageReports() *reports.Usage {
	if s != nil && s.usageSvc != nil {
		return s.usageSvc
	}
	return s.buildUsageReports()
}

func (s *StudioService) buildUsageReports() *reports.Usage {
	return &reports.Usage{
		State: &s.reports, Prices: &s.pricing, Activity: s.activityStore, Sessions: s.sessions, Tasks: &s.lifecycle,
		GatewayBusy: func() bool { return s.proxyServer != nil && s.proxyServer.GetActiveRequestsCount() > 0 },
		Automatic:   s.automaticTasks, Config: s.configStore, Paths: s.paths, Identities: s.identities,
	}
}

func (s *StudioService) overview() *reports.Overview {
	if s != nil && s.overviewSvc != nil {
		return s.overviewSvc
	}
	return s.buildOverviewReports()
}

func (s *StudioService) buildOverviewReports() *reports.Overview {
	return &reports.Overview{
		State: &s.reports, Activity: s.activityStore, Proxy: s.proxyServer, Relay: s.relay(),
		Hosts: s.GetHosts, Sessions: s.sessions, GatewayPort: s.gatewayPort, WindowVisible: s.isMainWindowVisible,
	}
}

// GetOverviewData 聚合全景调度驾驶舱综合状态数据。
func (s *StudioService) GetOverviewData() (*model.OverviewData, error) {
	return s.overview().GetOverviewData()
}

// GetSummary 获取系统汇总指标。
func (s *StudioService) GetSummary() model.SystemSummaryDTO {
	return s.overview().GetSummary()
}

// DesktopUsageStats 接受原生用量页和托盘的可见期上下文。
func DesktopUsageStats(s *StudioService, ctx context.Context, period string, custom *model.CustomDateRange, filters *model.UsageFilter, mode model.UsageRefresh) (*model.UsageStats, error) {
	return s.usageReports().Query(ctx, period, custom, filters, mode)
}

// GetUsageStats 聚合指定时间跨度的用量统计实体。
//
// timeRange 为 "custom" 时必须提供 customRange，否则按无效区间返回零值统计。
// filters 为 nil 表示不做来源/模型筛选；支持 sources / models 多选集合过滤（兼容单值 model）。
func (s *StudioService) GetUsageStats(timeRange string, customRange *model.CustomDateRange, filters *model.UsageFilter) (*model.UsageStats, error) {
	return s.usageReports().GetUsageStats(timeRange, customRange, filters)
}

// RefreshUsageStats 绕过汇总缓存及扫描间隔，供用量页手动刷新。
func (s *StudioService) RefreshUsageStats(timeRange string, customRange *model.CustomDateRange, filters *model.UsageFilter) (*model.UsageStats, error) {
	return s.usageReports().RefreshUsageStats(timeRange, customRange, filters)
}

// GetQuotaValueEstimates 返回各套餐档位 5h/周额度的本地实测与社区匿名汇总估值报告。
func (s *StudioService) GetQuotaValueEstimates(forceRefresh bool) (*model.QuotaValueEstimateReport, error) {
	return s.usageReports().GetQuotaValueEstimates(forceRefresh)
}

// RefreshQuotaCommunityIfStale 仅为可见的套餐估值页更新过期的社区汇总。
func (s *StudioService) RefreshQuotaCommunityIfStale(ctx context.Context) {
	s.reports.QuotaValue.RefreshCommunityForView(ctx)
}

// SearchPricingCatalog 在当前生效的费率目录中搜索参考模型单价，供计费覆盖配置弹窗筛选。
func (s *StudioService) SearchPricingCatalog(query string, limit int) ([]model.PricingCatalogCandidate, error) {
	return s.pricing.SearchPricingCatalog(query, limit)
}

// SetModelPricingOverride 为指定计价键保存或清除（override == nil）自定义计费覆盖规则，
// 并立即发布新费率快照以重算历史与实时用量成本。
func (s *StudioService) SetModelPricingOverride(targetKey string, override *model.ModelPricingOverride) error {
	return s.pricing.SetModelPricingOverride(targetKey, override)
}

// GetRecentLogs 获取概览最近已结束的调用日志；在途请求由会话事件提供。
func (s *StudioService) GetRecentLogs(limit int) ([]model.ActivityLog, error) {
	return s.usageReports().GetRecentLogs(limit)
}

// GetActivityLogs 结构化分页查询调用日志（支持时间范围与六个维度过滤）。
func (s *StudioService) GetActivityLogs(query *model.ActivityQuery) (*model.ActivityPage, error) {
	return s.usageReports().GetActivityLogs(query)
}

// GetModelLatencyStats 结构化查询当前筛选范围内的全量模型耗时与生成速率统计。
func (s *StudioService) GetModelLatencyStats(query *model.ActivityQuery) (*model.ModelLatencyOverview, error) {
	return s.usageReports().GetModelLatencyStats(query)
}

// GetActivityDbDirectory 返回调用日志数据库所在目录，供前端"打开目录"使用。
func (s *StudioService) GetActivityDbDirectory() (string, error) {
	return s.usageReports().GetActivityDbDirectory()
}

// GetActivityFilterFacets 返回时间范围内的候选维度与真实计数；query 仅取时间字段，nil 表示全量。
func (s *StudioService) GetActivityFilterFacets(limit int, query *model.ActivityQuery) (*model.ActivityFilterFacets, error) {
	return s.usageReports().GetActivityFilterFacets(limit, query)
}

// GetLogPayload 获取请求与响应详细数据
func (s *StudioService) GetLogPayload(logID string) (*model.ActivityPayload, error) {
	return s.usageReports().GetLogPayload(logID)
}

// ClearLogs 清空历史日志与报文
func (s *StudioService) ClearLogs() error {
	return s.usageReports().ClearLogs()
}

// GetActivityDbSizeBytes 返回活动日志库的物理占用（db + wal + shm），供设置页展示。
func (s *StudioService) GetActivityDbSizeBytes() int64 {
	return s.usageReports().GetActivityDbSizeBytes()
}

type QuotaPace = reports.QuotaPace

// WindowPace 与额度报表共用窗口长度、样本资格和重置边界。
func WindowPace(q *model.ModelQuotaInfo, fetchedAt, now int64, live *model.QuotaWindowLiveSnapshot) (QuotaPace, bool) {
	return reports.WindowPace(q, fetchedAt, now, live)
}
