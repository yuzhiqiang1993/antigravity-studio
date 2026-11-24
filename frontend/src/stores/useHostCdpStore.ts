import type { ActionSlice } from './actionSlice';
import { create } from 'zustand';
import { StudioApi } from '../ipc/bindings';
import { StudioEvents } from '../ipc/events';
import type { ComposerHUDConfig, HostCDPStatus, TitleModelOption } from '../types/ipc';
import {
  DEFAULT_COMPOSER_HUD_CONFIG,
  normalizeCdpHostKey,
  normalizeComposerConfig,
} from '../components/hostCdpLogic';
import { createLatestRequestGuard } from '../utils/latestRequestGuard';

export interface HostCdpActionResult {
  ok: boolean;
  error?: string;
}

interface HostCdpStoreState {
  statuses: HostCDPStatus[];
  statusesLoaded: boolean;
  config: ComposerHUDConfig;
  configLoaded: boolean;
  optimizeModelOptions: TitleModelOption[] | null;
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
  saveConfig: (patch: Partial<ComposerHUDConfig>) => Promise<{ ok: boolean; config: ComposerHUDConfig; error?: string; writtenButUnconfirmed?: boolean }>;
}

const probeGuard = createLatestRequestGuard();
const configGuard = createLatestRequestGuard();
const modelOptionsGuard = createLatestRequestGuard();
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

const createStatusActions: ActionSlice<HostCdpStoreState,
  'fetchStatus' | 'setStatuses' | 'enableDebug' | 'injectHost' | 'stopHost'
> = (set, get) => ({
  fetchStatus: async (silent = false) => {
    const gen = probeGuard.next();
    if (!silent) {
      set({ isProbing: true, lastError: null });
    }
    try {
      const next = await StudioApi.getHostCDPStatus();
      if (!probeGuard.isCurrent(gen)) return;
      set((state) => ({
        statuses: Array.isArray(next) ? next : [],
        statusesLoaded: true,
        isProbing: false,
        lastError: null,
        restartNoticeHosts: pruneResolvedRestartNotices(state.restartNoticeHosts, next ?? []),
      }));
    } catch (err) {
      if (!probeGuard.isCurrent(gen)) return;
      set({
        isProbing: false,
        statusesLoaded: true,
        lastError: extractErrorMessage(err),
      });
    }
  },

  setStatuses: (statuses) => {
    probeGuard.invalidate();
    const list = Array.isArray(statuses) ? statuses : [];
    set((state) => ({
      statuses: list,
      statusesLoaded: true,
      isProbing: false,
      lastError: null,
      restartNoticeHosts: pruneResolvedRestartNotices(state.restartNoticeHosts, list),
    }));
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
});

const createComposerActions: ActionSlice<HostCdpStoreState,
  'fetchConfig' | 'fetchOptimizeModelOptions' | 'applyComposerConfig' | 'saveConfig'
> = (set, get) => ({
  fetchConfig: async () => {
    if (get().isSavingConfig) return;
    const gen = configGuard.next();
    try {
      const raw = await StudioApi.getComposerConfig();
      if (!configGuard.isCurrent(gen)) return;
      set({
        config: normalizeComposerConfig(raw),
        configLoaded: true,
      });
    } catch (err) {
      if (!configGuard.isCurrent(gen)) return;
      set({ configLoaded: false, lastError: extractErrorMessage(err) });
    }
  },

  fetchOptimizeModelOptions: async () => {
    const gen = modelOptionsGuard.next();
    try {
      const next = await StudioApi.getPromptOptimizeModelOptions();
      if (modelOptionsGuard.isCurrent(gen)) set({ optimizeModelOptions: Array.isArray(next) ? next : null });
    } catch {
      if (modelOptionsGuard.isCurrent(gen)) set({ optimizeModelOptions: null });
    }
  },

  applyComposerConfig: (cfg) => {
    if (!cfg) return;
    configGuard.invalidate();
    set({
      config: normalizeComposerConfig(cfg),
      configLoaded: true,
    });
  },

  saveConfig: async (patch) => {
    const { config: prevConfig, configLoaded, isSavingConfig } = get();
    if (!configLoaded || isSavingConfig) {
      return { ok: false, config: prevConfig, error: 'Composer HUD configuration is not ready for editing' };
    }
    const nextConfig = normalizeComposerConfig({ ...prevConfig, ...patch });
    configGuard.invalidate();
    // HUD 使用后端已保存的模型；写入完成前不要将新 ID 展示为已选。
    set({ isSavingConfig: true, lastError: null });
    let written = false;
    try {
      await StudioApi.saveComposerConfig(nextConfig);
      written = true;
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
        configLoaded: !written,
        isSavingConfig: false,
        lastError: message,
      });
      return { ok: false, config: prevConfig, error: message, writtenButUnconfirmed: written };
    }
  },
});

export const useHostCdpStore = create<HostCdpStoreState>()((...args) => ({
  statuses: [],
  statusesLoaded: false,
  config: DEFAULT_COMPOSER_HUD_CONFIG,
  configLoaded: false,
  optimizeModelOptions: null,
  isProbing: false,
  pendingActionHost: null,
  isSavingConfig: false,
  restartNoticeHosts: {},
  lastError: null,
  ...createStatusActions(...args),
  ...createComposerActions(...args),
}));

/**
 * 订阅宿主 CDP 状态与配置变更事件（引用计数复用，页面卸载时自动清理监听）。
 */
export function acquireHostCdpSubscription(options?: { includeModelOptions?: boolean }): () => void {
  activeSubscribers += 1;
  if (options?.includeModelOptions !== false) {
    // Reopen settings/dialog with current catalog and BYOK options.
    void useHostCdpStore.getState().fetchOptimizeModelOptions();
  }
  if (activeSubscribers === 1) {
    const store = useHostCdpStore.getState();
    void store.fetchStatus(store.statusesLoaded);

    unbindStatusEvent = StudioEvents.onHostCDPStatusChanged((statuses) => {
      useHostCdpStore.getState().setStatuses(statuses);
    });
    unbindHostEvent = StudioEvents.onHostStatusChanged(() => {
      if (typeof document !== 'undefined' && document.visibilityState === 'hidden') return;
      void useHostCdpStore.getState().fetchStatus(true);
    });
    unbindConfigEvent = StudioEvents.onConfigUpdated((nextConfig) => {
      if (nextConfig?.composer_hud && !useHostCdpStore.getState().isSavingConfig) {
        useHostCdpStore.getState().applyComposerConfig(nextConfig.composer_hud);
      }
    });
  }

  const store = useHostCdpStore.getState();
  if (options?.includeModelOptions !== false && !store.configLoaded) void store.fetchConfig();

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
