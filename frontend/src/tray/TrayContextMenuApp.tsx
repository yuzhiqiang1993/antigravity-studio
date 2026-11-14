import React, { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import {
  Check,
  ChevronRight,
  ExternalLink,
  EyeOff,
  Feather,
  Layers,
  LayoutGrid,
  Power,
} from 'lucide-react';
import { StudioBrandMark } from '../components/StudioBrandMark';
import { StudioSwitch } from '../components/StudioSwitch';
import { StudioTooltip } from '../components/StudioTooltip';
import { StudioApi } from '../ipc/bindings';
import { StudioEvents } from '../ipc/events';
import type { AccountPoolRelayConfig } from '../mygo';
import { useThemeStore } from '../stores/useThemeStore';
import { applyTheme } from '../theme/applyTheme';
import type { AppConfig } from '../types';
import {
  DEFAULT_ACCOUNT_POOL_STRATEGY,
  accountPoolStrategyLabel,
  type AccountPoolRelayStrategy,
} from '../utils/accountPoolStrategy';
import {
  hasModelDispatchRules,
  resolveCorePoolStrategy,
  resolveModelDispatchEnabled,
} from '../screens/Accounts/dialogs/modelDispatchLogic';
import {
  getTrayBentoCardStyle,
  getTrayCopy,
} from './trayTokens';

const DEFAULT_RELAY_CONFIG: AccountPoolRelayConfig = {
  enabled: true,
  model_dispatch_enabled: false,
  strategy: DEFAULT_ACCOUNT_POOL_STRATEGY,
  excluded_account_ids: [],
  candidate_min_percent: 5,
  rate_limit_cooldown_seconds: 60,
};

const MENU_STRATEGIES: AccountPoolRelayStrategy[] = [
  'RESET_FIRST',
  'FAILOVER_RELAY',
  'STICKY_SESSION',
  'ROUND_ROBIN',
];

function enforceTransparentViewport(): void {
  if (typeof document === 'undefined') return;
  document.documentElement.style.setProperty('background', 'transparent', 'important');
  document.documentElement.style.setProperty('background-color', 'transparent', 'important');
  document.body.style.setProperty('background', 'transparent', 'important');
  document.body.style.setProperty('background-color', 'transparent', 'important');
  document.body.style.overflow = 'hidden';
}

export const TrayContextMenuApp: React.FC = () => {
  const themeMode = useThemeStore((s) => s.themeMode);
  const palette = useThemeStore((s) => s.palette);
  const language = useThemeStore((s) => s.language);
  const copy = useMemo(() => getTrayCopy(language), [language]);

  const [systemPrefersDark, setSystemPrefersDark] = useState<boolean>(() => {
    if (typeof window === 'undefined' || !window.matchMedia) return false;
    return window.matchMedia('(prefers-color-scheme: dark)').matches;
  });

  const isDark =
    themeMode === 'dark' || (themeMode === 'system' && systemPrefersDark);

  const [proxyRunning, setProxyRunning] = useState<boolean>(false);
  const proxyRunningRef = useRef<boolean>(false);
  const [proxyPort, setProxyPort] = useState<number>(8321);
  const [inFlightCount, setInFlightCount] = useState<number>(0);
  const [windowVisible, setWindowVisible] = useState<boolean>(false);

  const appConfigRef = useRef<AppConfig | null>(null);
  const configSyncSeqRef = useRef<number>(0);
  const appliedConfigSeqRef = useRef<number>(0);
  const mountedRef = useRef<boolean>(false);
  const [relayConfig, setRelayConfig] = useState<AccountPoolRelayConfig>(DEFAULT_RELAY_CONFIG);
  const [relaySaving, setRelaySaving] = useState<boolean>(false);
  const [accountCount, setAccountCount] = useState<number | null>(null);
  const [relayDisableReason, setRelayDisableReason] = useState<string | null | undefined>(undefined);
  const [summaryModelDispatchEnabled, setSummaryModelDispatchEnabled] = useState<boolean>(false);
  const [summaryHasDispatchRules, setSummaryHasDispatchRules] = useState<boolean>(false);
  const [lightweightMode, setLightweightMode] = useState<boolean>(false);
  const [lightweightSaving, setLightweightSaving] = useState<boolean>(false);

  const lastVisibilitySyncAtRef = useRef<number>(0);
  const delayedSummaryTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  // 1. 强制根视口透明，避免圆角外部漏底白边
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
    setLightweightMode(Boolean(cfg.lightweight_mode));
    if (cfg.account_pool_relay_config) {
      setRelayConfig(cfg.account_pool_relay_config);
    }
    const cfgPort = cfg.go_proxy_port || cfg.proxy_port;
    if (!proxyRunningRef.current && typeof cfgPort === 'number' && cfgPort > 0) {
      setProxyPort(cfgPort);
    }
  }, []);

  const fetchSummary = useCallback(async () => {
    try {
      const summary = await StudioApi.getSummary();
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
      if (typeof summary.window_visible === 'boolean') {
        setWindowVisible(summary.window_visible);
      }
      if (typeof summary.account_count === 'number') {
        setAccountCount(summary.account_count);
      }
      if ('relay_pool_disabled_reason' in summary) {
        const reason = typeof summary.relay_pool_disabled_reason === 'string' && summary.relay_pool_disabled_reason !== ''
          ? summary.relay_pool_disabled_reason
          : null;
        setRelayDisableReason(reason);
      } else {
        setRelayDisableReason(undefined);
      }
      if ('model_dispatch_enabled' in summary) {
        setSummaryModelDispatchEnabled(Boolean(summary.model_dispatch_enabled));
      }
      if ('has_model_dispatch_rules' in summary) {
        setSummaryHasDispatchRules(Boolean(summary.has_model_dispatch_rules));
      }
    } catch {
      // 忽略轻量摘要查询异常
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

  const syncMenuState = useCallback(async () => {
    await Promise.all([fetchSummary(), fetchLatestConfig()]);
  }, [fetchLatestConfig, fetchSummary]);

  // 初始加载
  useEffect(() => {
    void syncMenuState();
  }, [syncMenuState]);

  // 每次弹出聚焦或恢复可见时刷新（150ms 短合并窗口）
  useEffect(() => {
    const triggerSync = () => {
      if (typeof document !== 'undefined' && document.visibilityState === 'hidden') {
        return;
      }
      const now = Date.now();
      if (now - lastVisibilitySyncAtRef.current < 150) {
        return;
      }
      lastVisibilitySyncAtRef.current = now;
      void syncMenuState();
    };

    const onVisibilityChange = () => {
      if (document.visibilityState === 'visible') {
        triggerSync();
      } else {
        lastVisibilitySyncAtRef.current = 0;
      }
    };

    const onBlur = () => { lastVisibilitySyncAtRef.current = 0; };
    document.addEventListener('visibilitychange', onVisibilityChange);
    window.addEventListener('focus', triggerSync);
    window.addEventListener('blur', onBlur);
    return () => {
      document.removeEventListener('visibilitychange', onVisibilityChange);
      window.removeEventListener('focus', triggerSync);
      window.removeEventListener('blur', onBlur);
    };
  }, [syncMenuState]);

  // 订阅事件总线，确保与左键面板及主窗口状态实时一致
  useEffect(() => {
    const unsubs: Array<() => void> = [];

    unsubs.push(
      StudioEvents.onConfigUpdated((nextCfg) => {
        if (!nextCfg) return;
        applyAppConfig(nextCfg as AppConfig, ++configSyncSeqRef.current);
        // 配置更新（如轻量模式变更）可能伴随主窗口销毁/拉起，延迟刷新一次实时可见态
        if (delayedSummaryTimerRef.current) {
          clearTimeout(delayedSummaryTimerRef.current);
        }
        delayedSummaryTimerRef.current = setTimeout(() => {
          delayedSummaryTimerRef.current = null;
          void fetchSummary();
        }, 80);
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
      })
    );

    unsubs.push(
      StudioEvents.onAccountListUpdated((accounts) => {
        setAccountCount(Array.isArray(accounts) ? accounts.length : 0);
        void fetchSummary();
      })
    );

    unsubs.push(
      StudioEvents.onQuotaUpdated(() => {
        void fetchSummary();
      })
    );

    unsubs.push(
      StudioEvents.onHostActiveEmailsChanged(() => {
        void fetchSummary();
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
      if (delayedSummaryTimerRef.current) {
        clearTimeout(delayedSummaryTimerRef.current);
        delayedSummaryTimerRef.current = null;
      }
    };
  }, [applyAppConfig, fetchSummary]);

  const commitRelayUpdate = useCallback(
    async (mutate: (prev: AccountPoolRelayConfig) => AccountPoolRelayConfig) => {
      if (relaySaving) return;
      setRelaySaving(true);
      const prevRelay = relayConfig;
      setRelayConfig(mutate(prevRelay));

      try {
        let currentCfg = appConfigRef.current;
        if (!currentCfg || typeof currentCfg.config_revision !== 'number') {
          const seq = ++configSyncSeqRef.current;
          const cfg = await StudioApi.getConfig();
          applyAppConfig(cfg, seq);
          currentCfg = appConfigRef.current;
        }
        if (!currentCfg?.account_pool_relay_config) {
          throw new Error('Relay configuration unavailable');
        }
        const expectedRevision = currentCfg.config_revision ?? 0;
        const nextRelay = mutate(currentCfg.account_pool_relay_config);
        setRelayConfig(nextRelay);
        await StudioApi.setRelayConfig(nextRelay, expectedRevision);
        if (appConfigRef.current && appConfigRef.current.config_revision === expectedRevision) {
          appConfigRef.current = {
            ...appConfigRef.current,
            config_revision: expectedRevision + 1,
            account_pool_relay_config: nextRelay,
          };
        }
      } catch (err) {
        console.warn('[TrayContextMenu] Failed to update relay config:', err);
        setRelayConfig(appConfigRef.current?.account_pool_relay_config ?? prevRelay);
        await fetchLatestConfig();
      } finally {
        setRelaySaving(false);
      }
    },
    [applyAppConfig, fetchLatestConfig, relayConfig, relaySaving]
  );

  const effectiveDisableReason =
    relayDisableReason !== undefined
      ? relayDisableReason
      : accountCount !== null && accountCount < 2
        ? accountCount === 1
          ? 'single_account'
          : 'no_accounts'
        : null;
  const insufficientAccounts = effectiveDisableReason !== null;
  const effectiveRelayEnabled = !insufficientAccounts && relayConfig.enabled;

  const handleToggleRelay = useCallback(
    (enabled: boolean) => {
      if (enabled && insufficientAccounts) return;
      void commitRelayUpdate((prev) => ({
        ...prev,
        enabled,
      }));
    },
    [commitRelayUpdate, insufficientAccounts]
  );

  const dispatchRulesReady = useMemo(
    () =>
      summaryHasDispatchRules ||
      hasModelDispatchRules({
        model_preferred_accounts: relayConfig.model_preferred_accounts,
      }),
    [summaryHasDispatchRules, relayConfig.model_preferred_accounts]
  );

  const modelDispatchEnabled = useMemo(
    () =>
      appConfigRef.current?.account_pool_relay_config
        ? resolveModelDispatchEnabled(relayConfig)
        : summaryModelDispatchEnabled,
    [relayConfig, summaryModelDispatchEnabled]
  );

  const handleToggleModelDispatch = useCallback(
    (enabled: boolean) => {
      if (enabled && !dispatchRulesReady) {
        void StudioApi.openRelayConfigDialog('model_dispatch');
        void StudioApi.closeTrayPopup();
        return;
      }
      if (insufficientAccounts) {
        void commitRelayUpdate((prev) => ({
          ...prev,
          enabled: false,
          strategy: resolveCorePoolStrategy(prev),
          model_dispatch_enabled: enabled,
        }));
        return;
      }
      void commitRelayUpdate((prev) => ({
        ...prev,
        enabled: enabled ? true : prev.enabled,
        strategy: resolveCorePoolStrategy(prev),
        model_dispatch_enabled: enabled,
      }));
    },
    [commitRelayUpdate, dispatchRulesReady, insufficientAccounts]
  );

  const handleSelectStrategy = useCallback(
    (strategy: AccountPoolRelayStrategy) => {
      const currentStrategy = resolveCorePoolStrategy(relayConfig);
      if (insufficientAccounts) {
        if (currentStrategy === strategy && !relayConfig.enabled) {
          return;
        }
        void commitRelayUpdate((prev) => ({
          ...prev,
          enabled: false,
          strategy,
        }));
        return;
      }
      if (relayConfig.enabled && currentStrategy === strategy) {
        return;
      }
      void commitRelayUpdate((prev) => ({
        ...prev,
        enabled: true,
        strategy,
      }));
    },
    [commitRelayUpdate, insufficientAccounts, relayConfig]
  );

  const handleOpenTrayPanel = useCallback(() => {
    void StudioApi.openTrayPanel();
  }, []);

  const handleShowMainWindow = useCallback(() => {
    void StudioApi.closeTrayPopup();
    void StudioApi.showWindow();
  }, []);

  const handleHideMainWindow = useCallback(() => {
    void StudioApi.closeTrayPopup();
    void StudioApi.hideWindow();
  }, []);

  const handleToggleLightweight = useCallback(
    async (nextEnabled: boolean) => {
      if (lightweightSaving) return;
      const prev = lightweightMode;
      setLightweightMode(nextEnabled);
      if (nextEnabled) {
        setWindowVisible(false);
      }
      setLightweightSaving(true);
      try {
        await StudioApi.setLightweightMode(nextEnabled);
      } catch {
        setLightweightMode(appConfigRef.current?.lightweight_mode ?? prev);
        void fetchSummary();
      } finally {
        setLightweightSaving(false);
      }
    },
    [fetchSummary, lightweightMode, lightweightSaving]
  );

  const handleQuitApp = useCallback(() => {
    void StudioApi.quitApp();
  }, []);

  const isOnline = proxyRunning && proxyPort > 0;
  const activeStrategy = resolveCorePoolStrategy(relayConfig);
  const bentoCardStyle = useMemo(() => getTrayBentoCardStyle(isDark), [isDark]);
  const iconBadgeBg = isDark ? 'rgba(255,255,255,0.06)' : 'rgba(15,23,42,0.05)';

  return (
    <div className="tray-popover-root w-[264px] overflow-hidden flex flex-col select-none rounded-[16px] relative bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)] border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)]">
      {/* 顶部标志性主题环境柔光 */}
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-0 rounded-[16px]"
        style={{
          backgroundImage:
            'radial-gradient(120% 48% at 50% -8%, color-mix(in srgb, var(--md-sys-color-primary) 12%, transparent), transparent 72%)',
        }}
      />

      {/* 1. 顶栏状态头：品牌标识 + 网关状态微章（点击直接呼出主托盘面板） */}
      <div className="relative z-10 px-2 pt-2 pb-1.5 shrink-0">
        <button
          type="button"
          onClick={handleOpenTrayPanel}
          title={copy.contextMenu.openTrayPanel}
          className="w-full px-1.5 py-1 rounded-[10px] flex items-center justify-between gap-2 transition-colors cursor-pointer hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,transparent)]"
        >
          <div className="flex items-center gap-1.5 min-w-0">
            <StudioBrandMark className="w-[16px] h-[16px] shrink-0" />
            <span className="text-[13px] font-semibold tracking-tight text-[var(--studio-text-primary)] truncate">
              Antigravity
            </span>
          </div>

          <span
            className="inline-flex items-center gap-1.5 pl-2 pr-1.5 py-0.5 rounded-full text-[10.5px] font-medium tabular-nums select-none whitespace-nowrap shrink-0"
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
        </button>
      </div>

      {/* 2. 中部 Bento 控台微卡片区 */}
      <div className="relative z-10 px-2.5 pb-2.5 flex flex-col gap-2">
        {/* Bento 微卡片 1：账号调度开关与策略快速切换 */}
        <section
          className="rounded-[12px] p-2"
          style={bentoCardStyle}
        >
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-1.5 min-w-0">
              <Layers
                size={13}
                strokeWidth={2}
                className="shrink-0 transition-colors"
                style={{
                  color: effectiveRelayEnabled
                    ? 'var(--studio-text-accent)'
                    : 'var(--studio-text-muted)',
                }}
              />
              <span className="text-[11.5px] font-semibold text-[var(--studio-text-primary)] whitespace-nowrap">
                {copy.contextMenu.schedulingTitle}
              </span>
              {!effectiveRelayEnabled && (
                <span
                  className="px-1.5 py-[1px] rounded-full text-[10px] font-medium whitespace-nowrap"
                  style={{
                    background: iconBadgeBg,
                    color: 'var(--studio-text-muted)',
                  }}
                >
                  {copy.contextMenu.primaryOnly}
                </span>
              )}
            </div>

            <StudioTooltip
              text={copy.contextMenu.needMoreAccountsTooltip(accountCount ?? 0, effectiveDisableReason)}
              enabled={insufficientAccounts}
              position="below"
              maxWidth={220}
            >
              <StudioSwitch
                checked={effectiveRelayEnabled}
                disabled={relaySaving || insufficientAccounts}
                onChange={handleToggleRelay}
                size="sm"
              />
            </StudioTooltip>
          </div>

          <div
            className="mt-1.5 flex items-center justify-between gap-2 rounded-[8px] px-2 py-1"
            style={{
              background: isDark
                ? 'rgba(255,255,255,0.03)'
                : 'rgba(255,255,255,0.58)',
              border: modelDispatchEnabled && effectiveRelayEnabled
                ? '1px solid color-mix(in srgb, var(--md-sys-color-primary) 34%, transparent)'
                : '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)',
            }}
          >
            <StudioTooltip
              text={
                dispatchRulesReady
                  ? copy.contextMenu.modelDispatchTooltip
                  : copy.isEn
                    ? `${copy.contextMenu.modelDispatchTooltip} (${copy.contextMenu.modelDispatchNeedsConfigHint})`
                    : `${copy.contextMenu.modelDispatchTooltip}（${copy.contextMenu.modelDispatchNeedsConfigHint}）`
              }
              position="below"
              maxWidth={220}
            >
              <span
                className="truncate text-[11px] font-medium"
                style={{
                  color:
                    modelDispatchEnabled && effectiveRelayEnabled
                      ? 'var(--studio-text-accent)'
                      : 'var(--studio-text-secondary)',
                }}
              >
                {copy.contextMenu.modelDispatchTitle}
              </span>
            </StudioTooltip>
            <StudioSwitch
              checked={modelDispatchEnabled}
              disabled={relaySaving}
              onChange={handleToggleModelDispatch}
              size="sm"
            />
          </div>

          <div className="mt-1.5 grid grid-cols-2 gap-1">
            {MENU_STRATEGIES.map((strategy) => {
              const isSelected = effectiveRelayEnabled && activeStrategy === strategy;
              const label = accountPoolStrategyLabel(strategy, undefined, language);
              return (
                <button
                  key={strategy}
                  type="button"
                  disabled={relaySaving}
                  onClick={() => handleSelectStrategy(strategy)}
                  className={`${
                    copy.isEn ? 'px-1.5 text-[10.5px]' : 'px-2 text-[11px]'
                  } py-1 rounded-[8px] flex items-center justify-between gap-1 transition-all cursor-pointer disabled:cursor-not-allowed ${
                    isSelected ? 'font-semibold' : 'font-medium'
                  }`}
                  style={
                    isSelected
                      ? {
                          background:
                            'color-mix(in srgb, var(--md-sys-color-primary) 14%, transparent)',
                          border:
                            '1px solid color-mix(in srgb, var(--md-sys-color-primary) 34%, transparent)',
                          color: 'var(--studio-text-accent)',
                        }
                      : {
                          background: isDark
                            ? 'rgba(255,255,255,0.03)'
                            : 'rgba(255,255,255,0.58)',
                          border:
                            '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)',
                          color: effectiveRelayEnabled
                            ? 'var(--studio-text-secondary)'
                            : 'var(--studio-text-muted)',
                        }
                  }
                >
                  <span className="truncate">{label}</span>
                  {isSelected && (
                    <Check
                      size={10.5}
                      strokeWidth={2.5}
                      className="shrink-0"
                    />
                  )}
                </button>
              );
            })}
          </div>
        </section>

        {/* Bento 微卡片 2：窗口与托盘面板快捷操作 */}
        <section
          className="rounded-[12px] p-1 flex flex-col gap-0.5"
          style={bentoCardStyle}
        >
          <button
            type="button"
            onClick={handleOpenTrayPanel}
            className="w-full px-2 py-1.5 rounded-[8px] flex items-center justify-between gap-2 text-left transition-colors cursor-pointer hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)]"
          >
            <span className="inline-flex items-center gap-2 min-w-0">
              <span
                className="w-5 h-5 rounded-md inline-flex items-center justify-center shrink-0"
                style={{ background: iconBadgeBg }}
              >
                <LayoutGrid
                  size={12}
                  strokeWidth={2}
                  style={{ color: 'var(--studio-text-accent)' }}
                />
              </span>
              <span className="text-[12px] font-medium text-[var(--studio-text-primary)] truncate">
                {copy.contextMenu.openTrayPanel}
              </span>
            </span>
            <ChevronRight
              size={13}
              strokeWidth={1.8}
              className="shrink-0 text-[var(--studio-text-muted)]"
            />
          </button>

          <button
            type="button"
            onClick={handleShowMainWindow}
            className="w-full px-2 py-1.5 rounded-[8px] flex items-center justify-between gap-2 text-left transition-colors cursor-pointer hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)]"
          >
            <span className="inline-flex items-center gap-2 min-w-0">
              <span
                className="w-5 h-5 rounded-md inline-flex items-center justify-center shrink-0"
                style={{ background: iconBadgeBg }}
              >
                <ExternalLink
                  size={12}
                  strokeWidth={2}
                  style={{ color: 'var(--studio-text-secondary)' }}
                />
              </span>
              <span className="text-[12px] font-medium text-[var(--studio-text-primary)] truncate">
                {copy.contextMenu.openMainWindow}
              </span>
            </span>
          </button>

          {windowVisible && (
            <button
              type="button"
              onClick={handleHideMainWindow}
              className="w-full px-2 py-1.5 rounded-[8px] flex items-center justify-between gap-2 text-left transition-colors cursor-pointer hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)]"
            >
              <span className="inline-flex items-center gap-2 min-w-0">
                <span
                  className="w-5 h-5 rounded-md inline-flex items-center justify-center shrink-0"
                  style={{ background: iconBadgeBg }}
                >
                  <EyeOff
                    size={12}
                    strokeWidth={2}
                    style={{ color: 'var(--studio-text-secondary)' }}
                  />
                </span>
                <span className="text-[12px] font-medium text-[var(--studio-text-primary)] truncate">
                  {copy.contextMenu.hideMainWindow}
                </span>
              </span>
            </button>
          )}
        </section>
      </div>

      {/* 3. 底栏：1:1 对齐左键面板底栏的轻量模式与退出区 */}
      <footer
        className="relative z-10 shrink-0"
        style={{
          background: isDark
            ? 'color-mix(in srgb, var(--md-sys-color-surface-container-low) 65%, transparent)'
            : 'color-mix(in srgb, var(--md-sys-color-surface-variant) 22%, var(--md-sys-color-surface))',
        }}
      >
        <div
          className="px-3 py-1.5 border-t flex items-center justify-between gap-3"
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
                  : iconBadgeBg,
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

        <div
          className="px-1.5 py-1 border-t"
          style={{
            borderColor:
              'color-mix(in srgb, var(--md-sys-color-outline-variant) 38%, transparent)',
          }}
        >
          <button
            type="button"
            onClick={handleQuitApp}
            className="w-full px-1.5 py-1.5 rounded-[8px] flex items-center gap-2 text-[12px] font-medium transition-colors cursor-pointer text-[var(--studio-text-muted)] hover:text-[var(--md-sys-color-error)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-error)_10%,transparent)] whitespace-nowrap"
          >
            <span className="w-5 h-5 inline-flex items-center justify-center shrink-0">
              <Power size={13.5} strokeWidth={1.85} />
            </span>
            <span className="truncate">{copy.contextMenu.quitApp}</span>
          </button>
        </div>
      </footer>
    </div>
  );
};

export default TrayContextMenuApp;
