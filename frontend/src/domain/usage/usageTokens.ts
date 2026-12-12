/**
 * Usage 模块专用设计系统视觉令牌。
 * 集中管理尺寸/间距/字号/配色，避免散落硬编码魔法值。
 */

// 布局与卡片基础尺寸（遵循 8dp 网格体系）
export const CardPadding = 16;

// 数据点保留白色内芯，网格和标注只随明暗模式切换，避免与曲线主色混淆。
export const TrendColors = {
  point: '#ffffff',
  light: { grid: 'rgba(15,23,42,0.06)', axis: 'rgba(15,23,42,0.14)', badge: '#ffffff' },
  dark: { grid: 'rgba(255,255,255,0.06)', axis: 'rgba(255,255,255,0.14)', badge: '#1e293b' },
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
  tokenHighlightColor: '#6EE7B7',
  costHighlightColor: '#DDD6FE',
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
  input: 'var(--studio-text-accent)',
  cacheRead: '#9A3412',
  output: '#065F46',
  reasoning: '#6B21A8',
  unattributed: 'var(--studio-text-muted)',
};

export const DARK_TOKEN_COLORS: UsageTokenColors = {
  input: 'var(--studio-text-accent)',
  cacheRead: '#FDBA74',
  output: '#6EE7B7',
  reasoning: '#C4B5FD',
  unattributed: 'var(--studio-text-muted)',
};

export function usageTokenColors(isDark: boolean): UsageTokenColors {
  return isDark ? DARK_TOKEN_COLORS : LIGHT_TOKEN_COLORS;
}
