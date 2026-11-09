import React, { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import {
  ExternalLink,
  Feather,
  Power,
  RefreshCw,
  Settings,
} from 'lucide-react';
import { StudioBrandMark } from '../components/StudioBrandMark';
import { StudioSegmented } from '../components/StudioSegmented';
import { StudioSwitch } from '../components/StudioSwitch';
import { StudioApi } from '../ipc/bindings';
import { StudioEvents } from '../ipc/events';
import type {
  AccountPoolRelayConfig,
  CustomDateRange,
} from '../mygo';
import {
  normalizeTopologySessions,
  type TopologySession,
} from '../screens/Overview/types';
import { usePrivacyStore } from '../stores/usePrivacyStore';
import { useThemeStore } from '../stores/useThemeStore';
import { applyTheme } from '../theme/applyTheme';
import type {
  AccountInfo,
  AccountQuotaSnapshot,
  ActivityLog,
  AppConfig,
  UsageStats,
} from '../types';
import { DEFAULT_ACCOUNT_POOL_STRATEGY } from '../utils/accountPoolStrategy';
import { TrayDispatchView } from './TrayDispatchView';
import { TrayUsageView } from './TrayUsageView';
import {
  TRAY_ACTIVE_TAB_STORAGE_KEY,
  getTrayCopy,
  type TrayMainTab,
  type TrayTimeRange,
} from './trayTokens';

const DEFAULT_RELAY_CONFIG: AccountPoolRelayConfig = {
  enabled: true,
  strategy: DEFAULT_ACCOUNT_POOL_STRATEGY,
  excluded_account_ids: [],
  candidate_min_percent: 5,
  rate_limit_cooldown_seconds: 60,
};

const ALL_TIME_CUSTOM_RANGE: CustomDateRange = {
  start_date: '2020-01-01',
  end_date: '',
  start_time: '',
  end_time: '',
  follow_now: true,
};

const TRAY_RECENT_LOG_LIMIT = 20;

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

function mergeRecentLogs(logs: ActivityLog[]): ActivityLog[] {
  return [
    ...new Map(
      logs
        .filter((log) => log && log.id && log.status_code !== 0)
        .map((log) => [log.id, log])
    ).values(),
  ]
    .sort((a, b) => b.timestamp - a.timestamp)
    .slice(0, TRAY_RECENT_LOG_LIMIT);
}

function enforceTransparentViewport(): void {
  if (typeof document === 'undefined') return;
  document.documentElement.style.setProperty('background', 'transparent', 'important');
  document.documentElement.style.setProperty('background-color', 'transparent', 'important');
  document.body.style.setProperty('background', 'transparent', 'important');
  document.body.style.setProperty('background-color', 'transparent', 'important');
  document.body.style.overflow = 'hidden';
}

export const TrayPopoverApp: React.FC = () => {
  const themeMode = useThemeStore((s) => s.themeMode);
  const palette = useThemeStore((s) => s.palette);
  const language = useThemeStore((s) => s.language);
  const isPrivacyMode = usePrivacyStore((s) => s.isPrivacyMode);
  const copy = useMemo(() => getTrayCopy(language), [language]);

  const [systemPrefersDark, setSystemPrefersDark] = useState<boolean>(() => {
    if (typeof window === 'undefined' || !window.matchMedia) return false;
    return window.matchMedia('(prefers-color-scheme: dark)').matches;
  });

  const isDark =
    themeMode === 'dark' || (themeMode === 'system' && systemPrefersDark);

  const [activeTab, setActiveTab] = useState<TrayMainTab>(readInitialTab);
  const [timeRange, setTimeRange] = useState<TrayTimeRange>('today');

  // 网关与在途状态（纯只读观测）
  const [proxyRunning, setProxyRunning] = useState<boolean>(false);
  const proxyRunningRef = useRef<boolean>(false);
  const [proxyPort, setProxyPort] = useState<number>(8321);
  const [inFlightCount, setInFlightCount] = useState<number>(0);

  // 只读配置、账号池、宿主邮箱与最近调度记录流
  const [appConfig, setAppConfig] = useState<AppConfig | null>(null);
  const [lightweightMode, setLightweightMode] = useState<boolean>(false);
  const [lightweightSaving, setLightweightSaving] = useState<boolean>(false);
  const [relayConfig, setRelayConfig] = useState<AccountPoolRelayConfig>(DEFAULT_RELAY_CONFIG);
  const [accounts, setAccounts] = useState<AccountInfo[]>([]);
  const [quotas, setQuotas] = useState<Record<string, AccountQuotaSnapshot>>({});
  const [hostActiveEmails, setHostActiveEmails] = useState<Record<string, string>>({});
  const [activeSessions, setActiveSessions] = useState<TopologySession[]>([]);
  const [recentLogs, setRecentLogs] = useState<ActivityLog[]>([]);
  const sessionStartMapRef = useRef<Map<string, number>>(new Map());

  // 用量统计状态
  const [usageStats, setUsageStats] = useState<UsageStats | null>(null);
  const [usageLoading, setUsageLoading] = useState<boolean>(false);
  const usageReqSeqRef = useRef<number>(0);
  const timeRangeRef = useRef<TrayTimeRange>(timeRange);
  timeRangeRef.current = timeRange;

  // 顶栏手动刷新状态与防抖引用
  const [isManualRefreshing, setIsManualRefreshing] = useState<boolean>(false);
  const logUsageDebounceRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const lastVisibilitySyncAtRef = useRef<number>(0);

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

  // 1. 保持 macOS 悬浮面板四角完全透明无白边漏底
  useLayoutEffect(() => {
    const html = document.documentElement;
    const body = document.body;
    const prevHtmlBg = html.style.getPropertyValue('background');
    const prevHtmlBgPriority = html.style.getPropertyPriority('background');
    const prevHtmlBgColor = html.style.getPropertyValue('background-color');
    const prevHtmlBgColorPriority = html.style.getPropertyPriority('background-color');
    const prevBodyBg = body.style.getPropertyValue('background');
    const prevBodyBgPriority = body.style.getPropertyPriority('background');
    const prevBodyBgColor = body.style.getPropertyValue('background-color');
    const prevBodyBgColorPriority = body.style.getPropertyPriority('background-color');
    const prevOverflow = body.style.overflow;

    enforceTransparentViewport();

    return () => {
      if (prevHtmlBg) html.style.setProperty('background', prevHtmlBg, prevHtmlBgPriority);
      else html.style.removeProperty('background');
      if (prevHtmlBgColor) {
        html.style.setProperty('background-color', prevHtmlBgColor, prevHtmlBgColorPriority);
      } else {
        html.style.removeProperty('background-color');
      }
      if (prevBodyBg) body.style.setProperty('background', prevBodyBg, prevBodyBgPriority);
      else body.style.removeProperty('background');
      if (prevBodyBgColor) {
        body.style.setProperty('background-color', prevBodyBgColor, prevBodyBgColorPriority);
      } else {
        body.style.removeProperty('background-color');
      }
      body.style.overflow = prevOverflow;
    };
  }, []);

  // 2. 初始化主题并实时响应系统深浅色与 palette 变化
  useEffect(() => {
    void useThemeStore.getState().initTheme().finally(() => {
      enforceTransparentViewport();
    });
  }, []);

  useEffect(() => {
    applyTheme(themeMode, palette);
    enforceTransparentViewport();
  }, [themeMode, palette, systemPrefersDark]);

  useEffect(() => {
    if (typeof window === 'undefined' || !window.matchMedia) return;
    const mql = window.matchMedia('(prefers-color-scheme: dark)');
    const onChange = (e: MediaQueryListEvent) => {
      setSystemPrefersDark(e.matches);
      const st = useThemeStore.getState();
      applyTheme(st.themeMode, st.palette);
      enforceTransparentViewport();
    };
    mql.addEventListener('change', onChange);
    return () => mql.removeEventListener('change', onChange);
  }, []);

  const applyAppConfig = useCallback((cfg: AppConfig | null | undefined) => {
    if (!cfg) return;
    setAppConfig(cfg);
    setLightweightMode(Boolean(cfg.lightweight_mode));
    if (cfg.account_pool_relay_config) {
      setRelayConfig(cfg.account_pool_relay_config);
    }
    const cfgPort = cfg.go_proxy_port || cfg.proxy_port;
    if (!proxyRunningRef.current && typeof cfgPort === 'number' && cfgPort > 0) {
      setProxyPort(cfgPort);
    }
  }, []);

  const fetchLatestConfig = useCallback(async () => {
    try {
      const cfg = await StudioApi.getConfig();
      if (cfg) {
        useThemeStore.getState().syncFromConfig(cfg);
        enforceTransparentViewport();
        applyAppConfig(cfg);
      }
    } catch {
      // 忽略轻量配置查询异常
    }
  }, [applyAppConfig]);

  const fetchUsageForRange = useCallback(
    async (targetRange: TrayTimeRange, forceRefresh = false) => {
      const seq = ++usageReqSeqRef.current;
      setUsageLoading(true);
      try {
        const isAll = targetRange === 'all';
        const queryRange = isAll ? 'custom' : targetRange;
        const customArg = isAll ? ALL_TIME_CUSTOM_RANGE : null;
        const result = forceRefresh
          ? await StudioApi.refreshUsageStats(queryRange, customArg, null)
          : await StudioApi.getUsageStats(queryRange, customArg, null);
        if (seq === usageReqSeqRef.current && result) {
          setUsageStats(result);
        }
      } catch (err) {
        console.warn('[TrayPopover] Failed to load usage stats:', err);
      } finally {
        if (seq === usageReqSeqRef.current) {
          setUsageLoading(false);
        }
      }
    },
    []
  );

  const fetchRecentDispatchLogs = useCallback(async () => {
    try {
      const snapshot = await StudioApi.getRecentLogs(TRAY_RECENT_LOG_LIMIT);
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
          .then((summary) => {
            if (!summary) return;
            const running = Boolean(summary.is_running);
            proxyRunningRef.current = running;
            setProxyRunning(running);
            if (typeof summary.proxy_port === 'number' && summary.proxy_port > 0) {
              setProxyPort(summary.proxy_port);
            }
            if (typeof summary.active_reqs === 'number') {
              setInFlightCount(Math.max(0, summary.active_reqs));
            }
          })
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
        fetchRecentDispatchLogs(),
      ];

      if (includeUsage) {
        tasks.push(fetchUsageForRange(timeRangeRef.current, forceUsage));
      }

      await Promise.all(tasks);
    },
    [
      fetchLatestConfig,
      fetchRecentDispatchLogs,
      fetchUsageForRange,
      toNormalizedSessions,
    ]
  );

  // 初次挂载拉取核心数据（不含用量，用量由下方 timeRange effect 统一触发，避免首屏双拉）
  useEffect(() => {
    void syncAllCoreState(false, false);
  }, [syncAllCoreState]);

  // 切换时间范围时立即拉取对应统计
  useEffect(() => {
    if (typeof document !== 'undefined' && document.visibilityState === 'hidden') return;
    void fetchUsageForRange(timeRange, false);
  }, [timeRange, fetchUsageForRange]);

  // 3. 可见性与焦点节能同步（500ms 节流）
  useEffect(() => {
    const triggerVisibleSync = () => {
      if (typeof document !== 'undefined' && document.visibilityState === 'hidden') {
        return;
      }
      const now = Date.now();
      if (now - lastVisibilitySyncAtRef.current < 500) {
        return;
      }
      lastVisibilitySyncAtRef.current = now;
      void syncAllCoreState(true, false);
    };

    const onVisibilityChange = () => {
      if (document.visibilityState === 'visible') {
        triggerVisibleSync();
      }
    };

    document.addEventListener('visibilitychange', onVisibilityChange);
    window.addEventListener('focus', triggerVisibleSync);
    return () => {
      document.removeEventListener('visibilitychange', onVisibilityChange);
      window.removeEventListener('focus', triggerVisibleSync);
    };
  }, [syncAllCoreState]);

  // 4. 实时事件总线订阅（隐藏时跳过重型 Usage 查询）
  useEffect(() => {
    const unsubs: Array<() => void> = [];

    unsubs.push(
      StudioEvents.onConfigUpdated((nextCfg) => {
        if (!nextCfg) return;
        useThemeStore.getState().syncFromConfig(nextCfg as AppConfig);
        enforceTransparentViewport();
        applyAppConfig(nextCfg as AppConfig);
      })
    );

    unsubs.push(
      StudioEvents.onAccountListUpdated((nextAccounts) => {
        if (Array.isArray(nextAccounts)) {
          setAccounts(nextAccounts);
        }
      })
    );

    unsubs.push(
      StudioEvents.onQuotaUpdated((evt) => {
        if (!evt?.account_id || !evt?.quota) return;
        setQuotas((prev) => ({
          ...prev,
          [evt.account_id]: evt.quota,
        }));
      })
    );

    unsubs.push(
      StudioEvents.onHostActiveEmailsChanged((emails) => {
        if (emails && typeof emails === 'object') {
          setHostActiveEmails(emails);
        }
      })
    );

    unsubs.push(
      StudioEvents.onProxyStatusChanged((evt) => {
        if (!evt) return;
        const raw = evt as { isRunning?: boolean; is_running?: boolean; port?: number };
        const running = Boolean(raw.is_running ?? raw.isRunning);
        proxyRunningRef.current = running;
        setProxyRunning(running);
        if (typeof raw.port === 'number' && raw.port > 0) {
          setProxyPort(raw.port);
        }
      })
    );

    unsubs.push(
      StudioEvents.onActiveSessions((sessions) => {
        if (!Array.isArray(sessions)) return;
        const activeCount = sessions.filter((s) => s && !s.is_retiring).length;
        setInFlightCount(activeCount);
        setActiveSessions(toNormalizedSessions(sessions));
      })
    );

    unsubs.push(
      StudioEvents.onAccountPoolServingChanged(() => {
        void fetchLatestConfig();
      })
    );

    unsubs.push(
      StudioEvents.onActivityLogAppended((newLog) => {
        if (newLog && newLog.id && newLog.status_code !== 0) {
          setRecentLogs((prev) => mergeRecentLogs([newLog, ...prev]));
        }
        // 面板隐藏时零开销跳过重拉 Usage 统计，等下次点开面板时由 visibilitychange 秒刷
        if (typeof document !== 'undefined' && document.visibilityState === 'hidden') {
          return;
        }
        if (logUsageDebounceRef.current) {
          clearTimeout(logUsageDebounceRef.current);
        }
        logUsageDebounceRef.current = setTimeout(() => {
          logUsageDebounceRef.current = null;
          if (typeof document === 'undefined' || document.visibilityState !== 'hidden') {
            void fetchUsageForRange(timeRangeRef.current, false);
          }
        }, 700);
      })
    );

    return () => {
      for (const off of unsubs) {
        try {
          off();
        } catch {
          // 忽略解绑异常
        }
      }
      if (logUsageDebounceRef.current) {
        clearTimeout(logUsageDebounceRef.current);
        logUsageDebounceRef.current = null;
      }
    };
  }, [applyAppConfig, fetchLatestConfig, fetchUsageForRange, toNormalizedSessions]);

  const handleTabChange = useCallback((nextTab: TrayMainTab) => {
    setActiveTab(nextTab);
    try {
      window.localStorage.setItem(TRAY_ACTIVE_TAB_STORAGE_KEY, nextTab);
    } catch {
      // 忽略存储写入异常
    }
  }, []);

  const handleManualHeaderRefresh = useCallback(async () => {
    if (isManualRefreshing) return;
    setIsManualRefreshing(true);
    try {
      await syncAllCoreState(true, true);
    } finally {
      setIsManualRefreshing(false);
    }
  }, [isManualRefreshing, syncAllCoreState]);

  const handleToggleLightweight = useCallback(
    async (nextEnabled: boolean) => {
      if (lightweightSaving) return;
      const prev = lightweightMode;
      setLightweightMode(nextEnabled);
      setLightweightSaving(true);
      try {
        await StudioApi.setLightweightMode(nextEnabled);
      } catch {
        setLightweightMode(prev);
      } finally {
        setLightweightSaving(false);
      }
    },
    [lightweightMode, lightweightSaving]
  );

  const handleOpenMainWindow = useCallback(() => {
    void StudioApi.showWindow();
  }, []);

  const handleQuitApp = useCallback(() => {
    void StudioApi.quitApp();
  }, []);

  const isOnline = proxyRunning && proxyPort > 0;

  return (
    <div className="w-[368px] h-[600px] overflow-hidden flex flex-col select-none rounded-[18px] relative bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)] border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)]">
      {/* Studio 标志性顶部主题环境柔光 */}
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-0 rounded-[18px]"
        style={{
          backgroundImage:
            'radial-gradient(120% 48% at 50% -8%, color-mix(in srgb, var(--md-sys-color-primary) 12%, transparent), transparent 72%)',
        }}
      />

      {/* 1. 一体化精简顶栏 Header（Logo/网关状态 + 居中 Tab 分段器 + 右侧操作） */}
      <header className="relative z-10 px-3.5 pt-3 pb-2 grid grid-cols-[auto_1fr_auto] items-center gap-2 shrink-0">
        {/* 左侧：BrandMark + 极简网关状态胶囊 */}
        <div className="flex items-center gap-1.5 min-w-0">
          <StudioBrandMark className="w-[18px] h-[18px] shrink-0" />
          <span
            title={isOnline ? copy.header.gatewayTooltip(proxyPort, inFlightCount) : copy.header.offline}
            className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-full text-[11px] font-medium tabular-nums cursor-default select-none whitespace-nowrap shrink-0"
            style={{
              background: isOnline
                ? 'color-mix(in srgb, var(--md-sys-color-surface-variant) 75%, transparent)'
                : 'color-mix(in srgb, var(--md-sys-color-error-container) 65%, transparent)',
              border:
                '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 48%, transparent)',
            }}
          >
            <span
              className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                isOnline
                  ? inFlightCount > 0
                    ? 'bg-[#10B981] animate-pulse'
                    : 'bg-[#10B981]'
                  : 'bg-[#EF4444]'
              }`}
            />
            {isOnline ? (
              <>
                <span className="text-[var(--studio-text-secondary)] font-mono">:{proxyPort}</span>
                {inFlightCount > 0 && (
                  <span
                    className="ml-0.5 px-1 py-[0.5px] rounded-full text-[9.5px] font-semibold font-mono"
                    style={{
                      background:
                        'color-mix(in srgb, var(--md-sys-color-primary) 14%, transparent)',
                      color: 'var(--studio-text-accent)',
                    }}
                  >
                    {inFlightCount}
                  </span>
                )}
              </>
            ) : (
              <span style={{ color: 'var(--md-sys-color-error)' }}>{copy.header.offline}</span>
            )}
          </span>
        </div>

        {/* 中间：居中嵌入式 Tab 分段器（彻底省去独立一行 44px 空间） */}
        <div className="flex justify-center min-w-0">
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

        {/* 右侧：刷新 + 主窗口/设置 */}
        <div className="flex items-center gap-0.5 justify-end shrink-0">
          <button
            type="button"
            title={copy.header.refreshTitle}
            aria-label={copy.header.refreshTitle}
            onClick={handleManualHeaderRefresh}
            className="w-7 h-7 rounded-lg inline-flex items-center justify-center transition-colors cursor-pointer text-[var(--studio-icon-muted)] hover:text-[var(--studio-icon-hover)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)]"
          >
            <RefreshCw
              size={14}
              strokeWidth={1.75}
              className={isManualRefreshing ? 'animate-spin' : ''}
            />
          </button>
          <button
            type="button"
            title={copy.header.openSettingsTitle}
            aria-label={copy.header.openSettingsTitle}
            onClick={handleOpenMainWindow}
            className="w-7 h-7 rounded-lg inline-flex items-center justify-center transition-colors cursor-pointer text-[var(--studio-icon-muted)] hover:text-[var(--studio-icon-hover)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)]"
          >
            <Settings size={14.5} strokeWidth={1.75} />
          </button>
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

      {/* 3. 底部双层操作栏 Footer（轻量模式 | 打开主窗口 & 退出） */}
      <footer className="relative z-10 shrink-0">
        {/* 第一行：轻量模式开关栏 */}
        <div
          className="px-3.5 py-1.5 border-t flex items-center justify-between gap-3"
          style={{
            borderColor:
              'color-mix(in srgb, var(--md-sys-color-outline-variant) 52%, transparent)',
          }}
        >
          <button
            type="button"
            title={copy.footer.lightweightHint}
            disabled={lightweightSaving}
            onClick={() => {
              void handleToggleLightweight(!lightweightMode);
            }}
            className="inline-flex items-center gap-2 min-w-0 cursor-pointer disabled:cursor-not-allowed disabled:opacity-50"
          >
            <Feather
              size={14}
              strokeWidth={1.75}
              className="shrink-0 transition-colors"
              style={{
                color: lightweightMode
                  ? 'var(--studio-text-accent)'
                  : 'var(--studio-icon-muted)',
              }}
            />
            <span className="text-[12px] font-medium text-[var(--studio-text-primary)] truncate">
              {copy.footer.lightweightMode}
            </span>
          </button>

          <StudioSwitch
            checked={lightweightMode}
            disabled={lightweightSaving}
            onChange={handleToggleLightweight}
            size="md"
          />
        </div>

        {/* 第二行：窗口控制栏 */}
        <div
          className="px-3.5 py-1.5 border-t flex items-center justify-between gap-2"
          style={{
            borderColor:
              'color-mix(in srgb, var(--md-sys-color-outline-variant) 52%, transparent)',
          }}
        >
          <button
            type="button"
            onClick={handleOpenMainWindow}
            className="inline-flex items-center gap-1.5 px-2 py-0.5 -ml-1.5 rounded-lg text-[12px] font-medium transition-colors cursor-pointer text-[var(--studio-text-secondary)] hover:text-[var(--studio-icon-hover)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] whitespace-nowrap"
          >
            <ExternalLink size={13.5} strokeWidth={1.75} />
            <span>{copy.footer.openMainWindow}</span>
          </button>

          <button
            type="button"
            onClick={handleQuitApp}
            className="inline-flex items-center gap-1 px-2 py-0.5 -mr-1.5 rounded-lg text-[12px] font-medium transition-colors cursor-pointer text-[var(--studio-text-muted)] hover:text-[var(--md-sys-color-error)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-error)_10%,transparent)] whitespace-nowrap"
          >
            <Power size={13.5} strokeWidth={1.75} />
            <span>{copy.footer.quit}</span>
          </button>
        </div>
      </footer>
    </div>
  );
};

export default TrayPopoverApp;
