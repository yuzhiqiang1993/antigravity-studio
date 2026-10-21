/**
 * 跑马灯几何算法集合（纯函数，无 DOM/Canvas 依赖）。
 *
 * 1:1 对齐 Kotlin `ui/.../animation/StudioMarqueeBorder.kt` 中的
 * `calculateMarqueeBeamLength` 与 `calculateDampedMarqueeSpeed`。
 * 从渲染层解耦纯数学逻辑，保证可单测与高内聚。
 */

/** 与卡片外轮廓同心的 SVG 路径；描边向内偏移半个线宽，避免边缘被裁掉。 */
export function buildMarqueeOutline(width: number, height: number, cornerRadius: number, strokeWidth: number) {
  if (![width, height, cornerRadius, strokeWidth].every(Number.isFinite) || width <= 0 || height <= 0) {
    return { path: '', perimeter: 0, radius: 0, inset: 0 };
  }
  const inset = Math.min(Math.max(0, strokeWidth / 2), width / 2, height / 2);
  const w = width - 2 * inset;
  const h = height - 2 * inset;
  const radius = Math.max(0, Math.min(cornerRadius - inset, w / 2, h / 2));
  const right = width - inset;
  const bottom = height - inset;
  const path = [
    `M ${inset + radius} ${inset}`,
    `H ${right - radius}`,
    `A ${radius} ${radius} 0 0 1 ${right} ${inset + radius}`,
    `V ${bottom - radius}`,
    `A ${radius} ${radius} 0 0 1 ${right - radius} ${bottom}`,
    `H ${inset + radius}`,
    `A ${radius} ${radius} 0 0 1 ${inset} ${bottom - radius}`,
    `V ${inset + radius}`,
    `A ${radius} ${radius} 0 0 1 ${inset + radius} ${inset}`,
    'Z',
  ].join(' ');
  return { path, perimeter: 2 * (w + h - 4 * radius) + 2 * Math.PI * radius, radius, inset };
}

/** 跑马灯基准参考周长（1:1 对齐 AppTokens.Motion.servingBorderBasePerimeter = 960dp）。 */
export const MARQUEE_BASE_PERIMETER = 960;

/** 彗尾标准比例（1:1 对齐 CMP standardRatio）。 */
export const MARQUEE_STANDARD_BEAM_RATIO = 0.24;

/** 彗尾黄金弧长区间下限（dp，1:1 对齐 CMP minArcPx 基准）。 */
export const MARQUEE_MIN_ARC = 180;

/** 彗尾黄金弧长区间上限（dp，1:1 对齐 CMP maxArcPx 基准）。 */
export const MARQUEE_MAX_ARC = 240;

/** 彗尾长度不得超过周长的比例（1:1 对齐 CMP maxAllowedPx 系数）。 */
export const MARQUEE_MAX_BEAM_SHARE = 0.25;

/**
 * 计算彗尾弧长（1:1 对齐 Kotlin `calculateMarqueeBeamLength`）。
 *
 * 规范：以周长 24% 为基准，收敛到 180dp~240dp 黄金弧长区间，
 * 且不超过周长的 25%，杜绝长边框上彗尾过长导致的"整条线全亮"失真。
 * 传入 customRatio 时按 0.05~0.90 钳制后直接取用。
 */
export function calculateMarqueeBeamLength(
  totalLength: number,
  density: number,
  customRatio?: number
): number {
  if (!Number.isFinite(totalLength) || totalLength <= 0) return 0;
  const safeDensity = Number.isFinite(density) && density > 0 ? density : 1;

  if (customRatio != null) {
    if (!Number.isFinite(customRatio)) return 0;
    return Math.max(0, totalLength * Math.min(0.9, Math.max(0.05, customRatio)));
  }

  const rawBeamLength = totalLength * MARQUEE_STANDARD_BEAM_RATIO;
  const minArcPx = MARQUEE_MIN_ARC * safeDensity;
  const maxArcPx = MARQUEE_MAX_ARC * safeDensity;
  const clampedArc = Math.min(Math.max(rawBeamLength, minArcPx), maxArcPx);
  const maxAllowedPx = totalLength * MARQUEE_MAX_BEAM_SHARE;
  return Math.min(clampedArc, maxAllowedPx);
}

/**
 * 计算感知频率阻尼巡航速度（1:1 对齐 Kotlin `calculateDampedMarqueeSpeed`）。
 *
 * v = sqrt(L * L_base) / T_base：周长越长绝对速度越快，
 * 使不同尺寸边框的跑马灯感知频率保持一致。
 */
export function calculateDampedMarqueeSpeed(
  perimeter: number,
  basePerimeter: number,
  baseDurationSeconds: number
): number {
  if (!Number.isFinite(perimeter) || perimeter <= 0) return 0;
  if (!Number.isFinite(basePerimeter) || basePerimeter <= 0) return 0;
  if (!Number.isFinite(baseDurationSeconds) || baseDurationSeconds <= 0) return 0;
  return Math.sqrt(perimeter * basePerimeter) / baseDurationSeconds;
}
