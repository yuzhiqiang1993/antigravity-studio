/**
 * Usage 模块专用设计系统视觉令牌。
 *
 * 1:1 对齐 Kotlin `ui/.../screens/usage/UsageVisualTokens.kt`。
 * 集中管理尺寸/间距/字号/配色，避免散落硬编码魔法值。
 */

// 布局与卡片基础尺寸（遵循 8dp 网格体系）
export const CardPadding = 16;

export const ChartTokens = {
  containerHeight: 220,
  plotTop: 24,
  plotBottomPadding: 12,
  plotHorizontalPadding: 12,
  axisHeight: 40,
  axisTopPadding: 4,
  axisSpacing: 2,
  strokeWidth: 2,
} as const;

export const TooltipTokens = {
  width: 206,
  cornerRadius: 8,
  elevation: 8,
  arrowWidth: 10,
  arrowHeight: 6,
  borderWidth: 1,
  paddingHorizontal: 12,
  paddingVertical: 8,
  rowSpacing: 4,
  backgroundColor: 'rgba(15, 23, 42, 0.96)',
  borderColor: 'rgba(255, 255, 255, 0.18)',
  tokenHighlightColor: '#4ade80',
  costHighlightColor: '#c4b5fd',
  sliceHighlightColor: 'rgba(139, 92, 246, 0.10)',
} as const;

export const TypographyTokens = {
  cardTitle: 15,
  modelTitle: 14,
  legendText: 12,
  heroSupporting: 12,
  axisTime: 11,
  axisTokens: 12,
  tooltipTitle: 12,
  tooltipLabel: 11,
  tooltipValue: 12,
  badgeText: 11,
  rankNumber: 11,
} as const;

export const ModelListTokens = {
  rankBadgeSize: 22,
  barHeight: 6,
  headerGap: 8,
} as const;

/**
 * Token 维度语义色（低饱和版）。
 *
 * 保留输入/缓存/输出/思考四类区分，但降低饱和度与亮度，避免在浅色主题下刺眼。
 */
export interface UsageTokenColors {
  input: string;
  cacheRead: string;
  output: string;
  reasoning: string;
  unattributed: string;
}

export const LIGHT_TOKEN_COLORS: UsageTokenColors = {
  input: '#4A7290',
  cacheRead: '#6E6390',
  output: '#4F7F6A',
  reasoning: '#96805A',
  unattributed: '#94a3b8',
};

export const DARK_TOKEN_COLORS: UsageTokenColors = {
  input: '#7FA6C4',
  cacheRead: '#9B8FBC',
  output: '#7FA995',
  reasoning: '#BFA37A',
  unattributed: '#64748b',
};

export function usageTokenColors(isDark: boolean): UsageTokenColors {
  return isDark ? DARK_TOKEN_COLORS : LIGHT_TOKEN_COLORS;
}
