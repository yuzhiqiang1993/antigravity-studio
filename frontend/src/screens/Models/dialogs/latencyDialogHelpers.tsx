import React from 'react';
import { useTranslation } from '../../../i18n';
import { fillTemplate } from '../providerUtils';
import {
  cleanModelId,
  formatLatencyDuration,
  formatLatencyTps,
  getDurationLatencyTier,
  getFirstTokenLatencyTier,
  latencyTierColor,
  type ModelLatencyStat,
} from '../latencyStats';

/** 模型 chip 的搜索文本（展示名 + 原始 id + 清洗后 id）。 */
export function modelLatencySearchText(stat: ModelLatencyStat): string {
  return `${stat.displayName ?? ''} ${stat.modelId} ${cleanModelId(stat.modelId)}`.toLowerCase();
}

/** 模型展示名（无友好名称时回落到清洗后的 id）。 */
export function modelDisplayName(stat: ModelLatencyStat): string {
  return stat.displayName?.trim() || cleanModelId(stat.modelId);
}

/** 调用次数徽标文案（全部完成时省略完成数）。 */
export function modelCallBadge(stat: ModelLatencyStat, callsTemplate: string, completedTemplate: string): string {
  return stat.completedCount === stat.totalRequests
    ? fillTemplate(callsTemplate, { count: stat.totalRequests })
    : fillTemplate(completedTemplate, { completed: stat.completedCount, total: stat.totalRequests });
}

/** 进度条比例：相对当前对比范围最大值，最小值保留 4% 可见度。 */
export function progressRatio(value: number, max: number): number {
  return max > 0 && value > 0 ? Math.min(Math.max(value / max, 0.04), 1) : 0;
}

/** 首字响应数值颜色（按延迟等级）。 */
export function ttftValueColor(stat: ModelLatencyStat): string {
  return stat.sampleCount > 0
    ? latencyTierColor(getFirstTokenLatencyTier(stat.averageFirstTokenMs)) ??
        'var(--md-sys-color-primary, #0284C7)'
    : 'var(--md-sys-color-on-surface-variant, #475569)';
}

/** 生成速率数值颜色。 */
export function tpsValueColor(stat: ModelLatencyStat): string {
  return stat.averageTps !== null && stat.averageTps !== undefined && stat.averageTps > 0
    ? 'var(--md-sys-color-secondary, #7C3AED)'
    : 'var(--md-sys-color-on-surface-variant, #475569)';
}

/** 会话总耗时数值颜色（按耗时等级）。 */
export function durationValueColor(stat: ModelLatencyStat): string {
  return stat.averageDurationMs > 0
    ? latencyTierColor(getDurationLatencyTier(stat.averageDurationMs)) ??
        'var(--md-sys-color-primary, #0284C7)'
    : 'var(--md-sys-color-on-surface-variant, #475569)';
}

/** 耗时类指标脚注：优先展示区间，单值时回落到中位数。 */
export function rangeFootnoteText(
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
export function tpsFootnoteText(stat: ModelLatencyStat, medianLabel: string): string {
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

/** 首字响应参与最优判定的取值（无样本或非正值不参与）。 */
export function ttftBestValue(stat: ModelLatencyStat): number | null {
  return stat.sampleCount > 0 && stat.averageFirstTokenMs > 0 ? stat.averageFirstTokenMs : null;
}

/** 生成速率参与最优判定的取值。 */
export function tpsBestValue(stat: ModelLatencyStat): number | null {
  return stat.averageTps !== null && stat.averageTps !== undefined && stat.averageTps > 0
    ? stat.averageTps
    : null;
}

/** 会话总耗时参与最优判定的取值。 */
export function durationBestValue(stat: ModelLatencyStat): number | null {
  return stat.averageDurationMs > 0 ? stat.averageDurationMs : null;
}

/** 在当前对比范围内选出指定指标的最优模型，并给出与次优的差值。 */
export function pickBestStat(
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

/** 对比表「最佳」角标。 */
export const BestBadge: React.FC = () => {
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
