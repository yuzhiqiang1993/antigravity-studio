import React, { useState } from 'react';
import { Lock, ShieldCheck } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import { StudioTextField } from '../../../components/ui/StudioTextField';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioInlineAlert } from '../../../components/ui/StudioInlineAlert';
import { StudioApi } from '../../../ipc/bindings';
import { useTranslation } from '../../../i18n';
import { readErrorMessage } from '../../../utils/errorMessage';
import type { SyncTargetSaveRequest, SyncTargetStatus } from '../../../types/ipc';
import {
  findPreset,
  normalizeBackendKind,
  SYNC_STORAGE_PRESETS,
  type SyncBackendKind,
} from '../lib/syncPresets';
import { BackendFieldsSection } from './SyncBackendFields';

interface SyncTargetConfigDialogProps {
  status: SyncTargetStatus | null;
  onDismiss: () => void;
  onSaved: (next: SyncTargetStatus) => void;
}

function useSyncTargetForm(status: SyncTargetStatus | null, onSaved: (next: SyncTargetStatus) => void) {
  const { t } = useTranslation();
  const initialCfg = status?.config;
  const initialBackend = normalizeBackendKind(initialCfg?.backend);
  const defaultPreset = findPreset(initialBackend, initialCfg?.preset || '') ?? SYNC_STORAGE_PRESETS[initialBackend][0];

  const [backend, setBackend] = useState<SyncBackendKind>(initialBackend);
  const [presetId, setPresetId] = useState(defaultPreset.id);
  const [displayName, setDisplayName] = useState(initialCfg?.display_name || defaultPreset.name);
  const [repo, setRepo] = useState(initialCfg?.repo || '');
  const [branch, setBranch] = useState(initialCfg?.branch || '');
  const [endpoint, setEndpoint] = useState(
    initialCfg?.endpoint || (initialBackend === 's3' || initialBackend === 'webdav' ? defaultPreset.endpointOrPath : ''),
  );
  const [localPath, setLocalPath] = useState(initialCfg?.local_path || (initialBackend === 'local' ? defaultPreset.endpointOrPath : ''));
  const [bucket, setBucket] = useState(initialCfg?.bucket || '');
  const [region, setRegion] = useState(initialCfg?.region || defaultPreset.region || '');
  const [prefix, setPrefix] = useState(initialCfg?.prefix || 'antigravity-studio');
  const [pathStyle, setPathStyle] = useState(initialCfg?.path_style ?? (defaultPreset.pathStyle ?? true));
  const [username, setUsername] = useState(initialCfg?.username || '');
  const [secret, setSecret] = useState('');
  const [passphrase, setPassphrase] = useState('');
  const [changePassphrase, setChangePassphrase] = useState(false);
  const [preferDirect, setPreferDirect] = useState(
    initialCfg ? initialCfg.network_mode !== 'follow_studio' : defaultPreset.preferDirect,
  );
  const [isTesting, setIsTesting] = useState(false);
  const [isSaving, setIsSaving] = useState(false);
  const [testNotice, setTestNotice] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const hasSavedSecret = Boolean(status?.has_secret);
  const hasSavedPass = Boolean(status?.has_passphrase);

  const applyPresetValues = (nextBackend: SyncBackendKind, id: string) => {
    const hit = findPreset(nextBackend, id) ?? SYNC_STORAGE_PRESETS[nextBackend][0];
    setPresetId(hit.id);
    setDisplayName(hit.name);
    if (nextBackend === 'local') setLocalPath(hit.endpointOrPath);
    else if (nextBackend === 's3' || nextBackend === 'webdav') setEndpoint(hit.endpointOrPath);
    if (nextBackend === 's3') {
      setPathStyle(hit.pathStyle ?? true);
      setRegion(hit.region ?? '');
    }
    setPreferDirect(hit.preferDirect);
    setTestNotice(null);
    setErrorMsg(null);
  };

  const buildRequest = (testConn: boolean): SyncTargetSaveRequest => ({
    config: {
      backend,
      preset: presetId,
      display_name: backend === 'github'
        ? (repo.trim() ? `GitHub · ${repo.trim().replace(/^https?:\/\/github\.com\//, '').replace(/\.git$/, '')}` : 'GitHub 私有仓库')
        : displayName.trim() || findPreset(backend, presetId)?.name || backend.toUpperCase(),
      local_path: backend === 'local' ? localPath.trim() : '',
      endpoint: backend === 's3' || backend === 'webdav' ? endpoint.trim() : '',
      repo: backend === 'github' ? repo.trim() : '',
      branch: backend === 'github' ? branch.trim() : '',
      bucket: backend === 's3' ? bucket.trim() : '',
      region: backend === 's3' ? region.trim() : '',
      prefix: backend === 's3' || backend === 'github' ? prefix.trim() : '',
      path_style: backend === 's3' ? pathStyle : false,
      username: backend === 's3' || backend === 'webdav' ? username.trim() : '',
      network_mode: preferDirect ? 'direct' : 'follow_studio',
      scope: status?.config?.scope ?? { accounts: true, byok: true, include_account_proxy: false },
    },
    secret: secret.trim() || undefined,
    keep_existing_secret: !secret.trim() && hasSavedSecret,
    passphrase: passphrase.trim() || undefined,
    keep_existing_passphrase: !passphrase.trim() && hasSavedPass && !changePassphrase,
    change_passphrase: changePassphrase && hasSavedPass,
    test_connection: testConn,
  });

  const handleTest = async () => {
    setIsTesting(true);
    setErrorMsg(null);
    setTestNotice(null);
    try {
      const res = await StudioApi.testSyncTargetConfig(buildRequest(true));
      setTestNotice(t('backupTestSuccess', { ms: res.latency_ms, message: res.message || '' }));
    } catch (err: unknown) {
      setErrorMsg(readErrorMessage(err) || t('commonError'));
    } finally {
      setIsTesting(false);
    }
  };

  const handleSave = async () => {
    setIsSaving(true);
    setErrorMsg(null);
    setTestNotice(null);
    try {
      onSaved(await StudioApi.saveSyncTargetConfig(buildRequest(true)));
    } catch (err: unknown) {
      setErrorMsg(t('backupConfigFailed', { error: readErrorMessage(err) || t('commonError') }));
    } finally {
      setIsSaving(false);
    }
  };

  return {
    backend, presetId, repo, setRepo, branch, setBranch, endpoint, setEndpoint,
    localPath, setLocalPath, bucket, setBucket, region, setRegion, prefix, setPrefix,
    pathStyle, setPathStyle, username, setUsername, secret, setSecret,
    passphrase, setPassphrase, changePassphrase, setChangePassphrase,
    preferDirect, setPreferDirect, hasSavedSecret, hasSavedPass,
    isTesting, isSaving, testNotice, setTestNotice, errorMsg,
    applyBackend: (next: SyncBackendKind) => { setBackend(next); applyPresetValues(next, SYNC_STORAGE_PRESETS[next][0].id); },
    applyPreset: (id: string) => applyPresetValues(backend, id),
    handleTest, handleSave,
  };
}

export const SyncTargetConfigDialog: React.FC<SyncTargetConfigDialogProps> = ({
  status,
  onDismiss,
  onSaved,
}) => {
  const { t } = useTranslation();
  const f = useSyncTargetForm(status, onSaved);
  const busy = f.isTesting || f.isSaving;
  const presets = SYNC_STORAGE_PRESETS[f.backend];

  const handlePickLocalDir = async () => {
    const picked = await StudioApi.pickSyncLocalDirectory(t('backupFieldLocalPath'));
    if (picked) {
      f.setLocalPath(picked);
      f.setTestNotice(null);
    }
  };

  return (
    <StudioDialogScaffold
      title={t('backupConfigTitle')}
      subtitle={t('backupConfigSubtitle')}
      icon={<Lock size={18} />}
      maxWidth={580}
      onDismiss={onDismiss}
      actionsClassName="justify-between"
      actions={
        <>
          <StudioButton variant="outlined" size="sm" disabled={busy} loading={f.isTesting} onClick={() => void f.handleTest()}>
            {f.isTesting ? t('backupTestingBtn') : t('backupTestBtn')}
          </StudioButton>
          <div className="flex items-center gap-2">
            <StudioButton variant="outlined" size="sm" disabled={busy} onClick={onDismiss}>
              {t('commonCancel')}
            </StudioButton>
            <StudioButton size="sm" disabled={busy} loading={f.isSaving} onClick={() => void f.handleSave()}>
              {f.isSaving ? t('backupSavingBtn') : t('backupSaveAndTestBtn')}
            </StudioButton>
          </div>
        </>
      }
    >
      <div className="flex flex-col gap-3.5 py-1">
        <StudioSegmented<SyncBackendKind>
          equalWidth
          value={f.backend}
          onChange={f.applyBackend}
          options={[
            { value: 'github', label: t('backupBackendGitHub') },
            { value: 's3', label: t('backupBackendS3') },
            { value: 'webdav', label: t('backupBackendWebDAV') },
            { value: 'local', label: t('backupBackendLocal') },
          ]}
        />

        {presets.length > 1 && (
          <PresetPickerRow backend={f.backend} presetId={f.presetId} onSelect={f.applyPreset} />
        )}

        <BackendFieldsSection
          backend={f.backend}
          repo={f.repo}
          onRepoChange={f.setRepo}
          branch={f.branch}
          onBranchChange={f.setBranch}
          endpoint={f.endpoint}
          onEndpointChange={f.setEndpoint}
          localPath={f.localPath}
          onLocalPathChange={f.setLocalPath}
          onPickLocalDir={() => void handlePickLocalDir()}
          bucket={f.bucket}
          onBucketChange={f.setBucket}
          region={f.region}
          onRegionChange={f.setRegion}
          prefix={f.prefix}
          onPrefixChange={f.setPrefix}
          pathStyle={f.pathStyle}
          onPathStyleChange={f.setPathStyle}
          username={f.username}
          onUsernameChange={f.setUsername}
          secret={f.secret}
          onSecretChange={f.setSecret}
          hasSavedSecret={f.hasSavedSecret}
          preferDirect={f.preferDirect}
          onPreferDirectChange={f.setPreferDirect}
        />

        <PassphraseSection
          passphrase={f.passphrase}
          onPassphraseChange={f.setPassphrase}
          hasSavedPass={f.hasSavedPass}
          changePassphrase={f.changePassphrase}
          onChangePassphraseToggle={f.setChangePassphrase}
        />

        {f.testNotice && <StudioInlineAlert variant="success" compact>{f.testNotice}</StudioInlineAlert>}
        {f.errorMsg && <StudioInlineAlert variant="error" compact>{f.errorMsg}</StudioInlineAlert>}
      </div>
    </StudioDialogScaffold>
  );
};

const PresetPickerRow: React.FC<{ backend: SyncBackendKind; presetId: string; onSelect: (id: string) => void }> = ({
  backend,
  presetId,
  onSelect,
}) => (
  <div className="flex flex-wrap gap-1.5">
    {SYNC_STORAGE_PRESETS[backend].map((preset) => {
      const active = preset.id === presetId;
      return (
        <button
          key={preset.id}
          type="button"
          onClick={() => onSelect(preset.id)}
          className="rounded-lg border px-2.5 py-1 text-xs font-medium cursor-pointer transition-colors"
          style={{
            backgroundColor: active ? 'var(--md-sys-color-primary-container)' : 'var(--md-sys-color-surface-container)',
            borderColor: active
              ? 'var(--md-sys-color-primary)'
              : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)',
            color: active ? 'var(--md-sys-color-on-primary-container)' : 'var(--studio-text-secondary)',
          }}
        >
          {preset.name}
        </button>
      );
    })}
  </div>
);

const PassphraseSection: React.FC<{
  passphrase: string;
  onPassphraseChange: (v: string) => void;
  hasSavedPass: boolean;
  changePassphrase: boolean;
  onChangePassphraseToggle: (v: boolean) => void;
}> = ({ passphrase, onPassphraseChange, hasSavedPass, changePassphrase, onChangePassphraseToggle }) => {
  const { t } = useTranslation();
  return (
    <div
      className="flex flex-col gap-1.5 pt-1 border-t"
      style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 60%, transparent)' }}
    >
      <label className="text-xs font-semibold text-[var(--studio-text-primary)]">{t('backupFieldPassphrase')}</label>
      <StudioTextField
        passwordToggle
        surface="card"
        value={passphrase}
        onValueChange={onPassphraseChange}
        placeholder={
          changePassphrase
            ? t('backupNewPassphrasePlaceholder')
            : hasSavedPass
              ? t('backupFieldPassphraseSavedPlaceholder')
              : t('backupFieldPassphrase')
        }
      />
      <p className="text-[11px] text-[var(--studio-text-tertiary)] flex items-center gap-1.5">
        <ShieldCheck size={12} className="shrink-0 text-[var(--studio-text-accent)]" />
        <span>{t('backupFieldPassphraseHint')}</span>
      </p>
      {hasSavedPass && (
        <StudioSwitch
          size="sm"
          className="mt-1"
          checked={changePassphrase}
          onCheckedChange={onChangePassphraseToggle}
          label={<span className="text-xs text-[var(--studio-text-secondary)]">{t('backupChangePassphraseToggle')}</span>}
        />
      )}
    </div>
  );
};
