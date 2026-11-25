import assert from 'node:assert/strict';
import { afterEach, test } from 'bun:test';
import { StudioApi } from '../src/ipc/bindings.ts';
import { StudioService, events } from '../src/mygo.ts';
import { StudioEvents } from '../src/ipc/events.ts';
import { useConfigStore } from '../src/stores/useConfigStore.ts';
import { useModelStore } from '../src/stores/useModelStore.ts';
import { useAccountStore, isSameAccountRecord } from '../src/stores/useAccountStore.ts';
import { useOverviewStore } from '../src/stores/useOverviewStore.ts';
import { useInFlightSessionStore } from '../src/stores/useInFlightSessionStore.ts';
import { useHostCdpStore, bindHostCdpEvents } from '../src/stores/useHostCdpStore.ts';

const originalApi = { ...StudioApi };
const originalService = { ...StudioService };
const stores = [useConfigStore, useModelStore, useAccountStore, useOverviewStore, useInFlightSessionStore, useHostCdpStore];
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
  await assert.rejects(store().refreshOfficialCatalog(), /not confirmed/);
  store().suspendCatalog(false);
  old.resolve(catalog('a'));
  await assert.rejects(read, /source changed/);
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
    const rejected = assert.rejects(oldRead, /superseded/);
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
  const rejected = assert.rejects(old, /source changed/);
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
  await read;
  store.applyConfig(config(10));
  store.applyConfig({}); // A failed native read's unversioned fallback is not a newer config.
  assert.equal(useConfigStore.getState().config, committed);

  StudioApi.getConfig = async () => config(13, ['excluded', 'second']);
  await store.fetchConfig();
  assert.equal(useConfigStore.getState().config.config_revision, 13);
  store.patchConfig({ theme_mode: 'dark' });
  store.applyConfig(config(13, ['excluded', 'second']));
  assert.equal(useConfigStore.getState().config.theme_mode, undefined);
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

  // 已有配置后真正切换来源账号，必须清空旧目录并递增版本。
  const prevVersion = useModelStore.getState().catalogVersion;
  useConfigStore.getState().applyConfig({
    ...config(2),
    official_catalog_host: 'app',
    official_catalog_account_id: 'acc-2',
  });
  assert.equal(useModelStore.getState().officialCatalog, null);
  assert.equal(useModelStore.getState().catalogVersion, prevVersion + 1);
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
    provider_name: 'provider', status_code: 429, scheduling_group: 'gemini-argon',
  })) {
    inFlight.setActiveSessions([base]);
    inFlight.setActiveSessions([{ ...base, [field]: value }]);
    assert.equal(useInFlightSessionStore.getState().activeSessions[0][field], value, field);
  }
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
    await assert.rejects(refresh(), /StudioService\.GetHostActiveEmails: expected a host email map/);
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

test('bindHostCdpEvents binds CDP listeners cleanly and releases all subscriptions on cleanup', () => {
  const origStatusOn = StudioEvents.onHostCDPStatusChanged;
  const origHostOn = StudioEvents.onHostStatusChanged;
  const origConfigOn = StudioEvents.onConfigUpdated;
  const unbinds = { status: false, host: false, config: false };
  let onStatusCb, onConfigCb;
  StudioEvents.onHostCDPStatusChanged = (cb) => { onStatusCb = cb; return () => { unbinds.status = true; }; };
  StudioEvents.onHostStatusChanged = () => () => { unbinds.host = true; };
  StudioEvents.onConfigUpdated = (cb) => { onConfigCb = cb; return () => { unbinds.config = true; }; };
  try {
    const cleanup = bindHostCdpEvents();
    onStatusCb([{ host_type: 'app', debug_enabled: true, is_injected: false }]);
    assert.equal(useHostCdpStore.getState().statuses.length, 1);
    onConfigCb({ composer_hud: { enabled: true } });
    assert.equal(useHostCdpStore.getState().configLoaded, true);
    cleanup();
    assert.deepEqual(unbinds, { status: true, host: true, config: true });
  } finally {
    StudioEvents.onHostCDPStatusChanged = origStatusOn;
    StudioEvents.onHostStatusChanged = origHostOn;
    StudioEvents.onConfigUpdated = origConfigOn;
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
