import React, { useState } from 'react';
import { RefreshCw } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioInlineAlert } from '../../../components/ui/StudioInlineAlert';
import { useTranslation } from '../../../i18n';
import type { SyncPreviewResult } from '../../../types/ipc';

interface SyncConfirmDialogProps {
  preview: SyncPreviewResult;
  isSyncing: boolean;
  onDismiss: () => void;
  onConfirm: (byokConflictResolution?: string) => void;
}

export const SyncConfirmDialog: React.FC<SyncConfirmDialogProps> = ({
  preview,
  isSyncing,
  onDismiss,
  onConfirm,
}) => {
  const { t } = useTranslation();
  const [resolution, setResolution] = useState<'use_remote' | 'use_local' | ''>('');

  const needConflictChoice = preview.byok.conflict;
  const confirmDisabled = isSyncing || (needConflictChoice && !resolution);

  return (
    <StudioDialogScaffold
      title={t('backupConfirmTitle')}
      subtitle={t('backupConfirmSubtitle')}
      icon={<RefreshCw size={18} />}
      maxWidth={520}
      onDismiss={onDismiss}
      actions={
        <>
          <StudioButton variant="outlined" size="sm" disabled={isSyncing} onClick={onDismiss}>
            {t('commonCancel')}
          </StudioButton>
          <StudioButton
            size="sm"
            icon={<RefreshCw size={14} />}
            loading={isSyncing}
            disabled={confirmDisabled}
            onClick={() => onConfirm(resolution || undefined)}
          >
            {isSyncing ? t('backupSyncing') : t('backupConfirmSubmit')}
          </StudioButton>
        </>
      }
    >
      <div className="flex flex-col gap-3 py-1">
        <SyncSummary preview={preview} />

        {!preview.has_changes && (
          <StudioInlineAlert variant="info" compact>{t('backupConfirmNoChanges')}</StudioInlineAlert>
        )}

        {needConflictChoice && (
          <div
            className="rounded-xl border p-3.5 flex flex-col gap-2.5"
            style={{
              backgroundColor: 'var(--studio-badge-warning-bg)',
              borderColor: 'var(--studio-badge-warning-border)',
            }}
          >
            <div className="text-xs font-semibold" style={{ color: 'var(--studio-badge-warning-fg)' }}>
              {t('backupConfirmConflictTitle')}
            </div>
            <p className="text-[11px] text-[var(--studio-text-secondary)] leading-relaxed">
              {t('backupConfirmConflictDesc')}
            </p>
            <div className="flex flex-col gap-2">
              <ConflictOptionButton
                selected={resolution === 'use_remote'}
                label={t('backupConfirmConflictUseRemote')}
                onClick={() => setResolution('use_remote')}
              />
              <ConflictOptionButton
                selected={resolution === 'use_local'}
                label={t('backupConfirmConflictUseLocal')}
                onClick={() => setResolution('use_local')}
              />
            </div>
          </div>
        )}

        {preview.warnings.length > 0 && (
          <StudioInlineAlert variant="warning" compact>
            <div className="flex flex-col gap-1">
              {preview.warnings.map((w, idx) => (
                <div key={idx}>{w}</div>
              ))}
            </div>
          </StudioInlineAlert>
        )}
      </div>
    </StudioDialogScaffold>
  );
};

function SyncSummary({ preview }: Pick<SyncConfirmDialogProps, 'preview'>) {
  const { t } = useTranslation();
  const accountSummaryParts: string[] = [];
  if (preview.accounts_added_local > 0) accountSummaryParts.push(`+${preview.accounts_added_local} ${t('backupActionAddLocal')}`);
  if (preview.accounts_updated_local > 0) accountSummaryParts.push(`${preview.accounts_updated_local} ${t('backupActionUpdateLocal')}`);
  if (preview.accounts_deleted_local > 0) accountSummaryParts.push(`${preview.accounts_deleted_local} ${t('backupActionDeleteLocal')}`);
  if (preview.accounts_pushed_remote > 0) accountSummaryParts.push(`${preview.accounts_pushed_remote} ${t('backupActionPushRemote')}`);
  if (preview.accounts_deleted_remote > 0) accountSummaryParts.push(`${preview.accounts_deleted_remote} ${t('backupActionDeleteRemote')}`);
  if (preview.account_meta_changed) accountSummaryParts.push(t('backupConfirmAccountMeta'));
  const accountSummary = !preview.scope.accounts
    ? t('backupActionSkipped')
    : accountSummaryParts.length > 0
      ? accountSummaryParts.join(' · ')
      : t('backupActionUpToDate');

  return (
    <div
      className="rounded-xl border p-3.5 flex flex-col gap-2 text-xs"
      style={{
        backgroundColor: 'var(--md-sys-color-surface-container-low)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
      }}
    >
      <SummaryRow
        label={t('backupConfirmTarget')}
        value={t(preview.encrypted ? 'backupConfirmTargetEncrypted' : 'backupConfirmTargetPlain', {
          name: preview.target_label,
        })}
      />
      <SummaryRow label={t('backupConfirmAccountsRow')} value={accountSummary} />
      <SummaryRow label={t('backupConfirmByokRow')} value={preview.byok.summary || t('backupActionUpToDate')} />
      <SummaryRow label={t('backupConfirmSafetyRow')} value={t('backupConfirmSafetyValue')} />
    </div>
  );
}

const SummaryRow: React.FC<{ label: string; value: string }> = ({ label, value }) => (
  <div className="flex items-start justify-between gap-4">
    <span className="text-[var(--studio-text-tertiary)] shrink-0">{label}</span>
    <span className="font-semibold text-[var(--studio-text-primary)] text-right">{value}</span>
  </div>
);

const ConflictOptionButton: React.FC<{ selected: boolean; label: string; onClick: () => void }> = ({
  selected,
  label,
  onClick,
}) => (
  <button
    type="button"
    onClick={onClick}
    className="flex items-center gap-2.5 rounded-lg border px-3 py-2 text-left text-xs font-medium cursor-pointer transition-colors"
    style={{
      backgroundColor: selected ? 'var(--md-sys-color-primary-container)' : 'var(--md-sys-color-surface)',
      borderColor: selected ? 'var(--md-sys-color-primary)' : 'var(--md-sys-color-outline-variant)',
      color: selected ? 'var(--md-sys-color-on-primary-container)' : 'var(--studio-text-primary)',
    }}
  >
    <span
      className="h-3.5 w-3.5 rounded-full border flex items-center justify-center shrink-0"
      style={{ borderColor: selected ? 'var(--md-sys-color-primary)' : 'var(--md-sys-color-outline)' }}
    >
      {selected && <span className="h-2 w-2 rounded-full" style={{ backgroundColor: 'var(--md-sys-color-primary)' }} />}
    </span>
    <span>{label}</span>
  </button>
);
