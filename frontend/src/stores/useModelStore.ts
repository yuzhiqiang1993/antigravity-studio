import { create } from 'zustand';
import type { AppConfig, ProviderConfig } from '../types';
import type { OfficialCatalogSnapshot } from '../mygo';
import { StudioApi } from '../ipc/bindings';

let ensureAvailableCatalogInFlight: { version: number; promise: Promise<void> } | null = null;

export interface ModelState {
  config: AppConfig | null;
  officialCatalog: OfficialCatalogSnapshot | null;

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
  /** 按配置版本归并后端推送或已持久化的快照（不触发额外 RPC） */
  applyConfig: (cfg: AppConfig) => void;
  /** 本地乐观补丁，用于开关类操作的即时 UI 反馈 */
  patchConfig: (patch: Partial<AppConfig>) => void;
}

export const useModelStore = create<ModelState>()((set, get) => ({
  config: null,
  officialCatalog: null,
  catalogSource: '',
  catalogVersion: 0,
  catalogReadSequence: 0,
  catalogSyncVersion: -1,
  catalogError: null,
  catalogSuspended: false,
  catalogRefreshing: false,

  setCatalogSource: (source) => {
    if (source === get().catalogSource) return;
    set((state) => ({ catalogSource: source, officialCatalog: null, catalogVersion: state.catalogVersion + 1, catalogRefreshing: false, catalogError: null }));
  },

  suspendCatalog: (suspended) => set((state) => ({
    catalogSuspended: suspended, officialCatalog: null,
    catalogVersion: state.catalogVersion + 1, catalogRefreshing: false, catalogError: null,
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
    if (state.officialCatalog?.models.length || state.catalogRefreshing
      || state.catalogSyncVersion === state.catalogVersion) return;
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

  fetchConfig: async () => {
    try {
      const config = await StudioApi.getConfig();
      get().applyConfig(config);
    } catch (e) {
      console.error('[useModelStore] fetchConfig error:', e);
    }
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

  saveConfig: async (cfg: AppConfig) => {
    await StudioApi.saveConfig(cfg);
    await get().fetchConfig();
  },

  saveProvider: async (provider: ProviderConfig) => {
    const config = get().config;
    if (!config) return;
    const existingProviders = config.providers || [];
    const index = existingProviders.findIndex((p: any) => p.id === provider.id);
    let updatedProviders: ProviderConfig[];
    if (index >= 0) {
      updatedProviders = [...existingProviders];
      updatedProviders[index] = provider;
    } else {
      updatedProviders = [...existingProviders, provider];
    }
    const updatedConfig = { ...config, providers: updatedProviders };
    await StudioApi.saveConfig(updatedConfig);
    await get().fetchConfig();
  },

  deleteProvider: async (providerId: string) => {
    const config = get().config;
    if (!config || !config.providers) return;
    const updatedProviders = config.providers.filter((p: any) => p.id !== providerId);
    const updatedConfig = { ...config, providers: updatedProviders };
    await StudioApi.saveConfig(updatedConfig);
    await get().fetchConfig();
  },

  applyConfig: (cfg: AppConfig) => {
    if (!cfg) return;
    set((state) => {
      if ((cfg.config_revision ?? 0) < (state.config?.config_revision ?? 0)) return state;
      const changed = state.config?.official_catalog_host !== cfg.official_catalog_host
        || state.config?.official_catalog_account_id !== cfg.official_catalog_account_id;
      return changed
        ? { config: cfg, officialCatalog: null, catalogVersion: state.catalogVersion + 1, catalogRefreshing: false, catalogError: null }
        : { config: cfg };
    });
  },

  patchConfig: (patch: Partial<AppConfig>) => {
    set((state) => {
      if (!state.config) return state;
      const next = { ...state.config, ...patch };
      return { config: next };
    });
  },
}));
