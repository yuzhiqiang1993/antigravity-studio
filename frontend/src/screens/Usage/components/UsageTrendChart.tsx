import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from '../../../i18n';
import { useReducedMotion } from '../../../hooks/useReducedMotion';
import type { DailyUsageBucket } from '../../../types/ipc';
import { formatTokens } from '../../../domain/usage/usageNumberFormatter';
import { TooltipTokens } from '../../../domain/usage/usageTokens';
import { type PlotPoint } from '../../../domain/usage/chartGeometry';
import { UsageTrendTooltip } from './UsageTrendTooltip';
import { PLOT_LEFT } from './trendDimensions';
import { TrendAxisLabels, TrendPlot } from './UsageTrendLayers';
import { useTrendGeometry } from './useTrendGeometry';

export type TrendBucket = DailyUsageBucket;

interface UsageTrendChartProps {
  buckets: TrendBucket[];
  isDark?: boolean;
  timeRange?: string;
  costsIncomplete?: boolean;
}

export const UsageTrendChart: React.FC<UsageTrendChartProps> = ({
  buckets,
  isDark = false,
  timeRange = '7d',
}) => {
  const { s, language } = useTranslation();
  const reducedMotion = useReducedMotion();
  const isEnglish = language === 'en-US';
  const { containerWidth, svgRef, cachedSvgLeftRef, containerRef } = useTrendViewport();
  const [selectedIndex, setSelectedIndex] = useState<number | null>(null);

  const isHourlyTrend = timeRange === 'today' || timeRange === '1d' || timeRange === '24h';

  const geometry = useTrendGeometry({ buckets, timeRange, containerWidth, reducedMotion, isEnglish });
  const { sourceBuckets, plotWidth, activePoints, totalTokensInTrend, axisIndices } = geometry;

  const {
    handlePointerEnter, handlePointerMove, selectedPoint, selectedBucket,
    tooltipLayout
  } = useTrendPointer({
    svgRef, cachedSvgLeftRef, sourceBuckets, plotWidth, setSelectedIndex,
    selectedIndex, activePoints, containerWidth
  });

  if (sourceBuckets.length === 0) {
    return (
      <div
        className="w-full rounded-2xl border p-5 select-none"
        style={{
          background: isDark
            ? 'color-mix(in srgb, var(--md-sys-color-surface-container, #111827) 80%, transparent)'
            : 'color-mix(in srgb, var(--md-sys-color-surface-container-high, #FFFFFF) 88%, transparent)',
          borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
        }}
      >
        <div className="text-xs text-[var(--studio-text-muted)] text-center py-12">
          {s.usageTrendChartEmpty || '当前时间范围暂无 Token 消耗数据'}
        </div>
      </div>
    );
  }

  return (
    <div
      ref={containerRef}
      className="relative w-full rounded-2xl border p-5 select-none shadow-sm transition-all"
      style={{
        background: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container, #111827) 80%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-container-high, #FFFFFF) 88%, transparent)',
        borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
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
        <TrendPlot
          geometry={geometry}
          svgRef={svgRef}
          containerWidth={containerWidth}
          isDark={isDark}
          isEnglish={isEnglish}
          selectedPoint={selectedPoint}
          selectedIndex={selectedIndex}
        />

        <TrendAxisLabels
          sourceBuckets={sourceBuckets}
          axisIndices={axisIndices}
          activePoints={activePoints}
          selectedIndex={selectedIndex}
          isHourlyTrend={isHourlyTrend}
          isEnglish={isEnglish}
        />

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

function useTrendViewport() {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const svgRef = useRef<SVGSVGElement | null>(null);
  const cachedSvgLeftRef = useRef<number | null>(null);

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

  return { containerWidth, svgRef, cachedSvgLeftRef, containerRef };
}

interface UseTrendPointerProps {
  svgRef: React.RefObject<SVGSVGElement | null>;
  cachedSvgLeftRef: React.RefObject<number | null>;
  sourceBuckets: DailyUsageBucket[];
  plotWidth: number;
  setSelectedIndex: React.Dispatch<React.SetStateAction<number | null>>;
  selectedIndex: number | null;
  activePoints: PlotPoint[];
  containerWidth: number;
}

function useTrendPointer({
  svgRef,
  cachedSvgLeftRef,
  sourceBuckets,
  plotWidth,
  setSelectedIndex,
  selectedIndex,
  activePoints,
  containerWidth,
}: UseTrendPointerProps) {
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

  return { handlePointerEnter, handlePointerMove, selectedPoint, selectedBucket, tooltipLayout };
}
