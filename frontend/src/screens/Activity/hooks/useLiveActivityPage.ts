import { useCallback, useEffect, useRef, useState } from 'react';
import { StudioApi } from '../../../ipc/bindings';
import { StudioEvents } from '../../../ipc/events';
import type { ActivityLog, ActivityLogPage } from '../../../types';
import type { ActivityLogFilter } from '../../../types/ipc';
import { usePageVisibility, useVisibilityAwarePolling } from '../../../hooks/usePageVisibility';
import { upsertActivityLogs } from '../../../domain/activity/activitySummary';

interface LivePageOptions {
  query: ActivityLogFilter;
  pageSize: number;
  canUpsert: boolean;
  followsNow: boolean;
  hideSafetyReview: boolean;
}

function cancelLiveRefresh(timer: React.RefObject<number | null>) {
  if (timer.current === null) return;
  window.clearTimeout(timer.current);
  timer.current = null;
}

function useLiveActivityAppendListener(options: {
  isPageVisible: boolean;
  followsNow: boolean;
  canUpsert: boolean;
  pageSize: number;
  hideSafetyReview: boolean;
  pendingQuery: React.RefObject<{ updates: Map<string, ActivityLog>; refresh: boolean } | null>;
  setPageData: React.Dispatch<React.SetStateAction<ActivityLogPage | null>>;
  fetchLogsRef: React.RefObject<() => Promise<void>>;
  liveRefreshTimer: React.MutableRefObject<number | null>;
}) {
  const { isPageVisible, followsNow, canUpsert, pageSize, hideSafetyReview, pendingQuery, setPageData, fetchLogsRef, liveRefreshTimer } = options;
  const deferredWhileHidden = useRef(false);
  const wasHiddenRef = useRef(!isPageVisible);

  useEffect(() => {
    if (!isPageVisible) {
      wasHiddenRef.current = true;
      return;
    }
    const shouldRefresh = deferredWhileHidden.current || (wasHiddenRef.current && followsNow);
    wasHiddenRef.current = false;
    deferredWhileHidden.current = false;
    if (shouldRefresh) {
      void fetchLogsRef.current();
    }
  }, [isPageVisible, followsNow, fetchLogsRef]);

  useEffect(() => {
    const unsubscribe = StudioEvents.onActivityLogAppended((incoming) => {
      if (!incoming || !incoming.id) return;
      if (hideSafetyReview && incoming.compression_state === 'agent_monitoring') return;
      if (typeof document !== 'undefined' && document.visibilityState === 'hidden') {
        deferredWhileHidden.current = true;
        return;
      }
      if (canUpsert) {
        pendingQuery.current?.updates.set(incoming.id, incoming);
        setPageData((prev) => (prev ? upsertActivityLogs(prev, [incoming], pageSize) : prev));
      }
      if (liveRefreshTimer.current === null) {
        liveRefreshTimer.current = window.setTimeout(() => {
          liveRefreshTimer.current = null;
          if (typeof document !== 'undefined' && document.visibilityState === 'hidden') {
            deferredWhileHidden.current = true;
            return;
          }
          void fetchLogsRef.current();
        }, 400);
      }
    });
    return () => {
      unsubscribe();
      cancelLiveRefresh(liveRefreshTimer);
    };
  }, [canUpsert, pageSize, hideSafetyReview, pendingQuery, setPageData, fetchLogsRef, liveRefreshTimer]);
}

export function useLiveActivityPage({ query, pageSize, canUpsert, followsNow, hideSafetyReview }: LivePageOptions) {
  const [pageData, setPageData] = useState<ActivityLogPage | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [loadError, setLoadError] = useState(false);
  const [clearRevision, setClearRevision] = useState(0);
  const isPageVisible = usePageVisibility();
  const requestSequence = useRef(0);
  const liveRefreshTimer = useRef<number | null>(null);
  const pendingQuery = useRef<{
    updates: Map<string, ActivityLog>;
    refresh: boolean;
  } | null>(null);

  const fetchLogs = useCallback(async () => {
    cancelLiveRefresh(liveRefreshTimer);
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

  const invalidate = useCallback(() => {
    requestSequence.current++;
    pendingQuery.current = null;
    cancelLiveRefresh(liveRefreshTimer);
  }, []);

  const fetchLogsRef = useRef(fetchLogs);
  useEffect(() => {
    fetchLogsRef.current = fetchLogs;
    void fetchLogs();
    return invalidate;
  }, [fetchLogs, clearRevision, invalidate]);

  useLiveActivityAppendListener({
    isPageVisible,
    followsNow,
    canUpsert,
    pageSize,
    hideSafetyReview,
    pendingQuery,
    setPageData,
    fetchLogsRef,
    liveRefreshTimer,
  });

  // 首刷、恢复可见及查询切换优先，定时轮询无需给同一在途查询排队。
  useVisibilityAwarePolling(isPageVisible, () => {
    if (!pendingQuery.current) return fetchLogsRef.current();
  }, 60_000, { enabled: followsNow });

  const startRangeChange = useCallback(() => {
    invalidate();
    setIsLoading(true);
    setLoadError(false);
  }, [invalidate]);

  const clearPage = useCallback(() => {
    startRangeChange();
    setPageData(null);
    // 等页码和筛选一起重置后再查，已在默认第一页也要刷新。
    setClearRevision((revision) => revision + 1);
  }, [startRangeChange]);

  return { pageData, isLoading, loadError, fetchLogs, startRangeChange, clearPage };
}
