import type { ActionSlice } from './actionSlice';
import { create } from 'zustand';
import { StudioApi } from '../ipc/bindings';
import { StudioEvents } from '../ipc/events';
import type { ComposerHUDConfig, HostCDPStatus, TitleModelOption } from '../types/ipc';
import {
  DEFAULT_COMPOSER_HUD_CONFIG,
  normalizeCdpHostKey,
  normalizeComposerConfig,
} from '../domain/host/cdpLogic';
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

interface HostCdpStoreGuards {
  probeGuard: ReturnType<typeof createLatestRequestGuard>;
  configGuard: ReturnType<typeof createLatestRequestGuard>;
  modelOptionsGuard: ReturnType<typeof createLatestRequestGuard>;
}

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

const createStatusActions = (
  guards: HostCdpStoreGuards,
  ...[set, get]: Parameters<ActionSlice<HostCdpStoreState, 'fetchStatus'>>
): Pick<HostCdpStoreState, 'fetchStatus' | 'setStatuses' | 'enableDebug' | 'injectHost' | 'stopHost'> => ({
  fetchStatus: async (silent = false) => {
    const gen = guards.probeGuard.next();
    if (!silent) {
      set({ isProbing: true, lastError: null });
    }
    try {
      const next = await StudioApi.getHostCDPStatus();
      if (!guards.probeGuard.isCurrent(gen)) return;
      set((state) => ({
        statuses: Array.isArray(next) ? next : [],
        statusesLoaded: true,
        isProbing: false,
        lastError: null,
        restartNoticeHosts: pruneResolvedRestartNotices(state.restartNoticeHosts, next ?? []),
      }));
    } catch (err) {
      if (!guards.probeGuard.isCurrent(gen)) return;
      set({
        isProbing: false,
        statusesLoaded: true,
        lastError: extractErrorMessage(err),
      });
    }
  },

  setStatuses: (statuses) => {
    guards.probeGuard.invalidate();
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

const createComposerActions = (
  guards: HostCdpStoreGuards,
  ...[set, get]: Parameters<ActionSlice<HostCdpStoreState, 'fetchConfig'>>
): Pick<HostCdpStoreState, 'fetchConfig' | 'fetchOptimizeModelOptions' | 'applyComposerConfig' | 'saveConfig'> => ({
  fetchConfig: async () => {
    if (get().isSavingConfig) return;
    const gen = guards.configGuard.next();
    try {
      const raw = await StudioApi.getComposerConfig();
      if (!guards.configGuard.isCurrent(gen)) return;
      set({
        config: normalizeComposerConfig(raw),
        configLoaded: true,
      });
    } catch (err) {
      if (!guards.configGuard.isCurrent(gen)) return;
      set({ configLoaded: false, lastError: extractErrorMessage(err) });
    }
  },

  fetchOptimizeModelOptions: async () => {
    const gen = guards.modelOptionsGuard.next();
    try {
      const next = await StudioApi.getPromptOptimizeModelOptions();
      if (guards.modelOptionsGuard.isCurrent(gen)) set({ optimizeModelOptions: Array.isArray(next) ? next : null });
    } catch {
      if (guards.modelOptionsGuard.isCurrent(gen)) set({ optimizeModelOptions: null });
    }
  },

  applyComposerConfig: (cfg) => {
    if (!cfg) return;
    guards.configGuard.invalidate();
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
    guards.configGuard.invalidate();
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

export const useHostCdpStore = create<HostCdpStoreState>()((...args) => {
  const guards: HostCdpStoreGuards = {
    probeGuard: createLatestRequestGuard(),
    configGuard: createLatestRequestGuard(),
    modelOptionsGuard: createLatestRequestGuard(),
  };
  return {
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
    ...createStatusActions(guards, ...args),
    ...createComposerActions(guards, ...args),
  };
});

/**
 * 显式绑定宿主 CDP 状态与配置变更全局事件（由应用运行时统一托管生命周期）。
 */
export function bindHostCdpEvents(): () => void {
  const unbindStatus = StudioEvents.onHostCDPStatusChanged((statuses) => {
    useHostCdpStore.getState().setStatuses(statuses);
  });
  const unbindHost = StudioEvents.onHostStatusChanged(() => {
    if (typeof document !== 'undefined' && document.visibilityState === 'hidden') return;
    const store = useHostCdpStore.getState();
    if (store.statusesLoaded) {
      void store.fetchStatus(true);
    }
  });
  const unbindConfig = StudioEvents.onConfigUpdated((nextConfig) => {
    if (nextConfig?.composer_hud && !useHostCdpStore.getState().isSavingConfig) {
      useHostCdpStore.getState().applyComposerConfig(nextConfig.composer_hud);
    }
  });
  return () => {
    unbindStatus();
    unbindHost();
    unbindConfig();
  };
}
