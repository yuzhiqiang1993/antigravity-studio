import React, { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { useDisplayClocks } from '../../hooks/useDisplayClocks';
import { useReducedMotion } from '../../hooks/useReducedMotion';
import {
  buildMarqueeRectGeometry,
  calculateMarqueeBeamLength,
  calculateDampedMarqueeSpeed,
  traceMarqueeArcSegment,
  MARQUEE_BASE_PERIMETER,
  type MarqueeRectGeometry,
} from '../lib/marqueeGeometry';

interface StudioMarqueeBorderProps {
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
const MARQUEE_MAX_PIXEL_RATIO = 2;
const MARQUEE_TAIL_SEGMENTS = 16;

const MARQUEE_MIN_CYCLE_MS = 100;
const WHITE: RgbaColor = { r: 255, g: 255, b: 255, a: 1 };

/** 解析浏览器 getComputedStyle 返回的 rgb()/rgba()/color(srgb ...) 或 #hex 颜色。 */
function parseMarqueeColor(raw: string): RgbaColor {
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
  const rgb = srgb ?? /^rgba?\(\s*([\d.]+)[,\s]+([\d.]+)[,\s]+([\d.]+)(?:\s*[,/]\s*([\d.]+%?))?\s*\)$/i.exec(trimmed);
  if (rgb) {
    const scale = srgb ? 255 : 1;
    const rawAlpha = rgb[4];
    const alpha = rawAlpha ? Number.parseFloat(rawAlpha) / (rawAlpha.endsWith('%') ? 100 : 1) : 1;
    return {
      r: Math.round(Number.parseFloat(rgb[1]) * scale),
      g: Math.round(Number.parseFloat(rgb[2]) * scale),
      b: Math.round(Number.parseFloat(rgb[3]) * scale),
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

// 仅在对应颜色或描边宽度变化时重算渐变与线宽。
function cometStyle(tail: RgbaColor, head: RgbaColor, width: number) {
  const steps = Array.from({ length: MARQUEE_TAIL_SEGMENTS }, (_, index) => {
    const progress = (index + 1) / MARQUEE_TAIL_SEGMENTS;
    const alpha = 0.12 + 0.88 * Math.pow(progress, 1.3);
    return {
      color: progress > 0.8
        ? mixRgba(head, WHITE, (progress - 0.8) * 5 * 0.3, alpha)
        : mixRgba(tail, head, progress, alpha),
      width: Math.max(1.0, width * 0.6) + width * 0.8 * Math.pow(progress, 1.4),
    };
  });
  return {
    head,
    steps,
    outer: mixRgba(head, head, 1, 0.13),
    inner: mixRgba(head, head, 1, 0.28),
  };
}

function paintComet(
  ctx: CanvasRenderingContext2D,
  geo: MarqueeRectGeometry,
  headDist: number,
  beamLength: number,
  strokeWidth: number,
  glowWidth: number,
  style: ReturnType<typeof cometStyle>,
  nowMs: number,
): void {
  const tailStart = headDist - beamLength;
  const stepLen = beamLength / MARQUEE_TAIL_SEGMENTS;
  const headColor = style.head;
  const pulse = 0.5 - 0.5 * Math.cos((nowMs * Math.PI) / 2000);

  // 1. 双层无滤镜柔光外晕（复刻原版双重 drop-shadow 通透霓虹光感，零高斯卷积开销）
  ctx.lineCap = 'round';
  const outerGlowLen = beamLength * 0.72;
  ctx.beginPath();
  traceMarqueeArcSegment(ctx, geo, headDist - outerGlowLen, outerGlowLen);
  ctx.strokeStyle = style.outer;
  ctx.lineWidth = strokeWidth + Math.max(4.6, glowWidth + 1.4);
  ctx.stroke();

  const innerGlowLen = beamLength * 0.82;
  ctx.beginPath();
  traceMarqueeArcSegment(ctx, geo, headDist - innerGlowLen, innerGlowLen);
  ctx.strokeStyle = style.inner;
  ctx.lineWidth = strokeWidth + Math.max(2.2, glowWidth * 0.65);
  ctx.stroke();

  // 2. 16 段渐亮彗尾（1:1 对齐原版线宽、透明度与色相过渡曲线）
  for (let i = 0; i < MARQUEE_TAIL_SEGMENTS; i += 1) {
    const segStart = tailStart + i * stepLen;
    ctx.lineCap = i === 0 || i === MARQUEE_TAIL_SEGMENTS - 1 ? 'round' : 'butt';
    ctx.beginPath();
    traceMarqueeArcSegment(ctx, geo, segStart, stepLen + 0.35);
    ctx.strokeStyle = style.steps[i].color;
    ctx.lineWidth = style.steps[i].width;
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

  ctx.strokeStyle = mixRgba(headColor, headColor, 1, 0.55 + 0.35 * pulse);
  ctx.lineWidth = strokeWidth + 1.6;
  ctx.stroke();

  ctx.strokeStyle = mixRgba(headColor, WHITE, 0.12 * pulse, 1);
  ctx.lineWidth = strokeWidth + 0.6;
  ctx.stroke();

  ctx.strokeStyle = `rgba(255, 255, 255, ${(0.92 + 0.08 * pulse).toFixed(3)})`;
  ctx.lineWidth = Math.max(1.0, strokeWidth * 0.6);
  ctx.stroke();
}

interface MarqueeCanvasProps {
  width: number;
  height: number;
  geo: MarqueeRectGeometry;
  strokeWidth: number;
  glowWidth: number;
  cycleMs: number;
  beamLength: number;
  primaryColor: string;
  accentColor: string;
  secondaryColor: string;
  dualComet: boolean;
}

function resolveCometStyles(canvas: HTMLCanvasElement, props: MarqueeCanvasProps) {
  const primary = resolveCanvasCssColor(canvas, props.primaryColor);
  const accent = resolveCanvasCssColor(canvas, props.accentColor);
  const secondary = resolveCanvasCssColor(canvas, props.secondaryColor);
  return {
    props,
    main: cometStyle(accent, primary, props.strokeWidth),
    second: props.dualComet ? cometStyle(secondary, secondary, props.strokeWidth) : null,
  };
}

function createMarqueePainter(canvas: HTMLCanvasElement, ctx: CanvasRenderingContext2D) {
  let styles: ReturnType<typeof resolveCometStyles> | null = null;
  return (current: MarqueeCanvasProps, nowMs: number, themeChanged = false) => {
    const { geo, beamLength, strokeWidth, glowWidth } = current;
    if (geo.perimeter <= 0) return;
    const saved = styles?.props;
    if (!styles || themeChanged || saved?.strokeWidth !== strokeWidth || saved.dualComet !== current.dualComet ||
      saved.primaryColor !== current.primaryColor || saved.accentColor !== current.accentColor ||
      saved.secondaryColor !== current.secondaryColor) {
      styles = resolveCometStyles(canvas, current);
    }

    const dpr = Math.min(window.devicePixelRatio || 1, MARQUEE_MAX_PIXEL_RATIO);
    const cssW = current.width + MARQUEE_CANVAS_PAD * 2;
    const cssH = current.height + MARQUEE_CANVAS_PAD * 2;
    const bmpW = Math.max(1, Math.round(cssW * dpr));
    const bmpH = Math.max(1, Math.round(cssH * dpr));
    if (canvas.width !== bmpW || canvas.height !== bmpH) {
      canvas.width = bmpW;
      canvas.height = bmpH;
    }

    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, cssW, cssH);
    ctx.save();
    ctx.lineCap = 'round';
    ctx.lineJoin = 'round';

    const cycle = Math.max(MARQUEE_MIN_CYCLE_MS, current.cycleMs);
    const head = ((nowMs % cycle) / cycle) * geo.perimeter;
    paintComet(ctx, geo, head, beamLength, strokeWidth, glowWidth, styles.main, nowMs);
    if (styles.second) {
      const opposite = (head + geo.perimeter / 2) % geo.perimeter;
      paintComet(ctx, geo, opposite, beamLength, strokeWidth, glowWidth, styles.second, nowMs);
    }
    ctx.restore();
  };
}

const MarqueeOrbitCanvas: React.FC<MarqueeCanvasProps> = (props) => {
  const { marquee } = useDisplayClocks();
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const propsRef = useRef(props);
  propsRef.current = props;
  const paintNowRef = useRef<(() => void) | null>(null);

  useEffect(() => {
    const canvas = canvasRef.current;
    const ctx = canvas?.getContext('2d');
    if (!canvas || !ctx) return;

    const renderFrame = createMarqueePainter(canvas, ctx);
    const paint = (now: number) => renderFrame(propsRef.current, now);
    const themeObserver = typeof MutationObserver === 'function'
      ? new MutationObserver(() => renderFrame(propsRef.current, performance.now(), true))
      : null;
    if (themeObserver && typeof document !== 'undefined') {
      themeObserver.observe(document.documentElement, {
        attributes: true,
        attributeFilter: ['class', 'style', 'data-theme', 'data-palette'],
      });
    }

    paintNowRef.current = () => paint(performance.now());
    paint(performance.now());
    const unregister = marquee(paint);
    return () => {
      paintNowRef.current = null;
      unregister();
      themeObserver?.disconnect();
    };
  }, [marquee]);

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

/** 沿真实圆角矩形轮廓恒速巡航的轻量 Canvas 流光边框（零 SVG 滤镜，窗口内共享 60fps 封顶时钟）。 */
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

  const geo = buildMarqueeRectGeometry(size.width, size.height, cornerRadius, strokeWidth, MARQUEE_CANVAS_PAD);
  const beamLength = calculateMarqueeBeamLength(geo.perimeter, 1, beamRatio);
  const speed = calculateDampedMarqueeSpeed(geo.perimeter, MARQUEE_BASE_PERIMETER, Math.max(MARQUEE_MIN_CYCLE_MS, durationMs) / 1000);
  const cycleMs = speed > 0 ? (geo.perimeter / speed) * 1000 : durationMs;

  const orbitNode = motionEnabled ? (
    <MarqueeOrbitCanvas
      width={size.width}
      height={size.height}
      geo={geo}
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
