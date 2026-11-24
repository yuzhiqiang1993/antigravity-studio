import type { ActionSlice } from './actionSlice';
import { create } from 'zustand';
import type { AppConfig, ProviderConfig } from '../types';
import type { EffectiveContextProfile, OfficialCatalogSnapshot } from '../types/ipc';
import { StudioApi } from '../ipc/bindings';
import { useConfigStore } from './useConfigStore';

let ensureAvailableCatalogInFlight: { version: number; promise: Promise<void> } | null = null;

export interface ModelState {
  /** 从 useConfigStore 唯一真源单向同步的配置镜像（保持既有调用方只读兼容）。 */
  config: AppConfig | null;
  officialCatalog: OfficialCatalogSnapshot | null;
  /** 后端 `ResolveModelContextProfiles` 返回的权威上下文画像缓存（配置/目录变更时自动清空）。 */
  resolvedContextProfiles: Record<string, EffectiveContextProfile>;
  ensureContextProfiles: (modelIDs: string[]) => Promise<void>;

  fetchConfig: () => Promise<void>;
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
  saveConfig: (cfg: AppConfig) => Promise<void>;
  saveProvider: (provider: ProviderConfig) => Promise<void>;
  deleteProvider: (providerId: string) => Promise<void>;
  /** 委托给 useConfigStore 按配置版本归并后端推送或已持久化快照。 */
  applyConfig: (cfg: AppConfig) => void;
  /** 委托给 useConfigStore 本地乐观补丁，用于开关类操作的即时 UI 反馈。 */
  patchConfig: (patch: Partial<AppConfig>) => void;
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
    const configRev = get().config?.config_revision ?? 0;
    const resolved = await StudioApi.resolveModelContextProfiles(missing);
    if (
      version !== get().catalogVersion ||
      configRev !== (get().config?.config_revision ?? 0) ||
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

const createConfigActions: ActionSlice<ModelState,
  'fetchConfig' | 'saveConfig' | 'saveProvider' | 'deleteProvider' | 'applyConfig' | 'patchConfig'
> = (_set, get) => ({
  fetchConfig: async () => {
    await useConfigStore.getState().fetchConfig();
  },

  saveConfig: async (cfg: AppConfig) => {
    await useConfigStore.getState().saveConfig(cfg);
  },

  saveProvider: async (provider: ProviderConfig) => {
    const config = useConfigStore.getState().config ?? get().config;
    if (!config) return;
    if (!useConfigStore.getState().config) {
      useConfigStore.setState({ config });
    }
    await useConfigStore.getState().saveProvider(provider);
  },

  deleteProvider: async (providerId: string) => {
    const config = useConfigStore.getState().config ?? get().config;
    if (!config || !config.providers) return;
    if (!useConfigStore.getState().config) {
      useConfigStore.setState({ config });
    }
    await useConfigStore.getState().deleteProvider(providerId);
  },

  applyConfig: (cfg: AppConfig) => {
    if (!cfg) return;
    // 同步单测中直接 setState 写入 useModelStore.config 的基线，防止版本号判断出现偏差
    const localRevision = get().config?.config_revision ?? 0;
    const storeRevision = useConfigStore.getState().config?.config_revision ?? 0;
    if (localRevision > storeRevision && get().config) {
      useConfigStore.setState({ config: get().config });
    }
    useConfigStore.getState().applyConfig(cfg);
  },

  patchConfig: (patch: Partial<AppConfig>) => {
    if (!useConfigStore.getState().config && get().config) {
      useConfigStore.setState({ config: get().config });
    }
    useConfigStore.getState().patchConfig(patch);
  },
});

export const useModelStore = create<ModelState>()((...args) => ({
  config: useConfigStore.getState().config,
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
  ...createConfigActions(...args),
}));

// 单向订阅唯一真源 useConfigStore：同步配置镜像并在官方目录来源变化时使目录缓存失效。
// 冷启动未绑定显式 catalogSource 时首次拉取配置不清空并发加载的官方目录；若已选定来源且与新配置冲突则正常失效。
useConfigStore.subscribe((nextState, prevState) => {
  const nextCfg = nextState.config;
  if (nextCfg === prevState.config) return;
  useModelStore.setState((state) => {
    const changed =
      state.config !== null
        ? state.config.official_catalog_host !== nextCfg?.official_catalog_host ||
          state.config.official_catalog_account_id !== nextCfg?.official_catalog_account_id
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
          config: nextCfg,
          officialCatalog: null,
          resolvedContextProfiles: {},
          catalogVersion: state.catalogVersion + 1,
          catalogRefreshing: false,
          catalogError: null,
        }
      : { config: nextCfg, resolvedContextProfiles: {} };
  });
});
