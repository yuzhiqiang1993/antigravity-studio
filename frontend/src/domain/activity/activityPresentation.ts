import defaults from '../../studioDefaults.json' with { type: 'json' };
import { translateMessage } from '../../i18n/lookup.ts';
import type { I18nKey } from '../../i18n/types.ts';
import { parseActivityExtraMetadata, type ActivityMetadata } from './activityMetadata.ts';

/**
 * 首个有效输出的耗时：优先首字，缺失时回退首文本。
 *
 * 0 仍是 Go 历史数据的“未观测”哨兵，所以只有 >0 才视为有效值。
 */
export function activityFirstOutputMs(log: {
  first_token_ms?: number | null;
  first_text_ms?: number | null;
}): number | null {
  if (log.first_token_ms != null && log.first_token_ms > 0) return log.first_token_ms;
  if (log.first_text_ms != null && log.first_text_ms > 0) return log.first_text_ms;
  return null;
}

/** 只接受当前版本、没有不可测原因的有限正速率。 */
export function activityGenerationTps(log: {
  tokens_per_second?: number | null;
  speed_metrics_version?: number | null;
  speed_unmeasurable_reason?: string | null;
}): number | null {
  const tps = log.tokens_per_second;
  if (tps == null || !Number.isFinite(tps) || tps <= 0) return null;
  if (log.speed_metrics_version !== defaults.SpeedMetricsVersion) return null;
  if (log.speed_unmeasurable_reason) return null;
  return tps;
}

/**
 * 判断有效 V5 速率样本是否属于成块交付估算（需展示 `≈` 前缀）。
 * 与后端 store.IsActivitySpeedEstimated 严格同源。
 */
export function isActivitySpeedEstimated(log: {
  extra_metadata_json?: string | null;
  reasoning_tokens?: number | null;
  first_chunk_performance_tokens?: number | null;
  is_official_passthrough?: boolean | null;
  tool_call_name?: string | null;
}, extra = parseActivityExtraMetadata(log.extra_metadata_json)): boolean {
  const speedPrecision = typeof extra?.speed_precision === 'string' ? extra.speed_precision.trim() : '';
  if (speedPrecision === 'exact') return false;
  if (speedPrecision === 'estimated') return true;
  if (extra?.usage_complete !== true) return true;
  if ((log.reasoning_tokens ?? 0) > 0) return true;
  const fc = log.first_chunk_performance_tokens;
  if (fc == null || fc < 1 || fc > defaults.MaxExactFirstChunkTokens) return true;
  if (log.is_official_passthrough && Boolean(log.tool_call_name?.trim())) return true;
  return false;
}

/**
 * 端到端有效速率：上游总生成 Token（output + reasoning）÷ 请求总耗时。
 * 显式标记 usage_complete=false 的残缺/估算记录不参与计算。
 */
export function activityThroughputTps(log: {
  output_tokens?: number | null;
  reasoning_tokens?: number | null;
  duration_ms?: number | null;
  extra_metadata_json?: string | null;
}, extra?: ActivityMetadata): number | null {
  const duration = log.duration_ms;
  if (duration == null || !Number.isFinite(duration) || duration <= 0) return null;
  const metadata = extra === undefined ? parseActivityExtraMetadata(log.extra_metadata_json) : extra;
  if (metadata?.usage_complete === false) return null;
  const out = log.output_tokens != null && log.output_tokens > 0 ? log.output_tokens : 0;
  const reas = log.reasoning_tokens != null && log.reasoning_tokens > 0 ? log.reasoning_tokens : 0;
  const totalGenerated = out + reas;
  if (totalGenerated <= 0) return null;
  const tps = (totalGenerated * 1000) / duration;
  return Number.isFinite(tps) && tps > 0 ? tps : null;
}

/** 标准数学中位数（P50），与后端 store.MedianSortedFloat64 一致。 */
export function medianOfNumbers(values: readonly number[]): number | null {
  return medianOfSortedNumbers([...values].sort((a, b) => a - b));
}

export function medianOfSortedNumbers(sorted: readonly number[]): number | null {
  if (sorted.length === 0) return null;
  const mid = Math.floor(sorted.length / 2);
  return sorted.length % 2 === 1 ? sorted[mid] : (sorted[mid - 1] + sorted[mid]) / 2;
}

/** 在精确桶与估算桶之间选出样本数占优的主展示 P50（同样本数时精确优先）。 */
export function pickPrimarySplitP50Tps(
  exactP50?: number | null,
  exactSamples = 0,
  estimatedP50?: number | null,
  estimatedSamples = 0,
): { value: number; isEstimated: boolean; sampleCount: number } | null {
  const hasExact = exactSamples > 0 && exactP50 != null && Number.isFinite(exactP50) && exactP50 > 0;
  const hasEst =
    estimatedSamples > 0 && estimatedP50 != null && Number.isFinite(estimatedP50) && estimatedP50 > 0;
  if (hasExact && (!hasEst || exactSamples >= estimatedSamples)) {
    return { value: exactP50!, isEstimated: false, sampleCount: exactSamples };
  }
  if (hasEst) {
    return { value: estimatedP50!, isEstimated: true, sampleCount: estimatedSamples };
  }
  return null;
}

function selectionReasonKey(raw: string): I18nKey {
  switch (raw.trim()) {
    case 'Selected by earliest weekly reset priority':
      return 'activitySelectionWeeklyReset';
    case 'Reused sticky session binding':
    case 'Reused existing sticky session binding':
    case 'Auxiliary task reused existing sticky session binding':
    case 'Auxiliary task reused session binding from another family':
      return 'activitySelectionSticky';
    case 'Bound new sticky session to account':
      return 'activitySelectionBind';
    case 'Selected primary host account':
      return 'activitySelectionHost';
    case 'Relay disabled or single account':
      return 'activitySelectionDirect';
    case 'Relay disabled; keep host account':
      return 'activitySelectionDisabled';
    case 'Primary unavailable; failover relayed to optimal backup account':
      // Selecting a backup proves neither quota exhaustion nor a particular failure cause.
      return 'activitySelectionFailover';
    case 'Keep current relay serving account':
    case 'Keep current relay serving account after failure':
      return 'activitySelectionContinueBackup';
    case 'Failover relayed to next optimal backup account':
      return 'activitySelectionRetryBackup';
    case 'Restored primary host account after failure':
      return 'activitySelectionRestored';
    case 'Auxiliary task selected without occupying a new session binding':
      return 'activitySelectionAuxiliary';
    case 'Fallback to first eligible candidate':
      return 'activitySelectionEligible';
    case 'Last-gasp fallback while all accounts are cooling down or circuit-open':
    case 'Last-gasp fallback to host account with remaining 5h quota':
    case 'Last-gasp fallback to backup with largest remaining 5h quota':
      return 'activitySelectionFallback';
  }
  if (raw.startsWith('Inherited parent sticky session binding: ')) {
    return 'activitySelectionParent';
  }
  if (/^Selected by SWRR \(weight=\d+\)$/.test(raw)) {
    return 'activitySelectionRoundRobin';
  }
  if (/^Selected by SWRR after failure \(weight=\d+\)$/.test(raw)) {
    return 'activitySelectionRoundRobinRetry';
  }
  return 'activitySelectionServing';
}

export function selectionReason(raw: string, target: string, language?: string): string {
  return translateMessage(language, selectionReasonKey(raw), { target });
}
