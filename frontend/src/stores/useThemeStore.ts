import { normalizeLanguage, type SupportedLanguage } from '../i18n/language.ts';
import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import { type ThemePaletteId, normalizePaletteId } from '../theme/tokens';
import { applyTheme } from '../theme/applyTheme';

interface ThemeState {
  themeMode: 'system' | 'light' | 'dark';
  palette: ThemePaletteId;
  language: SupportedLanguage;
  reduceMotion: boolean;

  setThemeMode: (mode: 'system' | 'light' | 'dark') => void;
  setPalette: (palette: ThemePaletteId) => void;
  setLanguage: (lang: SupportedLanguage) => void;
  setReduceMotion: (reduce: boolean) => void;
  syncFromConfig: (cfg: {
    theme_mode?: string;
    theme_palette?: string;
    language?: string;
    reduce_motion?: boolean;
  }) => void;
}

export const useThemeStore = create<ThemeState>()(
  persist(
    (set, get) => ({
      themeMode: 'dark',
      palette: 'white',
      language: normalizeLanguage(globalThis.navigator?.language),
      reduceMotion: false,

      setThemeMode: (themeMode) => {
        set({ themeMode });
        applyTheme(themeMode, get().palette);
      },

      setPalette: (palette) => {
        const normalized = normalizePaletteId(palette);
        set({ palette: normalized });
        applyTheme(get().themeMode, normalized);
      },

      setLanguage: (language) => set({ language: normalizeLanguage(language) }),
      setReduceMotion: (reduceMotion) => set({ reduceMotion }),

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
          if (normalized !== current.palette) updates.palette = normalized;
        }
        if (cfg.language?.trim()) {
          const language = normalizeLanguage(cfg.language);
          if (language !== current.language) updates.language = language;
        }
        if (typeof cfg.reduce_motion === 'boolean' && cfg.reduce_motion !== current.reduceMotion) {
          updates.reduceMotion = cfg.reduce_motion;
        }
        if (Object.keys(updates).length > 0) set(updates);
        const state = get();
        applyTheme(state.themeMode, state.palette);
      },
    }),
    {
      name: 'antigravity_studio_theme',
      merge: (saved, current) => {
        const state = { ...current, ...(saved as Partial<ThemeState>) };
        state.language = normalizeLanguage(state.language);
        return state;
      },
      onRehydrateStorage: () => (state) => {
        if (state) applyTheme(state.themeMode, state.palette);
      },
    },
  ),
);
