import defaults from '../../../studioDefaults.json' with { type: 'json' };
import { BYTES_PER_KIB, BYTES_PER_MIB } from '../../../utils/format';
import type { SyncPreviewResult, SyncScopeConfig, SyncTargetStatus } from '../../../types/ipc';
import type { I18nKey, I18nDictionary } from '../../../i18n/types';
import { normalizeLanguage } from '../../../i18n/language.ts';
import type { StatusBadgeVariant } from '../../../components/ui/StatusBadge';

export const DEFAULT_SCOPE: SyncScopeConfig = {
  accounts: true,
  byok: true,
  include_account_proxy: false,
  include_account_browser: false,
};

export function localBackupCounts(status: SyncTargetStatus | null, preview: SyncPreviewResult | null) {
  return {
    totalAccounts: preview?.accounts.length ?? status?.local_account_count ?? 0,
    providerCount: status?.local_provider_count ?? 0,
    routeCount: status?.local_variant_count || status?.local_binding_count || 0,
  };
}

export type SyncBackendKind = 'local' | 'github' | 'gitee' | 's3' | 'webdav';
export type SyncStorageTab = 'local' | 'git' | 's3' | 'webdav';

export const GITHUB_CREATE_PAT_URL = 'https://github.com/settings/personal-access-tokens/new';
export const GITHUB_NEW_REPO_URL = 'https://github.com/new';
export const GITEE_CREATE_PAT_URL = 'https://gitee.com/profile/personal_access_tokens';
export const GITEE_NEW_REPO_URL = 'https://gitee.com/projects/new';
export const DEFAULT_SYNC_FOLDER_NAME = 'Antigravity-Studio-Backup';

/** 保证本地同步路径统一落在 Antigravity-Studio-Backup 目录内且不重复嵌套。 */
export function ensureLocalBackupFolder(rawPath: string): string {
  const trimmed = rawPath.trim().replace(/[\\/]+$/, '');
  if (!trimmed) return '';
  const lastSep = Math.max(trimmed.lastIndexOf('/'), trimmed.lastIndexOf('\\'));
  const base = lastSep >= 0 ? trimmed.slice(lastSep + 1) : trimmed;
  if (base.toLowerCase() === DEFAULT_SYNC_FOLDER_NAME.toLowerCase()) return trimmed;
  const sep = trimmed.includes('\\') && !trimmed.includes('/') ? '\\' : '/';
  return `${trimmed}${sep}${DEFAULT_SYNC_FOLDER_NAME}`;
}

interface SyncStoragePreset {
  id: string;
  backend: SyncBackendKind;
  nameKey: I18nKey;
  endpointOrPath: string;
  pathStyle?: boolean;
  region?: string;
  preferDirect: boolean;
}

export const SYNC_STORAGE_PRESETS: Record<SyncStorageTab, SyncStoragePreset[]> = {
  git: [
    {
      id: 'github',
      backend: 'github',
      nameKey: 'backupPresetGitHub',
      endpointOrPath: '',
      preferDirect: false,
    },
    {
      id: 'gitee',
      backend: 'gitee',
      nameKey: 'backupPresetGitee',
      endpointOrPath: '',
      preferDirect: true,
    },
  ],
  s3: [
    {
      id: 'r2',
      backend: 's3',
      nameKey: 'backupPresetR2',
      endpointOrPath: 'https://<account_id>.r2.cloudflarestorage.com',
      pathStyle: true,
      region: 'auto',
      preferDirect: false,
    },
    {
      id: 'oss',
      backend: 's3',
      nameKey: 'backupPresetOss',
      endpointOrPath: 'https://oss-cn-hangzhou.aliyuncs.com',
      pathStyle: false,
      region: '',
      preferDirect: true,
    },
    {
      id: 'cos',
      backend: 's3',
      nameKey: 'backupPresetCos',
      endpointOrPath: 'https://cos.ap-shanghai.myqcloud.com',
      pathStyle: false,
      region: '',
      preferDirect: true,
    },
    {
      id: 'minio',
      backend: 's3',
      nameKey: 'backupPresetMinio',
      endpointOrPath: 'http://192.168.1.10:9000',
      pathStyle: true,
      region: 'us-east-1',
      preferDirect: true,
    },
    {
      id: 'aws',
      backend: 's3',
      nameKey: 'backupPresetS3',
      endpointOrPath: 'https://s3.us-east-1.amazonaws.com',
      pathStyle: false,
      region: 'us-east-1',
      preferDirect: false,
    },
  ],
  webdav: [
    {
      id: 'nutstore',
      backend: 'webdav',
      nameKey: 'backupPresetNutstore',
      endpointOrPath: `https://dav.jianguoyun.com/dav/${DEFAULT_SYNC_FOLDER_NAME}/`,
      preferDirect: true,
    },
    {
      id: 'nas',
      backend: 'webdav',
      nameKey: 'backupPresetNas',
      endpointOrPath: `https://nas.local:5006/${DEFAULT_SYNC_FOLDER_NAME}/`,
      preferDirect: true,
    },
    {
      id: 'nextcloud',
      backend: 'webdav',
      nameKey: 'backupPresetNextcloud',
      endpointOrPath: `https://cloud.example.com/remote.php/dav/files/user/${DEFAULT_SYNC_FOLDER_NAME}/`,
      preferDirect: true,
    },
    {
      id: 'alist',
      backend: 'webdav',
      nameKey: 'backupPresetAlist',
      endpointOrPath: `http://${defaults.LoopbackIPv4}:5244/dav/${DEFAULT_SYNC_FOLDER_NAME}/`,
      preferDirect: true,
    },
  ],
  local: [
    {
      id: 'icloud',
      backend: 'local',
      nameKey: 'backupPresetICloud',
      endpointOrPath: `~/Library/Mobile Documents/com~apple~CloudDocs/${DEFAULT_SYNC_FOLDER_NAME}`,
      preferDirect: true,
    },
    {
      id: 'onedrive',
      backend: 'local',
      nameKey: 'backupPresetOneDrive',
      endpointOrPath: `~/OneDrive/${DEFAULT_SYNC_FOLDER_NAME}`,
      preferDirect: true,
    },
    {
      id: 'syncthing',
      backend: 'local',
      nameKey: 'backupPresetSyncthing',
      endpointOrPath: `~/Sync/${DEFAULT_SYNC_FOLDER_NAME}`,
      preferDirect: true,
    },
  ],
};

export function backendToStorageTab(backend: SyncBackendKind): SyncStorageTab {
  return backend === 'github' || backend === 'gitee' ? 'git' : backend;
}

export function isGitBackend(backend: SyncBackendKind): backend is 'github' | 'gitee' {
  return backend === 'github' || backend === 'gitee';
}

export function formatGitDisplayName(backend: 'github' | 'gitee', rawRepo: string, s: I18nDictionary): string {
  const host = backend === 'gitee' ? 'gitee.com' : 'github.com';
  const escapedHost = host.replace('.', '\\.');
  const label = backend === 'gitee' ? 'Gitee' : 'GitHub';
  const cleaned = rawRepo
    .trim()
    .replace(new RegExp(`^https?://(?:www\\.)?${escapedHost}/`, 'i'), '')
    .replace(new RegExp(`^git@${escapedHost}:`, 'i'), '')
    .replace(new RegExp(`^(?:www\\.)?${escapedHost}/`, 'i'), '')
    .replace(/\.git$/i, '')
    .replace(/\/+$/, '');
  return cleaned ? `${label} · ${cleaned}` : (backend === 'gitee' ? s.backupBackendGitee : s.backupBackendGitHub);
}

export function findPreset(tab: SyncStorageTab, id: string): SyncStoragePreset | undefined {
  return SYNC_STORAGE_PRESETS[tab].find((p) => p.id === id);
}

export function findPresetForBackend(backend: SyncBackendKind, id: string): SyncStoragePreset {
  const tab = backendToStorageTab(backend);
  const presets = SYNC_STORAGE_PRESETS[tab];
  return (
    presets.find((p) => p.backend === backend && p.id === id) ??
    presets.find((p) => p.backend === backend) ??
    presets[0]
  );
}

export function normalizeBackendKind(raw?: string): SyncBackendKind {
  if (raw === 'local' || raw === 'github' || raw === 'gitee' || raw === 'webdav' || raw === 's3') return raw;
  return 'local';
}

export function formatSyncBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  if (bytes < BYTES_PER_KIB) return `${bytes} B`;
  if (bytes < BYTES_PER_MIB) return `${(bytes / BYTES_PER_KIB).toFixed(1)} KB`;
  return `${(bytes / BYTES_PER_MIB).toFixed(2)} MB`;
}

export function formatSyncTimestamp(tsMs: number, language: string): string {
  if (!tsMs || tsMs <= 0) return '';
  try {
    return new Intl.DateTimeFormat(normalizeLanguage(language), {
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
    }).format(new Date(tsMs));
  } catch {
    return new Date(tsMs).toLocaleString();
  }
}

interface SyncActionBadgeMeta {
  variant: StatusBadgeVariant;
  labelKey: I18nKey;
}

export function getSyncActionBadgeMeta(action: string): SyncActionBadgeMeta {
  switch (action) {
    case 'add_local':
      return { variant: 'success', labelKey: 'backupActionAddLocal' };
    case 'update_local':
      return { variant: 'info', labelKey: 'backupActionUpdateLocal' };
    case 'delete_local':
      return { variant: 'warning', labelKey: 'backupActionDeleteLocal' };
    case 'push_remote':
      return { variant: 'active', labelKey: 'backupActionPushRemote' };
    case 'delete_remote':
      return { variant: 'warning', labelKey: 'backupActionDeleteRemote' };
    case 'conflict':
      return { variant: 'error', labelKey: 'backupActionConflict' };
    case 'skipped':
      return { variant: 'neutral', labelKey: 'backupActionSkipped' };
    case 'up_to_date':
      return { variant: 'neutral', labelKey: 'backupActionUpToDate' };
    default:
      return { variant: 'neutral', labelKey: 'backupActionLocalReady' };
  }
}
