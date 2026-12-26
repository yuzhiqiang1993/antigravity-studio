import assert from 'node:assert/strict';
import { afterEach, test } from 'bun:test';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { currentMessage } from '../src/i18n/index.ts';
import { StudioApi } from '../src/ipc/bindings.ts';
import { StudioService } from '../src/mygo.ts';
import { useThemeStore } from '../src/stores/useThemeStore.ts';
import { useSessionStore } from '../src/stores/useSessionStore.ts';
import { useNotificationStore } from '../src/stores/useNotificationStore.ts';
import { useInFlightSessionStore } from '../src/stores/useInFlightSessionStore.ts';
import { SessionMasterList } from '../src/screens/Sessions/components/SessionMasterList.tsx';
import { mapSessionItems, reconcileSessionSummaries } from '../src/domain/session/sessionMapping.ts';
import { applyFilterAndSort, cleanDisplayTitle, computeSourceCounts } from '../src/domain/session/filterAndSorter.ts';
import { DEFAULT_SESSION_FILTER } from '../src/domain/session/types.ts';

const originalService = { ...StudioService };
afterEach(() => Object.assign(StudioService, originalService));

test('status RPC uses generated method, validates results and preserves errors', async () => {
  const result = { items: [], source_detection_incomplete: true };
  let payload;
  StudioService.getSessionsWithStatus = async (filter) => { payload = filter; return result; };
  assert.equal(await StudioApi.getSessionsWithStatus({ query: 'test', source_type: 'ide' }), result);
  assert.deepEqual(payload, { query: 'test', source_type: 'ide', selected_workspace: undefined, group_by_path: false, sort_order: 'recent' });
  for (const value of [null, { items: [], source_detection_incomplete: 'false' }]) {
    StudioService.getSessionsWithStatus = async () => value;
    await assert.rejects(StudioApi.getSessionsWithStatus(), { message: currentMessage('ipcInvalidResponse', { method: 'StudioService.GetSessionsWithStatus' }) });
  }
  const failure = new Error('RPC unavailable');
  StudioService.getSessionsWithStatus = async () => { throw failure; };
  await assert.rejects(StudioApi.getSessionsWithStatus(), (error) => error === failure);
  StudioService.getSessions = async () => [{ id: 'legacy' }];
  assert.deepEqual(await StudioApi.getSessions(), [{ id: 'legacy' }]);
  StudioService.getSessions = async () => { throw failure; };
  await assert.rejects(StudioApi.getSessions(), (error) => error === failure);
});

function renderList(incomplete, language = 'zh-CN', sessions = [], sessionsError = null, options = {}) {
  const {
    filteredSessions = sessions,
    isRefreshing = false,
    query = '',
    groups,
    isSelectionMode = false,
    selectedSessionIds = new Set(),
  } = options;
  const theme = useThemeStore.getInitialState();
  const previousLanguage = theme.language;
  theme.language = language;
  const state = {
    sessions, filteredSessions, groups: groups ?? [], activeSourceTab: null,
    currentFilter: { ...DEFAULT_SESSION_FILTER, query, groupByPath: Boolean(groups) }, selectedSessionIds, collapsedGroupKeys: new Set(),
    ideCount: 0, appCount: 0, cliCount: 0, vscodeCount: 0,
    intellijCount: 0, androidStudioCount: 0, xcodeCount: 0, jetbrainsCount: 0, zedCount: 0,
    availableWorkspaces: [], isSelectionMode, autoRefreshIntervalSeconds: 60,
  };
  try {
    return renderToStaticMarkup(React.createElement(SessionMasterList, {
      state, sourceDetectionIncomplete: incomplete, sessionsError, isRefreshing,
      onFilterChange() {}, onSourceTabChange() {}, onRefresh() {}, onToggleBatchMode() {},
      onToggleAllGroups() {}, onToggleGroupExpanded() {}, onToggleSelectGroup() {},
      onToggleSelectSession() {}, onSelectAllVisible() {}, onClearSelection() {},
      onRename() {}, onMove() {}, onHandoff() {}, onBatchMove() {}, onReveal() {}, onDelete() {},
      onBatchDelete() {}, onOpenCleanupRuleDialog() {},
    }));
  } finally {
    theme.language = previousLanguage;
  }
}

test('长列表首屏只挂载一批会话，展开的分组共用这批名额，搜索仍能找到末尾会话', () => {
  const sessions = mapSessionItems(Array.from({ length: 500 }, (_, i) => ({
    id: `sample-${i}`, title: `记录 ${i}`, source_type: 'ide',
  })));
  const groups = Array.from({ length: 10 }, (_, i) => ({
    groupKey: `g${i}`, label: `工程 ${i}`, fullPath: '', isExpanded: true,
    items: sessions.slice(i * 50, i * 50 + 50), totalSizeBytes: 0,
  }));
  const rendered = (html) => (html.match(/aria-label="复制会话 ID"/g) ?? []).length;
  const flat = renderList(false, 'zh-CN', sessions);
  const grouped = renderList(false, 'zh-CN', sessions, null, { groups });
  assert.ok(rendered(flat) > 0 && rendered(flat) < 32);
  assert.equal(rendered(grouped), rendered(flat));
  assert.doesNotMatch(flat, /记录 499/);
  const query = 'sample-499';
  const filteredSessions = applyFilterAndSort(sessions, null, { ...DEFAULT_SESSION_FILTER, query });
  assert.match(renderList(false, 'zh-CN', sessions, null, { filteredSessions, query }), /记录 499/);
});

test('handoff follows the only host or the physical source of a multi-host session', () => {
  for (const [source, hosts, target] of [
    ['cli', ['cli'], 'shared_app'],
    ['cli', undefined, 'shared_app'],
    ['cli', ['ide', 'cli'], 'shared_app'],
    ['ide', ['ide', 'cli'], 'cli'],
    ['standalone_app', ['standalone_app'], 'cli'],
  ]) {
    const sessions = mapSessionItems([{ id: 'handoff', source_type: source, source_hosts: hosts }]);
    const label = target === 'shared_app' ? '接力到 App / IDE / VS Code' : '接力到 CLI';
    assert.ok(renderList(false, 'zh-CN', sessions).includes(label), label);
    assert.equal(sessions[0].handoffTarget, target);
  }
});

test('empty incomplete catalog displays a warning instead of asserting there is no history', () => {
  const zh = renderList(true);
  assert.match(zh, /宿主引用检测不完整/);
  assert.match(zh, /暂无法确认是否有会话/);
  assert.doesNotMatch(zh, /暂无会话历史/);
  const en = renderList(true, 'en-US');
  assert.match(en, /Host reference detection is incomplete/);
  assert.match(en, /session history cannot be confirmed/);
  assert.doesNotMatch(renderList(false), /宿主引用检测不完整/);
});

test('failed empty catalog is not presented as confirmed empty', () => {
  const html = renderList(false, 'zh-CN', [], 'RPC unavailable');
  assert.match(html, /会话列表读取失败/);
  assert.match(html, /RPC unavailable/);
  assert.doesNotMatch(html, /暂无会话历史/);
});

test('cached sessions show a persistent failure warning until a successful refresh', async () => {
  const previousState = useSessionStore.getState();
  const previousNotificationState = useNotificationStore.getState();
  const originalConsoleError = console.error;
  const cachedItems = [{ id: 'cached-session', title: 'Cached session', source_type: 'ide' }];
  const freshItems = [{ id: 'fresh-session', title: 'Fresh session', source_type: 'ide' }];
  try {
    console.error = () => {};
    useSessionStore.setState({ sessions: [], sessionsError: null, sourceDetectionIncomplete: false, loading: false, lastFinishedAt: null });
    StudioService.getSessionsWithStatus = async () => ({ items: cachedItems, source_detection_incomplete: true });
    await useSessionStore.getState().fetchSessions();

    StudioService.getSessionsWithStatus = async () => { throw new Error('RPC unavailable'); };
    await useSessionStore.getState().fetchSessions();
    const failed = useSessionStore.getState();
    assert.equal(failed.sessions, cachedItems);
    assert.equal(failed.sessionsError, 'RPC unavailable');
    const summaries = mapSessionItems(failed.sessions);
    const zh = renderList(failed.sourceDetectionIncomplete, 'zh-CN', summaries, failed.sessionsError);
    assert.match(zh, /会话列表读取失败.*当前数据可能已过期/);
    assert.match(zh, /Cached session/);
    assert.match(zh, /宿主引用检测不完整/);
    const en = renderList(failed.sourceDetectionIncomplete, 'en-US', summaries, failed.sessionsError);
    assert.match(en, /Failed to load sessions.*current data may be out of date/);
    const filtered = renderList(false, 'zh-CN', summaries, failed.sessionsError, { filteredSessions: [], query: 'missing' });
    assert.match(filtered, /会话列表读取失败.*当前数据可能已过期/);
    assert.match(filtered, /未找到匹配的会话记录/);

    let finishRefresh;
    StudioService.getSessionsWithStatus = () => new Promise((resolve) => { finishRefresh = resolve; });
    const refresh = useSessionStore.getState().fetchSessions();
    await Promise.resolve();
    const refreshing = useSessionStore.getState();
    assert.equal(refreshing.loading, true);
    assert.match(renderList(false, 'zh-CN', summaries, refreshing.sessionsError, { isRefreshing: refreshing.loading }), /当前数据可能已过期/);
    finishRefresh({ items: freshItems, source_detection_incomplete: false });
    await refresh;
    const recovered = useSessionStore.getState();
    assert.equal(recovered.sessionsError, null);
    const html = renderList(false, 'zh-CN', mapSessionItems(recovered.sessions), recovered.sessionsError);
    assert.match(html, /Fresh session/);
    assert.doesNotMatch(html, /会话列表读取失败|当前数据可能已过期/);
  } finally {
    console.error = originalConsoleError;
    useSessionStore.setState(previousState);
    useNotificationStore.getState().reset();
    useNotificationStore.setState(previousNotificationState);
  }
});

test('useInFlightSessionStore updates when context_tokens, parent_session_id or session_title changes', () => {
  const prev = useInFlightSessionStore.getState();
  try {
    const base = {
      id: 'sess-1',
      request_id: 'req-1',
      session_id: 'sess-1',
      source_type: 'ide',
      model_id: 'claude-sonnet-4',
      flow_phase: 'STREAMING',
      tokens: 42,
      tokens_per_second: 12.5,
      context_tokens: 1024,
      session_title: 'Initial',
    };
    useInFlightSessionStore.getState().setActiveSessions([base]);
    const ref1 = useInFlightSessionStore.getState().activeSessions;
    useInFlightSessionStore.getState().setActiveSessions([{ ...base }]);
    assert.equal(useInFlightSessionStore.getState().activeSessions, ref1);

    useInFlightSessionStore.getState().setActiveSessions([{ ...base, context_tokens: 2048 }]);
    const ref2 = useInFlightSessionStore.getState().activeSessions;
    assert.notEqual(ref2, ref1);
    assert.equal(ref2[0].context_tokens, 2048);

    useInFlightSessionStore.getState().setActiveSessions([{ ...base, context_tokens: 2048, parent_session_id: 'parent-9', session_title: 'Renamed' }]);
    const ref3 = useInFlightSessionStore.getState().activeSessions;
    assert.notEqual(ref3, ref2);
    assert.equal(ref3[0].parent_session_id, 'parent-9');
    assert.equal(ref3[0].session_title, 'Renamed');
  } finally {
    useInFlightSessionStore.setState(prev);
  }
});

test('会话轮询只替换变更项，排序变化和子代理不会破坏主会话复用', () => {
  const items = [
    { id: 'a', updated_at_epoch_millis: 1, source_hosts: ['cli'] },
    { id: 'child', updated_at_epoch_millis: 2, is_subagent: true },
    { id: 'b', updated_at_epoch_millis: 3, source_hosts: ['vscode'] },
  ];
  const first = reconcileSessionSummaries([], mapSessionItems(items));
  const repeat = mapSessionItems(structuredClone(items));
  assert.equal(reconcileSessionSummaries(first, repeat), first);
  const moved = reconcileSessionSummaries(first, repeat.toReversed());
  assert.deepEqual(moved.map((s) => s.id), ['b', 'a']);
  assert.equal(moved[0], first[1]);
  const updated = reconcileSessionSummaries(first, mapSessionItems([
    ...items, { id: 'a', source_hosts: ['ide'], updated_at_epoch_millis: 1 },
  ]));
  assert.notEqual(updated[0], first[0]);
  assert.equal(updated[1], first[1]);
  assert.deepEqual(updated[0].sourceHosts, ['CLI', 'IDE']);
  assert.equal(reconcileSessionSummaries(first, []).length, 0);
});

test('session title cleaning, context/size sorting and faceted source counts work cohesively', () => {
  const ws = '/Users/fixture/workspaces/integration-sample';
  const cleaned = cleanDisplayTitle(
    `你是资深 Go/React 工程师，正在只读审查仓库 ${ws}/pkg/pool 的并发锁与探针边界`,
    'c0de0011',
    'zh-CN',
    ws,
  );
  assert.equal(cleaned, '只读审查仓库 integration-sample/pkg/pool 的并发锁与探针边界');
  assert.equal(cleanDisplayTitle('Ultra UI 优化改进', 'c0de0012', 'zh-CN', ws), 'Ultra UI 优化改进');

  const summaries = mapSessionItems([
    { id: 's1', title: 'Small', source_type: 'standalone_app', workspace_path: ws, size_bytes: 1024, context_tokens: 480000, updated_at: 100 },
    { id: 's2', title: 'Large', source_type: 'vscode', workspace_path: '/Users/fixture/workspaces/sample-lib', size_bytes: 60 * 1024 * 1024, context_tokens: 120000, updated_at: 200 },
    { id: 's3', title: 'Pinned', source_type: 'standalone_app', workspace_path: ws, size_bytes: 512, context_tokens: 1000, updated_at: 50, is_pinned: true },
  ]);

  assert.deepEqual(
    applyFilterAndSort(summaries, null, { ...DEFAULT_SESSION_FILTER, sortOrder: 'SIZE' }).map((s) => s.id),
    ['s3', 's2', 's1'],
  );
  assert.deepEqual(
    applyFilterAndSort(summaries, null, { ...DEFAULT_SESSION_FILTER, sortOrder: 'CONTEXT' }).map((s) => s.id),
    ['s3', 's1', 's2'],
  );

  const counts = computeSourceCounts(summaries);
  const theme = useThemeStore.getInitialState();
  const prevLang = theme.language;
  theme.language = 'zh-CN';
  try {
    const html = renderToStaticMarkup(React.createElement(SessionMasterList, {
      state: {
        sessions: summaries,
        filteredSessions: summaries.filter((s) => s.workspacePath === ws),
        groups: [],
        activeSourceTab: null,
        currentFilter: { ...DEFAULT_SESSION_FILTER, selectedWorkspace: ws },
        selectedSessionIds: new Set(),
        collapsedGroupKeys: new Set(),
        ...counts,
        availableWorkspaces: [ws, '/Users/fixture/workspaces/sample-lib'],
        isSelectionMode: false,
        autoRefreshIntervalSeconds: 60,
      },
      sourceDetectionIncomplete: false,
      sessionsError: null,
      workspaceSessionCounts: { [ws]: 2 },
      isRefreshing: false,
      onFilterChange() {}, onSourceTabChange() {}, onRefresh() {}, onToggleBatchMode() {},
      onToggleAllGroups() {}, onToggleGroupExpanded() {}, onToggleSelectGroup() {},
      onToggleSelectSession() {}, onSelectAllVisible() {}, onClearSelection() {},
      onRename() {}, onMove() {}, onBatchMove() {}, onReveal() {}, onDelete() {},
      onBatchDelete() {}, onOpenCleanupRuleDialog() {},
    }));
    assert.match(html, /快速筛选/);
    assert.match(html, /VS Code.*>0</);
  } finally {
    theme.language = prevLang;
  }
});

test('generateSessionTitles deduplicates concurrent identical requests and isolates returned arrays', async () => {
  let calls = 0;
  let resolveBatch;
  StudioService.generateSessionTitles = (_id, rejected) => {
    calls += 1;
    if (rejected.length > 0) {
      return Promise.resolve(['换一批标题']);
    }
    return new Promise((resolve) => {
      resolveBatch = resolve;
    });
  };

  const first = StudioApi.generateSessionTitles('session-1', []);
  const second = StudioApi.generateSessionTitles('session-1', ['  ']);
  await Promise.resolve();
  assert.equal(calls, 1);

  resolveBatch(['候选一', '候选二']);
  const [res1, res2] = await Promise.all([first, second]);
  assert.deepEqual(res1, ['候选一', '候选二']);
  assert.deepEqual(res2, ['候选一', '候选二']);
  res1.push('被篡改');
  assert.deepEqual(res2, ['候选一', '候选二']);

  // 完成后可正常发起换一批或重新生成请求
  const next = await StudioApi.generateSessionTitles('session-1', ['候选一']);
  assert.equal(calls, 2);
  assert.deepEqual(next, ['换一批标题']);
});

test('session delete progress guards concurrency, stays monotonic, and renders batch & single feedback', () => {
  const sessions = mapSessionItems([
    { id: 'del-1', title: '待删会话一', source_type: 'standalone_app' },
    { id: 'del-2', title: '待删会话二', source_type: 'standalone_app' },
  ]);
  const store = useSessionStore.getState();
  const initialSnapshot = useSessionStore.getInitialState();
  const syncSsrSnapshot = () => {
    initialSnapshot.deleteTask = useSessionStore.getState().deleteTask;
  };
  try {
    assert.equal(store.startDeleteTask({ targetIds: ['del-1', 'del-2'], batch: true }), true);
    assert.equal(store.startDeleteTask({ targetIds: ['del-1'], batch: false }), false);

    store.applyDeleteProgress({ phase: 'deleting_files', completed: 1, total: 2, batch: true });
    // 回退或滞后事件不应倒退阶段或计数
    store.applyDeleteProgress({ phase: 'preparing', completed: 0, total: 2, batch: true });
    store.applyDeleteProgress({ phase: 'deleting_files', completed: 0, total: 2, batch: true });
    assert.equal(useSessionStore.getState().deleteTask?.phase, 'deleting_files');
    assert.equal(useSessionStore.getState().deleteTask?.completed, 1);

    syncSsrSnapshot();
    const batchHtml = renderList(false, 'zh-CN', sessions, null, {
      isSelectionMode: true,
      selectedSessionIds: new Set(['del-1', 'del-2']),
    });
    assert.match(batchHtml, /正在清理本地文件…/);
    assert.match(batchHtml, /1 \/ 2/);
    assert.match(batchHtml, /38%/);
    assert.match(batchHtml, /删除中…/);

    store.setDeleteRefreshing();
    store.applyDeleteProgress({ phase: 'syncing_hosts', completed: 2, total: 2, batch: true });
    assert.equal(useSessionStore.getState().deleteTask?.phase, 'refreshing');

    store.finishDeleteTask();
    assert.equal(useSessionStore.getState().deleteTask, null);

    // 单条删除（非批量模式）显示轻量横幅与行级删除中状态
    assert.equal(store.startDeleteTask({ targetIds: ['del-1'], batch: false, targetTitle: '待删会话一' }), true);
    store.applyDeleteProgress({ phase: 'notifying_hosts', completed: 1, total: 1, batch: false });
    syncSsrSnapshot();
    const singleHtml = renderList(false, 'zh-CN', sessions);
    assert.match(singleHtml, /正在删除「待删会话一」· 正在通知运行中的客户端…/);
    assert.match(singleHtml, /92%/);
    assert.match(singleHtml, /删除中…/);
  } finally {
    useSessionStore.getState().finishDeleteTask();
    initialSnapshot.deleteTask = null;
  }
});

test('session storage summary shows total, filtered share, and batch selection size', () => {
  const mib = 1024 * 1024;
  const sessions = mapSessionItems([
    { id: 'sz-1', title: '大话会话', source_type: 'standalone_app', size_bytes: 120 * mib },
    { id: 'sz-2', title: '小会话', source_type: 'ide', size_bytes: 30 * mib },
  ]);

  const allHtml = renderList(false, 'zh-CN', sessions);
  assert.match(allHtml, /共 150\.0 MB/);

  const filteredHtml = renderList(false, 'zh-CN', sessions, null, {
    filteredSessions: [sessions[0]],
    isSelectionMode: true,
    selectedSessionIds: new Set(['sz-1']),
  });
  assert.match(filteredHtml, /当前 120\.0 MB/);
  assert.match(filteredHtml, /80%/);
  assert.match(filteredHtml, /已选择 1 项/);
  assert.match(filteredHtml, /120\.0 MB/);
});
