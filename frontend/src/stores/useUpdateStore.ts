import type { ActionSlice } from './actionSlice';
import { create } from 'zustand';
import type { UpdateCheckResult, UpdateDownloadState } from '../types/ipc';
import { StudioApi } from '../ipc/bindings';
import { notify } from './useNotificationStore';
import { useThemeStore } from './useThemeStore';
import { translateMessage } from '../i18n/lookup';
import { getUpdateAssetPresentation } from '../utils/updatePresentation';

const storeMessage = (
  key:
    | 'storeUpdateCheckFailed'
    | 'storeUpdateCheckFailedDetail'
    | 'storeUpdateIgnoredNotice'
    | 'storeUpdateStartDownloadFailed'
    | 'storeUpdateAlreadyLatest',
  params?: Record<string, string | number>,
) => translateMessage(useThemeStore.getState().language, key, params);

const IDLE_DOWNLOAD_STATE: UpdateDownloadState = {
  status: 'idle',
  bytes_downloaded: 0,
  total_bytes: 0,
  progress_ratio: 0,
  speed_bytes_per_sec: 0,
};

function resolveErrorMessage(err: unknown, fallback: string): string {
  if (err instanceof Error && err.message) return err.message;
  if (typeof err === 'string' && err) return err;
  return fallback;
}

function stripUpdateErrorTag(message: string): string {
  return message.replace(/^\[(rate_limited|server_error|network_error)\]\s*/, '');
}

const AUTO_UPDATE_FOCUS_COOLDOWN_MS = 30 * 60 * 1000;

interface UpdateStore {
  activeRelease: UpdateCheckResult | null;
  downloadState: UpdateDownloadState;
  isChecking: boolean;
  installing: boolean;
  showUpdateDialog: boolean;
  hasNewVersionBadge: boolean;
  beaconMinimized: boolean;
  updateRestrictedError: string | null;
  showUpdateRestrictedDialog: boolean;
  startupCheckStarted: boolean;
  lastAutoCheckAttemptAt: number;
  setActiveRelease: (release: UpdateCheckResult) => void;
  applyEvent: (result: UpdateCheckResult) => void;
  setDownloadState: (state: UpdateDownloadState) => void;
  setInstalling: (installing: boolean) => void;
  setShowUpdateDialog: (show: boolean) => void;
  setBeaconMinimized: (minimized: boolean) => void;
  setUpdateRestrictedError: (error: string | null) => void;
  setShowUpdateRestrictedDialog: (show: boolean) => void;
  openUpdateDialog: () => void;
  dismissUpdateDialog: () => void;
  ignoreActiveVersion: () => Promise<void>;
  refreshDownloadState: () => Promise<void>;
  syncFromSnapshot: () => Promise<void>;
  startDownload: () => Promise<void>;
  checkForUpdates: (isManual: boolean) => Promise<void>;
  checkForUpdatesOnStartup: () => Promise<void>;
  maybeCheckForUpdatesOnFocus: (options: {
    autoCheckUpdate?: boolean;
    lastCheckTimestamp?: number | null;
  }) => Promise<void>;
  reset: () => void;
}

const createReleaseActions: ActionSlice<UpdateStore,
  'setActiveRelease' | 'applyEvent' | 'setDownloadState' | 'setInstalling' | 'setShowUpdateDialog' | 'setBeaconMinimized' | 'setUpdateRestrictedError' | 'setShowUpdateRestrictedDialog'
> = (set, get) => ({
  setActiveRelease: (release) => {
    if (!release?.has_update) {
      set({
        activeRelease: null,
        hasNewVersionBadge: false,
        beaconMinimized: false,
      });
      return;
    }
    const prevVersion = get().activeRelease?.latest_version;
    set((state) => ({
      activeRelease: release,
      hasNewVersionBadge: true,
      beaconMinimized: prevVersion === release.latest_version ? state.beaconMinimized : false,
    }));
  },

  applyEvent: (result) => {
    if (!result?.has_update) {
      set({
        activeRelease: null,
        downloadState: IDLE_DOWNLOAD_STATE,
        hasNewVersionBadge: false,
        beaconMinimized: false,
        showUpdateDialog: false,
      });
      return;
    }
    const prevVersion = get().activeRelease?.latest_version;
    set((state) => ({
      activeRelease: result,
      hasNewVersionBadge: true,
      beaconMinimized: prevVersion === result.latest_version ? state.beaconMinimized : false,
    }));
  },

  setDownloadState: (downloadState) =>
    set((state) => ({
      downloadState,
      hasNewVersionBadge: Boolean(state.activeRelease?.has_update),
      beaconMinimized:
        downloadState.status === 'downloading' ||
        downloadState.status === 'completed' ||
        downloadState.status === 'failed'
          ? false
          : state.beaconMinimized,
    })),

  setInstalling: (installing) => set({ installing }),

  setShowUpdateDialog: (showUpdateDialog) => set({ showUpdateDialog }),

  setBeaconMinimized: (beaconMinimized) => set({ beaconMinimized }),

  setUpdateRestrictedError: (updateRestrictedError) => set({ updateRestrictedError }),

  setShowUpdateRestrictedDialog: (showUpdateRestrictedDialog) =>
    set({ showUpdateRestrictedDialog }),
});

const createDialogActions: ActionSlice<UpdateStore,
  'openUpdateDialog' | 'dismissUpdateDialog' | 'ignoreActiveVersion'
> = (set, get) => ({
  openUpdateDialog: () => {
    const { activeRelease } = get();
    if (activeRelease?.has_update) {
      set({ showUpdateDialog: true });
      void get().refreshDownloadState();
      return;
    }

    void (async () => {
      await get().syncFromSnapshot();
      if (get().activeRelease?.has_update) {
        set({ showUpdateDialog: true });
        return;
      }
      try {
        const result = await StudioApi.checkForUpdate();
        if (!result?.has_update) return;
        set({
          activeRelease: result,
          hasNewVersionBadge: true,
          showUpdateDialog: true,
        });
      } catch (err: unknown) {
        set({
          updateRestrictedError: stripUpdateErrorTag(
            resolveErrorMessage(err, storeMessage('storeUpdateCheckFailed')),
          ),
        });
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
      downloadState: IDLE_DOWNLOAD_STATE,
      hasNewVersionBadge: false,
      beaconMinimized: false,
    });
    notify.info(storeMessage('storeUpdateIgnoredNotice', { version: release.latest_version }));
  },
});

const createDownloadActions: ActionSlice<UpdateStore,
  'refreshDownloadState' | 'syncFromSnapshot' | 'startDownload'
> = (set, get) => ({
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
      set({
        activeRelease: null,
        downloadState: IDLE_DOWNLOAD_STATE,
        hasNewVersionBadge: false,
        beaconMinimized: false,
      });
      return;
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
    } catch (err: unknown) {
      notify.error(resolveErrorMessage(err, storeMessage('storeUpdateStartDownloadFailed')));
    }
  },
});

const createCheckActions: ActionSlice<UpdateStore,
  'checkForUpdates' | 'checkForUpdatesOnStartup' | 'maybeCheckForUpdatesOnFocus' | 'reset'
> = (set, get) => {
  const executeUpdateCheck = async (options: { isManual: boolean; preserveBadgeOnError?: boolean }) => {
    const { isManual, preserveBadgeOnError = false } = options;
    try {
      const result = await StudioApi.checkForUpdate();
      set({ updateRestrictedError: null });
      if (!result?.has_update) {
        set({
          activeRelease: null,
          downloadState: IDLE_DOWNLOAD_STATE,
          hasNewVersionBadge: false,
        });
        if (isManual) {
          notify.success(storeMessage('storeUpdateAlreadyLatest'));
        }
        return;
      }

      const downloadState = await StudioApi.getUpdateDownloadState();
      const nextDownload = downloadState?.status ? downloadState : IDLE_DOWNLOAD_STATE;
      set({
        activeRelease: result,
        downloadState: nextDownload,
        hasNewVersionBadge: true,
        ...(isManual ? { showUpdateDialog: true } : {}),
      });
    } catch (err: unknown) {
      const message = resolveErrorMessage(err, storeMessage('storeUpdateCheckFailed'));
      const isRateLimited = message.includes('[rate_limited]');
      const displayMessage = stripUpdateErrorTag(message);
      set({
        updateRestrictedError: displayMessage,
        ...(preserveBadgeOnError ? { hasNewVersionBadge: Boolean(get().activeRelease?.has_update) } : {}),
      });
      if (isManual) {
        set({ showUpdateRestrictedDialog: isRateLimited });
        notify.error(storeMessage('storeUpdateCheckFailedDetail', { error: displayMessage }));
      }
    } finally {
      set({ isChecking: false });
    }
  };

  return {
    checkForUpdates: async (isManual) => {
      set({ isChecking: true });
      await executeUpdateCheck({ isManual });
    },

    checkForUpdatesOnStartup: async () => {
      if (get().startupCheckStarted) return;
      set({ startupCheckStarted: true, isChecking: true, lastAutoCheckAttemptAt: Date.now() });
      await executeUpdateCheck({ isManual: false, preserveBadgeOnError: true });
    },

    maybeCheckForUpdatesOnFocus: async ({ autoCheckUpdate, lastCheckTimestamp }) => {
      if (!autoCheckUpdate) return;
      const state = get();
      if (state.isChecking) return;
      const now = Date.now();
      if (state.lastAutoCheckAttemptAt > 0 && now - state.lastAutoCheckAttemptAt < AUTO_UPDATE_FOCUS_COOLDOWN_MS) {
        return;
      }
      if (typeof lastCheckTimestamp === 'number' && lastCheckTimestamp > 0 && now - lastCheckTimestamp < AUTO_UPDATE_FOCUS_COOLDOWN_MS) {
        return;
      }
      set({ isChecking: true, lastAutoCheckAttemptAt: now });
      await executeUpdateCheck({ isManual: false, preserveBadgeOnError: true });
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
        updateRestrictedError: null,
        showUpdateRestrictedDialog: false,
        startupCheckStarted: false,
        lastAutoCheckAttemptAt: 0,
      }),
  };
};

export const useUpdateStore = create<UpdateStore>()((...args) => ({
  activeRelease: null,
  downloadState: IDLE_DOWNLOAD_STATE,
  isChecking: false,
  installing: false,
  showUpdateDialog: false,
  hasNewVersionBadge: false,
  beaconMinimized: false,
  updateRestrictedError: null,
  showUpdateRestrictedDialog: false,
  startupCheckStarted: false,
  lastAutoCheckAttemptAt: 0,
  ...createReleaseActions(...args),
  ...createDialogActions(...args),
  ...createDownloadActions(...args),
  ...createCheckActions(...args),
}));
