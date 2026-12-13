import React, { useState, useMemo, useCallback } from 'react';
import { RECENT_LOG_LIMIT } from '../../../domain/activity/recentLogs';
import type { ModelDisplayNameConfig } from '../../../domain/model/modelDisplayName';
import type { ActivityLog } from '../../../types';
import { ActivityDetailDialog } from '../../../components/activity/ActivityDetailDialog';
import { isPhaseInFlight, type TopologySession } from '../../../domain/topology/types';
import { useTickerQueue } from '../hooks/useTickerQueue';
import { buildTickerAttributions } from '../../../domain/topology/tickerAttribution';
import { useTranslation } from '../../../i18n';
import { useConfigStore } from '../../../stores/useConfigStore';
import { useModelContextSources } from '../../../hooks/useModelContextSources';
import { useActivityViewStore } from '../../../stores/useActivityViewStore';
import { useActivityLogPayload } from '../../../hooks/useActivityLogPayload';
import { buildActivityStreamLabels } from '../../../domain/activity/activitySummary';
import { useActivitySessionMaps } from '../../../hooks/useActivitySessionMaps';
import {
  TopologyLiveTickerStrip,
  TOPOLOGY_TICKER_HEIGHT,
} from './TopologyLiveTickerStrip';
import { TopologyRecentDispatchesPanel } from './TopologyRecentDispatchesPanel';

export { TOPOLOGY_TICKER_HEIGHT };

export interface TopologyTickerBarProps {
  activeSessions?: TopologySession[];
  recentLogs: ActivityLog[];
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

function useDispatchQueue(
  activeSessions: TopologySession[],
  recentLogs: ActivityLog[],
  language: string,
  isPrivacy: boolean,
  logMap: Map<string, ActivityLog>,
  isCollapsed: boolean,
  isHovered: boolean,
  config: ModelDisplayNameConfig | null,
) {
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
    () => buildTickerAttributions(activeSessions, recentLogs, language, isPrivacy, config),
    [activeSessions, recentLogs, language, isPrivacy, config],
  );
  const { currentItem, queuedCount } = useTickerQueue(candidates, liveIds, isCollapsed, {
    pauseAdvance: isHovered,
  });

  const allDispatches = useMemo(() => {
    // 实时调度条保留完整队列，表格按时间倒序跳过监控与复核请求后再截断。
    const recent: typeof candidates = [];
    for (let i = candidates.length - 1; i >= 0 && recent.length < RECENT_LOG_LIMIT; i--) {
      const item = candidates[i];
      if (logMap.get(item.id)?.compression_state === 'agent_monitoring') continue;
      if (item.actionKind === 'agent_monitoring' || item.actionKind === 'agent_review') continue;
      recent.push(item);
    }
    return recent;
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
  const developerMode = useConfigStore((state) => Boolean(state.config?.developer_mode));
  const { modelConfig: config, officialCatalog } = useModelContextSources();
  const density = useActivityViewStore((st) => st.density);
  const setDensity = useActivityViewStore((st) => st.setDensity);
  const listMode = useActivityViewStore((st) => st.overviewListMode);
  const setListMode = useActivityViewStore((st) => st.setOverviewListMode);

  const [isTickerHovered, setIsTickerHovered] = useState(false);

  const { inspectingLog, inspectingPayload, loadingPayload, logMap, handleInspectLog, handleCloseInspect } = useTickerLogInspection(
    recentLogs,
    developerMode,
  );
  const { allDispatches, currentItem, queuedCount } = useDispatchQueue(
    activeSessions,
    recentLogs,
    language,
    isPrivacy,
    logMap,
    isCollapsed,
    isTickerHovered,
    config,
  );
  const { sessionTitleMap, sessionWorkspaceMap } = useActivitySessionMaps(
    recentLogs,
    activeSessions,
  );

  const streamLabels = useMemo(() => buildActivityStreamLabels(s), [s]);

  return (
    <div className="w-full shrink-0">
      <TopologyLiveTickerStrip
        currentItem={currentItem}
        queuedCount={queuedCount}
        isGatewayRunning={isGatewayRunning}
        isDark={isDark}
        isPrivacy={isPrivacy}
        isCollapsed={isCollapsed}
        isHovered={isTickerHovered}
        onHoverChange={setIsTickerHovered}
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
        effectivePrivacy={isPrivacy}
        config={config}
        officialCatalog={officialCatalog}
        s={s}
        onInspectLog={handleInspectLog}
        onViewAllLogs={onViewAllLogs}
        onLayoutMotion={onLayoutMotion}
      />

      {inspectingLog && (
        <ActivityDetailDialog
          log={inspectingLog}
          payload={inspectingPayload}
          loadingPayload={loadingPayload}
          isPrivacyMode={isPrivacy}
          onClose={handleCloseInspect}
        />
      )}
    </div>
  );
};

export const TopologyTickerBar = React.memo(TopologyTickerBarComponent);
