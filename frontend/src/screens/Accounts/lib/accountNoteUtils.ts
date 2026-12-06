export const ACCOUNT_NOTE_MAX_LENGTH = 120;

export interface NoteDisplaySnippet {
  text: string;
  matched: boolean;
}

export interface NoteHighlightSegment {
  text: string;
  highlighted: boolean;
}

export interface PopoverRectLike {
  left: number;
  top: number;
  bottom: number;
  width: number;
  height: number;
}

/**
 * 生成底栏单行备注展示文本：换行折叠为 ` · `；
 * 搜索词命中备注后半段时自动截取包含命中词的上下文，避免省略号吞掉命中结果。
 */
export function buildNoteDisplaySnippet(note: string, query: string): NoteDisplaySnippet {
  const flat = note.trim().replace(/\s*\n+\s*/g, ' · ');
  const q = query.trim();
  if (!q) return { text: flat, matched: false };
  const idx = flat.toLowerCase().indexOf(q.toLowerCase());
  if (idx < 0) return { text: flat, matched: false };
  if (idx > 10) {
    const start = Math.max(0, idx - 6);
    return { text: `…${flat.slice(start)}`, matched: true };
  }
  return { text: flat, matched: true };
}

/** 按大小写不敏感切分文本，供高亮渲染命中片段。 */
export function splitNoteHighlightSegments(text: string, query: string): NoteHighlightSegment[] {
  const q = query.trim();
  if (!q || !text) return [{ text, highlighted: false }];
  const lowerText = text.toLowerCase();
  const lowerQuery = q.toLowerCase();
  const segments: NoteHighlightSegment[] = [];
  let cursor = 0;
  while (cursor < text.length) {
    const found = lowerText.indexOf(lowerQuery, cursor);
    if (found < 0) {
      segments.push({ text: text.slice(cursor), highlighted: false });
      break;
    }
    if (found > cursor) {
      segments.push({ text: text.slice(cursor, found), highlighted: false });
    }
    segments.push({ text: text.slice(found, found + q.length), highlighted: true });
    cursor = found + q.length;
  }
  return segments;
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
