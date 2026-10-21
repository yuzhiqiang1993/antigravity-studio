import React, { useMemo, useState } from 'react';
import { X, Timer, Zap, Gauge, Clock, TimerOff } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { fillTemplate } from '../providerUtils';
import { StudioModalBackdrop } from '../../../components/StudioModalBackdrop';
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
  logs: LatencyLogLike[];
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
 * - 顶部 4 项核心汇总：模型数量 / 首字均值 / 平均生成速率 / 总耗时均值；
 * - 列表每模型三指标并列卡片：首字响应 TTFT、生成速率 TPS、会话总耗时 Duration；
 * - 每项指标含进度条（相对全体最大值）与极值区间 / 中位数脚注；
 * - 无数据时展示空态。
 */
export const ModelLatencyStatsDialog: React.FC<ModelLatencyStatsDialogProps> = ({ logs, onDismiss }) => {
  const { s } = useTranslation();
  const [visible, setVisible] = useState(false);

  React.useEffect(() => {
    const timer = requestAnimationFrame(() => setVisible(true));
    return () => cancelAnimationFrame(timer);
  }, []);

  React.useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        onDismiss();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [onDismiss]);

  const summary: OverallSummary = useMemo(() => {
    const stats = calculateModelLatencyStats(logs);
    const valid = stats.filter((stat) => stat.sampleCount > 0 || stat.completedCount > 0);
    const totalCompleted = valid.reduce((sum, stat) => sum + stat.completedCount, 0);

    // 与 calculateModelLatencyStats 保持同一模型归属口径，避免无模型日志只进入均值分子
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
  }, [logs]);

  const overallTtftTier = getFirstTokenLatencyTier(summary.overallAvgTtft);
  const overallDurationTier = getDurationLatencyTier(summary.overallAvgDuration);

  return (
    <StudioModalBackdrop onDismiss={onDismiss} zIndex={9100}>
      <div
        className="flex h-[min(720px,88vh)] w-full flex-col overflow-hidden rounded-3xl border shadow-2xl transition-all duration-200 ease-out"
        style={{
          width: 'min(760px, 94vw)',
          minHeight: 400,
          backgroundColor: 'var(--md-sys-color-surface-container-high, #FFFFFF)',
          borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
          color: 'var(--studio-text-primary, #0F172A)',
          boxShadow:
            '0 25px 50px -12px rgba(0, 0, 0, 0.28), 0 0 0 1px color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
          transform: visible ? 'scale(1)' : 'scale(0.97)',
          opacity: visible ? 1 : 0,
        }}
        role="dialog"
        aria-modal="true"
        aria-label={s.activityModelLatencyDialogTitle}
      >
        {/* 1. Header */}
        <div className="flex shrink-0 items-start justify-between gap-3 px-6 pt-5 pb-4">
          <div className="flex min-w-0 flex-col gap-1">
            <span className="text-[16px] font-bold leading-tight">{s.activityModelLatencyDialogTitle}</span>
            <span className="text-[12px]" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
              {s.activityModelLatencyDialogSubtitle}
            </span>
          </div>
          <button
            type="button"
            onClick={onDismiss}
            aria-label={s.commonClose}
            className="flex h-6 w-6 shrink-0 cursor-pointer items-center justify-center rounded-md transition-colors hover:bg-black/5 dark:hover:bg-white/10"
            style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
          >
            <X size={16} />
          </button>
        </div>

        <div className="h-px w-full shrink-0" style={{ backgroundColor: 'var(--md-sys-color-outline-variant, #CBD5E1)' }} />

        {/* 2. 汇总卡片行 */}
        <div className="flex shrink-0 gap-2.5 px-6 py-3">
          <SummaryCard label={s.activityModelLatencyActiveModels} value={String(summary.activeModelCount)} />
          <SummaryCard
            label={s.activityModelLatencyOverallAvg}
            value={formatLatencyDuration(summary.overallAvgTtft)}
            valueColor={latencyTierColor(overallTtftTier)}
          />
          <SummaryCard
            label={s.activityModelLatencyOverallAvgTps}
            value={summary.overallAvgTps !== null ? formatLatencyTps(summary.overallAvgTps) : '--'}
            valueColor={
              summary.overallAvgTps !== null
                ? 'var(--md-sys-color-secondary, #7C3AED)'
                : undefined
            }
          />
          <SummaryCard
            label={s.activityModelLatencyOverallAvgDuration}
            value={summary.overallAvgDuration > 0 ? formatLatencyDuration(summary.overallAvgDuration) : '--'}
            valueColor={
              summary.overallAvgDuration > 0 ? latencyTierColor(overallDurationTier) : undefined
            }
          />
        </div>

        {/* 3. 模型指标卡片列表 */}
        <div className="min-h-0 flex-1 overflow-y-auto px-6 pb-3">
          {summary.validStats.length === 0 ? (
            <div className="flex h-full w-full flex-col items-center justify-center gap-2.5">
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

        <div className="h-px w-full shrink-0" style={{ backgroundColor: 'var(--md-sys-color-outline-variant, #CBD5E1)' }} />

        {/* 3. Footer */}
        <div className="flex shrink-0 items-center justify-end px-6 pt-3 pb-5">
          <button
            type="button"
            onClick={onDismiss}
            className="h-[34px] cursor-pointer rounded-lg px-4 text-[12px] font-medium transition-all hover:brightness-[1.05] active:scale-[0.98]"
            style={{
              backgroundColor: 'var(--md-sys-color-primary, #0284C7)',
              color: 'var(--md-sys-color-on-primary, #FFFFFF)',
            }}
          >
            {s.commonGotIt}
          </button>
        </div>
      </div>
    </StudioModalBackdrop>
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

/** 供外部复用：空态图标。 */
export const LatencyEmptyIcon = Timer;
