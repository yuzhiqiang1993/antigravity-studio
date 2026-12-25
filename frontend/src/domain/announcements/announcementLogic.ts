import type { NavTab } from '../../types';
import type { StudioAnnouncement, StudioAnnouncementPayload } from '../../types/ipc';

export type AnnouncementCardKind = 'notice' | 'x_post' | 'release' | 'gemini_reset';
export type AnnouncementFilterTab = 'all' | 'gemini_reset' | 'x_post' | 'notice';

export interface DisplayAnnouncementItem {
  announcement: StudioAnnouncement;
  kind: AnnouncementCardKind;
  isHistoricalSummary: boolean;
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

export function matchesAnnouncementFilter(
  kind: AnnouncementCardKind,
  filter: AnnouncementFilterTab,
): boolean {
  if (filter === 'all') return true;
  if (filter === 'notice') return kind === 'notice' || kind === 'release';
  return kind === filter;
}

/**
 * 组装弹窗展示列表：如果生效列表中没有活跃的 gemini_reset 公告，但服务端带回了历史 reset_summary，
 * 追加一条历史参考卡供用户按需查阅与一键刷新，不计入侧栏未读红点。
 */
export function buildDisplayAnnouncementItems(
  items: readonly StudioAnnouncement[],
  resetSummary: StudioAnnouncementPayload | undefined,
  historyFallbackTitle: string,
  historyFallbackBody: string,
): DisplayAnnouncementItem[] {
  const result: DisplayAnnouncementItem[] = items.map((announcement) => ({
    announcement,
    kind: normalizeAnnouncementKind(announcement.kind),
    isHistoricalSummary: false,
  }));

  const hasActiveReset = result.some((entry) => entry.kind === 'gemini_reset');
  if (!hasActiveReset && resetSummary && (resetSummary.event_id || resetSummary.event_at)) {
    result.push({
      announcement: {
        id: `gemini-reset-summary-${resetSummary.event_id || resetSummary.event_at || 'latest'}`,
        kind: 'gemini_reset',
        title: historyFallbackTitle,
        body: historyFallbackBody,
        level: 'info',
        action_label: 'Gemini Resets',
        action_url: resetSummary.attribution_url || 'https://gemini-resets.com/',
        payload: resetSummary,
        dismissible: true,
        pinned: false,
        updated_at: resetSummary.event_at || 0,
      },
      kind: 'gemini_reset',
      isHistoricalSummary: true,
    });
  }
  return result;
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
  nowMs = Date.now(),
): string {
  if (!unixSec || unixSec <= 0) return '';
  const diffSec = Math.floor(nowMs / 1000) - unixSec;
  if (diffSec < 0) {
    return formatShortDateTime(unixSec);
  }
  if (diffSec < 60) return labels.justNow;
  if (diffSec < 3600) return labels.minutesAgo(Math.floor(diffSec / 60));
  if (diffSec < 86400) return labels.hoursAgo(Math.floor(diffSec / 3600));
  if (diffSec < 86400 * 30) return labels.daysAgo(Math.floor(diffSec / 86400));
  return formatShortDateTime(unixSec);
}

export function formatShortDateTime(unixSec: number | undefined): string {
  if (!unixSec || unixSec <= 0) return '';
  const d = new Date(unixSec * 1000);
  const mm = String(d.getMonth() + 1).padStart(2, '0');
  const dd = String(d.getDate()).padStart(2, '0');
  const hh = String(d.getHours()).padStart(2, '0');
  const mi = String(d.getMinutes()).padStart(2, '0');
  return `${mm}/${dd} ${hh}:${mi}`;
}

export interface TextSegment {
  text: string;
  isTag: boolean;
}

/** 将推文正文按 #标签 切分为安全纯文本片段，避免 dangerouslySetInnerHTML。 */
export function splitHashtagSegments(text: string): TextSegment[] {
  const parts: TextSegment[] = [];
  const regex = /(#[\w\u4e00-\u9fa5]+)/g;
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
