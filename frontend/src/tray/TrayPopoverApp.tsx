import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  ArrowUpCircle,
  CheckCircle2,
  Clock,
  Download,
  ExternalLink,
} from 'lucide-react';
import { StudioBrandMark } from '../components/StudioBrandMark';
import { StudioSegmented } from '../components/StudioSegmented';
import { StudioApi } from '../ipc/bindings';
import { StudioEvents } from '../ipc/events';
import type {
  UpdateCheckResult,
  UpdateDownloadState,
} from '../types/ipc';
import {
  getDownloadProgressInfo,
  getUpdateAssetPresentation,
} from '../utils/updatePresentation';
import {
  normalizeTopologySessions,
  type TopologySession,
} from '../domain/topology/types';
import { RECENT_LOG_LIMIT, mergeRecentLogs } from '../stores/useOverviewStore';
import { usePrivacyStore } from '../stores/usePrivacyStore';
import type {
  AccountInfo,
  AccountQuotaSnapshot,
  ActivityLog,
  AppConfig,
  UsageStats,
} from '../types';
import { TrayDispatchView } from './TrayDispatchView';
import { TrayUsageView } from './TrayUsageView';
import {
  TRAY_ACTIVE_TAB_STORAGE_KEY,
  getTrayCopy,
  type TrayMainTab,
  type TrayTimeRange,
} from './trayTokens';
import {
  TrayAmbientGlow,
  TrayFooterBar,
  TrayGatewayStatusPill,
} from './TrayShellChrome';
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

export const TrayPopoverApp: React.FC = () => {
  const isPrivacyMode = usePrivacyStore((s) => s.isPrivacyMode);

  const [activeTab, setActiveTab] = useState<TrayMainTab>(readInitialTab);
  const activeTabRef = useRef<TrayMainTab>(activeTab);
  const [timeRange, setTimeRange] = useState<TrayTimeRange>('today');

  const [accounts, setAccounts] = useState<AccountInfo[]>([]);
  const [quotas, setQuotas] = useState<Record<string, AccountQuotaSnapshot>>({});
  const [hostActiveEmails, setHostActiveEmails] = useState<Record<string, string>>({});
  const [activeSessions, setActiveSessions] = useState<TopologySession[]>([]);
  const [recentLogs, setRecentLogs] = useState<ActivityLog[]>([]);
  const sessionStartMapRef = useRef<Map<string, number>>(new Map());

  const [usageStats, setUsageStats] = useState<UsageStats | null>(null);
  const [usageLoading, setUsageLoading] = useState<boolean>(false);
  const usageReqSeqRef = useRef<number>(0);
  const timeRangeRef = useRef<TrayTimeRange>(timeRange);
  timeRangeRef.current = timeRange;

  const [updateRelease, setUpdateRelease] = useState<UpdateCheckResult | null>(null);
  const [updateDownloadState, setUpdateDownloadState] = useState<UpdateDownloadState>({
    status: 'idle',
    bytes_downloaded: 0,
    total_bytes: 0,
    progress_ratio: 0,
    speed_bytes_per_sec: 0,
  });

  const logUsageDebounceRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const syncAllCoreStateRef = useRef<() => void>(() => {});

  const handleWindowSync = useCallback(() => {
    syncAllCoreStateRef.current();
  }, []);

  const { language, isDark, mountedRef } = useTrayWindowLifecycle({
    onSync: handleWindowSync,
    throttleMs: 500,
  });

  const {
    proxyPort,
    inFlightCount,
    setInFlightCount,
    appConfig,
    configSyncSeqRef,
    relayConfig,
    lightweightMode,
    lightweightSaving,
    isOnline,
    applyAppConfig,
    fetchLatestConfig,
    applySummaryBase,
    applyProxyStatusEvent,
    handleToggleLightweight,
    handleQuitApp,
  } = useTrayCoreState({ mountedRef });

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

  const clearLogUsageDebounce = useCallback(() => {
    if (logUsageDebounceRef.current !== null) {
      clearTimeout(logUsageDebounceRef.current);
      logUsageDebounceRef.current = null;
    }
  }, []);

  const fetchUsageForRange = useCallback(
    async (targetRange: TrayTimeRange, forceRefresh = false) => {
      const seq = ++usageReqSeqRef.current;
      setUsageLoading(true);
      try {
        const result = forceRefresh
          ? await StudioApi.refreshUsageStats(targetRange, null, null)
          : await StudioApi.getUsageStats(targetRange, null, null);
        if (mountedRef.current && seq === usageReqSeqRef.current && result) {
          setUsageStats(result);
        }
      } catch (err) {
        console.warn('[TrayPopover] Failed to load usage stats:', err);
      } finally {
        if (mountedRef.current && seq === usageReqSeqRef.current) {
          setUsageLoading(false);
        }
      }
    },
    [mountedRef]
  );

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
  syncAllCoreStateRef.current = () => {
    void syncAllCoreState(true, false);
  };

  const copy = useMemo(() => getTrayCopy(language), [language]);

  useEffect(() => {
    void syncAllCoreState(false, false);
  }, [syncAllCoreState]);

  useEffect(() => {
    if (typeof document !== 'undefined' && document.visibilityState === 'hidden') return;
    void fetchUsageForRange(timeRange, false);
  }, [timeRange, fetchUsageForRange]);

  useEffect(() => {
    const unsubs: Array<() => void> = [
      StudioEvents.onConfigUpdated((nextCfg) => {
        if (!nextCfg) return;
        applyAppConfig(nextCfg as AppConfig, ++configSyncSeqRef.current);
      }),
      StudioEvents.onAccountListUpdated((nextAccounts) => {
        if (Array.isArray(nextAccounts)) setAccounts(nextAccounts);
      }),
      StudioEvents.onQuotaUpdated((evt) => {
        if (!evt?.account_id || !evt?.quota) return;
        setQuotas((prev) => ({ ...prev, [evt.account_id]: evt.quota }));
      }),
      StudioEvents.onHostActiveEmailsChanged((emails) => {
        if (emails && typeof emails === 'object') setHostActiveEmails(emails);
      }),
      StudioEvents.onProxyStatusChanged(applyProxyStatusEvent),
      StudioEvents.onActiveSessions((sessions) => {
        if (!Array.isArray(sessions)) return;
        setInFlightCount(sessions.filter((s) => s && !s.is_retiring).length);
        setActiveSessions(toNormalizedSessions(sessions));
      }),
      StudioEvents.onAccountPoolServingChanged(() => {
        void fetchLatestConfig();
      }),
      StudioEvents.onUpdateAvailable((info) => {
        setUpdateRelease(info && info.has_update ? info : null);
      }),
      StudioEvents.onUpdateDownloadProgress((state) => {
        if (state && typeof state === 'object') setUpdateDownloadState(state);
      }),
      StudioEvents.onActivityLogAppended((newLog) => {
        if (newLog && newLog.id && newLog.status_code !== 0) {
          setRecentLogs((prev) => mergeRecentLogs([newLog, ...prev]));
        }
        if (typeof document !== 'undefined' && document.visibilityState === 'hidden') return;
        clearLogUsageDebounce();
        logUsageDebounceRef.current = setTimeout(() => {
          logUsageDebounceRef.current = null;
          if (
            mountedRef.current &&
            activeTabRef.current === 'usage' &&
            (typeof document === 'undefined' || document.visibilityState !== 'hidden')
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

  const handleOpenMainWindow = useCallback(() => {
    void StudioApi.showWindow();
  }, []);

  const handleOpenUpdateDialog = useCallback(() => {
    void StudioApi.openUpdateDialog().catch(() => {
      void StudioApi.showWindow();
    });
  }, []);

  const updatePill = useMemo(() => {
    if (!updateRelease?.has_update) return null;
    const version = updateRelease.latest_version;
    const asset = getUpdateAssetPresentation(updateRelease, updateDownloadState);
    const downloading = updateDownloadState.status === 'downloading';
    const completed = updateDownloadState.status === 'completed' && asset.matchesDownload;

    if (downloading) {
      const progress = getDownloadProgressInfo(updateDownloadState);
      return {
        toneClass: 'studio-badge-active border hover:border-[var(--md-sys-color-primary)]',
        icon: <Download size={11} strokeWidth={2.2} className="shrink-0" />,
        label: progress.percent !== null ? `${progress.percent}%` : copy.footer.updateDownloading,
        title: copy.footer.updateDownloadingTooltip(version, progress.percent),
      };
    }

    if (completed) {
      const busy = inFlightCount > 0 && Boolean(updateRelease.can_auto_install);
      return {
        toneClass: busy
          ? 'studio-badge-warning border hover:border-[var(--studio-status-warning)]'
          : 'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] border border-[var(--md-sys-color-primary)] hover:brightness-105',
        icon: busy ? (
          <Clock size={11} strokeWidth={2.2} className="shrink-0" />
        ) : (
          <CheckCircle2 size={11} strokeWidth={2.2} className="shrink-0" />
        ),
        label: copy.footer.updateReady,
        title: copy.footer.updateReadyTooltip(version),
      };
    }

    return {
      toneClass: 'studio-badge-active border hover:border-[var(--md-sys-color-primary)]',
      icon: <ArrowUpCircle size={11} strokeWidth={2.2} className="shrink-0" />,
      label: `v${version}`,
      title: copy.footer.updateAvailableTooltip(version),
    };
  }, [copy.footer, inFlightCount, updateDownloadState, updateRelease]);

  return (
    <div className="tray-popover-root w-[368px] h-[600px] overflow-hidden flex flex-col select-none rounded-[18px] relative bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)] border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)]">
      <TrayAmbientGlow roundedClass="rounded-[18px]" />

      {/* 1. 一体化精简顶栏 Header */}
      <header className="relative z-10 px-3.5 pt-2.5 pb-2 flex items-center justify-between gap-2 shrink-0">
        <div className="flex items-center gap-2 min-w-0">
          <div className="flex items-center gap-1.5 min-w-0">
            <StudioBrandMark className="w-[18px] h-[18px] shrink-0" />
            <span className="text-[13.5px] font-semibold tracking-tight text-[var(--studio-text-primary)] truncate">
              Antigravity
            </span>
          </div>
          <TrayGatewayStatusPill
            isOnline={isOnline}
            proxyPort={proxyPort}
            inFlightCount={inFlightCount}
            offlineLabel={copy.header.offline}
            title={
              isOnline ? copy.header.gatewayTooltip(proxyPort, inFlightCount) : copy.header.offline
            }
          />
        </div>

        <div className="flex items-center justify-end shrink-0">
          <StudioSegmented<TrayMainTab>
            options={copy.mainTabs}
            value={activeTab}
            onChange={handleTabChange}
            size="xs"
            height={28}
            aria-label={copy.header.mainViewSwitchAria}
            className="rounded-lg shadow-2xs"
          />
        </div>
      </header>

      {/* 2. 核心业务只读观测视图 */}
      <main className="relative z-10 flex-1 min-h-0 flex flex-col">
        {activeTab === 'usage' ? (
          <TrayUsageView
            copy={copy}
            stats={usageStats}
            loading={usageLoading}
            isDark={isDark}
            timeRange={timeRange}
            onTimeRangeChange={setTimeRange}
          />
        ) : (
          <TrayDispatchView
            copy={copy}
            language={language}
            isDark={isDark}
            isPrivacy={isPrivacyMode}
            relayEnabled={relayConfig.enabled}
            strategy={relayConfig.strategy}
            candidateMinPercent={relayConfig.candidate_min_percent}
            excludedAccountIds={relayConfig.excluded_account_ids}
            hostActiveEmails={hostActiveEmails}
            accounts={accounts}
            quotas={quotas}
            activeSessions={activeSessions}
            recentLogs={recentLogs}
            appConfig={appConfig}
          />
        )}
      </main>

      {/* 3. 单行合并紧凑操作底栏 Footer */}
      <TrayFooterBar
        isDark={isDark}
        paddingClass="px-3.5"
        lightweightMode={lightweightMode}
        lightweightSaving={lightweightSaving}
        lightweightLabel={copy.footer.lightweightMode}
        lightweightHint={copy.footer.lightweightHint}
        onToggleLightweight={handleToggleLightweight}
        quitLabel={copy.footer.quit}
        onQuit={handleQuitApp}
        extraActions={
          <>
            {updatePill && (
              <button
                type="button"
                onClick={handleOpenUpdateDialog}
                title={updatePill.title}
                aria-label={updatePill.title}
                className={`inline-flex h-5 max-w-[112px] items-center gap-1 rounded-full px-2 font-mono text-[11px] font-bold tabular-nums transition-all cursor-pointer active:scale-95 ${updatePill.toneClass}`}
              >
                {updatePill.icon}
                <span className="truncate">{updatePill.label}</span>
              </button>
            )}

            <button
              type="button"
              onClick={handleOpenMainWindow}
              className="inline-flex items-center gap-1 px-2 py-1 rounded-lg text-[11.5px] font-medium transition-colors cursor-pointer text-[var(--studio-text-secondary)] hover:text-[var(--studio-icon-hover)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] whitespace-nowrap"
            >
              <ExternalLink size={12.5} strokeWidth={1.9} />
              <span>{copy.isEn ? 'Studio' : '主窗口'}</span>
            </button>
          </>
        }
      />
    </div>
  );
};

export default TrayPopoverApp;
