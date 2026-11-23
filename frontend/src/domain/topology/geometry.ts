export interface Point {
  x: number;
  y: number;
}

export interface Bounds {
  x: number;
  y: number;
  width: number;
  height: number;
}

export const ZERO_POINT: Point = { x: 0, y: 0 };

export function isZeroPoint(point: Point | null | undefined): boolean {
  return !point || (point.x === 0 && point.y === 0);
}

export function centerRight(bounds: Bounds): Point {
  return { x: bounds.x + bounds.width, y: bounds.y + bounds.height / 2 };
}

/**
 * 以「布局盒」测量元素边界，同时满足两个硬约束：
 *
 * 1. **不受 transform 影响**：卡片入场动画、悬停放大都会让 `getBoundingClientRect()`
 *    的宽高与位置瞬时变化，直接用来算锚点会让连线抖动；
 * 2. **坐标系与画布完全一致**：画布是 `absolute inset-0`，原点在容器的 padding box
 *    左上角（不含 1px 边框）。`offsetLeft/offsetTop` 沿 `offsetParent` 链累加后，
 *    正是相对容器 padding box 的布局偏移。
 */
export function toStableLocalBounds(el: HTMLElement, container: HTMLElement): Bounds {
  const elRect = el.getBoundingClientRect();
  const containerRect = container.getBoundingClientRect();

  const width = el.offsetWidth || elRect.width;
  const height = el.offsetHeight || elRect.height;

  let borderLeft = 0;
  let borderTop = 0;
  try {
    const cs = window.getComputedStyle(container);
    borderLeft = parseFloat(cs.borderLeftWidth) || 0;
    borderTop = parseFloat(cs.borderTopWidth) || 0;
  } catch {
    // 忽略样式查询异常
  }

  const centerX = (elRect.left + elRect.right) / 2;
  const centerY = (elRect.top + elRect.bottom) / 2;

  const x = centerX - (containerRect.left + borderLeft) - width / 2;
  const y = centerY - (containerRect.top + borderTop) - height / 2;

  return {
    x,
    y,
    width,
    height,
  };
}
