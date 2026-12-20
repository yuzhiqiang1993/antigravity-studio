import { isMyGo } from 'mygo-runtime';
import { StudioService } from '../../mygo';
import type {
  ActiveThemePayload,
  AppConfig,
  ApplyThemeRequest,
  ThemeCatalogSnapshot,
  ThemeExportToAppResult,
  ThemePackActionResult,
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
};
