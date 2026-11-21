import React, { useMemo, useState, useEffect } from 'react';
import { Timer, Zap, Gauge, Clock, TimerOff, Loader2, Search, Check, ListFilter, Columns3, LayoutList, Layers, Trophy } from 'lucide-react';
import { useTranslation } from '../../i18n';
import { StudioApi } from '../../ipc/bindings';

import { StudioDialogScaffold } from '../StudioDialogScaffold';
import { StudioButton } from '../StudioButton';
import { StudioSegmented } from '../StudioSegmented';
import { StudioTextField } from '../StudioTextField';
import type { ActivityLogFilter, ModelLatencyOverview } from '../../types/ipc';
import {
  aggregateModelLatencyStats,
  summarizeModelLatencyStats,
  cleanModelId,
  formatLatencyDuration,
  formatLatencyTps,
  getDurationLatencyTier,
  getFirstTokenLatencyTier,
  latencyTierColor,
  sortModelLatencyStats,
  type LatencyAggregates,
  type LatencyLogLike,
  type ModelLatencySortKey,
  type ModelLatencyStat,
} from '../../domain/model/latencyStats';
import {
  modelLatencySearchText,
  ttftBestValue,
  tpsBestValue,
  durationBestValue,
  pickBestStat,
} from './latencyDialogHelpers';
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
 *
 * - 继承日志页的时间与多维筛选范围，不受分页影响，保留后端既有状态及有效样本口径；
 * - 顶部 4 项核心汇总：模型数量 / 首字均值 / 平均生成速率 / 总耗时均值，随对比范围重算；
 * - 模型对比筛选：搜索 + 多选 chip + 排序（调用量 / 首字 / 速率 / 耗时），只保留要对比的模型；
 * - 列表每模型三指标并列卡片：首字响应 TTFT、生成速率 TPS、会话总耗时 Duration；
 * - 每项指标含进度条（相对当前对比范围内的最大值）与极值区间 / 中位数脚注；
 * - 无数据时展示空态。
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
      {/* 汇总卡片行（随对比范围重算） */}
      <ComparisonSummary summaryHidden={summaryHidden} isFiltered={isFiltered} visibleSummary={visibleSummary} allStats={allStats} />

      {/* 模型对比筛选栅：搜索 + 排序 + 多选 chip */}
      {!summaryHidden && allStats.length > 0 && (
        <ComparisonFilters {...selection} />
      )}

      {/* 模型指标卡片 / 并排对比表 */}
      <ComparisonResults {...selection} loading={loading} loadError={loadError} />
    </StudioDialogScaffold>
  );
};

/** 模型 chip 的搜索文本（展示名 + 原始 id + 清洗后 id）。 */
const ModelFilterChip: React.FC<{
  label: string;
  title?: string;
  selected: boolean;
  highlighted?: boolean;
  onHover?: (hovering: boolean) => void;
  onClick: () => void;
}> = ({ label, title, selected, highlighted = false, onHover, onClick }) => {
  const [hovered, setHovered] = useState(false);
  const emphasized = hovered || highlighted;

  return (
    <button
      type="button"
      onClick={onClick}
      aria-pressed={selected}
      title={title ?? label}
      onMouseEnter={() => {
        setHovered(true);
        onHover?.(true);
      }}
      onMouseLeave={() => {
        setHovered(false);
        onHover?.(false);
      }}
      className="inline-flex h-6 max-w-[220px] shrink-0 cursor-pointer items-center gap-1 rounded-md border px-2 text-[11px] font-medium transition-all duration-150 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--md-sys-color-primary)]"
      style={{
        backgroundColor: selected
          ? `color-mix(in srgb, var(--md-sys-color-primary, #0284C7) ${emphasized ? 18 : 12}%, transparent)`
          : emphasized
            ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 7%, transparent)'
            : 'transparent',
        borderColor: selected
          ? `color-mix(in srgb, var(--md-sys-color-primary, #0284C7) ${emphasized ? 85 : 55}%, transparent)`
          : emphasized
            ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 45%, transparent)'
            : 'var(--md-sys-color-outline-variant, #CBD5E1)',
        color: selected
          ? 'var(--md-sys-color-primary, #0284C7)'
          : emphasized
            ? 'var(--md-sys-color-on-surface, #0F172A)'
            : 'var(--studio-text-muted, #64748B)',
        transform: hovered ? 'translateY(-1px)' : 'none',
      }}
    >
      {selected ? (
        <Check size={11} strokeWidth={3} className="shrink-0" />
      ) : (
        <span
          aria-hidden="true"
          className="h-1.5 w-1.5 shrink-0 rounded-full"
          style={{ backgroundColor: 'var(--md-sys-color-outline, #94A3B8)' }}
        />
      )}
      <span className="truncate">{label}</span>
    </button>
  );
};

/** 汇总指标卡片。 */
const SummaryCard: React.FC<{
  label: string;
  value: string;
  valueColor?: string;
  icon?: React.ReactNode;
}> = ({ label, value, valueColor, icon }) => (
  <div
    className="flex flex-1 flex-col gap-0.5 rounded-[10px] border px-3 py-2.5"
    style={{
      backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 35%, transparent)',
      borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
    }}
  >
    <span className="flex items-center justify-between gap-1.5">
      <span
        className="truncate text-[10px]"
        style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
        title={label}
      >
        {label}
      </span>
      {icon && (
        <span
          className="flex shrink-0 items-center"
          style={{ color: 'var(--studio-icon-muted, #4B5B70)' }}
        >
          {icon}
        </span>
      )}
    </span>
    <span
      className="truncate text-[16px] font-bold tabular-nums"
      style={{ color: valueColor ?? 'var(--md-sys-color-on-surface, #0F172A)' }}
      title={value}
    >
      {value}
    </span>
  </div>
);

/** 多指标并列模型卡片。 */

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


function ComparisonSummary({summaryHidden, isFiltered, visibleSummary, allStats}: {
  summaryHidden: boolean;
  isFiltered: boolean;
  visibleSummary: LatencyAggregates;
  allStats: ModelLatencyStat[];
}) {
  const { s } = useTranslation();
  return (
    <div className="flex shrink-0 gap-2.5 pb-3">
      <SummaryCard
        icon={<Layers size={12} />}
        label={s.activityModelLatencyActiveModels}
        value={
          summaryHidden
            ? '--'
            : isFiltered
              ? `${visibleSummary.activeModelCount} / ${allStats.length}`
              : String(visibleSummary.activeModelCount)
        }
      />
      <SummaryCard
        icon={<Zap size={12} />}
        label={s.activityModelLatencyOverallAvg}
        value={summaryHidden ? '--' : formatLatencyDuration(visibleSummary.overallAvgTtft)}
        valueColor={summaryHidden ? undefined : latencyTierColor(getFirstTokenLatencyTier(visibleSummary.overallAvgTtft))}
      />
      <SummaryCard
        icon={<Gauge size={12} />}
        label={s.activityModelLatencyOverallAvgTps}
        value={summaryHidden ? '--' : visibleSummary.overallAvgTps !== null ? formatLatencyTps(visibleSummary.overallAvgTps) : '--'}
        valueColor={
          !summaryHidden && visibleSummary.overallAvgTps !== null
            ? 'var(--md-sys-color-secondary, #7C3AED)'
            : undefined
        }
      />
      <SummaryCard
        icon={<Clock size={12} />}
        label={s.activityModelLatencyOverallAvgDuration}
        value={summaryHidden ? '--' : visibleSummary.overallAvgDuration > 0 ? formatLatencyDuration(visibleSummary.overallAvgDuration) : '--'}
        valueColor={
          !summaryHidden && visibleSummary.overallAvgDuration > 0
            ? latencyTierColor(getDurationLatencyTier(visibleSummary.overallAvgDuration))
            : undefined
        }
      />
    </div>
  );
}


function ComparisonFilters({
  modelQuery, setModelQuery, sortKey, setSortKey, setExcludedModels, isFiltered, allStats, visibleStats,
  chipStats, excludedModels, hoveredModelId, setHoveredModelId, toggleModel,
}: ReturnType<typeof useComparisonSelection>) {
  const { s } = useTranslation();
  return (
    <div className="flex shrink-0 flex-col gap-2 pb-3">
      <div className="flex flex-wrap items-center gap-2">
        <StudioTextField value={modelQuery} onValueChange={setModelQuery} height={28} fontSize={11}
          className="min-w-[150px] max-w-[280px] flex-1" leadingIcon={<Search size={12} />}
          placeholder={s.activityModelLatencyFilterSearch} ariaLabel={s.activityModelLatencyFilterSearch}
          clearable onClear={() => setModelQuery('')} />

        <StudioSegmented<ModelLatencySortKey>
          size="xs"
          value={sortKey}
          onChange={setSortKey}
          options={[
            {
              value: 'requests',
              label: s.activityModelLatencySortRequests,
              title: s.activityModelLatencySortRequestsTitle,
            },
            {
              value: 'ttft',
              label: s.activityModelLatencySortTtft,
              title: s.activityModelLatencySortTtftTitle,
            },
            {
              value: 'tps',
              label: s.activityModelLatencySortTps,
              title: s.activityModelLatencySortTpsTitle,
            },
            {
              value: 'duration',
              label: s.activityModelLatencySortDuration,
              title: s.activityModelLatencySortDurationTitle,
            },
          ]}
        />

        <div className="ml-auto flex items-center gap-0.5">
          <StudioButton
            variant="text"
            size="xs"
            onClick={() => setExcludedModels(new Set())}
            disabled={!isFiltered}
          >
            {s.activityModelLatencyFilterSelectAll}
          </StudioButton>
          <StudioButton
            variant="text"
            size="xs"
            onClick={() => setExcludedModels(new Set(allStats.map((stat) => stat.modelId)))}
            disabled={visibleStats.length === 0}
          >
            {s.activityModelLatencyFilterClear}
          </StudioButton>
        </div>
      </div>

      <div className="flex max-h-[88px] flex-wrap gap-1.5 overflow-y-auto pr-0.5">
        {chipStats.length === 0 ? (
          <span className="text-[11px]" style={{ color: 'var(--studio-text-muted, #64748B)' }}>
            {s.activityModelLatencyFilterNoMatch}
          </span>
        ) : (
          chipStats.map((stat) => {
            const cleanedId = cleanModelId(stat.modelId);
            const label = stat.displayName?.trim() || cleanedId;
            return (
              <ModelFilterChip
                key={stat.modelId}
                label={label}
                title={label !== cleanedId ? `${label} · ${cleanedId}` : label}
                selected={!excludedModels.has(stat.modelId)}
                highlighted={hoveredModelId === stat.modelId}
                onHover={(hovering) => setHoveredModelId(hovering ? stat.modelId : null)}
                onClick={() => toggleModel(stat.modelId)}
              />
            );
          })
        )}
      </div>
    </div>
  );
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
              {(s as any).commonLoading || '加载统计中...'}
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
