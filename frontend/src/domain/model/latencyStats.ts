import { isInternalModelIdentifier, readableModelName } from './modelDisplayName';
import { stripDisplayLevelSuffix } from '../topology/modelIdentity';
import type { ModelLatencyStat } from './types';
import type { ModelLatencyOverview } from '../../types/ipc';
import {
  activityGenerationTps,
  isActivitySpeedEstimated,
  medianOfNumbers,
  medianOfSortedNumbers,
  pickPrimarySplitP50Tps,
} from '../activity/activityPresentation';

export type { ModelLatencyStat };
export * from './latencyPresentation';

/**
 * 模型耗时统计计算。
 *
 * 全部指标均由真实活动日志推导，不做任何估算或填充。
 */

/** 活动日志的最小消费契约（只取本模块需要的字段）。 */
export interface LatencyLogLike {
  status_code: number;
  path?: string | null;
  compression_state?: string | null;
  extra_metadata_json?: string | null;
  first_token_ms?: number | null;
  duration_ms: number;
  tokens_per_second?: number | null;
  speed_metrics_version?: number | null;
  speed_unmeasurable_reason?: string | null;
  generation_duration_ms?: number | null;
  performance_output_tokens?: number | null;
  first_chunk_performance_tokens?: number | null;
  reasoning_tokens?: number | null;
  is_official_passthrough?: boolean | null;
  tool_call_name?: string | null;
  max_chunk_gap_ms?: number | null;
  stall_count: number;
  model_id?: string | null;
  model_identity_json?: string | null;
  error_message?: string | null;
}

/** 模型身份解析结果。 */
interface ResolvedModelIdentity {
  primaryModelId: string;
  displayName?: string | null;
}

/** 解析 `model_identity_json`。 */
function resolveModelIdentity(log: LatencyLogLike): ResolvedModelIdentity | null {
  const raw = log.model_identity_json;
  if (raw && raw.trim() !== '') {
    try {
      const parsed = JSON.parse(raw) as Record<string, unknown>;
      const ids = [parsed.primaryModelId, parsed.primary_model_id, parsed.canonicalModelId, parsed.canonical_model_id,
        parsed.upstreamModelId, parsed.upstream_model_id, parsed.catalogModelId, parsed.catalog_model_id,
        parsed.providerModelId, parsed.provider_model_id, parsed.requestedModelId, parsed.requested_model_id,
        parsed.runtimeModelId, parsed.runtime_model_id, log.model_id].map(pickString);
      const primary = ids.find((id) => id && !isInternalModelIdentifier(id)) || ids.find(Boolean);
      if (primary) {
        const base = [parsed.displayName, parsed.display_name].map(pickString).find((v) => v && !isInternalModelIdentifier(v));
        const detail = pickString(parsed.detailedDisplayName) || pickString(parsed.detailed_display_name);
        const label = base || detail || '';
        const displayName = !base || parsed.reasoning_profile || parsed.reasoningProfile ? stripDisplayLevelSuffix(label) : label;
        return { primaryModelId: primary.trim(), displayName: readableModelName('', displayName, null) || null };
      }
    } catch {
      // 身份 JSON 损坏时回落到 model_id
    }
  }

  const fallback = log.model_id?.trim();
  if (fallback) return { primaryModelId: fallback, displayName: null };
  return null;
}

// 汇总与分组使用相同的模型范围。损坏或空的身份 JSON 本身不能证明模型可识别。
function hasLatencyIdentity(log: LatencyLogLike): boolean {
  return Boolean(log.model_id?.trim()) || resolveModelIdentity(log) !== null;
}

function pickString(value: unknown): string | null {
  return typeof value === 'string' && value.trim() !== '' ? value : null;
}

/** 成功请求（2xx / 3xx），排除 Studio 自身的辅助任务。 */
function isSuccess(log: LatencyLogLike): boolean {
  if (!(log.status_code >= 200 && log.status_code < 400)) return false;
  const state = log.compression_state?.trim().toLowerCase();
  if (state === 'prompt_optimize' || state === 'prompt_prediction') return false;
  return state !== 'title_generation' ||
    (log.path?.trim().toLowerCase() !== '/studio/session-title' && !log.extra_metadata_json?.includes('"studio_session_title"'));
}

/** 首字样本允许 0ms，完成耗时必须为正。 */
function hasFirstToken(value: number | null | undefined): value is number {
  return typeof value === 'number' && value >= 0;
}

function mean(values: number[]): number | null {
  return values.length ? values.reduce((sum, value) => sum + value, 0) / values.length : null;
}

function percentileFromSorted(sorted: number[], percentile: number): number {
  if (!sorted.length) return 0;
  const index = Math.min(Math.max(Math.ceil((percentile / 100) * sorted.length) - 1, 0), sorted.length - 1);
  return sorted[index];
}

function calculatePercentile(values: number[], percentile: number): number {
  return percentileFromSorted(values.sort((a, b) => a - b), percentile);
}

// 仅排序函数内收集的临时数组。均值按原始样本顺序累加，P50 和 P95 共用一次排序。
function timingStats(samples: number[]) {
  const average = Math.trunc(mean(samples) ?? 0);
  samples.sort((a, b) => a - b);
  return {
    average,
    min: samples[0] ?? 0,
    max: samples[samples.length - 1] ?? 0,
    p50: percentileFromSorted(samples, 50),
    p95: percentileFromSorted(samples, 95),
  };
}

/** 只排序函数内收集的样本，不改调用方的日志或统计顺序。 */
function sortedTps(samples: number[]) {
  const average = mean(samples);
  samples.sort((a, b) => a - b);
  return { average, min: samples[0] ?? null, max: samples[samples.length - 1] ?? null, p50: medianOfSortedNumbers(samples) };
}

export function calculateModelLatencyStats(logs: LatencyLogLike[]): ModelLatencyStat[] {
  const grouped = new Map<string, { identity: ResolvedModelIdentity; logs: LatencyLogLike[] }>();

  logs.forEach((log) => {
    const identity = resolveModelIdentity(log);
    if (!identity) return;
    const bucket = grouped.get(identity.primaryModelId);
    if (bucket) {
      bucket.logs.push(log);
      if (!bucket.identity.displayName && identity.displayName) bucket.identity.displayName = identity.displayName;
    } else {
      grouped.set(identity.primaryModelId, { identity, logs: [log] });
    }
  });

  const stats: ModelLatencyStat[] = [];

  grouped.forEach(({ identity, logs: modelLogs }, modelId) => {
    const tpsList: number[] = [];
    const exact: number[] = [];
    const estimated: number[] = [];
    const firstTokenList: number[] = [];
    const durationList: number[] = [];
    const gapList: number[] = [];
    let totalStallCount = 0;
    for (const log of modelLogs) {
      if (!isSuccess(log)) continue;
      const value = activityGenerationTps(log);
      if (value !== null) {
        tpsList.push(value);
        (isActivitySpeedEstimated(log) ? estimated : exact).push(value);
      }
      if (hasFirstToken(log.first_token_ms)) firstTokenList.push(log.first_token_ms);
      if (log.duration_ms > 0) durationList.push(log.duration_ms);
      if (typeof log.max_chunk_gap_ms === 'number' && log.max_chunk_gap_ms > 0) gapList.push(log.max_chunk_gap_ms);
      totalStallCount += log.stall_count ?? 0;
    }
    const first = timingStats(firstTokenList);
    const duration = timingStats(durationList);
    const tps = sortedTps(tpsList);

    stats.push({
      modelId,
      displayName: identity.displayName ?? null,
      sampleCount: firstTokenList.length,
      averageFirstTokenMs: first.average,
      minFirstTokenMs: first.min,
      maxFirstTokenMs: first.max,
      p50FirstTokenMs: first.p50,
      p95FirstTokenMs: first.p95,
      averageDurationMs: duration.average,
      minDurationMs: duration.min,
      maxDurationMs: duration.max,
      p50DurationMs: duration.p50,
      p95DurationMs: duration.p95,
      averageTps: tps.average,
      minTps: tps.min,
      maxTps: tps.max,
      p50Tps: tps.p50,
      throughputSampleCount: tpsList.length,
      exactP50Tps: medianOfNumbers(exact),
      exactSampleCount: exact.length,
      estimatedP50Tps: medianOfNumbers(estimated),
      estimatedSampleCount: estimated.length,
      p95MaxChunkGapMs: calculatePercentile(gapList, 95),
      totalStallCount,
      completedCount: durationList.length,
      totalRequests: modelLogs.length,
    });
  });

  return stats.sort((a, b) => {
    const aHasData = a.sampleCount > 0 || a.completedCount > 0;
    const bHasData = b.sampleCount > 0 || b.completedCount > 0;
    if (aHasData !== bHasData) return aHasData ? -1 : 1;
    if (a.totalRequests !== b.totalRequests) return b.totalRequests - a.totalRequests;
    const aMetric = a.sampleCount > 0 ? a.averageFirstTokenMs : a.averageDurationMs;
    const bMetric = b.sampleCount > 0 ? b.averageFirstTokenMs : b.averageDurationMs;
    return aMetric - bMetric;
  });
}

/** 汇总指标。 */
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
export type LatencyAggregates = Omit<OverallSummary, 'validStats'>;

/** 优先使用后端聚合；没有快照时回退到本地日志。 */
export function summarizeModelLatencyStats(overview: ModelLatencyOverview | null, logs?: LatencyLogLike[]): OverallSummary {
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

    // 按原始样本汇总，避免对已取整的各模型均值再次求平均。
    let ttft = 0, ttftCount = 0, tps = 0, tpsCount = 0, duration = 0;
    for (const log of logs) {
      if (!isSuccess(log) || !hasLatencyIdentity(log)) continue;
      if (hasFirstToken(log.first_token_ms)) {
        ttft += log.first_token_ms;
        ttftCount++;
      }
      const value = activityGenerationTps(log);
      if (value !== null) {
        tps += value;
        tpsCount++;
      }
      if (log.duration_ms > 0) duration += log.duration_ms;
    }
    const overallAvgTtft = ttftCount ? Math.trunc(ttft / ttftCount) : null;
    const overallAvgTps = tpsCount ? tps / tpsCount : null;
    const overallAvgDuration = totalCompleted ? Math.trunc(duration / totalCompleted) : 0;

    return {
      validStats: valid,
      totalCompletedRequests: totalCompleted,
      activeModelCount: valid.length,
      overallAvgTtft,
      overallAvgTps,
      overallAvgDuration,
      ...maxLatencyAverages(valid, 100),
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
}

function maxLatencyAverages(stats: ModelLatencyStat[], tpsFloor: number) {
  let maxAvgTtft = 1, maxAvgTps = tpsFloor, maxAvgDuration = 1;
  for (const stat of stats) {
    maxAvgTtft = Math.max(maxAvgTtft, stat.averageFirstTokenMs);
    maxAvgTps = Math.max(maxAvgTps, stat.averageTps ?? 0);
    maxAvgDuration = Math.max(maxAvgDuration, stat.averageDurationMs);
  }
  return { maxAvgTtft, maxAvgTps, maxAvgDuration };
}

/** 按各模型的有效样本数加权现有模型均值。 */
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
export function aggregateModelLatencyStats(stats: ModelLatencyStat[]): LatencyAggregates {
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
    ...maxLatencyAverages(stats, 1),
  };
}

export interface SplitTpsOverview {
  exactP50: number | null;
  exactSamples: number;
  estimatedP50: number | null;
  estimatedSamples: number;
  primary: { value: number; isEstimated: boolean; sampleCount: number } | null;
}

/** 汇总当前可见模型范围的精确样本 P50 与估算样本 P50（严格分桶不混算）。 */
export function resolveSplitTpsSummary(
  overview: ModelLatencyOverview | null,
  visibleStats: ModelLatencyStat[],
  isFiltered: boolean,
  logs?: LatencyLogLike[],
): SplitTpsOverview {
  if (!isFiltered && overview) {
    const exactSamples = overview.overallExactTpsSamples ?? 0;
    const exactP50 = exactSamples > 0 && overview.overallExactP50Tps ? overview.overallExactP50Tps : null;
    const estimatedSamples = overview.overallEstimatedTpsSamples ?? 0;
    const estimatedP50 =
      estimatedSamples > 0 && overview.overallEstimatedP50Tps ? overview.overallEstimatedP50Tps : null;
    if (exactSamples > 0 || estimatedSamples > 0) {
      return {
        exactP50,
        exactSamples,
        estimatedP50,
        estimatedSamples,
        primary: pickPrimarySplitP50Tps(exactP50, exactSamples, estimatedP50, estimatedSamples),
      };
    }
  }

  if (!isFiltered && !overview && logs && logs.length > 0) {
    const exact: number[] = [], estimated: number[] = [];
    for (const log of logs) {
      const tps = activityGenerationTps(log);
      if (tps === null || !isSuccess(log) || !hasLatencyIdentity(log)) continue;
      (isActivitySpeedEstimated(log) ? estimated : exact).push(tps);
    }
    const exactP50 = medianOfNumbers(exact);
    const estimatedP50 = medianOfNumbers(estimated);
    return {
      exactP50,
      exactSamples: exact.length,
      estimatedP50,
      estimatedSamples: estimated.length,
      primary: pickPrimarySplitP50Tps(exactP50, exact.length, estimatedP50, estimated.length),
    };
  }

  let exactSamples = 0;
  let estimatedSamples = 0;
  const exactMedians: number[] = [];
  const estMedians: number[] = [];
  for (const stat of visibleStats) {
    const exN = stat.exactSampleCount ?? 0;
    if (exN > 0 && stat.exactP50Tps != null && stat.exactP50Tps > 0) {
      exactSamples += exN;
      exactMedians.push(stat.exactP50Tps);
    }
    const esN = stat.estimatedSampleCount ?? 0;
    if (esN > 0 && stat.estimatedP50Tps != null && stat.estimatedP50Tps > 0) {
      estimatedSamples += esN;
      estMedians.push(stat.estimatedP50Tps);
    }
  }
  const exactP50 = medianOfNumbers(exactMedians);
  const estimatedP50 = medianOfNumbers(estMedians);
  if (exactSamples > 0 || estimatedSamples > 0) {
    return {
      exactP50,
      exactSamples,
      estimatedP50,
      estimatedSamples,
      primary: pickPrimarySplitP50Tps(exactP50, exactSamples, estimatedP50, estimatedSamples),
    };
  }

  const fallbackMedians = visibleStats
    .map((s) => s.p50Tps ?? s.averageTps)
    .filter((v): v is number => v != null && Number.isFinite(v) && v > 0);
  const fallbackSamples = visibleStats.reduce((sum, s) => sum + (s.throughputSampleCount ?? 0), 0);
  const fallbackP50 = medianOfNumbers(fallbackMedians);
  return {
    exactP50: fallbackP50,
    exactSamples: fallbackP50 != null ? fallbackSamples : 0,
    estimatedP50: null,
    estimatedSamples: 0,
    primary:
      fallbackP50 != null && fallbackSamples > 0
        ? { value: fallbackP50, isEstimated: false, sampleCount: fallbackSamples }
        : null,
  };
}
