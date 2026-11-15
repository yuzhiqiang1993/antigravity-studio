import React, { useState, useEffect, useCallback, useMemo, useRef } from 'react';
import { StudioApi } from '../../ipc/bindings';
import { StudioEvents } from '../../ipc/events';
import { buildStreamRowFromActivityLog } from './ActivityStreamRow';
import { ActivityClusterList } from './ActivityClusterList';
import {
  ActivityActiveFilterChips,
  ActivityEmptyState,
  ActivityLoadErrorBanner,
  ActivityPaginationBar,
  ActivitySummaryStrip,
  ActivityTopHeader,
  buildActiveSessionMap,
  buildActivityStreamLabels,
  buildSessionTitleMap,
  buildSessionWorkspaceMap,
  createDefaultActivityStats,
  upsertActivityLogs,
  type ActivityStatsSnapshot,
} from './ActivitySummaryStrip';
import { StudioDateRangePicker } from '../../components/StudioDateRangePicker';
import type { ActivityLogFilter, CustomDateRange } from '../../mygo';
import { usePageVisibility, useVisibilityAwarePolling } from '../../hooks/usePageVisibility';
import { ActivityFilterDialog, EMPTY_FILTER, isFilterActive, type ActivityFilterState } from './ActivityFilterDialog';
import { ActivityDetailDialog } from './ActivityDetailDialog';
import { ModelLatencyStatsDialog } from '../Models/dialogs/ModelLatencyStatsDialog';
import type { ActivityLog, ActivityLogPage, ActivityPayload } from '../../types';
import { useReducedMotion } from '../../hooks/useReducedMotion';
import { useSmoothListMotion } from '../../hooks/useSmoothListMotion';
import { useTranslation } from '../../i18n';
import { notify } from '../../stores/useNotificationStore';
import { usePrivacyStore } from '../../stores/usePrivacyStore';
import { useModelStore } from '../../stores/useModelStore';
import { useSessionStore } from '../../stores/useSessionStore';
import { useInFlightSessionStore } from '../../stores/useInFlightSessionStore';
import { useActivityViewStore } from '../../stores/useActivityViewStore';
import { copySessionIdToClipboard } from '../../utils/sessionCopy';

interface ActivityScreenProps {
  onRefresh: () => void;
  onOpenNetworkSettings?: () => void;
}

export const ActivityScreen: React.FC<ActivityScreenProps> = ({ onOpenNetworkSettings }) => {
  const { t, s, language } = useTranslation();
  const en = language === 'en-US';
  const [pageData, setPageData] = useState<ActivityLogPage | null>(null);
  const [timeRange, setTimeRange] = useState('today');
  const [customRange, setCustomRange] = useState<CustomDateRange | null>(null);
  const [showDatePicker, setShowDatePicker] = useState(false);
  const [retentionDays, setRetentionDays] = useState<number | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [loadError, setLoadError] = useState(false);
  const isPageVisible = usePageVisibility();
  const [currentPage, setCurrentPage] = useState(1);
  const [pageSize, setPageSize] = useState(50);
  const [searchTerm, setSearchTerm] = useState('');
  const [debouncedSearch, setDebouncedSearch] = useState('');
  const [autoScroll, setAutoScroll] = useState(true);
  const density = useActivityViewStore((st) => st.density);
  const setDensity = useActivityViewStore((st) => st.setDensity);
  const listMode = useActivityViewStore((st) => st.activityListMode);
  const setListMode = useActivityViewStore((st) => st.setActivityListMode);
  const [selectedLog, setSelectedLog] = useState<ActivityLog | null>(null);
  const [payloadState, setPayloadState] = useState<{
    logId: string;
    payload: ActivityPayload | null;
    loading: boolean;
  } | null>(null);
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const copiedTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    return () => {
      if (copiedTimerRef.current !== null) {
        clearTimeout(copiedTimerRef.current);
        copiedTimerRef.current = null;
      }
    };
  }, []);
  // 多维筛选（1:1 对齐 CMP ActivityLogFilter 六维度）
  const [filter, setFilter] = useState<ActivityFilterState>(EMPTY_FILTER);
  const [showFilterDialog, setShowFilterDialog] = useState(false);
  const [showLatencyStats, setShowLatencyStats] = useState(false);
  const [collectNonChatLogs, setCollectNonChatLogs] = useState(false);

  const isPrivacyMode = usePrivacyStore((state) => state.isPrivacyMode);
  const togglePrivacyMode = usePrivacyStore((state) => state.togglePrivacyMode);
  const modelConfig = useModelStore((state) => state.config);
  const officialCatalog = useModelStore((state) => state.officialCatalog);
  const storeSessions = useSessionStore((state) => state.sessions);

  const selectedLogId = selectedLog?.id;
  const developerMode = Boolean(modelConfig?.developer_mode);
  const selectedPayload =
    developerMode && selectedLogId && payloadState?.logId === selectedLogId
      ? payloadState.payload
      : null;
  const loadingPayload = Boolean(
    developerMode &&
      selectedLogId &&
      (payloadState?.logId !== selectedLogId || payloadState.loading)
  );

  useEffect(() => {
    setPayloadState(null);
    if (!selectedLogId || !developerMode) return;
    let cancelled = false;
    setPayloadState({ logId: selectedLogId, payload: null, loading: true });
    void (async () => {
      let payload: ActivityPayload | null = null;
      try {
        payload = await StudioApi.getLogPayload(selectedLogId);
      } catch (err) {
        console.warn('[ActivityScreen] failed to load payload:', err);
      }
      if (!cancelled) setPayloadState({ logId: selectedLogId, payload, loading: false });
    })();
    return () => {
      cancelled = true;
    };
  }, [selectedLogId, developerMode]);

  const hideSafetyReview = !filter.compressionStates.includes('agent_monitoring');
  const query = useMemo<ActivityLogFilter>(
    () => ({
      page: currentPage,
      page_size: pageSize,
      search: debouncedSearch,
      time_range: timeRange,
      custom_range: timeRange === 'custom' ? customRange ?? undefined : undefined,
      clients: filter.clients.length ? filter.clients : undefined,
      endpoints: filter.endpoints.length ? filter.endpoints : undefined,
      routes: filter.routes.length ? filter.routes : undefined,
      statuses: filter.statuses.length ? filter.statuses : undefined,
      compression_states: filter.compressionStates.length ? filter.compressionStates : undefined,
      exclude_compression_states: hideSafetyReview ? ['agent_monitoring'] : undefined,
      models: filter.models?.length ? filter.models : undefined,
      sessions: filter.sessions?.length ? filter.sessions : undefined,
      only_ai_chat: filter.onlyAiChat || undefined,
    }),
    [currentPage, pageSize, debouncedSearch, timeRange, customRange, filter, hideSafetyReview]
  );
  const followsNow = timeRange !== 'custom' || !customRange?.end_date || customRange.follow_now;
  // 时间筛选也走后端匹配，不能把范围外的新事件直接插入当前列表。
  const canUpsert =
    timeRange === 'all' && currentPage === 1 && !debouncedSearch && !isFilterActive(filter);
  const requestSequence = React.useRef(0);
  const pendingQuery = React.useRef<{
    updates: Map<string, ActivityLog>;
    refresh: boolean;
  } | null>(null);
  const fetchLogs = useCallback(async () => {
    // 同一查询在途时只记一次后续刷新，不让连续事件饿死初始加载。
    if (pendingQuery.current) {
      pendingQuery.current.refresh = true;
      return;
    }
    const sequence = ++requestSequence.current;
    const pending = { updates: new Map<string, ActivityLog>(), refresh: false };
    pendingQuery.current = pending;
    setIsLoading(true);
    setLoadError(false);
    try {
      const res = await StudioApi.queryLogsFiltered(query);
      if (sequence === requestSequence.current) {
        if (res) {
          // 查询快照可能早于终态事件；重放在途增量，不能把终态退回 pending。
          setPageData(canUpsert ? upsertActivityLogs(res, pending.updates.values(), pageSize) : res);
        } else {
          setLoadError(true);
        }
      }
    } catch (err) {
      console.error('[ActivityScreen] failed to query logs:', err);
      if (sequence === requestSequence.current) setLoadError(true);
    } finally {
      if (sequence === requestSequence.current) {
        setIsLoading(false);
        pendingQuery.current = null;
        if (pending.refresh) void fetchLogsRef.current();
      }
    }
  }, [query, pageSize, canUpsert]);

  const fetchLogsRef = React.useRef(fetchLogs);
  const liveRefreshTimer = React.useRef<number | null>(null);
  useEffect(() => {
    fetchLogsRef.current = fetchLogs;
  }, [fetchLogs]);

  // 即使没有新日志，滚动范围也会过期或跨越午夜；仅在可见时刷新本地查询。
  useVisibilityAwarePolling(isPageVisible, () => fetchLogsRef.current(), 60_000, { enabled: followsNow });

  const changeTimeRange = (next: string, custom: CustomDateRange | null = null) => {
    if (next === timeRange && custom === customRange) return;
    requestSequence.current++;
    pendingQuery.current = null;
    // 保留上一批 pageData，不强行将 pageData 置为 null，
    // 避免整张列表瞬间卸载导致页面高度塌陷、白屏跳动与主线程 GC 卡顿，确保分段器滑块与列表内容满帧流畅过渡
    setIsLoading(true);
    setLoadError(false);
    setSelectedLog(null);
    setTimeRange(next);
    setCustomRange(custom);
    setCurrentPage(1);
  };

  // 搜索防抖 200ms（1:1 对齐 CMP ActivityScreen 的 debouncedQuery）
  useEffect(() => {
    const timer = setTimeout(() => setDebouncedSearch(searchTerm.trim()), 200);
    return () => clearTimeout(timer);
  }, [searchTerm]);

  // 搜索条件变化后回到第 1 页，避免停留在旧页码的空结果上
  useEffect(() => {
    setCurrentPage(1);
  }, [debouncedSearch]);

  useEffect(() => {
    void fetchLogs();
    return () => {
      requestSequence.current++;
      pendingQuery.current = null;
    };
  }, [fetchLogs]);

  useEffect(() => {
    if (useSessionStore.getState().sessions.length === 0) {
      void useSessionStore.getState().fetchSessions();
    }
  }, []);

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
          requestSequence.current++;
          pendingQuery.current = null;
          setPageData(null);
          setTimeRange('today');
          setCustomRange(null);
          if (liveRefreshTimer.current !== null) {
            window.clearTimeout(liveRefreshTimer.current);
            liveRefreshTimer.current = null;
          }
          notify.success(t('activityClearSuccess' as never) || '调用日志已清空');
          setSelectedLog(null);
          setPayloadState(null);
          setFilter(EMPTY_FILTER);
          setSearchTerm('');
          setDebouncedSearch('');
          setCurrentPage(1);
          void fetchLogsRef.current();
        } catch (err: any) {
          notify.error(err?.message || '清空日志失败');
        }
      },
    });
  };

  const logs = useMemo(() => pageData?.items || [], [pageData]);
  const sessionTitleMap = useMemo(
    () => buildSessionTitleMap(storeSessions, logs),
    [storeSessions, logs]
  );
  const sessionWorkspaceMap = useMemo(
    () => buildSessionWorkspaceMap(storeSessions),
    [storeSessions]
  );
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
  const scrollContainerRef = React.useRef<HTMLDivElement>(null);
  const listTopRef = React.useRef<HTMLDivElement>(null);
  const listContainerRef = React.useRef<HTMLDivElement>(null);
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

  // 查询耗时超过 150ms 时才显示顶部细加载条，避免高频增量刷新与快速查询引发视觉频闪。
  const [showSlowLoadingBar, setShowSlowLoadingBar] = useState(false);
  useEffect(() => {
    if (!isLoading || logs.length === 0) {
      setShowSlowLoadingBar(false);
      return;
    }
    const timer = window.setTimeout(() => setShowSlowLoadingBar(true), 150);
    return () => window.clearTimeout(timer);
  }, [isLoading, logs.length]);

  // 翻页或改页大小后回到列表顶部，避免停在上一页的滚动位置。
  useEffect(() => {
    listTopRef.current?.scrollIntoView({ block: 'start' });
  }, [currentPage, pageSize, timeRange, customRange]);

  // 选中的日志会被终态覆写：抽屉跟随列表里的同 id 最新对象，避免一直显示在途快照。
  useEffect(() => {
    if (!selectedLog) return;
    const fresh = logs.find((item) => item.id === selectedLog.id);
    if (fresh && fresh !== selectedLog) setSelectedLog(fresh);
  }, [logs, selectedLog]);

  // 自动滚动开关持久化：初始值取后端配置，切换即写回
  // （1:1 对齐 CMP ActivityScreen 的 autoScroll 状态机）
  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const cfg = (await StudioApi.getConfig()) as any;
        if (!cancelled && cfg && typeof cfg.activity_auto_scroll === 'boolean') {
          setAutoScroll(cfg.activity_auto_scroll);
        }
        if (!cancelled && cfg) {
          setCollectNonChatLogs(cfg.collect_non_chat_logs === true);
          setRetentionDays(cfg.activity_retention_days > 0 ? Math.min(cfg.activity_retention_days, 30) : 30);
        }
      } catch (err) {
        console.warn('[ActivityScreen] failed to load autoScroll config:', err);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  const handleToggleAutoScroll = useCallback((next: boolean) => {
    setAutoScroll(next);
    void StudioApi.setActivityAutoScroll(next);
  }, []);

  // 无筛选首页即时 upsert；搜索、筛选和历史页只触发后端重查，不复制匹配规则。
  useEffect(() => {
    const unsubscribe = StudioEvents.onActivityLogAppended((incoming) => {
      if (!incoming || !incoming.id) return;
      if (hideSafetyReview && incoming.compression_state === 'agent_monitoring') return;
      if (canUpsert) {
        pendingQuery.current?.updates.set(incoming.id, incoming);
        setPageData((prev) => (prev ? upsertActivityLogs(prev, [incoming], pageSize) : prev));
      }
      // 固定窗口合并刷新，持续事件不能像尾沿防抖一样让时间筛选页一直等不到重查。
      if (liveRefreshTimer.current === null) {
        liveRefreshTimer.current = window.setTimeout(() => {
          liveRefreshTimer.current = null;
          void fetchLogsRef.current();
        }, 400);
      }
    });
    return () => {
      unsubscribe();
      if (liveRefreshTimer.current !== null) {
        window.clearTimeout(liveRefreshTimer.current);
        liveRefreshTimer.current = null;
      }
    };
  }, [canUpsert, pageSize, hideSafetyReview]);

  // 1:1 对齐 CMP ActivityScreen autoScroll 状态机：第一页有新日志到达自动平滑滚顶（已在顶部时不触发多余滚动）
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
          {/* 日志条目列表 */}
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
              entries={streamItems.map(({ log, item }) => ({
                key: String(log.id),
                item,
                isSelected: selectedLog?.id === log.id,
                onClick: () => setSelectedLog(log),
              }))}
              en={en}
              mode={listMode}
              density={density}
              searchTerm={searchTerm}
              copiedSessionId={copiedId}
              labels={streamLabels}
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

      {/* 日志筛选弹窗 */}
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

      {/* 下钻继承同一时间与筛选上下文，聚合不受当前页切片限制。 */}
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
          onClose={() => {
            setSelectedLog(null);
            setPayloadState(null);
          }}
        />
      )}
    </div>
  );
};
