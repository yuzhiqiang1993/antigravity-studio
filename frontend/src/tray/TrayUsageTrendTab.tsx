import React, { useEffect, useMemo, useRef, useState } from 'react';
import type { UsageStats } from '../types';
import { formatTokens } from '../utils/format';
import {
  calculateVisibleAxisIndices,
  prepareUsageTrendBuckets,
} from '../screens/Usage/lib/chartGeometry';
import {
  formatCnyAmount,
  formatCount,
  formatShortDate,
  formatUsageAxisLabel,
  formatUsdAmount,
} from '../screens/Usage/lib/usageNumberFormatter';
import type { usageTokenColors } from '../screens/Usage/lib/usageTokens';
import {
  compactTokens,
  formatCompactCnyAxis,
  formatCurrencyTwoDecimals,
  type TrayCopy,
  type TrayTimeRange,
  type TrayTrendMetric,
} from './trayTokens';

const PLOT_LEFT = 36;
const PLOT_RIGHT_PAD = 6;
const PLOT_TOP = 6;
const PLOT_BOTTOM_PAD = 15;

function formatHoverBucketLabel(rawDate: string, isHourly: boolean, isEn: boolean): string {
  if (!rawDate) return '';
  if (rawDate.includes('~')) {
    const [start, end] = rawDate.split('~');
    return `${formatShortDate(start, isEn)}–${formatShortDate(end, isEn)}`;
  }
  if (isHourly) {
    return formatUsageAxisLabel(rawDate, true, isEn);
  }
  return formatShortDate(rawDate, isEn);
}

function formatPeriodCardTitle(rawDate: string, isHourly: boolean, isEn: boolean): string {
  if (!rawDate) return '--';
  if (isHourly) {
    const axisLabel = formatUsageAxisLabel(rawDate, true, isEn);
    const match = axisLabel.match(/^(\d{1,2}):00$/);
    if (match) {
      const hh = match[1].padStart(2, '0');
      return `${hh}:00 - ${hh}:59`;
    }
    return axisLabel;
  }
  return formatHoverBucketLabel(rawDate, false, isEn);
}

export interface TrayUsageTrendTabProps {
  copy: TrayCopy;
  stats: UsageStats | null;
  loading: boolean;
  isDark: boolean;
  isEn: boolean;
  bentoStyle: React.CSSProperties;
  cnyRate: number;
  timeRange: TrayTimeRange;
  tokenColors: ReturnType<typeof usageTokenColors>;
}

export const TrayUsageTrendTab: React.FC<TrayUsageTrendTabProps> = ({
  copy,
  stats,
  loading,
  isDark,
  isEn,
  bentoStyle,
  cnyRate,
  timeRange,
  tokenColors,
}) => {
  const [metric, setMetric] = useState<TrayTrendMetric>('tokens');
  const [expandedBucketDate, setExpandedBucketDate] = useState<string | null>(null);
  const [hoverIndex, setHoverIndex] = useState<number | null>(null);
  const chartBoxRef = useRef<HTMLDivElement | null>(null);
  const [chartSize, setChartSize] = useState<{ width: number; height: number }>({
    width: 306,
    height: 68,
  });

  useEffect(() => {
    const el = chartBoxRef.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    const syncSize = () => {
      const rect = el.getBoundingClientRect();
      if (rect.width > 40 && rect.height > 30) {
        setChartSize((prev) =>
          Math.abs(prev.width - rect.width) < 0.5 && Math.abs(prev.height - rect.height) < 0.5
            ? prev
            : { width: rect.width, height: rect.height }
        );
      }
    };
    syncSize();
    const ro = new ResizeObserver(syncSize);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  useEffect(() => {
    setHoverIndex(null);
    setExpandedBucketDate(null);
  }, [timeRange, metric]);

  const isHourly = timeRange === 'today';
  const prepareRangeKey = timeRange === 'all' ? 'custom' : timeRange;

  const buckets = useMemo(
    () => prepareUsageTrendBuckets(stats?.daily_buckets ?? [], prepareRangeKey),
    [stats?.daily_buckets, prepareRangeKey]
  );

  const values = useMemo(
    () =>
      buckets.map((b) => {
        if (metric === 'calls') return Math.max(0, b.call_count ?? 0);
        if (metric === 'cost') return Math.max(0, (b.cost_usd ?? 0) * cnyRate);
        return Math.max(0, b.total_tokens ?? 0);
      }),
    [buckets, metric, cnyRate]
  );

  const rawMax = useMemo(() => (values.length > 0 ? Math.max(0, ...values) : 0), [values]);
  const axisMax = useMemo(() => {
    if (rawMax <= 0) return 1;
    if (metric === 'calls' && rawMax < 2) return 2;
    return rawMax;
  }, [rawMax, metric]);

  const peakIndex = useMemo(() => {
    if (rawMax <= 0 || values.length === 0) return -1;
    let bestIdx = 0;
    for (let i = 0; i < values.length; i++) {
      if (values[i] >= values[bestIdx]) {
        bestIdx = i;
      }
    }
    return bestIdx;
  }, [values, rawMax]);

  const activePeriodItems = useMemo(
    () =>
      buckets
        .map((bucket, index) => ({
          bucket,
          index,
          metricValue: values[index] ?? 0,
        }))
        .filter(({ bucket }) => (bucket.total_tokens ?? 0) > 0 || (bucket.call_count ?? 0) > 0)
        .reverse(),
    [buckets, values]
  );

  const svgW = Math.max(120, chartSize.width);
  const svgH = Math.max(56, chartSize.height);
  const plotRight = Math.max(PLOT_LEFT + 60, svgW - PLOT_RIGHT_PAD);
  const plotWidth = plotRight - PLOT_LEFT;
  const plotBottom = Math.max(PLOT_TOP + 26, svgH - PLOT_BOTTOM_PAD);
  const plotHeight = plotBottom - PLOT_TOP;
  const plotMidY = PLOT_TOP + plotHeight / 2;

  const bars = useMemo(() => {
    if (buckets.length === 0) return [];
    const count = buckets.length;
    const slotW = plotWidth / Math.max(1, count);
    const barW = Math.max(2.5, Math.min(13, slotW * 0.62));
    return values.map((v, idx) => {
      const hasVal = v > 0 && rawMax > 0;
      const ratio = hasVal ? Math.min(1, Math.max(0, v / axisMax)) : 0;
      const barH = hasVal ? Math.max(3.5, ratio * plotHeight) : 2;
      const cx = PLOT_LEFT + (idx + 0.5) * slotW;
      return {
        x: cx - barW / 2,
        y: plotBottom - barH,
        w: barW,
        h: barH,
        cx,
        slotX: PLOT_LEFT + idx * slotW,
        slotW,
        hasVal,
        index: idx,
      };
    });
  }, [buckets.length, values, rawMax, axisMax, plotWidth, plotBottom, plotHeight]);

  // 升序排列可见刻度索引，确保首端 start、尾端 end 锚点严丝合缝
  const visibleXIndices = useMemo(
    () =>
      Array.from(calculateVisibleAxisIndices(buckets.length, plotWidth, 66)).sort(
        (a, b) => a - b
      ),
    [buckets.length, plotWidth]
  );

  const formatAxisY = (val: number, isZero = false): string => {
    if (isZero) return metric === 'cost' ? '¥0' : '0';
    if (rawMax <= 0) return '—';
    if (metric === 'cost') return formatCompactCnyAxis(val);
    if (metric === 'calls') return compactTokens(Math.round(val));
    return compactTokens(val);
  };

  const formatHoverMetricValue = (val: number): string => {
    if (metric === 'cost') return `¥${formatCurrencyTwoDecimals(val)}`;
    if (metric === 'calls') return copy.usage.hoverCalls(formatCount(Math.round(val)));
    return `${compactTokens(val)} Tokens`;
  };

  const formatPeakBriefValue = (val: number): string => {
    if (metric === 'cost') return `¥${formatCnyAmount(val)}`;
    if (metric === 'calls') return isEn ? `${formatCount(Math.round(val))} reqs` : `${formatCount(Math.round(val))}次`;
    return compactTokens(val);
  };

  const handleSvgMouseMove = (e: React.MouseEvent<SVGSVGElement>) => {
    if (bars.length === 0) return;
    const rect = e.currentTarget.getBoundingClientRect();
    const relX = e.clientX - rect.left;
    if (bars.length === 1) {
      setHoverIndex(0);
      return;
    }
    const clampedX = Math.max(PLOT_LEFT, Math.min(plotRight - 0.01, relX));
    const idx = Math.floor(((clampedX - PLOT_LEFT) / plotWidth) * bars.length);
    const safeIdx = Math.max(0, Math.min(bars.length - 1, idx));
    setHoverIndex(safeIdx);
  };

  const activeHoverBucket =
    hoverIndex !== null && hoverIndex >= 0 && hoverIndex < buckets.length
      ? buckets[hoverIndex]
      : null;
  const activeHoverValue =
    hoverIndex !== null && hoverIndex >= 0 && hoverIndex < values.length
      ? values[hoverIndex]
      : 0;
  const peakBucket = peakIndex >= 0 && peakIndex < buckets.length ? buckets[peakIndex] : null;

  return (
    <div className="flex-1 min-h-0 flex flex-col gap-2 overflow-hidden">
      {/* 3A. 紧凑脉冲柱状图微卡 */}
      <div
        className="rounded-[13px] px-3 py-2 shrink-0 flex flex-col gap-1.5"
        style={bentoStyle}
      >
        {/* 顶行：峰值/悬停联动摘要 | 内联维度切换胶囊 */}
        <div className="flex items-center justify-between gap-2 min-w-0">
          <div className="flex items-center gap-1.5 min-w-0 text-[11px] tabular-nums truncate">
            {activeHoverBucket ? (
              <>
                <span
                  className="w-1.5 h-1.5 rounded-full shrink-0"
                  style={{ backgroundColor: 'var(--studio-badge-active-dot, var(--studio-text-accent))' }}
                />
                <span className="font-mono font-medium text-[var(--studio-text-secondary)]">
                  {formatHoverBucketLabel(activeHoverBucket.date, isHourly, isEn)}
                </span>
                <span className="text-[var(--studio-text-muted)]">·</span>
                <span className="font-mono font-semibold text-[var(--studio-text-accent)]">
                  {formatHoverMetricValue(activeHoverValue)}
                </span>
              </>
            ) : peakBucket && rawMax > 0 ? (
              <>
                <span
                  className="w-1.5 h-1.5 rounded-full shrink-0"
                  style={{ backgroundColor: 'var(--studio-badge-success-dot, #065F46)' }}
                />
                <span className="text-[var(--studio-text-muted)]">
                  {isEn ? 'Peak' : '峰值'}
                </span>
                <span className="font-mono font-semibold text-[var(--studio-text-primary)]">
                  {formatPeakBriefValue(rawMax)}
                </span>
                <span className="font-mono text-[10px] text-[var(--studio-text-muted)]">
                  ({formatHoverBucketLabel(peakBucket.date, isHourly, isEn)})
                </span>
                <span className="text-[10px] text-[var(--studio-text-muted)]">
                  ·{' '}
                  {isEn
                    ? `${activePeriodItems.length} active`
                    : isHourly
                      ? `${activePeriodItems.length} 个时段`
                      : `${activePeriodItems.length} 天活跃`}
                </span>
              </>
            ) : (
              <span className="text-[11px] font-medium text-[var(--studio-text-secondary)]">
                {isEn ? 'Metric Dimension' : '趋势维度'}
              </span>
            )}
          </div>

          {/* 内联维度切换微胶囊 */}
          <div
            className="inline-flex items-center gap-0.5 p-0.5 rounded-lg shrink-0"
            style={{
              background:
                'color-mix(in srgb, var(--md-sys-color-surface-container-highest) 55%, transparent)',
              border:
                '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)',
            }}
          >
            {copy.trendMetrics.map((opt) => {
              const active = metric === opt.value;
              return (
                <button
                  key={opt.value}
                  type="button"
                  onClick={() => setMetric(opt.value)}
                  className={`px-1.5 py-0.5 rounded-[5px] text-[10px] font-medium tabular-nums transition-colors cursor-pointer whitespace-nowrap ${
                    active
                      ? 'bg-[var(--md-sys-color-surface)] text-[var(--studio-text-accent)] font-semibold shadow-2xs'
                      : 'text-[var(--studio-text-muted)] hover:text-[var(--studio-text-secondary)]'
                  }`}
                >
                  {opt.label}
                </button>
              );
            })}
          </div>
        </div>

        {/* 紧凑脉冲柱状图 */}
        <div ref={chartBoxRef} className="relative h-[68px] w-full overflow-hidden">
          {buckets.length === 0 ? (
            <div className="w-full h-full flex items-center justify-center text-[11px] text-[var(--studio-text-muted)]">
              {loading && !stats ? copy.usage.loadingTrend : copy.usage.emptyTrend}
            </div>
          ) : (
            <svg
              width={svgW}
              height={svgH}
              viewBox={`0 0 ${svgW} ${svgH}`}
              className="w-full h-full overflow-hidden select-none"
              onMouseMove={handleSvgMouseMove}
              onMouseLeave={() => setHoverIndex(null)}
            >
              {/* 参考网格线 */}
              <line
                x1={PLOT_LEFT}
                y1={PLOT_TOP}
                x2={plotRight}
                y2={PLOT_TOP}
                stroke="color-mix(in srgb, var(--md-sys-color-outline-variant) 40%, transparent)"
                strokeWidth="1"
                strokeDasharray="2 2"
              />
              <line
                x1={PLOT_LEFT}
                y1={plotMidY}
                x2={plotRight}
                y2={plotMidY}
                stroke="color-mix(in srgb, var(--md-sys-color-outline-variant) 30%, transparent)"
                strokeWidth="1"
                strokeDasharray="2 2"
              />
              <line
                x1={PLOT_LEFT}
                y1={plotBottom}
                x2={plotRight}
                y2={plotBottom}
                stroke="color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)"
                strokeWidth="1"
              />

              {/* Y 轴精简双刻度（最高值与基线） */}
              <text
                x={PLOT_LEFT - 5}
                y={PLOT_TOP + 3.5}
                textAnchor="end"
                fontSize="9"
                fill="var(--studio-text-muted)"
                className="tabular-nums font-mono"
              >
                {formatAxisY(axisMax)}
              </text>
              <text
                x={PLOT_LEFT - 5}
                y={plotBottom + 3}
                textAnchor="end"
                fontSize="9"
                fill="var(--studio-text-muted)"
                className="tabular-nums font-mono"
              >
                {formatAxisY(0, true)}
              </text>

              {/* 脉冲立柱序列 */}
              {bars.map((bar) => {
                const isHovered = hoverIndex === bar.index;
                const isPeak = peakIndex === bar.index && bar.hasVal;
                const rx = Math.min(2.5, bar.w / 2);
                const fill = !bar.hasVal
                  ? 'color-mix(in srgb, var(--md-sys-color-outline-variant) 48%, transparent)'
                  : isHovered
                    ? 'var(--md-sys-color-primary)'
                    : isPeak
                      ? 'var(--studio-status-success, #065F46)'
                      : 'color-mix(in srgb, var(--md-sys-color-primary) 72%, transparent)';

                return (
                  <g key={bar.index}>
                    {isHovered && (
                      <rect
                        x={bar.slotX + 0.5}
                        y={PLOT_TOP}
                        width={Math.max(1, bar.slotW - 1)}
                        height={plotHeight}
                        rx={3}
                        fill="color-mix(in srgb, var(--md-sys-color-primary) 10%, transparent)"
                      />
                    )}
                    <rect
                      x={bar.x}
                      y={bar.y}
                      width={bar.w}
                      height={bar.h}
                      rx={rx}
                      fill={fill}
                    />
                  </g>
                );
              })}

              {/* X 轴自适应防碰撞刻度 */}
              {visibleXIndices.map((idx, posIdx) => {
                const bar = bars[idx];
                const b = buckets[idx];
                if (!bar || !b) return null;
                const isFirst = idx === 0 || posIdx === 0;
                const isLast =
                  idx === buckets.length - 1 || posIdx === visibleXIndices.length - 1;
                const anchor =
                  visibleXIndices.length === 1
                    ? 'middle'
                    : isFirst
                      ? 'start'
                      : isLast
                        ? 'end'
                        : 'middle';
                const textX =
                  visibleXIndices.length === 1
                    ? bar.cx
                    : isFirst
                      ? PLOT_LEFT
                      : isLast
                        ? plotRight
                        : bar.cx;
                return (
                  <text
                    key={`${b.date}-${idx}`}
                    x={textX}
                    y={svgH - 2.5}
                    textAnchor={anchor}
                    fontSize="9"
                    fill="var(--studio-text-muted)"
                    className="tabular-nums font-mono"
                  >
                    {formatUsageAxisLabel(b.date, isHourly, copy.isEn)}
                  </text>
                );
              })}
            </svg>
          )}
        </div>
      </div>

      {/* 3B. 分时段 / 分日活跃明细卡片流（按时间倒序） */}
      {activePeriodItems.length === 0 ? (
        <div
          className="flex-1 min-h-0 flex items-center justify-center text-center px-4 rounded-[13px]"
          style={bentoStyle}
        >
          <span className="text-[11.5px] text-[var(--studio-text-muted)] leading-relaxed">
            {loading && !stats
              ? copy.usage.loadingTrend
              : isEn
                ? 'No active usage in this time range'
                : '当前时间段暂无活跃消耗明细'}
          </span>
        </div>
      ) : (
        <div className="flex-1 min-h-0 overflow-y-auto space-y-1.5 pr-0.5 select-text">
          {activePeriodItems.map(({ bucket: b, index: bucketIdx, metricValue }) => {
            const isExpanded = expandedBucketDate === b.date;
            const isHovered = hoverIndex === bucketIdx;
            const isPeak = peakIndex === bucketIdx && rawMax > 0;

            const inputTokens = (b.input_tokens ?? 0) + (b.cache_write_tokens ?? 0);
            const cacheReadTokens = b.cache_tokens ?? 0;
            const outputTokens = b.output_tokens ?? 0;
            const reasoningTokens = b.reasoning_tokens ?? 0;
            const unattributedTokens = b.unattributed_tokens ?? 0;
            const periodTokens = b.total_tokens ?? 0;
            const promptTotal = inputTokens + cacheReadTokens;
            const cachePct =
              promptTotal > 0 && cacheReadTokens > 0
                ? Math.round((cacheReadTokens / promptTotal) * 100)
                : null;

            const usdVal = b.cost_usd ?? 0;
            const cnyVal = usdVal * cnyRate;
            const barRatio =
              rawMax > 0
                ? Math.min(100, Math.max(6, Math.round((metricValue / rawMax) * 100)))
                : 0;

            const dotColor = isPeak ? 'var(--studio-badge-success-dot, #065F46)' : 'var(--studio-badge-active-dot, var(--studio-text-accent))';

            return (
              <div
                key={b.date}
                onMouseEnter={() => setHoverIndex(bucketIdx)}
                onMouseLeave={() => setHoverIndex(null)}
                onClick={() => setExpandedBucketDate(isExpanded ? null : b.date)}
                className="rounded-[10px] px-2.5 py-1.5 transition-all cursor-pointer group"
                style={{
                  background: isDark
                    ? 'color-mix(in srgb, var(--md-sys-color-surface-container-highest) 55%, transparent)'
                    : 'color-mix(in srgb, var(--md-sys-color-surface) 84%, transparent)',
                  border:
                    isExpanded || isHovered
                      ? '1px solid color-mix(in srgb, var(--md-sys-color-primary) 55%, transparent)'
                      : '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 38%, transparent)',
                }}
              >
                {/* 第 1 行：状态点 + 时段/日期 + 峰值徽章 + 负载比例条 | 折算成本 + 美元副标 */}
                <div className="flex items-center justify-between gap-2 min-w-0">
                  <div className="flex items-center gap-1.5 min-w-0">
                    <span
                      className="w-1.5 h-1.5 rounded-full shrink-0"
                      style={{ backgroundColor: dotColor }}
                    />
                    <span className="font-mono text-[12px] font-semibold text-[var(--studio-text-primary)] whitespace-nowrap">
                      {formatPeriodCardTitle(b.date, isHourly, isEn)}
                    </span>

                    {isPeak && activePeriodItems.length > 1 && (
                      <span
                        className="px-1.5 py-[0.5px] rounded border text-[9.5px] font-semibold shrink-0 whitespace-nowrap studio-badge-success"
                      >
                        {isEn ? 'Peak' : '峰值'}
                      </span>
                    )}

                    {/* 相对峰值负载微条 */}
                    <div
                      className="w-11 h-1.5 rounded-full overflow-hidden shrink-0"
                      style={{
                        background: isDark
                          ? 'rgba(255,255,255,0.08)'
                          : 'rgba(15,23,42,0.06)',
                      }}
                    >
                      <div
                        className="h-full rounded-full transition-all"
                        style={{
                          width: `${barRatio}%`,
                          backgroundColor: isPeak
                            ? 'var(--studio-badge-success-dot, #065F46)'
                            : 'var(--studio-text-accent)',
                        }}
                      />
                    </div>
                  </div>

                  <div className="flex items-center gap-1.5 shrink-0 font-mono text-[11px] tabular-nums">
                    <span className="font-semibold text-[var(--studio-text-primary)]">
                      ¥{formatCnyAmount(cnyVal)}
                    </span>
                    <span className="text-[10.5px] text-[var(--studio-text-muted)]">
                      ${formatUsdAmount(usdVal)}
                    </span>
                  </div>
                </div>

                {/* 第 2 行：请求数胶囊 + 输入输出简述 | 总 Token + 缓存命中率 */}
                <div className="flex items-center justify-between gap-2 text-[11px] min-w-0 mt-0.5">
                  <div className="flex items-center gap-1.5 min-w-0">
                    <span
                      className="px-1.5 py-[0.5px] rounded text-[9.5px] font-semibold tabular-nums shrink-0 whitespace-nowrap"
                      style={{
                        background:
                          'color-mix(in srgb, var(--md-sys-color-primary) 13%, transparent)',
                        color: 'var(--studio-text-accent)',
                      }}
                    >
                      {isEn
                        ? `${formatCount(b.call_count ?? 0)} reqs`
                        : `${formatCount(b.call_count ?? 0)} 次`}
                    </span>

                    <span className="text-[10.5px] text-[var(--studio-text-secondary)] truncate tabular-nums">
                      {isEn ? 'In' : '输入'} {formatTokens(inputTokens)} ·{' '}
                      {isEn ? 'Out' : '输出'} {formatTokens(outputTokens + reasoningTokens)}
                    </span>
                  </div>

                  <div className="flex items-center gap-1 shrink-0 font-mono text-[10.5px] tabular-nums whitespace-nowrap">
                    <span className="text-[var(--studio-text-secondary)] font-medium">
                      {formatTokens(periodTokens)}
                    </span>
                    {cachePct !== null && cachePct > 0 && (
                      <span
                        className="font-sans font-semibold"
                        style={{ color: 'var(--studio-text-success, #064E3B)' }}
                      >
                        · {copy.dispatch.cacheBadge(cachePct)}
                      </span>
                    )}
                  </div>
                </div>

                {/* 点击原地展开：该时段四色 Token 切片进度条与四维明细 */}
                {isExpanded && (
                  <div
                    className="mt-1.5 pt-1.5 border-t space-y-1.5 text-[10.5px] leading-tight select-text"
                    style={{
                      borderColor:
                        'color-mix(in srgb, var(--md-sys-color-outline-variant) 35%, transparent)',
                    }}
                  >
                    {periodTokens > 0 && (
                      <div
                        className="flex w-full overflow-hidden rounded-full h-1.5"
                        style={{
                          background: isDark
                            ? 'rgba(255,255,255,0.07)'
                            : 'rgba(15,23,42,0.06)',
                        }}
                      >
                        {inputTokens > 0 && (
                          <div
                            style={{
                              width: `${(inputTokens / periodTokens) * 100}%`,
                              backgroundColor: tokenColors.input,
                            }}
                            className="h-full border-r border-[var(--md-sys-color-surface)] last:border-r-0"
                          />
                        )}
                        {cacheReadTokens > 0 && (
                          <div
                            style={{
                              width: `${(cacheReadTokens / periodTokens) * 100}%`,
                              backgroundColor: tokenColors.cacheRead,
                            }}
                            className="h-full border-r border-[var(--md-sys-color-surface)] last:border-r-0"
                          />
                        )}
                        {outputTokens > 0 && (
                          <div
                            style={{
                              width: `${(outputTokens / periodTokens) * 100}%`,
                              backgroundColor: tokenColors.output,
                            }}
                            className="h-full border-r border-[var(--md-sys-color-surface)] last:border-r-0"
                          />
                        )}
                        {reasoningTokens > 0 && (
                          <div
                            style={{
                              width: `${(reasoningTokens / periodTokens) * 100}%`,
                              backgroundColor: tokenColors.reasoning,
                            }}
                            className="h-full border-r border-[var(--md-sys-color-surface)] last:border-r-0"
                          />
                        )}
                        {unattributedTokens > 0 && (
                          <div
                            style={{
                              width: `${(unattributedTokens / periodTokens) * 100}%`,
                              backgroundColor: tokenColors.unattributed,
                            }}
                            className="h-full last:border-r-0"
                          />
                        )}
                      </div>
                    )}

                    <div className="flex items-center justify-between gap-1 text-[10px] tabular-nums">
                      <span className="inline-flex items-center gap-1 whitespace-nowrap">
                        <span
                          className="w-1.5 h-1.5 rounded-full shrink-0"
                          style={{ backgroundColor: tokenColors.input }}
                        />
                        <span className="text-[var(--studio-text-muted)]">
                          {isEn ? 'In' : '输入'}
                        </span>
                        <span className="font-mono font-semibold text-[var(--studio-text-secondary)]">
                          {formatTokens(inputTokens)}
                        </span>
                      </span>

                      <span className="inline-flex items-center gap-1 whitespace-nowrap">
                        <span
                          className="w-1.5 h-1.5 rounded-full shrink-0"
                          style={{ backgroundColor: tokenColors.cacheRead }}
                        />
                        <span className="text-[var(--studio-text-muted)]">
                          {isEn ? 'Hit' : '缓存'}
                        </span>
                        <span className="font-mono font-semibold text-[var(--studio-text-secondary)]">
                          {formatTokens(cacheReadTokens)}
                        </span>
                      </span>

                      <span className="inline-flex items-center gap-1 whitespace-nowrap">
                        <span
                          className="w-1.5 h-1.5 rounded-full shrink-0"
                          style={{ backgroundColor: tokenColors.output }}
                        />
                        <span className="text-[var(--studio-text-muted)]">
                          {isEn ? 'Out' : '输出'}
                        </span>
                        <span className="font-mono font-semibold text-[var(--studio-text-secondary)]">
                          {formatTokens(outputTokens)}
                        </span>
                      </span>

                      <span className="inline-flex items-center gap-1 whitespace-nowrap">
                        <span
                          className="w-1.5 h-1.5 rounded-full shrink-0"
                          style={{ backgroundColor: tokenColors.reasoning }}
                        />
                        <span className="text-[var(--studio-text-muted)]">
                          {isEn ? 'Think' : '思考'}
                        </span>
                        <span className="font-mono font-semibold text-[var(--studio-text-secondary)]">
                          {formatTokens(reasoningTokens)}
                        </span>
                      </span>
                    </div>
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};
