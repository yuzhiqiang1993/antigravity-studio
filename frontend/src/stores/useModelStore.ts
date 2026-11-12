import { create } from 'zustand';
import type { AppConfig, ProviderConfig } from '../types';
import type { OfficialCatalogSnapshot } from '../mygo';
import { StudioApi } from '../ipc/bindings';

export interface ModelState {
  config: AppConfig | null;
  officialCatalog: OfficialCatalogSnapshot | null;

  fetchConfig: () => Promise<void>;
  fetchOfficialCatalog: () => Promise<void>;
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

  fetchConfig: async () => {
    try {
      const config = await StudioApi.getConfig();
      get().applyConfig(config);
    } catch (e) {
      console.error('[useModelStore] fetchConfig error:', e);
    }
  },

  fetchOfficialCatalog: async () => {
    try {
      const snapshot = await StudioApi.getOfficialCatalog();
      if (snapshot && Array.isArray(snapshot.models)) {
        set({ officialCatalog: snapshot });
      }
    } catch (e) {
      console.error('[useModelStore] fetchOfficialCatalog error:', e);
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
      return { config: cfg };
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
