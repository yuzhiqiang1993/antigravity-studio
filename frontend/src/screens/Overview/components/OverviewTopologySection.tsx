import React, { useMemo, useRef, useState, useCallback } from 'react';
import { useShallow } from 'zustand/react/shallow';
import { ChevronDown } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import type { ActiveSessionInput, ActivityLog, HostDetailedStatus, SystemSummary } from '../../../types';
import {
  normalizeTopologySessionsWithCache,
  type HostKey,
  type TopologySession,
} from '../../../domain/topology/types';
import { useTopologyStageModel } from './useTopologyStageModel';
import { useTopologyStageLayout } from './useTopologyStageLayout';
import { useTopologyMeasurements, type StageMeasurementOptions } from './useTopologyMeasurements';
import { TopologyCanvas } from './TopologyCanvas';
import { HostChannelColumn, type HostChannelControls } from './HostChannelColumn';
import { StudioGatewayHub } from './StudioGatewayHub';
import { SessionCompactColumn } from './SessionCompactColumn';
import { TopologyTickerBar } from './TopologyTickerBar';
import { resolveGatewayPort } from '../../../utils/gatewayPort';
import { DEFAULT_ACCOUNT_POOL_STRATEGY } from '../../../domain/quota/accountPoolStrategy';
import { useModelRouteConfig } from '../../../hooks/useModelContextSources';
import { useConfigStore } from '../../../stores/useConfigStore';
import { useOverviewStore } from '../../../stores/useOverviewStore';
import { useInFlightSessionStore } from '../../../stores/useInFlightSessionStore';
import { useReducedMotion } from '../../../hooks/useReducedMotion';

interface OverviewTopologySectionProps extends Partial<HostChannelControls> {
  hosts: HostDetailedStatus[];
  activeSessions?: ActiveSessionInput[];
  summary?: (Partial<SystemSummary> & { recent_logs?: ActivityLog[] }) | null;
  recentLogs?: ActivityLog[];
  isDark?: boolean;
  isPrivacy?: boolean;
  isTickerCollapsed?: boolean;
  onTickerCollapseChange?: (collapsed: boolean) => void;
  onCopyAddress?: () => void;
  actualPort?: number;
  onViewAllLogs?: () => void;
  className?: string;
}

const EMPTY_RECENT_LOGS: ActivityLog[] = [];

const ConnectedTopologyTickerBar: React.FC<{
  activeSessions: TopologySession[];
  propRecentLogs?: ActivityLog[];
  summary: OverviewTopologySectionProps['summary'];
  isDark: boolean;
  isPrivacy: boolean;
  isCollapsed: boolean;
  onCollapseClick: () => void;
  onViewAllLogs?: () => void;
  onLayoutMotion: (durationMs: number) => void;
}> = React.memo(({ propRecentLogs, summary, ...rest }) => {
  const recentLogs = useOverviewStore((st) =>
    propRecentLogs ?? (st.recentLogs.length > 0 ? st.recentLogs : summary?.recent_logs) ?? EMPTY_RECENT_LOGS,
  );
  const isGatewayRunning = useOverviewStore((st) => (summary === undefined ? st.summary : summary)?.is_running);
  return <TopologyTickerBar {...rest} recentLogs={recentLogs} isGatewayRunning={isGatewayRunning} />;
});

interface OverviewTopologyStageProps extends HostChannelControls {
  containerRef: React.RefObject<HTMLDivElement | null>;
  motionSyncRef: React.MutableRefObject<((durationMs: number) => void) | null>;
  hosts: HostDetailedStatus[];
  normalizedSessions: TopologySession[];
  summary: OverviewTopologySectionProps['summary'];
  isDark: boolean;
  isPrivacy: boolean;
  isTickerCollapsed: boolean;
  reducedMotion: boolean;
  actualPort: number;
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

// 请求计数和延迟只更新网关读数，避免触发两侧卡片、锚点和画布重绘。
function ConnectedGatewayHub({ summary, ...props }: Omit<React.ComponentProps<typeof StudioGatewayHub>,
  'isGatewayRunning' | 'totalRequestsToday' | 'avgLatencyText' | 'activeChannelsCount' | 'routingStrategyName'
> & Pick<OverviewTopologyStageProps, 'summary'>) {
  const { s } = useTranslation();
  const relayEnabled = useConfigStore((st) => st.config?.account_pool_relay_config?.enabled);
  const metrics = useOverviewStore(useShallow((st) => {
    const data = summary === undefined ? st.summary : summary;
    return {
      isGatewayRunning: data?.is_running ?? true,
      totalRequestsToday: data?.today_requests ?? data?.total_requests ?? 0,
      avgLatencyText: data?.avg_latency || '--',
      activeChannelsCount: data?.active_reqs ?? props.activeSessionCount,
      routingStrategyName: relayEnabled === false
        ? s.accountsPoolDisabledStatus
        : data?.strategy || DEFAULT_ACCOUNT_POOL_STRATEGY,
    };
  }));
  return <StudioGatewayHub {...props} {...metrics} />;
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
  onCopyAddress,
  ...hostControls
}) => {
  const model = useTopologyStageModel(hosts, normalizedSessions, isDark);
  const { traffic, targetCards, sessionColorMap, sessionAlphaMap } = model;
  const { activeHostKeys } = traffic;
  const measured = usePositionedStage({
    containerRef, motionSyncRef, reducedMotion, isTickerCollapsed,
    activeHostKeysSig: activeHostKeys.join(','),
    targetCardsSig: targetCards.map((c) => c.key).join('|'),
    sessionCount: normalizedSessions.length,
  });
  const { canvasAnchors, hostOffsetByRequest, targetOffsetByRequest, hubLeftPins, hubRightPins } =
    useTopologyStageLayout(normalizedSessions, measured, model);
  const [hoveredRequestId, setHoveredRequestId] = useState<string | null>(null);

  return (
    <>
      <div className="absolute inset-0 pointer-events-none z-0">
        <TopologyCanvas
          {...canvasAnchors}
          sessions={normalizedSessions}
          idleSessionAnchor={measured.idleAnchor}
          isDark={isDark}
          activeHostIndices={traffic.activeHostIndices}
          hostTypes={activeHostKeys}
          motionEnabled={!reducedMotion}
          sessionColors={sessionColorMap}
          highlightedRequestId={normalizedSessions.some((session) => session.requestId === hoveredRequestId) ? hoveredRequestId : null}
        />
      </div>

      <div ref={measured.gridRef} className="relative z-10 flex-1 grid grid-cols-[1fr_auto_1fr] items-center px-6 py-6 xl:py-7 min-h-[360px] xl:min-h-[380px] max-w-[1360px] 2xl:max-w-[1480px] mx-auto w-full">
        <div ref={measured.hostColumnRef} className="justify-self-start">
          <HostChannelColumn
            traffic={traffic}
            isDark={isDark}
            actualPort={actualPort}
            {...hostControls}
            onAnchorPositioned={measured.handleHostPositioned}
            anchorOffsets={hostOffsetByRequest}
            sessionColors={sessionColorMap}
            sessionAlphas={sessionAlphaMap}
            onRequestHover={setHoveredRequestId}
            onMotion={measured.requestMotionSync}
          />
        </div>

        <div className="justify-self-center">
          <ConnectedGatewayHub
            summary={summary}
            gatewayPort={actualPort}
            activeSessionCount={normalizedSessions.length}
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
  const rawSessions = useInFlightSessionStore((st) => rawSessionsProp ?? st.activeSessions);
  const config = useModelRouteConfig();
  const [startedAt] = useState(() => new Map<string, number>());

  const normalizedSessions = useMemo(
    () => normalizeTopologySessionsWithCache(rawSessions, startedAt, config),
    [rawSessions, startedAt, config],
  );
  // 仅拓扑画布和端口移除完全退场的会话，滚动条仍使用完整快照。
  const stageSessions = useMemo(
    () => normalizedSessions.filter((session) => session.exitAlpha > 0),
    [normalizedSessions],
  );
  return { normalizedSessions, stageSessions };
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
  actualPort = resolveGatewayPort(summary?.proxy_port),
  operatingHost,
  refreshingHost,
  onToggleProxy = NOOP_TOGGLE_PROXY,
  onControlHost = NOOP_CONTROL_HOST,
  onRefreshHost = NOOP_REFRESH_HOST,
  onConfigurePath,
  onClearLocalApiKey,
  onViewAllLogs,
  className,
}) => {
  const { normalizedSessions, stageSessions } = useOverviewSessions(rawSessionsProp);
  const { s } = useTranslation();
  const reducedMotion = useReducedMotion();
  const containerRef = useRef<HTMLDivElement | null>(null);
  const motionSyncRef = useRef<((durationMs: number) => void) | null>(null);

  const handleLayoutMotion = useCallback((durationMs: number) => {
    motionSyncRef.current?.(durationMs);
  }, []);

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
          ? 'color-mix(in srgb, var(--md-sys-color-surface-container) 88%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-surface-container-high) 94%, transparent)',
        borderColor: isDark
          ? 'color-mix(in srgb, var(--md-sys-color-outline) 65%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 80%, transparent)',
      }}
    >
      <OverviewTopologyStage
        containerRef={containerRef}
        motionSyncRef={motionSyncRef}
        hosts={hosts}
        normalizedSessions={stageSessions}
        summary={summary}
        isDark={isDark}
        isPrivacy={isPrivacy}
        isTickerCollapsed={isTickerCollapsed}
        reducedMotion={reducedMotion}
        actualPort={actualPort}
        operatingHost={operatingHost}
        refreshingHost={refreshingHost}
        onToggleProxy={onToggleProxy}
        onControlHost={onControlHost}
        onRefreshHost={onRefreshHost}
        onConfigurePath={onConfigurePath}
        onClearLocalApiKey={onClearLocalApiKey}
        onCopyAddress={onCopyAddress}
      />

      <div className="relative z-20 shrink-0">
        {isTickerCollapsed && (
          <button
            type="button"
            onClick={handleToggleTickerCollapse}
            className="absolute bottom-full right-6 z-30 px-3 py-1 rounded-t-md text-xs font-medium flex items-center gap-1 shadow-sm transition-colors cursor-pointer bg-[var(--md-sys-color-surface-container-high)] text-[var(--studio-text-secondary)] hover:bg-[var(--md-sys-color-surface-container-highest)] border border-b-0 border-[var(--md-sys-color-outline-variant)]"
            title={s.topologyTickerExpand}
          >
            <span>{s.topologyTickerExpand}</span>
            <ChevronDown size={12} className="rotate-180" />
          </button>
        )}

        <ConnectedTopologyTickerBar
          activeSessions={normalizedSessions}
          propRecentLogs={recentLogs}
          summary={summary}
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
