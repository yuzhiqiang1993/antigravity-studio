import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  Check,
  ChevronRight,
  ExternalLink,
  EyeOff,
  Layers,
  LayoutGrid,
} from 'lucide-react';
import { StudioBrandMark } from '../components/StudioBrandMark';
import { StudioSwitch } from '../components/StudioSwitch';
import { StudioTooltip } from '../components/StudioTooltip';
import { StudioApi } from '../ipc/bindings';
import { StudioEvents } from '../ipc/events';
import type { AccountPoolRelayConfig } from '../types/ipc';
import type { AppConfig } from '../types';
import {
  accountPoolStrategyLabel,
  type AccountPoolRelayStrategy,
} from '../utils/accountPoolStrategy';
import {
  hasModelDispatchRules,
  resolveCorePoolStrategy,
  resolveModelDispatchEnabled,
} from '../domain/quota/modelDispatchLogic';
import {
  getTrayBentoCardStyle,
  getTrayCopy,
  getTrayLedgerContainerStyle,
} from './trayTokens';
import {
  TrayAmbientGlow,
  TrayFooterBar,
  TrayGatewayStatusPill,
} from './TrayShellChrome';
import { useTrayCoreState } from './useTrayCoreState';
import { useTrayWindowLifecycle } from './useTrayWindowLifecycle';

const MENU_STRATEGIES: AccountPoolRelayStrategy[] = [
  'RESET_FIRST',
  'FAILOVER_RELAY',
  'STICKY_SESSION',
  'ROUND_ROBIN',
];

export const TrayContextMenuApp: React.FC = () => {
  const [relaySaving, setRelaySaving] = useState<boolean>(false);
  const [accountCount, setAccountCount] = useState<number | null>(null);
  const [relayDisableReason, setRelayDisableReason] = useState<string | null | undefined>(undefined);
  const [summaryModelDispatchEnabled, setSummaryModelDispatchEnabled] = useState<boolean>(false);
  const [summaryHasDispatchRules, setSummaryHasDispatchRules] = useState<boolean>(false);

  const delayedSummaryTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const syncMenuStateRef = useRef<() => void>(() => {});

  const handleWindowSync = useCallback(() => {
    syncMenuStateRef.current();
  }, []);

  const { language, isDark, mountedRef } = useTrayWindowLifecycle({
    onSync: handleWindowSync,
    throttleMs: 150,
  });

  const fetchSummaryRef = useRef<() => Promise<void>>(async () => {});
  const {
    proxyPort,
    inFlightCount,
    setInFlightCount,
    windowVisible,
    appConfigRef,
    configSyncSeqRef,
    relayConfig,
    setRelayConfig,
    lightweightMode,
    lightweightSaving,
    isOnline,
    applyAppConfig,
    fetchLatestConfig,
    applySummaryBase,
    applyProxyStatusEvent,
    handleToggleLightweight,
    handleQuitApp,
  } = useTrayCoreState({
    mountedRef,
    onLightweightRollback: () => {
      void fetchSummaryRef.current();
    },
  });

  const fetchSummary = useCallback(async () => {
    try {
      const summary = await StudioApi.getSummary();
      if (!summary) return;
      applySummaryBase(summary);
      if (typeof summary.account_count === 'number') {
        setAccountCount(summary.account_count);
      }
      if ('relay_pool_disabled_reason' in summary) {
        const reason =
          typeof summary.relay_pool_disabled_reason === 'string' &&
          summary.relay_pool_disabled_reason !== ''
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
  }, [applySummaryBase]);
  fetchSummaryRef.current = fetchSummary;

  const syncMenuState = useCallback(async () => {
    await Promise.all([fetchSummary(), fetchLatestConfig()]);
  }, [fetchLatestConfig, fetchSummary]);
  syncMenuStateRef.current = () => {
    void syncMenuState();
  };

  const copy = useMemo(() => getTrayCopy(language), [language]);

  useEffect(() => {
    void syncMenuState();
  }, [syncMenuState]);

  useEffect(() => {
    const unsubs: Array<() => void> = [
      StudioEvents.onConfigUpdated((nextCfg) => {
        if (!nextCfg) return;
        applyAppConfig(nextCfg as AppConfig, ++configSyncSeqRef.current);
        if (delayedSummaryTimerRef.current) {
          clearTimeout(delayedSummaryTimerRef.current);
        }
        delayedSummaryTimerRef.current = setTimeout(() => {
          delayedSummaryTimerRef.current = null;
          void fetchSummary();
        }, 80);
      }),
      StudioEvents.onProxyStatusChanged(applyProxyStatusEvent),
      StudioEvents.onActiveSessions((sessions) => {
        if (!Array.isArray(sessions)) return;
        setInFlightCount(sessions.filter((s) => s && !s.is_retiring).length);
      }),
      StudioEvents.onAccountListUpdated((accounts) => {
        setAccountCount(Array.isArray(accounts) ? accounts.length : 0);
        void fetchSummary();
      }),
      StudioEvents.onQuotaUpdated(() => {
        void fetchSummary();
      }),
      StudioEvents.onHostActiveEmailsChanged(() => {
        void fetchSummary();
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
      if (delayedSummaryTimerRef.current) {
        clearTimeout(delayedSummaryTimerRef.current);
        delayedSummaryTimerRef.current = null;
      }
    };
  }, [
    applyAppConfig,
    applyProxyStatusEvent,
    configSyncSeqRef,
    fetchSummary,
    setInFlightCount,
  ]);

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
    [
      appConfigRef,
      applyAppConfig,
      configSyncSeqRef,
      fetchLatestConfig,
      relayConfig,
      relaySaving,
      setRelayConfig,
    ]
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
      void commitRelayUpdate((prev) => ({ ...prev, enabled }));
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
    [appConfigRef, relayConfig, summaryModelDispatchEnabled]
  );

  const handleToggleModelDispatch = useCallback(
    (enabled: boolean) => {
      if (enabled && !dispatchRulesReady) {
        void StudioApi.openRelayConfigDialog('model_dispatch');
        void StudioApi.closeTrayPopup();
        return;
      }
      void commitRelayUpdate((prev) => ({
        ...prev,
        enabled: insufficientAccounts ? false : enabled ? true : prev.enabled,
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
        if (currentStrategy === strategy && !relayConfig.enabled) return;
        void commitRelayUpdate((prev) => ({ ...prev, enabled: false, strategy }));
        return;
      }
      if (relayConfig.enabled && currentStrategy === strategy) return;
      void commitRelayUpdate((prev) => ({ ...prev, enabled: true, strategy }));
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

  const activeStrategy = resolveCorePoolStrategy(relayConfig);
  const bentoCardStyle = useMemo(() => getTrayBentoCardStyle(isDark), [isDark]);
  const ledgerCardStyle = useMemo(() => getTrayLedgerContainerStyle(isDark), [isDark]);

  return (
    <div className="tray-popover-root w-[264px] overflow-hidden flex flex-col select-none rounded-[16px] relative bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)] border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)]">
      <TrayAmbientGlow roundedClass="rounded-[16px]" />

      {/* 1. 顶栏状态头：品牌标识 + 网关状态微章 */}
      <div className="relative z-10 px-2.5 pt-2 pb-1.5 shrink-0">
        <button
          type="button"
          onClick={handleOpenTrayPanel}
          title={copy.contextMenu.openTrayPanel}
          className="w-full px-1.5 py-1 rounded-[10px] flex items-center justify-between gap-2 transition-colors cursor-pointer hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,transparent)]"
        >
          <div className="flex items-center gap-1.5 min-w-0">
            <StudioBrandMark className="w-[17px] h-[17px] shrink-0" />
            <span className="text-[13px] font-semibold tracking-tight text-[var(--studio-text-primary)] truncate">
              Antigravity
            </span>
          </div>

          <TrayGatewayStatusPill
            isOnline={isOnline}
            proxyPort={proxyPort}
            inFlightCount={inFlightCount}
            offlineLabel={copy.header.offline}
          />
        </button>
      </div>

      {/* 2. 中部规整双模块区（账号调度态势卡 + 快捷操作账本） */}
      <div className="relative z-10 px-2.5 pb-2.5 flex flex-col gap-2">
        <section className="rounded-[12px] p-2.5 space-y-2" style={bentoCardStyle}>
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-1.5 min-w-0">
              <Layers
                size={13}
                strokeWidth={2}
                className="shrink-0 transition-colors"
                style={{
                  color: effectiveRelayEnabled
                    ? 'var(--studio-text-accent)'
                    : 'var(--studio-text-secondary)',
                }}
              />
              <span className="text-[12px] font-semibold text-[var(--studio-text-primary)] whitespace-nowrap">
                {copy.contextMenu.schedulingTitle}
              </span>
              {!effectiveRelayEnabled && (
                <span
                  className="px-1.5 py-[1px] rounded-full text-[11px] font-medium whitespace-nowrap"
                  style={{
                    background:
                      'color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)',
                    color: 'var(--studio-text-secondary)',
                  }}
                >
                  {copy.contextMenu.primaryOnly}
                </span>
              )}
            </div>

            <StudioTooltip
              text={copy.contextMenu.needMoreAccountsTooltip(
                accountCount ?? 0,
                effectiveDisableReason
              )}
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

          <div className="grid grid-cols-2 gap-1.5">
            {MENU_STRATEGIES.map((strategy) => {
              const isSelected = effectiveRelayEnabled && activeStrategy === strategy;
              const label = accountPoolStrategyLabel(strategy, undefined, language);
              return (
                <button
                  key={strategy}
                  type="button"
                  disabled={relaySaving}
                  onClick={() => handleSelectStrategy(strategy)}
                  className="px-2 py-1.5 rounded-[8px] text-[11px] flex items-center justify-between gap-1 transition-all cursor-pointer active:scale-[0.98] disabled:cursor-not-allowed"
                  style={
                    isSelected
                      ? {
                          background:
                            'color-mix(in srgb, var(--md-sys-color-primary) 15%, var(--md-sys-color-surface))',
                          border:
                            '1px solid color-mix(in srgb, var(--md-sys-color-primary) 42%, transparent)',
                          color: 'var(--studio-text-accent)',
                          fontWeight: 600,
                        }
                      : {
                          background: isDark
                            ? 'color-mix(in srgb, var(--md-sys-color-surface) 45%, transparent)'
                            : 'color-mix(in srgb, var(--md-sys-color-surface) 82%, transparent)',
                          border:
                            '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 45%, transparent)',
                          color: effectiveRelayEnabled
                            ? 'var(--studio-text-primary)'
                            : 'var(--studio-text-secondary)',
                          fontWeight: 500,
                        }
                  }
                >
                  <span className="truncate">{label}</span>
                  {isSelected && <Check size={11} strokeWidth={2.5} className="shrink-0" />}
                </button>
              );
            })}
          </div>

          <div
            className="pt-2 border-t flex items-center justify-between gap-2"
            style={{
              borderColor:
                'color-mix(in srgb, var(--md-sys-color-outline-variant) 38%, transparent)',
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
                className="truncate text-[11.5px] font-medium"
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
        </section>

        <section
          className="rounded-[12px] overflow-hidden divide-y divide-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_42%,transparent)]"
          style={ledgerCardStyle}
        >
          <button
            type="button"
            onClick={handleOpenTrayPanel}
            className="w-full px-3 min-h-[36px] py-1.5 flex items-center justify-between gap-2 text-left transition-colors cursor-pointer hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_7%,transparent)]"
          >
            <span className="inline-flex items-center gap-2 min-w-0">
              <LayoutGrid
                size={13}
                strokeWidth={2}
                className="shrink-0"
                style={{ color: 'var(--studio-text-accent)' }}
              />
              <span className="text-[12px] font-medium text-[var(--studio-text-primary)] truncate">
                {copy.contextMenu.openTrayPanel}
              </span>
            </span>
            <ChevronRight
              size={13}
              strokeWidth={1.9}
              className="shrink-0 text-[var(--studio-text-secondary)]"
            />
          </button>

          <button
            type="button"
            onClick={handleShowMainWindow}
            className="w-full px-3 min-h-[36px] py-1.5 flex items-center justify-between gap-2 text-left transition-colors cursor-pointer hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_7%,transparent)]"
          >
            <span className="inline-flex items-center gap-2 min-w-0">
              <ExternalLink
                size={13}
                strokeWidth={1.9}
                className="shrink-0 text-[var(--studio-text-secondary)]"
              />
              <span className="text-[12px] font-medium text-[var(--studio-text-primary)] truncate">
                {copy.contextMenu.openMainWindow}
              </span>
            </span>
          </button>

          {windowVisible && (
            <button
              type="button"
              onClick={handleHideMainWindow}
              className="w-full px-3 min-h-[36px] py-1.5 flex items-center justify-between gap-2 text-left transition-colors cursor-pointer hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_7%,transparent)]"
            >
              <span className="inline-flex items-center gap-2 min-w-0">
                <EyeOff
                  size={13}
                  strokeWidth={1.9}
                  className="shrink-0 text-[var(--studio-text-secondary)]"
                />
                <span className="text-[12px] font-medium text-[var(--studio-text-primary)] truncate">
                  {copy.contextMenu.hideMainWindow}
                </span>
              </span>
            </button>
          )}
        </section>
      </div>

      {/* 3. 单行合并紧凑操作底栏 Footer */}
      <TrayFooterBar
        isDark={isDark}
        paddingClass="px-3"
        lightweightMode={lightweightMode}
        lightweightSaving={lightweightSaving}
        lightweightLabel={copy.footer.lightweightMode}
        lightweightHint={copy.footer.lightweightHint}
        onToggleLightweight={handleToggleLightweight}
        quitLabel={copy.footer.quit}
        quitTitle={copy.contextMenu.quitApp}
        onQuit={handleQuitApp}
      />
    </div>
  );
};

export default TrayContextMenuApp;
