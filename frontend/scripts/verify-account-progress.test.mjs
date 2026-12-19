import assert from 'node:assert/strict';
import { afterEach, test } from 'bun:test';
import { act } from 'react';
import { createHookRenderer } from './react-hook-harness.mjs';
import { StudioApi } from '../src/ipc/bindings.ts';
import { StudioEvents } from '../src/ipc/events.ts';
import { useSingleAccountWakeSession } from '../src/screens/Accounts/dialogs/useSingleAccountWakeSession.ts';
import { useBatchAccountWakeSession } from '../src/screens/Accounts/dialogs/useBatchAccountWakeSession.ts';
import { useClaudeScreeningSession } from '../src/screens/Accounts/dialogs/claudeScreening/useClaudeScreeningSession.ts';
import { useAccountsRuntimeSync } from '../src/screens/Accounts/hooks/useAccountsRuntimeSync.ts';
import { useNotificationStore } from '../src/stores/useNotificationStore.ts';
import { useAccountStore } from '../src/stores/useAccountStore.ts';
import { useOverviewStore } from '../src/stores/useOverviewStore.ts';

const renderHook = createHookRenderer();
const originalApi = { ...StudioApi };
const originalEvents = { ...StudioEvents };
const accountState = useAccountStore.getState();
const overviewState = useOverviewStore.getState();

afterEach(() => {
  Object.assign(StudioApi, originalApi);
  Object.assign(StudioEvents, originalEvents);
  useAccountStore.setState(accountState, true);
  useOverviewStore.setState(overviewState, true);
  useNotificationStore.getState().reset();
});

test('同号重新唤醒后丢弃旧任务的返回结果和批量进度', async () => {
  const first = Promise.withResolvers(), next = Promise.withResolvers();
  const account = { id: 'a' };
  const options = { enabled: true, accountId: account.id, targetAccount: account, t: (key) => key };
  const config = { wakeGemini: true, wakeClaude: false, wakePrompt: 'demo' };
  let session, onProgress;
  function Harness() {
    session = useSingleAccountWakeSession(options);
    return null;
  }
  StudioEvents.onAccountWakeProgress = (cb) => { onProgress = cb; return () => {}; };
  StudioApi.stopQuickWakeAccount = async () => {};
  await renderHook(Harness);
  StudioApi.quickWakeAccount = () => first.promise;
  await act(async () => { void session.startSingleWake(['GEMINI'], config); });
  await act(async () => session.stopSingleWake());
  StudioApi.quickWakeAccount = () => next.promise;
  await act(async () => { void session.startSingleWake(['GEMINI'], config); });
  const current = session.progress;
  await act(async () => {
    onProgress({ is_running: true, states: { a: { status: 'RUNNING' } } });
    first.reject(new Error('late'));
  });
  assert.equal(session.progress, current);
  await act(async () => next.resolve(null));
  assert.equal(session.progress.isRunning, false);
  assert.equal(session.progress.failedCount, 1);
});

test('同窗重开弹窗能够接回运行中的单号唤醒，重置之后忽略旧任务结果', async () => {
  const pending = Promise.withResolvers();
  const targetAccount = { id: 'wake-reopen' };
  let session;
  let resumed = 0;
  StudioEvents.onAccountWakeProgress = () => () => {};
  StudioApi.quickWakeAccount = () => pending.promise;
  function WakeDialog() {
    session = useSingleAccountWakeSession({
      enabled: true, accountId: targetAccount.id, targetAccount, defaultPrompt: 'default',
      t: (key) => key, onEnterResults: () => { resumed++; },
    });
    return null;
  }
  await renderHook(WakeDialog);
  await act(async () => {
    void session.startSingleWake(['GEMINI'], { wakeGemini: true, wakeClaude: false, wakePrompt: 'custom' });
  });
  const running = session.progress;
  await renderHook(() => null);
  await renderHook(WakeDialog);
  assert.equal(resumed, 1);
  assert.equal(session.progress, running);
  assert.equal(session.existingSession.wakePrompt, 'custom');
  await renderHook(() => null);
  useAccountStore.getState().resetRuntime();
  await renderHook(WakeDialog);
  assert.equal(session.progress.isRunning, false);
  await act(async () => pending.reject(new Error('late response')));
  assert.equal(session.progress.states[targetAccount.id].status, 'PENDING');
  assert.equal(resumed, 1);
});

test('唤醒筛选不得把空集合发成全选，连续勾选按操作顺序保存', async () => {
  const accounts = [{ id: 'active' }, { id: 'other' }];
  const progress = { states: {}, is_running: false };
  const quotas = { active: { groups: [{ family: 'gemini', buckets: [
    { id: 'gemini', window: '5h', resetTimeEpochSeconds: Date.now() / 1000 + 300 },
  ] }] } };
  const writes = [];
  let session;
  function Harness() {
    session = useBatchAccountWakeSession({ enabled: true, accounts, quotas, onResetCustomConcurrency() {} });
    return null;
  }
  StudioApi.getAccountWakeProgress = StudioApi.prepareAccountWake = async () => progress;
  StudioApi.setAccountWakeSelection = async (ids, selected) => {
    if (!selected) await Promise.resolve();
    writes.push([ids, selected]);
    return progress;
  };
  StudioEvents.onAccountWakeProgress = () => () => {};
  await renderHook(Harness);
  await act(async () => {
    session.setSelection([], false);
    session.selectOnlyInactive([accounts[0]], { wakeGemini: true, wakeClaude: false });
    session.setSelection(['active'], true);
  });
  assert.deepEqual(writes, [[['active'], false], [['active'], true]]);
  assert.deepEqual([...session.selectedIds], ['active']);
});

test('账号页晚到的快照不能覆盖实时筛查、唤醒和接力分配', async () => {
  const screening = Promise.withResolvers(), wake = Promise.withResolvers(), serving = Promise.withResolvers();
  let onScreening, onWake, onServing, runtime;
  const options = { accounts: [], hosts: [], suppressedHostSyncEmails: [] };
  function Harness() {
    runtime = useAccountsRuntimeSync(options);
    return null;
  }
  StudioEvents.onClaudeScreeningProgress = (cb) => { onScreening = cb; return () => {}; };
  StudioEvents.onAccountWakeProgress = (cb) => { onWake = cb; return () => {}; };
  StudioEvents.onAccountPoolServingChanged = (cb) => { onServing = cb; return () => {}; };
  StudioApi.getClaudeScreeningProgress = () => screening.promise;
  StudioApi.getAccountWakeProgress = () => wake.promise;
  StudioApi.getActiveRelayAssignments = () => serving.promise;
  StudioApi.syncHostAccounts = async () => [];
  useAccountStore.setState({ fetchQuotaRefreshStates: async () => {} });
  useOverviewStore.setState({ fetchOverviewData: async () => {}, fetchHostActiveEmails: async () => ({}) });
  await renderHook(Harness);
  StudioApi.getActiveRelayAssignments = async () => [{ serving_account_id: 'new' }];
  await act(async () => {
    onScreening({ finished_count: 3 });
    onWake({ finished_count: 2 });
    onServing(true);
  });
  await act(async () => {
    screening.resolve({ finished_count: 1 });
    wake.resolve({ finished_count: 0 });
    serving.resolve([{ serving_account_id: 'old' }]);
  });
  assert.deepEqual([
    runtime.claudeScreeningProgress.finished_count,
    runtime.accountWakeProgress.finished_count,
    runtime.activeRelayAssignments[0].serving_account_id,
  ], [3, 2, 'new']);
});

test('筛查和唤醒弹窗初始化时优先保留实时进度，不重置已开始的选择', async () => {
  const stale = Promise.withResolvers();
  const live = { is_running: true, total_count: 5, finished_count: 3, states: {} };
  let screening, wake, onScreening, onWake, prepared = 0, entered = 0;
  const options = { enabled: true, accounts: [], onEnterResults: () => { entered++; } };
  function Harness() {
    screening = useClaudeScreeningSession('target');
    wake = useBatchAccountWakeSession(options);
    return null;
  }
  StudioEvents.onClaudeScreeningProgress = (cb) => { onScreening = cb; return () => {}; };
  StudioEvents.onAccountWakeProgress = (cb) => { onWake = cb; return () => {}; };
  StudioApi.getAvailableClaudeModels = async () => [{ id: 'fixture' }];
  StudioApi.getClaudeScreeningProgress = StudioApi.getAccountWakeProgress = () => stale.promise;
  StudioApi.prepareClaudeScreening = StudioApi.prepareAccountWake = async () => {
    prepared++;
    return { is_running: false, total_count: 0, states: {} };
  };
  await renderHook(Harness);
  await act(async () => {
    onScreening(live);
    onWake(live);
    stale.resolve({ is_running: false, total_count: 0, states: {} });
  });
  assert.deepEqual([prepared, entered], [0, 1]);
  assert.equal(screening.progress, live);
  assert.equal(wake.progress.finishedCount, 3);
});
