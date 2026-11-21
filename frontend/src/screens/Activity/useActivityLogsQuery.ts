import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { StudioApi } from '../../ipc/bindings';
import { StudioEvents } from '../../ipc/events';
import type { ActivityLog, ActivityLogPage } from '../../types';
import type { ActivityLogFilter, CustomDateRange } from '../../types/ipc';
import { usePageVisibility, useVisibilityAwarePolling } from '../../hooks/usePageVisibility';
import { EMPTY_FILTER, isFilterActive, type ActivityFilterState } from './ActivityFilterDialog';
import { upsertActivityLogs } from './ActivitySummaryStrip';

export function useActivityLogsQuery() {
  const [pageData, setPageData] = useState<ActivityLogPage | null>(null);
  const [timeRange, setTimeRange] = useState('today');
  const [customRange, setCustomRange] = useState<CustomDateRange | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [loadError, setLoadError] = useState(false);
  const isPageVisible = usePageVisibility();
  const [currentPage, setCurrentPage] = useState(1);
  const [pageSize, setPageSize] = useState(50);
  const [searchTerm, setSearchTerm] = useState('');
  const [debouncedSearch, setDebouncedSearch] = useState('');
  const [filter, setFilter] = useState<ActivityFilterState>(EMPTY_FILTER);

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
  const canUpsert =
    timeRange === 'all' && currentPage === 1 && !debouncedSearch && !isFilterActive(filter);

  const requestSequence = useRef(0);
  const pendingQuery = useRef<{
    updates: Map<string, ActivityLog>;
    refresh: boolean;
  } | null>(null);

  const fetchLogs = useCallback(async () => {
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

  const fetchLogsRef = useRef(fetchLogs);
  const liveRefreshTimer = useRef<number | null>(null);
  useEffect(() => {
    fetchLogsRef.current = fetchLogs;
  }, [fetchLogs]);

  useVisibilityAwarePolling(isPageVisible, () => fetchLogsRef.current(), 60_000, {
    enabled: followsNow,
  });

  useEffect(() => {
    const timer = setTimeout(() => setDebouncedSearch(searchTerm.trim()), 200);
    return () => clearTimeout(timer);
  }, [searchTerm]);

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
    const unsubscribe = StudioEvents.onActivityLogAppended((incoming) => {
      if (!incoming || !incoming.id) return;
      if (hideSafetyReview && incoming.compression_state === 'agent_monitoring') return;
      if (canUpsert) {
        pendingQuery.current?.updates.set(incoming.id, incoming);
        setPageData((prev) => (prev ? upsertActivityLogs(prev, [incoming], pageSize) : prev));
      }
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

  const changeTimeRange = useCallback(
    (next: string, custom: CustomDateRange | null = null, onBeforeChange?: () => void) => {
      if (next === timeRange && custom === customRange) return;
      requestSequence.current++;
      pendingQuery.current = null;
      setIsLoading(true);
      setLoadError(false);
      onBeforeChange?.();
      setTimeRange(next);
      setCustomRange(custom);
      setCurrentPage(1);
    },
    [timeRange, customRange],
  );

  const resetAfterClear = useCallback(() => {
    requestSequence.current++;
    pendingQuery.current = null;
    setPageData(null);
    setTimeRange('today');
    setCustomRange(null);
    if (liveRefreshTimer.current !== null) {
      window.clearTimeout(liveRefreshTimer.current);
      liveRefreshTimer.current = null;
    }
    setFilter(EMPTY_FILTER);
    setSearchTerm('');
    setDebouncedSearch('');
    setCurrentPage(1);
    void fetchLogsRef.current();
  }, []);

  const logs = useMemo(() => pageData?.items || [], [pageData]);

  const [showSlowLoadingBar, setShowSlowLoadingBar] = useState(false);
  useEffect(() => {
    if (!isLoading || logs.length === 0) {
      setShowSlowLoadingBar(false);
      return;
    }
    const timer = window.setTimeout(() => setShowSlowLoadingBar(true), 150);
    return () => window.clearTimeout(timer);
  }, [isLoading, logs.length]);

  return {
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
    changeTimeRange,
    resetAfterClear,
  };
}
