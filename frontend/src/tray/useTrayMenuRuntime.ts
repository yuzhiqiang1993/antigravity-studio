import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { StudioApi } from '../ipc/bindings';
import { StudioEvents } from '../ipc/events';
import type { AccountPoolRelayConfig } from '../types/ipc';
import type { AppConfig } from '../types';
import type { AccountPoolRelayStrategy } from '../utils/accountPoolStrategy';
import {
  hasModelDispatchRules,
  resolveCorePoolStrategy,
  resolveModelDispatchEnabled,
} from '../domain/quota/modelDispatchLogic';
import { useTrayCoreState } from './useTrayCoreState';
import { useTrayWindowLifecycle } from './useTrayWindowLifecycle';

function isTrayDocumentHidden(): boolean {
  return typeof document !== 'undefined' && document.visibilityState === 'hidden';
}

function useMenuEvents(
  core: ReturnType<typeof useTrayCoreState>,
  fetchSummary: () => Promise<void>,
  setAccountCount: (count: number) => void,
) {
  const { applyAppConfig, configSyncSeqRef, applyProxyStatusEvent, setInFlightCount } = core;
  const delayedSummaryTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(() => {
    const unsubs: Array<() => void> = [
      StudioEvents.onConfigUpdated((nextCfg) => {
        if (!nextCfg) return;
        applyAppConfig(nextCfg as AppConfig, ++configSyncSeqRef.current);
        if (isTrayDocumentHidden()) return;
        if (delayedSummaryTimerRef.current) {
          clearTimeout(delayedSummaryTimerRef.current);
        }
        delayedSummaryTimerRef.current = setTimeout(() => {
          delayedSummaryTimerRef.current = null;
          if (!isTrayDocumentHidden()) void fetchSummary();
        }, 80);
      }),
      StudioEvents.onProxyStatusChanged((evt) => {
        if (isTrayDocumentHidden()) return;
        applyProxyStatusEvent(evt);
      }),
      StudioEvents.onActiveSessions((sessions) => {
        if (isTrayDocumentHidden() || !Array.isArray(sessions)) return;
        setInFlightCount(sessions.filter((s) => s && !s.is_retiring).length);
      }),
      StudioEvents.onAccountListUpdated((accounts) => {
        setAccountCount(Array.isArray(accounts) ? accounts.length : 0);
        if (!isTrayDocumentHidden()) void fetchSummary();
      }),
      StudioEvents.onHostActiveEmailsChanged(() => {
        if (!isTrayDocumentHidden()) void fetchSummary();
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
    setAccountCount,
    setInFlightCount,
  ]);
}

function useMenuSnapshot() {
  const [accountCount, setAccountCount] = useState<number | null>(null);
  const [relayDisableReason, setRelayDisableReason] = useState<string | null | undefined>(undefined);
  const [summaryModelDispatchEnabled, setSummaryModelDispatchEnabled] = useState<boolean>(false);
  const [summaryHasDispatchRules, setSummaryHasDispatchRules] = useState<boolean>(false);

  const syncMenuStateRef = useRef<() => void>(() => {});

  const handleWindowSync = useCallback(() => {
    syncMenuStateRef.current();
  }, []);

  const { language, isDark, mountedRef } = useTrayWindowLifecycle({
    onSync: handleWindowSync,
    throttleMs: 150,
  });

  const fetchSummaryRef = useRef<() => Promise<void>>(async () => {});
  const core = useTrayCoreState({
    mountedRef,
    onLightweightRollback: () => {
      void fetchSummaryRef.current();
    },
  });
  const { applySummaryBase, fetchLatestConfig } = core;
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

  useEffect(() => {
    void syncMenuState();
  }, [syncMenuState]);
  useMenuEvents(core, fetchSummary, setAccountCount);
  return { language, isDark, core, accountCount, relayDisableReason, summaryModelDispatchEnabled, summaryHasDispatchRules };
}

function useRelayCommit(core: ReturnType<typeof useTrayCoreState>) {
  const { appConfigRef, applyAppConfig, configSyncSeqRef, fetchLatestConfig, relayConfig, setRelayConfig } = core;
  const [relaySaving, setRelaySaving] = useState<boolean>(false);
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
  return { relaySaving, commitRelayUpdate };
}

export function useTrayMenuRuntime() {
  const snapshot = useMenuSnapshot();
  const { core, relayDisableReason, accountCount, summaryModelDispatchEnabled, summaryHasDispatchRules } = snapshot;
  const { relayConfig, appConfigRef } = core;
  const { relaySaving, commitRelayUpdate } = useRelayCommit(core);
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
  const activeStrategy = resolveCorePoolStrategy(relayConfig);
  return { ...snapshot, activeStrategy, relaySaving, effectiveDisableReason, insufficientAccounts,
    effectiveRelayEnabled, modelDispatchEnabled, dispatchRulesReady, handleSelectStrategy,
    handleToggleRelay, handleToggleModelDispatch };
}
