import type { SupportedLanguage } from '../../i18n/language.ts';
import type { NavTab } from '../../types';
import type { StudioAnnouncement } from '../../types/ipc';

export type AnnouncementCardKind = 'notice' | 'x_post' | 'release' | 'gemini_reset';

export interface DisplayAnnouncementItem {
  announcement: StudioAnnouncement;
  kind: AnnouncementCardKind;
}

const DEEP_LINK_TABS: ReadonlySet<NavTab> = new Set<NavTab>([
  'overview',
  'accounts',
  'models',
  'customize',
  'sessions',
  'usage',
  'activity',
  'backup',
  'settings',
]);

export function normalizeAnnouncementKind(raw?: string): AnnouncementCardKind {
  switch (raw?.trim().toLowerCase()) {
    case 'x_post':
      return 'x_post';
    case 'release':
      return 'release';
    case 'gemini_reset':
      return 'gemini_reset';
    default:
      return 'notice';
  }
}

export function announcementReadToken(item: Pick<StudioAnnouncement, 'id' | 'updated_at'>): string {
  return `${item.id}:${item.updated_at}`;
}

export function parseStudioDeepLink(rawUrl?: string): NavTab | null {
  if (!rawUrl) return null;
  const match = /^studio:\/\/([a-z]+)$/i.exec(rawUrl.trim());
  if (!match) return null;
  const candidate = match[1].toLowerCase() as NavTab;
  return DEEP_LINK_TABS.has(candidate) ? candidate : null;
}

export function countUnreadAnnouncements(
  items: readonly StudioAnnouncement[],
  readTokens: ReadonlySet<string>,
): number {
  let count = 0;
  for (const item of items) {
    if (!readTokens.has(announcementReadToken(item))) {
      count += 1;
    }
  }
  return count;
}

/**
 * 找出尚未已读、也尚未自动弹过窗的重要公告（level === 'important'），
 * 按 id:updated_at 去重：后台编辑更新后 updated_at 推进才会再次弹出。
 */
export function findPendingImportantAnnouncements(
  items: readonly StudioAnnouncement[],
  readTokens: ReadonlySet<string>,
  autoPopupTokens: ReadonlySet<string>,
): StudioAnnouncement[] {
  const pending: StudioAnnouncement[] = [];
  for (const item of items) {
    if (item.level !== 'important') continue;
    const token = announcementReadToken(item);
    if (readTokens.has(token) || autoPopupTokens.has(token)) continue;
    pending.push(item);
  }
  return pending;
}

/**
 * 严格按后端下发列表顺序组装单列动态列表，不在前端自行拼接或伪造未下发条目。
 */
export function buildDisplayAnnouncementItems(
  items: readonly StudioAnnouncement[],
): DisplayAnnouncementItem[] {
  return items.map((announcement) => ({
    announcement,
    kind: normalizeAnnouncementKind(announcement.kind),
  }));
}

export interface RelativeTimeLabels {
  justNow: string;
  minutesAgo: (n: number) => string;
  hoursAgo: (n: number) => string;
  daysAgo: (n: number) => string;
}

export function formatAnnouncementRelativeTime(
  unixSec: number | undefined,
  labels: RelativeTimeLabels,
  language: SupportedLanguage,
  nowMs = Date.now(),
): string {
  if (!unixSec || unixSec <= 0) return '';
  const diffSec = Math.floor(nowMs / 1000) - unixSec;
  if (diffSec < 0) return formatShortDateTime(unixSec, language);
  if (diffSec < 60) return labels.justNow;
  if (diffSec < 3600) return labels.minutesAgo(Math.floor(diffSec / 60));
  if (diffSec < 86400) return labels.hoursAgo(Math.floor(diffSec / 3600));
  if (diffSec < 86400 * 30) return labels.daysAgo(Math.floor(diffSec / 86400));
  return formatShortDateTime(unixSec, language);
}

export function formatShortDateTime(unixSec: number | undefined, language: SupportedLanguage): string {
  if (!unixSec || unixSec <= 0) return '';
  return new Date(unixSec * 1000).toLocaleString(language, {
    month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  });
}

export interface TextSegment {
  text: string;
  isTag: boolean;
}

export interface InlineCodeSegment {
  text: string;
  isCode: boolean;
}

export interface AnnouncementBodyBlock {
  kind: 'paragraph' | 'copyable';
  text: string;
  copyText: string;
}

/** 拆出行内反引号 `code` 片段，渲染为等宽行内代码而不裸露反引号。 */
export function splitInlineCodeSegments(text: string): InlineCodeSegment[] {
  const parts: InlineCodeSegment[] = [];
  const regex = /`([^`\n]+)`/g;
  let lastIndex = 0;
  let match: RegExpExecArray | null = regex.exec(text);
  while (match !== null) {
    if (match.index > lastIndex) {
      parts.push({ text: text.slice(lastIndex, match.index), isCode: false });
    }
    parts.push({ text: match[1], isCode: true });
    lastIndex = regex.lastIndex;
    match = regex.exec(text);
  }
  if (lastIndex < text.length) {
    parts.push({ text: text.slice(lastIndex), isCode: false });
  }
  return parts;
}

function countInlineCodeSpans(text: string): number {
  const matches = text.match(/`[^`\n]+`/g);
  return matches ? matches.length : 0;
}

/**
 * 将公告正文安全拆分为段落与可一键复制的提示词/代码块：
 * - ``` 围栏代码块 → copyable
 * - 以 `>` 开头的引用段 → copyable（去掉行首 `>`）
 * - 多段正文内包含 >=2 处行内代码且长度 >=40 的独立段落（典型提示词块）→ copyable
 */
export function parseAnnouncementBodyBlocks(body: string): AnnouncementBodyBlock[] {
  const normalized = body.replace(/\r\n/g, '\n').trim();
  if (!normalized) return [];

  const blocks: AnnouncementBodyBlock[] = [];
  const fenceRegex = /```[^\n]*\n([\s\S]*?)```/g;
  const totalPlainParagraphs = normalized.replace(fenceRegex, '\n\n').split(/\n{2,}/).filter((p) => p.trim()).length;
  fenceRegex.lastIndex = 0;

  let cursor = 0;
  let match: RegExpExecArray | null = fenceRegex.exec(normalized);

  const pushPlainChunk = (chunk: string, totalParagraphHint: number) => {
    const paragraphs = chunk.split(/\n{2,}/).map((p) => p.trim()).filter(Boolean);
    const multiParagraph = totalParagraphHint > 1 || paragraphs.length > 1;
    for (const para of paragraphs) {
      const lines = para.split('\n');
      const isBlockquote = lines.every((line) => /^\s*>\s?/.test(line));
      if (isBlockquote) {
        const cleaned = lines.map((line) => line.replace(/^\s*>\s?/, '')).join('\n').trim();
        if (cleaned) blocks.push({ kind: 'copyable', text: cleaned, copyText: cleaned });
        continue;
      }
      const isPromptLike = multiParagraph && para.length >= 40 && countInlineCodeSpans(para) >= 2;
      blocks.push({ kind: isPromptLike ? 'copyable' : 'paragraph', text: para, copyText: para });
    }
  };

  while (match !== null) {
    if (match.index > cursor) {
      pushPlainChunk(normalized.slice(cursor, match.index), totalPlainParagraphs);
    }
    const code = match[1].replace(/\n$/, '');
    if (code.trim()) {
      blocks.push({ kind: 'copyable', text: code, copyText: code });
    }
    cursor = fenceRegex.lastIndex;
    match = fenceRegex.exec(normalized);
  }
  if (cursor < normalized.length) {
    pushPlainChunk(normalized.slice(cursor), totalPlainParagraphs);
  }
  return blocks;
}

export function resolveAnnouncementTimestamp(item: StudioAnnouncement, kind: AnnouncementCardKind): number {
  if (kind === 'gemini_reset') {
    return item.payload?.scheduled_for || item.payload?.event_at || item.updated_at;
  }
  if (kind === 'x_post') {
    return item.payload?.published_at || item.updated_at;
  }
  return item.updated_at;
}

/** 将推文正文按 #标签 切分为安全纯文本片段，避免 dangerouslySetInnerHTML。 */
export function splitHashtagSegments(text: string): TextSegment[] {
  const parts: TextSegment[] = [];
  const regex = /(#[\p{L}\p{M}\p{N}_]+)/gu;
  let lastIndex = 0;
  let match: RegExpExecArray | null = regex.exec(text);
  while (match !== null) {
    if (match.index > lastIndex) {
      parts.push({ text: text.slice(lastIndex, match.index), isTag: false });
    }
    parts.push({ text: match[0], isTag: true });
    lastIndex = regex.lastIndex;
    match = regex.exec(text);
  }
  if (lastIndex < text.length) {
    parts.push({ text: text.slice(lastIndex), isTag: false });
  }
  return parts;
}
