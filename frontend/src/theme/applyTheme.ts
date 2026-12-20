import type { ActiveThemePayload } from '../types/ipc';
import { StudioTextColors, normalizePaletteId, type MD3ColorScheme, type ThemePaletteId } from './tokens';
import { Palettes } from './palettes';
import { EXTERNAL_MANAGED_CSS_VARS, deriveExternalTheme } from './deriveScheme';

const DARK_TEXT_ACCENT: Record<ThemePaletteId, string> = {
  white: '#38BDF8',
  blue: '#38BDF8',
  green: '#34D399',
  red: '#FB7185',
};

/** 返回当前主题（内置色板或已激活外部主题）在明/暗态下的权威强调色。 */
export function resolveThemeAccentHex(
  paletteId: string,
  isDark: boolean,
  activeExternalTheme?: ActiveThemePayload | null,
): string {
  if (activeExternalTheme?.found) {
    return deriveExternalTheme(activeExternalTheme.variant, Boolean(activeExternalTheme.wallpaper)).accentHex;
  }
  const normalizedId = normalizePaletteId(paletteId);
  if (isDark) return DARK_TEXT_ACCENT[normalizedId];
  return (Palettes[normalizedId] || Palettes.white).light.primary;
}

export function systemThemeMedia(): MediaQueryList | undefined {
  return typeof window === 'undefined' ? undefined : window.matchMedia?.('(prefers-color-scheme: dark)');
}

export function isDarkMode(mode: 'system' | 'light' | 'dark'): boolean {
  return mode === 'dark' || (mode === 'system' && systemThemeMedia()?.matches === true);
}

export interface ThemeAppearance {
  isDark: boolean;
  paletteId: ThemePaletteId;
  datasetPalette: string;
  scheme: MD3ColorScheme;
  surfaceColor: string;
  textColors: {
    primary: string;
    secondary: string;
    tertiary: string;
    muted: string;
    accent: string;
  };
  ambientGlow: boolean;
  hasWallpaper: boolean;
  extraVars: Record<string, string>;
}

/**
 * 解析当前主题模式、内置调色板及可选外部主题对应的深浅态与 MD3 色彩方案。
 */
export function resolveThemeAppearance(
  mode: 'system' | 'light' | 'dark',
  paletteId: string,
  activeExternalTheme?: ActiveThemePayload | null,
): ThemeAppearance {
  const normalizedId = normalizePaletteId(paletteId);
  if (activeExternalTheme?.found) {
    const hasWallpaper = Boolean(activeExternalTheme.wallpaper?.data_url);
    const derived = deriveExternalTheme(activeExternalTheme.variant, hasWallpaper);
    return {
      isDark: derived.isDark,
      paletteId: normalizedId,
      datasetPalette: `pack:${activeExternalTheme.pack_id || 'external'}`,
      scheme: derived.scheme,
      surfaceColor: derived.scheme.surface,
      textColors: derived.textColors,
      ambientGlow: derived.ambientGlow,
      hasWallpaper,
      extraVars: derived.extraVars,
    };
  }

  const isDark = isDarkMode(mode);
  const palette = Palettes[normalizedId] || Palettes.white;
  const scheme = isDark ? palette.dark : palette.light;
  const baseText = isDark ? StudioTextColors.dark : StudioTextColors.light;

  return {
    isDark,
    paletteId: normalizedId,
    datasetPalette: normalizedId,
    scheme,
    surfaceColor: scheme.surface,
    textColors: {
      primary: baseText.primary,
      secondary: baseText.secondary,
      tertiary: baseText.tertiary,
      muted: baseText.muted,
      accent: isDark ? DARK_TEXT_ACCENT[normalizedId] : scheme.onPrimaryContainer,
    },
    ambientGlow: true,
    hasWallpaper: false,
    extraVars: {},
  };
}

function applySchemeProperties(root: HTMLElement, scheme: MD3ColorScheme): void {
  const entries: ReadonlyArray<readonly [string, string | undefined]> = [
    ['--md-sys-color-primary', scheme.primary],
    ['--md-sys-color-on-primary', scheme.onPrimary],
    ['--md-sys-color-primary-container', scheme.primaryContainer],
    ['--md-sys-color-on-primary-container', scheme.onPrimaryContainer],
    ['--md-sys-color-inverse-primary', scheme.inversePrimary],
    ['--md-sys-color-secondary', scheme.secondary],
    ['--md-sys-color-on-secondary', scheme.onSecondary],
    ['--md-sys-color-secondary-container', scheme.secondaryContainer],
    ['--md-sys-color-on-secondary-container', scheme.onSecondaryContainer],
    ['--md-sys-color-tertiary', scheme.tertiary],
    ['--md-sys-color-on-tertiary', scheme.onTertiary],
    ['--md-sys-color-tertiary-container', scheme.tertiaryContainer],
    ['--md-sys-color-on-tertiary-container', scheme.onTertiaryContainer],
    ['--md-sys-color-background', scheme.background],
    ['--md-sys-color-on-background', scheme.onBackground],
    ['--md-sys-color-surface', scheme.surface],
    ['--md-sys-color-on-surface', scheme.onSurface],
    ['--md-sys-color-surface-variant', scheme.surfaceVariant],
    ['--md-sys-color-on-surface-variant', scheme.onSurfaceVariant],
    ['--md-sys-color-surface-container-lowest', scheme.surfaceContainerLowest],
    ['--md-sys-color-surface-container-low', scheme.surfaceContainerLow],
    ['--md-sys-color-surface-container', scheme.surfaceContainer],
    ['--md-sys-color-surface-container-high', scheme.surfaceContainerHigh],
    ['--md-sys-color-surface-container-highest', scheme.surfaceContainerHighest],
    ['--md-sys-color-surface-dim', scheme.surfaceDim],
    ['--md-sys-color-surface-bright', scheme.surfaceBright],
    ['--md-sys-color-inverse-surface', scheme.inverseSurface],
    ['--md-sys-color-inverse-on-surface', scheme.inverseOnSurface],
    ['--md-sys-color-outline', scheme.outline],
    ['--md-sys-color-outline-variant', scheme.outlineVariant],
    ['--md-sys-color-error', scheme.error],
    ['--md-sys-color-on-error', scheme.onError],
    ['--md-sys-color-error-container', scheme.errorContainer],
    ['--md-sys-color-on-error-container', scheme.onErrorContainer],
  ];
  for (const [prop, value] of entries) {
    if (value) root.style.setProperty(prop, value);
  }
}

/**
 * Apply Material 3 Theme CSS Custom Properties & Dark Mode Class
 */
export function applyTheme(
  mode: 'system' | 'light' | 'dark',
  paletteId: string,
  activeExternalTheme?: ActiveThemePayload | null,
): string | null {
  if (typeof document === 'undefined') return null;

  const root = document.documentElement;
  const appearance = resolveThemeAppearance(mode, paletteId, activeExternalTheme);

  root.classList.toggle('dark', appearance.isDark);
  root.dataset.theme = appearance.isDark ? 'dark' : 'light';
  root.dataset.palette = appearance.datasetPalette;
  root.dataset.ambientGlow = appearance.ambientGlow ? 'true' : 'false';
  root.dataset.hasWallpaper = appearance.hasWallpaper ? 'true' : 'false';

  applySchemeProperties(root, appearance.scheme);

  // WCAG AA/AAA Text Tokens
  root.style.setProperty('--studio-text-primary', appearance.textColors.primary);
  root.style.setProperty('--studio-text-secondary', appearance.textColors.secondary);
  root.style.setProperty('--studio-text-tertiary', appearance.textColors.tertiary);
  root.style.setProperty('--studio-text-muted', appearance.textColors.muted);
  root.style.setProperty('--studio-text-accent', appearance.textColors.accent);

  // 先清理旧外部主题覆写的额外变量，再写入当前主题的覆写项，避免切回内置主题时残余串台。
  for (const cssVar of EXTERNAL_MANAGED_CSS_VARS) {
    const nextValue = appearance.extraVars[cssVar];
    if (nextValue !== undefined) {
      root.style.setProperty(cssVar, nextValue);
    } else {
      root.style.removeProperty(cssVar);
    }
  }

  return appearance.surfaceColor;
}
