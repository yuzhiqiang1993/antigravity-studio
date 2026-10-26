import React, { useMemo, useState, useEffect, useCallback, useRef } from 'react';
import { Timer, Zap, Gauge, Clock, TimerOff, Loader2, Search, Check, ListFilter, Activity, Columns3, LayoutList, Layers, Trophy } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { StudioApi } from '../../../ipc/bindings';
import type { ActivityFilterState } from '../../Activity/ActivityFilterDialog';
import { fillTemplate } from '../providerUtils';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
import { StudioSegmented } from '../../../components/StudioSegmented';
import { StudioInputClearButton } from '../../../components/StudioTextField';
import type { ModelLatencyOverview } from '../../../mygo';
import {
  averageGenerationTokensPerSecond,
  calculateModelLatencyStats,
  cleanModelId,
  firstTokenSamples,
  formatLatencyDuration,
  formatLatencyTps,
  getDurationLatencyTier,
  getFirstTokenLatencyTier,
  latencyTierColor,
  sortModelLatencyStats,
  type LatencyLogLike,
  type ModelLatencySortKey,
  type ModelLatencyStat,
} from '../latencyStats';

export interface ModelLatencyStatsDialogProps {
  logs?: LatencyLogLike[];
  filter?: ActivityFilterState;
  search?: string;
  onDismiss: () => void;
}

/** 汇总指标（1:1 对齐 CMP `ModelLatencyOverallSummary`）。 */
interface OverallSummary {
  validStats: ModelLatencyStat[];
  totalCompletedRequests: number;
  activeModelCount: number;
  overallAvgTtft: number | null;
  overallAvgTps: number | null;
  overallAvgDuration: number;
  maxAvgTtft: number;
  maxAvgTps: number;
  maxAvgDuration: number;
}

/** 汇总指标（不含模型明细），用于按对比范围重算。 */
type LatencyAggregates = Omit<OverallSummary, 'validStats'>;

/** 弹窗视图：卡片列表 / 并排对比 / 最佳汇总。 */
type LatencyViewMode = 'cards' | 'compare' | 'best';

/**
 * 各模型耗时与速度统计弹窗（1:1 对齐 CMP `ModelLatencyStatsDialog.kt`）。
 *
 * - 优先基于当前多维筛选范围拉取整库全量历史统计，确保与主界面 6 大 KPI 看板同源一致；
 * - 顶部 4 项核心汇总：模型数量 / 首字均值 / 平均生成速率 / 总耗时均值，随对比范围重算；
 * - 模型对比筛选：搜索 + 多选 chip + 排序（调用量 / 首字 / 速率 / 耗时），只保留要对比的模型；
 * - 列表每模型三指标并列卡片：首字响应 TTFT、生成速率 TPS、会话总耗时 Duration；
 * - 每项指标含进度条（相对当前对比范围内的最大值）与极值区间 / 中位数脚注；
 * - 无数据时展示空态。
 */
export const ModelLatencyStatsDialog: React.FC<ModelLatencyStatsDialogProps> = ({
  logs,
  filter,
  search,
  onDismiss,
}) => {
  const { s } = useTranslation();
  const [overview, setOverview] = useState<ModelLatencyOverview | null>(null);
  const [loading, setLoading] = useState(false);
  // 对比筛选：excludedModels 记录被取消勾选的模型，空集合表示全部模型参与对比。
  const [excludedModels, setExcludedModels] = useState<Set<string>>(() => new Set());
  const [modelQuery, setModelQuery] = useState('');
  const [sortKey, setSortKey] = useState<ModelLatencySortKey>('requests');
  const [viewMode, setViewMode] = useState<LatencyViewMode>('cards');
  // 跨区域高亮：悬停 chip 或对比表某一列时，两边同步强调同一个模型。
  const [hoveredModelId, setHoveredModelId] = useState<string | null>(null);

  // 优先通过后端接口获取当前筛选上下文下的全量统计（避免单页分页切片失真）
  useEffect(() => {
    let cancelled = false;
    // 如果显式传入了 filter 或没有提供 logs，则请求后端整库聚合
    if (filter !== undefined || search !== undefined || !logs || logs.length === 0) {
      setLoading(true);
      (async () => {
        try {
          const res = await StudioApi.getModelLatencyStats({
            page: 1,
            page_size: 1,
            search: search?.trim() || undefined,
            clients: filter?.clients?.length ? filter.clients : undefined,
            endpoints: filter?.endpoints?.length ? filter.endpoints : undefined,
            routes: filter?.routes?.length ? filter.routes : undefined,
            statuses: filter?.statuses?.length ? filter.statuses : undefined,
            compression_states: filter?.compressionStates?.length ? filter.compressionStates : undefined,
            only_ai_chat: filter?.onlyAiChat || undefined,
          });
          if (!cancelled && res) {
            setOverview(res as ModelLatencyOverview);
          }
        } catch (err) {
          console.warn('[ModelLatencyStatsDialog] failed to fetch latency overview:', err);
        } finally {
          if (!cancelled) setLoading(false);
        }
      })();
    }
    return () => {
      cancelled = true;
    };
  }, [filter, search, logs]);

  const summary: OverallSummary = useMemo(() => {
    if (overview) {
      const valid = overview.models.filter((stat) => stat.sampleCount > 0 || stat.completedCount > 0);
      return {
        validStats: valid,
        totalCompletedRequests: overview.totalCompletedRequests,
        activeModelCount: overview.activeModelCount,
        overallAvgTtft: overview.overallAvgTtft,
        overallAvgTps: overview.overallAvgTps,
        overallAvgDuration: overview.overallAvgDuration,
        maxAvgTtft: overview.maxAvgTtft,
        maxAvgTps: overview.maxAvgTps,
        maxAvgDuration: overview.maxAvgDuration,
      };
    }

    if (logs && logs.length > 0) {
      const stats = calculateModelLatencyStats(logs);
      const valid = stats.filter((stat) => stat.sampleCount > 0 || stat.completedCount > 0);
      const totalCompleted = valid.reduce((sum, stat) => sum + stat.completedCount, 0);

      const modelLatencyLogs = logs.filter((log) => {
        const identity = log.model_identity_json;
        if (identity && identity.trim() !== '') return true;
        return Boolean(log.model_id && log.model_id.trim() !== '');
      });

      const ttftSamples = firstTokenSamples(modelLatencyLogs);
      const overallAvgTtft =
        ttftSamples.length > 0 ? Math.trunc(ttftSamples.reduce((a, b) => a + b, 0) / ttftSamples.length) : null;

      const successfulLogs = modelLatencyLogs.filter(
        (log) => log.status_code >= 200 && log.status_code < 400,
      );
      const overallAvgTps = averageGenerationTokensPerSecond(successfulLogs);

      const totalDurationMs = successfulLogs
        .filter((log) => log.duration_ms > 0)
        .reduce((sum, log) => sum + log.duration_ms, 0);
      const overallAvgDuration = totalCompleted > 0 ? Math.trunc(totalDurationMs / totalCompleted) : 0;

      const maxAvgTtft = Math.max(...valid.map((stat) => stat.averageFirstTokenMs), 1);
      const maxAvgTps = Math.max(...valid.map((stat) => stat.averageTps ?? 0), 100);
      const maxAvgDuration = Math.max(...valid.map((stat) => stat.averageDurationMs), 1);

      return {
        validStats: valid,
        totalCompletedRequests: totalCompleted,
        activeModelCount: valid.length,
        overallAvgTtft,
        overallAvgTps,
        overallAvgDuration,
        maxAvgTtft,
        maxAvgTps,
        maxAvgDuration,
      };
    }

    return {
      validStats: [],
      totalCompletedRequests: 0,
      activeModelCount: 0,
      overallAvgTtft: null,
      overallAvgTps: null,
      overallAvgDuration: 0,
      maxAvgTtft: 1,
      maxAvgTps: 100,
      maxAvgDuration: 1,
    };
  }, [overview, logs]);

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
      <div className="flex shrink-0 gap-2.5 pb-3">
        <SummaryCard
          icon={<Layers size={12} />}
          label={s.activityModelLatencyActiveModels}
          value={
            loading
              ? '--'
              : isFiltered
                ? `${visibleSummary.activeModelCount} / ${allStats.length}`
                : String(visibleSummary.activeModelCount)
          }
        />
        <SummaryCard
          icon={<Zap size={12} />}
          label={s.activityModelLatencyOverallAvg}
          value={loading ? '--' : formatLatencyDuration(visibleSummary.overallAvgTtft)}
          valueColor={loading ? undefined : latencyTierColor(getFirstTokenLatencyTier(visibleSummary.overallAvgTtft))}
        />
        <SummaryCard
          icon={<Gauge size={12} />}
          label={s.activityModelLatencyOverallAvgTps}
          value={loading ? '--' : visibleSummary.overallAvgTps !== null ? formatLatencyTps(visibleSummary.overallAvgTps) : '--'}
          valueColor={
            !loading && visibleSummary.overallAvgTps !== null
              ? 'var(--md-sys-color-secondary, #7C3AED)'
              : undefined
          }
        />
        <SummaryCard
          icon={<Clock size={12} />}
          label={s.activityModelLatencyOverallAvgDuration}
          value={loading ? '--' : visibleSummary.overallAvgDuration > 0 ? formatLatencyDuration(visibleSummary.overallAvgDuration) : '--'}
          valueColor={
            !loading && visibleSummary.overallAvgDuration > 0
              ? latencyTierColor(getDurationLatencyTier(visibleSummary.overallAvgDuration))
              : undefined
          }
        />
      </div>

      {/* 模型对比筛选栏：搜索 + 排序 + 多选 chip */}
      {!loading && allStats.length > 0 && (
        <div className="flex shrink-0 flex-col gap-2 pb-3">
          <div className="flex flex-wrap items-center gap-2">
            <div
              className="flex h-7 min-w-[150px] max-w-[280px] flex-1 items-center gap-1.5 rounded-lg border px-2.5 transition-colors focus-within:border-[var(--md-sys-color-primary)]"
              style={{
                borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
                backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
              }}
            >
              <Search size={12} className="shrink-0" style={{ color: 'var(--studio-text-muted, #64748B)' }} />
              <input
                type="text"
                value={modelQuery}
                onChange={(event) => setModelQuery(event.target.value)}
                placeholder={s.activityModelLatencyFilterSearch}
                aria-label={s.activityModelLatencyFilterSearch}
                className="min-w-0 flex-1 bg-transparent text-[11px] outline-none"
                style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
              />
              {modelQuery !== '' && (
                <StudioInputClearButton onClick={() => setModelQuery('')} size={12} />
              )}
            </div>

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
      )}

      {/* 模型指标卡片 / 并排对比表 */}
      <div className="min-h-0 flex-1">
        <div key={effectiveView} className="studio-navigation-enter h-full">
          {loading ? (
            <div className="flex h-full w-full flex-col items-center justify-center gap-2.5 py-16">
              <Loader2 size={32} className="animate-spin text-[var(--studio-text-accent)] opacity-80" />
              <span className="text-xs text-[var(--md-sys-color-on-surface-variant)]">
                {(s as any).commonLoading || '加载统计中...'}
              </span>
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
    </StudioDialogScaffold>
  );
};

/** 模型 chip 的搜索文本（展示名 + 原始 id + 清洗后 id）。 */
function modelLatencySearchText(stat: ModelLatencyStat): string {
  return `${stat.displayName ?? ''} ${stat.modelId} ${cleanModelId(stat.modelId)}`.toLowerCase();
}

/** 模型展示名（无友好名称时回落到清洗后的 id）。 */
function modelDisplayName(stat: ModelLatencyStat): string {
  return stat.displayName?.trim() || cleanModelId(stat.modelId);
}

/** 调用次数徽标文案（全部完成时省略完成数）。 */
function modelCallBadge(stat: ModelLatencyStat, callsTemplate: string, completedTemplate: string): string {
  return stat.completedCount === stat.totalRequests
    ? fillTemplate(callsTemplate, { count: stat.totalRequests })
    : fillTemplate(completedTemplate, { completed: stat.completedCount, total: stat.totalRequests });
}

/** 进度条比例：相对当前对比范围最大值，最小值保留 4% 可见度。 */
function progressRatio(value: number, max: number): number {
  return max > 0 && value > 0 ? Math.min(Math.max(value / max, 0.04), 1) : 0;
}

/** 首字响应数值颜色（按延迟等级）。 */
function ttftValueColor(stat: ModelLatencyStat): string {
  return stat.sampleCount > 0
    ? latencyTierColor(getFirstTokenLatencyTier(stat.averageFirstTokenMs)) ??
        'var(--md-sys-color-primary, #0284C7)'
    : 'var(--md-sys-color-on-surface-variant, #475569)';
}

/** 生成速率数值颜色。 */
function tpsValueColor(stat: ModelLatencyStat): string {
  return stat.averageTps !== null && stat.averageTps !== undefined && stat.averageTps > 0
    ? 'var(--md-sys-color-secondary, #7C3AED)'
    : 'var(--md-sys-color-on-surface-variant, #475569)';
}

/** 会话总耗时数值颜色（按耗时等级）。 */
function durationValueColor(stat: ModelLatencyStat): string {
  return stat.averageDurationMs > 0
    ? latencyTierColor(getDurationLatencyTier(stat.averageDurationMs)) ??
        'var(--md-sys-color-primary, #0284C7)'
    : 'var(--md-sys-color-on-surface-variant, #475569)';
}

/** 耗时类指标脚注：优先展示区间，单值时回落到中位数。 */
function rangeFootnoteText(
  min: number,
  max: number,
  p50: number,
  hasSamples: boolean,
  medianLabel: string,
): string {
  if (!hasSamples) return '--';
  if (min >= 0 && min !== max) return `${formatLatencyDuration(min)} ~ ${formatLatencyDuration(max)}`;
  if (p50 >= 0) return `${medianLabel}: ${formatLatencyDuration(p50)}`;
  if (max > 0) return formatLatencyDuration(max);
  return '--';
}

/** 速率脚注：优先展示区间，单值时回落到中位数。 */
function tpsFootnoteText(stat: ModelLatencyStat, medianLabel: string): string {
  const { minTps, maxTps, p50Tps } = stat;
  if (
    minTps !== null &&
    minTps !== undefined &&
    maxTps !== null &&
    maxTps !== undefined &&
    minTps > 0 &&
    maxTps > 0 &&
    Math.abs(maxTps - minTps) > 0.1
  ) {
    return `${formatLatencyTps(minTps)} ~ ${formatLatencyTps(maxTps)}`;
  }
  if (p50Tps !== null && p50Tps !== undefined && p50Tps > 0) {
    return `${medianLabel}: ${formatLatencyTps(p50Tps)}`;
  }
  return '--';
}

/** 按样本数加权求均值（与后端对全量样本求均值的口径等价）。 */
function weightedAverage(entries: Array<{ value: number; weight: number }>): number | null {
  let sum = 0;
  let weight = 0;
  entries.forEach((entry) => {
    if (entry.weight <= 0) return;
    sum += entry.value * entry.weight;
    weight += entry.weight;
  });
  return weight > 0 ? sum / weight : null;
}

/** 由当前对比范围内的模型重算汇总指标（均值按各模型样本数加权）。 */
function aggregateModelLatencyStats(stats: ModelLatencyStat[]): LatencyAggregates {
  const overallAvgTtft = weightedAverage(
    stats.map((stat) => ({ value: stat.averageFirstTokenMs, weight: stat.sampleCount })),
  );
  const overallAvgTps = weightedAverage(
    stats.map((stat) => ({ value: stat.averageTps ?? 0, weight: stat.throughputSampleCount })),
  );
  const overallAvgDuration = weightedAverage(
    stats.map((stat) => ({ value: stat.averageDurationMs, weight: stat.completedCount })),
  );

  return {
    activeModelCount: stats.length,
    totalCompletedRequests: stats.reduce((sum, stat) => sum + stat.completedCount, 0),
    overallAvgTtft: overallAvgTtft === null ? null : Math.trunc(overallAvgTtft),
    overallAvgTps,
    overallAvgDuration: overallAvgDuration === null ? 0 : Math.trunc(overallAvgDuration),
    maxAvgTtft: Math.max(1, ...stats.map((stat) => stat.averageFirstTokenMs)),
    maxAvgTps: Math.max(1, ...stats.map((stat) => stat.averageTps ?? 0)),
    maxAvgDuration: Math.max(1, ...stats.map((stat) => stat.averageDurationMs)),
  };
}

/** 模型对比筛选 chip（多选，选中态用 tonal 强调，hover/联动高亮提升可感知度）。 */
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

/** 汇总指标卡片（1:1 对齐 CMP `LatencySummaryCard`）。 */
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
          style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 55%, transparent)' }}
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

/** 多指标并列模型卡片（1:1 对齐 CMP `MultiMetricModelCard`）。 */
const MultiMetricModelCard: React.FC<{
  stat: ModelLatencyStat;
  maxAvgTtft: number;
  maxAvgTps: number;
  maxAvgDuration: number;
}> = ({ stat, maxAvgTtft, maxAvgTps, maxAvgDuration }) => {
  const { s } = useTranslation();

  const cleanedId = cleanModelId(stat.modelId);
  const displayName = modelDisplayName(stat);

  const ttftColor = ttftValueColor(stat);
  const ttftRatio = progressRatio(stat.averageFirstTokenMs, maxAvgTtft);

  const tpsColor = tpsValueColor(stat);
  const tpsRatio = progressRatio(stat.averageTps ?? 0, maxAvgTps);

  const durationColor = durationValueColor(stat);
  const durationRatio = progressRatio(stat.averageDurationMs, maxAvgDuration);

  const callBadge = modelCallBadge(
    stat,
    s.activityModelLatencyCallsCount,
    s.activityModelLatencyCompletedCalls,
  );

  return (
    <div
      className="flex w-full flex-col gap-2.5 rounded-xl border px-3.5 py-3.5 transition-[border-color,box-shadow] duration-200 hover:shadow-sm"
      style={{
        backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 55%, transparent)',
      }}
    >
      {/* 顶行：模型名 + 调用次数徽标 */}
      <div className="flex w-full items-center justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-px">
          <span className="truncate text-[14px] font-bold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }} title={displayName}>
            {displayName}
          </span>
          {displayName !== cleanedId && (
            <span
              className="truncate font-mono text-[10px]"
              style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 75%, transparent)' }}
              title={cleanedId}
            >
              {cleanedId}
            </span>
          )}
        </div>

        <span
          className="shrink-0 rounded-md px-1.5 py-0.5 text-[10px] font-semibold"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-secondary-container, #EDE9FE) 80%, transparent)',
            color: 'var(--md-sys-color-on-secondary-container, #4C1D95)',
          }}
        >
          {callBadge}
        </span>
      </div>

      {/* 三指标并列 */}
      <div className="flex w-full gap-2">
        <MetricColumnCard
          icon={<Zap size={14} />}
          title={s.activityModelLatencyColAvgTtft}
          valueText={stat.sampleCount > 0 ? formatLatencyDuration(stat.averageFirstTokenMs) : '--'}
          valueColor={ttftColor}
          footnoteText={rangeFootnoteText(
            stat.minFirstTokenMs,
            stat.maxFirstTokenMs,
            stat.p50FirstTokenMs,
            stat.sampleCount > 0,
            s.activityModelLatencyMedian,
          )}
          progressRatio={ttftRatio}
          progressColor={ttftColor}
        />
        <MetricColumnCard
          icon={<Gauge size={14} />}
          title={s.activityModelLatencyColAvgTps}
          valueText={
            stat.averageTps !== null && stat.averageTps !== undefined
              ? formatLatencyTps(stat.averageTps)
              : '--'
          }
          valueColor={tpsColor}
          footnoteText={tpsFootnoteText(stat, s.activityModelLatencyMedian)}
          progressRatio={tpsRatio}
          progressColor={tpsColor}
        />
        <MetricColumnCard
          icon={<Clock size={14} />}
          title={s.activityModelLatencyColAvgDuration}
          valueText={stat.averageDurationMs > 0 ? formatLatencyDuration(stat.averageDurationMs) : '--'}
          valueColor={durationColor}
          footnoteText={rangeFootnoteText(
            stat.minDurationMs,
            stat.maxDurationMs,
            stat.p50DurationMs,
            stat.throughputSampleCount > 0 || stat.completedCount > 0,
            s.activityModelLatencyMedian,
          )}
          progressRatio={durationRatio}
          progressColor={durationColor}
        />
      </div>
    </div>
  );
};

/** 首字响应参与最优判定的取值（无样本或非正值不参与）。 */
function ttftBestValue(stat: ModelLatencyStat): number | null {
  return stat.sampleCount > 0 && stat.averageFirstTokenMs > 0 ? stat.averageFirstTokenMs : null;
}

/** 生成速率参与最优判定的取值。 */
function tpsBestValue(stat: ModelLatencyStat): number | null {
  return stat.averageTps !== null && stat.averageTps !== undefined && stat.averageTps > 0
    ? stat.averageTps
    : null;
}

/** 会话总耗时参与最优判定的取值。 */
function durationBestValue(stat: ModelLatencyStat): number | null {
  return stat.averageDurationMs > 0 ? stat.averageDurationMs : null;
}

/** 在当前对比范围内选出指定指标的最优模型，并给出与次优的差值。 */
function pickBestStat(
  stats: ModelLatencyStat[],
  select: (stat: ModelLatencyStat) => number | null,
  prefer: 'min' | 'max',
): { best: ModelLatencyStat; value: number; delta: number | null } | null {
  const candidates = stats
    .map((stat) => ({ stat, value: select(stat) }))
    .filter(
      (entry): entry is { stat: ModelLatencyStat; value: number } =>
        entry.value !== null && Number.isFinite(entry.value),
    )
    .sort((a, b) => (prefer === 'min' ? a.value - b.value : b.value - a.value));

  if (candidates.length === 0) return null;
  return {
    best: candidates[0].stat,
    value: candidates[0].value,
    delta: candidates.length > 1 ? Math.abs(candidates[1].value - candidates[0].value) : null,
  };
}

/** 「最佳」视图的展示行。 */
interface BestHighlightRow {
  key: string;
  icon: React.ReactNode;
  label: string;
  modelId: string;
  modelName: string;
  valueText: string;
  valueColor: string;
  footnote: string;
  detailText: string;
}

/**
 * 「最佳」视图：按指标列出当前对比范围内表现最好的模型。
 *
 * - 覆盖首字响应 / 生成速率 / 会话总耗时三个性能指标，调用次数属用量不做优劣标注；
 * - 最优判定与对比表共用 `pickBestStat`（首字、耗时取最小，速率取最大）；
 * - 领先幅度低于各指标的可感知阈值时标记为持平，不把毫秒级抖动当成优势。
 */
const ModelBestHighlights: React.FC<{
  stats: ModelLatencyStat[];
  hoveredModelId?: string | null;
  onHoverModel?: (modelId: string | null) => void;
}> = ({ stats, hoveredModelId = null, onHoverModel }) => {
  const { s } = useTranslation();
  const medianLabel = s.activityModelLatencyMedian;
  const mutedColor = 'var(--md-sys-color-on-surface-variant, #475569)';
  const subtleColor =
    'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 85%, transparent)';

  const leadFootnote = (
    delta: number | null,
    threshold: number,
    format: (value: number) => string,
  ): string => {
    if (delta === null) return s.activityModelLatencyBestSingle;
    if (delta < threshold) return s.activityModelLatencyBestTie;
    return fillTemplate(s.activityModelLatencyBestLead, { delta: format(delta) });
  };

  const rows: BestHighlightRow[] = [];
  const ttft = pickBestStat(stats, ttftBestValue, 'min');
  const tps = pickBestStat(stats, tpsBestValue, 'max');
  const duration = pickBestStat(stats, durationBestValue, 'min');

  if (ttft) {
    rows.push({
      key: 'ttft',
      icon: <Zap size={13} />,
      label: s.activityModelLatencyColAvgTtft,
      modelId: ttft.best.modelId,
      modelName: modelDisplayName(ttft.best),
      valueText: formatLatencyDuration(ttft.value),
      valueColor: ttftValueColor(ttft.best),
      footnote: leadFootnote(ttft.delta, 50, formatLatencyDuration),
      detailText: rangeFootnoteText(
        ttft.best.minFirstTokenMs,
        ttft.best.maxFirstTokenMs,
        ttft.best.p50FirstTokenMs,
        ttft.best.sampleCount > 0,
        medianLabel,
      ),
    });
  }

  if (tps) {
    rows.push({
      key: 'tps',
      icon: <Gauge size={13} />,
      label: s.activityModelLatencyColAvgTps,
      modelId: tps.best.modelId,
      modelName: modelDisplayName(tps.best),
      valueText: formatLatencyTps(tps.value),
      valueColor: tpsValueColor(tps.best),
      footnote: leadFootnote(tps.delta, 0.5, formatLatencyTps),
      detailText: tpsFootnoteText(tps.best, medianLabel),
    });
  }

  if (duration) {
    rows.push({
      key: 'duration',
      icon: <Clock size={13} />,
      label: s.activityModelLatencyColAvgDuration,
      modelId: duration.best.modelId,
      modelName: modelDisplayName(duration.best),
      valueText: formatLatencyDuration(duration.value),
      valueColor: durationValueColor(duration.best),
      footnote: leadFootnote(duration.delta, 50, formatLatencyDuration),
      detailText: rangeFootnoteText(
        duration.best.minDurationMs,
        duration.best.maxDurationMs,
        duration.best.p50DurationMs,
        duration.best.throughputSampleCount > 0 || duration.best.completedCount > 0,
        medianLabel,
      ),
    });
  }

  if (rows.length === 0) {
    return (
      <div className="flex h-full w-full items-center justify-center py-12">
        <span className="text-[12px]" style={{ color: mutedColor }}>
          {s.activityModelLatencyEmpty}
        </span>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-2.5">
      {rows.map((row) => {
        const isHovered = hoveredModelId === row.modelId;
        return (
          <div
            key={row.key}
            onMouseEnter={() => onHoverModel?.(row.modelId)}
            onMouseLeave={() => onHoverModel?.(null)}
            className="flex flex-col gap-1.5 rounded-xl border px-3.5 py-2.5 transition-[border-color,box-shadow] duration-200 hover:shadow-sm"
            style={{
              backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
              borderColor: isHovered
                ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 45%, transparent)'
                : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 55%, transparent)',
            }}
          >
            <div className="flex items-center justify-between gap-2">
              <span
                className="flex min-w-0 items-center gap-1.5 text-[11px] font-medium"
                style={{ color: mutedColor }}
              >
                <span
                  className="flex h-6 w-6 shrink-0 items-center justify-center rounded-md"
                  style={{
                    backgroundColor: `color-mix(in srgb, ${row.valueColor} 12%, transparent)`,
                    color: row.valueColor,
                  }}
                >
                  {row.icon}
                </span>
                <span className="truncate" title={row.label}>
                  {row.label}
                </span>
              </span>
              <BestBadge />
            </div>

            <div className="flex items-end justify-between gap-3">
              <span
                className="min-w-0 flex-1 truncate text-[14px] font-bold"
                style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
                title={row.modelName}
              >
                {row.modelName}
              </span>
              <span
                className="shrink-0 text-[18px] font-bold tabular-nums"
                style={{ color: row.valueColor }}
              >
                {row.valueText}
              </span>
            </div>

            <div
              className="flex items-center justify-between gap-2 text-[10px]"
              style={{ color: subtleColor }}
            >
              <span className="truncate" title={row.footnote}>
                {row.footnote}
              </span>
              <span className="shrink-0 truncate" title={row.detailText}>
                {row.detailText}
              </span>
            </div>
          </div>
        );
      })}
    </div>
  );
};

/** 对比表单元格数据。 */
interface ComparisonCell {
  stat: ModelLatencyStat;
  value: string;
  footnote: string;
  ratio: number | null;
  color: string;
  barColor?: string;
  isBest: boolean;
}

/** 对比表指标列宽度（px）。 */
const COMPARE_LABEL_WIDTH = 112;

/**
 * 并排对比视图：列为模型、行为指标，逐行标注当前最优。
 *
 * - 列宽用 `table-layout: fixed` 均分，模型多于可视宽度时横向滚动；
 * - 指标列吸左、表头吸顶，滚动后仍保持对照关系；
 * - 横向溢出时右侧渐隐提示，并把纵向滚轮转为横向滚动，降低发现成本；
 * - 悬停模型列（或上方对应 chip）时高亮整列，便于纵向读同一模型。
 */
const ModelComparisonTable: React.FC<{
  stats: ModelLatencyStat[];
  maxAvgTtft: number;
  maxAvgTps: number;
  maxAvgDuration: number;
  bestModelIds: { ttft: string | null; tps: string | null; duration: string | null };
  hoveredModelId?: string | null;
  onHoverModel?: (modelId: string | null) => void;
  className?: string;
}> = ({
  stats,
  maxAvgTtft,
  maxAvgTps,
  maxAvgDuration,
  bestModelIds,
  hoveredModelId = null,
  onHoverModel,
  className,
}) => {
  const { s } = useTranslation();
  const scrollRef = useRef<HTMLDivElement | null>(null);
  const [edges, setEdges] = useState({ start: true, end: true });

  const medianLabel = s.activityModelLatencyMedian;
  const stickyBackground = 'var(--md-sys-color-surface-container-high, #FFFFFF)';
  const headerBackground = `color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 32%, ${stickyBackground})`;
  const headerHoverBackground = `color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 9%, ${stickyBackground})`;
  const columnHoverBackground = 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 6%, transparent)';
  const dividerColor = 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)';
  const mutedColor = 'var(--md-sys-color-on-surface-variant, #475569)';
  const trackColor = 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 40%, transparent)';
  const cellDivider = `1px solid ${dividerColor}`;

  const syncEdges = useCallback(() => {
    const el = scrollRef.current;
    if (!el) return;
    const start = el.scrollLeft <= 2;
    const end = el.scrollLeft + el.clientWidth >= el.scrollWidth - 2;
    setEdges((prev) => (prev.start === start && prev.end === end ? prev : { start, end }));
  }, []);

  useEffect(() => {
    syncEdges();
    const el = scrollRef.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(syncEdges);
    observer.observe(el);
    return () => observer.disconnect();
  }, [syncEdges, stats.length]);

  // 纵向滚轮转横向：仅在内层与所有可滚动祖先都已无法纵向滚动时才接管，
  // 否则会把弹窗内容区的纵向滚动吃掉，导致滚不到表格最前/最后。
  useEffect(() => {
    const el = scrollRef.current;
    if (!el) return;

    const canScrollVertically = (node: HTMLElement, deltaY: number): boolean => {
      const max = node.scrollHeight - node.clientHeight;
      if (max <= 1) return false;
      return deltaY > 0 ? node.scrollTop < max - 1 : node.scrollTop > 0;
    };

    // 祖先链稳定，挂载时一次性收集可纵向滚动的节点。
    const scrollAncestors: HTMLElement[] = [];
    let ancestor = el.parentElement;
    while (ancestor) {
      const overflowY = getComputedStyle(ancestor).overflowY;
      if (overflowY === 'auto' || overflowY === 'scroll') scrollAncestors.push(ancestor);
      ancestor = ancestor.parentElement;
    }

    const onWheel = (event: WheelEvent) => {
      // 横向手势交给原生滚动（带惯性，能精确滚到两端）。
      if (Math.abs(event.deltaY) <= Math.abs(event.deltaX)) return;
      const maxLeft = el.scrollWidth - el.clientWidth;
      if (maxLeft <= 1) return;
      // 内层或外层还有纵向滚动空间时，优先让原生纵向滚动生效。
      if (canScrollVertically(el, event.deltaY)) return;
      if (scrollAncestors.some((node) => canScrollVertically(node, event.deltaY))) return;
      const next = Math.min(Math.max(el.scrollLeft + event.deltaY, 0), maxLeft);
      // 已到横向边界：不吞事件，交给外层链。
      if (next === el.scrollLeft) return;
      el.scrollLeft = next;
      event.preventDefault();
    };

    el.addEventListener('wheel', onWheel, { passive: false });
    return () => el.removeEventListener('wheel', onWheel);
  }, []);

  const totalCalls = Math.max(1, ...stats.map((stat) => stat.totalRequests));

  const rows: Array<{ key: string; icon: React.ReactNode; label: string; cells: ComparisonCell[] }> = [
    {
      key: 'ttft',
      icon: <Zap size={12} />,
      label: s.activityModelLatencyColAvgTtft,
      cells: stats.map((stat) => ({
        stat,
        value: stat.sampleCount > 0 ? formatLatencyDuration(stat.averageFirstTokenMs) : '--',
        footnote: rangeFootnoteText(
          stat.minFirstTokenMs,
          stat.maxFirstTokenMs,
          stat.p50FirstTokenMs,
          stat.sampleCount > 0,
          medianLabel,
        ),
        ratio: progressRatio(stat.averageFirstTokenMs, maxAvgTtft),
        color: ttftValueColor(stat),
        isBest: bestModelIds.ttft === stat.modelId,
      })),
    },
    {
      key: 'tps',
      icon: <Gauge size={12} />,
      label: s.activityModelLatencyColAvgTps,
      cells: stats.map((stat) => ({
        stat,
        value:
          stat.averageTps !== null && stat.averageTps !== undefined
            ? formatLatencyTps(stat.averageTps)
            : '--',
        footnote: tpsFootnoteText(stat, medianLabel),
        ratio: progressRatio(stat.averageTps ?? 0, maxAvgTps),
        color: tpsValueColor(stat),
        isBest: bestModelIds.tps === stat.modelId,
      })),
    },
    {
      key: 'duration',
      icon: <Clock size={12} />,
      label: s.activityModelLatencyColAvgDuration,
      cells: stats.map((stat) => ({
        stat,
        value: stat.averageDurationMs > 0 ? formatLatencyDuration(stat.averageDurationMs) : '--',
        footnote: rangeFootnoteText(
          stat.minDurationMs,
          stat.maxDurationMs,
          stat.p50DurationMs,
          stat.throughputSampleCount > 0 || stat.completedCount > 0,
          medianLabel,
        ),
        ratio: progressRatio(stat.averageDurationMs, maxAvgDuration),
        color: durationValueColor(stat),
        isBest: bestModelIds.duration === stat.modelId,
      })),
    },
    {
      key: 'calls',
      icon: <Activity size={12} />,
      label: s.activityModelLatencyColCalls,
      cells: stats.map((stat) => ({
        stat,
        value: String(stat.totalRequests),
        footnote: fillTemplate(s.activityModelLatencyCompletedOnly, {
          count: stat.completedCount,
        }),
        ratio: progressRatio(stat.totalRequests, totalCalls),
        color: mutedColor,
        barColor: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 45%, transparent)',
        isBest: false,
      })),
    },
  ];

  const stickyShadow = edges.start ? 'none' : '10px 0 14px -12px rgba(15, 23, 42, 0.45)';

  // 整表代理 hover：避免单元格之间切换时反复触发闪烁。
  const handleTablePointer = (event: React.MouseEvent<HTMLTableElement>) => {
    const target = (event.target as HTMLElement).closest<HTMLElement>('[data-compare-model]');
    const next = target?.dataset.compareModel ?? null;
    if (next !== hoveredModelId) onHoverModel?.(next);
  };

  return (
    <div className={`relative flex min-h-0 flex-col pb-3 ${className ?? ''}`}>
      <div
        ref={scrollRef}
        onScroll={syncEdges}
        className="min-h-0 flex-1 overflow-auto"
        style={{ overscrollBehaviorX: 'contain' }}
      >
        <table
          className="w-full border-separate border-spacing-0 text-left"
          style={{ tableLayout: 'fixed', minWidth: COMPARE_LABEL_WIDTH + stats.length * 152 }}
          onMouseOver={handleTablePointer}
          onMouseLeave={() => onHoverModel?.(null)}
        >
          <thead>
            <tr>
              <th
                aria-hidden="true"
                className="sticky left-0 top-0 z-30 p-0"
                style={{
                  width: COMPARE_LABEL_WIDTH,
                  backgroundColor: headerBackground,
                  borderBottom: cellDivider,
                  boxShadow: stickyShadow,
                }}
              />
              {stats.map((stat) => {
                const name = modelDisplayName(stat);
                const cleanedId = cleanModelId(stat.modelId);
                const isHovered = hoveredModelId === stat.modelId;
                return (
                  <th
                    key={stat.modelId}
                    scope="col"
                    data-compare-model={stat.modelId}
                    className="sticky top-0 z-20 px-2.5 pb-2 pt-1 align-bottom font-normal transition-colors duration-150"
                    style={{
                      backgroundColor: isHovered ? headerHoverBackground : headerBackground,
                      borderBottom: cellDivider,
                      borderLeft: cellDivider,
                    }}
                  >
                    <span
                      className="line-clamp-2 break-words text-[12px] font-bold leading-[1.3]"
                      style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
                      title={name !== cleanedId ? `${name} · ${cleanedId}` : name}
                    >
                      {name}
                    </span>
                  </th>
                );
              })}
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <tr key={row.key}>
                <th
                  scope="row"
                  className="sticky left-0 z-10 px-1 py-2 align-middle text-left font-medium"
                  style={{
                    width: COMPARE_LABEL_WIDTH,
                    backgroundColor: stickyBackground,
                    borderBottom: cellDivider,
                    boxShadow: stickyShadow,
                  }}
                >
                  <span
                    className="flex items-center gap-1 text-[10px] leading-tight"
                    style={{ color: mutedColor }}
                  >
                    <span className="shrink-0">{row.icon}</span>
                    <span>{row.label}</span>
                  </span>
                </th>
                {row.cells.map((cell) => {
                  const isHovered = hoveredModelId === cell.stat.modelId;
                  return (
                    <td
                      key={cell.stat.modelId}
                      data-compare-model={cell.stat.modelId}
                      className="px-2.5 py-2 align-top transition-colors duration-150"
                      style={{
                        borderBottom: cellDivider,
                        borderLeft: cellDivider,
                        backgroundColor: isHovered ? columnHoverBackground : undefined,
                      }}
                    >
                      <div className="flex items-center justify-between gap-1">
                        <span
                          className="truncate text-[15px] font-bold tabular-nums"
                          style={{ color: cell.color }}
                          title={cell.value}
                        >
                          {cell.value}
                        </span>
                        {cell.isBest && <BestBadge />}
                      </div>
                      {cell.ratio !== null && (
                        <div
                          className="mt-1 h-1 w-full overflow-hidden rounded-full"
                          style={{ backgroundColor: trackColor }}
                        >
                          {cell.ratio > 0 && (
                            <div
                              className="h-full rounded-full transition-[width] duration-300"
                              style={{
                                width: `${cell.ratio * 100}%`,
                                backgroundColor: cell.barColor ?? cell.color,
                              }}
                            />
                          )}
                        </div>
                      )}
                      {cell.footnote !== '' && (
                        <span
                          className="mt-1 block truncate text-[10px] tabular-nums"
                          style={{
                            color:
                              'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 85%, transparent)',
                          }}
                          title={cell.footnote}
                        >
                          {cell.footnote}
                        </span>
                      )}
                    </td>
                  );
                })}
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      {/* 右侧渐隐：提示还有更多模型列可横向滚动 */}
      {!edges.end && (
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-y-0 right-0 z-40 w-10"
          style={{ background: `linear-gradient(to left, ${stickyBackground} 8%, transparent)` }}
        />
      )}
    </div>
  );
};

/** 对比表「最佳」角标。 */
const BestBadge: React.FC = () => {
  const { s } = useTranslation();
  return (
    <span
      className="shrink-0 rounded-full px-1.5 py-[1px] text-[9px] font-bold leading-none"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--studio-status-success, #047857) 13%, transparent)',
        color: 'var(--studio-status-success, #047857)',
      }}
    >
      {s.activityModelLatencyBest}
    </span>
  );
};

/** 单项指标列卡片（1:1 对齐 CMP `MetricColumnCard`）。 */
const MetricColumnCard: React.FC<{
  icon: React.ReactNode;
  title: string;
  valueText: string;
  valueColor: string;
  footnoteText: string;
  progressRatio: number;
  progressColor: string;
}> = ({ icon, title, valueText, valueColor, footnoteText, progressRatio, progressColor }) => (
  <div
    className="flex flex-1 flex-col gap-1 rounded-lg border px-3 py-2.5"
    style={{
      backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 32%, transparent)',
      borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 38%, transparent)',
    }}
  >
    <div className="flex items-center gap-1">
      <span className="flex shrink-0 items-center justify-center" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
        {icon}
      </span>
      <span
        className="truncate text-[10px] font-medium"
        style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
        title={title}
      >
        {title}
      </span>
    </div>

    <span className="truncate text-[16px] font-bold" style={{ color: valueColor }} title={valueText}>
      {valueText}
    </span>

    <div
      className="h-1 w-full overflow-hidden rounded-full"
      style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 40%, transparent)' }}
    >
      {progressRatio > 0 && (
        <div
          className="h-full rounded-full"
          style={{ width: `${progressRatio * 100}%`, backgroundColor: progressColor }}
        />
      )}
    </div>

    <span
      className="truncate text-[10px]"
      style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 85%, transparent)' }}
      title={footnoteText}
    >
      {footnoteText}
    </span>
  </div>
);
