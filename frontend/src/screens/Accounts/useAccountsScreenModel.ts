import { useMemo, useRef, type Dispatch, type SetStateAction } from 'react';
import type { AccountInfo, AccountQuotaSnapshot, HostDetailedStatus } from '../../types';
import { StudioApi } from '../../ipc/bindings';
import { useAccountStore } from '../../stores/useAccountStore';
import { useConfigStore } from '../../stores/useConfigStore';
import { usePrivacyStore } from '../../stores/usePrivacyStore';
import { useAccountViewStore } from '../../stores/useAccountViewStore';
import { useTranslation } from '../../i18n';
import { type AccountCardHandlers } from './AccountCardItem';
import { useAccountActions } from './useAccountActions';
import { useQuotaResetClock } from '../../hooks/useQuotaResetClock';
import { useAccountsRuntimeSync } from './hooks/useAccountsRuntimeSync';
import { useRelayConfigActions } from './hooks/useRelayConfigActions';
import { useAccountsListPipeline } from './hooks/useAccountsListPipeline';
import type { RelayDialogDraftInit } from './hooks/useAccountsDialogState';

export interface AccountsScreenProps {
  accounts?: AccountInfo[];
  quotas?: Record<string, AccountQuotaSnapshot>;
  onRefresh?: () => void;
  isDark?: boolean;
  onNavigateToSession?: (sessionId: string) => void;
  openRelayConfigRequest?: {
    nonce: number;
    modelDispatchEnabled?: boolean;
    tab?: 'accounts' | 'pool';
    focusAccountId?: string | null;
  } | null;
  onConsumeOpenRelayConfigRequest?: () => void;
}

export interface AccountRelayDialogBridge {
  hosts: HostDetailedStatus[];
  showRelayConfigModal: boolean;
  setRelayDialogDraft: Dispatch<SetStateAction<RelayDialogDraftInit | null>>;
  setShowRelayConfigModal: Dispatch<SetStateAction<boolean>>;
  openModelDispatchDialog: (focusAccountId?: string | null) => void;
}

export interface AccountCardDialogBridge {
  setAccountToSwitch: Dispatch<SetStateAction<AccountInfo | null>>;
  setShowSwitchModal: Dispatch<SetStateAction<boolean>>;
  setAccountForProxy: Dispatch<SetStateAction<AccountInfo | null>>;
  setShowProxyModal: Dispatch<SetStateAction<boolean>>;
  openModelDispatchDialog: (focusAccountId?: string | null) => void;
  setWakeAccountId: Dispatch<SetStateAction<string | null>>;
  setShowWakeModal: Dispatch<SetStateAction<boolean>>;
  setAccountForTags: Dispatch<SetStateAction<AccountInfo | null>>;
  setShowTagsModal: Dispatch<SetStateAction<boolean>>;
  setClaudeScreeningAccountId: Dispatch<SetStateAction<string | null>>;
  setShowClaudeScreeningModal: Dispatch<SetStateAction<boolean>>;
  setDebugAccount: Dispatch<SetStateAction<{ id: string; email: string } | null>>;
  setAccountForAnomaly: Dispatch<SetStateAction<AccountInfo | null>>;
  setShowAnomalyModal: Dispatch<SetStateAction<boolean>>;
  setShowAddModal: Dispatch<SetStateAction<boolean>>;
}

export function useAccountsView(
  { accounts: propAccounts, quotas: propQuotas }: AccountsScreenProps
) {
  const storeAccounts = useAccountStore((s) => s.accounts);
  const customTags = useAccountStore((s) => s.customTags);
  const suppressedHostSyncEmails = useAccountStore((s) => s.suppressedHostSyncEmails);
  const storeQuotas = useAccountStore((s) => s.quotas);
  const accounts = propAccounts ?? storeAccounts;
  const quotas = propQuotas ?? storeQuotas;
  const quotaRefreshFailures = useAccountStore((state) => state.quotaRefreshFailures);
  const availabilityNowSeconds = useQuotaResetClock(quotas);
  const { t, s, language } = useTranslation();
  const isDebugMode = useConfigStore((state) => Boolean(state.config?.developer_mode));

  // 1. 页面级视图与筛选状态
  const modelTab = useAccountViewStore((s) => s.modelTab);
  const setModelTab = useAccountViewStore((s) => s.setModelTab);
  const searchQuery = useAccountViewStore((s) => s.searchQuery);
  const setSearchQuery = useAccountViewStore((s) => s.setSearchQuery);
  const selectedTag = useAccountViewStore((s) => s.selectedTag);
  const setSelectedTag = useAccountViewStore((s) => s.setSelectedTag);
  const tierFilter = useAccountViewStore((s) => s.tierFilter);
  const setTierFilter = useAccountViewStore((s) => s.setTierFilter);
  const sortMode = useAccountViewStore((s) => s.sortMode);
  const setSortMode = useAccountViewStore((s) => s.setSortMode);
  const sortDirection = useAccountViewStore((s) => s.sortDirection);
  const setSortDirection = useAccountViewStore((s) => s.setSortDirection);
  const isPrivacyMode = usePrivacyStore((state) => state.isPrivacyMode);
  const togglePrivacyMode = usePrivacyStore((state) => state.togglePrivacyMode);
  const isCompactMode = useAccountViewStore((state) => state.isCompactMode);
  const toggleCompactMode = useAccountViewStore((state) => state.toggleCompactMode);

  // 2. 刷新进度与自动刷新配置
  const refreshingAccountIds = useAccountStore((state) => state.refreshingAccountIds);
  const isRefreshingAll = useAccountStore((state) => state.isRefreshingAll);
  const quotaRefreshStates = useAccountStore((state) => state.quotaRefreshStates);
  const quotaAutoRefreshEnabled = useConfigStore((state) => state.config?.quota_auto_refresh_enabled ?? true);
  const quotaActiveIntervalSeconds = useConfigStore((state) => state.config?.quota_active_interval_seconds ?? 60);
  const quotaBackgroundIntervalSeconds = useConfigStore((state) => state.config?.quota_background_interval_seconds ?? 1800);
  return {
    isDebugMode, t, accounts, suppressedHostSyncEmails, quotaAutoRefreshEnabled,
    quotaActiveIntervalSeconds, quotaBackgroundIntervalSeconds, quotas, modelTab, language, customTags,
    setModelTab, searchQuery, selectedTag, tierFilter, setTierFilter, sortMode, setSortMode,
    sortDirection, setSortDirection, isCompactMode, isPrivacyMode, availabilityNowSeconds, s,
    setSearchQuery, isRefreshingAll, togglePrivacyMode, toggleCompactMode, setSelectedTag,
    quotaRefreshStates, refreshingAccountIds, quotaRefreshFailures
  };
}

export function useScreenRelay(
  { accounts, suppressedHostSyncEmails, quotaAutoRefreshEnabled, quotaActiveIntervalSeconds,
    quotaBackgroundIntervalSeconds, quotas, modelTab, t, language }: ReturnType<typeof useAccountsView>,
  { hosts, showRelayConfigModal, setRelayDialogDraft, setShowRelayConfigModal, openModelDispatchDialog }: AccountRelayDialogBridge
) {
  const {
    activeSessions,
    resolvedHostEmails,
    refreshHostActiveEmails,
    claudeScreeningProgress,
    accountWakeProgress,
    activeRelayAssignments,
    refreshServingState,
    unimportedHostEmail,
  } = useAccountsRuntimeSync({
    accounts,
    hosts,
    suppressedHostSyncEmails,
    quotaAutoRefreshEnabled,
    quotaActiveIntervalSeconds,
    quotaBackgroundIntervalSeconds,
  });

  // 6. 账号池接力与模型分流操作
  const {
    configRevision,
    relayConfig,
    excludedAccountSet,
    preferredModelsByAccountId,
    relaySavePending,
    relaySaving,
    poolAccountCount,
    relayDisableReason,
    dashboardHostAccount,
    relayPreviewGroup,
    setRelayPreviewGroup,
    topRelayAccounts,
    saveRelayConfig,
    refreshRelayConfig,
    handleSelectStrategy,
    handleToggleModelDispatch,
    handleToggleRelayEnabled,
    handleUpdateCandidateMinPercent,
  } = useRelayConfigActions({
    accounts,
    quotas,
    modelTab,
    resolvedHostEmails,
    refreshServingState,
    showRelayConfigModal,
    setRelayDialogDraft,
    setShowRelayConfigModal,
    openModelDispatchDialog,
    t,
    language,
  });
  return {
    activeSessions, activeRelayAssignments, resolvedHostEmails, relayConfig, dashboardHostAccount,
    relaySavePending, accountWakeProgress, claudeScreeningProgress, relaySaving, poolAccountCount,
    relayDisableReason, handleToggleRelayEnabled, handleToggleModelDispatch, handleSelectStrategy,
    handleUpdateCandidateMinPercent, unimportedHostEmail, excludedAccountSet,
    preferredModelsByAccountId, refreshHostActiveEmails, refreshServingState, configRevision,
    refreshRelayConfig, topRelayAccounts, relayPreviewGroup, setRelayPreviewGroup, saveRelayConfig
  };
}

export function useAccountList(
  { accounts, quotas, customTags, modelTab, setModelTab, searchQuery, selectedTag, tierFilter,
    setTierFilter, sortMode, setSortMode, sortDirection, setSortDirection, isCompactMode, isPrivacyMode,
    availabilityNowSeconds, t }: ReturnType<typeof useAccountsView>,
  { activeSessions, activeRelayAssignments, resolvedHostEmails, relayConfig, dashboardHostAccount }: ReturnType<typeof useScreenRelay>
) {
  const {
    claudeCount,
    geminiCount,
    targetScopeAccounts,
    tierFilterOptions,
    handleSelectModelTab,
    allAvailableTags,
    tagCounts,
    targetFamily,
    accountActivity,
    relayByGroupByAccountId,
    visibleAccounts,
    setIsGridHovered,
    renderedAccounts,
    gridContainerRef,
    transitionRef,
  } = useAccountsListPipeline({
    accounts,
    quotas,
    customTags,
    modelTab,
    setModelTab,
    searchQuery,
    selectedTag,
    tierFilter,
    setTierFilter,
    sortMode,
    setSortMode,
    sortDirection,
    setSortDirection,
    isCompactMode,
    isPrivacyMode,
    availabilityNowSeconds,
    activeSessions,
    activeRelayAssignments,
    resolvedHostEmails,
    relayConfig,
    dashboardHostAccount,
    t,
  });
  return {
    tierFilterOptions, targetScopeAccounts, allAvailableTags, tagCounts, handleSelectModelTab,
    geminiCount, claudeCount, transitionRef, visibleAccounts, gridContainerRef, setIsGridHovered,
    renderedAccounts, accountActivity, targetFamily, relayByGroupByAccountId
  };
}

export function useAccountCommands(
  { onRefresh = () => { } }: AccountsScreenProps,
  { accounts, isPrivacyMode }: ReturnType<typeof useAccountsView>,
  { exportMode }: { exportMode: 'copy' | 'file' | null },
  { resolvedHostEmails }: ReturnType<typeof useScreenRelay>
) {
  const exportAccountCount = accounts.filter((account) => account.has_refresh_token === true).length;
  const {
    handleRefreshAllQuotas,
    handleRefreshSingleAccount,
    handleDeleteAccount,
    handleTogglePin,
    handleCleanInvalidAccounts,
    handleAccountExport,
    handleCopyToken,
    handleCopyEmail,
  } = useAccountActions({
    isPrivacyMode,
    exportMode,
    exportAccountCount,
    resolvedHostEmails,
    onRefresh,
  });
  return {
    handleRefreshSingleAccount, handleCopyToken, handleDeleteAccount, handleTogglePin, handleCopyEmail,
    handleRefreshAllQuotas, exportAccountCount, handleCleanInvalidAccounts, handleAccountExport
  };
}

export function useCardHandlers(
  { onNavigateToSession }: AccountsScreenProps,
  { setAccountToSwitch, setShowSwitchModal, setAccountForProxy, setShowProxyModal,
    openModelDispatchDialog, setWakeAccountId, setShowWakeModal, setAccountForTags, setShowTagsModal,
    setClaudeScreeningAccountId, setShowClaudeScreeningModal, setDebugAccount, setAccountForAnomaly,
    setShowAnomalyModal, setShowAddModal }: AccountCardDialogBridge,
  { handleRefreshSingleAccount, handleCopyToken, handleDeleteAccount, handleTogglePin, handleCopyEmail }: ReturnType<typeof useAccountCommands>
) {
  const handlersRef = useRef<AccountCardHandlers>({} as AccountCardHandlers);
  handlersRef.current = {
    onSetActive: (acc) => {
      setAccountToSwitch(acc);
      setShowSwitchModal(true);
    },
    onRefresh: handleRefreshSingleAccount,
    onCopyToken: handleCopyToken,
    onDelete: handleDeleteAccount,
    onTogglePin: handleTogglePin,
    onCopyEmail: handleCopyEmail,
    onConfigureProxy: (acc) => {
      setAccountForProxy(acc);
      setShowProxyModal(true);
    },
    onConfigureModelDispatch: (acc) => openModelDispatchDialog(acc.id),
    onWake: (accountId) => {
      setWakeAccountId(accountId);
      setShowWakeModal(true);
    },
    onManageTags: (acc) => {
      setAccountForTags(acc);
      setShowTagsModal(true);
    },
    onScreenClaude: (accountId) => {
      setClaudeScreeningAccountId(accountId);
      setShowClaudeScreeningModal(true);
    },
    onNavigateToSession: (sessionId) => onNavigateToSession?.(sessionId),
    onDebugAPI: (acc) => setDebugAccount({ id: acc.id, email: acc.profile?.email || acc.id }),
    onOpenAnomaly: (acc) => {
      setAccountForAnomaly(acc);
      setShowAnomalyModal(true);
    },
    onReauth: () => setShowAddModal(true),
    onOpenExternalUrl: (url) => {
      void StudioApi.openExternalURL(url).catch(() => { });
    },
  };

  const stableHandlers = useMemo<AccountCardHandlers>(() => ({
    onSetActive: (acc) => handlersRef.current.onSetActive(acc),
    onRefresh: (id) => handlersRef.current.onRefresh(id),
    onCopyToken: (acc) => handlersRef.current.onCopyToken(acc),
    onDelete: (acc) => handlersRef.current.onDelete(acc),
    onTogglePin: (id) => handlersRef.current.onTogglePin(id),
    onCopyEmail: (acc) => handlersRef.current.onCopyEmail(acc),
    onConfigureProxy: (acc) => handlersRef.current.onConfigureProxy(acc),
    onConfigureModelDispatch: (acc) => handlersRef.current.onConfigureModelDispatch(acc),
    onWake: (id) => handlersRef.current.onWake(id),
    onManageTags: (acc) => handlersRef.current.onManageTags(acc),
    onScreenClaude: (id) => handlersRef.current.onScreenClaude(id),
    onNavigateToSession: (sid) => handlersRef.current.onNavigateToSession(sid),
    onDebugAPI: (acc) => handlersRef.current.onDebugAPI(acc),
    onOpenAnomaly: (acc) => handlersRef.current.onOpenAnomaly(acc),
    onReauth: () => handlersRef.current.onReauth(),
    onOpenExternalUrl: (url) => handlersRef.current.onOpenExternalUrl(url),
  }), []);
  return { stableHandlers };
}
