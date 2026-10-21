/**
 * 拓扑飞行光球物理引擎（1:1 移植 CMP `TopologyFlightPackets.kt`）
 *
 * 每个光球独立持有起点和飞行时钟；阶段切换只控制发球，不销毁已在途光球。
 * 请求按宿主着色，回复统一翡翠绿；模型思考期端点柔和聚能呼吸。
 */

import type { HostKey, Point, SessionFlowPhase, TopologySession } from '../types';
import { ZERO_POINT } from '../types';
import { hostTopologyColors } from './hostTheme';
import { TOPOLOGY_FADE_OUT_MS } from './TopologyMotionLifecycle';

/** 去程飞行时长（ms，调快至 1500ms 呈现轻盈流畅的数据流穿梭） */
export const FORWARD_DURATION_MS = 1500;
/** 回传飞行时长（ms，调快至 1600ms） */
export const RETURN_DURATION_MS = 1600;

export interface FlightPacket {
  requestId: string;
  startedAtMs: number;
  isForward: boolean;
  host: HostKey | null;
  from: Point;
  hubLeft: Point;
  hubRight: Point;
  to: Point;
  durationMs: number;
}

/** 请求光球由左向右运行，回复光球由右向左运行，各自持有独立时钟 */
export function packetDurationMs(isForward: boolean): number {
  return isForward ? FORWARD_DURATION_MS : RETURN_DURATION_MS;
}

/** 请求按宿主着色，回复统一翡翠绿 */
export function packetColor(packet: FlightPacket, isDark: boolean): string {
  if (packet.isForward) return hostTopologyColors(packet.host, isDark).forwardBall;
  return hostTopologyColors('cli', isDark).returnBall;
}

/** Split by arc length, not half the duration: both sides use the same linear speed. */
export function packetTravel(progress: number, isForward: boolean, leftLength: number, rightLength: number) {
  const p = Math.max(0, Math.min(1, progress));
  const distance = (isForward ? p : 1 - p) * (leftLength + rightLength);
  return distance <= leftLength
    ? { side: 'left' as const, distance }
    : { side: 'right' as const, distance: distance - leftLength };
}

export function packetProgress(packet: FlightPacket, nowMs: number): number {
  const elapsed = Math.max(0, nowMs - packet.startedAtMs);
  return Math.min(1, Math.max(0, elapsed / packet.durationMs));
}

/** 端到端贯通光缆轨道（宿主专属点 -> 中枢接入点 -> 中枢引出点 -> 目标卡片专属点，绝不断裂） */
export interface CableTrack {
  requestId: string;
  sourceHost: HostKey | null;
  phase: SessionFlowPhase;
  exitAlpha: number;
  from: Point;
  hubLeft: Point;
  hubRight: Point;
  to: Point;
}

export function topologyCableTracks(
  sessions: TopologySession[],
  hostAnchors: Point[],
  targetAnchors: Point[],
  hubLeftAnchors: Point[],
  hubRightAnchors: Point[],
  _packets: FlightPacket[]
): CableTrack[] {
  const tracks: CableTrack[] = [];
  sessions.forEach((session, index) => {
    const from = hostAnchors[index];
    const to = targetAnchors[index];
    const hubLeft = hubLeftAnchors[index] ?? from;
    const hubRight = hubRightAnchors[index] ?? to;
    if (!from || !to) return;
    if ((from.x === 0 && from.y === 0) || (to.x === 0 && to.y === 0) || from.x >= to.x) return;
    tracks.push({
      requestId: session.requestId,
      sourceHost: session.sourceHost,
      phase: session.phase,
      exitAlpha: session.exitAlpha,
      from,
      hubLeft,
      hubRight,
      to,
    });
  });

  // Packets must not override retirement alpha or resurrect a removed request.
  return tracks;
}

interface LaunchState {
  forwardLaunched: boolean;
  nextReplyAtMs: number | null;
  retiredAtMs: number | null;
}

interface Flight {
  requestId: string;
  packet: FlightPacket;
}

/**
 * 光球发射器：请求 ID 固定发射状态，轮询与阶段切换不重启在途时钟。
 */
export class TopologyFlightPackets {
  private readonly requests = new Map<string, LaunchState>();
  private flights: Flight[] = [];

  update(
    sessions: TopologySession[],
    hostAnchors: Point[],
    targetAnchors: Point[],
    hubLeftAnchors: Point[],
    hubRightAnchors: Point[],
    _slotKeys: string[],
    nowMs: number,
    animate: boolean
  ): FlightPacket[] {
    this.flights = this.flights.filter((flight) => nowMs - flight.packet.startedAtMs < flight.packet.durationMs);
    if (!animate) this.flights = [];

    const currentRequests = new Set(sessions.map((session) => session.requestId));

    // Existing flights finish on their last measured path. The canvas clips their
    // visibility to retained cable alpha; they cannot create a ghost cable.

    sessions.forEach((session, index) => {
      let launch = this.requests.get(session.requestId);
      if (!launch) {
        launch = {
          forwardLaunched: false,
          nextReplyAtMs: null,
          retiredAtMs: null,
        };
        this.requests.set(session.requestId, launch);
      }
      launch.retiredAtMs = null;

      const from = hostAnchors[index] ?? ZERO_POINT;
      const to = targetAnchors[index] ?? ZERO_POINT;
      const hubLeft = hubLeftAnchors[index] ?? from;
      const hubRight = hubRightAnchors[index] ?? to;
      const validTrack = !(from.x === 0 && from.y === 0) && !(to.x === 0 && to.y === 0) && from.x < to.x;
      if (!validTrack) return;

      // 卡片移动时跟随同一个请求；请求替换或退场后保留最后一条完整轨迹直到抵达。
      this.flights = this.flights.map((flight) =>
        flight.requestId === session.requestId ? { ...flight, packet: { ...flight.packet, from, hubLeft, hubRight, to } } : flight
      );

      const launchPacket = (isForward: boolean, startMs: number) => {
        this.flights.push({
          requestId: session.requestId,
          packet: {
            requestId: session.requestId,
            startedAtMs: startMs,
            isForward,
            host: session.sourceHost,
            from,
            hubLeft,
            hubRight,
            to,
            durationMs: packetDurationMs(isForward),
          },
        });
      };

      const isInFlight = session.phase === 'DISPATCHING' || session.phase === 'THINKING' || session.phase === 'STREAMING_BACK';
      const delivered = session.phase === 'STREAMING_BACK' || session.phase === 'COMPLETED';

      if (!launch.forwardLaunched) {
        launch.forwardLaunched = true;
        // Polling age is not animation age: first observation always gets a full flight.
        if (animate && session.exitAlpha >= 1 && (isInFlight || delivered)) {
          launchPacket(true, nowMs);
        }
      }

      if (delivered && launch.nextReplyAtMs === null) {
        if (animate && session.exitAlpha >= 1) launchPacket(false, nowMs);
        launch.nextReplyAtMs = nowMs + RETURN_DURATION_MS;
      } else if (session.phase === 'STREAMING_BACK') {
        const next = launch.nextReplyAtMs;
        if (next !== null && nowMs >= next) {
          // 跳过窗口不可见期间的过期周期，避免恢复时堆积光球。
          const start = next + Math.floor((nowMs - next) / RETURN_DURATION_MS) * RETURN_DURATION_MS;
          if (animate && session.exitAlpha >= 1) launchPacket(false, start);
          launch.nextReplyAtMs = start + RETURN_DURATION_MS;
        }
      }
    });

    const inFlightRequests = new Set(this.flights.map((flight) => flight.requestId));
    for (const [key, launch] of this.requests) {
      if (currentRequests.has(key)) continue;
      launch.retiredAtMs ??= nowMs;
      if (!inFlightRequests.has(key) && nowMs - launch.retiredAtMs >= TOPOLOGY_FADE_OUT_MS) {
        this.requests.delete(key);
      }
    }

    return this.flights.map((flight) => flight.packet);
  }

  /** 强制清空全部在途光球（用于动效关闭或组件卸载） */
  reset(): void {
    this.flights = [];
    this.requests.clear();
  }
}
