import type {
  Bounds,
  HostKey,
  Point,
  TopologySession,
} from '../../../domain/topology/types';
import {
  normalizeHostKey,
  targetCardKey,
  topologySlotKey,
} from '../../../domain/topology/types';
import { calculateEvenAnchorOffset } from './TopologyAnchorGeometry';
import type { HubPinItem } from './StudioGatewayHub';

/**
 * 计算每个会话在宿主卡片右边缘的纵向偏移（全链路拓扑单调保序排布）。
 */
export function computeHostOffsetByRequest(params: {
  normalizedSessions: TopologySession[];
  hostBounds: Record<string, Bounds>;
  cardOrderMap: Map<string, number>;
  targetSlotMap: Map<string, number>;
  hostSlotMap: Map<string, number>;
}): Map<string, number> {
  const { normalizedSessions, hostBounds, cardOrderMap, targetSlotMap, hostSlotMap } = params;
  const map = new Map<string, number>();
  const byHost = new Map<
    string,
    Array<{ sess: TopologySession; targetSlot: number; hostSlot: number; cardOrder: number }>
  >();

  for (const sess of normalizedSessions) {
    const hostKey = normalizeHostKey(sess.sourceHost) ?? sess.sourceHost;
    if (!hostKey) continue;
    const cardKey = targetCardKey(sess);
    const cardOrder = cardOrderMap.get(cardKey) ?? 999;
    const targetSlot = targetSlotMap.get(topologySlotKey(sess)) ?? 0;
    const hostSlot = hostSlotMap.get(topologySlotKey(sess)) ?? 0;
    const list = byHost.get(hostKey) ?? [];
    list.push({ sess, targetSlot, hostSlot, cardOrder });
    byHost.set(hostKey, list);
  }

  byHost.forEach((items, hostKey) => {
    const b = hostBounds[hostKey];
    if (!b) return;
    items.sort((a, bItem) => {
      if (a.cardOrder !== bItem.cardOrder) return a.cardOrder - bItem.cardOrder;
      if (a.targetSlot !== bItem.targetSlot) return a.targetSlot - bItem.targetSlot;
      if (a.hostSlot !== bItem.hostSlot) return a.hostSlot - bItem.hostSlot;
      return a.sess.requestId.localeCompare(bItem.sess.requestId);
    });
    const total = items.length;
    items.forEach((item, rank) => {
      const offset = calculateEvenAnchorOffset(rank, total, b.height, 8);
      map.set(item.sess.requestId, offset);
    });
  });
  return map;
}

/**
 * 计算每个会话在目标卡片左边缘的纵向偏移。
 */
export function computeTargetOffsetByRequest(params: {
  normalizedSessions: TopologySession[];
  targetCardBounds: Record<string, Bounds>;
  hostIndexMap: Map<string, number>;
  targetSlotMap: Map<string, number>;
  hostSlotMap: Map<string, number>;
}): Map<string, number> {
  const { normalizedSessions, targetCardBounds, hostIndexMap, targetSlotMap, hostSlotMap } = params;
  const map = new Map<string, number>();
  const byTarget = new Map<
    string,
    Array<{ sess: TopologySession; targetSlot: number; hostSlot: number; hostOrder: number }>
  >();

  for (const sess of normalizedSessions) {
    const cardKey = targetCardKey(sess);
    const hostKey = normalizeHostKey(sess.sourceHost) ?? sess.sourceHost ?? '';
    const hostOrder = hostIndexMap.get(hostKey) ?? 999;
    const targetSlot = targetSlotMap.get(topologySlotKey(sess)) ?? 0;
    const hostSlot = hostSlotMap.get(topologySlotKey(sess)) ?? 0;
    const list = byTarget.get(cardKey) ?? [];
    list.push({ sess, targetSlot, hostSlot, hostOrder });
    byTarget.set(cardKey, list);
  }

  byTarget.forEach((items, cardKey) => {
    const b = targetCardBounds[cardKey];
    if (!b) return;
    items.sort((a, bItem) => {
      if (a.hostOrder !== bItem.hostOrder) return a.hostOrder - bItem.hostOrder;
      if (a.targetSlot !== bItem.targetSlot) return a.targetSlot - bItem.targetSlot;
      if (a.hostSlot !== bItem.hostSlot) return a.hostSlot - bItem.hostSlot;
      return a.sess.requestId.localeCompare(bItem.sess.requestId);
    });
    const total = items.length;
    items.forEach((item, rank) => {
      const offset = calculateEvenAnchorOffset(rank, total, b.height, 12);
      map.set(item.sess.requestId, offset);
    });
  });
  return map;
}

/**
 * 计算中枢左右边缘的水平贯通 Planar Bus 锚点。
 */
export function computeHubPlanarAnchors(params: {
  hubCenterBounds: Bounds | null;
  activeHostKeys: HostKey[];
  normalizedSessions: TopologySession[];
  cardOrderMap: Map<string, number>;
  hostIndexMap: Map<string, number>;
  targetSlotMap: Map<string, number>;
  hostSlotMap: Map<string, number>;
}): {
  hubLeftAnchors: Point[];
  sessionHubLeftAnchors: Point[];
  hubRightAnchors: Point[];
} {
  const {
    hubCenterBounds,
    activeHostKeys,
    normalizedSessions,
    cardOrderMap,
    hostIndexMap,
    targetSlotMap,
    hostSlotMap,
  } = params;

  if (!hubCenterBounds) {
    return { hubLeftAnchors: [], sessionHubLeftAnchors: [], hubRightAnchors: [] };
  }
  const leftX = hubCenterBounds.x + 6;
  const rightX = hubCenterBounds.x + hubCenterBounds.width - 6;
  const centerY = hubCenterBounds.y + hubCenterBounds.height / 2;
  const count = normalizedSessions.length;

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

  const sessionItems = normalizedSessions.map((sess, globalIdx) => {
    const hostKey = normalizeHostKey(sess.sourceHost) ?? sess.sourceHost ?? '';
    const hostOrder = hostIndexMap.get(hostKey) ?? 999;
    const cardKey = targetCardKey(sess);
    const cardOrder = cardOrderMap.get(cardKey) ?? 999;
    const targetSlot = targetSlotMap.get(topologySlotKey(sess)) ?? 0;
    const hostSlot = hostSlotMap.get(topologySlotKey(sess)) ?? 0;
    return { globalIdx, hostOrder, cardOrder, targetSlot, hostSlot, requestId: sess.requestId };
  });

  sessionItems.sort((a, b) => {
    if (a.hostOrder !== b.hostOrder) return a.hostOrder - b.hostOrder;
    if (a.cardOrder !== b.cardOrder) return a.cardOrder - b.cardOrder;
    if (a.targetSlot !== b.targetSlot) return a.targetSlot - b.targetSlot;
    if (a.hostSlot !== b.hostSlot) return a.hostSlot - b.hostSlot;
    return a.requestId.localeCompare(b.requestId);
  });

  const idealGap = Math.min(22, Math.max(14, count > 1 ? usableHeight / (count - 1) : 20));
  const totalSpread = Math.min(usableHeight, (count - 1) * idealGap);
  const startY = centerY - totalSpread / 2;
  const stepY = count > 1 ? totalSpread / (count - 1) : 0;

  const sessionLeftPins: Point[] = new Array(count);
  const rightPins: Point[] = new Array(count);

  sessionItems.forEach((item, rank) => {
    const computedY = count === 1 ? centerY : startY + rank * stepY;
    const clampedY = Math.min(maxY, Math.max(minY, computedY));
    sessionLeftPins[item.globalIdx] = { x: leftX, y: clampedY };
    rightPins[item.globalIdx] = { x: rightX, y: clampedY };
  });

  for (let i = 0; i < count; i += 1) {
    if (!sessionLeftPins[i]) sessionLeftPins[i] = { x: leftX, y: centerY };
    if (!rightPins[i]) rightPins[i] = { x: rightX, y: centerY };
  }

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
  activeSessionCounts: Record<string, number>;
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
    activeSessionCounts,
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

  if (normalizedSessions.length > 0) {
    normalizedSessions.forEach((sess, idx) => {
      const anchor = sessionHubLeftAnchors[idx];
      if (anchor && anchor.y > 0) {
        const topPx = anchor.y - hubTop;
        const color = sessionColorMap.get(sess.requestId) ?? 'var(--md-sys-color-primary)';
        leftPins.push({
          id: `hub-left-session-${sess.requestId}`,
          top: topPx,
          ringColor: `color-mix(in srgb, ${color} 90%, transparent)`,
          dotColor: color,
          requestId: sess.requestId,
          isActive: true,
          opacity: sess.exitAlpha,
        });
      }
    });
  }

  activeHostKeys.forEach((hostKey, idx) => {
    const hasActive = activeHostIndices.has(idx) || (activeSessionCounts[hostKey] ?? 0) > 0;
    if (!hasActive && idx < hubLeftAnchors.length) {
      const anchor = hubLeftAnchors[idx];
      if (anchor && anchor.y > 0) {
        const topPx = anchor.y - hubTop;
        leftPins.push({
          id: `hub-left-idle-${hostKey}`,
          top: topPx,
          ringColor: 'color-mix(in srgb, var(--md-sys-color-primary) 70%, transparent)',
          dotColor: 'var(--md-sys-color-primary)',
          isActive: false,
        });
      }
    }
  });

  if (normalizedSessions.length > 0) {
    normalizedSessions.forEach((sess, idx) => {
      const anchor = hubRightAnchors[idx];
      if (anchor && anchor.y > 0) {
        const topPx = anchor.y - hubTop;
        const color = sessionColorMap.get(sess.requestId) ?? 'var(--md-sys-color-primary)';
        rightPins.push({
          id: `hub-right-session-${sess.requestId}`,
          top: topPx,
          ringColor: `color-mix(in srgb, ${color} 90%, transparent)`,
          dotColor: color,
          requestId: sess.requestId,
          isActive: true,
          opacity: sess.exitAlpha,
        });
      }
    });
  } else if (idleAnchor && hubRightAnchors.length > 0) {
    const anchor = hubRightAnchors[0];
    if (anchor && anchor.y > 0) {
      const topPx = anchor.y - hubTop;
      rightPins.push({
        id: 'hub-right-idle',
        top: topPx,
        ringColor: 'color-mix(in srgb, var(--md-sys-color-primary) 70%, transparent)',
        dotColor: 'var(--md-sys-color-primary)',
        isActive: false,
      });
    }
  }

  return { hubLeftPins: leftPins, hubRightPins: rightPins };
}
