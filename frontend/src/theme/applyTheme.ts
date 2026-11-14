import { StudioTextColors, normalizePaletteId, type ThemePaletteId } from './tokens';
import { Palettes } from './palettes';
import { StudioApi } from '../ipc/bindings';
import { isMyGo } from 'mygo-runtime';

const DARK_TEXT_ACCENT: Record<ThemePaletteId, string> = {
  white: '#38BDF8',
  blue: '#38BDF8',
  green: '#34D399',
  red: '#FB7185',
};

/**
 * Apply Material 3 Theme CSS Custom Properties & Dark Mode Class
 */
export function applyTheme(mode: 'system' | 'light' | 'dark', paletteId: string): void {
  if (typeof document === 'undefined') return;

  const root = document.documentElement;
  const isDark =
    mode === 'dark' ||
    (mode === 'system' &&
      typeof window !== 'undefined' &&
      window.matchMedia &&
      window.matchMedia('(prefers-color-scheme: dark)').matches);

  if (isDark) {
    root.classList.add('dark');
  } else {
    root.classList.remove('dark');
  }

  const normalizedId = normalizePaletteId(paletteId);
  root.dataset.theme = isDark ? 'dark' : 'light';
  root.dataset.palette = normalizedId;

  const palette = Palettes[normalizedId] || Palettes.white;
  const scheme = isDark ? palette.dark : palette.light;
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

  const isTrayPopover =
    typeof window !== 'undefined' &&
    new URLSearchParams(window.location.search).get('tray') === '1';

  if (isMyGo() && !isTrayPopover) {
    void StudioApi.setWindowBackgroundColor(scheme.surface).catch((error) => {
      console.warn('[Theme] Failed to sync window background:', error);
    });
  }
}
