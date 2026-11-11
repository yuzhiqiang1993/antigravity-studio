import { create } from 'zustand';
import type { AppConfig, ProviderConfig } from '../types';
import type { OfficialCatalogSnapshot } from '../mygo';
import { StudioApi } from '../ipc/bindings';

export interface ModelState {
  config: AppConfig | null;
  activeTab: 'official' | 'cliproxy' | 'custom';
  modelLatencies: Record<string, number>;
  isTesting: Record<string, boolean>;
  rawJson: string | null;
  modifiedJson: string | null;
  isJsonModalOpen: boolean;
  isProviderWizardOpen: boolean;
  searchQuery: string;
  models: any[];
  officialCatalog: OfficialCatalogSnapshot | null;

  fetchConfig: () => Promise<void>;
  fetchModels: () => Promise<void>;
  fetchOfficialCatalog: () => Promise<void>;
  saveConfig: (cfg: AppConfig) => Promise<void>;
  /** 按配置版本归并后端推送或已持久化的快照（不触发额外 RPC） */
  applyConfig: (cfg: AppConfig) => void;
  /** 本地乐观补丁，用于开关类操作的即时 UI 反馈 */
  patchConfig: (patch: Partial<AppConfig>) => void;
  testModelLatency: (modelId: string) => Promise<number>;
  saveProvider: (provider: ProviderConfig) => Promise<void>;
  deleteProvider: (providerId: string) => Promise<void>;

  setActiveTab: (tab: 'official' | 'cliproxy' | 'custom') => void;
  setSearchQuery: (searchQuery: string) => void;
  setJsonModalOpen: (open: boolean) => void;
  setProviderWizardOpen: (open: boolean) => void;
  setRawJson: (rawJson: string | null) => void;
  setModifiedJson: (modifiedJson: string | null) => void;
}

export const useModelStore = create<ModelState>()((set, get) => ({
  config: null,
  activeTab: 'official',
  modelLatencies: {},
  isTesting: {},
  rawJson: null,
  modifiedJson: null,
  isJsonModalOpen: false,
  isProviderWizardOpen: false,
  searchQuery: '',
  models: [],
  officialCatalog: null,

  fetchConfig: async () => {
    try {
      const config = await StudioApi.getConfig();
      get().applyConfig(config);
    } catch (e) {
      console.error('[useModelStore] fetchConfig error:', e);
    }
  },

  fetchModels: async () => {
    try {
      const models = await StudioApi.getModels();
      set({ models: models || [] });
    } catch (e) {
      console.error('[useModelStore] fetchModels error:', e);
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

  applyConfig: (cfg: AppConfig) => {
    if (!cfg) return;
    set((state) => {
      if ((cfg.config_revision ?? 0) < (state.config?.config_revision ?? 0)) return state;
      return { config: cfg, rawJson: JSON.stringify(cfg) };
    });
  },

  patchConfig: (patch: Partial<AppConfig>) => {
    set((state) => {
      if (!state.config) return state;
      const next = { ...state.config, ...patch };
      return {
        config: next,
        rawJson: JSON.stringify(next),
      };
    });
  },

  testModelLatency: async (modelId: string) => {
    set((state) => ({ isTesting: { ...state.isTesting, [modelId]: true } }));
    const startTime = performance.now();
    try {
      // 真实调用 MyGo RPC 测试模型连通性与往返延迟
      const res = await StudioApi.testModelConnection({ binding_id: modelId, BindingID: modelId } as any);
      const elapsed = Math.round(performance.now() - startTime);
      const latency =
        res && typeof res.latency_ms === 'number' && res.latency_ms > 0
          ? res.latency_ms
          : (res && typeof (res as any).LatencyMs === 'number' && (res as any).LatencyMs > 0
            ? (res as any).LatencyMs
            : Math.max(1, elapsed));

      set((state) => ({
        modelLatencies: { ...state.modelLatencies, [modelId]: latency },
        isTesting: { ...state.isTesting, [modelId]: false },
      }));
      return latency;
    } catch (e) {
      set((state) => ({ isTesting: { ...state.isTesting, [modelId]: false } }));
      throw e;
    }
  },

  saveProvider: async (provider: ProviderConfig) => {
    const config = get().config;
    if (!config) return;

    const existingProviders = config.providers || [];
    const index = existingProviders.findIndex((p) => p.id === provider.id);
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

    const updatedProviders = config.providers.filter((p) => p.id !== providerId);
    const updatedConfig = { ...config, providers: updatedProviders };
    await StudioApi.saveConfig(updatedConfig);
    await get().fetchConfig();
  },

  setActiveTab: (activeTab) => set({ activeTab }),
  setSearchQuery: (searchQuery) => set({ searchQuery }),
  setJsonModalOpen: (isJsonModalOpen) => set({ isJsonModalOpen }),
  setProviderWizardOpen: (isProviderWizardOpen) => set({ isProviderWizardOpen }),
  setRawJson: (rawJson) => set({ rawJson }),
  setModifiedJson: (modifiedJson) => set({ modifiedJson }),
}));
