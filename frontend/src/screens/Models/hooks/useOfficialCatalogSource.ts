import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { I18nDictionary } from '../../../i18n';
import { StudioApi } from '../../../ipc/bindings';
import { StudioEvents } from '../../../ipc/events';
import { readErrorMessage } from '../../../utils/errorMessage';
import { notify } from '../../../stores/useNotificationStore';
import { useConfigStore } from '../../../stores/useConfigStore';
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
import type { AccountInfo, AccountQuotaSnapshot, HostDetailedStatus } from '../../../types';
import { sortAccountsByTier } from '../../../domain/quota/tierBadgeStyle';
import {
  resolveOfficialCatalogHostState,
  type OfficialCatalogHostPreference,
} from '../officialHost';

interface CatalogSourceParams {
  activeConfig: AppConfig | null;
  accounts: AccountInfo[];
  quotas?: Record<string, AccountQuotaSnapshot | undefined>;
  hosts: HostDetailedStatus[];
  hostsLoaded: boolean;
  isPrivacyMode: boolean;
  disabledCatalogModelIds: string[];
  setOfficialTestSummaryText: (text: string | null) => void;
  s: I18nDictionary;
}

function useCatalogSnapshot() {
  const applyConfig = useConfigStore((state) => state.applyConfig);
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
    return storeCatalog.models.map(toFrontendOfficialModel);
  }, [storeCatalog]);

  return {
    applyConfig, catalogSource, catalogSuspended, catalogRefreshing,
    catalogError, hostEmails, setHostEmails, isFetchingOfficial, setIsFetchingOfficial,
    isUpdatingOfficialHost, setIsUpdatingOfficialHost, officialModelsError,
    setOfficialModelsError, officialSourceError, setOfficialSourceError, officialCatalogModels,
  };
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
    const hasDocument = typeof document !== 'undefined';
    let wasHidden = hasDocument && document.visibilityState === 'hidden';
    const handleVisibilityChange = () => {
      if (document.visibilityState === 'hidden') {
        wasHidden = true;
        return;
      }
      if (document.visibilityState === 'visible' && wasHidden) {
        wasHidden = false;
        void refresh();
      }
    };
    if (hasDocument) {
      document.addEventListener('visibilitychange', handleVisibilityChange);
    }
    void refresh();
    return () => {
      disposed = true;
      ++version;
      if (hasDocument) {
        document.removeEventListener('visibilitychange', handleVisibilityChange);
      }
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
    () => sortAccountsByTier(accounts, quotas),
    [accounts, quotas]
  );

  const hostMatchedAccount = currentEmail
    ? accounts.find((a) => a.profile.email.trim().toLowerCase() === currentEmail)
    : undefined;

  const accountOptions = [
    {
      value: '',
      label: `${s.modelsOfficialAccountCurrent} · ${displayMaskedEmail(currentEmail, isPrivacyMode, s.modelsOfficialAccountNotLoggedIn)}${currentEmail && !hostMatchedAccount ? ` · ${s.modelsOfficialAccountNotImported}` : ''}`,
      description: s.modelsOfficialAccountFollowHost,
      accountId: hostMatchedAccount?.id,
      showBadgeInMenu: false,
    },
    ...orderedAccounts.map((account) => ({
      value: account.id,
      label: displayMaskedEmail(account.profile.email, isPrivacyMode),
      accountId: account.id,
      showBadgeInMenu: true,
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
    } catch (err: unknown) {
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
  const { applyConfig } = snapshot;
  const [pendingDisabledOverrides, setPendingDisabledOverrides] = useState<Record<string, boolean>>({});
  const toggleSeqRef = useRef<Record<string, number>>({});

  const effectiveDisabledCatalogModelIds = useMemo(() => {
    const entries = Object.entries(pendingDisabledOverrides);
    if (entries.length === 0) return disabledCatalogModelIds;
    const next = new Set(disabledCatalogModelIds);
    for (const [id, disabled] of entries) {
      if (disabled) next.add(id);
      else next.delete(id);
    }
    return Array.from(next);
  }, [disabledCatalogModelIds, pendingDisabledOverrides]);

  const handleToggleOfficialGroup = useCallback(
    async (group: GroupedOfficialModel) => {
      const allIds = group.variants.map((v) => v.model.catalogModelId);
      const isCurrentlyDisabled = allIds.some((id) => effectiveDisabledCatalogModelIds.includes(id));
      const nextDisabledFlag = !isCurrentlyDisabled;
      const seqById = new Map<string, number>();
      allIds.forEach((id) => {
        const seq = (toggleSeqRef.current[id] || 0) + 1;
        toggleSeqRef.current[id] = seq;
        seqById.set(id, seq);
      });
      // 待确认状态留在局部展示映射中，不污染全局 useConfigStore.config。
      setPendingDisabledOverrides((prev) => {
        const next = { ...prev };
        allIds.forEach((id) => {
          next[id] = nextDisabledFlag;
        });
        return next;
      });

      try {
        await StudioApi.toggleOfficialModelGroup(allIds, isCurrentlyDisabled);
        try {
          const cfg = await StudioApi.getConfig();
          if (cfg) applyConfig(cfg);
        } catch {
          // 后端已提交，后续 config_changed 事件仍会完成对账。
        }
        notify.success(
          isCurrentlyDisabled
            ? `已启用模型「${group.baseName}」`
            : `已停用模型「${group.baseName}」`
        );
      } catch (err: unknown) {
        notify.error(`切换模型状态失败: ${readErrorMessage(err) || '未知错误'}`);
      } finally {
        setPendingDisabledOverrides((prev) => {
          let changed = false;
          const next = { ...prev };
          seqById.forEach((seq, id) => {
            if (toggleSeqRef.current[id] === seq && id in next) {
              delete next[id];
              changed = true;
            }
          });
          return changed ? next : prev;
        });
      }
    },
    [effectiveDisabledCatalogModelIds, applyConfig]
  );

  return { effectiveDisabledCatalogModelIds, handleToggleOfficialGroup };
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
  const { effectiveDisabledCatalogModelIds, handleToggleOfficialGroup } = toggle;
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
    effectiveDisabledCatalogModelIds,
    handleToggleOfficialGroup,
  };
}
