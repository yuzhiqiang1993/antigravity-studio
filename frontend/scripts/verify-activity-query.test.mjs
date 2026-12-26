import assert from 'node:assert/strict';
import { afterEach, test } from 'bun:test';
import { act } from 'react';
import { createHookRenderer } from './react-hook-harness.mjs';
import { StudioApi } from '../src/ipc/bindings';
import { StudioEvents } from '../src/ipc/events';
import { useActivityLogsQuery } from '../src/screens/Activity/hooks/useActivityLogsQuery';

const render = createHookRenderer();
const originalDocument = globalThis.document;
const originalQuery = StudioApi.queryLogsFiltered;
const originalSubscribe = StudioEvents.onActivityLogAppended;
const empty = { items: [], total: 0 };

afterEach(() => {
  globalThis.document = originalDocument;
  StudioApi.queryLogsFiltered = originalQuery;
  StudioEvents.onActivityLogAppended = originalSubscribe;
});

async function mountActivity() {
  const doc = globalThis.document = Object.assign(new EventTarget(), { visibilityState: 'visible' });
  const pages = [], timers = new Map();
  let data, append;
  StudioApi.queryLogsFiltered = async query => { pages.push(query.page); return empty; };
  StudioEvents.onActivityLogAppended = cb => { append = cb; return () => { append = null; }; };
  function Probe() {
    window.addEventListener = window.removeEventListener = () => {};
    window.setTimeout = (run, ms) => { timers.set(run, ms); return run; };
    window.clearTimeout = id => timers.delete(id);
    data = useActivityLogsQuery();
    return null;
  }
  await render(Probe);
  const visibility = state => act(async () => {
    doc.visibilityState = state;
    doc.dispatchEvent(new Event('visibilitychange'));
  });
  return { pages, timers, visibility, data: () => data, append: row => append(row) };
}

test('活动页恢复只刷新一次，固定区间仅补读隐藏时收到的日志', async () => {
  const { pages, timers, visibility, data, append } = await mountActivity();
  await visibility('hidden');
  assert.equal(timers.size, 0);
  append({ id: 'hidden' });
  await visibility('visible');
  assert.deepEqual(pages, [1, 1]);
  assert.deepEqual([...timers.values()], [60_000]);
  append({ id: 'queued' });
  assert.ok([...timers.values()].includes(400));
  await visibility('hidden');
  await visibility('visible');
  assert.equal(pages.length, 3);
  assert.ok(![...timers.values()].includes(400));
  await act(async () => data().changeTimeRange('custom', { end_date: '2026-01-01', follow_now: false }));
  await visibility('hidden');
  await visibility('visible');
  assert.equal(pages.length, 4);
  await visibility('hidden');
  append({ id: 'late' });
  await visibility('visible');
  assert.equal(pages.length, 5);
  await act(async () => data().resetAfterClear());
  assert.equal(pages.length, 6);
});

test('非首页搜索只请求新词的第一页，空白变化保持当前页', async () => {
  const { data, pages, timers } = await mountActivity();
  await act(async () => data().setCurrentPage(3));
  await act(async () => data().setSearchTerm('  '));
  assert.deepEqual(pages, [1, 3]);
  await act(async () => data().setSearchTerm(' hello '));
  const debounce = [...timers].find(([, delay]) => delay === 200)[0];
  await act(async () => debounce());
  assert.deepEqual(pages, [1, 3, 1]);
});

test('清空仅查询重置后的第一页，已在第一页时也重新查询', async () => {
  const { pages, data } = await mountActivity();
  await act(async () => data().setCurrentPage(3));
  await act(async () => data().resetAfterClear());
  await act(async () => data().resetAfterClear());
  assert.deepEqual(pages, [1, 3, 1, 1]);
});

test('活动页保留查询在途的日志增量和手动刷新，卸载清理定时器', async () => {
  const { data, append, timers } = await mountActivity();
  const first = Promise.withResolvers(), next = Promise.withResolvers();
  let reads = 0;
  StudioApi.queryLogsFiltered = () => (++reads === 1 ? first : next).promise;
  await act(() => data().changeTimeRange('all'));
  await act(async () => { append({ id: 'live', status_code: 200 }); await data().fetchLogs(); });
  assert.equal(reads, 1);
  await act(async () => first.resolve(empty));
  assert.equal(data().logs[0].id, 'live');
  assert.equal(reads, 2);
  await act(async () => next.resolve(empty));
  await act(async () => append({ id: 'last', status_code: 200 }));
  assert.ok([...timers.values()].includes(400));
  await render(() => null);
  assert.equal(timers.size, 0);
});
