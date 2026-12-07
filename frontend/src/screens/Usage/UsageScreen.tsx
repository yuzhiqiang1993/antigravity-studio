import { readableModelName } from '../../domain/model/modelDisplayName';
import React, { useState, useCallback } from 'react';
import { UsageTrendChart } from './components/UsageTrendChart';
import { UsageKpiGrid } from './components/UsageKpiGrid';
import { UsageDashboardSkeleton } from './components/UsageDashboardSkeleton';
import { StudioDateRangePicker } from '../../components/ui/StudioDateRangePicker';
import { TopModelsBreakdownCard } from './components/TopModelsBreakdownCard';
import { ModelPricingOverrideDialog } from '../../components/shared/ModelPricingOverrideDialog';
import type { ModelPricingTarget } from '../../domain/usage/pricingOverrideUtils';
import type { UsageStats, DailyUsageBucket, UsageModelBucket } from '../../types';
import { useConfigStore } from '../../stores/useConfigStore';
import { useTranslation } from '../../i18n';
import { useIsDarkTheme } from '../../hooks/useIsDarkTheme';
import { useUsageStore } from '../../stores/useUsageStore';
import { UsageToolbar } from './components/UsageToolbar';
import { useUsageQuery } from './hooks/useUsageQuery';

export { preloadDefaultUsageStats } from './hooks/useUsageQuery';

/**
 * 后端 GetUsageStats 返回的扩展统计。
 *
 * mygo 绑定（src/mygo.ts）的 `UsageStats` 已含成本下界、命中率、
 * 模型/来源聚合与 CNY 汇率等全部扩展字段，这里直接复用同一类型，
 * 避免与生成类型产生可选性冲突。
 */
type UsageStatsExt = UsageStats;

export const UsageScreen: React.FC = () => {
  const { language } = useTranslation();
  const isEnglish = language === 'en-US';

  // 当前暗色模式（实时感知系统 prefers-color-scheme 切换）
  const isDark = useIsDarkTheme();

  const query = useUsageQuery();
  const { customRange, stats, isLoading, fetchStats, chartTimeRange } = query;
  const setTimeRange = useUsageStore((st) => st.setTimeRange);
  const setCustomRange = useUsageStore((st) => st.setCustomRange);

  const [showDatePicker, setShowDatePicker] = useState<boolean>(false);
  const [pricingTarget, setPricingTarget] = useState<ModelPricingTarget | null>(null);
  const pricingOverrides = useConfigStore((st) => st.config?.pricing_overrides);

  const handleOpenPricingModal = useCallback((bucket: UsageModelBucket) => {
    setPricingTarget({
      title: readableModelName(bucket.id, bucket.display_name, null) || '—',
      modelId: bucket.id,
      targetKey: bucket.pricing_target_key || bucket.id,
      responseKey: bucket.pricing_response_key || undefined,
      matchedKey: bucket.pricing_matched_key || undefined,
      overrideKey: bucket.pricing_override_key || undefined,
    });
  }, []);

  return (
    <div className="flex flex-col h-full overflow-hidden bg-transparent select-none">
      {/* 1. 顶部固定吸顶区（PageHeader + 一体化浮岛顶栏，支持原生窗口拖拽与双击最大化） */}
      <UsageToolbar
        query={query}
        isEnglish={isEnglish}
        setShowDatePicker={setShowDatePicker}
        setTimeRange={setTimeRange}
        setCustomRange={setCustomRange}
      />

      {/* 2. 独立内部平滑滚动区 (仅滚动大盘卡片列表，下滑时卡片穿入吸顶栏下方) */}
      <div className="flex-1 overflow-y-auto px-8 pb-8 pt-2 min-h-0 space-y-4" aria-busy={isLoading}>
        {isLoading && !stats ? (
          <UsageDashboardSkeleton />
        ) : stats ? (
          <>
            {/* A. Hero KPI 看板 (总 Token / total tokens、副面板、三指标卡、多维色彩构成条与图例) */}
            <UsageKpiGrid stats={stats} isDark={isDark} />

            {/* B. 每日/每小时消耗走势平滑面积图 */}
            <UsageTrendChart
              buckets={((stats?.daily_buckets ?? []) as DailyUsageBucket[])}
              isDark={isDark}
              timeRange={chartTimeRange}
              costsIncomplete={!stats || stats.cost_lower_bound || stats.unpriced_calls > 0 || stats.unpriced_tokens > 0 || stats.uncertain_calls > 0}
            />

            {/* C. 热门模型消耗排行榜 */}
            <TopModelsBreakdownCard
              buckets={stats?.model_buckets ?? []}
              cnyRate={(stats as UsageStatsExt | null)?.cny_rate ?? 7.25}
              isDark={isDark}
              pricingOverrides={pricingOverrides}
              onConfigurePricing={handleOpenPricingModal}
            />
          </>
        ) : null}
      </div>

      {/* 3. 复合型日期与时间范围选择面板弹窗 */}
      <StudioDateRangePicker
        open={showDatePicker}
        initial={customRange}
        onSelectPreset={(key) => {
          setTimeRange(key);
          setCustomRange(null);
          setShowDatePicker(false);
        }}
        onConfirm={(range) => {
          setCustomRange(range);
          setTimeRange('custom');
          setShowDatePicker(false);
        }}
        onDismiss={() => setShowDatePicker(false)}
      />

      {/* 4. 模型计费覆盖规则配置弹窗 */}
      <ModelPricingOverrideDialog
        open={pricingTarget !== null}
        target={pricingTarget}
        pricingOverrides={pricingOverrides}
        onDismiss={() => setPricingTarget(null)}
        onSaved={async () => {
          await useConfigStore.getState().fetchConfig();
          await fetchStats(true);
        }}
      />
    </div>
  );
};
