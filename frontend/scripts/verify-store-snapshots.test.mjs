import assert from 'node:assert/strict';
import { afterEach, test } from 'bun:test';
import { StudioApi } from '../src/ipc/bindings.ts';
import { StudioService, events } from '../src/mygo.ts';
import { StudioEvents } from '../src/ipc/events.ts';
import { useModelStore } from '../src/stores/useModelStore.ts';
import { useAccountStore } from '../src/stores/useAccountStore.ts';
import { useOverviewStore } from '../src/stores/useOverviewStore.ts';

const originalApi = { ...StudioApi };
const originalService = { ...StudioService };
const stores = [useModelStore, useAccountStore, useOverviewStore];
const initialStates = stores.map((store) => store.getState());
afterEach(() => {
  Object.assign(StudioApi, originalApi);
  Object.assign(StudioService, originalService);
  stores.forEach((store, index) => store.setState(initialStates[index], true));
});

const deferred = () => {
  let resolve;
  const promise = new Promise((yes) => { resolve = yes; });
  return { promise, resolve };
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

test('config RPCs and events never roll back a newer revision or its JSON projection', async () => {
  const store = useModelStore.getState();
  const old = deferred();
  StudioApi.getConfig = () => old.promise;
  const read = store.fetchConfig();
  const committed = config(12, ['excluded']);
  store.applyConfig(committed);
  old.resolve(config(11));
  await read;
  store.applyConfig(config(10));
  store.applyConfig({}); // A failed native read's unversioned fallback is not a newer config.
  assert.equal(useModelStore.getState().config, committed);
  assert.deepEqual(JSON.parse(useModelStore.getState().rawJson), committed);

  StudioApi.getConfig = async () => config(13, ['excluded', 'second']);
  await store.fetchConfig();
  assert.equal(useModelStore.getState().config.config_revision, 13);
  store.patchConfig({ theme_mode: 'dark' });
  store.applyConfig(config(13, ['excluded', 'second']));
  assert.equal(useModelStore.getState().config.theme_mode, undefined);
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
  const store = useOverviewStore.getState();
  for (const apply of [
    (sessions) => store.setActiveSessions(sessions),
    (sessions) => store.setLatestEvent(sessions),
    (sessions) => store.setLatestEvent({ sessions }),
  ]) {
    for (const sessions of [[], [session('new')]]) {
      store.setActiveSessions(sessions);
      const old = deferred();
      StudioApi.getOverviewData = () => old.promise;
      const read = store.fetchOverviewData();
      apply(sessions);
      old.resolve({ hosts, topology_sessions: [session('old')] });
      await read;
      assert.deepEqual(useOverviewStore.getState().activeSessions.map((entry) => entry.account_id),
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
  assert.equal(useOverviewStore.getState().activeSessions[0].account_id, 'fresh');

  const old = deferred();
  StudioApi.getOverviewData = () => old.promise;
  const oldRead = store.fetchOverviewData();
  StudioApi.getOverviewData = async () => ({ hosts, topology_sessions: [session('latest')] });
  await store.fetchOverviewData();
  old.resolve({ hosts, topology_sessions: [session('old')] });
  await oldRead;
  assert.equal(useOverviewStore.getState().activeSessions[0].account_id, 'latest');
});

test('attribution-only events are not suppressed by the in-flight progress comparator', () => {
  const store = useOverviewStore.getState();
  const base = session('account');
  for (const [field, value] of Object.entries({
    account_id: 'different-id', is_official: false, is_relayed: true,
    requested_model_id: 'requested', runtime_model_id: 'gemini-4-argon-high',
    upstream_model_id: 'upstream', response_model_id: 'response', routing_strategy: 'ROUND_ROBIN',
    decision_reason: 'FALLBACK', host_account_email: 'host@example.invalid',
    provider_name: 'provider', status_code: 429, scheduling_group: 'gemini-argon',
  })) {
    store.setActiveSessions([base]);
    store.setActiveSessions([{ ...base, [field]: value }]);
    assert.equal(useOverviewStore.getState().activeSessions[0][field], value, field);
  }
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
