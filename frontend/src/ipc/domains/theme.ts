import { isMyGo } from 'mygo-runtime';
import { StudioService } from '../../mygo';
import type {
  ActiveThemePayload,
  AppConfig,
  ApplyThemeRequest,
  CommunityThemeCatalog,
  EditableThemePack,
  PickedThemeWallpaper,
  SaveThemePackDraftRequest,
  ThemeActivateHostResult,
  ThemeCatalogSnapshot,
  ThemeExportToAppResult,
  ThemePackActionResult,
  ThemeReactionCounts,
  ThemeValidationReport,
} from '../../types/ipc';

export const themeApi = {
  listThemes: async (): Promise<ThemeCatalogSnapshot> => {
    if (!isMyGo()) {
      return {
        packs: [],
        studio_themes_dir: '',
        app_plugins_dir: '',
        discover_app_plugins: true,
      };
    }
    return await StudioService.listThemes();
  },

  getActiveTheme: async (resolvedMode: 'light' | 'dark'): Promise<ActiveThemePayload> => {
    if (!isMyGo()) {
      return {
        found: false,
        variant: { id: '', label: '', mode: resolvedMode, seeds: {}, syntax: {}, has_wallpaper: false },
      };
    }
    return await StudioService.getActiveTheme(resolvedMode);
  },

  validateThemePath: async (sourcePath: string): Promise<ThemeValidationReport> => {
    return await StudioService.validateThemePath(sourcePath);
  },

  installThemeFromPath: async (sourcePath: string): Promise<ThemePackActionResult> => {
    return await StudioService.installThemeFromPath(sourcePath);
  },

  packThemeDirectory: async (sourceDir: string, outputPath = ''): Promise<ThemePackActionResult> => {
    return await StudioService.packThemeDirectory(sourceDir, outputPath);
  },

  uninstallThemePack: async (packID: string): Promise<void> => {
    await StudioService.uninstallThemePack(packID);
  },

  exportThemeToAntigravity: async (source: string, packID: string): Promise<ThemeExportToAppResult> => {
    return await StudioService.exportThemeToAntigravity(source, packID);
  },

  applyThemeConfig: async (req: ApplyThemeRequest): Promise<AppConfig> => {
    return await StudioService.applyTheme(req);
  },

  pickThemeArchiveFile: async (title = ''): Promise<string> => {
    if (!isMyGo()) return '';
    return await StudioService.pickThemeArchiveFile(title);
  },

  pickThemeDirectory: async (title = ''): Promise<string> => {
    if (!isMyGo()) return '';
    return await StudioService.pickThemeDirectory(title);
  },

  exportThemeArchive: async (
    source: string,
    packID: string,
    title = '',
  ): Promise<ThemePackActionResult> => {
    return await StudioService.exportThemeArchive(source, packID, title);
  },

  getEditableThemePack: async (source: string, packID: string): Promise<EditableThemePack> => {
    return await StudioService.getEditableThemePack(source, packID);
  },

  pickThemeWallpaperFile: async (title = ''): Promise<PickedThemeWallpaper> => {
    if (!isMyGo()) return { file_path: '', file_name: '', mime_type: '', data_url: '', size_bytes: 0 };
    return await StudioService.pickThemeWallpaperFile(title);
  },

  saveThemePackDraft: async (req: SaveThemePackDraftRequest): Promise<ThemePackActionResult> => {
    return await StudioService.saveThemePackDraft(req);
  },

  installHostThemeFromPath: async (sourcePath: string): Promise<ThemePackActionResult> => {
    return await StudioService.installHostThemeFromPath(sourcePath);
  },

  uninstallHostThemePlugin: async (packID: string): Promise<void> => {
    await StudioService.uninstallHostThemePlugin(packID);
  },

  listCommunityThemes: async (force = false): Promise<CommunityThemeCatalog> => {
    if (!isMyGo()) {
      return {
        repository: 'https://github.com/yuzhiqiang1993/antigravity-themes',
        submit_url: 'https://github.com/yuzhiqiang1993/antigravity-themes/issues/new?template=submit-theme.yml',
        themes: [],
      };
    }
    return await StudioService.listCommunityThemes(force);
  },

  setCommunityThemeReaction: async (uid: string, kind: 'like' | 'favorite', active: boolean): Promise<ThemeReactionCounts> => {
    return await StudioService.setCommunityThemeReaction(uid, kind, active);
  },

  installCommunityTheme: async (themeID: string): Promise<ThemePackActionResult> => {
    return await StudioService.installCommunityTheme(themeID);
  },

  previewCommunityTheme: async (themeID: string): Promise<EditableThemePack> => {
    return await StudioService.previewCommunityTheme(themeID);
  },

  activateHostTheme: async (
    source: string,
    packID: string,
    preferredMode: '' | 'light' | 'dark' = '',
  ): Promise<ThemeActivateHostResult> => {
    return await StudioService.activateHostTheme(source, packID, preferredMode);
  },
};
