import React, { useEffect, useMemo, useRef, useState } from 'react';
import type { UsageStats } from '../types';
import {
  calculateVisibleAxisIndices,
  prepareUsageTrendBuckets,
} from '../domain/usage/chartGeometry';
import {
  compactTokens,
  formatCnyAmount,
  formatCompactCnyAxis,
  formatCount,
  formatCurrencyTwoDecimals,
  formatShortDate,
  formatUsageAxisLabel,
} from '../domain/usage/usageNumberFormatter';
import type { usageTokenColors } from '../domain/usage/usageTokens';
import {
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

function useTrendChartSize() {
  const chartBoxRef = useRef<HTMLDivElement | null>(null);
  const [chartSize, setChartSize] = useState<{ width: number; height: number }>({
    width: 314,
    height: 62,
  });

  useEffect(() => {
    const el = chartBoxRef.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    const syncSize = () => {
      const rect = el.getBoundingClientRect();
      if (rect.width > 40 && rect.height > 28) {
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

  return { chartBoxRef, chartSize };
}

function useTrendGeometry({ stats, timeRange, cnyRate }: TrayUsageTrendTabProps, metric: TrayTrendMetric, chartSize: { width: number; height: number }) {
  const buckets = useMemo(
    () => prepareUsageTrendBuckets(stats?.daily_buckets ?? [], timeRange),
    [stats?.daily_buckets, timeRange]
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

  const svgW = Math.max(120, chartSize.width);
  const svgH = Math.max(52, chartSize.height);
  const plotRight = Math.max(PLOT_LEFT + 60, svgW - PLOT_RIGHT_PAD);
  const plotWidth = plotRight - PLOT_LEFT;
  const plotBottom = Math.max(PLOT_TOP + 24, svgH - PLOT_BOTTOM_PAD);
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
  return { buckets, rawMax, axisMax, peakIndex, svgW, svgH, plotRight, plotWidth, plotBottom,
    plotHeight, plotMidY, bars, visibleXIndices, formatAxisY };
}

type TrendGeometry = ReturnType<typeof useTrendGeometry>;

function TrendAxes({ plotRight, plotMidY, plotBottom, formatAxisY, axisMax }: TrendGeometry) {
  return (
    <>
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
        fill="var(--studio-text-secondary)"
        className="tabular-nums font-mono"
      >
        {formatAxisY(axisMax)}
      </text>
      <text
        x={PLOT_LEFT - 5}
        y={plotBottom + 3}
        textAnchor="end"
        fontSize="9"
        fill="var(--studio-text-secondary)"
        className="tabular-nums font-mono"
      >
        {formatAxisY(0, true)}
      </text>
    </>
  );
}

function TrendBars({ bars, plotHeight, peakIndex, hoverIndex }: TrendGeometry & { hoverIndex: number | null }) {
  return (
    <>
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
                fill="color-mix(in srgb, var(--md-sys-color-primary) 12%, transparent)"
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
    </>
  );
}

function TrendHeader({ copy, isEn, cnyRate, isHourly, metric, setMetric, geometry, hoverIndex }: {
  copy: TrayCopy; isEn: boolean; cnyRate: number; isHourly: boolean; metric: TrayTrendMetric;
  setMetric: (metric: TrayTrendMetric) => void; geometry: TrendGeometry; hoverIndex: number | null;
}) {
  const { buckets, rawMax, peakIndex } = geometry;
  const formatPeakBriefValue = (val: number): string => {
    if (metric === 'cost') return `¥${formatCnyAmount(val)}`;
    if (metric === 'calls')
      return isEn ? `${formatCount(Math.round(val))} reqs` : `${formatCount(Math.round(val))}次`;
    return compactTokens(val);
  };
  const activeHoverBucket =
    hoverIndex !== null && hoverIndex >= 0 && hoverIndex < buckets.length
      ? buckets[hoverIndex]
      : null;
  const peakBucket = peakIndex >= 0 && peakIndex < buckets.length ? buckets[peakIndex] : null;

  const hoverTokens = activeHoverBucket?.total_tokens ?? 0;
  const hoverCalls = activeHoverBucket?.call_count ?? 0;
  const hoverCny = (activeHoverBucket?.cost_usd ?? 0) * cnyRate;
  return (
    <div className="flex items-center justify-between gap-2 min-w-0">
      <div className="flex-1 min-w-0 flex items-center gap-1.5 text-[11px] tabular-nums truncate">
        {activeHoverBucket ? (
          <>
            <span
              className="w-1.5 h-1.5 rounded-full shrink-0"
              style={{
                backgroundColor: 'var(--studio-badge-active-dot, var(--studio-text-accent))',
              }}
            />
            <span className="font-mono font-semibold text-[var(--studio-text-primary)] shrink-0">
              {formatHoverBucketLabel(activeHoverBucket.date, isHourly, isEn)}
            </span>
            <span className="text-[var(--studio-text-muted)] shrink-0">·</span>
            <span className="font-mono font-bold text-[var(--studio-text-accent)] shrink-0">
              {metric === 'cost'
                ? `¥${formatCurrencyTwoDecimals(hoverCny)}`
                : metric === 'calls'
                  ? copy.usage.hoverCalls(formatCount(hoverCalls))
                  : compactTokens(hoverTokens)}
            </span>
            {(hoverTokens > 0 || hoverCalls > 0) && (
              <span className="font-mono text-[var(--studio-text-secondary)] truncate">
                ·{' '}
                {metric === 'cost'
                  ? compactTokens(hoverTokens)
                  : `¥${formatCnyAmount(hoverCny)}`}
              </span>
            )}
          </>
        ) : peakBucket && rawMax > 0 ? (
          <>
            <span
              className="w-1.5 h-1.5 rounded-full shrink-0"
              style={{ backgroundColor: 'var(--studio-badge-success-dot, #065F46)' }}
            />
            <span className="text-[var(--studio-text-secondary)] shrink-0">
              {isEn ? 'Peak' : '峰值'}
            </span>
            <span className="font-mono font-semibold text-[var(--studio-text-primary)] shrink-0">
              {formatHoverBucketLabel(peakBucket.date, isHourly, isEn)}
            </span>
            <span className="text-[var(--studio-text-muted)] shrink-0">·</span>
            <span className="font-mono font-bold text-[var(--studio-text-primary)] truncate">
              {formatPeakBriefValue(rawMax)}
            </span>
          </>
        ) : (
          <span className="text-[11.5px] font-semibold text-[var(--studio-text-primary)]">
            {isEn ? 'Usage Trend' : '使用趋势'}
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
              className={`px-1.5 py-0.5 rounded-[5px] text-[11px] font-medium tabular-nums transition-colors cursor-pointer whitespace-nowrap ${
                active
                  ? 'bg-[var(--md-sys-color-surface)] text-[var(--studio-text-accent)] font-semibold shadow-2xs'
                  : 'text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)]'
              }`}
            >
              {opt.label}
            </button>
          );
        })}
      </div>
    </div>
  );
}

/**
 * 交互式悬停示波趋势卡：
 * - 鼠标划过任意柱体时，顶栏像示波器一样原位回显该时段的完整明细（时段 · Tokens · 成本 · 请求次数），无需在图下重复堆叠 24 张小时卡片；
 * - 未悬停时顶栏固定展示当前周期的峰值时段与活跃时段数。
 */
export const TrayUsageTrendTab: React.FC<TrayUsageTrendTabProps> = (props) => {
  const { copy, stats, loading, bentoStyle, cnyRate, timeRange, isEn } = props;
  const [metric, setMetric] = useState<TrayTrendMetric>('tokens');
  const [hoverIndex, setHoverIndex] = useState<number | null>(null);
  const { chartBoxRef, chartSize } = useTrendChartSize();
  useEffect(() => {
    setHoverIndex(null);
  }, [timeRange, metric]);

  const isHourly = timeRange === 'today';

  const geometry = useTrendGeometry(props, metric, chartSize);
  const { buckets, bars, visibleXIndices, svgW, svgH, plotRight, plotWidth } = geometry;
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

  return (
    <div
      className="rounded-[12px] px-3 py-2 shrink-0 flex flex-col gap-1.5"
      style={bentoStyle}
    >
      {/* 顶栏：左侧示波器式联动读数区（精简双数值展示，杜绝窄栏末尾数字被截断） | 右侧维度切换 */}
      <TrendHeader {...{ copy, isEn, cnyRate, isHourly, metric, setMetric, geometry, hoverIndex }} />

      {/* 紧凑脉冲柱状图 */}
      <div ref={chartBoxRef} className="relative h-[62px] w-full overflow-hidden">
        {buckets.length === 0 ? (
          <div className="w-full h-full flex items-center justify-center text-[11px] text-[var(--studio-text-secondary)]">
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
            <TrendAxes {...geometry} />
            <TrendBars {...geometry} hoverIndex={hoverIndex} />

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
                  fill="var(--studio-text-secondary)"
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
  );
};
