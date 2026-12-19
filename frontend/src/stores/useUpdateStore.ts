import type { ActionSlice } from './actionSlice';
import { create } from 'zustand';
import type { UpdateCheckResult, UpdateDownloadState } from '../types/ipc';
import { StudioApi } from '../ipc/bindings';
import { notify } from './useNotificationStore';
import { useThemeStore } from './useThemeStore';
import { translateMessage } from '../i18n/lookup';
import { createLatestRequestGuard, type LatestRequestGuard } from '../utils/latestRequestGuard';
import { formatErrorMessage } from '../utils/errorMessage';
import { getUpdateAssetPresentation } from '../domain/update/updatePresentation';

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

interface UpdateFields {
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
}

const idleDownloadFields = {
  downloadState: IDLE_DOWNLOAD_STATE,
  installing: false,
  installerLaunched: false,
  autoInstallError: null,
  beaconMinimized: false,
};

const noReleaseFields = {
  ...idleDownloadFields,
  activeRelease: null,
  hasNewVersionBadge: false,
  showUpdateDialog: false,
};

const initialUpdateFields: UpdateFields = {
  ...noReleaseFields,
  isChecking: false,
  startingDownload: false,
  cancelingDownload: false,
  launchingInstaller: false,
  quittingForUpdate: false,
  updateRestrictedError: null,
  showUpdateRestrictedDialog: false,
  startupCheckStarted: false,
  lastAutoCheckAttemptAt: 0,
};

// 版本通知与下载进度可以独立到达。旧快照不能覆盖新版本，进度先到时仍可补齐版本信息。
interface UpdateGuards {
  releaseSeq: number;
  downloadStateSeq: number;
  snapshotReads: LatestRequestGuard;
  downloadReads: LatestRequestGuard;
}

function downloadFields(downloadState: UpdateDownloadState) {
  const { status } = downloadState;
  return {
    downloadState,
    ...(status === 'failed' || status === 'idle' ? { installing: false } : {}),
    ...(status !== 'completed' ? { autoInstallError: null, installerLaunched: false } : {}),
    ...(status === 'downloading' || status === 'completed' || status === 'failed' ? { beaconMinimized: false } : {}),
  };
}

function stripUpdateErrorTag(message: string): string {
  return message.replace(/^\[(rate_limited|server_error|network_error)\]\s*/, '');
}

const AUTO_UPDATE_FOCUS_COOLDOWN_MS = 30 * 60 * 1000;

interface UpdateStore extends UpdateFields {
  applyEvent: (result: UpdateCheckResult | null, download?: UpdateDownloadState) => void;
  setDownloadState: (state: UpdateDownloadState) => void;
  setBeaconMinimized: (minimized: boolean) => void;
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

const createReleaseActions = (
  guards: UpdateGuards,
  ...[set, get]: Parameters<ActionSlice<UpdateStore, 'applyEvent'>>
): Pick<UpdateStore, 'applyEvent' | 'setDownloadState' | 'setBeaconMinimized' | 'setShowUpdateRestrictedDialog'> => ({
  applyEvent: (result, download) => {
    guards.releaseSeq++;
    if (!result?.has_update) {
      guards.downloadStateSeq++;
      set(noReleaseFields);
      return;
    }
    const previous = get().activeRelease?.latest_version;
    const versionChanged = previous && previous !== result.latest_version;
    if (versionChanged || download) guards.downloadStateSeq++;
    set({
      activeRelease: result,
      hasNewVersionBadge: true,
      ...(versionChanged ? idleDownloadFields : {}),
      ...(download ? downloadFields(download) : {}),
    });
  },

  setDownloadState: (downloadState) => {
    guards.downloadStateSeq++;
    set({
      ...downloadFields(downloadState),
      hasNewVersionBadge: Boolean(get().activeRelease?.has_update),
    });
  },

  setBeaconMinimized: (beaconMinimized) => set({ beaconMinimized }),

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
        get().applyEvent(result);
        set({ showUpdateDialog: true });
      } catch (err: unknown) {
        set({
          updateRestrictedError: stripUpdateErrorTag(
            formatErrorMessage(err, storeMessage('storeUpdateCheckFailed')),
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
    if (get().activeRelease?.latest_version === release.latest_version) {
      get().applyEvent(null);
    }
    notify.info(storeMessage('storeUpdateIgnoredNotice', { version: release.latest_version }));
  },
});

const createDownloadActions = (
  guards: UpdateGuards,
  ...[set, get]: Parameters<ActionSlice<UpdateStore, 'refreshDownloadState'>>
): Pick<UpdateStore, 'refreshDownloadState' | 'syncFromSnapshot' | 'startDownload' | 'cancelDownload'> => ({
  refreshDownloadState: async () => {
    const request = guards.downloadReads.next();
    const seq = guards.downloadStateSeq;
    const state = await StudioApi.getUpdateDownloadState();
    if (state && guards.downloadReads.isCurrent(request) && seq === guards.downloadStateSeq) {
      get().setDownloadState(state);
    }
  },

  syncFromSnapshot: async () => {
    const request = guards.snapshotReads.next();
    const downloadRequest = guards.downloadReads.next();
    const releaseAtStart = guards.releaseSeq;
    const downloadAtStart = guards.downloadStateSeq;
    const snapshot = await StudioApi.getUpdateSnapshot();
    if (!snapshot || !guards.snapshotReads.isCurrent(request)) return;

    const release = snapshot.release?.has_update ? snapshot.release : null;
    const download = snapshot.download_state?.status ? snapshot.download_state : IDLE_DOWNLOAD_STATE;
    const freshDownload = guards.downloadReads.isCurrent(downloadRequest) && downloadAtStart === guards.downloadStateSeq;
    if (releaseAtStart !== guards.releaseSeq) {
      if (freshDownload && release && release.latest_version === get().activeRelease?.latest_version) {
        get().setDownloadState(download);
      }
      return;
    }
    if (release || downloadAtStart === guards.downloadStateSeq) {
      get().applyEvent(release, freshDownload ? download : undefined);
    }
  },

  startDownload: async () => {
    const { activeRelease, downloadState, startingDownload, installing } = get();
    if (!activeRelease?.has_update || !activeRelease.download_url) return;
    const asset = getUpdateAssetPresentation(activeRelease, downloadState);
    if (!asset.name || startingDownload || installing || downloadState.status === 'downloading') return;
    if (downloadState.status === 'completed' && asset.matchesDownload) return;

    const prevState = downloadState;
    const reqSeq = ++guards.downloadStateSeq;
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
        if (guards.downloadStateSeq === reqSeq) {
          get().setDownloadState(latest);
        }
        return;
      }
      if (guards.downloadStateSeq === reqSeq) {
        guards.downloadStateSeq++;
        set({ downloadState: latest?.status ? latest : prevState });
      }
      notify.error(formatErrorMessage(err, storeMessage('storeUpdateStartDownloadFailed')));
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
          error: formatErrorMessage(err, 'Unknown error'),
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
      const error = formatErrorMessage(err, 'Unknown error');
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
      const error = formatErrorMessage(err, 'Unknown error');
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
      const error = formatErrorMessage(err, 'Unknown error');
      notify.error(storeMessage('storeUpdateQuitFailed', { error }));
    }
  },
});

const createCheckActions = (
  guards: UpdateGuards,
  ...[set, get]: Parameters<ActionSlice<UpdateStore, 'checkForUpdates'>>
): Pick<UpdateStore, 'checkForUpdates' | 'checkForUpdatesOnStartup' | 'maybeCheckForUpdatesOnFocus' | 'reset'> => {
  const executeUpdateCheck = async (options: { isManual: boolean; preserveBadgeOnError?: boolean }) => {
    const { isManual, preserveBadgeOnError = false } = options;
    try {
      const result = await StudioApi.checkForUpdate();
      set({ updateRestrictedError: null });
      get().applyEvent(result);
      if (!result?.has_update) {
        if (isManual) notify.success(storeMessage('storeUpdateAlreadyLatest'));
        return;
      }
      if (isManual) set({ showUpdateDialog: true });
      await get().refreshDownloadState();
    } catch (err: unknown) {
      const message = formatErrorMessage(err, storeMessage('storeUpdateCheckFailed'));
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
      guards.releaseSeq++;
      guards.downloadStateSeq++;
      set(initialUpdateFields);
    },
  };
};

export const useUpdateStore = create<UpdateStore>()((...args) => {
  const guards: UpdateGuards = {
    releaseSeq: 0,
    downloadStateSeq: 0,
    snapshotReads: createLatestRequestGuard(),
    downloadReads: createLatestRequestGuard(),
  };
  return {
    ...initialUpdateFields,
    ...createReleaseActions(guards, ...args),
    ...createDialogActions(...args),
    ...createDownloadActions(guards, ...args),
    ...createInstallActions(...args),
    ...createCheckActions(guards, ...args),
  };
});
