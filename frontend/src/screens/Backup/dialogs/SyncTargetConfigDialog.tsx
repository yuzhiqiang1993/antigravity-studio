import React, { useState } from 'react';
import { Lock, LockOpen, ShieldCheck } from 'lucide-react';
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
  backendToStorageTab,
  DEFAULT_SCOPE,
  DEFAULT_SYNC_FOLDER_NAME,
  ensureLocalBackupFolder,
  findPreset,
  findPresetForBackend,
  formatGitDisplayName,
  isGitBackend,
  normalizeBackendKind,
  SYNC_STORAGE_PRESETS,
  type SyncBackendKind,
  type SyncStorageTab,
} from '../lib/syncPresets';
import { BackendFieldsSection } from './SyncBackendFields';

interface SyncTargetConfigDialogProps {
  status: SyncTargetStatus | null;
  initialBackend?: SyncBackendKind;
  onDismiss: () => void;
  onSaved: (next: SyncTargetStatus) => void;
}

interface InitialTargetForm {
  backend: SyncBackendKind;
  presetId: string;
  displayName: string;
  repo: string;
  branch: string;
  endpoint: string;
  localPath: string;
  bucket: string;
  region: string;
  prefix: string;
  pathStyle: boolean;
  username: string;
  preferDirect: boolean;
  enableEncryption: boolean;
}

function buildInitialTargetForm(status: SyncTargetStatus | null, preferredBackend?: SyncBackendKind): InitialTargetForm {
  const cfg = status?.config;
  const savedBackend = normalizeBackendKind(cfg?.backend);
  const backend = preferredBackend ?? savedBackend;
  const saved = Boolean(status?.configured && backend === savedBackend);
  const preset = findPresetForBackend(backend, saved ? cfg?.preset || '' : '');
  return {
    backend,
    presetId: preset.id,
    displayName: (saved && cfg?.display_name) || '',
    repo: saved ? cfg?.repo || '' : '',
    branch: saved ? cfg?.branch || '' : '',
    endpoint: (saved && cfg?.endpoint) || (backend === 's3' || backend === 'webdav' ? preset.endpointOrPath : ''),
    localPath: (saved && cfg?.local_path) || (backend === 'local' ? preset.endpointOrPath : ''),
    bucket: saved ? cfg?.bucket || '' : '',
    region: (saved && cfg?.region) || preset.region || '',
    prefix: (saved && cfg?.prefix) || DEFAULT_SYNC_FOLDER_NAME,
    pathStyle: saved ? (cfg?.path_style ?? (preset.pathStyle ?? true)) : (preset.pathStyle ?? true),
    username: saved ? cfg?.username || '' : '',
    preferDirect: saved && cfg ? cfg.network_mode !== 'follow_studio' : preset.preferDirect,
    enableEncryption: saved && cfg ? cfg.encryption_mode !== 'none' : true,
  };
}

function useTargetSubmission(buildRequest: () => SyncTargetSaveRequest, onSaved: SyncTargetConfigDialogProps['onSaved']) {
  const { t } = useTranslation();
  const [isTesting, setIsTesting] = useState(false);
  const [isSaving, setIsSaving] = useState(false);
  const [testNotice, setTestNotice] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const clearNotice = () => {
    setErrorMsg(null);
    setTestNotice(null);
  };
  const handleTest = async () => {
    setIsTesting(true);
    clearNotice();
    try {
      const res = await StudioApi.testSyncTargetConfig(buildRequest());
      setTestNotice(t('backupTestSuccess', { ms: res.latency_ms, message: res.message || '' }));
    } catch (err: unknown) {
      setErrorMsg(readErrorMessage(err) || t('commonError'));
    } finally {
      setIsTesting(false);
    }
  };

  const handleSave = async () => {
    setIsSaving(true);
    clearNotice();
    try {
      onSaved(await StudioApi.saveSyncTargetConfig(buildRequest()));
    } catch (err: unknown) {
      setErrorMsg(t('backupConfigFailed', { error: readErrorMessage(err) || t('commonError') }));
    } finally {
      setIsSaving(false);
    }
  };

  return { isTesting, isSaving, testNotice, setTestNotice, errorMsg, clearNotice, handleTest, handleSave };
}

function useSyncTargetForm(
  status: SyncTargetStatus | null,
  preferredBackend: SyncBackendKind | undefined,
  onSaved: (next: SyncTargetStatus) => void,
) {
  const { s } = useTranslation();
  const [init] = useState(() => buildInitialTargetForm(status, preferredBackend));

  const [backend, setBackend] = useState<SyncBackendKind>(init.backend);
  const [presetId, setPresetId] = useState(init.presetId);
  const [displayName, setDisplayName] = useState(init.displayName);
  const [repo, setRepo] = useState(init.repo);
  const [branch, setBranch] = useState(init.branch);
  const [endpoint, setEndpoint] = useState(init.endpoint);
  const [localPath, setLocalPath] = useState(init.localPath);
  const [bucket, setBucket] = useState(init.bucket);
  const [region, setRegion] = useState(init.region);
  const [prefix, setPrefix] = useState(init.prefix);
  const [pathStyle, setPathStyle] = useState(init.pathStyle);
  const [webDAVCompatibility, setWebDAVCompatibility] = useState(
    init.backend === 'webdav' && (status?.config?.webdav_compatibility ?? init.presetId === 'nas'),
  );
  const [username, setUsername] = useState(init.username);
  const [secret, setSecret] = useState('');
  const [enableEncryption, setEnableEncryption] = useState(init.enableEncryption);
  const [passphrase, setPassphrase] = useState('');
  const [changePassphrase, setChangePassphrase] = useState(false);
  const [preferDirect, setPreferDirect] = useState(init.preferDirect);
  const savedBackend = status?.config?.backend ? normalizeBackendKind(status.config.backend) : null;
  const hasSavedSecret = Boolean(status?.has_secret && savedBackend === backend);
  const hasSavedPass = Boolean(status?.has_passphrase);
  const storageTab = backendToStorageTab(backend);
  const preset = findPresetForBackend(backend, presetId);

  const buildRequest = (): SyncTargetSaveRequest => ({
    config: {
      backend,
      preset: presetId,
      display_name: isGitBackend(backend)
        ? formatGitDisplayName(backend, repo, s)
        : displayName.trim() || s[preset.nameKey],
      local_path: backend === 'local' ? localPath.trim() : '',
      endpoint: backend === 's3' || backend === 'webdav' ? endpoint.trim() : '',
      repo: isGitBackend(backend) ? repo.trim() : '',
      branch: isGitBackend(backend) ? branch.trim() : '',
      bucket: backend === 's3' ? bucket.trim() : '',
      region: backend === 's3' ? region.trim() : '',
      prefix: backend === 's3' || isGitBackend(backend) ? prefix.trim() : '',
      path_style: backend === 's3' ? pathStyle : false,
      webdav_compatibility: backend === 'webdav' ? webDAVCompatibility : undefined,
      username: backend === 's3' || backend === 'webdav' ? username.trim() : '',
      network_mode: preferDirect ? 'direct' : 'follow_studio',
      encryption_mode: enableEncryption ? 'encrypted' : 'none',
      scope: status?.config?.scope ?? DEFAULT_SCOPE,
    },
    secret: secret.trim() || undefined,
    keep_existing_secret: !secret.trim() && hasSavedSecret,
    passphrase: enableEncryption ? (passphrase.trim() || undefined) : undefined,
    keep_existing_passphrase: enableEncryption && !passphrase.trim() && hasSavedPass && !changePassphrase,
    change_passphrase: enableEncryption && changePassphrase && hasSavedPass,
    test_connection: true,
  });

  const submission = useTargetSubmission(buildRequest, onSaved);

  const applyPresetValues = (nextTab: SyncStorageTab, id: string) => {
    const hit = findPreset(nextTab, id) ?? SYNC_STORAGE_PRESETS[nextTab][0];
    setBackend(hit.backend);
    setPresetId(hit.id);
    setDisplayName('');
    if (hit.backend === 'local') setLocalPath(hit.endpointOrPath);
    else if (hit.backend === 's3' || hit.backend === 'webdav') setEndpoint(hit.endpointOrPath);
    if (hit.backend === 's3') {
      setPathStyle(hit.pathStyle ?? true);
      setRegion(hit.region ?? '');
    }
    setPreferDirect(hit.preferDirect);
    setWebDAVCompatibility(hit.id === 'nas');
    submission.clearNotice();
  };

  return {
    backend, storageTab, presetId, repo, setRepo, branch, setBranch, endpoint, setEndpoint,
    localPath, setLocalPath, bucket, setBucket, region, setRegion, prefix, setPrefix,
    pathStyle, setPathStyle, username, setUsername, secret, setSecret,
    enableEncryption, setEnableEncryption, passphrase, setPassphrase,
    changePassphrase, setChangePassphrase, preferDirect, setPreferDirect,
    webDAVCompatibility, setWebDAVCompatibility,
    hasSavedSecret, hasSavedPass, ...submission,
    applyStorageTab: (next: SyncStorageTab) => {
      const preferred = savedBackend && backendToStorageTab(savedBackend) === next
        ? findPresetForBackend(savedBackend, status?.config?.preset || '')
        : SYNC_STORAGE_PRESETS[next][0];
      applyPresetValues(next, preferred.id);
    },
    applyPreset: (id: string) => applyPresetValues(storageTab, id),
  };
}

export const SyncTargetConfigDialog: React.FC<SyncTargetConfigDialogProps> = ({
  status,
  initialBackend,
  onDismiss,
  onSaved,
}) => {
  const { t } = useTranslation();
  const f = useSyncTargetForm(status, initialBackend, onSaved);
  const busy = f.isTesting || f.isSaving;
  const presets = SYNC_STORAGE_PRESETS[f.storageTab];

  return (
    <StudioDialogScaffold
      title={t('backupConfigTitle')}
      subtitle={t('backupConfigSubtitle')}
      icon={f.enableEncryption ? <Lock size={18} /> : <LockOpen size={18} />}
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
        <StudioSegmented<SyncStorageTab>
          equalWidth
          value={f.storageTab}
          onChange={f.applyStorageTab}
          options={[
            { value: 'local', label: t('backupBackendLocal') },
            { value: 'git', label: t('backupBackendGit') },
            { value: 's3', label: t('backupBackendS3') },
            { value: 'webdav', label: t('backupBackendWebDAV') },
          ]}
        />

        {presets.length > 1 && (
          <PresetPickerRow tab={f.storageTab} presetId={f.presetId} onSelect={f.applyPreset} />
        )}

        <TargetBackendFields form={f} />
        {f.backend === 'webdav' && (
          <StudioSwitch
            size="sm"
            checked={f.webDAVCompatibility}
            onCheckedChange={(value) => { f.setWebDAVCompatibility(value); f.clearNotice(); }}
            label={<span className="text-xs font-medium text-[var(--studio-text-primary)]">{t('backupWebDAVCompatibility')}</span>}
            description={<span className="text-[11px] text-[var(--studio-text-tertiary)]">{t('backupWebDAVCompatibilityDesc')}</span>}
          />
        )}

        <EncryptionSection
          enableEncryption={f.enableEncryption}
          onEnableEncryptionChange={(v) => { f.setEnableEncryption(v); f.setTestNotice(null); }}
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

function TargetBackendFields({ form: f }: { form: ReturnType<typeof useSyncTargetForm> }) {
  const { t } = useTranslation();
  const handlePickLocalDir = async () => {
    const picked = await StudioApi.pickSyncLocalDirectory(t('backupFieldLocalPath'));
    if (picked) {
      f.setLocalPath(ensureLocalBackupFolder(picked));
      f.setTestNotice(null);
    }
  };

  return (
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
  );
}

const PresetPickerRow: React.FC<{ tab: SyncStorageTab; presetId: string; onSelect: (id: string) => void }> = ({
  tab,
  presetId,
  onSelect,
}) => {
  const { t } = useTranslation();
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      <span className="text-[11px] font-medium text-[var(--studio-text-tertiary)] mr-1">
        {t('backupPresetLabel')}
      </span>
      {SYNC_STORAGE_PRESETS[tab].map((preset) => {
        const active = preset.id === presetId;
        return (
          <button
            key={preset.id}
            type="button"
            onClick={() => onSelect(preset.id)}
            className="rounded-lg border px-2.5 py-1 text-xs font-medium cursor-pointer transition-[background-color,border-color,color] duration-150"
            style={{
              backgroundColor: active ? 'var(--md-sys-color-primary-container)' : 'var(--md-sys-color-surface-container-low)',
              borderColor: active
                ? 'color-mix(in srgb, var(--md-sys-color-primary) 75%, transparent)'
                : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
              color: active ? 'var(--md-sys-color-on-primary-container)' : 'var(--studio-text-secondary)',
            }}
          >
            {t(preset.nameKey)}
          </button>
        );
      })}
    </div>
  );
};

const EncryptionSection: React.FC<{
  enableEncryption: boolean;
  onEnableEncryptionChange: (v: boolean) => void;
  passphrase: string;
  onPassphraseChange: (v: string) => void;
  hasSavedPass: boolean;
  changePassphrase: boolean;
  onChangePassphraseToggle: (v: boolean) => void;
}> = ({
  enableEncryption,
  onEnableEncryptionChange,
  passphrase,
  onPassphraseChange,
  hasSavedPass,
  changePassphrase,
  onChangePassphraseToggle,
}) => {
  const { t } = useTranslation();
  return (
    <div
      className="flex flex-col gap-2.5 rounded-xl border px-3.5 py-3"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container-low) 85%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)',
      }}
    >
      <StudioSwitch
        size="sm"
        checked={enableEncryption}
        onCheckedChange={onEnableEncryptionChange}
        label={<span className="text-xs font-semibold text-[var(--studio-text-primary)]">{t('backupEnableEncryptionToggle')}</span>}
        description={<span className="text-[11px] text-[var(--studio-text-tertiary)]">{t('backupEnableEncryptionDesc')}</span>}
      />

      {enableEncryption ? (
        <div className="flex flex-col gap-1.5 pt-1">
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
              className="mt-0.5"
              checked={changePassphrase}
              onCheckedChange={onChangePassphraseToggle}
              label={<span className="text-xs text-[var(--studio-text-secondary)]">{t('backupChangePassphraseToggle')}</span>}
            />
          )}
        </div>
      ) : (
        <StudioInlineAlert variant="warning" compact>
          {t('backupPlaintextWarning')}
        </StudioInlineAlert>
      )}
    </div>
  );
};
