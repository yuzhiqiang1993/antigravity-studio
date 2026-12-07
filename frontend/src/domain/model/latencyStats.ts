import { isInternalModelIdentifier, readableModelName } from './modelDisplayName';
import { stripDisplayLevelSuffix } from '../topology/overviewQuotaAggregator';
import type { ModelLatencyStat } from './types';
import type { ModelLatencyOverview } from '../../types/ipc';
import {
  isActivitySpeedEstimated,
  medianOfNumbers,
  pickPrimarySplitP50Tps,
} from '../activity/activityPresentation';


export type { ModelLatencyStat };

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
export interface ResolvedModelIdentity {
  primaryModelId: string;
  displayName?: string | null;
}

/** 解析 `model_identity_json`。 */
export function resolveModelIdentity(log: LatencyLogLike): ResolvedModelIdentity | null {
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

function pickString(value: unknown): string | null {
  return typeof value === 'string' && value.trim() !== '' ? value : null;
}

/** 是否为进行中的请求（未落状态码）。 */
function isPending(log: LatencyLogLike): boolean {
  return !log.status_code || log.status_code <= 0;
}

function isStudioSessionTitle(log: LatencyLogLike): boolean {
  if (log.compression_state?.trim().toLowerCase() !== 'title_generation') return false;
  if (log.path?.trim().toLowerCase() === '/studio/session-title') return true;
  return Boolean(log.extra_metadata_json?.includes('"studio_session_title"'));
}

/** 成功请求（2xx / 3xx）；Studio 辅助调用（提示词优化、会话标题生成）不参与主对话耗时与速率统计。 */
function isSuccess(log: LatencyLogLike): boolean {
  return !isPending(log) && log.status_code >= 200 && log.status_code < 400 &&
    log.compression_state?.trim().toLowerCase() !== 'prompt_optimize' &&
    !isStudioSessionTitle(log);
}

/** 首字样本：仅统计已完成的成功请求；0ms 是有效样本。 */
export function firstTokenSamples(logs: LatencyLogLike[]): number[] {
  return logs
    .filter((log) => isSuccess(log))
    .map((log) => log.first_token_ms)
    .filter((value): value is number => typeof value === 'number' && value >= 0);
}

/** 生成速率样本：仅取 Version 5 且无不可测原因的有效值。 */
export function throughputSamples(logs: LatencyLogLike[]): number[] {
  return logs
    .filter((log) => isSuccess(log))
    .filter((log) => log.speed_metrics_version === 5 && !log.speed_unmeasurable_reason)
    .map((log) => log.tokens_per_second)
    .filter((value): value is number => typeof value === 'number' && value > 0);
}

/** 平均生成速率：逐条已校验样本的算术平均。 */
export function averageGenerationTokensPerSecond(logs: LatencyLogLike[]): number | null {
  const samples = throughputSamples(logs);
  if (samples.length === 0) return null;
  return samples.reduce((sum, value) => sum + value, 0) / samples.length;
}

/** 整数百分位。 */
export function calculatePercentile(values: number[], percentile: number): number {
  if (values.length === 0) return 0;
  const sorted = [...values].sort((a, b) => a - b);
  const index = Math.min(
    Math.max(Math.ceil((percentile / 100) * sorted.length) - 1, 0),
    sorted.length - 1,
  );
  return sorted[index];
}

/** 浮点中位数（P50）。 */
function calculateDoubleMedian(values: number[]): number | null {
  return medianOfNumbers(values);
}

function splitThroughputSamples(logs: LatencyLogLike[]): { exact: number[]; estimated: number[] } {
  const exact: number[] = [];
  const estimated: number[] = [];
  for (const log of logs) {
    if (!isSuccess(log)) continue;
    if (log.speed_metrics_version !== 5 || log.speed_unmeasurable_reason) continue;
    const tps = log.tokens_per_second;
    if (typeof tps !== 'number' || !Number.isFinite(tps) || tps <= 0) continue;
    if (isActivitySpeedEstimated(log)) {
      estimated.push(tps);
    } else {
      exact.push(tps);
    }
  }
  return { exact, estimated };
}

/**
 * 计算全量模型耗时统计。
 *
 * 排序：有样本者优先 → 请求总数降序 → 首字均值 / 总耗时均值升序。
 */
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
    const successfulLogs = modelLogs.filter((log) => isSuccess(log));
    const firstTokenList = firstTokenSamples(modelLogs);

    const averageFirstTokenMs = firstTokenList.length > 0 ? average(firstTokenList) : 0;
    const minFirstTokenMs = firstTokenList.length > 0 ? Math.min(...firstTokenList) : 0;
    const maxFirstTokenMs = firstTokenList.length > 0 ? Math.max(...firstTokenList) : 0;

    const completedLogs = successfulLogs.filter((log) => log.duration_ms > 0);
    const durationList = completedLogs.map((log) => log.duration_ms);

    const tpsList = throughputSamples(successfulLogs);
    const { exact: exactTpsList, estimated: estTpsList } = splitThroughputSamples(successfulLogs);
    const gapList = successfulLogs
      .map((log) => log.max_chunk_gap_ms)
      .filter((value): value is number => typeof value === 'number' && value > 0);

    stats.push({
      modelId,
      displayName: identity.displayName ?? null,
      sampleCount: firstTokenList.length,
      averageFirstTokenMs,
      minFirstTokenMs,
      maxFirstTokenMs,
      p50FirstTokenMs: calculatePercentile(firstTokenList, 50),
      p95FirstTokenMs: calculatePercentile(firstTokenList, 95),
      averageDurationMs: durationList.length > 0 ? average(durationList) : 0,
      minDurationMs: durationList.length > 0 ? Math.min(...durationList) : 0,
      maxDurationMs: durationList.length > 0 ? Math.max(...durationList) : 0,
      p50DurationMs: calculatePercentile(durationList, 50),
      p95DurationMs: calculatePercentile(durationList, 95),
      averageTps: averageGenerationTokensPerSecond(successfulLogs),
      minTps: tpsList.length > 0 ? Math.min(...tpsList) : null,
      maxTps: tpsList.length > 0 ? Math.max(...tpsList) : null,
      p50Tps: calculateDoubleMedian(tpsList),
      throughputSampleCount: tpsList.length,
      exactP50Tps: calculateDoubleMedian(exactTpsList),
      exactSampleCount: exactTpsList.length,
      estimatedP50Tps: calculateDoubleMedian(estTpsList),
      estimatedSampleCount: estTpsList.length,
      p95MaxChunkGapMs: calculatePercentile(gapList, 95),
      totalStallCount: successfulLogs.reduce((sum, log) => sum + (log.stall_count ?? 0), 0),
      completedCount: completedLogs.length,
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

function average(values: number[]): number {
  return Math.trunc(values.reduce((sum, value) => sum + value, 0) / values.length);
}

/** 汇总指标。 */
export interface OverallSummary {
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

    const modelLatencyLogs = logs.filter((log) => {
      const identity = log.model_identity_json;
      if (identity && identity.trim() !== '') return true;
      return Boolean(log.model_id && log.model_id.trim() !== '');
    });

    const ttftSamples = firstTokenSamples(modelLatencyLogs);
    const overallAvgTtft =
      ttftSamples.length > 0 ? Math.trunc(ttftSamples.reduce((a, b) => a + b, 0) / ttftSamples.length) : null;

    const successfulLogs = modelLatencyLogs.filter(isSuccess);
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
    maxAvgTtft: Math.max(1, ...stats.map((stat) => stat.averageFirstTokenMs)),
    maxAvgTps: Math.max(1, ...stats.map((stat) => stat.averageTps ?? 0)),
    maxAvgDuration: Math.max(1, ...stats.map((stat) => stat.averageDurationMs)),
  };
}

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
      return 'var(--studio-text-success, #064E3B)';
    case 'MODERATE':
      return 'var(--studio-text-warning, #78350F)';
    case 'SLOW':
      return 'var(--studio-text-error, #7F1D1D)';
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
    const { exact, estimated } = splitThroughputSamples(
      logs.filter((l) => Boolean(l.model_identity_json?.trim() || l.model_id?.trim())),
    );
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

/** 格式化速率。 */
export function formatLatencyTps(tps?: number | null, isEstimated = false): string {
  if (tps === undefined || tps === null || tps <= 0) return '—';
  const rounded = Math.round(tps * 10) / 10;
  return `${isEstimated ? '≈' : ''}${rounded} t/s`;
}

/** 清洗模型 id。 */
export function cleanModelId(modelId: string): string {
  return modelId
    .replace(/^p_[0-9a-zA-Z]+-/, '')
    .replace(/^upstream-[0-9a-fA-F-]+-?/, '')
    .trim() || modelId;
}
