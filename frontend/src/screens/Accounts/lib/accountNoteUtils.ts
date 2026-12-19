export const ACCOUNT_NOTE_MAX_LENGTH = 120;
// 草稿允许暂时超出保存上限，用户可以继续编辑，超限时不可提交。
export const ACCOUNT_NOTE_INPUT_LIMIT = 160;
export const ACCOUNT_NOTE_WARN_LENGTH = 100;

export interface PopoverRectLike {
  left: number;
  top: number;
  bottom: number;
  width: number;
  height: number;
}

/** 计算锚点浮层坐标：优先向上展开（落在当前卡片范围），越界时自动翻折并钳制在视口内。 */
export function computeAnchoredPopoverPosition(
  anchor: PopoverRectLike,
  popoverWidth: number,
  popoverHeight: number,
  viewportWidth: number,
  viewportHeight: number,
  preferredBelow = false,
): { left: number; top: number } {
  const margin = 12;
  const gap = 7;
  let left = anchor.left;
  if (left + popoverWidth > viewportWidth - margin) {
    left = viewportWidth - popoverWidth - margin;
  }
  if (left < margin) left = margin;

  let top = preferredBelow ? anchor.bottom + gap : anchor.top - popoverHeight - gap;
  if (!preferredBelow && top < margin) {
    top = Math.min(viewportHeight - popoverHeight - margin, anchor.bottom + gap);
  } else if (preferredBelow && top + popoverHeight > viewportHeight - margin) {
    top = Math.max(margin, anchor.top - popoverHeight - gap);
  }
  return { left: Math.round(left), top: Math.round(top) };
}
