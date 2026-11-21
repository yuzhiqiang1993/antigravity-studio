import { StudioService } from "../../mygo";
import type { UpdateCheckResult, UpdateDownloadState, UpdateSnapshot } from "../../types/ipc";

export const updateApi = {

  // App update
  checkForUpdate: async (): Promise<UpdateCheckResult | null> => {
    return await StudioService.checkForUpdate();
  },

  getUpdateDownloadState: async (): Promise<UpdateDownloadState> => {
    return await StudioService.getUpdateDownloadState();
  },

  getUpdateSnapshot: async (): Promise<UpdateSnapshot | null> => {
    try {
      return await StudioService.getUpdateSnapshot();
    } catch {
      return null;
    }
  },

  consumePendingUpdateDialog: async (): Promise<boolean> => {
    try {
      return Boolean(await StudioService.consumePendingUpdateDialog());
    } catch {
      return false;
    }
  },

  openUpdateDialog: async (): Promise<void> => {
    await StudioService.openUpdateDialog();
  },

  startUpdateDownload: async (version: string): Promise<void> => {
    await StudioService.startUpdateDownload(version);
  },

  cancelUpdateDownload: async (): Promise<void> => {
    await StudioService.cancelUpdateDownload();
  },

  installUpdate: async (): Promise<void> => {
    await StudioService.installUpdate();
  },

  quitAfterUpdate: async (): Promise<void> => {
    await StudioService.quitAfterUpdate();
  },

  showUpdateInFolder: async (): Promise<void> => {
    await StudioService.showUpdateInFolder();
  },

  ignoreUpdateVersion: async (version: string): Promise<void> => {
    await StudioService.ignoreUpdateVersion(version);
  },

  clearIgnoredVersion: async (): Promise<void> => {
    await StudioService.clearIgnoredVersion();
  },

  autoInstallUpdate: async (): Promise<void> => {
    await StudioService.autoInstallUpdate();
  },
};
