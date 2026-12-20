import { useMemo, useState } from 'react';
import { useShallow } from 'zustand/react/shallow';
import type { HostDetailedStatus } from '../../../types';
import { resolveHostTraffic } from '../../../domain/topology/hostTraffic';
import { aggregateByAccountAndModel, createTopologyAccountSelector, targetCardKey, topologySlotKey, type TopologySession } from '../../../domain/topology/types';
import { useAccountStore } from '../../../stores/useAccountStore';
import { useThemeStore } from '../../../stores/useThemeStore';
import { resolveThemeAccentHex } from '../../../theme/applyTheme';
import { StableCardOrder, TopologySlotAllocator } from './TopologyAnchorGeometry';
import { resolveSessionColorMap } from './sessionColors';

function useSessionSlots(sessions: TopologySession[], groupKey: (session: TopologySession) => string) {
  const [allocator] = useState(() => new TopologySlotAllocator());
  return useMemo(() => allocator.allocate(sessions.map((session) => ({
    slotKey: topologySlotKey(session), groupKey: groupKey(session),
  }))), [allocator, sessions, groupKey]);
}

const hostSlotGroup = (session: TopologySession) => session.sourceHost ?? 'app';

/** Ordering and slot allocations survive DOM remeasurement and new telemetry for existing requests. */
export function useTopologyStageModel(hosts: HostDetailedStatus[], sessions: TopologySession[], isDark: boolean) {
  const traffic = useMemo(() => resolveHostTraffic(hosts, sessions), [hosts, sessions]);
  const selectAccounts = useMemo(() => createTopologyAccountSelector(sessions), [sessions]);
  const accounts = useAccountStore(useShallow(selectAccounts));
  const quotas = useAccountStore(useShallow((st) =>
    Object.fromEntries(accounts.map(({ id }) => [id, st.quotas[id]])),
  ));
  const [cardOrder] = useState(() => new StableCardOrder());
  const rawCards = useMemo(() => aggregateByAccountAndModel(sessions, accounts, quotas), [sessions, accounts, quotas]);
  const targetCards = useMemo(() => {
    const byKey = new Map(rawCards.map((card) => [card.key, card]));
    return cardOrder.resolve(rawCards, traffic.hostIndexMap).map((key) => byKey.get(key)!);
  }, [cardOrder, rawCards, traffic.hostIndexMap]);
  const cardOrderMap = useMemo(() => new Map(targetCards.map((card, i) => [card.key, i])), [targetCards]);
  const hostSlotMap = useSessionSlots(sessions, hostSlotGroup);
  const targetSlotMap = useSessionSlots(sessions, targetCardKey);
  const palette = useThemeStore((st) => st.palette);
  const activeExternalTheme = useThemeStore((st) => st.activeExternalTheme);
  const themeAccentHex = useMemo(
    () => resolveThemeAccentHex(palette, isDark, activeExternalTheme),
    [palette, isDark, activeExternalTheme],
  );
  const sessionColorMap = useMemo(
    () => resolveSessionColorMap(sessions, isDark, themeAccentHex),
    [sessions, isDark, themeAccentHex],
  );
  const sessionAlphaMap = useMemo(
    () => new Map(sessions.map((session) => [session.requestId, session.exitAlpha])),
    [sessions],
  );
  return { traffic, targetCards, cardOrderMap, hostSlotMap, targetSlotMap, sessionColorMap, sessionAlphaMap };
}

export type TopologyStageModel = ReturnType<typeof useTopologyStageModel>;
