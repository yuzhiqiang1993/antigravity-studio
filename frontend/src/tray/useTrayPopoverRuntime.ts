import { useCallback, useEffect, useMemo, useRef, useState, type RefObject } from 'react';
import { StudioApi } from '../ipc/bindings';
import { StudioEvents } from '../ipc/events';
import { useUpdateStore } from '../stores/useUpdateStore';
import { normalizeTopologySessionsWithCache } from '../domain/topology/types';
import { useAccountStore } from '../stores/useAccountStore';
import { useInFlightSessionStore } from '../stores/useInFlightSessionStore';
import { useOverviewStore } from '../stores/useOverviewStore';
import { createLatestRequestGuard } from '../utils/latestRequestGuard';
import { usePrivacyStore } from '../stores/usePrivacyStore';
import type { AppConfig, UsageStats } from '../types';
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

function useDispatchData(config: AppConfig | null) {
  const accounts = useAccountStore((state) => state.accounts);
  const quotas = useAccountStore((state) => state.quotas);
  const hostActiveEmails = useOverviewStore((state) => state.hostActiveEmails);
  const recentLogs = useOverviewStore((state) => state.recentLogs);
  const sessions = useInFlightSessionStore((state) => state.activeSessions);
  const [startedAt] = useState(() => new Map<string, number>());
  const activeSessions = useMemo(
    () => normalizeTopologySessionsWithCache(sessions, startedAt, config),
    [sessions, startedAt, config],
  );
  return { accounts, quotas, hostActiveEmails, activeSessions, recentLogs };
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
  usage: ReturnType<typeof useUsageData>;
}

function useSyncPopover({ core, usage }: PopoverSources) {
  const { applySummaryBase, fetchLatestConfig } = core;
  const { fetchUsageForRange, timeRangeRef } = usage;
  const syncAllCoreState = useCallback(
    async (includeUsage = true, forceUsage = false) => {
      const accounts = useAccountStore.getState();
      const overview = useOverviewStore.getState();
      const tasks: Promise<unknown>[] = [
        StudioApi.getSummary().then(applySummaryBase).catch(() => {}),
        overview.fetchOverviewData(),
        overview.fetchHostActiveEmails().catch(() => {}),
        overview.fetchRecentLogs(),
        accounts.fetchAccounts(),
        accounts.fetchQuotas(),
        fetchLatestConfig(),
        useUpdateStore.getState().syncFromSnapshot().catch(() => {}),
      ];

      if (includeUsage) {
        tasks.push(fetchUsageForRange(timeRangeRef.current, forceUsage));
      }

      await Promise.all(tasks);
    },
    [applySummaryBase, fetchLatestConfig, fetchUsageForRange, timeRangeRef]
  );
  return syncAllCoreState;
}

function usePopoverEvents({ core, usage }: PopoverSources, mountedRef: RefObject<boolean>, activeTabRef: RefObject<TrayMainTab>) {
  const { applyAppConfig, applyProxyStatusEvent, setInFlightCount, fetchLatestConfig } = core;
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
        if (Array.isArray(nextAccounts)) useAccountStore.getState().applyAccountList(nextAccounts);
      }),
      StudioEvents.onQuotaUpdated((evt) => {
        if (isHidden() || !evt?.account_id || !evt?.quota) return;
        useAccountStore.getState().applyQuotaSnapshot(evt.account_id, evt.quota);
      }),
      StudioEvents.onHostActiveEmailsChanged((emails) => {
        if (isHidden()) return;
        if (emails && typeof emails === 'object') useOverviewStore.getState().setHostActiveEmails(emails);
      }),
      StudioEvents.onProxyStatusChanged((evt) => {
        if (isHidden()) return;
        applyProxyStatusEvent(evt);
      }),
      StudioEvents.onActiveSessions((sessions) => {
        if (isHidden() || !Array.isArray(sessions)) return;
        setInFlightCount(sessions.filter((s) => s && !s.is_retiring).length);
        useInFlightSessionStore.getState().setActiveSessions(sessions);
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
        useOverviewStore.getState().applyActivityLog(newLog);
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
  const dispatch = useDispatchData(core.appConfig);
  const usage = useUsageData(mountedRef);
  const sources = { core, usage };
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
