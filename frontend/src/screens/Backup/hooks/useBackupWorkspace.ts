import { useCallback, useEffect, useState } from 'react';
import { StudioApi } from '../../../ipc/bindings';
import { useAccountStore } from '../../../stores/useAccountStore';
import { useBrowserProfileStore } from '../../../stores/useBrowserProfileStore';
import { useConfigStore } from '../../../stores/useConfigStore';
import { notify } from '../../../stores/useNotificationStore';
import { useTranslation } from '../../../i18n';
import { readErrorMessage } from '../../../utils/errorMessage';
import type { SyncPreviewResult, SyncScopeConfig, SyncTargetStatus } from '../../../types/ipc';
import { DEFAULT_SCOPE, type SyncBackendKind } from '../lib/syncPresets';

export type BackupDetailTab = 'accounts' | 'byok';

async function refreshAppStoresAfterSync() {
  const browser = useBrowserProfileStore.getState();
  if (browser.loading) await browser.refresh();
  useBrowserProfileStore.setState({ snapshot: null, loaded: false });
  await Promise.allSettled([
    useAccountStore.getState().fetchAccounts(),
    useAccountStore.getState().fetchCustomTags(),
    useAccountStore.getState().fetchSuppressedHostSyncEmails(),
    useAccountStore.getState().fetchQuotas(),
    useConfigStore.getState().fetchConfig(),
  ]);
}

function useBackupDialogs() {
  const [showConfigDialog, setShowConfigDialog] = useState(false);
  const [configInitialBackend, setConfigInitialBackend] = useState<SyncBackendKind | undefined>(undefined);
  const [showSyncConfirm, setShowSyncConfirm] = useState(false);
  const [showExportDialog, setShowExportDialog] = useState(false);
  const [showImportDialog, setShowImportDialog] = useState(false);

  const openConfigDialog = useCallback((backend?: SyncBackendKind) => {
    setConfigInitialBackend(backend);
    setShowConfigDialog(true);
  }, []);

  const closeConfigDialog = useCallback(() => {
    setShowConfigDialog(false);
    setConfigInitialBackend(undefined);
  }, []);

  return {
    showConfigDialog,
    configInitialBackend,
    openConfigDialog,
    closeConfigDialog,
    showSyncConfirm,
    setShowSyncConfirm,
    showExportDialog,
    setShowExportDialog,
    showImportDialog,
    setShowImportDialog,
  };
}

function useSyncStatus() {
  const { t } = useTranslation();
  const [status, setStatus] = useState<SyncTargetStatus | null>(null);
  const [scope, setScope] = useState<SyncScopeConfig>(DEFAULT_SCOPE);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const refreshStatus = useCallback(async () => {
    try {
      const next = await StudioApi.getSyncStatus();
      setStatus(next);
      setScope(next.config?.scope ?? DEFAULT_SCOPE);
      setErrorMsg(null);
    } catch (err: unknown) {
      setErrorMsg(t('backupLoadFailed', { error: readErrorMessage(err) || t('commonError') }));
    }
  }, [t]);

  useEffect(() => {
    void refreshStatus();
    const accountState = useAccountStore.getState();
    if (accountState.accounts.length > 0 && Object.keys(accountState.quotas).length === 0) {
      void accountState.fetchQuotas();
    }
  }, [refreshStatus]);

  return { status, setStatus, scope, setScope, errorMsg, setErrorMsg, refreshStatus };
}

export function useBackupWorkspace() {
  const { t } = useTranslation();
  const { status, setStatus, scope, setScope, errorMsg, setErrorMsg, refreshStatus } = useSyncStatus();
  const [preview, setPreview] = useState<SyncPreviewResult | null>(null);
  const [activeTab, setActiveTab] = useState<BackupDetailTab>('accounts');
  const [isChecking, setIsChecking] = useState(false);
  const [isSyncing, setIsSyncing] = useState(false);
  const dialogs = useBackupDialogs();
  const { openConfigDialog, closeConfigDialog, setShowSyncConfirm } = dialogs;

  const updateScope = useCallback(async (patch: Partial<SyncScopeConfig>) => {
    const nextScope: SyncScopeConfig = { ...scope, ...patch };
    setScope(nextScope);
    setPreview(null);
    try {
      setStatus(await StudioApi.saveSyncScope(nextScope));
    } catch {
      // 范围偏好保存失败不阻断本地界面操作
    }
  }, [scope, setScope, setStatus]);

  const runPreview = useCallback(async (openConfirmAfter: boolean) => {
    if (!status?.configured) {
      openConfigDialog();
      return;
    }
    if (!scope.accounts && !scope.byok) {
      notify.warning(t('backupNoScopeSelectedError'));
      return;
    }
    setIsChecking(true);
    setErrorMsg(null);
    try {
      const res = await StudioApi.previewSyncPlan(scope);
      setPreview(res);
      if (openConfirmAfter) setShowSyncConfirm(true);
    } catch (err: unknown) {
      const msg = t('backupPreviewFailed', { error: readErrorMessage(err) || t('commonError') });
      setErrorMsg(msg);
      notify.error(msg);
    } finally {
      setIsChecking(false);
    }
  }, [openConfigDialog, scope, setErrorMsg, setShowSyncConfirm, status?.configured, t]);

  const executeSync = useCallback(async (byokConflictResolution?: string, browserConflictResolution?: string) => {
    setIsSyncing(true);
    setErrorMsg(null);
    try {
      const res = await StudioApi.executeSync({
        scope,
        byok_conflict_resolution: byokConflictResolution || undefined,
        browser_conflict_resolution: browserConflictResolution || undefined,
      });
      setStatus(res.status);
      setPreview(null);
      setShowSyncConfirm(false);
      await refreshAppStoresAfterSync();
      notify.success(t('backupSyncSuccessNotice', { summary: res.status.last_sync_summary || t('backupActionUpToDate') }));
    } catch (err: unknown) {
      const msg = t('backupSyncFailed', { error: readErrorMessage(err) || t('commonError') });
      // 部分数据可能已写入，清除旧预览并重新读取本机的实际状态。
      setPreview(null);
      setShowSyncConfirm(false);
      await Promise.allSettled([refreshStatus(), refreshAppStoresAfterSync()]);
      setErrorMsg(msg);
      notify.error(msg);
    } finally {
      setIsSyncing(false);
    }
  }, [refreshStatus, scope, setErrorMsg, setShowSyncConfirm, setStatus, t]);

  const handleConfigSaved = useCallback((nextStatus: SyncTargetStatus) => {
    setStatus(nextStatus);
    setScope(nextStatus.config.scope ?? DEFAULT_SCOPE);
    setPreview(null);
    closeConfigDialog();
    notify.success(t('backupConfigSavedNotice'));
  }, [closeConfigDialog, setScope, setStatus, t]);

  const handleImported = useCallback(async () => {
    setPreview(null);
    await Promise.allSettled([refreshStatus(), refreshAppStoresAfterSync()]);
  }, [refreshStatus]);

  return {
    status, scope, preview, activeTab, setActiveTab,
    isChecking, isSyncing, errorMsg,
    ...dialogs,
    updateScope, runPreview, executeSync, handleConfigSaved, handleImported,
  };
}
