import React from 'react';
import type { AccountInfo, AccountQuotaSnapshot, HostDetailedStatus } from '../../../types';
import { useTranslation } from '../../../i18n';
import {
  AccountPoolRelayConfig,
  resolveAccountAnomaly,
  resolveAccountTier,
  toUiModel,
} from '../../../domain/quota/types';
import type { SchedulingGroup } from '../../../domain/quota/modelCapabilities';
import {
  useAccountDialogMutations,
  type AccountDialogMutations,
} from '../hooks/useAccountDialogMutations';

// 弹窗群按需动态懒加载（提升账号主界面渲染效率，避免初始解析 600KB 弹窗群）
const AddAccountModal = React.lazy(() => import('./AddAccountModal').then(m => ({ default: m.AddAccountModal })));
const AccountSwitchDialog = React.lazy(() => import('./AccountSwitchDialog').then(m => ({ default: m.AccountSwitchDialog })));
const AccountWakeDialog = React.lazy(() => import('./AccountWakeDialog').then(m => ({ default: m.AccountWakeDialog })));
const AccountAnomalyDialog = React.lazy(() => import('./AccountAnomalyDialog').then(m => ({ default: m.AccountAnomalyDialog })));
const AccountTagsDialog = React.lazy(() => import('./AccountTagsDialog').then(m => ({ default: m.AccountTagsDialog })));
const ManageAccountTagsDialog = React.lazy(() => import('./ManageAccountTagsDialog').then(m => ({ default: m.ManageAccountTagsDialog })));
const AccountProxyConfigDialog = React.lazy(() => import('./AccountProxyConfigDialog').then(m => ({ default: m.AccountProxyConfigDialog })));
const AccountPoolRelayConfigDialog = React.lazy(() => import('./AccountPoolRelayConfigDialog').then(m => ({ default: m.AccountPoolRelayConfigDialog })));
const QuotaRefreshConfigDialog = React.lazy(() => import('./QuotaRefreshConfigDialog').then(m => ({ default: m.QuotaRefreshConfigDialog })));
const ClaudeScreeningDialog = React.lazy(() => import('./ClaudeScreeningDialog').then(m => ({ default: m.ClaudeScreeningDialog })));

export interface AccountsDialogsHostProps {
  // Add Account
  showAddModal: boolean;
  setShowAddModal: (show: boolean) => void;
  onRefresh: () => void;

  // Switch Host Account
  showSwitchModal: boolean;
  setShowSwitchModal: (show: boolean) => void;
  accountToSwitch: AccountInfo | null;
  setAccountToSwitch: (acc: AccountInfo | null) => void;
  switchingAccountId: string | null;
  setSwitchingAccountId: (id: string | null) => void;
  beginSwitchFeedback: (accountId: string) => number;
  finishSwitchFeedback: (accountId: string, feedbackId: number, summary: string, kind: 'SUCCESS' | 'WARNING' | 'ERROR') => void;
  refreshSwitchHosts: () => Promise<string | null>;
  refreshHostActiveEmails: () => Promise<void>;
  refreshServingState: () => Promise<void>;

  // Anomaly
  showAnomalyModal: boolean;
  setShowAnomalyModal: (show: boolean) => void;
  accountForAnomaly: AccountInfo | null;
  setAccountForAnomaly: (acc: AccountInfo | null) => void;
  handleRefreshSingleAccount: (accountId: string) => void;

  // Tags
  showTagsModal: boolean;
  setShowTagsModal: (show: boolean) => void;
  accountForTags: AccountInfo | null;
  setAccountForTags: (acc: AccountInfo | null) => void;
  allAvailableTags: string[];
  tagCounts: Record<string, number>;
  showManageTagsModal: boolean;
  setShowManageTagsModal: (show: boolean) => void;
  selectedTag: string | null;
  setSelectedTag: (tag: string | null) => void;

  // Proxy
  showProxyModal: boolean;
  setShowProxyModal: (show: boolean) => void;
  accountForProxy: AccountInfo | null;
  setAccountForProxy: (acc: AccountInfo | null) => void;

  // Wake Wizard
  showWakeModal: boolean;
  setShowWakeModal: (show: boolean) => void;
  wakeAccountId: string | null;
  setWakeAccountId: (id: string | null) => void;

  // Relay Config
  showRelayConfigModal: boolean;
  setShowRelayConfigModal: (show: boolean) => void;
  relayDialogDraft?: {
    modelDispatchEnabled?: boolean | null;
    tab?: 'accounts' | 'pool' | null;
    focusAccountId?: string | null;
  } | null;
  relayConfig: AccountPoolRelayConfig;
  configRevision: number | null;
  refreshRelayConfig: () => Promise<{ config: AccountPoolRelayConfig; revision: number }>;
  topRelayAccounts: AccountInfo[];
  relayPreviewGroup: SchedulingGroup;
  setRelayPreviewGroup: (group: SchedulingGroup) => void;
  resolvedHostEmails: Record<string, string>;
  saveRelayConfig?: (next: AccountPoolRelayConfig, expectedRevision: number, successMessage?: string) => Promise<boolean>;
  onSave?: (next: AccountPoolRelayConfig, expectedRevision: number, successMessage?: string) => Promise<boolean>;

  // Quota Refresh Config
  showQuotaRefreshModal: boolean;
  setShowQuotaRefreshModal: (show: boolean) => void;
  quotaAutoRefreshEnabled: boolean;
  quotaActiveIntervalSeconds: number;
  quotaBackgroundIntervalSeconds: number;

  // Claude Screening
  showClaudeScreeningModal: boolean;
  setShowClaudeScreeningModal: (show: boolean) => void;
  claudeScreeningAccountId: string | null;
  setClaudeScreeningAccountId: (id: string | null) => void;
  targetScopeAccounts: AccountInfo[];

  // Common UI State
  accounts: AccountInfo[];
  isPrivacyMode: boolean;
  isDark: boolean;
  quotas: Record<string, AccountQuotaSnapshot>;
  hosts: HostDetailedStatus[];
}

export const AccountsDialogsHost: React.FC<AccountsDialogsHostProps> = (props) => {
  const { showAddModal, setShowAddModal, onRefresh, showProxyModal, accountForProxy, setShowProxyModal,
    setAccountForProxy, showWakeModal, accounts, quotas, isPrivacyMode, isDark, wakeAccountId,
    setShowWakeModal, setWakeAccountId } = props;

  const dialogStringsState = useDialogStrings();
  const mutations = useAccountDialogMutations(props);

  return (
    <>
      {/* 添加账号弹窗 */}
      {showAddModal && (
        <AddAccountModal
          isOpen={showAddModal}
          onClose={() => setShowAddModal(false)}
          onSuccess={() => {
            setShowAddModal(false);
            onRefresh();
          }}
        />
      )}

      {renderSwitchDialog(props, mutations)}

      {renderAccountMaintenance(props, dialogStringsState, mutations)}

      {renderTagDialogs(props, mutations)}

      {/* 单账号代理配置弹窗 */}
      {showProxyModal && accountForProxy && (
        <AccountProxyConfigDialog
          account={accountForProxy}
          onDismiss={() => {
            setShowProxyModal(false);
            setAccountForProxy(null);
          }}
          onSave={mutations.saveProxyConfig}
        />
      )}

      {/* 三步唤醒向导弹窗 */}
      {showWakeModal && (
        <AccountWakeDialog
          accounts={accounts}
          quotas={quotas}
          isPrivacyMode={isPrivacyMode}
          isDark={isDark}
          initialSelectedAccountId={wakeAccountId}
          onDismiss={() => {
            setShowWakeModal(false);
            setWakeAccountId(null);
            onRefresh();
          }}
        />
      )}

      {renderPoolDialogs(props, mutations)}
    </>
  );
};

function useDialogStrings(

) {
  const { t, s } = useTranslation();
  return { t, s };
}

function renderSwitchDialog(
  { showSwitchModal, accountToSwitch, quotas, hosts, refreshSwitchHosts, isPrivacyMode, isDark,
    setShowSwitchModal, setAccountToSwitch }: AccountsDialogsHostProps,
  mutations: AccountDialogMutations,
) {
  return (
    <>
      {/* 账号切换前确认需要重启的宿主 */}
      {showSwitchModal && accountToSwitch && (
        <AccountSwitchDialog
          targetAccount={accountToSwitch}
          snapshot={quotas[accountToSwitch.id]}
          tier={resolveAccountTier(quotas[accountToSwitch.id])}
          hosts={hosts}
          onRefreshHosts={refreshSwitchHosts}
          isPrivacyMode={isPrivacyMode}
          isSwitching={false}
          isDark={isDark}
          onConfirm={mutations.confirmAccountSwitch}
          onDismiss={() => {
            setShowSwitchModal(false);
            setAccountToSwitch(null);
          }}
        />
      )}
    </>
  );
}

function renderTagDialogs(
  { showTagsModal, accountForTags, allAvailableTags, setShowTagsModal, setAccountForTags,
    showManageTagsModal, setShowManageTagsModal, tagCounts, isDark }: AccountsDialogsHostProps,
  mutations: AccountDialogMutations,
) {
  return (
    <>
      {/* 单账号标签编辑弹窗 */}
      {showTagsModal && accountForTags && (
        <AccountTagsDialog
          account={accountForTags}
          allAvailableTags={allAvailableTags}
          onDismiss={() => {
            setShowTagsModal(false);
            setAccountForTags(null);
          }}
          onSave={mutations.saveAccountTags}
        />
      )}

      {/* 全局标签管理弹窗 (1:1 对齐 CMP ManageAccountTagsDialog) */}
      {showManageTagsModal && (
        <ManageAccountTagsDialog
          open={showManageTagsModal}
          onClose={() => setShowManageTagsModal(false)}
          tags={allAvailableTags}
          tagCounts={tagCounts}
          onCreateTag={mutations.createCustomTag}
          onRenameTag={mutations.renameCustomTag}
          onDeleteTag={mutations.deleteCustomTag}
          isDark={isDark}
        />
      )}
    </>
  );
}

function renderPoolDialogs(
  { showRelayConfigModal, setShowRelayConfigModal, relayConfig, configRevision, refreshRelayConfig,
    accounts, quotas, topRelayAccounts, relayPreviewGroup, setRelayPreviewGroup, resolvedHostEmails,
    isPrivacyMode, onSave, saveRelayConfig, isDark, relayDialogDraft, showQuotaRefreshModal,
    setShowQuotaRefreshModal, quotaAutoRefreshEnabled, quotaActiveIntervalSeconds,
    quotaBackgroundIntervalSeconds, showClaudeScreeningModal, targetScopeAccounts,
    claudeScreeningAccountId, setShowClaudeScreeningModal, setClaudeScreeningAccountId, onRefresh }: AccountsDialogsHostProps,
  mutations: AccountDialogMutations,
) {
  return (
    <>
      {/* 自动换号与接力配置弹窗 */}
      {showRelayConfigModal && (
        <AccountPoolRelayConfigDialog
          open={showRelayConfigModal}
          onClose={() => setShowRelayConfigModal(false)}
          config={relayConfig}
          configRevision={configRevision}
          onRefreshConfig={refreshRelayConfig}
          accounts={accounts}
          quotas={quotas}
          topRelayAccounts={topRelayAccounts}
          previewGroup={relayPreviewGroup}
          onPreviewGroupChange={setRelayPreviewGroup}
          activeHostEmails={Object.values(resolvedHostEmails)}
          isPrivacyMode={isPrivacyMode}
          onSave={onSave || saveRelayConfig!}
          isDark={isDark}
          initialModelDispatchEnabled={relayDialogDraft?.modelDispatchEnabled ?? null}
          initialDispatchTab={relayDialogDraft?.tab ?? null}
          focusAccountId={relayDialogDraft?.focusAccountId ?? null}
        />
      )}

      {/* 配额自动刷新周期弹窗 (真实持久化至 config.v2.json) */}
      {showQuotaRefreshModal && (
        <QuotaRefreshConfigDialog
          open={showQuotaRefreshModal}
          onClose={() => setShowQuotaRefreshModal(false)}
          enabled={quotaAutoRefreshEnabled}
          activeIntervalSeconds={quotaActiveIntervalSeconds}
          backgroundIntervalSeconds={quotaBackgroundIntervalSeconds}
          onSave={mutations.saveQuotaRefreshConfig}
          isDark={isDark}
        />
      )}

      {/* Claude 权限批量筛查弹窗 */}
      {showClaudeScreeningModal && (
        <ClaudeScreeningDialog
          accounts={targetScopeAccounts}
          isPrivacyMode={isPrivacyMode}
          initialSelectedAccountId={claudeScreeningAccountId}
          onDismiss={() => {
            setShowClaudeScreeningModal(false);
            setClaudeScreeningAccountId(null);
          }}
          onApplied={() => {
            onRefresh();
          }}
        />
      )}
    </>
  );
}

function renderAccountMaintenance(
  { showAnomalyModal, accountForAnomaly, quotas, setShowAnomalyModal, setAccountForAnomaly,
    setShowAddModal, handleRefreshSingleAccount }: AccountsDialogsHostProps,
  { s }: ReturnType<typeof useDialogStrings>,
  mutations: AccountDialogMutations,
) {
  return (
    <>
      {/* 异常诊断弹窗 */}
      {showAnomalyModal && accountForAnomaly && (
        <AccountAnomalyDialog
          anomaly={
            resolveAccountAnomaly(
              toUiModel(accountForAnomaly),
              quotas[accountForAnomaly.id],
              s
            ) || {
              kind: 'error',
              badgeLabel: s.accountsAnomalyBadge || '异常',
              title: s.accountsAnomalyTitle || '账号异常',
              summary: s.accountsAnomalyErrorSummary || s.accountsAnomalyUnknown || '未知异常',
              rawError: accountForAnomaly.last_error_message || s.accountsAnomalyUnknown || '未知异常',
              suggestion: s.accountsAnomalyGenericSuggestion || '可以试试重新登录账号，或点击「刷新账号」重新同步。',
            }
          }
          accountEmail={accountForAnomaly.profile?.email || accountForAnomaly.id}
          onDismiss={() => {
            setShowAnomalyModal(false);
            setAccountForAnomaly(null);
          }}
          onRefresh={() => {
            if (accountForAnomaly) handleRefreshSingleAccount(accountForAnomaly.id);
          }}
          onReauth={() => {
            setShowAnomalyModal(false);
            setAccountForAnomaly(null);
            setShowAddModal(true);
          }}
          onOpenExternalUrl={mutations.openExternalUrl}
        />
      )}
    </>
  );
}
