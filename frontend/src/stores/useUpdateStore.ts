import { create } from 'zustand';
import type { UpdateCheckResult, UpdateDownloadState, UpdateInfo } from '../mygo';
import { StudioApi } from '../ipc/bindings';
import { notify } from './useNotificationStore';

const IDLE_DOWNLOAD_STATE: UpdateDownloadState = {
  status: 'idle',
  bytes_downloaded: 0,
  total_bytes: 0,
  progress_ratio: 0,
  speed_bytes_per_sec: 0,
};

interface UpdateStore {
  activeRelease: UpdateCheckResult | null;
  downloadState: UpdateDownloadState;
  isChecking: boolean;
  showUpdateDialog: boolean;
  hasNewVersionBadge: boolean;
  updateRestrictedError: string | null;
  showUpdateRestrictedDialog: boolean;
  startupCheckStarted: boolean;
  setActiveRelease: (release: UpdateCheckResult) => void;
  applyEvent: (info: UpdateInfo) => void;
  setDownloadState: (state: UpdateDownloadState) => void;
  setShowUpdateDialog: (show: boolean) => void;
  setUpdateRestrictedError: (error: string | null) => void;
  setShowUpdateRestrictedDialog: (show: boolean) => void;
  openUpdateDialog: () => void;
  dismissUpdateDialog: () => void;
  ignoreActiveVersion: () => Promise<void>;
  refreshDownloadState: () => Promise<void>;
  checkForUpdates: (isManual: boolean) => Promise<void>;
  checkForUpdatesOnStartup: () => Promise<void>;
  reset: () => void;
}

export const useUpdateStore = create<UpdateStore>()((set, get) => ({
  activeRelease: null,
  downloadState: IDLE_DOWNLOAD_STATE,
  isChecking: false,
  showUpdateDialog: false,
  hasNewVersionBadge: false,
  updateRestrictedError: null,
  showUpdateRestrictedDialog: false,
  startupCheckStarted: false,

  setActiveRelease: (release) =>
    set({
      activeRelease: release,
      hasNewVersionBadge: true,
    }),

  applyEvent: (info) => {
    const next: UpdateCheckResult = {
      has_update: info.has_update,
      current_version: info.current_version,
      latest_version: info.latest_version,
      release_url: '',
      release_notes: info.release_notes,
      download_url: info.download_url,
      published_at: '',
    };
    set({
      activeRelease: next,
      hasNewVersionBadge: true,
    });
  },

  setDownloadState: (downloadState) =>
    set((state) => ({
      downloadState,
      hasNewVersionBadge: downloadState.status === 'completed'
        ? true
        : state.hasNewVersionBadge,
    })),

  setShowUpdateDialog: (showUpdateDialog) => set({ showUpdateDialog }),

  setUpdateRestrictedError: (updateRestrictedError) => set({ updateRestrictedError }),

  setShowUpdateRestrictedDialog: (showUpdateRestrictedDialog) => set({ showUpdateRestrictedDialog }),

  openUpdateDialog: () => {
    const release = get().activeRelease;
    set({ hasNewVersionBadge: false });
    if (release) {
      set({ showUpdateDialog: true });
      void get().refreshDownloadState();
      return;
    }
    void (async () => {
      try {
        const result = await StudioApi.checkForUpdate();
        if (!result?.has_update) return;
        set({ activeRelease: result, showUpdateDialog: true });
      } catch (err: any) {
        set({ updateRestrictedError: err?.message || '更新检查失败' });
      }
    })();
  },

  dismissUpdateDialog: () => set({ showUpdateDialog: false }),

  ignoreActiveVersion: async () => {
    const release = get().activeRelease;
    if (!release) return;
    await StudioApi.ignoreUpdateVersion(release.latest_version);
    set({
      showUpdateDialog: false,
      activeRelease: null,
      hasNewVersionBadge: false,
    });
  },

  refreshDownloadState: async () => {
    const state = await StudioApi.getUpdateDownloadState();
    if (state) set({ downloadState: state });
  },

  checkForUpdates: async (isManual) => {
    set({ isChecking: true });
    try {
      const result = await StudioApi.checkForUpdate();
      set({ updateRestrictedError: null });
      if (!result?.has_update) {
        if (isManual) {
          notify.success('当前已是最新版本');
        }
        return;
      }
      set({ activeRelease: result, hasNewVersionBadge: true });
      if (isManual) {
        set({ showUpdateDialog: true });
      }
    } catch (err: any) {
      const message = err?.message || '更新检查失败';
      set({ updateRestrictedError: message });
      if (isManual) {
        set({ showUpdateRestrictedDialog: true });
        notify.error(`检查更新失败：${message}`);
      }
    } finally {
      set({ isChecking: false });
    }
  },

  checkForUpdatesOnStartup: async () => {
    if (get().startupCheckStarted) return;
    set({ startupCheckStarted: true, isChecking: true });
    try {
      const result = await StudioApi.checkForUpdate();
      set({ updateRestrictedError: null });
      if (!result?.has_update) return;

      set({ activeRelease: result, hasNewVersionBadge: false });
      if (!result.download_url || !result.asset_name) {
        set({ hasNewVersionBadge: true });
        return;
      }

      const downloadState = await StudioApi.getUpdateDownloadState();
      if (downloadState) set({ downloadState });
      if (downloadState?.status === 'completed') {
        set({ hasNewVersionBadge: true });
        return;
      }
      if (downloadState?.status !== 'downloading') {
        await StudioApi.startUpdateDownload(result.latest_version);
      }
    } catch (err: any) {
      set({
        updateRestrictedError: err?.message || '更新检查失败',
        hasNewVersionBadge: Boolean(get().activeRelease),
      });
    } finally {
      set({ isChecking: false });
    }
  },

  reset: () =>
    set({
      activeRelease: null,
      downloadState: IDLE_DOWNLOAD_STATE,
      isChecking: false,
      showUpdateDialog: false,
      hasNewVersionBadge: false,
      updateRestrictedError: null,
      showUpdateRestrictedDialog: false,
      startupCheckStarted: false,
    }),
}));
