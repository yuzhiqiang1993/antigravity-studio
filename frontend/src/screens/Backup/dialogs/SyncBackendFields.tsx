import React from 'react';
import { ExternalLink, FolderOpen } from 'lucide-react';
import { StudioTextField } from '../../../components/ui/StudioTextField';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioApi } from '../../../ipc/bindings';
import { useTranslation } from '../../../i18n';
import {
  DEFAULT_SYNC_FOLDER_NAME,
  GITEE_CREATE_PAT_URL,
  GITEE_NEW_REPO_URL,
  GITHUB_CREATE_PAT_URL,
  GITHUB_NEW_REPO_URL,
  isGitBackend,
  type SyncBackendKind,
} from '../lib/syncPresets';

interface BackendFieldsSectionProps {
  backend: SyncBackendKind;
  repo: string;
  onRepoChange: (v: string) => void;
  branch: string;
  onBranchChange: (v: string) => void;
  endpoint: string;
  onEndpointChange: (v: string) => void;
  localPath: string;
  onLocalPathChange: (v: string) => void;
  onPickLocalDir: () => void;
  bucket: string;
  onBucketChange: (v: string) => void;
  region: string;
  onRegionChange: (v: string) => void;
  prefix: string;
  onPrefixChange: (v: string) => void;
  pathStyle: boolean;
  onPathStyleChange: (v: boolean) => void;
  username: string;
  onUsernameChange: (v: string) => void;
  secret: string;
  onSecretChange: (v: string) => void;
  hasSavedSecret: boolean;
  preferDirect: boolean;
  onPreferDirectChange: (v: boolean) => void;
}

export const BackendFieldsSection: React.FC<BackendFieldsSectionProps> = (props) => {
  if (props.backend === 'local') {
    return <LocalBackendFields localPath={props.localPath} onLocalPathChange={props.onLocalPathChange} onPickLocalDir={props.onPickLocalDir} />;
  }
  if (isGitBackend(props.backend)) {
    return (
      <GitRepoBackendFields
        provider={props.backend}
        repo={props.repo}
        onRepoChange={props.onRepoChange}
        branch={props.branch}
        onBranchChange={props.onBranchChange}
        prefix={props.prefix}
        onPrefixChange={props.onPrefixChange}
        secret={props.secret}
        onSecretChange={props.onSecretChange}
        hasSavedSecret={props.hasSavedSecret}
        preferDirect={props.preferDirect}
        onPreferDirectChange={props.onPreferDirectChange}
      />
    );
  }
  return <RemoteObjectBackendFields {...props} />;
};

const LocalBackendFields: React.FC<{
  localPath: string;
  onLocalPathChange: (v: string) => void;
  onPickLocalDir: () => void;
}> = ({ localPath, onLocalPathChange, onPickLocalDir }) => {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-1.5">
      <label className="text-xs font-semibold text-[var(--studio-text-primary)]">{t('backupFieldLocalPath')}</label>
      <div className="flex items-center gap-2">
        <StudioTextField
          surface="card"
          className="flex-1"
          value={localPath}
          onValueChange={onLocalPathChange}
          placeholder={`~/Sync/${DEFAULT_SYNC_FOLDER_NAME}`}
        />
        <StudioButton variant="outlined" size="sm" icon={<FolderOpen size={14} />} onClick={onPickLocalDir}>
          {t('backupPickFolder')}
        </StudioButton>
      </div>
      <p className="text-[11px] text-[var(--studio-text-tertiary)] leading-relaxed">
        {t('backupFieldLocalPathHint')}
      </p>
    </div>
  );
};

const GitRepoBackendFields: React.FC<{
  provider: 'github' | 'gitee';
  repo: string;
  onRepoChange: (v: string) => void;
  branch: string;
  onBranchChange: (v: string) => void;
  prefix: string;
  onPrefixChange: (v: string) => void;
  secret: string;
  onSecretChange: (v: string) => void;
  hasSavedSecret: boolean;
  preferDirect: boolean;
  onPreferDirectChange: (v: boolean) => void;
}> = ({
  provider, repo, onRepoChange, branch, onBranchChange, prefix, onPrefixChange,
  secret, onSecretChange, hasSavedSecret, preferDirect, onPreferDirectChange,
}) => {
  const { t } = useTranslation();
  const isGitee = provider === 'gitee';
  const newRepoURL = isGitee ? GITEE_NEW_REPO_URL : GITHUB_NEW_REPO_URL;
  const createTokenURL = isGitee ? GITEE_CREATE_PAT_URL : GITHUB_CREATE_PAT_URL;

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-col gap-1">
        <div className="flex items-center justify-between gap-2">
          <label className="text-xs font-semibold text-[var(--studio-text-primary)]">{t('backupFieldGitHubRepo')}</label>
          <button
            type="button"
            onClick={() => void StudioApi.openExternalURL(newRepoURL)}
            className="inline-flex items-center gap-1 text-[11px] font-medium text-[var(--studio-text-accent)] hover:underline cursor-pointer"
          >
            <span>{t('backupFieldGitHubCreateRepo')}</span>
            <ExternalLink size={11} />
          </button>
        </div>
        <StudioTextField
          surface="card"
          value={repo}
          onValueChange={onRepoChange}
          placeholder={t('backupFieldGitHubRepoPlaceholder')}
        />
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
        <div className="flex flex-col gap-1">
          <label className="text-xs font-semibold text-[var(--studio-text-primary)]">{t('backupFieldGitHubBranch')}</label>
          <StudioTextField
            surface="card"
            value={branch}
            onValueChange={onBranchChange}
            placeholder={t(isGitee ? 'backupFieldGiteeBranchPlaceholder' : 'backupFieldGitHubBranchPlaceholder')}
          />
        </div>
        <div className="flex flex-col gap-1">
          <label className="text-xs font-semibold text-[var(--studio-text-primary)]">{t('backupFieldPrefix')}</label>
          <StudioTextField
            surface="card"
            value={prefix}
            onValueChange={onPrefixChange}
            placeholder={t('backupFieldPrefixPlaceholder')}
          />
        </div>
      </div>

      <div className="flex flex-col gap-1">
        <div className="flex items-center justify-between gap-2">
          <label className="text-xs font-semibold text-[var(--studio-text-primary)]">
            {t(isGitee ? 'backupFieldGiteeToken' : 'backupFieldGitHubToken')}
          </label>
          <button
            type="button"
            onClick={() => void StudioApi.openExternalURL(createTokenURL)}
            className="inline-flex items-center gap-1 text-[11px] font-medium text-[var(--studio-text-accent)] hover:underline cursor-pointer"
          >
            <span>{t(isGitee ? 'backupFieldGiteeCreateToken' : 'backupFieldGitHubCreateToken')}</span>
            <ExternalLink size={11} />
          </button>
        </div>
        <StudioTextField
          passwordToggle
          surface="card"
          value={secret}
          onValueChange={onSecretChange}
          placeholder={
            hasSavedSecret
              ? t('backupFieldSecretSavedPlaceholder')
              : t(isGitee ? 'backupFieldGiteeTokenPlaceholder' : 'backupFieldGitHubTokenPlaceholder')
          }
        />
        <p className="text-[11px] text-[var(--studio-text-tertiary)] leading-relaxed">
          {t(isGitee ? 'backupFieldGiteeTokenHint' : 'backupFieldGitHubTokenHint')}
        </p>
      </div>

      <StudioSwitch
        size="sm"
        checked={preferDirect}
        onCheckedChange={onPreferDirectChange}
        label={<span className="text-xs font-medium text-[var(--studio-text-primary)]">{t('backupNetworkDirectLabel')}</span>}
        description={<span className="text-[11px] text-[var(--studio-text-tertiary)]">{t('backupNetworkDirectDesc')}</span>}
      />
    </div>
  );
};

const RemoteObjectBackendFields: React.FC<BackendFieldsSectionProps> = (props) => {
  const { t } = useTranslation();
  const isS3 = props.backend === 's3';
  return (
    <div className="flex flex-col gap-3">
      <div className={isS3 ? 'grid grid-cols-1 sm:grid-cols-2 gap-2.5' : 'flex flex-col gap-1.5'}>
        <div className="flex flex-col gap-1">
          <label className="text-xs font-semibold text-[var(--studio-text-primary)]">
            {isS3 ? t('backupFieldEndpointS3') : t('backupFieldEndpointWebDAV')}
          </label>
          <StudioTextField surface="card" value={props.endpoint} onValueChange={props.onEndpointChange} />
          {!isS3 && (
            <p className="text-[11px] text-[var(--studio-text-tertiary)] leading-relaxed">
              {t('backupFieldWebDAVHint')}
            </p>
          )}
        </div>
        {isS3 && (
          <div className="flex flex-col gap-1">
            <label className="text-xs font-semibold text-[var(--studio-text-primary)]">{t('backupFieldBucket')}</label>
            <StudioTextField surface="card" value={props.bucket} onValueChange={props.onBucketChange} placeholder="agy-sync-vault" />
          </div>
        )}
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
        <div className="flex flex-col gap-1">
          <label className="text-xs font-semibold text-[var(--studio-text-primary)]">
            {isS3 ? t('backupFieldAccessKey') : t('backupFieldWebDAVUser')}
          </label>
          <StudioTextField surface="card" value={props.username} onValueChange={props.onUsernameChange} />
        </div>
        <div className="flex flex-col gap-1">
          <label className="text-xs font-semibold text-[var(--studio-text-primary)]">
            {isS3 ? t('backupFieldSecretKey') : t('backupFieldWebDAVPass')}
          </label>
          <StudioTextField
            passwordToggle
            surface="card"
            value={props.secret}
            onValueChange={props.onSecretChange}
            placeholder={props.hasSavedSecret ? t('backupFieldSecretSavedPlaceholder') : ''}
          />
        </div>
      </div>

      {isS3 && (
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
          <div className="flex flex-col gap-1">
            <label className="text-xs font-semibold text-[var(--studio-text-primary)]">{t('backupFieldRegion')}</label>
            <StudioTextField surface="card" value={props.region} onValueChange={props.onRegionChange} placeholder={t('backupFieldRegionPlaceholder')} />
          </div>
          <div className="flex flex-col gap-1">
            <label className="text-xs font-semibold text-[var(--studio-text-primary)]">{t('backupFieldPrefix')}</label>
            <StudioTextField surface="card" value={props.prefix} onValueChange={props.onPrefixChange} placeholder={t('backupFieldPrefixPlaceholder')} />
          </div>
        </div>
      )}

      {isS3 && (
        <StudioSwitch
          size="sm"
          checked={props.pathStyle}
          onCheckedChange={props.onPathStyleChange}
          label={<span className="text-xs text-[var(--studio-text-secondary)]">{t('backupFieldPathStyle')}</span>}
        />
      )}

      <StudioSwitch
        size="sm"
        checked={props.preferDirect}
        onCheckedChange={props.onPreferDirectChange}
        label={<span className="text-xs font-medium text-[var(--studio-text-primary)]">{t('backupNetworkDirectLabel')}</span>}
        description={<span className="text-[11px] text-[var(--studio-text-tertiary)]">{t('backupNetworkDirectDesc')}</span>}
      />
    </div>
  );
};
