import React from 'react';
import { DEFAULT_CNY_RATE } from '../../domain/usage/usageNumberFormatter';
import { useConfigStore } from '../../stores/useConfigStore';
import { useIsDarkTheme } from '../../hooks/useIsDarkTheme';
import { StudioDateRangePicker } from '../../components/ui/StudioDateRangePicker';
import { ModelPricingOverrideDialog } from '../../components/shared/ModelPricingOverrideDialog';
import { UsageToolbar } from './components/UsageToolbar';
import { UsageDashboardSkeleton } from './components/UsageDashboardSkeleton';
import { UsageCostSpotlightCard } from './components/UsageCostSpotlightCard';
import { UsageSummaryCompositionCard } from './components/UsageSummaryCompositionCard';
import { UsageModelLedgerCard } from './components/UsageModelLedgerCard';
import { UsageTrendPulseCard } from './components/UsageTrendPulseCard';
import { UsageSourceBreakdownCard } from './components/UsageSourceBreakdownCard';
import { useUsageQuery } from './hooks/useUsageQuery';
import { useUsageWorkbenchState } from './hooks/useUsageWorkbenchState';

function UsageScreenDialogs({
  wb,
  customRange,
  pricingOverrides,
  fetchStats,
}: {
  wb: ReturnType<typeof useUsageWorkbenchState>;
  customRange: ReturnType<typeof useUsageQuery>['customRange'];
  pricingOverrides: ReturnType<typeof useConfigStore.getState>['config'] extends infer C
    ? C extends { pricing_overrides?: infer P }
      ? P
      : undefined
    : undefined;
  fetchStats: ReturnType<typeof useUsageQuery>['fetchStats'];
}) {
  return (
    <>
      <StudioDateRangePicker
        open={wb.showDatePicker}
        initial={customRange}
        onSelectPreset={(key) => {
          wb.setTimeRange(key);
          wb.setCustomRange(null);
          wb.setShowDatePicker(false);
        }}
        onConfirm={(range) => {
          wb.setCustomRange(range);
          wb.setTimeRange('custom');
          wb.setShowDatePicker(false);
        }}
        onDismiss={() => wb.setShowDatePicker(false)}
      />

      <ModelPricingOverrideDialog
        open={wb.pricingTarget !== null}
        target={wb.pricingTarget}
        pricingOverrides={pricingOverrides}
        onDismiss={() => wb.setPricingTarget(null)}
        onSaved={async () => {
          wb.clearReferenceSnapshots();
          await useConfigStore.getState().fetchConfig();
          await fetchStats(true);
        }}
      />
    </>
  );
}

interface UsageScreenProps {
  onNavigateToSession?: (sessionId: string) => void;
}

export const UsageScreen: React.FC<UsageScreenProps> = ({ onNavigateToSession }) => {
  const isDark = useIsDarkTheme();
  const query = useUsageQuery();
  const wb = useUsageWorkbenchState(query);
  const pricingOverrides = useConfigStore((st) => st.config?.pricing_overrides);
  const { customRange, selectedModels, selectedSources, stats, isLoading, fetchStats, chartTimeRange } = query;

  return (
    <div className="flex flex-col h-full overflow-hidden bg-transparent select-none">
      <UsageToolbar
        query={query}
        setShowDatePicker={wb.setShowDatePicker}
        setTimeRange={wb.setTimeRange}
        setCustomRange={wb.setCustomRange}
        onForceRefresh={wb.clearReferenceSnapshots}
      />

      <div className="flex-1 overflow-y-auto px-6 pb-4 pt-1 min-h-0" aria-busy={isLoading}>
        {isLoading && !stats ? (
          <UsageDashboardSkeleton />
        ) : stats ? (
          <div className="flex flex-col gap-3 min-h-full lg:h-full">
            <div className="grid grid-cols-1 lg:grid-cols-12 gap-3 items-stretch shrink-0">
              <div className="lg:col-span-5 flex flex-col [&>*]:flex-1">
                <UsageCostSpotlightCard
                  stats={stats}
                  currency={wb.currency}
                  onCurrencyChange={wb.setDisplayCurrency}
                  isDark={isDark}
                  onQuickConfigureUnpriced={wb.handleQuickConfigureUnpriced}
                />
              </div>
              <div className="lg:col-span-7 flex flex-col [&>*]:flex-1">
                <UsageSummaryCompositionCard
                  stats={stats}
                  isDark={isDark}
                  focusedDimension={wb.focusedDimension}
                  onToggleDimension={wb.handleToggleDimension}
                />
              </div>
            </div>

            <div className="grid grid-cols-1 lg:grid-cols-12 gap-3 items-stretch flex-1 min-h-0">
              {/* 桌面端锁定高度随网格行高（与右侧双卡/首屏齐平），列表项过多时自动在卡片内部滚动，不再撑破整页 */}
              <div className="lg:col-span-7 flex flex-col min-h-[380px] max-h-[520px] lg:max-h-none lg:min-h-0 lg:relative">
                <div className="flex-1 min-h-0 flex flex-col lg:absolute lg:inset-0">
                  <UsageModelLedgerCard
                    buckets={stats.model_buckets ?? []}
                    referenceBuckets={wb.referenceModels}
                    projectBuckets={stats.project_buckets ?? []}
                    sessionBuckets={stats.session_buckets ?? []}
                    totalConversations={stats.total_conversations ?? 0}
                    dimension={wb.ledgerDimension}
                    onDimensionChange={wb.setLedgerDimension}
                    selectedModels={selectedModels}
                    currency={wb.currency}
                    cnyRate={stats.cny_rate ?? DEFAULT_CNY_RATE}
                    isDark={isDark}
                    sortBy={wb.modelSortBy}
                    onSortChange={wb.setModelSortBy}
                    pricingOverrides={pricingOverrides}
                    onConfigurePricing={wb.handleOpenPricingModal}
                    onFilterSingleModel={(id) => wb.setSelectedModels([id])}
                    onResetModelFilter={() => wb.setSelectedModels(['all'])}
                    onNavigateToSession={onNavigateToSession}
                  />
                </div>
              </div>
              <div className="lg:col-span-5 flex flex-col gap-3 min-h-0">
                <UsageTrendPulseCard
                  stats={stats}
                  timeRange={chartTimeRange}
                  currency={wb.currency}
                  isDark={isDark}
                  metric={wb.trendMetric}
                  onMetricChange={wb.setTrendMetric}
                  collapseIdle={wb.collapseIdleGaps}
                  onCollapseIdleChange={wb.setCollapseIdleGaps}
                  focusedDimension={wb.focusedDimension}
                  onClearFocusedDimension={() => wb.setFocusedDimension(null)}
                />
                <UsageSourceBreakdownCard
                  buckets={stats.source_buckets ?? []}
                  referenceBuckets={wb.referenceSources}
                  selectedSources={selectedSources}
                  currency={wb.currency}
                  cnyRate={stats.cny_rate ?? DEFAULT_CNY_RATE}
                  pricingMatched={wb.costCoverage.pricingMatched}
                  incomplete={wb.costCoverage.incomplete}
                  isDark={isDark}
                  onSelectSource={wb.handleSelectSource}
                  onResetSources={() => wb.setSelectedSources(['all'])}
                />
              </div>
            </div>
          </div>
        ) : null}
      </div>

      <UsageScreenDialogs
        wb={wb}
        customRange={customRange}
        pricingOverrides={pricingOverrides}
        fetchStats={fetchStats}
      />
    </div>
  );
};
