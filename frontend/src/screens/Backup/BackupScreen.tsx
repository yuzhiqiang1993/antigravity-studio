import React from 'react';
import { Eye, EyeOff, Lock, LockOpen, RefreshCw, Settings2 } from 'lucide-react';
import refreshCcw from 'react-useanimations/lib/refreshCcw';
import { StudioButton } from '../../components/ui/StudioButton';
import { StudioInlineAlert } from '../../components/ui/StudioInlineAlert';
import { StudioTooltip } from '../../components/ui/StudioTooltip';
import { usePrivacyStore } from '../../stores/usePrivacyStore';
import { useTranslation } from '../../i18n';
import { dragRegionStyle, noDragStyle } from '../../utils/windowControls';
import type { SyncTargetStatus } from '../../types/ipc';
import { useBackupWorkspace } from './hooks/useBackupWorkspace';
import { BackupControlRail } from './components/BackupControlRail';
import { BackupAccountsPanel } from './components/BackupAccountsPanel';
import { BackupByokPanel } from './components/BackupByokPanel';
import { SyncTargetConfigDialog } from './dialogs/SyncTargetConfigDialog';
import { SyncConfirmDialog } from './dialogs/SyncConfirmDialog';
import { ExportBackupDialog } from './dialogs/ExportBackupDialog';
import { ImportBackupDialog } from './dialogs/ImportBackupDialog';

export const BackupScreen: React.FC = () => {
  const ws = useBackupWorkspace();
  const { status, scope, preview } = ws;

  const totalAccounts = preview ? preview.accounts.length : (status?.local_account_count ?? 0);
  const providerCount = status?.local_provider_count ?? 0;
  const routeCount = (status?.local_variant_count ?? 0) || (status?.local_binding_count ?? 0);

  return (
    <div className="flex h-full w-full flex-col overflow-hidden select-none">
      <BackupTopBar
        status={status}
        isChecking={ws.isChecking}
        isSyncing={ws.isSyncing}
        onPrimary={() => {
          if (!status?.configured) ws.openConfigDialog();
          else void ws.runPreview(true);
        }}
      />

      <div className="flex-1 min-h-0 flex overflow-hidden">
        <BackupControlRail
          status={status}
          scope={scope}
          preview={preview}
          isChecking={ws.isChecking}
          isSyncing={ws.isSyncing}
          onSelectBackend={(backend) => ws.openConfigDialog(backend)}
          onToggleScope={(patch) => void ws.updateScope(patch)}
          onCheckDiff={() => void ws.runPreview(false)}
          onStartSync={() => void ws.runPreview(true)}
          onImport={() => ws.setShowImportDialog(true)}
          onExport={() => ws.setShowExportDialog(true)}
        />

        <section className="flex-1 min-w-0 flex flex-col overflow-hidden bg-[var(--md-sys-color-surface)]">
          {ws.errorMsg && (
            <div className="px-6 pt-3 shrink-0">
              <StudioInlineAlert variant="error" compact>{ws.errorMsg}</StudioInlineAlert>
            </div>
          )}

          {ws.activeTab === 'accounts' ? (
            <BackupAccountsPanel
              preview={preview}
              includeAccountProxy={scope.include_account_proxy}
              activeTab={ws.activeTab}
              onSelectTab={ws.setActiveTab}
              totalAccounts={totalAccounts}
              byokBadge={`${providerCount} · ${routeCount}`}
            />
          ) : (
            <BackupByokPanel
              status={status}
              preview={preview}
              activeTab={ws.activeTab}
              onSelectTab={ws.setActiveTab}
              totalAccounts={totalAccounts}
              byokBadge={`${providerCount} · ${routeCount}`}
            />
          )}
        </section>
      </div>

      <BackupDialogHost ws={ws} />
    </div>
  );
};

const BackupTopBar: React.FC<{
  status: SyncTargetStatus | null;
  isChecking: boolean;
  isSyncing: boolean;
  onPrimary: () => void;
}> = ({ status, isChecking, isSyncing, onPrimary }) => {
  const { t } = useTranslation();
  const isPrivacyMode = usePrivacyStore((s) => s.isPrivacyMode);
  const togglePrivacyMode = usePrivacyStore((s) => s.togglePrivacyMode);
  const configured = Boolean(status?.configured);
  const encrypted = status?.config?.encryption_mode !== 'none';

  return (
    <header
      className="h-[60px] shrink-0 border-b px-6 flex items-center justify-between gap-4 app-region-drag"
      data-app-region="drag"
      style={{
        ...dragRegionStyle,
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
      }}
    >
      <div className="flex items-baseline gap-3 min-w-0">
        <h1 className="text-[20px] font-bold tracking-tight text-[var(--studio-text-accent)] shrink-0">
          {t('backupPageTitle')}
        </h1>
        <span className="hidden sm:inline-flex items-center gap-1.5 text-xs text-[var(--studio-text-tertiary)] truncate">
          {configured ? (
            <>
              {encrypted ? (
                <Lock size={12} className="text-[var(--studio-text-accent)] shrink-0" />
              ) : (
                <LockOpen size={12} className="text-[var(--studio-text-muted)] shrink-0" />
              )}
              <span className="truncate">
                {status?.config.display_name || status?.config.backend.toUpperCase()} ·{' '}
                {encrypted ? t('backupEncryptedBadge') : t('backupPlaintextBadge')}
              </span>
            </>
          ) : (
            <>
              <Lock size={12} className="text-[var(--studio-text-accent)] shrink-0" />
              <span className="truncate">{t('backupNotConfiguredSubtitle')}</span>
            </>
          )}
        </span>
      </div>

      <div className="flex items-center gap-2 shrink-0 app-region-no-drag" data-app-region="no-drag" style={noDragStyle}>
        <StudioTooltip
          position="below"
          text={isPrivacyMode ? t('privacyModeTooltipOn') : t('privacyModeTooltipOff')}
        >
          <button
            type="button"
            onClick={togglePrivacyMode}
            aria-label={isPrivacyMode ? t('privacyModeTooltipOn') : t('privacyModeTooltipOff')}
            className="flex h-8 w-8 items-center justify-center rounded-lg border cursor-pointer transition-[background-color,border-color,color] duration-150 active:scale-95"
            style={{
              backgroundColor: isPrivacyMode ? 'var(--md-sys-color-primary-container)' : 'transparent',
              borderColor: isPrivacyMode
                ? 'color-mix(in srgb, var(--md-sys-color-primary) 50%, transparent)'
                : 'var(--md-sys-color-outline-variant)',
              color: isPrivacyMode
                ? 'var(--md-sys-color-on-primary-container)'
                : 'var(--studio-text-secondary)',
            }}
          >
            {isPrivacyMode ? <EyeOff size={14} /> : <Eye size={14} />}
          </button>
        </StudioTooltip>

        <StudioButton
          size="sm"
          animation={configured ? refreshCcw : undefined}
          animationSize={15}
          icon={configured ? <RefreshCw size={14} /> : <Settings2 size={14} />}
          loading={isChecking || isSyncing}
          onClick={onPrimary}
        >
          {configured ? t('backupStartSync') : t('backupConfigureStorage')}
        </StudioButton>
      </div>
    </header>
  );
};

const BackupDialogHost: React.FC<{ ws: ReturnType<typeof useBackupWorkspace> }> = ({ ws }) => (
  <>
    {ws.showConfigDialog && (
      <SyncTargetConfigDialog
        status={ws.status}
        initialBackend={ws.configInitialBackend}
        onDismiss={ws.closeConfigDialog}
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
        defaultEncrypted={ws.status?.config?.encryption_mode !== 'none'}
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
