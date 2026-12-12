import { useCallback, useEffect, useRef, useState, type RefObject } from 'react';
import { StudioApi } from '../ipc/bindings';
import { StudioEvents } from '../ipc/events';
import { useUpdateStore } from '../stores/useUpdateStore';
import {
  normalizeTopologySessionsWithCache,
  type TopologySession,
} from '../domain/topology/types';
import { RECENT_LOG_LIMIT, mergeRecentLogs } from '../domain/activity/recentLogs';
import { createLatestRequestGuard } from '../utils/latestRequestGuard';
import { usePrivacyStore } from '../stores/usePrivacyStore';
import type {
  AccountInfo,
  AccountQuotaSnapshot,
  ActivityLog,
  UsageStats,
} from '../types';
import {
  TRAY_ACTIVE_TAB_STORAGE_KEY,
  type TrayMainTab,
  type TrayTimeRange,
} from './trayTokens';
import { releaseTraySubscriptions, useTrayCoreState } from './useTrayCoreState';
import { useTrayWindowLifecycle } from './useTrayWindowLifecycle';

function readInitialTab(): TrayMainTab {
  try {
    const saved = window.localStorage.getItem(TRAY_ACTIVE_TAB_STORAGE_KEY);
    if (saved === 'dispatch' || saved === 'usage') {
      return saved;
    }
  } catch {
    // 忽略受限存储环境异常
  }
  return 'dispatch';
}

function useDispatchData() {
  const [accounts, setAccounts] = useState<AccountInfo[]>([]);
  const [quotas, setQuotas] = useState<Record<string, AccountQuotaSnapshot>>({});
  const [hostActiveEmails, setHostActiveEmails] = useState<Record<string, string>>({});
  const [activeSessions, setActiveSessions] = useState<TopologySession[]>([]);
  const [recentLogs, setRecentLogs] = useState<ActivityLog[]>([]);
  const sessionStartMapRef = useRef<Map<string, number>>(new Map());
  const toNormalizedSessions = useCallback((rawList: unknown): TopologySession[] => {
    if (!Array.isArray(rawList)) return [];
    return normalizeTopologySessionsWithCache(rawList, sessionStartMapRef.current);
  }, []);
  const fetchRecentDispatchLogs = useCallback(async () => {
    try {
      const snapshot = await StudioApi.getRecentLogs(RECENT_LOG_LIMIT);
      if (Array.isArray(snapshot)) {
        setRecentLogs((prev) => mergeRecentLogs([...snapshot, ...prev]));
      }
    } catch {
      // 忽略轻量日志查询失败
    }
  }, []);
  return { accounts, setAccounts, quotas, setQuotas, hostActiveEmails, setHostActiveEmails,
    activeSessions, setActiveSessions, recentLogs, setRecentLogs, toNormalizedSessions, fetchRecentDispatchLogs };
}

function useUsageData(mountedRef: RefObject<boolean>) {
  const [timeRange, setTimeRange] = useState<TrayTimeRange>('today');
  const [usageStats, setUsageStats] = useState<UsageStats | null>(null);
  const [usageLoading, setUsageLoading] = useState<boolean>(false);
  const usageGuardRef = useRef(createLatestRequestGuard());
  const timeRangeRef = useRef<TrayTimeRange>(timeRange);
  timeRangeRef.current = timeRange;
  const logUsageDebounceRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const clearLogUsageDebounce = useCallback(() => {
    if (logUsageDebounceRef.current !== null) {
      clearTimeout(logUsageDebounceRef.current);
      logUsageDebounceRef.current = null;
    }
  }, []);

  const fetchUsageForRange = useCallback(
    async (targetRange: TrayTimeRange, forceRefresh = false) => {
      const seq = usageGuardRef.current.next();
      setUsageLoading(true);
      try {
        const result = forceRefresh
          ? await StudioApi.refreshUsageStats(targetRange, null, null)
          : await StudioApi.getUsageStats(targetRange, null, null);
        if (mountedRef.current && usageGuardRef.current.isCurrent(seq) && result) {
          setUsageStats(result);
        }
      } catch (err) {
        console.warn('[TrayPopover] Failed to load usage stats:', err);
      } finally {
        if (mountedRef.current && usageGuardRef.current.isCurrent(seq)) {
          setUsageLoading(false);
        }
      }
    },
    [mountedRef]
  );
  return { timeRange, setTimeRange, usageStats, usageLoading, timeRangeRef, logUsageDebounceRef,
    fetchUsageForRange, clearLogUsageDebounce };
}

interface PopoverSources {
  core: ReturnType<typeof useTrayCoreState>;
  dispatch: ReturnType<typeof useDispatchData>;
  usage: ReturnType<typeof useUsageData>;
}

function useSyncPopover({ core, dispatch, usage }: PopoverSources) {
  const { applySummaryBase, fetchLatestConfig } = core;
  const { setActiveSessions, toNormalizedSessions, setAccounts, setQuotas, setHostActiveEmails, fetchRecentDispatchLogs } = dispatch;
  const { fetchUsageForRange, timeRangeRef } = usage;
  const syncAllCoreState = useCallback(
    async (includeUsage = true, forceUsage = false) => {
      const tasks: Promise<unknown>[] = [
        StudioApi.getSummary()
          .then((summary) => applySummaryBase(summary))
          .catch(() => {}),
        StudioApi.getOverviewData()
          .then((ov) => {
            if (!ov) return;
            const rawSessions = ov.topology_sessions ?? ov.active_sessions;
            if (Array.isArray(rawSessions)) {
              setActiveSessions(toNormalizedSessions(rawSessions));
            }
          })
          .catch(() => {}),
        fetchLatestConfig(),
        StudioApi.getAccounts()
          .then((accs) => {
            if (Array.isArray(accs)) setAccounts(accs);
          })
          .catch(() => {}),
        StudioApi.getQuotas()
          .then((q) => {
            if (q && typeof q === 'object') setQuotas(q);
          })
          .catch(() => {}),
        StudioApi.getHostActiveEmails()
          .then((emails) => {
            if (emails && typeof emails === 'object') setHostActiveEmails(emails);
          })
          .catch(() => {}),
        useUpdateStore.getState().syncFromSnapshot().catch(() => {}),
        fetchRecentDispatchLogs(),
      ];

      if (includeUsage) {
        tasks.push(fetchUsageForRange(timeRangeRef.current, forceUsage));
      }

      await Promise.all(tasks);
    },
    [
      applySummaryBase,
      fetchLatestConfig,
      fetchRecentDispatchLogs,
      fetchUsageForRange,
      toNormalizedSessions,
    ]
  );
  return syncAllCoreState;
}

function usePopoverEvents({ core, dispatch, usage }: PopoverSources, mountedRef: RefObject<boolean>, activeTabRef: RefObject<TrayMainTab>) {
  const { applyAppConfig, applyProxyStatusEvent, setInFlightCount, fetchLatestConfig } = core;
  const { setActiveSessions, toNormalizedSessions, setAccounts, setQuotas, setHostActiveEmails, setRecentLogs } = dispatch;
  const { fetchUsageForRange, timeRangeRef, clearLogUsageDebounce, logUsageDebounceRef } = usage;
  useEffect(() => {
    const isHidden = () => typeof document !== 'undefined' && document.visibilityState === 'hidden';
    const unsubs: Array<() => void> = [
      StudioEvents.onConfigUpdated((nextCfg) => {
        if (!nextCfg) return;
        applyAppConfig(nextCfg);
      }),
      StudioEvents.onAccountListUpdated((nextAccounts) => {
        if (isHidden()) return;
        if (Array.isArray(nextAccounts)) setAccounts(nextAccounts);
      }),
      StudioEvents.onQuotaUpdated((evt) => {
        if (isHidden() || !evt?.account_id || !evt?.quota) return;
        setQuotas((prev) => ({ ...prev, [evt.account_id]: evt.quota }));
      }),
      StudioEvents.onHostActiveEmailsChanged((emails) => {
        if (isHidden()) return;
        if (emails && typeof emails === 'object') setHostActiveEmails(emails);
      }),
      StudioEvents.onProxyStatusChanged((evt) => {
        if (isHidden()) return;
        applyProxyStatusEvent(evt);
      }),
      StudioEvents.onActiveSessions((sessions) => {
        if (isHidden() || !Array.isArray(sessions)) return;
        setInFlightCount(sessions.filter((s) => s && !s.is_retiring).length);
        setActiveSessions(toNormalizedSessions(sessions));
      }),
      StudioEvents.onAccountPoolServingChanged(() => {
        if (isHidden()) return;
        void fetchLatestConfig();
      }),
      StudioEvents.onUpdateAvailable((info) => {
        useUpdateStore.getState().applyEvent(info);
      }),
      StudioEvents.onUpdateDownloadProgress((state) => {
        if (isHidden()) return;
        if (state?.status) useUpdateStore.getState().setDownloadState(state);
      }),
      StudioEvents.onActivityLogAppended((newLog) => {
        if (isHidden()) return;
        if (newLog && newLog.id && newLog.status_code !== 0) {
          setRecentLogs((prev) => mergeRecentLogs([newLog, ...prev]));
        }
        clearLogUsageDebounce();
        logUsageDebounceRef.current = setTimeout(() => {
          logUsageDebounceRef.current = null;
          if (
            mountedRef.current &&
            activeTabRef.current === 'usage' &&
            !isHidden()
          ) {
            void fetchUsageForRange(timeRangeRef.current, false);
          }
        }, 700);
      }),
    ];

    return () => {
      releaseTraySubscriptions(unsubs);
      clearLogUsageDebounce();
    };
  }, [
    applyAppConfig,
    applyProxyStatusEvent,
    clearLogUsageDebounce,
    fetchLatestConfig,
    fetchUsageForRange,
    mountedRef,
    setInFlightCount,
    toNormalizedSessions,
  ]);
}

export function useTrayPopoverRuntime() {
  const isPrivacyMode = usePrivacyStore((s) => s.isPrivacyMode);

  const [activeTab, setActiveTab] = useState<TrayMainTab>(readInitialTab);
  const activeTabRef = useRef<TrayMainTab>(activeTab);
  const syncAllCoreStateRef = useRef<() => void>(() => {});

  const handleWindowSync = useCallback(() => {
    syncAllCoreStateRef.current();
  }, []);

  const { language, isDark, mountedRef } = useTrayWindowLifecycle({
    onSync: handleWindowSync,
    throttleMs: 500,
  });

  const core = useTrayCoreState({ mountedRef });
  const dispatch = useDispatchData();
  const usage = useUsageData(mountedRef);
  const sources = { core, dispatch, usage };
  const { fetchUsageForRange, timeRange, timeRangeRef } = usage;
  const syncAllCoreState = useSyncPopover(sources);
  syncAllCoreStateRef.current = () => {
    void syncAllCoreState(true, false);
  };

  useEffect(() => {
    void syncAllCoreState(false, false);
  }, [syncAllCoreState]);

  useEffect(() => {
    if (typeof document !== 'undefined' && document.visibilityState === 'hidden') return;
    void fetchUsageForRange(timeRange, false);
  }, [timeRange, fetchUsageForRange]);

  usePopoverEvents(sources, mountedRef, activeTabRef);

  const handleTabChange = useCallback(
    (nextTab: TrayMainTab) => {
      const previousTab = activeTabRef.current;
      activeTabRef.current = nextTab;
      if (
        nextTab !== previousTab &&
        nextTab === 'usage' &&
        (typeof document === 'undefined' || document.visibilityState !== 'hidden')
      ) {
        void fetchUsageForRange(timeRangeRef.current, false);
      }
      setActiveTab(nextTab);
      try {
        window.localStorage.setItem(TRAY_ACTIVE_TAB_STORAGE_KEY, nextTab);
      } catch {
        // 忽略存储写入异常
      }
    },
    [fetchUsageForRange]
  );
  return { language, isDark, isPrivacyMode, activeTab, handleTabChange, core, dispatch, usage };
}
