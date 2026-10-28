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
 * Token 维度语义色（基于主题色与高辨识度数据可视化体系）。
 *
 * 采用色相环四极分布（蓝、橙、绿、紫），杜绝相邻维度色相粘连：
 * - input: 动态映射当前系统主题主色 (Primary Sky/Blue, ~200°)，承载主输入与会话核心基调；
 * - cacheRead: 活力暖橙 (Orange, ~22°)，与主题主色天蓝构成 178° 极致冷暖互补对比，一眼即辨；
 * - output: 生机翡翠绿 (Emerald, ~155°)，代表成功生成与产出；
 * - reasoning: 智慧紫罗兰 (Violet, ~265°)，AI 思考链 (CoT / Thinking) 专属行业语义色；
 * - unattributed: 优雅中性冷灰 (Slate)，辅助兜底。
 */
export interface UsageTokenColors {
  input: string;
  cacheRead: string;
  output: string;
  reasoning: string;
  unattributed: string;
}

export const LIGHT_TOKEN_COLORS: UsageTokenColors = {
  input: 'var(--md-sys-color-primary, #0284C7)',
  cacheRead: '#EA580C',
  output: '#059669',
  reasoning: '#7C3AED',
  unattributed: '#94A3B8',
};

export const DARK_TOKEN_COLORS: UsageTokenColors = {
  input: 'var(--md-sys-color-inverse-primary, #38BDF8)',
  cacheRead: '#FB923C',
  output: '#34D399',
  reasoning: '#A78BFA',
  unattributed: '#64748B',
};

export function usageTokenColors(isDark: boolean): UsageTokenColors {
  return isDark ? DARK_TOKEN_COLORS : LIGHT_TOKEN_COLORS;
}
