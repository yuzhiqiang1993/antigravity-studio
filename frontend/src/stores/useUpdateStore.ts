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
    | 'storeUpdateCancelDownloadFailed'
    | 'storeUpdateAutoInstallFailed'
    | 'storeUpdateLaunchInstallerFailed'
    | 'storeUpdateQuitFailed'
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

type UpdateFields = Pick<
  UpdateStore,
  | 'activeRelease'
  | 'downloadState'
  | 'isChecking'
  | 'startingDownload'
  | 'cancelingDownload'
  | 'installing'
  | 'launchingInstaller'
  | 'quittingForUpdate'
  | 'installerLaunched'
  | 'autoInstallError'
  | 'showUpdateDialog'
  | 'hasNewVersionBadge'
  | 'beaconMinimized'
  | 'updateRestrictedError'
  | 'showUpdateRestrictedDialog'
  | 'startupCheckStarted'
  | 'lastAutoCheckAttemptAt'
>;

function emptyUpdateFields(): UpdateFields {
  return {
    activeRelease: null,
    downloadState: IDLE_DOWNLOAD_STATE,
    isChecking: false,
    startingDownload: false,
    cancelingDownload: false,
    installing: false,
    launchingInstaller: false,
    quittingForUpdate: false,
    installerLaunched: false,
    autoInstallError: null,
    showUpdateDialog: false,
    hasNewVersionBadge: false,
    beaconMinimized: false,
    updateRestrictedError: null,
    showUpdateRestrictedDialog: false,
    startupCheckStarted: false,
    lastAutoCheckAttemptAt: 0,
  };
}

// 单调递增版本号，防止滞后返回的快照查询覆写更新鲜的实时事件或乐观下载态。
let downloadStateSeq = 0;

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
  startingDownload: boolean;
  cancelingDownload: boolean;
  installing: boolean;
  launchingInstaller: boolean;
  quittingForUpdate: boolean;
  installerLaunched: boolean;
  autoInstallError: string | null;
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
  cancelDownload: () => Promise<void>;
  autoInstall: () => Promise<void>;
  launchInstaller: () => Promise<void>;
  quitAfterUpdate: () => Promise<void>;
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
      downloadStateSeq++;
      set({
        activeRelease: null,
        downloadState: IDLE_DOWNLOAD_STATE,
        installing: false,
        installerLaunched: false,
        autoInstallError: null,
        hasNewVersionBadge: false,
        beaconMinimized: false,
        showUpdateDialog: false,
      });
      return;
    }
    const prevVersion = get().activeRelease?.latest_version;
    const versionChanged = Boolean(prevVersion && prevVersion !== result.latest_version);
    if (versionChanged) {
      downloadStateSeq++;
    }
    set((state) => ({
      activeRelease: result,
      hasNewVersionBadge: true,
      beaconMinimized: versionChanged ? false : state.beaconMinimized,
      ...(versionChanged
        ? {
            downloadState: IDLE_DOWNLOAD_STATE,
            installing: false,
            installerLaunched: false,
            autoInstallError: null,
          }
        : {}),
    }));
  },

  setDownloadState: (downloadState) => {
    downloadStateSeq++;
    set((state) => {
      const stillCompleted = downloadState.status === 'completed';
      const shouldUnlockInstall =
        downloadState.status === 'failed' || downloadState.status === 'idle';
      return {
        downloadState,
        installing: shouldUnlockInstall ? false : state.installing,
        autoInstallError: stillCompleted ? state.autoInstallError : null,
        installerLaunched: stillCompleted ? state.installerLaunched : false,
        hasNewVersionBadge: Boolean(state.activeRelease?.has_update),
        beaconMinimized:
          downloadState.status === 'downloading' ||
          downloadState.status === 'completed' ||
          downloadState.status === 'failed'
            ? false
            : state.beaconMinimized,
      };
    });
  },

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
    downloadStateSeq++;
    set({
      showUpdateDialog: false,
      activeRelease: null,
      downloadState: IDLE_DOWNLOAD_STATE,
      installing: false,
      installerLaunched: false,
      autoInstallError: null,
      hasNewVersionBadge: false,
      beaconMinimized: false,
    });
    notify.info(storeMessage('storeUpdateIgnoredNotice', { version: release.latest_version }));
  },
});

const createDownloadActions: ActionSlice<UpdateStore,
  'refreshDownloadState' | 'syncFromSnapshot' | 'startDownload' | 'cancelDownload'
> = (set, get) => ({
  refreshDownloadState: async () => {
    const seq = downloadStateSeq;
    const state = await StudioApi.getUpdateDownloadState();
    if (state && seq === downloadStateSeq) {
      get().setDownloadState(state);
    }
  },

  syncFromSnapshot: async () => {
    const seq = downloadStateSeq;
    const snapshot = await StudioApi.getUpdateSnapshot();
    if (!snapshot) return;
    const release = snapshot.release?.has_update ? snapshot.release : null;
    const downloadState = snapshot.download_state?.status
      ? snapshot.download_state
      : IDLE_DOWNLOAD_STATE;

    if (!release) {
      if (seq !== downloadStateSeq) return;
      downloadStateSeq++;
      set({
        activeRelease: null,
        downloadState: IDLE_DOWNLOAD_STATE,
        installing: false,
        installerLaunched: false,
        autoInstallError: null,
        hasNewVersionBadge: false,
        beaconMinimized: false,
      });
      return;
    }

    const applyDownload = seq === downloadStateSeq;
    if (applyDownload) {
      downloadStateSeq++;
    }
    set((state) => {
      const nextDownload = applyDownload ? downloadState : state.downloadState;
      const stillCompleted = nextDownload.status === 'completed';
      return {
        activeRelease: release,
        downloadState: nextDownload,
        autoInstallError: stillCompleted ? state.autoInstallError : null,
        installerLaunched: stillCompleted ? state.installerLaunched : false,
        hasNewVersionBadge: true,
        beaconMinimized:
          nextDownload.status === 'downloading' ||
          nextDownload.status === 'completed' ||
          nextDownload.status === 'failed'
            ? false
            : state.beaconMinimized,
      };
    });
  },

  startDownload: async () => {
    const { activeRelease, downloadState, startingDownload, installing } = get();
    if (!activeRelease?.has_update || !activeRelease.download_url) return;
    const asset = getUpdateAssetPresentation(activeRelease, downloadState);
    if (!asset.name || startingDownload || installing || downloadState.status === 'downloading') return;
    if (downloadState.status === 'completed' && asset.matchesDownload) return;

    const prevState = downloadState;
    const reqSeq = ++downloadStateSeq;
    set({
      startingDownload: true,
      autoInstallError: null,
      installerLaunched: false,
      beaconMinimized: false,
      downloadState: {
        status: 'downloading',
        bytes_downloaded: 0,
        total_bytes: activeRelease.asset_size || 0,
        progress_ratio: -1,
        speed_bytes_per_sec: 0,
      },
    });
    try {
      await StudioApi.startUpdateDownload(activeRelease.latest_version);
    } catch (err: unknown) {
      const latest = await StudioApi.getUpdateDownloadState().catch(() => null);
      if (latest?.status === 'downloading') {
        if (downloadStateSeq === reqSeq) {
          get().setDownloadState(latest);
        }
        return;
      }
      if (downloadStateSeq === reqSeq) {
        downloadStateSeq++;
        set({ downloadState: latest?.status ? latest : prevState });
      }
      notify.error(resolveErrorMessage(err, storeMessage('storeUpdateStartDownloadFailed')));
    } finally {
      set({ startingDownload: false });
    }
  },

  cancelDownload: async () => {
    if (get().cancelingDownload) return;
    set({ cancelingDownload: true });
    try {
      await StudioApi.cancelUpdateDownload();
    } catch (err: unknown) {
      notify.error(
        storeMessage('storeUpdateCancelDownloadFailed', {
          error: resolveErrorMessage(err, 'Unknown error'),
        }),
      );
    } finally {
      set({ cancelingDownload: false });
    }
  },
});

const createInstallActions: ActionSlice<UpdateStore,
  'autoInstall' | 'launchInstaller' | 'quitAfterUpdate'
> = (set, get) => ({
  autoInstall: async () => {
    if (get().installing || get().launchingInstaller) return;
    set({ installing: true, autoInstallError: null });
    try {
      await StudioApi.autoInstallUpdate();
      // 成功后后端短暂延迟即自动退出应用，由安装接力脚本覆盖并重启。
    } catch (err: unknown) {
      const error = resolveErrorMessage(err, 'Unknown error');
      const currentStatus = get().downloadState.status;
      set({
        installing: false,
        autoInstallError: currentStatus === 'completed' ? error : null,
        // 从侧栏或关于页触发自动安装失败时主动展开弹窗，直接露出「打开安装器」或「重试下载」入口。
        ...(get().activeRelease?.has_update ? { showUpdateDialog: true } : {}),
      });
      notify.error(storeMessage('storeUpdateAutoInstallFailed', { error }));
    }
  },

  launchInstaller: async () => {
    if (get().launchingInstaller || get().installing) return;
    set({ launchingInstaller: true });
    try {
      await StudioApi.installUpdate();
      set({ installerLaunched: true, autoInstallError: null });
    } catch (err: unknown) {
      const error = resolveErrorMessage(err, 'Unknown error');
      notify.error(storeMessage('storeUpdateLaunchInstallerFailed', { error }));
    } finally {
      set({ launchingInstaller: false });
    }
  },

  quitAfterUpdate: async () => {
    if (get().quittingForUpdate) return;
    set({ quittingForUpdate: true });
    try {
      await StudioApi.quitAfterUpdate();
    } catch (err: unknown) {
      set({ quittingForUpdate: false });
      const error = resolveErrorMessage(err, 'Unknown error');
      notify.error(storeMessage('storeUpdateQuitFailed', { error }));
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
        downloadStateSeq++;
        set({
          activeRelease: null,
          downloadState: IDLE_DOWNLOAD_STATE,
          installing: false,
          installerLaunched: false,
          autoInstallError: null,
          hasNewVersionBadge: false,
        });
        if (isManual) {
          notify.success(storeMessage('storeUpdateAlreadyLatest'));
        }
        return;
      }

      const seq = downloadStateSeq;
      const downloadState = await StudioApi.getUpdateDownloadState();
      const nextDownload = downloadState?.status ? downloadState : IDLE_DOWNLOAD_STATE;
      const applyDownload = seq === downloadStateSeq;
      if (applyDownload) {
        downloadStateSeq++;
      }
      set((state) => ({
        activeRelease: result,
        downloadState: applyDownload ? nextDownload : state.downloadState,
        hasNewVersionBadge: true,
        ...(isManual ? { showUpdateDialog: true } : {}),
      }));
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

    reset: () => {
      downloadStateSeq++;
      set(emptyUpdateFields());
    },
  };
};

export const useUpdateStore = create<UpdateStore>()((...args) => ({
  ...emptyUpdateFields(),
  ...createReleaseActions(...args),
  ...createDialogActions(...args),
  ...createDownloadActions(...args),
  ...createInstallActions(...args),
  ...createCheckActions(...args),
}));
