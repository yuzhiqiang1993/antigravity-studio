import { currentMessage } from '../i18n/index.ts';
import type { ActionSlice } from './actionSlice';
import { create } from 'zustand';
import { shallow } from 'zustand/shallow';
import { useConfigStore } from './useConfigStore';
import { StudioApi } from '../ipc/bindings';
import { StudioEvents } from '../ipc/events';
import type { ComposerHUDConfig, HostCDPStatus, HostComposerPetPreview, TitleModelOption } from '../types/ipc';
import {
  DEFAULT_COMPOSER_HUD_CONFIG,
  normalizeCdpHostKey,
  normalizeComposerConfig,
  resolveHostCdpState,
} from '../domain/host/cdpLogic';
import { createLatestRequestGuard } from '../utils/latestRequestGuard';
import { formatErrorMessage } from '../utils/errorMessage';

export type HostCdpActionKind = 'enable_debug' | 'inject' | 'stop';

const INJECT_EFFECTIVE_POLL_INTERVAL_MS = 350;
const INJECT_EFFECTIVE_TIMEOUT_MS = 4200;

function waitForNextStatusOrDelay(waiters: Set<() => void>, ms: number): Promise<void> {
  return new Promise((resolve) => {
    const finish = () => {
      clearTimeout(timer);
      waiters.delete(finish);
      resolve();
    };
    const timer = setTimeout(finish, ms);
    waiters.add(finish);
  });
}

interface HostCdpActionResult {
  ok: boolean;
  effective?: boolean;
  error?: string;
}

interface HostCdpStoreState {
  statuses: HostCDPStatus[];
  statusesLoaded: boolean;
  config: ComposerHUDConfig;
  configLoaded: boolean;
  activePet: HostComposerPetPreview | null;
  activePetLoaded: boolean;
  optimizeModelOptions: TitleModelOption[] | null;
  isProbing: boolean;
  pendingActionHost: string | null;
  pendingActionKind: HostCdpActionKind | null;
  isSavingConfig: boolean;
  restartNoticeHosts: Record<string, boolean>;
  lastError: string | null;

  fetchStatus: (silent?: boolean) => Promise<void>;
  fetchConfig: () => Promise<void>;
  fetchActivePet: () => Promise<void>;
  fetchOptimizeModelOptions: () => Promise<void>;
  setStatuses: (statuses: HostCDPStatus[]) => void;
  applyComposerConfig: (cfg?: Partial<ComposerHUDConfig> | null) => void;
  enableDebug: (hostType: string) => Promise<HostCdpActionResult>;
  injectHost: (hostType?: string) => Promise<HostCdpActionResult>;
  stopHost: (hostType?: string) => Promise<HostCdpActionResult>;
  saveConfig: (patch: Partial<ComposerHUDConfig>) => Promise<{ ok: boolean; error?: string; writtenButUnconfirmed?: boolean }>;
}

interface HostCdpStoreGuards {
  statusWaiters: Set<() => void>;
  probeGuard: ReturnType<typeof createLatestRequestGuard>;
  configGuard: ReturnType<typeof createLatestRequestGuard>;
  petGuard: ReturnType<typeof createLatestRequestGuard>;
  modelOptionsGuard: ReturnType<typeof createLatestRequestGuard>;
}

type HostCdpStoreAccess = Parameters<ActionSlice<HostCdpStoreState, 'fetchStatus'>>;

function isHostInjectPendingEffective(
  statuses: HostCdpStoreState['statuses'],
  target: string,
): boolean {
  const candidates = target === 'all'
    ? statuses
    : statuses.filter((item) => (normalizeCdpHostKey(item.host_type) ?? item.host_type) === target);

  return candidates.some((item) => {
    const resolvedState = resolveHostCdpState(item);
    return resolvedState === 'ready' && !item.last_error?.trim();
  });
}

async function waitForInjectEffective(
  get: HostCdpStoreAccess[1],
  waiters: Set<() => void>,
  target: string,
): Promise<boolean> {
  const deadline = Date.now() + INJECT_EFFECTIVE_TIMEOUT_MS;
  while (Date.now() < deadline) {
    if (!isHostInjectPendingEffective(get().statuses, target)) {
      return true;
    }
    const remaining = Math.max(1, Math.min(INJECT_EFFECTIVE_POLL_INTERVAL_MS, deadline - Date.now()));
    await waitForNextStatusOrDelay(waiters, remaining);
    if (!isHostInjectPendingEffective(get().statuses, target)) {
      return true;
    }
    await get().fetchStatus(true);
  }
  return !isHostInjectPendingEffective(get().statuses, target);
}

async function runHostComposerAction(
  set: HostCdpStoreAccess[0],
  get: HostCdpStoreAccess[1],
  waiters: Set<() => void>,
  hostType: string,
  kind: HostCdpActionKind,
  run: (target: string) => Promise<void>,
): Promise<HostCdpActionResult> {
  if (get().pendingActionHost !== null) {
    return { ok: false, error: currentMessage('hostActionInProgress') };
  }
  const target = hostType === 'all' ? 'all' : normalizeCdpHostKey(hostType) ?? hostType;
  set({ pendingActionHost: target, pendingActionKind: kind, lastError: null });
  try {
    await run(target);
    await get().fetchStatus(true);
    let effective = true;
    if (kind === 'inject') {
      effective = await waitForInjectEffective(get, waiters, target);
    }
    set({ pendingActionHost: null, pendingActionKind: null });
    return { ok: true, effective };
  } catch (err) {
    const message = formatErrorMessage(err, currentMessage('commonUnknownError'));
    await get().fetchStatus(true);
    set({ pendingActionHost: null, pendingActionKind: null, lastError: message });
    return { ok: false, error: message };
  }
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
    if (next[key] && (item.debug_enabled || item.is_injected || !item.is_running || item.argv_configured === false)) {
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
        lastError: formatErrorMessage(err, currentMessage('commonUnknownError')),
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
    for (const wake of guards.statusWaiters) wake();
  },

  enableDebug: async (hostType) => {
    if (get().pendingActionHost !== null) {
      return { ok: false, error: currentMessage('hostActionInProgress') };
    }
    const hostKey = normalizeCdpHostKey(hostType) ?? hostType;
    set({ pendingActionHost: hostKey, pendingActionKind: 'enable_debug', lastError: null });
    try {
      await StudioApi.enableHostCDPDebug(hostKey);
      await get().fetchStatus(true);
      const matched = get().statuses.find(
        (item) => (normalizeCdpHostKey(item.host_type) ?? item.host_type) === hostKey,
      );
      const needsRestartNotice = !matched || (matched.is_running && !matched.debug_enabled && !matched.is_injected);
      set((state) => ({
        pendingActionHost: null,
        pendingActionKind: null,
        restartNoticeHosts: needsRestartNotice
          ? { ...state.restartNoticeHosts, [hostKey]: true }
          : state.restartNoticeHosts,
      }));
      return { ok: true };
    } catch (err) {
      const message = formatErrorMessage(err, currentMessage('commonUnknownError'));
      set({ pendingActionHost: null, pendingActionKind: null, lastError: message });
      return { ok: false, error: message };
    }
  },

  injectHost: (hostType = 'all') => runHostComposerAction(
    set,
    get,
    guards.statusWaiters,
    hostType,
    'inject',
    (target) => StudioApi.injectHostComposer(target),
  ),

  stopHost: (hostType = 'all') => runHostComposerAction(
    set,
    get,
    guards.statusWaiters,
    hostType,
    'stop',
    (target) => StudioApi.stopHostComposer(target),
  ),
});

const createComposerActions = (
  guards: HostCdpStoreGuards,
  ...[set, get]: Parameters<ActionSlice<HostCdpStoreState, 'fetchConfig'>>
): Pick<HostCdpStoreState, 'fetchConfig' | 'fetchActivePet' | 'fetchOptimizeModelOptions' | 'applyComposerConfig' | 'saveConfig'> => ({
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
      set({ configLoaded: false, lastError: formatErrorMessage(err, currentMessage('commonUnknownError')) });
    }
  },

  fetchActivePet: async () => {
    const gen = guards.petGuard.next();
    try {
      const next = await StudioApi.getActiveComposerPet();
      if (!guards.petGuard.isCurrent(gen)) return;
      set({ activePet: next ?? { status: 'no_theme' }, activePetLoaded: true });
    } catch {
      if (!guards.petGuard.isCurrent(gen)) return;
      set({ activePet: { status: 'no_theme' }, activePetLoaded: true });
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
    const config = normalizeComposerConfig(cfg);
    if (get().configLoaded && shallow(config, get().config)) return;
    set({ config, configLoaded: true });
  },

  saveConfig: async (patch) => {
    const { config: prevConfig, configLoaded, isSavingConfig } = get();
    if (!configLoaded || isSavingConfig) {
      return { ok: false, error: currentMessage('hostConfigNotReady') };
    }
    const nextConfig = normalizeComposerConfig({ ...prevConfig, ...patch });
    let request = guards.configGuard.next();
    set({ isSavingConfig: true, lastError: null });
    let written = false;
    try {
      await StudioApi.saveComposerConfig(nextConfig);
      written = true;
      // 已收到本次提交的版本化快照时无需回读。回读期间的新快照优先。
      if (guards.configGuard.isCurrent(request) || !shallow(get().config, nextConfig)) {
        request = guards.configGuard.next();
        const confirmed = await StudioApi.getComposerConfig();
        if (guards.configGuard.isCurrent(request)) get().applyComposerConfig(confirmed);
      }
    } catch (err) {
      if (!written || guards.configGuard.isCurrent(request)) {
        const message = formatErrorMessage(err, currentMessage('commonUnknownError'));
        set({ configLoaded: !written, isSavingConfig: false, lastError: message });
        return { ok: false, error: message, writtenButUnconfirmed: written };
      }
    }

    set({ isSavingConfig: false });
    const confirmed = get().config;
    const store = useConfigStore.getState();
    if (store.config && !shallow(store.config.composer_hud, confirmed)) {
      // 漏收配置事件时连同版本号一起补齐，避免在旧版本上局部打补丁。
      void store.fetchConfig();
    }
    return { ok: true };
  },
});

export const useHostCdpStore = create<HostCdpStoreState>()((...args) => {
  const guards: HostCdpStoreGuards = {
    statusWaiters: new Set(),
    probeGuard: createLatestRequestGuard(),
    configGuard: createLatestRequestGuard(),
    petGuard: createLatestRequestGuard(),
    modelOptionsGuard: createLatestRequestGuard(),
  };
  return {
    statuses: [],
    statusesLoaded: false,
    config: DEFAULT_COMPOSER_HUD_CONFIG,
    configLoaded: false,
    activePet: null,
    activePetLoaded: false,
    optimizeModelOptions: null,
    isProbing: false,
    pendingActionHost: null,
    pendingActionKind: null,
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
  // 全局配置仓库已拒绝旧版本，也覆盖窗口重新可见时的主动回读。
  const unbindConfig = useConfigStore.subscribe(({ config }, previous) => {
    const hud = config?.composer_hud;
    if (hud && hud !== previous.config?.composer_hud) useHostCdpStore.getState().applyComposerConfig(hud);
    const prevDiscover = previous.config?.theme_profile?.discover_app_plugins;
    const nextDiscover = config?.theme_profile?.discover_app_plugins;
    const prevLang = previous.config?.language;
    const nextLang = config?.language;
    if (prevDiscover !== nextDiscover || prevLang !== nextLang) {
      const store = useHostCdpStore.getState();
      if (store.activePetLoaded) void store.fetchActivePet();
    }
  });
  const unbindThemes = StudioEvents.onThemesUpdated(() => {
    const store = useHostCdpStore.getState();
    if (store.activePetLoaded) void store.fetchActivePet();
  });
  const unbindCatalog = StudioEvents.onModelCatalogUpdated(() => {
    const store = useHostCdpStore.getState();
    if (store.optimizeModelOptions !== null) {
      void store.fetchOptimizeModelOptions();
    }
  });
  return () => {
    unbindStatus();
    unbindHost();
    unbindConfig();
    unbindThemes();
    unbindCatalog();
  };
}
