import { useEffect, useMemo, useRef, useState } from 'react';
import { useShallow } from 'zustand/react/shallow';
import type { TranslationContext } from '../../../i18n';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';
import { useConfigStore } from '../../../stores/useConfigStore';
import {
  modelTabFamilyKey,
  type AccountModelTab,
  type AccountPoolRelayConfig,
  type AccountPoolRelayStrategy,
} from '../../../domain/quota/types';
import type { SchedulingGroup } from '../../../domain/quota/modelCapabilities';
import { accountPoolStrategyLabel } from '../../../domain/quota/accountPoolStrategy';
import {
  normalizeExcludedAccountIDs,
  normalizeRelayConfig,
  relayCandidateSelectionState,
  resolveRelayPoolDisableReason,
} from '../../../domain/quota/accountPoolRelayLogic';
import { configSaveErrorMessage, runConfigSave } from '../../../utils/configSave';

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
      void refreshServingState().catch((error: unknown) => {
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
    return { config: normalizeRelayConfig(latest.account_pool_relay_config), revision: latest.config_revision };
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
  { t, language }: UseRelayConfigActionsOptions,
  relayConfig: AccountPoolRelayConfig,
  relayDisableReason: ReturnType<typeof resolveRelayPoolDisableReason>,
  handleQuickRelaySave: (next: AccountPoolRelayConfig, successMessage?: string) => Promise<boolean>,
) {
  const handleSelectStrategy = (strategy: AccountPoolRelayStrategy) =>
    handleQuickRelaySave(
      { ...relayConfig, enabled: relayDisableReason !== null ? false : relayConfig.enabled, strategy },
      `${t('accountsPoolStrategyLabel')}: ${accountPoolStrategyLabel(strategy, t, language)}`,
    );

  const handleToggleRelayEnabled = (enabled: boolean) => {
    if (enabled && relayDisableReason !== null) return Promise.resolve(false);
    return handleQuickRelaySave({ ...relayConfig, enabled });
  };

  const handleUpdateCandidateMinPercent = (percent: number) =>
    handleQuickRelaySave(
      { ...relayConfig, enabled: relayDisableReason !== null ? false : relayConfig.enabled, candidate_min_percent: percent },
      `${t('accountsPoolThreshold')} ${percent}%`,
    );

  return { handleSelectStrategy, handleToggleRelayEnabled, handleUpdateCandidateMinPercent };
}

export function useRelayConfigActions(props: UseRelayConfigActionsOptions) {
  const snapshot = useRelaySettingsSnapshot(props.accounts);
  const membership = useRelayMembership(props, snapshot);
  const preview = useRelayPreview(props, snapshot, props.showRelayConfigModal ? membership.dashboardHostAccount?.id : undefined);
  const persistence = useRelayPersistence(props, snapshot.configRevision);
  const quickHandlers = useRelayQuickHandlers(props, snapshot.relayConfig, membership.relayDisableReason, persistence.handleQuickRelaySave);

  return { ...snapshot, ...membership, ...preview, ...persistence, ...quickHandlers };
}

type UseRelayConfigActionsOptions = {
  accounts: AccountInfo[];
  quotas: Record<string, AccountQuotaSnapshot>;
  modelTab: AccountModelTab;
  resolvedHostEmails: Record<string, string>;
  refreshServingState: () => Promise<void>;
  showRelayConfigModal?: boolean;
  t: TranslationContext['t'];
  language: string;
};

function useRelaySettingsSnapshot(accounts: AccountInfo[]) {
  const configRevision = useConfigStore((state) => state.config?.config_revision ?? null);
  // 后端重发同一份配置时保持排除列表引用，避免重复请求候选预览。
  const excludedIDs = useConfigStore(
    useShallow((state) => state.config?.account_pool_relay_config?.excluded_account_ids ?? [])
  );
  const relayConfig = useConfigStore(useShallow((state) => ({
    ...normalizeRelayConfig(state.config?.account_pool_relay_config),
    excluded_account_ids: excludedIDs,
  })));
  const excludedAccountSet = useMemo(
    () => normalizeExcludedAccountIDs(relayConfig.excluded_account_ids, accounts),
    [relayConfig.excluded_account_ids, accounts]
  );

  return { relayConfig, excludedAccountSet, configRevision };
}

function useRelayMembership(
  { accounts, quotas, resolvedHostEmails }: UseRelayConfigActionsOptions,
  { excludedAccountSet }: ReturnType<typeof useRelaySettingsSnapshot>
) {
  const poolAccountCount = useMemo(
    () => relayCandidateSelectionState(accounts, quotas, excludedAccountSet).selectedCount,
    [accounts, quotas, excludedAccountSet],
  );

  // 仅以已确认的运行态宿主邮箱判定当前宿主账号，不回退到可能过期的 is_active 主账号，
  // 与后端 resolveCurrentHostAccountIDs 保持同源口径，避免冷启动或宿主离线时误锁单号代跑。
  const relayHostAccountIDs = useMemo(() => {
    const emailSet = new Set(
      Object.values(resolvedHostEmails)
        .map((email) => String(email || '').trim().toLowerCase())
        .filter(Boolean)
    );
    return new Set(
      accounts
        .filter((acc) => emailSet.has(String(acc.profile?.email || '').trim().toLowerCase()))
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
  return { dashboardHostAccount, relayHostAccountIDs, relayDisableReason, poolAccountCount };
}

function useRelayPreview(
  { modelTab, accounts, quotas }: UseRelayConfigActionsOptions,
  { configRevision, relayConfig }: ReturnType<typeof useRelaySettingsSnapshot>,
  hostAccountID: string | undefined,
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
    if (!relayConfig.enabled || !hostAccountID || configRevision === null) {
      setRelayPreview(null);
      return;
    }
    let cancelled = false;
    setRelayPreview(null);
    StudioApi.getTopRelayBackupAccounts(
      hostAccountID,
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
    hostAccountID,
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
