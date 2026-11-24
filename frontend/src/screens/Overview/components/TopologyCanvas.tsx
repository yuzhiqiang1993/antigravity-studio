import React, { useEffect, useLayoutEffect, useRef } from 'react';
import type { Bounds, Point, TopologySession } from '../../../domain/topology/types';
import {
  ZERO_POINT,
  hasDeliveredReply,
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
          `[data-topo-host="${CSS.escape(normalizeHostKey(session.sourceHost) ?? session.sourceHost ?? '')}"]`,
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
        packets,
      ).map((track) => ({
        ...track,
        color:
          input.sessionColors.get(track.requestId) ??
          hostTopologyColors(track.sourceHost, input.isDark).returnPipe,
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
    return { cableTracks, packetTracks, forwardFlyingRequests };
  };
}

function drawCableFrame(
  ctx: CanvasRenderingContext2D,
  input: FrameInput,
  flightPackets: TopologyFlightPackets,
  resolveTracks: ReturnType<typeof createCableTracks>,
  themePrimaryColor: string,
  animate: boolean,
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
): boolean {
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
  if (
    !animate &&
    !cache.lastPaintAnimated &&
    cache.lastPaintInput === input &&
    cache.lastPaintTheme === themePrimaryColor
  ) {
    return false;
  }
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
  if (
    !(animate && passivePaths.length > 0) &&
    packets.length === 0 &&
    !cache.hadPackets &&
    cache.lastPaintInput === input &&
    cache.lastPaintTheme === themePrimaryColor &&
    cache.lastPaintAnimated === animate &&
    samePaintedTracks(cache.lastPaintTracks, cableTracks)
  ) {
    return needsNextFrame;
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
    const baseColor = track?.color ?? hostTopologyColors(packet.host, input.isDark).returnPipe;
    const isDimmed = input.highlightedRequestId != null && input.highlightedRequestId !== packet.requestId;
    drawCometPacket(ctx, path, distance, baseColor, isDimmed ? 0.16 : 1, packet.isForward, input.isDark);
  }
  return needsNextFrame;
}

function mountCableCanvas(
  canvas: HTMLCanvasElement,
  ctx: CanvasRenderingContext2D,
  frameInputRef: React.RefObject<FrameInput>,
  flightPackets: TopologyFlightPackets,
  invalidateRef: React.RefObject<(() => void) | null>,
) {
  let rafId = 0;
  let disposed = false;
  const resolveTracks = createCableTracks(canvas);
  const cache = {
    lastPaintInput: undefined as FrameInput | undefined,
    lastPaintTracks: [] as ColoredTrack[],
    lastPaintTheme: '',
    lastPaintAnimated: false,
    hadPackets: false,
  };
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
    drawCableFrame(
      ctx,
      input,
      flightPackets,
      resolveTracks,
      themePrimaryColor,
      animated,
      epochOffsetMs + performance.now(),
      cache,
      width,
      height,
    );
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
    (window as unknown as { __topologyDebug?: unknown }).__topologyDebug = {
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
