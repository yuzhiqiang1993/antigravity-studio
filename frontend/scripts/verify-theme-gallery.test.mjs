import { expect, test } from 'bun:test';
import {
  computeThemeHotScore,
  DEFAULT_THEME_FILTERS,
  filterThemes,
  formatThemeUpdatedDate,
  isNewCommunityTheme,
  partitionCreatorLeaderboard,
  recomputeCommunityContributors,
  themeMarkKey,
  themePage,
} from '../src/domain/theme/gallery';
import { resolveLocalizedThemeText } from '../src/domain/theme/locale';
import { readCommunitySnapshot, writeCommunitySnapshot } from '../src/domain/theme/communityCache';

test('广场先对整个目录组合筛选与排序，末页缩短后回到有效页', () => {
  const themes = Array.from({ length: 125 }, (_, i) => ({
    id: `theme-${i}`, uid: `${i % 2 === 0 ? 'alice' : 'bob'}/theme-${i}`, display_name: `Theme ${i}`,
    author_key: i % 2 === 0 ? 'alice' : 'bob',
    tags: ['snow'], installed_in_app: i < 10, downloads: i,
  }));
  const results = filterThemes(themes, {
    ...DEFAULT_THEME_FILTERS, query: ' Snow ', status: 'uninstalled', author: 'alice', sort: 'popular',
  }, 'zh-CN', new Map());
  expect(results).toHaveLength(58);
  expect(results[0].id).toBe('theme-124');
  expect(themes[0].id).toBe('theme-0');
  const byName = filterThemes(results, { ...DEFAULT_THEME_FILTERS, sort: 'name' }, 'en-US', new Map());
  expect(byName[0].id).toBe('theme-10');
  expect(byName.at(-1).id).toBe('theme-124');
  const { start, end, page } = themePage(results.length, 11);
  expect(page).toBe(5);
  expect(results.slice(start, end).map((t) => t.downloads)).toEqual([28, 26, 24, 22, 20, 18, 16, 14, 12, 10]);
  expect(themePage(0, 5)).toMatchObject({ page: 1, start: 0, end: 0 });
});

test('同名主题按作者隔离，旧包沿用广场标记，更新和收藏可以同时筛选', () => {
  const theme = { id: 'mist-1', uid: 'alice/mist', has_update: true };
  const other = { ...theme, id: 'mist-2', uid: 'bob/mist' };
  const legacy = { source: 'antigravity_plugin', pack_id: 'mist', uid: 'local/mist' };
  const installed = new Map([['mist', theme]]);
  const marks = { [themeMarkKey(theme)]: { saved: true, liked: true }, [themeMarkKey(other)]: { liked: true } };
  const filters = { ...DEFAULT_THEME_FILTERS, liked: true, saved: true, status: 'updates' };
  expect(filterThemes([theme, other], filters, 'en-US', installed, marks)).toEqual([theme]);
  expect(filterThemes([legacy], filters, 'en-US', installed, marks)).toEqual([legacy]);
  expect(filterThemes([{ ...legacy, source: 'pack' }], filters, 'en-US', installed, marks)).toEqual([]);
  expect(themeMarkKey({ ...legacy, uid: 'Alice/Mist', version: '2' })).toBe(themeMarkKey(theme));
});

test('本机点赞与收藏独立保存，写入失败时保留原状态，取消最后一项后清理记录', async () => {
  const original = globalThis.window;
  let saved = JSON.stringify({ 'alice/mist': { saved: true } });
  let fail = false;
  globalThis.window = { localStorage: {
    getItem: () => saved,
    setItem: (_, value) => {
      if (fail) throw new Error('storage full');
      saved = value;
    },
  } };
  try {
    const { useThemeWorkbenchStore: store } = await import('../src/stores/useThemeWorkbenchStore');
    const { toggleThemeMark } = store.getState();
    expect(toggleThemeMark('alice/mist', 'liked')).toBe(true);
    expect(JSON.parse(saved)['alice/mist']).toEqual({ saved: true, liked: true });
    fail = true;
    expect(toggleThemeMark('alice/mist', 'liked')).toBe(false);
    expect(store.getState().themeMarks).toEqual(JSON.parse(saved));
    fail = false;
    toggleThemeMark('alice/mist', 'saved');
    expect(JSON.parse(saved)['alice/mist']).toEqual({ liked: true });
    toggleThemeMark('alice/mist', 'liked');
    expect(JSON.parse(saved)).toEqual({});
  } finally {
    if (original === undefined) delete globalThis.window;
    else globalThis.window = original;
  }
});

test('互动排序独立于安装量，保留零值并将未知统计排在最后', () => {
  const items = [
    { id: 'legacy', downloads: 5000 },
    { id: 'a', reactions: { likes: 0, favorites: 8 } },
    { id: 'b', reactions: { likes: 2, favorites: 3 } },
    { id: 'c', reactions: { likes: 1200, favorites: 0 } },
  ];
  const order = (sort) => filterThemes(items, { ...DEFAULT_THEME_FILTERS, sort }, 'zh-CN', new Map()).map((t) => t.id);
  expect(order('likes')).toEqual(['c', 'b', 'a', 'legacy']);
  expect(order('favorites')).toEqual(['a', 'b', 'c', 'legacy']);
});

test('连续点赞撤销、离线重试和旧快照不会破坏最终计数，也不会上传原有本机收藏', async () => {
  const { useThemeWorkbenchStore: store } = await import('../src/stores/useThemeWorkbenchStore');
  const { StudioApi } = await import('../src/ipc/bindings');
  const original = globalThis.window;
  const { listCommunityThemes, setCommunityThemeReaction } = StudioApi;
  const uid = 'alice/mist';
  const counts = (likes, revision) => ({ likes, favorites: 4, revision });
  const snapshot = {
    themes: [{
      uid,
      author_key: 'alice',
      author_name: 'Alice',
      has_light: true,
      downloads: 5,
      reactions: counts(10, 14),
    }],
    contributors: [{
      id: 'alice',
      name: 'Alice',
      theme_count: 1,
      downloads: 5,
      likes: 10,
      favorites: 4,
      score: 143,
      rank: 1,
      community_rank: 1,
    }],
  };
  const calls = [];
  const first = Promise.withResolvers();
  let saved;
  globalThis.window = {
    localStorage: {
      setItem: (k, value) => {
        if (k === 'studio:theme_marks:v1') saved = JSON.parse(value);
      },
    },
  };
  try {
    store.setState({ themeMarks: { [uid]: { saved: true } }, communityCatalog: null });
    StudioApi.listCommunityThemes = async () => snapshot;
    StudioApi.setCommunityThemeReaction = async (...args) => {
      calls.push(args);
      if (calls.length === 1) return first.promise;
      if (calls.length === 2) throw new Error('offline');
      return counts(10, 16);
    };
    const { fetchCommunityCatalog, toggleThemeMark } = store.getState();
    await fetchCommunityCatalog(true);
    expect(calls).toHaveLength(0);
    toggleThemeMark(uid, 'liked');
    toggleThemeMark(uid, 'liked');
    expect(calls).toEqual([[uid, 'like', true]]);
    first.resolve(counts(11, 15));
    await new Promise((resolve) => setImmediate(resolve));
    expect(calls[1]).toEqual([uid, 'like', false]);
    expect(saved[uid].sync.liked).toBe('pending');
    expect(saved[uid].liked).toBeUndefined();
    await fetchCommunityCatalog(true);
    expect(calls[2]).toEqual([uid, 'like', false]);
    expect(saved[uid].sync.liked).toBeUndefined();
    expect(saved[uid].saved).toBe(true);
    await fetchCommunityCatalog(true);
    expect(calls).toHaveLength(3);
    expect(store.getState().communityCatalog.themes[0].reactions).toEqual(counts(10, 16));
    expect(store.getState().communityCatalog.contributors[0]).toMatchObject({
      id: 'alice',
      likes: 10,
      favorites: 4,
      score: 143,
    });
  } finally {
    StudioApi.listCommunityThemes = listCommunityThemes;
    StudioApi.setCommunityThemeReaction = setCommunityThemeReaction;
    store.setState({ themeMarks: {}, communityCatalog: null });
    if (original === undefined) delete globalThis.window;
    else globalThis.window = original;
  }
});

test('最新排序严格按首次上架时间降序，不被刷新版本号反超，无时间数据时退化为倒序', () => {
  const now = Date.parse('2026-12-25T12:00:00Z');
  const items = [
    { id: 'old-bumped', uid: 'alice/old', downloads: 999, published_at: '2026-12-01T00:00:00Z', updated_at: '2026-12-25T11:00:00Z' },
    { id: 'mid-a', uid: 'bob/mid-a', downloads: 20, published_at: '2026-12-20T10:00:00Z', updated_at: '2026-12-21T00:00:00Z' },
    { id: 'mid-b', uid: 'carol/mid-b', downloads: 5, published_at: '2026-12-20T10:00:00Z', updated_at: '2026-12-24T00:00:00Z' },
    { id: 'fresh', uid: 'dave/fresh', downloads: 0, published_at: '2026-12-25T08:00:00Z', updated_at: '2026-12-25T08:00:00Z' },
  ];
  const newest = filterThemes(items, { ...DEFAULT_THEME_FILTERS, sort: 'newest' }, 'zh-CN', new Map(), undefined, now);
  expect(newest.map((t) => t.id)).toEqual(['fresh', 'mid-b', 'mid-a', 'old-bumped']);

  const legacy = [{ id: 'first', uid: 'a/1' }, { id: 'second', uid: 'a/2' }];
  const legacyNewest = filterThemes(legacy, { ...DEFAULT_THEME_FILTERS, sort: 'newest' }, 'zh-CN', new Map(), undefined, now);
  expect(legacyNewest.map((t) => t.id)).toEqual(['second', 'first']);
});

test('默认热门保留榜首并在第 2~3 位保送最多两款 7 天内新作，社区优先且筛选作者/搜索时不保送', () => {
  const now = Date.parse('2026-12-25T12:00:00Z');
  const items = [
    {
      id: 'flagship', uid: 'yuzhiqiang1993/flagship', author_key: 'yuzhiqiang1993', is_official: true,
      downloads: 400, recent_downloads: 50, reactions: { likes: 30, favorites: 15 },
      published_at: '2026-10-01T00:00:00Z',
    },
    {
      id: 'veteran', uid: 'alice/veteran', author_key: 'alice',
      downloads: 200, recent_downloads: 12, reactions: { likes: 10, favorites: 5 },
      published_at: '2026-11-01T00:00:00Z',
    },
    {
      id: 'official-new', uid: 'yuzhiqiang1993/official-new', author_key: 'yuzhiqiang1993', is_official: true,
      downloads: 3, published_at: '2026-12-25T09:00:00Z',
    },
    {
      id: 'community-new-1', uid: 'bob/new-1', author_key: 'bob',
      downloads: 0, published_at: '2026-12-24T12:00:00Z',
    },
    {
      id: 'community-new-2', uid: 'carol/new-2', author_key: 'carol',
      downloads: 1, published_at: '2026-12-22T12:00:00Z',
    },
    {
      id: 'expired-new', uid: 'dave/expired', author_key: 'dave',
      downloads: 0, published_at: '2026-12-17T00:00:00Z',
    },
  ];

  expect(isNewCommunityTheme(items[3], now)).toBe(true);
  expect(isNewCommunityTheme(items[5], now)).toBe(false);

  const popular = filterThemes(items, { ...DEFAULT_THEME_FILTERS, sort: 'popular' }, 'zh-CN', new Map(), undefined, now);
  expect(popular.slice(0, 4).map((t) => t.id)).toEqual(['flagship', 'community-new-1', 'community-new-2', 'veteran']);
  expect(new Set(popular.map((t) => t.id)).size).toBe(items.length);

  // 搜索时不触发首屏保送，按真实热度排
  const searched = filterThemes(
    items.map((t) => ({ ...t, tags: ['shared'] })),
    { ...DEFAULT_THEME_FILTERS, query: 'shared', sort: 'popular' },
    'zh-CN',
    new Map(),
    undefined,
    now,
  );
  expect(searched.slice(0, 2).map((t) => t.id)).toEqual(['flagship', 'veteran']);
});

test('综合热度计入近期安装、互动宠物与社区加权，且支持互动宠物筛选', () => {
  const now = Date.parse('2026-12-25T12:00:00Z');
  const officialFlat = {
    id: 'official', uid: 'yuzhiqiang1993/a', author_key: 'yuzhiqiang1993', is_official: true,
    downloads: 20, recent_downloads: 0, has_composer_pet: false, published_at: '2026-12-01T00:00:00Z',
  };
  const communityPet = {
    id: 'pet', uid: 'alice/pet', author_key: 'alice', is_official: false,
    downloads: 10, recent_downloads: 6, has_composer_pet: true, reactions: { likes: 2, favorites: 1 },
    published_at: '2026-12-01T00:00:00Z',
  };
  expect(computeThemeHotScore(communityPet, now)).toBeGreaterThan(computeThemeHotScore(officialFlat, now));

  const petOnly = filterThemes([officialFlat, communityPet], { ...DEFAULT_THEME_FILTERS, petOnly: true, sort: 'popular' }, 'zh-CN', new Map(), undefined, now);
  expect(petOnly.map((t) => t.id)).toEqual(['pet']);

  expect(formatThemeUpdatedDate({ updated_at: '2026-12-21T08:48:19.000Z', published_at: '2026-12-20T00:00:00.000Z' })).toBe('2026-12-21');
  expect(formatThemeUpdatedDate({ published_at: '2026-12-20T08:48:58.000Z' })).toBe('2026-12-20');
  expect(formatThemeUpdatedDate({})).toBe('');
});

test('主题按字段回退，繁体名称和简体简介可以来自不同语言包', () => {
  const item = { i18n: {
    'zh-TW': { displayName: '雲' }, 'zh-CN': { description: '白云' },
    en: { displayName: 'Cloud', description: 'White cloud' }, ja: { displayName: '雲の空' },
    id: { displayName: 'Awan' }, vi: { description: 'Mây trắng' },
  } };
  expect(resolveLocalizedThemeText(item, 'zh_Hant_HK')).toEqual({ displayName: '雲', description: '白云' });
  expect(resolveLocalizedThemeText(item, 'id-ID')).toEqual({ displayName: 'Awan', description: 'White cloud' });
  expect(resolveLocalizedThemeText(item, 'vi_VN.UTF-8')).toEqual({ displayName: 'Cloud', description: 'Mây trắng' });
  expect(resolveLocalizedThemeText(item, 'ja-JP')).toEqual({ displayName: '雲の空', description: 'White cloud' });
});

test('社区主题快照按语种隔离、忽略错误态与空列表，并支持过期淘汰', () => {
  const original = globalThis.window;
  const mem = new Map();
  globalThis.window = {
    localStorage: {
      getItem: (k) => mem.get(k) ?? null,
      setItem: (k, v) => mem.set(k, v),
    },
  };
  try {
    const now = Date.parse('2026-12-22T12:00:00Z');
    const sample = {
      repository: 'https://github.com/yuzhiqiang1993/antigravity-themes',
      submit_url: '',
      contributors: [],
      themes: [{ id: 'octo', uid: 'yuzhiqiang1993/antigravity-studio', display_name: '小章爱划水', variants: [] }],
    };
    writeCommunitySnapshot('zh-CN', { ...sample, error: 'timeout' }, now);
    expect(readCommunitySnapshot('zh-CN', now)).toBeNull();

    writeCommunitySnapshot('zh-CN', sample, now);
    const hit = readCommunitySnapshot('zh-CN', now + 60_000);
    expect(hit?.catalog.from_cache).toBe(true);
    expect(hit?.catalog.themes).toHaveLength(1);
    expect(readCommunitySnapshot('en-US', now + 60_000)).toBeNull();
    expect(readCommunitySnapshot('zh-CN', now + 8 * 24 * 60 * 60 * 1000)).toBeNull();
    writeCommunitySnapshot('ja-JP', sample, now);
    expect(readCommunitySnapshot('ja', now)?.catalog.from_cache).toBe(true);
    expect(readCommunitySnapshot('ko', now)).toBeNull();
  } finally {
    if (original === undefined) delete globalThis.window;
    else globalThis.window = original;
  }
});

test('打开主题预览立即进入加载态，中途返回或打开新主题会使旧令牌失效', async () => {
  const { useThemeWorkbenchStore: store } = await import('../src/stores/useThemeWorkbenchStore');
  try {
    const tokenA = store.getState().beginOpening({
      title: '码农进化论',
      subtitle: 'yuzhiqiang1993/dev-evolution',
      background: '#f5f2eb',
      primary: '#2563eb',
      surface: '#ffffff',
    });
    expect(store.getState().isOpen).toBe(true);
    expect(store.getState().draft).toBeNull();
    expect(store.getState().openingPreview?.title).toBe('码农进化论');
    expect(store.getState().isOpeningCurrent(tokenA)).toBe(true);

    // 用户中途点返回，旧加载请求令牌立刻失效
    store.getState().closeWorkbench();
    expect(store.getState().isOpen).toBe(false);
    expect(store.getState().openingPreview).toBeNull();
    expect(store.getState().isOpeningCurrent(tokenA)).toBe(false);

    // 连续打开新主题，进入真实包后清空 loading 态
    const tokenB = store.getState().beginOpening({
      title: '幽林三花',
      background: '#111827',
      primary: '#10b981',
      surface: '#1f2937',
    });
    expect(store.getState().isOpeningCurrent(tokenB)).toBe(true);
    store.getState().openWithPack({
      source: 'community',
      pack_id: 'forest-calico',
      read_only: true,
      manifest: { name: 'forest-calico', display_name: '幽林三花' },
      variants: [{ file_name: 'dark.json', id: 'dark', label: '幽林三花', mode: 'dark', seeds: {}, syntax: {}, wallpapers: {} }],
      wallpaper_urls: {},
    });
    expect(store.getState().openingPreview).toBeNull();
    expect(store.getState().draft?.packId).toBe('forest-calico');
    expect(store.getState().isOpeningCurrent(tokenB)).toBe(false);
  } finally {
    store.getState().closeWorkbench();
  }
});

test('互动变化后前端即时重算创作者榜，与后端积分公式和官方席位规则保持一致', () => {
  const prev = [
    { id: 'yuzhiqiang1993', name: 'yuzhiqiang1993', url: 'https://github.com/yuzhiqiang1993', is_official: true, theme_count: 1, downloads: 19, likes: 4, favorites: 1, score: 193, rank: 1, community_rank: 0 },
    { id: 'msynannan', name: 'msynannan', avatar_url: 'https://example.com/a.png', theme_count: 1, downloads: 12, likes: 6, favorites: 0, score: 190, rank: 2, community_rank: 1 },
  ];
  const themes = [
    {
      id: 'octo', uid: 'yuzhiqiang1993/antigravity-studio', author_key: 'yuzhiqiang1993', author_name: 'yuzhiqiang1993',
      is_official: true, has_light: true, has_dark: true, has_composer_pet: true,
      downloads: 19, reactions: { likes: 4, favorites: 1, revision: 5 },
    },
    {
      id: 'cat', uid: 'msynannan/forest-calico', author_key: 'msynannan', author_name: 'msynannan',
      has_light: true, has_dark: true, has_composer_pet: true,
      downloads: 12, reactions: { likes: 8, favorites: 1, revision: 9 },
    },
  ];
  const res = recomputeCommunityContributors(themes, prev);
  // msynannan: 100 + 25 + 35 + 12 + 8*3 + 1*2 = 198 > official 193
  expect(res.contributors[0]).toMatchObject({
    id: 'msynannan',
    avatar_url: 'https://example.com/a.png',
    likes: 8,
    favorites: 1,
    score: 198,
    rank: 1,
    community_rank: 1,
  });
  expect(res.contributors[1]).toMatchObject({
    id: 'yuzhiqiang1993',
    is_official: true,
    score: 193,
    rank: 2,
    community_rank: 0,
  });
  expect(res.themes[0].author_rank ?? 0).toBe(0);
  expect(res.themes[1].author_rank).toBe(1);
});

test('创作者榜分组逻辑稳定分离前 3 名、其余社区创作者与项目维护者', () => {
  const input = [
    { id: 'yuzhiqiang1993', name: 'yuzhiqiang1993', is_official: true, rank: 1, community_rank: 0, theme_count: 13, score: 1820, themes: [] },
    { id: 'kkenny0', name: 'kkenny0', rank: 5, community_rank: 4, theme_count: 1, score: 127, themes: [] },
    { id: 'msynannan', name: 'msynannan', rank: 2, community_rank: 1, theme_count: 2, score: 350, themes: [] },
    { id: 'dellanio', name: 'dellanio', rank: 4, community_rank: 3, theme_count: 1, score: 129, themes: [] },
    { id: 'lyh4123', name: 'lyh4123', rank: 3, community_rank: 2, theme_count: 1, score: 168, themes: [] },
  ];
  const grouped = partitionCreatorLeaderboard(input);
  expect(grouped.topCommunity.map((c) => c.id)).toEqual(['msynannan', 'lyh4123', 'dellanio']);
  expect(grouped.restCommunity.map((c) => c.id)).toEqual(['kkenny0']);
  expect(grouped.maintainers.map((c) => c.id)).toEqual(['yuzhiqiang1993']);
  expect(grouped.totalCount).toBe(5);
});
