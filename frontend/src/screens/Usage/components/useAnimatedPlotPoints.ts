import { useEffect, useRef, useState } from 'react';
import type { PlotPoint } from '../../../domain/usage/chartGeometry';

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
  const prevPointsRef = useRef<PlotPoint[]>([]);

  useEffect(() => {
    const prev = prevPointsRef.current;
    if (prev === points) return;
    if (reducedMotion || points.length === 0) {
      prevPointsRef.current = points;
      setDisplayPoints(points);
      return;
    }

    const duration = prev.length === 0 ? 380 : 300;
    const startY = points.map((_, i) => {
      if (prev.length === 0) return plotBottom;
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
    const step = (now: number) => {
      const progress = Math.min(1, (now - startTime) / duration);
      const ease = 1 - Math.pow(1 - progress, 3);
      const current = progress === 1 ? points : points.map((p, i) => ({
        ...p,
        y: startY[i] + (p.y - startY[i]) * ease,
      }));
      prevPointsRef.current = current;
      setDisplayPoints(current);
      if (progress < 1) frame = requestAnimationFrame(step);
    };
    let frame = requestAnimationFrame(step);
    return () => cancelAnimationFrame(frame);
  }, [points, plotBottom, reducedMotion]);

  return !reducedMotion && displayPoints.length > 0 ? displayPoints : points;
}
