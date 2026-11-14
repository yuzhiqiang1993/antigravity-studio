import React, { useEffect, useLayoutEffect, useId, useMemo, useRef, useState } from 'react';
import { useTranslation } from '../../../i18n';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { useReducedMotion, prefersReducedMotion, subscribeReducedMotion } from '../../../hooks/useReducedMotion';
import { formatGroupedInt, splitLatencyText } from '../types';
import { themePrimary } from './hostTheme';
import { TopologyPin } from './TopologyPin';
import { accountPoolStrategyLabel } from '../../../utils/accountPoolStrategy';

export interface HubPinItem {
  id: string;
  top: number | string;
  ringColor?: string;
  dotColor?: string;
  requestId?: string;
  isActive?: boolean;
}

export interface StudioGatewayHubProps {
  gatewayPort: number;
  isGatewayRunning: boolean;
  totalRequestsToday: number;
  avgLatencyText: string;
  activeChannelsCount: number;
  activeSessionCount: number;
  routingStrategyName: string;
  isDark: boolean;
  /** 中枢容器挂载/尺寸变化时回传真实 DOM 元素（用于连线锚点） */
  onHubPositioned: (element: HTMLElement) => void;
  /** 中枢中心图标挂载/尺寸变化时回传真实 DOM 元素 */
  onCenterIconPositioned?: (element: HTMLElement) => void;
  onCopyAddress?: () => void;
  /** 严格跟随实际接入光缆/虚线的端点引脚（无光缆时不渲染无头半圆） */
  leftPins?: HubPinItem[];
  /** 严格跟随实际引出光缆/虚线的端点引脚（无光缆时不渲染无头半圆） */
  rightPins?: HubPinItem[];
  onRequestHover?: (requestId: string | null) => void;
  motionEnabled?: boolean;
  className?: string;
}

/** 本地调度中枢：稳定卡片、CMP 图标光效、可复制地址与 2x2 指标。 */
export const StudioGatewayHub: React.FC<StudioGatewayHubProps> = ({
  gatewayPort,
  isGatewayRunning,
  totalRequestsToday,
  avgLatencyText,
  activeChannelsCount,
  activeSessionCount,
  routingStrategyName,
  isDark,
  onHubPositioned,
  onCenterIconPositioned,
  onCopyAddress,
  leftPins,
  rightPins,
  onRequestHover,
  motionEnabled = true,
  className,
}) => {
  const { s } = useTranslation();
  const hubRef = useRef<HTMLDivElement | null>(null);
  const iconRef = useRef<HTMLDivElement | null>(null);
  const [isAddressHovered, setIsAddressHovered] = useState(false);
  const isWorking = activeChannelsCount > 0 || activeSessionCount > 0;
  const reduceMotion = useReducedMotion();
  const primary = themePrimary();
  const strategyName = useMemo(() => formatStrategyName(routingStrategyName, s), [routingStrategyName, s]);
  const latency = useMemo(() => splitLatencyText(avgLatencyText), [avgLatencyText]);
  const formattedCount = useMemo(() => formatGroupedInt(totalRequestsToday), [totalRequestsToday]);

  // 真实 DOM 边界测量：中枢外框 + 中心图标
  useLayoutEffect(() => {
    const element = hubRef.current;
    if (!element) return undefined;
    const report = () => onHubPositioned(element);
    report();
    const observer = new ResizeObserver(report);
    observer.observe(element);
    window.addEventListener('resize', report);
    return () => {
      observer.disconnect();
      window.removeEventListener('resize', report);
    };
  }, [onHubPositioned]);

  useEffect(() => {
    const element = iconRef.current;
    if (!element || !onCenterIconPositioned) return undefined;
    const report = () => onCenterIconPositioned(element);
    report();
    const observer = new ResizeObserver(report);
    observer.observe(element);
    window.addEventListener('resize', report);
    return () => {
      observer.disconnect();
      window.removeEventListener('resize', report);
    };
  }, [onCenterIconPositioned]);

  const cardBorderColor = isGatewayRunning
    ? `color-mix(in srgb, ${primary} ${isDark ? 30 : 25}%, var(--md-sys-color-outline-variant))`
    : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)';

  return (
    <div
      ref={hubRef}
      data-topo-hub="true"
      className={`relative ${className ?? 'shrink-0'}`}
      style={{
        width: 176,
        height: 268,
        borderRadius: 20,
        backgroundColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #0D131F) 96%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-container-high, #FFFFFF) 96%, transparent)',
        border: `1.2px solid ${cardBorderColor}`,
        boxShadow: isDark
          ? '0 12px 28px -10px rgba(0, 0, 0, 0.45), 0 0 0 1px rgba(255, 255, 255, 0.05)'
          : '0 10px 24px -10px rgba(15, 23, 42, 0.12), 0 0 0 1px rgba(15, 23, 42, 0.04)',
        display: 'flex',
        flexDirection: 'column',
      }}
    >
      {/* 中枢左侧物理接驳端子 (严格跟随实际接入光缆/虚线，无光缆时不渲染无头半圆) */}
      {leftPins?.map((pin) => (
        <TopologyPin
          key={pin.id}
          side="left"
          top={pin.top}
          ringColor={pin.ringColor ?? (isGatewayRunning ? 'color-mix(in srgb, var(--md-sys-color-primary) 90%, transparent)' : cardBorderColor)}
          dotColor={pin.dotColor ?? (isGatewayRunning ? primary : 'var(--studio-text-tertiary)')}
          requestId={pin.requestId}
          onHover={onRequestHover}
          isActive={pin.isActive}
        />
      ))}

      {/* 中枢右侧物理接驳端子 (严格跟随实际引出光缆/虚线，无光缆时不渲染无头半圆) */}
      {rightPins?.map((pin) => (
        <TopologyPin
          key={pin.id}
          side="right"
          top={pin.top}
          ringColor={pin.ringColor ?? (isGatewayRunning ? 'color-mix(in srgb, var(--md-sys-color-primary) 90%, transparent)' : cardBorderColor)}
          dotColor={pin.dotColor ?? (isGatewayRunning ? primary : 'var(--studio-text-tertiary)')}
          requestId={pin.requestId}
          onHover={onRequestHover}
          isActive={pin.isActive}
        />
      ))}

      <div className="flex h-full w-full flex-col items-center justify-between px-2.5 py-3">
        <HubCenterVisual
          iconRef={iconRef}
          primary={primary}
          isDark={isDark}
          isGatewayRunning={isGatewayRunning}
          isWorking={isWorking}
          totalRequestsToday={totalRequestsToday}
          motionEnabled={motionEnabled && !reduceMotion}
          contentDescription={s.topologyGatewayHubContentDesc}
        />

        {/* 网关地址：常亮状态点、悬停提示与点击复制 */}
        <StudioTooltip
          text={
            isGatewayRunning
              ? interpolatePort(s.overviewGatewayRunningTooltip, gatewayPort)
              : s.overviewGatewayStoppedTooltip
          }
        >
          <button
            type="button"
            onClick={onCopyAddress}
            onMouseEnter={() => setIsAddressHovered(true)}
            onMouseLeave={() => setIsAddressHovered(false)}
            disabled={!onCopyAddress}
            className="flex items-center gap-1.5 rounded-md border px-2.5 py-1 transition-colors disabled:cursor-default"
            style={{
              backgroundColor: isAddressHovered && onCopyAddress
                ? 'var(--md-sys-color-surface-container-highest)'
                : isDark
                  ? 'var(--md-sys-color-surface-container-lowest)'
                  : 'var(--md-sys-color-surface-variant)',
              borderColor: 'var(--md-sys-color-outline-variant)',
              borderWidth: 0.8,
              cursor: onCopyAddress ? 'pointer' : 'default',
            }}
          >
            <span
              aria-hidden="true"
              className="h-1.5 w-1.5 shrink-0 rounded-full"
              style={{
                backgroundColor: isGatewayRunning
                  ? 'var(--studio-badge-success-dot)'
                  : 'var(--studio-badge-neutral-dot)',
              }}
            />
            <span
              className="whitespace-nowrap font-mono text-[11px] font-semibold"
              style={{
                color: isGatewayRunning
                  ? 'var(--studio-text-primary)'
                  : 'var(--studio-text-tertiary)',
              }}
            >
              127.0.0.1:{gatewayPort}
            </span>
          </button>
        </StudioTooltip>

        {/* 3. 底部：2x2 指标看板 */}
        <div className="flex w-full flex-col gap-2">
          {/* 细分割线 */}
          <div
            className="h-px w-full"
            style={{
              background: 'linear-gradient(to right, transparent, var(--md-sys-color-outline-variant), transparent)',
            }}
          />

          <div className="relative flex w-full flex-col gap-2.5">
            {/* 纵向分隔线：两列之间的极淡渐变轴线，强化看板结构 */}
            <div
              aria-hidden="true"
              className="pointer-events-none absolute bottom-0 left-1/2 top-0 w-px -translate-x-1/2"
              style={{
                background: `linear-gradient(to bottom, transparent, ${isDark ? 'rgba(148, 163, 184, 0.22)' : 'rgba(100, 116, 139, 0.18)'}, transparent)`,
              }}
            />

            {/* 第一行：活跃会话 & 账号池策略 */}
            <div className="flex w-full gap-2.5">
              <div className="min-w-0 flex-1">
                <div className="text-[10px] font-medium leading-4" style={{ color: 'var(--studio-text-secondary)' }}>
                  {s.topologyGatewayActiveSessions}
                </div>
                <div
                  className="mt-0.5 text-[14px] font-semibold leading-5 tabular-nums"
                  style={{ color: activeSessionCount > 0 ? 'var(--studio-text-accent)' : 'var(--studio-text-primary)' }}
                >
                  {activeSessionCount}
                  {s.topologyGatewayActiveUnit.trim() !== '' && (
                    <span
                      className="ml-0.5 text-[10.5px] font-normal leading-none"
                      style={{ color: 'var(--studio-text-tertiary)' }}
                    >
                      {s.topologyGatewayActiveUnit}
                    </span>
                  )}
                </div>
              </div>

              <div className="min-w-0 flex-1">
                <div className="text-[10px] font-medium leading-4" style={{ color: 'var(--studio-text-secondary)' }}>
                  {s.topologyGatewayPoolStrategy}
                </div>
                <div
                  className="mt-0.5 truncate text-[14px] font-semibold leading-5"
                  style={{ color: 'var(--studio-text-primary)' }}
                  title={strategyName}
                >
                  {strategyName}
                </div>
              </div>
            </div>

            {/* 第二行：今日请求 & 平均耗时 */}
            <div className="flex w-full gap-2.5">
              <div className="min-w-0 flex-1">
                <StudioTooltip text={s.topologyGatewayTodayRequestsTooltip} className="w-full">
                  <div className="w-full">
                    <div className="text-[10px] font-medium leading-4" style={{ color: 'var(--studio-text-secondary)' }}>
                      {s.topologyGatewayTodayRequests}
                    </div>
                    <div className="mt-0.5 text-[14px] font-semibold leading-5 tabular-nums" style={{ color: 'var(--studio-text-primary)' }}>
                      {formattedCount}
                      {s.topologyGatewayTodayRequestsUnit.trim() !== '' && (
                        <span
                          className="ml-0.5 text-[10.5px] font-normal leading-none"
                          style={{ color: 'var(--studio-text-tertiary)' }}
                        >
                          {s.topologyGatewayTodayRequestsUnit}
                        </span>
                      )}
                    </div>
                  </div>
                </StudioTooltip>
              </div>

              <div className="min-w-0 flex-1">
                <StudioTooltip text={s.topologyGatewayAvgLatencyTooltip} className="w-full">
                  <div className="w-full">
                    <div className="text-[10px] font-medium leading-4" style={{ color: 'var(--studio-text-secondary)' }}>
                      {s.topologyGatewayAvgLatency}
                    </div>
                    <div className="mt-0.5 text-[14px] font-semibold leading-5 tabular-nums">
                      <span className="font-mono" style={{ color: 'var(--studio-text-success)' }}>
                        {latency.value}
                      </span>
                      <span
                        className="ml-0.5 text-[10.5px] font-normal leading-none"
                        style={{ color: 'var(--studio-text-secondary)' }}
                      >
                        {latency.unit}
                      </span>
                    </div>
                  </div>
                </StudioTooltip>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
};

// =============================================================================
// CMP HubCenterVisual: 1:1 照抄 Compose Multiplatform 原生 Canvas 动效
// 参考源: com/yuzhiqiang/antigravity/ui/screens/routing/components/StudioGatewayHub.kt
// 采用原生 Canvas (cx=40, cy=40) 绘制，彻底杜绝 WebKit SVG 偏心甩飞与图层错位问题。
// =============================================================================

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

/** FastOutSlowInEasing (Cubic-Bezier 0.4, 0, 0.2, 1) 精确求解器（对齐 CMP） */
function fastOutSlowIn(t: number): number {
  const clamped = Math.max(0, Math.min(1, t));
  let u = clamped;
  for (let i = 0; i < 4; i += 1) {
    const f = (3 * (1 - u) * (1 - u) * u * 0.4) + (3 * (1 - u) * u * u * 0.2) + (u * u * u) - clamped;
    const df = (3 * (1 - u) * (1 - u) * 0.4) + (6 * (1 - u) * u * -0.2) + (3 * u * u * 0.8);
    if (Math.abs(df) < 1e-5) break;
    u -= f / df;
    u = Math.max(0, Math.min(1, u));
  }
  return (3 * (1 - u) * u * u) + (u * u * u);
}

function parseHexColor(color: string): [number, number, number] {
  if (color.startsWith('#')) {
    const hex = color.replace('#', '');
    const num = Number.parseInt(hex.length === 3 ? hex.split('').map((c) => c + c).join('') : hex, 16);
    return [(num >> 16) & 255, (num >> 8) & 255, num & 255];
  }
  return [2, 132, 199];
}

function toRgba(rgb: [number, number, number], alpha: number): string {
  return `rgba(${rgb[0]}, ${rgb[1]}, ${rgb[2]}, ${Math.max(0, Math.min(1, alpha))})`;
}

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

// 分界线穿过触手之间的留白，保留原始 SVG 轮廓；x=540 是固定的接合轴。
const HUB_TENTACLES = [
  { points: '540,0 1024,0 1024,350 700,350 540,455', period: 2200, phase: 0, angle: 8 },
  { points: '540,455 700,350 1024,350 1024,520 540,520', period: 1900, phase: 1.4, angle: 6 },
  { points: '540,580 1024,580 1024,720 650,720 540,660', period: 2400, phase: 2.8, angle: 7 },
  { points: '540,660 650,720 1024,720 1024,1024 540,1024', period: 2100, phase: 4.2, angle: 8 },
];

function HubCenterVisual({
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

  // 状态与激波引用（保持时钟连续）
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

  // 更新瞬态输入
  stateRef.current.primary = primary;
  stateRef.current.isDark = isDark;
  stateRef.current.isGatewayRunning = isGatewayRunning;
  stateRef.current.isWorking = isWorking;
  stateRef.current.motionEnabled = motionEnabled;
  stateRef.current.isHovered = isHovered;

  // 激波触发（当今日请求递增时触发 650ms 扩散，1:1 对齐 CMP LaunchedEffect）
  const previousRequests = useRef(totalRequestsToday);
  useEffect(() => {
    if (totalRequestsToday > previousRequests.current && isGatewayRunning && motionEnabled && !prefersReducedMotion()) {
      stateRef.current.blastStartTime = performance.now();
    }
    previousRequests.current = totalRequestsToday;
  }, [totalRequestsToday, isGatewayRunning, motionEnabled]);

  // 动画主循环（1:1 照抄 CMP DrawScope 阶段绘制）
  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return undefined;
    const ctx = canvas.getContext('2d');
    if (!ctx) return undefined;

    const tentacles = markRef.current?.querySelectorAll<SVGGElement>('[data-hub-tentacle]');
    let disposed = false;
    let rafId = 0;
    let lastTime = performance.now();
    let lastTentacleTime = 0;
    let lastPrimary = '';
    let cachedThemeRgb = parseHexColor(stateRef.current.primary);
    const lastTentacleTransforms: string[] = [];
    let lastIconTransform = '';

    const render = (now: number, force = false) => {
      rafId = 0;
      if (disposed) return;
      const state = stateRef.current;
      // 隐藏时仍落到静态最终态，避免偏好切换被跳过或恢复后重现旧激波。
      const allowMotion = state.motionEnabled && !prefersReducedMotion() && !document.hidden;
      const targetWorking = state.isGatewayRunning && state.isWorking ? 1 : 0;
      const targetIdle = state.isGatewayRunning && !state.isWorking ? 1 : 0;
      const targetHoverScale = state.isHovered ? 1.04 : 1.0;
      const blastElapsedCheck = now - state.blastStartTime;
      const isSteadyIdle =
        state.workingAlpha === targetWorking &&
        state.workingAlpha === 0 &&
        state.idleAlpha === targetIdle &&
        Math.abs(targetHoverScale - state.hoverScale) < 0.0005 &&
        (blastElapsedCheck < 0 || blastElapsedCheck >= 650);
      // 空闲稳态节流至 ~30fps；工作/过渡态限制最高 ~60fps，避免 120Hz 屏幕下双倍重绘
      const minFrameInterval = isSteadyIdle ? 32 : 15;
      if (allowMotion && !force && now - lastTime < minFrameInterval) {
        rafId = requestAnimationFrame(render);
        return;
      }

      const dt = Math.min(100, now - lastTime);
      lastTime = now;

      // 1. 平滑状态过渡（400ms 丝滑过渡，1:1 对齐 CMP animateFloatAsState tween 400ms）
      const alphaStep = allowMotion ? dt / 400 : 1;
      if (!allowMotion) {
        state.hoverScale = 1;
        state.blastStartTime = -Infinity;
      }
      if (state.workingAlpha < targetWorking) {
        state.workingAlpha = Math.min(targetWorking, state.workingAlpha + alphaStep);
      } else if (state.workingAlpha > targetWorking) {
        state.workingAlpha = Math.max(targetWorking, state.workingAlpha - alphaStep);
      }
      if (state.idleAlpha < targetIdle) {
        state.idleAlpha = Math.min(targetIdle, state.idleAlpha + alphaStep);
      } else if (state.idleAlpha > targetIdle) {
        state.idleAlpha = Math.max(targetIdle, state.idleAlpha - alphaStep);
      }

      // 悬停缩放（1.0 -> 1.04）
      if (allowMotion) state.hoverScale += (targetHoverScale - state.hoverScale) * Math.min(1, dt * 0.015);

      // DPR 适配
      const dpr = window.devicePixelRatio || 1;
      if (canvas.width !== 90 * dpr || canvas.height !== 90 * dpr) {
        canvas.width = 90 * dpr;
        canvas.height = 90 * dpr;
      }
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, 90, 90);

      const cx = 45;
      const cy = 45;
      if (state.primary !== lastPrimary) {
        lastPrimary = state.primary;
        cachedThemeRgb = parseHexColor(state.primary);
      }
      const themeRgb = cachedThemeRgb;

      if (allowMotion) {
        // ========================================================
        // 1. 【工作状态】：高能雷达声波双层扩散 + 从容流转能量光弧
        // ========================================================
        if (state.workingAlpha > 0.01) {
          const wAlpha = state.workingAlpha;
          // CMP: p1 1800ms restart, p2 1800ms restart with 900ms delay
          const t1 = (now % 1800) / 1800;
          const t2 = ((now + 900) % 1800) / 1800;
          const p1 = fastOutSlowIn(t1);
          const p2 = fastOutSlowIn(t2);
          const rot = ((now % 2700) / 2700) * 360; // 2700ms linear

          const pulseBaseRadius = 30;
          const pulseMaxSpread = 17;

          // 雷达波 1（舒缓向外延展）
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

          // 雷达波 2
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

          // 反应堆外层能量光弧（主弧 75 度，辅弧 30 度，从容平稳旋转）
          ctx.save();
          ctx.translate(cx, cy);
          ctx.rotate((rot * Math.PI) / 180);
          ctx.lineWidth = 1.8;
          ctx.lineCap = 'round';

          // 主弧 0° 到 75°
          ctx.strokeStyle = toRgba(themeRgb, 0.80 * wAlpha);
          ctx.beginPath();
          ctx.arc(0, 0, 40, 0, (75 * Math.PI) / 180);
          ctx.stroke();

          // 辅弧 180° 到 210° (30 度)
          ctx.strokeStyle = toRgba(themeRgb, 0.30 * wAlpha);
          ctx.beginPath();
          ctx.arc(0, 0, 40, Math.PI, (210 * Math.PI) / 180);
          ctx.stroke();

          ctx.restore();
        }

        // ========================================================
        // 2. 【空闲状态】：待机柔和光学径向羽化辉光 + 虚线轨道与彗星流光尾迹微粒
        // ========================================================
        if (state.idleAlpha > 0.01) {
          const iAlpha = state.idleAlpha;
          // CMP: breath 2100ms reverse, rotation 6000ms restart
          const breathT = (now % 4200) / 2100;
          const breathProg = breathT <= 1 ? breathT : 2 - breathT;
          const idleBreath = fastOutSlowIn(breathProg);
          const idleRotation = ((now % 6000) / 6000) * 360;

          // 光学径向羽化辉光
          const haloRadius = 34 + 5 * idleBreath + (state.isHovered ? 4 : 0);
          const peakAlpha = (0.24 + 0.12 * idleBreath + (state.isHovered ? 0.08 : 0)) * iAlpha;
          const grad = ctx.createRadialGradient(cx, cy, 0, cx, cy, haloRadius);
          grad.addColorStop(0, toRgba(themeRgb, peakAlpha));
          grad.addColorStop(0.5, toRgba(themeRgb, peakAlpha * 0.40));
          grad.addColorStop(1, 'rgba(0,0,0,0)');

          ctx.save();
          ctx.fillStyle = grad;
          ctx.beginPath();
          ctx.arc(cx, cy, haloRadius, 0, Math.PI * 2);
          ctx.fill();
          ctx.restore();

          // 极简虚线待机轨道（r=40, dash 4 8）
          const orbitRadius = 40;
          ctx.save();
          ctx.strokeStyle = toRgba(themeRgb, (state.isDark ? 0.18 : 0.12) * iAlpha);
          ctx.lineWidth = 1;
          ctx.setLineDash([4, 8]);
          ctx.beginPath();
          ctx.arc(cx, cy, orbitRadius, 0, Math.PI * 2);
          ctx.stroke();
          ctx.restore();

          // 彗星流光尾迹微粒与主巡航微粒（共用单次 save/restore，消除循环内状态栈开销）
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

          // 主巡航微粒（粒子外圈柔光 + 实心能量核）
          const rad = (idleRotation * Math.PI) / 180;
          const px = cx + orbitRadius * Math.cos(rad);
          const py = cy + orbitRadius * Math.sin(rad);

          // 粒子外圈柔光
          ctx.fillStyle = toRgba(themeRgb, (0.35 + (state.isHovered ? 0.15 : 0)) * iAlpha);
          ctx.beginPath();
          ctx.arc(px, py, 3.5 + (state.isHovered ? 1 : 0), 0, Math.PI * 2);
          ctx.fill();

          // 实心能量核
          ctx.fillStyle = toRgba(themeRgb, 0.95 * iAlpha);
          ctx.beginPath();
          ctx.arc(px, py, 1.8, 0, Math.PI * 2);
          ctx.fill();
          ctx.restore();
        }

        // ========================================================
        // 3. 【数据激波 (Blast Wave)】：新请求通过中枢时的瞬态扩散能量激波环
        // ========================================================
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

      // 4. 主体不再整体心跳，四根触手错峰摆动；接合轴不位移，停工时沿用 400ms 归位。
      // 触手周期长达 1.9s~2.4s 且最大摆角仅 6°~8°，按 ~30fps 与 0.1°（约 0.04px 亚像素）量化更新，
      // 避免工作态每帧改写 SVG DOM 引发 1024x1024 mask 重光栅化。
      if (!allowMotion || state.workingAlpha === 0 || now - lastTentacleTime >= 32) {
        lastTentacleTime = now;
        tentacles?.forEach((element, index) => {
          const { period, phase, angle } = HUB_TENTACLES[index];
          const swing = allowMotion
            ? Math.sin(now * Math.PI * 2 / period + phase) * angle * state.workingAlpha
            : 0;
          const quantized = Math.abs(swing) < 0.05 ? '0' : swing.toFixed(1);
          const nextTransform = `translate(540 0) skewY(${quantized}) translate(-540 0)`;
          if (lastTentacleTransforms[index] !== nextTransform) {
            lastTentacleTransforms[index] = nextTransform;
            element.setAttribute('transform', nextTransform);
          }
        });
      }
      const finalScale = allowMotion ? state.hoverScale : 1;

      const iconElem = iconRef.current;
      if (iconElem) {
        const nextIconTransform = `scale(${finalScale.toFixed(4)})`;
        if (lastIconTransform !== nextIconTransform) {
          lastIconTransform = nextIconTransform;
          iconElem.style.transform = nextIconTransform;
        }
      }

      if (allowMotion) rafId = requestAnimationFrame(render);
    };

    const invalidate = () => {
      if (disposed) return;
      if (rafId) cancelAnimationFrame(rafId);
      render(performance.now(), true);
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
    document.addEventListener('visibilitychange', invalidate);
    invalidate();
    return () => {
      disposed = true;
      invalidateRef.current = null;
      unsubscribeMotion();
      resizeObserver.disconnect();
      themeObserver.disconnect();
      window.removeEventListener('resize', invalidate);
      document.removeEventListener('visibilitychange', invalidate);
      if (rafId) cancelAnimationFrame(rafId);
    };
  }, [iconRef]);

  useEffect(() => { invalidateRef.current?.(); });

  return (
    <div
      className="relative flex h-[90px] w-[90px] items-center justify-center pt-0.5"
      onMouseEnter={() => setIsHovered(true)}
      onMouseLeave={() => setIsHovered(false)}
      style={{ userSelect: 'none' }}
    >
      {/* CMP 原生 Canvas 动画层 (90dp x 90dp) */}
      <canvas
        ref={canvasRef}
        className="pointer-events-none absolute inset-0 h-[90px] w-[90px]"
        style={{ width: 90, height: 90 }}
      />

      {/* 中心 Logo 容器保持原尺寸与连线锚点，仅右侧触手响应工作态。 */}
      <div
        ref={iconRef}
        className="relative flex h-[62px] w-[62px] cursor-pointer items-center justify-center transition-transform duration-75"
        style={{ willChange: 'transform' }}
      >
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
      </div>
    </div>
  );
}

// =============================================================================
// 工具
// =============================================================================

/** 调度策略展示名（1:1 对齐 CMP `formatStrategyName`） */
function formatStrategyName(rawName: string, s: Record<string, string>): string {
  const raw = String(rawName ?? '').toUpperCase();
  const pick = (key: string, fallback: string) => (s[key] as string) ?? fallback;
  if (raw.includes('未启用') || raw.includes('DISABLED') || raw.includes('OFF') || raw.includes('关闭')) {
    return pick('accountsPoolDisabledStatus', rawName);
  }
  return accountPoolStrategyLabel(rawName || undefined, (key) => s[key]);
}

/** 网关 Tooltip 端口插值（兼容 `$port` 与 `{{port}}`） */
function interpolatePort(template: string, port: number): string {
  return String(template ?? '')
    .split('{{port}}')
    .join(String(port))
    .replace(/\$port\b/g, String(port));
}
