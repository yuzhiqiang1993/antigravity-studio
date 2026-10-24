/**
 * Material Design 3 Design Tokens for Antigravity Studio
 * Conforms to Material 3 Design Specifications & Kotlin Desktop ThemeTokens
 */

export interface MD3ColorScheme {
  primary: string;
  onPrimary: string;
  primaryContainer: string;
  onPrimaryContainer: string;
  inversePrimary: string;

  secondary: string;
  onSecondary: string;
  secondaryContainer: string;
  onSecondaryContainer: string;

  tertiary: string;
  onTertiary: string;
  tertiaryContainer: string;
  onTertiaryContainer: string;

  background: string;
  onBackground: string;

  surface: string;
  onSurface: string;
  surfaceVariant: string;
  onSurfaceVariant: string;
  surfaceContainerLowest: string;
  surfaceContainerLow: string;
  surfaceContainer: string;
  surfaceContainerHigh: string;
  surfaceContainerHighest: string;
  surfaceDim?: string;
  surfaceBright?: string;
  inverseSurface: string;
  inverseOnSurface: string;

  outline: string;
  outlineVariant: string;

  error: string;
  onError: string;
  errorContainer: string;
  onErrorContainer: string;
}

export type ThemePaletteId =
  | 'white'
  | 'red'
  | 'orange'
  | 'amber'
  | 'green'
  | 'teal'
  | 'blue'
  | 'purple';

/**
 * 1:1 对齐 CMP ThemePalette.fromId 语义映射：
 * 支持 dawn/violet/indigo -> purple, rose -> red, ocean -> blue 等别名
 */
export function normalizePaletteId(id?: string | null): ThemePaletteId {
  if (!id) return 'white';
  const lower = id.toLowerCase().trim();
  switch (lower) {
    case 'white':
      return 'white';
    case 'red':
    case 'rose':
      return 'red';
    case 'orange':
      return 'orange';
    case 'amber':
    case 'yellow':
      return 'amber';
    case 'green':
    case 'emerald':
      return 'green';
    case 'teal':
    case 'cyan':
      return 'teal';
    case 'blue':
    case 'ocean':
    case 'deep_ocean':
      return 'blue';
    case 'purple':
    case 'dawn':
    case 'violet':
    case 'indigo':
      return 'purple';
    default:
      return 'white';
  }
}

export interface ThemePaletteDefinition {
  id: ThemePaletteId;
  labelKey: string;
  previewColor: string;
  isOutlined?: boolean;
  light: MD3ColorScheme;
  dark: MD3ColorScheme;
}

/**
 * MyGo 桌面端标准字阶体系 (对齐 MD3 Desktop Typography & 桌面端文字排版与设计规范)
 */
export const StudioTypography = {
  Display: {
    size: '32px',
    lineHeight: '40px',
    weight: '700',
    className: 'text-[32px] font-bold leading-10 tracking-tight text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]',
    description: 'Hero KPI counter, primary dashboard display metric',
  },
  L1: {
    size: '24px',
    lineHeight: '32px',
    weight: '700',
    className: 'text-2xl font-bold tracking-tight text-[var(--md-sys-color-primary)]',
    description: 'Page title (PageHeader)',
  },
  L2: {
    size: '18px',
    lineHeight: '24px',
    weight: '600',
    className: 'text-lg font-semibold leading-6 text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]',
    description: 'Section headline and modal dialog title',
  },
  L3: {
    size: '15px',
    lineHeight: '22px',
    weight: '600',
    className: 'text-[15px] font-semibold leading-snug text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]',
    description: 'Card headline, drawer header, sidebar title',
  },
  L4: {
    size: '14px',
    lineHeight: '20px',
    weight: '500',
    className: 'text-sm font-medium leading-5 text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]',
    description: 'Standard body, form input, button primary label, session title',
  },
  L5: {
    size: '12px',
    lineHeight: '16px',
    weight: '400',
    className: 'text-xs font-normal leading-4 text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]',
    description: 'Secondary subtext, subtitle, helper message, date/time',
  },
  L6: {
    size: '12px',
    lineHeight: '16px',
    weight: '600',
    className: 'text-xs font-semibold leading-4',
    description: 'Segmented tab (统一步调 12px), button action label, dropdown trigger',
  },
  L7: {
    size: '11px',
    lineHeight: '14px',
    weight: '500',
    className: 'text-[11px] font-mono leading-none text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]',
    description: 'Status badge pill, tag micro-capsule, timestamp, UUID',
  },
  Micro: {
    size: '10px',
    lineHeight: '12px',
    weight: '600',
    className: 'text-[10px] font-semibold leading-none',
    description: 'High-density boundary limit (严禁 9px/8px)',
  },
} as const;

/**
 * MD3 Elevation & Shadow Scales
 */
export const StudioElevations = {
  level0: 'none',
  level1: '0 1px 3px 0 rgba(0, 0, 0, 0.04), 0 1px 2px -1px rgba(0, 0, 0, 0.02)',
  level2: '0 4px 6px -1px rgba(0, 0, 0, 0.06), 0 2px 4px -2px rgba(0, 0, 0, 0.03)',
  level3: '0 10px 15px -3px rgba(0, 0, 0, 0.08), 0 4px 6px -4px rgba(0, 0, 0, 0.03)',
  level4: '0 20px 25px -5px rgba(0, 0, 0, 0.10), 0 8px 10px -6px rgba(0, 0, 0, 0.04)',
  level5: '0 25px 50px -12px rgba(0, 0, 0, 0.18)',
  card: '0 1px 3px 0 rgba(0, 0, 0, 0.04), 0 1px 2px -1px rgba(0, 0, 0, 0.02)',
  floating: '0 4px 12px 0 rgba(0, 0, 0, 0.08)',
  dialog: '0 20px 25px -5px rgba(0, 0, 0, 0.12)',
} as const;

/**
 * Studio Border Radius Tokens
 */
export const StudioRadius = {
  none: '0px',
  xs: '4px',
  small: '8px',
  medium: '12px',
  large: '16px',
  xl: '20px',
  dialog: '24px',
  pill: '9999px',
} as const;

/**
 * Studio Motion Tokens
 */
export const StudioMotion = {
  interaction: 120,
  hover: 150,
  navigationEnter: 180,
  navigationExit: 120,
  containerEnter: 220,
  containerExit: 160,
  stepTransitionExit: 140,
  dataUpdate: 320,
  cardEnter: 240,
  durationShort: 180,
  durationMedium: 280,
  durationLong: 400,
  standardEasing: 'cubic-bezier(0.2, 0.0, 0.0, 1.0)',
  decelerateEasing: 'cubic-bezier(0.0, 0.0, 0.2, 1.0)',
  accelerateEasing: 'cubic-bezier(0.3, 0.0, 1.0, 1.0)',
} as const;

/**
 * Studio Host Semantic Accent Colors
 */
export const StudioHostColors: Record<string, string> = {
  app: '#2563EB',
  extension: '#7C3AED',
  vscode: '#007ACC',
  cli: '#059669',
  ide: '#EA580C',
  cursor: '#A855F7',
};

/**
 * WCAG AA/AAA Text Semantic Tokens
 *
 * 对比度按实际渲染底色测量（白卡 #FFFFFF / 页面底 #F8FAFC / 蓝调底 #F0F6FA /
 * 高密度块 #E6EFF7 / 深色 #090D16~#1E293B），而不是只按纯白或纯黑估算。
 * muted 必须在这四档浅色底上都过 4.5:1，否则它承载的元信息会集体发虚。
 */
export const StudioTextColors = {
  light: {
    primary: '#0F172A',   // Slate-900 (17.9:1 on white)
    secondary: '#334155', // Slate-700 (10.4:1 on white)
    tertiary: '#475569',  // Slate-600 (7.6:1 on white)
    muted: '#5A6B80',     // 5.46 / 5.21 / 5.01 / 4.69 across light surfaces
    onColor: '#FFFFFF',
  },
  dark: {
    primary: '#F8FAFC',   // 18.6:1 on #090D16
    secondary: '#CBD5E1', // 13.1:1 on #090D16
    tertiary: '#94A3B8',  // 7.6:1 on #090D16
    muted: '#8FA0B5',     // 7.28 / 6.64 / 5.48 across dark surfaces
    onColor: '#FFFFFF',
  },
} as const;
