import { useMemo, useRef } from 'react';
import type { HostDetailedStatus } from '../../../types';
import { resolveHostTraffic } from '../../../domain/topology/hostTraffic';
import { aggregateByAccountAndModel, targetCardKey, topologySlotKey, type TopologySession } from '../../../domain/topology/types';
import { useAccountStore } from '../../../stores/useAccountStore';
import { useThemeStore } from '../../../stores/useThemeStore';
import { resolveThemeAccentHex } from '../../../theme/applyTheme';
import { StableCardOrder, TopologySlotAllocator } from './TopologyAnchorGeometry';
import { resolveSessionColorMap } from './sessionColors';

function useSessionSlots(sessions: TopologySession[], groupKey: (session: TopologySession) => string) {
  const allocator = useRef(new TopologySlotAllocator());
  return useMemo(() => allocator.current.allocate(sessions.map((session) => ({
    slotKey: topologySlotKey(session), groupKey: groupKey(session),
  }))), [sessions, groupKey]);
}

const hostSlotGroup = (session: TopologySession) => session.sourceHost ?? 'app';

/** Ordering and slot allocations survive DOM remeasurement and new telemetry for existing requests. */
export function useTopologyStageModel(hosts: HostDetailedStatus[], sessions: TopologySession[], isDark: boolean) {
  const traffic = useMemo(() => resolveHostTraffic(hosts, sessions), [hosts, sessions]);
  const accounts = useAccountStore((st) => st.accounts);
  const quotas = useAccountStore((st) => st.quotas);
  const cardOrder = useRef(new StableCardOrder());
  const rawCards = useMemo(() => aggregateByAccountAndModel(sessions, accounts, quotas), [sessions, accounts, quotas]);
  const targetCards = useMemo(() => {
    const byKey = new Map(rawCards.map((card) => [card.key, card]));
    return cardOrder.current.resolve(rawCards, traffic.hostIndexMap).map((key) => byKey.get(key)!);
  }, [rawCards, traffic.hostIndexMap]);
  const cardOrderMap = useMemo(() => new Map(targetCards.map((card, i) => [card.key, i])), [targetCards]);
  const hostSlotMap = useSessionSlots(sessions, hostSlotGroup);
  const targetSlotMap = useSessionSlots(sessions, targetCardKey);
  const palette = useThemeStore((st) => st.palette);
  const themeAccentHex = useMemo(() => resolveThemeAccentHex(palette, isDark), [palette, isDark]);
  const sessionSlotKeys = useMemo(() => sessions.map((session) => session.requestId), [sessions]);
  const sessionColorMap = useMemo(
    () => resolveSessionColorMap(sessionSlotKeys.map((key) => ({ key })), isDark, themeAccentHex),
    [sessionSlotKeys, isDark, themeAccentHex],
  );
  const sessionAlphaMap = useMemo(
    () => new Map(sessions.map((session) => [session.requestId, session.exitAlpha])),
    [sessions],
  );
  return { ...traffic, targetCards, cardOrderMap, hostSlotMap, targetSlotMap, sessionSlotKeys, sessionColorMap, sessionAlphaMap };
}

export type TopologyStageModel = ReturnType<typeof useTopologyStageModel>;
