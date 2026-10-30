import React, { useState } from 'react';
import { Copy, FolderOpen, ShieldAlert } from 'lucide-react';
import type { AccountExportFormat } from '../../../ipc/bindings';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
import { StudioSelect, type StudioSelectOption } from '../../../components/StudioMenu';
import { useTranslation } from '../../../i18n';

interface AccountExportDialogProps {
  mode: 'copy' | 'file';
  accountCount: number;
  onConfirm: (format: AccountExportFormat) => Promise<boolean>;
  onDismiss: () => void;
}

export const AccountExportDialog: React.FC<AccountExportDialogProps> = ({ mode, accountCount, onConfirm, onDismiss }) => {
  const { t } = useTranslation();
  const [format, setFormat] = useState<AccountExportFormat>('studio');
  const [busy, setBusy] = useState(false);
  const copy = mode === 'copy';
  const cpaCopyBlocked = copy && format === 'cpa' && accountCount !== 1;
  const options: StudioSelectOption<AccountExportFormat>[] = [
    { value: 'studio', label: t('accountsExportFormatStudio') },
    { value: 'cpa', label: t('accountsExportFormatCpa') },
    { value: 'sub2api', label: t('accountsExportFormatSub2api') },
  ];
  if (copy) options.push({ value: 'refresh_tokens', label: t('accountsExportFormatTokens') });
  const hint = {
    studio: t('accountsExportStudioHint'),
    cpa: copy ? t('accountsExportCpaCopyHint') : t('accountsExportCpaHint'),
    sub2api: t('accountsExportSub2apiHint'),
    refresh_tokens: t('accountsExportTokensHint'),
  }[format];

  const submit = async () => {
    if (busy || cpaCopyBlocked || accountCount === 0) return;
    setBusy(true);
    try {
      if (await onConfirm(format)) onDismiss();
    } finally {
      setBusy(false);
    }
  };

  return (
    <StudioDialogScaffold
      title={t(copy ? 'accountsExportCopyDialogTitle' : 'accountsExportDialogTitle')}
      subtitle={t('accountsExportReadyCount', { count: accountCount })}
      icon={copy ? <Copy size={18} /> : <FolderOpen size={18} />}
      onDismiss={() => { if (!busy) onDismiss(); }}
      disableBackdropClose={busy}
      disableEscapeKey={busy}
      maxWidth={500}
      actions={
        <>
          <StudioButton variant="outlined" size="sm" disabled={busy} onClick={onDismiss}>{t('commonCancel')}</StudioButton>
          <StudioButton size="sm" loading={busy} disabled={cpaCopyBlocked || accountCount === 0} onClick={submit}>
            {t(copy ? 'commonCopy' : 'accountsExportSaveAction')}
          </StudioButton>
        </>
      }
    >
      <div className="space-y-4">
        <div className="space-y-2">
          <p className="text-xs font-medium text-[var(--studio-text-primary)]">{t('accountsExportFormatLabel')}</p>
          <StudioSelect value={format} options={options} onChange={setFormat} disabled={busy} minWidth={300} />
        </div>
        <p className="text-xs leading-relaxed text-[var(--studio-text-secondary)]" aria-live="polite">{hint}</p>
        <div className="flex gap-2 rounded-xl bg-[var(--md-sys-color-surface-container)] p-3 text-xs leading-relaxed text-[var(--studio-text-secondary)]">
          <ShieldAlert size={16} className="mt-0.5 shrink-0" />
          <p>{t('accountsExportSensitiveHint')}</p>
        </div>
      </div>
    </StudioDialogScaffold>
  );
};
