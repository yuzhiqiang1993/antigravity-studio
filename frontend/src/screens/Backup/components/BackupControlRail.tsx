import React from 'react';
import {
  ChevronRight,
  Cloud,
  Download,
  FolderOpen,
  FolderSync,
  GitBranch,
  HardDrive,
  Info,
  Lock,
  LockOpen,
  RefreshCw,
  Upload,
} from 'lucide-react';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { StudioApi } from '../../../ipc/bindings';
import { useTranslation, type I18nKey } from '../../../i18n';
import type { SyncPreviewResult, SyncScopeConfig, SyncTargetStatus } from '../../../types/ipc';
import { localBackupCounts, formatSyncBytes, formatSyncTimestamp, type SyncBackendKind } from '../lib/syncPresets';

interface BackupControlRailProps {
  status: SyncTargetStatus | null;
  scope: SyncScopeConfig;
  preview: SyncPreviewResult | null;
  isChecking: boolean;
  isSyncing: boolean;
  onSelectBackend: (backend?: SyncBackendKind) => void;
  onToggleScope: (patch: Partial<SyncScopeConfig>) => void;
  onCheckDiff: () => void;
  onStartSync: () => void;
  onImport: () => void;
  onExport: () => void;
}

interface TargetRowOption {
  kind: SyncBackendKind;
  titleKey: I18nKey;
  descKey: I18nKey;
  recommended?: boolean;
  icon: React.ReactNode;
}

const TARGET_OPTIONS: TargetRowOption[] = [
  { kind: 'local', titleKey: 'backupBackendLocal', descKey: 'backupQuickConnectLocalDesc', recommended: true, icon: <FolderSync size={15} /> },
  { kind: 'github', titleKey: 'backupBackendGitHub', descKey: 'backupQuickConnectGitHubDesc', icon: <GitBranch size={15} /> },
  { kind: 'gitee', titleKey: 'backupBackendGitee', descKey: 'backupQuickConnectGiteeDesc', icon: <GitBranch size={15} /> },
  { kind: 's3', titleKey: 'backupBackendS3', descKey: 'backupQuickConnectS3Desc', icon: <Cloud size={15} /> },
  { kind: 'webdav', titleKey: 'backupBackendWebDAV', descKey: 'backupQuickConnectWebDAVDesc', icon: <HardDrive size={15} /> },
];

export const BackupControlRail: React.FC<BackupControlRailProps> = ({
  status,
  scope,
  preview,
  isChecking,
  isSyncing,
  onSelectBackend,
  onToggleScope,
  onCheckDiff,
  onStartSync,
  onImport,
  onExport,
}) => {
  const { t } = useTranslation();
  const configured = Boolean(status?.configured);
  const { totalAccounts, providerCount, routeCount } = localBackupCounts(status, preview);

  return (
    <aside
      className="w-[288px] shrink-0 border-r flex flex-col justify-between overflow-y-auto px-4 pt-4 pb-3.5"
      style={{
        backgroundColor: 'var(--md-sys-color-surface-container-low)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
      }}
    >
      <div className="flex flex-col gap-5">
        {configured && status ? (
          <ConnectedTargetSection
            status={status}
            preview={preview}
            isChecking={isChecking}
            isSyncing={isSyncing}
            onEdit={() => onSelectBackend()}
            onCheckDiff={onCheckDiff}
            onStartSync={onStartSync}
          />
        ) : (
          <UnconfiguredTargetList onSelectBackend={onSelectBackend} />
        )}

        <ScopeControlsSection
          scope={scope}
          totalAccounts={totalAccounts}
          providerCount={providerCount}
          routeCount={routeCount}
          onToggleScope={onToggleScope}
        />
      </div>

      <RailOfflineFooter
        lastBackupDir={status?.last_backup_dir}
        onImport={onImport}
        onExport={onExport}
        safetyNote={t('backupRailSafetyNote')}
      />
    </aside>
  );
};

const UnconfiguredTargetList: React.FC<{ onSelectBackend: (backend: SyncBackendKind) => void }> = ({
  onSelectBackend,
}) => {
  const { t } = useTranslation();
  return (
    <section>
      <div className="mb-2 text-xs font-semibold text-[var(--studio-text-tertiary)]">
        {t('backupRailTargetTitle')}
      </div>
      <div className="flex flex-col gap-1">
        {TARGET_OPTIONS.map((opt) => (
          <button
            key={opt.kind}
            type="button"
            onClick={() => onSelectBackend(opt.kind)}
            className="group flex w-full items-center gap-2.5 rounded-xl border px-2.5 py-2 text-left cursor-pointer transition-[background-color,border-color] duration-150 hover:bg-[var(--md-sys-color-surface)] hover:border-[var(--md-sys-color-primary)]/55"
            style={{
              backgroundColor: opt.recommended ? 'var(--md-sys-color-surface)' : 'transparent',
              borderColor: opt.recommended
                ? 'color-mix(in srgb, var(--md-sys-color-primary) 34%, var(--md-sys-color-outline-variant))'
                : 'transparent',
            }}
          >
            <span
              className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg"
              style={{
                backgroundColor: opt.recommended
                  ? 'var(--md-sys-color-primary-container)'
                  : 'var(--md-sys-color-surface-container)',
                color: opt.recommended
                  ? 'var(--md-sys-color-on-primary-container)'
                  : 'var(--studio-text-secondary)',
              }}
            >
              {opt.icon}
            </span>
            <span className="min-w-0 flex-1">
              <span className="flex items-center gap-1.5">
                <span className="text-[13px] font-semibold text-[var(--studio-text-primary)] truncate">
                  {t(opt.titleKey)}
                </span>
                {opt.recommended && (
                  <span className="text-[10.5px] font-semibold text-[var(--studio-text-accent)] shrink-0">
                    {t('backupQuickConnectRecommended')}
                  </span>
                )}
              </span>
              <span className="block text-[11.5px] text-[var(--studio-text-tertiary)] truncate">
                {t(opt.descKey)}
              </span>
            </span>
            <ChevronRight
              size={14}
              className="shrink-0 text-[var(--studio-text-muted)] transition-transform duration-150 group-hover:translate-x-0.5 group-hover:text-[var(--studio-text-accent)]"
            />
          </button>
        ))}
      </div>
    </section>
  );
};

const ConnectedTargetSection: React.FC<{
  status: SyncTargetStatus;
  preview: SyncPreviewResult | null;
  isChecking: boolean;
  isSyncing: boolean;
  onEdit: () => void;
  onCheckDiff: () => void;
  onStartSync: () => void;
}> = ({ status, preview, isChecking, isSyncing, onEdit, onCheckDiff, onStartSync }) => {
  const { t, language } = useTranslation();
  const encrypted = status.config.encryption_mode !== 'none';
  const targetName = status.config.display_name || status.config.backend.toUpperCase();
  const lastSyncText = status.last_sync_at
    ? status.last_sync_machine
      ? t('backupLastSyncWithMachine', {
          time: formatSyncTimestamp(status.last_sync_at, language),
          machine: status.last_sync_machine,
        })
      : t('backupLastSyncAt', { time: formatSyncTimestamp(status.last_sync_at, language) })
    : t('backupNeverSynced');

  return (
    <section>
      <div className="mb-2 flex items-center justify-between">
        <span className="text-xs font-semibold text-[var(--studio-text-tertiary)]">
          {t('backupRailConnectedTitle')}
        </span>
        <button
          type="button"
          onClick={onEdit}
          className="text-xs font-medium text-[var(--studio-text-accent)] hover:underline cursor-pointer"
        >
          {t('backupEditTarget')}
        </button>
      </div>
      <div
        className="rounded-xl border p-3.5 flex flex-col gap-3"
        style={{
          backgroundColor: 'var(--md-sys-color-surface)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)',
        }}
      >
        <div className="flex flex-col gap-1 min-w-0">
          <div className="flex items-center gap-1.5 text-[13.5px] font-semibold text-[var(--studio-text-primary)]">
            <span className="h-2 w-2 shrink-0 rounded-full bg-[var(--studio-status-success,#10b981)]" />
            <span className="truncate" title={targetName}>{targetName}</span>
          </div>
          <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11.5px] text-[var(--studio-text-tertiary)]">
            <span className="inline-flex items-center gap-1">
              {encrypted ? (
                <Lock size={11} className="text-[var(--studio-text-accent)]" />
              ) : (
                <LockOpen size={11} className="text-[var(--studio-text-muted)]" />
              )}
              <span>{encrypted ? t('backupEncryptedBadge') : t('backupPlaintextBadge')}</span>
            </span>
            {status.local_pending_changes > 0 && (
              <span className="font-semibold text-[var(--studio-text-accent)] tabular-nums">
                · {t('backupPendingChangesBadge', { count: status.local_pending_changes })}
              </span>
            )}
          </div>
          <div className="text-[11.5px] text-[var(--studio-text-tertiary)] truncate" title={lastSyncText}>
            {lastSyncText}
          </div>
          {preview && (
            <div className="text-[11px] text-[var(--studio-text-accent)] tabular-nums">
              {t('backupFooterEstimate', { size: formatSyncBytes(preview.estimated_payload_bytes) })}
            </div>
          )}
        </div>

        <div className="grid grid-cols-2 gap-2">
          <StudioButton variant="outlined" size="sm" loading={isChecking} disabled={isSyncing} onClick={onCheckDiff}>
            {isChecking ? t('backupCheckingDiff') : t('backupCheckDiff')}
          </StudioButton>
          <StudioButton
            size="sm"
            icon={<RefreshCw size={14} />}
            loading={isSyncing}
            disabled={isChecking}
            onClick={onStartSync}
          >
            {isSyncing ? t('backupSyncing') : t('backupStartSync')}
          </StudioButton>
        </div>
      </div>
    </section>
  );
};

function AccountScopeOption({ label, hint, checked, onChange }: {
  label: string;
  hint: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
}) {
  return (
    <div className="flex items-center justify-between gap-2">
      <StudioTooltip text={hint} position="right">
        <span className="inline-flex items-center gap-1 text-xs text-[var(--studio-text-secondary)] cursor-help">
          {label}
          <Info size={11.5} className="text-[var(--studio-text-muted)] shrink-0" />
        </span>
      </StudioTooltip>
      <StudioSwitch size="sm" checked={checked} onCheckedChange={onChange} ariaLabel={label} />
    </div>
  );
}

const ScopeControlsSection: React.FC<{
  scope: SyncScopeConfig;
  totalAccounts: number;
  providerCount: number;
  routeCount: number;
  onToggleScope: (patch: Partial<SyncScopeConfig>) => void;
}> = ({ scope, totalAccounts, providerCount, routeCount, onToggleScope }) => {
  const { t } = useTranslation();
  return (
    <section
      className="border-t pt-4 flex flex-col gap-3.5"
      style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)' }}
    >
      <div className="text-xs font-semibold text-[var(--studio-text-tertiary)]">
        {t('backupRailScopeTitle')}
      </div>

      <div>
        <div className="flex items-start justify-between gap-2.5">
          <div className="min-w-0">
            <div className="text-[13px] font-semibold text-[var(--studio-text-primary)]">
              {t('backupScopeAccountsTitle')}
            </div>
            <div className="mt-0.5 text-[11.5px] text-[var(--studio-text-tertiary)] tabular-nums">
              {t('backupScopeAccountsSub', { total: totalAccounts })}
            </div>
          </div>
          <StudioSwitch
            size="sm"
            checked={scope.accounts}
            onCheckedChange={(checked) => onToggleScope({ accounts: checked })}
            ariaLabel={t('backupScopeAccountsTitle')}
          />
        </div>

        {scope.accounts && (
          <div className="mt-2.5 ml-1 pl-2.5 border-l-2 flex flex-col gap-2" style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 80%, transparent)' }}>
            <AccountScopeOption label={t('backupSyncProxyToggle')} hint={t('backupSyncProxyTooltip')}
              checked={scope.include_account_proxy} onChange={(checked) => onToggleScope({ include_account_proxy: checked })} />
            <AccountScopeOption label={t('backupBrowserToggle')} hint={t('backupBrowserHint')}
              checked={scope.include_account_browser} onChange={(checked) => onToggleScope({ include_account_browser: checked })} />
          </div>
        )}
      </div>

      <div className="flex items-start justify-between gap-2.5">
        <div className="min-w-0">
          <div className="text-[13px] font-semibold text-[var(--studio-text-primary)]">
            {t('backupScopeByokTitle')}
          </div>
          <div className="mt-0.5 text-[11.5px] text-[var(--studio-text-tertiary)] tabular-nums">
            {t('backupScopeByokSub', { providers: providerCount, routes: routeCount })}
          </div>
        </div>
        <StudioSwitch
          size="sm"
          checked={scope.byok}
          onCheckedChange={(checked) => onToggleScope({ byok: checked })}
          ariaLabel={t('backupScopeByokTitle')}
        />
      </div>
    </section>
  );
};

const RailOfflineFooter: React.FC<{
  lastBackupDir?: string;
  onImport: () => void;
  onExport: () => void;
  safetyNote: string;
}> = ({ lastBackupDir, onImport, onExport, safetyNote }) => {
  const { t } = useTranslation();
  return (
    <div
      className="mt-4 border-t pt-3 flex flex-col gap-2"
      style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)' }}
    >
      <div className="text-xs font-semibold text-[var(--studio-text-tertiary)]">
        {t('backupOfflineSectionTitle')}
      </div>
      <div className="grid grid-cols-2 gap-1.5">
        <StudioButton variant="outlined" size="xs" icon={<Upload size={12.5} />} onClick={onImport} className="h-[30px] text-xs">
          {t('backupOfflineImport')}
        </StudioButton>
        <StudioButton variant="outlined" size="xs" icon={<Download size={12.5} />} onClick={onExport} className="h-[30px] text-xs">
          {t('backupOfflineExport')}
        </StudioButton>
      </div>
      <p className="text-[11px] leading-relaxed text-[var(--studio-text-tertiary)]">{safetyNote}</p>
      {lastBackupDir && (
        <button
          type="button"
          onClick={() => void StudioApi.revealInFileManager(lastBackupDir)}
          className="inline-flex items-center gap-1 text-[11px] font-medium text-[var(--studio-text-accent)] hover:underline cursor-pointer self-start"
        >
          <FolderOpen size={11.5} />
          <span>{t('backupOpenRollbackDir')}</span>
        </button>
      )}
    </div>
  );
};
