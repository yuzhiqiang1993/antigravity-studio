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
  arrowWidth: 10,
  arrowHeight: 6,
  backgroundColor: 'rgba(15, 23, 42, 0.96)',
  borderColor: 'rgba(255, 255, 255, 0.18)',
  tokenHighlightColor: '#6EE7B7',
  costHighlightColor: '#DDD6FE',
  sliceHighlightColor: 'rgba(139, 92, 246, 0.10)',
} as const;

export const TypographyTokens = {
  cardTitle: 15,
  rankNumber: 11,
} as const;

export const ModelListTokens = {
  rankBadgeSize: 22,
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

const LIGHT_TOKEN_COLORS: UsageTokenColors = {
  input: 'var(--studio-text-accent)',
  cacheRead: '#9A3412',
  output: '#065F46',
  reasoning: '#6B21A8',
  unattributed: 'var(--studio-text-muted)',
};

const DARK_TOKEN_COLORS: UsageTokenColors = {
  input: 'var(--studio-text-accent)',
  cacheRead: '#FDBA74',
  output: '#6EE7B7',
  reasoning: '#C4B5FD',
  unattributed: 'var(--studio-text-muted)',
};

export function usageTokenColors(isDark: boolean): UsageTokenColors {
  return isDark ? DARK_TOKEN_COLORS : LIGHT_TOKEN_COLORS;
}

/**
 * 用量工作台五维独立数据光谱色板（与 4 套 MD3 主题色板解耦）。
 *
 * 独立色相确保在白曜 / 赤霞 / 绿岚 / 蓝海的浅/深 8 种组合下均无同色相撞车：
 * - input: 天蓝（常规输入）
 * - cacheRead: 翡翠绿（缓存读取，呼应缓存省钱正面效率语义）
 * - cacheWrite: 松石青（缓存写入）
 * - output: 琥珀金（高单价模型输出）
 * - reasoning: 紫罗兰（思考推理链）
 * - unattributed: 中性冷灰（未归因）
 */
export interface UsageSpectrumColors {
  input: string;
  cacheRead: string;
  cacheWrite: string;
  output: string;
  reasoning: string;
  unattributed: string;
}

const LIGHT_SPECTRUM_COLORS: UsageSpectrumColors = {
  input: '#0284C7',
  cacheRead: '#059669',
  cacheWrite: '#0D9488',
  output: '#D97706',
  reasoning: '#7C3AED',
  unattributed: '#64748B',
};

const DARK_SPECTRUM_COLORS: UsageSpectrumColors = {
  input: '#38BDF8',
  cacheRead: '#34D399',
  cacheWrite: '#2DD4BF',
  output: '#FBBF24',
  reasoning: '#A78BFA',
  unattributed: '#94A3B8',
};

export function usageSpectrumColors(isDark: boolean): UsageSpectrumColors {
  return isDark ? DARK_SPECTRUM_COLORS : LIGHT_SPECTRUM_COLORS;
}
