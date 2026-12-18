/**
 * 跑马灯几何算法集合（纯函数，无 DOM/Canvas 依赖）。
 *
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

/** 彗尾标准比例。 */
export const MARQUEE_STANDARD_BEAM_RATIO = 0.24;

/** 彗尾黄金弧长区间下限（dp）。 */
export const MARQUEE_MIN_ARC = 180;

/** 彗尾黄金弧长区间上限（dp）。 */
export const MARQUEE_MAX_ARC = 240;

/** 彗尾长度不得超过周长的比例。 */
export const MARQUEE_MAX_BEAM_SHARE = 0.25;

/**
 * 计算彗尾弧长。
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
 * 计算感知频率阻尼巡航速度。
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

export interface MarqueeRectGeometry {
  left: number;
  top: number;
  right: number;
  bottom: number;
  radius: number;
  straightX: number;
  straightY: number;
  cornerArc: number;
  perimeter: number;
}

/** 计算与卡片圆角轮廓同心的精确矩形分段参数（用于 Canvas 零失真周长描边）。 */
export function buildMarqueeRectGeometry(
  width: number,
  height: number,
  cornerRadius: number,
  strokeWidth: number,
  pad = 0,
): MarqueeRectGeometry {
  if (![width, height, cornerRadius, strokeWidth, pad].every(Number.isFinite) || width <= 0 || height <= 0) {
    return { left: 0, top: 0, right: 0, bottom: 0, radius: 0, straightX: 0, straightY: 0, cornerArc: 0, perimeter: 0 };
  }
  const inset = Math.min(Math.max(0, strokeWidth / 2), width / 2, height / 2);
  const w = width - 2 * inset;
  const h = height - 2 * inset;
  const radius = Math.max(0, Math.min(cornerRadius - inset, w / 2, h / 2));
  const straightX = Math.max(0, w - 2 * radius);
  const straightY = Math.max(0, h - 2 * radius);
  const cornerArc = (Math.PI / 2) * radius;
  const perimeter = 2 * (straightX + straightY) + 4 * cornerArc;
  return {
    left: pad + inset,
    top: pad + inset,
    right: pad + width - inset,
    bottom: pad + height - inset,
    radius,
    straightX,
    straightY,
    cornerArc,
    perimeter,
  };
}

export interface MarqueePathTarget {
  moveTo(x: number, y: number): void;
  lineTo(x: number, y: number): void;
  arc(x: number, y: number, radius: number, startAngle: number, endAngle: number): void;
}

/**
 * 沿圆角矩形顺时针周长描出 [startDist, startDist + segLength] 的连续弧段。
 * 使用原生直线与圆弧命令，无折线近似锯齿，自动跨过圆角与周长零点。
 */
export function traceMarqueeArcSegment(
  target: MarqueePathTarget,
  geo: MarqueeRectGeometry,
  startDist: number,
  segLength: number,
): void {
  const { left, top, right, bottom, radius, straightX, straightY, cornerArc, perimeter } = geo;
  if (perimeter <= 0 || segLength <= 0) return;
  const clampedLen = Math.min(segLength, perimeter);
  let cursor = ((startDist % perimeter) + perimeter) % perimeter;
  let remaining = clampedLen;
  let started = false;

  const segments: Array<{
    len: number;
    draw: (from: number, to: number) => void;
  }> = [
    {
      len: straightX,
      draw: (a, b) => {
        if (!started) target.moveTo(left + radius + a, top);
        target.lineTo(left + radius + b, top);
      },
    },
    {
      len: cornerArc,
      draw: (a, b) => {
        const a0 = -Math.PI / 2 + a / radius;
        const a1 = -Math.PI / 2 + b / radius;
        if (!started) target.moveTo(right - radius + Math.cos(a0) * radius, top + radius + Math.sin(a0) * radius);
        target.arc(right - radius, top + radius, radius, a0, a1);
      },
    },
    {
      len: straightY,
      draw: (a, b) => {
        if (!started) target.moveTo(right, top + radius + a);
        target.lineTo(right, top + radius + b);
      },
    },
    {
      len: cornerArc,
      draw: (a, b) => {
        const a0 = a / radius;
        const a1 = b / radius;
        if (!started) target.moveTo(right - radius + Math.cos(a0) * radius, bottom - radius + Math.sin(a0) * radius);
        target.arc(right - radius, bottom - radius, radius, a0, a1);
      },
    },
    {
      len: straightX,
      draw: (a, b) => {
        if (!started) target.moveTo(right - radius - a, bottom);
        target.lineTo(right - radius - b, bottom);
      },
    },
    {
      len: cornerArc,
      draw: (a, b) => {
        const a0 = Math.PI / 2 + a / radius;
        const a1 = Math.PI / 2 + b / radius;
        if (!started) target.moveTo(left + radius + Math.cos(a0) * radius, bottom - radius + Math.sin(a0) * radius);
        target.arc(left + radius, bottom - radius, radius, a0, a1);
      },
    },
    {
      len: straightY,
      draw: (a, b) => {
        if (!started) target.moveTo(left, bottom - radius - a);
        target.lineTo(left, bottom - radius - b);
      },
    },
    {
      len: cornerArc,
      draw: (a, b) => {
        const a0 = Math.PI + a / radius;
        const a1 = Math.PI + b / radius;
        if (!started) target.moveTo(left + radius + Math.cos(a0) * radius, top + radius + Math.sin(a0) * radius);
        target.arc(left + radius, top + radius, radius, a0, a1);
      },
    },
  ];

  // 最多绕两圈以覆盖跨 0 点续接
  let guard = 0;
  while (remaining > 1e-4 && guard < 2) {
    guard += 1;
    let offset = 0;
    for (const seg of segments) {
      if (remaining <= 1e-4) break;
      const segEnd = offset + seg.len;
      if (seg.len > 0 && cursor >= offset - 1e-6 && cursor < segEnd - 1e-6) {
        const localStart = Math.max(0, cursor - offset);
        const take = Math.min(remaining, seg.len - localStart);
        seg.draw(localStart, localStart + take);
        started = true;
        remaining -= take;
        cursor = offset + localStart + take;
        if (cursor >= perimeter - 1e-6) cursor = 0;
      }
      offset = segEnd;
    }
  }
}
