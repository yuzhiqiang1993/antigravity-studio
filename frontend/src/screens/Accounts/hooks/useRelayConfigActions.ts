import { useEffect, useMemo, useRef, useState } from 'react';
import { useShallow } from 'zustand/react/shallow';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';
import { useConfigStore } from '../../../stores/useConfigStore';
import { useModelStore } from '../../../stores/useModelStore';
import {
  DEFAULT_CANDIDATE_MIN_PERCENT,
  DEFAULT_RATE_LIMIT_COOLDOWN_SECONDS,
  modelTabFamilyKey,
  type AccountModelTab,
  type AccountPoolRelayConfig,
  type AccountPoolRelayStrategy,
} from '../../../domain/quota/types';
import type { SchedulingGroup } from '../../../domain/quota/modelCapabilities';
import { accountPoolStrategyLabel } from '../../../utils/accountPoolStrategy';
import {
  aggregateDispatchModelSeries,
  buildPreferredModelsByAccountMap,
  hasModelDispatchRules,
  resolveCorePoolStrategy,
  resolveModelDispatchEnabled,
} from '../../../domain/quota/modelDispatchLogic';
import {
  relayCandidateSelectionState,
  resolveRelayPoolDisableReason,
} from '../../../domain/quota/accountPoolRelayLogic';
import { configSaveErrorMessage, runConfigSave } from '../../../utils/configSave';
import type { RelayDialogDraftInit } from './useAccountsDialogState';

const EMPTY_PREFERRED_MODELS_MAP: Record<string, string[]> = {};

function useRelayPersistence(
  { t, refreshServingState }: UseRelayConfigActionsOptions,
  configRevision: number | null,
) {
  const relaySavePending = useRef(false);
  const [relaySaving, setRelaySaving] = useState(false);

  const saveRelayConfig = async (
    next: AccountPoolRelayConfig,
    expectedRevision: number,
    successMessage = t('accountsRelayConfigSaved'),
  ): Promise<boolean> => {
    // 同页整份 relay 草稿只允许一个写入，防止快速操作用旧快照覆盖前一次保存。
    if (relaySavePending.current) return false;
    relaySavePending.current = true;
    setRelaySaving(true);
    try {
      await StudioApi.setRelayConfig(next, expectedRevision);
      await useConfigStore.getState().fetchConfig();
      notify.success(successMessage);
      // 保存已经提交；刷新失败不能变成保存失败，也不应阻止弹窗关闭。
      void refreshServingState().catch((error) => {
        console.warn('[AccountsScreen] relay saved, refresh failed:', error);
      });
      return true;
    } finally {
      relaySavePending.current = false;
      setRelaySaving(false);
    }
  };

  const refreshRelayConfig = async () => {
    const config = await StudioApi.getConfig();
    useConfigStore.getState().applyConfig(config);
    const latest = useConfigStore.getState().config;
    if (!latest?.account_pool_relay_config || latest.config_revision == null) {
      throw new Error(t('accountsRelayConfigUnavailable'));
    }
    return { config: latest.account_pool_relay_config as AccountPoolRelayConfig, revision: latest.config_revision };
  };

  const handleQuickRelaySave = (next: AccountPoolRelayConfig, successMessage?: string) =>
    runConfigSave(
      () => {
        if (configRevision === null) throw new Error(t('accountsRelayConfigUnavailable'));
        return saveRelayConfig(next, configRevision, successMessage);
      },
      () => { },
      (error) => notify.error(t('accountsRelayConfigSaveFailed', { error: configSaveErrorMessage(error) })),
    );

  return { relaySavePending, relaySaving, saveRelayConfig, refreshRelayConfig, handleQuickRelaySave };
}

function useRelayQuickHandlers(
  { t, language, openModelDispatchDialog }: UseRelayConfigActionsOptions,
  relayConfig: AccountPoolRelayConfig,
  relayDisableReason: ReturnType<typeof resolveRelayPoolDisableReason>,
  handleQuickRelaySave: (next: AccountPoolRelayConfig, successMessage?: string) => Promise<boolean>,
) {
  const handleSelectStrategy = (strategy: AccountPoolRelayStrategy) =>
    handleQuickRelaySave(
      { ...relayConfig, enabled: relayDisableReason !== null ? false : relayConfig.enabled, strategy },
      `${t('accountsPoolStrategyLabel')}: ${accountPoolStrategyLabel(strategy, t, language)}`,
    );

  const handleToggleModelDispatch = (enabled: boolean) => {
    if (enabled && !hasModelDispatchRules(relayConfig)) {
      notify.info(t('accountsModelDispatchNeedsConfigToast'));
      openModelDispatchDialog(null);
      return Promise.resolve(false);
    }
    const strategyName = accountPoolStrategyLabel(relayConfig.strategy, t, language);
    const msg = enabled
      ? `${t('accountsPoolModelDispatchLabel')} · ${t('accountsPoolModelDispatchOnDesc', { strategy: strategyName })}`
      : `${t('accountsPoolModelDispatchLabel')} · ${t('accountsPoolModelDispatchOffDesc')}`;
    return handleQuickRelaySave(
      { ...relayConfig, enabled: relayDisableReason !== null ? false : relayConfig.enabled, model_dispatch_enabled: enabled },
      msg,
    );
  };

  const handleToggleRelayEnabled = (enabled: boolean) => {
    if (enabled && relayDisableReason !== null) return Promise.resolve(false);
    return handleQuickRelaySave({ ...relayConfig, enabled });
  };

  const handleUpdateCandidateMinPercent = (percent: number) =>
    handleQuickRelaySave(
      { ...relayConfig, enabled: relayDisableReason !== null ? false : relayConfig.enabled, candidate_min_percent: percent },
      `${t('accountsPoolThreshold')} ${percent}%`,
    );

  return { handleSelectStrategy, handleToggleModelDispatch, handleToggleRelayEnabled, handleUpdateCandidateMinPercent };
}

export function useRelayConfigActions(props: UseRelayConfigActionsOptions) {
  const relaySettingsSnapshotState = useRelaySettingsSnapshot(props);
  const { configRevision, relayConfig, excludedAccountSet, preferredModelsByAccountId } = relaySettingsSnapshotState;

  const relayMembershipState = useRelayMembership(props, relaySettingsSnapshotState);
  const { relayDisableReason, poolAccountCount, dashboardHostAccount } = relayMembershipState;

  const relayPreviewState = useRelayPreview(
    props,
    relaySettingsSnapshotState,
    props.showRelayConfigModal ? relayMembershipState : { ...relayMembershipState, dashboardHostAccount: null },
  );
  const { relayPreviewGroup, setRelayPreviewGroup, topRelayAccounts } = relayPreviewState;

  const persistence = useRelayPersistence(props, configRevision);
  const quickHandlers = useRelayQuickHandlers(props, relayConfig, relayDisableReason, persistence.handleQuickRelaySave);

  return {
    configRevision,
    relayConfig,
    excludedAccountSet,
    preferredModelsByAccountId,
    poolAccountCount,
    relayDisableReason,
    dashboardHostAccount,
    relayPreviewGroup,
    setRelayPreviewGroup,
    topRelayAccounts,
    ...persistence,
    ...quickHandlers,
  };
}

type UseRelayConfigActionsOptions = {
  accounts: AccountInfo[];
  quotas: Record<string, AccountQuotaSnapshot>;
  modelTab: AccountModelTab;
  resolvedHostEmails: Record<string, string>;
  refreshServingState: () => Promise<void>;
  showRelayConfigModal?: boolean;
  setRelayDialogDraft: (draft: RelayDialogDraftInit | null) => void;
  setShowRelayConfigModal: (open: boolean) => void;
  openModelDispatchDialog: (focusAccountId?: string | null) => void;
  t: (key: any, vars?: Record<string, any>) => string;
  language: string;
};

function useRelaySettingsSnapshot(
  { quotas }: UseRelayConfigActionsOptions
) {
  const configRevision = useConfigStore((state) => state.config?.config_revision ?? null);
  const relayEnabled = useConfigStore((state) => state.config?.account_pool_relay_config?.enabled ?? true);
  const modelDispatchEnabled = useConfigStore((state) =>
    resolveModelDispatchEnabled(state.config?.account_pool_relay_config)
  );
  const relayStrategy = useConfigStore((state) =>
    resolveCorePoolStrategy(state.config?.account_pool_relay_config)
  );
  const candidateMinPercent = useConfigStore(
    (state) => state.config?.account_pool_relay_config?.candidate_min_percent ?? DEFAULT_CANDIDATE_MIN_PERCENT
  );
  const rateLimitCooldownSeconds = useConfigStore(
    (state) => state.config?.account_pool_relay_config?.rate_limit_cooldown_seconds || DEFAULT_RATE_LIMIT_COOLDOWN_SECONDS
  );
  const excludedAccountIds = useConfigStore(
    useShallow((state) => state.config?.account_pool_relay_config?.excluded_account_ids ?? [])
  );
  const modelPriorityFallback = useConfigStore(
    (state) => state.config?.account_pool_relay_config?.model_priority_fallback
  );
  const modelPreferredAccounts = useConfigStore(
    (state) => state.config?.account_pool_relay_config?.model_preferred_accounts ?? EMPTY_PREFERRED_MODELS_MAP
  );
  const officialCatalogModels = useModelStore((state) => state.officialCatalog?.models);

  const relayConfig = useMemo<AccountPoolRelayConfig>(() => ({
    enabled: relayEnabled,
    model_dispatch_enabled: modelDispatchEnabled,
    strategy: relayStrategy as AccountPoolRelayStrategy,
    candidate_min_percent: candidateMinPercent,
    rate_limit_cooldown_seconds: rateLimitCooldownSeconds,
    excluded_account_ids: excludedAccountIds,
    model_priority_fallback: modelPriorityFallback,
    model_preferred_accounts: modelPreferredAccounts,
  }), [
    relayEnabled,
    modelDispatchEnabled,
    relayStrategy,
    candidateMinPercent,
    rateLimitCooldownSeconds,
    excludedAccountIds,
    modelPriorityFallback,
    modelPreferredAccounts,
  ]);
  const excludedAccountSet = useMemo(() => new Set(excludedAccountIds), [excludedAccountIds]);

  const preferredModelsByAccountId = useMemo(() => {
    if (!relayConfig.enabled || !modelDispatchEnabled) {
      return new Map<string, string[]>();
    }
    const rawMap = buildPreferredModelsByAccountMap(modelPreferredAccounts);
    const entries = Object.entries(rawMap);
    if (entries.length === 0) return new Map<string, string[]>();
    const seriesList = aggregateDispatchModelSeries(officialCatalogModels ?? [], quotas);
    const displayByKey = new Map(seriesList.map((item) => [item.seriesKey, item.displayName]));
    const result = new Map<string, string[]>();
    for (const [accountId, models] of entries) {
      if (!models || models.length === 0) continue;
      result.set(accountId, models.map((id) => displayByKey.get(id) ?? id));
    }
    return result;
  }, [relayConfig.enabled, modelDispatchEnabled, modelPreferredAccounts, officialCatalogModels, quotas]);
  return { relayConfig, excludedAccountSet, configRevision, preferredModelsByAccountId };
}

function useRelayMembership(
  { accounts, quotas, resolvedHostEmails }: UseRelayConfigActionsOptions,
  { relayConfig, excludedAccountSet }: ReturnType<typeof useRelaySettingsSnapshot>
) {
  const poolAccountCount = relayCandidateSelectionState(
    accounts, quotas, new Set(relayConfig.excluded_account_ids)
  ).selectedCount;

  const relayHostAccountIDs = useMemo(() => {
    const emailSet = new Set(
      Object.values(resolvedHostEmails)
        .map((email) => String(email || '').trim().toLowerCase())
        .filter(Boolean)
    );
    const ids = new Set(
      accounts
        .filter((acc) => emailSet.has(String(acc.profile?.email || '').trim().toLowerCase()))
        .map((acc) => acc.id)
    );
    if (ids.size > 0) return ids;
    return new Set(
      accounts
        .filter((acc) => acc.is_active && acc.status !== 'ERROR' && acc.status !== 'EXPIRED')
        .map((acc) => acc.id)
    );
  }, [accounts, resolvedHostEmails]);

  const relayDisableReason = useMemo(
    () => resolveRelayPoolDisableReason(accounts, quotas, excludedAccountSet, relayHostAccountIDs),
    [accounts, quotas, excludedAccountSet, relayHostAccountIDs]
  );

  const dashboardHostAccount = useMemo(
    () => accounts.find((account) => account.is_active) ?? accounts[0] ?? null,
    [accounts]
  );
  return { dashboardHostAccount, relayDisableReason, poolAccountCount };
}

function useRelayPreview(
  { modelTab, accounts, quotas }: UseRelayConfigActionsOptions,
  { configRevision, relayConfig }: ReturnType<typeof useRelaySettingsSnapshot>,
  { dashboardHostAccount }: { dashboardHostAccount: AccountInfo | null }
) {
  const [relayPreviewGroup, setRelayPreviewGroup] = useState<SchedulingGroup>(modelTabFamilyKey(modelTab));
  const [relayPreview, setRelayPreview] = useState<{
    group: SchedulingGroup;
    revision: number | null;
    accounts: AccountInfo[];
  } | null>(null);
  const topRelayAccounts =
    relayPreview?.group === relayPreviewGroup && relayPreview.revision === configRevision
      ? relayPreview.accounts
      : [];

  useEffect(() => {
    setRelayPreviewGroup(modelTabFamilyKey(modelTab));
  }, [modelTab]);

  useEffect(() => {
    if (!relayConfig.enabled || !dashboardHostAccount || configRevision === null) {
      setRelayPreview(null);
      return;
    }
    let cancelled = false;
    setRelayPreview(null);
    StudioApi.getTopRelayBackupAccounts(
      dashboardHostAccount.id,
      relayPreviewGroup
    )
      .then((accounts) => {
        if (!cancelled) setRelayPreview({ group: relayPreviewGroup, revision: configRevision, accounts });
      })
      .catch(() => {
        if (!cancelled) setRelayPreview(null);
      });
    return () => {
      cancelled = true;
    };
  }, [
    accounts,
    dashboardHostAccount?.id,
    relayPreviewGroup,
    configRevision,
    quotas,
    relayConfig.enabled,
    relayConfig.strategy,
    relayConfig.candidate_min_percent,
    relayConfig.excluded_account_ids,
  ]);
  return { relayPreviewGroup, setRelayPreviewGroup, topRelayAccounts };
}
