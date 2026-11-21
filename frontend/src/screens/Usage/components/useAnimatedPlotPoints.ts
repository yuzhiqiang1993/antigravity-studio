import { useEffect, useRef, useState } from 'react';
import type { DailyUsageBucket } from '../../../types/ipc';
import type { PlotPoint } from '../../../domain/usage/chartGeometry';
import { formatTokens } from '../../../domain/usage/usageNumberFormatter';

export interface BadgeLayout {
  index: number;
  left: number;
  top: number;
  width: number;
  height: number;
  text: string;
  isPeak: boolean;
}

/**
 * 水平碰撞检测与关键转折点气泡筛选（仅依赖静态目标点 x 坐标，与纵向补间帧解耦）。
 */
export function computeTrendBadgeLayouts(params: {
  points: PlotPoint[];
  sourceBuckets: DailyUsageBucket[];
  peakIndex: number | null;
  isEnglish: boolean;
  plotLeft: number;
  plotRight: number;
  plotTop: number;
}): BadgeLayout[] {
  const { points, sourceBuckets, peakIndex, isEnglish, plotLeft, plotRight, plotTop } = params;
  if (points.length === 0) return [];

  const activeIndices = sourceBuckets
    .map((b, idx) => ({ idx, tokens: b.total_tokens ?? 0 }))
    .filter((item) => item.tokens > 0)
    .sort((a, b) => b.tokens - a.tokens)
    .map((item) => item.idx);

  const occupiedRanges: { start: number; end: number }[] = [];
  const result: BadgeLayout[] = [];

  for (const idx of activeIndices) {
    const pt = points[idx];
    const bucket = sourceBuckets[idx];
    if (!pt || !bucket) continue;

    const isPeak = idx === peakIndex;
    const text = formatTokens(bucket.total_tokens ?? 0, isEnglish);
    const badgeW = Math.max(
      isPeak ? 50 : 42,
      Math.round(text.length * (isPeak ? 6.8 : 6.2) + (isPeak ? 14 : 10)),
    );
    const badgeH = isPeak ? 20 : 18;

    const badgeLeft = Math.max(plotLeft, Math.min(plotRight - badgeW, pt.x - badgeW / 2));
    const badgeRight = badgeLeft + badgeW;
    const clearance = 4;
    const candidateRange = { start: badgeLeft - clearance, end: badgeRight + clearance };

    const collides = occupiedRanges.some(
      (r) => candidateRange.start < r.end && candidateRange.end > r.start,
    );

    if (!collides) {
      occupiedRanges.push(candidateRange);
      const badgeTop = Math.max(plotTop, pt.y - badgeH - 8);
      result.push({
        index: idx,
        left: badgeLeft,
        top: badgeTop,
        width: badgeW,
        height: badgeH,
        text,
        isPeak,
      });
    }
  }

  return result;
}

/**
 * 曲线纵向补间动画 Hook：
 * 初次加载从基线升起，切换数据从前一组点平滑重采样过渡，尊重 reducedMotion。
 */
export function useAnimatedPlotPoints(
  points: PlotPoint[],
  plotBottom: number,
  reducedMotion: boolean,
): PlotPoint[] {
  const [displayPoints, setDisplayPoints] = useState<PlotPoint[]>([]);
  const animRef = useRef<number | null>(null);
  const prevPointsRef = useRef<PlotPoint[]>([]);

  useEffect(() => {
    if (points.length === 0) {
      setDisplayPoints([]);
      prevPointsRef.current = [];
      return;
    }

    if (reducedMotion) {
      setDisplayPoints(points);
      prevPointsRef.current = points;
      return;
    }

    const prev = prevPointsRef.current;
    if (prev === points) return;
    if (prev.length === 0) {
      const startY = plotBottom;
      const startTime = performance.now();
      const duration = 380;

      const step = (now: number) => {
        const progress = Math.min(1, (now - startTime) / duration);
        const ease = 1 - Math.pow(1 - progress, 3);
        const current = points.map((p) => ({
          ...p,
          y: startY - (startY - p.y) * ease,
        }));
        prevPointsRef.current = current;
        setDisplayPoints(current);
        if (progress < 1) {
          animRef.current = requestAnimationFrame(step);
        } else {
          prevPointsRef.current = points;
          setDisplayPoints(points);
        }
      };
      animRef.current = requestAnimationFrame(step);
      return () => {
        if (animRef.current != null) cancelAnimationFrame(animRef.current);
      };
    }

    const resampledPrevY = points.map((_, i) => {
      const u = points.length > 1 ? i / (points.length - 1) : 0.5;
      const prevIdx = u * (prev.length - 1);
      const low = Math.floor(prevIdx);
      const high = Math.min(prev.length - 1, Math.ceil(prevIdx));
      const frac = prevIdx - low;
      const yLow = prev[low]?.y ?? plotBottom;
      const yHigh = prev[high]?.y ?? plotBottom;
      return yLow + (yHigh - yLow) * frac;
    });

    const startTime = performance.now();
    const duration = 300;

    const step = (now: number) => {
      const progress = Math.min(1, (now - startTime) / duration);
      const ease = 1 - Math.pow(1 - progress, 3);
      const current = points.map((p, i) => ({
        ...p,
        y: resampledPrevY[i] + (p.y - resampledPrevY[i]) * ease,
      }));
      prevPointsRef.current = current;
      setDisplayPoints(current);
      if (progress < 1) {
        animRef.current = requestAnimationFrame(step);
      } else {
        prevPointsRef.current = points;
        setDisplayPoints(points);
      }
    };
    animRef.current = requestAnimationFrame(step);
    return () => {
      if (animRef.current != null) cancelAnimationFrame(animRef.current);
    };
  }, [points, plotBottom, reducedMotion]);

  return !reducedMotion && displayPoints.length > 0 ? displayPoints : points;
}
