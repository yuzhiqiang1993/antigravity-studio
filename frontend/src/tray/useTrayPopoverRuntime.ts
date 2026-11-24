import { useCallback, useEffect, useRef, useState, type RefObject } from 'react';
import { StudioApi } from '../ipc/bindings';
import { StudioEvents } from '../ipc/events';
import type {
  UpdateCheckResult,
  UpdateDownloadState,
} from '../types/ipc';
import {
  normalizeTopologySessions,
  type TopologySession,
} from '../domain/topology/types';
import { RECENT_LOG_LIMIT, mergeRecentLogs } from '../utils/recentLogs';
import { createLatestRequestGuard } from '../utils/latestRequestGuard';
import { usePrivacyStore } from '../stores/usePrivacyStore';
import type {
  AccountInfo,
  AccountQuotaSnapshot,
  ActivityLog,
  AppConfig,
  UsageStats,
} from '../types';
import {
  TRAY_ACTIVE_TAB_STORAGE_KEY,
  type TrayMainTab,
  type TrayTimeRange,
} from './trayTokens';
import { useTrayCoreState } from './useTrayCoreState';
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
    const now = Date.now();
    const map = sessionStartMapRef.current;
    const activeIds = new Set<string>();
    const sessions = normalizeTopologySessions(rawList, (requestId, elapsedSeconds) => {
      const key = requestId || 'default';
      activeIds.add(key);
      const cached = map.get(key);
      if (cached !== undefined) return cached;
      const computed = now - Math.max(0, elapsedSeconds) * 1000;
      map.set(key, computed);
      return computed;
    });
    for (const k of Array.from(map.keys())) {
      if (!activeIds.has(k)) map.delete(k);
    }
    return sessions;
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

function useUpdateData() {
  const [updateRelease, setUpdateRelease] = useState<UpdateCheckResult | null>(null);
  const [updateDownloadState, setUpdateDownloadState] = useState<UpdateDownloadState>({
    status: 'idle',
    bytes_downloaded: 0,
    total_bytes: 0,
    progress_ratio: 0,
    speed_bytes_per_sec: 0,
  });
  return { updateRelease, setUpdateRelease, updateDownloadState, setUpdateDownloadState };
}

interface PopoverSources {
  core: ReturnType<typeof useTrayCoreState>;
  dispatch: ReturnType<typeof useDispatchData>;
  usage: ReturnType<typeof useUsageData>;
  update: ReturnType<typeof useUpdateData>;
}

function useSyncPopover({ core, dispatch, usage, update }: PopoverSources) {
  const { applySummaryBase, fetchLatestConfig } = core;
  const { setActiveSessions, toNormalizedSessions, setAccounts, setQuotas, setHostActiveEmails, fetchRecentDispatchLogs } = dispatch;
  const { fetchUsageForRange, timeRangeRef } = usage;
  const { setUpdateRelease, setUpdateDownloadState } = update;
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
        StudioApi.getUpdateSnapshot()
          .then((snapshot) => {
            if (!snapshot) return;
            setUpdateRelease(snapshot.release?.has_update ? snapshot.release : null);
            if (snapshot.download_state?.status) {
              setUpdateDownloadState(snapshot.download_state);
            }
          })
          .catch(() => {}),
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

function usePopoverEvents({ core, dispatch, usage, update }: PopoverSources, mountedRef: RefObject<boolean>, activeTabRef: RefObject<TrayMainTab>) {
  const { applyAppConfig, configSyncSeqRef, applyProxyStatusEvent, setInFlightCount, fetchLatestConfig } = core;
  const { setActiveSessions, toNormalizedSessions, setAccounts, setQuotas, setHostActiveEmails, setRecentLogs } = dispatch;
  const { fetchUsageForRange, timeRangeRef, clearLogUsageDebounce, logUsageDebounceRef } = usage;
  const { setUpdateRelease, setUpdateDownloadState } = update;
  useEffect(() => {
    const isHidden = () => typeof document !== 'undefined' && document.visibilityState === 'hidden';
    const unsubs: Array<() => void> = [
      StudioEvents.onConfigUpdated((nextCfg) => {
        if (!nextCfg) return;
        applyAppConfig(nextCfg as AppConfig, ++configSyncSeqRef.current);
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
        setUpdateRelease(info && info.has_update ? info : null);
      }),
      StudioEvents.onUpdateDownloadProgress((state) => {
        if (isHidden()) return;
        if (state && typeof state === 'object') setUpdateDownloadState(state);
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
      for (const off of unsubs) {
        try {
          off();
        } catch {
          // 忽略解绑异常
        }
      }
      clearLogUsageDebounce();
    };
  }, [
    applyAppConfig,
    applyProxyStatusEvent,
    clearLogUsageDebounce,
    configSyncSeqRef,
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
  const update = useUpdateData();
  const sources = { core, dispatch, usage, update };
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
  return { language, isDark, isPrivacyMode, activeTab, handleTabChange, core, dispatch, usage, update };
}
