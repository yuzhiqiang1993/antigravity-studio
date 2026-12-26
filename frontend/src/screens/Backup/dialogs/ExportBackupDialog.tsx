import React, { useState } from 'react';
import { Download } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioCheckbox } from '../../../components/ui/StudioCheckbox';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';
import { StudioTextField } from '../../../components/ui/StudioTextField';
import { StudioInlineAlert } from '../../../components/ui/StudioInlineAlert';
import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';
import { useTranslation } from '../../../i18n';
import { readErrorMessage } from '../../../utils/errorMessage';
import type { SyncScopeConfig } from '../../../types/ipc';
import { formatSyncBytes } from '../lib/syncPresets';

interface ExportBackupDialogProps {
  initialScope: SyncScopeConfig;
  hasVaultPassphrase: boolean;
  defaultEncrypted?: boolean;
  onDismiss: () => void;
}

export const ExportBackupDialog: React.FC<ExportBackupDialogProps> = ({
  initialScope,
  hasVaultPassphrase,
  defaultEncrypted = true,
  onDismiss,
}) => {
  const { t } = useTranslation();
  const [scope, setScope] = useState<SyncScopeConfig>(initialScope);
  const [encrypted, setEncrypted] = useState(defaultEncrypted);
  const [useVaultPass, setUseVaultPass] = useState(hasVaultPassphrase);
  const [passphrase, setPassphrase] = useState('');
  const [isExporting, setIsExporting] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const canSubmit =
    (scope.accounts || scope.byok) &&
    (!encrypted || useVaultPass || passphrase.trim().length > 0);

  const handleExport = async () => {
    if (!canSubmit || isExporting) return;
    setIsExporting(true);
    setErrorMsg(null);
    try {
      const res = await StudioApi.exportEncryptedBackup({
        scope,
        encrypted,
        passphrase: encrypted && !useVaultPass ? passphrase.trim() : undefined,
        use_vault_passphrase: encrypted && useVaultPass,
        title: t('backupExportTitle'),
      });
      if (!res.file_path) return;
      const summary = t('backupExportSuccessNotice', { size: formatSyncBytes(res.size_bytes), accounts: res.account_count });
      notify.success(res.browser_count ? `${summary} · ${t('backupBrowserCount', { count: res.browser_count })}` : summary);
      onDismiss();
    } catch (err: unknown) {
      setErrorMsg(t('backupExportFailed', { error: readErrorMessage(err) || t('commonError') }));
    } finally {
      setIsExporting(false);
    }
  };

  return (
    <StudioDialogScaffold
      title={t('backupExportTitle')}
      subtitle={t('backupExportSubtitle')}
      icon={<Download size={18} />}
      maxWidth={480}
      onDismiss={onDismiss}
      actions={
        <>
          <StudioButton variant="outlined" size="sm" disabled={isExporting} onClick={onDismiss}>
            {t('commonCancel')}
          </StudioButton>
          <StudioButton size="sm" disabled={!canSubmit} loading={isExporting} onClick={() => void handleExport()}>
            {isExporting ? t('backupExporting') : t('backupExportSubmit')}
          </StudioButton>
        </>
      }
    >
      <div className="flex flex-col gap-3.5 py-1">
        <ExportScopeFields scope={scope} setScope={setScope} />

        <ExportEncryptionFields
          encrypted={encrypted}
          onEncryptedChange={setEncrypted}
          hasVaultPassphrase={hasVaultPassphrase}
          useVaultPass={useVaultPass}
          onUseVaultPassChange={setUseVaultPass}
          passphrase={passphrase}
          onPassphraseChange={setPassphrase}
        />

        {errorMsg && <StudioInlineAlert variant="error" compact>{errorMsg}</StudioInlineAlert>}
      </div>
    </StudioDialogScaffold>
  );
};

function ExportScopeFields({ scope, setScope }: {
  scope: SyncScopeConfig;
  setScope: React.Dispatch<React.SetStateAction<SyncScopeConfig>>;
}) {
  const { t } = useTranslation();
  return (
    <div
      className="flex flex-col gap-2.5 rounded-xl border p-3.5"
      style={{
        backgroundColor: 'var(--md-sys-color-surface-container-low)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
      }}
    >
      <StudioCheckbox
        checked={scope.accounts}
        onCheckedChange={(v) => setScope((prev) => ({ ...prev, accounts: v }))}
        label={t('backupScopeAccountsTitle')}
      />
      <StudioCheckbox
        checked={scope.byok}
        onCheckedChange={(v) => setScope((prev) => ({ ...prev, byok: v }))}
        label={t('backupScopeByokTitle')}
      />
      {scope.accounts && (
        <div className="flex flex-col gap-2 pt-2 border-t" style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)' }}>
          <StudioSwitch
            size="sm"
            checked={scope.include_account_proxy}
            onCheckedChange={(v) => setScope((prev) => ({ ...prev, include_account_proxy: v }))}
            label={<span className="text-xs text-[var(--studio-text-secondary)]">{t('backupSyncProxyToggle')}</span>}
          />
          <StudioSwitch
            size="sm"
            checked={scope.include_account_browser}
            onCheckedChange={(v) => setScope((prev) => ({ ...prev, include_account_browser: v }))}
            label={<span className="text-xs text-[var(--studio-text-secondary)]">{t('backupBrowserToggle')}</span>}
          />
          {scope.include_account_browser && <p className="text-[11px] text-[var(--studio-text-secondary)]">{t('backupBrowserHint')}</p>}
        </div>
      )}
    </div>
  );
}

const ExportEncryptionFields: React.FC<{
  encrypted: boolean;
  onEncryptedChange: (v: boolean) => void;
  hasVaultPassphrase: boolean;
  useVaultPass: boolean;
  onUseVaultPassChange: (v: boolean) => void;
  passphrase: string;
  onPassphraseChange: (v: string) => void;
}> = ({
  encrypted,
  onEncryptedChange,
  hasVaultPassphrase,
  useVaultPass,
  onUseVaultPassChange,
  passphrase,
  onPassphraseChange,
}) => {
  const { t } = useTranslation();
  return (
    <>
      <StudioSwitch
        size="sm"
        checked={encrypted}
        onCheckedChange={onEncryptedChange}
        label={<span className="text-xs font-semibold text-[var(--studio-text-primary)]">{t('backupExportEnableEncryption')}</span>}
      />

      {encrypted ? (
        <>
          {hasVaultPassphrase && (
            <StudioSwitch
              size="sm"
              checked={useVaultPass}
              onCheckedChange={onUseVaultPassChange}
              label={<span className="text-xs font-medium text-[var(--studio-text-primary)]">{t('backupExportUseVaultPass')}</span>}
            />
          )}
          {!useVaultPass && (
            <div className="flex flex-col gap-1">
              <label className="text-xs font-semibold text-[var(--studio-text-primary)]">{t('backupExportPassLabel')}</label>
              <StudioTextField
                passwordToggle
                surface="card"
                value={passphrase}
                onValueChange={onPassphraseChange}
                placeholder={t('backupExportPassPlaceholder')}
              />
            </div>
          )}
        </>
      ) : (
        <StudioInlineAlert variant="warning" compact>
          {t('backupExportPlainWarning')}
        </StudioInlineAlert>
      )}
    </>
  );
};
