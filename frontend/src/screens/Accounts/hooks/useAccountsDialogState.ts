import { useEffect, useState } from 'react';
import type { AccountInfo } from '../../../types';
import type { QuotaRefreshConfirmTarget } from '../dialogs/QuotaRefreshConfirmDialog';
import type { AccountNoteEditorTarget } from '../dialogs/AccountNotePopover';

export function useAccountsDialogState(params: {
  isDebugMode: boolean;
}) {
  const { isDebugMode } = params;

  const [debugAccount, setDebugAccount] = useState<{ id: string; email: string } | null>(null);
  const [showAddModal, setShowAddModal] = useState(false);
  const [reauth, setReauth] = useState<{ accountId: string; openBrowser: boolean } | null>(null);
  const [exportMode, setExportMode] = useState<'copy' | 'file' | null>(null);
  const [showWakeModal, setShowWakeModal] = useState(false);
  const [wakeAccountId, setWakeAccountId] = useState<string | null>(null);
  const [showSwitchModal, setShowSwitchModal] = useState(false);
  const [accountToSwitch, setAccountToSwitch] = useState<AccountInfo | null>(null);
  const [showAnomalyModal, setShowAnomalyModal] = useState(false);
  const [accountForAnomaly, setAccountForAnomaly] = useState<AccountInfo | null>(null);
  const [showTagsModal, setShowTagsModal] = useState(false);
  const [accountForTags, setAccountForTags] = useState<AccountInfo | null>(null);
  const [showManageTagsModal, setShowManageTagsModal] = useState(false);
  const [showQuickLinksModal, setShowQuickLinksModal] = useState(false);
  const [accountForQuickLinks, setAccountForQuickLinks] = useState<AccountInfo | null>(null);
  const [showBrowserProfilesModal, setShowBrowserProfilesModal] = useState(false);
  const [showAccountBrowserModal, setShowAccountBrowserModal] = useState(false);
  const [accountForBrowser, setAccountForBrowser] = useState<AccountInfo | null>(null);
  const [showProxyModal, setShowProxyModal] = useState(false);
  const [accountForProxy, setAccountForProxy] = useState<AccountInfo | null>(null);
  const [showQuotaRefreshModal, setShowQuotaRefreshModal] = useState(false);
  const [showRelayConfigModal, setShowRelayConfigModal] = useState(false);
  const [showClaudeScreeningModal, setShowClaudeScreeningModal] = useState(false);
  const [claudeScreeningAccountId, setClaudeScreeningAccountId] = useState<string | null>(null);
  const [showBankedResetModal, setShowBankedResetModal] = useState(false);
  const [accountForBankedReset, setAccountForBankedReset] = useState<AccountInfo | null>(null);
  const [refreshConfirmTarget, setRefreshConfirmTarget] = useState<QuotaRefreshConfirmTarget | null>(null);
  const [noteEditorTarget, setNoteEditorTarget] = useState<AccountNoteEditorTarget | null>(null);

  useEffect(() => {
    if (!isDebugMode) setDebugAccount(null);
  }, [isDebugMode]);

  return {
    debugAccount,
    setDebugAccount,
    showAddModal,
    setShowAddModal,
    reauthAccountId: reauth?.accountId ?? null,
    autoOpenReauthBrowser: reauth?.openBrowser ?? false,
    setReauthAccountId: (accountId: string | null, openBrowser = false) => {
      setReauth(accountId ? { accountId, openBrowser } : null);
    },
    exportMode,
    setExportMode,
    showWakeModal,
    setShowWakeModal,
    wakeAccountId,
    setWakeAccountId,
    showSwitchModal,
    setShowSwitchModal,
    accountToSwitch,
    setAccountToSwitch,
    showAnomalyModal,
    setShowAnomalyModal,
    accountForAnomaly,
    setAccountForAnomaly,
    showTagsModal,
    setShowTagsModal,
    accountForTags,
    setAccountForTags,
    showManageTagsModal,
    setShowManageTagsModal,
    showQuickLinksModal,
    setShowQuickLinksModal,
    accountForQuickLinks,
    setAccountForQuickLinks,
    showBrowserProfilesModal,
    setShowBrowserProfilesModal,
    showAccountBrowserModal,
    setShowAccountBrowserModal,
    accountForBrowser,
    setAccountForBrowser,
    showProxyModal,
    setShowProxyModal,
    accountForProxy,
    setAccountForProxy,
    showQuotaRefreshModal,
    setShowQuotaRefreshModal,
    showRelayConfigModal,
    setShowRelayConfigModal,
    showClaudeScreeningModal,
    setShowClaudeScreeningModal,
    claudeScreeningAccountId,
    setClaudeScreeningAccountId,
    showBankedResetModal,
    setShowBankedResetModal,
    accountForBankedReset,
    setAccountForBankedReset,
    refreshConfirmTarget,
    setRefreshConfirmTarget,
    noteEditorTarget,
    setNoteEditorTarget,
  };
}
