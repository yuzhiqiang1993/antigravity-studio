import React, { useEffect, useLayoutEffect, useRef } from 'react';
import type { Bounds, Point } from '../../../domain/topology/types';
import {
  targetCardKey,
  toStableLocalBounds,
} from '../../../domain/topology/types';
import { Palettes } from '../../../theme/palettes';
import { hostReturnColor } from './hostTheme';
import {
  TopologyFlightPackets,
  packetProgress,
  topologyCableTracks,
  type CableTrack,
  type FlightPacket,
} from './TopologyFlightPackets';
import { TopologyLinearPresence } from './TopologyMotionLifecycle';
import { prefersReducedMotion, subscribeReducedMotion } from '../../../hooks/useReducedMotion';
import { withAlpha } from './canvasColorUtils';
import {
  DP_TO_PX,
  buildCablePath,
  drawCometPacket,
  samePaintedTracks,
} from './topologyBezierMath';
import {
  paintCables,
  passiveCablePaths,
  type ColoredTrack,
  type FrameInput,
  type TopologyCanvasProps,
} from './topologyCablePainter';

/** 活跃飞包/过渡帧间隔下限（~60fps 封顶，避免 144Hz/240Hz 显示器重复光栅化）。 */
const TOPOLOGY_ACTIVE_FRAME_MS = 15;
/** 待机虚线移速仅 18px/s，约 15fps（每步 ~1.2px）即可平滑流动，避免待机 VSync 空转。 */
const TOPOLOGY_IDLE_DASH_FRAME_MS = 66;
/** 画布位图最大缩放倍数，防止超高 DPI 屏产生超大位图拖慢软件光栅化。 */
const TOPOLOGY_MAX_PIXEL_RATIO = 2;

type TopologyNextFrame =
  | { mode: 'sleep' }
  | { mode: 'active' }
  | { mode: 'timer'; delayMs: number };

function isTopologyWindowFocused(): boolean {
  return typeof document.hasFocus === 'function' ? document.hasFocus() : true;
}

function resolveTopologyNextFrame(
  animate: boolean,
  hasPackets: boolean,
  hasTransitioningCables: boolean,
  hasPassivePaths: boolean,
  hasFocus: boolean,
  replyWakeupMs: number | null,
): TopologyNextFrame {
  if (!animate) return { mode: 'sleep' };
  if (hasPackets || hasTransitioningCables) return { mode: 'active' };
  const idleDelay = hasPassivePaths && hasFocus ? TOPOLOGY_IDLE_DASH_FRAME_MS : null;
  if (replyWakeupMs !== null && idleDelay !== null) {
    return { mode: 'timer', delayMs: Math.min(replyWakeupMs, idleDelay) };
  }
  if (replyWakeupMs !== null) return { mode: 'timer', delayMs: replyWakeupMs };
  if (idleDelay !== null) return { mode: 'timer', delayMs: idleDelay };
  return { mode: 'sleep' };
}

type Attachment = {
  key: 'from' | 'hubLeft' | 'hubRight' | 'to';
  element: HTMLElement;
  right: boolean;
  offset: Point;
};

function syncCableAttachments(
  section: HTMLElement,
  hub: HTMLElement | null,
  input: FrameInput,
  liveTracks: ColoredTrack[],
  attachments: Map<string, Attachment[]>,
  boundsOf: (element: HTMLElement) => Bounds,
) {
  const sessionsByRequest = new Map(input.sessions.map((session) => [session.requestId, session]));
  for (const track of liveTracks) {
    const session = sessionsByRequest.get(track.requestId)!;
    const endpoints: Array<['from' | 'hubLeft' | 'hubRight' | 'to', HTMLElement | null, boolean]> = [
      [
        'from',
        section.querySelector<HTMLElement>(
          `[data-topo-host="${CSS.escape(session.sourceHost ?? '')}"]`,
        ),
        true,
      ],
      ['hubLeft', hub, false],
      ['hubRight', hub, true],
      [
        'to',
        section.querySelector<HTMLElement>(`[data-topo-card-key="${CSS.escape(targetCardKey(session))}"]`),
        false,
      ],
    ];
    attachments.set(
      track.requestId,
      endpoints.flatMap(([key, element, right]) => {
        if (!element?.isConnected) return [];
        const bounds = boundsOf(element);
        return [
          {
            key,
            element,
            right,
            offset: {
              x: track[key].x - bounds.x - (right ? bounds.width : 0),
              y: track[key].y - bounds.y - bounds.height / 2,
            },
          },
        ];
      }),
    );
  }
}

function createCableTracks(canvas: HTMLCanvasElement) {
  const cablePresence = new TopologyLinearPresence<CableTrack & { color: string }>();
  const packetTracks = new Map<string, CableTrack & { color: string }>();
  const section = canvas.closest<HTMLElement>('[data-topology-section]');
  const hub = section?.querySelector<HTMLElement>('[data-topo-hub]') ?? null;
  const attachments = new Map<string, Attachment[]>();
  let attachmentInput: FrameInput | undefined;
  let trackInput: FrameInput | undefined;
  let liveTracks: Array<CableTrack & { color: string }> = [];
  const liveRequests = new Set<string>();
  const cableRequests = new Set<string>();
  const packetRequests = new Set<string>();
  const forwardFlyingRequests = new Set<string>();
  return (input: FrameInput, packets: FlightPacket[], nowMs: number, animate: boolean) => {
    if (trackInput !== input) {
      trackInput = input;
      liveTracks = topologyCableTracks(
        input.sessions,
        input.sessionHostAnchors,
        input.sessionAnchors,
        input.sessionHubLeftAnchors,
        input.hubRightAnchors,
      ).map((track) => ({
        ...track,
        color:
          input.sessionColors.get(track.requestId) ??
          hostReturnColor(track.sourceHost, input.isDark),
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

    if (
      section &&
      (input.sessionHostAnchors !== attachmentInput?.sessionHostAnchors ||
        input.sessionAnchors !== attachmentInput?.sessionAnchors ||
        input.sessionHubLeftAnchors !== attachmentInput?.sessionHubLeftAnchors ||
        input.hubRightAnchors !== attachmentInput?.hubRightAnchors ||
        liveTracks.some((track) => !attachments.has(track.requestId)))
    ) {
      attachmentInput = input;
      syncCableAttachments(section, hub, input, liveTracks, attachments, boundsOf);
    }
    const cableTracks = cablePresence
      .update(liveTracks, (track) => track.requestId, (track) => track.exitAlpha, nowMs, animate)
      .map(({ item, alpha }) => {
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
    return {
      cableTracks,
      packetTracks,
      forwardFlyingRequests,
      hasTransitioningCables: cablePresence.isTransitioning(),
    };
  };
}

function drawCableFrame(
  ctx: CanvasRenderingContext2D,
  input: FrameInput,
  flightPackets: TopologyFlightPackets,
  resolveTracks: ReturnType<typeof createCableTracks>,
  themePrimaryColor: string,
  animate: boolean,
  hasFocus: boolean,
  nowMs: number,
  cache: {
    lastPaintInput?: FrameInput;
    lastPaintTheme: string;
    lastPaintAnimated: boolean;
    lastPaintTracks: ColoredTrack[];
    hadPackets: boolean;
    passiveInput?: FrameInput;
    passiveTrackCount?: number;
    passivePaths?: Path2D[];
  },
  width: number,
  height: number,
): TopologyNextFrame {
  const passiveDashColor = withAlpha(themePrimaryColor, input.isDark ? 0.32 : 0.34);

  const dashCyclePx = 9 * DP_TO_PX;
  const dashPhase = animate ? (nowMs * 0.018) % dashCyclePx : 0;
  const dashIntervals: [number, number] = [5 * DP_TO_PX, 4 * DP_TO_PX];

  const packets = flightPackets.update(
    input.sessions,
    input.sessionHostAnchors,
    input.sessionAnchors,
    input.sessionHubLeftAnchors,
    input.hubRightAnchors,
    nowMs,
    animate,
  );
  if (
    !animate &&
    !cache.lastPaintAnimated &&
    cache.lastPaintInput === input &&
    cache.lastPaintTheme === themePrimaryColor
  ) {
    return { mode: 'sleep' };
  }
  const { cableTracks, packetTracks, forwardFlyingRequests, hasTransitioningCables } =
    resolveTracks(input, packets, nowMs, animate);
  let passivePaths = cache.passivePaths;
  if (!passivePaths || cache.passiveInput !== input || cache.passiveTrackCount !== cableTracks.length) {
    passivePaths = passiveCablePaths(input, cableTracks);
    cache.passiveInput = input;
    cache.passiveTrackCount = cableTracks.length;
    cache.passivePaths = passivePaths;
  }
  const nextFrame = resolveTopologyNextFrame(
    animate,
    packets.length > 0,
    hasTransitioningCables,
    passivePaths.length > 0,
    hasFocus,
    animate ? flightPackets.nextReplyWakeupMs(input.sessions, nowMs) : null,
  );
  if (
    !(animate && hasFocus && passivePaths.length > 0) &&
    !hasTransitioningCables &&
    packets.length === 0 &&
    !cache.hadPackets &&
    cache.lastPaintInput === input &&
    cache.lastPaintTheme === themePrimaryColor &&
    cache.lastPaintAnimated === animate &&
    samePaintedTracks(cache.lastPaintTracks, cableTracks)
  ) {
    return nextFrame;
  }
  cache.lastPaintInput = input;
  cache.lastPaintTheme = themePrimaryColor;
  cache.lastPaintAnimated = animate;
  cache.lastPaintTracks = cableTracks;
  cache.hadPackets = packets.length > 0;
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
  paintCables(ctx, cableTracks, input, forwardFlyingRequests);
  for (const packet of packets) {
    const progress = packetProgress(packet, nowMs);
    const track = packetTracks.get(packet.requestId);
    const path = buildCablePath(track ?? packet);
    const distance = (packet.isForward ? progress : 1 - progress) * path.length;
    const baseColor = track?.color ?? hostReturnColor(packet.host, input.isDark);
    const isDimmed = input.highlightedRequestId != null && input.highlightedRequestId !== packet.requestId;
    drawCometPacket(ctx, path, distance, baseColor, isDimmed ? 0.16 : 1, packet.isForward, input.isDark);
  }
  return nextFrame;
}

function createCableResizer(
  canvas: HTMLCanvasElement,
  ctx: CanvasRenderingContext2D,
  cache: { lastPaintInput?: FrameInput },
) {
  const state = { width: 0, height: 0, pixelRatio: 0 };
  const resize = () => {
    const rect = canvas.getBoundingClientRect();
    const nextRatio = Math.min(window.devicePixelRatio || 1, TOPOLOGY_MAX_PIXEL_RATIO);
    if (state.width !== rect.width || state.height !== rect.height || state.pixelRatio !== nextRatio) {
      cache.lastPaintInput = undefined;
    }
    state.width = rect.width;
    state.height = rect.height;
    state.pixelRatio = nextRatio;
    const bitmapWidth = Math.max(1, Math.round(state.width * nextRatio));
    const bitmapHeight = Math.max(1, Math.round(state.height * nextRatio));
    if (canvas.width !== bitmapWidth || canvas.height !== bitmapHeight) {
      canvas.width = bitmapWidth;
      canvas.height = bitmapHeight;
      cache.lastPaintInput = undefined;
    }
    ctx.setTransform(nextRatio, 0, 0, nextRatio, 0, 0);
  };
  return { state, resize };
}

function bindCableObservers(
  canvas: HTMLCanvasElement,
  onThemeChange: (nextColor: string) => void,
  onResize: () => void,
  onInvalidate: () => void,
) {
  const themeRoot = document.documentElement;
  const readTheme = () =>
    getComputedStyle(themeRoot).getPropertyValue('--md-sys-color-primary').trim() || Palettes.white.light.primary;
  const themeObserver = new MutationObserver(() => onThemeChange(readTheme()));
  themeObserver.observe(themeRoot, {
    attributes: true,
    attributeFilter: ['class', 'style', 'data-theme', 'data-palette'],
  });
  const resizeObserver = new ResizeObserver(onResize);
  resizeObserver.observe(canvas);
  const unsubscribeMotion = subscribeReducedMotion(onInvalidate);
  window.addEventListener('resize', onResize);
  window.addEventListener('focus', onInvalidate);
  window.addEventListener('blur', onInvalidate);
  document.addEventListener('visibilitychange', onInvalidate);
  return {
    initialTheme: readTheme(),
    dispose: () => {
      unsubscribeMotion();
      document.removeEventListener('visibilitychange', onInvalidate);
      window.removeEventListener('focus', onInvalidate);
      window.removeEventListener('blur', onInvalidate);
      window.removeEventListener('resize', onResize);
      resizeObserver.disconnect();
      themeObserver.disconnect();
    },
  };
}

function mountCableCanvas(
  canvas: HTMLCanvasElement,
  ctx: CanvasRenderingContext2D,
  frameInputRef: React.RefObject<FrameInput>,
  flightPackets: TopologyFlightPackets,
  invalidateRef: React.RefObject<(() => void) | null>,
) {
  let rafId = 0;
  let timerId: ReturnType<typeof setTimeout> | null = null;
  let lastDrawPerfMs = -Infinity;
  let disposed = false;
  const resolveTracks = createCableTracks(canvas);
  const cache = {
    lastPaintInput: undefined as FrameInput | undefined,
    lastPaintTracks: [] as ColoredTrack[],
    lastPaintTheme: '',
    lastPaintAnimated: false,
    hadPackets: false,
  };
  const { state: surface, resize } = createCableResizer(canvas, ctx, cache);
  const epochOffsetMs = Date.now() - performance.now();
  flightPackets.initialize(frameInputRef.current.sessions, epochOffsetMs + performance.now());
  let animated = frameInputRef.current.motionEnabled && !prefersReducedMotion() && !document.hidden;
  let themePrimaryColor = Palettes.white.light.primary;

  const clearPending = () => {
    if (rafId) window.cancelAnimationFrame(rafId);
    rafId = 0;
    if (timerId !== null) window.clearTimeout(timerId);
    timerId = null;
  };
  const draw = (perfNow: number): TopologyNextFrame => {
    if (disposed) return { mode: 'sleep' };
    const nextRatio = Math.min(window.devicePixelRatio || 1, TOPOLOGY_MAX_PIXEL_RATIO);
    if (surface.pixelRatio !== nextRatio) resize();
    return drawCableFrame(
      ctx,
      frameInputRef.current,
      flightPackets,
      resolveTracks,
      themePrimaryColor,
      animated,
      isTopologyWindowFocused(),
      epochOffsetMs + perfNow,
      cache,
      surface.width,
      surface.height,
    );
  };
  const scheduleNext = (next: TopologyNextFrame) => {
    if (disposed || !animated || next.mode === 'sleep') return;
    if (next.mode === 'active') {
      rafId = window.requestAnimationFrame(() => loop(false));
      return;
    }
    timerId = window.setTimeout(() => {
      timerId = null;
      loop(true);
    }, next.delayMs);
  };
  const loop = (force: boolean) => {
    rafId = 0;
    if (disposed) return;
    const perfNow = performance.now();
    if (!force && animated && perfNow - lastDrawPerfMs < TOPOLOGY_ACTIVE_FRAME_MS) {
      rafId = window.requestAnimationFrame(() => loop(false));
      return;
    }
    lastDrawPerfMs = perfNow;
    scheduleNext(draw(perfNow));
  };
  const invalidate = () => {
    if (disposed) return;
    clearPending();
    const nextAnimated = frameInputRef.current.motionEnabled && !prefersReducedMotion() && !document.hidden;
    if (!animated && nextAnimated) draw(performance.now());
    animated = nextAnimated;
    loop(true);
  };
  invalidateRef.current = invalidate;

  const observers = bindCableObservers(
    canvas,
    (nextColor) => { themePrimaryColor = nextColor; invalidate(); },
    () => { resize(); invalidate(); },
    invalidate,
  );
  themePrimaryColor = observers.initialTheme;
  resize();
  loop(true);

  return () => {
    disposed = true;
    invalidateRef.current = null;
    observers.dispose();
    clearPending();
  };
}

export const TopologyCanvas: React.FC<TopologyCanvasProps> = ({
  className,
  motionEnabled = true,
  highlightedRequestId = null,
  ...inputs
}) => {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const invalidateRef = useRef<(() => void) | null>(null);
  const frameInput: FrameInput = { ...inputs, motionEnabled, highlightedRequestId };
  const frameInputRef = useRef(frameInput);

  useLayoutEffect(() => {
    frameInputRef.current = frameInput;
    invalidateRef.current?.();
  });

  useEffect(() => {
    const canvas = canvasRef.current;
    const ctx = canvas?.getContext('2d');
    if (!canvas || !ctx) return;

    const packets = new TopologyFlightPackets();
    const unmount = mountCableCanvas(canvas, ctx, frameInputRef, packets, invalidateRef);
    const debugWindow = window as Window & { __topologyDebug?: { frame: typeof frameInputRef; packets: { current: TopologyFlightPackets } } };
    if (import.meta.env.DEV) {
      debugWindow.__topologyDebug = { frame: frameInputRef, packets: { current: packets } };
    }

    return () => {
      unmount();
      packets.reset();
      if (import.meta.env.DEV && debugWindow.__topologyDebug?.frame === frameInputRef) {
        delete debugWindow.__topologyDebug;
      }
    };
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
