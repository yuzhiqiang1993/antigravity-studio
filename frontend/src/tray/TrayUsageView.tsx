import React, { useEffect, useId, useMemo, useRef, useState } from 'react';
import { StudioSegmented } from '../components/StudioSegmented';
import type { UsageStats } from '../types';
import {
  appendSmoothSegments,
  calculateVisibleAxisIndices,
  prepareUsageTrendBuckets,
} from '../screens/Usage/lib/chartGeometry';
import {
  formatCount,
  formatPercent,
  formatShortDate,
  formatUsageAxisLabel,
} from '../screens/Usage/lib/usageNumberFormatter';
import {
  compactTokens,
  formatCompactCnyAxis,
  formatCurrencyTwoDecimals,
  formatUsdSubtitle,
  getTrayBentoCardStyle,
  type TrayCopy,
  type TrayTimeRange,
  type TrayTrendMetric,
} from './trayTokens';

interface TrayUsageViewProps {
  copy: TrayCopy;
  stats: UsageStats | null;
  loading: boolean;
  isDark: boolean;
  timeRange: TrayTimeRange;
  onTimeRangeChange: (next: TrayTimeRange) => void;
}

const PLOT_LEFT = 40;
const PLOT_RIGHT_PAD = 8;
const PLOT_TOP = 22;
const PLOT_BOTTOM_PAD = 18;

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

export const TrayUsageView: React.FC<TrayUsageViewProps> = ({
  copy,
  stats,
  loading,
  isDark,
  timeRange,
  onTimeRangeChange,
}) => {
  const [metric, setMetric] = useState<TrayTrendMetric>('tokens');
  const [hoverIndex, setHoverIndex] = useState<number | null>(null);
  const chartBoxRef = useRef<HTMLDivElement | null>(null);
  const [chartSize, setChartSize] = useState<{ width: number; height: number }>({
    width: 306,
    height: 128,
  });
  const rawGradId = useId();
  const gradId = useMemo(
    () => `tray-trend-grad-${rawGradId.replace(/[^a-zA-Z0-9_-]/g, '')}`,
    [rawGradId]
  );

  useEffect(() => {
    const el = chartBoxRef.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    const syncSize = () => {
      const rect = el.getBoundingClientRect();
      if (rect.width > 40 && rect.height > 40) {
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
  }, [timeRange, metric]);

  const bentoStyle = useMemo(() => getTrayBentoCardStyle(isDark), [isDark]);

  const cnyRate = stats && stats.cny_rate > 0 ? stats.cny_rate : 7.25;
  const costUsd = stats?.estimated_cost_usd ?? 0;
  const costCny = costUsd * cnyRate;
  const cnyFormatted = formatCurrencyTwoDecimals(costCny);
  const usdFormatted = formatUsdSubtitle(costUsd);

  const totalCalls = stats?.total_calls ?? 0;
  const totalConversations = stats?.total_conversations ?? 0;
  const totalTokens = stats?.total_tokens ?? 0;
  const totalInput = (stats?.total_input ?? 0) + (stats?.total_cache_write ?? 0);
  const totalOutput = (stats?.total_output ?? 0) + (stats?.total_reasoning ?? 0);

  const cacheHitRatio = stats?.prompt_cache_hit_ratio ?? null;
  const cacheHitText =
    cacheHitRatio == null
      ? '—'
      : `${stats?.cache_hit_rate_incomplete ? '≈' : ''}${formatPercent(cacheHitRatio * 100)}%`;

  const rangeLabel =
    copy.timeRanges.find((opt) => opt.value === timeRange)?.label ?? copy.timeRanges[1].label;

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

  const svgW = Math.max(120, chartSize.width);
  const svgH = Math.max(84, chartSize.height);
  const plotRight = Math.max(PLOT_LEFT + 60, svgW - PLOT_RIGHT_PAD);
  const plotWidth = plotRight - PLOT_LEFT;
  const plotBottom = Math.max(PLOT_TOP + 36, svgH - PLOT_BOTTOM_PAD);
  const plotHeight = plotBottom - PLOT_TOP;
  const plotMidY = PLOT_TOP + plotHeight / 2;

  const points = useMemo(() => {
    if (buckets.length === 0) return [];
    if (buckets.length === 1) {
      const ratio = rawMax > 0 ? values[0] / axisMax : 0;
      const y = plotBottom - ratio * plotHeight;
      return [{ x: PLOT_LEFT + plotWidth / 2, y, index: 0 }];
    }
    const stepX = plotWidth / (buckets.length - 1);
    return values.map((v, idx) => {
      const ratio = rawMax > 0 ? Math.min(1, Math.max(0, v / axisMax)) : 0;
      return {
        x: PLOT_LEFT + idx * stepX,
        y: plotBottom - ratio * plotHeight,
        index: idx,
      };
    });
  }, [buckets.length, values, rawMax, axisMax, plotWidth, plotBottom, plotHeight]);

  const linePath = useMemo(() => {
    if (points.length === 0) return '';
    if (points.length === 1) {
      return `M ${PLOT_LEFT} ${points[0].y} L ${plotRight} ${points[0].y}`;
    }
    return appendSmoothSegments(points);
  }, [points, plotRight]);

  const areaPath = useMemo(() => {
    if (points.length === 0) return '';
    if (points.length === 1) {
      return `M ${PLOT_LEFT} ${points[0].y} L ${plotRight} ${points[0].y} L ${plotRight} ${plotBottom} L ${PLOT_LEFT} ${plotBottom} Z`;
    }
    const first = points[0];
    const last = points[points.length - 1];
    return `${linePath} L ${last.x} ${plotBottom} L ${first.x} ${plotBottom} Z`;
  }, [points, linePath, plotRight, plotBottom]);

  const visibleXIndices = useMemo(
    () => calculateVisibleAxisIndices(buckets.length, plotWidth, 62),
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

  const handleSvgMouseMove = (e: React.MouseEvent<SVGSVGElement>) => {
    if (points.length === 0) return;
    const rect = e.currentTarget.getBoundingClientRect();
    const relX = e.clientX - rect.left;
    if (points.length === 1) {
      setHoverIndex(0);
      return;
    }
    const clampedX = Math.max(PLOT_LEFT, Math.min(plotRight, relX));
    const idx = Math.round(((clampedX - PLOT_LEFT) / plotWidth) * (points.length - 1));
    const safeIdx = Math.max(0, Math.min(points.length - 1, idx));
    setHoverIndex(safeIdx);
  };

  const activeHoverPoint =
    hoverIndex !== null && hoverIndex >= 0 && hoverIndex < points.length
      ? points[hoverIndex]
      : null;
  const activeHoverBucket =
    hoverIndex !== null && hoverIndex >= 0 && hoverIndex < buckets.length
      ? buckets[hoverIndex]
      : null;
  const activeHoverValue =
    hoverIndex !== null && hoverIndex >= 0 && hoverIndex < values.length
      ? values[hoverIndex]
      : 0;

  return (
    <div className="px-4 flex-1 min-h-0 flex flex-col gap-2.5 pb-2.5">
      {/* 1. 二级时间范围分段器（4 等分胶囊） */}
      <StudioSegmented<TrayTimeRange>
        options={copy.timeRanges}
        value={timeRange}
        onChange={onTimeRangeChange}
        size="xs"
        height={30}
        equalWidth
        aria-label={copy.usage.timeRangeAria}
        className="rounded-[10px]"
      />

      {/* 2. 2×2 Bento 核心指标卡 */}
      <div className="grid grid-cols-2 gap-2.5 shrink-0">
        {/* 左上：总成本 */}
        <div className="rounded-[14px] px-3.5 py-2.5 min-w-0" style={bentoStyle}>
          <div className="text-[12px] font-medium leading-4 text-[var(--studio-text-secondary)] whitespace-nowrap">
            {copy.usage.totalCost}
          </div>
          <div
            className="text-[21px] font-bold leading-tight mt-1 tabular-nums truncate"
            style={{
              color:
                costUsd > 0
                  ? 'var(--studio-text-accent)'
                  : 'var(--studio-text-primary)',
            }}
            title={`¥${cnyFormatted}`}
          >
            ¥{cnyFormatted}
          </div>
          <div className="text-[11px] mt-1 leading-tight text-[var(--studio-text-muted)] truncate tabular-nums">
            {copy.usage.approxUsd(usdFormatted)}
          </div>
        </div>

        {/* 右上：总请求数 */}
        <div className="rounded-[14px] px-3.5 py-2.5 min-w-0" style={bentoStyle}>
          <div className="text-[12px] font-medium leading-4 text-[var(--studio-text-secondary)] whitespace-nowrap">
            {copy.usage.totalCalls}
          </div>
          <div className="text-[21px] font-bold leading-tight mt-1 tabular-nums truncate text-[var(--studio-text-primary)]">
            {formatCount(totalCalls)}
          </div>
          <div className="text-[11px] mt-1 leading-tight text-[var(--studio-text-muted)] truncate tabular-nums">
            {copy.usage.conversations(formatCount(totalConversations))}
          </div>
        </div>

        {/* 左下：真实消耗 Tokens */}
        <div className="rounded-[14px] px-3.5 py-2.5 min-w-0" style={bentoStyle}>
          <div className="text-[12px] font-medium leading-4 text-[var(--studio-text-secondary)] whitespace-nowrap">
            {copy.usage.realTokens}
          </div>
          <div
            className="text-[21px] font-bold leading-tight mt-1 tabular-nums truncate text-[var(--studio-text-primary)]"
            title={formatCount(totalTokens)}
          >
            {compactTokens(totalTokens)}
          </div>
          <div className="text-[11px] mt-1 leading-tight text-[var(--studio-text-muted)] truncate tabular-nums whitespace-nowrap">
            {copy.usage.inputOutput(compactTokens(totalInput), compactTokens(totalOutput))}
          </div>
        </div>

        {/* 右下：缓存命中率 */}
        <div className="rounded-[14px] px-3.5 py-2.5 min-w-0" style={bentoStyle}>
          <div className="text-[12px] font-medium leading-4 text-[var(--studio-text-secondary)] whitespace-nowrap">
            {copy.usage.cacheHitRate}
          </div>
          <div className="text-[21px] font-bold leading-tight mt-1 tabular-nums truncate text-[var(--studio-text-primary)]">
            {cacheHitText}
          </div>
          <div className="text-[11px] mt-1 leading-tight text-[var(--studio-text-muted)] truncate tabular-nums whitespace-nowrap">
            {copy.usage.cacheCreateRead(
              compactTokens(stats?.total_cache_write ?? 0),
              compactTokens(stats?.total_cache_read ?? 0)
            )}
          </div>
        </div>
      </div>

      {/* 3. 平滑面积趋势图卡片 */}
      <div
        className="rounded-[14px] px-3.5 pt-2.5 pb-2 flex-1 min-h-0 flex flex-col"
        style={bentoStyle}
      >
        {/* 顶栏 */}
        <div className="flex items-center justify-between gap-2 shrink-0">
          <span className="text-[12px] font-medium text-[var(--studio-text-secondary)] whitespace-nowrap">
            {copy.usage.trendTitle(rangeLabel)}
          </span>
          <StudioSegmented<TrayTrendMetric>
            options={copy.trendMetrics}
            value={metric}
            onChange={setMetric}
            size="xs"
            height={24}
            aria-label={copy.usage.trendMetricAria}
            className="rounded-[8px] p-[2px]"
          />
        </div>

        {/* 面积图画布容器 */}
        <div ref={chartBoxRef} className="relative mt-1.5 flex-1 min-h-0 w-full">
          {buckets.length === 0 ? (
            <div className="w-full h-full flex items-center justify-center text-[11.5px] text-[var(--studio-text-muted)]">
              {loading && !stats ? copy.usage.loadingTrend : copy.usage.emptyTrend}
            </div>
          ) : (
            <>
              {activeHoverPoint && activeHoverBucket && (
                <div
                  className="pointer-events-none absolute top-0 z-10 px-2 py-0.5 rounded-full text-[10.5px] font-medium tabular-nums whitespace-nowrap shadow-sm transition-[left] duration-75"
                  style={{
                    left: `${Math.max(44, Math.min(svgW - 12, activeHoverPoint.x))}px`,
                    transform:
                      activeHoverPoint.x > svgW * 0.72
                        ? 'translateX(-92%)'
                        : activeHoverPoint.x < PLOT_LEFT + 36
                          ? 'translateX(-12%)'
                          : 'translateX(-50%)',
                    background:
                      'color-mix(in srgb, var(--md-sys-color-surface) 92%, var(--md-sys-color-primary-container))',
                    border:
                      '1px solid color-mix(in srgb, var(--md-sys-color-primary) 32%, transparent)',
                    color: 'var(--studio-text-primary)',
                  }}
                >
                  <span className="text-[var(--studio-text-muted)] mr-1.5">
                    {formatHoverBucketLabel(activeHoverBucket.date, isHourly, copy.isEn)}
                  </span>
                  <span
                    className="font-semibold"
                    style={{ color: 'var(--studio-text-accent)' }}
                  >
                    {formatHoverMetricValue(activeHoverValue)}
                  </span>
                </div>
              )}

              <svg
                width={svgW}
                height={svgH}
                viewBox={`0 0 ${svgW} ${svgH}`}
                className="block w-full h-full overflow-visible cursor-crosshair"
                onMouseMove={handleSvgMouseMove}
                onMouseLeave={() => setHoverIndex(null)}
              >
                <defs>
                  <linearGradient id={gradId} x1="0" y1="0" x2="0" y2="1">
                    <stop
                      offset="0%"
                      stopColor="var(--md-sys-color-primary)"
                      stopOpacity={0.24}
                    />
                    <stop
                      offset="100%"
                      stopColor="var(--md-sys-color-primary)"
                      stopOpacity={0.01}
                    />
                  </linearGradient>
                </defs>

                {/* 极淡水平参考线（顶线 + 中线 + 基线） */}
                <line
                  x1={PLOT_LEFT}
                  y1={PLOT_TOP}
                  x2={plotRight}
                  y2={PLOT_TOP}
                  stroke="color-mix(in srgb, var(--md-sys-color-outline-variant) 48%, transparent)"
                  strokeWidth={1}
                  strokeDasharray="2 3"
                />
                <line
                  x1={PLOT_LEFT}
                  y1={plotMidY}
                  x2={plotRight}
                  y2={plotMidY}
                  stroke="color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)"
                  strokeWidth={1}
                  strokeDasharray="2 3"
                />
                <line
                  x1={PLOT_LEFT}
                  y1={plotBottom}
                  x2={plotRight}
                  y2={plotBottom}
                  stroke="color-mix(in srgb, var(--md-sys-color-outline-variant) 58%, transparent)"
                  strokeWidth={1}
                />

                {/* Y 轴 3 档轻量刻度 */}
                <text
                  x={PLOT_LEFT - 6}
                  y={PLOT_TOP + 3.5}
                  textAnchor="end"
                  className="text-[10px] tabular-nums"
                  fill="var(--studio-text-muted)"
                >
                  {formatAxisY(axisMax)}
                </text>
                <text
                  x={PLOT_LEFT - 6}
                  y={plotMidY + 3.5}
                  textAnchor="end"
                  className="text-[10px] tabular-nums"
                  fill="var(--studio-text-muted)"
                >
                  {formatAxisY(axisMax / 2)}
                </text>
                <text
                  x={PLOT_LEFT - 6}
                  y={plotBottom + 3.5}
                  textAnchor="end"
                  className="text-[10px] tabular-nums"
                  fill="var(--studio-text-muted)"
                >
                  {formatAxisY(0, true)}
                </text>

                {/* 平滑面积渐变与主曲线 */}
                {areaPath && <path d={areaPath} fill={`url(#${gradId})`} />}
                {linePath && (
                  <path
                    d={linePath}
                    fill="none"
                    stroke="var(--md-sys-color-primary)"
                    strokeWidth={2}
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  />
                )}

                {/* 悬停十字参考线与空心圆点 */}
                {activeHoverPoint && (
                  <g pointerEvents="none">
                    <line
                      x1={activeHoverPoint.x}
                      y1={PLOT_TOP}
                      x2={activeHoverPoint.x}
                      y2={plotBottom}
                      stroke="color-mix(in srgb, var(--md-sys-color-primary) 42%, transparent)"
                      strokeWidth={1}
                      strokeDasharray="2 2"
                    />
                    <circle
                      cx={activeHoverPoint.x}
                      cy={activeHoverPoint.y}
                      r={6}
                      fill="color-mix(in srgb, var(--md-sys-color-primary) 18%, transparent)"
                    />
                    <circle
                      cx={activeHoverPoint.x}
                      cy={activeHoverPoint.y}
                      r={3.25}
                      fill="var(--md-sys-color-surface)"
                      stroke="var(--md-sys-color-primary)"
                      strokeWidth={2}
                    />
                  </g>
                )}

                {/* X 轴时间刻度 */}
                {buckets.map((bucket, idx) => {
                  if (!visibleXIndices.has(idx)) return null;
                  const pt = points[idx];
                  if (!pt) return null;
                  const label = formatUsageAxisLabel(
                    bucket.date.split('~')[0],
                    isHourly,
                    copy.isEn
                  );
                  const anchor =
                    buckets.length <= 1
                      ? 'middle'
                      : idx === 0
                        ? 'start'
                        : idx === buckets.length - 1
                          ? 'end'
                          : 'middle';
                  return (
                    <text
                      key={`${bucket.date}-${idx}`}
                      x={pt.x}
                      y={svgH - 3}
                      textAnchor={anchor}
                      className="text-[10px] tabular-nums"
                      fill="var(--studio-text-muted)"
                    >
                      {label}
                    </text>
                  );
                })}
              </svg>
            </>
          )}
        </div>
      </div>
    </div>
  );
};
