import { create } from 'zustand';
import type { AppConfig, ProviderConfig } from '../types';
import { StudioApi } from '../ipc/bindings';
import { createLatestRequestGuard } from '../utils/latestRequestGuard';
import { useThemeStore } from './useThemeStore';

const configReadGuard = createLatestRequestGuard();

export interface ConfigState {
  config: AppConfig | null;
  fetchConfig: () => Promise<AppConfig | null>;
  saveConfig: (cfg: AppConfig) => Promise<void>;
  /** 合并局部配置补丁并持久化，成功后回刷真源并同步主题外观状态。 */
  patchAndSave: (patch: Partial<AppConfig>, fallbackConfig?: AppConfig | null) => Promise<void>;
  saveProvider: (provider: ProviderConfig) => Promise<void>;
  deleteProvider: (providerId: string) => Promise<void>;
  /** 按配置版本归并后端推送或已持久化的快照（不触发额外 RPC，并自动同步主题与语言）。 */
  applyConfig: (cfg: AppConfig) => void;
  /** 已确认提交后的局部字段同步，禁止写入未确认的乐观草稿（以免污染全量保存底稿）。 */
  patchConfig: (patch: Partial<AppConfig>) => void;
}

/**
 * 全局应用配置唯一真源 Store。
 * 统一承载 `AppConfig` 读写与版本归并，变更后自动同步 `useThemeStore`，
 * 根除多 Store 各自拉取 `getConfig()` 与主题状态失步问题。
 */
export const useConfigStore = create<ConfigState>()((set, get) => ({
  config: null,

  fetchConfig: async () => {
    const token = configReadGuard.next();
    try {
      const config = await StudioApi.getConfig();
      if (!configReadGuard.isCurrent(token)) return get().config;
      if (config) {
        get().applyConfig(config);
      }
      return config ?? null;
    } catch (e) {
      console.error('[useConfigStore] fetchConfig error:', e);
      return null;
    }
  },

  saveConfig: async (cfg: AppConfig) => {
    await StudioApi.saveConfig(cfg);
    await get().fetchConfig();
  },

  patchAndSave: async (patch: Partial<AppConfig>, fallbackConfig?: AppConfig | null) => {
    const current = get().config ?? fallbackConfig ?? (await get().fetchConfig());
    if (!current) {
      throw new Error('Configuration not loaded');
    }
    await get().saveConfig({ ...current, ...patch });
  },

  saveProvider: async (provider: ProviderConfig) => {
    const config = get().config;
    if (!config) return;
    const existingProviders = config.providers || [];
    const index = existingProviders.findIndex((p) => p.id === provider.id);
    const updatedProviders =
      index >= 0
        ? existingProviders.map((item, i) => (i === index ? provider : item))
        : [...existingProviders, provider];
    await get().saveConfig({ ...config, providers: updatedProviders });
  },

  deleteProvider: async (providerId: string) => {
    const config = get().config;
    if (!config || !config.providers) return;
    const updatedProviders = config.providers.filter((p) => p.id !== providerId);
    await get().saveConfig({ ...config, providers: updatedProviders });
  },

  applyConfig: (cfg: AppConfig) => {
    if (!cfg) return;
    let applied = false;
    set((state) => {
      if ((cfg.config_revision ?? 0) < (state.config?.config_revision ?? 0)) {
        return state;
      }
      applied = true;
      return { config: cfg };
    });
    if (applied) {
      useThemeStore.getState().syncFromConfig(cfg);
    }
  },

  patchConfig: (patch: Partial<AppConfig>) => {
    let nextConfig: AppConfig | null = null;
    set((state) => {
      if (!state.config) return state;
      nextConfig = { ...state.config, ...patch };
      return { config: nextConfig };
    });
    if (nextConfig) {
      useThemeStore.getState().syncFromConfig(nextConfig);
    }
  },
}));
