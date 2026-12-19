/**
 * Material Design 3 Design Tokens for Antigravity Studio
 * Conforms to Material 3 Design Specifications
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

export type ThemePaletteId = 'white' | 'red' | 'green' | 'blue';

/**
 * 只保留 4 套主题：白曜 / 赤霞 / 绿岚 / 蓝海。
 * 历史配置里的其他色板映射到最接近的一套，避免升级后出现空主题。
 */
export function normalizePaletteId(id?: string | null): ThemePaletteId {
  if (!id) return 'white';
  const lower = id.toLowerCase().trim();
  switch (lower) {
    case 'white':
      return 'white';
    case 'red':
    case 'rose':
    case 'orange':
    case 'amber':
    case 'yellow':
      return 'red';
    case 'green':
    case 'emerald':
      return 'green';
    case 'blue':
    case 'ocean':
    case 'deep_ocean':
    case 'teal':
    case 'cyan':
      return 'blue';
    case 'purple':
    case 'dawn':
    case 'violet':
    case 'indigo':
      return 'blue';
    default:
      return 'white';
  }
}

export interface ThemePaletteDefinition {
  id: ThemePaletteId;
  labelKey: `palette${Capitalize<ThemePaletteId>}`;
  previewColor: string;
  isOutlined?: boolean;
  light: MD3ColorScheme;
  dark: MD3ColorScheme;
}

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
    muted: '#4B5B70',     // ≥5.9:1 across all light palette surfaces, 4.67:1 on highest
    onColor: '#FFFFFF',
  },
  dark: {
    primary: '#F8FAFC',   // 18.6:1 on #090D16
    secondary: '#CBD5E1', // 13.1:1 on #090D16
    tertiary: '#94A3B8',  // 7.6:1 on #090D16
    muted: '#98A8BD',     // ≥5.69:1 across all dark palette surfaces
    onColor: '#FFFFFF',
  },
} as const;
