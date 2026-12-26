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
