import React, { useEffect, useLayoutEffect, useMemo, useRef, useState, useCallback } from 'react';
import { flushSync } from 'react-dom';
import { ChevronDown } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import type { ActivityLog, HostDetailedStatus } from '../../../types';
import type {
  HostKey,
  Point,
  Bounds,
  TargetCardNode,
} from '../../../domain/topology/types';
import {
  normalizeTopologySessions,
  normalizeHostKey,
  targetCardKey,
  topologySlotKey,
  aggregateByAccountAndModel,
  toStableLocalBounds,
  centerRight,
  ZERO_POINT,
} from '../../../domain/topology/types';
import {
  TopologySlotAllocator,
  StableCardOrder,
} from './TopologyAnchorGeometry';
import {
  computeHostOffsetByRequest,
  computeHubEdgePins,
  computeHubPlanarAnchors,
  computeTargetOffsetByRequest,
} from './topologyPlanarLayout';
import { resolveSessionColorMap } from './sessionColors';
import { TopologyCanvas } from './TopologyCanvas';
import { HostChannelColumn, SORTED_HOST_KEYS } from './HostChannelColumn';
import { StudioGatewayHub } from './StudioGatewayHub';
import { SessionCompactColumn } from './SessionCompactColumn';
import { TopologyTickerBar } from '../TopologyTickerBar';
import { resolveGatewayPort } from '../../../utils/gatewayPort';
import { DEFAULT_ACCOUNT_POOL_STRATEGY } from '../../../utils/accountPoolStrategy';
import { useAccountStore } from '../../../stores/useAccountStore';
import { useModelStore } from '../../../stores/useModelStore';
import { useInFlightSessionStore } from '../../../stores/useInFlightSessionStore';
import { useReducedMotion, prefersReducedMotion } from '../../../hooks/useReducedMotion';

export interface OverviewTopologySectionProps {
  hosts: HostDetailedStatus[];
  activeSessions?: any[];
  summary: any;
  recentLogs?: ActivityLog[];
  isDark?: boolean;
  isPrivacy?: boolean;
  isTickerCollapsed?: boolean;
  onTickerCollapseChange?: (collapsed: boolean) => void;
  onCopyAddress?: () => void;
  actualPort?: number;
  operatingHost?: string | null;
  refreshingHost?: string | null;
  selectedHost?: HostKey | null;
  onSelectHost?: (key: HostKey) => void;
  onToggleProxy?: (hostKey: HostKey, currentActive: boolean) => void;
  onControlHost?: (hostKey: HostKey, action: string) => void;
  onRefreshHost?: (hostKey: HostKey) => void;
  onConfigurePath?: (hostKey: HostKey) => void;
  onViewAllLogs?: () => void;
  className?: string;
}

const EMPTY_RECENT_LOGS: ActivityLog[] = [];

interface OverviewTopologyStageProps {
  containerRef: React.RefObject<HTMLDivElement | null>;
  motionSyncRef: React.MutableRefObject<((durationMs: number) => void) | null>;
  hosts: HostDetailedStatus[];
  normalizedSessions: ReturnType<typeof normalizeTopologySessions>;
  summary: any;
  isDark: boolean;
  isPrivacy: boolean;
  isTickerCollapsed: boolean;
  reducedMotion: boolean;
  actualPort: number;
  operatingHost?: string | null;
  refreshingHost?: string | null;
  selectedHost?: HostKey | null;
  onSelectHost?: (key: HostKey) => void;
  onToggleProxy: (hostKey: HostKey, currentActive: boolean) => void;
  onControlHost: (hostKey: HostKey, action: string) => void;
  onRefreshHost: (hostKey: HostKey) => void;
  onConfigurePath?: (hostKey: HostKey) => void;
  onCopyAddress?: () => void;
}

const OverviewTopologyStage: React.FC<OverviewTopologyStageProps> = React.memo(({
  containerRef,
  motionSyncRef,
  hosts,
  normalizedSessions,
  summary,
  isDark,
  isPrivacy,
  isTickerCollapsed,
  reducedMotion,
  actualPort,
  operatingHost,
  refreshingHost,
  selectedHost,
  onSelectHost,
  onToggleProxy,
  onControlHost,
  onRefreshHost,
  onConfigurePath,
  onCopyAddress,
}) => {
  const { s } = useTranslation();
  const hostColumnRef = useRef<HTMLDivElement | null>(null);
  const targetColumnRef = useRef<HTMLDivElement | null>(null);
  const gridRef = useRef<HTMLDivElement | null>(null);
  const cardOrderRef = useRef(new StableCardOrder());

  const activeHostKeys = useMemo(() => {
    const proxyActive = new Set(
      (hosts ?? [])
        .filter(
          (host) =>
            host?.integration_state === 'MANAGED' &&
            host?.configuration_state !== 'NEEDS_UPDATE'
        )
        .map((host) => normalizeHostKey(host.type) ?? String(host.type))
    );
    const withSessions = new Set<string>();
    for (const session of normalizedSessions) {
      const key = normalizeHostKey(session.sourceHost) ?? session.sourceHost;
      if (key) withSessions.add(key);
    }
    return SORTED_HOST_KEYS.filter((key) => proxyActive.has(key) || withSessions.has(key));
  }, [hosts, normalizedSessions]);

  const activeSessionCounts = useMemo(() => {
    const counts: Record<string, number> = { app: 0, extension: 0, cli: 0, ide: 0 };
    normalizedSessions.forEach((sess) => {
      const key = normalizeHostKey(sess.sourceHost) ?? sess.sourceHost;
      if (key && counts[key] !== undefined) {
        counts[key] += 1;
      }
    });
    return counts;
  }, [normalizedSessions]);

  const hostIndexMap = useMemo(() => {
    const map = new Map<string, number>();
    activeHostKeys.forEach((key, idx) => map.set(key, idx));
    return map;
  }, [activeHostKeys]);

  const accounts = useAccountStore((st) => st.accounts);
  const quotas = useAccountStore((st) => st.quotas);

  const rawTargetCards = useMemo(() => {
    return aggregateByAccountAndModel(normalizedSessions, accounts, quotas);
  }, [normalizedSessions, accounts, quotas]);

  const targetCards = useMemo(() => {
    const orderedKeys = cardOrderRef.current.resolve(
      rawTargetCards.map((c) => ({ key: c.key, sourceHost: c.sourceHost })),
      hostIndexMap
    );
    const cardMap = new Map(rawTargetCards.map((c) => [c.key, c]));
    return orderedKeys.map((k) => cardMap.get(k)).filter((c): c is TargetCardNode => Boolean(c));
  }, [rawTargetCards, hostIndexMap]);

  const cardOrderMap = useMemo(() => {
    const map = new Map<string, number>();
    targetCards.forEach((card, idx) => {
      map.set(card.key, idx);
    });
    return map;
  }, [targetCards]);

  const [hostBounds, setHostBounds] = useState<Record<string, Bounds>>({});
  const [hubCenterBounds, setHubCenterBounds] = useState<Bounds | null>(null);
  const [targetCardBounds, setTargetCardBounds] = useState<Record<string, Bounds>>({});
  const [idleAnchor, setIdleAnchor] = useState<Point | null>(null);
  const [hoveredRequestId, setHoveredRequestId] = useState<string | null>(null);

  const hostElementsMap = useRef<Map<HostKey, HTMLElement>>(new Map());
  const targetCardElementsMap = useRef<Map<string, HTMLElement>>(new Map());
  const hubElementRef = useRef<HTMLElement | null>(null);
  const idleElementRef = useRef<HTMLElement | null>(null);

  const syncAllBounds = useCallback(() => {
    const container = containerRef.current;
    if (!container) return;

    const sameBounds = (a?: Bounds | null, b?: Bounds | null) =>
      Boolean(a && b && a.x === b.x && a.y === b.y && a.width === b.width && a.height === b.height);
    const sameBoundsMap = (a: Record<string, Bounds>, b: Record<string, Bounds>) => {
      const aKeys = Object.keys(a);
      const bKeys = Object.keys(b);
      if (aKeys.length !== bKeys.length) return false;
      for (const k of aKeys) {
        if (!sameBounds(a[k], b[k])) return false;
      }
      return true;
    };

    const nextHosts: Record<string, Bounds> = {};
    hostElementsMap.current.forEach((el, key) => {
      if (el.isConnected) {
        nextHosts[key] = toStableLocalBounds(el, container);
      } else {
        hostElementsMap.current.delete(key);
      }
    });
    setHostBounds((prev) => (sameBoundsMap(prev, nextHosts) ? prev : nextHosts));

    const nextTargets: Record<string, Bounds> = {};
    targetCardElementsMap.current.forEach((el, key) => {
      if (el.isConnected) {
        nextTargets[key] = toStableLocalBounds(el, container);
      } else {
        targetCardElementsMap.current.delete(key);
      }
    });
    setTargetCardBounds((prev) => (sameBoundsMap(prev, nextTargets) ? prev : nextTargets));

    if (hubElementRef.current?.isConnected) {
      const nextHub = toStableLocalBounds(hubElementRef.current, container);
      setHubCenterBounds((prev) => (sameBounds(prev, nextHub) ? prev : nextHub));
    } else {
      hubElementRef.current = null;
      setHubCenterBounds(null);
    }

    if (idleElementRef.current?.isConnected) {
      const b = toStableLocalBounds(idleElementRef.current, container);
      const nextIdle = { x: b.x + 6, y: b.y };
      setIdleAnchor((prev) => (prev && prev.x === nextIdle.x && prev.y === nextIdle.y ? prev : nextIdle));
    } else {
      idleElementRef.current = null;
      setIdleAnchor(null);
    }
  }, []);

  const activeHostKeysSig = activeHostKeys.join(',');
  const targetCardsSig = targetCards.map((c) => c.key).join('|');
  useLayoutEffect(() => {
    syncAllBounds();
  }, [activeHostKeysSig, targetCardsSig, normalizedSessions.length, syncAllBounds]);

  const motionUntilRef = useRef(0);
  const motionRafRef = useRef<number | null>(null);

  const requestMotionSync = useCallback(
    (durationMs: number) => {
      motionUntilRef.current = Math.max(
        motionUntilRef.current,
        performance.now() + (prefersReducedMotion() ? 0 : durationMs)
      );
      if (motionRafRef.current !== null) return;
      const step = () => {
        flushSync(syncAllBounds);
        if (performance.now() < motionUntilRef.current) {
          motionRafRef.current = requestAnimationFrame(step);
        } else {
          motionRafRef.current = null;
        }
      };
      motionRafRef.current = requestAnimationFrame(step);
    },
    [syncAllBounds]
  );

  useEffect(() => {
    if (reducedMotion) {
      if (motionRafRef.current !== null) cancelAnimationFrame(motionRafRef.current);
      motionRafRef.current = null;
      motionUntilRef.current = 0;
      syncAllBounds();
    }
    return () => {
      if (motionRafRef.current !== null) cancelAnimationFrame(motionRafRef.current);
      motionRafRef.current = null;
    };
  }, [reducedMotion, syncAllBounds]);

  useEffect(() => {
    motionSyncRef.current = requestMotionSync;
    return () => {
      if (motionSyncRef.current === requestMotionSync) {
        motionSyncRef.current = null;
      }
    };
  }, [motionSyncRef, requestMotionSync]);

  useEffect(() => {
    requestMotionSync(360);
  }, [isTickerCollapsed, reducedMotion, requestMotionSync]);

  useLayoutEffect(() => {
    const container = containerRef.current;
    if (!container) return undefined;
    const ro = new ResizeObserver(() => syncAllBounds());
    for (const element of [container, gridRef.current, hostColumnRef.current, targetColumnRef.current]) {
      if (element) ro.observe(element);
    }
    window.addEventListener('resize', syncAllBounds);
    document.addEventListener('visibilitychange', syncAllBounds);
    return () => {
      ro.disconnect();
      window.removeEventListener('resize', syncAllBounds);
      document.removeEventListener('visibilitychange', syncAllBounds);
    };
  }, [syncAllBounds]);

  const handleHostPositioned = useCallback((hostType: HostKey, el: HTMLElement) => {
    hostElementsMap.current.set(hostType, el);
    syncAllBounds();
  }, [syncAllBounds]);

  const handleHubPositioned = useCallback((el: HTMLElement) => {
    hubElementRef.current = el;
    syncAllBounds();
  }, [syncAllBounds]);

  const handleTargetCardPositioned = useCallback((cardKey: string, el: HTMLElement) => {
    targetCardElementsMap.current.set(cardKey, el);
    syncAllBounds();
  }, [syncAllBounds]);

  const handleIdleAnchorPositioned = useCallback((el: HTMLElement) => {
    idleElementRef.current = el;
    syncAllBounds();
  }, [syncAllBounds]);

  const hostSlotAllocatorRef = useRef(new TopologySlotAllocator());
  const targetSlotAllocatorRef = useRef(new TopologySlotAllocator());

  const hostSlotMap = useMemo(() => {
    return hostSlotAllocatorRef.current.allocate(
      normalizedSessions.map((sess) => ({
        slotKey: topologySlotKey(sess),
        groupKey: sess.sourceHost ?? 'app',
      }))
    );
  }, [normalizedSessions]);

  const targetSlotMap = useMemo(() => {
    return targetSlotAllocatorRef.current.allocate(
      normalizedSessions.map((sess) => ({
        slotKey: topologySlotKey(sess),
        groupKey: targetCardKey(sess),
      }))
    );
  }, [normalizedSessions]);

  const hostAnchors = useMemo<Point[]>(() => {
    return activeHostKeys.map((key) => {
      const b = hostBounds[key];
      return b ? centerRight(b) : ZERO_POINT;
    });
  }, [hostBounds, activeHostKeys]);

  const hostOffsetByRequest = useMemo(
    () =>
      computeHostOffsetByRequest({
        normalizedSessions,
        hostBounds,
        cardOrderMap,
        targetSlotMap,
        hostSlotMap,
      }),
    [normalizedSessions, hostBounds, cardOrderMap, targetSlotMap, hostSlotMap],
  );

  const targetOffsetByRequest = useMemo(
    () =>
      computeTargetOffsetByRequest({
        normalizedSessions,
        targetCardBounds,
        hostIndexMap,
        targetSlotMap,
        hostSlotMap,
      }),
    [normalizedSessions, targetCardBounds, hostIndexMap, targetSlotMap, hostSlotMap],
  );

  const sessionHostAnchors = useMemo<Point[]>(() => {
    return normalizedSessions.map((sess) => {
      const hostKey = normalizeHostKey(sess.sourceHost) ?? sess.sourceHost;
      const b = hostKey ? hostBounds[hostKey] : null;
      if (!b) return ZERO_POINT;
      const offset = hostOffsetByRequest.get(sess.requestId) ?? 0;
      return { x: b.x + b.width - 6, y: b.y + b.height / 2 + offset };
    });
  }, [normalizedSessions, hostBounds, hostOffsetByRequest]);

  const sessionAnchors = useMemo<Point[]>(() => {
    return normalizedSessions.map((sess) => {
      const b = targetCardBounds[targetCardKey(sess)];
      if (!b) return ZERO_POINT;
      const offset = targetOffsetByRequest.get(sess.requestId) ?? 0;
      return { x: b.x + 6, y: b.y + b.height / 2 + offset };
    });
  }, [normalizedSessions, targetCardBounds, targetOffsetByRequest]);

  const { hubLeftAnchors, sessionHubLeftAnchors, hubRightAnchors } = useMemo(
    () =>
      computeHubPlanarAnchors({
        hubCenterBounds,
        activeHostKeys,
        normalizedSessions,
        cardOrderMap,
        hostIndexMap,
        targetSlotMap,
        hostSlotMap,
      }),
    [
      hubCenterBounds,
      activeHostKeys,
      normalizedSessions,
      cardOrderMap,
      hostIndexMap,
      targetSlotMap,
      hostSlotMap,
    ],
  );

  const activeHostIndices = useMemo(() => {
    const set = new Set<number>();
    normalizedSessions.forEach((sess) => {
      const hostKey = normalizeHostKey(sess.sourceHost) ?? sess.sourceHost;
      if (hostKey) {
        const idx = hostIndexMap.get(hostKey);
        if (idx !== undefined) set.add(idx);
      }
    });
    return set;
  }, [normalizedSessions, hostIndexMap]);

  const sessionSlotKeys = useMemo(() => {
    return normalizedSessions.map((sess) => sess.requestId);
  }, [normalizedSessions]);

  const sessionColorMap = useMemo(
    () => resolveSessionColorMap(normalizedSessions.map((sess) => ({ key: sess.requestId })), isDark),
    [normalizedSessions, isDark]
  );

  const activeRequestsByHost = useMemo(() => {
    const map: Record<string, string[]> = { app: [], extension: [], cli: [], ide: [] };
    for (const sess of normalizedSessions) {
      const hostKey = normalizeHostKey(sess.sourceHost) ?? sess.sourceHost;
      if (hostKey && map[hostKey]) {
        map[hostKey].push(sess.requestId);
      }
    }
    return map;
  }, [normalizedSessions]);

  const { hubLeftPins, hubRightPins } = useMemo(
    () =>
      computeHubEdgePins({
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
      }),
    [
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
    ],
  );

  const relayEnabled = useModelStore((st) => st.config?.account_pool_relay_config?.enabled);
  const gatewayPort = resolveGatewayPort(summary?.proxy_port);
  const isGatewayRunning = summary?.is_running ?? true;
  const totalRequestsToday = summary?.today_requests ?? (summary?.total_requests ?? 0);
  const avgLatencyText = summary?.avg_latency || '--';
  const activeChannelsCount = summary?.active_reqs ?? normalizedSessions.length;
  const routingStrategyName =
    relayEnabled === false
      ? s.accountsPoolDisabledStatus
      : summary?.strategy || DEFAULT_ACCOUNT_POOL_STRATEGY;

  return (
    <>
      <div className="absolute inset-0 pointer-events-none z-0">
        <TopologyCanvas
          hostAnchors={hostAnchors}
          sessionHostAnchors={sessionHostAnchors}
          hubLeftAnchors={hubLeftAnchors}
          sessionHubLeftAnchors={sessionHubLeftAnchors}
          hubRightAnchors={hubRightAnchors}
          sessionAnchors={sessionAnchors}
          sessions={normalizedSessions}
          sessionSlotKeys={sessionSlotKeys}
          idleSessionAnchor={idleAnchor}
          isDark={isDark}
          activeHostIndices={activeHostIndices}
          hostTypes={activeHostKeys}
          motionEnabled={!reducedMotion}
          sessionColors={sessionColorMap}
          highlightedRequestId={normalizedSessions.some((session) => session.requestId === hoveredRequestId) ? hoveredRequestId : null}
        />
      </div>

      <div ref={gridRef} className="relative z-10 flex-1 grid grid-cols-[1fr_auto_1fr] items-center px-6 py-6 xl:py-7 min-h-[360px] xl:min-h-[380px] max-w-[1360px] 2xl:max-w-[1480px] mx-auto w-full">
        <div ref={hostColumnRef} className="justify-self-start">
          <HostChannelColumn
            hosts={hosts}
            activeSessionCounts={activeSessionCounts}
            actualPort={actualPort}
            isDark={isDark}
            operatingHost={operatingHost}
            refreshingHost={refreshingHost}
            selectedHost={selectedHost}
            onSelectHost={onSelectHost}
            onToggleProxy={onToggleProxy}
            onControlHost={onControlHost}
            onRefreshHost={onRefreshHost}
            onConfigurePath={onConfigurePath}
            onAnchorPositioned={handleHostPositioned}
            anchorOffsets={hostOffsetByRequest}
            sessionColors={sessionColorMap}
            activeRequestsByHost={activeRequestsByHost}
            onRequestHover={setHoveredRequestId}
            onMotion={requestMotionSync}
          />
        </div>

        <div className="justify-self-center">
          <StudioGatewayHub
            gatewayPort={gatewayPort}
            isGatewayRunning={isGatewayRunning}
            totalRequestsToday={totalRequestsToday}
            avgLatencyText={avgLatencyText}
            activeChannelsCount={activeChannelsCount}
            activeSessionCount={normalizedSessions.length}
            routingStrategyName={routingStrategyName}
            isDark={isDark}
            onHubPositioned={handleHubPositioned}
            onCopyAddress={onCopyAddress}
            leftPins={hubLeftPins}
            rightPins={hubRightPins}
            onRequestHover={setHoveredRequestId}
          />
        </div>

        <div ref={targetColumnRef} className="justify-self-end">
          <SessionCompactColumn
            cards={targetCards}
            isDark={isDark}
            isPrivacy={isPrivacy}
            anchorOffsets={targetOffsetByRequest}
            sessionColors={sessionColorMap}
            onRequestHover={setHoveredRequestId}
            onAnchorPositioned={handleTargetCardPositioned}
            onIdleAnchorPositioned={handleIdleAnchorPositioned}
            onMotion={requestMotionSync}
          />
        </div>
      </div>
    </>
  );
});

const NOOP_TOGGLE_PROXY = () => {};
const NOOP_CONTROL_HOST = () => {};
const NOOP_REFRESH_HOST = () => {};

export const OverviewTopologySection: React.FC<OverviewTopologySectionProps> = ({
  hosts,
  activeSessions: rawSessionsProp,
  summary,
  recentLogs,
  isDark = false,
  isPrivacy = false,
  isTickerCollapsed = false,
  onTickerCollapseChange,
  onCopyAddress,
  actualPort = 8321,
  operatingHost,
  refreshingHost,
  selectedHost,
  onSelectHost,
  onToggleProxy = NOOP_TOGGLE_PROXY,
  onControlHost = NOOP_CONTROL_HOST,
  onRefreshHost = NOOP_REFRESH_HOST,
  onConfigurePath,
  onViewAllLogs,
  className,
}) => {
  const storeActiveSessions = useInFlightSessionStore((st) => st.activeSessions);
  const rawSessions = rawSessionsProp ?? storeActiveSessions;
  const { s } = useTranslation();
  const reducedMotion = useReducedMotion();
  const containerRef = useRef<HTMLDivElement | null>(null);
  const motionSyncRef = useRef<((durationMs: number) => void) | null>(null);
  const startedAtMapRef = useRef<Map<string, number>>(new Map());

  const normalizedSessions = useMemo(() => {
    const now = Date.now();
    const map = startedAtMapRef.current;
    const activeIds = new Set<string>();
    const sessions = normalizeTopologySessions(rawSessions, (requestId, elapsedSeconds) => {
      const key = requestId || 'default';
      activeIds.add(key);
      const cached = map.get(key);
      if (cached !== undefined) return cached;
      const estimated = Math.max(0, now - Math.max(0, elapsedSeconds) * 1000);
      map.set(key, estimated);
      return estimated;
    });
    for (const key of map.keys()) {
      if (!activeIds.has(key)) map.delete(key);
    }
    return sessions;
  }, [rawSessions]);

  const gatewayPort = resolveGatewayPort(summary?.proxy_port);
  const stableRecentLogs = recentLogs ?? summary?.recent_logs ?? EMPTY_RECENT_LOGS;

  const handleLayoutMotion = useCallback((durationMs: number) => {
    motionSyncRef.current?.(durationMs);
  }, []);

  const handleExpandTicker = useCallback(() => {
    onTickerCollapseChange?.(false);
  }, [onTickerCollapseChange]);

  const handleToggleTickerCollapse = useCallback(() => {
    onTickerCollapseChange?.(!isTickerCollapsed);
  }, [onTickerCollapseChange, isTickerCollapsed]);

  return (
    <div
      ref={containerRef}
      data-topology-section="true"
      className={`relative w-full rounded-2xl border transition-all duration-300 overflow-hidden min-h-[440px] xl:min-h-[460px] flex flex-col justify-between shadow-2xs ${className ?? ''}`}
      style={{
        backgroundColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container) 70%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-container-high, #FFFFFF) 88%, transparent)',
        borderColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-outline) 65%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 80%, transparent)',
        backdropFilter: 'blur(16px)',
      }}
    >
      <OverviewTopologyStage
        containerRef={containerRef}
        motionSyncRef={motionSyncRef}
        hosts={hosts}
        normalizedSessions={normalizedSessions}
        summary={summary}
        isDark={isDark}
        isPrivacy={isPrivacy}
        isTickerCollapsed={isTickerCollapsed}
        reducedMotion={reducedMotion}
        actualPort={actualPort}
        operatingHost={operatingHost}
        refreshingHost={refreshingHost}
        selectedHost={selectedHost}
        onSelectHost={onSelectHost}
        onToggleProxy={onToggleProxy}
        onControlHost={onControlHost}
        onRefreshHost={onRefreshHost}
        onConfigurePath={onConfigurePath}
        onCopyAddress={onCopyAddress}
      />

      <div className="relative z-20 shrink-0">
        {isTickerCollapsed && (
          <button
            type="button"
            onClick={handleExpandTicker}
            className="absolute bottom-full right-6 z-30 px-3 py-1 rounded-t-md text-xs font-medium flex items-center gap-1 shadow-sm transition-colors cursor-pointer bg-[var(--md-sys-color-surface-container-high)] text-[var(--studio-text-secondary)] hover:bg-[var(--md-sys-color-surface-container-highest)] border border-b-0 border-[var(--md-sys-color-outline-variant)]"
            title="展开调度情报栏"
          >
            <span>{s.topologyTickerExpand || '展开调度信息'}</span>
            <ChevronDown size={12} />
          </button>
        )}

        <TopologyTickerBar
          activeSessions={normalizedSessions}
          recentLogs={stableRecentLogs}
          proxyPort={gatewayPort}
          isGatewayRunning={summary?.is_running}
          isDark={isDark}
          isPrivacy={isPrivacy}
          onCollapseClick={handleToggleTickerCollapse}
          onViewAllLogs={onViewAllLogs}
          onLayoutMotion={handleLayoutMotion}
          isCollapsed={isTickerCollapsed}
        />
      </div>
    </div>
  );
};
