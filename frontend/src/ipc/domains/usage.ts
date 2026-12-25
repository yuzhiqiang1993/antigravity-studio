import { StudioService } from "../../mygo";
import type {
  CustomDateRange,
  ModelPricingOverride,
  PricingCatalogCandidate,
  QuotaValueEstimateReport,
  UsageFilter,
  UsageStats,
} from "../../types/ipc";

export const usageApi = {

  // Usage Analytics & Trends
  getUsageStats: async (
    timeRange: string = '7d',
    customRange?: CustomDateRange | null,
    filters?: UsageFilter | null
  ): Promise<UsageStats | null> => {
    // 计价加载失败必须由用量页展示，不能回退成空值后继续显示旧金额。
    return await StudioService.getUsageStats(timeRange, customRange ?? null, filters ?? null);
  },
  refreshUsageStats: async (
    timeRange: string = '7d',
    customRange?: CustomDateRange | null,
    filters?: UsageFilter | null
  ): Promise<UsageStats | null> => {
    return await StudioService.refreshUsageStats(timeRange, customRange ?? null, filters ?? null);
  },
  getQuotaValueEstimates: async (
    forceRefresh: boolean = false
  ): Promise<QuotaValueEstimateReport | null> => {
    return await StudioService.getQuotaValueEstimates(forceRefresh);
  },
  searchPricingCatalog: async (
    query: string,
    limit: number = 30
  ): Promise<PricingCatalogCandidate[]> => {
    return (await StudioService.searchPricingCatalog(query, limit)) || [];
  },
  setModelPricingOverride: async (
    targetKey: string,
    override: ModelPricingOverride | null
  ): Promise<void> => {
    await StudioService.setModelPricingOverride(targetKey, override);
  },
};
