import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import { type ThemePaletteId, normalizePaletteId } from '../theme/tokens';
import { applyTheme } from '../theme/applyTheme';
import { StudioApi } from '../ipc/bindings';
import { notify } from './useNotificationStore';
import { configSaveErrorMessage, runConfigSave } from '../utils/configSave';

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
          async () => {
            const cfg = await StudioApi.getConfig();
            await StudioApi.saveConfig({ ...cfg, theme_mode: themeMode });
          },
          () => {
            set({ themeMode });
            applyTheme(themeMode, get().palette);
          },
          (error) => notify.error(`保存主题失败: ${configSaveErrorMessage(error)}`),
        );
      },

      setPalette: async (palette) => {
        const normalized = normalizePaletteId(palette);
        await runConfigSave(
          async () => {
            const cfg = await StudioApi.getConfig();
            await StudioApi.saveConfig({ ...cfg, theme_palette: normalized });
          },
          () => {
            set({ palette: normalized });
            applyTheme(get().themeMode, normalized);
          },
          (error) => notify.error(`保存配色失败: ${configSaveErrorMessage(error)}`),
        );
      },

      setLanguage: async (language) => {
        await runConfigSave(
          async () => {
            const cfg = await StudioApi.getConfig();
            // Keep backend config language in sync for system tray / menubar
            await StudioApi.saveConfig({ ...cfg, language });
          },
          () => set({ language }),
          (error) => notify.error(`保存语言失败: ${configSaveErrorMessage(error)}`),
        );
      },

      setReduceMotion: (reduceMotion) => {
        set({ reduceMotion });
      },

      syncFromConfig: (cfg) => {
        const updates: Partial<ThemeState> = {};
        if (cfg.theme_mode && (cfg.theme_mode === 'system' || cfg.theme_mode === 'light' || cfg.theme_mode === 'dark')) {
          updates.themeMode = cfg.theme_mode;
        }
        if (cfg.theme_palette) {
          updates.palette = normalizePaletteId(cfg.theme_palette);
        }
        if (cfg.language && (cfg.language === 'zh-CN' || cfg.language === 'en-US')) {
          updates.language = cfg.language;
        }
        if (typeof cfg.reduce_motion === 'boolean') {
          updates.reduceMotion = cfg.reduce_motion;
        }
        set(updates);
        const state = get();
        applyTheme(state.themeMode, state.palette);
      },

      initTheme: async () => {
        try {
          const cfg = await StudioApi.getConfig();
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
    }
  )
);
