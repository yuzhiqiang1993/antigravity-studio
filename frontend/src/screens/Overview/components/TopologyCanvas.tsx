import React, { useEffect, useLayoutEffect, useRef } from 'react';
import type { Bounds, HostKey, Point, TopologySession } from '../types';
import { ZERO_POINT, hasDeliveredReply, isPhaseInFlight, isZeroPoint, normalizeHostKey, targetCardKey, toStableLocalBounds } from '../types';
import { hostTopologyColors } from './hostTheme';
import { lightenColor } from './sessionColors';
import {
  FORWARD_DURATION_MS,
  RETURN_DURATION_MS,
  TopologyFlightPackets,
  packetProgress,
  topologyCableTracks,
  packetTravel,
  type CableTrack,
} from './TopologyFlightPackets';
import { TopologyLinearPresence } from './TopologyMotionLifecycle';
import { prefersReducedMotion, subscribeReducedMotion } from '../../../hooks/useReducedMotion';

/** 6 级渐层彗星拖尾规格（1:1 对齐 CMP `COMET_TAIL_SPECS`） */
const COMET_TAIL_SPECS: Array<{ offsetDp: number; radiusDp: number; alphaRatio: number }> = [
  { offsetDp: 5.0, radiusDp: 2.8, alphaRatio: 0.6 },
  { offsetDp: 11.0, radiusDp: 2.3, alphaRatio: 0.46 },
  { offsetDp: 18.0, radiusDp: 1.9, alphaRatio: 0.34 },
  { offsetDp: 26.0, radiusDp: 1.5, alphaRatio: 0.24 },
  { offsetDp: 35.0, radiusDp: 1.1, alphaRatio: 0.15 },
  { offsetDp: 45.0, radiusDp: 0.7, alphaRatio: 0.08 },
];

/** CSS 像素到设备像素的换算比例 */
const DP_TO_PX = 1;

interface TopologyCanvasProps {
  /** 每个宿主的固定引出端点（宿主卡片右边缘中心） */
  hostAnchors: Point[];
  /** 每个会话专属的宿主引出端点（同宿主并发槽位错开） */
  sessionHostAnchors: Point[];
  /** 中枢左侧按宿主顺序的接入点 */
  hubLeftAnchors: Point[];
  /** 每个会话在中枢左侧的接入点（Y 与右侧引出点贯通对齐） */
  sessionHubLeftAnchors: Point[];
  /** 中枢右侧引出点 */
  hubRightAnchors: Point[];
  /** 每个会话专属的目标卡片接入端点 */
  sessionAnchors: Point[];
  /** 当前在途会话（顺序必须与各 anchor 数组严格一一对应） */
  sessions: TopologySession[];
  /** 会话槽位标识（顺序与 sessions 一致） */
  sessionSlotKeys: string[];
  /** 右侧静息待命卡片锚点 */
  idleSessionAnchor: Point | null;
  isDark: boolean;
  /** 该宿主当前是否已存在活跃会话（用于精准隐藏占位虚线） */
  activeHostIndices: Set<number>;
  /** 宿主类型顺序（与 hostAnchors 一一对应） */
  hostTypes: HostKey[];
  /** 动效开关（1:1 对齐 CMP `LocalStudioMotion.repeat`） */
  motionEnabled?: boolean;
  /** 每个会话的稳定独立颜色（requestId -> 色值） */
  sessionColors: Map<string, string>;
  /** 当前悬停高亮的会话 requestId；其余光缆降透明度 */
  highlightedRequestId?: string | null;
  className?: string;
}

/**
 * 科技感全链路定向流转拓扑画布（单会话单光缆 · 色彩流向生命周期演变）
 *
 * 核心哲学（1:1 对齐 CMP `TopologyCanvas.kt`）：
 * 1. 【一个会话严格一条专属物理光缆（严格 1:1 映射）】：每个会话连接一条端到端极致平顺的 S 阶贝塞尔光缆；
 * 2. 【请求按宿主着色，回复统一翡翠绿】：去程由左向右，回程由右向左，各自持有独立时钟；
 *    模型思考期去程光球抵达模型端点，端点保留稳定微光静待吐字；
 * 3. 【多会话独立物理引出与接入】：同一宿主的并发会话端点错开引出，同一目标卡片的并发会话端点错开接入；
 * 4. 【精准宿主待机虚线】：仅对无活跃会话的宿主常驻微光虚线；一旦该宿主有活跃会话，仅该宿主虚线隐藏。
 */
export const TopologyCanvas: React.FC<TopologyCanvasProps> = ({
  hostAnchors,
  sessionHostAnchors,
  hubLeftAnchors,
  sessionHubLeftAnchors,
  hubRightAnchors,
  sessionAnchors,
  sessions,
  sessionSlotKeys,
  idleSessionAnchor,
  isDark,
  activeHostIndices,
  hostTypes,
  motionEnabled = true,
  sessionColors,
  highlightedRequestId = null,
  className,
}) => {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const flightPacketsRef = useRef(new TopologyFlightPackets());
  const invalidateRef = useRef<(() => void) | null>(null);

  // 渲染输入快照：动画帧从 ref 读取，避免每帧重建闭包与触发 React 重渲染
  const frameInputRef = useRef({
    hostAnchors,
    sessionHostAnchors,
    hubLeftAnchors,
    sessionHubLeftAnchors,
    hubRightAnchors,
    sessionAnchors,
    sessions,
    sessionSlotKeys,
    idleSessionAnchor,
    isDark,
    activeHostIndices,
    hostTypes,
    motionEnabled,
    sessionColors,
    highlightedRequestId,
  });
  // 只发布已提交的端点；与 DOM pin 同一轮提交、绘制前更新画布，避免读到并发 render 草稿。
  useLayoutEffect(() => {
    frameInputRef.current = {
      hostAnchors,
      sessionHostAnchors,
      hubLeftAnchors,
      sessionHubLeftAnchors,
      hubRightAnchors,
      sessionAnchors,
      sessions,
      sessionSlotKeys,
      idleSessionAnchor,
      isDark,
      activeHostIndices,
      hostTypes,
      motionEnabled,
      sessionColors,
      highlightedRequestId,
    };
    invalidateRef.current?.();
  });

  // 开发期诊断钩子：把画布真正使用的锚点快照与在途光球暴露到 window，
  // 供 `topology-preview.html` 导出精确坐标（生产构建中该分支被静态剔除）。
  if (import.meta.env.DEV && typeof window !== 'undefined') {
    (window as any).__topologyDebug = {
      frame: frameInputRef,
      packets: flightPacketsRef,
    };
  }

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return undefined;
    const ctx = canvas.getContext('2d');
    if (!ctx) return undefined;

    let rafId = 0;
    let disposed = false;
    const flightPackets = flightPacketsRef.current;
    const cablePresence = new TopologyLinearPresence<CableTrack & { color: string }>();
    // 连线可以先退场，光球仍沿最后测得的路径和颜色完成飞行。
    const packetTracks = new Map<string, CableTrack & { color: string }>();
    const section = canvas.closest<HTMLElement>('[data-topology-section]');
    const hub = section?.querySelector<HTMLElement>('[data-topo-hub]') ?? null;
    const attachments = new Map<string, Array<{
      key: 'from' | 'hubLeft' | 'hubRight' | 'to';
      element: HTMLElement;
      right: boolean;
      offset: Point;
    }>>();
    let attachmentInput: typeof frameInputRef.current | undefined;
    let trackInput: typeof frameInputRef.current | undefined;
    let liveTracks: Array<CableTrack & { color: string }> = [];
    const liveRequests = new Set<string>();
    const cableRequests = new Set<string>();
    const packetRequests = new Set<string>();
    const forwardFlyingRequests = new Set<string>();
    let lastPaintInput: typeof frameInputRef.current | undefined;
    let lastPaintTracks: Array<CableTrack & { color: string }> = [];
    let lastPaintTheme = '';
    let lastPaintAnimated = false;
    let hadPackets = false;
    // Keep epoch compatibility with startedAtMs without wall-clock adjustments jumping motion.
    const epochOffsetMs = Date.now() - performance.now();
    // 在锚点测量之前记录已有请求；每次真实挂载及 StrictMode effect 重放都建立基线。
    flightPackets.initialize(frameInputRef.current.sessions, epochOffsetMs + performance.now());
    let animated = frameInputRef.current.motionEnabled && !prefersReducedMotion() && !document.hidden;
    let width = 0;
    let height = 0;
    let pixelRatio = 0;
    const resize = () => {
      const rect = canvas.getBoundingClientRect();
      if (width !== rect.width || height !== rect.height || pixelRatio !== (window.devicePixelRatio || 1)) {
        lastPaintInput = undefined;
      }
      width = rect.width;
      height = rect.height;
      pixelRatio = window.devicePixelRatio || 1;
      const bitmapWidth = Math.max(1, Math.round(width * pixelRatio));
      const bitmapHeight = Math.max(1, Math.round(height * pixelRatio));
      if (canvas.width !== bitmapWidth || canvas.height !== bitmapHeight) {
        canvas.width = bitmapWidth;
        canvas.height = bitmapHeight;
        lastPaintInput = undefined;
      }
      ctx.setTransform(pixelRatio, 0, 0, pixelRatio, 0, 0);
    };

    const themeRoot = document.documentElement;
    let themePrimaryColor = '#0284C7';
    const readTheme = () => {
      themePrimaryColor = getComputedStyle(themeRoot).getPropertyValue('--md-sys-color-primary').trim() || '#0284C7';
    };
    readTheme();
    const themeObserver = new MutationObserver(() => {
      readTheme();
      invalidate();
    });
    themeObserver.observe(themeRoot, {
      attributes: true,
      attributeFilter: ['class', 'style', 'data-theme', 'data-palette'],
    });

    const draw = () => {
      if (disposed) return;
      const input = frameInputRef.current;
      // ResizeObserver handles layout changes; zoom/DPR changes need only a cheap comparison.
      if (pixelRatio !== (window.devicePixelRatio || 1)) resize();
      const animate = animated;

      const nowMs = epochOffsetMs + performance.now();
      const passiveDashColor = withAlpha(themePrimaryColor, input.isDark ? 0.32 : 0.34);

      const dashCyclePx = 9 * DP_TO_PX;
      // 跑马虚线相位：从 0.008 提升至 0.018，使虚线流动感明快清晰且不急躁
      const dashPhase = animate ? (nowMs * 0.018) % dashCyclePx : 0;
      const dashIntervals: [number, number] = [5 * DP_TO_PX, 4 * DP_TO_PX];

      const packets = flightPackets.update(
        input.sessions,
        input.sessionHostAnchors,
        input.sessionAnchors,
        input.sessionHubLeftAnchors,
        input.hubRightAnchors,
        input.sessionSlotKeys,
        nowMs,
        animate
      );
      // 静态模式仍消费数据变化，恢复动效不补播期间的请求/回复。
      if (!animate && !lastPaintAnimated && lastPaintInput === input && lastPaintTheme === themePrimaryColor) return;
      // 光球时钟每帧推进，光缆结构只随 React 输入变化；packets 不参与 topologyCableTracks 的派生。
      if (trackInput !== input) {
        trackInput = input;
        liveTracks = topologyCableTracks(
          input.sessions,
          input.sessionHostAnchors,
          input.sessionAnchors,
          input.sessionHubLeftAnchors,
          input.hubRightAnchors,
          packets
        ).map((track) => ({
          ...track,
          color: input.sessionColors.get(track.requestId) ?? hostTopologyColors(track.sourceHost, input.isDark).returnPipe,
        }));
        liveRequests.clear();
        for (const track of liveTracks) liveRequests.add(track.requestId);
      }
      let boundsByElement: Map<HTMLElement, Bounds> | undefined;
      const boundsOf = (element: HTMLElement) => {
        if (!boundsByElement) boundsByElement = new Map<HTMLElement, Bounds>();
        let bounds = boundsByElement.get(element);
        if (!bounds) {
          bounds = toStableLocalBounds(element, section ?? canvas);
          boundsByElement.set(element, bounds);
        }
        return bounds;
      };
      // Capture while live; removal may already have reflowed the retained cards.
      if (section && (
        input.sessionHostAnchors !== attachmentInput?.sessionHostAnchors ||
        input.sessionAnchors !== attachmentInput?.sessionAnchors ||
        input.sessionHubLeftAnchors !== attachmentInput?.sessionHubLeftAnchors ||
        input.hubRightAnchors !== attachmentInput?.hubRightAnchors ||
        liveTracks.some((track) => !attachments.has(track.requestId))
      )) {
        attachmentInput = input;
        const sessionsByRequest = new Map(input.sessions.map((session) => [session.requestId, session]));
        for (const track of liveTracks) {
          const session = sessionsByRequest.get(track.requestId)!;
          const endpoints: Array<[ 'from' | 'hubLeft' | 'hubRight' | 'to', HTMLElement | null, boolean ]> = [
            ['from', section.querySelector<HTMLElement>(`[data-topo-host="${CSS.escape(normalizeHostKey(session.sourceHost) ?? session.sourceHost ?? '')}"]`), true],
            ['hubLeft', hub, false],
            ['hubRight', hub, true],
            ['to', section.querySelector<HTMLElement>(`[data-topo-card-key="${CSS.escape(targetCardKey(session))}"]`), false],
          ];
          attachments.set(track.requestId, endpoints.flatMap(([key, element, right]) => {
            if (!element?.isConnected) return [];
            const bounds = boundsOf(element);
            return [{ key, element, right, offset: {
              x: track[key].x - bounds.x - (right ? bounds.width : 0),
              y: track[key].y - bounds.y - bounds.height / 2,
            } }];
          }));
        }
      }

      const cableTracks = cablePresence.update(
        liveTracks, (track) => track.requestId, (track) => track.exitAlpha, nowMs, animate
      ).map(({ item, alpha }) => {
        // Only retiring tracks read current DOM geometry on animation frames.
        if (!liveRequests.has(item.requestId)) {
          for (const { key, element, right, offset } of attachments.get(item.requestId) ?? []) {
            if (!element.isConnected) continue;
            const bounds = boundsOf(element);
            item[key] = {
              x: bounds.x + (right ? bounds.width : 0) + offset.x,
              y: bounds.y + bounds.height / 2 + offset.y,
            };
          }
        }
        return { ...item, exitAlpha: alpha };
      });
      cableRequests.clear();
      packetRequests.clear();
      forwardFlyingRequests.clear();
      for (const packet of packets) {
        packetRequests.add(packet.requestId);
        if (packet.isForward) forwardFlyingRequests.add(packet.requestId);
      }
      for (const track of cableTracks) {
        cableRequests.add(track.requestId);
        if (packetRequests.has(track.requestId)) packetTracks.set(track.requestId, track);
      }
      for (const requestId of packetTracks.keys()) {
        if (!packetRequests.has(requestId)) packetTracks.delete(requestId);
      }
      for (const requestId of attachments.keys()) {
        if (!cableRequests.has(requestId)) attachments.delete(requestId);
      }

      // ========================================================
      // 1. 底层待机占位虚线（按宿主独立判定：仅对无活跃会话的宿主常驻保留）
      // ========================================================
      const passivePaths: Path2D[] = [];
      const hostCount = Math.min(input.hostAnchors.length, input.hubLeftAnchors.length);
      // 存在无法归属宿主的会话时，任何宿主都不能宣称自己「空闲」：
      // 宁可暂时不画虚线，也不要画一条与活跃光缆冲突的待机虚线。
      const hasUnattributedSession = input.sessions.some((session) => !session.sourceHost);
      for (let i = 0; i < hostCount; i += 1) {
        // 该宿主当前存在活跃会话时精准隐藏占位虚线；其他无活跃会话的宿主继续展示虚线
        const hostType = input.hostTypes[i] ?? null;
        const hasActiveCable = cableTracks.some(
          (track) => (normalizeHostKey(track.sourceHost) ?? track.sourceHost) === hostType
        );
        // 会话已存在但光缆尚未就绪（卡片边界还没测到）时，也必须隐藏虚线：
        // 否则会闪出一条指向旧位置的虚线，看起来像「活跃会话画成了虚线」。
        const hasPendingSession = input.sessions.some(
          (session) => (normalizeHostKey(session.sourceHost) ?? session.sourceHost) === hostType
        );
        if (input.activeHostIndices.has(i) || hasActiveCable || hasPendingSession) continue;
        if (hasUnattributedSession) continue;

        const p0 = input.hostAnchors[i];
        const p1 = input.hubLeftAnchors[i];
        if (isZeroPoint(p0) || isZeroPoint(p1) || p0.x >= p1.x) continue;

        passivePaths.push(buildStrokePath(p0, p1));
      }

      // ========================================================
      // 2. 右侧静息待机虚线（仅在「全场确实没有任何会话」时展示）
      // ========================================================
      if (
        input.sessions.length === 0 &&
        cableTracks.length === 0 &&
        input.idleSessionAnchor &&
        !isZeroPoint(input.idleSessionAnchor) &&
        input.hubRightAnchors.length > 0
      ) {
        const p0 = input.hubRightAnchors[0];
        const p1 = input.idleSessionAnchor;
        if (p0.x < p1.x) passivePaths.push(buildStrokePath(p0, p1));
      }

      // 空闲虚线、在途光球及光缆淡入/退场仍逐帧更新；真正静止时保留上次画面。
      if (!(animate && passivePaths.length > 0) && packets.length === 0 && !hadPackets &&
        lastPaintInput === input && lastPaintTheme === themePrimaryColor && lastPaintAnimated === animate &&
        samePaintedTracks(lastPaintTracks, cableTracks)) return;
      lastPaintInput = input;
      lastPaintTheme = themePrimaryColor;
      lastPaintAnimated = animate;
      lastPaintTracks = cableTracks;
      hadPackets = packets.length > 0;
      ctx.clearRect(0, 0, width, height);

      if (passivePaths.length > 0) {
        ctx.save();
        ctx.setLineDash(dashIntervals);
        ctx.lineDashOffset = -dashPhase;
        ctx.strokeStyle = passiveDashColor;
        ctx.lineWidth = 1.5 * DP_TO_PX;
        ctx.lineCap = 'round';
        for (const path of passivePaths) ctx.stroke(path);
        ctx.restore();
      }

      // ========================================================
      // 3. 多会话端到端完整贯通光缆（宿主 -> 穿透中枢 -> 目标节点，绝不断裂）
      // ========================================================

      if (cableTracks.length > 0) {
        ctx.save();
        ctx.lineCap = 'round';
        for (const track of cableTracks) {
          const alpha = track.exitAlpha;
          if (alpha <= 0.02) continue;

          const hp0 = track.from;
          const hl = track.hubLeft;
          const hr = track.hubRight;
          const sp1 = track.to;
          if (isZeroPoint(hp0) || isZeroPoint(sp1) || hp0.x >= sp1.x) continue;

          const strokePath = buildStrokePath(hp0, hl, hr, sp1);
          const baseColor = track.color;
          const isDimmed = input.highlightedRequestId != null && input.highlightedRequestId !== track.requestId;
          const isHighlighted = input.highlightedRequestId === track.requestId;
          const focusAlpha = isDimmed ? 0.16 : 1;
          const isResponsePhase = track.phase === 'STREAMING_BACK' || track.phase === 'COMPLETED';
          const isForwardFlying = forwardFlyingRequests.has(track.requestId);
          const isStreamingBack = track.phase === 'STREAMING_BACK';
          const isThinking = isPhaseInFlight(track.phase) && !isForwardFlying && !isResponsePhase;

          let pipeColor: string;
          let glowColor: string;
          if (!isPhaseInFlight(track.phase) && !isResponsePhase) {
            pipeColor = withAlpha(baseColor, 0.38);
            glowColor = 'rgba(0, 0, 0, 0)';
          } else if (isForwardFlying) {
            pipeColor = withAlpha(baseColor, input.isDark ? 0.92 : 0.82);
            glowColor = withAlpha(baseColor, input.isDark ? 0.4 : 0.28);
          } else if (isThinking) {
            pipeColor = withAlpha(baseColor, input.isDark ? 0.68 : 0.62);
            glowColor = withAlpha(baseColor, input.isDark ? 0.16 : 0.08);
          } else if (isStreamingBack) {
            pipeColor = withAlpha(cachedLightenColor(baseColor, 0.16), input.isDark ? 0.88 : 0.78);
            glowColor = withAlpha(baseColor, input.isDark ? 0.5 : 0.36);
          } else {
            pipeColor = withAlpha(cachedLightenColor(baseColor, 0.1), input.isDark ? 0.7 : 0.6);
            glowColor = withAlpha(baseColor, input.isDark ? 0.3 : 0.2);
          }

          // 绘制整条精致光缆（背景色描边隔离 + 纤细主管道 + 收敛微柔光）
          const mainStrokeWidth = (isStreamingBack ? 1.8 : 1.6) * DP_TO_PX;
          const glowWidth = (isHighlighted ? (input.isDark ? 6 : 5) : input.isDark ? 3.6 : 2.8) * DP_TO_PX;
          const coreAlpha = isHighlighted
            ? 0.55 * alpha * focusAlpha
            : input.isDark && isStreamingBack
              ? 0.3 * alpha * focusAlpha
              : 0;

          // 背景色描边：多线交叉时把下方光缆“断开”，让每条线保持清晰
          ctx.globalAlpha = alpha * focusAlpha * (input.isDark ? 0.62 : 0.78);
          ctx.strokeStyle = input.isDark ? '#0B1220' : '#FFFFFF';
          ctx.lineWidth = mainStrokeWidth + 3.4 * DP_TO_PX;
          ctx.stroke(strokePath);

          if (!isTransparent(glowColor)) {
            ctx.globalAlpha = alpha * focusAlpha;
            ctx.strokeStyle = glowColor;
            ctx.lineWidth = glowWidth;
            ctx.stroke(strokePath);
          }

          ctx.globalAlpha = alpha * focusAlpha;
          ctx.strokeStyle = pipeColor;
          ctx.lineWidth = mainStrokeWidth;
          ctx.stroke(strokePath);

          if (coreAlpha > 0) {
            ctx.globalAlpha = coreAlpha;
            ctx.strokeStyle = '#FFFFFF';
            ctx.lineWidth = 0.6 * DP_TO_PX;
            ctx.stroke(strokePath);
          }

          // Stable, subtle thinking endpoint, also visible with reduced motion.
          if (isThinking) {
            ctx.globalAlpha = 1;
            ctx.fillStyle = withAlpha(baseColor, (input.isDark ? 0.3 : 0.24) * alpha * focusAlpha);
            ctx.beginPath();
            ctx.arc(sp1.x, sp1.y, 2.5 * DP_TO_PX, 0, Math.PI * 2);
            ctx.fill();
          }
        }
        ctx.restore();
      }

      // ========================================================
      // 4. 高能流星光脉冲粒子（严密遵循流向：顺流向左拖尾、逆流向右拖尾）
      // 球头与拖尾共用连续三段弧长，中枢卡片遮挡不省略其内部的飞行距离。
      // ========================================================
      for (const packet of packets) {
        const progress = packetProgress(packet, nowMs);
        const track = packetTracks.get(packet.requestId);
        const path = buildCablePath(track ?? packet);
        const distance = (packet.isForward ? progress : 1 - progress) * path.length;
        const baseColor = track?.color ?? hostTopologyColors(packet.host, input.isDark).returnPipe;
        const isDimmed = input.highlightedRequestId != null && input.highlightedRequestId !== packet.requestId;
        drawCometPacket(ctx, path, distance, baseColor, isDimmed ? 0.16 : 1, packet.isForward, input.isDark);
      }
    };

    const loop = () => {
      rafId = 0;
      if (disposed) return;
      draw();
      if (animated) rafId = window.requestAnimationFrame(loop);
    };
    const invalidate = () => {
      if (disposed) return;
      if (rafId) window.cancelAnimationFrame(rafId);
      rafId = 0;
      // 隐藏期间也消费状态，但只按事件绘制静态帧，恢复可见性不补播历史请求。
      const nextAnimated = frameInputRef.current.motionEnabled && !prefersReducedMotion() && !document.hidden;
      if (!animated && nextAnimated) {
        // 先静态消费暂停期间经过的回复周期，不重建真实请求基线。
        draw();
      }
      animated = nextAnimated;
      loop();
    };
    invalidateRef.current = invalidate;
    const unsubscribeMotion = subscribeReducedMotion(invalidate);

    resize();
    loop();

    const onResize = () => {
      resize();
      invalidate();
    };
    const resizeObserver = new ResizeObserver(onResize);
    resizeObserver.observe(canvas);
    window.addEventListener('resize', onResize);
    document.addEventListener('visibilitychange', invalidate);

    return () => {
      disposed = true;
      invalidateRef.current = null;
      unsubscribeMotion();
      document.removeEventListener('visibilitychange', invalidate);
      resizeObserver.disconnect();
      themeObserver.disconnect();
      window.removeEventListener('resize', onResize);
      if (rafId) window.cancelAnimationFrame(rafId);
    };
    // One clock for this canvas lifetime; polling/phase changes only replace frame inputs.
  }, []);

  // 卸载时清空在途光球，避免跨页面残留
  useEffect(() => {
    const flightPackets = flightPacketsRef.current;
    return () => flightPackets.reset();
  }, []);

  return (
    <canvas
      ref={canvasRef}
      className={className ?? 'absolute inset-0 h-full w-full'}
      style={{ pointerEvents: 'none' }}
      aria-hidden="true"
    />
  );
};

// =============================================================================
// 绘制工具
// =============================================================================

function samePaintedTracks(previous: CableTrack[], next: CableTrack[]): boolean {
  return previous.length === next.length && previous.every((track, index) => {
    const other = next[index];
    return track.requestId === other.requestId && track.phase === other.phase && track.exitAlpha === other.exitAlpha &&
      track.from.x === other.from.x && track.from.y === other.from.y &&
      track.hubLeft.x === other.hubLeft.x && track.hubLeft.y === other.hubLeft.y &&
      track.hubRight.x === other.hubRight.x && track.hubRight.y === other.hubRight.y &&
      track.to.x === other.to.x && track.to.y === other.to.y;
  });
}

const strokePathCache = new Map<string, Path2D>();

// 同一几何的底衬、辉光和主管道共用原生路径；布局动画产生的新坐标受容量上限约束。
function buildStrokePath(from: Point, to: Point, secondFrom?: Point, secondTo?: Point): Path2D {
  const key = `${from.x},${from.y}|${to.x},${to.y}|${secondFrom?.x},${secondFrom?.y}|${secondTo?.x},${secondTo?.y}`;
  const cached = strokePathCache.get(key);
  if (cached) return cached;
  const path = new Path2D();
  traceCubic(path, from, to);
  if (secondFrom && secondTo) traceCubic(path, secondFrom, secondTo);
  if (strokePathCache.size >= 128) strokePathCache.delete(strokePathCache.keys().next().value!);
  strokePathCache.set(key, path);
  return path;
}

interface CubicPath {
  points: [Point, Point, Point, Point];
  length: number;
  /** 累计弧长表，用于按像素距离反查坐标 */
  lut: Array<{ t: number; distance: number }>;
}

const SAMPLE_COUNT = 64;

/** 自适应计算 S 阶贝塞尔曲线控制点的横向外推量，兼顾大跨度与大落差，消除反常拱起与急折 */
function calculateBezierControlDx(from: Point, to: Point): number {
  const spanX = Math.max(0, to.x - from.x);
  const spanY = Math.abs(to.y - from.y);
  // 严格保证 P1.x < P2.x：外推量上限不超过 spanX * 0.45，留出至少 10% 的中央单调过渡缓冲区
  const maxSafeDx = Math.max(16, spanX * 0.45);
  // 基础水平外推系数 0.40，辅以大垂直落差平滑补偿（最多 +16px），限制在 [24, 116]，兼顾舒展切线与防过度拱起
  const baseDx = spanX * 0.4 + Math.min(spanY * 0.06, 16);
  return Math.max(24, Math.min(baseDx, maxSafeDx, 116));
}

/** 构建 S 阶贝塞尔（控制点自适应柔和外推） */
function buildCubicPath(from: Point, to: Point): CubicPath {
  const dx = calculateBezierControlDx(from, to);
  const points: [Point, Point, Point, Point] = [
    from,
    { x: from.x + dx, y: from.y },
    { x: to.x - dx, y: to.y },
    to,
  ];

  const lut: Array<{ t: number; distance: number }> = [];
  let total = 0;
  let previous = from;
  lut.push({ t: 0, distance: 0 });
  for (let i = 1; i <= SAMPLE_COUNT; i += 1) {
    const t = i / SAMPLE_COUNT;
    const current = cubicAt(points, t);
    total += Math.hypot(current.x - previous.x, current.y - previous.y);
    lut.push({ t, distance: total });
    previous = current;
  }
  return { points, length: total, lut };
}

function cubicAt(points: [Point, Point, Point, Point], t: number): Point {
  const u = 1 - t;
  const tt = t * t;
  const uu = u * u;
  const uuu = uu * u;
  const ttt = tt * t;
  const [p0, p1, p2, p3] = points;
  return {
    x: uuu * p0.x + 3 * uu * t * p1.x + 3 * u * tt * p2.x + ttt * p3.x,
    y: uuu * p0.y + 3 * uu * t * p1.y + 3 * u * tt * p2.y + ttt * p3.y,
  };
}

/** 按像素弧长反查曲线坐标（二分查找 64 段 LUT，等价于 CMP `PathMeasure.getPosition(distance)`） */
function positionAtDistance(path: CubicPath, distance: number): Point {
  const total = path.length;
  if (total <= 0) return path.points[0];
  const clamped = Math.max(0, Math.min(total, distance));
  const lut = path.lut;
  let low = 1;
  let high = lut.length - 1;
  while (low < high) {
    const mid = (low + high) >> 1;
    if (lut[mid].distance < clamped) {
      low = mid + 1;
    } else {
      high = mid;
    }
  }
  const prev = lut[low - 1];
  const curr = lut[low];
  const span = curr.distance - prev.distance;
  const ratio = span <= 0 ? 0 : (clamped - prev.distance) / span;
  const t = prev.t + (curr.t - prev.t) * ratio;
  return cubicAt(path.points, t);
}

interface CablePath {
  left: CubicPath;
  hub: CubicPath;
  right: CubicPath;
  length: number;
}

const cablePathCache = new Map<string, CablePath>();

function buildCablePath(track: Pick<CableTrack, 'from' | 'hubLeft' | 'hubRight' | 'to'>): CablePath {
  const key = `${track.from.x},${track.from.y}|${track.hubLeft.x},${track.hubLeft.y}|${track.hubRight.x},${track.hubRight.y}|${track.to.x},${track.to.y}`;
  const cached = cablePathCache.get(key);
  if (cached) return cached;
  const left = buildCubicPath(track.from, track.hubLeft);
  const hub = buildCubicPath(track.hubLeft, track.hubRight);
  const right = buildCubicPath(track.hubRight, track.to);
  const path = { left, hub, right, length: left.length + hub.length + right.length };
  if (cablePathCache.size >= 128) {
    const oldestKey = cablePathCache.keys().next().value;
    if (oldestKey !== undefined) cablePathCache.delete(oldestKey);
  }
  cablePathCache.set(key, path);
  return path;
}

function positionOnCable(path: CablePath, distance: number): Point {
  if (path.length <= 0) return path.left.points[0];
  const travel = packetTravel(distance / path.length, true, path.left.length, path.hub.length, path.right.length);
  return positionAtDistance(path[travel.side], travel.distance);
}

/** 直接在 Canvas 上描出同一条 S 阶贝塞尔曲线（使用自适应 dx 控制点） */
function traceCubic(ctx: CanvasRenderingContext2D | Path2D, from: Point, to: Point): void {
  const dx = calculateBezierControlDx(from, to);
  ctx.moveTo(from.x, from.y);
  ctx.bezierCurveTo(from.x + dx, from.y, to.x - dx, to.y, to.x, to.y);
}

/**
 * 绘制高亮流星光脉冲粒子（严格遵循流向，无端点死点堆叠）
 */
function drawCometPacket(
  ctx: CanvasRenderingContext2D,
  path: CablePath,
  distance: number,
  color: string,
  alpha: number,
  isForward: boolean,
  isDark: boolean
): void {
  const total = path.length;
  if (total <= 0) return;
  const clamped = Math.max(0, Math.min(total, distance));
  const head = positionOnCable(path, clamped);

  ctx.save();
  // 严谨计算沿切线反向拖尾的微光粒子（静态规格迭代，零临时集合分配）
  for (const spec of COMET_TAIL_SPECS) {
    const offset = spec.offsetDp * DP_TO_PX;
    const tailDist = isForward ? clamped - offset : clamped + offset;
    if (tailDist >= 0 && tailDist <= total) {
      const tail = positionOnCable(path, tailDist);
      ctx.fillStyle = withAlpha(color, alpha * spec.alphaRatio);
      ctx.beginPath();
      ctx.arc(tail.x, tail.y, spec.radiusDp * DP_TO_PX, 0, Math.PI * 2);
      ctx.fill();
    }
  }

  // 核心外圈主色晕轮
  ctx.fillStyle = withAlpha(color, alpha * (isDark ? 0.85 : 0.95));
  ctx.beginPath();
  ctx.arc(head.x, head.y, 3.8 * DP_TO_PX, 0, Math.PI * 2);
  ctx.fill();

  // 核心高能中心
  ctx.fillStyle = withAlpha(color, alpha * (isDark ? 0.95 : 0.6));
  ctx.beginPath();
  ctx.arc(head.x, head.y, (isDark ? 1.8 : 1.1) * DP_TO_PX, 0, Math.PI * 2);
  ctx.fill();
  ctx.restore();
}

// =============================================================================
// 颜色工具
// =============================================================================

const colorCache = new Map<string, { r: number; g: number; b: number } | null>();
const lightenCache = new Map<string, string>();

function cachedLightenColor(color: string, ratio: number): string {
  const key = `${color}|${ratio}`;
  const hit = lightenCache.get(key);
  if (hit !== undefined) return hit;
  const val = lightenColor(color, ratio);
  lightenCache.set(key, val);
  return val;
}

function parseColor(color: string): { r: number; g: number; b: number } | null {
  if (colorCache.has(color)) return colorCache.get(color) ?? null;
  let parsed: { r: number; g: number; b: number } | null = null;

  const hex = color.trim();
  if (hex.startsWith('#')) {
    const normalized = hex.slice(1);
    if (normalized.length === 6 || normalized.length === 3) {
      const full =
        normalized.length === 3
          ? normalized
              .split('')
              .map((c) => c + c)
              .join('')
          : normalized;
      parsed = {
        r: Number.parseInt(full.slice(0, 2), 16),
        g: Number.parseInt(full.slice(2, 4), 16),
        b: Number.parseInt(full.slice(4, 6), 16),
      };
    }
  } else if (hex.startsWith('rgb')) {
    const nums = hex
      .replace(/[^\d.,]/g, '')
      .split(',')
      .map((v) => Number.parseFloat(v));
    if (nums.length >= 3) parsed = { r: nums[0], g: nums[1], b: nums[2] };
  }

  if (parsed && (!Number.isFinite(parsed.r) || !Number.isFinite(parsed.g) || !Number.isFinite(parsed.b))) {
    parsed = null;
  }
  colorCache.set(color, parsed);
  return parsed;
}

/** 为任意 hex / rgb 颜色附加透明度（兼容 rgba 入参：仅替换 alpha 通道） */
function withAlpha(color: string, alpha: number): string {
  const clamped = Math.max(0, Math.min(1, alpha));
  const parsed = parseColor(color);
  if (!parsed) return color;
  return `rgba(${parsed.r}, ${parsed.g}, ${parsed.b}, ${clamped})`;
}

function isTransparent(color: string): boolean {
  return color === 'rgba(0, 0, 0, 0)' || color === 'transparent';
}

// 供外部按需引用（避免 tree-shaking 误删语义常量）
export { FORWARD_DURATION_MS, RETURN_DURATION_MS };
export type { TopologySession };
export { ZERO_POINT, hasDeliveredReply };
