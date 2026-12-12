import { useMemo, useRef } from 'react';
import type { DailyUsageBucket } from '../../../types/ipc';
import {
  appendSmoothSegments,
  buildTrendPlot,
  computeTrendBadgeLayouts,
  calculateVisibleAxisIndices,
  prepareUsageTrendBuckets,
  type PlotPoint,
} from '../../../domain/usage/chartGeometry';
import { useAnimatedPlotPoints } from './useAnimatedPlotPoints';
import { PLOT_LEFT, PLOT_TOP, PLOT_BOTTOM, CHART_TOP } from './trendDimensions';

interface UseTrendGeometryProps {
  buckets: DailyUsageBucket[];
  timeRange: string;
  containerWidth: number;
  reducedMotion: boolean;
  isEnglish: boolean;
}

export function useTrendGeometry({
  buckets,
  timeRange,
  containerWidth,
  reducedMotion,
  isEnglish,
}: UseTrendGeometryProps) {
  const sourceBuckets = useMemo(
    () => prepareUsageTrendBuckets(buckets, timeRange),
    [buckets, timeRange],
  );

  const values = useMemo(() => sourceBuckets.map((b) => b.total_tokens ?? 0), [sourceBuckets]);
  const plotRight = Math.max(PLOT_LEFT + 100, containerWidth - 16);
  const plotWidth = plotRight - PLOT_LEFT;
  const stablePointsRef = useRef<PlotPoint[]>([]);
  const { points, maxValue, peakIndex, totalTokensInTrend } = useMemo(() => {
    const plot = buildTrendPlot(values, PLOT_LEFT, plotRight, CHART_TOP, PLOT_BOTTOM);
    const prev = stablePointsRef.current;
    // 刷新后坐标未变化时复用点集，避免重启动画。
    if (prev.length === plot.points.length && plot.points.every(
      (point, i) => Math.abs(point.x - prev[i].x) < 0.01 && Math.abs(point.y - prev[i].y) < 0.01,
    )) {
      return { ...plot, points: prev };
    }
    stablePointsRef.current = plot.points;
    return plot;
  }, [values, plotRight]);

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
      return `${pathD} L ${plotRight} ${PLOT_BOTTOM} L ${PLOT_LEFT} ${PLOT_BOTTOM} Z`;
    }
    const last = activePoints[activePoints.length - 1];
    const first = activePoints[0];
    return `${pathD} L ${last.x} ${PLOT_BOTTOM} L ${first.x} ${PLOT_BOTTOM} Z`;
  }, [pathD, activePoints, plotRight]);

  const axisIndices = useMemo(
    () => calculateVisibleAxisIndices(sourceBuckets.length, plotWidth, 76),
    [sourceBuckets.length, plotWidth],
  );

  // 水平碰撞计算仅依赖静态 points（与纵向补间帧解耦），渲染时再跟随 activePoints 纵向 y
  const staticBadges = useMemo(
    () =>
      computeTrendBadgeLayouts({
        points,
        values,
        peakIndex,
        isEnglish,
        plotLeft: PLOT_LEFT,
        plotRight,
        plotTop: PLOT_TOP,
      }),
    [points, values, peakIndex, isEnglish, plotRight],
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

  return {
    sourceBuckets, plotWidth, activePoints, totalTokensInTrend, maxValue, plotRight,
    areaD, pathD, peakIndex, badges, axisIndices
  };
}
