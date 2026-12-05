import { useState, useEffect, useCallback, useMemo, useRef } from 'react';
import { StudioApi } from '../../../ipc/bindings';
import { usePageVisibility, useVisibilityAwarePolling } from '../../../hooks/usePageVisibility';
import { useUsageStore } from '../../../stores/useUsageStore';
import {
  UsageStatsController,
  usageQueryKey,
  resolveUsageDisplayState,
  type UsageDisplaySnapshot,
} from '../../../domain/usage/usageStatsController';

const sharedUsageStatsController = new UsageStatsController((query, force) =>
  force
    ? StudioApi.refreshUsageStats(query.timeRange, query.custom, query.filter)
    : StudioApi.getUsageStats(query.timeRange, query.custom, query.filter)
);

export function preloadDefaultUsageStats(): void {
  if (typeof document !== 'undefined' && document.visibilityState === 'hidden') return;
  const st = useUsageStore.getState();
  const sourcesAll = st.selectedSources.includes('all') || st.selectedSources.length === 0;
  const modelsAll = st.selectedModels.includes('all') || st.selectedModels.length === 0;
  const filter =
    sourcesAll && modelsAll
      ? null
      : {
          sources: sourcesAll ? [] : st.selectedSources,
          models: modelsAll ? [] : st.selectedModels,
        };
  void sharedUsageStatsController
    .preload({ timeRange: st.timeRange, custom: st.customRange, filter })
    .finally(() => {
      useUsageStore.getState().setLastFinishedAt(Date.now());
    });
}

export function useUsageQuery() {
  // 时间区间与模型/来源多选筛选条件（提升至 useUsageStore，切页期间保留）
  const timeRange = useUsageStore((st) => st.timeRange);
  const customRange = useUsageStore((st) => st.customRange);
  const selectedModels = useUsageStore((st) => st.selectedModels);
  const selectedSources = useUsageStore((st) => st.selectedSources);
  const rememberModels = useUsageStore((st) => st.rememberModels);

  const statsController = sharedUsageStatsController;
  const [usageView, setUsageView] = useState(() => statsController.getView());
  const isPageVisible = usePageVisibility();

  // 定时自动刷新状态机（默认 60 秒，状态提升至 useUsageStore 避免切页后被重置）
  const autoRefreshInterval = useUsageStore((st) => st.autoRefreshInterval);
  const setLastFinishedAt = useUsageStore((st) => st.setLastFinishedAt);

  // 组装后端筛选条件：全部来源 & 全部模型时传 null（后端不过滤）
  const usageFilter = useMemo(() => {
    const sourcesAll = selectedSources.includes('all') || selectedSources.length === 0;
    const modelsAll = selectedModels.includes('all') || selectedModels.length === 0;
    if (sourcesAll && modelsAll) return null;
    return {
      sources: sourcesAll ? [] : selectedSources,
      models: modelsAll ? [] : selectedModels,
    };
  }, [selectedSources, selectedModels]);

  const query = useMemo(
    () => ({ timeRange, custom: customRange, filter: usageFilter }),
    [timeRange, customRange, usageFilter]
  );
  const queryKey = usageQueryKey(query);
  const lastDisplayRef = useRef<UsageDisplaySnapshot | null>(null);
  const { stats, chartTimeRange, loadError, isLoading, nextDisplay } = resolveUsageDisplayState(
    queryKey,
    timeRange,
    usageView,
    statsController.peek(queryKey),
    isPageVisible,
    lastDisplayRef.current
  );
  lastDisplayRef.current = nextDisplay;

  useEffect(() => {
    if (stats?.available_models && stats.available_models.length > 0) {
      rememberModels(stats.available_models);
    }
  }, [stats?.available_models, rememberModels]);

  const fetchStats = useCallback(
    async (force = false) => {
      try {
        await statsController.request(query, force);
      } finally {
        setLastFinishedAt(Date.now());
      }
    },
    [statsController, query, setLastFinishedAt]
  );

  useEffect(() => {
    statsController.connect(setUsageView);
    return () => {
      statsController.disconnect(setUsageView);
    };
  }, [statsController]);

  useEffect(() => {
    statsController.setVisible(isPageVisible);
  }, [statsController, isPageVisible]);

  useEffect(() => {
    if (isPageVisible) void fetchStats();
  }, [fetchStats, queryKey, isPageVisible]);

  // Cached summaries still validate prices on every entry/switch; hidden pages stop polling.
  // 定时自动刷新时传入 force=true，调用 refreshUsageStats 绕过 60s 内存缓存与扫描间隔以获取真实增量。
  // 必须返回 Promise 确保在上一轮刷新完成后才开始计时；可见时智能对比上次完成时刻，不足周期时计算剩余时间补齐。
  useVisibilityAwarePolling(
    isPageVisible,
    () => fetchStats(true),
    autoRefreshInterval * 1000,
    {
      getLastFinishedAt: () =>
        statsController.isBusy() ? Date.now() : useUsageStore.getState().lastFinishedAt,
      onPollFinished: (ts) => setLastFinishedAt(ts),
    }
  );

  return {
    isPageVisible, customRange, timeRange, stats, selectedModels, selectedSources,
    autoRefreshInterval, isLoading, fetchStats, loadError, chartTimeRange
  };
}
