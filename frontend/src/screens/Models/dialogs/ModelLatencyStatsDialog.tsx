import React, { useMemo, useState, useEffect } from 'react';
import { Timer, Zap, Gauge, Clock, TimerOff, Loader2 } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { StudioApi } from '../../../ipc/bindings';
import type { ActivityFilterState } from '../../Activity/ActivityFilterDialog';
import { fillTemplate } from '../providerUtils';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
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
  type LatencyLogLike,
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

/**
 * 各模型耗时与速度统计弹窗（1:1 对齐 CMP `ModelLatencyStatsDialog.kt`）。
 *
 * - 优先基于当前多维筛选范围拉取整库全量历史统计，确保与主界面 6 大 KPI 看板同源一致；
 * - 顶部 4 项核心汇总：模型数量 / 首字均值 / 平均生成速率 / 总耗时均值；
 * - 列表每模型三指标并列卡片：首字响应 TTFT、生成速率 TPS、会话总耗时 Duration；
 * - 每项指标含进度条（相对全体最大值）与极值区间 / 中位数脚注；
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

  const overallTtftTier = getFirstTokenLatencyTier(summary.overallAvgTtft);
  const overallDurationTier = getDurationLatencyTier(summary.overallAvgDuration);

  return (
    <StudioDialogScaffold
      title={s.activityModelLatencyDialogTitle}
      subtitle={s.activityModelLatencyDialogSubtitle}
      icon={<Timer size={18} />}
      maxWidth={760}
      height="min(720px, 88vh)"
      zIndex={9100}
      onDismiss={onDismiss}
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
      {/* 汇总卡片行 */}
      <div className="flex shrink-0 gap-2.5 pb-3">
        <SummaryCard
          label={s.activityModelLatencyActiveModels}
          value={loading ? '--' : String(summary.activeModelCount)}
        />
        <SummaryCard
          label={s.activityModelLatencyOverallAvg}
          value={loading ? '--' : formatLatencyDuration(summary.overallAvgTtft)}
          valueColor={loading ? undefined : latencyTierColor(overallTtftTier)}
        />
        <SummaryCard
          label={s.activityModelLatencyOverallAvgTps}
          value={loading ? '--' : summary.overallAvgTps !== null ? formatLatencyTps(summary.overallAvgTps) : '--'}
          valueColor={
            !loading && summary.overallAvgTps !== null
              ? 'var(--md-sys-color-secondary, #7C3AED)'
              : undefined
          }
        />
        <SummaryCard
          label={s.activityModelLatencyOverallAvgDuration}
          value={loading ? '--' : summary.overallAvgDuration > 0 ? formatLatencyDuration(summary.overallAvgDuration) : '--'}
          valueColor={
            !loading && summary.overallAvgDuration > 0 ? latencyTierColor(overallDurationTier) : undefined
          }
        />
      </div>

      {/* 模型指标卡片列表 */}
      <div className="min-h-0 flex-1 overflow-y-auto pb-3">
        {loading ? (
          <div className="flex h-full w-full flex-col items-center justify-center gap-2.5 py-16">
            <Loader2 size={32} className="animate-spin text-[var(--studio-text-accent)] opacity-80" />
            <span className="text-xs text-[var(--md-sys-color-on-surface-variant)]">
              {(s as any).commonLoading || '加载统计中...'}
            </span>
          </div>
        ) : summary.validStats.length === 0 ? (
          <div className="flex h-full w-full flex-col items-center justify-center gap-2.5 py-12">
            <TimerOff size={40} style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 45%, transparent)' }} />
            <span className="text-[14px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
              {s.activityModelLatencyEmpty}
            </span>
            <span className="max-w-[420px] text-center text-[12px]" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
              {s.activityModelLatencyEmptyDesc}
            </span>
          </div>
        ) : (
          <div className="flex flex-col gap-2.5">
            {summary.validStats.map((stat) => (
              <MultiMetricModelCard
                key={stat.modelId}
                stat={stat}
                maxAvgTtft={summary.maxAvgTtft}
                maxAvgTps={summary.maxAvgTps}
                maxAvgDuration={summary.maxAvgDuration}
              />
            ))}
          </div>
        )}
      </div>
    </StudioDialogScaffold>
  );
};

/** 汇总指标卡片（1:1 对齐 CMP `LatencySummaryCard`）。 */
const SummaryCard: React.FC<{ label: string; value: string; valueColor?: string }> = ({
  label,
  value,
  valueColor,
}) => (
  <div
    className="flex flex-1 flex-col gap-0.5 rounded-[10px] border px-3 py-2.5"
    style={{
      backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 35%, transparent)',
      borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
    }}
  >
    <span
      className="truncate text-[10px]"
      style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
      title={label}
    >
      {label}
    </span>
    <span
      className="truncate text-[16px] font-bold"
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
  const displayName = stat.displayName?.trim() ? stat.displayName : cleanedId;

  const ttftTier = getFirstTokenLatencyTier(stat.averageFirstTokenMs);
  const ttftColor =
    stat.sampleCount > 0
      ? latencyTierColor(ttftTier) ?? 'var(--md-sys-color-primary, #0284C7)'
      : 'var(--md-sys-color-on-surface-variant, #475569)';
  const ttftRatio =
    maxAvgTtft > 0 && stat.averageFirstTokenMs > 0
      ? Math.min(Math.max(stat.averageFirstTokenMs / maxAvgTtft, 0.04), 1)
      : 0;

  const tpsColor =
    stat.averageTps !== null && stat.averageTps !== undefined && stat.averageTps > 0
      ? 'var(--md-sys-color-secondary, #7C3AED)'
      : 'var(--md-sys-color-on-surface-variant, #475569)';
  const tpsRatio =
    maxAvgTps > 0 && stat.averageTps !== null && stat.averageTps !== undefined && stat.averageTps > 0
      ? Math.min(Math.max(stat.averageTps / maxAvgTps, 0.04), 1)
      : 0;

  const durationTier = getDurationLatencyTier(stat.averageDurationMs);
  const durationColor =
    stat.averageDurationMs > 0
      ? latencyTierColor(durationTier) ?? 'var(--md-sys-color-primary, #0284C7)'
      : 'var(--md-sys-color-on-surface-variant, #475569)';
  const durationRatio =
    maxAvgDuration > 0 && stat.averageDurationMs > 0
      ? Math.min(Math.max(stat.averageDurationMs / maxAvgDuration, 0.04), 1)
      : 0;

  const callBadge =
    stat.completedCount === stat.totalRequests
      ? fillTemplate(s.activityModelLatencyCallsCount, { count: stat.totalRequests })
      : fillTemplate(s.activityModelLatencyCompletedCalls, {
          completed: stat.completedCount,
          total: stat.totalRequests,
        });

  const rangeFootnote = (min: number, max: number, p50: number, hasSamples: boolean): string => {
    if (!hasSamples) return '--';
    if (min >= 0 && min !== max) return `${formatLatencyDuration(min)} ~ ${formatLatencyDuration(max)}`;
    if (p50 >= 0) return `${s.activityModelLatencyMedian}: ${formatLatencyDuration(p50)}`;
    if (max > 0) return formatLatencyDuration(max);
    return '--';
  };

  const tpsFootnote = (): string => {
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
      return `${s.activityModelLatencyMedian}: ${formatLatencyTps(p50Tps)}`;
    }
    return '--';
  };

  return (
    <div
      className="flex w-full flex-col gap-2.5 rounded-xl border px-3.5 py-3.5"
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
          footnoteText={rangeFootnote(
            stat.minFirstTokenMs,
            stat.maxFirstTokenMs,
            stat.p50FirstTokenMs,
            stat.sampleCount > 0,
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
          footnoteText={tpsFootnote()}
          progressRatio={tpsRatio}
          progressColor={tpsColor}
        />
        <MetricColumnCard
          icon={<Clock size={14} />}
          title={s.activityModelLatencyColAvgDuration}
          valueText={stat.averageDurationMs > 0 ? formatLatencyDuration(stat.averageDurationMs) : '--'}
          valueColor={durationColor}
          footnoteText={rangeFootnote(
            stat.minDurationMs,
            stat.maxDurationMs,
            stat.p50DurationMs,
            stat.throughputSampleCount > 0 || stat.completedCount > 0,
          )}
          progressRatio={durationRatio}
          progressColor={durationColor}
        />
      </div>
    </div>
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
