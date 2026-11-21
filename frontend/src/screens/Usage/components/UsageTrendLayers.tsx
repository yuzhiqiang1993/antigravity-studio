import type { useTrendGeometry } from './useTrendGeometry';
import type { BadgeLayout } from './useAnimatedPlotPoints';
import React from 'react';
import type { DailyUsageBucket } from '../../../types/ipc';
import { formatTokens, formatUsageAxisLabel } from '../../../domain/usage/usageNumberFormatter';
import { type PlotPoint } from '../../../domain/usage/chartGeometry';
import {
  VIEW_H,
  PLOT_LEFT,
  PLOT_TOP,
  CHART_TOP,
  PLOT_BOTTOM,
  CHART_HEIGHT,
} from './trendDimensions';

interface TrendGridProps {
  totalTokensInTrend: number;
  maxValue: number;
  isEnglish: boolean;
  isDark: boolean;
  plotRight: number;
}

function TrendGrid({ totalTokensInTrend, maxValue, isEnglish, isDark, plotRight }: TrendGridProps) {
  const labelText23 = totalTokensInTrend > 0 ? formatTokens(Math.round(maxValue * (2.0 / 3.0)), isEnglish) : '';
  const labelText13 = totalTokensInTrend > 0 ? formatTokens(Math.round(maxValue * (1.0 / 3.0)), isEnglish) : '';

  const yLine23 = CHART_TOP + CHART_HEIGHT / 3;
  const yLine13 = CHART_TOP + (CHART_HEIGHT * 2) / 3;

  return (
    <>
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
    </>
  );
}

interface TrendCurveProps {
  selectedPoint: PlotPoint | null;
  isDark: boolean;
  areaD: string;
  pathD: string;
  activePoints: PlotPoint[];
  sourceBuckets: DailyUsageBucket[];
  peakIndex: number | null;
  selectedIndex: number | null;
}

function TrendCurve({
  selectedPoint,
  isDark,
  areaD,
  pathD,
  activePoints,
  sourceBuckets,
  peakIndex,
  selectedIndex,
}: TrendCurveProps) {
  return (
    <>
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
    </>
  );
}

interface TrendBadgesProps {
  badges: BadgeLayout[];
  isDark: boolean;
}

function TrendBadges({ badges, isDark }: TrendBadgesProps) {
  return (
    <>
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
    </>
  );
}

interface TrendAxisLabelsProps {
  sourceBuckets: DailyUsageBucket[];
  axisIndices: Set<number>;
  activePoints: PlotPoint[];
  selectedIndex: number | null;
  isHourlyTrend: boolean;
  isEnglish: boolean;
}

export function TrendAxisLabels({
  sourceBuckets,
  axisIndices,
  activePoints,
  selectedIndex,
  isHourlyTrend,
  isEnglish,
}: TrendAxisLabelsProps) {
  return (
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
  );
}

interface TrendPlotProps {
  geometry: ReturnType<typeof useTrendGeometry>;
  svgRef: React.RefObject<SVGSVGElement | null>;
  containerWidth: number;
  isEnglish: boolean;
  isDark: boolean;
  selectedPoint: PlotPoint | null;
  selectedIndex: number | null;
}

export function TrendPlot({
  geometry,
  svgRef,
  containerWidth,
  isEnglish,
  isDark,
  selectedPoint,
  selectedIndex,
}: TrendPlotProps) {
  const { maxValue, totalTokensInTrend, plotRight, areaD, pathD, activePoints, sourceBuckets, peakIndex, badges } = geometry;
  return (
    <svg
      ref={svgRef}
      viewBox={`0 0 ${containerWidth} ${VIEW_H}`}
      className="w-full cursor-crosshair overflow-visible block"
      style={{ height: VIEW_H }}
    >
      <TrendGrid
        totalTokensInTrend={totalTokensInTrend}
        maxValue={maxValue}
        isEnglish={isEnglish}
        isDark={isDark}
        plotRight={plotRight}
      />

      <TrendCurve
        selectedPoint={selectedPoint}
        isDark={isDark}
        areaD={areaD}
        pathD={pathD}
        activePoints={activePoints}
        sourceBuckets={sourceBuckets}
        peakIndex={peakIndex}
        selectedIndex={selectedIndex}
      />

      <TrendBadges badges={badges} isDark={isDark} />
    </svg>
  );
}
