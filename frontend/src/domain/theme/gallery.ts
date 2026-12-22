import type { CommunityThemeItem, ThemePackSummary } from '../../types/ipc';
import { collectThemeSearchTexts, resolveLocalizedThemeText } from './locale';

export type ThemeView = 'installed' | 'discover' | 'local';
type Theme = ThemePackSummary | CommunityThemeItem;
export type ThemeMark = 'liked' | 'saved';
export type ThemeMarks = Record<string, Partial<Record<ThemeMark, boolean>> & {
  sync?: Partial<Record<ThemeMark, 'pending' | 'synced'>>;
}>;

const OFFICIAL_AUTHOR_KEY = 'yuzhiqiang1993';
const DAY_MS = 24 * 60 * 60 * 1000;
export const NEW_ARRIVAL_WINDOW_MS = 7 * DAY_MS;
const FRESH_BOOST_DAYS = 14;
const SPOTLIGHT_SLOTS = 2;

/** 同一主题的各个版本和安装副本共用 UID。无 UID 的旧包按来源与包名隔离。 */
export function themeMarkKey(theme: Theme): string {
  const uid = theme.uid?.trim().toLowerCase();
  return uid || ('id' in theme ? `community:${theme.id}` : `${theme.source}:${theme.pack_id}`);
}

export interface ThemeFilters {
  query: string;
  status: 'all' | 'updates' | 'uninstalled';
  liked: boolean;
  saved: boolean;
  petOnly: boolean;
  author: string | null;
  sort: 'default' | 'name' | 'popular' | 'newest' | 'likes' | 'favorites';
}

export const DEFAULT_THEME_FILTERS: ThemeFilters = {
  query: '', status: 'all', liked: false, saved: false, petOnly: false, author: null, sort: 'default',
};

export function themeAuthorKey(item: CommunityThemeItem): string {
  return (item.author_key || item.author_github || item.author_name || 'community').toLowerCase();
}

export function isOfficialCommunityTheme(item: CommunityThemeItem): boolean {
  return Boolean(item.is_official) || themeAuthorKey(item) === OFFICIAL_AUTHOR_KEY;
}

export function themePublishedMs(item: CommunityThemeItem): number {
  const ms = Date.parse(item.published_at || '');
  return Number.isFinite(ms) && ms > 0 ? ms : 0;
}

export function themeUpdatedMs(item: CommunityThemeItem): number {
  const ms = Date.parse(item.updated_at || '');
  return Number.isFinite(ms) && ms > 0 ? ms : themePublishedMs(item);
}

/** 格式化主题最后更新日期（YYYY-MM-DD）；缺失或非法时间返回空字符串。 */
export function formatThemeUpdatedDate(item?: Pick<CommunityThemeItem, 'published_at' | 'updated_at'>): string {
  if (!item) return '';
  const ms = Date.parse(item.updated_at || '') || Date.parse(item.published_at || '');
  if (!Number.isFinite(ms) || ms <= 0) return '';
  const d = new Date(ms);
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${y}-${m}-${day}`;
}

/** 7 天内首次上架的社区/官方主题视为上新作品，用于展示上新徽章与首屏保送曝光。 */
export function isNewCommunityTheme(item: CommunityThemeItem, nowMs = Date.now()): boolean {
  const pub = themePublishedMs(item);
  if (pub <= 0) return false;
  const age = nowMs - pub;
  return age >= -3600_000 && age <= NEW_ARRIVAL_WINDOW_MS;
}

/** 综合热度：融合累计安装、7 日新增、社区点赞收藏、互动宠物亮点，并结合时间新鲜度平滑衰减，防止老作品长期固化榜单。 */
export function computeThemeHotScore(item: CommunityThemeItem, nowMs = Date.now()): number {
  const downloads = Math.max(0, item.downloads ?? 0);
  const recent = Math.max(0, item.recent_downloads ?? 0);
  const likes = Math.max(0, item.reactions?.likes ?? 0);
  const favorites = Math.max(0, item.reactions?.favorites ?? 0);
  const engagement = downloads + recent * 2 + likes * 3 + favorites * 2 + (item.has_composer_pet ? 4 : 0);
  const pub = themePublishedMs(item);
  if (pub <= 0) return engagement;
  const ageDays = Math.max(0, (nowMs - pub) / DAY_MS);
  const freshnessBoost = ageDays < FRESH_BOOST_DAYS ? (FRESH_BOOST_DAYS - ageDays) * 1.5 : 0;
  let score = (engagement + freshnessBoost) / Math.pow(ageDays + 5, 0.35);
  if (!isOfficialCommunityTheme(item)) score *= 1.15;
  return score;
}

function matchesQuery(theme: Theme, query: string): boolean {
  if (!query) return true;
  const identifiers = 'id' in theme ? [theme.id, theme.author_github, theme.author_key] : [theme.pack_id];
  return [...collectThemeSearchTexts(theme), theme.name, theme.uid, theme.slug, theme.author_name, ...identifiers]
    .join(' ').toLowerCase().includes(query);
}

function comparePopularCommunity(a: CommunityThemeItem, b: CommunityThemeItem, nowMs: number): number {
  const scoreDiff = computeThemeHotScore(b, nowMs) - computeThemeHotScore(a, nowMs);
  if (Math.abs(scoreDiff) > 1e-6) return scoreDiff;
  return (b.downloads ?? 0) - (a.downloads ?? 0)
    || Number(b.has_light && b.has_dark) - Number(a.has_light && a.has_dark)
    || (a.author_rank || 999) - (b.author_rank || 999);
}

/** 在默认热门视图首页保留最多 2 席 7 天内新作保送位（社区作者优先），置于榜首之后，既留住招牌作品又确保新投稿即刻曝光。 */
function applyNewArrivalSpotlight(sorted: CommunityThemeItem[], nowMs: number): CommunityThemeItem[] {
  if (sorted.length <= 2) return sorted;
  const newcomers = sorted
    .filter((item) => isNewCommunityTheme(item, nowMs))
    .sort((a, b) =>
      Number(isOfficialCommunityTheme(a)) - Number(isOfficialCommunityTheme(b))
      || themePublishedMs(b) - themePublishedMs(a)
      || comparePopularCommunity(a, b, nowMs),
    )
    .slice(0, SPOTLIGHT_SLOTS);
  if (newcomers.length === 0) return sorted;

  const leader = sorted[0];
  const promoted = newcomers.filter((item) => item !== leader);
  if (promoted.length === 0) return sorted;

  const promotedSet = new Set(promoted);
  const rest = sorted.slice(1).filter((item) => !promotedSet.has(item));
  return [leader, ...promoted, ...rest];
}

function sortCommunityByNewest(items: CommunityThemeItem[], nowMs: number): CommunityThemeItem[] {
  const hasTimestamps = items.some((item) => themePublishedMs(item) > 0);
  if (!hasTimestamps) return [...items].reverse();
  return [...items].sort((a, b) =>
    themePublishedMs(b) - themePublishedMs(a)
    || themeUpdatedMs(b) - themeUpdatedMs(a)
    || comparePopularCommunity(a, b, nowMs),
  );
}

/** 先对整个目录筛选和排序，再从同一结果集取本页卡片与批量操作目标。 */
export function filterThemes<T extends Theme>(
  themes: T[],
  filters: ThemeFilters,
  language: string,
  installed: Map<string, CommunityThemeItem>,
  marks?: ThemeMarks,
  nowMs = Date.now(),
): T[] {
  const query = filters.query.trim().toLowerCase();
  const matches = themes.filter((theme) => {
    if (filters.status === 'uninstalled' && theme.installed_in_app) return false;
    if (filters.petOnly && 'id' in theme && !theme.has_composer_pet) return false;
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
  if (sort === 'newest') {
    if (matches.length > 0 && 'id' in matches[0]) {
      return sortCommunityByNewest(matches as unknown as CommunityThemeItem[], nowMs) as unknown as T[];
    }
    return matches;
  }
  if (sort === 'popular') {
    const ranked = matches.sort((a, b) => {
      if (!('id' in a) || !('id' in b)) return 0;
      return comparePopularCommunity(a, b, nowMs);
    });
    const allowSpotlight = !query && !filters.author && ranked.length > 2 && 'id' in ranked[0];
    if (allowSpotlight) {
      return applyNewArrivalSpotlight(ranked as unknown as CommunityThemeItem[], nowMs) as unknown as T[];
    }
    return ranked;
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
