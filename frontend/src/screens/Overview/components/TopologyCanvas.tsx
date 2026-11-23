import React, { useEffect, useLayoutEffect, useRef } from 'react';
import type { Bounds, HostKey, Point, TopologySession } from '../../../domain/topology/types';
import {
  ZERO_POINT,
  hasDeliveredReply,
  isPhaseInFlight,
  isZeroPoint,
  normalizeHostKey,
  targetCardKey,
  toStableLocalBounds,
} from '../../../domain/topology/types';
import { hostTopologyColors } from './hostTheme';
import {
  FORWARD_DURATION_MS,
  RETURN_DURATION_MS,
  TopologyFlightPackets,
  packetProgress,
  topologyCableTracks,
  type CableTrack,
  type FlightPacket,
} from './TopologyFlightPackets';
import { TopologyLinearPresence } from './TopologyMotionLifecycle';
import { prefersReducedMotion, subscribeReducedMotion } from '../../../hooks/useReducedMotion';
import { cachedLightenColor, isTransparent, withAlpha } from './canvasColorUtils';
import {
  DP_TO_PX,
  buildCablePath,
  buildStrokePath,
  drawCometPacket,
  samePaintedTracks,
} from './topologyBezierMath';

interface TopologyCanvasProps {
  hostAnchors: Point[];
  sessionHostAnchors: Point[];
  hubLeftAnchors: Point[];
  sessionHubLeftAnchors: Point[];
  hubRightAnchors: Point[];
  sessionAnchors: Point[];
  sessions: TopologySession[];
  sessionSlotKeys: string[];
  idleSessionAnchor: Point | null;
  isDark: boolean;
  activeHostIndices: Set<number>;
  hostTypes: HostKey[];
  motionEnabled?: boolean;
  sessionColors: Map<string, string>;
  highlightedRequestId?: string | null;
  className?: string;
}

type FrameInput = Omit<TopologyCanvasProps, 'className' | 'highlightedRequestId' | 'motionEnabled'> & {
  highlightedRequestId: string | null; motionEnabled: boolean;
};
type ColoredTrack = CableTrack & { color: string };
type Attachment = { key: 'from' | 'hubLeft' | 'hubRight' | 'to'; element: HTMLElement; right: boolean; offset: Point };

function syncCableAttachments(section: HTMLElement, hub: HTMLElement | null, input: FrameInput, liveTracks: ColoredTrack[],
  attachments: Map<string, Attachment[]>, boundsOf: (element: HTMLElement) => Bounds) {
  const sessionsByRequest = new Map(input.sessions.map((session) => [session.requestId, session]));
  for (const track of liveTracks) {
    const session = sessionsByRequest.get(track.requestId)!;
    const endpoints: Array<['from' | 'hubLeft' | 'hubRight' | 'to', HTMLElement | null, boolean]> = [
      ['from', section.querySelector<HTMLElement>(`[data-topo-host="${CSS.escape(normalizeHostKey(session.sourceHost) ?? session.sourceHost ?? '')}"]`), true],
      ['hubLeft', hub, false],
      ['hubRight', hub, true],
      ['to', section.querySelector<HTMLElement>(`[data-topo-card-key="${CSS.escape(targetCardKey(session))}"]`), false],
    ];
    attachments.set(track.requestId, endpoints.flatMap(([key, element, right]) => {
      if (!element?.isConnected) return [];
      const bounds = boundsOf(element);
      return [{
        key,
        element,
        right,
        offset: {
          x: track[key].x - bounds.x - (right ? bounds.width : 0),
          y: track[key].y - bounds.y - bounds.height / 2,
        },
      }];
    }));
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
        packets,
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

    if (section && (
      input.sessionHostAnchors !== attachmentInput?.sessionHostAnchors ||
      input.sessionAnchors !== attachmentInput?.sessionAnchors ||
      input.sessionHubLeftAnchors !== attachmentInput?.sessionHubLeftAnchors ||
      input.hubRightAnchors !== attachmentInput?.hubRightAnchors ||
      liveTracks.some((track) => !attachments.has(track.requestId))
    )) {
      attachmentInput = input;
      syncCableAttachments(section, hub, input, liveTracks, attachments, boundsOf);
    }
    const cableTracks = cablePresence.update(
      liveTracks, (track) => track.requestId, (track) => track.exitAlpha, nowMs, animate,
    ).map(({ item, alpha }) => {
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
    return { cableTracks, packetTracks, forwardFlyingRequests };
  };
}

function passiveCablePaths(input: FrameInput, cableTracks: ColoredTrack[]) {
  const passivePaths: Path2D[] = [];
  const hostCount = Math.min(input.hostAnchors.length, input.hubLeftAnchors.length);
  const hasUnattributedSession = input.sessions.some((session) => !session.sourceHost);
  for (let i = 0; i < hostCount; i += 1) {
    const hostType = input.hostTypes[i] ?? null;
    const hasActiveCable = cableTracks.some(
      (track) => (normalizeHostKey(track.sourceHost) ?? track.sourceHost) === hostType
    );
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
  return passivePaths;
}

function paintCables(ctx: CanvasRenderingContext2D, cableTracks: ColoredTrack[], input: FrameInput, forwardFlyingRequests: Set<string>) {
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

      const mainStrokeWidth = (isStreamingBack ? 1.8 : 1.6) * DP_TO_PX;
      const glowWidth = (isHighlighted ? (input.isDark ? 6 : 5) : input.isDark ? 3.6 : 2.8) * DP_TO_PX;
      const coreAlpha = isHighlighted
        ? 0.55 * alpha * focusAlpha
        : input.isDark && isStreamingBack
          ? 0.3 * alpha * focusAlpha
          : 0;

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
}

function drawCableFrame(ctx: CanvasRenderingContext2D, input: FrameInput, flightPackets: TopologyFlightPackets,
  resolveTracks: ReturnType<typeof createCableTracks>, themePrimaryColor: string, animate: boolean, nowMs: number,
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
  width: number, height: number): boolean {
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
    input.sessionSlotKeys,
    nowMs,
    animate,
  );
  if (!animate && !cache.lastPaintAnimated && cache.lastPaintInput === input && cache.lastPaintTheme === themePrimaryColor) return false;
  const { cableTracks, packetTracks, forwardFlyingRequests } = resolveTracks(input, packets, nowMs, animate);
  let passivePaths = cache.passivePaths;
  if (!passivePaths || cache.passiveInput !== input || cache.passiveTrackCount !== cableTracks.length) {
    passivePaths = passiveCablePaths(input, cableTracks);
    cache.passiveInput = input;
    cache.passiveTrackCount = cableTracks.length;
    cache.passivePaths = passivePaths;
  }
  const hasTransitioningCables = cableTracks.some((track) => track.exitAlpha > 0 && track.exitAlpha < 1);
  const needsNextFrame = animate && (passivePaths.length > 0 || packets.length > 0 || hasTransitioningCables);
  if (!(animate && passivePaths.length > 0) && packets.length === 0 && !cache.hadPackets &&
    cache.lastPaintInput === input && cache.lastPaintTheme === themePrimaryColor && cache.lastPaintAnimated === animate &&
    samePaintedTracks(cache.lastPaintTracks, cableTracks)) return needsNextFrame;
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
    const baseColor = track?.color ?? hostTopologyColors(packet.host, input.isDark).returnPipe;
    const isDimmed = input.highlightedRequestId != null && input.highlightedRequestId !== packet.requestId;
    drawCometPacket(ctx, path, distance, baseColor, isDimmed ? 0.16 : 1, packet.isForward, input.isDark);
  }
  return needsNextFrame;
}

function mountCableCanvas(canvas: HTMLCanvasElement, ctx: CanvasRenderingContext2D, frameInputRef: React.RefObject<FrameInput>,
  flightPackets: TopologyFlightPackets, invalidateRef: React.RefObject<(() => void) | null>) {
  let rafId = 0;
  let disposed = false;
  const resolveTracks = createCableTracks(canvas);
  const cache = { lastPaintInput: undefined as FrameInput | undefined, lastPaintTracks: [] as ColoredTrack[],
    lastPaintTheme: '', lastPaintAnimated: false, hadPackets: false };
  const epochOffsetMs = Date.now() - performance.now();
  flightPackets.initialize(frameInputRef.current.sessions, epochOffsetMs + performance.now());
  let animated = frameInputRef.current.motionEnabled && !prefersReducedMotion() && !document.hidden;
  let width = 0;
  let height = 0;
  let pixelRatio = 0;

  const resize = () => {
    const rect = canvas.getBoundingClientRect();
    if (width !== rect.width || height !== rect.height || pixelRatio !== (window.devicePixelRatio || 1)) {
      cache.lastPaintInput = undefined;
    }
    width = rect.width;
    height = rect.height;
    pixelRatio = window.devicePixelRatio || 1;
    const bitmapWidth = Math.max(1, Math.round(width * pixelRatio));
    const bitmapHeight = Math.max(1, Math.round(height * pixelRatio));
    if (canvas.width !== bitmapWidth || canvas.height !== bitmapHeight) {
      canvas.width = bitmapWidth;
      canvas.height = bitmapHeight;
      cache.lastPaintInput = undefined;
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
    if (pixelRatio !== (window.devicePixelRatio || 1)) resize();
    const animate = animated;
    drawCableFrame(ctx, input, flightPackets, resolveTracks, themePrimaryColor, animate,
      epochOffsetMs + performance.now(), cache, width, height);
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
    const nextAnimated = frameInputRef.current.motionEnabled && !prefersReducedMotion() && !document.hidden;
    if (!animated && nextAnimated) {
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
}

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

    return mountCableCanvas(canvas, ctx, frameInputRef, flightPacketsRef.current, invalidateRef);
  }, []);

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

export { FORWARD_DURATION_MS, RETURN_DURATION_MS };
export type { TopologySession };
export { ZERO_POINT, hasDeliveredReply };
