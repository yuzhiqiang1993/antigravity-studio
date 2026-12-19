import React, { useEffect, useId, useRef, useState } from 'react';
import { prefersReducedMotion, subscribeReducedMotion } from '../../../hooks/useReducedMotion';
import { fastOutSlowIn, parseHexColor, toRgba } from './canvasColorUtils';

interface HubTailSpec {
  degOffset: number;
  alphaFactor: number;
  radiusDp: number;
}

const IDLE_TAIL_SPECS: HubTailSpec[] = [
  { degOffset: -8.0, alphaFactor: 0.45, radiusDp: 1.4 },
  { degOffset: -16.0, alphaFactor: 0.25, radiusDp: 1.1 },
  { degOffset: -24.0, alphaFactor: 0.10, radiusDp: 0.8 },
];

interface HubCenterVisualProps {
  iconRef: React.RefObject<HTMLDivElement | null>;
  primary: string;
  isDark: boolean;
  isGatewayRunning: boolean;
  isWorking: boolean;
  totalRequestsToday: number;
  motionEnabled: boolean;
  contentDescription: string;
}

const HUB_TENTACLES = [
  { points: '540,0 1024,0 1024,350 700,350 540,455', period: 2200, phase: 0, angle: 8 },
  { points: '540,455 700,350 1024,350 1024,520 540,520', period: 1900, phase: 1.4, angle: 6 },
  { points: '540,580 1024,580 1024,720 650,720 540,660', period: 2400, phase: 2.8, angle: 7 },
  { points: '540,660 650,720 1024,720 1024,1024 540,1024', period: 2100, phase: 4.2, angle: 8 },
];

type HubVisualState = Pick<HubCenterVisualProps, 'primary' | 'isDark' | 'isWorking' | 'motionEnabled' | 'isGatewayRunning'> & {
  isHovered: boolean; workingAlpha: number; idleAlpha: number; hoverScale: number; blastStartTime: number;
};
type ThemeRgb = ReturnType<typeof parseHexColor>;
const cx = 45, cy = 45;

function drawWorkingOrbit(ctx: CanvasRenderingContext2D, now: number, state: HubVisualState, themeRgb: ThemeRgb) {
  if (state.workingAlpha > 0.01) {
    const wAlpha = state.workingAlpha;
    const t1 = (now % 1800) / 1800;
    const t2 = ((now + 900) % 1800) / 1800;
    const p1 = fastOutSlowIn(t1);
    const p2 = fastOutSlowIn(t2);
    const rot = ((now % 2700) / 2700) * 360;

    const pulseBaseRadius = 30;
    const pulseMaxSpread = 17;

    const r1 = pulseBaseRadius + pulseMaxSpread * p1;
    const a1 = (1 - p1) * 0.35 * wAlpha;
    if (a1 > 0.005) {
      ctx.save();
      ctx.strokeStyle = toRgba(themeRgb, a1);
      ctx.lineWidth = 1.2;
      ctx.beginPath();
      ctx.arc(cx, cy, r1, 0, Math.PI * 2);
      ctx.stroke();
      ctx.restore();
    }

    const r2 = pulseBaseRadius + pulseMaxSpread * p2;
    const a2 = (1 - p2) * 0.35 * wAlpha;
    if (a2 > 0.005) {
      ctx.save();
      ctx.strokeStyle = toRgba(themeRgb, a2);
      ctx.lineWidth = 1.2;
      ctx.beginPath();
      ctx.arc(cx, cy, r2, 0, Math.PI * 2);
      ctx.stroke();
      ctx.restore();
    }

    ctx.save();
    ctx.translate(cx, cy);
    ctx.rotate((rot * Math.PI) / 180);
    ctx.lineWidth = 1.8;
    ctx.lineCap = 'round';

    ctx.strokeStyle = toRgba(themeRgb, 0.80 * wAlpha);
    ctx.beginPath();
    ctx.arc(0, 0, 40, 0, (75 * Math.PI) / 180);
    ctx.stroke();

    ctx.strokeStyle = toRgba(themeRgb, 0.30 * wAlpha);
    ctx.beginPath();
    ctx.arc(0, 0, 40, Math.PI, (210 * Math.PI) / 180);
    ctx.stroke();

    ctx.restore();
  }
}

interface IdleGradientCache {
  key: string;
  gradient: CanvasGradient | null;
}

function drawIdleOrbit(
  ctx: CanvasRenderingContext2D,
  now: number,
  state: HubVisualState,
  themeRgb: ThemeRgb,
  gradCache: IdleGradientCache,
) {
  if (state.idleAlpha > 0.01) {
    const iAlpha = state.idleAlpha;
    const breathT = (now % 4200) / 2100;
    const breathProg = breathT <= 1 ? breathT : 2 - breathT;
    const idleBreath = fastOutSlowIn(breathProg);
    const idleRotation = ((now % 6000) / 6000) * 360;

    const haloRadius = Math.round((34 + 5 * idleBreath + (state.isHovered ? 4 : 0)) * 5) / 5;
    const peakAlpha = Math.round(((0.24 + 0.12 * idleBreath + (state.isHovered ? 0.08 : 0)) * iAlpha) * 100) / 100;
    const gradKey = `${themeRgb[0]},${themeRgb[1]},${themeRgb[2]}|${haloRadius}|${peakAlpha}`;
    let grad = gradCache.key === gradKey ? gradCache.gradient : null;
    if (!grad && typeof ctx.createRadialGradient === 'function') {
      grad = ctx.createRadialGradient(cx, cy, 0, cx, cy, haloRadius);
      grad.addColorStop(0, toRgba(themeRgb, peakAlpha));
      grad.addColorStop(0.5, toRgba(themeRgb, peakAlpha * 0.40));
      grad.addColorStop(1, 'rgba(0,0,0,0)');
      gradCache.key = gradKey;
      gradCache.gradient = grad;
    }

    if (grad) {
      ctx.save();
      ctx.fillStyle = grad;
      ctx.beginPath();
      ctx.arc(cx, cy, haloRadius, 0, Math.PI * 2);
      ctx.fill();
      ctx.restore();
    }

    const orbitRadius = 40;
    ctx.save();
    ctx.strokeStyle = toRgba(themeRgb, (state.isDark ? 0.18 : 0.12) * iAlpha);
    ctx.lineWidth = 1;
    ctx.setLineDash([4, 8]);
    ctx.beginPath();
    ctx.arc(cx, cy, orbitRadius, 0, Math.PI * 2);
    ctx.stroke();
    ctx.restore();

    ctx.save();
    for (const spec of IDLE_TAIL_SPECS) {
      const tailRad = ((idleRotation + spec.degOffset) * Math.PI) / 180;
      const tx = cx + orbitRadius * Math.cos(tailRad);
      const ty = cy + orbitRadius * Math.sin(tailRad);
      ctx.fillStyle = toRgba(themeRgb, spec.alphaFactor * iAlpha);
      ctx.beginPath();
      ctx.arc(tx, ty, spec.radiusDp, 0, Math.PI * 2);
      ctx.fill();
    }

    const rad = (idleRotation * Math.PI) / 180;
    const px = cx + orbitRadius * Math.cos(rad);
    const py = cy + orbitRadius * Math.sin(rad);

    ctx.fillStyle = toRgba(themeRgb, (0.35 + (state.isHovered ? 0.15 : 0)) * iAlpha);
    ctx.beginPath();
    ctx.arc(px, py, 3.5 + (state.isHovered ? 1 : 0), 0, Math.PI * 2);
    ctx.fill();

    ctx.fillStyle = toRgba(themeRgb, 0.95 * iAlpha);
    ctx.beginPath();
    ctx.arc(px, py, 1.8, 0, Math.PI * 2);
    ctx.fill();
    ctx.restore();
  }
}

function drawRequestBlast(ctx: CanvasRenderingContext2D, now: number, state: HubVisualState, themeRgb: ThemeRgb) {
  const blastElapsed = now - state.blastStartTime;
  if (blastElapsed >= 0 && blastElapsed < 650) {
    const blastT = blastElapsed / 650;
    const currentBlastProgress = fastOutSlowIn(blastT);
    const currentBlastAlpha = 0.65 * (1 - blastT);
    const blastRadius = 26 + 26 * currentBlastProgress;
    ctx.save();
    ctx.strokeStyle = toRgba(themeRgb, currentBlastAlpha * (state.isDark ? 0.85 : 0.65));
    ctx.lineWidth = Math.max(0.5, 2.2 - 1.2 * currentBlastProgress);
    ctx.beginPath();
    ctx.arc(cx, cy, blastRadius, 0, Math.PI * 2);
    ctx.stroke();
    ctx.restore();
  }
}

function advanceHubState(state: HubVisualState, dt: number, allowMotion: boolean,
  targetWorking: number, targetIdle: number, targetHoverScale: number) {
  const step = allowMotion ? dt / 400 : 1;
  const approach = (value: number, target: number) => {
    if (value < target) return Math.min(target, value + step);
    if (value > target) return Math.max(target, value - step);
    return value;
  };
  state.workingAlpha = approach(state.workingAlpha, targetWorking);
  state.idleAlpha = approach(state.idleAlpha, targetIdle);
  if (allowMotion) {
    state.hoverScale += (targetHoverScale - state.hoverScale) * Math.min(1, dt * 0.015);
  } else {
    state.hoverScale = 1;
    state.blastStartTime = -Infinity;
  }
}

function syncHubDomTransforms(
  tentacles: NodeListOf<SVGGElement> | undefined,
  iconElem: HTMLDivElement | null,
  now: number,
  allowMotion: boolean,
  workingAlpha: number,
  hoverScale: number,
  domCache: { lastTentacleTime: number; tentaclesSettledZero: boolean; lastTentacleTransforms: string[]; lastIconTransform: string },
) {
  const isZeroSwing = !allowMotion || workingAlpha === 0;
  if ((isZeroSwing && !domCache.tentaclesSettledZero) || (!isZeroSwing && now - domCache.lastTentacleTime >= 32)) {
    domCache.lastTentacleTime = now;
    domCache.tentaclesSettledZero = isZeroSwing;
    tentacles?.forEach((element, index) => {
      const { period, phase, angle } = HUB_TENTACLES[index];
      const swing = isZeroSwing ? 0 : Math.sin((now * Math.PI * 2) / period + phase) * angle * workingAlpha;
      const quantized = Math.abs(swing) < 0.05 ? '0' : swing.toFixed(1);
      const nextTransform = `translate(540 0) skewY(${quantized}) translate(-540 0)`;
      if (domCache.lastTentacleTransforms[index] !== nextTransform) {
        domCache.lastTentacleTransforms[index] = nextTransform;
        element.setAttribute('transform', nextTransform);
      }
    });
  }
  if (iconElem) {
    const finalScale = allowMotion ? hoverScale : 1;
    const nextIconTransform = `scale(${finalScale.toFixed(4)})`;
    if (domCache.lastIconTransform !== nextIconTransform) {
      domCache.lastIconTransform = nextIconTransform;
      iconElem.style.transform = nextIconTransform;
    }
  }
}

/** 工作态对齐触手节流间隔（~30fps），避免高刷屏无效重绘。 */
const HUB_WORKING_FRAME_MS = 32;
/** 待机态（90x90 小画布缓慢绕轨）采用 ~15fps 定时器驱动，不空转 rAF 唤醒 VSync。 */
const HUB_IDLE_FRAME_MS = 66;
const HUB_MAX_PIXEL_RATIO = 2;

function isHubWindowFocused(): boolean {
  return typeof document.hasFocus === 'function' ? document.hasFocus() : true;
}

function mountHubAnimation(canvas: HTMLCanvasElement, ctx: CanvasRenderingContext2D, mark: SVGSVGElement | null,
  iconRef: HubCenterVisualProps['iconRef'], stateRef: React.RefObject<HubVisualState>, invalidateRef: React.RefObject<(() => void) | null>) {
  const tentacles = mark?.querySelectorAll<SVGGElement>('[data-hub-tentacle]');
  let disposed = false;
  let timerId: ReturnType<typeof setTimeout> | null = null;
  let lastTime = performance.now();
  let lastPrimary = '';
  let cachedThemeRgb = parseHexColor(stateRef.current.primary);
  const gradCache: IdleGradientCache = { key: '', gradient: null };
  const domCache = { lastTentacleTime: 0, tentaclesSettledZero: false, lastTentacleTransforms: [] as string[], lastIconTransform: '' };

  const clearScheduled = () => {
    if (timerId !== null) window.clearTimeout(timerId);
    timerId = null;
  };

  const render = (now: number) => {
    timerId = null;
    if (disposed) return;
    const state = stateRef.current;
    const allowMotion = state.motionEnabled && !prefersReducedMotion() && !document.hidden;
    const targetWorking = state.isGatewayRunning && state.isWorking ? 1 : 0;
    const targetIdle = state.isGatewayRunning && !state.isWorking ? 1 : 0;
    const targetHoverScale = state.isHovered ? 1.04 : 1.0;

    const dt = Math.min(100, Math.max(0, now - lastTime));
    lastTime = now;

    advanceHubState(state, dt, allowMotion, targetWorking, targetIdle, targetHoverScale);

    const dpr = Math.min(window.devicePixelRatio || 1, HUB_MAX_PIXEL_RATIO);
    if (canvas.width !== 90 * dpr || canvas.height !== 90 * dpr) {
      canvas.width = 90 * dpr;
      canvas.height = 90 * dpr;
      gradCache.key = '';
    }
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, 90, 90);

    if (state.primary !== lastPrimary) {
      lastPrimary = state.primary;
      cachedThemeRgb = parseHexColor(state.primary);
      gradCache.key = '';
    }
    const themeRgb = cachedThemeRgb;

    if (allowMotion) {
      drawWorkingOrbit(ctx, now, state, themeRgb);
      drawIdleOrbit(ctx, now, state, themeRgb, gradCache);
      drawRequestBlast(ctx, now, state, themeRgb);
    }
    syncHubDomTransforms(tentacles, iconRef.current, now, allowMotion, state.workingAlpha, state.hoverScale, domCache);

    if (!allowMotion) return;
    const blastElapsed = now - state.blastStartTime;
    const isSteadyIdle =
      state.workingAlpha === targetWorking &&
      state.workingAlpha === 0 &&
      state.idleAlpha === targetIdle &&
      Math.abs(targetHoverScale - state.hoverScale) < 0.0005 &&
      (blastElapsed < 0 || blastElapsed >= 650);
    // 网关关闭稳态或窗口失焦待机稳态直接休眠，不再后台定时唤醒。
    if (isSteadyIdle && (targetIdle === 0 || !isHubWindowFocused())) return;
    const delayMs = isSteadyIdle ? HUB_IDLE_FRAME_MS : HUB_WORKING_FRAME_MS;
    timerId = window.setTimeout(() => render(performance.now()), delayMs);
  };

  const invalidate = () => {
    if (disposed) return;
    clearScheduled();
    render(performance.now());
  };
  invalidateRef.current = invalidate;
  const unsubscribeMotion = subscribeReducedMotion(invalidate);
  const resizeObserver = new ResizeObserver(invalidate);
  resizeObserver.observe(canvas);
  const themeObserver = new MutationObserver(invalidate);
  themeObserver.observe(document.documentElement, {
    attributes: true,
    attributeFilter: ['class', 'style', 'data-theme', 'data-palette'],
  });
  window.addEventListener('resize', invalidate);
  window.addEventListener('focus', invalidate);
  window.addEventListener('blur', invalidate);
  document.addEventListener('visibilitychange', invalidate);
  invalidate();
  return () => {
    disposed = true;
    invalidateRef.current = null;
    unsubscribeMotion();
    resizeObserver.disconnect();
    themeObserver.disconnect();
    window.removeEventListener('resize', invalidate);
    window.removeEventListener('focus', invalidate);
    window.removeEventListener('blur', invalidate);
    document.removeEventListener('visibilitychange', invalidate);
    clearScheduled();
  };
}

function HubMark({ markRef, markId, contentDescription, primary }: {
  markRef: React.RefObject<SVGSVGElement | null>;
  markId: string;
  contentDescription: string;
  primary: string;
}) {
  return (
    <svg
      ref={markRef}
      role="img"
      aria-label={contentDescription}
      className="h-[60px] w-[60px]"
      viewBox="0 0 1024 1024"
      fill={primary}
    >
      <defs>
        <mask id={`${markId}-mask`} maskUnits="userSpaceOnUse" x="0" y="0" width="1024" height="1024" style={{ maskType: 'alpha' }}>
          <image href="/ic_logo_transparent.svg" width="1024" height="1024" />
        </mask>
        {HUB_TENTACLES.map(({ points }, index) => (
          <clipPath key={index} id={`${markId}-arm-${index}`}>
            <polygon points={points} />
          </clipPath>
        ))}
      </defs>
      <path mask={`url(#${markId}-mask)`} d="M0 0H540V1024H0Z M540 520H1024V580H540Z" />
      {HUB_TENTACLES.map((_, index) => (
        <g key={index} data-hub-tentacle={index}>
          <g clipPath={`url(#${markId}-arm-${index})`}>
            <rect width="1024" height="1024" mask={`url(#${markId}-mask)`} />
          </g>
        </g>
      ))}
    </svg>
  );
}

export function HubCenterVisual({
  iconRef,
  primary,
  isDark,
  isGatewayRunning,
  isWorking,
  totalRequestsToday,
  motionEnabled,
  contentDescription,
}: HubCenterVisualProps) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const invalidateRef = useRef<(() => void) | null>(null);
  const markRef = useRef<SVGSVGElement | null>(null);
  const markId = useId();
  const [isHovered, setIsHovered] = useState(false);

  const stateRef = useRef({
    primary,
    isDark,
    isGatewayRunning,
    isWorking,
    motionEnabled,
    isHovered,
    workingAlpha: isGatewayRunning && isWorking ? 1 : 0,
    idleAlpha: isGatewayRunning && !isWorking ? 1 : 0,
    hoverScale: 1.0,
    blastStartTime: -Infinity,
  });

  stateRef.current.primary = primary;
  stateRef.current.isDark = isDark;
  stateRef.current.isGatewayRunning = isGatewayRunning;
  stateRef.current.isWorking = isWorking;
  stateRef.current.motionEnabled = motionEnabled;
  stateRef.current.isHovered = isHovered;

  const previousRequests = useRef(totalRequestsToday);
  useEffect(() => {
    if (totalRequestsToday > previousRequests.current && isGatewayRunning && motionEnabled && !prefersReducedMotion()) {
      stateRef.current.blastStartTime = performance.now();
    }
    previousRequests.current = totalRequestsToday;
  }, [totalRequestsToday, isGatewayRunning, motionEnabled]);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return undefined;
    const ctx = canvas.getContext('2d');
    if (!ctx) return undefined;

    return mountHubAnimation(canvas, ctx, markRef.current, iconRef, stateRef, invalidateRef);
  }, [iconRef]);

  // 仅当视觉状态变化时触发重绘，杜绝无依赖数组导致的每次渲染强制触发
  useEffect(() => {
    invalidateRef.current?.();
  }, [primary, isDark, isGatewayRunning, isWorking, totalRequestsToday, motionEnabled, isHovered]);

  return (
    <div
      className="relative flex h-[90px] w-[90px] items-center justify-center pt-0.5"
      onMouseEnter={() => setIsHovered(true)}
      onMouseLeave={() => setIsHovered(false)}
      style={{ userSelect: 'none' }}
    >
      <canvas
        ref={canvasRef}
        className="pointer-events-none absolute inset-0 h-[90px] w-[90px]"
        style={{ width: 90, height: 90 }}
      />

      <div
        ref={iconRef}
        className="relative flex h-[62px] w-[62px] cursor-pointer items-center justify-center transition-transform duration-75"
        style={{ willChange: 'transform' }}
      >
        <HubMark markRef={markRef} markId={markId} contentDescription={contentDescription} primary={primary} />
      </div>
    </div>
  );
}
