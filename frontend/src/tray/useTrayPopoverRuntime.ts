import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { StudioApi } from '../ipc/bindings';
import { StudioEvents } from '../ipc/events';
import { useUpdateStore } from '../stores/useUpdateStore';
import { normalizeTopologySessionsWithCache } from '../domain/topology/types';
import { useAccountStore } from '../stores/useAccountStore';
import { useInFlightSessionStore } from '../stores/useInFlightSessionStore';
import { useOverviewStore } from '../stores/useOverviewStore';
import { UsageStatsController, usageQueryKey } from '../domain/usage/usageStatsController';
import { usePrivacyStore } from '../stores/usePrivacyStore';
import type { AppConfig } from '../types';
import {
  TRAY_ACTIVE_TAB_STORAGE_KEY,
  type TrayMainTab,
  type TrayTimeRange,
} from './trayTokens';
import { releaseTraySubscriptions, useTrayCoreState } from './useTrayCoreState';
import { isTrayDocumentHidden, useTrayWindowLifecycle } from './useTrayWindowLifecycle';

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

function useUsageData(activeTab: TrayMainTab) {
  const [timeRange, setTimeRange] = useState<TrayTimeRange>('today');
  const [controller] = useState(() => new UsageStatsController((query) =>
    StudioApi.getUsageStats(query.timeRange, query.custom, query.filter)
  ));
  const [view, setView] = useState(() => controller.getView());
  const current = useRef({ activeTab, timeRange });
  current.current = { activeTab, timeRange };
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const clearTimer = useCallback(() => {
    if (timer.current !== null) clearTimeout(timer.current);
    timer.current = null;
  }, []);

  const refreshUsage = useCallback(() => {
    clearTimer();
    if (current.current.activeTab !== 'usage' || isTrayDocumentHidden()) return;
    void controller.request({ timeRange: current.current.timeRange, custom: null, filter: null });
  }, [controller, clearTimer]);

  const scheduleUsageRefresh = useCallback(() => {
    if (current.current.activeTab !== 'usage') return;
    clearTimer();
    timer.current = setTimeout(refreshUsage, 700);
  }, [clearTimer, refreshUsage]);

  useEffect(() => {
    controller.connect(setView);
    return () => controller.dispose();
  }, [controller]);

  useEffect(() => {
    controller.setVisible(activeTab === 'usage');
    refreshUsage();
    return clearTimer;
  }, [activeTab, timeRange, controller, refreshUsage, clearTimer]);

  // 不在切换区间或读取失败后把上个范围的统计标成当前范围。
  const display = useMemo(() => {
    if (activeTab !== 'usage') return { usageStats: null, loadFailed: false };
    const key = usageQueryKey({ timeRange, custom: null, filter: null });
    return key === view.key
      ? { usageStats: view.stats, loadFailed: view.error !== null }
      : { usageStats: controller.peek(key), loadFailed: false };
  }, [activeTab, timeRange, controller, view]);
  return { timeRange, setTimeRange, ...display, refreshUsage, scheduleUsageRefresh };
}

function useSyncPopover({ applySummaryBase, fetchLatestConfig }: ReturnType<typeof useTrayCoreState>) {
  return useCallback(() => {
    const accounts = useAccountStore.getState();
    const overview = useOverviewStore.getState();
    void StudioApi.getSummary().then(applySummaryBase).catch(() => {});
    void overview.fetchOverviewData();
    void overview.fetchHostActiveEmails().catch(() => {});
    void overview.fetchRecentLogs();
    void accounts.fetchAccounts();
    void accounts.fetchQuotas();
    void fetchLatestConfig();
    void useUpdateStore.getState().syncFromSnapshot().catch(() => {});
  }, [applySummaryBase, fetchLatestConfig]);
}

function usePopoverEvents(core: ReturnType<typeof useTrayCoreState>, scheduleUsageRefresh: () => void) {
  const { applyAppConfig, applyProxyStatusEvent, setInFlightCount, fetchLatestConfig } = core;
  useEffect(() => {
    const unsubs: Array<() => void> = [
      StudioEvents.onConfigUpdated((nextCfg) => {
        if (!nextCfg) return;
        applyAppConfig(nextCfg);
      }),
      StudioEvents.onAccountListUpdated((nextAccounts) => {
        if (isTrayDocumentHidden()) return;
        if (Array.isArray(nextAccounts)) useAccountStore.getState().applyAccountList(nextAccounts);
      }),
      StudioEvents.onQuotaUpdated((evt) => {
        if (isTrayDocumentHidden() || !evt?.account_id || !evt?.quota) return;
        useAccountStore.getState().applyQuotaSnapshot(evt.account_id, evt.quota);
      }),
      StudioEvents.onHostActiveEmailsChanged((emails) => {
        if (isTrayDocumentHidden()) return;
        if (emails && typeof emails === 'object') useOverviewStore.getState().setHostActiveEmails(emails);
      }),
      StudioEvents.onProxyStatusChanged((evt) => {
        if (isTrayDocumentHidden()) return;
        applyProxyStatusEvent(evt);
      }),
      StudioEvents.onActiveSessions((sessions) => {
        if (isTrayDocumentHidden() || !Array.isArray(sessions)) return;
        setInFlightCount(sessions.filter((s) => s && !s.is_retiring).length);
        useInFlightSessionStore.getState().setActiveSessions(sessions);
      }),
      StudioEvents.onAccountPoolServingChanged(() => {
        if (isTrayDocumentHidden()) return;
        void fetchLatestConfig();
      }),
      StudioEvents.onUpdateAvailable((info) => {
        useUpdateStore.getState().applyEvent(info);
      }),
      StudioEvents.onUpdateDownloadProgress((state) => {
        if (isTrayDocumentHidden()) return;
        if (state?.status) useUpdateStore.getState().setDownloadState(state);
      }),
      StudioEvents.onActivityLogAppended((newLog) => {
        if (isTrayDocumentHidden()) return;
        useOverviewStore.getState().applyActivityLog(newLog);
        scheduleUsageRefresh();
      }),
    ];
    return () => releaseTraySubscriptions(unsubs);
  }, [applyAppConfig, applyProxyStatusEvent, fetchLatestConfig, setInFlightCount, scheduleUsageRefresh]);
}

export function useTrayPopoverRuntime() {
  const isPrivacyMode = usePrivacyStore((s) => s.isPrivacyMode);

  const [activeTab, setActiveTab] = useState<TrayMainTab>(readInitialTab);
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
  const usage = useUsageData(activeTab);
  const syncAllCoreState = useSyncPopover(core);
  syncAllCoreStateRef.current = () => {
    syncAllCoreState();
    usage.refreshUsage();
  };

  useEffect(syncAllCoreState, [syncAllCoreState]);
  usePopoverEvents(core, usage.scheduleUsageRefresh);

  const handleTabChange = useCallback(
    (nextTab: TrayMainTab) => {
      setActiveTab(nextTab);
      try {
        window.localStorage.setItem(TRAY_ACTIVE_TAB_STORAGE_KEY, nextTab);
      } catch {
        // 忽略存储写入异常
      }
    },
    []
  );
  return { language, isDark, isPrivacyMode, activeTab, handleTabChange, core, dispatch, usage };
}
