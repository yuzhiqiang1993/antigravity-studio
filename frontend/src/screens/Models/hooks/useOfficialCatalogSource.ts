import { useCallback, useEffect, useMemo, useState } from 'react';
import { StudioApi } from '../../../ipc/bindings';
import { StudioEvents } from '../../../ipc/events';
import { notify } from '../../../stores/useNotificationStore';
import { useModelStore } from '../../../stores/useModelStore';
import { resolveAccountHostEmails } from '../../../domain/quota/accountActivity';
import { displayMaskedEmail, maskTextEmails } from '../../../utils/privacy';
import { toFrontendOfficialModel } from '../../../domain/model/catalogModelMapper';
import { groupOfficialModels } from '../../../domain/model/grouping';
import type {
  AppConfig,
  GroupedOfficialModel,
  OfficialCatalogModel,
} from '../../../domain/model/types';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import { resolveAccountTier } from '../../../domain/quota/types';
import {
  resolveOfficialCatalogHostState,
  type OfficialCatalogHostPreference,
} from '../officialHost';

interface CatalogSourceParams {
  activeConfig: AppConfig | null;
  accounts: AccountInfo[];
  quotas?: Record<string, AccountQuotaSnapshot | undefined>;
  hosts: any[];
  hostsLoaded: boolean;
  isPrivacyMode: boolean;
  disabledCatalogModelIds: string[];
  setOfficialTestSummaryText: (text: string | null) => void;
  s: Record<string, string>;
}

function useCatalogSnapshot() {
  const applyConfig = useModelStore((state) => state.applyConfig);
  const patchConfig = useModelStore((state) => state.patchConfig);
  const storeCatalog = useModelStore((state) => state.officialCatalog);
  const catalogSource = useModelStore((state) => state.catalogSource);
  const catalogSuspended = useModelStore((state) => state.catalogSuspended);
  const catalogRefreshing = useModelStore((state) => state.catalogRefreshing);
  const catalogError = useModelStore((state) => state.catalogError);

  const [hostEmails, setHostEmails] = useState<Record<string, string> | null>(null);
  const [isFetchingOfficial, setIsFetchingOfficial] = useState(false);
  const [isUpdatingOfficialHost, setIsUpdatingOfficialHost] = useState(false);
  const [officialModelsError, setOfficialModelsError] = useState<string | null>(null);
  const [officialSourceError, setOfficialSourceError] = useState<string | null>(null);

  const officialCatalogModels = useMemo<OfficialCatalogModel[]>(() => {
    if (!storeCatalog?.models || storeCatalog.models.length === 0) return [];
    return (storeCatalog.models as any[]).map(toFrontendOfficialModel);
  }, [storeCatalog]);

  return {
    applyConfig, patchConfig, catalogSource, catalogSuspended, catalogRefreshing,
    catalogError, hostEmails, setHostEmails, isFetchingOfficial, setIsFetchingOfficial,
    isUpdatingOfficialHost, setIsUpdatingOfficialHost, officialModelsError,
    setOfficialModelsError, officialSourceError, setOfficialSourceError, officialCatalogModels,
  };
}

function catalogAccountTierRank(
  account: AccountInfo,
  snapshot: AccountQuotaSnapshot | undefined,
): number {
  const tier =
    resolveAccountTier(snapshot) ??
    (String(account.profile?.tier || '').trim().toUpperCase() || 'PRO');
  switch (tier) {
    case 'ULTRA':
      return 0;
    case 'ENTERPRISE':
      return 1;
    case 'PRO':
      return snapshot?.hasAdvancedModelsCohort ? 2 : 3;
    default:
      return 4;
  }
}

function formatCatalogAccountTierLabel(
  account: AccountInfo,
  snapshot: AccountQuotaSnapshot | undefined,
  s: Record<string, string>,
): string {
  const tier =
    resolveAccountTier(snapshot) ??
    (String(account.profile?.tier || '').trim().toUpperCase() || 'PRO');
  switch (tier) {
    case 'ULTRA':
      return s.accountsTierUltra || 'Ultra';
    case 'ENTERPRISE':
      return s.accountsTierEnterprise || 'Enterprise';
    case 'FREE':
      return s.accountsTierFree || 'Free';
    default:
      return s.accountsTierPro || 'Pro';
  }
}

function useCatalogAccountSource(params: CatalogSourceParams, snapshot: ReturnType<typeof useCatalogSnapshot>) {
  const { activeConfig, accounts, quotas = {}, hosts, hostsLoaded, isPrivacyMode, s } = params;
  const { hostEmails, setHostEmails, setOfficialModelsError } = snapshot;

  useEffect(() => {
    let version = 0;
    let disposed = false;
    const refresh = async () => {
      const request = ++version;
      try {
        const emails = await StudioApi.getHostActiveEmails();
        if (!disposed && request === version) setHostEmails(emails);
      } catch (error) {
        if (!disposed && request === version) setOfficialModelsError(String(error));
      }
    };
    const unlistenEmails = StudioEvents.onHostActiveEmailsChanged((emails) => {
      ++version;
      setHostEmails(emails);
    });
    const unlistenHosts = StudioEvents.onHostStatusChanged(() => {
      void refresh();
    });
    void refresh();
    return () => {
      disposed = true;
      ++version;
      unlistenEmails();
      unlistenHosts();
    };
  }, []);

  const officialHostResolution = useMemo(
    () => resolveOfficialCatalogHostState(activeConfig?.official_catalog_host, hosts),
    [activeConfig?.official_catalog_host, hosts]
  );

  const selectedAccountID = activeConfig?.official_catalog_account_id || '';
  const resolvedEmails = resolveAccountHostEmails(hostEmails || {}, hosts);
  const hostKey =
    officialHostResolution.effectiveHost === 'extension'
      ? 'vscode'
      : officialHostResolution.effectiveHost;
  const currentEmail = resolvedEmails[hostKey];
  const selectedAccount = accounts.find((account) =>
    selectedAccountID
      ? account.id === selectedAccountID
      : account.profile.email.trim().toLowerCase() === currentEmail
  );
  const sourceKey = JSON.stringify([
    officialHostResolution.effectiveHost,
    selectedAccountID,
    selectedAccountID ? selectedAccount?.profile.email || '' : currentEmail,
    selectedAccount?.id || '',
  ]);
  const sourceReady = Boolean(activeConfig && hostsLoaded && hostEmails !== null);
  const unavailableSourceError = !selectedAccount
    ? selectedAccountID
      ? s.modelsOfficialAccountMissing
      : currentEmail
        ? s.modelsOfficialAccountNotImported
        : s.modelsOfficialAccountNotLoggedIn
    : null;

  const orderedAccounts = useMemo(
    () =>
      [...accounts].sort((a, b) => {
        const diff =
          catalogAccountTierRank(a, quotas[a.id]) - catalogAccountTierRank(b, quotas[b.id]);
        if (diff !== 0) return diff;
        return (a.profile?.email || a.id)
          .toLowerCase()
          .localeCompare((b.profile?.email || b.id).toLowerCase());
      }),
    [accounts, quotas]
  );

  const accountOptions = [
    {
      value: '',
      label: `${s.modelsOfficialAccountCurrent} · ${displayMaskedEmail(currentEmail, isPrivacyMode, s.modelsOfficialAccountNotLoggedIn)}${currentEmail && !accounts.some((a) => a.profile.email.trim().toLowerCase() === currentEmail) ? ` · ${s.modelsOfficialAccountNotImported}` : ''}`,
      description: s.modelsOfficialAccountFollowHost,
    },
    ...orderedAccounts.map((account) => ({
      value: account.id,
      label: displayMaskedEmail(account.profile.email, isPrivacyMode),
      description: formatCatalogAccountTierLabel(account, quotas[account.id], s),
    })),
    ...(selectedAccountID && !selectedAccount
      ? [{ value: selectedAccountID, label: s.modelsOfficialAccountMissing }]
      : []),
  ];

  return {
    officialHostResolution, selectedAccountID, sourceKey, sourceReady, unavailableSourceError,
    accountOptions,
  };
}

function useCatalogSync(
  params: CatalogSourceParams,
  snapshot: ReturnType<typeof useCatalogSnapshot>,
  source: ReturnType<typeof useCatalogAccountSource>,
) {
  const { isPrivacyMode, setOfficialTestSummaryText, s } = params;
  const {
    applyConfig, catalogSource, catalogSuspended, setIsFetchingOfficial,
    setOfficialModelsError, setOfficialSourceError, officialCatalogModels,
  } = snapshot;
  const { sourceKey, sourceReady, unavailableSourceError } = source;

  useEffect(() => {
    if (!sourceReady || catalogSuspended) return;
    setOfficialModelsError(null);
    setOfficialTestSummaryText(null);
    void useModelStore.getState().ensureOfficialCatalog(sourceKey, unavailableSourceError).catch(() => {});
  }, [sourceKey, sourceReady, catalogSuspended, unavailableSourceError, setOfficialTestSummaryText]);

  const groupedOfficial = useMemo(
    () =>
      groupOfficialModels(
        sourceReady && !unavailableSourceError && sourceKey === catalogSource && !catalogSuspended
          ? officialCatalogModels
          : []
      ),
    [officialCatalogModels, sourceReady, unavailableSourceError, sourceKey, catalogSource, catalogSuspended]
  );

  const handleRefreshOfficial = useCallback(async () => {
    setIsFetchingOfficial(true);
    setOfficialModelsError(null);
    setOfficialSourceError(null);
    setOfficialTestSummaryText(null);
    const source = useModelStore.getState().catalogSource;
    try {
      if (useModelStore.getState().catalogSuspended) {
        applyConfig(await StudioApi.getConfig());
        useModelStore.getState().suspendCatalog(false);
        return;
      }
      if (!sourceReady || unavailableSourceError) {
        throw new Error(unavailableSourceError || s.modelsOfficialWaitingSync);
      }
      await useModelStore.getState().refreshOfficialCatalog();
      if (source === useModelStore.getState().catalogSource) notify.success(s.modelsOfficialSynced);
    } catch (err: any) {
      if (source !== useModelStore.getState().catalogSource) return;
      setOfficialModelsError(String(err));
      notify.error(maskTextEmails(String(err), isPrivacyMode));
    } finally {
      if (source === useModelStore.getState().catalogSource) setIsFetchingOfficial(false);
    }
  }, [
    s.modelsOfficialSynced,
    s.modelsOfficialWaitingSync,
    sourceReady,
    unavailableSourceError,
    isPrivacyMode,
    setOfficialTestSummaryText,
    applyConfig,
  ]);

  return { groupedOfficial, handleRefreshOfficial };
}

function useCatalogSourceChanges(params: CatalogSourceParams, snapshot: ReturnType<typeof useCatalogSnapshot>) {
  const { isPrivacyMode, setOfficialTestSummaryText } = params;
  const {
    applyConfig, setIsFetchingOfficial, setIsUpdatingOfficialHost, setOfficialModelsError,
    setOfficialSourceError,
  } = snapshot;

  const changeOfficialSource = useCallback(
    async (save: () => Promise<void>) => {
      setIsUpdatingOfficialHost(true);
      setOfficialSourceError(null);
      setOfficialModelsError(null);
      setOfficialTestSummaryText(null);
      useModelStore.getState().suspendCatalog(true);
      let failure: unknown;
      try {
        await save();
      } catch (error) {
        failure = error;
      }
      try {
        const config = await StudioApi.getConfig();
        applyConfig(config);
        useModelStore.getState().suspendCatalog(false);
      } catch (error) {
        failure = failure || error;
      } finally {
        if (failure) {
          setOfficialSourceError(String(failure));
          notify.error(maskTextEmails(String(failure), isPrivacyMode));
        }
        setIsFetchingOfficial(false);
        setIsUpdatingOfficialHost(false);
      }
    },
    [applyConfig, isPrivacyMode, setOfficialTestSummaryText]
  );

  const handleSelectOfficialHost = useCallback(
    (host: OfficialCatalogHostPreference) =>
      changeOfficialSource(() => StudioApi.setOfficialCatalogHost(host)),
    [changeOfficialSource]
  );
  const handleSelectOfficialAccount = useCallback(
    (accountID: string) =>
      changeOfficialSource(() => StudioApi.setOfficialCatalogAccount(accountID)),
    [changeOfficialSource]
  );

  return { handleSelectOfficialHost, handleSelectOfficialAccount };
}

function useOfficialGroupToggle(params: CatalogSourceParams, snapshot: ReturnType<typeof useCatalogSnapshot>) {
  const { disabledCatalogModelIds } = params;
  const { applyConfig, patchConfig } = snapshot;

  const handleToggleOfficialGroup = useCallback(
    async (group: GroupedOfficialModel) => {
      const allIds = group.variants.map((v) => v.model.catalogModelId);
      const isCurrentlyDisabled = allIds.some((id) => disabledCatalogModelIds.includes(id));

      const nextDisabled = isCurrentlyDisabled
        ? disabledCatalogModelIds.filter((id) => !allIds.includes(id))
        : Array.from(new Set([...disabledCatalogModelIds, ...allIds]));
      patchConfig({ disabled_official_catalog_model_ids: nextDisabled });

      try {
        await StudioApi.toggleOfficialModelGroup(allIds, isCurrentlyDisabled);
        notify.success(
          isCurrentlyDisabled
            ? `已启用模型「${group.baseName}」`
            : `已停用模型「${group.baseName}」`
        );
      } catch (err: any) {
        try {
          const cfg = await StudioApi.getConfig();
          if (cfg) applyConfig(cfg);
        } catch {
          // 回滚拉取失败时保留乐观结果，由后续事件对账
        }
        notify.error(`切换模型状态失败: ${err?.message || '未知错误'}`);
      }
    },
    [disabledCatalogModelIds, patchConfig, applyConfig]
  );

  return { handleToggleOfficialGroup };
}

export function useOfficialCatalogSource(params: CatalogSourceParams) {
  const { isPrivacyMode } = params;

  const snapshot = useCatalogSnapshot();
  const {
    catalogRefreshing, catalogError, isFetchingOfficial, isUpdatingOfficialHost,
    officialModelsError, setOfficialModelsError, officialSourceError,
  } = snapshot;
  const source = useCatalogAccountSource(params, snapshot);
  const {
    officialHostResolution, selectedAccountID, sourceReady, unavailableSourceError,
    accountOptions,
  } = source;
  const sync = useCatalogSync(params, snapshot, source);
  const { groupedOfficial, handleRefreshOfficial } = sync;
  const changes = useCatalogSourceChanges(params, snapshot);
  const { handleSelectOfficialHost, handleSelectOfficialAccount } = changes;
  const toggle = useOfficialGroupToggle(params, snapshot);
  const { handleToggleOfficialGroup } = toggle;
  const resolvedFetchError =
    maskTextEmails(
      officialSourceError ||
        officialModelsError ||
        (sourceReady ? unavailableSourceError : null) ||
        catalogError ||
        '',
      isPrivacyMode
    ) || null;

  return {
    groupedOfficial,
    isFetchingOfficial: isFetchingOfficial || catalogRefreshing,
    isUpdatingOfficialHost,
    officialHostResolution,
    selectedAccountID,
    accountOptions,
    sourceReady,
    unavailableSourceError,
    resolvedFetchError,
    setOfficialModelsError,
    handleRefreshOfficial,
    handleSelectOfficialHost,
    handleSelectOfficialAccount,
    handleToggleOfficialGroup,
  };
}
