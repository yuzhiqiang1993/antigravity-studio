import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from '../../../i18n';
import { useReducedMotion } from '../../../hooks/useReducedMotion';
import type { DailyUsageBucket } from '../../../mygo';
import { formatTokens, formatUsdAmount, formatUsageAxisLabel, formatCount } from '../lib/usageNumberFormatter';
import { TooltipTokens } from '../lib/usageTokens';
import {
  appendSmoothSegments,
  calculateVisibleAxisIndices,
  prepareUsageTrendBuckets,
  type PlotPoint,
} from '../lib/chartGeometry';

/**
 * 每日/每小时消耗走势平滑面积图。
 *
 * 1:1 严格对齐 CMP `UsageTrendChart.kt` + `FloatingTrendTooltip.kt`：
 * - 动态自适应卡片物理宽度（ResizeObserver），SVG 坐标与物理像素 1:1 杜绝变形拉伸；
 * - 绝对坐标系闭环：path 与 area 完全一致，彻底消除幽灵双峰与位移断层；
 * - 智能局部峰值气泡 (Badge) 防碰撞算法（按 Token 降序贪心，4px 物理避让间距）；
 * - Y 轴 1/3 与 2/3 内嵌参考虚线与刻度标注；
 * - X 轴双行居中对齐（时间 + 当刻消耗 Token），高亮跟随主题色；
 * - 悬浮顶部常驻浮动气泡（Dark Slate 96% 质感 + 指向小三角形箭羽，防内容遮挡）。
 */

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
const CHART_TOP = PLOT_TOP + 28; // 40px，为顶部 Badges 预留充足空间
const PLOT_BOTTOM = 208; // 距离底部 12px 留白
const CHART_HEIGHT = PLOT_BOTTOM - CHART_TOP; // 168px

interface BadgeLayout {
  index: number;
  left: number;
  top: number;
  width: number;
  height: number;
  text: string;
  isPeak: boolean;
}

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
  const [selectedIndex, setSelectedIndex] = useState<number | null>(null);

  // 容器物理宽度响应式感知
  const [containerWidth, setContainerWidth] = useState<number>(800);

  useEffect(() => {
    if (!containerRef.current) return;
    const updateWidth = () => {
      if (containerRef.current) {
        const w = containerRef.current.clientWidth - 40; // 减去容器左右 padding 20px*2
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

  // 100% 绝对坐标映射（x, y 直接映射在 [0..containerWidth, 0..VIEW_H] 画布上）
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

  // 曲线补间流动动效状态（1:1 对齐 CMP rememberAnimatedNumberLong + resampleRatios 动态插值）
  const [displayPoints, setDisplayPoints] = useState<PlotPoint[]>([]);
  const animRef = useRef<number | null>(null);
  const prevPointsRef = useRef<PlotPoint[]>([]);

  useEffect(() => {
    if (points.length === 0) {
      setDisplayPoints([]);
      prevPointsRef.current = [];
      return;
    }

    // 尊重应用与系统的减少动态偏好：直接落位
    if (reducedMotion) {
      setDisplayPoints(points);
      prevPointsRef.current = points;
      return;
    }

    const prev = prevPointsRef.current;
    if (prev === points) return;
    if (prev.length === 0) {
      // 初次加载动画：从基线平滑升起
      const startY = PLOT_BOTTOM;
      const startTime = performance.now();
      const duration = 380; // ms

      const step = (now: number) => {
        const progress = Math.min(1, (now - startTime) / duration);
        const ease = 1 - Math.pow(1 - progress, 3); // ease-out cubic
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

    // 从前一组点平滑重采样插值过渡到新一组点（1:1 对齐 CMP resampleRatios 补间）
    const resampledPrevY = points.map((_, i) => {
      const u = points.length > 1 ? i / (points.length - 1) : 0.5;
      const prevIdx = u * (prev.length - 1);
      const low = Math.floor(prevIdx);
      const high = Math.min(prev.length - 1, Math.ceil(prevIdx));
      const frac = prevIdx - low;
      const yLow = prev[low]?.y ?? PLOT_BOTTOM;
      const yHigh = prev[high]?.y ?? PLOT_BOTTOM;
      return yLow + (yHigh - yLow) * frac;
    });

    const startTime = performance.now();
    const duration = 300; // ms (对齐 CMP AppTokens.Motion.dataUpdate = 300ms)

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
  }, [points, reducedMotion]);

  const activePoints = !reducedMotion && displayPoints.length > 0 ? displayPoints : points;

  // 平滑曲线与填充区域闭环（单点时平滑铺展为水平基准线与填充矩形）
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

  // X 轴可见刻度索引（基于物理像素防碰撞，间距 >= 76px）
  const axisIndices = useMemo(
    () => calculateVisibleAxisIndices(sourceBuckets.length, plotWidth, 76),
    [sourceBuckets.length, plotWidth]
  );

  const totalTokensInTrend = useMemo(
    () => sourceBuckets.reduce((acc, b) => acc + (b.total_tokens ?? 0), 0),
    [sourceBuckets]
  );

  // 全局峰值索引（仅在存在真实有效消耗且大于 0 时才计算标注，避免全零时在第一个点头上顶个气泡）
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

  // 关键转折点数值气泡 Badge（1:1 对齐 CMP 4px 避让间距与降序扫描）
  const badges = useMemo(() => {
    if (points.length === 0) return [];

    const activeIndices = sourceBuckets
      .map((b, idx) => ({ idx, tokens: b.total_tokens ?? 0 }))
      .filter((item) => item.tokens > 0)
      .sort((a, b) => b.tokens - a.tokens)
      .map((item) => item.idx);

    const occupiedRanges: { start: number; end: number }[] = [];
    const result: BadgeLayout[] = [];

    for (const idx of activeIndices) {
      const pt = activePoints[idx];
      const bucket = sourceBuckets[idx];
      if (!pt || !bucket) continue;

      const isPeak = idx === peakIndex;
      const text = formatTokens(bucket.total_tokens ?? 0, isEnglish);
      // 精确字长计算（中文字形 ~11px，数字/点 ~6.5px）
      const badgeW = Math.max(isPeak ? 50 : 42, Math.round(text.length * (isPeak ? 6.8 : 6.2) + (isPeak ? 14 : 10)));
      const badgeH = isPeak ? 20 : 18;

      const badgeLeft = Math.max(PLOT_LEFT, Math.min(plotRight - badgeW, pt.x - badgeW / 2));
      const badgeRight = badgeLeft + badgeW;
      const clearance = 4; // 对齐 CMP 4px clearance
      const candidateRange = { start: badgeLeft - clearance, end: badgeRight + clearance };

      // 检测与已有气泡的水平碰撞
      const collides = occupiedRanges.some(
        (r) => candidateRange.start < r.end && candidateRange.end > r.start
      );

      if (!collides) {
        occupiedRanges.push(candidateRange);
        const badgeTop = Math.max(PLOT_TOP, pt.y - badgeH - 8);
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
  }, [activePoints, sourceBuckets, peakIndex, isEnglish, plotRight]);

  const handlePointerMove = useCallback(
    (e: React.PointerEvent) => {
      const svg = svgRef.current;
      if (!svg || sourceBuckets.length === 0) return;
      const rect = svg.getBoundingClientRect();
      const localX = e.clientX - rect.left - PLOT_LEFT;
      if (localX < 0 || localX > plotWidth) {
        setSelectedIndex(null);
        return;
      }
      const stepX = sourceBuckets.length > 1 ? plotWidth / (sourceBuckets.length - 1) : 0;
      const idx = Math.max(0, Math.min(sourceBuckets.length - 1, Math.round(localX / (stepX || 1))));
      setSelectedIndex(idx);
    },
    [sourceBuckets.length, plotWidth]
  );

  const selectedBucket = selectedIndex != null ? sourceBuckets[selectedIndex] : null;
  const selectedPoint: PlotPoint | null =
    selectedIndex != null ? activePoints[selectedIndex] ?? null : null;

  // Tooltip 顶部定位计算（对齐 CMP FloatingTrendTooltip: 位于图表顶部 8px）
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
          {(s as any).usageTrendChartEmpty || '当前时间范围暂无 Token 消耗数据'}
        </div>
      </div>
    );
  }

  // Y 轴 1/3 与 2/3 参考线数值（仅在有真实消耗时展示，全为 0 时隐藏刻度，避免生硬显示 "1" 和 "0"）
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
      onPointerMove={handlePointerMove}
      onPointerLeave={() => setSelectedIndex(null)}
    >
      {/* 1. 标题栏：智能标题 + 动态总消耗 (对齐 CMP) */}
      <div className="flex items-center justify-between mb-2">
        <h4 className="text-sm font-bold text-slate-800 dark:text-slate-100">
          {isHourlyTrend
            ? (s as any).usageHourlyTrendChartTitle || '每小时消耗走势'
            : (s as any).usageTrendChartTitle || '每日消耗走势'}
        </h4>

        <div
          className="flex items-center gap-2 text-xs font-semibold"
          style={{ color: 'var(--md-sys-color-primary, #0284c7)' }}
        >
          <span>
            {(s as any).usageTokensCount
              ? (s as any).usageTokensCount.replace('$tokens', formatTokens(totalTokensInTrend, isEnglish))
              : `${formatTokens(totalTokensInTrend, isEnglish)} Tokens`}
          </span>
        </div>
      </div>

      {/* 2. SVG 走势图画布 (1:1 物理像素，无横向拉伸变形) */}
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

          {/* 背景参考线与 Y 轴刻度文本 */}
          {/* line 0: 顶部线 */}
          <line
            x1={PLOT_LEFT}
            y1={CHART_TOP}
            x2={plotRight}
            y2={CHART_TOP}
            stroke={isDark ? 'rgba(255,255,255,0.06)' : 'rgba(15,23,42,0.06)'}
            strokeDasharray="4 4"
          />

          {/* line 1: 2/3 高度虚线 + 内嵌刻度文本 */}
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
            fill={isDark ? 'rgba(255,255,255,0.35)' : 'rgba(15,23,42,0.40)'}
            fontSize="10"
            fontFamily="monospace"
          >
            {labelText23}
          </text>

          {/* line 2: 1/3 高度虚线 + 内嵌刻度文本 */}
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
            fill={isDark ? 'rgba(255,255,255,0.35)' : 'rgba(15,23,42,0.40)'}
            fontSize="10"
            fontFamily="monospace"
          >
            {labelText13}
          </text>

          {/* line 3: 底部基线 (Baseline) */}
          <line
            x1={PLOT_LEFT}
            y1={PLOT_BOTTOM}
            x2={plotRight}
            y2={PLOT_BOTTOM}
            stroke={isDark ? 'rgba(255,255,255,0.14)' : 'rgba(15,23,42,0.14)'}
            strokeWidth="1"
          />

          {/* 十字准星与垂直半透明切片指示条 */}
          {selectedPoint && (
            <>
              {/* 半透明指示矩形条 */}
              <rect
                x={selectedPoint.x - 16}
                y={PLOT_TOP}
                width={32}
                height={PLOT_BOTTOM - PLOT_TOP}
                fill="var(--md-sys-color-primary, #0284c7)"
                fillOpacity={isDark ? 0.08 : 0.05}
                rx="4"
              />
              {/* 细虚线指示线 */}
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

          {/* 渐变面积层 (绝对坐标系闭环，无位移断层) */}
          {areaD && <path d={areaD} fill="url(#usage-area-gradient)" />}

          {/* 贝塞尔曲线描边 */}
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

          {/* 数据点与发光圆环 (Data Points Halo) */}
          {activePoints.map((pt, idx) => {
            const bucket = sourceBuckets[idx];
            if (!bucket || (bucket.total_tokens ?? 0) <= 0) return null;
            const isPeak = idx === peakIndex;
            const isSelected = idx === selectedIndex;

            if (isPeak || isSelected) {
              return (
                <g key={`pt-${idx}`}>
                  {/* 外发光半透明光晕 */}
                  <circle
                    cx={pt.x}
                    cy={pt.y}
                    r={6}
                    fill="var(--md-sys-color-primary, #0284c7)"
                    fillOpacity={0.25}
                  />
                  {/* 内层纯白底 */}
                  <circle cx={pt.x} cy={pt.y} r={4} fill="#ffffff" />
                  {/* 主色描边圆 */}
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

          {/* 关键转折点数据气泡胶囊 (Cached Badges with Anti-Collision, 1:1 对齐 CMP) */}
          {badges.map((b) => (
            <g key={`badge-${b.index}`} className="transition-all duration-150">
              {/* 胶囊背景底色 */}
              <rect
                x={b.left}
                y={b.top}
                width={b.width}
                height={b.height}
                rx={b.isPeak ? 6 : 4}
                fill={isDark ? '#1e293b' : '#ffffff'}
                fillOpacity={0.96}
              />
              {/* 胶囊内衬发光色彩 */}
              <rect
                x={b.left}
                y={b.top}
                width={b.width}
                height={b.height}
                rx={b.isPeak ? 6 : 4}
                fill="var(--md-sys-color-primary, #0284c7)"
                fillOpacity={b.isPeak ? 0.18 : 0.10}
              />
              {/* 胶囊精致描边 */}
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
              {/* 胶囊文字 */}
              <text
                x={b.left + b.width / 2}
                y={b.top + b.height / 2 + 3.5}
                textAnchor="middle"
                fill="var(--md-sys-color-primary, #0284c7)"
                fontSize="11"
                fontFamily="system-ui, sans-serif"
                fontWeight={b.isPeak ? '700' : '600'}
              >
                {b.text}
              </text>
            </g>
          ))}
        </svg>

        {/* 3. X 轴可见刻度标签：时间 + 该刻度 Token 消耗 双行精致展示 (与 SVG 刻度严格 1:1 对齐) */}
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
                {/* 第一行：时间/日期 */}
                <span
                  className={`text-[11px] font-mono leading-tight transition-colors ${
                    isHighlighted ? 'font-bold' : 'font-medium text-[var(--studio-text-muted)]'
                  }`}
                  style={isHighlighted ? { color: 'var(--md-sys-color-primary, #0284c7)' } : undefined}
                  title={b.date}
                >
                  {label}
                </span>

                {/* 第二行：当刻 Token 数量 (1:1 对齐 CMP) */}
                <span
                  className={`text-[11px] font-mono leading-tight mt-0.5 transition-colors ${
                    isHighlighted
                      ? 'font-extrabold'
                      : tokenVal > 0
                      ? 'font-semibold text-slate-700 dark:text-slate-200'
                      : 'text-[var(--studio-text-muted)]'
                  }`}
                  style={isHighlighted ? { color: 'var(--md-sys-color-primary, #0284c7)' } : undefined}
                >
                  {formatTokens(tokenVal, isEnglish)}
                </span>
              </div>
            );
          })}
        </div>

        {/* 4. 浮动 Tooltip 气泡 (FloatingTrendTooltip 1:1 对齐 CMP: 顶层 Dark Slate 96% + 指向箭羽) */}
        {selectedBucket && tooltipLayout && (
          <div
            className="pointer-events-none absolute z-50 flex flex-col transition-all duration-75 select-none"
            style={{
              left: `${tooltipLayout.left}px`,
              top: 8,
              width: TooltipTokens.width,
            }}
          >
            {/* 主气泡面板 */}
            <div
              className="rounded-lg border px-3 py-2 shadow-2xl backdrop-blur-md"
              style={{
                backgroundColor: 'rgba(15, 23, 42, 0.96)',
                borderColor: 'rgba(255, 255, 255, 0.18)',
              }}
            >
              {/* 头部日期 */}
              <div className="text-[12px] font-bold text-white border-b border-white/10 pb-1 mb-1.5 flex items-center justify-between">
                <span>{selectedBucket.date}</span>
              </div>

              {/* 指标明细列表 */}
              <div className="space-y-1 text-[11px]">
                {/* 预估费用明细 */}
                {selectedBucket.cost_usd != null && selectedBucket.cost_usd > 0 && (
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-white/80">{s.usageKnownCostTitle}:</span>
                    <span className="font-mono text-purple-300 font-semibold">${formatUsdAmount(selectedBucket.cost_usd)}</span>
                  </div>
                )}
                {/* 总消耗 */}
                <div className="flex items-center justify-between">
                  <span className="text-white/80">{(s as any).usageKpiTotalTokensTitle || '总 Token 消耗'}:</span>
                  <span className="font-mono font-bold text-[#4ade80]">
                    {formatCount(selectedBucket.total_tokens ?? 0)}
                  </span>
                </div>

                {/* 调用次数 */}
                <div className="flex items-center justify-between">
                  <span className="text-white/70">{(s as any).usageKpiCallsTitle || 'API 调用次数'}:</span>
                  <span className="font-mono text-white/95">
                    {formatCount(selectedBucket.call_count)}
                  </span>
                </div>

                {/* 细项 */}
                {(selectedBucket.total_tokens ?? 0) > 0 && (
                  <div className="pt-1 mt-1 border-t border-white/10 space-y-0.5 text-[11px]">
                    <div className="flex items-center justify-between">
                      <span className="text-white/70">{s.usageUncachedInputLabel}:</span>
                      <span className="font-mono text-white/90">
                        {formatCount(selectedBucket.input_tokens ?? 0)}
                      </span>
                    </div>

                    {(selectedBucket.cache_write_tokens ?? 0) > 0 && (
                      <div className="flex items-center justify-between">
                        <span className="text-white/70">{s.usageTokenCacheWrite}:</span>
                        <span className="font-mono text-white/90">{formatCount(selectedBucket.cache_write_tokens)}</span>
                      </div>
                    )}
                    <div className="flex items-center justify-between">
                      <span className="text-white/70">{(s as any).usageTokenCacheRead || '缓存读取'}:</span>
                      <span className="font-mono text-white/90">
                        {formatCount(selectedBucket.cache_tokens ?? 0)}
                      </span>
                    </div>

                    <div className="flex items-center justify-between">
                      <span className="text-white/70">{(s as any).usageTokenModelOutput || '模型输出'}:</span>
                      <span className="font-mono text-white/90">
                        {formatCount(selectedBucket.output_tokens ?? 0)}
                      </span>
                    </div>

                    {(selectedBucket.reasoning_tokens ?? 0) > 0 && (
                      <div className="flex items-center justify-between">
                        <span className="text-white/70">{(s as any).usageTokenThinking || '思考推理'}:</span>
                        <span className="font-mono text-white/90">
                          {formatCount(selectedBucket.reasoning_tokens ?? 0)}
                        </span>
                      </div>
                    )}
                    {(selectedBucket.unattributed_tokens ?? 0) > 0 && (
                      <div className="flex items-center justify-between">
                        <span className="text-white/70">{s.usageTokenUnattributed}:</span>
                        <span className="font-mono text-white/90">{formatCount(selectedBucket.unattributed_tokens)}</span>
                      </div>
                    )}
                  </div>
                )}
              </div>
            </div>

            {/* 底部小三角形指向箭羽 (1:1 对齐 CMP) */}
            <svg
              width={10}
              height={6}
              style={{ marginLeft: `${tooltipLayout.arrowOffset}px`, marginTop: -1 }}
              className="shrink-0"
            >
              <polygon points="0,0 10,0 5,6" fill="rgba(15, 23, 42, 0.96)" />
            </svg>
          </div>
        )}
      </div>
    </div>
  );
};
