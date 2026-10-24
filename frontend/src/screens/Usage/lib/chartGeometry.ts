/**
 * 纯 TypeScript 图表几何与坐标系算法计算器。
 *
 * 1:1 对齐 Kotlin `ui/.../screens/usage/ChartGeometryCalculator.kt`：
 * 从渲染层彻底解耦纯数学逻辑，保证高可测性与高内聚。
 */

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

/**
 * 依据连续采样点平滑追加三次贝塞尔曲线段。
 *
 * 1:1 对齐 Kotlin `Path.appendSmoothSegments`：以相邻两点横坐标中点为控制点横坐标，
 * 保留两端纵坐标，形成平滑过渡（与既有 UsageScreen 内联实现同构）。
 */
export function appendSmoothSegments(points: { x: number; y: number }[]): string {
  if (points.length === 0) return '';
  let d = `M ${points[0].x} ${points[0].y}`;
  for (let i = 0; i < points.length - 1; i++) {
    const start = points[i];
    const end = points[i + 1];
    const middleX = (start.x + end.x) / 2;
    d += ` C ${middleX} ${start.y}, ${middleX} ${end.y}, ${end.x} ${end.y}`;
  }
  return d;
}

export interface PlotPoint {
  x: number;
  y: number;
  index: number;
}

/**
 * 将桶序列映射为绘图坐标。
 *
 * 与 CMP UsageTrendChart 的坐标映射一致：y 轴按 maxTokens 归一化到
 * [plotBottom, plotTop] 区间，x 轴均匀铺满 plotWidth。
 */
export function buildPlotPoints(
  bucketCount: number,
  values: number[],
  plotWidth: number,
  plotTop: number,
  plotBottom: number
): PlotPoint[] {
  if (bucketCount <= 0 || values.length === 0) return [];
  const maxValue = Math.max(1, ...values.map((v) => (Number.isFinite(v) ? v : 0)));
  const stepX = bucketCount > 1 ? plotWidth / (bucketCount - 1) : 0;
  return values.map((v, idx) => {
    const safe = Number.isFinite(v) ? Math.max(0, v) : 0;
    // 单点场景无横向铺开需求，直接落在绘图区底部作为基线锚点
    if (bucketCount <= 1) {
      return { x: plotWidth / 2, y: plotBottom, index: idx };
    }
    return {
      x: idx * stepX,
      y: plotBottom - (safe / maxValue) * (plotBottom - plotTop),
      index: idx,
    };
  });
}

export interface DownsampleableBucket {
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
  // 1:1 对齐 Kotlin `downsampleDailyBuckets`：先按 date 升序，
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
