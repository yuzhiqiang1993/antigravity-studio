import React from 'react';
import { useTranslation } from '../../../../i18n';
import { fillTemplate } from '../../../../domain/model/providerUtils';
import {
  cleanModelId,
  formatLatencyDuration,
  formatLatencyTps,
  getDurationLatencyTier,
  getFirstTokenLatencyTier,
  latencyTierColor,
  resolveModelPrimaryTps,
  type ModelLatencyStat,
} from '../../../../domain/model/latencyStats';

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
        'var(--studio-text-accent, #075985)'
    : 'var(--studio-text-secondary, #334155)';
}

/** 生成速率数值颜色。 */
export function tpsValueColor(stat: ModelLatencyStat): string {
  const primary = resolveModelPrimaryTps(stat);
  return primary && primary.value > 0
    ? 'var(--studio-text-info, #075985)'
    : 'var(--studio-text-secondary, #334155)';
}

/** 会话总耗时数值颜色（按耗时等级）。 */
export function durationValueColor(stat: ModelLatencyStat): string {
  return stat.averageDurationMs > 0
    ? latencyTierColor(getDurationLatencyTier(stat.averageDurationMs)) ??
        'var(--studio-text-accent, #075985)'
    : 'var(--studio-text-secondary, #334155)';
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

/** 速率脚注：列出精确/估算分桶样本数与 P50，或回落至有效速率区间。 */
export function tpsFootnoteText(
  stat: ModelLatencyStat,
  medianLabel: string,
  exactTemplate?: string,
  estimatedTemplate?: string,
): string {
  const exactSamples = stat.exactSampleCount ?? 0;
  const estSamples = stat.estimatedSampleCount ?? 0;
  if (exactSamples > 0 && estSamples > 0) {
    const exText = exactTemplate
      ? fillTemplate(exactTemplate, { count: exactSamples })
      : `n=${exactSamples}`;
    const esText = estimatedTemplate
      ? fillTemplate(estimatedTemplate, { count: estSamples })
      : `≈n=${estSamples}`;
    const exVal = stat.exactP50Tps ? `${Math.round(stat.exactP50Tps * 10) / 10}` : '';
    const esVal = stat.estimatedP50Tps ? `≈${Math.round(stat.estimatedP50Tps * 10) / 10}` : '';
    if (exVal && esVal) {
      return `${exText} (${exVal}) · ${esText} (${esVal})`;
    }
    return `${exText} · ${esText}`;
  }

  const { minTps, maxTps, p50Tps } = stat;
  const sampleBadge =
    exactSamples > 0
      ? exactTemplate
        ? fillTemplate(exactTemplate, { count: exactSamples })
        : `(${exactSamples})`
      : estSamples > 0
        ? estimatedTemplate
          ? fillTemplate(estimatedTemplate, { count: estSamples })
          : `(${estSamples})`
        : '';

  if (
    minTps !== null &&
    minTps !== undefined &&
    maxTps !== null &&
    maxTps !== undefined &&
    minTps > 0 &&
    maxTps > 0 &&
    Math.abs(maxTps - minTps) > 0.1
  ) {
    const isEst = estSamples > 0 && exactSamples === 0;
    const prefix = isEst ? '≈' : '';
    const minStr = `${Math.round(minTps * 10) / 10}`;
    const maxStr = `${Math.round(maxTps * 10) / 10}`;
    const range = `${prefix}${minStr} ~ ${maxStr} t/s`;
    return sampleBadge ? `${sampleBadge} · ${range}` : range;
  }
  if (sampleBadge) return sampleBadge;
  if (p50Tps !== null && p50Tps !== undefined && p50Tps > 0) {
    return `${medianLabel}: ${formatLatencyTps(p50Tps)}`;
  }
  return '--';
}

/** 首字响应参与最优判定的取值（无样本或非正值不参与）。 */
export function ttftBestValue(stat: ModelLatencyStat): number | null {
  return stat.sampleCount > 0 && stat.averageFirstTokenMs > 0 ? stat.averageFirstTokenMs : null;
}

/** 输出速率参与最优判定的取值（按模型主 P50 比较）。 */
export function tpsBestValue(stat: ModelLatencyStat): number | null {
  const primary = resolveModelPrimaryTps(stat);
  return primary && primary.value > 0 ? primary.value : null;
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
      className="shrink-0 rounded-full border px-1.5 py-[1px] text-[11px] font-bold leading-none studio-badge-success"
    >
      {s.activityModelLatencyBest}
    </span>
  );
};
