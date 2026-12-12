import type { ModelLatencyStat } from './types';
import { pickPrimarySplitP50Tps } from '../activity/activityPresentation';

/** 模型对比排序键：调用量 / 首字 / 速率 / 总耗时。 */
export type ModelLatencySortKey = 'requests' | 'ttft' | 'tps' | 'duration';

/**
 * 按指定指标重排模型统计（用于对比场景）。
 *
 * 除调用量外均按“越优越靠前”排序（首字/耗时升序、速率降序）；
 * 缺少有效样本的模型恒排最后，同分时回落到调用量降序。
 */
export function sortModelLatencyStats(
  stats: ModelLatencyStat[],
  key: ModelLatencySortKey,
): ModelLatencyStat[] {
  const score = (stat: ModelLatencyStat): number => {
    switch (key) {
      case 'requests':
        return -stat.totalRequests;
      case 'ttft':
        return stat.sampleCount > 0 && stat.averageFirstTokenMs > 0
          ? stat.averageFirstTokenMs
          : Number.POSITIVE_INFINITY;
      case 'tps': {
        const primary = resolveModelPrimaryTps(stat);
        return primary ? -primary.value : Number.POSITIVE_INFINITY;
      }
      case 'duration':
        return stat.averageDurationMs > 0 ? stat.averageDurationMs : Number.POSITIVE_INFINITY;
    }
  };

  return [...stats].sort((a, b) => {
    const scoreA = score(a);
    const scoreB = score(b);
    if (scoreA !== scoreB) {
      if (!Number.isFinite(scoreA)) return 1;
      if (!Number.isFinite(scoreB)) return -1;
      return scoreA - scoreB;
    }
    return b.totalRequests - a.totalRequests;
  });
}

/** 延迟等级。 */
export type LatencyTier = 'FAST' | 'MODERATE' | 'SLOW';

/** 首字响应等级：≤2s 正常 / ≤5s 偏慢 / >5s 很慢。 */
export function getFirstTokenLatencyTier(ttftMs?: number | null): LatencyTier | null {
  if (ttftMs === undefined || ttftMs === null || ttftMs <= 0) return null;
  if (ttftMs <= 2000) return 'FAST';
  if (ttftMs <= 5000) return 'MODERATE';
  return 'SLOW';
}

/** 总耗时等级：≤5s 正常 / ≤15s 偏慢 / >15s 很慢。 */
export function getDurationLatencyTier(durationMs?: number | null): LatencyTier | null {
  if (durationMs === undefined || durationMs === null || durationMs <= 0) return null;
  if (durationMs <= 5000) return 'FAST';
  if (durationMs <= 15000) return 'MODERATE';
  return 'SLOW';
}

/** 等级对应主题色。 */
export function latencyTierColor(tier: LatencyTier | null): string | undefined {
  switch (tier) {
    case 'FAST':
      return 'var(--studio-text-success)';
    case 'MODERATE':
      return 'var(--studio-text-warning)';
    case 'SLOW':
      return 'var(--studio-text-error)';
    default:
      return undefined;
  }
}

/** 格式化耗时：<1s 显示 ms，<60s 显示 s，否则 m+s。 */
export function formatLatencyDuration(durationMs?: number | null): string {
  if (durationMs === undefined || durationMs === null || durationMs < 0) return '--';
  if (durationMs < 1000) return `${durationMs} ms`;
  if (durationMs < 60_000) {
    const seconds = Math.round((durationMs / 1000) * 10) / 10;
    return `${seconds}s`;
  }
  const minutes = Math.floor(durationMs / 60_000);
  const remaining = Math.floor((durationMs % 60_000) / 1000);
  return remaining > 0 ? `${minutes}m ${remaining}s` : `${minutes}m`;
}

/** 解析单模型的主展示 P50 输出速率、估算标记与样本数。 */
export function resolveModelPrimaryTps(
  stat: ModelLatencyStat,
): { value: number; isEstimated: boolean; sampleCount: number } | null {
  const split = pickPrimarySplitP50Tps(
    stat.exactP50Tps,
    stat.exactSampleCount ?? 0,
    stat.estimatedP50Tps,
    stat.estimatedSampleCount ?? 0,
  );
  if (split) return split;
  const fallback = stat.p50Tps ?? stat.averageTps;
  if (fallback != null && Number.isFinite(fallback) && fallback > 0) {
    return { value: fallback, isEstimated: false, sampleCount: stat.throughputSampleCount };
  }
  return null;
}

/** 不附带单位，供速率区间、比较脚注和完整速率标签共用。 */
export function formatTpsNumber(value: number): string {
  return String(Math.round(value * 10) / 10);
}

/** 格式化速率。 */
export function formatLatencyTps(tps?: number | null, isEstimated = false): string {
  if (tps === undefined || tps === null || tps <= 0) return '—';
  const rounded = formatTpsNumber(tps);
  return `${isEstimated ? '≈' : ''}${rounded} t/s`;
}

/** 清洗模型 id。 */
export function cleanModelId(modelId: string): string {
  return modelId
    .replace(/^p_[0-9a-zA-Z]+-/, '')
    .replace(/^upstream-[0-9a-fA-F-]+-?/, '')
    .trim() || modelId;
}
