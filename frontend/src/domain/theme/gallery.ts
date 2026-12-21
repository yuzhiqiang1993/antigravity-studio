import type { CommunityThemeItem, ThemePackSummary } from '../../types/ipc';
import { collectThemeSearchTexts, resolveLocalizedThemeText } from './locale';

export type ThemeView = 'installed' | 'discover' | 'local';
type Theme = ThemePackSummary | CommunityThemeItem;
export type ThemeMark = 'liked' | 'saved';
export type ThemeMarks = Record<string, Partial<Record<ThemeMark, boolean>> & {
  sync?: Partial<Record<ThemeMark, 'pending' | 'synced'>>;
}>;

/** 同一主题的各个版本和安装副本共用 UID。无 UID 的旧包按来源与包名隔离。 */
export function themeMarkKey(theme: Theme): string {
  const uid = theme.uid?.trim().toLowerCase();
  return uid || ('id' in theme ? `community:${theme.id}` : `${theme.source}:${theme.pack_id}`);
}

export interface ThemeFilters {
  query: string;
  mode: 'all' | 'light' | 'dark';
  status: 'all' | 'updates' | 'uninstalled';
  liked: boolean;
  saved: boolean;
  author: string | null;
  sort: 'default' | 'name' | 'popular' | 'likes' | 'favorites';
}

export const DEFAULT_THEME_FILTERS: ThemeFilters = {
  query: '', mode: 'all', status: 'all', liked: false, saved: false, author: null, sort: 'default',
};

export function themeAuthorKey(item: CommunityThemeItem): string {
  return (item.author_key || item.author_github || item.author_name || 'community').toLowerCase();
}

function matchesQuery(theme: Theme, query: string): boolean {
  if (!query) return true;
  const identifiers = 'id' in theme ? [theme.id, theme.author_github, theme.author_key] : [theme.pack_id];
  return [...collectThemeSearchTexts(theme), theme.name, theme.uid, theme.slug, theme.author_name, ...identifiers]
    .join(' ').toLowerCase().includes(query);
}

/** 先对整个目录筛选和排序，再从同一结果集取本页卡片与批量操作目标。 */
export function filterThemes<T extends Theme>(
  themes: T[], filters: ThemeFilters, language: string, installed: Map<string, CommunityThemeItem>, marks?: ThemeMarks,
): T[] {
  const query = filters.query.trim().toLowerCase();
  const matches = themes.filter((theme) => {
    if (filters.mode === 'light' && !theme.has_light) return false;
    if (filters.mode === 'dark' && !theme.has_dark) return false;
    if (filters.status === 'uninstalled' && theme.installed_in_app) return false;
    if (filters.author && 'id' in theme && themeAuthorKey(theme) !== filters.author) return false;
    const match = 'source' in theme && theme.source === 'antigravity_plugin'
      ? installed.get(theme.pack_id.toLowerCase()) : undefined;
    if (filters.status === 'updates' && !theme.has_update && !match?.has_update) return false;
    if (filters.liked || filters.saved) {
      const flags = marks?.[themeMarkKey(match ?? theme)];
      if ((filters.liked && !flags?.liked) || (filters.saved && !flags?.saved)) return false;
    }
    return matchesQuery(theme, query);
  });
  const { sort } = filters;
  if (sort === 'likes' || sort === 'favorites') {
    const count = (theme: Theme) => 'id' in theme ? theme.reactions?.[sort] ?? -1 : -1;
    return matches.sort((a, b) => count(b) - count(a));
  }
  if (sort === 'popular') {
    return matches.sort((a, b) => {
      if (!('id' in a) || !('id' in b)) return 0;
      return (b.downloads ?? 0) - (a.downloads ?? 0)
        || Number(b.has_light && b.has_dark) - Number(a.has_light && a.has_dark)
        || (a.author_rank || 999) - (b.author_rank || 999);
    });
  }
  if (sort === 'name') {
    const collator = new Intl.Collator(language, { numeric: true, sensitivity: 'base' });
    return matches
      .map((theme) => ({
        theme, name: resolveLocalizedThemeText(theme, language, 'id' in theme ? theme.id : theme.pack_id).displayName,
      }))
      .sort((a, b) => collator.compare(a.name, b.name))
      .map(({ theme }) => theme);
  }
  return matches;
}

const PAGE_SIZE = 12;

export function themePage(total: number, requested: number) {
  const pages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  const page = Math.min(Math.max(requested, 1), pages);
  return { total, page, pages, start: (page - 1) * PAGE_SIZE, end: Math.min(page * PAGE_SIZE, total) };
}
