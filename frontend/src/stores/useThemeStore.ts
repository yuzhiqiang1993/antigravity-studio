import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import type { ActiveThemePayload, ThemeCatalogSnapshot, ThemeProfileConfig } from '../types/ipc';
import { StudioApi } from '../ipc/bindings';
import { createLatestRequestGuard } from '../utils/latestRequestGuard';
import { type ThemePaletteId, normalizePaletteId } from '../theme/tokens';
import { applyTheme, isDarkMode } from '../theme/applyTheme';

const DEFAULT_THEME_PROFILE: ThemeProfileConfig = {
  source: 'builtin',
  discover_app_plugins: true,
};

function normalizeProfile(profile?: ThemeProfileConfig | null): ThemeProfileConfig {
  if (!profile) return { ...DEFAULT_THEME_PROFILE };
  const source =
    profile.source === 'pack' || profile.source === 'antigravity_plugin' ? profile.source : 'builtin';
  return {
    source,
    pack_id: source === 'builtin' ? '' : (profile.pack_id ?? '').trim(),
    theme_label: source === 'builtin' ? '' : (profile.theme_label ?? '').trim(),
    theme_id: source === 'builtin' ? '' : (profile.theme_id ?? '').trim(),
    wallpaper_enabled: profile.wallpaper_enabled,
    wallpaper_opacity: profile.wallpaper_opacity,
    discover_app_plugins: profile.discover_app_plugins,
  };
}

function profileSignature(p: ThemeProfileConfig): string {
  return JSON.stringify([
    p.source ?? 'builtin',
    p.pack_id ?? '',
    p.theme_label ?? '',
    p.theme_id ?? '',
    p.wallpaper_enabled ?? true,
    p.wallpaper_opacity ?? null,
    p.discover_app_plugins ?? true,
  ]);
}

function hasExternalPack(profile: ThemeProfileConfig): boolean {
  return profile.source !== 'builtin' && Boolean(profile.pack_id);
}

interface SyncConfigInput {
  theme_mode?: string;
  theme_palette?: string;
  theme_profile?: ThemeProfileConfig;
  language?: string;
  reduce_motion?: boolean;
}

interface ThemeState {
  themeMode: 'system' | 'light' | 'dark';
  palette: ThemePaletteId;
  themeProfile: ThemeProfileConfig;
  activeExternalTheme: ActiveThemePayload | null;
  catalog: ThemeCatalogSnapshot | null;
  catalogLoading: boolean;
  language: 'zh-CN' | 'en-US';
  reduceMotion: boolean;

  setThemeMode: (mode: 'system' | 'light' | 'dark') => void;
  setPalette: (palette: ThemePaletteId) => void;
  setLanguage: (lang: 'zh-CN' | 'en-US') => void;
  setReduceMotion: (reduce: boolean) => void;
  refreshActiveExternalTheme: (resolvedModeOverride?: 'light' | 'dark') => Promise<void>;
  fetchCatalog: () => Promise<ThemeCatalogSnapshot | null>;
  syncFromConfig: (cfg: SyncConfigInput) => void;
}

const activeThemeGuard = createLatestRequestGuard();
const catalogGuard = createLatestRequestGuard();

function computeConfigSyncDiff(current: ThemeState, cfg: SyncConfigInput) {
  const updates: Partial<ThemeState> = {};
  let modeChanged = false;
  if (
    cfg.theme_mode &&
    (cfg.theme_mode === 'system' || cfg.theme_mode === 'light' || cfg.theme_mode === 'dark') &&
    cfg.theme_mode !== current.themeMode
  ) {
    updates.themeMode = cfg.theme_mode;
    modeChanged = true;
  }
  if (cfg.theme_palette) {
    const normalized = normalizePaletteId(cfg.theme_palette);
    if (normalized !== current.palette) updates.palette = normalized;
  }
  const nextProfile = normalizeProfile(cfg.theme_profile);
  const profileChanged = profileSignature(nextProfile) !== profileSignature(current.themeProfile);
  if (profileChanged) updates.themeProfile = nextProfile;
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
  return { updates, modeChanged, profileChanged };
}

async function runRefreshExternalTheme(
  set: (partial: Partial<ThemeState>) => void,
  get: () => ThemeState,
  resolvedModeOverride?: 'light' | 'dark',
): Promise<void> {
  const state = get();
  const profile = normalizeProfile(state.themeProfile);
  if (!hasExternalPack(profile)) {
    activeThemeGuard.next();
    if (state.activeExternalTheme !== null) set({ activeExternalTheme: null });
    applyTheme(state.themeMode, state.palette, null);
    return;
  }
  const resolvedMode = resolvedModeOverride ?? (isDarkMode(state.themeMode) ? 'dark' : 'light');
  const token = activeThemeGuard.next();
  try {
    const payload = await StudioApi.getActiveTheme(resolvedMode);
    if (!activeThemeGuard.isCurrent(token)) return;
    const nextExternal = payload?.found ? payload : null;
    set({ activeExternalTheme: nextExternal });
    const latest = get();
    applyTheme(latest.themeMode, latest.palette, nextExternal);
  } catch (err) {
    if (!activeThemeGuard.isCurrent(token)) return;
    console.warn('[useThemeStore] getActiveTheme fallback to builtin:', err);
    set({ activeExternalTheme: null });
    const latest = get();
    applyTheme(latest.themeMode, latest.palette, null);
  }
}

async function runFetchCatalog(
  set: (partial: Partial<ThemeState>) => void,
  get: () => ThemeState,
): Promise<ThemeCatalogSnapshot | null> {
  const token = catalogGuard.next();
  set({ catalogLoading: true });
  try {
    const snapshot = await StudioApi.listThemes();
    if (!catalogGuard.isCurrent(token)) return get().catalog;
    set({ catalog: snapshot, catalogLoading: false });
    return snapshot;
  } catch (err) {
    if (!catalogGuard.isCurrent(token)) return get().catalog;
    console.error('[useThemeStore] listThemes failed:', err);
    set({ catalogLoading: false });
    return null;
  }
}

function runSyncFromConfig(
  set: (partial: Partial<ThemeState>) => void,
  get: () => ThemeState,
  cfg: SyncConfigInput,
): void {
  const { updates, modeChanged, profileChanged } = computeConfigSyncDiff(get(), cfg);
  if (Object.keys(updates).length > 0) set(updates);
  const state = get();
  if (hasExternalPack(state.themeProfile)) {
    if (profileChanged || modeChanged || !state.activeExternalTheme?.found) {
      void state.refreshActiveExternalTheme();
    } else {
      applyTheme(state.themeMode, state.palette, state.activeExternalTheme);
    }
    return;
  }
  if (state.activeExternalTheme !== null) set({ activeExternalTheme: null });
  applyTheme(state.themeMode, state.palette, null);
}

export const useThemeStore = create<ThemeState>()(
  persist(
    (set, get) => ({
      themeMode: 'dark',
      palette: 'white',
      themeProfile: { ...DEFAULT_THEME_PROFILE },
      activeExternalTheme: null,
      catalog: null,
      catalogLoading: false,
      language: 'zh-CN',
      reduceMotion: false,

      setThemeMode: (themeMode) => {
        set({ themeMode });
        const state = get();
        if (hasExternalPack(state.themeProfile)) {
          void state.refreshActiveExternalTheme(isDarkMode(themeMode) ? 'dark' : 'light');
          return;
        }
        applyTheme(themeMode, state.palette, null);
      },

      setPalette: (palette) => {
        const normalized = normalizePaletteId(palette);
        set({
          palette: normalized,
          themeProfile: { ...get().themeProfile, source: 'builtin', pack_id: '', theme_label: '', theme_id: '' },
          activeExternalTheme: null,
        });
        applyTheme(get().themeMode, normalized, null);
      },

      setLanguage: (language) => set({ language }),
      setReduceMotion: (reduceMotion) => set({ reduceMotion }),
      refreshActiveExternalTheme: (override) => runRefreshExternalTheme(set, get, override),
      fetchCatalog: () => runFetchCatalog(set, get),
      syncFromConfig: (cfg) => runSyncFromConfig(set, get, cfg),
    }),
    {
      name: 'antigravity_studio_theme',
      partialize: (state) => ({
        themeMode: state.themeMode,
        palette: state.palette,
        language: state.language,
        reduceMotion: state.reduceMotion,
      }),
      onRehydrateStorage: () => (state) => {
        if (state) applyTheme(state.themeMode, state.palette, null);
      },
    },
  ),
);
