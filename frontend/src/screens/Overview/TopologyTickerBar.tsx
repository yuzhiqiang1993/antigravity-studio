import React, { useState, useMemo, useRef, useCallback, useEffect } from 'react';
import type { ActivityLog } from '../../types';
import { ActivityDetailDialog } from '../../components/activity/ActivityDetailDialog';
import { isPhaseInFlight, type TopologySession } from '../../domain/topology/types';
import { useTickerQueue } from './useTickerQueue';
import { buildTickerAttributions } from '../../domain/topology/tickerAttribution';
import { useTranslation } from '../../i18n';
import { useModelStore } from '../../stores/useModelStore';
import { usePrivacyStore } from '../../stores/usePrivacyStore';
import { useActivityViewStore } from '../../stores/useActivityViewStore';
import { useActivityLogPayload } from '../../hooks/useActivityLogPayload';
import { useActivitySessionMaps } from '../../hooks/useActivitySessionMaps';
import { copySessionIdToClipboard } from '../../utils/sessionCopy';
import type { ActivityStreamLabels } from '../../components/activity/ActivityStreamRow';
import {
  TopologyLiveTickerStrip,
  TOPOLOGY_TICKER_HEIGHT,
} from './components/TopologyLiveTickerStrip';
import { TopologyRecentDispatchesPanel } from './components/TopologyRecentDispatchesPanel';

export { TOPOLOGY_TICKER_HEIGHT };

export interface TopologyTickerBarProps {
  activeSessions?: TopologySession[];
  recentLogs: ActivityLog[];
  proxyPort?: number;
  isGatewayRunning?: boolean;
  isDark?: boolean;
  isPrivacy?: boolean;
  isCollapsed?: boolean;
  onCollapseClick?: () => void;
  onViewAllLogs?: () => void;
  onLayoutMotion?: (durationMs: number) => void;
}

function useTickerLogInspection(recentLogs: ActivityLog[], developerMode: boolean) {
  const [inspectingLog, setInspectingLog] = useState<ActivityLog | null>(null);
  const { payload: inspectingPayload, loadingPayload } = useActivityLogPayload(
    inspectingLog?.has_payload ? inspectingLog.id : null,
    developerMode,
  );
  const logMap = useMemo(() => {
    const map = new Map<string, ActivityLog>();
    for (const log of recentLogs) {
      if (log?.id) map.set(log.id, log);
    }
    return map;
  }, [recentLogs]);

  const handleInspectLog = useCallback((logId: string) => {
    const log = logMap.get(logId);
    if (log) setInspectingLog(log);
  }, [logMap]);

  const handleCloseInspect = useCallback(() => {
    setInspectingLog(null);
  }, []);
  return { inspectingLog, inspectingPayload, loadingPayload, logMap, handleInspectLog, handleCloseInspect };
}

function useTickerSessionCopy(en: boolean) {
  const [copiedSessionId, setCopiedSessionId] = useState<string | null>(null);
  const copiedSessionTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    return () => {
      if (copiedSessionTimerRef.current !== null) {
        clearTimeout(copiedSessionTimerRef.current);
        copiedSessionTimerRef.current = null;
      }
    };
  }, []);

  const handleCopySessionId = useCallback((sessionId: string, e: React.MouseEvent) => {
    e.stopPropagation();
    void copySessionIdToClipboard(sessionId, { en }).then((ok) => {
      if (!ok) return;
      setCopiedSessionId(sessionId);
      if (copiedSessionTimerRef.current !== null) {
        clearTimeout(copiedSessionTimerRef.current);
      }
      copiedSessionTimerRef.current = setTimeout(() => {
        copiedSessionTimerRef.current = null;
        setCopiedSessionId((cur) => (cur === sessionId ? null : cur));
      }, 1500);
    });
  }, [en]);
  return { copiedSessionId, handleCopySessionId };
}

function useDispatchQueue(activeSessions: TopologySession[], recentLogs: ActivityLog[], language: string, isPrivacy: boolean, logMap: Map<string, ActivityLog>) {
  const liveIds = useMemo(
    () =>
      new Set(
        activeSessions
          .filter((session) => isPhaseInFlight(session.phase) && session.exitAlpha > 0)
          .map((session) => session.requestId),
      ),
    [activeSessions],
  );
  const candidates = useMemo(
    () => buildTickerAttributions(activeSessions, recentLogs, language, isPrivacy),
    [activeSessions, recentLogs, language, isPrivacy],
  );
  const { currentItem, queuedCount } = useTickerQueue(candidates, liveIds, false);

  const allDispatches = useMemo(() => {
    const filtered = [...candidates].reverse().filter((d) => {
      if (logMap.get(d.id)?.compression_state === 'agent_monitoring') return false;
      if (d.actionKind === 'agent_monitoring' || d.actionKind === 'agent_review') return false;
      return true;
    });
    return filtered.slice(0, 20);
  }, [candidates, logMap]);
  return { allDispatches, currentItem, queuedCount };
}

const TopologyTickerBarComponent: React.FC<TopologyTickerBarProps> = ({
  activeSessions = [],
  recentLogs = [],
  isGatewayRunning,
  isDark = false,
  isPrivacy = false,
  isCollapsed = false,
  onCollapseClick,
  onViewAllLogs,
  onLayoutMotion,
}) => {
  const { s, language } = useTranslation();
  const en = language === 'en-US';
  const config = useModelStore((state) => state.config);
  const officialCatalog = useModelStore((state) => state.officialCatalog);
  const isGlobalPrivacy = usePrivacyStore((state) => state.isPrivacyMode);
  const effectivePrivacy = Boolean(isPrivacy ?? isGlobalPrivacy);
  const density = useActivityViewStore((st) => st.density);
  const setDensity = useActivityViewStore((st) => st.setDensity);
  const listMode = useActivityViewStore((st) => st.overviewListMode);
  const setListMode = useActivityViewStore((st) => st.setOverviewListMode);

  const { inspectingLog, inspectingPayload, loadingPayload, logMap, handleInspectLog, handleCloseInspect } = useTickerLogInspection(
    recentLogs,
    Boolean(config?.developer_mode),
  );
  const { copiedSessionId, handleCopySessionId } = useTickerSessionCopy(en);
  const { allDispatches, currentItem, queuedCount } = useDispatchQueue(activeSessions, recentLogs, language, isPrivacy, logMap);
  const { sessionTitleMap, sessionWorkspaceMap } = useActivitySessionMaps(
    recentLogs,
    activeSessions,
  );

  const streamLabels = useMemo<ActivityStreamLabels>(() => ({
    pending: en ? 'Pending' : '进行中',
    thirdPartyService: s.topologyTickerThirdPartyService,
    subagent: s.dispatchTableSubagentBadge,
    subagentTitle: en ? 'Subagent session' : '子代理会话',
    colTime: s.activityColTime,
    colAction: s.activityColAction,
    colSession: s.activityColSession,
    colModel: s.activityColModel,
    colAccount: s.activityColAccount,
    colTtft: s.activityColTtft,
    colDuration: s.activityColDuration,
    colRate: s.activityColRate,
    colContext: s.activityColContext,
  }), [en, s]);

  return (
    <div className="w-full shrink-0">
      <TopologyLiveTickerStrip
        currentItem={currentItem}
        queuedCount={queuedCount}
        isGatewayRunning={isGatewayRunning}
        isDark={isDark}
        isPrivacy={isPrivacy}
        effectivePrivacy={effectivePrivacy}
        isCollapsed={isCollapsed}
        language={language}
        en={en}
        config={config}
        officialCatalog={officialCatalog}
        s={s}
        onCollapseClick={onCollapseClick}
        onLayoutMotion={onLayoutMotion}
      />

      <TopologyRecentDispatchesPanel
        allDispatches={allDispatches}
        logMap={logMap}
        sessionTitleMap={sessionTitleMap}
        sessionWorkspaceMap={sessionWorkspaceMap}
        streamLabels={streamLabels}
        density={density}
        onDensityChange={setDensity}
        listMode={listMode}
        onListModeChange={setListMode}
        en={en}
        effectivePrivacy={effectivePrivacy}
        config={config}
        officialCatalog={officialCatalog}
        copiedSessionId={copiedSessionId}
        s={s}
        onCopySessionId={handleCopySessionId}
        onInspectLog={handleInspectLog}
        onViewAllLogs={onViewAllLogs}
        onLayoutMotion={onLayoutMotion}
      />

      {inspectingLog && (
        <ActivityDetailDialog
          log={inspectingLog}
          payload={inspectingPayload}
          loadingPayload={loadingPayload}
          isPrivacyMode={effectivePrivacy}
          onClose={handleCloseInspect}
        />
      )}
    </div>
  );
};

export const TopologyTickerBar = React.memo(TopologyTickerBarComponent);
