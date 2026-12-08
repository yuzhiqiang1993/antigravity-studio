import React, { useEffect, useCallback, useMemo, useRef } from 'react';
import { useShallow } from 'zustand/react/shallow';
import { buildStreamRowFromActivityLog, buildStreamRowFromTickerDispatch } from '../../../components/activity/ActivityStreamRow';
import { ActivityClusterList } from '../../../components/activity/ActivityClusterList';
import { ActivityEmptyState, ActivityLoadErrorBanner } from './ActivitySummaryStrip';
import type { ActivityLog } from '../../../types';
import { useCopyFeedback } from '../../../hooks/useCopyFeedback';
import { useReducedMotion } from '../../../hooks/useReducedMotion';
import { useSmoothListMotion } from '../../../hooks/useSmoothListMotion';
import { useActivitySessionMaps } from '../../../hooks/useActivitySessionMaps';
import { useTranslation } from '../../../i18n';
import { useConfigStore } from '../../../stores/useConfigStore';
import { useModelStore } from '../../../stores/useModelStore';
import { useInFlightSessionStore } from '../../../stores/useInFlightSessionStore';
import { useActivityViewStore } from '../../../stores/useActivityViewStore';
import { copySessionIdToClipboard } from '../../../utils/sessionCopy';
import { type ActivityLogsQuery } from '../hooks/useActivityLogsQuery';
import { type ActivityListMode, type ActivityListDensity } from '../../../domain/activity/activityCluster';
import { buildActivityStreamLabels } from '../../../domain/activity/activitySummary';
import { buildTickerAttributions } from '../../../domain/topology/tickerAttribution';
import { normalizeTopologySessionsWithCache } from '../../../domain/topology/types';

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
  const modelConfig = useConfigStore(
    useShallow((state) =>
      state.config
        ? {
            model_route_variants: state.config.model_route_variants,
            provider_model_bindings: state.config.provider_model_bindings,
          }
        : null
    )
  );
  const officialCatalog = useModelStore((state) => state.officialCatalog);
  const { sessionTitleMap, sessionWorkspaceMap } = useActivitySessionMaps(logs);
  const streamLabels = useMemo(() => buildActivityStreamLabels(s), [s]);
  const hasPendingLog = useMemo(() => logs.some(isPendingActivityLog), [logs]);
  const liveActiveSessions = useInFlightSessionStore((st) => (hasPendingLog ? st.activeSessions : null));
  const startedAtCache = useRef(new Map<string, number>());
  const pendingDispatchById = useMemo(() => {
    const sessions = normalizeTopologySessionsWithCache(
      liveActiveSessions?.filter((session) => !session.is_retiring), startedAtCache.current, modelConfig,
    );
    const dispatches = buildTickerAttributions(sessions, [], language, isPrivacyMode, modelConfig);
    return new Map(dispatches.filter((dispatch) => dispatch.isPending).map((dispatch) => [dispatch.id, dispatch]));
  }, [liveActiveSessions, modelConfig, language, isPrivacyMode]);

  const streamItems = useMemo(() => {
    const includeDate = timeRange !== 'today';
    const options = { en, includeDate, isPrivacyMode, modelConfig, officialCatalog, sessionTitleMap,
      sessionWorkspaceMap, labels: streamLabels };
    return logs.map((log) => {
      const dispatch = isPendingActivityLog(log) ? pendingDispatchById.get(log.id) : undefined;
      const item = dispatch
        ? buildStreamRowFromTickerDispatch({ ...options, dispatch, rawLog: log })
        : buildStreamRowFromActivityLog({ ...options, log });
      return { log, item };
    });
  }, [
    logs,
    en,
    timeRange,
    isPrivacyMode,
    modelConfig,
    officialCatalog,
    sessionTitleMap,
    sessionWorkspaceMap,
    streamLabels,
    pendingDispatchById,
  ]);
  const logByIdMap = useMemo(() => {
    const map = new Map<string, ActivityLog>();
    for (const { log } of streamItems) {
      map.set(String(log.id), log);
    }
    return map;
  }, [streamItems]);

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

function useSessionCopy(en: boolean) {
  const { copiedKey: copiedId, markCopied } = useCopyFeedback<string>(1500);
  const handleCopy = useCallback(
    (sessionId: string, e: React.MouseEvent) => {
      e.stopPropagation();
      void copySessionIdToClipboard(sessionId, { en }).then((ok) => {
        if (ok) markCopied(sessionId);
      });
    },
    [en, markCopied]
  );
  return { copiedId, handleCopy };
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
  const { copiedId, handleCopy } = useSessionCopy(en);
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
              copiedSessionId={copiedId}
              labels={streamLabels}
              onSelectEntry={handleSelectLogByKey}
              onCopySessionId={handleCopy}
            />
          </div>
        </div>
      </div>
    </>
  );
}
