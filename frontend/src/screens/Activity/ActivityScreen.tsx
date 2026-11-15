import React, { useState, useEffect, useCallback, useMemo, useRef } from 'react';
import {
  ChevronLeft,
  ChevronRight,
  Zap,
  Clock,
  Eye,
  EyeOff,
  Trash2,
  X,
  SearchX,
  Loader2,
} from 'lucide-react';
import { StudioApi } from '../../ipc/bindings';
import { StudioEvents } from '../../ipc/events';
import { buildCompressionFilterLabels } from './endpointClassifier';
import { classifyClientSource } from './clientClassifier';
import { buildStreamRowFromActivityLog } from './ActivityStreamRow';
import { ActivityClusterList } from './ActivityClusterList';
import { ActivityLatencyStrip, ActivityMasterHeader } from './ActivityMasterHeader';
import { PageHeader } from '../../components/PageHeader';
import { StudioTooltip } from '../../components/StudioTooltip';
import { StudioDateRangePicker } from '../../components/StudioDateRangePicker';
import type { ActivityLogFilter, CustomDateRange } from '../../mygo';
import { usePageVisibility, useVisibilityAwarePolling } from '../../hooks/usePageVisibility';
import { ActivityFilterDialog, EMPTY_FILTER, isFilterActive, type ActivityFilterState } from './ActivityFilterDialog';
import { ActivityDetailDialog } from './ActivityDetailDialog';
import { ModelLatencyStatsDialog } from '../Models/dialogs/ModelLatencyStatsDialog';
import type { ActivityLog, ActivityLogPage, ActivityPayload } from '../../types';
import gsap from 'gsap';
import { useReducedMotion } from '../../hooks/useReducedMotion';
import { useTranslation } from '../../i18n';
import { notify } from '../../stores/useNotificationStore';
import { usePrivacyStore } from '../../stores/usePrivacyStore';
import { useModelStore } from '../../stores/useModelStore';
import { useSessionStore } from '../../stores/useSessionStore';
import { useInFlightSessionStore } from '../../stores/useInFlightSessionStore';
import { useActivityViewStore } from '../../stores/useActivityViewStore';
import { copySessionIdToClipboard } from '../../utils/sessionCopy';
import { workspaceFileName } from '../Sessions/filterAndSorter';

interface ActivityScreenProps {
  onRefresh: () => void;
  onOpenNetworkSettings?: () => void;
}

// 仅用于无筛选首页；筛选结果始终由后端判定。
function upsertActivityLogs(page: ActivityLogPage, updates: Iterable<ActivityLog>, pageSize: number): ActivityLogPage {
  const items = [...(page.items || [])];
  let total = page.total;
  for (const incoming of updates) {
    const index = items.findIndex((item) => item.id === incoming.id);
    if (index >= 0) {
      // 查询也可能已读到终态，较早的 pending 增量不能将它覆盖回去。
      if (items[index].status_code !== 0 && incoming.status_code === 0) continue;
      items[index] = { ...items[index], ...incoming };
    } else {
      items.unshift(incoming);
      total++;
    }
  }
  return { ...page, items: items.slice(0, pageSize), total };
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
  const selectedPayload = developerMode && selectedLogId && payloadState?.logId === selectedLogId
    ? payloadState.payload : null;
  const loadingPayload = Boolean(developerMode && selectedLogId &&
    (payloadState?.logId !== selectedLogId || payloadState.loading));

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
    return () => { cancelled = true; };
  }, [selectedLogId, developerMode]);

  const hideSafetyReview = !filter.compressionStates.includes('agent_monitoring');
  const query = useMemo<ActivityLogFilter>(() => ({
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
  }), [currentPage, pageSize, debouncedSearch, timeRange, customRange, filter, hideSafetyReview]);
  const followsNow = timeRange !== 'custom' || !customRange?.end_date || customRange.follow_now;
  // 时间筛选也走后端匹配，不能把范围外的新事件直接插入当前列表。
  const canUpsert = timeRange === 'all' && currentPage === 1 && !debouncedSearch && !isFilterActive(filter);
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
  const sessionTitleMap = useMemo(() => {
    const map = new Map<string, string>();
    for (const sess of storeSessions) {
      if (sess.id && sess.title?.trim()) {
        map.set(sess.id, sess.title.trim());
      }
    }
    for (const item of logs) {
      const sid = item.session_id?.trim();
      const title = item.session_title?.trim();
      if (sid && title) {
        map.set(sid, title);
      }
    }
    return map;
  }, [storeSessions, logs]);
  const sessionWorkspaceMap = useMemo(() => {
    const map = new Map<string, { name: string; path?: string }>();
    for (const sess of storeSessions) {
      if (sess.id) {
        const name = sess.workspace_name || workspaceFileName(sess.workspace_path) || '';
        if (name) {
          map.set(sess.id, { name, path: sess.workspace_path });
        }
      }
    }
    return map;
  }, [storeSessions]);



  const streamLabels = useMemo(() => ({
    statusFailed: s.activityStatusFailed,
    pending: (s as any).activityPending,
    cancelled: (s as any).activityRequestCancelled,
    relay: s.accountsPoolStrategyRelay || (s as any).activityStrategyRelay,
    sticky: s.accountsPoolStrategySticky || (s as any).activityStrategySticky,
    roundRobin: s.accountsPoolStrategyRoundRobin || (s as any).activityStrategyRoundRobin,
    resetFirst: s.accountsPoolStrategyResetFirst || (s as any).activityStrategyResetFirst,
    modelDispatch: s.accountsPoolStrategyModelDispatch || (s as any).activityStrategyModelDispatch,
    subagent: (s as any).activityBadgeSubagent,
    subagentTitle: (s as any).activityBadgeSubagentTitle,
    upstreamModelTooltip: (s as any).topologyTickerUpstreamModelTooltip,
    officialAccount: (s as any).activityDefaultAccount,
    colTime: s.activityColTime,
    colAction: s.activityColAction,
    colSession: s.activityColSession,
    colModel: s.activityColModel,
    colAccount: s.activityColAccount,
    colTtft: s.activityColTtft,
    colDuration: s.activityColDuration,
    colRate: s.activityColRate,
    colContext: s.activityColContext,
  }), [s]);

  const hasPendingLog = useMemo(
    () => logs.some((log) => (log.status_code || 0) === 0 && !log.error_source && !log.error_message),
    [logs],
  );
  const liveActiveSessions = useInFlightSessionStore((st) => (hasPendingLog ? st.activeSessions : null));
  const activeSessionByReqId = useMemo(() => {
    if (!hasPendingLog || !liveActiveSessions || liveActiveSessions.length === 0) return null;
    const map = new Map<string, { phase?: string; actionKind?: string; toolCallName?: string; actionLabel?: string }>();
    for (const s of liveActiveSessions) {
      const raw: any = s;
      if (raw.is_retiring) continue;
      const reqId = String(raw.request_id || raw.id || '').trim();
      if (!reqId) continue;
      map.set(reqId, {
        phase: raw.flow_phase || raw.phase,
        actionKind: raw.action_kind || raw.actionKind,
        toolCallName: raw.tool_call_name || raw.toolCallName,
        actionLabel: raw.action_label || raw.actionLabel,
      });
    }
    return map;
  }, [hasPendingLog, liveActiveSessions]);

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
  const listTopRef = React.useRef<HTMLDivElement>(null);
  const listContainerRef = React.useRef<HTMLDivElement>(null);
  const isFirstMountRef = React.useRef(true);
  const reducedMotion = useReducedMotion();

  // 列表内容过渡：采用常规平滑纯淡入（零位移、无逐项交错，彻底杜绝任何布局与视觉抖动）
  React.useLayoutEffect(() => {
    const container = listContainerRef.current;
    if (!container) return;

    if (isFirstMountRef.current) {
      isFirstMountRef.current = false;
      return;
    }

    if (reducedMotion) return;

    gsap.killTweensOf(container);
    const tween = gsap.fromTo(
      container,
      { opacity: 0.35 },
      {
        opacity: 1,
        duration: 0.2,
        ease: 'power1.out',
        overwrite: 'auto',
        clearProps: 'opacity',
      }
    );

    return () => {
      tween.kill();
      gsap.set(container, { clearProps: 'opacity' });
    };
  }, [pageData, timeRange, reducedMotion]);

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
        setPageData((prev) => prev ? upsertActivityLogs(prev, [incoming], pageSize) : prev);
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

  // 1:1 对齐 CMP ActivityScreen autoScroll 状态机：第一页有新日志到达自动平滑滚顶
  useEffect(() => {
    if (autoScroll && followsNow && currentPage === 1 && logs.length > 0) {
      listTopRef.current?.scrollIntoView({ behavior: 'smooth' });
    }
  }, [logs[0]?.id, autoScroll, followsNow, currentPage]);
  const stats = (pageData as any)?.statistics || {
    total_count: total,
    failed_count: 0,
    average_first_token_ms: 0,
    first_token_samples: 0,
    average_tps: 0,
    tps_samples: 0,
    average_e2e_tps: 0,
    e2e_tps_samples: 0,
    average_duration: 0,
    duration_samples: 0,
    cache_hit_rate: 0,
    cache_samples: 0,
  };

  // 时长拆分；无有效样本时返回 null，由卡片显示“--”，不能用 0 冒充真实测量值。秒级耗时保留 2 位小数。
  const splitDuration = (ms?: number | null): { value: string; unit: string } | null => {
    if (ms == null || !Number.isFinite(ms) || ms <= 0) return null;
    if (ms < 1000) return { value: `${Math.round(ms)}`, unit: 'ms' };
    return { value: (ms / 1000).toFixed(2), unit: 's' };
  };




  const ttftSplit = stats.first_token_samples > 0 ? splitDuration(stats.average_first_token_ms) : null;
  const durationSplit = stats.duration_samples > 0 ? splitDuration(stats.average_duration) : null;
  const generationTps = stats.tps_samples > 0 && stats.average_tps > 0 ? stats.average_tps : null;
  const e2eTps =
    generationTps == null && stats.e2e_tps_samples > 0 && stats.average_e2e_tps > 0
      ? stats.average_e2e_tps
      : null;
  const tpsValue = generationTps ?? e2eTps;
  const cacheAvailable = stats.cache_samples > 0;

  const statusLabels: Record<string, string> = {
    success: (s as any).activityFilterSuccess || '成功',
    failed: (s as any).activityFilterFailedStatus || '失败',
    pending: (s as any).activityPending || '请求中',
    retried: (s as any).activityFilterRetried || '有重试',
  };
  const routeLabel = (key: string) =>
    key === '__official_passthrough__'
      ? (s as any).activityPassthrough || '官方直连'
      : key === '__unknown_provider__'
        ? (s as any).activityUnknownProvider || '未知服务商'
        : key;
  const renderFilterChip = (label: string, onClear: () => void) => (
    <button
      key={label}
      onClick={onClear}
      className="inline-flex items-center gap-1 rounded-lg border border-[color-mix(in_srgb,var(--md-sys-color-primary)_32%,var(--md-sys-color-outline-variant))] bg-[var(--md-sys-color-surface)] px-2.5 py-0.5 text-xs font-medium text-[var(--studio-text-secondary)] cursor-pointer transition-all duration-150 active:scale-[0.98] hover:border-[color-mix(in_srgb,var(--md-sys-color-primary)_55%,transparent)] hover:text-[var(--studio-text-primary)]"
    >
      <span>{label}</span>
      <X size={11} className="text-[var(--studio-text-tertiary)]" />
    </button>
  );
  const hasActiveQuery = isFilterActive(filter) || searchTerm.trim().length > 0;
  const retentionLabel = retentionDays == null ? s.activityRetainedLogsOnly : t('activityRetentionDays', { days: retentionDays });
  const isAllLogsConfirmedEmpty = timeRange === 'all' && !hasActiveQuery && Boolean(pageData) && stats.total_count === 0;

  return (
    <div className="flex h-full w-full flex-col gap-3 overflow-hidden px-4 sm:px-5 pt-4 pb-2 select-none">
      {/* 1. 顶部大标题、保留期元信息与全局操作 */}
      <PageHeader
        title={(s as any).activityPageTitle || "调用日志"}
        badge={
          <div className="flex items-center gap-2.5 shrink-0">
            <span className="rounded-full bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_10%,transparent)] px-2.5 py-0.5 text-sm font-semibold tabular-nums text-[var(--studio-text-accent)] font-mono">
              {pageData ? stats.total_count : isLoading || loadError ? '—' : 0}
            </span>
            <StudioTooltip position="below" text={s.activityRetentionHint}>
              <span className="hidden md:inline-flex items-center gap-1 text-xs font-medium text-[var(--studio-text-tertiary)] whitespace-nowrap cursor-help">
                <Clock size={12.5} className="text-[var(--studio-text-muted)] shrink-0" />
                <span>{retentionLabel}</span>
              </span>
            </StudioTooltip>
          </div>
        }
        actions={
          <>
            <StudioTooltip
              position="below"
              text={
                isAllLogsConfirmedEmpty
                  ? ((s as any).activityClearLogsEmptyHint || '当前暂无可清空的日志')
                  : ((s as any).activityClearLogsButton || '清空日志')
              }
            >
              <button
                type="button"
                disabled={isAllLogsConfirmedEmpty}
                onClick={handleClearLogs}
                className={`flex h-8 items-center gap-1.5 rounded-xl border border-transparent px-2.5 text-xs font-medium transition-colors ${
                  isAllLogsConfirmedEmpty
                    ? 'opacity-40 cursor-not-allowed text-[var(--studio-text-muted)]'
                    : 'cursor-pointer text-[var(--studio-text-tertiary)] hover:border-[var(--studio-badge-error-border)] hover:bg-[var(--studio-badge-error-bg)] hover:text-[var(--studio-text-error)] active:scale-95'
                }`}
              >
                <Trash2 size={13.5} className="shrink-0" />
                <span>{(s as any).activityClearLogsButton || '清空日志'}</span>
              </button>
            </StudioTooltip>

            <StudioTooltip
              position="below"
              text={
                isPrivacyMode
                  ? (s.privacyModeTooltipOn || '退出隐私模式（显示完整项目、会话与账号）')
                  : (s.privacyModeTooltipOff || '开启隐私脱敏模式（脱敏项目、会话与账号，方便截图分享）')
              }
            >
              <button
                type="button"
                onClick={togglePrivacyMode}
                className={`flex h-8 items-center gap-1.5 rounded-xl border px-2.5 text-xs font-semibold transition-all cursor-pointer active:scale-95 ${
                  isPrivacyMode
                    ? 'bg-[var(--studio-badge-active-bg)] text-[var(--studio-badge-active-fg)] border-[var(--studio-badge-active-border)] shadow-2xs'
                    : 'bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)] border-[var(--md-sys-color-outline-variant)]'
                }`}
              >
                {isPrivacyMode ? (
                  <EyeOff size={14} className="text-[var(--studio-badge-active-fg)] shrink-0" />
                ) : (
                  <Eye size={14} className="shrink-0" />
                )}
                <span>{isPrivacyMode ? (s.privacyModeOn || '隐私模式已开') : (s.privacyModeOff || '开启隐私模式')}</span>
              </button>
            </StudioTooltip>
          </>
        }
        className="pb-0"
      />

      {/* 2. 顶栏控制台（磨砂玻璃卡片） */}
      <ActivityMasterHeader
        timeRange={timeRange}
        customRange={customRange}
        onTimeRangeChange={(next) => next === 'custom' ? setShowDatePicker(true) : changeTimeRange(next)}
        searchTerm={searchTerm}
        onSearchTermChange={setSearchTerm}
        filter={filter}
        onOpenFilterDialog={() => setShowFilterDialog(true)}
        autoScroll={autoScroll}
        canAutoScroll={followsNow}
        isFirstPage={currentPage === 1}
        onToggleAutoScroll={() => {
          if (followsNow && currentPage > 1) {
            setCurrentPage(1);
            if (!autoScroll) handleToggleAutoScroll(true);
            return;
          }
          handleToggleAutoScroll(!autoScroll);
        }}
        latencyStrip={
          <ActivityLatencyStrip
            stats={stats}
            ttftSplit={ttftSplit}
            tpsValue={tpsValue}
            e2eTps={e2eTps}
            durationSplit={durationSplit}
            cacheAvailable={cacheAvailable}
            onOpenLatencyStats={() => setShowLatencyStats(true)}
            s={s}
          />
        }
        stats={stats}
        setFilter={(next) => {
          setFilter(next);
          setCurrentPage(1);
        }}
        density={density}
        onDensityChange={setDensity}
        listMode={listMode}
        onListModeChange={setListMode}
        s={s}
      />

      {/* 3. 活跃筛选标签栏（若有筛选条件时展示） */}
      {hasActiveQuery && (
        <div className="flex items-center justify-between gap-3 rounded-xl border border-[var(--md-sys-color-outline-variant)]/65 bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_26%,var(--md-sys-color-surface))] px-3.5 py-1.5 shrink-0">
          <div className="flex min-w-0 flex-wrap items-center gap-1.5">
            {searchTerm.trim() &&
              renderFilterChip(`搜索: ${searchTerm.trim()}`, () => setSearchTerm(""))}
            {filter.onlyAiChat &&
              renderFilterChip("仅 AI 对话", () => setFilter((prev) => ({ ...prev, onlyAiChat: false })))}
            {filter.clients.length > 0 &&
              renderFilterChip(
                filter.clients.length === 1
                  ? classifyClientSource(filter.clients[0]).label
                  : `客户端 (${filter.clients.length})`,
                () => setFilter((prev) => ({ ...prev, clients: [] }))
              )}
            {filter.statuses.length > 0 &&
              renderFilterChip(
                filter.statuses.length === 1
                  ? statusLabels[filter.statuses[0]] || filter.statuses[0]
                  : `状态 (${filter.statuses.length})`,
                () => setFilter((prev) => ({ ...prev, statuses: [] }))
              )}
            {filter.routes.length > 0 &&
              renderFilterChip(
                filter.routes.length === 1 ? routeLabel(filter.routes[0]) : `路由 (${filter.routes.length})`,
                () => setFilter((prev) => ({ ...prev, routes: [] }))
              )}
            {filter.endpoints.length > 0 &&
              renderFilterChip(
                filter.endpoints.length === 1
                  ? filter.endpoints[0]
                  : `接口 (${filter.endpoints.length})`,
                () => setFilter((prev) => ({ ...prev, endpoints: [] }))
              )}
            {filter.compressionStates.length > 0 && (() => {
              const compLabels = buildCompressionFilterLabels(language === 'en-US');
              const text = filter.compressionStates.length === 1
                ? compLabels[filter.compressionStates[0]] || filter.compressionStates[0]
                : `${(s as any).activityFilterCompressionStates || '任务与上下文'} (${filter.compressionStates.length})`;
              return renderFilterChip(text, () => setFilter((prev) => ({ ...prev, compressionStates: [] })));
            })()}
          </div>
          <div className="flex shrink-0 items-center gap-3 text-xs text-[var(--md-sys-color-on-surface-variant)]">
            <span>匹配 {total} 条</span>
            <button
              onClick={() => {
                setFilter(EMPTY_FILTER);
                setSearchTerm("");
                changeTimeRange('today');
                setCurrentPage(1);
              }}
              className="font-semibold text-[var(--studio-text-accent)] cursor-pointer"
            >
              重置全部
            </button>
          </div>
        </div>
      )}

      {loadError && (
        <div role="alert" className="flex shrink-0 items-center justify-between gap-3 rounded-lg border border-[var(--md-sys-color-error)]/30 bg-[var(--md-sys-color-error-container)]/40 px-4 py-2 text-xs text-[var(--md-sys-color-on-error-container)]">
          <span>{s.activityLoadFailed}</span>
          <button type="button" onClick={() => void fetchLogs()} className="shrink-0 cursor-pointer font-semibold underline">
            {s.activityRetryQuery}
          </button>
        </div>
      )}

      <div className="flex-1 min-h-0 overflow-y-auto pr-1" aria-busy={isLoading}>
        {/* 日志条目列表 */}
        <div ref={listTopRef} />
        <div
          ref={listContainerRef}
          className="@container flex flex-col pb-4"
        >
          {logs.length === 0 && !loadError && (
            <div className="flex flex-col items-center justify-center gap-2 rounded-2xl border border-dashed border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] py-16 text-[var(--md-sys-color-on-surface-variant)]">
              {isLoading ? <Loader2 size={32} className="animate-spin motion-reduce:animate-none opacity-60" />
                : hasActiveQuery ? <SearchX size={36} className="stroke-[1.5] opacity-60" />
                  : <Clock size={36} className="stroke-[1.5] opacity-60" />}
              <div className="text-sm font-medium" role="status">
                {isLoading ? s.activityLoadingLogs
                  : hasActiveQuery ? s.activityNoMatchingLogs
                    : timeRange !== 'all' ? s.activityTimeRangeEmpty : s.activityEmpty}
              </div>
              {!isLoading && (
                <div className="text-xs text-[var(--studio-text-muted)]">
                  {hasActiveQuery || timeRange !== 'all' ? s.activityTimeRangeEmptyDesc : s.activityEmptyDesc}
                </div>
              )}
            </div>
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

      {/* 底部完整分页器栏 */}
      <div className="flex items-center justify-between pt-2.5 pb-6 border-t border-[var(--md-sys-color-outline-variant)]/70 text-xs text-[var(--studio-text-secondary)] font-medium">
        <div>
          共 <strong className="text-[var(--studio-text-primary)] font-mono font-bold">{total}</strong> 条
          {currentPage > 1 && (
            <button
              onClick={() => setCurrentPage(1)}
              className="ml-2.5 inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-xs font-semibold text-[var(--studio-text-accent)] bg-[color-mix(in_srgb,var(--md-sys-color-primary)_12%,transparent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_20%,transparent)] cursor-pointer transition-colors"
            >
              <Zap size={12} />
              {followsNow ? (s as any).activityBackToLive || '回到实时' : s.activityBackToFirstPage}
            </button>
          )}
        </div>

        <div className="flex items-center space-x-4">
          <div className="flex items-center space-x-1.5">
            {[20, 50, 100].map((sz) => (
              <button
                key={sz}
                onClick={() => {
                  setPageSize(sz);
                  setCurrentPage(1);
                }}
                className={`px-2.5 py-0.5 rounded-md text-xs font-mono transition-colors cursor-pointer ${pageSize === sz
                    ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_70%,transparent)] text-[var(--md-sys-color-on-primary-container)] font-bold border border-[color-mix(in_srgb,var(--md-sys-color-primary)_50%,transparent)]'
                    : 'text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)]'
                  }`}
              >
                {sz}
              </button>
            ))}
            <span className="text-[var(--studio-text-muted)] text-xs">条/页</span>
          </div>

          <div className="flex items-center space-x-2">
            <button
              disabled={currentPage <= 1}
              onClick={() => setCurrentPage((p) => Math.max(1, p - 1))}
              className="p-1.5 rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)] hover:bg-[var(--md-sys-color-surface-variant)] disabled:opacity-40 disabled:cursor-not-allowed cursor-pointer transition-colors"
            >
              <ChevronLeft size={14} />
            </button>
            <span className="font-mono text-[var(--studio-text-primary)] font-semibold text-xs">
              {currentPage} / {totalPages}
            </span>
            <button
              disabled={currentPage >= totalPages}
              onClick={() => setCurrentPage((p) => Math.min(totalPages, p + 1))}
              className="p-1.5 rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)] hover:bg-[var(--md-sys-color-surface-variant)] disabled:opacity-40 disabled:cursor-not-allowed cursor-pointer transition-colors"
            >
              <ChevronRight size={14} />
            </button>
          </div>
        </div>
      </div>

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
        <ModelLatencyStatsDialog
          query={query}
          onDismiss={() => setShowLatencyStats(false)}
        />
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
