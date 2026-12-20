import type { ThemeSeeds, ThemeSyntax, ThemeVariant } from '../types/ipc';
import type { MD3ColorScheme } from './tokens';
import {
  adjustOklch,
  ensureContrast,
  hexToOklch,
  mixHex,
  normalizeOpaqueHex,
  oklchToHex,
  parseHexColor,
  pickReadableOnColor,
} from './colorMath';

export interface DerivedTextColors {
  primary: string;
  secondary: string;
  tertiary: string;
  muted: string;
  accent: string;
}

export interface DerivedExternalTheme {
  isDark: boolean;
  scheme: MD3ColorScheme;
  textColors: DerivedTextColors;
  accentHex: string;
  ambientGlow: boolean;
  extraVars: Record<string, string>;
}

const SYNTAX_VAR_MAP: ReadonlyArray<readonly [keyof ThemeSyntax, string]> = [
  ['comment', '--studio-syntax-comment'],
  ['punctuation', '--studio-syntax-punctuation'],
  ['property', '--studio-syntax-property'],
  ['deleted', '--studio-syntax-deleted'],
  ['inserted', '--studio-syntax-inserted'],
  ['tag', '--studio-syntax-tag'],
  ['constant', '--studio-syntax-constant'],
  ['number', '--studio-syntax-number'],
  ['string', '--studio-syntax-string'],
  ['attrName', '--studio-syntax-attr-name'],
  ['builtin', '--studio-syntax-builtin'],
  ['operator', '--studio-syntax-operator'],
  ['variable', '--studio-syntax-variable'],
  ['attrValue', '--studio-syntax-attr-value'],
  ['keyword', '--studio-syntax-keyword'],
  ['function', '--studio-syntax-function'],
  ['className', '--studio-syntax-class-name'],
  ['regex', '--studio-syntax-regex'],
];

/** 所有可能由外部主题写入的额外 CSS 变量名（切换或还原内置色板时统一清理，杜绝串台）。 */
export const EXTERNAL_MANAGED_CSS_VARS: readonly string[] = [
  '--studio-sidebar-bg',
  '--studio-home-glow',
  '--studio-card-opacity',
  '--studio-surface-blur',
  '--studio-text-success',
  '--studio-text-warning',
  '--studio-text-error',
  '--studio-text-info',
  '--studio-status-success',
  '--studio-status-success-container',
  '--studio-status-on-success-container',
  '--studio-status-warning',
  '--studio-status-warning-container',
  '--studio-status-on-warning-container',
  '--studio-status-error',
  '--studio-status-error-container',
  '--studio-status-on-error-container',
  '--studio-status-info',
  '--studio-status-info-container',
  '--studio-status-on-info-container',
  '--studio-code-foreground',
  ...SYNTAX_VAR_MAP.map(([, cssVar]) => cssVar),
];

function deriveSurfaceRamp(isDark: boolean, bg: string, cardSeed?: string) {
  const hasExplicitCard = Boolean(cardSeed);
  const surface = hasExplicitCard
    ? normalizeOpaqueHex(cardSeed, bg, bg)
    : isDark
      ? bg
      : adjustOklch(bg, 0.015, 0.7);
  if (isDark) {
    const base = hasExplicitCard ? surface : bg;
    return {
      surface,
      surfaceVariant: adjustOklch(base, 0.08, 0.9),
      lowest: adjustOklch(bg, -0.04, 0.9),
      low: adjustOklch(bg, 0.025, 0.95),
      container: hasExplicitCard ? surface : adjustOklch(bg, 0.055, 0.95),
      high: adjustOklch(base, 0.1, 0.95),
      highest: adjustOklch(base, 0.16, 0.9),
      dim: bg,
      bright: adjustOklch(base, 0.11, 0.95),
    };
  }
  const base = hasExplicitCard ? surface : bg;
  return {
    surface,
    surfaceVariant: adjustOklch(base, -0.045, 0.95),
    lowest: adjustOklch(base, 0.03, 0.5),
    low: adjustOklch(base, -0.02, 0.85),
    container: hasExplicitCard ? surface : adjustOklch(base, -0.025, 0.85),
    high: adjustOklch(base, -0.05, 0.95),
    highest: adjustOklch(base, -0.09, 1.0),
    dim: adjustOklch(base, -0.09, 1.0),
    bright: adjustOklch(base, 0.03, 0.5),
  };
}

function deriveStatusOverrides(
  isDark: boolean,
  seeds: ThemeSeeds,
  surfaces: readonly string[],
): Record<string, string> {
  const vars: Record<string, string> = {};
  const applyStatus = (
    raw: string | undefined,
    prefix: 'success' | 'warning' | 'error' | 'info',
  ) => {
    const parsed = parseHexColor(raw);
    if (!parsed) return;
    const base = normalizeOpaqueHex(raw, surfaces[0], surfaces[0]);
    const container = isDark
      ? mixHex(surfaces[1] ?? surfaces[0], base, 0.22)
      : mixHex('#ffffff', base, 0.14);
    const onContainer = ensureContrast(base, [container, surfaces[0]], 4.5, isDark);
    const textTone = ensureContrast(base, surfaces, 4.5, isDark);
    vars[`--studio-status-${prefix}`] = base;
    vars[`--studio-status-${prefix}-container`] = container;
    vars[`--studio-status-on-${prefix}-container`] = onContainer;
    vars[`--studio-text-${prefix}`] = textTone;
  };

  applyStatus(seeds.success, 'success');
  applyStatus(seeds.warning, 'warning');
  applyStatus(seeds.error, 'error');
  applyStatus(seeds.link, 'info');
  return vars;
}

function deriveExtraVars(
  variant: ThemeVariant,
  isDark: boolean,
  surfaces: readonly string[],
  hasWallpaper: boolean,
): Record<string, string> {
  const seeds = variant.seeds ?? {};
  const vars: Record<string, string> = {
    ...deriveStatusOverrides(isDark, seeds, surfaces),
  };

  if (seeds.sidebar) {
    vars['--studio-sidebar-bg'] = seeds.sidebar;
  }
  if (seeds.homeGlow) {
    vars['--studio-home-glow'] = seeds.homeGlow;
  }
  if (seeds.codeForeground) {
    vars['--studio-code-foreground'] = ensureContrast(
      normalizeOpaqueHex(seeds.codeForeground, surfaces[0], surfaces[0]),
      surfaces,
      4.5,
      isDark,
    );
  }

  const syntax = variant.syntax ?? {};
  for (const [key, cssVar] of SYNTAX_VAR_MAP) {
    const value = syntax[key];
    if (value) {
      vars[cssVar] = value;
    }
  }

  const studio = variant.studio;
  if (studio?.cardOpacity !== undefined && studio.cardOpacity >= 0.65 && studio.cardOpacity <= 1) {
    vars['--studio-card-opacity'] = String(Math.round(studio.cardOpacity * 100));
  } else if (hasWallpaper) {
    vars['--studio-card-opacity'] = isDark ? '88' : '91';
  }

  const blur = studio?.surfaceBlur;
  if (blur === 'none') {
    vars['--studio-surface-blur'] = '0px';
  } else if (blur === 'frosted') {
    vars['--studio-surface-blur'] = '18px';
  } else if (blur === 'subtle' || hasWallpaper) {
    vars['--studio-surface-blur'] = '10px';
  }

  return vars;
}

function deriveAccentRoles(
  isDark: boolean,
  bg: string,
  onSurface: string,
  primary: string,
  ramp: ReturnType<typeof deriveSurfaceRamp>,
  primaryForegroundSeed?: string,
) {
  const onPrimary = pickReadableOnColor(
    primary,
    primaryForegroundSeed ? normalizeOpaqueHex(primaryForegroundSeed, '#ffffff', primary) : undefined,
  );
  const primaryLch = hexToOklch(primary);
  const primaryContainer = isDark
    ? oklchToHex({
        l: Math.max(0.24, Math.min(0.38, primaryLch.l * 0.55)),
        c: Math.min(0.14, primaryLch.c * 0.8),
        h: primaryLch.h,
      })
    : oklchToHex({ l: 0.92, c: Math.min(0.08, primaryLch.c * 0.45), h: primaryLch.h });
  const onPrimaryContainer = ensureContrast(
    isDark ? adjustOklch(primary, 0.3, 0.5) : adjustOklch(primary, -0.25, 0.9),
    [primaryContainer],
    5.5,
    isDark,
  );
  const inversePrimary = isDark ? adjustOklch(primary, 0.18, 0.9) : adjustOklch(primary, 0.22, 0.85);

  const secondary = ensureContrast(
    mixHex(onSurface, primary, isDark ? 0.18 : 0.2),
    [bg, ramp.container],
    4.5,
    isDark,
  );
  const secondaryContainer = isDark ? ramp.high : ramp.surfaceVariant;
  const tertiary = oklchToHex({
    l: isDark ? Math.max(0.58, Math.min(0.76, primaryLch.l)) : Math.max(0.42, Math.min(0.58, primaryLch.l)),
    c: Math.max(0.08, Math.min(0.18, primaryLch.c * 0.9)),
    h: (primaryLch.h + 52) % 360,
  });
  const tertiaryContainer = isDark ? mixHex(bg, tertiary, 0.24) : mixHex('#ffffff', tertiary, 0.16);

  return {
    primary,
    onPrimary,
    primaryContainer,
    onPrimaryContainer,
    inversePrimary,
    secondary,
    onSecondary: pickReadableOnColor(secondary),
    secondaryContainer,
    onSecondaryContainer: ensureContrast(onSurface, [secondaryContainer], 4.5, isDark),
    tertiary,
    onTertiary: pickReadableOnColor(tertiary),
    tertiaryContainer,
    onTertiaryContainer: ensureContrast(tertiary, [tertiaryContainer], 5.0, isDark),
  };
}

/**
 * 将 /theme 精简种子自动派生为完整的 Studio MD3 配色方案，并强制通过 WCAG 对比度安全阀。
 */
export function deriveExternalTheme(variant: ThemeVariant, hasWallpaper = false): DerivedExternalTheme {
  const isDark = variant.mode !== 'light';
  const seeds = variant.seeds ?? {};

  const bg = normalizeOpaqueHex(seeds.background, isDark ? '#090d16' : '#ffffff');
  const rawFg = normalizeOpaqueHex(seeds.foreground, isDark ? '#f8fafc' : '#0f172a', bg);
  const primary = normalizeOpaqueHex(seeds.primary, isDark ? '#38bdf8' : '#0284c7', bg);

  const ramp = deriveSurfaceRamp(isDark, bg, seeds.card);
  const readabilitySurfaces = [bg, ramp.surface, ramp.container, ramp.high];
  const onBackground = ensureContrast(rawFg, [bg, ramp.surface], 7.0, isDark);
  const onSurface = ensureContrast(rawFg, [ramp.surface, ramp.container], 7.0, isDark);
  const accents = deriveAccentRoles(isDark, bg, onSurface, primary, ramp, seeds.primaryForeground);

  const defaultOutline = mixHex(bg, onSurface, isDark ? 0.36 : 0.38);
  const defaultOutlineVariant = mixHex(bg, onSurface, isDark ? 0.22 : 0.18);
  const outline = seeds.border ? normalizeOpaqueHex(seeds.border, defaultOutline, bg) : defaultOutline;
  const outlineVariant = seeds.cardBorder
    ? normalizeOpaqueHex(seeds.cardBorder, defaultOutlineVariant, ramp.surface)
    : defaultOutlineVariant;

  const rawError = seeds.error
    ? normalizeOpaqueHex(seeds.error, isDark ? '#f87171' : '#b91c1c', bg)
    : isDark ? '#f87171' : '#b91c1c';
  const errorContainer = isDark ? mixHex(bg, rawError, 0.28) : mixHex('#ffffff', rawError, 0.14);

  const textSecondary = ensureContrast(mixHex(onSurface, ramp.surface, 0.2), readabilitySurfaces, 5.5, isDark);
  const textTertiary = ensureContrast(mixHex(onSurface, ramp.surface, 0.34), readabilitySurfaces, 4.5, isDark);
  const textMuted = ensureContrast(mixHex(onSurface, ramp.surface, 0.42), readabilitySurfaces, 4.5, isDark);
  const accentHex = ensureContrast(
    isDark ? adjustOklch(primary, 0.1, 1.0) : primary,
    [bg, ramp.surface, ramp.container],
    4.5,
    isDark,
  );

  const scheme: MD3ColorScheme = {
    ...accents,
    background: bg,
    onBackground,
    surface: ramp.surface,
    onSurface,
    surfaceVariant: ramp.surfaceVariant,
    onSurfaceVariant: textSecondary,
    surfaceContainerLowest: ramp.lowest,
    surfaceContainerLow: ramp.low,
    surfaceContainer: ramp.container,
    surfaceContainerHigh: ramp.high,
    surfaceContainerHighest: ramp.highest,
    surfaceDim: ramp.dim,
    surfaceBright: ramp.bright,
    inverseSurface: isDark ? '#f8fafc' : '#0f172a',
    inverseOnSurface: isDark ? '#0f172a' : '#f8fafc',
    outline,
    outlineVariant,
    error: rawError,
    onError: pickReadableOnColor(rawError),
    errorContainer,
    onErrorContainer: ensureContrast(rawError, [errorContainer], 4.5, isDark),
  };

  return {
    isDark,
    scheme,
    textColors: { primary: onSurface, secondary: textSecondary, tertiary: textTertiary, muted: textMuted, accent: accentHex },
    accentHex,
    ambientGlow: variant.studio?.ambientGlow !== false,
    extraVars: deriveExtraVars(variant, isDark, readabilitySurfaces, hasWallpaper),
  };
}
