import { create } from 'zustand';
import { StudioApi } from '../ipc/bindings';
import { StudioEvents } from '../ipc/events';
import type { ComposerHUDConfig, HostCDPStatus, TitleModelOption } from '../mygo';
import {
  DEFAULT_COMPOSER_HUD_CONFIG,
  normalizeCdpHostKey,
  normalizeComposerConfig,
} from '../components/hostCdpLogic';

export interface HostCdpActionResult {
  ok: boolean;
  error?: string;
}

interface HostCdpStoreState {
  statuses: HostCDPStatus[];
  statusesLoaded: boolean;
  config: ComposerHUDConfig;
  configLoaded: boolean;
  optimizeModelOptions: TitleModelOption[];
  isProbing: boolean;
  pendingActionHost: string | null;
  isSavingConfig: boolean;
  restartNoticeHosts: Record<string, boolean>;
  lastError: string | null;

  fetchStatus: (silent?: boolean) => Promise<void>;
  fetchConfig: () => Promise<void>;
  fetchOptimizeModelOptions: () => Promise<void>;
  setStatuses: (statuses: HostCDPStatus[]) => void;
  applyComposerConfig: (cfg?: Partial<ComposerHUDConfig> | null) => void;
  enableDebug: (hostType: string) => Promise<HostCdpActionResult>;
  injectHost: (hostType?: string) => Promise<HostCdpActionResult>;
  stopHost: (hostType?: string) => Promise<HostCdpActionResult>;
  saveConfig: (patch: Partial<ComposerHUDConfig>) => Promise<{ ok: boolean; config: ComposerHUDConfig; error?: string }>;
}

let probeGeneration = 0;
let configGeneration = 0;
let activeSubscribers = 0;
let unbindStatusEvent: (() => void) | null = null;
let unbindHostEvent: (() => void) | null = null;
let unbindConfigEvent: (() => void) | null = null;

function extractErrorMessage(err: unknown): string {
  if (err instanceof Error && err.message.trim()) return err.message.trim();
  if (typeof err === 'string' && err.trim()) return err.trim();
  return 'Unknown error';
}

function pruneResolvedRestartNotices(
  prev: Record<string, boolean>,
  statuses: readonly HostCDPStatus[],
): Record<string, boolean> {
  let changed = false;
  const next = { ...prev };
  for (const item of statuses) {
    const key = normalizeCdpHostKey(item?.host_type);
    if (!key) continue;
    if (next[key] && (item.debug_enabled || item.is_injected)) {
      delete next[key];
      changed = true;
    }
  }
  return changed ? next : prev;
}

export const useHostCdpStore = create<HostCdpStoreState>()((set, get) => ({
  statuses: [],
  statusesLoaded: false,
  config: DEFAULT_COMPOSER_HUD_CONFIG,
  configLoaded: false,
  optimizeModelOptions: [],
  isProbing: false,
  pendingActionHost: null,
  isSavingConfig: false,
  restartNoticeHosts: {},
  lastError: null,

  fetchStatus: async (silent = false) => {
    const gen = ++probeGeneration;
    if (!silent) {
      set({ isProbing: true, lastError: null });
    }
    try {
      const next = await StudioApi.getHostCDPStatus();
      if (gen !== probeGeneration) return;
      set((state) => ({
        statuses: Array.isArray(next) ? next : [],
        statusesLoaded: true,
        isProbing: false,
        lastError: null,
        restartNoticeHosts: pruneResolvedRestartNotices(state.restartNoticeHosts, next ?? []),
      }));
    } catch (err) {
      if (gen !== probeGeneration) return;
      set({
        isProbing: false,
        statusesLoaded: true,
        lastError: extractErrorMessage(err),
      });
    }
  },

  fetchConfig: async () => {
    const gen = ++configGeneration;
    try {
      const raw = await StudioApi.getComposerConfig();
      if (gen !== configGeneration) return;
      set({
        config: normalizeComposerConfig(raw),
        configLoaded: true,
      });
    } catch {
      if (gen !== configGeneration) return;
      set({ configLoaded: true });
    }
  },

  fetchOptimizeModelOptions: async () => {
    try {
      const next = await StudioApi.getPromptOptimizeModelOptions();
      set({ optimizeModelOptions: Array.isArray(next) ? next : [] });
    } catch {
      // ignore fallback errors
    }
  },

  setStatuses: (statuses) => {
    probeGeneration += 1;
    const list = Array.isArray(statuses) ? statuses : [];
    set((state) => ({
      statuses: list,
      statusesLoaded: true,
      isProbing: false,
      lastError: null,
      restartNoticeHosts: pruneResolvedRestartNotices(state.restartNoticeHosts, list),
    }));
  },

  applyComposerConfig: (cfg) => {
    if (!cfg) return;
    configGeneration += 1;
    set({
      config: normalizeComposerConfig(cfg),
      configLoaded: true,
    });
  },

  enableDebug: async (hostType) => {
    const hostKey = normalizeCdpHostKey(hostType) ?? hostType;
    set({ pendingActionHost: hostKey, lastError: null });
    try {
      await StudioApi.enableHostCDPDebug(hostKey);
      set((state) => ({
        restartNoticeHosts: {
          ...state.restartNoticeHosts,
          [hostKey]: true,
        },
      }));
      await get().fetchStatus(true);
      set({ pendingActionHost: null });
      return { ok: true };
    } catch (err) {
      const message = extractErrorMessage(err);
      set({ pendingActionHost: null, lastError: message });
      return { ok: false, error: message };
    }
  },

  injectHost: async (hostType = 'all') => {
    const target = hostType === 'all' ? 'all' : normalizeCdpHostKey(hostType) ?? hostType;
    set({ pendingActionHost: target, lastError: null });
    try {
      await StudioApi.injectHostComposer(target);
      await get().fetchStatus(true);
      set({ pendingActionHost: null });
      return { ok: true };
    } catch (err) {
      const message = extractErrorMessage(err);
      await get().fetchStatus(true);
      set({ pendingActionHost: null, lastError: message });
      return { ok: false, error: message };
    }
  },

  stopHost: async (hostType = 'all') => {
    const target = hostType === 'all' ? 'all' : normalizeCdpHostKey(hostType) ?? hostType;
    set({ pendingActionHost: target, lastError: null });
    try {
      await StudioApi.stopHostComposer(target);
      await get().fetchStatus(true);
      set({ pendingActionHost: null });
      return { ok: true };
    } catch (err) {
      const message = extractErrorMessage(err);
      await get().fetchStatus(true);
      set({ pendingActionHost: null, lastError: message });
      return { ok: false, error: message };
    }
  },

  saveConfig: async (patch) => {
    const prevConfig = get().config;
    const nextConfig = normalizeComposerConfig({ ...prevConfig, ...patch });
    configGeneration += 1;
    set({ config: nextConfig, isSavingConfig: true, lastError: null });
    try {
      await StudioApi.saveComposerConfig(nextConfig);
      // 回读一次后端规范化结果，确保前后端一致
      const confirmed = normalizeComposerConfig(await StudioApi.getComposerConfig());
      set({
        config: confirmed,
        configLoaded: true,
        isSavingConfig: false,
      });
      return { ok: true, config: confirmed };
    } catch (err) {
      const message = extractErrorMessage(err);
      set({
        config: prevConfig,
        isSavingConfig: false,
        lastError: message,
      });
      return { ok: false, config: prevConfig, error: message };
    }
  },
}));

/**
 * 订阅宿主 CDP 状态与配置变更事件（引用计数复用，页面卸载时自动清理监听）。
 */
export function acquireHostCdpSubscription(): () => void {
  activeSubscribers += 1;
  if (activeSubscribers === 1) {
    const store = useHostCdpStore.getState();
    void store.fetchStatus(store.statusesLoaded);
    if (!store.configLoaded) {
      void store.fetchConfig();
    }
    void store.fetchOptimizeModelOptions();

    unbindStatusEvent = StudioEvents.onHostCDPStatusChanged((statuses) => {
      useHostCdpStore.getState().setStatuses(statuses);
    });
    unbindHostEvent = StudioEvents.onHostStatusChanged(() => {
      void useHostCdpStore.getState().fetchStatus(true);
    });
    unbindConfigEvent = StudioEvents.onConfigUpdated((nextConfig) => {
      if (nextConfig?.composer_hud && !useHostCdpStore.getState().isSavingConfig) {
        useHostCdpStore.getState().applyComposerConfig(nextConfig.composer_hud);
      }
    });
  }

  let disposed = false;
  return () => {
    if (disposed) return;
    disposed = true;
    activeSubscribers = Math.max(0, activeSubscribers - 1);
    if (activeSubscribers === 0) {
      unbindStatusEvent?.();
      unbindHostEvent?.();
      unbindConfigEvent?.();
      unbindStatusEvent = null;
      unbindHostEvent = null;
      unbindConfigEvent = null;
    }
  };
}
