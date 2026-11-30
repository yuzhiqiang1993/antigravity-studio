import React, { useMemo, useRef, useState, useCallback } from 'react';
import { ChevronDown } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import type { ActiveSessionInput, ActivityLog, HostDetailedStatus, SystemSummary } from '../../../types';
import { normalizeTopologySessions, type HostKey } from '../../../domain/topology/types';
import { useTopologyStageModel } from './useTopologyStageModel';
import { useTopologyStageLayout } from './useTopologyStageLayout';
import { useTopologyMeasurements, type StageMeasurementOptions } from './useTopologyMeasurements';
import { TopologyCanvas } from './TopologyCanvas';
import { HostChannelColumn } from './HostChannelColumn';
import { StudioGatewayHub } from './StudioGatewayHub';
import { SessionCompactColumn } from './SessionCompactColumn';
import { TopologyTickerBar } from '../TopologyTickerBar';
import { resolveGatewayPort } from '../../../utils/gatewayPort';
import { DEFAULT_ACCOUNT_POOL_STRATEGY } from '../../../utils/accountPoolStrategy';
import { useConfigStore } from '../../../stores/useConfigStore';
import { useOverviewStore } from '../../../stores/useOverviewStore';
import { useInFlightSessionStore } from '../../../stores/useInFlightSessionStore';
import { useReducedMotion } from '../../../hooks/useReducedMotion';

export interface OverviewTopologySectionProps {
  hosts: HostDetailedStatus[];
  activeSessions?: ActiveSessionInput[];
  summary: (Partial<SystemSummary> & { recent_logs?: ActivityLog[] }) | null;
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

const ConnectedTopologyTickerBar: React.FC<{
  activeSessions: ReturnType<typeof normalizeTopologySessions>;
  propRecentLogs?: ActivityLog[];
  summaryRecentLogs?: ActivityLog[];
  proxyPort: number;
  isGatewayRunning?: boolean;
  isDark: boolean;
  isPrivacy: boolean;
  isCollapsed: boolean;
  onCollapseClick: () => void;
  onViewAllLogs?: () => void;
  onLayoutMotion: (durationMs: number) => void;
}> = React.memo(({ propRecentLogs, summaryRecentLogs, ...rest }) => {
  const storeRecentLogs = useOverviewStore((st) => st.recentLogs);
  const recentLogs = propRecentLogs ?? (storeRecentLogs.length > 0 ? storeRecentLogs : summaryRecentLogs) ?? EMPTY_RECENT_LOGS;
  return <TopologyTickerBar {...rest} recentLogs={recentLogs} />;
});

interface OverviewTopologyStageProps {
  containerRef: React.RefObject<HTMLDivElement | null>;
  motionSyncRef: React.MutableRefObject<((durationMs: number) => void) | null>;
  hosts: HostDetailedStatus[];
  normalizedSessions: ReturnType<typeof normalizeTopologySessions>;
  summary: OverviewTopologySectionProps['summary'];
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

function usePositionedStage(options: StageMeasurementOptions) {
  const measured = useTopologyMeasurements(options);
  const { hostElementsMap, targetCardElementsMap, hubElementRef, idleElementRef, syncAllBounds } = measured;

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

  return { ...measured, handleHostPositioned, handleHubPositioned, handleTargetCardPositioned, handleIdleAnchorPositioned };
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
  onCopyAddress,
  ...hostControls
}) => {
  const { s } = useTranslation();
  const model = useTopologyStageModel(hosts, normalizedSessions, isDark);
  const { activeHostKeys, targetCards, activeSessionCounts, activeRequestsByHost, sessionColorMap } = model;
  const measured = usePositionedStage({
    containerRef, motionSyncRef, reducedMotion, isTickerCollapsed,
    activeHostKeysSig: activeHostKeys.join(','),
    targetCardsSig: targetCards.map((c) => c.key).join('|'),
    sessionCount: normalizedSessions.length,
  });
  const { canvasAnchors, hostOffsetByRequest, targetOffsetByRequest, hubLeftPins, hubRightPins } =
    useTopologyStageLayout(normalizedSessions, measured, model);
  const [hoveredRequestId, setHoveredRequestId] = useState<string | null>(null);

  const relayEnabled = useConfigStore((st) => st.config?.account_pool_relay_config?.enabled);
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
          {...canvasAnchors}
          sessions={normalizedSessions}
          sessionSlotKeys={model.sessionSlotKeys}
          idleSessionAnchor={measured.idleAnchor}
          isDark={isDark}
          activeHostIndices={model.activeHostIndices}
          hostTypes={activeHostKeys}
          motionEnabled={!reducedMotion}
          sessionColors={sessionColorMap}
          highlightedRequestId={normalizedSessions.some((session) => session.requestId === hoveredRequestId) ? hoveredRequestId : null}
        />
      </div>

      <div ref={measured.gridRef} className="relative z-10 flex-1 grid grid-cols-[1fr_auto_1fr] items-center px-6 py-6 xl:py-7 min-h-[360px] xl:min-h-[380px] max-w-[1360px] 2xl:max-w-[1480px] mx-auto w-full">
        <div ref={measured.hostColumnRef} className="justify-self-start">
          <HostChannelColumn
            hosts={hosts}
            activeSessionCounts={activeSessionCounts}
            isDark={isDark}
            {...hostControls}
            onAnchorPositioned={measured.handleHostPositioned}
            anchorOffsets={hostOffsetByRequest}
            sessionColors={sessionColorMap}
            activeRequestsByHost={activeRequestsByHost}
            onRequestHover={setHoveredRequestId}
            onMotion={measured.requestMotionSync}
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
            onHubPositioned={measured.handleHubPositioned}
            onCopyAddress={onCopyAddress}
            leftPins={hubLeftPins}
            rightPins={hubRightPins}
            onRequestHover={setHoveredRequestId}
          />
        </div>

        <div ref={measured.targetColumnRef} className="justify-self-end">
          <SessionCompactColumn
            cards={targetCards}
            isDark={isDark}
            isPrivacy={isPrivacy}
            anchorOffsets={targetOffsetByRequest}
            sessionColors={sessionColorMap}
            onRequestHover={setHoveredRequestId}
            onAnchorPositioned={measured.handleTargetCardPositioned}
            onIdleAnchorPositioned={measured.handleIdleAnchorPositioned}
            onMotion={measured.requestMotionSync}
          />
        </div>
      </div>
    </>
  );
});

const NOOP_TOGGLE_PROXY = () => {};
const NOOP_CONTROL_HOST = () => {};
const NOOP_REFRESH_HOST = () => {};

function useOverviewSessions(rawSessionsProp: OverviewTopologySectionProps['activeSessions']) {
  const storeActiveSessions = useInFlightSessionStore((st) => st.activeSessions);
  const rawSessions = rawSessionsProp ?? storeActiveSessions;
  const startedAtMapRef = useRef<Map<string, number>>(new Map());

  return useMemo(() => {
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
}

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
  const normalizedSessions = useOverviewSessions(rawSessionsProp);
  const { s } = useTranslation();
  const reducedMotion = useReducedMotion();
  const containerRef = useRef<HTMLDivElement | null>(null);
  const motionSyncRef = useRef<((durationMs: number) => void) | null>(null);

  const gatewayPort = resolveGatewayPort(summary?.proxy_port);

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
            <ChevronDown size={12} className="rotate-180" />
          </button>
        )}

        <ConnectedTopologyTickerBar
          activeSessions={normalizedSessions}
          propRecentLogs={recentLogs}
          summaryRecentLogs={summary?.recent_logs}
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
