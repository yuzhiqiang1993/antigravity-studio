import React, { useCallback, useMemo } from 'react';
import type { AccountInfo, AccountQuotaSnapshot, HostDetailedStatus } from '../../../types';
import { useTranslation } from '../../../i18n';
import { useAccountStore } from '../../../stores/useAccountStore';
import { useConfigStore } from '../../../stores/useConfigStore';
import { usePrivacyStore } from '../../../stores/usePrivacyStore';
import { useOverviewStore } from '../../../stores/useOverviewStore';
import { useAccountViewStore } from '../../../stores/useAccountViewStore';
import { useIsDarkTheme } from '../../../hooks/useIsDarkTheme';
import { computeAccountTagStats } from '../../../domain/quota/accountTagStats';
import {
  AccountPoolRelayConfig,
  isClaudeEligibleAccount,
  resolveAccountAnomaly,
  resolveAccountTier,
  toUiModel,
} from '../../../domain/quota/types';
import type { SchedulingGroup } from '../../../domain/quota/modelCapabilities';
import type { useAccountsDialogState } from '../hooks/useAccountsDialogState';
import {
  useAccountDialogMutations,
  type AccountDialogMutations,
} from '../hooks/useAccountDialogMutations';
import type { AccountSwitchBridge } from '../hooks/useAccountSwitchFeedback';

// 弹窗群按需动态懒加载（提升账号主界面渲染效率，避免初始解析 600KB 弹窗群）
const AddAccountModal = React.lazy(() => import('./AddAccountModal').then(m => ({ default: m.AddAccountModal })));
const AccountSwitchDialog = React.lazy(() => import('./AccountSwitchDialog').then(m => ({ default: m.AccountSwitchDialog })));
const AccountWakeDialog = React.lazy(() => import('./AccountWakeDialog').then(m => ({ default: m.AccountWakeDialog })));
const AccountAnomalyDialog = React.lazy(() => import('./AccountAnomalyDialog').then(m => ({ default: m.AccountAnomalyDialog })));
const AccountTagsDialog = React.lazy(() => import('./AccountTagsDialog').then(m => ({ default: m.AccountTagsDialog })));
const ManageAccountTagsDialog = React.lazy(() => import('./ManageAccountTagsDialog').then(m => ({ default: m.ManageAccountTagsDialog })));
const AccountQuickLinksDialog = React.lazy(() => import('./AccountQuickLinksDialog').then(m => ({ default: m.AccountQuickLinksDialog })));
const AccountProxyConfigDialog = React.lazy(() => import('./AccountProxyConfigDialog').then(m => ({ default: m.AccountProxyConfigDialog })));
const AccountPoolRelayConfigDialog = React.lazy(() => import('./AccountPoolRelayConfigDialog').then(m => ({ default: m.AccountPoolRelayConfigDialog })));
const QuotaRefreshConfigDialog = React.lazy(() => import('./QuotaRefreshConfigDialog').then(m => ({ default: m.QuotaRefreshConfigDialog })));
const QuotaRefreshConfirmDialog = React.lazy(() => import('./QuotaRefreshConfirmDialog').then(m => ({ default: m.QuotaRefreshConfirmDialog })));
const ClaudeScreeningDialog = React.lazy(() => import('./ClaudeScreeningDialog').then(m => ({ default: m.ClaudeScreeningDialog })));
const AccountBankedResetDialog = React.lazy(() => import('./AccountBankedResetDialog').then(m => ({ default: m.AccountBankedResetDialog })));
const AccountNotePopover = React.lazy(() => import('./AccountNotePopover').then(m => ({ default: m.AccountNotePopover })));

export interface AccountsDialogsHostProps {
  dialogs: ReturnType<typeof useAccountsDialogState>;
  switchBridge: AccountSwitchBridge;
  relay: {
    relayConfig: AccountPoolRelayConfig;
    configRevision: number | null;
    refreshRelayConfig: () => Promise<{ config: AccountPoolRelayConfig; revision: number }>;
    topRelayAccounts: AccountInfo[];
    relayPreviewGroup: SchedulingGroup;
    setRelayPreviewGroup: (group: SchedulingGroup) => void;
    resolvedHostEmails: Record<string, string>;
    saveRelayConfig: (next: AccountPoolRelayConfig, expectedRevision: number, successMessage?: string) => Promise<boolean>;
    refreshHostActiveEmails: () => Promise<void>;
    refreshServingState: () => Promise<void>;
  };
  commands: {
    onRefresh: () => void;
    onRefreshAllQuotas: (checkAvailability?: boolean) => void;
    onRefreshSingleAccount: (accountId: string, checkAvailability?: boolean) => void;
    onSaveAccountNote: (account: AccountInfo, note: string) => Promise<void>;
    onDeleteAccountNote: (account: AccountInfo) => Promise<void>;
  };
}

interface DialogHostStoreContext {
  accounts: AccountInfo[];
  quotas: Record<string, AccountQuotaSnapshot>;
  hosts: HostDetailedStatus[];
  isPrivacyMode: boolean;
  isDark: boolean;
  allAvailableTags: string[];
  tagCounts: Record<string, number>;
  targetScopeAccounts: AccountInfo[];
  quotaAutoRefreshEnabled: boolean;
  quotaActiveIntervalSeconds: number;
  quotaBackgroundIntervalSeconds: number;
  refreshSwitchHosts: () => Promise<string | null>;
}

export const AccountsDialogsHost: React.FC<AccountsDialogsHostProps> = ({
  dialogs,
  switchBridge,
  relay,
  commands,
}) => {
  const { s } = useTranslation();
  const isDark = useIsDarkTheme();
  const accounts = useAccountStore((st) => st.accounts);
  const quotas = useAccountStore((st) => st.quotas);
  const customTags = useAccountStore((st) => st.customTags);
  const isPrivacyMode = usePrivacyStore((st) => st.isPrivacyMode);
  const hosts = useOverviewStore((st) => st.hosts);
  const selectedTag = useAccountViewStore((st) => st.selectedTag);
  const setSelectedTag = useAccountViewStore((st) => st.setSelectedTag);
  const modelTab = useAccountViewStore((st) => st.modelTab);
  const quotaAutoRefreshEnabled = useConfigStore((st) => st.config?.quota_auto_refresh_enabled ?? true);
  const quotaActiveIntervalSeconds = useConfigStore((st) => st.config?.quota_active_interval_seconds ?? 60);
  const quotaBackgroundIntervalSeconds = useConfigStore((st) => st.config?.quota_background_interval_seconds ?? 1800);

  const { allAvailableTags, tagCounts } = useMemo(
    () => computeAccountTagStats(accounts, customTags),
    [accounts, customTags],
  );
  const targetScopeAccounts = useMemo(
    () => (modelTab === 'CLAUDE' ? accounts.filter((acc) => isClaudeEligibleAccount(acc, quotas[acc.id])) : accounts),
    [accounts, quotas, modelTab],
  );
  const refreshSwitchHosts = useCallback(() => useOverviewStore.getState().fetchHosts(true), []);

  const mutations = useAccountDialogMutations({
    onRefresh: commands.onRefresh,
    accountToSwitch: dialogs.accountToSwitch,
    setAccountToSwitch: dialogs.setAccountToSwitch,
    setShowSwitchModal: dialogs.setShowSwitchModal,
    switchingAccountId: switchBridge.switchingAccountId,
    setSwitchingAccountId: switchBridge.setSwitchingAccountId,
    beginSwitchFeedback: switchBridge.beginSwitchFeedback,
    finishSwitchFeedback: switchBridge.finishSwitchFeedback,
    refreshHostActiveEmails: relay.refreshHostActiveEmails,
    refreshServingState: relay.refreshServingState,
    isPrivacyMode,
    accountForProxy: dialogs.accountForProxy,
    setShowProxyModal: dialogs.setShowProxyModal,
    setAccountForProxy: dialogs.setAccountForProxy,
    accountForTags: dialogs.accountForTags,
    setShowTagsModal: dialogs.setShowTagsModal,
    setAccountForTags: dialogs.setAccountForTags,
    selectedTag,
    setSelectedTag,
  });

  const storeCtx: DialogHostStoreContext = {
    accounts, quotas, hosts, isPrivacyMode, isDark, allAvailableTags, tagCounts,
    targetScopeAccounts, quotaAutoRefreshEnabled, quotaActiveIntervalSeconds,
    quotaBackgroundIntervalSeconds, refreshSwitchHosts,
  };

  return (
    <>
      <AccountCoreDialogs dialogs={dialogs} storeCtx={storeCtx} commands={commands} mutations={mutations} />
      <AccountMaintenanceDialogs dialogs={dialogs} storeCtx={storeCtx} commands={commands} mutations={mutations} s={s} />
      <AccountTagDialogs dialogs={dialogs} storeCtx={storeCtx} mutations={mutations} />
      <AccountPoolDialogs dialogs={dialogs} storeCtx={storeCtx} relay={relay} commands={commands} mutations={mutations} />
    </>
  );
};

function AccountCoreDialogs({
  dialogs,
  storeCtx,
  commands,
  mutations,
}: {
  dialogs: AccountsDialogsHostProps['dialogs'];
  storeCtx: DialogHostStoreContext;
  commands: AccountsDialogsHostProps['commands'];
  mutations: AccountDialogMutations;
}) {
  return (
    <>
      {dialogs.showAddModal && (
        <AddAccountModal
          isOpen={dialogs.showAddModal}
          onClose={() => dialogs.setShowAddModal(false)}
          onSuccess={() => {
            dialogs.setShowAddModal(false);
            commands.onRefresh();
          }}
        />
      )}

      {dialogs.showSwitchModal && dialogs.accountToSwitch && (
        <AccountSwitchDialog
          targetAccount={dialogs.accountToSwitch}
          snapshot={storeCtx.quotas[dialogs.accountToSwitch.id]}
          tier={resolveAccountTier(storeCtx.quotas[dialogs.accountToSwitch.id])}
          hosts={storeCtx.hosts}
          onRefreshHosts={storeCtx.refreshSwitchHosts}
          isPrivacyMode={storeCtx.isPrivacyMode}
          isSwitching={false}
          isDark={storeCtx.isDark}
          onConfirm={mutations.confirmAccountSwitch}
          onDismiss={() => {
            dialogs.setShowSwitchModal(false);
            dialogs.setAccountToSwitch(null);
          }}
        />
      )}

      {dialogs.showProxyModal && dialogs.accountForProxy && (
        <AccountProxyConfigDialog
          account={dialogs.accountForProxy}
          onDismiss={() => {
            dialogs.setShowProxyModal(false);
            dialogs.setAccountForProxy(null);
          }}
          onSave={mutations.saveProxyConfig}
          onTestProxy={mutations.testProxyConfig}
        />
      )}

      {dialogs.showWakeModal && (
        <AccountWakeDialog
          accounts={storeCtx.accounts}
          quotas={storeCtx.quotas}
          isPrivacyMode={storeCtx.isPrivacyMode}
          isDark={storeCtx.isDark}
          initialSelectedAccountId={dialogs.wakeAccountId}
          onDismiss={() => {
            dialogs.setShowWakeModal(false);
            dialogs.setWakeAccountId(null);
            commands.onRefresh();
          }}
        />
      )}
    </>
  );
}

function AccountTagDialogs({
  dialogs,
  storeCtx,
  mutations,
}: {
  dialogs: AccountsDialogsHostProps['dialogs'];
  storeCtx: DialogHostStoreContext;
  mutations: AccountDialogMutations;
}) {
  return (
    <>
      {dialogs.showTagsModal && dialogs.accountForTags && (
        <AccountTagsDialog
          account={dialogs.accountForTags}
          allAvailableTags={storeCtx.allAvailableTags}
          onDismiss={() => {
            dialogs.setShowTagsModal(false);
            dialogs.setAccountForTags(null);
          }}
          onSave={mutations.saveAccountTags}
        />
      )}

      {dialogs.showManageTagsModal && (
        <ManageAccountTagsDialog
          open={dialogs.showManageTagsModal}
          onClose={() => dialogs.setShowManageTagsModal(false)}
          tags={storeCtx.allAvailableTags}
          tagCounts={storeCtx.tagCounts}
          onCreateTag={mutations.createCustomTag}
          onRenameTag={mutations.renameCustomTag}
          onDeleteTag={mutations.deleteCustomTag}
          isDark={storeCtx.isDark}
        />
      )}

      {dialogs.showQuickLinksModal && (
        <AccountQuickLinksDialog
          open={dialogs.showQuickLinksModal}
          onClose={() => dialogs.setShowQuickLinksModal(false)}
          onOpenExternalUrl={mutations.openExternalUrl}
        />
      )}
    </>
  );
}

function AccountPoolDialogs({
  dialogs,
  storeCtx,
  relay,
  commands,
  mutations,
}: {
  dialogs: AccountsDialogsHostProps['dialogs'];
  storeCtx: DialogHostStoreContext;
  relay: AccountsDialogsHostProps['relay'];
  commands: AccountsDialogsHostProps['commands'];
  mutations: AccountDialogMutations;
}) {
  return (
    <>
      {dialogs.showRelayConfigModal && (
        <AccountPoolRelayConfigDialog
          open={dialogs.showRelayConfigModal}
          onClose={() => {
            dialogs.setShowRelayConfigModal(false);
          }}
          config={relay.relayConfig}
          configRevision={relay.configRevision}
          onRefreshConfig={relay.refreshRelayConfig}
          accounts={storeCtx.accounts}
          quotas={storeCtx.quotas}
          topRelayAccounts={relay.topRelayAccounts}
          previewGroup={relay.relayPreviewGroup}
          onPreviewGroupChange={relay.setRelayPreviewGroup}
          activeHostEmails={Object.values(relay.resolvedHostEmails)}
          isPrivacyMode={storeCtx.isPrivacyMode}
          onSave={relay.saveRelayConfig}
          isDark={storeCtx.isDark}
        />
      )}

      {dialogs.showQuotaRefreshModal && (
        <QuotaRefreshConfigDialog
          open={dialogs.showQuotaRefreshModal}
          onClose={() => dialogs.setShowQuotaRefreshModal(false)}
          enabled={storeCtx.quotaAutoRefreshEnabled}
          activeIntervalSeconds={storeCtx.quotaActiveIntervalSeconds}
          backgroundIntervalSeconds={storeCtx.quotaBackgroundIntervalSeconds}
          onSave={mutations.saveQuotaRefreshConfig}
          isDark={storeCtx.isDark}
        />
      )}

      {dialogs.showClaudeScreeningModal && (
        <ClaudeScreeningDialog
          accounts={storeCtx.targetScopeAccounts}
          isPrivacyMode={storeCtx.isPrivacyMode}
          initialSelectedAccountId={dialogs.claudeScreeningAccountId}
          onDismiss={() => {
            dialogs.setShowClaudeScreeningModal(false);
            dialogs.setClaudeScreeningAccountId(null);
          }}
          onApplied={() => {
            commands.onRefresh();
          }}
        />
      )}
    </>
  );
}

function AccountMaintenanceDialogs({
  dialogs,
  storeCtx,
  commands,
  mutations,
  s,
}: {
  dialogs: AccountsDialogsHostProps['dialogs'];
  storeCtx: DialogHostStoreContext;
  commands: AccountsDialogsHostProps['commands'];
  mutations: AccountDialogMutations;
  s: ReturnType<typeof useTranslation>['s'];
}) {
  const anomalyTarget = dialogs.showAnomalyModal ? dialogs.accountForAnomaly : null;
  const resetTarget = dialogs.showBankedResetModal ? dialogs.accountForBankedReset : null;
  const refreshConfirmTarget = dialogs.refreshConfirmTarget;
  const noteTarget = dialogs.noteEditorTarget;
  const noteAccount = noteTarget
    ? storeCtx.accounts.find((acc) => acc.id === noteTarget.accountId) ?? null
    : null;
  if (!anomalyTarget && !resetTarget && !refreshConfirmTarget && !noteAccount) return null;
  return (
    <>
      {anomalyTarget && (
        <AccountAnomalyDialog
          anomaly={
            resolveAccountAnomaly(
              toUiModel(anomalyTarget),
              storeCtx.quotas[anomalyTarget.id],
              s,
            ) || {
              kind: 'error',
              badgeLabel: s.accountsAnomalyBadge,
              title: s.accountsAnomalyTitle,
              summary: s.accountsAnomalyErrorSummary,
              rawError: anomalyTarget.last_error_message || s.accountsAnomalyUnknown,
              suggestion: s.accountsAnomalyGenericSuggestion,
            }
          }
          accountEmail={anomalyTarget.profile?.email || anomalyTarget.id}
          onDismiss={() => {
            dialogs.setShowAnomalyModal(false);
            dialogs.setAccountForAnomaly(null);
          }}
          onRefresh={() => dialogs.setRefreshConfirmTarget({ mode: 'single', accountId: anomalyTarget.id })}
          onReauth={() => {
            dialogs.setShowAnomalyModal(false);
            dialogs.setAccountForAnomaly(null);
            dialogs.setShowAddModal(true);
          }}
          onOpenExternalUrl={mutations.openExternalUrl}
        />
      )}
      {resetTarget && (
        <AccountBankedResetDialog
          account={resetTarget}
          snapshot={storeCtx.quotas[resetTarget.id]}
          isDark={storeCtx.isDark}
          isPrivacyMode={storeCtx.isPrivacyMode}
          onClose={() => {
            dialogs.setShowBankedResetModal(false);
            dialogs.setAccountForBankedReset(null);
          }}
        />
      )}
      {refreshConfirmTarget && (
        <QuotaRefreshConfirmDialog
          target={refreshConfirmTarget}
          accounts={storeCtx.accounts}
          quotas={storeCtx.quotas}
          isPrivacyMode={storeCtx.isPrivacyMode}
          onConfirmBatch={commands.onRefreshAllQuotas}
          onConfirmSingle={commands.onRefreshSingleAccount}
          onDismiss={() => dialogs.setRefreshConfirmTarget(null)}
        />
      )}
      {noteAccount && noteTarget && (
        <AccountNotePopover
          key={noteAccount.id}
          account={noteAccount}
          anchorRect={noteTarget.anchorRect}
          isPrivacyMode={storeCtx.isPrivacyMode}
          isDark={storeCtx.isDark}
          onSave={commands.onSaveAccountNote}
          onDelete={commands.onDeleteAccountNote}
          onDismiss={() => dialogs.setNoteEditorTarget(null)}
        />
      )}
    </>
  );
}
