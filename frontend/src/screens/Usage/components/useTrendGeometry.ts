import { useMemo, useRef } from 'react';
import type { DailyUsageBucket } from '../../../types/ipc';
import {
  appendSmoothSegments,
  calculateVisibleAxisIndices,
  prepareUsageTrendBuckets,
  type PlotPoint,
} from '../../../domain/usage/chartGeometry';
import { computeTrendBadgeLayouts, useAnimatedPlotPoints } from './useAnimatedPlotPoints';
import { PLOT_LEFT, PLOT_TOP, PLOT_BOTTOM, CHART_HEIGHT } from './trendDimensions';

interface UseTrendPointsProps {
  sourceBuckets: DailyUsageBucket[];
  containerWidth: number;
  reducedMotion: boolean;
}

function useTrendPoints({ sourceBuckets, containerWidth, reducedMotion }: UseTrendPointsProps) {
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

  return {
    values, maxValue, points, plotRight, activePoints, plotWidth, areaD, pathD,
    axisIndices
  };
}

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

  const {
    values, maxValue, points, plotRight, activePoints, plotWidth, areaD,
    pathD, axisIndices
  } = useTrendPoints({ sourceBuckets, containerWidth, reducedMotion });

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

  return {
    sourceBuckets, plotWidth, activePoints, totalTokensInTrend, maxValue, plotRight,
    areaD, pathD, peakIndex, badges, axisIndices
  };
}
