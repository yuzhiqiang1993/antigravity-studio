import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from '../../../i18n';
import { useReducedMotion } from '../../../hooks/useReducedMotion';
import type { DailyUsageBucket } from '../../../types/ipc';
import { formatTokens, formatUsageAxisLabel } from '../../../domain/usage/usageNumberFormatter';
import { TooltipTokens } from '../../../domain/usage/usageTokens';
import {
  appendSmoothSegments,
  calculateVisibleAxisIndices,
  prepareUsageTrendBuckets,
  type PlotPoint,
} from '../../../domain/usage/chartGeometry';
import {
  computeTrendBadgeLayouts,
  useAnimatedPlotPoints,
} from './useAnimatedPlotPoints';
import { UsageTrendTooltip } from './UsageTrendTooltip';

export type TrendBucket = DailyUsageBucket;

interface UsageTrendChartProps {
  buckets: TrendBucket[];
  isDark?: boolean;
  timeRange?: string;
  costsIncomplete?: boolean;
}

const VIEW_H = 220;
const PLOT_LEFT = 16;
const PLOT_TOP = 12;
const CHART_TOP = PLOT_TOP + 28; // 40px
const PLOT_BOTTOM = 208;
const CHART_HEIGHT = PLOT_BOTTOM - CHART_TOP; // 168px

export const UsageTrendChart: React.FC<UsageTrendChartProps> = ({
  buckets,
  isDark = false,
  timeRange = '7d',
}) => {
  const { s, language } = useTranslation();
  const reducedMotion = useReducedMotion();
  const isEnglish = language === 'en-US';
  const containerRef = useRef<HTMLDivElement | null>(null);
  const svgRef = useRef<SVGSVGElement | null>(null);
  const cachedSvgLeftRef = useRef<number | null>(null);
  const [selectedIndex, setSelectedIndex] = useState<number | null>(null);
  const [containerWidth, setContainerWidth] = useState<number>(800);

  useEffect(() => {
    if (!containerRef.current) return;
    const updateWidth = () => {
      cachedSvgLeftRef.current = null;
      if (containerRef.current) {
        const w = containerRef.current.clientWidth - 40;
        if (w > 100) setContainerWidth(w);
      }
    };
    updateWidth();
    const ro = new ResizeObserver(updateWidth);
    ro.observe(containerRef.current);
    return () => ro.disconnect();
  }, []);

  const isHourlyTrend = timeRange === 'today' || timeRange === '1d' || timeRange === '24h';

  const sourceBuckets = useMemo(
    () => prepareUsageTrendBuckets(buckets, timeRange),
    [buckets, timeRange],
  );

  const values = useMemo(() => sourceBuckets.map((b) => b.total_tokens ?? 0), [sourceBuckets]);
  const maxValue = useMemo(() => Math.max(1, ...values), [values]);

  const plotRight = Math.max(PLOT_LEFT + 100, containerWidth - 16);
  const plotWidth = plotRight - PLOT_LEFT;

  const stablePointsRef = useRef<PlotPoint[]>([]);
  const points = useMemo(() => {
    if (sourceBuckets.length === 0) {
      stablePointsRef.current = [];
      return [];
    }
    const count = sourceBuckets.length;
    const stepX = count > 1 ? plotWidth / (count - 1) : 0;
    const nextPoints = values.map((v, idx) => {
      const safe = Math.max(0, v);
      const x = count <= 1 ? (PLOT_LEFT + plotRight) / 2 : PLOT_LEFT + idx * stepX;
      const ratio = safe / maxValue;
      const y = PLOT_BOTTOM - ratio * CHART_HEIGHT;
      return { x, y, index: idx };
    });
    const prevStable = stablePointsRef.current;
    if (
      prevStable.length === nextPoints.length &&
      nextPoints.every(
        (p, i) => Math.abs(p.x - prevStable[i].x) < 0.01 && Math.abs(p.y - prevStable[i].y) < 0.01,
      )
    ) {
      return prevStable;
    }
    stablePointsRef.current = nextPoints;
    return nextPoints;
  }, [sourceBuckets.length, values, maxValue, plotWidth, plotRight]);

  const activePoints = useAnimatedPlotPoints(points, PLOT_BOTTOM, reducedMotion);

  const pathD = useMemo(() => {
    if (activePoints.length === 0) return '';
    if (activePoints.length === 1) {
      return `M ${PLOT_LEFT} ${activePoints[0].y} L ${plotRight} ${activePoints[0].y}`;
    }
    return appendSmoothSegments(activePoints);
  }, [activePoints, plotRight]);

  const areaD = useMemo(() => {
    if (activePoints.length === 0) return '';
    if (activePoints.length === 1) {
      return `M ${PLOT_LEFT} ${activePoints[0].y} L ${plotRight} ${activePoints[0].y} L ${plotRight} ${PLOT_BOTTOM} L ${PLOT_LEFT} ${PLOT_BOTTOM} Z`;
    }
    const last = activePoints[activePoints.length - 1];
    const first = activePoints[0];
    return `${pathD} L ${last.x} ${PLOT_BOTTOM} L ${first.x} ${PLOT_BOTTOM} Z`;
  }, [pathD, activePoints, plotRight]);

  const axisIndices = useMemo(
    () => calculateVisibleAxisIndices(sourceBuckets.length, plotWidth, 76),
    [sourceBuckets.length, plotWidth],
  );

  const totalTokensInTrend = useMemo(
    () => sourceBuckets.reduce((acc, b) => acc + (b.total_tokens ?? 0), 0),
    [sourceBuckets],
  );

  const peakIndex = useMemo(() => {
    if (values.length === 0 || maxValue <= 0 || totalTokensInTrend <= 0) return null;
    let maxIdx = 0;
    let maxV = -1;
    values.forEach((v, idx) => {
      if (v > maxV) {
        maxV = v;
        maxIdx = idx;
      }
    });
    return maxV > 0 ? maxIdx : null;
  }, [values, maxValue, totalTokensInTrend]);

  // 水平碰撞计算仅依赖静态 points（与纵向补间帧解耦），渲染时再跟随 activePoints 纵向 y
  const staticBadges = useMemo(
    () =>
      computeTrendBadgeLayouts({
        points,
        sourceBuckets,
        peakIndex,
        isEnglish,
        plotLeft: PLOT_LEFT,
        plotRight,
        plotTop: PLOT_TOP,
      }),
    [points, sourceBuckets, peakIndex, isEnglish, plotRight],
  );

  const badges = useMemo(
    () =>
      staticBadges.map((b) => {
        const pt = activePoints[b.index];
        return pt
          ? { ...b, top: Math.max(PLOT_TOP, pt.y - b.height - 8) }
          : b;
      }),
    [staticBadges, activePoints],
  );

  const handlePointerEnter = useCallback(() => {
    if (svgRef.current) {
      cachedSvgLeftRef.current = svgRef.current.getBoundingClientRect().left;
    }
  }, []);

  const handlePointerMove = useCallback(
    (e: React.PointerEvent) => {
      const svg = svgRef.current;
      if (!svg || sourceBuckets.length === 0) return;
      if (cachedSvgLeftRef.current === null) {
        cachedSvgLeftRef.current = svg.getBoundingClientRect().left;
      }
      const localX = e.clientX - cachedSvgLeftRef.current - PLOT_LEFT;
      if (localX < 0 || localX > plotWidth) {
        setSelectedIndex(null);
        return;
      }
      const stepX = sourceBuckets.length > 1 ? plotWidth / (sourceBuckets.length - 1) : 0;
      const idx = Math.max(0, Math.min(sourceBuckets.length - 1, Math.round(localX / (stepX || 1))));
      setSelectedIndex(idx);
    },
    [sourceBuckets.length, plotWidth],
  );

  const selectedBucket = selectedIndex != null ? sourceBuckets[selectedIndex] : null;
  const selectedPoint: PlotPoint | null =
    selectedIndex != null ? activePoints[selectedIndex] ?? null : null;

  const tooltipLayout = useMemo(() => {
    if (!selectedPoint) return null;
    const tooltipW = TooltipTokens.width;
    const anchorX = selectedPoint.x;
    const leftOffset = Math.max(12, Math.min(containerWidth - tooltipW - 12, anchorX - tooltipW / 2));
    const arrowOffsetX = Math.max(8, Math.min(tooltipW - 8 - 10, anchorX - leftOffset - 5));
    return {
      left: leftOffset,
      arrowOffset: arrowOffsetX,
    };
  }, [selectedPoint, containerWidth]);

  if (sourceBuckets.length === 0) {
    return (
      <div
        className="w-full rounded-2xl border p-5 select-none"
        style={{
          background: isDark ? 'rgba(30, 41, 59, 0.6)' : 'rgba(255, 255, 255, 0.95)',
          borderColor: isDark ? 'rgba(255, 255, 255, 0.08)' : 'rgba(15, 23, 42, 0.08)',
        }}
      >
        <div className="text-xs text-[var(--studio-text-muted)] text-center py-12">
          {s.usageTrendChartEmpty || '当前时间范围暂无 Token 消耗数据'}
        </div>
      </div>
    );
  }

  const labelText23 = totalTokensInTrend > 0 ? formatTokens(Math.round(maxValue * (2.0 / 3.0)), isEnglish) : '';
  const labelText13 = totalTokensInTrend > 0 ? formatTokens(Math.round(maxValue * (1.0 / 3.0)), isEnglish) : '';

  const yLine23 = CHART_TOP + CHART_HEIGHT / 3;
  const yLine13 = CHART_TOP + (CHART_HEIGHT * 2) / 3;

  return (
    <div
      ref={containerRef}
      className="relative w-full rounded-2xl border p-5 select-none shadow-sm transition-all"
      style={{
        background: isDark ? 'rgba(30, 41, 59, 0.6)' : 'rgba(255, 255, 255, 0.95)',
        borderColor: isDark ? 'rgba(255, 255, 255, 0.08)' : 'rgba(15, 23, 42, 0.08)',
        backdropFilter: 'blur(8px)',
      }}
      onPointerEnter={handlePointerEnter}
      onPointerMove={handlePointerMove}
      onPointerLeave={() => {
        cachedSvgLeftRef.current = null;
        setSelectedIndex(null);
      }}
    >
      <div className="flex items-center justify-between mb-2">
        <h4 className="text-sm font-bold text-[var(--studio-text-primary)]">
          {isHourlyTrend
            ? s.usageHourlyTrendChartTitle || '每小时消耗走势'
            : s.usageTrendChartTitle || '每日消耗走势'}
        </h4>

        <div
          className="flex items-center gap-2 text-xs font-semibold"
          style={{ color: 'var(--studio-text-accent, #075985)' }}
        >
          <span>
            {s.usageTokensCount
              ? s.usageTokensCount.replace('$tokens', formatTokens(totalTokensInTrend, isEnglish))
              : `${formatTokens(totalTokensInTrend, isEnglish)} Tokens`}
          </span>
        </div>
      </div>

      <div className="relative w-full">
        <svg
          ref={svgRef}
          viewBox={`0 0 ${containerWidth} ${VIEW_H}`}
          className="w-full cursor-crosshair overflow-visible block"
          style={{ height: VIEW_H }}
        >
          <defs>
            <linearGradient id="usage-area-gradient" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor="var(--md-sys-color-primary, #0284c7)" stopOpacity={isDark ? 0.32 : 0.22} />
              <stop offset="95%" stopColor="var(--md-sys-color-primary, #0284c7)" stopOpacity={0.01} />
            </linearGradient>
          </defs>

          <line
            x1={PLOT_LEFT}
            y1={CHART_TOP}
            x2={plotRight}
            y2={CHART_TOP}
            stroke={isDark ? 'rgba(255,255,255,0.06)' : 'rgba(15,23,42,0.06)'}
            strokeDasharray="4 4"
          />

          <line
            x1={PLOT_LEFT}
            y1={yLine23}
            x2={plotRight}
            y2={yLine23}
            stroke={isDark ? 'rgba(255,255,255,0.06)' : 'rgba(15,23,42,0.06)'}
            strokeDasharray="4 4"
          />
          <text
            x={PLOT_LEFT + 4}
            y={yLine23 - 3}
            fill="var(--studio-text-muted, #4B5B70)"
            fontSize="10"
            fontFamily="monospace"
          >
            {labelText23}
          </text>

          <line
            x1={PLOT_LEFT}
            y1={yLine13}
            x2={plotRight}
            y2={yLine13}
            stroke={isDark ? 'rgba(255,255,255,0.06)' : 'rgba(15,23,42,0.06)'}
            strokeDasharray="4 4"
          />
          <text
            x={PLOT_LEFT + 4}
            y={yLine13 - 3}
            fill="var(--studio-text-muted, #4B5B70)"
            fontSize="10"
            fontFamily="monospace"
          >
            {labelText13}
          </text>

          <line
            x1={PLOT_LEFT}
            y1={PLOT_BOTTOM}
            x2={plotRight}
            y2={PLOT_BOTTOM}
            stroke={isDark ? 'rgba(255,255,255,0.14)' : 'rgba(15,23,42,0.14)'}
            strokeWidth="1"
          />

          {selectedPoint && (
            <>
              <rect
                x={selectedPoint.x - 16}
                y={PLOT_TOP}
                width={32}
                height={PLOT_BOTTOM - PLOT_TOP}
                fill="var(--md-sys-color-primary, #0284c7)"
                fillOpacity={isDark ? 0.08 : 0.05}
                rx="4"
              />
              <line
                x1={selectedPoint.x}
                y1={PLOT_TOP}
                x2={selectedPoint.x}
                y2={PLOT_BOTTOM}
                stroke="var(--md-sys-color-primary, #0284c7)"
                strokeOpacity="0.50"
                strokeDasharray="4 4"
                strokeWidth="1.2"
              />
            </>
          )}

          {areaD && <path d={areaD} fill="url(#usage-area-gradient)" />}

          {pathD && (
            <path
              d={pathD}
              fill="none"
              stroke="var(--md-sys-color-primary, #0284c7)"
              strokeWidth={2}
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          )}

          {activePoints.map((pt, idx) => {
            const bucket = sourceBuckets[idx];
            if (!bucket || (bucket.total_tokens ?? 0) <= 0) return null;
            const isPeak = idx === peakIndex;
            const isSelected = idx === selectedIndex;

            if (isPeak || isSelected) {
              return (
                <g key={`pt-${idx}`}>
                  <circle
                    cx={pt.x}
                    cy={pt.y}
                    r={6}
                    fill="var(--md-sys-color-primary, #0284c7)"
                    fillOpacity={0.25}
                  />
                  <circle cx={pt.x} cy={pt.y} r={4} fill="#ffffff" />
                  <circle
                    cx={pt.x}
                    cy={pt.y}
                    r={4}
                    fill="none"
                    stroke="var(--md-sys-color-primary, #0284c7)"
                    strokeWidth={2}
                  />
                </g>
              );
            }

            return (
              <g key={`pt-${idx}`}>
                <circle cx={pt.x} cy={pt.y} r={2.5} fill="#ffffff" />
                <circle
                  cx={pt.x}
                  cy={pt.y}
                  r={2.5}
                  fill="none"
                  stroke="var(--md-sys-color-primary, #0284c7)"
                  strokeWidth={1.5}
                />
              </g>
            );
          })}

          {badges.map((b) => (
            <g key={`badge-${b.index}`} className="transition-all duration-150">
              <rect
                x={b.left}
                y={b.top}
                width={b.width}
                height={b.height}
                rx={b.isPeak ? 6 : 4}
                fill={isDark ? '#1e293b' : '#ffffff'}
                fillOpacity={0.96}
              />
              <rect
                x={b.left}
                y={b.top}
                width={b.width}
                height={b.height}
                rx={b.isPeak ? 6 : 4}
                fill="var(--md-sys-color-primary, #0284c7)"
                fillOpacity={b.isPeak ? 0.18 : 0.10}
              />
              <rect
                x={b.left}
                y={b.top}
                width={b.width}
                height={b.height}
                rx={b.isPeak ? 6 : 4}
                fill="none"
                stroke="var(--md-sys-color-primary, #0284c7)"
                strokeWidth={b.isPeak ? 2 : 1}
                strokeOpacity={b.isPeak ? 0.65 : 0.40}
              />
              <text
                x={b.left + b.width / 2}
                y={b.top + b.height / 2 + 3.5}
                textAnchor="middle"
                fill="var(--studio-text-accent, #075985)"
                fontSize="11"
                fontFamily="system-ui, sans-serif"
                fontWeight={b.isPeak ? '700' : '600'}
              >
                {b.text}
              </text>
            </g>
          ))}
        </svg>

        <div className="relative w-full h-11 mt-1">
          {sourceBuckets.map((b, idx) => {
            if (!axisIndices.has(idx)) return null;
            const pt = activePoints[idx];
            if (!pt) return null;
            const isHighlighted = selectedIndex === idx;
            const label = formatUsageAxisLabel(b.date, isHourlyTrend, isEnglish);
            const tokenVal = b.total_tokens ?? 0;

            return (
              <div
                key={b.date + idx}
                className="absolute top-0 -translate-x-1/2 flex flex-col items-center select-none"
                style={{ left: `${pt.x}px`, width: 76 }}
              >
                <span
                  className={`text-[11px] font-mono leading-tight transition-colors ${
                    isHighlighted ? 'font-bold' : 'font-medium text-[var(--studio-text-muted)]'
                  }`}
                  style={isHighlighted ? { color: 'var(--studio-text-accent, #075985)' } : undefined}
                  title={b.date}
                >
                  {label}
                </span>

                <span
                  className={`text-[11px] font-mono leading-tight mt-0.5 transition-colors ${
                    isHighlighted
                      ? 'font-extrabold'
                      : tokenVal > 0
                        ? 'font-semibold text-[var(--studio-text-primary)]'
                        : 'text-[var(--studio-text-muted)]'
                  }`}
                  style={isHighlighted ? { color: 'var(--studio-text-accent, #075985)' } : undefined}
                >
                  {formatTokens(tokenVal, isEnglish)}
                </span>
              </div>
            );
          })}
        </div>

        {selectedBucket && tooltipLayout && (
          <UsageTrendTooltip
            bucket={selectedBucket}
            left={tooltipLayout.left}
            arrowOffset={tooltipLayout.arrowOffset}
            s={s}
          />
        )}
      </div>
    </div>
  );
};
