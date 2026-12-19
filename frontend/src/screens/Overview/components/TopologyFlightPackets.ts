/**
 * 拓扑飞行光球物理引擎
 *
 * 每个光球独立持有起点和飞行时钟；阶段切换只控制发球，不销毁已在途光球。
 * 请求按宿主着色，回复统一翡翠绿；模型思考期端点柔和聚能呼吸。
 */

import type { HostKey, Point, SessionFlowPhase, TopologySession } from '../../../domain/topology/types';
import { ZERO_POINT, hasDeliveredReply, isPhaseInFlight } from '../../../domain/topology/types';
import { TOPOLOGY_FADE_OUT_MS } from './TopologyMotionLifecycle';

/** 去程飞行时长（ms，调快至 1500ms 呈现轻盈流畅的数据流穿梭） */
const FORWARD_DURATION_MS = 1500;
/** 回传飞行时长（ms，调快至 1600ms） */
const RETURN_DURATION_MS = 1600;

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
function packetDurationMs(isForward: boolean): number {
  return isForward ? FORWARD_DURATION_MS : RETURN_DURATION_MS;
}

/** 中枢内部也占用真实弧长，三段共享同一个线性飞行时钟。 */
export function packetTravel(progress: number, isForward: boolean, leftLength: number, hubLength: number, rightLength: number) {
  const p = Math.max(0, Math.min(1, progress));
  const distance = (isForward ? p : 1 - p) * (leftLength + hubLength + rightLength);
  if (distance <= leftLength) return { side: 'left' as const, distance };
  if (distance <= leftLength + hubLength) return { side: 'hub' as const, distance: distance - leftLength };
  return { side: 'right' as const, distance: distance - leftLength - hubLength };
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

  return tracks;
}

function isLocalAction(session: TopologySession): boolean {
  return session.actionKind === 'local_tool' || session.actionKind === 'background_task';
}

interface LaunchState {
  flights: Set<Flight>;
  forwardLaunched: boolean;
  nextReplyAtMs: number | null;
  retiredAtMs: number | null;
}

interface Flight {
  requestId: string;
  packet: FlightPacket;
  arrived?: boolean;
}

/**
 * 光球发射器：请求 ID 固定发射状态，轮询与阶段切换不重启在途时钟。
 */
export class TopologyFlightPackets {
  private readonly requests = new Map<string, LaunchState>();
  private flights: Flight[] = [];

  /** 页面挂载时建立现有会话基线，不把快照恢复当成新的请求或回复。 */
  initialize(sessions: TopologySession[], nowMs: number): void {
    this.reset();
    for (const session of sessions) {
      const delivered = !isLocalAction(session) && hasDeliveredReply(session.phase);
      this.requests.set(session.requestId, {
        flights: new Set(),
        forwardLaunched: true,
        nextReplyAtMs: delivered ? nowMs + RETURN_DURATION_MS : null,
        retiredAtMs: null,
      });
    }
  }

  // 终点帧交付后才回收。保留发射顺序，每次只更新本请求的轨迹。
  private retireFlights(nowMs: number, animate: boolean) {
    let kept = 0;
    for (const flight of this.flights) {
      if (animate && !flight.arrived) {
        this.flights[kept++] = flight;
      } else {
        this.requests.get(flight.requestId)?.flights.delete(flight);
      }
    }
    this.flights.length = kept;
    // 本帧仍在场的请求会清除退场时间，其他请求沿用首个退场帧。
    for (const launch of this.requests.values()) launch.retiredAtMs ??= nowMs;
  }

  update(
    sessions: TopologySession[],
    hostAnchors: Point[],
    targetAnchors: Point[],
    hubLeftAnchors: Point[],
    hubRightAnchors: Point[],
    nowMs: number,
    animate: boolean
  ): FlightPacket[] {
    this.retireFlights(nowMs, animate);
    sessions.forEach((session, index) => {
      let launch = this.requests.get(session.requestId);
      if (!launch) {
        launch = {
          flights: new Set(),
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
      // 静态期间即使尚未测得锚点，也要消费请求事件，恢复动效不能补播历史。
      if (!validTrack && animate) return;

      // 卡片移动时跟随同一个请求；请求替换或退场后保留最后一条完整轨迹直到抵达。
      for (const flight of launch.flights) {
        const packet = flight.packet;
        if (
          !Object.is(packet.from.x, from.x) || !Object.is(packet.from.y, from.y) ||
          !Object.is(packet.hubLeft.x, hubLeft.x) || !Object.is(packet.hubLeft.y, hubLeft.y) ||
          !Object.is(packet.hubRight.x, hubRight.x) || !Object.is(packet.hubRight.y, hubRight.y) ||
          !Object.is(packet.to.x, to.x) || !Object.is(packet.to.y, to.y)
        ) {
          flight.packet = { ...packet, from, hubLeft, hubRight, to };
        }
      }

      const launchPacket = (isForward: boolean) => {
        const flight: Flight = {
          requestId: session.requestId,
          packet: {
            requestId: session.requestId,
            startedAtMs: nowMs,
            isForward,
            host: session.sourceHost,
            from,
            hubLeft,
            hubRight,
            to,
            durationMs: packetDurationMs(isForward),
          },
        };
        launch.flights.add(flight);
        this.flights.push(flight);
      };

      const local = isLocalAction(session);
      const delivered = !local && hasDeliveredReply(session.phase);
      if (!launch.forwardLaunched) {
        launch.forwardLaunched = true;
        // 基线之外的新请求从起点完整播放，不按轮询时的请求年龄跳过路程。
        if (animate && session.exitAlpha >= 1 && !local && (isPhaseInFlight(session.phase) || delivered)) {
          launchPacket(true);
        }
      }

      if (!delivered) return;
      const next = launch.nextReplyAtMs;
      if (next === null || (session.phase === 'STREAMING_BACK' && nowMs >= next)) {
        // 不补发后台积压周期，也不倒填起飞时间：新球始终从起点出发。
        if (animate && session.exitAlpha >= 1) launchPacket(false);
        launch.nextReplyAtMs = nowMs + RETURN_DURATION_MS;
      }
    });

    for (const [key, launch] of this.requests) {
      if (launch.retiredAtMs !== null && !launch.flights.size && nowMs - launch.retiredAtMs >= TOPOLOGY_FADE_OUT_MS) {
        this.requests.delete(key);
      }
    }

    return this.flights.map((flight) => {
      flight.arrived = nowMs >= flight.packet.startedAtMs + flight.packet.durationMs;
      return flight.packet;
    });
  }

  /** 返回距下一次流式回传光球发射的毫秒数；无需定时唤醒时返回 null。 */
  nextReplyWakeupMs(sessions: TopologySession[], nowMs: number): number | null {
    let minDelay: number | null = null;
    for (const session of sessions) {
      if (session.phase !== 'STREAMING_BACK' || session.exitAlpha < 1 || isLocalAction(session)) continue;
      const next = this.requests.get(session.requestId)?.nextReplyAtMs;
      if (next === null || next === undefined) continue;
      const delay = Math.max(0, next - nowMs);
      if (minDelay === null || delay < minDelay) minDelay = delay;
    }
    return minDelay;
  }

  /** 清空光球及请求基线，仅用于重新挂载或卸载；动效关闭通过 update(..., false) 消费事件。 */
  reset(): void {
    this.flights = [];
    this.requests.clear();
  }
}
