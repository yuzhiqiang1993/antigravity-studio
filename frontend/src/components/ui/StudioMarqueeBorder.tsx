import React, { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { useReducedMotion } from '../../hooks/useReducedMotion';
import {
  buildMarqueeRectGeometry,
  calculateMarqueeBeamLength,
  calculateDampedMarqueeSpeed,
  traceMarqueeArcSegment,
  MARQUEE_BASE_PERIMETER,
  type MarqueeRectGeometry,
} from '../lib/marqueeGeometry';

export interface StudioMarqueeBorderProps {
  enabled?: boolean;
  cornerRadius?: number;
  strokeWidth?: number;
  glowWidth?: number;
  primaryColor?: string;
  accentColor?: string;
  /** 第二条流光独立着色；不影响第一条的尾部渐变。 */
  secondaryColor?: string;
  dualComet?: boolean;
  /** 基准周长下的巡航周期；默认 5 秒，灵动流畅。 */
  durationMs?: number;
  beamRatio?: number;
  fallbackBorderOnReducedMotion?: boolean;
  children?: React.ReactNode;
  className?: string;
  style?: React.CSSProperties;
}

interface RgbaColor {
  r: number;
  g: number;
  b: number;
  a: number;
}

/** 轻量 Canvas 外扩边距（px），为双层柔和外晕预留空间而不被画布边缘裁切。 */
const MARQUEE_CANVAS_PAD = 6;
/** 全局共享 ~60fps 封顶阈值（对齐 VSync，高刷屏自动跳过 <15ms 的冗余帧）。 */
const MARQUEE_FRAME_INTERVAL_MS = 15;
const MARQUEE_MAX_PIXEL_RATIO = 2;
const MARQUEE_TAIL_SEGMENTS = 16;

const activePainters = new Set<(nowMs: number) => void>();
let sharedRafId = 0;
let lastSharedPaintMs = -Infinity;
let visibilityBound = false;

function scheduleSharedFrame() {
  if (sharedRafId !== 0 || activePainters.size === 0) return;
  if (typeof document !== 'undefined' && document.hidden) return;
  if (typeof window === 'undefined' || typeof window.requestAnimationFrame !== 'function') return;
  sharedRafId = window.requestAnimationFrame((frameTime) => {
    sharedRafId = 0;
    if (activePainters.size === 0 || (typeof document !== 'undefined' && document.hidden)) return;
    const now = Number.isFinite(frameTime) ? frameTime : performance.now();
    if (now - lastSharedPaintMs >= MARQUEE_FRAME_INTERVAL_MS) {
      lastSharedPaintMs = now;
      for (const paint of activePainters) paint(now);
    }
    scheduleSharedFrame();
  });
}

function handleSharedVisibility() {
  if (typeof document !== 'undefined' && document.hidden) {
    if (sharedRafId !== 0 && typeof window !== 'undefined') {
      window.cancelAnimationFrame(sharedRafId);
      sharedRafId = 0;
    }
    return;
  }
  if (activePainters.size > 0) {
    lastSharedPaintMs = performance.now();
    for (const paint of activePainters) paint(lastSharedPaintMs);
    scheduleSharedFrame();
  }
}

function registerMarqueePainter(paint: (nowMs: number) => void): () => void {
  activePainters.add(paint);
  if (!visibilityBound && typeof document !== 'undefined') {
    visibilityBound = true;
    document.addEventListener('visibilitychange', handleSharedVisibility);
  }
  scheduleSharedFrame();
  return () => {
    activePainters.delete(paint);
    if (activePainters.size === 0) {
      if (sharedRafId !== 0 && typeof window !== 'undefined') {
        window.cancelAnimationFrame(sharedRafId);
        sharedRafId = 0;
      }
      lastSharedPaintMs = -Infinity;
      if (visibilityBound && typeof document !== 'undefined') {
        visibilityBound = false;
        document.removeEventListener('visibilitychange', handleSharedVisibility);
      }
    }
  };
}

/** 解析浏览器 getComputedStyle 返回的 rgb()/rgba()/color(srgb ...) 或 #hex 颜色。 */
export function parseMarqueeColor(raw: string): RgbaColor {
  const trimmed = raw.trim();
  const hex = /^#([0-9a-f]{3}|[0-9a-f]{6})$/i.exec(trimmed);
  if (hex) {
    const h = hex[1];
    if (h.length === 3) {
      return {
        r: Number.parseInt(h[0] + h[0], 16),
        g: Number.parseInt(h[1] + h[1], 16),
        b: Number.parseInt(h[2] + h[2], 16),
        a: 1,
      };
    }
    return {
      r: Number.parseInt(h.slice(0, 2), 16),
      g: Number.parseInt(h.slice(2, 4), 16),
      b: Number.parseInt(h.slice(4, 6), 16),
      a: 1,
    };
  }
  const srgb = /^color\(\s*srgb\s+([\d.]+)\s+([\d.]+)\s+([\d.]+)(?:\s*\/\s*([\d.]+%?))?\s*\)$/i.exec(trimmed);
  if (srgb) {
    const alphaRaw = srgb[4];
    const alpha = !alphaRaw ? 1 : alphaRaw.endsWith('%') ? Number.parseFloat(alphaRaw) / 100 : Number.parseFloat(alphaRaw);
    return {
      r: Math.round(Number.parseFloat(srgb[1]) * 255),
      g: Math.round(Number.parseFloat(srgb[2]) * 255),
      b: Math.round(Number.parseFloat(srgb[3]) * 255),
      a: Number.isFinite(alpha) ? Math.max(0, Math.min(1, alpha)) : 1,
    };
  }
  const rgb = /^rgba?\(\s*([\d.]+)[,\s]+([\d.]+)[,\s]+([\d.]+)(?:\s*[,/]\s*([\d.]+%?))?\s*\)$/i.exec(trimmed);
  if (rgb) {
    const alphaRaw = rgb[4];
    const alpha = !alphaRaw ? 1 : alphaRaw.endsWith('%') ? Number.parseFloat(alphaRaw) / 100 : Number.parseFloat(alphaRaw);
    return {
      r: Math.round(Number.parseFloat(rgb[1])),
      g: Math.round(Number.parseFloat(rgb[2])),
      b: Math.round(Number.parseFloat(rgb[3])),
      a: Number.isFinite(alpha) ? Math.max(0, Math.min(1, alpha)) : 1,
    };
  }
  return { r: 2, g: 132, b: 199, a: 1 };
}

function resolveCanvasCssColor(canvas: HTMLCanvasElement, cssColor: string): RgbaColor {
  if (!cssColor.includes('var(') && !cssColor.includes('color-mix(') && /^#|^rgba?\(/i.test(cssColor.trim())) {
    return parseMarqueeColor(cssColor);
  }
  if (typeof getComputedStyle !== 'function') return parseMarqueeColor(cssColor);
  canvas.style.color = '';
  canvas.style.color = cssColor;
  return parseMarqueeColor(getComputedStyle(canvas).color);
}

function mixRgba(a: RgbaColor, b: RgbaColor, t: number, alphaScale: number): string {
  const k = Math.max(0, Math.min(1, t));
  const r = Math.round(a.r + (b.r - a.r) * k);
  const g = Math.round(a.g + (b.g - a.g) * k);
  const bl = Math.round(a.b + (b.b - a.b) * k);
  const al = Math.max(0, Math.min(1, (a.a + (b.a - a.a) * k) * alphaScale));
  return `rgba(${r}, ${g}, ${bl}, ${al.toFixed(3)})`;
}

function paintComet(
  ctx: CanvasRenderingContext2D,
  geo: MarqueeRectGeometry,
  headDist: number,
  beamLength: number,
  strokeWidth: number,
  glowWidth: number,
  tailColor: RgbaColor,
  headColor: RgbaColor,
  nowMs: number,
): void {
  const tailStart = headDist - beamLength;
  const stepLen = beamLength / MARQUEE_TAIL_SEGMENTS;
  const white: RgbaColor = { r: 255, g: 255, b: 255, a: 1 };
  const pulse = 0.5 - 0.5 * Math.cos((nowMs * Math.PI) / 2000);

  // 1. 双层无滤镜柔光外晕（复刻原版双重 drop-shadow 通透霓虹光感，零高斯卷积开销）
  ctx.lineCap = 'round';
  const outerGlowLen = beamLength * 0.72;
  ctx.beginPath();
  traceMarqueeArcSegment(ctx, geo, headDist - outerGlowLen, outerGlowLen);
  ctx.strokeStyle = mixRgba(headColor, headColor, 1, 0.13);
  ctx.lineWidth = strokeWidth + Math.max(4.6, glowWidth + 1.4);
  ctx.stroke();

  const innerGlowLen = beamLength * 0.82;
  ctx.beginPath();
  traceMarqueeArcSegment(ctx, geo, headDist - innerGlowLen, innerGlowLen);
  ctx.strokeStyle = mixRgba(headColor, headColor, 1, 0.28);
  ctx.lineWidth = strokeWidth + Math.max(2.2, glowWidth * 0.65);
  ctx.stroke();

  // 2. 16 段渐亮彗尾（1:1 对齐原版线宽、透明度与色相过渡曲线）
  for (let i = 0; i < MARQUEE_TAIL_SEGMENTS; i += 1) {
    const progress = (i + 1) / MARQUEE_TAIL_SEGMENTS;
    const segStart = tailStart + i * stepLen;
    ctx.lineCap = i === 0 || i === MARQUEE_TAIL_SEGMENTS - 1 ? 'round' : 'butt';
    ctx.beginPath();
    traceMarqueeArcSegment(ctx, geo, segStart, stepLen + 0.35);
    const alpha = 0.12 + 0.88 * Math.pow(progress, 1.3);
    ctx.strokeStyle = progress > 0.8
      ? mixRgba(headColor, white, (progress - 0.8) * 5 * 0.3, alpha)
      : mixRgba(tailColor, headColor, progress, alpha);
    ctx.lineWidth = Math.max(1.0, strokeWidth * 0.6) + strokeWidth * 0.8 * Math.pow(progress, 1.4);
    ctx.stroke();
  }

  // 3. 头部呼吸光晕 + 高光主头 + 等离子白芯（对齐原版 head-glow / head / head-core 比例）
  ctx.lineCap = 'round';
  const headLen = Math.min(8, geo.perimeter);
  ctx.beginPath();
  traceMarqueeArcSegment(ctx, geo, headDist - headLen, headLen);
  ctx.strokeStyle = mixRgba(headColor, headColor, 1, 0.22 + 0.16 * pulse);
  ctx.lineWidth = strokeWidth + Math.max(3.8, glowWidth + 0.8);
  ctx.stroke();

  ctx.beginPath();
  traceMarqueeArcSegment(ctx, geo, headDist - headLen, headLen);
  ctx.strokeStyle = mixRgba(headColor, headColor, 1, 0.55 + 0.35 * pulse);
  ctx.lineWidth = strokeWidth + 1.6;
  ctx.stroke();

  ctx.beginPath();
  traceMarqueeArcSegment(ctx, geo, headDist - headLen, headLen);
  ctx.strokeStyle = mixRgba(headColor, white, 0.12 * pulse, 1);
  ctx.lineWidth = strokeWidth + 0.6;
  ctx.stroke();

  ctx.beginPath();
  traceMarqueeArcSegment(ctx, geo, headDist - headLen, headLen);
  ctx.strokeStyle = `rgba(255, 255, 255, ${(0.92 + 0.08 * pulse).toFixed(3)})`;
  ctx.lineWidth = Math.max(1.0, strokeWidth * 0.6);
  ctx.stroke();
}

interface MarqueeCanvasProps {
  width: number;
  height: number;
  cornerRadius: number;
  strokeWidth: number;
  glowWidth: number;
  cycleMs: number;
  beamLength: number;
  primaryColor: string;
  accentColor: string;
  secondaryColor: string;
  dualComet: boolean;
}

const MarqueeOrbitCanvas: React.FC<MarqueeCanvasProps> = (props) => {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const propsRef = useRef(props);
  propsRef.current = props;
  const paintNowRef = useRef<(() => void) | null>(null);

  useEffect(() => {
    const canvas = canvasRef.current;
    const ctx = canvas?.getContext('2d');
    if (!canvas || !ctx) return;

    let colorKey = '';
    let primaryRgba: RgbaColor = { r: 2, g: 132, b: 199, a: 1 };
    let accentRgba: RgbaColor = primaryRgba;
    let secondaryRgba: RgbaColor = primaryRgba;
    let themeRevision = 0;

    const themeObserver = typeof MutationObserver === 'function'
      ? new MutationObserver(() => {
        themeRevision += 1;
        colorKey = '';
        paint(performance.now());
      })
      : null;
    if (themeObserver && typeof document !== 'undefined') {
      themeObserver.observe(document.documentElement, {
        attributes: true,
        attributeFilter: ['class', 'style', 'data-theme', 'data-palette'],
      });
    }

    const paint = (nowMs: number) => {
      const current = propsRef.current;
      if (current.width <= 0 || current.height <= 0) return;
      const geo = buildMarqueeRectGeometry(
        current.width,
        current.height,
        current.cornerRadius,
        current.strokeWidth,
        MARQUEE_CANVAS_PAD,
      );
      if (geo.perimeter <= 0) return;

      const dpr = Math.min(window.devicePixelRatio || 1, MARQUEE_MAX_PIXEL_RATIO);
      const cssW = current.width + MARQUEE_CANVAS_PAD * 2;
      const cssH = current.height + MARQUEE_CANVAS_PAD * 2;
      const bmpW = Math.max(1, Math.round(cssW * dpr));
      const bmpH = Math.max(1, Math.round(cssH * dpr));
      if (canvas.width !== bmpW || canvas.height !== bmpH) {
        canvas.width = bmpW;
        canvas.height = bmpH;
      }

      const nextColorKey = `${themeRevision}|${current.primaryColor}|${current.accentColor}|${current.secondaryColor}`;
      if (colorKey !== nextColorKey) {
        colorKey = nextColorKey;
        primaryRgba = resolveCanvasCssColor(canvas, current.primaryColor);
        accentRgba = resolveCanvasCssColor(canvas, current.accentColor);
        secondaryRgba = resolveCanvasCssColor(canvas, current.secondaryColor);
      }

      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, cssW, cssH);
      ctx.save();
      ctx.lineCap = 'round';
      ctx.lineJoin = 'round';

      const cycle = Math.max(100, current.cycleMs);
      const head0 = ((nowMs % cycle) / cycle) * geo.perimeter;
      paintComet(ctx, geo, head0, current.beamLength, current.strokeWidth, current.glowWidth, accentRgba, primaryRgba, nowMs);
      if (current.dualComet) {
        const head1 = (head0 + geo.perimeter / 2) % geo.perimeter;
        paintComet(ctx, geo, head1, current.beamLength, current.strokeWidth, current.glowWidth, secondaryRgba, secondaryRgba, nowMs);
      }
      ctx.restore();
    };

    paintNowRef.current = () => paint(performance.now());
    paint(performance.now());
    const unregister = registerMarqueePainter(paint);
    return () => {
      paintNowRef.current = null;
      unregister();
      themeObserver?.disconnect();
    };
  }, []);

  useLayoutEffect(() => {
    paintNowRef.current?.();
  });

  const hasSize = props.width > 0 && props.height > 0;
  return (
    <canvas
      ref={canvasRef}
      aria-hidden="true"
      className="studio-marquee-orbit"
      data-dual-comet={props.dualComet}
      style={{
        opacity: hasSize ? 1 : 0,
        top: -MARQUEE_CANVAS_PAD,
        left: -MARQUEE_CANVAS_PAD,
        width: hasSize ? props.width + MARQUEE_CANVAS_PAD * 2 : 0,
        height: hasSize ? props.height + MARQUEE_CANVAS_PAD * 2 : 0,
      }}
    />
  );
};

/** 沿真实圆角矩形轮廓恒速巡航的轻量 Canvas 流光边框（零 SVG 滤镜，全局共享 60fps 封顶时钟）。 */
export const StudioMarqueeBorder: React.FC<StudioMarqueeBorderProps> = ({
  enabled = true,
  cornerRadius = 12,
  strokeWidth = 1.6,
  glowWidth = 4,
  primaryColor = 'var(--md-sys-color-primary)',
  accentColor = primaryColor,
  secondaryColor = primaryColor,
  dualComet = false,
  durationMs = 5000,
  beamRatio,
  fallbackBorderOnReducedMotion = false,
  children,
  className,
  style,
}) => {
  const reducedMotion = useReducedMotion();
  const motionEnabled = enabled && !reducedMotion;
  const { containerRef, size } = useMarqueeSize(motionEnabled);

  const geo = buildMarqueeRectGeometry(size.width, size.height, cornerRadius, strokeWidth);
  const beamLength = calculateMarqueeBeamLength(geo.perimeter, 1, beamRatio);
  const speed = calculateDampedMarqueeSpeed(geo.perimeter, MARQUEE_BASE_PERIMETER, Math.max(100, durationMs) / 1000);
  const cycleMs = speed > 0 ? (geo.perimeter / speed) * 1000 : durationMs;

  const orbitNode = motionEnabled ? (
    <MarqueeOrbitCanvas
      width={size.width}
      height={size.height}
      cornerRadius={cornerRadius}
      strokeWidth={strokeWidth}
      glowWidth={glowWidth}
      cycleMs={cycleMs}
      beamLength={beamLength}
      primaryColor={primaryColor}
      accentColor={accentColor}
      secondaryColor={secondaryColor}
      dualComet={dualComet}
    />
  ) : null;

  return (
    <div
      ref={containerRef}
      className={`studio-marquee ${className ?? ''}`}
      data-marquee-enabled={enabled}
      data-marquee-reduced-border={fallbackBorderOnReducedMotion}
      data-marquee-reduced={reducedMotion}
      style={{
        ...style,
        borderRadius: `${cornerRadius}px`,
        '--marquee-primary': primaryColor,
        '--marquee-secondary': dualComet ? secondaryColor : primaryColor,
        '--marquee-radius': `${cornerRadius}px`,
        '--marquee-stroke': `${strokeWidth}px`,
      } as React.CSSProperties}
    >
      {/* Keep the same content tree for idle/working states: toggles must not remount cards. */}
      {children}
      {orbitNode}
    </div>
  );
};

function useMarqueeSize(motionEnabled: boolean) {
  const containerRef = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState({ width: 0, height: 0 });

  useLayoutEffect(() => {
    const container = containerRef.current;
    if (!container || !motionEnabled) return;
    const report = () => {
      // The overlay occupies the padding box, including when the caller owns a border.
      const width = container.clientWidth;
      const height = container.clientHeight;
      setSize((previous) => previous.width === width && previous.height === height
        ? previous : { width, height });
    };
    report();
    const observer = new ResizeObserver(report);
    observer.observe(container);
    return () => observer.disconnect();
  }, [motionEnabled]);
  return { containerRef, size };
}
