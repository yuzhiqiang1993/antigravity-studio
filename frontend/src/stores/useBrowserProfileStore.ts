import { create } from 'zustand';
import { StudioApi } from '../ipc/bindings';
import { registerExternalOpenFallbackHandler } from '../ipc/domains/system';
import type {
  AddCustomBrowserRequest,
  BrowserEnvironmentSnapshot,
  BrowserLaunchTarget,
  CreateManagedBrowserProfileRequest,
  ExternalURLOpenResult,
  ManagedBrowserProfile,
  UpdateManagedBrowserProfileRequest,
} from '../types/ipc';
import { translateMessage } from '../i18n';
import { useThemeStore } from './useThemeStore';
import { notify } from './useNotificationStore';

export interface OpenExternalOptions {
  accountId?: string;
  overrideTarget?: BrowserLaunchTarget | null;
  silentSuccess?: boolean;
}

interface BrowserProfileStoreState {
  snapshot: BrowserEnvironmentSnapshot | null;
  loading: boolean;
  loaded: boolean;
  error: string | null;
  refresh: () => Promise<BrowserEnvironmentSnapshot | null>;
  ensureLoaded: () => Promise<BrowserEnvironmentSnapshot | null>;
  setDefaultTarget: (target: BrowserLaunchTarget) => Promise<void>;
  bindAccountTarget: (accountID: string, target: BrowserLaunchTarget) => Promise<void>;
  createManagedProfile: (req: CreateManagedBrowserProfileRequest) => Promise<ManagedBrowserProfile>;
  updateManagedProfile: (req: UpdateManagedBrowserProfileRequest) => Promise<ManagedBrowserProfile>;
  deleteManagedProfile: (profileID: string) => Promise<void>;
  clearManagedProfileCache: (profileID: string) => Promise<number>;
  closeManagedProfile: (profileID: string) => Promise<void>;
  closeAllManagedProfiles: () => Promise<number>;
  setProfilesRootDir: (dir: string) => Promise<void>;
  setLaunchURLs: (urls: string[]) => Promise<void>;
  addCustomBrowser: (req: AddCustomBrowserRequest) => Promise<void>;
  removeCustomBrowser: (browserID: string) => Promise<void>;
  openExternalUrl: (url: string, opts?: OpenExternalOptions) => Promise<ExternalURLOpenResult | null>;
  launchBrowserSession: (opts?: OpenExternalOptions & { primaryUrl?: string }) => Promise<ExternalURLOpenResult | null>;
}

let inFlightRefresh: Promise<BrowserEnvironmentSnapshot | null> | null = null;

registerExternalOpenFallbackHandler((reason) => {
  const lang = useThemeStore.getState().language;
  notify.warning(
    translateMessage(lang, 'browserToastFallback', {
      reason: reason || translateMessage(lang, 'commonUnknownError'),
    }),
  );
});

function refreshEnvironment(
  set: (partial: Partial<BrowserProfileStoreState>) => void,
): Promise<BrowserEnvironmentSnapshot | null> {
  if (inFlightRefresh) return inFlightRefresh;
  set({ loading: true, error: null });
  inFlightRefresh = StudioApi.listBrowserEnvironment()
    .then((snap) => {
      set({ snapshot: snap, loading: false, loaded: true, error: null });
      return snap;
    })
    .catch((err: unknown) => {
      const msg = err instanceof Error ? err.message : String(err || 'unknown error');
      set({ loading: false, error: msg });
      return null;
    })
    .finally(() => {
      inFlightRefresh = null;
    });
  return inFlightRefresh;
}

function reportBrowserLaunchFeedback(
  res: ExternalURLOpenResult,
  opts: OpenExternalOptions | undefined,
  get: () => BrowserProfileStoreState,
) {
  const lang = useThemeStore.getState().language;
  if (res.used_fallback) {
    notify.warning(
      translateMessage(lang, 'browserToastFallback', {
        reason: res.fallback_reason || translateMessage(lang, 'commonUnknownError'),
      }),
    );
  } else if (res.proxy_skipped_reason === 'proxy_auth_unsupported') {
    notify.info(translateMessage(lang, 'browserToastProxyAuthSkipped'));
  } else if (!opts?.silentSuccess && res.resolved_label && res.resolved_label !== 'system_default') {
    const fpTag = res.fingerprint_id ? `FP #${res.fingerprint_id.slice(0, 6)}` : '';
    const details = [res.resolved_label, res.proxy_applied, res.timezone_applied, fpTag].filter(Boolean).join(' · ');
    notify.success(translateMessage(lang, 'browserToastOpened', { target: details }));
  }
  if (opts?.overrideTarget?.mode === 'managed_profile' || get().snapshot?.managed_profiles.length) {
    window.setTimeout(() => {
      void get().refresh();
    }, 900);
  }
}

async function openExternalWithFeedback(
  url: string,
  opts: OpenExternalOptions | undefined,
  get: () => BrowserProfileStoreState,
): Promise<ExternalURLOpenResult | null> {
  const lang = useThemeStore.getState().language;
  try {
    const res = await StudioApi.openExternalURLForAccount(
      url,
      opts?.accountId ?? '',
      opts?.overrideTarget ?? null,
    );
    reportBrowserLaunchFeedback(res, opts, get);
    return res;
  } catch (err: unknown) {
    const msg = err instanceof Error ? err.message : String(err || '');
    notify.error(translateMessage(lang, 'browserToastActionFailed', { error: msg }));
    return null;
  }
}

async function launchBrowserSessionWithFeedback(
  opts: (OpenExternalOptions & { primaryUrl?: string }) | undefined,
  get: () => BrowserProfileStoreState,
): Promise<ExternalURLOpenResult | null> {
  const lang = useThemeStore.getState().language;
  try {
    const res = await StudioApi.launchBrowserProfileSession(
      opts?.accountId ?? '',
      opts?.overrideTarget ?? null,
      opts?.primaryUrl ?? '',
    );
    reportBrowserLaunchFeedback(res, opts, get);
    return res;
  } catch (err: unknown) {
    const msg = err instanceof Error ? err.message : String(err || '');
    notify.error(translateMessage(lang, 'browserToastActionFailed', { error: msg }));
    return null;
  }
}

export const useBrowserProfileStore = create<BrowserProfileStoreState>((set, get) => ({
  snapshot: null,
  loading: false,
  loaded: false,
  error: null,
  refresh: () => refreshEnvironment(set),
  ensureLoaded: async () => {
    const cur = get();
    return cur.loaded && cur.snapshot ? cur.snapshot : cur.refresh();
  },
  setDefaultTarget: async (target) => {
    await StudioApi.setDefaultExternalBrowser(target);
    await get().refresh();
  },
  bindAccountTarget: async (accountID, target) => {
    await StudioApi.bindAccountBrowserProfile(accountID, target);
    await get().refresh();
  },
  createManagedProfile: async (req) => {
    const created = await StudioApi.createManagedBrowserProfile(req);
    await get().refresh();
    return created;
  },
  updateManagedProfile: async (req) => {
    const updated = await StudioApi.updateManagedBrowserProfile(req);
    await get().refresh();
    return updated;
  },
  deleteManagedProfile: async (profileID) => {
    await StudioApi.deleteManagedBrowserProfile(profileID);
    await get().refresh();
  },
  clearManagedProfileCache: async (profileID) => {
    const freed = await StudioApi.clearManagedBrowserProfileCache(profileID);
    await get().refresh();
    return freed;
  },
  closeManagedProfile: async (profileID) => {
    await StudioApi.closeManagedBrowserProfile(profileID);
    await get().refresh();
  },
  closeAllManagedProfiles: async () => {
    const closed = await StudioApi.closeAllManagedBrowserProfiles();
    await get().refresh();
    return closed;
  },
  setProfilesRootDir: async (dir) => {
    await StudioApi.setBrowserProfilesRootDir(dir);
    await get().refresh();
  },
  setLaunchURLs: async (urls) => {
    await StudioApi.setBrowserLaunchURLs(urls);
    await get().refresh();
  },
  addCustomBrowser: async (req) => {
    await StudioApi.addCustomBrowser(req);
    await get().refresh();
  },
  removeCustomBrowser: async (browserID) => {
    await StudioApi.removeCustomBrowser(browserID);
    await get().refresh();
  },
  openExternalUrl: (url, opts) => openExternalWithFeedback(url, opts, get),
  launchBrowserSession: (opts) => launchBrowserSessionWithFeedback(opts, get),
}));
