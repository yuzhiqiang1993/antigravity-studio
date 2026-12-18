import { useCallback, useEffect, useState } from 'react';
import { StudioApi } from '../../../ipc/bindings';
import { useAccountStore } from '../../../stores/useAccountStore';
import { useConfigStore } from '../../../stores/useConfigStore';
import { notify } from '../../../stores/useNotificationStore';
import { useTranslation } from '../../../i18n';
import { readErrorMessage } from '../../../utils/errorMessage';
import type { SyncPreviewResult, SyncScopeConfig, SyncTargetStatus } from '../../../types/ipc';

export type BackupDetailTab = 'accounts' | 'byok';

const DEFAULT_SCOPE: SyncScopeConfig = {
  accounts: true,
  byok: true,
  include_account_proxy: false,
};

async function refreshAppStoresAfterSync() {
  await Promise.allSettled([
    useAccountStore.getState().fetchAccounts(),
    useAccountStore.getState().fetchCustomTags(),
    useAccountStore.getState().fetchSuppressedHostSyncEmails(),
    useConfigStore.getState().fetchConfig(),
  ]);
}

function useBackupDialogs() {
  const [showConfigDialog, setShowConfigDialog] = useState(false);
  const [showSyncConfirm, setShowSyncConfirm] = useState(false);
  const [showExportDialog, setShowExportDialog] = useState(false);
  const [showImportDialog, setShowImportDialog] = useState(false);
  return {
    showConfigDialog, setShowConfigDialog,
    showSyncConfirm, setShowSyncConfirm,
    showExportDialog, setShowExportDialog,
    showImportDialog, setShowImportDialog,
  };
}

export function useBackupWorkspace() {
  const { t } = useTranslation();
  const [status, setStatus] = useState<SyncTargetStatus | null>(null);
  const [scope, setScope] = useState<SyncScopeConfig>(DEFAULT_SCOPE);
  const [preview, setPreview] = useState<SyncPreviewResult | null>(null);
  const [activeTab, setActiveTab] = useState<BackupDetailTab>('accounts');
  const [isLoading, setIsLoading] = useState(true);
  const [isChecking, setIsChecking] = useState(false);
  const [isSyncing, setIsSyncing] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const dialogs = useBackupDialogs();

  const refreshStatus = useCallback(async () => {
    setIsLoading(true);
    try {
      const next = await StudioApi.getSyncStatus();
      setStatus(next);
      setScope(next.config?.scope ?? DEFAULT_SCOPE);
      setErrorMsg(null);
    } catch (err: unknown) {
      setErrorMsg(t('backupLoadFailed', { error: readErrorMessage(err) || t('commonError') }));
    } finally {
      setIsLoading(false);
    }
  }, [t]);

  useEffect(() => {
    void refreshStatus();
  }, [refreshStatus]);

  const updateScope = useCallback(async (patch: Partial<SyncScopeConfig>) => {
    const nextScope: SyncScopeConfig = { ...scope, ...patch };
    setScope(nextScope);
    setPreview(null);
    try {
      setStatus(await StudioApi.saveSyncScope(nextScope));
    } catch {
      // 范围偏好保存失败不阻断本地界面操作
    }
  }, [scope]);

  const runPreview = useCallback(async (openConfirmAfter: boolean) => {
    if (!status?.configured) {
      dialogs.setShowConfigDialog(true);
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
      if (openConfirmAfter) dialogs.setShowSyncConfirm(true);
    } catch (err: unknown) {
      const msg = t('backupPreviewFailed', { error: readErrorMessage(err) || t('commonError') });
      setErrorMsg(msg);
      notify.error(msg);
    } finally {
      setIsChecking(false);
    }
  }, [dialogs, scope, status?.configured, t]);

  const executeSync = useCallback(async (byokConflictResolution?: string) => {
    setIsSyncing(true);
    setErrorMsg(null);
    try {
      const res = await StudioApi.executeSync({
        scope,
        byok_conflict_resolution: byokConflictResolution || undefined,
      });
      setStatus(res.status);
      setPreview(null);
      dialogs.setShowSyncConfirm(false);
      await refreshAppStoresAfterSync();
      notify.success(t('backupSyncSuccessNotice', { summary: res.status.last_sync_summary || t('backupActionUpToDate') }));
    } catch (err: unknown) {
      const msg = t('backupSyncFailed', { error: readErrorMessage(err) || t('commonError') });
      setErrorMsg(msg);
      notify.error(msg);
    } finally {
      setIsSyncing(false);
    }
  }, [dialogs, scope, t]);

  const handleConfigSaved = useCallback((nextStatus: SyncTargetStatus) => {
    setStatus(nextStatus);
    setScope(nextStatus.config.scope ?? DEFAULT_SCOPE);
    setPreview(null);
    dialogs.setShowConfigDialog(false);
    notify.success(t('backupConfigSavedNotice'));
  }, [dialogs, t]);

  const handleImported = useCallback(async () => {
    setPreview(null);
    await Promise.allSettled([refreshStatus(), refreshAppStoresAfterSync()]);
  }, [refreshStatus]);

  return {
    status, scope, preview, activeTab, setActiveTab,
    isLoading, isChecking, isSyncing, errorMsg,
    ...dialogs,
    refreshStatus, updateScope, runPreview, executeSync, handleConfigSaved, handleImported,
  };
}
