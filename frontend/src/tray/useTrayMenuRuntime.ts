import { useCallback, useEffect, useRef, useState } from 'react';
import { StudioApi } from '../ipc/bindings';
import { StudioEvents } from '../ipc/events';
import type { AccountPoolRelayConfig } from '../types/ipc';
import {
  normalizeAccountPoolStrategy,
  type AccountPoolRelayStrategy,
} from '../domain/quota/accountPoolStrategy';
import { releaseTraySubscriptions, useTrayCoreState } from './useTrayCoreState';
import { useTrayWindowLifecycle } from './useTrayWindowLifecycle';

function isTrayDocumentHidden(): boolean {
  return typeof document !== 'undefined' && document.visibilityState === 'hidden';
}

function useMenuEvents(
  core: ReturnType<typeof useTrayCoreState>,
  fetchSummary: () => Promise<void>,
  setAccountCount: (count: number) => void,
) {
  const { applyAppConfig, applyProxyStatusEvent, setInFlightCount } = core;
  const delayedSummaryTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(() => {
    const unsubs: Array<() => void> = [
      StudioEvents.onConfigUpdated((nextCfg) => {
        if (!nextCfg) return;
        applyAppConfig(nextCfg);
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
      releaseTraySubscriptions(unsubs);
      if (delayedSummaryTimerRef.current) {
        clearTimeout(delayedSummaryTimerRef.current);
        delayedSummaryTimerRef.current = null;
      }
    };
  }, [
    applyAppConfig,
    applyProxyStatusEvent,
    fetchSummary,
    setAccountCount,
    setInFlightCount,
  ]);
}

function useMenuSnapshot() {
  const [accountCount, setAccountCount] = useState<number | null>(null);
  const [relayDisableReason, setRelayDisableReason] = useState<string | null | undefined>(undefined);

  const syncMenuStateRef = useRef<() => void>(() => {});

  const handleWindowSync = useCallback(() => {
    syncMenuStateRef.current();
  }, []);

  const { language, isDark, mountedRef } = useTrayWindowLifecycle({
    onSync: handleWindowSync,
    throttleMs: 150,
  });

  const core = useTrayCoreState({ mountedRef });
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
    } catch {
      // 忽略轻量摘要查询异常
    }
  }, [applySummaryBase]);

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
  return { language, isDark, core, accountCount, relayDisableReason };
}

function useRelayCommit(core: ReturnType<typeof useTrayCoreState>) {
  const { appConfigRef, applyAppConfig, fetchLatestConfig } = core;
  const [relaySaving, setRelaySaving] = useState(false);
  const relayPending = useRef(false);
  const commitRelayUpdate = useCallback(
    async (mutate: (prev: AccountPoolRelayConfig) => AccountPoolRelayConfig) => {
      if (relayPending.current) return;
      relayPending.current = true;
      setRelaySaving(true);
      try {
        const current = appConfigRef.current?.config_revision == null
          ? await fetchLatestConfig()
          : appConfigRef.current;
        if (!current?.account_pool_relay_config) return;

        const expectedRevision = current.config_revision ?? 0;
        const next = mutate(current.account_pool_relay_config);
        await StudioApi.setRelayConfig(next, expectedRevision);
        // 保存成功恰好推进一版。若配置广播先到，保留后端已归一化的快照。
        if ((appConfigRef.current?.config_revision ?? 0) === expectedRevision) {
          applyAppConfig({ ...current, config_revision: expectedRevision + 1, account_pool_relay_config: next });
        }
      } catch (error) {
        console.warn('[TrayContextMenu] Failed to update relay config:', error);
        await fetchLatestConfig();
      } finally {
        relayPending.current = false;
        setRelaySaving(false);
      }
    },
    [appConfigRef, applyAppConfig, fetchLatestConfig]
  );
  return { relaySaving, commitRelayUpdate };
}

export function useTrayMenuRuntime() {
  const snapshot = useMenuSnapshot();
  const { core, relayDisableReason, accountCount } = snapshot;
  const { relayConfig } = core;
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

  const activeStrategy = normalizeAccountPoolStrategy(relayConfig.strategy);
  const handleSelectStrategy = useCallback(
    (strategy: AccountPoolRelayStrategy) => {
      const enabled = !insufficientAccounts;
      if (activeStrategy === strategy && relayConfig.enabled === enabled) return;
      void commitRelayUpdate((prev) => ({ ...prev, enabled, strategy }));
    },
    [activeStrategy, commitRelayUpdate, insufficientAccounts, relayConfig.enabled]
  );
  return { ...snapshot, activeStrategy, relaySaving, effectiveDisableReason, insufficientAccounts,
    effectiveRelayEnabled, handleSelectStrategy, handleToggleRelay };
}
