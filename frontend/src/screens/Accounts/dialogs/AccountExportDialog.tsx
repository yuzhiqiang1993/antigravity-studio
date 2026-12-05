import React, { useState } from 'react';
import { Copy, FolderOpen, ShieldAlert } from 'lucide-react';
import type { AccountExportFormat } from '../../../ipc/bindings';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioSelect, type StudioSelectOption } from '../../../components/ui/StudioMenu';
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
      maxWidth={420}
      actions={
        <>
          <StudioButton variant="outlined" size="sm" disabled={busy} onClick={onDismiss}>{t('commonCancel')}</StudioButton>
          <StudioButton size="sm" loading={busy} disabled={cpaCopyBlocked || accountCount === 0} onClick={submit}>
            {t(copy ? 'commonCopy' : 'accountsExportSaveAction')}
          </StudioButton>
        </>
      }
    >
      <div className="space-y-4 pb-1">
        <div className="space-y-2">
          <p className="text-xs font-medium text-[var(--studio-text-secondary)]">{t('accountsExportFormatLabel')}</p>
          <StudioSelect
            value={format}
            options={options}
            onChange={setFormat}
            disabled={busy}
            className="w-full"
            triggerClassName="w-full justify-between rounded-xl px-3"
            triggerHeight={40}
            minWidth={372}
          />
          <p className="text-xs leading-relaxed text-[var(--studio-text-secondary)]" aria-live="polite">{hint}</p>
        </div>
        <p className="flex items-start gap-1.5 text-xs leading-relaxed text-[var(--studio-text-muted)]">
          <ShieldAlert size={14} className="mt-0.5 shrink-0" aria-hidden="true" />
          <span>{t('accountsExportSensitiveHint')}</span>
        </p>
      </div>
    </StudioDialogScaffold>
  );
};
