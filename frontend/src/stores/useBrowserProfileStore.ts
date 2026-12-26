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
import { currentMessage, translateMessage } from '../i18n/index.ts';
import { useThemeStore } from './useThemeStore';
import { notify } from './useNotificationStore';

export interface OpenExternalOptions {
  accountId?: string;
  overrideTarget?: BrowserLaunchTarget | null;
  silentSuccess?: boolean;
}

export const BROWSER_REFRESH_INTERVAL_MS = 5_000;

interface BrowserProfileStoreState {
  snapshot: BrowserEnvironmentSnapshot | null;
  loading: boolean;
  loaded: boolean;
  error: string | null;
  refresh: () => Promise<BrowserEnvironmentSnapshot | null>;
  refreshAfterWrite: () => Promise<BrowserEnvironmentSnapshot | null>;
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
let refreshQueued = false;

registerExternalOpenFallbackHandler((reason) => {
  const lang = useThemeStore.getState().language;
  notify.warning(
    translateMessage(lang, 'browserToastFallback', {
      reason: reason || translateMessage(lang, 'commonUnknownError'),
    }),
  );
});

async function readEnvironment() {
  try {
    return { snapshot: await StudioApi.listBrowserEnvironment(), error: null };
  } catch (err) {
    const error = err instanceof Error ? err.message : String(err || currentMessage('commonUnknownError'));
    return { snapshot: null, error };
  }
}

function refreshEnvironment(
  set: (partial: Partial<BrowserProfileStoreState>) => void,
  afterWrite = false,
): Promise<BrowserEnvironmentSnapshot | null> {
  if (inFlightRefresh) {
    // 普通读共享结果。写入使本轮结果失效，多次写入只需在本轮结束后补读一次。
    refreshQueued ||= afterWrite;
    return inFlightRefresh;
  }
  inFlightRefresh = (async () => {
    let result;
    do {
      refreshQueued = false;
      result = await readEnvironment();
    } while (refreshQueued);
    inFlightRefresh = null;
    if (result.snapshot) set({ ...result, loading: false, loaded: true });
    else set({ loading: false, error: result.error });
    return result.snapshot;
  })();
  set({ loading: true, error: null });
  return inFlightRefresh;
}

export function reportBrowserLaunchFeedback(res: ExternalURLOpenResult, opts?: OpenExternalOptions) {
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
  if (opts?.overrideTarget?.mode === 'managed_profile' || useBrowserProfileStore.getState().snapshot?.managed_profiles.length) {
    window.setTimeout(() => {
      void useBrowserProfileStore.getState().refreshAfterWrite();
    }, 900);
  }
}

async function openExternalWithFeedback(
  url: string,
  opts: OpenExternalOptions | undefined,
): Promise<ExternalURLOpenResult | null> {
  const lang = useThemeStore.getState().language;
  try {
    const res = await StudioApi.openExternalURLForAccount(
      url,
      opts?.accountId ?? '',
      opts?.overrideTarget ?? null,
    );
    reportBrowserLaunchFeedback(res, opts);
    return res;
  } catch (err: unknown) {
    const msg = err instanceof Error ? err.message : String(err || '');
    notify.error(translateMessage(lang, 'browserToastActionFailed', { error: msg }));
    return null;
  }
}

async function launchBrowserSessionWithFeedback(
  opts: (OpenExternalOptions & { primaryUrl?: string }) | undefined,
): Promise<ExternalURLOpenResult | null> {
  const lang = useThemeStore.getState().language;
  try {
    const res = await StudioApi.launchBrowserProfileSession(
      opts?.accountId ?? '',
      opts?.overrideTarget ?? null,
      opts?.primaryUrl ?? '',
    );
    reportBrowserLaunchFeedback(res, opts);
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
  refreshAfterWrite: () => refreshEnvironment(set, true),
  ensureLoaded: async () => {
    const cur = get();
    return cur.loaded && !cur.loading && !cur.error && cur.snapshot ? cur.snapshot : cur.refresh();
  },
  setDefaultTarget: async (target) => {
    await StudioApi.setDefaultExternalBrowser(target);
    await get().refreshAfterWrite();
  },
  bindAccountTarget: async (accountID, target) => {
    await StudioApi.bindAccountBrowserProfile(accountID, target);
    await get().refreshAfterWrite();
  },
  createManagedProfile: async (req) => {
    const created = await StudioApi.createManagedBrowserProfile(req);
    await get().refreshAfterWrite();
    return created;
  },
  updateManagedProfile: async (req) => {
    const updated = await StudioApi.updateManagedBrowserProfile(req);
    await get().refreshAfterWrite();
    return updated;
  },
  deleteManagedProfile: async (profileID) => {
    await StudioApi.deleteManagedBrowserProfile(profileID);
    await get().refreshAfterWrite();
  },
  clearManagedProfileCache: async (profileID) => {
    const freed = await StudioApi.clearManagedBrowserProfileCache(profileID);
    await get().refreshAfterWrite();
    return freed;
  },
  closeManagedProfile: async (profileID) => {
    await StudioApi.closeManagedBrowserProfile(profileID);
    await get().refreshAfterWrite();
  },
  closeAllManagedProfiles: async () => {
    const closed = await StudioApi.closeAllManagedBrowserProfiles();
    await get().refreshAfterWrite();
    return closed;
  },
  setProfilesRootDir: async (dir) => {
    await StudioApi.setBrowserProfilesRootDir(dir);
    await get().refreshAfterWrite();
  },
  setLaunchURLs: async (urls) => {
    await StudioApi.setBrowserLaunchURLs(urls);
    await get().refreshAfterWrite();
  },
  addCustomBrowser: async (req) => {
    await StudioApi.addCustomBrowser(req);
    await get().refreshAfterWrite();
  },
  removeCustomBrowser: async (browserID) => {
    await StudioApi.removeCustomBrowser(browserID);
    await get().refreshAfterWrite();
  },
  openExternalUrl: openExternalWithFeedback,
  launchBrowserSession: launchBrowserSessionWithFeedback,
}));
