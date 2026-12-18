import React from 'react';
import { Download, FolderOpen, Lock, RefreshCw, Settings2, Upload } from 'lucide-react';
import { PageHeader } from '../../components/layout/PageHeader';
import { StudioButton } from '../../components/ui/StudioButton';
import { StudioInlineAlert } from '../../components/ui/StudioInlineAlert';
import { StudioApi } from '../../ipc/bindings';
import { useTranslation } from '../../i18n';
import type { SyncPreviewResult, SyncTargetStatus } from '../../types/ipc';
import { useBackupWorkspace } from './hooks/useBackupWorkspace';
import { BackupScopeCards } from './components/BackupScopeCards';
import { BackupAccountsPanel } from './components/BackupAccountsPanel';
import { BackupByokPanel } from './components/BackupByokPanel';
import { SyncTargetConfigDialog } from './dialogs/SyncTargetConfigDialog';
import { SyncConfirmDialog } from './dialogs/SyncConfirmDialog';
import { ExportBackupDialog } from './dialogs/ExportBackupDialog';
import { ImportBackupDialog } from './dialogs/ImportBackupDialog';
import { formatSyncBytes, formatSyncTimestamp } from './lib/syncPresets';

export const BackupScreen: React.FC = () => {
  const { t } = useTranslation();
  const ws = useBackupWorkspace();
  const { status, scope, preview } = ws;

  return (
    <div className="flex h-full w-full flex-col overflow-hidden select-none">
      <div className="px-6 pt-6 shrink-0">
        <PageHeader
          title={t('backupPageTitle')}
          subtitle={<BackupSubtitle status={status} onConfigure={() => ws.setShowConfigDialog(true)} />}
          actions={
            <BackupHeaderActions
              configured={Boolean(status?.configured)}
              isChecking={ws.isChecking}
              isSyncing={ws.isSyncing}
              onImport={() => ws.setShowImportDialog(true)}
              onExport={() => ws.setShowExportDialog(true)}
              onCheckDiff={() => void ws.runPreview(false)}
              onPrimary={() => {
                if (!status?.configured) ws.setShowConfigDialog(true);
                else void ws.runPreview(true);
              }}
            />
          }
        />

        <BackupScopeCards
          activeTab={ws.activeTab}
          onSelectTab={ws.setActiveTab}
          scope={scope}
          onToggleScope={(patch) => void ws.updateScope(patch)}
          status={status}
          preview={preview}
        />
      </div>

      <div className="flex-1 overflow-y-auto px-6 py-4 flex flex-col gap-3">
        {ws.errorMsg && <StudioInlineAlert variant="error" compact>{ws.errorMsg}</StudioInlineAlert>}
        {ws.activeTab === 'accounts' ? (
          <BackupAccountsPanel
            preview={preview}
            includeAccountProxy={scope.include_account_proxy}
            onToggleIncludeProxy={(next) => void ws.updateScope({ include_account_proxy: next })}
          />
        ) : (
          <BackupByokPanel status={status} preview={preview} />
        )}
      </div>

      <BackupFooterBar status={status} preview={preview} />
      <BackupDialogHost ws={ws} />
    </div>
  );
};

const BackupSubtitle: React.FC<{ status: SyncTargetStatus | null; onConfigure: () => void }> = ({
  status,
  onConfigure,
}) => {
  const { t, language } = useTranslation();
  const targetName = status?.configured
    ? status.config.display_name || status.config.backend.toUpperCase()
    : t('backupNotConfigured');
  const lastSyncText = status?.last_sync_at
    ? status.last_sync_machine
      ? t('backupLastSyncWithMachine', {
          time: formatSyncTimestamp(status.last_sync_at, language),
          machine: status.last_sync_machine,
        })
      : t('backupLastSyncAt', { time: formatSyncTimestamp(status.last_sync_at, language) })
    : t('backupNeverSynced');

  return (
    <span className="inline-flex flex-wrap items-center gap-x-2 gap-y-1">
      <strong className="font-semibold text-[var(--studio-text-primary)]">{targetName}</strong>
      <span className="opacity-45">/</span>
      <span className="inline-flex items-center gap-1">
        <Lock size={11} className="text-[var(--studio-text-accent)]" />
        {t('backupEncryptedBadge')}
      </span>
      <span className="opacity-45">/</span>
      <span>{lastSyncText}</span>
      {status && status.local_pending_changes > 0 && (
        <>
          <span className="opacity-45">/</span>
          <span className="font-semibold text-[var(--studio-text-accent)] tabular-nums">
            {t('backupPendingChangesBadge', { count: status.local_pending_changes })}
          </span>
        </>
      )}
      <span className="opacity-45">/</span>
      <button
        type="button"
        onClick={onConfigure}
        className="font-medium text-[var(--studio-text-accent)] hover:underline cursor-pointer"
        data-app-region="no-drag"
      >
        {t('backupConfigureStorage')}
      </button>
    </span>
  );
};

interface BackupHeaderActionsProps {
  configured: boolean;
  isChecking: boolean;
  isSyncing: boolean;
  onImport: () => void;
  onExport: () => void;
  onCheckDiff: () => void;
  onPrimary: () => void;
}

const BackupHeaderActions: React.FC<BackupHeaderActionsProps> = ({
  configured,
  isChecking,
  isSyncing,
  onImport,
  onExport,
  onCheckDiff,
  onPrimary,
}) => {
  const { t } = useTranslation();
  return (
    <div className="flex items-center gap-2">
      <StudioButton variant="outlined" size="sm" icon={<Upload size={14} />} onClick={onImport}>
        {t('backupOfflineImport')}
      </StudioButton>
      <StudioButton variant="outlined" size="sm" icon={<Download size={14} />} onClick={onExport}>
        {t('backupOfflineExport')}
      </StudioButton>
      {configured && (
        <StudioButton variant="neutral" size="sm" loading={isChecking} disabled={isSyncing} onClick={onCheckDiff}>
          {isChecking ? t('backupCheckingDiff') : t('backupCheckDiff')}
        </StudioButton>
      )}
      <StudioButton
        size="sm"
        icon={configured ? <RefreshCw size={14} /> : <Settings2 size={14} />}
        loading={isChecking || isSyncing}
        onClick={onPrimary}
      >
        {configured ? t('backupStartSync') : t('backupConfigureStorage')}
      </StudioButton>
    </div>
  );
};

const BackupFooterBar: React.FC<{ status: SyncTargetStatus | null; preview: SyncPreviewResult | null }> = ({
  status,
  preview,
}) => {
  const { t } = useTranslation();
  return (
    <footer
      className="shrink-0 border-t px-6 py-2.5 flex flex-wrap items-center justify-between gap-2 text-xs text-[var(--studio-text-tertiary)]"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container) 65%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
      }}
    >
      <span>
        {preview
          ? t('backupFooterEstimate', { size: formatSyncBytes(preview.estimated_payload_bytes) })
          : t('backupFooterDefault')}
      </span>
      <div className="flex items-center gap-3">
        <span>{t('backupFooterRollbackHint')}</span>
        {status?.last_backup_dir && (
          <button
            type="button"
            onClick={() => void StudioApi.revealInFileManager(status.last_backup_dir ?? '')}
            className="inline-flex items-center gap-1 font-medium text-[var(--studio-text-accent)] hover:underline cursor-pointer"
          >
            <FolderOpen size={12} />
            <span>{t('backupOpenRollbackDir')}</span>
          </button>
        )}
      </div>
    </footer>
  );
};

const BackupDialogHost: React.FC<{ ws: ReturnType<typeof useBackupWorkspace> }> = ({ ws }) => (
  <>
    {ws.showConfigDialog && (
      <SyncTargetConfigDialog
        status={ws.status}
        onDismiss={() => ws.setShowConfigDialog(false)}
        onSaved={ws.handleConfigSaved}
      />
    )}
    {ws.showSyncConfirm && ws.preview && (
      <SyncConfirmDialog
        preview={ws.preview}
        isSyncing={ws.isSyncing}
        onDismiss={() => ws.setShowSyncConfirm(false)}
        onConfirm={(resolution) => void ws.executeSync(resolution)}
      />
    )}
    {ws.showExportDialog && (
      <ExportBackupDialog
        initialScope={ws.scope}
        hasVaultPassphrase={Boolean(ws.status?.has_passphrase)}
        onDismiss={() => ws.setShowExportDialog(false)}
      />
    )}
    {ws.showImportDialog && (
      <ImportBackupDialog
        hasVaultPassphrase={Boolean(ws.status?.has_passphrase)}
        onDismiss={() => ws.setShowImportDialog(false)}
        onImported={ws.handleImported}
      />
    )}
  </>
);
