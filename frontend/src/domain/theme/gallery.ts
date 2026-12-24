import type { CommunityThemeContributor, CommunityThemeItem, ThemePackSummary } from '../../types/ipc';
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

/** 互动或安装数更新后原地重算创作者榜积分与社区名次（与服务端/Go 口径保持一致）。 */
export function recomputeCommunityContributors(
  themes: CommunityThemeItem[],
  previous: CommunityThemeContributor[] = [],
): { themes: CommunityThemeItem[]; contributors: CommunityThemeContributor[] } {
  if (themes.length === 0) return { themes, contributors: previous };
  const prevMeta = new Map(previous.map((c) => [c.id.toLowerCase(), c]));
  type NumericContributor = CommunityThemeContributor & { downloads: number; likes: number; favorites: number };
  type Acc = { entry: NumericContributor; dual: number; pet: number; seen: Set<string> };
  const buckets = new Map<string, Acc>();
  for (const it of themes) {
    const key = themeAuthorKey(it);
    let b = buckets.get(key);
    if (!b) {
      const prev = prevMeta.get(key);
      b = {
        entry: {
          rank: 0,
          community_rank: 0,
          is_official: isOfficialCommunityTheme(it) || Boolean(prev?.is_official),
          id: key,
          name: it.author_name?.trim() || prev?.name || 'Community',
          github: it.author_github || prev?.github || '',
          url: it.author_url || prev?.url || '',
          avatar_url: it.author_avatar || prev?.avatar_url || '',
          theme_count: 0,
          downloads: 0,
          likes: 0,
          favorites: 0,
          score: 0,
          themes: [],
        },
        dual: 0,
        pet: 0,
        seen: new Set(),
      };
      buckets.set(key, b);
    }
    const tk = (it.uid || it.id).toLowerCase();
    if (b.seen.has(tk)) continue;
    b.seen.add(tk);
    b.entry.theme_count += 1;
    if (it.has_light && it.has_dark) b.dual += 1;
    if (it.has_composer_pet) b.pet += 1;
    b.entry.downloads += Math.max(0, it.downloads ?? 0);
    b.entry.likes += Math.max(0, it.reactions?.likes ?? 0);
    b.entry.favorites += Math.max(0, it.reactions?.favorites ?? 0);
    b.entry.themes = [...(b.entry.themes ?? []), it.id];
  }
  const contributors = Array.from(buckets.values()).map((b) => ({
    ...b.entry,
    score:
      b.entry.theme_count * 100
      + b.dual * 25
      + b.pet * 35
      + b.entry.downloads
      + b.entry.likes * 3
      + b.entry.favorites * 2,
  }));
  contributors.sort((a, b) =>
    (b.score - a.score)
    || (b.downloads - a.downloads)
    || (b.likes - a.likes)
    || (b.theme_count - a.theme_count)
    || a.name.localeCompare(b.name),
  );
  let communityCursor = 0;
  const rankByKey = new Map<string, number>();
  contributors.forEach((c, idx) => {
    c.rank = idx + 1;
    if (!c.is_official) {
      communityCursor += 1;
      c.community_rank = communityCursor;
      rankByKey.set(c.id.toLowerCase(), communityCursor);
      if (c.github) rankByKey.set(c.github.toLowerCase(), communityCursor);
    }
  });
  const nextThemes = themes.map((it) => {
    const rank = rankByKey.get(themeAuthorKey(it)) ?? (it.author_github ? rankByKey.get(it.author_github.toLowerCase()) : undefined) ?? 0;
    return (it.author_rank ?? 0) === rank ? it : { ...it, author_rank: rank };
  });
  return { themes: nextThemes, contributors };
}

export interface CreatorLeaderboardGroups {
  /** 全部社区创作者（按社区名次升序） */
  community: CommunityThemeContributor[];
  /** 横条默认展示的前 3 名社区创作者 */
  topCommunity: CommunityThemeContributor[];
  /** 完整弹窗中位于前 3 名之后的其余社区创作者 */
  restCommunity: CommunityThemeContributor[];
  /** 项目维护者 / 官方账号 */
  maintainers: CommunityThemeContributor[];
  /** 全部上榜人数（社区创作者 + 维护者） */
  totalCount: number;
}

/** 将创作者榜按社区排名与项目维护者清晰分组，供默认横条（前 3 + 维护者）与完整榜单弹窗共用。 */
export function partitionCreatorLeaderboard(
  contributors: CommunityThemeContributor[],
): CreatorLeaderboardGroups {
  const community: CommunityThemeContributor[] = [];
  const maintainers: CommunityThemeContributor[] = [];

  for (const entry of contributors) {
    const isMaintainer = Boolean(entry.is_official) || !entry.community_rank;
    if (isMaintainer) {
      maintainers.push(entry);
    } else {
      community.push(entry);
    }
  }

  community.sort((a, b) =>
    ((a.community_rank ?? Number.MAX_SAFE_INTEGER) - (b.community_rank ?? Number.MAX_SAFE_INTEGER))
    || (b.score - a.score)
    || ((b.downloads ?? 0) - (a.downloads ?? 0))
    || a.name.localeCompare(b.name),
  );
  maintainers.sort((a, b) => (b.score - a.score) || a.name.localeCompare(b.name));

  return {
    community,
    topCommunity: community.slice(0, 3),
    restCommunity: community.slice(3),
    maintainers,
    totalCount: community.length + maintainers.length,
  };
}
