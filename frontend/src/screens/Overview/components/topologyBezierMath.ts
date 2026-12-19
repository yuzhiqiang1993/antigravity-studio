import type { Point } from '../../../domain/topology/types';
import { packetTravel, type CableTrack } from './TopologyFlightPackets';
import type { createCanvasColors } from './canvasColorUtils';

/** 6 级渐层彗星拖尾规格 */
const COMET_TAIL_SPECS: Array<{ offsetDp: number; radiusDp: number; alphaRatio: number }> = [
  { offsetDp: 5.0, radiusDp: 2.8, alphaRatio: 0.6 },
  { offsetDp: 11.0, radiusDp: 2.3, alphaRatio: 0.46 },
  { offsetDp: 18.0, radiusDp: 1.9, alphaRatio: 0.34 },
  { offsetDp: 26.0, radiusDp: 1.5, alphaRatio: 0.24 },
  { offsetDp: 35.0, radiusDp: 1.1, alphaRatio: 0.15 },
  { offsetDp: 45.0, radiusDp: 0.7, alphaRatio: 0.08 },
];

/** CSS 像素到设备像素的换算比例 */
export const DP_TO_PX = 1;

export function samePaintedTracks(previous: CableTrack[], next: CableTrack[]): boolean {
  return (
    previous.length === next.length &&
    previous.every((track, index) => {
      const other = next[index];
      return (
        track.requestId === other.requestId &&
        track.phase === other.phase &&
        track.exitAlpha === other.exitAlpha &&
        track.from.x === other.from.x &&
        track.from.y === other.from.y &&
        track.hubLeft.x === other.hubLeft.x &&
        track.hubLeft.y === other.hubLeft.y &&
        track.hubRight.x === other.hubRight.x &&
        track.hubRight.y === other.hubRight.y &&
        track.to.x === other.to.x &&
        track.to.y === other.to.y
      );
    })
  );
}

interface CubicPath {
  points: [Point, Point, Point, Point];
  length: number;
  /** 累计弧长表，用于按像素距离反查坐标 */
  lut: Float64Array;
}

const SAMPLE_COUNT = 64;

/** 自适应计算 S 阶贝塞尔曲线控制点的横向外推量 */
function calculateBezierControlDx(from: Point, to: Point): number {
  const spanX = Math.max(0, to.x - from.x);
  const spanY = Math.abs(to.y - from.y);
  const maxSafeDx = Math.max(16, spanX * 0.45);
  const baseDx = spanX * 0.4 + Math.min(spanY * 0.06, 16);
  return Math.max(24, Math.min(baseDx, maxSafeDx, 116));
}

function buildCubicPath(from: Point, to: Point): CubicPath {
  const dx = calculateBezierControlDx(from, to);
  const points: [Point, Point, Point, Point] = [
    from,
    { x: from.x + dx, y: from.y },
    { x: to.x - dx, y: to.y },
    to,
  ];

  const lut = new Float64Array(SAMPLE_COUNT + 1);
  let total = 0;
  let previous = from;
  for (let i = 1; i <= SAMPLE_COUNT; i += 1) {
    const t = i / SAMPLE_COUNT;
    const current = cubicAt(points, t);
    total += Math.hypot(current.x - previous.x, current.y - previous.y);
    lut[i] = total;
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

function positionAtDistance(path: CubicPath, distance: number): Point {
  const total = path.length;
  if (total <= 0) return path.points[0];
  const clamped = Math.max(0, Math.min(total, distance));
  const lut = path.lut;
  let low = 1;
  let high = lut.length - 1;
  while (low < high) {
    const mid = (low + high) >> 1;
    if (lut[mid] < clamped) {
      low = mid + 1;
    } else {
      high = mid;
    }
  }
  const prev = lut[low - 1];
  const span = lut[low] - prev;
  const ratio = span <= 0 ? 0 : (clamped - prev) / span;
  const t = (low - 1 + ratio) / SAMPLE_COUNT;
  return cubicAt(path.points, t);
}

interface CablePath {
  left: CubicPath;
  hub: CubicPath;
  right: CubicPath;
  length: number;
}

const PATH_CACHE_LIMIT = 128;

// 路径与画布共用生命周期，窗口关闭或拓扑卸载时释放原生 Path2D。
export function createCablePaths() {
  const cablePathCache = new Map<string, CablePath>();
  const strokePathCache = new Map<string, Path2D>();

  function buildStrokePath(from: Point, to: Point, secondFrom?: Point, secondTo?: Point): Path2D {
    const key = `${from.x},${from.y}|${to.x},${to.y}|${secondFrom?.x},${secondFrom?.y}|${secondTo?.x},${secondTo?.y}`;
    const cached = strokePathCache.get(key);
    if (cached) return cached;
    const path = new Path2D();
    traceCubic(path, from, to);
    if (secondFrom && secondTo) traceCubic(path, secondFrom, secondTo);
    if (strokePathCache.size >= PATH_CACHE_LIMIT) strokePathCache.delete(strokePathCache.keys().next().value!);
    strokePathCache.set(key, path);
    return path;
  }

  function buildCablePath(track: Pick<CableTrack, 'from' | 'hubLeft' | 'hubRight' | 'to'>): CablePath {
    const key = `${track.from.x},${track.from.y}|${track.hubLeft.x},${track.hubLeft.y}|${track.hubRight.x},${track.hubRight.y}|${track.to.x},${track.to.y}`;
    const cached = cablePathCache.get(key);
    if (cached) return cached;
    const left = buildCubicPath(track.from, track.hubLeft);
    const hub = buildCubicPath(track.hubLeft, track.hubRight);
    const right = buildCubicPath(track.hubRight, track.to);
    const path = { left, hub, right, length: left.length + hub.length + right.length };
    if (cablePathCache.size >= PATH_CACHE_LIMIT) {
      const oldestKey = cablePathCache.keys().next().value;
      if (oldestKey !== undefined) cablePathCache.delete(oldestKey);
    }
    cablePathCache.set(key, path);
    return path;
  }

  return { buildStrokePath, buildCablePath };
}

export function positionOnCable(path: CablePath, distance: number): Point {
  if (path.length <= 0) return path.left.points[0];
  const travel = packetTravel(distance / path.length, true, path.left.length, path.hub.length, path.right.length);
  return positionAtDistance(path[travel.side], travel.distance);
}

function traceCubic(ctx: CanvasRenderingContext2D | Path2D, from: Point, to: Point): void {
  const dx = calculateBezierControlDx(from, to);
  ctx.moveTo(from.x, from.y);
  ctx.bezierCurveTo(from.x + dx, from.y, to.x - dx, to.y, to.x, to.y);
}

export function drawCometPacket(
  ctx: CanvasRenderingContext2D,
  withAlpha: ReturnType<typeof createCanvasColors>['withAlpha'],
  path: CablePath,
  distance: number,
  color: string,
  alpha: number,
  isForward: boolean,
  isDark: boolean,
): void {
  const total = path.length;
  if (total <= 0) return;
  const clamped = Math.max(0, Math.min(total, distance));
  const head = positionOnCable(path, clamped);

  ctx.save();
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

  ctx.fillStyle = withAlpha(color, alpha * (isDark ? 0.85 : 0.95));
  ctx.beginPath();
  ctx.arc(head.x, head.y, 3.8 * DP_TO_PX, 0, Math.PI * 2);
  ctx.fill();

  ctx.fillStyle = withAlpha(color, alpha * (isDark ? 0.95 : 0.6));
  ctx.beginPath();
  ctx.arc(head.x, head.y, (isDark ? 1.8 : 1.1) * DP_TO_PX, 0, Math.PI * 2);
  ctx.fill();
  ctx.restore();
}
