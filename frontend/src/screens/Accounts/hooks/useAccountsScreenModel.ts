import { useMemo, useRef, type Dispatch, type SetStateAction } from 'react';
import type { AccountInfo, HostDetailedStatus } from '../../../types';
import { StudioApi } from '../../../ipc/bindings';
import { useAccountStore } from '../../../stores/useAccountStore';
import { useConfigStore } from '../../../stores/useConfigStore';
import { usePrivacyStore } from '../../../stores/usePrivacyStore';
import { useAccountViewStore } from '../../../stores/useAccountViewStore';
import { useTranslation } from '../../../i18n';
import { type AccountCardHandlers } from '../components/AccountCardItem';
import { useAccountActions } from './useAccountActions';
import { useIsDarkTheme } from '../../../hooks/useIsDarkTheme';
import { useQuotaResetClock } from '../../../hooks/useQuotaResetClock';
import { useAccountsRuntimeSync } from './useAccountsRuntimeSync';
import { useRelayConfigActions } from './useRelayConfigActions';
import { useAccountsListPipeline } from './useAccountsListPipeline';
import type { QuotaRefreshConfirmTarget } from '../dialogs/QuotaRefreshConfirmDialog';
import type { AccountNoteEditorTarget } from '../dialogs/AccountNotePopover';

export interface AccountsScreenProps {
  onRefresh?: () => void;
  onNavigateToSession?: (sessionId: string) => void;
}

export interface AccountRelayDialogBridge {
  hosts: HostDetailedStatus[];
  showRelayConfigModal: boolean;
}

export interface AccountCardDialogBridge {
  setAccountToSwitch: Dispatch<SetStateAction<AccountInfo | null>>;
  setShowSwitchModal: Dispatch<SetStateAction<boolean>>;
  setAccountForProxy: Dispatch<SetStateAction<AccountInfo | null>>;
  setShowProxyModal: Dispatch<SetStateAction<boolean>>;
  setWakeAccountId: Dispatch<SetStateAction<string | null>>;
  setShowWakeModal: Dispatch<SetStateAction<boolean>>;
  setAccountForTags: Dispatch<SetStateAction<AccountInfo | null>>;
  setShowTagsModal: Dispatch<SetStateAction<boolean>>;
  setClaudeScreeningAccountId: Dispatch<SetStateAction<string | null>>;
  setShowClaudeScreeningModal: Dispatch<SetStateAction<boolean>>;
  setDebugAccount: Dispatch<SetStateAction<{ id: string; email: string } | null>>;
  setAccountForAnomaly: Dispatch<SetStateAction<AccountInfo | null>>;
  setShowAnomalyModal: Dispatch<SetStateAction<boolean>>;
  setAccountForBankedReset: Dispatch<SetStateAction<AccountInfo | null>>;
  setShowBankedResetModal: Dispatch<SetStateAction<boolean>>;
  setShowAddModal: Dispatch<SetStateAction<boolean>>;
  setRefreshConfirmTarget: Dispatch<SetStateAction<QuotaRefreshConfirmTarget | null>>;
  setNoteEditorTarget: Dispatch<SetStateAction<AccountNoteEditorTarget | null>>;
}

export function useAccountsView() {
  const accounts = useAccountStore((s) => s.accounts);
  const customTags = useAccountStore((s) => s.customTags);
  const suppressedHostSyncEmails = useAccountStore((s) => s.suppressedHostSyncEmails);
  const quotas = useAccountStore((s) => s.quotas);
  const quotaRefreshFailures = useAccountStore((state) => state.quotaRefreshFailures);
  const availabilityNowSeconds = useQuotaResetClock(quotas);
  const { t, s, language } = useTranslation();
  const isDark = useIsDarkTheme();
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
  const checkingAvailabilityAccountIds = useAccountStore((state) => state.checkingAvailabilityAccountIds);
  const isRefreshingAll = useAccountStore((state) => state.isRefreshingAll);
  const quotaRefreshStates = useAccountStore((state) => state.quotaRefreshStates);
  const quotaAutoRefreshEnabled = useConfigStore((state) => state.config?.quota_auto_refresh_enabled ?? true);
  const quotaActiveIntervalSeconds = useConfigStore((state) => state.config?.quota_active_interval_seconds ?? 60);
  const quotaBackgroundIntervalSeconds = useConfigStore((state) => state.config?.quota_background_interval_seconds ?? 1800);
  return {
    isDebugMode, isDark, t, accounts, suppressedHostSyncEmails, quotaAutoRefreshEnabled,
    quotaActiveIntervalSeconds, quotaBackgroundIntervalSeconds, quotas, modelTab, language, customTags,
    setModelTab, searchQuery, selectedTag, tierFilter, setTierFilter, sortMode, setSortMode,
    sortDirection, setSortDirection, isCompactMode, isPrivacyMode, availabilityNowSeconds, s,
    setSearchQuery, isRefreshingAll, togglePrivacyMode, toggleCompactMode, setSelectedTag,
    quotaRefreshStates, refreshingAccountIds, checkingAvailabilityAccountIds, quotaRefreshFailures
  };
}

export function useScreenRelay(
  { accounts, suppressedHostSyncEmails, quotaAutoRefreshEnabled, quotaActiveIntervalSeconds,
    quotaBackgroundIntervalSeconds, quotas, modelTab, t, language }: ReturnType<typeof useAccountsView>,
  { hosts, showRelayConfigModal }: AccountRelayDialogBridge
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

  // 6. 账号池接力与调度操作
  const {
    configRevision,
    relayConfig,
    excludedAccountSet,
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
    handleToggleRelayEnabled,
    handleUpdateCandidateMinPercent,
  } = useRelayConfigActions({
    accounts,
    quotas,
    modelTab,
    resolvedHostEmails,
    refreshServingState,
    showRelayConfigModal,
    t,
    language,
  });
  return {
    activeSessions, activeRelayAssignments, resolvedHostEmails, relayConfig, dashboardHostAccount,
    relaySavePending, accountWakeProgress, claudeScreeningProgress, relaySaving, poolAccountCount,
    relayDisableReason, handleToggleRelayEnabled, handleSelectStrategy,
    handleUpdateCandidateMinPercent, unimportedHostEmail, excludedAccountSet,
    refreshHostActiveEmails, refreshServingState, configRevision,
    refreshRelayConfig, topRelayAccounts, relayPreviewGroup, setRelayPreviewGroup, saveRelayConfig
  };
}

export function useAccountList(
  { accounts, quotas, customTags, modelTab, setModelTab, searchQuery, selectedTag, tierFilter,
    setTierFilter, sortMode, setSortMode, sortDirection, setSortDirection, isCompactMode, isPrivacyMode,
    availabilityNowSeconds, t }: ReturnType<typeof useAccountsView>,
  {
    activeSessions, activeRelayAssignments, resolvedHostEmails, relayConfig,
    excludedAccountSet, relayDisableReason, dashboardHostAccount,
  }: ReturnType<typeof useScreenRelay>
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
    excludedAccountSet,
    relayDisableReason,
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
    handleCheckAccountAvailability,
    handleDeleteAccount,
    handleSaveAccountNote,
    handleDeleteAccountNote,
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
    handleRefreshSingleAccount, handleCheckAccountAvailability, handleCopyToken, handleDeleteAccount,
    handleSaveAccountNote, handleDeleteAccountNote, handleTogglePin, handleCopyEmail, handleRefreshAllQuotas,
    exportAccountCount, handleCleanInvalidAccounts, handleAccountExport
  };
}

export function useCardHandlers(
  { onNavigateToSession }: AccountsScreenProps,
  { setAccountToSwitch, setShowSwitchModal, setAccountForProxy, setShowProxyModal,
    setWakeAccountId, setShowWakeModal, setAccountForTags, setShowTagsModal,
    setClaudeScreeningAccountId, setShowClaudeScreeningModal, setDebugAccount, setAccountForAnomaly,
    setShowAnomalyModal, setAccountForBankedReset, setShowBankedResetModal, setShowAddModal,
    setRefreshConfirmTarget, setNoteEditorTarget }: AccountCardDialogBridge,
  { handleCheckAccountAvailability, handleCopyToken, handleDeleteAccount, handleDeleteAccountNote, handleTogglePin, handleCopyEmail }: ReturnType<typeof useAccountCommands>
) {
  const handlersRef = useRef<AccountCardHandlers>({} as AccountCardHandlers);
  handlersRef.current = {
    onSetActive: (acc) => {
      setAccountToSwitch(acc);
      setShowSwitchModal(true);
    },
    onRefresh: (accountId) => {
      const st = useAccountStore.getState();
      if (st.singleRefreshingAccountIds.has(accountId) || st.checkingAvailabilityAccountIds.has(accountId)) {
        return;
      }
      setRefreshConfirmTarget({ mode: 'single', accountId });
    },
    onCheckAvailability: handleCheckAccountAvailability,
    onCopyToken: handleCopyToken,
    onDelete: handleDeleteAccount,
    onTogglePin: handleTogglePin,
    onCopyEmail: handleCopyEmail,
    onConfigureProxy: (acc) => {
      setAccountForProxy(acc);
      setShowProxyModal(true);
    },
    onWake: (accountId) => {
      setWakeAccountId(accountId);
      setShowWakeModal(true);
    },
    onManageTags: (acc) => {
      setAccountForTags(acc);
      setShowTagsModal(true);
    },
    onEditNote: (acc, anchorEl) => {
      const rect = anchorEl?.getBoundingClientRect();
      setNoteEditorTarget({
        accountId: acc.id,
        anchorRect: rect
          ? { left: rect.left, top: rect.top, bottom: rect.bottom, width: rect.width, height: rect.height }
          : null,
      });
    },
    onDeleteNote: (acc) => {
      void handleDeleteAccountNote(acc).catch(() => {});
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
    onOpenBankedResets: (acc) => {
      setAccountForBankedReset(acc);
      setShowBankedResetModal(true);
    },
    onReauth: () => setShowAddModal(true),
    onOpenExternalUrl: (url) => {
      void StudioApi.openExternalURL(url).catch(() => { });
    },
  };

  const stableHandlers = useMemo<AccountCardHandlers>(() => ({
    onSetActive: (acc) => handlersRef.current.onSetActive(acc),
    onRefresh: (id) => handlersRef.current.onRefresh(id),
    onCheckAvailability: (id) => handlersRef.current.onCheckAvailability(id),
    onCopyToken: (acc) => handlersRef.current.onCopyToken(acc),
    onDelete: (acc) => handlersRef.current.onDelete(acc),
    onTogglePin: (id) => handlersRef.current.onTogglePin(id),
    onCopyEmail: (acc) => handlersRef.current.onCopyEmail(acc),
    onConfigureProxy: (acc) => handlersRef.current.onConfigureProxy(acc),
    onWake: (id) => handlersRef.current.onWake(id),
    onManageTags: (acc) => handlersRef.current.onManageTags(acc),
    onEditNote: (acc, anchorEl) => handlersRef.current.onEditNote(acc, anchorEl),
    onDeleteNote: (acc) => handlersRef.current.onDeleteNote(acc),
    onScreenClaude: (id) => handlersRef.current.onScreenClaude(id),
    onNavigateToSession: (sid) => handlersRef.current.onNavigateToSession(sid),
    onDebugAPI: (acc) => handlersRef.current.onDebugAPI(acc),
    onOpenAnomaly: (acc) => handlersRef.current.onOpenAnomaly(acc),
    onOpenBankedResets: (acc) => handlersRef.current.onOpenBankedResets(acc),
    onReauth: () => handlersRef.current.onReauth(),
    onOpenExternalUrl: (url) => handlersRef.current.onOpenExternalUrl(url),
  }), []);
  return { stableHandlers };
}
