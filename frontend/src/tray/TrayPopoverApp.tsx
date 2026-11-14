import React, { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import {
  ExternalLink,
  Feather,
  Power,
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
  model_dispatch_enabled: false,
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
  const activeTabRef = useRef<TrayMainTab>(activeTab);
  const [timeRange, setTimeRange] = useState<TrayTimeRange>('today');

  // 网关与在途状态（纯只读观测）
  const [proxyRunning, setProxyRunning] = useState<boolean>(false);
  const proxyRunningRef = useRef<boolean>(false);
  const [proxyPort, setProxyPort] = useState<number>(8321);
  const [inFlightCount, setInFlightCount] = useState<number>(0);

  // 只读配置、账号池、宿主邮箱与最近调度记录流
  const [appConfig, setAppConfig] = useState<AppConfig | null>(null);
  const appConfigRef = useRef<AppConfig | null>(null);
  const configSyncSeqRef = useRef<number>(0);
  const appliedConfigSeqRef = useRef<number>(0);
  const mountedRef = useRef<boolean>(false);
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

  // 防抖与同步时钟引用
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
    mountedRef.current = true;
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
      mountedRef.current = false;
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

  // 2. 先应用本地主题；配置读取成功后由 applyAppConfig 同步主题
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

  const applyAppConfig = useCallback((cfg: AppConfig | null | undefined, seq: number) => {
    if (!cfg || !mountedRef.current) return;
    // 版本优先；同版本按请求发起或事件到达顺序防止旧快照回写。
    const revision = cfg.config_revision ?? 0;
    const currentRevision = appConfigRef.current?.config_revision ?? 0;
    if (revision < currentRevision || (revision === currentRevision && seq < appliedConfigSeqRef.current)) return;
    appConfigRef.current = cfg;
    appliedConfigSeqRef.current = seq;
    useThemeStore.getState().syncFromConfig(cfg);
    enforceTransparentViewport();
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
    const seq = ++configSyncSeqRef.current;
    try {
      const cfg = await StudioApi.getConfig();
      applyAppConfig(cfg, seq);
    } catch {
      // 忽略轻量配置查询异常
    }
  }, [applyAppConfig]);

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
        const isAll = targetRange === 'all';
        const queryRange = isAll ? 'custom' : targetRange;
        const customArg = isAll ? ALL_TIME_CUSTOM_RANGE : null;
        const result = forceRefresh
          ? await StudioApi.refreshUsageStats(queryRange, customArg, null)
          : await StudioApi.getUsageStats(queryRange, customArg, null);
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
      } else {
        lastVisibilitySyncAtRef.current = 0;
      }
    };

    const onBlur = () => { lastVisibilitySyncAtRef.current = 0; };
    document.addEventListener('visibilitychange', onVisibilityChange);
    window.addEventListener('focus', triggerVisibleSync);
    window.addEventListener('blur', onBlur);
    return () => {
      document.removeEventListener('visibilitychange', onVisibilityChange);
      window.removeEventListener('focus', triggerVisibleSync);
      window.removeEventListener('blur', onBlur);
    };
  }, [syncAllCoreState]);

  // 4. 实时事件总线订阅（可见时防抖，仅用量页查询统计）
  useEffect(() => {
    const unsubs: Array<() => void> = [];

    unsubs.push(
      StudioEvents.onConfigUpdated((nextCfg) => {
        if (!nextCfg) return;
        applyAppConfig(nextCfg as AppConfig, ++configSyncSeqRef.current);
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
        if (typeof document !== 'undefined' && document.visibilityState === 'hidden') {
          return;
        }
        clearLogUsageDebounce();
        logUsageDebounceRef.current = setTimeout(() => {
          logUsageDebounceRef.current = null;
          if (mountedRef.current && activeTabRef.current === 'usage' &&
              (typeof document === 'undefined' || document.visibilityState !== 'hidden')) {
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
      clearLogUsageDebounce();
    };
  }, [applyAppConfig, clearLogUsageDebounce, fetchLatestConfig, fetchUsageForRange, toNormalizedSessions]);

  const handleTabChange = useCallback((nextTab: TrayMainTab) => {
    const previousTab = activeTabRef.current;
    activeTabRef.current = nextTab;
    if (nextTab !== previousTab && nextTab === 'usage' &&
        (typeof document === 'undefined' || document.visibilityState !== 'hidden')) {
      void fetchUsageForRange(timeRangeRef.current, false);
    }
    setActiveTab(nextTab);
    try {
      window.localStorage.setItem(TRAY_ACTIVE_TAB_STORAGE_KEY, nextTab);
    } catch {
      // 忽略存储写入异常
    }
  }, [fetchUsageForRange]);

  const handleToggleLightweight = useCallback(
    async (nextEnabled: boolean) => {
      if (lightweightSaving) return;
      const prev = lightweightMode;
      setLightweightMode(nextEnabled);
      setLightweightSaving(true);
      try {
        await StudioApi.setLightweightMode(nextEnabled);
      } catch {
        setLightweightMode(appConfigRef.current?.lightweight_mode ?? prev);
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
    <div className="tray-popover-root w-[368px] h-[600px] overflow-hidden flex flex-col select-none rounded-[18px] relative bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)] border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)]">
      {/* Studio 标志性顶部主题环境柔光 */}
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-0 rounded-[18px]"
        style={{
          backgroundImage:
            'radial-gradient(120% 48% at 50% -8%, color-mix(in srgb, var(--md-sys-color-primary) 12%, transparent), transparent 72%)',
        }}
      />

      {/* 1. 一体化精简顶栏 Header（左侧品牌与网关状态 + 右侧视图分段器，全列双端对齐） */}
      <header className="relative z-10 px-3.5 pt-3 pb-2 flex items-center justify-between gap-2 shrink-0">
        {/* 左侧：品牌标识 + 品牌名 + 网关状态微章 */}
        <div className="flex items-center gap-2 min-w-0">
          <div className="flex items-center gap-1.5 min-w-0">
            <StudioBrandMark className="w-[18px] h-[18px] shrink-0" />
            <span className="text-[13.5px] font-semibold tracking-tight text-[var(--studio-text-primary)] truncate">
              Antigravity
            </span>
          </div>
          <span
            title={isOnline ? copy.header.gatewayTooltip(proxyPort, inFlightCount) : copy.header.offline}
            className="inline-flex items-center gap-1.5 pl-2 pr-1.5 py-0.5 rounded-full text-[10.5px] font-medium tabular-nums cursor-default select-none whitespace-nowrap shrink-0"
            style={{
              background: isOnline
                ? 'color-mix(in srgb, var(--md-sys-color-surface-variant) 64%, var(--md-sys-color-surface))'
                : 'color-mix(in srgb, var(--md-sys-color-error-container) 65%, transparent)',
              border:
                '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)',
            }}
          >
            <span
              className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                isOnline && inFlightCount > 0 ? 'studio-dot-gentle' : ''
              }`}
              style={{
                backgroundColor: isOnline
                  ? 'var(--studio-badge-success-dot, #065F46)'
                  : 'var(--studio-badge-error-dot, #B91C1C)',
              }}
            />
            {isOnline ? (
              <>
                <span className="text-[var(--studio-text-secondary)] font-semibold tracking-tight tabular-nums">
                  :{proxyPort}
                </span>
                {inFlightCount > 0 && (
                  <span
                    className="px-1.5 py-[0.5px] rounded-full text-[9.5px] font-bold tabular-nums"
                    style={{
                      background: 'var(--studio-badge-active-bg)',
                      color: 'var(--studio-badge-active-fg)',
                    }}
                  >
                    {inFlightCount}
                  </span>
                )}
              </>
            ) : (
              <span className="pr-0.5" style={{ color: 'var(--studio-text-error)' }}>
                {copy.header.offline}
              </span>
            )}
          </span>
        </div>

        {/* 右侧：视图切换分段器（与下方筛选器右边缘严格对齐） */}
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

      {/* 3. 底部双层操作栏 Footer（轻量模式 | 打开主窗口 & 退出） */}
      <footer
        className="relative z-10 shrink-0"
        style={{
          background: isDark
            ? 'color-mix(in srgb, var(--md-sys-color-surface-container-low) 65%, transparent)'
            : 'color-mix(in srgb, var(--md-sys-color-surface-variant) 22%, var(--md-sys-color-surface))',
        }}
      >
        {/* 第一行：轻量模式开关栏 */}
        <div
          className="px-3.5 py-1.5 border-t flex items-center justify-between gap-3"
          style={{
            borderColor:
              'color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)',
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
            <span
              className="w-5 h-5 rounded-md inline-flex items-center justify-center shrink-0 transition-colors"
              style={{
                background: lightweightMode
                  ? 'color-mix(in srgb, var(--md-sys-color-primary) 16%, transparent)'
                  : isDark
                    ? 'rgba(255,255,255,0.06)'
                    : 'rgba(15,23,42,0.05)',
              }}
            >
              <Feather
                size={12.5}
                strokeWidth={2}
                className="shrink-0 transition-colors"
                style={{
                  color: lightweightMode
                    ? 'var(--studio-text-accent)'
                    : 'var(--studio-text-secondary)',
                }}
              />
            </span>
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
              'color-mix(in srgb, var(--md-sys-color-outline-variant) 38%, transparent)',
          }}
        >
          <button
            type="button"
            onClick={handleOpenMainWindow}
            className="inline-flex items-center gap-1.5 px-2 py-0.5 -ml-1.5 rounded-lg text-[12px] font-medium transition-colors cursor-pointer text-[var(--studio-text-secondary)] hover:text-[var(--studio-icon-hover)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] whitespace-nowrap"
          >
            <ExternalLink size={13.5} strokeWidth={1.85} />
            <span>{copy.footer.openMainWindow}</span>
          </button>

          <button
            type="button"
            onClick={handleQuitApp}
            className="inline-flex items-center gap-1 px-2 py-0.5 -mr-1.5 rounded-lg text-[12px] font-medium transition-colors cursor-pointer text-[var(--studio-text-muted)] hover:text-[var(--md-sys-color-error)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-error)_10%,transparent)] whitespace-nowrap"
          >
            <Power size={13.5} strokeWidth={1.85} />
            <span>{copy.footer.quit}</span>
          </button>
        </div>
      </footer>
    </div>
  );
};

export default TrayPopoverApp;
