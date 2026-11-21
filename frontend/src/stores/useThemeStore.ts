import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import type { AppConfig } from '../types';
import { type ThemePaletteId, normalizePaletteId } from '../theme/tokens';
import { applyTheme } from '../theme/applyTheme';
import { StudioApi } from '../ipc/bindings';
import { notify } from './useNotificationStore';
import { configSaveErrorMessage, runConfigSave } from '../utils/configSave';
import { translateMessage } from '../i18n/lookup';

interface ThemeConfigBridge {
  getCurrentConfig: () => AppConfig | null;
  applyConfig: (cfg: AppConfig) => void;
  refreshConfig: () => Promise<AppConfig | null>;
}

let themeConfigBridge: ThemeConfigBridge | null = null;

/** 由 useConfigStore 在初始化时注册，避免 Store 间循环依赖。 */
export function registerThemeConfigBridge(bridge: ThemeConfigBridge): void {
  themeConfigBridge = bridge;
}

async function persistThemePatch(patch: Partial<AppConfig>): Promise<void> {
  const baseConfig = themeConfigBridge?.getCurrentConfig() ?? (await StudioApi.getConfig());
  const nextConfig = { ...baseConfig, ...patch };
  await StudioApi.saveConfig(nextConfig);
  if (themeConfigBridge) {
    await themeConfigBridge.refreshConfig();
  }
}

export interface ThemeState {
  themeMode: 'system' | 'light' | 'dark';
  palette: ThemePaletteId;
  language: 'zh-CN' | 'en-US';
  reduceMotion: boolean;

  setThemeMode: (mode: 'system' | 'light' | 'dark') => Promise<void>;
  setPalette: (palette: ThemePaletteId) => Promise<void>;
  setLanguage: (lang: 'zh-CN' | 'en-US') => Promise<void>;
  setReduceMotion: (reduce: boolean) => void;
  syncFromConfig: (cfg: {
    theme_mode?: string;
    theme_palette?: string;
    language?: string;
    reduce_motion?: boolean;
  }) => void;
  initTheme: () => Promise<void>;
}

export const useThemeStore = create<ThemeState>()(
  persist(
    (set, get) => ({
      themeMode: 'dark',
      palette: 'white', // 默认白曜极简；历史色板由 normalizePaletteId 映射到最近的一套
      language: 'zh-CN',
      reduceMotion: false,

      setThemeMode: async (themeMode) => {
        await runConfigSave(
          () => persistThemePatch({ theme_mode: themeMode }),
          () => {
            set({ themeMode });
            applyTheme(themeMode, get().palette);
          },
          (error) =>
            notify.error(
              translateMessage(get().language, 'storeSaveThemeFailed', {
                error: configSaveErrorMessage(error),
              }),
            ),
        );
      },

      setPalette: async (palette) => {
        const normalized = normalizePaletteId(palette);
        await runConfigSave(
          () => persistThemePatch({ theme_palette: normalized }),
          () => {
            set({ palette: normalized });
            applyTheme(get().themeMode, normalized);
          },
          (error) =>
            notify.error(
              translateMessage(get().language, 'storeSavePaletteFailed', {
                error: configSaveErrorMessage(error),
              }),
            ),
        );
      },

      setLanguage: async (language) => {
        await runConfigSave(
          () => persistThemePatch({ language }),
          () => set({ language }),
          (error) =>
            notify.error(
              translateMessage(get().language, 'storeSaveLanguageFailed', {
                error: configSaveErrorMessage(error),
              }),
            ),
        );
      },

      setReduceMotion: (reduceMotion) => {
        set({ reduceMotion });
      },

      syncFromConfig: (cfg) => {
        const current = get();
        const updates: Partial<ThemeState> = {};
        if (
          cfg.theme_mode &&
          (cfg.theme_mode === 'system' || cfg.theme_mode === 'light' || cfg.theme_mode === 'dark') &&
          cfg.theme_mode !== current.themeMode
        ) {
          updates.themeMode = cfg.theme_mode;
        }
        if (cfg.theme_palette) {
          const normalized = normalizePaletteId(cfg.theme_palette);
          if (normalized !== current.palette) {
            updates.palette = normalized;
          }
        }
        if (
          cfg.language &&
          (cfg.language === 'zh-CN' || cfg.language === 'en-US') &&
          cfg.language !== current.language
        ) {
          updates.language = cfg.language;
        }
        if (typeof cfg.reduce_motion === 'boolean' && cfg.reduce_motion !== current.reduceMotion) {
          updates.reduceMotion = cfg.reduce_motion;
        }
        if (Object.keys(updates).length > 0) {
          set(updates);
        }
        const state = get();
        applyTheme(state.themeMode, state.palette);
      },

      initTheme: async () => {
        try {
          const cached = themeConfigBridge?.getCurrentConfig();
          if (cached) {
            get().syncFromConfig(cached);
            return;
          }
          const cfg = themeConfigBridge
            ? await themeConfigBridge.refreshConfig()
            : await StudioApi.getConfig();
          if (cfg) {
            get().syncFromConfig(cfg);
            return;
          }
        } catch {
          // fallback to local state
        }
        const { themeMode, palette } = get();
        applyTheme(themeMode, palette);
      },
    }),
    {
      name: 'antigravity_studio_theme',
      onRehydrateStorage: () => (state) => {
        if (state) {
          applyTheme(state.themeMode, state.palette);
        }
      },
    },
  ),
);
