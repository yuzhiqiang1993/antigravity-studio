import React from 'react';
import { Zap, Gauge, Clock } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import {
  cleanModelId,
  formatLatencyDuration,
  formatLatencyTps,
  type ModelLatencyStat,
} from '../latencyStats';
import {
  modelDisplayName,
  modelCallBadge,
  progressRatio,
  ttftValueColor,
  tpsValueColor,
  durationValueColor,
  rangeFootnoteText,
  tpsFootnoteText,
} from './latencyDialogHelpers';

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

export interface MultiMetricModelCardProps {
  stat: ModelLatencyStat;
  maxAvgTtft: number;
  maxAvgTps: number;
  maxAvgDuration: number;
}

/** 多指标并列模型卡片（1:1 对齐 CMP `MultiMetricModelCard`）。 */
export const MultiMetricModelCard: React.FC<MultiMetricModelCardProps> = ({
  stat,
  maxAvgTtft,
  maxAvgTps,
  maxAvgDuration,
}) => {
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
