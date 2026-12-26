import React, { useState } from 'react';
import { FileKey2, FolderOpen } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioCheckbox } from '../../../components/ui/StudioCheckbox';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';
import { StudioTextField } from '../../../components/ui/StudioTextField';
import { StudioInlineAlert } from '../../../components/ui/StudioInlineAlert';
import { StatusBadge } from '../../../components/ui/StatusBadge';
import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';
import { usePrivacyStore } from '../../../stores/usePrivacyStore';
import { maskEmail } from '../../../utils/privacy';
import { useTranslation } from '../../../i18n';
import { readErrorMessage } from '../../../utils/errorMessage';
import type { EncryptedBackupInspectResult } from '../../../types/ipc';
import { formatSyncBytes, formatSyncTimestamp, getSyncActionBadgeMeta } from '../lib/syncPresets';

interface ImportBackupDialogProps {
  hasVaultPassphrase: boolean;
  onDismiss: () => void;
  onImported: () => Promise<void>;
}

function useImportBackupForm(hasVaultPassphrase: boolean, onDismiss: () => void, onImported: () => Promise<void>) {
  const { t } = useTranslation();
  const [filePath, setFilePath] = useState('');
  const [needsPassphrase, setNeedsPassphrase] = useState(false);
  const [useVaultPass, setUseVaultPass] = useState(hasVaultPassphrase);
  const [passphrase, setPassphrase] = useState('');
  const [inspectRes, setInspectRes] = useState<EncryptedBackupInspectResult | null>(null);
  const [importAccounts, setImportAccounts] = useState(true);
  const [importBYOK, setImportBYOK] = useState(true);
  const [applyTombstones, setApplyTombstones] = useState(false);
  const [includeProxy, setIncludeProxy] = useState(false);
  const [includeBrowser, setIncludeBrowser] = useState(false);
  const [isInspecting, setIsInspecting] = useState(false);
  const [isImporting, setIsImporting] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const inspectFile = async (targetPath: string, pass: string, tryVault: boolean, silentAuthFail: boolean) => {
    if (!targetPath) return;
    setIsInspecting(true);
    setErrorMsg(null);
    try {
      const res = await StudioApi.inspectEncryptedBackup({
        file_path: targetPath,
        passphrase: tryVault ? undefined : (pass.trim() || undefined),
        use_vault_passphrase: tryVault,
      });
      setInspectRes(res);
      setIncludeBrowser(false);
      setNeedsPassphrase(res.encrypted);
      setImportAccounts(res.has_accounts);
      setImportBYOK(res.has_byok);
    } catch (err: unknown) {
      const msg = readErrorMessage(err) || t('commonError');
      if (silentAuthFail && (msg.includes('口令') || msg.includes('密码'))) {
        setNeedsPassphrase(true);
      } else {
        setNeedsPassphrase(true);
        setErrorMsg(t('backupInspectFailed', { error: msg }));
      }
    } finally {
      setIsInspecting(false);
    }
  };

  const handlePickFile = async () => {
    const picked = await StudioApi.pickEncryptedBackupFile(t('backupImportPickFile'));
    if (!picked) return;
    setFilePath(picked);
    setInspectRes(null);
    setNeedsPassphrase(false);
    setErrorMsg(null);
    // 自动探测：未加密文件直接展示预览；已配置同步密码时也自动尝试解封
    await inspectFile(picked, passphrase, hasVaultPassphrase && useVaultPass, true);
  };

  const handleInspect = async () => {
    if (!filePath || isInspecting) return;
    await inspectFile(filePath, passphrase, useVaultPass, false);
  };

  const handleImport = async () => {
    if (!inspectRes || (!importAccounts && !importBYOK) || isImporting) return;
    setIsImporting(true);
    setErrorMsg(null);
    try {
      const res = await StudioApi.importEncryptedBackup({
        file_path: filePath,
        passphrase: inspectRes.encrypted && !useVaultPass ? passphrase.trim() : undefined,
        use_vault_passphrase: inspectRes.encrypted && useVaultPass,
        import_accounts: importAccounts,
        import_byok: importBYOK,
        include_account_proxy: includeProxy,
        include_account_browser: importAccounts && inspectRes.browser_count > 0 && includeBrowser,
        apply_tombstones: applyTombstones,
      });
      await onImported();
      const summary = t('backupImportSuccessNotice', {
        added: res.accounts_added,
        updated: res.accounts_updated,
        deleted: res.accounts_deleted,
      });
      notify.success(res.browsers_restored ? `${summary} · ${t('backupBrowserCount', { count: res.browsers_restored })}` : summary);
      onDismiss();
    } catch (err: unknown) {
      await onImported();
      setErrorMsg(t('backupImportFailed', { error: readErrorMessage(err) || t('commonError') }));
    } finally {
      setIsImporting(false);
    }
  };

  return {
    filePath, setFilePath, needsPassphrase, setNeedsPassphrase,
    useVaultPass, setUseVaultPass, passphrase, setPassphrase,
    inspectRes, setInspectRes, importAccounts, setImportAccounts, importBYOK, setImportBYOK,
    applyTombstones, setApplyTombstones, includeProxy, setIncludeProxy, includeBrowser, setIncludeBrowser,
    isInspecting, isImporting, errorMsg, handlePickFile, handleInspect, handleImport,
  };
}

export const ImportBackupDialog: React.FC<ImportBackupDialogProps> = ({
  hasVaultPassphrase,
  onDismiss,
  onImported,
}) => {
  const { t, language } = useTranslation();
  const f = useImportBackupForm(hasVaultPassphrase, onDismiss, onImported);
  const canInspect = Boolean(f.filePath) && (!f.needsPassphrase || f.useVaultPass || f.passphrase.trim().length > 0);
  const canImport = Boolean(f.inspectRes) && (f.importAccounts || f.importBYOK);

  return (
    <StudioDialogScaffold
      title={t('backupImportTitle')}
      subtitle={t('backupImportSubtitle')}
      icon={<FileKey2 size={18} />}
      maxWidth={600}
      onDismiss={onDismiss}
      actions={
        <>
          <StudioButton variant="outlined" size="sm" disabled={f.isInspecting || f.isImporting} onClick={onDismiss}>
            {t('commonCancel')}
          </StudioButton>
          {!f.inspectRes ? (
            <StudioButton size="sm" disabled={!canInspect} loading={f.isInspecting} onClick={() => void f.handleInspect()}>
              {f.isInspecting
                ? t('backupImportInspecting')
                : f.needsPassphrase
                  ? t('backupImportDecryptBtn')
                  : t('backupImportInspectBtn')}
            </StudioButton>
          ) : (
            <StudioButton size="sm" disabled={!canImport} loading={f.isImporting} onClick={() => void f.handleImport()}>
              {f.isImporting ? t('backupImporting') : t('backupImportSubmit')}
            </StudioButton>
          )}
        </>
      }
    >
      <div className="flex flex-col gap-3.5 py-1">
        <div className="flex items-center gap-2">
          <StudioTextField
            surface="card"
            className="flex-1"
            value={f.filePath}
            onValueChange={(v) => { f.setFilePath(v); f.setInspectRes(null); f.setNeedsPassphrase(false); }}
            placeholder={t('backupImportFilePlaceholder')}
          />
          <StudioButton variant="outlined" size="sm" icon={<FolderOpen size={14} />} onClick={() => void f.handlePickFile()}>
            {t('backupImportPickFile')}
          </StudioButton>
        </div>

        {f.needsPassphrase && !f.inspectRes && <ImportPasswordFields form={f} hasVaultPassphrase={hasVaultPassphrase} />}

        {f.inspectRes && (
          <ImportPreviewSection
            inspect={f.inspectRes}
            language={language}
            importAccounts={f.importAccounts}
            onImportAccountsChange={f.setImportAccounts}
            importBYOK={f.importBYOK}
            onImportBYOKChange={f.setImportBYOK}
            applyTombstones={f.applyTombstones}
            onApplyTombstonesChange={f.setApplyTombstones}
            includeProxy={f.includeProxy}
            onIncludeProxyChange={f.setIncludeProxy}
            includeBrowser={f.includeBrowser}
            onIncludeBrowserChange={f.setIncludeBrowser}
          />
        )}

        {f.errorMsg && <StudioInlineAlert variant="error" compact>{f.errorMsg}</StudioInlineAlert>}
      </div>
    </StudioDialogScaffold>
  );
};

function ImportPasswordFields({ form: f, hasVaultPassphrase }: {
  form: ReturnType<typeof useImportBackupForm>;
  hasVaultPassphrase: boolean;
}) {
  const { t } = useTranslation();
  return (
    <>
      {!f.errorMsg && (
        <StudioInlineAlert variant="info" compact>{t('backupImportNeedPassPrompt')}</StudioInlineAlert>
      )}
      {hasVaultPassphrase && (
        <StudioSwitch
          size="sm"
          checked={f.useVaultPass}
          onCheckedChange={(v) => { f.setUseVaultPass(v); f.setInspectRes(null); }}
          label={<span className="text-xs font-medium text-[var(--studio-text-primary)]">{t('backupImportUseVaultPass')}</span>}
        />
      )}
      {!f.useVaultPass && (
        <div className="flex flex-col gap-1">
          <label className="text-xs font-semibold text-[var(--studio-text-primary)]">{t('backupImportPassLabel')}</label>
          <StudioTextField
            passwordToggle
            surface="card"
            value={f.passphrase}
            onValueChange={(v) => { f.setPassphrase(v); f.setInspectRes(null); }}
            placeholder={t('backupImportPassPlaceholder')}
          />
        </div>
      )}
    </>
  );
}

interface ImportPreviewSectionProps {
  inspect: EncryptedBackupInspectResult;
  language: string;
  importAccounts: boolean;
  onImportAccountsChange: (v: boolean) => void;
  importBYOK: boolean;
  onImportBYOKChange: (v: boolean) => void;
  applyTombstones: boolean;
  onApplyTombstonesChange: (v: boolean) => void;
  includeProxy: boolean;
  onIncludeProxyChange: (v: boolean) => void;
  includeBrowser: boolean;
  onIncludeBrowserChange: (v: boolean) => void;
}

const ImportPreviewSection: React.FC<ImportPreviewSectionProps> = ({
  inspect,
  language,
  importAccounts,
  onImportAccountsChange,
  importBYOK,
  onImportBYOKChange,
  applyTombstones,
  onApplyTombstonesChange,
  includeProxy,
  onIncludeProxyChange,
  includeBrowser, onIncludeBrowserChange,
}) => {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-3">
      <div
        className="rounded-xl border p-3 text-xs flex flex-col gap-2"
        style={{
          backgroundColor: 'var(--md-sys-color-surface-container-low)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
        }}
      >
        <div className="text-[11px] text-[var(--studio-text-tertiary)]">
          {t('backupImportMeta', {
            machine: inspect.source_machine || 'Studio',
            time: formatSyncTimestamp(inspect.created_at, language),
            size: formatSyncBytes(inspect.size_bytes),
            mode: inspect.encrypted ? t('backupEncryptedBadge') : t('backupPlaintextBadge'),
          })}
        </div>
        {inspect.has_accounts && (
          <StudioCheckbox
            checked={importAccounts}
            onCheckedChange={onImportAccountsChange}
            label={t('backupImportAccountChanges', {
              name: t('backupScopeAccountsTitle'),
              added: inspect.accounts_added.toLocaleString(language),
              updated: inspect.accounts_updated.toLocaleString(language),
            })}
          />
        )}
        {inspect.has_byok && (
          <StudioCheckbox
            checked={importBYOK}
            onCheckedChange={onImportBYOKChange}
            label={`${t('backupScopeByokTitle')} (${inspect.byok.providers_remote} / ${inspect.byok.variants_remote || inspect.byok.bindings_remote})`}
          />
        )}
        {importAccounts && inspect.accounts_tombstoned > 0 && (
          <StudioSwitch
            size="sm"
            checked={applyTombstones}
            onCheckedChange={onApplyTombstonesChange}
            label={<span className="text-xs text-[var(--studio-text-secondary)]">{t('backupImportApplyTombstones')}</span>}
          />
        )}
        {importAccounts && (
          <StudioSwitch
            size="sm"
            checked={includeProxy}
            onCheckedChange={onIncludeProxyChange}
            label={<span className="text-xs text-[var(--studio-text-secondary)]">{t('backupImportIncludeProxy')}</span>}
          />
        )}
        {importAccounts && inspect.browser_count > 0 && (
          <>
            <StudioSwitch size="sm" checked={includeBrowser} onCheckedChange={onIncludeBrowserChange}
              label={<span className="text-xs text-[var(--studio-text-secondary)]">{t('backupBrowserRestore', { count: inspect.browser_count })}</span>} />
            {includeBrowser && <p className="text-[11px] text-[var(--studio-text-secondary)]">{t('backupBrowserRestoreHint')}</p>}
          </>
        )}
      </div>
      {inspect.warnings.map((warning, i) => <StudioInlineAlert key={i} variant="warning" compact>{warning}</StudioInlineAlert>)}

      {inspect.accounts.length > 0 && (
        <ImportAccountDiffs accounts={inspect.accounts} includeBrowser={importAccounts && includeBrowser} />
      )}
    </div>
  );
};

function ImportAccountDiffs({ accounts, includeBrowser }: {
  accounts: EncryptedBackupInspectResult['accounts'];
  includeBrowser: boolean;
}) {
  const { t } = useTranslation();
  const isPrivacyMode = usePrivacyStore((s) => s.isPrivacyMode);
  return (
    <div
      className="max-h-48 overflow-y-auto rounded-xl border divide-y"
      style={{
        backgroundColor: 'var(--md-sys-color-surface)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
      }}
    >
      {accounts.map((acc) => {
        const browserAction = includeBrowser && acc.browser_action;
        const onlyBrowser = acc.action === 'up_to_date' && browserAction;
        const badge = getSyncActionBadgeMeta(onlyBrowser || acc.action);
        const displayEmail = isPrivacyMode ? maskEmail(acc.email) : acc.email;
        return (
          <div key={acc.account_key || acc.email} className="flex items-center justify-between gap-3 px-3 py-2 text-xs">
            <div className="min-w-0">
              <div className="font-medium text-[var(--studio-text-primary)] truncate">{displayEmail}</div>
              {acc.detail && !onlyBrowser && (
                <div className="text-[11px] text-[var(--studio-text-tertiary)] truncate">{acc.detail}</div>
              )}
              {browserAction && (
                <div className="text-[11px] text-[var(--studio-text-secondary)]">
                  {t('backupBrowserToggle')} · {t(getSyncActionBadgeMeta(browserAction).labelKey)}
                  {acc.browser_needs_confirmation && ` · ${t('backupBrowserReview')}`}
                </div>
              )}
            </div>
            <StatusBadge variant={badge.variant} label={t(badge.labelKey)} size="sm" />
          </div>
        );
      })}
    </div>
  );
}
