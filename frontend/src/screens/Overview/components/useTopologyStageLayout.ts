import { useMemo } from 'react';
import { centerRight, targetCardKey, ZERO_POINT, type Bounds, type Point, type TopologySession } from '../../../domain/topology/types';
import { computeHostOffsetByRequest, computeTargetOffsetByRequest, computeHubPlanarAnchors, computeHubEdgePins } from './topologyPlanarLayout';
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
  { activeHostKeys, hostIndexMap, cardOrderMap, targetSlotMap, hostSlotMap, activeHostIndices, activeSessionCounts, sessionColorMap }: TopologyStageModel,
) {
  const hostOffsetByRequest = useMemo(() => computeHostOffsetByRequest({
    normalizedSessions, hostBounds, cardOrderMap, targetSlotMap, hostSlotMap,
  }), [normalizedSessions, hostBounds, cardOrderMap, targetSlotMap, hostSlotMap]);
  const targetOffsetByRequest = useMemo(() => computeTargetOffsetByRequest({
    normalizedSessions, targetCardBounds, hostIndexMap, targetSlotMap, hostSlotMap,
  }), [normalizedSessions, targetCardBounds, hostIndexMap, targetSlotMap, hostSlotMap]);

  const hostAnchors = useMemo(() => activeHostKeys.map((key) => hostBounds[key] ? centerRight(hostBounds[key]) : ZERO_POINT),
    [hostBounds, activeHostKeys]);
  const sessionHostAnchors = useMemo(() => normalizedSessions.map((session) => {
    const b = session.sourceHost && hostBounds[session.sourceHost];
    if (!b) return ZERO_POINT;
    const offset = hostOffsetByRequest.get(session.requestId) ?? 0;
    return { x: b.x + b.width - 6, y: b.y + b.height / 2 + offset };
  }), [normalizedSessions, hostBounds, hostOffsetByRequest]);
  const sessionAnchors = useMemo(() => normalizedSessions.map((session) => {
    const b = targetCardBounds[targetCardKey(session)];
    if (!b) return ZERO_POINT;
    const offset = targetOffsetByRequest.get(session.requestId) ?? 0;
    return { x: b.x + 6, y: b.y + b.height / 2 + offset };
  }), [normalizedSessions, targetCardBounds, targetOffsetByRequest]);

  const { hubLeftAnchors, sessionHubLeftAnchors, hubRightAnchors } = useMemo(() => computeHubPlanarAnchors({
    hubCenterBounds, activeHostKeys, normalizedSessions, cardOrderMap, hostIndexMap, targetSlotMap, hostSlotMap,
  }), [hubCenterBounds, activeHostKeys, normalizedSessions, cardOrderMap, hostIndexMap, targetSlotMap, hostSlotMap]);
  const { hubLeftPins, hubRightPins } = useMemo(() => computeHubEdgePins({
    hubCenterBounds, normalizedSessions, sessionHubLeftAnchors, sessionColorMap, activeHostKeys,
    activeHostIndices, activeSessionCounts, hubLeftAnchors, hubRightAnchors, idleAnchor,
  }), [hubCenterBounds, normalizedSessions, sessionHubLeftAnchors, sessionColorMap, activeHostKeys,
    activeHostIndices, activeSessionCounts, hubLeftAnchors, hubRightAnchors, idleAnchor]);

  return {
    canvasAnchors: { hostAnchors, sessionHostAnchors, sessionAnchors, hubLeftAnchors, sessionHubLeftAnchors, hubRightAnchors },
    hostOffsetByRequest, targetOffsetByRequest, hubLeftPins, hubRightPins,
  };
}
