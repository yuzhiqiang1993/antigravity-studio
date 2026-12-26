import React from 'react';
import type { AccountInfo } from '../../../types';
import { displayMaskedEmail } from '../../../utils/privacy';
import {
  resolveAccountAnomaly,
  toUiModel,
} from '../../../domain/quota/types';
import { useAccountStore } from '../../../stores/useAccountStore';
import { useBrowserProfileStore } from '../../../stores/useBrowserProfileStore';
import type { useScreenRelay, useAccountsView, useAccountList } from '../hooks/useAccountsScreenModel';
import type { useAccountsDialogState } from '../hooks/useAccountsDialogState';
import {
  useAccountDialogMutations,
  type AccountDialogMutations,
} from '../hooks/useAccountDialogMutations';
import type { useAccountSwitchAction } from '../hooks/useAccountSwitchAction';

// 弹窗群按需动态懒加载（提升账号主界面渲染效率，避免初始解析 600KB 弹窗群）
const AddAccountModal = React.lazy(() => import('./AddAccountModal').then(m => ({ default: m.AddAccountModal })));
const AccountSwitchDialog = React.lazy(() => import('./AccountSwitchDialog').then(m => ({ default: m.AccountSwitchDialog })));
const AccountWakeDialog = React.lazy(() => import('./AccountWakeDialog').then(m => ({ default: m.AccountWakeDialog })));
const AccountAnomalyDialog = React.lazy(() => import('./AccountAnomalyDialog').then(m => ({ default: m.AccountAnomalyDialog })));
const AccountTagsDialog = React.lazy(() => import('./AccountTagsDialog').then(m => ({ default: m.AccountTagsDialog })));
const ManageAccountTagsDialog = React.lazy(() => import('./ManageAccountTagsDialog').then(m => ({ default: m.ManageAccountTagsDialog })));
const AccountQuickLinksDialog = React.lazy(() => import('./AccountQuickLinksDialog').then(m => ({ default: m.AccountQuickLinksDialog })));
const BrowserProfilesDialog = React.lazy(() => import('../../../components/browser/BrowserProfilesDialog').then(m => ({ default: m.BrowserProfilesDialog })));
const AccountBrowserBindingDialog = React.lazy(() => import('../../../components/browser/AccountBrowserBindingDialog').then(m => ({ default: m.AccountBrowserBindingDialog })));
const AccountProxyConfigDialog = React.lazy(() => import('./AccountProxyConfigDialog').then(m => ({ default: m.AccountProxyConfigDialog })));
const AccountPoolRelayConfigDialog = React.lazy(() => import('./AccountPoolRelayConfigDialog').then(m => ({ default: m.AccountPoolRelayConfigDialog })));
const QuotaRefreshConfigDialog = React.lazy(() => import('./QuotaRefreshConfigDialog').then(m => ({ default: m.QuotaRefreshConfigDialog })));
const QuotaRefreshConfirmDialog = React.lazy(() => import('./QuotaRefreshConfirmDialog').then(m => ({ default: m.QuotaRefreshConfirmDialog })));
const ClaudeScreeningDialog = React.lazy(() => import('./ClaudeScreeningDialog').then(m => ({ default: m.ClaudeScreeningDialog })));
const AccountBankedResetDialog = React.lazy(() => import('./AccountBankedResetDialog').then(m => ({ default: m.AccountBankedResetDialog })));
const AccountNotePopover = React.lazy(() => import('./AccountNotePopover').then(m => ({ default: m.AccountNotePopover })));

interface AccountsDialogsHostProps {
  view: ReturnType<typeof useAccountsView>;
  list: Pick<ReturnType<typeof useAccountList>, 'allAvailableTags' | 'tagCounts' | 'targetScopeAccounts'>;
  dialogs: ReturnType<typeof useAccountsDialogState> & ReturnType<typeof useAccountSwitchAction>;
  relay: ReturnType<typeof useScreenRelay>;
  commands: {
    onRefresh: () => void;
    onRefreshAllQuotas: (checkAvailability?: boolean) => void;
    onRefreshSingleAccount: (accountId: string, checkAvailability?: boolean) => void;
    onSaveAccountNote: (account: AccountInfo, note: string) => Promise<void>;
    onDeleteAccountNote: (account: AccountInfo) => Promise<void>;
  };
}

type DialogHostStoreContext = Pick<AccountsDialogsHostProps['view'],
  'accounts' | 'quotas' | 'isPrivacyMode' | 'isDark' | 'quotaAutoRefreshEnabled' |
  'quotaBackgroundAutoRefreshEnabled' | 'quotaActiveIntervalSeconds' | 'quotaBackgroundIntervalSeconds'
> & AccountsDialogsHostProps['list'];

export const AccountsDialogsHost: React.FC<AccountsDialogsHostProps> = ({
  view,
  list,
  dialogs,
  relay,
  commands,
}) => {
  const { s, isPrivacyMode, selectedTag, setSelectedTag } = view;
  const mutations = useAccountDialogMutations({
    onRefresh: commands.onRefresh,
    accountToSwitch: dialogs.accountToSwitch,
    setAccountToSwitch: dialogs.setAccountToSwitch,
    setShowSwitchModal: dialogs.setShowSwitchModal,
    switchingAccountId: dialogs.switchingAccountId,
    setSwitchingAccountId: dialogs.setSwitchingAccountId,
    beginSwitchFeedback: dialogs.beginSwitchFeedback,
    finishSwitchFeedback: dialogs.finishSwitchFeedback,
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
    accounts: view.accounts,
    quotas: view.quotas,
    isPrivacyMode,
    isDark: view.isDark,
    quotaAutoRefreshEnabled: view.quotaAutoRefreshEnabled,
    quotaBackgroundAutoRefreshEnabled: view.quotaBackgroundAutoRefreshEnabled,
    quotaActiveIntervalSeconds: view.quotaActiveIntervalSeconds,
    quotaBackgroundIntervalSeconds: view.quotaBackgroundIntervalSeconds,
    allAvailableTags: list.allAvailableTags,
    tagCounts: list.tagCounts,
    targetScopeAccounts: list.targetScopeAccounts,
  };

  return (
    <>
      <AccountCoreDialogs dialogs={dialogs} storeCtx={storeCtx} commands={commands} mutations={mutations} />
      <AccountMaintenanceDialogs dialogs={dialogs} storeCtx={storeCtx} commands={commands} s={s} />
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
  const reauthEmail = dialogs.reauthAccountId
    ? storeCtx.accounts.find((account) => account.id === dialogs.reauthAccountId)?.profile?.email
    : undefined;
  return (
    <>
      {(dialogs.showAddModal || dialogs.reauthAccountId) && (
        <AddAccountModal
          key={dialogs.reauthAccountId}
          isOpen
          reauthAccountId={dialogs.reauthAccountId ?? undefined}
          reauthAccountLabel={displayMaskedEmail(reauthEmail, storeCtx.isPrivacyMode)}
          autoOpenBrowser={dialogs.autoOpenReauthBrowser}
          onClose={() => {
            dialogs.setReauthAccountId(null);
            dialogs.setShowAddModal(false);
          }}
          onSuccess={() => {
            dialogs.setReauthAccountId(null);
            dialogs.setShowAddModal(false);
            commands.onRefresh();
          }}
        />
      )}

      {dialogs.showSwitchModal && dialogs.accountToSwitch && (
        <AccountSwitchDialog
          targetAccount={dialogs.accountToSwitch}
          snapshot={storeCtx.quotas[dialogs.accountToSwitch.id]}
          hosts={dialogs.hosts}
          onRefreshHosts={dialogs.refreshSwitchHosts}
          isPrivacyMode={storeCtx.isPrivacyMode}
          isSwitching={dialogs.switchingAccountId !== null}
          isDark={storeCtx.isDark}
          onConfirm={mutations.confirmAccountSwitch}
          onReauth={() => dialogs.setReauthAccountId(dialogs.accountToSwitch?.id ?? null)}
          onSynced={commands.onRefresh}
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
          onClose={() => dialogs.setShowManageTagsModal(false)}
          tags={storeCtx.allAvailableTags}
          tagCounts={storeCtx.tagCounts}
          onCreateTag={mutations.createCustomTag}
          onRenameTag={mutations.renameCustomTag}
          onDeleteTag={mutations.deleteCustomTag}
        />
      )}

      {dialogs.showQuickLinksModal && (
        <AccountQuickLinksDialog
          account={dialogs.accountForQuickLinks}
          onClose={() => {
            dialogs.setShowQuickLinksModal(false);
            dialogs.setAccountForQuickLinks(null);
          }}
        />
      )}

      {dialogs.showBrowserProfilesModal && (
        <BrowserProfilesDialog
          onClose={() => dialogs.setShowBrowserProfilesModal(false)}
        />
      )}

      {dialogs.showAccountBrowserModal && dialogs.accountForBrowser && (
        <AccountBrowserBindingDialog
          account={dialogs.accountForBrowser}
          onDismiss={() => {
            dialogs.setShowAccountBrowserModal(false);
            dialogs.setAccountForBrowser(null);
          }}
          onManageProfiles={() => dialogs.setShowBrowserProfilesModal(true)}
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
          onClose={() => dialogs.setShowRelayConfigModal(false)}
          config={relay.relayConfig}
          configRevision={relay.configRevision}
          onRefreshConfig={relay.refreshRelayConfig}
          accounts={storeCtx.accounts}
          quotas={storeCtx.quotas}
          topRelayAccounts={relay.topRelayAccounts}
          previewGroup={relay.relayPreviewGroup}
          onPreviewGroupChange={relay.setRelayPreviewGroup}
          relayHostAccountIDs={relay.relayHostAccountIDs}
          isPrivacyMode={storeCtx.isPrivacyMode}
          onSave={relay.saveRelayConfig}
          isDark={storeCtx.isDark}
        />
      )}

      {dialogs.showQuotaRefreshModal && (
        <QuotaRefreshConfigDialog
          onClose={() => dialogs.setShowQuotaRefreshModal(false)}
          enabled={storeCtx.quotaAutoRefreshEnabled}
          backgroundEnabled={storeCtx.quotaBackgroundAutoRefreshEnabled}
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
  s,
}: {
  dialogs: AccountsDialogsHostProps['dialogs'];
  storeCtx: DialogHostStoreContext;
  commands: AccountsDialogsHostProps['commands'];
  s: AccountsDialogsHostProps['view']['s'];
}) {
  const anomalyTarget = dialogs.showAnomalyModal
    ? storeCtx.accounts.find((acc) => acc.id === dialogs.accountForAnomaly?.id)
    : undefined;
  const anomaly = anomalyTarget ? resolveAccountAnomaly(toUiModel(anomalyTarget), storeCtx.quotas[anomalyTarget.id], s) : null;
  const { showAnomalyModal, setShowAnomalyModal, setAccountForAnomaly } = dialogs;
  React.useEffect(() => {
    if (showAnomalyModal && !anomaly) {
      setShowAnomalyModal(false);
      setAccountForAnomaly(null);
    }
  }, [showAnomalyModal, anomaly, setShowAnomalyModal, setAccountForAnomaly]);
  const resetTarget = dialogs.showBankedResetModal ? dialogs.accountForBankedReset : null;
  const refreshConfirmTarget = dialogs.refreshConfirmTarget;
  const noteTarget = dialogs.noteEditorTarget;
  const noteAccount = noteTarget
    ? storeCtx.accounts.find((acc) => acc.id === noteTarget.accountId) ?? null
    : null;
  const checkAccountAvailability = useAccountStore((st) => st.checkAccountAvailability);
  if (!anomalyTarget && !resetTarget && !refreshConfirmTarget && !noteAccount) return null;
  return (
    <>
      {anomalyTarget && anomaly && (
        <AccountAnomalyDialog
          accountId={anomalyTarget.id}
          anomaly={anomaly}
          accountEmail={anomalyTarget.profile?.email || anomalyTarget.id}
          onDismiss={() => {
            dialogs.setShowAnomalyModal(false);
            dialogs.setAccountForAnomaly(null);
          }}
          onRefresh={() => dialogs.setRefreshConfirmTarget({ mode: 'single', accountId: anomalyTarget.id })}
          onCheckAvailability={checkAccountAvailability}
          onReauth={() => {
            const targetId = anomalyTarget.id;
            dialogs.setShowAnomalyModal(false);
            dialogs.setAccountForAnomaly(null);
            dialogs.setReauthAccountId(targetId);
          }}
          onConfigureBrowser={() => {
            dialogs.setAccountForBrowser(anomalyTarget);
            dialogs.setShowAccountBrowserModal(true);
          }}
          onOpenExternalUrl={(url) => useBrowserProfileStore.getState().openExternalUrl(url, {
            accountId: anomalyTarget.id,
            silentSuccess: true,
          })}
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
