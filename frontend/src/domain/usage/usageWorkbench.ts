/**
 * 用量工作台纯领域计算模块（零 React/DOM 依赖，便于复用与单测）。
 *
 * 负责：
 * - 五维 Token 构成与单维透视取值；
 * - 趋势柱图连续空窗折叠（严格按 tokens===0 && calls===0 判空）；
 * - 模型明细多维排序与同标尺相对占比计算；
 * - 客户端来源 4 端稳定槽位合并与双币种严谨格式化。
 */

import type {
  DailyUsageBucket,
  UsageModelBucket,
  UsageProjectBucket,
  UsageSessionBucket,
  UsageSourceBucket,
  UsageStats,
} from '../../types/ipc';
import {
  formatCnyAmount,
  formatCount,
  formatUsdAmount,
  modelCostCoverage,
  usageCostCoverage,
} from './usageNumberFormatter';

export type UsageCurrency = 'cny' | 'usd';
export type UsageTrendMetric = 'cost' | 'tokens' | 'calls';
export type UsageModelSortKey = 'cost' | 'tokens' | 'calls';
export type UsageLedgerDimension = 'model' | 'project' | 'session';
export type UsageTokenDimension =
  | 'input'
  | 'cacheRead'
  | 'cacheWrite'
  | 'output'
  | 'reasoning'
  | 'unattributed';

export interface TokenDimensionEntry {
  key: UsageTokenDimension;
  tokens: number;
  ratio: number;
}

export function resolveDisplayCurrency(
  preference: UsageCurrency | null,
  isEnglish: boolean,
): UsageCurrency {
  if (preference === 'cny' || preference === 'usd') return preference;
  return isEnglish ? 'usd' : 'cny';
}

/** 判断给定币种金额是否达到最小可见阈值（人民币 >= ¥0.01，避免展示 `-¥0`）。 */
export function hasVisibleCurrencyAmount(amount: number, currency: UsageCurrency): boolean {
  if (!Number.isFinite(amount) || amount <= 0) return false;
  return currency === 'cny' ? amount >= 0.01 : amount > 0;
}

export function formatCurrencyAmount(amount: number, currency: UsageCurrency): string {
  const safe = Number.isFinite(amount) ? Math.max(0, amount) : 0;
  if (currency === 'cny') {
    return `¥${formatCnyAmount(safe)}`;
  }
  return `$${formatUsdAmount(safe)}`;
}

export function formatMoney(usd: number, currency: UsageCurrency, cnyRate: number): string {
  const safeUsd = Number.isFinite(usd) ? Math.max(0, usd) : 0;
  return formatCurrencyAmount(currency === 'cny' ? safeUsd * cnyRate : safeUsd, currency);
}

export function formatCostPair(
  usd: number,
  currency: UsageCurrency,
  cnyRate: number,
  incomplete: boolean,
): { primary: string; secondary: string } {
  const prefix = incomplete ? '≈' : '';
  const primaryMoney = formatMoney(usd, currency, cnyRate);
  const secondaryCurrency: UsageCurrency = currency === 'cny' ? 'usd' : 'cny';
  const secondaryMoney = formatMoney(usd, secondaryCurrency, cnyRate);
  return {
    primary: `${prefix}${primaryMoney}`,
    secondary: `≈${secondaryMoney}`,
  };
}

/** 百分比展示：非零但不足 0.1% 时展示 `<0.1%`，避免与真实数值自相矛盾。 */
export function formatSharePercent(ratio: number, rawValue: number): string {
  if (rawValue <= 0 || ratio <= 0) return '0%';
  const pct = ratio * 100;
  if (pct < 0.1) return '<0.1%';
  return `${pct.toFixed(1)}%`;
}

export function extractStatsDimensions(stats: UsageStats): TokenDimensionEntry[] {
  const raw: { key: UsageTokenDimension; tokens: number }[] = [
    { key: 'input', tokens: Math.max(0, stats.total_input ?? 0) },
    { key: 'cacheRead', tokens: Math.max(0, stats.total_cache_read ?? 0) },
    { key: 'cacheWrite', tokens: Math.max(0, stats.total_cache_write ?? 0) },
    { key: 'output', tokens: Math.max(0, stats.total_output ?? 0) },
    { key: 'reasoning', tokens: Math.max(0, stats.total_reasoning ?? 0) },
    { key: 'unattributed', tokens: Math.max(0, stats.total_unattributed ?? 0) },
  ];
  const denom = Math.max(
    stats.total_tokens ?? 0,
    raw.reduce((sum, item) => sum + item.tokens, 0),
  );
  return raw.map((item) => ({
    ...item,
    ratio: denom > 0 ? item.tokens / denom : 0,
  }));
}

export interface TokenBreakdownLike {
  total_tokens?: number;
  input?: number;
  output?: number;
  cache_read?: number;
  cache_write?: number;
  reasoning?: number;
  unattributed?: number;
}

export function extractBucketDimensions(bucket: TokenBreakdownLike): TokenDimensionEntry[] {
  const raw: { key: UsageTokenDimension; tokens: number }[] = [
    { key: 'input', tokens: Math.max(0, bucket.input ?? 0) },
    { key: 'cacheRead', tokens: Math.max(0, bucket.cache_read ?? 0) },
    { key: 'cacheWrite', tokens: Math.max(0, bucket.cache_write ?? 0) },
    { key: 'output', tokens: Math.max(0, bucket.output ?? 0) },
    { key: 'reasoning', tokens: Math.max(0, bucket.reasoning ?? 0) },
    { key: 'unattributed', tokens: Math.max(0, bucket.unattributed ?? 0) },
  ];
  const denom = Math.max(
    bucket.total_tokens ?? 0,
    raw.reduce((sum, item) => sum + item.tokens, 0),
  );
  return raw.map((item) => ({
    ...item,
    ratio: denom > 0 ? item.tokens / denom : 0,
  }));
}

export function extractModelDimensions(bucket: UsageModelBucket): TokenDimensionEntry[] {
  return extractBucketDimensions(bucket);
}

export function bucketDimensionTokens(
  bucket: DailyUsageBucket,
  dim: UsageTokenDimension,
): number {
  switch (dim) {
    case 'input':
      return Math.max(0, bucket.input_tokens ?? 0);
    case 'cacheRead':
      return Math.max(0, bucket.cache_tokens ?? 0);
    case 'cacheWrite':
      return Math.max(0, bucket.cache_write_tokens ?? 0);
    case 'output':
      return Math.max(0, bucket.output_tokens ?? 0);
    case 'reasoning':
      return Math.max(0, bucket.reasoning_tokens ?? 0);
    case 'unattributed':
      return Math.max(0, bucket.unattributed_tokens ?? 0);
  }
}

export function computeModelCacheInputShare(bucket: UsageModelBucket): {
  ratio: number;
  approximate: boolean;
} | null {
  const cacheRead = Math.max(0, bucket.cache_read ?? 0);
  if (cacheRead <= 0) return null;
  const promptTotal = Math.max(0, bucket.input ?? 0) + Math.max(0, bucket.cache_write ?? 0) + cacheRead;
  if (promptTotal <= 0) return null;
  return {
    ratio: Math.min(1, cacheRead / promptTotal),
    approximate: true,
  };
}

export function sortModelBuckets(
  buckets: readonly UsageModelBucket[],
  sortBy: UsageModelSortKey,
): UsageModelBucket[] {
  const active = buckets.filter((b) => (b.total_tokens ?? 0) > 0 || (b.calls ?? 0) > 0);
  return [...active].sort((a, b) => {
    if (sortBy === 'cost') {
      const aCov = modelCostCoverage(a);
      const bCov = modelCostCoverage(b);
      if (aCov.pricingMatched !== bCov.pricingMatched) {
        return aCov.pricingMatched ? -1 : 1;
      }
      const diff = (b.cost_usd ?? 0) - (a.cost_usd ?? 0);
      if (Math.abs(diff) > 1e-9) return diff;
      return (b.total_tokens ?? 0) - (a.total_tokens ?? 0);
    }
    if (sortBy === 'calls') {
      const diff = (b.calls ?? 0) - (a.calls ?? 0);
      if (diff !== 0) return diff;
      return (b.total_tokens ?? 0) - (a.total_tokens ?? 0);
    }
    const diff = (b.total_tokens ?? 0) - (a.total_tokens ?? 0);
    if (diff !== 0) return diff;
    return (b.calls ?? 0) - (a.calls ?? 0);
  });
}

export function modelSortMetricValue(
  bucket: UsageModelBucket,
  sortBy: UsageModelSortKey,
): number {
  if (sortBy === 'cost') return Math.max(0, bucket.cost_usd ?? 0);
  if (sortBy === 'calls') return Math.max(0, bucket.calls ?? 0);
  return Math.max(0, bucket.total_tokens ?? 0);
}

export function computeSavingsShare(stats: UsageStats): number | null {
  const { pricingMatched } = usageCostCoverage(stats);
  const savings = Math.max(0, stats.estimated_savings_usd ?? 0);
  if (!pricingMatched || savings <= 0) return null;
  const cost = Math.max(0, stats.estimated_cost_usd ?? 0);
  const baseline = cost + savings;
  if (baseline <= 0) return null;
  return Math.min(0.999, savings / baseline);
}

export type TrendSlot =
  | {
      kind: 'bucket';
      key: string;
      index: number;
      bucket: DailyUsageBucket;
    }
  | {
      kind: 'idle_gap';
      key: string;
      startIndex: number;
      endIndex: number;
      count: number;
      startDate: string;
      endDate: string;
    };

const IDLE_COLLAPSE_MIN_RUN = 4;

function isBucketIdle(bucket: DailyUsageBucket): boolean {
  return (bucket.total_tokens ?? 0) <= 0 && (bucket.call_count ?? 0) <= 0;
}

export function hasCollapsibleIdleRun(buckets: readonly DailyUsageBucket[]): boolean {
  if (buckets.length < IDLE_COLLAPSE_MIN_RUN + 1) return false;
  let hasActive = false;
  let maxRun = 0;
  let curRun = 0;
  for (const b of buckets) {
    if (isBucketIdle(b)) {
      curRun += 1;
      if (curRun > maxRun) maxRun = curRun;
    } else {
      hasActive = true;
      curRun = 0;
    }
  }
  return hasActive && maxRun >= IDLE_COLLAPSE_MIN_RUN;
}

/**
 * 构建趋势图绘制槽位：仅依据 total_tokens === 0 && call_count === 0 判定空窗，
 * 绝不按 cost_usd === 0 折叠，保证未定价或免费调用的活跃时段完整保留。
 */
export function buildTrendSlots(
  buckets: readonly DailyUsageBucket[],
  collapseIdle: boolean,
): TrendSlot[] {
  if (!collapseIdle || !hasCollapsibleIdleRun(buckets)) {
    return buckets.map((bucket, index) => ({
      kind: 'bucket',
      key: `b-${index}-${bucket.date}`,
      index,
      bucket,
    }));
  }

  const slots: TrendSlot[] = [];
  let i = 0;
  while (i < buckets.length) {
    if (!isBucketIdle(buckets[i])) {
      slots.push({
        kind: 'bucket',
        key: `b-${i}-${buckets[i].date}`,
        index: i,
        bucket: buckets[i],
      });
      i += 1;
      continue;
    }

    let j = i;
    while (j < buckets.length && isBucketIdle(buckets[j])) {
      j += 1;
    }
    const runLen = j - i;
    if (runLen >= IDLE_COLLAPSE_MIN_RUN) {
      slots.push({
        kind: 'idle_gap',
        key: `gap-${i}-${j - 1}`,
        startIndex: i,
        endIndex: j - 1,
        count: runLen,
        startDate: buckets[i].date,
        endDate: buckets[j - 1].date,
      });
    } else {
      for (let k = i; k < j; k += 1) {
        slots.push({
          kind: 'bucket',
          key: `b-${k}-${buckets[k].date}`,
          index: k,
          bucket: buckets[k],
        });
      }
    }
    i = j;
  }
  return slots;
}

export const CANONICAL_SOURCE_IDS = ['ide', 'standalone', 'cli', 'vscode'] as const;
export type CanonicalSourceId = (typeof CANONICAL_SOURCE_IDS)[number];

export interface ResolvedSourceRow {
  id: string;
  totalTokens: number;
  calls: number;
  costUsd: number;
  shareRatio: number;
  selected: boolean;
  dimmed: boolean;
  hasReferenceData: boolean;
}

function normalizeSourceKey(raw: string): string {
  const lower = raw.trim().toLowerCase();
  if (lower === 'extension' || lower === 'vscode') return 'vscode';
  if (lower === 'app' || lower === 'standalone') return 'standalone';
  return lower;
}

export function resolveSourceBreakdownRows(params: {
  liveBuckets: readonly UsageSourceBucket[];
  referenceBuckets: readonly UsageSourceBucket[] | null;
  selectedSources: readonly string[];
  preferCost: boolean;
}): ResolvedSourceRow[] {
  const { liveBuckets, referenceBuckets, selectedSources, preferCost } = params;
  const activeFilterIds = selectedSources
    .filter((id) => id && id !== 'all')
    .map(normalizeSourceKey);
  const isFiltered = activeFilterIds.length > 0;
  const selectedSet = new Set(activeFilterIds);

  const liveMap = new Map<string, UsageSourceBucket>();
  for (const b of liveBuckets) {
    liveMap.set(normalizeSourceKey(b.id), b);
  }
  const refMap = new Map<string, UsageSourceBucket>();
  if (referenceBuckets) {
    for (const b of referenceBuckets) {
      refMap.set(normalizeSourceKey(b.id), b);
    }
  }

  // 仅展示四个官方适配客户端（Antigravity App / IDE / CLI / VS Code），忽略 studio 内部辅助或探测等杂项来源。
  const rawRows = CANONICAL_SOURCE_IDS.map((id) => {
    const live = liveMap.get(id);
    const ref = refMap.get(id);
    const chosen = live ?? (isFiltered ? ref : undefined);
    return {
      id,
      totalTokens: Math.max(0, chosen?.total_tokens ?? 0),
      calls: Math.max(0, chosen?.calls ?? 0),
      costUsd: Math.max(0, chosen?.cost_usd ?? 0),
      selected: isFiltered && selectedSet.has(id),
      dimmed: isFiltered && !selectedSet.has(id),
      hasReferenceData: Boolean(chosen),
    };
  });

  const denomCost = rawRows.reduce((s, r) => s + r.costUsd, 0);
  const denomTokens = rawRows.reduce((s, r) => s + r.totalTokens, 0);
  const denomCalls = rawRows.reduce((s, r) => s + r.calls, 0);
  const useCost = preferCost && denomCost > 0;

  return rawRows
    .map((r) => {
      const shareRatio = useCost
        ? r.costUsd / denomCost
        : denomTokens > 0
          ? r.totalTokens / denomTokens
          : denomCalls > 0
            ? r.calls / denomCalls
            : 0;
      return { ...r, shareRatio };
    })
    .sort((a, b) => {
      if (b.shareRatio !== a.shareRatio) return b.shareRatio - a.shareRatio;
      if (b.totalTokens !== a.totalTokens) return b.totalTokens - a.totalTokens;
      return b.calls - a.calls;
    });
}

export function formatAvgCurrencyAmount(amount: number, currency: UsageCurrency): string {
  const safe = Number.isFinite(amount) ? Math.max(0, amount) : 0;
  if (currency === 'cny') {
    if (safe < 0.01) return `¥${safe.toFixed(3)}`;
    if (safe < 1) return `¥${safe.toFixed(2)}`;
    return `¥${formatCnyAmount(safe)}`;
  }
  if (safe < 0.001) return `$${safe.toFixed(4)}`;
  if (safe < 0.1) return `$${safe.toFixed(3)}`;
  return `$${formatUsdAmount(safe)}`;
}

export function formatAvgCallCost(
  costUsd: number,
  calls: number,
  currency: UsageCurrency,
  cnyRate: number,
): string | null {
  if (calls <= 0 || costUsd <= 0) return null;
  const perCallUsd = costUsd / calls;
  const amount = currency === 'cny' ? perCallUsd * cnyRate : perCallUsd;
  return formatAvgCurrencyAmount(amount, currency);
}

export function formatCompactCount(count: number): string {
  return formatCount(Math.max(0, Math.round(count)));
}

export interface UsageEntityMetricLike {
  total_tokens?: number;
  calls?: number;
  cost_usd?: number;
  pricing_matched?: boolean;
  last_active_ms?: number;
}

export function usageEntityMetricValue(
  bucket: UsageEntityMetricLike,
  sortBy: UsageModelSortKey,
): number {
  if (sortBy === 'cost') return Math.max(0, bucket.cost_usd ?? 0);
  if (sortBy === 'calls') return Math.max(0, bucket.calls ?? 0);
  return Math.max(0, bucket.total_tokens ?? 0);
}

function compareUsageEntities(
  a: UsageEntityMetricLike,
  b: UsageEntityMetricLike,
  sortBy: UsageModelSortKey,
): number {
  if (sortBy === 'cost') {
    const aMatched = Boolean(a.pricing_matched);
    const bMatched = Boolean(b.pricing_matched);
    if (aMatched !== bMatched) return aMatched ? -1 : 1;
    const diff = (b.cost_usd ?? 0) - (a.cost_usd ?? 0);
    if (Math.abs(diff) > 1e-9) return diff;
    return (b.total_tokens ?? 0) - (a.total_tokens ?? 0);
  }
  if (sortBy === 'calls') {
    const diff = (b.calls ?? 0) - (a.calls ?? 0);
    if (diff !== 0) return diff;
    return (b.total_tokens ?? 0) - (a.total_tokens ?? 0);
  }
  const diff = (b.total_tokens ?? 0) - (a.total_tokens ?? 0);
  if (diff !== 0) return diff;
  return (b.calls ?? 0) - (a.calls ?? 0);
}

export function sortProjectBuckets(
  buckets: readonly UsageProjectBucket[],
  sortBy: UsageModelSortKey,
): UsageProjectBucket[] {
  return [...buckets]
    .filter((b) => (b.total_tokens ?? 0) > 0 || (b.calls ?? 0) > 0)
    .sort((a, b) => compareUsageEntities(a, b, sortBy));
}

export function sortSessionBuckets(
  buckets: readonly UsageSessionBucket[],
  sortBy: UsageModelSortKey,
): UsageSessionBucket[] {
  return [...buckets]
    .filter((b) => (b.total_tokens ?? 0) > 0 || (b.calls ?? 0) > 0)
    .sort((a, b) => {
      const c = compareUsageEntities(a, b, sortBy);
      if (c !== 0) return c;
      return (b.last_active_ms ?? 0) - (a.last_active_ms ?? 0);
    });
}

export function formatUsageTimestampBrief(epochMs: number, isEnglish: boolean): string {
  if (!epochMs || epochMs <= 0) return '';
  const d = new Date(epochMs);
  if (Number.isNaN(d.getTime())) return '';
  const now = new Date();
  const sameDay =
    d.getFullYear() === now.getFullYear() &&
    d.getMonth() === now.getMonth() &&
    d.getDate() === now.getDate();
  const hh = String(d.getHours()).padStart(2, '0');
  const mm = String(d.getMinutes()).padStart(2, '0');
  if (sameDay) return `${hh}:${mm}`;
  const month = d.getMonth() + 1;
  const day = d.getDate();
  return isEnglish ? `${month}/${day} ${hh}:${mm}` : `${month}月${day}日 ${hh}:${mm}`;
}

export function shortSessionIdLabel(id: string): string {
  const clean = id.trim();
  if (clean.length <= 12) return clean;
  return `${clean.slice(0, 8)}…${clean.slice(-4)}`;
}
