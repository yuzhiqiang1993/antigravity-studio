import type { HostKey, Point, TopologySession } from '../../../domain/topology/types';
import { hasDeliveredReply, isPhaseInFlight, isZeroPoint } from '../../../domain/topology/types';
import type { CableTrack } from './TopologyFlightPackets';
import { createCanvasColors, isTransparent } from './canvasColorUtils';
import { DP_TO_PX, createCablePaths } from './topologyBezierMath';

export interface TopologyCanvasProps {
  hostAnchors: Point[];
  sessionHostAnchors: Point[];
  hubLeftAnchors: Point[];
  sessionHubLeftAnchors: Point[];
  hubRightAnchors: Point[];
  sessionAnchors: Point[];
  sessions: TopologySession[];
  idleSessionAnchor: Point | null;
  isDark: boolean;
  activeHostIndices: Set<number>;
  hostTypes: HostKey[];
  motionEnabled?: boolean;
  sessionColors: Map<string, string>;
  highlightedRequestId?: string | null;
  className?: string;
}

export type FrameInput = Omit<
  TopologyCanvasProps,
  'className' | 'highlightedRequestId' | 'motionEnabled'
> & {
  highlightedRequestId: string | null;
  motionEnabled: boolean;
};

export type ColoredTrack = CableTrack & { color: string };

export function createCablePaintCache() {
  return { ...createCablePaths(), ...createCanvasColors() };
}

type CablePaintCache = ReturnType<typeof createCablePaintCache>;

export function passiveCablePaths(input: FrameInput, cableTracks: ColoredTrack[], { buildStrokePath }: CablePaintCache): Path2D[] {
  const passivePaths: Path2D[] = [];
  const hostCount = Math.min(input.hostAnchors.length, input.hubLeftAnchors.length);
  if (input.sessions.some((session) => !session.sourceHost)) return passivePaths;
  for (let i = 0; i < hostCount; i += 1) {
    if (input.activeHostIndices.has(i)) continue;
    const hostType = input.hostTypes[i] ?? null;
    // 退场中的轨道暂时占用原宿主，避免被待机线覆盖。
    if (cableTracks.some((track) => track.sourceHost === hostType)) continue;
    if (input.sessions.some((session) => session.sourceHost === hostType)) continue;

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

export function paintCables(
  ctx: CanvasRenderingContext2D,
  cableTracks: ColoredTrack[],
  input: FrameInput,
  forwardFlyingRequests: Set<string>,
  { buildStrokePath, withAlpha, cachedLightenColor }: CablePaintCache,
): void {
  if (cableTracks.length === 0) return;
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
    const isDimmed =
      input.highlightedRequestId != null && input.highlightedRequestId !== track.requestId;
    const isHighlighted = input.highlightedRequestId === track.requestId;
    const focusAlpha = isDimmed ? 0.16 : 1;
    const isResponsePhase = hasDeliveredReply(track.phase);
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
    const glowWidth =
      (isHighlighted ? (input.isDark ? 6 : 5) : input.isDark ? 3.6 : 2.8) * DP_TO_PX;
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
