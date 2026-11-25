import React, { useMemo, useState, useEffect } from 'react';
import { Timer, TimerOff, Loader2, ListFilter, Columns3, LayoutList, Trophy } from 'lucide-react';
import { useTranslation } from '../../../../i18n';
import { StudioApi } from '../../../../ipc/bindings';

import { StudioDialogScaffold } from '../../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../../components/StudioButton';
import { StudioSegmented } from '../../../../components/StudioSegmented';
import type { ActivityLogFilter, ModelLatencyOverview } from '../../../../types/ipc';
import {
  aggregateModelLatencyStats,
  summarizeModelLatencyStats,
  sortModelLatencyStats,
  type LatencyAggregates,
  type LatencyLogLike,
  type ModelLatencySortKey,
} from '../../../../domain/model/latencyStats';
import {
  modelLatencySearchText,
  ttftBestValue,
  tpsBestValue,
  durationBestValue,
  pickBestStat,
} from './latencyDialogHelpers';
import { ComparisonFilters, ComparisonSummary } from './ModelLatencyFilterBar';
import { MultiMetricModelCard } from './MultiMetricModelCard';
import { ModelBestHighlights } from './ModelBestHighlights';
import { ModelComparisonTable } from './ModelComparisonTable';

export interface ModelLatencyStatsDialogProps {
  logs?: LatencyLogLike[];
  query?: ActivityLogFilter;
  onDismiss: () => void;
}

/** 弹窗视图：卡片列表 / 并排对比 / 最佳汇总。 */
type LatencyViewMode = 'cards' | 'compare' | 'best';

/**
 * 各模型耗时与速度统计弹窗。
 */
export const ModelLatencyStatsDialog: React.FC<ModelLatencyStatsDialogProps> = ({
  logs,
  query,
  onDismiss,
}) => {
  const { s } = useTranslation();

  const { loading, loadError, summary } = useLatencySummary(query, logs);
  const selection = useComparisonSelection(summary);
  const { allStats, isFiltered, visibleSummary, effectiveView, canCompare, canShowBest, setViewMode } = selection;
  const summaryHidden = loading || loadError;

  return (
    <StudioDialogScaffold
      title={s.activityModelLatencyDialogTitle}
      subtitle={s.activityModelLatencyDialogSubtitle}
      icon={<Timer size={18} />}
      maxWidth={800}
      height={
        effectiveView === 'compare'
          ? 'min(700px, 88vh)'
          : effectiveView === 'best'
            ? 'min(720px, 88vh)'
            : 'min(760px, 90vh)'
      }
      maxHeight="min(760px, 90vh)"
      zIndex={9100}
      onDismiss={onDismiss}
      headerAccessory={
        <ComparisonViewSelector effectiveView={effectiveView} setViewMode={setViewMode} canCompare={canCompare} canShowBest={canShowBest} />
      }
      actions={
        <StudioButton
          variant="primary"
          size="sm"
          onClick={onDismiss}
        >
          {s.commonGotIt}
        </StudioButton>
      }
      contentClassName="flex flex-col min-h-0"
    >
      <ComparisonSummary summaryHidden={summaryHidden} isFiltered={isFiltered} visibleSummary={visibleSummary} allStats={allStats} />

      {!summaryHidden && allStats.length > 0 && (
        <ComparisonFilters {...selection} />
      )}

      <ComparisonResults {...selection} loading={loading} loadError={loadError} />
    </StudioDialogScaffold>
  );
};

function useLatencySummary(query?: ActivityLogFilter, logs?: LatencyLogLike[]) {
  const [overview, setOverview] = useState<ModelLatencyOverview | null>(null);
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState(false);
  // 优先通过后端接口获取当前筛选上下文下的全量统计（避免单页分页切片失真）
  useEffect(() => {
    let cancelled = false;
    // 显式查询上下文优先于分页切片，避免遗漏时间或其他筛选条件。
    if (query !== undefined || !logs || logs.length === 0) {
      setLoadError(false);
      setLoading(true);
      (async () => {
        try {
          const res = await StudioApi.getModelLatencyStats(query ?? { page: 1, page_size: 1 });
          if (!cancelled && res) {
            setOverview(res as ModelLatencyOverview);
          }
        } catch (err) {
          if (!cancelled) setLoadError(true);
          console.warn('[ModelLatencyStatsDialog] failed to fetch latency overview:', err);
        } finally {
          if (!cancelled) setLoading(false);
        }
      })();
    }
    return () => {
      cancelled = true;
    };
  }, [query, logs]);

  const summary = useMemo(() => summarizeModelLatencyStats(overview, logs), [overview, logs]);
  return { loading, loadError, summary };
}

function ComparisonResults({
  effectiveView, loading, loadError, allStats, visibleStats, setExcludedModels,
  hoveredModelId, setHoveredModelId, visibleSummary, bestModelIds,
}: ReturnType<typeof useComparisonSelection> & { loading: boolean; loadError: boolean }) {
  const { s } = useTranslation();
  return (
    <div className="min-h-0 flex-1">
      <div key={effectiveView} className="studio-navigation-enter h-full">
        {loading ? (
          <div className="flex h-full w-full flex-col items-center justify-center gap-2.5 py-16">
            <Loader2 size={32} className="animate-spin text-[var(--studio-text-accent)] opacity-80" />
            <span className="text-xs text-[var(--md-sys-color-on-surface-variant)]">
              {s.commonLoading}
            </span>
          </div>
        ) : loadError ? (
          <div role="alert" className="flex h-full items-center justify-center py-12 text-sm text-[var(--md-sys-color-error)]">
            {s.activityLoadFailed}
          </div>
        ) : allStats.length === 0 ? (
          <div className="flex h-full w-full flex-col items-center justify-center gap-2.5 py-12">
            <TimerOff size={40} style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 45%, transparent)' }} />
            <span className="text-[14px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
              {s.activityModelLatencyEmpty}
            </span>
            <span className="max-w-[420px] text-center text-[12px]" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
              {s.activityModelLatencyEmptyDesc}
            </span>
          </div>
        ) : visibleStats.length === 0 ? (
          <div className="flex h-full w-full flex-col items-center justify-center gap-2.5 py-12">
            <ListFilter size={40} style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 45%, transparent)' }} />
            <span className="text-[14px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
              {s.activityModelLatencyFilterEmpty}
            </span>
            <span className="max-w-[420px] text-center text-[12px]" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
              {s.activityModelLatencyFilterEmptyDesc}
            </span>
            <StudioButton
              variant="tonal"
              size="sm"
              onClick={() => setExcludedModels(new Set())}
            >
              {s.activityModelLatencyFilterSelectAll}
            </StudioButton>
          </div>
        ) : effectiveView === 'best' ? (
          <div className="h-full overflow-y-auto pb-3">
            <ModelBestHighlights
              stats={visibleStats}
              hoveredModelId={hoveredModelId}
              onHoverModel={setHoveredModelId}
            />
          </div>
        ) : effectiveView === 'compare' ? (
          <ModelComparisonTable
            className="h-full"
            stats={visibleStats}
            maxAvgTtft={visibleSummary.maxAvgTtft}
            maxAvgTps={visibleSummary.maxAvgTps}
            maxAvgDuration={visibleSummary.maxAvgDuration}
            bestModelIds={bestModelIds}
            hoveredModelId={hoveredModelId}
            onHoverModel={setHoveredModelId}
          />
        ) : (
          <div className="h-full overflow-y-auto pb-3">
            <div className="flex flex-col gap-2.5">
              {visibleStats.map((stat) => (
                <MultiMetricModelCard
                  key={stat.modelId}
                  stat={stat}
                  maxAvgTtft={visibleSummary.maxAvgTtft}
                  maxAvgTps={visibleSummary.maxAvgTps}
                  maxAvgDuration={visibleSummary.maxAvgDuration}
                />
              ))}
            </div>
          </div>
        )}
      </div>
    </div>
  );
}

function ComparisonViewSelector({effectiveView, setViewMode, canCompare, canShowBest}: {
  effectiveView: LatencyViewMode;
  setViewMode: React.Dispatch<React.SetStateAction<LatencyViewMode>>;
  canCompare: boolean;
  canShowBest: boolean;
}) {
  const { s } = useTranslation();
  return (
    <StudioSegmented<LatencyViewMode>
      size="xs"
      value={effectiveView}
      onChange={setViewMode}
      options={[
        {
          value: 'cards',
          label: s.activityModelLatencyViewCards,
          icon: <LayoutList size={12} />,
        },
        {
          value: 'compare',
          label: s.activityModelLatencyViewCompare,
          icon: <Columns3 size={12} />,
          disabled: !canCompare,
          title: canCompare ? undefined : s.activityModelLatencyViewCompareHint,
        },
        {
          value: 'best',
          label: s.activityModelLatencyViewBest,
          icon: <Trophy size={12} />,
          disabled: !canShowBest,
          title: canShowBest ? undefined : s.activityModelLatencyViewBestHint,
        },
      ]}
    />
  );
}

function useComparisonSelection(summary: ReturnType<typeof summarizeModelLatencyStats>) {
  // 对比筛选：excludedModels 记录被取消勾选的模型，空集合表示全部模型参与对比。
  const [excludedModels, setExcludedModels] = useState<Set<string>>(() => new Set());
  const [modelQuery, setModelQuery] = useState('');
  const [sortKey, setSortKey] = useState<ModelLatencySortKey>('requests');
  const [viewMode, setViewMode] = useState<LatencyViewMode>('cards');
  // 跨区域高亮：悬停 chip 或对比表某一列时，两边同步强调同一个模型。
  const [hoveredModelId, setHoveredModelId] = useState<string | null>(null);
  const allStats = summary.validStats;
  const isFiltered = excludedModels.size > 0;

  // 当前参与对比的模型（已应用筛选与排序）。
  const visibleStats = useMemo(
    () => sortModelLatencyStats(allStats.filter((stat) => !excludedModels.has(stat.modelId)), sortKey),
    [allStats, excludedModels, sortKey],
  );

  // chip 列表：按搜索词匹配模型名 / id，不影响下方对比范围。
  const chipStats = useMemo(() => {
    const query = modelQuery.trim().toLowerCase();
    if (query === '') return allStats;
    return allStats.filter((stat) => modelLatencySearchText(stat).includes(query));
  }, [allStats, modelQuery]);

  // 汇总指标随对比范围重算；未筛选时沿用整库口径，保证与主界面看板一致。
  const visibleSummary = useMemo<LatencyAggregates>(() => {
    if (!isFiltered) return summary;
    return aggregateModelLatencyStats(visibleStats);
  }, [isFiltered, summary, visibleStats]);
  const toggleModel = (modelId: string) => {
    setExcludedModels((prev) => {
      const next = new Set(prev);
      if (next.has(modelId)) next.delete(modelId);
      else next.add(modelId);
      return next;
    });
  };

  // 对比视图需要至少 2 个模型、最佳视图需要至少 1 个；不满足时回落到卡片视图。
  const canCompare = visibleStats.length >= 2;
  const canShowBest = visibleStats.length >= 1;
  const effectiveView: LatencyViewMode =
    viewMode === 'compare' && !canCompare
      ? 'cards'
      : viewMode === 'best' && !canShowBest
        ? 'cards'
        : viewMode;

  // 各指标在对比范围内表现最好的模型（首字/耗时取最小，速率取最大）。
  const bestModelIds = useMemo(
    () => ({
      ttft: pickBestStat(visibleStats, ttftBestValue, 'min')?.best.modelId ?? null,
      tps: pickBestStat(visibleStats, tpsBestValue, 'max')?.best.modelId ?? null,
      duration: pickBestStat(visibleStats, durationBestValue, 'min')?.best.modelId ?? null,
    }),
    [visibleStats],
  );
  return { allStats, excludedModels, setExcludedModels, modelQuery, setModelQuery, sortKey, setSortKey,
    isFiltered, visibleStats, chipStats, toggleModel, hoveredModelId, setHoveredModelId, bestModelIds,
    visibleSummary, effectiveView, canCompare, canShowBest, setViewMode };
}
