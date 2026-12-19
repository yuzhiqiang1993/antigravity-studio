import { useEffect, useCallback, useMemo, useRef } from 'react';
import { useShallow } from 'zustand/react/shallow';
import { buildStreamRowFromActivityLog, buildStreamRowFromTickerDispatch } from '../../../components/activity/ActivityStreamRow';
import { ActivityClusterList } from '../../../components/activity/ActivityClusterList';
import { ActivityEmptyState, ActivityLoadErrorBanner } from './ActivitySummaryStrip';
import type { ActivityLog } from '../../../types';
import { useReducedMotion } from '../../../hooks/useReducedMotion';
import { useSmoothListMotion } from '../../../hooks/useSmoothListMotion';
import { useActivitySessionMaps } from '../../../hooks/useActivitySessionMaps';
import { useTranslation } from '../../../i18n';
import { useModelContextSources } from '../../../hooks/useModelContextSources';
import { useInFlightSessionStore } from '../../../stores/useInFlightSessionStore';
import { useActivityViewStore } from '../../../stores/useActivityViewStore';
import { type ActivityLogsQuery } from '../hooks/useActivityLogsQuery';
import { type ActivityListMode, type ActivityListDensity } from '../../../domain/activity/activityCluster';
import { buildActivityStreamLabels } from '../../../domain/activity/activitySummary';
import { buildTickerAttributions } from '../../../domain/topology/tickerAttribution';
import { normalizeTopologySessionsWithCache, topologyRequestId } from '../../../domain/topology/types';

interface ResultsProps {
  data: ActivityLogsQuery;
  selectedLogId: string | null;
  setSelectedLog: (log: ActivityLog) => void;
  hasActiveQuery: boolean;
  autoScroll: boolean;
  isPrivacyMode: boolean;
}

function isPendingActivityLog(log: ActivityLog): boolean {
  return (log.status_code || 0) === 0 && !log.error_source?.trim() && !log.error_message?.trim();
}

function useStreamEntries({ data: { logs, timeRange }, selectedLogId, setSelectedLog, isPrivacyMode }: ResultsProps) {
  const { s, language } = useTranslation();
  const en = language === 'en-US';
  const { modelConfig, officialCatalog } = useModelContextSources();
  const { sessionTitleMap, sessionWorkspaceMap } = useActivitySessionMaps(logs);
  const streamLabels = useMemo(() => buildActivityStreamLabels(s), [s]);
  const pendingIds = useMemo(() => new Set(logs.filter(isPendingActivityLog).map((log) => log.id)), [logs]);
  const liveActiveSessions = useInFlightSessionStore(useShallow((state) =>
    pendingIds.size === 0 ? null : state.activeSessions.filter(
      (track) => !track.is_retiring && pendingIds.has(topologyRequestId(track)),
    ),
  ));
  const startedAtCache = useRef(new Map<string, number>());
  const pendingDispatchById = useMemo(() => {
    const sessions = normalizeTopologySessionsWithCache(
      liveActiveSessions, startedAtCache.current, modelConfig,
    );
    const dispatches = buildTickerAttributions(sessions, [], language, isPrivacyMode, modelConfig);
    return new Map(dispatches.filter((dispatch) => dispatch.isPending).map((dispatch) => [dispatch.id, dispatch]));
  }, [liveActiveSessions, modelConfig, language, isPrivacyMode]);

  const rowOptions = useMemo(
    () => ({
      en,
      includeDate: timeRange !== 'today',
      isPrivacyMode,
      modelConfig,
      officialCatalog,
      sessionTitleMap,
      sessionWorkspaceMap,
      labels: streamLabels,
    }),
    [en, timeRange, isPrivacyMode, modelConfig, officialCatalog, sessionTitleMap, sessionWorkspaceMap, streamLabels],
  );

  // 已完成历史行与在途覆盖层分离：在途会话每秒心跳只重建 pending 行，不击穿历史行的 React.memo。
  const baseStreamItems = useMemo(
    () => logs.map((log) => ({ log, item: buildStreamRowFromActivityLog({ ...rowOptions, log }) })),
    [logs, rowOptions],
  );

  const streamItems = useMemo(() => {
    if (pendingDispatchById.size === 0) return baseStreamItems;
    let changed = false;
    const next = baseStreamItems.map((entry) => {
      if (!isPendingActivityLog(entry.log)) return entry;
      const dispatch = pendingDispatchById.get(entry.log.id);
      if (!dispatch) return entry;
      changed = true;
      return {
        log: entry.log,
        item: buildStreamRowFromTickerDispatch({ ...rowOptions, dispatch, rawLog: entry.log }),
      };
    });
    return changed ? next : baseStreamItems;
  }, [baseStreamItems, pendingDispatchById, rowOptions]);
  const logByIdMap = useMemo(() => {
    const map = new Map<string, ActivityLog>();
    for (const log of logs) {
      map.set(String(log.id), log);
    }
    return map;
  }, [logs]);

  const handleSelectLogByKey = useCallback(
    (key: string) => {
      const target = logByIdMap.get(key);
      if (target) setSelectedLog(target);
    },
    [logByIdMap, setSelectedLog]
  );

  const clusterEntries = useMemo(
    () =>
      streamItems.map(({ log, item }) => ({
        key: String(log.id),
        item,
        isSelected: selectedLogId === log.id,
      })),
    [streamItems, selectedLogId]
  );
  return { streamLabels, clusterEntries, handleSelectLogByKey };
}

function useLogListScroll(data: ActivityLogsQuery, autoScroll: boolean, listMode: ActivityListMode, density: ActivityListDensity) {
  const {
    logs,
    currentPage,
    pageSize,
    timeRange,
    customRange,
    debouncedSearch,
    filter,
    isLoading,
    followsNow,
  } = data;
  const scrollContainerRef = useRef<HTMLDivElement>(null);
  const listTopRef = useRef<HTMLDivElement>(null);
  const listContainerRef = useRef<HTMLDivElement>(null);
  const reducedMotion = useReducedMotion();

  const logItemKeys = useMemo(() => logs.map((item) => String(item.id)), [logs]);
  const listViewKey = useMemo(
    () =>
      `${currentPage}:${pageSize}:${timeRange}:${customRange?.start_date ?? ''}:${customRange?.end_date ?? ''}:${debouncedSearch}:${JSON.stringify(filter)}:${listMode}:${density}`,
    [currentPage, pageSize, timeRange, customRange, debouncedSearch, filter, listMode, density],
  );
  useSmoothListMotion({
    containerRef: listContainerRef,
    itemKeys: logItemKeys,
    viewKey: listViewKey,
    isLoading,
    reducedMotion,
  });

  useEffect(() => {
    listTopRef.current?.scrollIntoView({ block: 'start' });
  }, [currentPage, pageSize, timeRange, customRange]);

  useEffect(() => {
    if (
      autoScroll &&
      followsNow &&
      currentPage === 1 &&
      logs.length > 0 &&
      scrollContainerRef.current &&
      scrollContainerRef.current.scrollTop > 4
    ) {
      listTopRef.current?.scrollIntoView({ behavior: reducedMotion ? 'auto' : 'smooth' });
    }
  }, [logs[0]?.id, autoScroll, followsNow, currentPage, reducedMotion]);
  return { listTopRef, listContainerRef, scrollContainerRef };
}

export function ActivityResults(props: ResultsProps) {
  const { data, autoScroll, hasActiveQuery } = props;
  const { logs, isLoading, loadError, showSlowLoadingBar, timeRange, searchTerm, fetchLogs } = data;
  const { s, language } = useTranslation();
  const en = language === 'en-US';
  const density = useActivityViewStore((st) => st.density);
  const listMode = useActivityViewStore((st) => st.activityListMode);
  const { streamLabels, clusterEntries, handleSelectLogByKey } = useStreamEntries(props);
  const { listTopRef, listContainerRef, scrollContainerRef } = useLogListScroll(data, autoScroll, listMode, density);
  return (
    <>
      {loadError && <ActivityLoadErrorBanner s={s} onRetry={() => void fetchLogs()} />}

      <div className="relative flex-1 min-h-0 flex flex-col">
        {showSlowLoadingBar && (
          <div
            aria-hidden="true"
            className="pointer-events-none absolute inset-x-0 top-0 z-10 h-[2px] overflow-hidden rounded-full bg-[color-mix(in_srgb,var(--md-sys-color-primary)_14%,transparent)]"
          >
            <div className="h-full w-1/3 rounded-full bg-[var(--md-sys-color-primary)]/80 studio-progress-indeterminate" />
          </div>
        )}
        <div ref={scrollContainerRef} className="flex-1 min-h-0 overflow-y-auto pr-1" aria-busy={isLoading}>
          <div ref={listTopRef} />
          <div ref={listContainerRef} className="@container flex flex-col pb-4">
            {logs.length === 0 && !loadError && (
              <ActivityEmptyState
                isLoading={isLoading}
                hasActiveQuery={hasActiveQuery}
                timeRange={timeRange}
                s={s}
              />
            )}
            <ActivityClusterList
              entries={clusterEntries}
              en={en}
              mode={listMode}
              density={density}
              searchTerm={searchTerm}
              labels={streamLabels}
              onSelectEntry={handleSelectLogByKey}
            />
          </div>
        </div>
      </div>
    </>
  );
}
