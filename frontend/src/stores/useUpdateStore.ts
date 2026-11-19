import { create } from 'zustand';
import type { UpdateCheckResult, UpdateDownloadState } from '../mygo';
import { StudioApi } from '../ipc/bindings';
import { notify } from './useNotificationStore';
import { getUpdateAssetPresentation } from '../utils/updatePresentation';

const IDLE_DOWNLOAD_STATE: UpdateDownloadState = {
  status: 'idle',
  bytes_downloaded: 0,
  total_bytes: 0,
  progress_ratio: 0,
  speed_bytes_per_sec: 0,
};

const NOTICE_STORAGE_KEY = 'antigravity_studio_update_notice_v1';

export type UpdateToastMilestone = 'discovered' | 'ready';

interface VersionNoticeRecord {
  version: string;
  discoveredNotified: boolean;
  readyNotified: boolean;
}

function readNoticeRecord(): VersionNoticeRecord | null {
  try {
    if (typeof window === 'undefined' || !window.localStorage) return null;
    const raw = window.localStorage.getItem(NOTICE_STORAGE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw);
    if (!parsed || typeof parsed.version !== 'string' || !parsed.version) return null;
    return {
      version: parsed.version,
      discoveredNotified: Boolean(parsed.discoveredNotified),
      readyNotified: Boolean(parsed.readyNotified),
    };
  } catch {
    return null;
  }
}

function writeNoticeRecord(record: VersionNoticeRecord): void {
  try {
    if (typeof window === 'undefined' || !window.localStorage) return;
    window.localStorage.setItem(NOTICE_STORAGE_KEY, JSON.stringify(record));
  } catch {
    /* ignore storage quota / private mode errors */
  }
}

function clearNoticeRecord(): void {
  try {
    if (typeof window === 'undefined' || !window.localStorage) return;
    window.localStorage.removeItem(NOTICE_STORAGE_KEY);
  } catch {
    /* ignore */
  }
}

function getOrResetNoticeRecord(version: string): VersionNoticeRecord {
  const existing = readNoticeRecord();
  if (existing && existing.version === version) return existing;
  const fresh: VersionNoticeRecord = {
    version,
    discoveredNotified: false,
    readyNotified: false,
  };
  writeNoticeRecord(fresh);
  return fresh;
}

function markNoticeConsumed(
  version: string | undefined,
  patch: Partial<Pick<VersionNoticeRecord, 'discoveredNotified' | 'readyNotified'>>,
): void {
  if (!version) return;
  const current = getOrResetNoticeRecord(version);
  const next: VersionNoticeRecord = {
    version,
    discoveredNotified: patch.discoveredNotified ?? current.discoveredNotified,
    readyNotified: patch.readyNotified ?? current.readyNotified,
  };
  writeNoticeRecord(next);
}

function isReleaseDownloadCompleted(
  release: UpdateCheckResult | null,
  downloadState: UpdateDownloadState,
): boolean {
  if (!release?.has_update || downloadState.status !== 'completed') return false;
  return getUpdateAssetPresentation(release, downloadState).matchesDownload;
}

interface UpdateStore {
  activeRelease: UpdateCheckResult | null;
  downloadState: UpdateDownloadState;
  isChecking: boolean;
  installing: boolean;
  showUpdateDialog: boolean;
  hasNewVersionBadge: boolean;
  beaconMinimized: boolean;
  toastMode: UpdateToastMilestone | null;
  readyPulseSeq: number;
  updateRestrictedError: string | null;
  showUpdateRestrictedDialog: boolean;
  startupCheckStarted: boolean;
  setActiveRelease: (release: UpdateCheckResult) => void;
  applyEvent: (result: UpdateCheckResult) => void;
  setDownloadState: (state: UpdateDownloadState) => void;
  setInstalling: (installing: boolean) => void;
  setShowUpdateDialog: (show: boolean) => void;
  setBeaconMinimized: (minimized: boolean) => void;
  setUpdateRestrictedError: (error: string | null) => void;
  setShowUpdateRestrictedDialog: (show: boolean) => void;
  tryShowMilestoneToast: (milestone: UpdateToastMilestone) => boolean;
  triggerReadyPulse: () => void;
  dismissToast: () => void;
  openUpdateDialog: () => void;
  dismissUpdateDialog: () => void;
  ignoreActiveVersion: () => Promise<void>;
  refreshDownloadState: () => Promise<void>;
  syncFromSnapshot: () => Promise<void>;
  startDownload: () => Promise<void>;
  checkForUpdates: (isManual: boolean) => Promise<void>;
  checkForUpdatesOnStartup: () => Promise<void>;
  reset: () => void;
}

export const useUpdateStore = create<UpdateStore>()((set, get) => ({
  activeRelease: null,
  downloadState: IDLE_DOWNLOAD_STATE,
  isChecking: false,
  installing: false,
  showUpdateDialog: false,
  hasNewVersionBadge: false,
  beaconMinimized: false,
  toastMode: null,
  readyPulseSeq: 0,
  updateRestrictedError: null,
  showUpdateRestrictedDialog: false,
  startupCheckStarted: false,

  setActiveRelease: (release) => {
    if (!release?.has_update) {
      clearNoticeRecord();
      set({
        activeRelease: null,
        hasNewVersionBadge: false,
        beaconMinimized: false,
        toastMode: null,
      });
      return;
    }
    const prevVersion = get().activeRelease?.latest_version;
    getOrResetNoticeRecord(release.latest_version);
    set((state) => ({
      activeRelease: release,
      hasNewVersionBadge: true,
      beaconMinimized: prevVersion === release.latest_version ? state.beaconMinimized : false,
    }));
  },

  applyEvent: (result) => {
    if (!result?.has_update) {
      clearNoticeRecord();
      set({
        activeRelease: null,
        downloadState: IDLE_DOWNLOAD_STATE,
        hasNewVersionBadge: false,
        beaconMinimized: false,
        toastMode: null,
        showUpdateDialog: false,
      });
      return;
    }
    const prevVersion = get().activeRelease?.latest_version;
    getOrResetNoticeRecord(result.latest_version);
    if (get().showUpdateDialog) {
      markNoticeConsumed(result.latest_version, { discoveredNotified: true });
    }
    set((state) => ({
      activeRelease: result,
      hasNewVersionBadge: true,
      beaconMinimized: prevVersion === result.latest_version ? state.beaconMinimized : false,
    }));
  },

  setDownloadState: (downloadState) => {
    const { activeRelease, showUpdateDialog } = get();
    const completed = isReleaseDownloadCompleted(activeRelease, downloadState);
    if (completed && activeRelease) {
      if (showUpdateDialog) {
        // 弹窗正开着时用户直接可见就绪结果，静默消费两个里程碑，关窗后不再补弹
        markNoticeConsumed(activeRelease.latest_version, {
          discoveredNotified: true,
          readyNotified: true,
        });
      } else if (downloadState.from_cache) {
        // 命中本地已校验缓存时直接归入就绪语义，跳过里程碑 1
        markNoticeConsumed(activeRelease.latest_version, { discoveredNotified: true });
      }
    }

    set((state) => ({
      downloadState,
      hasNewVersionBadge: Boolean(state.activeRelease?.has_update),
      beaconMinimized:
        downloadState.status === 'downloading' ||
        downloadState.status === 'completed' ||
        downloadState.status === 'failed'
          ? false
          : state.beaconMinimized,
      toastMode:
        downloadState.status === 'downloading' || downloadState.status === 'failed'
          ? null
          : state.toastMode,
    }));
  },

  setInstalling: (installing) => set({ installing }),

  setShowUpdateDialog: (showUpdateDialog) => set({ showUpdateDialog }),

  setBeaconMinimized: (beaconMinimized) => set({ beaconMinimized }),

  setUpdateRestrictedError: (updateRestrictedError) => set({ updateRestrictedError }),

  setShowUpdateRestrictedDialog: (showUpdateRestrictedDialog) =>
    set({ showUpdateRestrictedDialog }),

  tryShowMilestoneToast: (milestone) => {
    const { activeRelease, showUpdateDialog, toastMode } = get();
    if (!activeRelease?.has_update || showUpdateDialog) return false;

    const record = getOrResetNoticeRecord(activeRelease.latest_version);
    if (milestone === 'discovered') {
      if (record.discoveredNotified || toastMode === 'ready') return false;
      markNoticeConsumed(activeRelease.latest_version, { discoveredNotified: true });
      set({ toastMode: 'discovered' });
      return true;
    }

    if (record.readyNotified) return false;
    markNoticeConsumed(activeRelease.latest_version, {
      discoveredNotified: true,
      readyNotified: true,
    });
    set((state) => ({
      toastMode: 'ready',
      readyPulseSeq: state.readyPulseSeq + 1,
    }));
    return true;
  },

  triggerReadyPulse: () => set((state) => ({ readyPulseSeq: state.readyPulseSeq + 1 })),

  dismissToast: () => set({ toastMode: null }),

  openUpdateDialog: () => {
    const { activeRelease, downloadState } = get();
    if (activeRelease?.has_update) {
      const completed = isReleaseDownloadCompleted(activeRelease, downloadState);
      markNoticeConsumed(activeRelease.latest_version, {
        discoveredNotified: true,
        ...(completed ? { readyNotified: true } : {}),
      });
      set({
        showUpdateDialog: true,
        toastMode: null,
      });
      void get().refreshDownloadState();
      return;
    }

    void (async () => {
      await get().syncFromSnapshot();
      const synced = get().activeRelease;
      if (synced?.has_update) {
        const completed = isReleaseDownloadCompleted(synced, get().downloadState);
        markNoticeConsumed(synced.latest_version, {
          discoveredNotified: true,
          ...(completed ? { readyNotified: true } : {}),
        });
        set({ showUpdateDialog: true, toastMode: null });
        return;
      }
      try {
        const result = await StudioApi.checkForUpdate();
        if (!result?.has_update) return;
        markNoticeConsumed(result.latest_version, { discoveredNotified: true });
        set({
          activeRelease: result,
          hasNewVersionBadge: true,
          showUpdateDialog: true,
          toastMode: null,
        });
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
    clearNoticeRecord();
    set({
      showUpdateDialog: false,
      activeRelease: null,
      downloadState: IDLE_DOWNLOAD_STATE,
      hasNewVersionBadge: false,
      beaconMinimized: false,
      toastMode: null,
    });
    notify.info(`已忽略 v${release.latest_version}，可在关于页重新检查更新`);
  },

  refreshDownloadState: async () => {
    const state = await StudioApi.getUpdateDownloadState();
    if (state) get().setDownloadState(state);
  },

  syncFromSnapshot: async () => {
    const snapshot = await StudioApi.getUpdateSnapshot();
    if (!snapshot) return;
    const release = snapshot.release?.has_update ? snapshot.release : null;
    const downloadState = snapshot.download_state?.status
      ? snapshot.download_state
      : IDLE_DOWNLOAD_STATE;

    if (!release) {
      if (get().activeRelease) {
        clearNoticeRecord();
      }
      set({
        activeRelease: null,
        downloadState: IDLE_DOWNLOAD_STATE,
        hasNewVersionBadge: false,
        beaconMinimized: false,
        toastMode: null,
      });
      return;
    }

    getOrResetNoticeRecord(release.latest_version);
    if (isReleaseDownloadCompleted(release, downloadState)) {
      // 冷启动恢复已完成缓存，跳过发现里程碑，直接走就绪语义
      markNoticeConsumed(release.latest_version, { discoveredNotified: true });
    }
    set((state) => ({
      activeRelease: release,
      downloadState,
      hasNewVersionBadge: true,
      beaconMinimized:
        downloadState.status === 'downloading' ||
        downloadState.status === 'completed' ||
        downloadState.status === 'failed'
          ? false
          : state.beaconMinimized,
    }));
  },

  startDownload: async () => {
    const { activeRelease, downloadState } = get();
    if (!activeRelease?.has_update || !activeRelease.download_url) return;
    const asset = getUpdateAssetPresentation(activeRelease, downloadState);
    if (!asset.name || downloadState.status === 'downloading') return;
    if (downloadState.status === 'completed' && asset.matchesDownload) return;
    try {
      await StudioApi.startUpdateDownload(activeRelease.latest_version);
    } catch (err: any) {
      notify.error(err?.message || '启动下载失败');
    }
  },

  checkForUpdates: async (isManual) => {
    set({ isChecking: true });
    try {
      const result = await StudioApi.checkForUpdate();
      set({ updateRestrictedError: null });
      if (!result?.has_update) {
        clearNoticeRecord();
        set({
          activeRelease: null,
          downloadState: IDLE_DOWNLOAD_STATE,
          hasNewVersionBadge: false,
          toastMode: null,
        });
        if (isManual) {
          notify.success('当前已是最新版本');
        }
        return;
      }

      const downloadState = await StudioApi.getUpdateDownloadState();
      const nextDownload = downloadState?.status ? downloadState : IDLE_DOWNLOAD_STATE;
      const completed = isReleaseDownloadCompleted(result, nextDownload);

      if (isManual) {
        markNoticeConsumed(result.latest_version, {
          discoveredNotified: true,
          ...(completed ? { readyNotified: true } : {}),
        });
      } else if (completed) {
        markNoticeConsumed(result.latest_version, { discoveredNotified: true });
      } else {
        getOrResetNoticeRecord(result.latest_version);
      }

      set({
        activeRelease: result,
        downloadState: nextDownload,
        hasNewVersionBadge: true,
        ...(isManual ? { showUpdateDialog: true, toastMode: null } : {}),
      });
    } catch (err: any) {
      const message = err?.message || '更新检查失败';
      const isRateLimited = message.includes('[rate_limited]');
      const displayMessage = message.replace(/^\[(rate_limited|server_error|network_error)\]\s*/, '');
      set({ updateRestrictedError: displayMessage });
      if (isManual) {
        set({ showUpdateRestrictedDialog: isRateLimited });
        notify.error(`检查更新失败：${displayMessage}`);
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
      if (!result?.has_update) {
        clearNoticeRecord();
        set({
          activeRelease: null,
          downloadState: IDLE_DOWNLOAD_STATE,
          hasNewVersionBadge: false,
          toastMode: null,
        });
        return;
      }

      const downloadState = await StudioApi.getUpdateDownloadState();
      const nextDownload = downloadState?.status ? downloadState : IDLE_DOWNLOAD_STATE;
      const completed = isReleaseDownloadCompleted(result, nextDownload);

      getOrResetNoticeRecord(result.latest_version);
      if (completed) {
        markNoticeConsumed(result.latest_version, { discoveredNotified: true });
      }
      if (get().showUpdateDialog) {
        markNoticeConsumed(result.latest_version, {
          discoveredNotified: true,
          ...(completed ? { readyNotified: true } : {}),
        });
      }

      set({
        activeRelease: result,
        downloadState: nextDownload,
        hasNewVersionBadge: true,
      });
    } catch (err: any) {
      set({
        updateRestrictedError: err?.message || '更新检查失败',
        hasNewVersionBadge: Boolean(get().activeRelease?.has_update),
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
      installing: false,
      showUpdateDialog: false,
      hasNewVersionBadge: false,
      beaconMinimized: false,
      toastMode: null,
      readyPulseSeq: 0,
      updateRestrictedError: null,
      showUpdateRestrictedDialog: false,
      startupCheckStarted: false,
    }),
}));
