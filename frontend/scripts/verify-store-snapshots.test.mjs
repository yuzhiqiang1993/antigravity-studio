import assert from 'node:assert/strict';
import { afterEach, test } from 'bun:test';
import React, { act } from 'react';
import { createHookRenderer } from './react-hook-harness.mjs';
import { renderToStaticMarkup } from 'react-dom/server';
import { StudioApi } from '../src/ipc/bindings.ts';
import { StudioService, events } from '../src/mygo.ts';
import { StudioEvents } from '../src/ipc/events.ts';
import { useAccountDialogMutations } from '../src/screens/Accounts/hooks/useAccountDialogMutations.ts';
import { useNotificationStore } from '../src/stores/useNotificationStore.ts';
import { useTrayMenuRuntime } from '../src/tray/useTrayMenuRuntime.ts';
import { useUpstreamHealthStore } from '../src/stores/useUpstreamHealthStore.ts';
import { useConfigStore } from '../src/stores/useConfigStore.ts';
import { useUsageStore } from '../src/stores/useUsageStore.ts';
import { useModelStore } from '../src/stores/useModelStore.ts';
import { useAccountStore, isSameAccountRecord } from '../src/stores/useAccountStore.ts';
import { resolveAccountAnomaly, toUiModel } from '../src/domain/quota/types.ts';
import { useEgressRegionStore } from '../src/stores/useEgressRegionStore.ts';
import { networkRetryIntervalMs, useNetworkStatusStore } from '../src/stores/useNetworkStatusStore.ts';
import { SidebarNetworkBeacon } from '../src/components/network/SidebarNetworkBeacon.tsx';
import { NetworkMetricsCard, resolveOverallVisual } from '../src/components/network/NetworkStatusPopoverSections.tsx';
import { isDirectBypassedByProxy, resolveDiagnosisConclusion } from '../src/domain/network/diagnosisPresentation.ts';
import { ZH_DICT, EN_DICT, currentMessage } from '../src/i18n/index.ts';
import { useOverviewStore } from '../src/stores/useOverviewStore.ts';
import { useInFlightSessionStore } from '../src/stores/useInFlightSessionStore.ts';
import { useHostCdpStore, bindHostCdpEvents } from '../src/stores/useHostCdpStore.ts';
import { useEditorDraft, useEditorDiscovery } from '../src/screens/Models/dialogs/useProviderEditorDraft.ts';
import { useProviderSave } from '../src/screens/Models/dialogs/useProviderEditorActions.ts';
import { useProviderCrudActions } from '../src/screens/Models/hooks/useProviderCrudActions.ts';
import { useOfficialCatalogSource } from '../src/screens/Models/hooks/useOfficialCatalogSource.ts';
import { useGatewayPort } from '../src/screens/Settings/hooks/useGatewayPort.ts';
import { useOutboundProxySettings } from '../src/screens/Settings/hooks/useOutboundProxySettings.ts';
import { OutboundProxyStatusBar } from '../src/screens/Settings/components/OutboundProxyStatusBar.tsx';

const renderHook = createHookRenderer();
const originalApi = { ...StudioApi };
const originalService = { ...StudioService };
const stores = [useConfigStore, useUsageStore, useModelStore, useAccountStore, useOverviewStore, useInFlightSessionStore, useHostCdpStore, useEgressRegionStore, useNetworkStatusStore, useUpstreamHealthStore];
const initialStates = stores.map((store) => store.getState());
afterEach(() => {
  Object.assign(StudioApi, originalApi);
  Object.assign(StudioService, originalService);
  useAccountStore.getState().resetRuntime();
  stores.forEach((store, index) => store.setState(initialStates[index], true));
});

const deferred = () => {
  let resolve, reject;
  const promise = new Promise((yes, no) => { resolve = yes; reject = no; });
  return { promise, resolve, reject };
};
const hosts = [{ type: 'app', is_installed: true, integration_state: 'DIRECT' }];
const session = (account_id) => ({
  request_id: 'request', session_id: 'session', account_id, account_email: `${account_id}@example.invalid`,
  source_host: 'cli', model_name: 'gemini-3-pro', flow_phase: 'THINKING', is_official: true,
});
const config = (config_revision, excluded_account_ids = []) => ({
  config_revision,
  account_pool_relay_config: {
    enabled: true, strategy: 'RESET_FIRST', candidate_min_percent: 5,
    rate_limit_cooldown_seconds: 60, excluded_account_ids,
  },
});

const catalog = (id) => ({ models: [{ catalog_model_id: id }] });

test('用量筛选切换时间后按原始模型 ID 取名，不能读到继承属性', () => {
  const { rememberModels, knownModelNames } = useUsageStore.getState();
  const models = [
    { id: 'constructor', display_name: 'First' },
    { id: '__proto__', display_name: 'Second' },
  ];
  for (const { id } of models) assert.equal(knownModelNames[id], undefined);
  rememberModels(models);
  const saved = useUsageStore.getState();
  for (const { id, display_name } of models) {
    assert.equal(saved.knownModelNames[id], display_name);
    assert.equal(knownModelNames[id], undefined);
  }
  rememberModels(models);
  assert.equal(useUsageStore.getState(), saved);
});

test('活动日志自动滚动写入失败时将原始错误交给界面', async () => {
  const failure = new Error('write failed');
  StudioService.setActivityAutoScroll = async () => { throw failure; };
  await assert.rejects(StudioApi.setActivityAutoScroll(false), (error) => error === failure);
});

test('重复确认只切号一次，后续刷新失败不会把已提交的切号改报失败', async () => {
  const gate = deferred();
  const results = [], messages = [];
  let confirm, switches = 0, refreshes = 0;
  function Harness() {
    confirm = useAccountDialogMutations({
      accountToSwitch: { id: 'target' }, switchingAccountId: null,
      beginSwitchFeedback: () => 1,
      finishSwitchFeedback: (_account, _id, message, kind) => { results.push(kind); messages.push(message); },
      setSwitchingAccountId() {}, setShowSwitchModal() {}, setAccountToSwitch() {},
      refreshHostActiveEmails: async () => {}, refreshServingState: async () => {},
      onRefresh() { if (++refreshes === 1) throw new Error('refresh failed'); },
    }).confirmAccountSwitch;
    return null;
  }
  renderToStaticMarkup(React.createElement(Harness));
  StudioApi.switchAccount = () => { switches++; return gate.promise; };
  StudioApi.getAccounts = async () => [];
  StudioApi.syncHostAccounts = async () => [];
  StudioApi.getHosts = async () => hosts;
  StudioApi.getConfig = async () => config(8);
  const target = { status: 'NOT_AVAILABLE' };
  try {
    const requests = [confirm({}), confirm({})];
    gate.resolve({ primaryAccountUpdated: true, overallStatus: 'SUCCESS', ide: target, appCli: target });
    const completed = await Promise.allSettled(requests);
    assert.deepEqual([switches, refreshes, results], [1, 1, ['SUCCESS']]);
    assert.ok(completed.every((result) => result.status === 'fulfilled'));
    StudioApi.switchAccount = async () => { throw new Error('switch failed'); };
    await confirm({});
    assert.deepEqual(results, ['SUCCESS', 'ERROR']);
    assert.equal(refreshes, 2);
    StudioApi.syncOfficialModels = async () => {};
    StudioApi.switchAccount = async () => ({
      primaryAccountUpdated: true, overallStatus: 'WARNING', ide: target, appCli: { status: 'PENDING_RESTART' },
      targets: { app: { status: 'PENDING_RESTART' } },
    });
    await confirm({ restartApp: true });
    assert.equal(results.at(-1), 'WARNING', 'App 运行账号未确认时不能报切号成功');
    assert.equal(messages.at(-1), ZH_DICT.accountsSwitchAppPending);
    assert.notEqual(useNotificationStore.getState().notice?.message, ZH_DICT.accountsSwitchAppPending);
    StudioApi.switchAccount = async () => ({
      primaryAccountUpdated: true, overallStatus: 'WARNING', ide: target, appCli: { status: 'CONFIGURED' },
      targets: { app: { status: 'FAILED', actualEmail: 'old@example.com' } },
    });
    await confirm({ restartApp: true });
    assert.equal(results.at(-1), 'WARNING');
    assert.equal(messages.at(-1), ZH_DICT.accountsSwitchAppMismatch);
    assert.doesNotMatch(messages.at(-1), /old@example.com/);
    StudioApi.switchAccount = async () => ({
      primaryAccountUpdated: false, overallStatus: 'ERROR', ide: target, appCli: { status: 'FAILED' },
      targets: { shared_file: { status: 'FAILED' }, system: { status: 'FAILED' } },
    });
    await confirm({ restartApp: true });
    assert.equal(results.at(-1), 'ERROR');
    assert.equal(messages.at(-1), ZH_DICT.accountsSwitchSharedFailed);
    StudioApi.switchAccount = async () => { throw new Error('private error'); };
    StudioApi.getAccounts = async () => [{ id: 'target', needs_aicode_reauth: true }];
    const before = refreshes;
    await confirm({});
    assert.equal(messages.at(-1), ZH_DICT.accountsAICodeRequired);
    assert.equal(refreshes, before);
  } finally {
    useNotificationStore.getState().reset();
  }
});

test('托盘同一轮触发两次开关时，每项设置只提交一次', async () => {
  let menu;
  function Harness() {
    menu = useTrayMenuRuntime();
    return null;
  }
  renderToStaticMarkup(React.createElement(Harness));
  const saved = config(7);
  menu.core.appConfigRef.current = saved;
  const pending = deferred();
  const writes = [];
  StudioApi.getConfig = async () => saved;
  StudioApi.setRelayConfig = (relay, revision) => {
    writes.push(['relay', relay.enabled, revision]);
    return pending.promise;
  };
  StudioApi.setLightweightMode = (enabled) => {
    writes.push(['lightweight', enabled]);
    return pending.promise;
  };
  menu.handleToggleRelay(false);
  menu.handleToggleRelay(false);
  const first = menu.core.handleToggleLightweight(true);
  const second = menu.core.handleToggleLightweight(true);
  const pendingConfig = menu.core.appConfigRef.current;
  pending.resolve();
  await Promise.all([first, second]);
  assert.equal(pendingConfig, saved);
  assert.deepEqual(writes, [['relay', false, 7], ['lightweight', true]]);
});

test('上游健康事件和新读取不被晚返回的旧快照覆盖', async () => {
  const store = useUpstreamHealthStore.getState;
  const old = deferred();
  StudioApi.getUpstreamHealth = () => old.promise;
  const read = store().fetchStatus();
  const current = { status: 'healthy', kind: 'healthy', catalog_account_id: 'new' };
  store().applyStatus(current);
  old.resolve({ ...current, catalog_account_id: 'stale' });
  await read;
  assert.equal(store().status, current);

  const earlier = deferred();
  StudioApi.getUpstreamHealth = () => earlier.promise;
  const pending = store().fetchStatus();
  const issue = { status: 'unhealthy', kind: 'network_unreachable', last_checked_at: 20 };
  StudioApi.getUpstreamHealth = async () => issue;
  await store().fetchStatus();
  earlier.resolve(current);
  await pending;
  store().applyStatus({ ...current, last_checked_at: 10 });
  assert.equal(store().status, issue);
});

test('过期或失败的节点重试不报告恢复，也不触发目录刷新', async () => {
  const store = useUpstreamHealthStore.getState;
  let catalogReads = 0;
  useModelStore.setState({ fetchOfficialCatalog: async () => { catalogReads++; } });
  const retry = deferred();
  StudioApi.retryUpstreamSync = () => retry.promise;
  const pending = store().retrySync();
  const issue = { status: 'unhealthy', kind: 'network_unreachable', last_checked_at: 20 };
  store().applyStatus(issue);
  const healthy = { status: 'healthy', kind: 'healthy', last_checked_at: 10 };
  retry.resolve(healthy);
  assert.equal(await pending, null);
  assert.equal(store().status, issue);
  assert.equal(catalogReads, 0);

  StudioApi.retryUpstreamSync = async () => ({ ...healthy, last_checked_at: 30 });
  assert.equal((await store().retrySync()).status, 'healthy');
  assert.equal(catalogReads, 1);
  StudioApi.retryUpstreamSync = originalApi.retryUpstreamSync;
  StudioService.retryUpstreamSync = async () => null;
  await assert.rejects(store().retrySync(), { message: currentMessage('ipcInvalidResponse', { method: 'StudioService.RetryUpstreamSync' }) });
  StudioService.retryUpstreamSync = async () => { throw new Error('disconnected'); };
  await assert.rejects(store().retrySync(), /disconnected/);
  assert.equal(store().isRetrying, false);
  assert.equal(store().status.last_checked_at, 30);
  assert.equal(catalogReads, 1);
});

test('catalog source selection clears snapshots and isolates pending reads through suspend/resume', async () => {
  const store = useModelStore.getState;
  store().setCatalogSource('account-a');
  StudioApi.getOfficialCatalog = async () => catalog('a');
  await store().fetchOfficialCatalog();
  const old = deferred();
  StudioApi.getOfficialCatalog = () => old.promise;
  const read = store().fetchOfficialCatalog();
  const version = store().catalogVersion;
  store().suspendCatalog(true);
  assert.equal(store().officialCatalog, null);
  assert.ok(store().catalogVersion > version);
  store().setCatalogSource('account-b');
  await store().fetchOfficialCatalog(); // Suspended background events cannot restore data.
  await assert.rejects(store().refreshOfficialCatalog(), { message: currentMessage('storeCatalogUnconfirmed') });
  store().suspendCatalog(false);
  old.resolve(catalog('a'));
  await assert.rejects(read, { message: currentMessage('storeCatalogSourceChanged') });
  assert.equal(store().officialCatalog, null);
  StudioApi.syncOfficialModels = async () => {};
  StudioApi.getOfficialCatalog = async () => catalog('b');
  await store().ensureOfficialCatalog('account-b', null);
  assert.deepEqual(store().officialCatalog, catalog('b'));
});

test('same-source catalog reads are latest-request-wins in either completion order', async () => {
  for (const oldestFirst of [true, false]) {
    const store = useModelStore.getState;
    store().setCatalogSource(String(oldestFirst));
    const old = deferred(), latest = deferred();
    StudioApi.getOfficialCatalog = () => old.promise;
    const oldRead = store().fetchOfficialCatalog();
    const rejected = assert.rejects(oldRead, { message: currentMessage('storeCatalogSuperseded') });
    StudioApi.getOfficialCatalog = () => latest.promise;
    const latestRead = store().fetchOfficialCatalog();
    if (oldestFirst) {
      old.resolve(catalog('old'));
      await rejected;
      assert.equal(store().officialCatalog, null);
    }
    latest.resolve(catalog('latest'));
    await latestRead;
    old.resolve(catalog('old'));
    await rejected;
    assert.deepEqual(store().officialCatalog, catalog('latest'));
  }
});

test('automatic catalog entry reuses matching snapshots and attempts a missing source only once per version', async () => {
  const store = useModelStore.getState;
  let syncs = 0;
  StudioApi.syncOfficialModels = async () => { ++syncs; };
  StudioApi.getOfficialCatalog = async () => catalog('a');
  store().setCatalogSource('a');
  await store().fetchOfficialCatalog();
  for (let entry = 0; entry < 3; entry++) await store().ensureOfficialCatalog('a', null);
  assert.equal(syncs, 0); // Re-entry and ready false/true do not invalidate the source.
  await store().ensureOfficialCatalog('b', null);
  assert.equal(syncs, 1);
  await store().ensureOfficialCatalog('b', null);
  assert.equal(syncs, 1);
  store().suspendCatalog(true);
  store().suspendCatalog(false); // Explicit selection must refresh even for the same source key.
  await store().ensureOfficialCatalog('b', null);
  assert.equal(syncs, 2);
  StudioApi.getOfficialCatalog = async () => ({ models: [] });
  await store().ensureOfficialCatalog('empty', null);
  await store().ensureOfficialCatalog('empty', null);
  assert.equal(syncs, 3); // A valid empty catalog must not create a sync loop.
  await store().ensureOfficialCatalog('logged-out', 'Not signed in');
  assert.equal(store().catalogError, 'Not signed in');
  assert.equal(store().officialCatalog, null);
  await store().ensureOfficialCatalog('not-imported', 'Not imported');
  assert.equal(store().catalogError, 'Not imported');
  assert.equal(syncs, 3);
});

test('catalog sync and read failures reject without success, retain errors, and require explicit retry', async () => {
  const store = useModelStore.getState;
  let syncs = 0;
  StudioApi.syncOfficialModels = async () => { ++syncs; throw new Error('sync failed'); };
  await assert.rejects(store().ensureOfficialCatalog('a', null), /sync failed/);
  assert.equal(store().catalogRefreshing, false);
  assert.match(store().catalogError, /sync failed/);
  await store().ensureOfficialCatalog('a', null);
  assert.equal(syncs, 1);
  StudioApi.syncOfficialModels = async () => { ++syncs; };
  StudioApi.getOfficialCatalog = async () => { throw new Error('read failed'); };
  await assert.rejects(store().refreshOfficialCatalog(), /read failed/);
  assert.equal(store().officialCatalog, null);
  assert.match(store().catalogError, /read failed/);
  assert.equal(store().catalogRefreshing, false);
  StudioApi.getOfficialCatalog = async () => catalog('recovered');
  await store().refreshOfficialCatalog();
  assert.equal(store().catalogError, null);
  assert.deepEqual(store().officialCatalog, catalog('recovered'));
});

test('source changes isolate old sync completion and duplicate entries share the active attempt', async () => {
  const store = useModelStore.getState;
  const pending = deferred();
  let syncs = 0;
  StudioApi.syncOfficialModels = () => { ++syncs; return pending.promise; };
  const old = store().ensureOfficialCatalog('a', null);
  const rejected = assert.rejects(old, { message: currentMessage('storeCatalogSourceChanged') });
  await store().ensureOfficialCatalog('a', null);
  assert.equal(syncs, 1);
  assert.equal(store().catalogRefreshing, true);
  await store().ensureOfficialCatalog('unavailable', 'Not imported');
  pending.resolve();
  await rejected;
  assert.equal(store().officialCatalog, null);
  assert.equal(store().catalogError, 'Not imported');
  assert.equal(store().catalogRefreshing, false);
});

test('ensureAvailableOfficialCatalog deduplicates missing reads, skips warm snapshots, and isolates source switches', async () => {
  const store = useModelStore.getState;
  let ensures = 0;
  let reads = 0;
  const gate = deferred();
  StudioApi.ensureOfficialCatalog = () => { ++ensures; return gate.promise; };
  StudioApi.getOfficialCatalog = async () => { ++reads; return catalog('on-demand'); };

  await Promise.all([
    (() => {
      const p1 = store().ensureAvailableOfficialCatalog();
      const p2 = store().ensureAvailableOfficialCatalog();
      gate.resolve();
      return Promise.all([p1, p2]);
    })(),
  ]);
  assert.equal(ensures, 1);
  assert.equal(reads, 1);
  assert.deepEqual(store().officialCatalog, catalog('on-demand'));

  // 已有数据时不重复发起后台确保调用。
  await store().ensureAvailableOfficialCatalog();
  assert.equal(ensures, 1);

  // 确保过程中发生来源切换或挂起时，旧结果不覆盖新状态，且失败保持静默空态。
  store().setCatalogSource('next');
  const staleGate = deferred();
  StudioApi.ensureOfficialCatalog = () => { ++ensures; return staleGate.promise; };
  StudioApi.getOfficialCatalog = async () => catalog('stale');
  const pending = store().ensureAvailableOfficialCatalog();
  store().suspendCatalog(true);
  staleGate.resolve();
  await pending;
  assert.equal(store().officialCatalog, null);

  store().suspendCatalog(false);
  StudioApi.ensureOfficialCatalog = async () => { throw new Error('not logged in'); };
  await store().ensureAvailableOfficialCatalog();
  assert.equal(store().officialCatalog, null);
});

test('config RPCs and events never roll back a newer revision or its JSON projection', async () => {
  const store = useConfigStore.getState();
  const old = deferred();
  StudioApi.getConfig = () => old.promise;
  const read = store.fetchConfig();
  const committed = config(12, ['excluded']);
  store.applyConfig(committed);
  old.resolve(config(11));
  assert.equal(await read, committed, 'the caller receives the accepted version even if the RPC is stale');
  store.applyConfig(config(10));
  store.applyConfig({}); // A failed native read's unversioned fallback is not a newer config.
  assert.equal(useConfigStore.getState().config, committed);

  StudioApi.getConfig = async () => config(13, ['excluded', 'second']);
  await store.fetchConfig();
  assert.equal(useConfigStore.getState().config.config_revision, 13);
  store.applyConfig({ ...config(13, ['excluded', 'second']), theme_mode: 'dark' });
  store.applyConfig(config(13, ['excluded', 'second']));
  assert.equal(useConfigStore.getState().config.theme_mode, undefined);

  const slow = deferred();
  StudioApi.getConfig = () => slow.promise;
  const first = store.fetchConfig();
  StudioApi.getConfig = async () => config(14);
  await store.fetchConfig();
  slow.resolve(config(15));
  assert.equal((await first).config_revision, 15, 'a higher snapshot revision takes priority over request order');
  assert.equal(useConfigStore.getState().config.config_revision, 15);
});

test('initial config hydration preserves concurrent official catalog load, while later source edits invalidate it', async () => {
  const pendingCatalog = deferred();
  StudioApi.getOfficialCatalog = () => pendingCatalog.promise;
  StudioApi.getConfig = async () => ({
    ...config(1),
    official_catalog_host: 'app',
    official_catalog_account_id: 'acc-1',
  });

  const catalogRead = useModelStore.getState().fetchOfficialCatalog();
  await useConfigStore.getState().fetchConfig();
  pendingCatalog.resolve(catalog('initial-model'));
  await catalogRead;
  assert.deepEqual(useModelStore.getState().officialCatalog, catalog('initial-model'));

  const modelState = useModelStore.getState();
  useConfigStore.getState().applyConfig({
    ...config(2),
    official_catalog_host: 'app',
    official_catalog_account_id: 'acc-1',
  });
  assert.equal(useModelStore.getState(), modelState);

  // 已有配置后真正切换来源账号，必须清空旧目录并递增版本。
  useConfigStore.getState().applyConfig({
    ...config(3),
    official_catalog_host: 'app',
    official_catalog_account_id: 'acc-2',
  });
  assert.equal(useModelStore.getState().officialCatalog, null);
  assert.equal(useModelStore.getState().catalogVersion, modelState.catalogVersion + 1);
});

test('account events, including empty lists, win over pending reads; only the latest read owns loading', async () => {
  const store = useAccountStore.getState();
  for (const accounts of [[{ id: 'new' }], []]) {
    const old = deferred();
    StudioApi.getAccounts = () => old.promise;
    const read = store.fetchAccounts();
    store.applyAccountList(accounts);
    old.resolve([{ id: 'old' }]);
    await read;
    assert.equal(useAccountStore.getState().accounts, accounts);
    assert.equal(useAccountStore.getState().loading, false);
  }
  for (const oldestFirst of [true, false]) {
    const old = deferred();
    const latest = deferred();
    StudioApi.getAccounts = () => old.promise;
    const oldRead = store.fetchAccounts();
    StudioApi.getAccounts = () => latest.promise;
    const latestRead = store.fetchAccounts();
    if (oldestFirst) {
      old.resolve([{ id: 'old' }]);
      await oldRead;
      assert.equal(useAccountStore.getState().loading, true);
    }
    latest.resolve([{ id: 'latest' }]);
    await latestRead;
    old.resolve([{ id: 'old' }]);
    await oldRead;
    assert.deepEqual(useAccountStore.getState().accounts, [{ id: 'latest' }]);
    assert.equal(useAccountStore.getState().loading, false);
  }
});

test('all in-flight event entrances invalidate pending snapshots, even for deduplicated empty events', async () => {
  const overview = useOverviewStore.getState();
  const inFlight = useInFlightSessionStore.getState();
  for (const apply of [
    (sessions) => inFlight.setActiveSessions(sessions),
    (sessions) => inFlight.setLatestEvent(sessions),
    (sessions) => inFlight.setLatestEvent({ sessions }),
  ]) {
    for (const sessions of [[], [session('new')]]) {
      inFlight.setActiveSessions(sessions);
      const old = deferred();
      StudioApi.getOverviewData = () => old.promise;
      const read = overview.fetchOverviewData();
      apply(sessions);
      old.resolve({ hosts, topology_sessions: [session('old')] });
      await read;
      assert.deepEqual(useInFlightSessionStore.getState().activeSessions.map((entry) => entry.account_id),
        sessions.map((entry) => entry.account_id));
      assert.equal(useOverviewStore.getState().hostsLoaded, true);
    }
  }
});

test('a pure topology event keeps the tracks and does not supersede a pending session snapshot', () => {
  const store = useInFlightSessionStore.getState();
  const node = { request_id: 'legacy', client: 'VS Code', model_id: 'model', account_name: 'account',
    phase: 'STREAMING', speed_tps: 12, tokens: 8, isSubagent: true, backgroundTaskCount: 2 };
  const wrapped = { sessions: [node] };
  store.setLatestEvent(wrapped);
  const tracks = useInFlightSessionStore.getState().activeSessions;
  const [track] = tracks;
  assert.deepEqual([track.id, track.sourceHost, track.modelId, track.accountEmail, track.phase,
    track.speedTps, track.tokens, track.is_subagent, track.background_task_count],
    ['legacy', 'extension', 'model', 'account', 'streaming', 12, 8, true, 2]);
  store.setLatestEvent([node]);
  assert.equal(useInFlightSessionStore.getState().latestEvent, wrapped);
  const { request, version } = store.beginOverviewRead();
  const event = { ...node, type: 'request_end', account_id: 'id', duration_ms: 100, is_relayed: false };
  store.setLatestEvent(event);
  assert.equal(useInFlightSessionStore.getState().latestEvent, event);
  assert.equal(useInFlightSessionStore.getState().activeSessions, tracks);
  assert.deepEqual(store.commitOverviewRead(request, version, []), []);
  assert.deepEqual(useInFlightSessionStore.getState().activeSessions, []);
});

test('in-flight snapshot ordering stays independent of host-only reads', async () => {
  const store = useOverviewStore.getState();
  const pending = deferred();
  StudioApi.getOverviewData = () => pending.promise;
  const read = store.fetchOverviewData();
  StudioApi.getHosts = async () => hosts;
  await store.fetchHosts();
  pending.resolve({ hosts, topology_sessions: [session('fresh')] });
  await read;
  assert.equal(useInFlightSessionStore.getState().activeSessions[0].account_id, 'fresh');

  const old = deferred();
  StudioApi.getOverviewData = () => old.promise;
  const oldRead = store.fetchOverviewData();
  StudioApi.getOverviewData = async () => ({ hosts, topology_sessions: [session('latest')] });
  await store.fetchOverviewData();
  old.resolve({ hosts, topology_sessions: [session('old')] });
  await oldRead;
  assert.equal(useInFlightSessionStore.getState().activeSessions[0].account_id, 'latest');
});

test('attribution-only events are not suppressed by the in-flight progress comparator', () => {
  const inFlight = useInFlightSessionStore.getState();
  const base = session('account');
  for (const [field, value] of Object.entries({
    account_id: 'different-id', is_official: false, is_relayed: true,
    requested_model_id: 'requested', runtime_model_id: 'gemini-4-argon-high',
    upstream_model_id: 'upstream', response_model_id: 'response', routing_strategy: 'ROUND_ROBIN',
    decision_reason: 'FALLBACK', host_account_email: 'host@example.invalid',
    decision_reason_code: 'FALLBACK', client_source_name: 'Antigravity CLI',
    subagent_type_name: 'worker', subagent_role: 'research', subagent_role_bucket: 'search',
    subagent_policy_match: 'role',
    provider_name: 'provider', status_code: 429, scheduling_group: 'claude',
  })) {
    inFlight.setActiveSessions([base]);
    inFlight.setActiveSessions([{ ...base, [field]: value }]);
    assert.equal(useInFlightSessionStore.getState().activeSessions[0][field], value, field);
  }
});

test('context-only changes invalidate live tracks, equal snapshots retain their reference', () => {
  const { setActiveSessions } = useInFlightSessionStore.getState();
  const current = () => useInFlightSessionStore.getState().activeSessions;
  const base = { ...session('account'), context_breakdown: { total_tokens: 400, context_limit: 8000 } };
  setActiveSessions([base]);
  const first = current();
  setActiveSessions([structuredClone(base)]);
  assert.equal(current(), first);
  setActiveSessions([{ ...base, context_breakdown: { ...base.context_breakdown, context_limit: 16000 } }]);
  assert.equal(current()[0].context_breakdown.context_limit, 16000);
});

test('a heartbeat only replaces its own request, even when another request moves', () => {
  const { setActiveSessions } = useInFlightSessionStore.getState();
  const current = () => useInFlightSessionStore.getState().activeSessions;
  const a = { ...session('a'), session_id: 'shared', request_id: 'first' };
  const b = { ...session('b'), session_id: 'shared', request_id: 'second', elapsed_seconds: 1 };
  setActiveSessions([a, b]);
  const [first, second] = current();
  setActiveSessions([{ ...b, elapsed_seconds: 2 }, { ...a }]);
  assert.notEqual(current()[0], second);
  assert.equal(current()[0].elapsed_seconds, 2);
  assert.equal(current()[1], first);
  setActiveSessions([a]);
  assert.equal(current()[0], first);
});

test('in-flight session host resolution skips empty or whitespace source_host', () => {
  const inFlight = useInFlightSessionStore.getState();
  inFlight.setActiveSessions([
    { id: 's1', session_id: 's1', source_host: '', source_type: 'cli', client: 'Antigravity CLI' },
    { id: 's2', session_id: 's2', source_host: '   ', client: 'VS Code' },
    { id: 's3', session_id: 's3', source_host: '', sourceHost: 'ide' },
    { id: 's4', session_id: 's4', source_host: 'my_cursor_ide', source_type: 'cli' },
  ]);
  assert.deepEqual(
    useInFlightSessionStore.getState().activeSessions.map((item) => item.sourceHost),
    ['cli', 'extension', 'ide', null],
  );
});

test('host email RPC and events preserve all host keys, including future keys and legacy app_cli', async () => {
  const emails = {
    ide: 'ide@example.invalid', app: 'app@example.invalid', cli: 'cli@example.invalid',
    vscode: 'vscode@example.invalid', app_cli: 'app@example.invalid', future_host: 'future@example.invalid',
  };
  StudioService.getHostActiveEmails = async () => emails;
  assert.equal(await StudioApi.getHostActiveEmails(), emails);
  const empty = { ide: '', app: '', cli: '', vscode: '', app_cli: '' };
  StudioService.getHostActiveEmails = async () => empty;
  assert.equal(await StudioApi.getHostActiveEmails(), empty);

  const originalOn = events.hostActiveEmailsChanged.on;
  let listener, received, unsubscribed = false;
  events.hostActiveEmailsChanged.on = (callback) => {
    listener = callback;
    return () => { unsubscribed = true; };
  };
  try {
    const unsubscribe = StudioEvents.onHostActiveEmailsChanged((value) => { received = value; });
    listener(emails);
    assert.equal(received, emails);
    listener(null);
    assert.deepEqual(received, empty);
    unsubscribe();
    assert.equal(unsubscribed, true);
  } finally {
    events.hostActiveEmailsChanged.on = originalOn;
  }
});

test('host email RPC failures retain the last snapshot; only a successful empty map clears it', async () => {
  const previous = { ide: 'ide@example.invalid', vscode: 'vscode@example.invalid' };
  let snapshot = previous;
  const refresh = async () => { snapshot = await StudioApi.getHostActiveEmails(); };
  const failure = new Error('bridge unavailable');
  StudioService.getHostActiveEmails = async () => { throw failure; };
  await assert.rejects(refresh(), (error) => error === failure);
  assert.equal(snapshot, previous);
  for (const payload of [null, undefined, [], '', false, 42, { ide: null }, { app: 42 }]) {
    StudioService.getHostActiveEmails = async () => payload;
    await assert.rejects(refresh(), { message: currentMessage('ipcInvalidResponse', { method: 'StudioService.GetHostActiveEmails' }) });
    assert.equal(snapshot, previous);
  }
  for (const emails of [{ ide: '', app: '', cli: '', vscode: '', app_cli: '' }, {}]) {
    snapshot = previous;
    StudioService.getHostActiveEmails = async () => emails;
    await refresh();
    assert.equal(snapshot, emails);
  }
});

test('relay IPC requires an explicit revision, forwards zero without defaulting, and preserves errors', async () => {
  const calls = [];
  StudioService.setRelayConfig = async (...args) => { calls.push(args); };
  const relay = config(7).account_pool_relay_config;
  await StudioApi.setRelayConfig(relay, 7);
  await StudioApi.setRelayConfig(relay, 0);
  assert.deepEqual(calls, [[relay, 7], [relay, 0]]);
  for (const revision of [undefined, null, -1, NaN, Infinity, 1.5]) {
    await assert.rejects(StudioApi.setRelayConfig(relay, revision), /expectedRevision/);
  }
  assert.equal(calls.length, 2);
  const conflict = new Error('configuration changed; reload before saving');
  StudioService.setRelayConfig = async () => { throw conflict; };
  await assert.rejects(StudioApi.setRelayConfig(relay, 7), (error) => error === conflict);
});

test('isSameAccountRecord performs field-level equality regardless of key order or minimal test records', () => {
  const fullA = {
    id: 'acc-1',
    profile: { email: 'a@example.com', name: 'Alice', avatarUrl: 'https://x', tier: 'PRO', planName: 'Pro' },
    tokens: { access_token: 'at', refresh_token: 'rt', expiry_timestamp: 1000, token_type: 'Bearer', id_token: 'id' },
    is_active: true,
    is_pinned: false,
    sort_order: 1,
    status: 'ACTIVE',
    added_at: 100,
    last_refreshed_at: 200,
    last_error_message: null,
    custom_note: 'note',
    tags: ['alpha', 'beta'],
    proxy_config: { enabled: true, protocol: 'socks5', host: '127.0.0.1', port: 1080, username: 'u', password: 'p' },
    gemini_status: 'AVAILABLE',
    claude_status: 'AVAILABLE',
    cloud_code_project_id: 'proj-1',
    has_usable_credential: true,
    has_refresh_token: true,
  };
  const fullB = {
    tags: ['alpha', 'beta'],
    id: 'acc-1',
    has_refresh_token: true,
    has_usable_credential: true,
    cloud_code_project_id: 'proj-1',
    claude_status: 'AVAILABLE',
    gemini_status: 'AVAILABLE',
    proxy_config: { port: 1080, host: '127.0.0.1', protocol: 'socks5', enabled: true, password: 'p', username: 'u' },
    custom_note: 'note',
    last_error_message: null,
    last_refreshed_at: 200,
    added_at: 100,
    status: 'ACTIVE',
    sort_order: 1,
    is_pinned: false,
    is_active: true,
    tokens: { token_type: 'Bearer', expiry_timestamp: 1000, refresh_token: 'rt', access_token: 'at', id_token: 'id' },
    profile: { planName: 'Pro', tier: 'PRO', avatarUrl: 'https://x', name: 'Alice', email: 'a@example.com' },
  };
  assert.equal(isSameAccountRecord(fullA, fullB), true);
  assert.equal(isSameAccountRecord({ id: 'latest' }, { id: 'latest' }), true);
  assert.equal(isSameAccountRecord(fullA, { ...fullB, sort_order: 2 }), false);
  assert.equal(isSameAccountRecord(fullA, { ...fullB, needs_aicode_reauth: true }), false);
  assert.equal(isSameAccountRecord(fullA, { ...fullB, profile: { ...fullB.profile, tier: 'ULTRA' } }), false);
  assert.equal(isSameAccountRecord(fullA, { ...fullB, tokens: { ...fullB.tokens, access_token: 'at-2' } }), false);
  assert.equal(isSameAccountRecord(fullA, { ...fullB, proxy_config: { ...fullB.proxy_config, port: 1081 } }), false);
  assert.equal(isSameAccountRecord(fullA, { ...fullB, tags: ['alpha'] }), false);
});

test('useAccountStore resetRuntime and setState(initial, true) isolate batch visual refresh state', async () => {
  const pending = deferred();
  useAccountStore.setState({ accounts: [{ id: 'acc-1' }] });
  StudioApi.refreshQuotas = () => pending.promise;
  void useAccountStore.getState().refreshQuotas();
  assert.equal(useAccountStore.getState().refreshingAccountIds.has('acc-1'), true);
  assert.ok('_batchBaselineAttemptAt' in useAccountStore.getState());
  useAccountStore.getState().resetRuntime();
  assert.equal(useAccountStore.getState().refreshingAccountIds.size, 0);
  assert.deepEqual(useAccountStore.getState()._batchBaselineAttemptAt, {});
  pending.resolve({});
});

test('useAccountStore resetRuntime epoch isolates late-settling batch and single refreshes from a new round', async () => {
  const initialAccountState = initialStates[stores.indexOf(useAccountStore)];
  const accountResult = (fetchedAt) => ({
    accountId: 'acc-1',
    email: 'a@example.com',
    success: true,
    message: '',
    fetchedAt,
    groupCount: 1,
    modelCount: 1,
    isForbidden: false,
  });

  // 1. 批量刷新跨 resetRuntime() 延迟 reject / resolve，绝不破坏新一轮 isRefreshingAll 与任务映射
  for (const round1Rejects of [true, false]) {
    const round1Gate = deferred();
    const round2Gate = deferred();
    useAccountStore.setState({ accounts: [{ id: 'acc-1' }] });
    StudioApi.refreshQuotas = () => round1Gate.promise;
    const round1 = useAccountStore.getState().refreshQuotas().catch(() => {});
    await Promise.resolve();

    useAccountStore.getState().resetRuntime();
    useAccountStore.setState(initialAccountState, true);
    useAccountStore.setState({ accounts: [{ id: 'acc-1' }] });

    StudioApi.refreshQuotas = () => round2Gate.promise;
    const round2 = useAccountStore.getState().refreshQuotas();
    await Promise.resolve();
    assert.equal(useAccountStore.getState().isRefreshingAll, true);
    assert.equal(useAccountStore.getState().refreshingAccountIds.has('acc-1'), true);

    if (round1Rejects) round1Gate.reject(new Error('late round-1 failure'));
    else round1Gate.resolve({ 'acc-1': accountResult(100) });
    await round1;

    assert.equal(useAccountStore.getState().isRefreshingAll, true);
    assert.equal(useAccountStore.getState().refreshingAccountIds.has('acc-1'), true);
    assert.ok('acc-1' in useAccountStore.getState()._batchBaselineAttemptAt);
    assert.equal(useAccountStore.getState().quotaRefreshFailures['acc-1'], undefined);
    assert.equal(useAccountStore.getState().refreshQuotas(), round2);

    StudioApi.getQuotas = async () => ({});
    StudioApi.getAccounts = async () => [{ id: 'acc-1' }];
    round2Gate.resolve({ 'acc-1': accountResult(200) });
    await round2;
    assert.equal(useAccountStore.getState().isRefreshingAll, false);
    assert.equal(useAccountStore.getState().refreshingAccountIds.size, 0);
  }

  // 2. 单账号刷新跨 resetRuntime() 延迟 reject 时，绝不误删新一轮 singleTasks 或写入失败标记
  const single1Gate = deferred();
  const single2Gate = deferred();
  StudioApi.refreshAccountQuota = () => single1Gate.promise;
  const single1 = useAccountStore.getState().refreshAccountQuota('acc-1').catch(() => {});
  await Promise.resolve();

  useAccountStore.getState().resetRuntime();
  useAccountStore.setState(initialAccountState, true);
  useAccountStore.setState({ accounts: [{ id: 'acc-1' }] });

  StudioApi.refreshAccountQuota = () => single2Gate.promise;
  const single2 = useAccountStore.getState().refreshAccountQuota('acc-1');
  await Promise.resolve();
  assert.equal(useAccountStore.getState().singleRefreshingAccountIds.has('acc-1'), true);

  single1Gate.reject(new Error('late single failure'));
  await single1;

  assert.equal(useAccountStore.getState().singleRefreshingAccountIds.has('acc-1'), true);
  assert.equal(useAccountStore.getState().quotaRefreshFailures['acc-1'], undefined);
  assert.equal(useAccountStore.getState().refreshAccountQuota('acc-1'), single2);

  single2Gate.resolve(accountResult(300));
  await single2;
  assert.equal(useAccountStore.getState().singleRefreshingAccountIds.size, 0);
});

test('bindHostCdpEvents follows committed snapshots and releases all subscriptions on cleanup', async () => {
  const origStatusOn = StudioEvents.onHostCDPStatusChanged;
  const origHostOn = StudioEvents.onHostStatusChanged;
  const unbinds = { status: false, host: false };
  let onStatusCb;
  StudioEvents.onHostCDPStatusChanged = (cb) => { onStatusCb = cb; return () => { unbinds.status = true; }; };
  StudioEvents.onHostStatusChanged = () => () => { unbinds.host = true; };
  const cleanup = bindHostCdpEvents();
  try {
    onStatusCb([{ host_type: 'app', debug_enabled: true, is_injected: false }]);
    assert.equal(useHostCdpStore.getState().statuses.length, 1);
    const deliver = (config_revision, optimize_model) => {
      const next = { config_revision, composer_hud: { auto_inject: true, optimize_style: 'concise', optimize_model } };
      useConfigStore.getState().applyConfig(next);
    };
    deliver(2, 'latest');
    deliver(1, 'stale');
    assert.equal(useHostCdpStore.getState().configLoaded, true);
    assert.equal(useHostCdpStore.getState().config.optimize_model, 'latest');
    let reads = 0;
    StudioApi.saveComposerConfig = async (cfg) => deliver(3, cfg.optimize_model);
    StudioApi.getComposerConfig = async () => { reads++; return {}; };
    const saved = await useHostCdpStore.getState().saveConfig({ optimize_model: 'confirmed' });
    assert.equal(saved.ok, true);
    assert.equal(reads, 0, 'the accepted save event already confirmed the new configuration');
  } finally {
    cleanup();
    StudioEvents.onHostCDPStatusChanged = origStatusOn;
    StudioEvents.onHostStatusChanged = origHostOn;
  }
  useConfigStore.getState().applyConfig({ config_revision: 4, composer_hud: { optimize_model: 'after cleanup' } });
  assert.equal(useHostCdpStore.getState().config.optimize_model, 'confirmed');
  assert.deepEqual(unbinds, { status: true, host: true });
});

test('a newer Composer HUD snapshot wins against an older save confirmation or read failure', async () => {
  for (const failed of [false, true]) {
    const read = deferred();
    const started = deferred();
    const store = useHostCdpStore.getState();
    store.applyComposerConfig({ optimize_model: 'initial' });
    StudioApi.saveComposerConfig = async () => {};
    StudioApi.getComposerConfig = () => { started.resolve(); return read.promise; };
    const saving = store.saveConfig({ optimize_model: 'requested' });
    await started.promise;
    store.applyComposerConfig({ optimize_model: 'newest' });
    if (failed) read.reject(new Error('superseded'));
    else read.resolve({ optimize_model: 'requested' });
    assert.equal((await saving).ok, true);
    const latest = useHostCdpStore.getState();
    assert.equal(latest.config.optimize_model, 'newest');
    assert.equal(latest.configLoaded, true);
    assert.equal(latest.isSavingConfig, false);
  }
});

test('批量刷新一次发布全部标记，单号完成事件和独立复查仍分别生效', async () => {
  const batch = deferred(), single = deferred();
  const accounts = ['a', 'b', 'c'].map((id) => ({ id, status: 'ACTIVE' }));
  useAccountStore.setState({ accounts });
  StudioApi.refreshQuotas = () => batch.promise;
  StudioApi.refreshAccountQuota = () => single.promise;
  StudioApi.getAccounts = async () => accounts;
  StudioApi.getQuotas = async () => ({});
  const changes = [];
  const unsubscribe = useAccountStore.subscribe((state, prev) => {
    if (state.refreshingAccountIds !== prev.refreshingAccountIds) changes.push([...state.refreshingAccountIds]);
  });
  try {
    const store = useAccountStore.getState();
    const all = store.refreshQuotas();
    assert.deepEqual(changes, [['a', 'b', 'c']]);
    store.applyQuotaRefreshState({ accountId: 'a', isRefreshing: false, lastAttemptAt: 1 });
    assert.deepEqual(changes.at(-1), ['b', 'c']);
    const recheck = store.refreshAccountQuota('b', true);
    batch.resolve(Object.fromEntries(accounts.map(({ id }) => [id, { accountId: id, success: true }])));
    await all;
    assert.deepEqual([...useAccountStore.getState().refreshingAccountIds], ['b']);
    single.resolve({ accountId: 'b', success: true });
    await recheck;
    assert.equal(useAccountStore.getState().refreshingAccountIds.size, 0);
  } finally {
    unsubscribe();
  }
});

test('useAccountStore refreshQuotas skips visual spin and failure marks for accounts needing reauth', async () => {
  const initialAccountState = initialStates[stores.indexOf(useAccountStore)];
  const origRefreshQuotas = StudioApi.refreshQuotas;
  const origGetQuotas = StudioApi.getQuotas;
  const origGetAccounts = StudioApi.getAccounts;
  try {
    const gate = deferred();
    let getQuotasCalls = 0;
    let getAccountsCalls = 0;
    useAccountStore.getState().resetRuntime();
    useAccountStore.setState(initialAccountState, true);
    useAccountStore.setState({
      accounts: [
        { id: 'healthy', status: 'ACTIVE', profile: { email: 'healthy@example.com' } },
        { id: 'expired', status: 'EXPIRED', profile: { email: 'expired@example.com' } },
        { id: 'err-cred', status: 'ERROR', last_error_message: 'HTTP 401 invalid_grant', profile: { email: 'err@example.com' } },
        { id: 'reauthed', status: 'ACTIVE', last_refreshed_at: 200, profile: { email: 'reauthed@example.com' } },
      ],
      quotas: {
        reauthed: { accountId: 'reauthed', isError: true, errorMessage: 'HTTP 401 Unauthorized', fetchedAt: 100 },
      },
    });
    StudioApi.refreshQuotas = () => gate.promise;
    StudioApi.getQuotas = async () => { getQuotasCalls++; return {}; };
    StudioApi.getAccounts = async () => { getAccountsCalls++; return useAccountStore.getState().accounts; };

    const task = useAccountStore.getState().refreshQuotas();
    assert.equal(useAccountStore.getState().refreshingAccountIds.has('healthy'), true);
    assert.equal(useAccountStore.getState().refreshingAccountIds.has('reauthed'), true);
    assert.equal(useAccountStore.getState().refreshingAccountIds.has('expired'), false);
    assert.equal(useAccountStore.getState().refreshingAccountIds.has('err-cred'), false);

    gate.resolve({
      healthy: { accountId: 'healthy', email: 'healthy@example.com', success: true, fetchedAt: 300, groupCount: 1, modelCount: 1, isForbidden: false },
      expired: { accountId: 'expired', email: 'expired@example.com', success: false, skipped: true, fetchedAt: 0, groupCount: 0, modelCount: 0, isForbidden: false },
      'err-cred': { accountId: 'err-cred', email: 'err@example.com', success: false, skipped: true, fetchedAt: 0, groupCount: 0, modelCount: 0, isForbidden: false },
      reauthed: { accountId: 'reauthed', email: 'reauthed@example.com', success: true, fetchedAt: 300, groupCount: 1, modelCount: 1, isForbidden: false },
    });
    const results = await task;
    assert.equal(results.expired.skipped, true);
    assert.equal(useAccountStore.getState().quotaRefreshFailures.expired, undefined);
    assert.equal(useAccountStore.getState().quotaRefreshFailures['err-cred'], undefined);
    assert.equal(getQuotasCalls, 1);
    assert.equal(getAccountsCalls, 1);

    // 全部账号跳过时不再额外拉取全量列表和快照
    useAccountStore.setState({
      accounts: [{ id: 'expired', status: 'EXPIRED', profile: { email: 'expired@example.com' } }],
      quotas: {},
    });
    StudioApi.refreshQuotas = async () => ({
      expired: { accountId: 'expired', email: 'expired@example.com', success: false, skipped: true, fetchedAt: 0, groupCount: 0, modelCount: 0, isForbidden: false },
    });
    await useAccountStore.getState().refreshQuotas();
    assert.equal(getQuotasCalls, 1);
    assert.equal(getAccountsCalls, 1);
    assert.equal(useAccountStore.getState().quotaRefreshFailures.expired, undefined);
  } finally {
    StudioApi.refreshQuotas = origRefreshQuotas;
    StudioApi.getQuotas = origGetQuotas;
    StudioApi.getAccounts = origGetAccounts;
  }
});

test('批量检测跳过已封禁账号，不显示等待其他账号的刷新动画', async () => {
  const batch = deferred();
  const accounts = [{ id: 'a', status: 'ACTIVE' }, { id: 'b', status: 'ERROR', last_error_message: 'TOS_VIOLATION' }];
  const state = useAccountStore.getState;
  useAccountStore.setState({ accounts, quotas: {} });
  StudioApi.refreshQuotas = () => batch.promise;
  StudioApi.getAccounts = async () => accounts;
  StudioApi.getQuotas = async () => ({});
  const refresh = state().refreshQuotas(true);
  const busy = [...state().refreshingAccountIds];
  batch.resolve({ a: { accountId: 'a', success: true }, b: { accountId: 'b', skipped: true } });
  await refresh;
  assert.deepEqual(busy, ['a']);
});

test('服务检测可用后，即使没有解封标记和事件，卡片也立即清除旧限制', async () => {
  const account = { id: 'a', status: 'ACTIVE' };
  const old = { accountId: 'a', fetchedAt: 1, isForbidden: true, errorMessage: 'VALIDATION_REQUIRED' };
  const state = useAccountStore.getState;
  useAccountStore.setState({
    accounts: [account], quotas: { a: old },
    quotaRefreshStates: { a: { accountId: 'a', isRefreshing: true } },
  });
  StudioApi.getQuotaRefreshStates = async () => ({ a: { accountId: 'a', isRefreshing: false } });
  StudioApi.checkAccountAvailability = async () => ({ accountId: 'a', status: 'available', checkedAt: 3 });
  StudioApi.getQuotas = async () => ({ a: { accountId: 'a', fetchedAt: 2, isForbidden: false } });
  StudioApi.getAccounts = async () => [account];
  await state().checkAccountAvailability('a');
  assert.equal(state().quotaRefreshStates.a.isRefreshing, false);
  assert.equal(resolveAccountAnomaly(toUiModel(state().accounts[0]), state().quotas.a, ZH_DICT)?.kind, undefined);
});

test('探测完成后的回读不能复用探测前的请求，旧请求晚到也不能覆盖新状态', async () => {
  const pending = deferred();
  const account = { id: 'a', status: 'ACTIVE' };
  const old = { accountId: 'a', fetchedAt: 1, isForbidden: false };
  const latest = { ...old, isForbidden: true, errorMessage: 'TOS_VIOLATION' };
  const state = useAccountStore.getState;
  useAccountStore.setState({ accounts: [account], quotas: { a: old } });
  let reads = 0;
  StudioApi.getQuotas = async () => ++reads === 1 ? pending.promise : { a: latest };
  StudioApi.getAccounts = async () => [{ ...account, status: 'ERROR', last_error_message: latest.errorMessage }];
  StudioApi.checkAccountAvailability = async () => ({ accountId: 'a', status: 'suspended', checkedAt: 2 });
  const prior = state().fetchQuotas();
  await Promise.resolve();
  const check = state().checkAccountAvailability('a');
  await new Promise((resolve) => setImmediate(resolve));
  const visible = state().quotas.a.isForbidden;
  pending.resolve({ a: old });
  await Promise.all([prior, check]);
  assert.equal(visible, true, '旧请求未返回时就应看到封禁状态');
  assert.equal(state().quotas.a.isForbidden, true);
  assert.equal(reads, 2);
});

test('另一账号更新列表不能阻止单号探测后同步已恢复的账号', async () => {
  const state = useAccountStore.getState;
  const account = { id: 'a', status: 'ACTIVE' };
  const previous = { ...account, status: 'ERROR', last_error_message: 'TOS_VIOLATION' };
  useAccountStore.setState({ accounts: [previous], quotas: { a: { accountId: 'a', isForbidden: true, fetchedAt: 1 } } });
  StudioApi.refreshAccountQuota = async () => {
    state().applyAccountList([previous, { id: 'b', status: 'ACTIVE' }]);
    return { accountId: 'a', success: true, probeStatus: 'available', fetchedAt: 2 };
  };
  StudioApi.getQuotas = async () => ({ a: { accountId: 'a', fetchedAt: 2, isForbidden: false } });
  StudioApi.getAccounts = async () => [account, { id: 'b', status: 'ACTIVE' }];
  await state().refreshAccountQuota('a', true);
  assert.equal(resolveAccountAnomaly(toUiModel(state().accounts[0]), state().quotas.a, ZH_DICT)?.kind, undefined);
});

test('useAccountStore forwards checkAvailability option and deduplicates availability checks', async () => {
  const origRefreshQuotas = StudioApi.refreshQuotas;
  const origRefreshAccountQuota = StudioApi.refreshAccountQuota;
  const origCheckAccountAvailability = StudioApi.checkAccountAvailability;
  const origGetQuotas = StudioApi.getQuotas;
  const origGetAccounts = StudioApi.getAccounts;

  useAccountStore.getState().resetRuntime();
  useAccountStore.setState({
    accounts: [{ id: 'acc-1', status: 'ACTIVE', profile: { email: 'a1@example.com' } }],
    quotas: {},
    quotaRefreshFailures: {},
  });

  try {
    let getQuotasCalls = 0;
    let getAccountsCalls = 0;
    StudioApi.getQuotas = async () => {
      getQuotasCalls += 1;
      return {};
    };
    StudioApi.getAccounts = async () => {
      getAccountsCalls += 1;
      return [];
    };

    // 1. 普通批量刷新进行中时，带 checkAvailability=true 的批量刷新不被吞掉，等待后独立发起
    const plainGate = deferred();
    const probeGate = deferred();
    const refreshBatchArgs = [];
    StudioApi.refreshQuotas = (checkAvailability) => {
      refreshBatchArgs.push(checkAvailability);
      return checkAvailability === true ? probeGate.promise : plainGate.promise;
    };
    const plainTask = useAccountStore.getState().refreshQuotas();
    const probeTask = useAccountStore.getState().refreshQuotas(true);
    assert.notEqual(plainTask, probeTask);
    await Promise.resolve();
    assert.deepEqual(refreshBatchArgs, [undefined]);
    plainGate.resolve({
      'acc-1': { accountId: 'acc-1', email: 'a1@example.com', success: true, fetchedAt: 1, groupCount: 0, modelCount: 0, isForbidden: false },
    });
    await plainTask;
    await new Promise((resolve) => setTimeout(resolve, 0));
    assert.deepEqual(refreshBatchArgs, [undefined, true]);
    probeGate.resolve({
      'acc-1': { accountId: 'acc-1', email: 'a1@example.com', success: true, fetchedAt: 2, groupCount: 0, modelCount: 0, isForbidden: true, probeExecuted: true, probeStatus: 'suspended' },
    });
    const probeResults = await probeTask;
    assert.equal(probeResults['acc-1'].probeStatus, 'suspended');

    // 2. 单号刷新透传布尔参数
    const singleArgs = [];
    StudioApi.refreshAccountQuota = async (id, checkAvailability) => {
      singleArgs.push([id, checkAvailability]);
      return { accountId: id, email: 'a1@example.com', success: true, fetchedAt: 3, groupCount: 0, modelCount: 0, isForbidden: false };
    };
    await useAccountStore.getState().refreshAccountQuota('acc-1', true);
    await useAccountStore.getState().refreshAccountQuota('acc-1', false);
    assert.deepEqual(singleArgs, [['acc-1', true], ['acc-1', false]]);

    // 3. checkAccountAvailability 同号去重并并入忙碌集合，完成后按状态同步刷新列表与快照
    const availGate = deferred();
    let availCalls = 0;
    StudioApi.checkAccountAvailability = () => {
      availCalls += 1;
      return availGate.promise;
    };
    const c1 = useAccountStore.getState().checkAccountAvailability('acc-1');
    const c2 = useAccountStore.getState().checkAccountAvailability('acc-1');
    assert.equal(c1, c2);
    await Promise.resolve();
    assert.equal(availCalls, 1);
    assert.equal(useAccountStore.getState().checkingAvailabilityAccountIds.has('acc-1'), true);
    assert.equal(useAccountStore.getState().refreshingAccountIds.has('acc-1'), true);

    const beforeQuotas = getQuotasCalls;
    const beforeAccounts = getAccountsCalls;
    availGate.resolve({
      accountId: 'acc-1',
      email: 'a1@example.com',
      status: 'suspended',
      checkedAt: 100,
    });
    const availRes = await c1;
    assert.equal(availRes.status, 'suspended');
    assert.equal(useAccountStore.getState().checkingAvailabilityAccountIds.has('acc-1'), false);
    assert.equal(useAccountStore.getState().refreshingAccountIds.has('acc-1'), false);
    assert.equal(getQuotasCalls, beforeQuotas + 1);
    assert.equal(getAccountsCalls, beforeAccounts + 1);
  } finally {
    StudioApi.refreshQuotas = origRefreshQuotas;
    StudioApi.refreshAccountQuota = origRefreshAccountQuota;
    StudioApi.checkAccountAvailability = origCheckAccountAvailability;
    StudioApi.getQuotas = origGetQuotas;
    StudioApi.getAccounts = origGetAccounts;
    useAccountStore.getState().resetRuntime();
  }
});

test('provider editor preserves headers, header_overrides and retry_delay_ms on save', async () => {
  const initialProvider = {
    id: 'prov-custom',
    name: 'Tenant Gateway',
    protocol: 'openai_chat_completions',
    base_url: 'https://api.example.com/v1',
    api_key: 'sk-existing',
    headers: { 'X-Tenant-Id': 'tenant-42' },
    header_overrides: { Authorization: 'Custom-Auth token' },
    connect_timeout_ms: 15000,
    request_timeout_ms: 120000,
    stream_idle_timeout_ms: 90000,
    max_retries: 2,
    retry_delay_ms: 2500,
    enabled: true,
  };
  const initialModel = {
    binding_id: 'bind-1',
    provider_config_id: 'prov-custom',
    provider_model_id: 'gpt-4o',
    display_name: 'GPT-4o',
    enabled: true,
    capabilities: {
      supports_vision: false,
      supports_tools: true,
      supports_reasoning: false,
      input_modalities: ['text'],
      output_modalities: ['text'],
    },
    token_limits: { context_window: 128000, output_token_limit: 16384 },
    reasoning_levels: [],
  };

  let savedProvider = null;
  let capturedSave = null;
  function Probe() {
    const editorProps = {
      initialProvider,
      initialModels: [initialModel],
      editingSingleModel: initialModel,
      onDismiss: () => {},
      onSave: async (provider) => {
        savedProvider = provider;
        return null;
      },
    };
    const form = useEditorDraft(editorProps);
    const catalog = useEditorDiscovery(editorProps, form);
    const save = useProviderSave(editorProps, form, catalog);
    capturedSave = save.handleFinalSave;
    return null;
  }

  renderToStaticMarkup(React.createElement(Probe));
  assert.equal(typeof capturedSave, 'function');
  await capturedSave();
  assert.ok(savedProvider, 'expected handleFinalSave to call onSave');
  assert.deepEqual(savedProvider.headers, { 'X-Tenant-Id': 'tenant-42' });
  assert.deepEqual(savedProvider.header_overrides, { Authorization: 'Custom-Auth token' });
  assert.equal(savedProvider.retry_delay_ms, 2500);
});

test('provider editor strips legacy custom headers on cross-origin probe and auth overrides on api key change', async () => {
  const initialProvider = {
    id: 'prov-sec',
    name: 'Secure Gateway',
    protocol: 'openai_chat_completions',
    base_url: 'https://old.example.com/v1',
    models_endpoint: 'https://old.example.com/v1/models',
    generate_endpoint: 'https://old.example.com/v1/chat/completions',
    api_key: 'sk-old',
    headers: { 'X-Tenant-Id': 'tenant-old', 'X-Api-Key': 'legacy-header-key' },
    header_overrides: { Authorization: 'Bearer sk-override-old', 'X-Custom': 'keep-me' },
    retry_delay_ms: 1500,
    enabled: true,
  };

  // 1. 跨源修改 models_endpoint 后拉取模型：旧 headers / header_overrides 绝不随探测请求发出。
  let fetchedCrossOrigin = null;
  StudioApi.fetchProviderModels = async (provider) => {
    fetchedCrossOrigin = provider;
    return { models: [] };
  };
  let runCrossOriginFetch = null;
  function CrossOriginProbe() {
    const editorProps = { initialProvider, initialModels: [], editingSingleModel: null, onDismiss: () => {}, onSave: async () => null };
    const form = useEditorDraft(editorProps);
    const catalog = useEditorDiscovery(editorProps, form);
    if (form.draft.apiKey !== 'sk-new') {
      form.patchDraft({ modelsEndpoint: 'https://new-host.example.net/v1/models', apiKey: 'sk-new' }, true);
    }
    runCrossOriginFetch = catalog.discovery.handleFetchModels;
    return null;
  }
  renderToStaticMarkup(React.createElement(CrossOriginProbe));
  await runCrossOriginFetch();
  assert.ok(fetchedCrossOrigin, 'expected fetchProviderModels to be called');
  assert.equal(fetchedCrossOrigin.headers, undefined);
  assert.equal(fetchedCrossOrigin.header_overrides, undefined);
  assert.equal(fetchedCrossOrigin.api_key, 'sk-new');

  // 2. 同源更换 API Key 后拉取模型：保留非鉴权业务头，剥离会覆盖新 Key 的旧鉴权头。
  let fetchedSameOriginNewKey = null;
  StudioApi.fetchProviderModels = async (provider) => {
    fetchedSameOriginNewKey = provider;
    return { models: [] };
  };
  let runSameOriginNewKeyFetch = null;
  function SameOriginNewKeyProbe() {
    const editorProps = { initialProvider, initialModels: [], editingSingleModel: null, onDismiss: () => {}, onSave: async () => null };
    const form = useEditorDraft(editorProps);
    const catalog = useEditorDiscovery(editorProps, form);
    if (form.apiKey !== 'sk-new') form.patchDraft({ apiKey: 'sk-new' }, true);
    runSameOriginNewKeyFetch = catalog.discovery.handleFetchModels;
    return null;
  }
  renderToStaticMarkup(React.createElement(SameOriginNewKeyProbe));
  await runSameOriginNewKeyFetch();
  assert.ok(fetchedSameOriginNewKey, 'expected same-origin fetchProviderModels to be called');
  assert.deepEqual(fetchedSameOriginNewKey.headers, { 'X-Tenant-Id': 'tenant-old' });
  assert.deepEqual(fetchedSameOriginNewKey.header_overrides, { 'X-Custom': 'keep-me' });
  assert.equal(fetchedSameOriginNewKey.api_key, 'sk-new');
});

test('provider editor binds service accounts to their mode and explicitly selected target', () => {
  const file = '/synthetic/provider-fixture.json'; // SSR: no file inspection effects run.
  const json = JSON.stringify({ type: 'service_account', client_email: 'fixture@example.invalid', private_key: 'synthetic' });
  const vertex = { id: 'p', name: 'P', protocol: 'gemini_generate_content', base_url: 'https://aiplatform.googleapis.com/v1', enabled: true };
  const other = { protocol: 'openai_chat_completions', baseUrl: 'https://provider.invalid/v1' };
  const draftPayloads = (initialProvider, patches, scopes = ['save', 'models', 'generate']) => {
    let result;
    function Probe() {
      const props = { initialProvider, initialModels: [], editingSingleModel: null, onDismiss() {}, async onSave() {} };
      const form = useEditorDraft(props);
      const editor = useEditorDiscovery(props, form);
      const step = React.useRef(0);
      if (step.current < patches.length) {
        const patch = patches[step.current++];
        if (typeof patch === 'function') patch(form, editor);
        else form.patchDraft(patch, true);
      } else result = scopes.map((scope) => {
        const p = editor.buildProviderPayload('P', true, scope);
        return [p.credentials_file, p.api_key, p.header_overrides?.Authorization];
      });
      return null;
    }
    renderToStaticMarkup(React.createElement(Probe));
    return result;
  };
  const saved = { ...vertex, credentials_file: file, header_overrides: { Authorization: 'fixture-override' } };
  const repeat = (row) => [row, row, row];
  const empty = [undefined, undefined, undefined];
  const original = [file, undefined, 'fixture-override'];
  assert.deepEqual(draftPayloads(saved, []), repeat(original));
  assert.deepEqual(draftPayloads(saved, [{ protocol: other.protocol }]), repeat(empty));
  assert.deepEqual(draftPayloads(saved, [other, { apiKey: 'current-key' }]), repeat([undefined, 'current-key', undefined]));
  assert.deepEqual(draftPayloads(saved, [{ vertexAuthMode: 'api_key' }]), repeat(empty));
  assert.deepEqual(draftPayloads({ ...vertex, api_key: json }, [other]), repeat(empty));
  assert.deepEqual(draftPayloads({ ...vertex, api_key: json }, [other, { apiKey: json }]), repeat([undefined, json, undefined]));
  const catalogChange = { modelsEndpoint: other.baseUrl + '/models' };
  const keyed = { ...vertex, api_key: 'saved-key' };
  assert.throws(() => draftPayloads(keyed, [catalogChange], ['models']), /重新指定凭据|credential/i);
  assert.deepEqual(draftPayloads(keyed, [catalogChange], ['generate']), [[undefined, 'saved-key', undefined]]);
  assert.throws(() => draftPayloads(keyed, [catalogChange], ['save']), /重新指定凭据|credentials/i);
  assert.throws(() => draftPayloads(saved, [catalogChange], ['save']), /重新指定凭据|credentials/i);
  assert.throws(() => draftPayloads(saved, [catalogChange], ['models']), /重新指定凭据|credential/i);
  assert.deepEqual(draftPayloads(saved, [catalogChange], ['generate']), [original]);
  const rebound = draftPayloads(saved, [catalogChange, (_, editor) => editor.gcpProps.onCredentialsFileChange(file)]);
  assert.deepEqual(rebound.map(([path]) => path), [file, file, file]);

  assert.deepEqual(draftPayloads({ ...saved, protocol: other.protocol, base_url: other.baseUrl }, []), repeat(original));
});

test('single-model edit saves via saveSingleProviderModel without re-submitting stale sibling bindings', async () => {
  const provider = { id: 'prov-1', name: 'P1', protocol: 'openai_chat_completions', base_url: 'https://p1.invalid', enabled: true };
  const bindA = { binding_id: 'bind-a', provider_config_id: 'prov-1', provider_model_id: 'model-a', display_name: 'Model A', enabled: true };
  const bindB = { binding_id: 'bind-b', provider_config_id: 'prov-1', provider_model_id: 'model-b', display_name: 'Model B', enabled: true };

  let fullSaveCalls = 0;
  let singleSavePayload = null;
  StudioApi.saveProviderWithBindings = async () => { fullSaveCalls++; };
  StudioApi.saveSingleProviderModel = async (...args) => { singleSavePayload = args; };
  StudioApi.getConfig = async () => null;

  let handleSave = null;
  function Probe() {
    const crud = useProviderCrudActions({
      activeConfig: null,
      providerModelBindings: [bindA, bindB],
      compressionPolicyAssignments: [],
      groupedOfficial: [],
      editingSingleModel: bindA,
      policyEditingTarget: null,
      setPolicyEditingTarget: () => {},
      setSelectedTabId: () => {},
      s: {},
      t: (key) => String(key),
    });
    handleSave = crud.handleSaveProvider;
    return null;
  }
  renderToStaticMarkup(React.createElement(Probe));
  const err = await handleSave(provider, [{ ...bindA, display_name: 'Model A v2' }]);
  assert.equal(err, null);
  assert.equal(fullSaveCalls, 0);
  assert.deepEqual(singleSavePayload, [{ ...bindA, display_name: 'Model A v2' }]);
});

test('failed model toggles do not pollute global config snapshot saved by theme change', async () => {
  const binding = {
    binding_id: 'bind-1',
    provider_config_id: 'prov-1',
    provider_model_id: 'deepseek-chat',
    display_name: 'DeepSeek Chat',
    enabled: true,
    capabilities: {},
    token_limits: {},
  };
  const variant = {
    variant_id: 'var-1',
    binding_id: 'bind-1',
    catalog_model_id: 'byok-deepseek-chat',
    runtime_model_id: 'byok-deepseek-chat',
    kind: 'DIRECT',
    enabled: true,
  };
  const baseCfg = {
    config_revision: 9,
    theme_mode: 'light',
    providers: [{ id: 'prov-1', name: 'P1', protocol: 'openai_chat_completions', base_url: 'https://p1.invalid', enabled: true }],
    provider_model_bindings: [binding],
    model_route_variants: [variant],
    disabled_official_catalog_model_ids: [],
    compression_policy_assignments: [],
  };
  useConfigStore.getState().applyConfig(baseCfg);

  StudioApi.toggleCustomModel = async () => { throw new Error('toggle custom failed'); };
  StudioApi.toggleOfficialModelGroup = async () => { throw new Error('toggle official failed'); };
  StudioApi.getConfig = async () => { throw new Error('reload failed'); };
  let savedPayload = null;
  StudioApi.saveConfig = async (cfg) => { savedPayload = cfg; };

  let toggleCustom = null;
  let toggleOfficial = null;
  function Probe() {
    const activeConfig = useConfigStore((state) => state.config);
    const crud = useProviderCrudActions({
      activeConfig,
      providerModelBindings: activeConfig?.provider_model_bindings || [],
      compressionPolicyAssignments: [],
      groupedOfficial: [],
      editingSingleModel: null,
      policyEditingTarget: null,
      setPolicyEditingTarget: () => {},
      setSelectedTabId: () => {},
      s: {},
      t: (key) => String(key),
    });
    const catalog = useOfficialCatalogSource({
      activeConfig,
      accounts: [],
      hosts: [],
      hostsLoaded: true,
      isPrivacyMode: false,
      disabledCatalogModelIds: activeConfig?.disabled_official_catalog_model_ids || [],
      setOfficialTestSummaryText: () => {},
      s: {},
    });
    toggleCustom = crud.handleToggleCustomModel;
    toggleOfficial = catalog.handleToggleOfficialGroup;
    return null;
  }

  renderToStaticMarkup(React.createElement(Probe));
  await toggleCustom(binding);
  await toggleOfficial({
    baseName: 'Gemini Pro',
    baseItem: { catalogModelId: 'gemini-pro' },
    variants: [{ label: 'Default', model: { catalogModelId: 'gemini-pro' } }],
  });

  // 失败后保存主题：载荷里绑定、路由和官方禁用列表必须仍保持原已提交值。
  await useConfigStore.getState().patchAndSave({ theme_mode: 'dark' });
  assert.ok(savedPayload, 'expected theme save to call StudioApi.saveConfig');
  assert.equal(savedPayload.theme_mode, 'dark');
  assert.equal(savedPayload.config_revision, 9);
  assert.equal(savedPayload.provider_model_bindings[0].enabled, true);
  assert.equal(savedPayload.model_route_variants[0].enabled, true);
  assert.deepEqual(savedPayload.disabled_official_catalog_model_ids, []);
});

test('overview store syncs local Gemini API Key state from events and full fetches without partial clobbering', async () => {
  const store = useOverviewStore.getState;
  const baseHost = {
    type: 'app',
    name: 'Antigravity App',
    is_installed: true,
    is_running: true,
    integration_state: 'MANAGED',
    configuration_state: 'MANAGED',
    runtime_route_state: 'MANAGED',
    restart_required: false,
    passthrough_active: false,
    local_gemini_api_key_active: false,
    local_gemini_api_key_source: '',
    last_checked_at: 1000,
    pids: [101],
  };
  StudioApi.getHosts = async () => [baseHost];
  await store().fetchHosts();
  assert.equal(store().hosts[0].local_gemini_api_key_active, false);

  // 1. 事件推送激活状态
  store().handleHostStatusChanged({
    host_type: 'app',
    name: 'Antigravity App',
    is_installed: true,
    is_running: true,
    integration_state: 'MANAGED',
    local_gemini_api_key_active: true,
    local_gemini_api_key_source: 'credential',
    port: 8321,
  });
  assert.equal(store().hosts[0].local_gemini_api_key_active, true);
  assert.equal(store().hosts[0].local_gemini_api_key_source, 'credential');

  // 2. 不携带本地密钥字段的局部事件不得覆盖既有状态
  store().handleHostStatusChanged({
    host_type: 'app',
    name: 'Antigravity App',
    is_installed: true,
    is_running: true,
    integration_state: 'DIRECT',
    port: 8321,
  });
  assert.equal(store().hosts[0].integration_state, 'DIRECT');
  assert.equal(store().hosts[0].local_gemini_api_key_active, true);
  assert.equal(store().hosts[0].local_gemini_api_key_source, 'credential');

  // 3. 事件显式推送 false 时清空状态与来源
  store().handleHostStatusChanged({
    host_type: 'app',
    name: 'Antigravity App',
    is_installed: true,
    is_running: true,
    integration_state: 'MANAGED',
    local_gemini_api_key_active: false,
    port: 8321,
  });
  assert.equal(store().hosts[0].local_gemini_api_key_active, false);
  assert.equal(store().hosts[0].local_gemini_api_key_source, '');

  // 4. 全量拉取在 last_checked_at 不变但本地密钥字段变化时，hostEqual 必须识别变更
  StudioApi.getHosts = async () => [{
    ...baseHost,
    local_gemini_api_key_active: true,
    local_gemini_api_key_source: 'runtime',
  }];
  await store().fetchHosts();
  assert.equal(store().hosts[0].local_gemini_api_key_active, true);
  assert.equal(store().hosts[0].local_gemini_api_key_source, 'runtime');
});


test('gateway port ignores unrelated snapshots and repeated submits while the RPC commits the fallback port', async () => {
  const pending = deferred();
  const calls = [];
  const cfg = { go_proxy_port: 8321 };
  useConfigStore.setState({ config: cfg });
  StudioApi.restartProxy = (port) => { calls.push(port); return pending.promise; };
  StudioApi.saveConfig = async () => { calls.push('save'); };
  StudioApi.getConfig = async () => { calls.push('read'); return cfg; };
  let gateway;
  function Port({ config }) {
    gateway = useGatewayPort(config);
    return null;
  }
  await renderHook(Port, { config: cfg });
  await act(() => gateway.setProxyPort(9000));
  await renderHook(Port, { config: { ...cfg, developer_mode: true } });
  assert.equal(gateway.proxyPort, 9000);
  let submitted;
  await act(() => {
    submitted = gateway.handleRestartProxy();
    void gateway.handleRestartProxy();
  });
  assert.deepEqual(calls, [9000]);
  assert.equal(gateway.isRestartingProxy, true);
  await act(async () => {
    useConfigStore.setState({ config: { ...cfg, go_proxy_port: 9001 } });
    pending.resolve(9001);
    await submitted;
  });
  assert.equal(gateway.proxyPort, 9001);
  assert.equal(gateway.isRestartingProxy, false);
  assert.deepEqual(calls, [9000], 'no second save or reload after receiving the configuration event');
  useNotificationStore.getState().reset();
});

test('auto mode only reports an environment proxy when it is effective for the target', () => {
  const endpoint = { protocol: 'http', host: 'proxy.invalid', port: 8080 };
  const render = (effective_proxies) => renderToStaticMarkup(React.createElement(OutboundProxyStatusBar, {
    draft: { mode: 'auto', host: '', port: 0, protocol: 'http' },
    inspection: { environment_proxy: endpoint, system_proxies: [], effective_proxies },
  }));
  assert.doesNotMatch(render([]), /proxy\.invalid/);
  assert.match(render([endpoint]), /proxy\.invalid:8080/);
});

test('outbound drafts survive unrelated snapshots and stale probes cannot overwrite a new route', async () => {
  const first = deferred();
  const pending = deferred();
  const latest = { system_proxies: [], effective_proxies: [] };
  let ui;
  let reads = 0;
  StudioApi.inspectOutboundProxy = async () => ++reads === 1 ? first.promise : latest;
  StudioApi.testOutboundProxy = () => pending.promise;
  function Probe({ activeConfig }) {
    ui = useOutboundProxySettings({ activeConfig, onRefresh() {} });
    return null;
  }
  const proxy = { mode: 'manual', host: 'proxy.invalid', port: 8080, protocol: 'http' };
  await renderHook(Probe, { activeConfig: { outbound_proxy: proxy } });
  const original = ui.savedOutboundConfig;
  await renderHook(Probe, { activeConfig: { outbound_proxy: { ...proxy }, developer_mode: true } });
  assert.equal(ui.savedOutboundConfig, original);
  assert.equal(reads, 1);

  let probe;
  await act(() => { probe = ui.handleTestOutboundProxy(original); });
  assert.equal(ui.isTestingOutbound, true);
  await renderHook(Probe, { activeConfig: { outbound_proxy: { ...proxy, port: 9000 } } });
  await act(async () => {
    first.resolve({ system_proxies: [proxy] });
    pending.resolve({ success: true });
    await probe;
  });
  assert.equal(ui.outboundInspection, latest);
  assert.equal(ui.outboundTestResult, null);
  assert.equal(ui.isTestingOutbound, false);
});

test('account egress ignores superseded probes after proxy authentication changes or removal', async () => {
  const probe = useEgressRegionStore.getState;
  const account = (password) => ({ id: 'account-a', proxy_config: {
    enabled: true, protocol: 'http', host: 'proxy.example.invalid', port: 8080, username: 'user', password,
  } });
  const region = (region_code) => ({ 'account-a': { region_code, country_name: region_code, checked_at: 1 } });
  const old = deferred();
  const next = deferred();
  const last = deferred();
  const requests = [old, next, last];
  const received = [];
  StudioApi.detectAccountProxyEgressRegions = (configs) => {
    received.push(configs['account-a'].password);
    return requests.shift().promise;
  };

  useAccountStore.setState({ accounts: [account('old')] });
  const first = probe().detectAccountProxyEgress();
  assert.equal(probe().detectAccountProxyEgress(), first);
  useAccountStore.setState({ accounts: [account('new')] });
  const second = probe().detectAccountProxyEgress();
  assert.deepEqual(received, ['old', 'new']);
  next.resolve(region('JP'));
  await second;
  old.resolve(region('US'));
  await first;
  assert.equal(probe().accountEgressById['account-a'].result.region_code, 'JP');

  const third = probe().detectAccountProxyEgress();
  useAccountStore.setState({ accounts: [] });
  await probe().detectAccountProxyEgress();
  last.resolve(region('JP'));
  await third;
  assert.deepEqual(probe().accountEgressById, {});
  assert.equal(probe().isDetectingAccounts, false);
});

test('global egress probes again after completion and clears a stale country when refresh fails', async () => {
  const probe = useEgressRegionStore.getState;
  const firstResult = deferred();
  let calls = 0;
  StudioApi.detectGlobalEgressRegion = () => {
    calls++;
    return firstResult.promise;
  };
  const first = probe().detectGlobalEgress();
  assert.equal(probe().detectGlobalEgress(), first);
  assert.equal(calls, 1);
  firstResult.resolve({ region_code: 'US', country_name: 'United States', checked_at: 1 });
  await first;
  assert.equal(probe().globalEgress.region_code, 'US');

  StudioApi.detectGlobalEgressRegion = async () => {
    calls++;
    throw new Error('offline');
  };
  await probe().detectGlobalEgress();
  assert.equal(calls, 2);
  assert.equal(probe().globalEgress, null);
  assert.equal(probe().isDetectingGlobal, false);
});

test('network status separates the public IP region from the Google Terms country', () => {
  const current = {
    status: 'region_mismatch', public_region_code: 'US', region_status: 'unlisted',
    egress: { region_code: 'CN', country_name: 'China' },
    gateway_ok: true, antigravity_status: 'reachable', antigravity_latency_ms: 498,
  };
  const render = (status) => renderToStaticMarkup(React.createElement(NetworkMetricsCard, { current: status }));
  assert.match(render(current), /Cloudflare.*\(US\).*Google.*\(CN\)/);
  for (const dict of [ZH_DICT, EN_DICT]) {
    assert.equal(resolveOverallVisual(current, dict).label, dict.sidebarNetworkRegionMismatch);
  }
  const noIP = render({ ...current, public_region_code: undefined, status: 'restricted' });
  assert.equal(noIP.match(/\(CN\)/g)?.length, 1, 'Terms country must not fill the public IP row');
});

test('侧栏异常时按完成时间复查，展开立即检测，隐藏或恢复后停表', async () => {
  const originalDocument = globalThis.document;
  const originalNow = Date.now;
  const doc = Object.assign(new EventTarget(), { visibilityState: 'visible' });
  const timers = new Map();
  const pending = deferred();
  let clock = 100_000, calls = 0, nextTimer = 0, button;
  const down = { status: 'unavailable', gateway_ok: false, antigravity_status: 'reachable', checked_at: clock };
  const healthy = { status: 'available', gateway_ok: true, antigravity_status: 'reachable' };
  const net = useNetworkStatusStore.getState;
  function Probe({ isCollapsed }) {
    window.addEventListener = window.removeEventListener = () => {};
    window.setTimeout = (run, delay) => { timers.set(++nextTimer, { run, delay }); return nextTimer; };
    window.clearTimeout = (id) => timers.delete(id);
    button = SidebarNetworkBeacon({ isCollapsed, onOpenNetworkSettings: () => {} }).props.children[0].props;
    return null;
  }
  const delays = () => [...timers.values()].map(timer => timer.delay);
  const toggle = () => act(async () => { button.onToggle(); });
  const visibility = (state) => act(async () => {
    doc.visibilityState = state;
    doc.dispatchEvent(new Event('visibilitychange'));
  });
  try {
    Date.now = () => clock;
    globalThis.document = doc;
    useEgressRegionStore.setState({ antigravityRegions: { countries: ['United States'] } });
    useNetworkStatusStore.setState({ current: down, lastProbedAt: clock, diagnosis: { status: 'ok', checked_at: clock - 1 } });
    StudioApi.probeCurrentNetwork = () => { calls++; return pending.promise; };
    await renderHook(Probe, { isCollapsed: true });
    assert.deepEqual(delays(), [10_000]);
    assert.equal(resolveOverallVisual(down, ZH_DICT).label, ZH_DICT.sidebarNetworkPillGatewayDown);
    await toggle();
    assert.equal(calls, 1, 'opening bypasses the automatic cooldown');
    assert.deepEqual(delays(), []);
    await toggle();
    await renderHook(Probe, { isCollapsed: false });
    await toggle();
    assert.equal(calls, 1, 'reopening joins the in-flight request');
    clock += 3000;
    await act(async () => pending.resolve({ ...down, checked_at: clock }));
    assert.equal(net().diagnosis, null);
    assert.deepEqual(delays(), [10_000]);
    await toggle();
    assert.equal(calls, 1, 'closing never triggers a probe');
    await visibility('hidden');
    assert.deepEqual(delays(), []);
    clock += 4000;
    await visibility('visible');
    assert.deepEqual(delays(), [6000]);
    StudioApi.probeCurrentNetwork = async () => { calls++; return { ...healthy, checked_at: clock }; };
    clock += 6000;
    await act(async () => { await [...timers.values()][0].run(); });
    assert.equal(calls, 2);
    assert.equal(net().current.status, 'available');
    assert.deepEqual(delays(), []);
    await toggle();
    assert.equal(calls, 3, 'expanded sidebar triggers a fresh check');
    assert.deepEqual(delays(), []);
  } finally {
    await renderHook(() => null);
    Date.now = originalNow;
    globalThis.document = originalDocument;
  }
});

test('网络检测失败会重试，限流和地区提示降低频率，恢复后丢弃迟到的失败体检', async () => {
  const net = useNetworkStatusStore.getState;
  const diagnosis = deferred();
  StudioApi.diagnoseNetwork = () => diagnosis.promise;
  StudioApi.getAntigravityRegions = async () => ({ countries: [] });
  StudioApi.probeCurrentNetwork = async () => { throw new Error('probe timeout'); };
  await net().probeCurrentNetwork();
  assert.equal(networkRetryIntervalMs(net()), 10_000);
  for (const status of ['degraded', 'region_mismatch', 'restricted']) {
    assert.equal(networkRetryIntervalMs({ current: { status } }), 60_000);
  }
  const late = net().runDiagnosis({ silent: true });
  StudioApi.probeCurrentNetwork = async () => ({ status: 'available', gateway_ok: true, antigravity_status: 'reachable', checked_at: 200 });
  await net().probeCurrentNetwork({ force: true });
  diagnosis.resolve({ status: 'fail', issue: 'gateway_down', checked_at: 210 });
  await late;
  assert.equal(networkRetryIntervalMs(net()), 0);
  assert.equal(net().diagnosis, null);
  assert.equal(net().isDiagnosing, false);
});

test('network status ignores a late probe and diagnosis after the proxy changes', async () => {
  const net = useNetworkStatusStore.getState;
  const old = deferred();
  const next = deferred();
  const oldDiagnosis = deferred();
  StudioApi.getAntigravityRegions = async () => ({ countries: ['United States'], checked_at: 1 });
  StudioApi.diagnoseNetwork = () => oldDiagnosis.promise;
  StudioApi.probeCurrentNetwork = () => old.promise;
  const before = net().probeCurrentNetwork();
  const diagnosis = net().runDiagnosis({ silent: true });
  StudioApi.probeCurrentNetwork = () => next.promise;
  const after = net().probeCurrentNetwork({ routeChanged: true });
  assert.notEqual(after, before);
  assert.equal(net().probeCurrentNetwork(), after);
  next.resolve({ status: 'available', public_region_code: 'US', checked_at: 2 });
  await after;
  old.resolve({ status: 'restricted', public_region_code: 'CN', checked_at: 1 });
  oldDiagnosis.resolve({ status: 'ok', issue: 'proxy_ready', checked_at: 1 });
  await Promise.all([before, diagnosis]);
  assert.equal(net().current.public_region_code, 'US');
  assert.equal(net().diagnosis, null);
  assert.equal(net().isDiagnosing, false);
  assert.equal(net().isProbing, false);
});

test('network status store honors probe cooldown, auto-diagnoses when unavailable, and clears stale diagnosis on recovery', async () => {
  const net = useNetworkStatusStore.getState;
  let probeCalls = 0;
  let diagCalls = 0;

  StudioApi.getAntigravityRegions = async () => ({ countries: ['United States'], checked_at: 100 });
  StudioApi.explainNetworkDiagnosis = async () => '';
  StudioApi.diagnoseNetwork = async () => {
    diagCalls++;
    return {
      status: 'fail',
      issue: 'no_outbound',
      checks: [{ id: 'direct_tls', status: 'fail', latency_ms: 120, detail: 'timeout' }],
      checked_at: 1000,
    };
  };
  StudioApi.probeCurrentNetwork = async () => {
    probeCalls++;
    return {
      status: 'unavailable',
      antigravity_status: 'unreachable',
      antigravity_latency_ms: 0,
      antigravity_error: 'timeout',
      region_status: 'unknown',
      outbound_endpoint: 'http://127.0.0.1:7890',
      proxy_mode: 'auto',
      gateway_ok: true,
      checked_at: 900,
    };
  };

  await net().probeCurrentNetwork({ autoDiagnoseOnFailure: true });
  await Promise.resolve();
  await Promise.resolve();
  assert.equal(probeCalls, 1);
  assert.equal(diagCalls, 1);
  assert.equal(net().diagnosis?.issue, 'no_outbound');

  // 冷却期内非强制触发不重复探测
  await net().probeCurrentNetwork({ autoDiagnoseOnFailure: true });
  assert.equal(probeCalls, 1);

  // 强制重测恢复可用后，应自动清除早于本次检测的旧失败诊断
  StudioApi.probeCurrentNetwork = async () => {
    probeCalls++;
    return {
      status: 'available',
      antigravity_status: 'reachable',
      antigravity_latency_ms: 132,
      egress: { region_code: 'US', country_name: 'United States', checked_at: 2000 },
      region_status: 'listed',
      outbound_endpoint: 'http://127.0.0.1:7890',
      proxy_mode: 'auto',
      gateway_ok: true,
      checked_at: 2000,
    };
  };
  await net().probeCurrentNetwork({ force: true, autoDiagnoseOnFailure: true });
  assert.equal(probeCalls, 2);
  assert.equal(net().current?.status, 'available');
  assert.equal(net().diagnosis, null);
});

test('every network diagnosis issue resolves non-empty localized copy and marks direct TLS bypassed when proxy succeeds', () => {
  const issues = [
    ['', 'ok'],
    ['system_dns_intercepted', 'fail'],
    ['dns_misconfigured', 'fail'],
    ['proxy_ready', 'ok'],
    ['proxy_rate_limited', 'warn'],
    ['proxy_unreachable', 'fail'],
    ['needs_proxy', 'warn'],
    ['no_outbound', 'fail'],
    ['gateway_down', 'fail'],
  ];
  for (const [issue, status] of issues) {
    for (const dict of [ZH_DICT, EN_DICT]) {
      const view = resolveDiagnosisConclusion({ issue, status, checks: [], checked_at: 1 }, dict);
      assert.ok(view.title.trim().length > 0, `empty title for ${issue}`);
      assert.ok(view.advice.trim().length > 0, `empty advice for ${issue}`);
    }
  }
  const proxyOkDiag = {
    issue: 'proxy_ready',
    status: 'ok',
    checks: [
      { id: 'direct_tls', status: 'fail', latency_ms: 4000, detail: 'timeout' },
      { id: 'proxy_outbound', status: 'ok', latency_ms: 140 },
    ],
    checked_at: 1,
  };
  assert.equal(isDirectBypassedByProxy(proxyOkDiag, proxyOkDiag.checks[0]), true);
  assert.equal(isDirectBypassedByProxy(proxyOkDiag, proxyOkDiag.checks[1]), false);
});
