import { useMemo } from 'react';
import { centerRight, ZERO_POINT, type Bounds, type Point, type TopologySession } from '../../../domain/topology/types';
import { computeAnchorOffsets, planSessionOrder, computeHubPlanarAnchors, computeHubEdgePins } from './topologyPlanarLayout';
import type { TopologyStageModel } from './useTopologyStageModel';

export interface StageMeasurements {
  hostBounds: Record<string, Bounds>;
  targetCardBounds: Record<string, Bounds>;
  hubCenterBounds: Bounds | null;
  idleAnchor: Point | null;
}

export function useTopologyStageLayout(
  normalizedSessions: TopologySession[],
  { hostBounds, targetCardBounds, hubCenterBounds, idleAnchor }: StageMeasurements,
  { traffic, cardOrderMap, targetSlotMap, hostSlotMap, sessionColorMap }: TopologyStageModel,
) {
  const { activeHostKeys, hostIndexMap, activeHostIndices } = traffic;
  const { byHost, byCard, cardKeys, hubOrder } = useMemo(
    () => planSessionOrder(normalizedSessions, hostIndexMap, cardOrderMap, targetSlotMap, hostSlotMap),
    [normalizedSessions, hostIndexMap, cardOrderMap, targetSlotMap, hostSlotMap],
  );
  const hostOffsetByRequest = useMemo(() => computeAnchorOffsets(byHost, hostBounds, 8), [byHost, hostBounds]);
  const targetOffsetByRequest = useMemo(() => computeAnchorOffsets(byCard, targetCardBounds, 12), [byCard, targetCardBounds]);

  const hostAnchors = useMemo(() => activeHostKeys.map((key) => hostBounds[key] ? centerRight(hostBounds[key]) : ZERO_POINT),
    [hostBounds, activeHostKeys]);
  const sessionHostAnchors = useMemo(() => normalizedSessions.map((session) => {
    const b = session.sourceHost && hostBounds[session.sourceHost];
    if (!b) return ZERO_POINT;
    const offset = hostOffsetByRequest.get(session.requestId) ?? 0;
    return { x: b.x + b.width - 6, y: b.y + b.height / 2 + offset };
  }), [normalizedSessions, hostBounds, hostOffsetByRequest]);
  const sessionAnchors = useMemo(() => normalizedSessions.map((session, index) => {
    const b = targetCardBounds[cardKeys[index]];
    if (!b) return ZERO_POINT;
    const offset = targetOffsetByRequest.get(session.requestId) ?? 0;
    return { x: b.x + 6, y: b.y + b.height / 2 + offset };
  }), [normalizedSessions, cardKeys, targetCardBounds, targetOffsetByRequest]);

  const { hubLeftAnchors, sessionHubLeftAnchors, hubRightAnchors } = useMemo(() => computeHubPlanarAnchors({
    hubCenterBounds, activeHostKeys, hubOrder,
  }), [hubCenterBounds, activeHostKeys, hubOrder]);
  const { hubLeftPins, hubRightPins } = useMemo(() => computeHubEdgePins({
    hubCenterBounds, normalizedSessions, sessionHubLeftAnchors, sessionColorMap, activeHostKeys,
    activeHostIndices, hubLeftAnchors, hubRightAnchors, idleAnchor,
  }), [hubCenterBounds, normalizedSessions, sessionHubLeftAnchors, sessionColorMap, activeHostKeys,
    activeHostIndices, hubLeftAnchors, hubRightAnchors, idleAnchor]);

  return {
    canvasAnchors: { hostAnchors, sessionHostAnchors, sessionAnchors, hubLeftAnchors, sessionHubLeftAnchors, hubRightAnchors },
    hostOffsetByRequest, targetOffsetByRequest, hubLeftPins, hubRightPins,
  };
}
