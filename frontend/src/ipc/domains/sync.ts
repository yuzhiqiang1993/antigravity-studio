import { currentMessage } from '../../i18n/index.ts';
import { StudioService } from "../../mygo";
import type {
  EncryptedBackupExportRequest,
  EncryptedBackupExportResult,
  EncryptedBackupImportRequest,
  EncryptedBackupImportResult,
  EncryptedBackupInspectRequest,
  EncryptedBackupInspectResult,
  SyncConnectionTestResult,
  SyncExecuteRequest,
  SyncExecuteResult,
  SyncPreviewResult,
  SyncScopeConfig,
  SyncTargetSaveRequest,
  SyncTargetStatus,
} from "../../types/ipc";

function normalizeStatus(status: SyncTargetStatus): SyncTargetStatus {
  return {
    ...status,
    local_credentials_file_providers: Array.isArray(status.local_credentials_file_providers)
      ? status.local_credentials_file_providers
      : [],
  };
}

function normalizePreview(preview: SyncPreviewResult): SyncPreviewResult {
  return {
    ...preview,
    accounts: Array.isArray(preview.accounts) ? preview.accounts : [],
    warnings: Array.isArray(preview.warnings) ? preview.warnings : [],
    byok: {
      ...preview.byok,
      skipped_credentials_files: Array.isArray(preview.byok?.skipped_credentials_files)
        ? preview.byok.skipped_credentials_files
        : [],
    },
  };
}

export const syncApi = {
  getSyncStatus: async (): Promise<SyncTargetStatus> => {
    const res = await StudioService.getSyncStatus();
    if (!res || !res.config) {
      throw new Error(currentMessage('ipcInvalidResponse', { method: 'StudioService.GetSyncStatus' }));
    }
    return normalizeStatus(res);
  },

  saveSyncScope: async (scope: SyncScopeConfig): Promise<SyncTargetStatus> => {
    const res = await StudioService.saveSyncScope(scope);
    return normalizeStatus(res);
  },

  testSyncTargetConfig: async (req: SyncTargetSaveRequest): Promise<SyncConnectionTestResult> => {
    return await StudioService.testSyncTargetConfig(req);
  },

  saveSyncTargetConfig: async (req: SyncTargetSaveRequest): Promise<SyncTargetStatus> => {
    const res = await StudioService.saveSyncTargetConfig(req);
    return normalizeStatus(res);
  },

  previewSyncPlan: async (scope: SyncScopeConfig): Promise<SyncPreviewResult> => {
    const res = await StudioService.previewSyncPlan(scope);
    return normalizePreview(res);
  },

  executeSync: async (req: SyncExecuteRequest): Promise<SyncExecuteResult> => {
    const res = await StudioService.executeSync(req);
    return {
      ...res,
      warnings: Array.isArray(res.warnings) ? res.warnings : [],
      status: res.status ? normalizeStatus(res.status) : res.status,
    };
  },

  pickSyncLocalDirectory: async (title: string): Promise<string> => {
    return (await StudioService.pickSyncLocalDirectory(title)) || '';
  },

  pickEncryptedBackupFile: async (title: string): Promise<string> => {
    return (await StudioService.pickEncryptedBackupFile(title)) || '';
  },

  exportEncryptedBackup: async (req: EncryptedBackupExportRequest): Promise<EncryptedBackupExportResult> => {
    const res = await StudioService.exportEncryptedBackup(req);
    return {
      ...res,
      skipped_credentials_files: Array.isArray(res.skipped_credentials_files)
        ? res.skipped_credentials_files
        : [],
    };
  },

  inspectEncryptedBackup: async (req: EncryptedBackupInspectRequest): Promise<EncryptedBackupInspectResult> => {
    const res = await StudioService.inspectEncryptedBackup(req);
    return {
      ...res,
      accounts: Array.isArray(res.accounts) ? res.accounts : [],
      warnings: Array.isArray(res.warnings) ? res.warnings : [],
      byok: {
        ...res.byok,
        skipped_credentials_files: Array.isArray(res.byok?.skipped_credentials_files)
          ? res.byok.skipped_credentials_files
          : [],
      },
    };
  },

  importEncryptedBackup: async (req: EncryptedBackupImportRequest): Promise<EncryptedBackupImportResult> => {
    const res = await StudioService.importEncryptedBackup(req);
    return {
      ...res,
      warnings: Array.isArray(res.warnings) ? res.warnings : [],
    };
  },
};
