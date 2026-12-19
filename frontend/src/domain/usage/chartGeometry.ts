/**
 * 纯 TypeScript 图表几何与坐标系算法计算器。
 *
 * 从渲染层彻底解耦纯数学逻辑，保证高可测性与高内聚。
 */

import type { DailyUsageBucket } from '../../types/ipc';
import {
  bucketDimensionTokens,
  type TrendSlot,
  type UsageCurrency,
  type UsageTokenDimension,
  type UsageTrendMetric,
} from './usageWorkbench.ts';

export const TREND_SVG_HEIGHT = 134;
export const TREND_PLOT_LEFT = 46;
export const TREND_PLOT_RIGHT_PAD = 18;
export const TREND_PLOT_TOP = 10;
export const TREND_PLOT_BOTTOM = TREND_SVG_HEIGHT - 22;
export const TREND_PLOT_HEIGHT = TREND_PLOT_BOTTOM - TREND_PLOT_TOP;

export interface TrendBarRect {
  slot: TrendSlot;
  slotIdx: number;
  x: number;
  w: number;
  cx: number;
  barX: number;
  barY: number;
  barW: number;
  barH: number;
  value: number;
  hasActiveUnpricedCall: boolean;
}

/**
 * 计算 X 轴可见刻度索引集合。
 *
 * 采用物理边界防碰撞与首尾锚点保护算法：
 * 1. 首端锚点（0）与尾端锚点（bucketCount - 1，即最新时间）必须展示；
 * 2. 任意相邻两个可见刻度的物理像素间距严格 >= minLabelSpacing；
 * 3. 自尾端向首端倒序贪心扫描 + 自适应均匀间隔，杜绝边界堆叠折叠。
 */
export function calculateVisibleAxisIndices(
  bucketCount: number,
  plotWidth: number,
  minLabelSpacing = 76
): Set<number> {
  if (bucketCount <= 0) return new Set();
  if (bucketCount === 1) return new Set([0]);
  if (bucketCount === 2) return new Set([0, 1]);

  const safeWidth = Math.max(1, plotWidth);
  const totalSpan = bucketCount - 1;
  const xStep = safeWidth / totalSpan;

  // 全部展开后间距已足够安全，全量展示
  if (xStep >= minLabelSpacing) {
    const all = new Set<number>();
    for (let i = 0; i < bucketCount; i++) all.add(i);
    return all;
  }

  const maxLabels = Math.min(Math.max(Math.floor(safeWidth / minLabelSpacing), 2), bucketCount);
  const intervals = Math.max(1, maxLabels - 1);
  const step = Math.max(1, Math.ceil(totalSpan / intervals));

  // 倒序贪心：最新时间点与起始点永远清晰可见
  const lastIndex = totalSpan;
  const result: number[] = [lastIndex];
  let currentRight = lastIndex;

  let candidate = lastIndex - step;
  while (candidate > 0) {
    const distToRight = (currentRight - candidate) * xStep;
    const distToStart = candidate * xStep;

    if (distToRight >= minLabelSpacing && distToStart >= minLabelSpacing * 0.8) {
      result.push(candidate);
      currentRight = candidate;
      candidate -= step;
    } else if (distToStart < minLabelSpacing * 0.8) {
      // 太靠近起点 0，终止中间遍历，交给首节点 0
      break;
    } else {
      // 距离不足，继续向前找
      candidate--;
    }
  }

  result.push(0);
  return new Set(result);
}

function slotMetricValue(
  bucket: DailyUsageBucket,
  metric: UsageTrendMetric,
  focusedDimension: UsageTokenDimension | null,
  currency: UsageCurrency,
  cnyRate: number,
): number {
  if (focusedDimension) return bucketDimensionTokens(bucket, focusedDimension);
  if (metric === 'cost') {
    const usd = Math.max(0, bucket.cost_usd ?? 0);
    return currency === 'cny' ? usd * cnyRate : usd;
  }
  if (metric === 'calls') return Math.max(0, bucket.call_count ?? 0);
  return Math.max(0, bucket.total_tokens ?? 0);
}

export function computeTrendBarRects(params: {
  slots: TrendSlot[];
  plotWidth: number;
  metric: UsageTrendMetric;
  focusedDimension: UsageTokenDimension | null;
  currency: UsageCurrency;
  cnyRate: number;
}) {
  const { slots, plotWidth, metric, focusedDimension, currency, cnyRate } = params;
  const values = slots.map((slot) =>
    slot.kind === 'bucket'
      ? slotMetricValue(slot.bucket, metric, focusedDimension, currency, cnyRate)
      : 0,
  );
  const rawMax = values.length > 0 ? Math.max(0, ...values) : 0;
  const axisMax = rawMax > 0 ? rawMax : 1;

  let peakSlotIdx = -1;
  if (rawMax > 0) {
    for (let i = 0; i < values.length; i += 1) {
      if (values[i] >= (peakSlotIdx >= 0 ? values[peakSlotIdx] : 0)) peakSlotIdx = i;
    }
  }

  const gapWidth = Math.min(36, Math.max(26, plotWidth * 0.09));
  const gapCount = slots.filter((s) => s.kind === 'idle_gap').length;
  const bucketCount = slots.length - gapCount;
  const bucketStep = bucketCount > 0 ? Math.max(40, plotWidth - gapCount * gapWidth) / bucketCount : plotWidth;

  const rects: TrendBarRect[] = [];
  let cursor = TREND_PLOT_LEFT;
  for (let i = 0; i < slots.length; i += 1) {
    const slot = slots[i];
    const w = slot.kind === 'idle_gap' ? gapWidth : bucketStep;
    const cx = cursor + w / 2;
    const val = values[i];
    const ratio = rawMax > 0 ? Math.min(1, Math.max(0, val / axisMax)) : 0;
    const barW = slot.kind === 'idle_gap' ? Math.max(22, w - 4) : Math.max(5, Math.min(20, w * 0.56));
    const barH = val > 0 ? Math.max(5, ratio * TREND_PLOT_HEIGHT) : 2;
    const hasActiveUnpricedCall =
      slot.kind === 'bucket' && !focusedDimension && metric === 'cost' && val <= 0 && (slot.bucket.call_count ?? 0) > 0;

    rects.push({
      slot,
      slotIdx: i,
      x: cursor,
      w,
      cx,
      barX: cx - barW / 2,
      barY: TREND_PLOT_BOTTOM - barH,
      barW,
      barH,
      value: val,
      hasActiveUnpricedCall,
    });
    cursor += w;
  }
  return { rects, rawMax, axisMax, peakSlotIdx };
}

interface DownsampleableBucket {
  date: string;
  input_tokens: number;
  output_tokens: number;
  cache_tokens: number;
  cache_read_tokens?: number;
  cache_write_tokens?: number;
  unattributed_tokens?: number;
  reasoning_tokens?: number;
  call_count: number;
  total_tokens: number;
  cost_usd?: number;
}

export function prepareUsageTrendBuckets<T extends DownsampleableBucket>(
  buckets: T[], timeRange: string, now = new Date(),
): T[] {
  // 后端按真实时间顺序返回小时桶；不按 HH:00 或日期字符串重排，避免跨日与 DST 错序。
  if (timeRange === '1d' || timeRange === '24h') return buckets;
  if (timeRange === 'today') {
    return buckets.filter(({ date }) => {
      const full = date.match(/^(\d{4}-\d{2}-\d{2}) (\d{2}:\d{2}) ([+-]\d{2})(\d{2})$/);
      if (full) {
        const timestamp = Date.parse(`${full[1]}T${full[2]}:00${full[3]}:${full[4]}`);
        return !Number.isFinite(timestamp) || timestamp <= now.getTime();
      }
      const hour = date.match(/^(\d{1,2}):00$/);
      return !hour || Number(hour[1]) <= now.getHours();
    });
  }
  return downsampleBuckets(buckets);
}

/** 单桶合并结果（字段名与输入保持同构，便于直接替换渲染）。 */
export function downsampleBuckets<T extends DownsampleableBucket>(buckets: T[]): T[] {
  // 先按 date 升序，
  // 超过 60 桶时按 ceil(size/60) 分块聚合，块内日期区间以 "start~end" 标注。
  const sorted = [...buckets].sort((a, b) => (a.date < b.date ? -1 : a.date > b.date ? 1 : 0));
  if (sorted.length <= 60) return sorted;

  const bucketSize = Math.max(1, Math.ceil(sorted.length / 60));
  const chunks: T[][] = [];
  for (let i = 0; i < sorted.length; i += bucketSize) {
    chunks.push(sorted.slice(i, i + bucketSize));
  }

  return chunks.map((chunk) => {
    const sum = (pick: (b: T) => number) => chunk.reduce((acc, b) => acc + (Number.isFinite(pick(b)) ? pick(b) : 0), 0);
    const first = chunk[0];
    const last = chunk[chunk.length - 1];
    return {
      ...first,
      date: chunk.length === 1 ? first.date : `${first.date}~${last.date}`,
      input_tokens: sum((b) => b.input_tokens),
      output_tokens: sum((b) => b.output_tokens),
      cache_tokens: sum((b) => b.cache_tokens),
      cache_write_tokens: sum((b) => b.cache_write_tokens ?? 0),
      unattributed_tokens: sum((b) => b.unattributed_tokens ?? 0),
      reasoning_tokens: sum((b) => b.reasoning_tokens ?? 0),
      call_count: sum((b) => b.call_count),
      total_tokens: sum((b) => b.total_tokens),
      cost_usd: sum((b) => b.cost_usd ?? 0),
    } as T;
  });
}
