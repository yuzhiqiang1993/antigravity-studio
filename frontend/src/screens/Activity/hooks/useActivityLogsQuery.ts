import { useCallback, useEffect, useMemo, useState } from 'react';
import type { ActivityLogFilter, CustomDateRange } from '../../../types/ipc';
import { EMPTY_FILTER, isFilterActive, type ActivityFilterState } from '../../../domain/activity/activityFilters';
import { useLiveActivityPage } from './useLiveActivityPage';

function useSlowLoadingBar(isLoading: boolean, logCount: number) {
  const [showSlowLoadingBar, setShowSlowLoadingBar] = useState(false);
  useEffect(() => {
    if (!isLoading || logCount === 0) {
      setShowSlowLoadingBar(false);
      return;
    }
    const timer = window.setTimeout(() => setShowSlowLoadingBar(true), 150);
    return () => window.clearTimeout(timer);
  }, [isLoading, logCount]);
  return showSlowLoadingBar;
}

export function useActivityLogsQuery() {
  const [timeRange, setTimeRange] = useState('today');
  const [customRange, setCustomRange] = useState<CustomDateRange | null>(null);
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

  const { pageData, isLoading, loadError, fetchLogs, startRangeChange, clearPage } = useLiveActivityPage({
    query, pageSize, canUpsert, followsNow, hideSafetyReview,
  });
  useEffect(() => {
    const next = searchTerm.trim();
    if (next === debouncedSearch) return;
    const timer = window.setTimeout(() => {
      setDebouncedSearch(next);
      setCurrentPage(1);
    }, 200);
    return () => window.clearTimeout(timer);
  }, [searchTerm, debouncedSearch]);

  const changeTimeRange = useCallback(
    (next: string, custom: CustomDateRange | null = null, onBeforeChange?: () => void) => {
      if (next === timeRange && custom === customRange) return;
      startRangeChange();
      onBeforeChange?.();
      setTimeRange(next);
      setCustomRange(custom);
      setCurrentPage(1);
    },
    [timeRange, customRange, startRangeChange],
  );

  const resetAfterClear = useCallback(() => {
    clearPage();
    setTimeRange('today');
    setCustomRange(null);
    setFilter(EMPTY_FILTER);
    setSearchTerm('');
    setDebouncedSearch('');
    setCurrentPage(1);
  }, [clearPage]);

  const logs = useMemo(() => pageData?.items || [], [pageData]);
  const showSlowLoadingBar = useSlowLoadingBar(isLoading, logs.length);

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

export type ActivityLogsQuery = ReturnType<typeof useActivityLogsQuery>;
