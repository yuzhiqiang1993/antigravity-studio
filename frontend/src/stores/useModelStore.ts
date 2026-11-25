import type { ActionSlice } from './actionSlice';
import { create } from 'zustand';
import type { EffectiveContextProfile, OfficialCatalogSnapshot } from '../types/ipc';
import { StudioApi } from '../ipc/bindings';
import { useConfigStore } from './useConfigStore';

let ensureAvailableCatalogInFlight: { version: number; promise: Promise<void> } | null = null;

export interface ModelState {
  officialCatalog: OfficialCatalogSnapshot | null;
  /** 后端 `ResolveModelContextProfiles` 返回的权威上下文画像缓存（配置/目录变更时自动清空）。 */
  resolvedContextProfiles: Record<string, EffectiveContextProfile>;
  ensureContextProfiles: (modelIDs: string[]) => Promise<void>;

  catalogSource: string;
  catalogVersion: number;
  catalogReadSequence: number;
  catalogSyncVersion: number;
  catalogError: string | null;
  ensureOfficialCatalog: (source: string, unavailableError: string | null) => Promise<void>;
  ensureAvailableOfficialCatalog: () => Promise<void>;
  catalogSuspended: boolean;
  catalogRefreshing: boolean;
  setCatalogSource: (source: string) => void;
  suspendCatalog: (suspended: boolean) => void;
  fetchOfficialCatalog: (version?: number) => Promise<void>;
  refreshOfficialCatalog: () => Promise<void>;
}

const createContextProfileActions: ActionSlice<ModelState,
  'ensureContextProfiles'
> = (set, get) => ({
  ensureContextProfiles: async (modelIDs: string[]) => {
    const existing = get().resolvedContextProfiles;
    const missing = Array.from(
      new Set(modelIDs.map((id) => id.trim()).filter((id) => id && !existing[id])),
    );
    if (missing.length === 0) return;
    const version = get().catalogVersion;
    const configRev = useConfigStore.getState().config?.config_revision ?? 0;
    const resolved = await StudioApi.resolveModelContextProfiles(missing);
    if (
      version !== get().catalogVersion ||
      configRev !== (useConfigStore.getState().config?.config_revision ?? 0) ||
      !resolved ||
      Object.keys(resolved).length === 0
    ) {
      return;
    }
    set((state) => ({
      resolvedContextProfiles: { ...state.resolvedContextProfiles, ...resolved },
    }));
  },
});

const createCatalogActions: ActionSlice<ModelState,
  'setCatalogSource' | 'suspendCatalog' | 'ensureOfficialCatalog' | 'ensureAvailableOfficialCatalog' | 'fetchOfficialCatalog' | 'refreshOfficialCatalog'
> = (set, get) => ({
  setCatalogSource: (source) => {
    if (source === get().catalogSource) return;
    set((state) => ({
      catalogSource: source,
      officialCatalog: null,
      catalogVersion: state.catalogVersion + 1,
      catalogRefreshing: false,
      catalogError: null,
    }));
  },

  suspendCatalog: (suspended) =>
    set((state) => ({
      catalogSuspended: suspended,
      officialCatalog: null,
      catalogVersion: state.catalogVersion + 1,
      catalogRefreshing: false,
      catalogError: null,
    })),

  ensureOfficialCatalog: async (source, unavailableError) => {
    get().setCatalogSource(source);
    if (get().catalogSuspended) return;
    if (unavailableError) {
      set({ officialCatalog: null, catalogError: unavailableError });
      return;
    }
    const state = get();
    // 已有匹配目录或本来源版本已尝试同步时，切页/就绪态变化不再次请求上游。
    if (
      state.officialCatalog?.models.length ||
      state.catalogRefreshing ||
      state.catalogSyncVersion === state.catalogVersion
    ) {
      return;
    }
    await get().refreshOfficialCatalog();
  },

  ensureAvailableOfficialCatalog: async () => {
    const state = get();
    if (state.catalogSuspended || state.catalogRefreshing || state.officialCatalog?.models.length) {
      return;
    }
    const version = state.catalogVersion;
    if (!ensureAvailableCatalogInFlight || ensureAvailableCatalogInFlight.version !== version) {
      let current: { version: number; promise: Promise<void> } | null = null;
      current = {
        version,
        promise: (async () => {
          try {
            await StudioApi.ensureOfficialCatalog();
            if (version === get().catalogVersion && !get().catalogSuspended && !get().catalogRefreshing) {
              await get().fetchOfficialCatalog(version);
            }
          } catch {
            // 宿主未登录、未录入或离线时保持空目录，不阻塞非模型页界面。
          } finally {
            if (ensureAvailableCatalogInFlight === current) {
              ensureAvailableCatalogInFlight = null;
            }
          }
        })(),
      };
      ensureAvailableCatalogInFlight = current;
    }
    await ensureAvailableCatalogInFlight.promise;
  },

  fetchOfficialCatalog: async (version) => {
    if (get().catalogSuspended || (version === undefined && get().catalogRefreshing)) return;
    const expected = version ?? get().catalogVersion;
    const sequence = get().catalogReadSequence + 1;
    set({ catalogReadSequence: sequence });
    const snapshot = await StudioApi.getOfficialCatalog();
    if (expected !== get().catalogVersion) throw new Error('Official catalog source changed');
    if (sequence !== get().catalogReadSequence) throw new Error('Official catalog read superseded');
    if (!snapshot || !Array.isArray(snapshot.models)) throw new Error('Invalid official catalog snapshot');
    set({ officialCatalog: snapshot });
  },

  refreshOfficialCatalog: async () => {
    if (get().catalogSuspended) throw new Error('Official catalog source is not confirmed');
    const version = get().catalogVersion + 1;
    set({ catalogVersion: version, catalogSyncVersion: version, catalogRefreshing: true, catalogError: null });
    try {
      await StudioApi.syncOfficialModels();
      if (version !== get().catalogVersion) throw new Error('Official catalog source changed');
      await get().fetchOfficialCatalog(version);
    } catch (error) {
      if (version === get().catalogVersion) set({ catalogError: String(error) });
      throw error;
    } finally {
      if (version === get().catalogVersion) set({ catalogRefreshing: false });
    }
  },
});

export const useModelStore = create<ModelState>()((...args) => ({
  officialCatalog: null,
  resolvedContextProfiles: {},
  catalogSource: '',
  catalogVersion: 0,
  catalogReadSequence: 0,
  catalogSyncVersion: -1,
  catalogError: null,
  catalogSuspended: false,
  catalogRefreshing: false,
  ...createContextProfileActions(...args),
  ...createCatalogActions(...args),
}));

// 单向订阅唯一真源 useConfigStore：在官方目录来源变化时使目录缓存失效，并清空上下文画像缓存。
// 冷启动未绑定显式 catalogSource 时首次拉取配置不清空并发加载的官方目录；若已选定来源且与新配置冲突则正常失效。
useConfigStore.subscribe((nextState, prevState) => {
  const nextCfg = nextState.config;
  const prevCfg = prevState.config;
  if (nextCfg === prevCfg) return;
  useModelStore.setState((state) => {
    const changed =
      prevCfg !== null
        ? prevCfg.official_catalog_host !== nextCfg?.official_catalog_host ||
          prevCfg.official_catalog_account_id !== nextCfg?.official_catalog_account_id
        : state.catalogSource !== '' &&
          Boolean(
            (nextCfg?.official_catalog_account_id &&
              nextCfg.official_catalog_account_id !== state.catalogSource) ||
              (nextCfg?.official_catalog_host &&
                nextCfg.official_catalog_host !== 'auto' &&
                !state.catalogSource.startsWith(`${nextCfg.official_catalog_host}:`)),
          );
    return changed
      ? {
          officialCatalog: null,
          resolvedContextProfiles: {},
          catalogVersion: state.catalogVersion + 1,
          catalogRefreshing: false,
          catalogError: null,
        }
      : { resolvedContextProfiles: {} };
  });
});
