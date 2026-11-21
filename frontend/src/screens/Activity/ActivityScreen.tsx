import React, { useState, useEffect, useCallback, useMemo, useRef } from 'react';
import { StudioApi } from '../../ipc/bindings';
import { buildStreamRowFromActivityLog } from '../../components/activity/ActivityStreamRow';
import { ActivityClusterList } from '../../components/activity/ActivityClusterList';
import {
  ActivityActiveFilterChips,
  ActivityEmptyState,
  ActivityLoadErrorBanner,
  ActivityPaginationBar,
  ActivitySummaryStrip,
  ActivityTopHeader,
  buildActiveSessionMap,
  buildActivityStreamLabels,
  createDefaultActivityStats,
  type ActivityStatsSnapshot,
} from './ActivitySummaryStrip';
import { StudioDateRangePicker } from '../../components/StudioDateRangePicker';
import type { CustomDateRange } from '../../types/ipc';
import { ActivityFilterDialog, EMPTY_FILTER, isFilterActive } from './ActivityFilterDialog';
import { ActivityDetailDialog } from '../../components/activity/ActivityDetailDialog';
import { ModelLatencyStatsDialog } from '../../components/modelLatency/ModelLatencyStatsDialog';
import type { ActivityLog } from '../../types';
import { useReducedMotion } from '../../hooks/useReducedMotion';
import { useSmoothListMotion } from '../../hooks/useSmoothListMotion';
import { useActivityLogPayload } from '../../hooks/useActivityLogPayload';
import { useActivitySessionMaps } from '../../hooks/useActivitySessionMaps';
import { useTranslation } from '../../i18n';
import { notify } from '../../stores/useNotificationStore';
import { usePrivacyStore } from '../../stores/usePrivacyStore';
import { useModelStore } from '../../stores/useModelStore';
import { useInFlightSessionStore } from '../../stores/useInFlightSessionStore';
import { useActivityViewStore } from '../../stores/useActivityViewStore';
import { copySessionIdToClipboard } from '../../utils/sessionCopy';
import { useActivityLogsQuery } from './useActivityLogsQuery';

interface ActivityScreenProps {
  onRefresh: () => void;
  onOpenNetworkSettings?: () => void;
}

export const ActivityScreen: React.FC<ActivityScreenProps> = ({ onOpenNetworkSettings }) => {
  const { t, s, language } = useTranslation();
  const en = language === 'en-US';
  const [showDatePicker, setShowDatePicker] = useState(false);
  const [retentionDays, setRetentionDays] = useState<number | null>(null);
  const [autoScroll, setAutoScroll] = useState(true);
  const density = useActivityViewStore((st) => st.density);
  const setDensity = useActivityViewStore((st) => st.setDensity);
  const listMode = useActivityViewStore((st) => st.activityListMode);
  const setListMode = useActivityViewStore((st) => st.setActivityListMode);
  const [selectedLog, setSelectedLog] = useState<ActivityLog | null>(null);
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const copiedTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const [showFilterDialog, setShowFilterDialog] = useState(false);
  const [showLatencyStats, setShowLatencyStats] = useState(false);
  const [collectNonChatLogs, setCollectNonChatLogs] = useState(false);

  useEffect(() => {
    return () => {
      if (copiedTimerRef.current !== null) {
        clearTimeout(copiedTimerRef.current);
        copiedTimerRef.current = null;
      }
    };
  }, []);

  const isPrivacyMode = usePrivacyStore((state) => state.isPrivacyMode);
  const togglePrivacyMode = usePrivacyStore((state) => state.togglePrivacyMode);
  const modelConfig = useModelStore((state) => state.config);
  const officialCatalog = useModelStore((state) => state.officialCatalog);

  const {
    pageData,
    logs,
    timeRange,
    customRange,
    isLoading,
    loadError,
    currentPage,
    setCurrentPage,
    pageSize,
    setPageSize,
    searchTerm,
    setSearchTerm,
    debouncedSearch,
    filter,
    setFilter,
    query,
    followsNow,
    showSlowLoadingBar,
    fetchLogs,
    changeTimeRange: rawChangeTimeRange,
    resetAfterClear,
  } = useActivityLogsQuery();

  const changeTimeRange = useCallback(
    (next: string, custom: CustomDateRange | null = null) => {
      rawChangeTimeRange(next, custom, () => setSelectedLog(null));
    },
    [rawChangeTimeRange],
  );

  const selectedLogId = selectedLog?.id ?? null;
  const developerMode = Boolean(modelConfig?.developer_mode);
  const { payload: selectedPayload, loadingPayload } = useActivityLogPayload(
    selectedLogId,
    developerMode,
  );
  const { sessionTitleMap, sessionWorkspaceMap } = useActivitySessionMaps(logs);

  const handleCopy = (sessionId: string, e: React.MouseEvent) => {
    e.stopPropagation();
    void copySessionIdToClipboard(sessionId, { en: language === 'en-US' }).then((ok) => {
      if (!ok) return;
      setCopiedId(sessionId);
      if (copiedTimerRef.current !== null) {
        clearTimeout(copiedTimerRef.current);
      }
      copiedTimerRef.current = setTimeout(() => {
        copiedTimerRef.current = null;
        setCopiedId((cur) => (cur === sessionId ? null : cur));
      }, 1500);
    });
  };

  const handleClearLogs = () => {
    notify.confirm({
      title: t('activityClearConfirmTitle' as never) || '清空日志记录',
      message: t('activityClearAllConfirmMessage'),
      confirmLabel: t('commonClear' as never) || '确认清空',
      isDestructive: true,
      onConfirm: async () => {
        try {
          await StudioApi.clearLogs();
          notify.success(t('activityClearSuccess' as never) || '调用日志已清空');
          setSelectedLog(null);
          resetAfterClear();
        } catch (err: any) {
          notify.error(err?.message || '清空日志失败');
        }
      },
    });
  };

  const streamLabels = useMemo(() => buildActivityStreamLabels(s), [s]);
  const hasPendingLog = useMemo(
    () => logs.some((log) => (log.status_code || 0) === 0 && !log.error_source && !log.error_message),
    [logs]
  );
  const liveActiveSessions = useInFlightSessionStore((st) => (hasPendingLog ? st.activeSessions : null));
  const activeSessionByReqId = useMemo(
    () => buildActiveSessionMap(hasPendingLog, liveActiveSessions),
    [hasPendingLog, liveActiveSessions]
  );

  const streamItems = useMemo(() => {
    const includeDate = timeRange !== 'today';
    return logs.map((log) => ({
      log,
      item: buildStreamRowFromActivityLog({
        log,
        en,
        includeDate,
        isPrivacyMode,
        modelConfig,
        officialCatalog,
        sessionTitleMap,
        sessionWorkspaceMap,
        labels: streamLabels,
        activeSession: activeSessionByReqId?.get(log.id) ?? null,
      }),
    }));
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
    activeSessionByReqId,
  ]);

  const total = pageData?.total || 0;
  const totalPages = pageData?.total_pages || 1;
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
    if (!selectedLog) return;
    const fresh = logs.find((item) => item.id === selectedLog.id);
    if (fresh && fresh !== selectedLog) setSelectedLog(fresh);
  }, [logs, selectedLog]);

  useEffect(() => {
    const cfg = modelConfig as any;
    if (!cfg) return;
    if (typeof cfg.activity_auto_scroll === 'boolean') {
      setAutoScroll(cfg.activity_auto_scroll);
    }
    setCollectNonChatLogs(cfg.collect_non_chat_logs === true);
    setRetentionDays(cfg.activity_retention_days > 0 ? Math.min(cfg.activity_retention_days, 30) : 30);
  }, [modelConfig]);

  const handleToggleAutoScroll = useCallback((next: boolean) => {
    setAutoScroll(next);
    void StudioApi.setActivityAutoScroll(next);
  }, []);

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

  const stats: ActivityStatsSnapshot = (pageData as any)?.statistics || createDefaultActivityStats(total);
  const hasActiveQuery = isFilterActive(filter) || searchTerm.trim().length > 0;
  const retentionLabel =
    retentionDays == null ? s.activityRetainedLogsOnly : t('activityRetentionDays', { days: retentionDays });
  const isAllLogsConfirmedEmpty =
    timeRange === 'all' && !hasActiveQuery && Boolean(pageData) && stats.total_count === 0;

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
    [logByIdMap]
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

  return (
    <div className="flex h-full w-full flex-col gap-3 overflow-hidden px-4 sm:px-5 pt-4 pb-2 select-none">
      <ActivityTopHeader
        hasPageData={Boolean(pageData)}
        totalCount={stats.total_count}
        isLoading={isLoading}
        loadError={loadError}
        retentionLabel={retentionLabel}
        isAllLogsConfirmedEmpty={isAllLogsConfirmedEmpty}
        isPrivacyMode={isPrivacyMode}
        s={s}
        onClearLogs={handleClearLogs}
        onTogglePrivacyMode={togglePrivacyMode}
      />

      <ActivitySummaryStrip
        stats={stats}
        timeRange={timeRange}
        customRange={customRange}
        searchTerm={searchTerm}
        filter={filter}
        autoScroll={autoScroll}
        followsNow={followsNow}
        currentPage={currentPage}
        density={density}
        listMode={listMode}
        s={s}
        onTimeRangeChange={(next) => (next === 'custom' ? setShowDatePicker(true) : changeTimeRange(next))}
        onSearchTermChange={setSearchTerm}
        onOpenFilterDialog={() => setShowFilterDialog(true)}
        onToggleAutoScroll={() => {
          if (followsNow && currentPage > 1) {
            setCurrentPage(1);
            if (!autoScroll) handleToggleAutoScroll(true);
            return;
          }
          handleToggleAutoScroll(!autoScroll);
        }}
        onOpenLatencyStats={() => setShowLatencyStats(true)}
        setFilter={(next) => {
          setFilter(next);
          setCurrentPage(1);
        }}
        onDensityChange={setDensity}
        onListModeChange={setListMode}
      />

      {hasActiveQuery && (
        <ActivityActiveFilterChips
          searchTerm={searchTerm}
          filter={filter}
          total={total}
          language={language}
          s={s}
          onClearSearch={() => setSearchTerm('')}
          setFilter={setFilter}
          onResetAll={() => {
            setFilter(EMPTY_FILTER);
            setSearchTerm('');
            changeTimeRange('today');
            setCurrentPage(1);
          }}
        />
      )}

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

      <ActivityPaginationBar
        total={total}
        currentPage={currentPage}
        totalPages={totalPages}
        pageSize={pageSize}
        followsNow={followsNow}
        s={s}
        onPageChange={setCurrentPage}
        onPageSizeChange={(sz) => {
          setPageSize(sz);
          setCurrentPage(1);
        }}
      />

      <StudioDateRangePicker
        open={showDatePicker}
        initial={customRange}
        onSelectPreset={(next) => {
          changeTimeRange(next);
          setShowDatePicker(false);
        }}
        onConfirm={(range) => {
          changeTimeRange('custom', range);
          setShowDatePicker(false);
        }}
        onDismiss={() => setShowDatePicker(false)}
      />

      <ActivityFilterDialog
        open={showFilterDialog}
        filter={filter}
        query={query}
        totalCount={pageData?.statistics?.total_count ?? pageData?.total ?? 0}
        matchingCount={pageData?.total ?? 0}
        showEndpointsFilter={collectNonChatLogs}
        onChange={(next) => {
          setFilter(next);
          setCurrentPage(1);
          setShowFilterDialog(false);
        }}
        onResetAll={() => {
          setFilter(EMPTY_FILTER);
          setCurrentPage(1);
          setShowFilterDialog(false);
        }}
        onDismiss={() => setShowFilterDialog(false)}
      />

      {showLatencyStats && (
        <ModelLatencyStatsDialog query={query} onDismiss={() => setShowLatencyStats(false)} />
      )}

      {selectedLog && (
        <ActivityDetailDialog
          log={selectedLog}
          payload={selectedPayload}
          loadingPayload={loadingPayload}
          isPrivacyMode={isPrivacyMode}
          onOpenNetworkSettings={onOpenNetworkSettings}
          onClose={() => setSelectedLog(null)}
        />
      )}
    </div>
  );
};
