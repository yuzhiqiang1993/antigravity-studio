/**
 * 跑马灯几何算法集合（纯函数，无 DOM/Canvas 依赖）。
 *
 * 从渲染层解耦纯数学逻辑，保证可单测与高内聚。
 */

/** 跑马灯基准参考周长（1:1 对齐 AppTokens.Motion.servingBorderBasePerimeter = 960dp）。 */
export const MARQUEE_BASE_PERIMETER = 960;

/** 彗尾标准比例。 */
const MARQUEE_STANDARD_BEAM_RATIO = 0.24;

/** 彗尾黄金弧长区间下限（dp）。 */
const MARQUEE_MIN_ARC = 180;

/** 彗尾黄金弧长区间上限（dp）。 */
const MARQUEE_MAX_ARC = 240;

/** 彗尾长度不得超过周长的比例。 */
const MARQUEE_MAX_BEAM_SHARE = 0.25;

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

interface MarqueePathTarget {
  moveTo(x: number, y: number): void;
  lineTo(x: number, y: number): void;
  arc(x: number, y: number, radius: number, startAngle: number, endAngle: number): void;
}

const PATH_EPSILON = 1e-6;
const MIN_TRACE_LENGTH = 1e-4;

// 顺时针从顶部开始，偶数段为直线，奇数段为圆角。避免每次描边分配八组对象和闭包。
function drawOutlinePart(
  target: MarqueePathTarget, geo: MarqueeRectGeometry,
  part: number, from: number, to: number, move: boolean,
) {
  const { left, top, right, bottom, radius } = geo;
  switch (part) {
    case 0:
      if (move) target.moveTo(left + radius + from, top);
      target.lineTo(left + radius + to, top);
      return;
    case 2:
      if (move) target.moveTo(right, top + radius + from);
      target.lineTo(right, top + radius + to);
      return;
    case 4:
      if (move) target.moveTo(right - radius - from, bottom);
      target.lineTo(right - radius - to, bottom);
      return;
    case 6:
      if (move) target.moveTo(left, bottom - radius - from);
      target.lineTo(left, bottom - radius - to);
      return;
  }

  const x = part < 4 ? right - radius : left + radius;
  const y = part === 1 || part === 7 ? top + radius : bottom - radius;
  const base = (part - 3) * (Math.PI / 4);
  const start = base + from / radius;
  if (move) target.moveTo(x + Math.cos(start) * radius, y + Math.sin(start) * radius);
  target.arc(x, y, radius, start, base + to / radius);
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
  const { straightX, straightY, cornerArc, perimeter } = geo;
  if (perimeter <= 0 || segLength <= 0) return;
  let cursor = ((startDist % perimeter) + perimeter) % perimeter;
  let remaining = Math.min(segLength, perimeter);
  let move = true;

  // 长度不超过一圈，至多再走一轮补齐跨过起点的尾段。
  for (let lap = 0; lap < 2 && remaining > MIN_TRACE_LENGTH; lap++) {
    let offset = 0;
    for (let part = 0; part < 8 && remaining > MIN_TRACE_LENGTH; part++) {
      const length = part % 2 ? cornerArc : part % 4 === 0 ? straightX : straightY;
      const end = offset + length;
      if (length > 0 && cursor >= offset - PATH_EPSILON && cursor < end - PATH_EPSILON) {
        const start = Math.max(0, cursor - offset);
        const take = Math.min(remaining, length - start);
        drawOutlinePart(target, geo, part, start, start + take, move);
        move = false;
        remaining -= take;
        cursor = offset + start + take;
        if (cursor >= perimeter - PATH_EPSILON) cursor = 0;
      }
      offset = end;
    }
  }
}
