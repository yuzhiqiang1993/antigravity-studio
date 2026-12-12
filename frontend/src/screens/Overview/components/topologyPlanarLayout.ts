import type {
  Bounds,
  HostKey,
  Point,
  TopologySession,
} from '../../../domain/topology/types';
import {
  targetCardKey,
  topologySlotKey,
} from '../../../domain/topology/types';
import { calculateEvenAnchorOffset } from './TopologyAnchorGeometry';
import type { HubPinItem } from './StudioGatewayHub';

/** 同一宿主内宿主序相等，同一卡片内卡片序相等，三处锚点可以共用一次排序。 */
export function planSessionOrder(
  sessions: TopologySession[],
  hostIndexMap: Map<string, number>,
  cardOrderMap: Map<string, number>,
  targetSlotMap: Map<string, number>,
  hostSlotMap: Map<string, number>,
) {
  const cardKeys = sessions.map(targetCardKey);
  const ordered = sessions.map((session, index) => {
    const slot = topologySlotKey(session);
    return {
      index,
      requestId: session.requestId,
      hostOrder: hostIndexMap.get(session.sourceHost ?? '') ?? 999,
      cardOrder: cardOrderMap.get(cardKeys[index]) ?? 999,
      targetSlot: targetSlotMap.get(slot) ?? 0,
      hostSlot: hostSlotMap.get(slot) ?? 0,
    };
  });
  ordered.sort((a, b) =>
    a.hostOrder - b.hostOrder ||
    a.cardOrder - b.cardOrder ||
    a.targetSlot - b.targetSlot ||
    a.hostSlot - b.hostSlot ||
    a.requestId.localeCompare(b.requestId)
  );

  const byHost = new Map<string, string[]>();
  const byCard = new Map<string, string[]>();
  function append(groups: Map<string, string[]>, key: string, requestId: string) {
    const group = groups.get(key);
    if (group) group.push(requestId);
    else groups.set(key, [requestId]);
  }
  for (const { index, requestId } of ordered) {
    const host = sessions[index].sourceHost;
    if (host) append(byHost, host, requestId);
    append(byCard, cardKeys[index], requestId);
  }
  return { byHost, byCard, cardKeys, hubOrder: ordered.map((item) => item.index) };
}

/** 尺寸变化只重算锚点间距，不改变会话顺序。 */
export function computeAnchorOffsets(
  groups: Map<string, string[]>,
  bounds: Record<string, Bounds>,
  inset: number,
): Map<string, number> {
  const offsets = new Map<string, number>();
  for (const [key, requests] of groups) {
    const card = bounds[key];
    if (!card) continue;
    requests.forEach((requestId, rank) => {
      offsets.set(requestId, calculateEvenAnchorOffset(rank, requests.length, card.height, inset));
    });
  }
  return offsets;
}

/**
 * 计算中枢左右边缘的水平贯通 Planar Bus 锚点。
 */
export function computeHubPlanarAnchors(params: {
  hubCenterBounds: Bounds | null;
  activeHostKeys: HostKey[];
  hubOrder: number[];
}): {
  hubLeftAnchors: Point[];
  sessionHubLeftAnchors: Point[];
  hubRightAnchors: Point[];
} {
  const { hubCenterBounds, activeHostKeys, hubOrder } = params;

  if (!hubCenterBounds) {
    return { hubLeftAnchors: [], sessionHubLeftAnchors: [], hubRightAnchors: [] };
  }
  const leftX = hubCenterBounds.x + 6;
  const rightX = hubCenterBounds.x + hubCenterBounds.width - 6;
  const centerY = hubCenterBounds.y + hubCenterBounds.height / 2;
  const count = hubOrder.length;

  const SAFE_INSET = 32;
  const minY = hubCenterBounds.y + SAFE_INSET;
  const maxY = hubCenterBounds.y + hubCenterBounds.height - SAFE_INSET;
  const usableHeight = Math.max(20, maxY - minY);

  const hostCount = activeHostKeys.length;
  const spanH = Math.min(hubCenterBounds.height * 0.6, 165);
  const leftPins: Point[] =
    hostCount === 0
      ? []
      : hostCount === 1
        ? [{ x: leftX, y: centerY }]
        : activeHostKeys.map((_, i) => ({
            x: leftX,
            y: centerY - spanH / 2 + (i * spanH) / (hostCount - 1),
          }));

  if (count === 0) {
    return {
      hubLeftAnchors: leftPins,
      sessionHubLeftAnchors: [],
      hubRightAnchors: [{ x: rightX, y: centerY }],
    };
  }

  const idealGap = Math.min(22, Math.max(14, count > 1 ? usableHeight / (count - 1) : 20));
  const totalSpread = Math.min(usableHeight, (count - 1) * idealGap);
  const startY = centerY - totalSpread / 2;
  const stepY = count > 1 ? totalSpread / (count - 1) : 0;

  const sessionLeftPins: Point[] = new Array(count);
  const rightPins: Point[] = new Array(count);

  hubOrder.forEach((index, rank) => {
    const computedY = count === 1 ? centerY : startY + rank * stepY;
    const clampedY = Math.min(maxY, Math.max(minY, computedY));
    sessionLeftPins[index] = { x: leftX, y: clampedY };
    rightPins[index] = { x: rightX, y: clampedY };
  });

  return {
    hubLeftAnchors: leftPins,
    sessionHubLeftAnchors: sessionLeftPins,
    hubRightAnchors: rightPins,
  };
}

/**
 * 计算中枢左右两侧物理引脚。
 */
export function computeHubEdgePins(params: {
  hubCenterBounds: Bounds | null;
  normalizedSessions: TopologySession[];
  sessionHubLeftAnchors: Point[];
  sessionColorMap: Map<string, string>;
  activeHostKeys: HostKey[];
  activeHostIndices: Set<number>;
  hubLeftAnchors: Point[];
  hubRightAnchors: Point[];
  idleAnchor: Point | null;
}): {
  hubLeftPins: HubPinItem[];
  hubRightPins: HubPinItem[];
} {
  const {
    hubCenterBounds,
    normalizedSessions,
    sessionHubLeftAnchors,
    sessionColorMap,
    activeHostKeys,
    activeHostIndices,
    hubLeftAnchors,
    hubRightAnchors,
    idleAnchor,
  } = params;

  if (!hubCenterBounds || hubCenterBounds.height <= 0) {
    return { hubLeftPins: [], hubRightPins: [] };
  }

  const hubTop = hubCenterBounds.y;
  const leftPins: HubPinItem[] = [];
  const rightPins: HubPinItem[] = [];

  function addPin(pins: HubPinItem[], id: string, anchor: Point | undefined, session?: TopologySession) {
    if (!anchor || anchor.y <= 0) return;
    const color = (session && sessionColorMap.get(session.requestId)) ?? 'var(--md-sys-color-primary)';
    pins.push({
      id,
      top: anchor.y - hubTop,
      ringColor: `color-mix(in srgb, ${color} ${session ? 90 : 70}%, transparent)`,
      dotColor: color,
      isActive: Boolean(session),
      ...(session && { requestId: session.requestId, opacity: session.exitAlpha }),
    });
  }

  normalizedSessions.forEach((session, index) => {
    addPin(leftPins, `hub-left-session-${session.requestId}`, sessionHubLeftAnchors[index], session);
    addPin(rightPins, `hub-right-session-${session.requestId}`, hubRightAnchors[index], session);
  });
  activeHostKeys.forEach((hostKey, index) => {
    if (!activeHostIndices.has(index)) addPin(leftPins, `hub-left-idle-${hostKey}`, hubLeftAnchors[index]);
  });
  if (normalizedSessions.length === 0 && idleAnchor) {
    addPin(rightPins, 'hub-right-idle', hubRightAnchors[0]);
  }

  return { hubLeftPins: leftPins, hubRightPins: rightPins };
}
