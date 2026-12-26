import assert from 'node:assert/strict';
import { test } from 'bun:test';
import { StudioApi } from '../src/ipc/bindings.ts';
import { useAnnouncementStore } from '../src/stores/useAnnouncementStore.ts';
import { useThemeStore } from '../src/stores/useThemeStore.ts';
import {
  countUnreadAnnouncements,
  findPendingImportantAnnouncements,
  splitHashtagSegments,
} from '../src/domain/announcements/announcementLogic.ts';

test('切换语言不会复用旧请求或改变已读标识，慢响应也不会覆盖当前语言', async () => {
  const old = Promise.withResolvers();
  const latest = Promise.withResolvers();
  const announcements = useAnnouncementStore.getState();
  const theme = useThemeStore.getState();
  const getFeed = StudioApi.getStudioAnnouncementFeed;
  const item = { id: 'launch', updated_at: 100, level: 'important' };
  try {
    useThemeStore.setState({ language: 'es' });
    announcements.markItemRead(item);
    StudioApi.getStudioAnnouncementFeed = () => old.promise;
    const first = announcements.loadFeed();
    useThemeStore.setState({ language: 'ru' });
    StudioApi.getStudioAnnouncementFeed = () => latest.promise;
    const second = announcements.loadFeed();
    latest.resolve({ items: [{ ...item, title: 'Обновление' }] });
    await second;
    old.resolve({ items: [{ ...item, title: 'Actualización' }] });
    await first;
    const { items, readTokens, loading } = useAnnouncementStore.getState();
    assert.equal(loading, false);
    assert.equal(items[0].title, 'Обновление');
    assert.equal(countUnreadAnnouncements(items, new Set(readTokens)), 0);
    assert.deepEqual(findPendingImportantAnnouncements(items, new Set(readTokens), new Set()), []);
    assert.equal(countUnreadAnnouncements([{ ...item, updated_at: 101 }], new Set(readTokens)), 1);
  } finally {
    StudioApi.getStudioAnnouncementFeed = getFeed;
    useThemeStore.setState(theme, true);
    useAnnouncementStore.setState(announcements, true);
  }
});

test('公告标签支持不同文字及组合重音，标点保留在标签外', () => {
  const tags = ['#更新', '#テスト', '#알림', '#TiếngViệt'.normalize('NFD'), '#español', '#Новости_2'];
  const body = tags.join('，') + '!';
  const parts = splitHashtagSegments(body);
  assert.deepEqual(parts.filter(part => part.isTag).map(part => part.text), tags);
  assert.equal(parts.map(part => part.text).join(''), body);
});
