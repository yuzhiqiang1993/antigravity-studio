import { useCallback, useEffect, useState } from 'react';
import type { AccountInfo } from '../../../types';

export interface RelayDialogDraftInit {
  modelDispatchEnabled?: boolean | null;
  tab?: 'accounts' | 'pool' | null;
  focusAccountId?: string | null;
}

export interface OpenRelayConfigRequest {
  nonce: number;
  modelDispatchEnabled?: boolean;
  tab?: 'accounts' | 'pool';
  focusAccountId?: string | null;
}

export function useAccountsDialogState(params: {
  isDebugMode: boolean;
  openRelayConfigRequest?: OpenRelayConfigRequest | null;
  onConsumeOpenRelayConfigRequest?: () => void;
}) {
  const { isDebugMode, openRelayConfigRequest, onConsumeOpenRelayConfigRequest } = params;

  const [debugAccount, setDebugAccount] = useState<{ id: string; email: string } | null>(null);
  const [showAddModal, setShowAddModal] = useState(false);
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
  const [showProxyModal, setShowProxyModal] = useState(false);
  const [accountForProxy, setAccountForProxy] = useState<AccountInfo | null>(null);
  const [showQuotaRefreshModal, setShowQuotaRefreshModal] = useState(false);
  const [showRelayConfigModal, setShowRelayConfigModal] = useState(false);
  const [relayDialogDraft, setRelayDialogDraft] = useState<RelayDialogDraftInit | null>(null);
  const [showClaudeScreeningModal, setShowClaudeScreeningModal] = useState(false);
  const [claudeScreeningAccountId, setClaudeScreeningAccountId] = useState<string | null>(null);

  useEffect(() => {
    if (!isDebugMode) setDebugAccount(null);
  }, [isDebugMode]);

  useEffect(() => {
    if (!openRelayConfigRequest) return;
    setRelayDialogDraft({
      modelDispatchEnabled: openRelayConfigRequest.modelDispatchEnabled ?? null,
      tab: openRelayConfigRequest.tab ?? null,
      focusAccountId: openRelayConfigRequest.focusAccountId ?? null,
    });
    setShowRelayConfigModal(true);
    onConsumeOpenRelayConfigRequest?.();
  }, [openRelayConfigRequest, onConsumeOpenRelayConfigRequest]);

  const openModelDispatchDialog = useCallback((focusAccountId: string | null = null) => {
    setRelayDialogDraft({
      modelDispatchEnabled: true,
      tab: 'accounts',
      focusAccountId,
    });
    setShowRelayConfigModal(true);
  }, []);

  return {
    debugAccount,
    setDebugAccount,
    showAddModal,
    setShowAddModal,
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
    showProxyModal,
    setShowProxyModal,
    accountForProxy,
    setAccountForProxy,
    showQuotaRefreshModal,
    setShowQuotaRefreshModal,
    showRelayConfigModal,
    setShowRelayConfigModal,
    relayDialogDraft,
    setRelayDialogDraft,
    showClaudeScreeningModal,
    setShowClaudeScreeningModal,
    claudeScreeningAccountId,
    setClaudeScreeningAccountId,
    openModelDispatchDialog,
  };
}
