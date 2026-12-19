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

/**
 * 解析当前主题模式与调色板对应的深浅态及 MD3 色彩方案。
 */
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

/**
 * Apply Material 3 Theme CSS Custom Properties & Dark Mode Class
 */
export function applyTheme(mode: 'system' | 'light' | 'dark', paletteId: string): string | null {
  if (typeof document === 'undefined') return null;

  const root = document.documentElement;
  const { isDark, paletteId: normalizedId, scheme, surfaceColor } = resolveThemeAppearance(mode, paletteId);

  if (isDark) {
    root.classList.add('dark');
  } else {
    root.classList.remove('dark');
  }

  root.dataset.theme = isDark ? 'dark' : 'light';
  root.dataset.palette = normalizedId;

  const textColors = isDark ? StudioTextColors.dark : StudioTextColors.light;

  // Primary
  root.style.setProperty('--md-sys-color-primary', scheme.primary);
  root.style.setProperty('--md-sys-color-on-primary', scheme.onPrimary);
  root.style.setProperty('--md-sys-color-primary-container', scheme.primaryContainer);
  root.style.setProperty('--md-sys-color-on-primary-container', scheme.onPrimaryContainer);
  root.style.setProperty('--md-sys-color-inverse-primary', scheme.inversePrimary);

  // Secondary
  root.style.setProperty('--md-sys-color-secondary', scheme.secondary);
  root.style.setProperty('--md-sys-color-on-secondary', scheme.onSecondary);
  root.style.setProperty('--md-sys-color-secondary-container', scheme.secondaryContainer);
  root.style.setProperty('--md-sys-color-on-secondary-container', scheme.onSecondaryContainer);

  // Tertiary
  root.style.setProperty('--md-sys-color-tertiary', scheme.tertiary);
  root.style.setProperty('--md-sys-color-on-tertiary', scheme.onTertiary);
  root.style.setProperty('--md-sys-color-tertiary-container', scheme.tertiaryContainer);
  root.style.setProperty('--md-sys-color-on-tertiary-container', scheme.onTertiaryContainer);

  // Background
  root.style.setProperty('--md-sys-color-background', scheme.background);
  root.style.setProperty('--md-sys-color-on-background', scheme.onBackground);

  // Surface
  root.style.setProperty('--md-sys-color-surface', scheme.surface);
  root.style.setProperty('--md-sys-color-on-surface', scheme.onSurface);
  root.style.setProperty('--md-sys-color-surface-variant', scheme.surfaceVariant);
  root.style.setProperty('--md-sys-color-on-surface-variant', scheme.onSurfaceVariant);

  // Surface Containers (Tinted Tonal Surfaces)
  root.style.setProperty('--md-sys-color-surface-container-lowest', scheme.surfaceContainerLowest);
  root.style.setProperty('--md-sys-color-surface-container-low', scheme.surfaceContainerLow);
  root.style.setProperty('--md-sys-color-surface-container', scheme.surfaceContainer);
  root.style.setProperty('--md-sys-color-surface-container-high', scheme.surfaceContainerHigh);
  root.style.setProperty('--md-sys-color-surface-container-highest', scheme.surfaceContainerHighest);
  if (scheme.surfaceDim) root.style.setProperty('--md-sys-color-surface-dim', scheme.surfaceDim);
  if (scheme.surfaceBright) root.style.setProperty('--md-sys-color-surface-bright', scheme.surfaceBright);

  // Inverse Surface
  root.style.setProperty('--md-sys-color-inverse-surface', scheme.inverseSurface);
  root.style.setProperty('--md-sys-color-inverse-on-surface', scheme.inverseOnSurface);

  // Outline
  root.style.setProperty('--md-sys-color-outline', scheme.outline);
  root.style.setProperty('--md-sys-color-outline-variant', scheme.outlineVariant);

  // Error
  root.style.setProperty('--md-sys-color-error', scheme.error);
  root.style.setProperty('--md-sys-color-on-error', scheme.onError);
  root.style.setProperty('--md-sys-color-error-container', scheme.errorContainer);
  root.style.setProperty('--md-sys-color-on-error-container', scheme.onErrorContainer);

  // WCAG AA/AAA Text Tokens
  root.style.setProperty('--studio-text-primary', textColors.primary);
  root.style.setProperty('--studio-text-secondary', textColors.secondary);
  root.style.setProperty('--studio-text-tertiary', textColors.tertiary);
  root.style.setProperty('--studio-text-muted', textColors.muted);
  // 强调文字：浅色取加深后的 onPrimaryContainer（≥6.7:1），
  // 深色取高对比主题亮色（≥6.4:1），避免深底上使用沉稳按钮主色导致文字发暗。
  root.style.setProperty(
    '--studio-text-accent',
    isDark ? DARK_TEXT_ACCENT[normalizedId] : scheme.onPrimaryContainer,
  );

  return surfaceColor;
}
