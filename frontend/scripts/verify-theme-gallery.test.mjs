import { expect, test } from 'bun:test';
import { DEFAULT_THEME_FILTERS, filterThemes, themeMarkKey, themePage } from '../src/domain/theme/gallery';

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
  const snapshot = { themes: [{ uid, reactions: counts(10, 14) }] };
  const calls = [];
  const first = Promise.withResolvers();
  let saved;
  globalThis.window = { localStorage: { setItem: (_, value) => { saved = JSON.parse(value); } } };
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
  } finally {
    StudioApi.listCommunityThemes = listCommunityThemes;
    StudioApi.setCommunityThemeReaction = setCommunityThemeReaction;
    store.setState({ themeMarks: {}, communityCatalog: null });
    if (original === undefined) delete globalThis.window;
    else globalThis.window = original;
  }
});
