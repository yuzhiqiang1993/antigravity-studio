import { StudioTextColors, normalizePaletteId, type MD3ColorScheme, type ThemePaletteId } from './tokens';
import { Palettes } from './palettes';

const DARK_TEXT_ACCENT: Record<ThemePaletteId, string> = {
  white: '#38BDF8',
  blue: '#38BDF8',
  green: '#34D399',
  red: '#FB7185',
};

/** 返回当前调色板在明/暗态下的权威主题强调色（浅色取 primary，深色取高对比强调色）。 */
export function resolveThemeAccentHex(paletteId: string, isDark: boolean): string {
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

interface ThemeAppearance {
  isDark: boolean;
  paletteId: ThemePaletteId;
  scheme: MD3ColorScheme;
  surfaceColor: string;
}

/** 解析当前主题模式与主题色对应的深浅态及色彩方案。 */
export function resolveThemeAppearance(
  mode: 'system' | 'light' | 'dark',
  paletteId: string,
): ThemeAppearance {
  const isDark = isDarkMode(mode);
  const normalizedId = normalizePaletteId(paletteId);
  const palette = Palettes[normalizedId] || Palettes.white;
  const scheme = isDark ? palette.dark : palette.light;

  return {
    isDark,
    paletteId: normalizedId,
    scheme,
    surfaceColor: scheme.surface,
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

/** 将 Studio 自身 4 套原生主题色与深浅模式写入根文档 CSS 变量。 */
export function applyTheme(mode: 'system' | 'light' | 'dark', paletteId: string): string | null {
  if (typeof document === 'undefined') return null;

  const root = document.documentElement;
  const { isDark, paletteId: normalizedId, scheme, surfaceColor } = resolveThemeAppearance(mode, paletteId);

  root.classList.toggle('dark', isDark);
  root.dataset.theme = isDark ? 'dark' : 'light';
  root.dataset.palette = normalizedId;
  delete root.dataset.ambientGlow;
  delete root.dataset.hasWallpaper;

  applySchemeProperties(root, scheme);

  const textColors = isDark ? StudioTextColors.dark : StudioTextColors.light;
  root.style.setProperty('--studio-text-primary', textColors.primary);
  root.style.setProperty('--studio-text-secondary', textColors.secondary);
  root.style.setProperty('--studio-text-tertiary', textColors.tertiary);
  root.style.setProperty('--studio-text-muted', textColors.muted);
  root.style.setProperty(
    '--studio-text-accent',
    isDark ? DARK_TEXT_ACCENT[normalizedId] : scheme.onPrimaryContainer,
  );

  return surfaceColor;
}
