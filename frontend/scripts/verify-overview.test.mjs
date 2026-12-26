import assert from 'node:assert/strict';
import { afterEach, test } from 'bun:test';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { StudioApi } from '../src/ipc/bindings.ts';
import { StudioService } from '../src/mygo.ts';
import { useThemeStore } from '../src/stores/useThemeStore.ts';
import { ZH_GLOBAL } from '../src/i18n/locales/zh-CN/global.ts';
import { EN_GLOBAL } from '../src/i18n/locales/en-US/global.ts';
import { useOverviewStore } from '../src/stores/useOverviewStore.ts';
import { useInFlightSessionStore } from '../src/stores/useInFlightSessionStore.ts';
import { useHostCdpStore } from '../src/stores/useHostCdpStore.ts';
import { useActivityViewStore } from '../src/stores/useActivityViewStore.ts';
import {
  HostComposerCdpDialogContent,
  HostComposerCdpHeaderControlView,
  HostComposerCdpPanelView,
} from '../src/components/host/HostComposerCdpPanel.tsx';
import { OptimizeModelSelector } from '../src/components/host/HostComposerCdpSections.tsx';
import {
  HostOptimizeSettingsDialogBody,
  buildOptimizeSettingsSummaryMeta,
} from '../src/components/host/HostOptimizeSettingsDialog.tsx';
import {
  DEFAULT_OPTIMIZE_PROMPT_ZH,
  OPTIMIZE_SCENE_PRESETS,
  isDefaultOptimizePromptText,
  isOptimizePresetActive,
  resolveEditableOptimizePrompt,
  serializeOptimizePromptForSave,
  toggleOptimizePresetInPrompt,
} from '../src/domain/host/optimizePresets.ts';
import {
  DEFAULT_OPTIMIZE_SHORTCUT,
  DISABLED_OPTIMIZE_SHORTCUT,
  captureOptimizeShortcutFromEvent,
  formatOptimizeShortcutTokens,
  normalizeOptimizeShortcut,
} from '../src/domain/host/optimizeShortcut.ts';
import {
  buildPetSummaryMeta,
  formatSpeedMultiplier,
  HostPetSettingRow,
  resolveStagePair,
  updateStagePairAt,
} from '../src/components/host/HostPetTuningPanel.tsx';
import { HostPetTuningDialogBody } from '../src/components/host/HostPetTuningDialog.tsx';
import { resolveActivePetPreviewModel } from '../src/components/host/HostPetPreviewStage.tsx';
import { HostPoolQuotaDialogBody } from '../src/components/host/HostPoolQuotaDialog.tsx';
import {
  normalizeComposerConfig,
  normalizePetSpeedScale,
  buildOptimizeModelChoices,
  resolveOrderedHostCdpStatuses,
  summarizeHostCdpOverview,
  supportsArgvDebugEnable,
} from '../src/domain/host/cdpLogic.ts';
import { OverviewTopologySection } from '../src/screens/Overview/components/OverviewTopologySection.tsx';
import { resolveHostTraffic } from '../src/domain/topology/hostTraffic.ts';
import { TopologyTickerBar } from '../src/screens/Overview/components/TopologyTickerBar.tsx';
import {
  advanceTickerQueue,
  createTickerQueueState,
  TICKER_IDLE_HOLD_MS,
  TICKER_MIN_DWELL_MS,
} from '../src/screens/Overview/hooks/useTickerQueue.ts';
import { TopologyLiveTickerStrip } from '../src/screens/Overview/components/TopologyLiveTickerStrip.tsx';
import { buildTickerAttributions } from '../src/domain/topology/tickerAttribution.ts';
import { HostChannelColumn } from '../src/screens/Overview/components/HostChannelColumn.tsx';
import { getCliUpgradeCommands, getCliLaunchCommand } from '../src/domain/topology/hostMeta.ts';
import { resolveModelBrand } from '../src/screens/Models/components/ModelBrand.tsx';
import { SessionCompactColumn } from '../src/screens/Overview/components/SessionCompactColumn.tsx';
import { aggregateByAccountAndModel, createTopologyAccountSelector, composeModelLabel, identityDisplayName, resolveLogModelLabel, HOST_OFFICIAL_URL, normalizeTopologySessions } from '../src/domain/topology/types.ts';
import { zhCN } from '../src/i18n/locales/zh-CN/index.ts';

test('拓扑只订阅官方会话的首个匹配账号，支持同邮箱切换和列表重排', () => {
  const a = { id: 'first', profile: { email: 'A@EXAMPLE.COM' } };
  const b = { id: 'second', profile: { email: 'a@example.com' } };
  const byok = { id: 'provider', profile: { email: 'vendor' } };
  const select = createTopologyAccountSelector([
    { isOfficial: true, accountEmailOrProvider: ' a@example.com ' },
    { isOfficial: false, accountEmailOrProvider: 'vendor' },
  ]);
  assert.deepEqual(select({ accounts: [a, byok, b] }), [a]);
  assert.deepEqual(select({ accounts: [byok, b, a] }), [b]);
  assert.deepEqual(select({ accounts: [byok] }), []);
});

test('会话卡片和调用信息保留目录档位的等价写法', () => {
  const name = 'GPT-6.2-Astra (Extra High)';
  for (const [level, label, expected] of [['x_high', 'X-High', name], ['high', 'High', 'GPT-6.2-Astra (High)']]) {
    assert.equal(composeModelLabel(name, label), expected);
    assert.equal(identityDisplayName({ display_name: name, reasoning_profile: { level } }), expected);
  }
});

test('历史身份保留已记录的名称和实际档位，隐藏内部路由与占位符', () => {
  const archived = 'byok-previous-slot-deadbeef';
  const label = (identity) => resolveLogModelLabel({ model_identity_json: JSON.stringify(identity) });
  assert.equal(label({ requestedModelId: archived, upstreamModelId: 'GPT-6.2-Astra',
    reasoningProfile: { level: 'x_high' } }), 'GPT-6.2-Astra (X-High)');
  assert.equal(label({ displayName: '基础名', detailedDisplayName: '目录名 (High)',
    reasoningProfile: { level: 'low' } }), '目录名 (Low)');
  assert.equal(label({ display_name: 'GPT (High)', reasoning_profile: { level: 'off' } }), 'GPT');
  assert.equal(label({ display_name: 'GPT', reasoning_profile: { level: 'off' } }), 'GPT');
  assert.equal(label({ display_name: 'GPT (Off)', reasoning_profile: { level: 'off' } }), 'GPT (Off)');
  assert.equal(label({ requested_model_id: 'MODEL_PLACEHOLDER_20', runtime_model_id: 'internal_task',
    reasoning_profile: { level: 'high' } }), '');
  const [session] = normalizeTopologySessions([{ request_id: 'req', model_name: archived,
    upstream_model_id: 'GPT-6.2-Astra', inference_tier: 'high' }], () => 0);
  assert.equal(buildTickerAttributions([session], [], 'zh-CN', false)[0].displayModel, 'GPT-6.2-Astra (High)');
});

import { useHostOperations } from '../src/screens/Overview/hooks/useOverviewHostControls.ts';
import { useNotificationStore } from '../src/stores/useNotificationStore.ts';
import { currentMessage } from '../src/i18n/index.ts';
import { translateMessage, ZH_DICT } from '../src/i18n/lookup.ts';

const originalApi = { ...StudioApi };
const originalService = { ...StudioService };
const initialState = useOverviewStore.getState();
const initialInFlightState = useInFlightSessionStore.getState();
const initialHostCdpState = useHostCdpStore.getState();
const initialActivityViewState = useActivityViewStore.getState();
afterEach(() => {
  Object.assign(StudioApi, originalApi);
  Object.assign(StudioService, originalService);
  useOverviewStore.setState(initialState, true);
  useInFlightSessionStore.setState(initialInFlightState, true);
  useHostCdpStore.setState(initialHostCdpState, true);
  useActivityViewStore.setState(initialActivityViewState, true);
});

const deferred = () => {
  let resolve, reject;
  const promise = new Promise((yes, no) => { resolve = yes; reject = no; });
  return { promise, resolve, reject };
};
const log = (id, patch = {}) => ({
  id, timestamp: 1000, status_code: 200, duration_ms: 1200,
  model_id: null, model_identity_json: null, extra_metadata_json: null,
  client_source: 'Antigravity CLI', routed_account_email: 'review@example.test',
  routing_strategy: 'STICKY_SESSION', is_official_passthrough: true,
  ...patch,
});

const installedHosts = ['app', 'extension', 'cli', 'ide'].map((type) => ({
  type, is_installed: true, is_running: false, integration_state: 'DIRECT',
}));

function renderHosts(hosts, state = {}, language = 'zh-CN', { sessions = [], ...props } = {}) {
  // React SSR reads Zustand's initial snapshots, not its current client state.
  const overviewSnapshot = useOverviewStore.getInitialState();
  const previousOverview = { ...overviewSnapshot };
  const themeSnapshot = useThemeStore.getInitialState();
  const previousLanguage = themeSnapshot.language;
  Object.assign(overviewSnapshot, state);
  themeSnapshot.language = language;
  try {
    return renderToStaticMarkup(React.createElement(HostChannelColumn, {
      traffic: resolveHostTraffic(hosts, sessions), actualPort: 8321, isDark: false,
      onToggleProxy() {}, onControlHost() {}, onRefreshHost() {}, onConfigurePath() {}, onAnchorPositioned() {},
      ...props,
    }));
  } finally {
    Object.assign(overviewSnapshot, previousOverview);
    themeSnapshot.language = previousLanguage;
  }
}

test('host APIs preserve RPC errors and reject missing or empty results, not confirmed uninstalled hosts', async () => {
  const failure = new Error('mygo: runtime not found');
  for (const method of ['getHosts', 'refreshHosts']) {
    StudioService[method] = async () => { throw failure; };
    await assert.rejects(StudioApi[method](), (error) => error === failure);
    for (const value of [null, undefined, [], {}]) {
      StudioService[method] = async () => value;
      const rpc = method === 'getHosts' ? 'StudioService.GetHosts' : 'StudioService.RefreshHosts';
      const received = value === null ? 'null' : Array.isArray(value) ? '[]' : typeof value;
      await assert.rejects(StudioApi[method](), { message: currentMessage('ipcHostStatusMissing', { method: rpc, value: received }) });
    }
    const uninstalled = installedHosts.map((host) => ({ ...host, is_installed: false }));
    StudioService[method] = async () => uninstalled;
    assert.deepEqual(await StudioApi[method](), uninstalled);
  }
  StudioService.getOverviewData = async () => { throw failure; };
  await assert.rejects(StudioApi.getOverviewData(), (error) => error === failure);
});

test('host failures resolve safely, retain successful hosts, and clear the diagnostic on recovery', async () => {
  const store = useOverviewStore.getState();
  StudioService.getHosts = async () => { throw new Error('bridge unavailable'); };
  assert.equal(await store.fetchHosts(), 'bridge unavailable');
  assert.deepEqual(useOverviewStore.getState().hosts, []);
  assert.equal(useOverviewStore.getState().hostsLoaded, true);
  assert.equal(useOverviewStore.getState().hostsError, 'bridge unavailable');

  StudioService.getHosts = async () => installedHosts;
  assert.equal(await store.fetchHosts(), null);
  assert.equal(useOverviewStore.getState().hostsError, null);
  for (const value of [null, []]) {
    StudioService.refreshHosts = async () => value;
    assert.match(await store.fetchHosts(true), /StudioService.RefreshHosts/);
    assert.deepEqual(useOverviewStore.getState().hosts, installedHosts);
    assert.equal(useOverviewStore.getState().hostsLoaded, true);
  }
  StudioService.refreshHosts = async () => installedHosts;
  assert.equal(await store.fetchHosts(true), null);
  assert.equal(useOverviewStore.getState().hostsError, null);
});

test('overview errors retain hosts and invalid host payloads do not block session updates', async () => {
  useOverviewStore.setState({ hosts: installedHosts, hostsLoaded: true });
  const store = useOverviewStore.getState();
  for (const hosts of [null, undefined, []]) {
    StudioService.getOverviewData = async () => ({ hosts, topology_sessions: [{ id: 'live', source_type: 'cli' }] });
    await store.fetchOverviewData();
    assert.deepEqual(useOverviewStore.getState().hosts, installedHosts);
    assert.match(useOverviewStore.getState().hostsError, /GetOverviewData.hosts/);
    assert.equal(useInFlightSessionStore.getState().activeSessions[0].id, 'live');
  }
  StudioService.getOverviewData = async () => { throw new Error('overview bridge error'); };
  await store.fetchOverviewData();
  assert.equal(useOverviewStore.getState().hostsError, 'overview bridge error');
  assert.deepEqual(useOverviewStore.getState().hosts, installedHosts);
  StudioService.getOverviewData = async () => null;
  await store.fetchOverviewData();
  assert.equal(useOverviewStore.getState().hostsError, currentMessage('ipcOverviewEmpty'));
  StudioService.getOverviewData = async () => ({ hosts: installedHosts });
  await store.fetchOverviewData();
  assert.equal(useOverviewStore.getState().hostsError, null);
});

test('a late summary cannot overwrite the latest summary or trigger another overview read', async () => {
  const store = useOverviewStore.getState();
  const oldSummary = deferred();
  let overviewReads = 0;
  StudioApi.getOverviewData = async () => { overviewReads++; return { hosts: installedHosts }; };
  StudioApi.getSummary = () => oldSummary.promise;
  const pending = store.fetchSummary();

  StudioApi.getSummary = async () => ({ total_requests: 2 });
  await store.fetchSummary();
  oldSummary.resolve({ total_requests: 1 });
  await pending;

  assert.equal(useOverviewStore.getState().summary.total_requests, 2);
  assert.equal(overviewReads, 1);
});

test('host writes share freshness across both endpoints without suppressing overview sessions', async () => {
  const store = useOverviewStore.getState();
  const oldOverview = deferred();
  StudioApi.getOverviewData = () => oldOverview.promise;
  StudioApi.refreshHosts = async () => installedHosts;
  const pendingOverview = store.fetchOverviewData();
  await store.fetchHosts(true);
  oldOverview.resolve({ hosts: [{ type: 'app', is_installed: false }], topology_sessions: [{ id: 'still-live' }] });
  await pendingOverview;
  assert.deepEqual(useOverviewStore.getState().hosts, installedHosts);
  assert.equal(useInFlightSessionStore.getState().activeSessions[0].id, 'still-live');

  const oldHosts = deferred();
  StudioApi.getHosts = () => oldHosts.promise;
  const pendingHosts = store.fetchHosts();
  StudioApi.getOverviewData = async () => ({ hosts: installedHosts.map((host) => ({ ...host, version: 'new' })) });
  await store.fetchOverviewData();
  oldHosts.resolve([{ type: 'app', is_installed: false }]);
  await pendingHosts;
  assert.equal(useOverviewStore.getState().hosts[0].version, 'new');

  const oldRefresh = deferred();
  StudioApi.refreshHosts = () => oldRefresh.promise;
  const pendingRefresh = store.fetchHosts(true);
  StudioApi.getHosts = async () => { throw new Error('latest failure'); };
  await store.fetchHosts();
  oldRefresh.resolve(installedHosts);
  await pendingRefresh;
  assert.equal(useOverviewStore.getState().hostsError, 'latest failure');
  assert.equal(useOverviewStore.getState().hosts[0].version, 'new');
});

test('stale failures cannot replace a newer successful host snapshot or its cleared error', async () => {
  const store = useOverviewStore.getState();
  for (const endpoint of ['hosts', 'overview']) {
    const old = deferred();
    StudioApi.getHosts = () => old.promise;
    StudioApi.getOverviewData = () => old.promise;
    const pending = endpoint === 'hosts' ? store.fetchHosts() : store.fetchOverviewData();
    StudioApi.refreshHosts = async () => installedHosts;
    await store.fetchHosts(true);
    old.reject(new Error('obsolete failure'));
    await pending;
    assert.deepEqual(useOverviewStore.getState().hosts, installedHosts);
    assert.equal(useOverviewStore.getState().hostsError, null);
  }
});

test('topology keeps managed hosts on standby and routes only attributed traffic in rack order', () => {
  const hosts = [
    { type: 'cli', integration_state: 'MANAGED', configuration_state: 'NEEDS_UPDATE' },
    { type: 'standalone_app', integration_state: 'MANAGED' },
    { type: 'vscode', integration_state: 'DIRECT' },
  ];
  const rawSessions = [
    { request_id: 'c', source_host: 'cli' },
    { request_id: 'v1', source_host: 'VS Code' },
    { request_id: 'unknown', source_host: 'Other Client' },
    { request_id: 'v2', source_host: 'extension' },
  ];
  const traffic = resolveHostTraffic(hosts, normalizeTopologySessions(rawSessions, () => 0));
  assert.deepEqual(traffic.activeHostKeys, ['app', 'extension', 'cli']);
  assert.deepEqual(traffic.activeHostIndices, new Set([1, 2]));
  assert.deepEqual(traffic.activeRequestsByHost, { app: [], extension: ['v1', 'v2'], ide: [], cli: ['c'] });
  assert.deepEqual(resolveHostTraffic(hosts, []).activeHostKeys, ['app']);
  const aliased = [{ type: 'vscode', integration_state: 'MANAGED' }, { type: 'extension', integration_state: 'DIRECT' }];
  assert.deepEqual(resolveHostTraffic(aliased, []).activeHostKeys, [], 'links follow the same last host record as the card');

  const html = renderToStaticMarkup(React.createElement(OverviewTopologySection, {
    hosts, activeSessions: rawSessions, summary: {}, actualPort: 9842,
  }));
  assert.match(html, /127\.0\.0\.1:9842/, 'gateway card uses the resolved port even before summary arrives');
  const rack = [];
  new HTMLRewriter().on('[data-topo-host]', {
    element(card) { rack.push(card.getAttribute('data-topo-host')); },
  }).transform(html);
  assert.deepEqual(rack, traffic.activeHostKeys, 'visible host cards align with the cable endpoints');
});

test('missing host records show checking or unknown, never uninstalled or download actions', () => {
  for (const props of [{}, { sessions: [{ sourceHost: 'cli', requestId: 'cli-1' }] }]) {
    const initial = renderHosts([], {}, 'zh-CN', props);
    assert.ok(initial.includes(ZH_GLOBAL.hostStatusChecking));
    assert.doesNotMatch(initial, /未安装|未检测到|下载/);
    assert.ok(!initial.includes(`href="${HOST_OFFICIAL_URL.cli}"`));
    const failed = renderHosts([], { hostsLoaded: true, hostsError: 'bridge unavailable' }, 'zh-CN', props);
    assert.match(failed, /role="status"/);
    assert.match(failed, /检查宿主状态失败：bridge unavailable/);
    assert.match(failed, /未知/);
    assert.doesNotMatch(failed, /未安装|未检测到|下载/);
  }
  const partial = renderHosts([installedHosts[0]], { hostsLoaded: true });
  assert.match(partial, /未知/);
  assert.doesNotMatch(partial, /未安装|未检测到|下载/);
  const retained = renderHosts(installedHosts, { hostsLoaded: true, hostsError: 'bridge unavailable' });
  assert.match(retained, /检查宿主状态失败：bridge unavailable/);
  assert.match(retained, /待命就绪/);
  assert.doesNotMatch(retained, /未安装|未检测到|下载/);
  const english = renderHosts([], { hostsLoaded: true, hostsError: 'bridge unavailable' }, 'en-US');
  assert.ok(english.includes(EN_GLOBAL.hostStatusCheckFailed.replace('$error', 'bridge unavailable')));
  assert.doesNotMatch(english, /接入本地开发工具|检测/);
  const drawer = renderHosts([{ ...installedHosts[0], integration_state: 'MANAGED' }, installedHosts[1]],
    { hostsLoaded: true }, 'en-US');
  assert.doesNotMatch(drawer, /接入其他工具|待命就绪|检测/);
});

test('dispatch table uses captured identity, handles missing fields and masks accounts', () => {
  const activityViewSnapshot = useActivityViewStore.getInitialState();
  const prevDensity = activityViewSnapshot.density;
  activityViewSnapshot.density = 'detailed';
  try {
    const render = (logs, isPrivacy = false) => renderToStaticMarkup(React.createElement(TopologyTickerBar, {
      recentLogs: logs, isPrivacy,
    }));
    const html = render([log('official')]);
    assert.match(html, /Antigravity CLI/);
    assert.match(html, /review@example\.test/);
    assert.match(html, /粘性会话/);
    assert.match(html, /未知模型/);
    assert.doesNotMatch(html, /VS Code|重置优先|gemini-3\.8-flash-high/);
    assert.doesNotMatch(render([log('private')], true), /review@example\.test/);

    const missing = render([log('missing', { client_source: null, routed_account_email: null, routing_strategy: null })]);
    assert.match(missing, /来源未知/);
    assert.match(missing, /策略未记录/);
    assert.doesNotMatch(missing, /VS Code|重置优先/);
    const model = render([log('model', { model_id: 'response-model', model_identity_json: '{"requested_model_id":"selected-model"}' })]);
    assert.match(model, /selected-model/);
    assert.doesNotMatch(model, /response-model/);
    const routeLog = (id, fields) => log(id, { model_identity_json: JSON.stringify(fields) });
    const renderTicker = (entry) => renderToStaticMarkup(React.createElement(TopologyLiveTickerStrip, {
      currentItem: buildTickerAttributions([], [entry], 'zh-CN', false)[0], s: zhCN, language: 'zh-CN',
      queuedCount: 0, config: null, officialCatalog: null,
    }));
    const upstreamLog = routeLog('upstream', {
      display_name: 'Gemini Argon', reasoning_profile: { level: 'medium' },
      upstream_model_id: 'gemini-4-argon-medium', response_model_id: 'gemini-4-argon-trial',
    });
    const table = render([upstreamLog]);
    assert.match(table, /Gemini Argon \(Medium\)/);
    assert.match(table, /gemini-4-argon-trial/);
    const upstreamMapped = renderTicker(upstreamLog);
    assert.match(upstreamMapped, /调用模型：Gemini Argon \(Medium\)/);
    assert.match(upstreamMapped, /发给服务商：gemini-4-argon-medium/);
    assert.match(upstreamMapped, /实际响应模型：gemini-4-argon-trial/);
    const sentOnly = renderTicker(routeLog('sent', { upstream_model_id: 'sent-model' }));
    assert.match(sentOnly, /调用模型：未记录/);
    assert.match(sentOnly, /发给服务商：sent-model/);
    assert.match(sentOnly, /实际响应模型：未记录/);
    const responseOnly = renderTicker(routeLog('reply', { provider_model_id: 'binding-target', response_model_id: 'reply-model' }));
    assert.match(responseOnly, /调用模型：未记录/);
    assert.match(responseOnly, /实际响应模型：reply-model/);
    assert.doesNotMatch(responseOnly, /发给服务商：binding-target/);
    const failed = render([log('failed', { error_source: 'UPSTREAM_TRANSPORT' })]);
    assert.match(failed, /studio-badge-error/);
    assert.match(failed, /--studio-badge-error-dot/);
    const byok = render([log('byok', { is_official_passthrough: false, provider_name: 'Local provider' })]);
    assert.match(byok, /Local provider/);
    assert.doesNotMatch(byok, /review@example\.test|粘性会话/);

    const strategyHtml = render([
      log('s1', { routing_strategy: 'RESET_FIRST' }),
      log('s2', { routing_strategy: 'FAILOVER_RELAY' }),
    ]);
    assert.match(strategyHtml, /重置优先/);
    assert.match(strategyHtml, /故障转移/);

    const directPassthrough = render([log('direct', {
      routed_account_email: null,
      host_account_email: 'host@example.test',
      routing_strategy: null,
      extra_metadata_json: '{"decision_reason":"Relay disabled; keep host account"}',
    })]);
    assert.match(directPassthrough, /host@example\.test/);
    assert.match(directPassthrough, /官方直连/);
    assert.doesNotMatch(directPassthrough, /策略未记录|账号待确认|尚未记录账号/);
  } finally {
    activityViewSnapshot.density = prevDensity;
  }
});

test('dispatch table defaults to compact mode, adds TTFT header, and reveals strategy filter tabs only with multiple strategies', () => {
  const singleStrategyHtml = renderToStaticMarkup(React.createElement(TopologyTickerBar, {
    recentLogs: [
      log('single-1', { session_id: 'sess-a', first_token_ms: 1200 }),
      log('single-2', { session_id: 'sess-a', first_token_ms: 2100 }),
    ],
  }));
  assert.match(singleStrategyHtml, /首字/);
  assert.match(singleStrategyHtml, /1\.20s/);
  // 单策略时不将其作为可切换 Tab 放进 filter segmented 中，仅以信息微标提示
  assert.doesNotMatch(singleStrategyHtml, /role="tab"[^>]*>(?:<[^>]+>)*粘性会话/);
  assert.match(singleStrategyHtml, /aria-haspopup="menu"/);
  assert.match(singleStrategyHtml, /视图：.*精简 · 按会话/);

  const multiStrategyHtml = renderToStaticMarkup(React.createElement(TopologyTickerBar, {
    recentLogs: [
      log('multi-1', { routing_strategy: 'STICKY_SESSION' }),
      log('multi-2', { routing_strategy: 'FAILOVER_RELAY' }),
    ],
  }));
  assert.match(multiStrategyHtml, /粘性会话/);
  assert.match(multiStrategyHtml, /故障转移/);
});

test('recent logs keep live completions across stale fetches and remain bounded', async () => {
  const first = deferred();
  const second = deferred();
  let calls = 0;
  StudioApi.getRecentLogs = () => (++calls === 1 ? first.promise : second.promise);
  const store = useOverviewStore.getState();
  const oldFetch = store.fetchRecentLogs();
  const latestFetch = store.fetchRecentLogs();
  const completed = log('live', { duration_ms: 9000 });
  store.applyActivityLog(completed);
  second.resolve([log('history'), log('live', { duration_ms: 100 })]);
  await latestFetch;
  first.resolve([log('obsolete')]);
  await oldFetch;
  let logs = useOverviewStore.getState().recentLogs;
  assert.equal(logs.find((item) => item.id === 'live').duration_ms, 9000);
  assert.ok(logs.some((item) => item.id === 'history'));
  assert.ok(!logs.some((item) => item.id === 'obsolete'));
  store.applyActivityLog(log('live', { status_code: 0 }));
  assert.equal(useOverviewStore.getState().recentLogs.find((item) => item.id === 'live').duration_ms, 9000);
  for (let i = 0; i < 25; i++) store.applyActivityLog(log(`new-${i}`, { timestamp: 2000 + i }));
  logs = useOverviewStore.getState().recentLogs;
  assert.equal(logs.length, 20);
  assert.equal(logs[0].id, 'new-24');
  assert.equal(new Set(logs.map((item) => item.id)).size, 20);
  store.applyActivityLog(log('late', { timestamp: 1000 }));
  assert.equal(useOverviewStore.getState().recentLogs, logs);

  const corrected = log('new-24', { timestamp: 2023, duration_ms: 12345 });
  store.applyActivityLog(corrected);
  assert.deepEqual(useOverviewStore.getState().recentLogs.slice(0, 2), [corrected, logs[1]]);
});

test('recent logs retain a completion outside the old top 20 when a refresh removes history', async () => {
  const store = useOverviewStore.getState();
  const oldHistory = Array.from({ length: 20 }, (_, i) => log(`old-${i}`, { timestamp: 2000 + i }));
  useOverviewStore.setState({ recentLogs: oldHistory });
  const snapshot = deferred();
  StudioApi.getRecentLogs = () => snapshot.promise;

  const refresh = store.fetchRecentLogs();
  const completed = log('long-running', { timestamp: 1000 });
  store.applyActivityLog(completed);
  snapshot.resolve([]); // History was cleared before this request finished.
  await refresh;
  assert.deepEqual(useOverviewStore.getState().recentLogs, [completed]);
});

test('proxy operations reject opposite in-flight toggles and only roll back their own host', async () => {
  const restore = deferred();
  const refresh = deferred();
  const calls = [];
  StudioApi.restoreHostProxy = (type) => { calls.push(['restore', type]); return restore.promise; };
  StudioApi.injectHostProxy = async (type) => { calls.push(['inject', type]); };
  StudioApi.getHosts = () => refresh.promise;
  const app = { type: 'app', integration_state: 'MANAGED', version: '1' };
  const ide = { type: 'ide', integration_state: 'DIRECT' };
  useOverviewStore.setState({ hosts: [app, ide] });
  const store = useOverviewStore.getState();
  const failed = store.toggleHostProxy('app', false).catch((error) => error);
  await assert.rejects(store.toggleHostProxy('standalone_app', true), { message: currentMessage('hostProxyInProgress') });
  assert.deepEqual(calls, [['restore', 'app']]);
  useOverviewStore.setState({ hosts: [
    { ...app, integration_state: 'DIRECT', version: '2' },
    { ...ide, integration_state: 'MANAGED' },
  ] });
  const error = new Error('restore failed');
  restore.reject(error);
  assert.equal(await failed, error);
  const hosts = useOverviewStore.getState().hosts;
  assert.equal(hosts[0].integration_state, 'MANAGED');
  assert.equal(hosts[0].version, '2');
  assert.equal(hosts[1].integration_state, 'MANAGED');
  // A failed RPC releases the lock even while its reconciliation is still pending.
  await store.toggleHostProxy('app', true);
  assert.deepEqual(calls, [['restore', 'app'], ['inject', 'app']]);
  refresh.resolve(hosts);
  await refresh.promise;
});

test('successful proxy RPCs finish before reconciliation and old snapshots preserve a new operation', async () => {
  for (const [type, alias, enabled] of [['app', 'standalone_app', true], ['extension', 'vscode', false]]) {
    const firstRpc = deferred();
    const secondRpc = deferred();
    const firstRefresh = deferred();
    const secondRefresh = deferred();
    const calls = [];
    let refreshCalls = 0;
    StudioApi.getHosts = () => (++refreshCalls === 1 ? firstRefresh.promise : secondRefresh.promise);
    StudioApi.injectHostProxy = (key) => {
      calls.push(['inject', key]);
      return enabled ? firstRpc.promise : secondRpc.promise;
    };
    StudioApi.restoreHostProxy = (key) => {
      calls.push(['restore', key]);
      return enabled ? secondRpc.promise : firstRpc.promise;
    };
    const firstState = enabled ? 'MANAGED' : 'DIRECT';
    const secondState = enabled ? 'DIRECT' : 'MANAGED';
    const host = { type: alias, integration_state: secondState, version: '1' };
    const ide = { type: 'ide', integration_state: 'DIRECT' };
    useOverviewStore.setState({ hosts: [host, ide] });
    const store = useOverviewStore.getState();
    const first = store.toggleHostProxy(alias, enabled);
    await assert.rejects(store.toggleHostProxy(type, !enabled), { message: currentMessage('hostProxyInProgress') });
    firstRpc.resolve();
    await first;
    assert.equal(refreshCalls, 1);
    assert.equal(useOverviewStore.getState().hosts[0].integration_state, firstState);

    // Start the opposite operation without waiting for the first reconciliation.
    const second = store.toggleHostProxy(type, !enabled);
    assert.deepEqual(calls, [[enabled ? 'inject' : 'restore', type], [enabled ? 'restore' : 'inject', type]]);
    const snapshot = [{ ...host, integration_state: firstState, version: '2' }, { ...ide, integration_state: 'MANAGED' }];
    firstRefresh.resolve(snapshot);
    await firstRefresh.promise;
    assert.equal(useOverviewStore.getState().hosts[0].integration_state, secondState);
    assert.equal(useOverviewStore.getState().hosts[0].version, '2');
    assert.equal(useOverviewStore.getState().hosts[1].integration_state, 'MANAGED');
    await assert.rejects(store.toggleHostProxy(alias, enabled), { message: currentMessage('hostProxyInProgress') });

    secondRpc.resolve();
    await second;
    assert.equal(refreshCalls, 2);
    const reconciled = snapshot.map((item) => item.type === alias ? { ...item, integration_state: secondState } : item);
    secondRefresh.resolve(reconciled);
    await secondRefresh.promise;
    assert.deepEqual(useOverviewStore.getState().hosts, reconciled);
  }
});

test('overview snapshots preserve in-flight proxy state while updating host details and sessions', async () => {
  const overview = deferred();
  const rpc = deferred();
  const host = { type: 'vscode', integration_state: 'DIRECT', version: '1' };
  useOverviewStore.setState({ hosts: [host] });
  StudioApi.getOverviewData = () => overview.promise;
  StudioApi.injectHostProxy = () => rpc.promise;
  StudioApi.getHosts = async () => [{ ...host, integration_state: 'MANAGED', version: '2' }];
  const store = useOverviewStore.getState();
  const pendingOverview = store.fetchOverviewData();
  const operation = store.toggleHostProxy('extension', true);
  overview.resolve({ hosts: [{ ...host, version: '2' }], topology_sessions: [{ id: 'live' }] });
  await pendingOverview;
  assert.equal(useOverviewStore.getState().hosts[0].integration_state, 'MANAGED');
  assert.equal(useOverviewStore.getState().hosts[0].version, '2');
  assert.equal(useInFlightSessionStore.getState().activeSessions[0].id, 'live');
  rpc.resolve();
  await operation;
});

test('failed host operation rolls back across a snapshot alias change without losing new details', async () => {
  const rpc = deferred();
  const refresh = deferred();
  useOverviewStore.setState({ hosts: [{ type: 'vscode', integration_state: 'DIRECT', version: '1' }] });
  StudioApi.injectHostProxy = () => rpc.promise;
  StudioApi.getHosts = () => refresh.promise;
  const snapshot = { type: 'extension', integration_state: 'DIRECT', version: '2' };
  StudioApi.getOverviewData = async () => ({ hosts: [snapshot] });
  const store = useOverviewStore.getState();
  const operation = store.toggleHostProxy('vscode', true);
  await store.fetchOverviewData();
  assert.equal(useOverviewStore.getState().hosts[0].integration_state, 'MANAGED');
  rpc.reject(new Error('proxy failed'));
  await assert.rejects(operation, /proxy failed/);
  assert.deepEqual(useOverviewStore.getState().hosts[0], snapshot);
  refresh.resolve([snapshot]);
  await refresh.promise;
});

test('host events preserve in-flight proxy state, allow rollback, and apply normally after success', async () => {
  for (const [type, alias, enabled] of [['app', 'standalone_app', true], ['extension', 'vscode', false]]) {
    for (const fails of [false, true]) {
      const rpc = deferred();
      const refresh = deferred();
      StudioApi.injectHostProxy = () => rpc.promise;
      StudioApi.restoreHostProxy = () => rpc.promise;
      StudioApi.getHosts = () => refresh.promise;
      const previousState = enabled ? 'DIRECT' : 'MANAGED';
      const optimisticState = enabled ? 'MANAGED' : 'DIRECT';
      const host = {
        type: alias, integration_state: previousState, is_installed: true,
        is_running: false, version: '1', install_path: '/old',
      };
      useOverviewStore.setState({ hosts: [host, { type: 'ide', integration_state: 'DIRECT' }] });
      const store = useOverviewStore.getState();
      const operation = store.toggleHostProxy(alias, enabled).catch((error) => error);
      const event = { host_type: type, integration_state: previousState, is_installed: false, is_running: true };
      store.handleHostStatusChanged(event);
      let updated = useOverviewStore.getState().hosts[0];
      assert.equal(updated.integration_state, optimisticState);
      assert.equal(updated.is_installed, true, 'empty install evidence cannot mark the host uninstalled');
      assert.equal(updated.is_running, true);

      store.handleHostStatusChanged({ ...event, version: '2', install_path: '/new' });
      store.handleHostStatusChanged({ host_type: 'ide', integration_state: 'MANAGED' });
      updated = useOverviewStore.getState().hosts[0];
      assert.equal(updated.integration_state, optimisticState);
      assert.equal(updated.is_installed, false, 'authoritative install changes still apply');
      assert.equal(updated.version, '2');
      assert.equal(updated.install_path, '/new');
      assert.equal(useOverviewStore.getState().hosts[1].integration_state, 'MANAGED');

      const failure = new Error('proxy RPC failed');
      if (fails) rpc.reject(failure);
      else rpc.resolve();
      assert.equal(await operation, fails ? failure : undefined);
      updated = useOverviewStore.getState().hosts[0];
      assert.equal(updated.integration_state, fails ? previousState : optimisticState);
      assert.equal(updated.is_installed, false);
      assert.equal(updated.is_running, true);
      assert.equal(updated.version, '2');
      assert.equal(updated.install_path, '/new');
      if (!fails) {
        store.handleHostStatusChanged({ host_type: type, integration_state: previousState });
        assert.equal(useOverviewStore.getState().hosts[0].integration_state, previousState);
      }
      refresh.resolve(useOverviewStore.getState().hosts);
      await refresh.promise;
    }
  }
});

test('background reconciliation failures retain the RPC result and record a diagnostic', async () => {
  const refresh = deferred();
  StudioApi.injectHostProxy = async () => {};
  StudioApi.getHosts = () => refresh.promise;
  useOverviewStore.setState({ hosts: [{ type: 'app', integration_state: 'DIRECT' }] });
  await useOverviewStore.getState().toggleHostProxy('app', true);
  refresh.reject(new Error('background probe failed'));
  await refresh.promise.catch(() => {});
  assert.equal(useOverviewStore.getState().hostsError, 'background probe failed');
  assert.equal(useOverviewStore.getState().hosts[0].integration_state, 'MANAGED');
});

test('compact hosts retain path and process controls, and busy controls cannot reconnect', () => {
  const render = (hosts, operatingHost = null) => renderHosts(hosts, { hostsLoaded: true }, 'zh-CN', { operatingHost });
  const launch = /aria-label="打开"|title="打开客户端"/;
  assert.match(render([]), /aria-label="配置路径"/);
  const direct = { type: 'app', is_installed: true, is_running: true, integration_state: 'DIRECT' };
  const html = render([direct]);
  assert.match(html, /aria-label="重启"/);
  assert.match(html, /aria-label="关闭"/);
  for (const type of ['app', 'extension', 'ide']) {
    for (const integration_state of ['DIRECT', 'MANAGED']) {
      const stopped = render([{ ...direct, type, integration_state, is_running: false }]);
      assert.match(stopped, launch, `${type}: stopped host can launch`);
      assert.doesNotMatch(stopped, /aria-label="重启"|aria-label="关闭"|title="重启此客户端"|title="退出或强制关闭此客户端"/,
        `${type}: stopped host hides restart and terminate`);
      const running = render([{ ...direct, type, integration_state }]);
      assert.match(running, /aria-label="重启"|title="重启此客户端"/, `${type}: running host can restart`);
      assert.match(running, /aria-label="关闭"|title="退出或强制关闭此客户端"/, `${type}: running host can terminate`);
      assert.doesNotMatch(running, launch, `${type}: running host hides launch`);
    }
  }
  const busy = render([direct], 'app').match(/<button\b[^>]*>[\s\S]*?<\/button>/g) || [];
  for (const label of ['接入', '重启', '关闭']) {
    const button = busy.find((item) => item.includes(label));
    assert.ok(button, label);
    assert.match(button, /disabled=""/, label);
  }
  const cli = render([{ ...direct, type: 'cli', integration_state: 'MANAGED' }]);
  // CLI 在终端里运行，Studio 只提供启动命令，不提供重启和关闭。
  assert.doesNotMatch(cli, /aria-label="重启"|aria-label="关闭"/);
  assert.match(cli, /启动命令/);
  // 当已有工具接入、其余工具位于底部「接入其他工具」折叠抽屉时，仍保留手动「检测」入口。
  const mixed = render([
    { type: 'extension', is_installed: true, is_running: true, integration_state: 'MANAGED', version: '1.10.0' },
    { type: 'cli', is_installed: true, is_running: false, integration_state: 'DIRECT', version: '1.4.11', latest_version: '1.4.12', has_update: true },
  ]);
  assert.match(mixed, /接入其他工具/);
  assert.match(mixed, /title="重新检测宿主安装与版本更新状态"/);

  // 更新操作属于对应宿主，链接指向后端给出的更新页。
  const withUpdate = render([
    { type: 'app', is_installed: true, is_running: true, integration_state: 'MANAGED', version: '2.31.2' },
    { type: 'extension', is_installed: true, is_running: true, integration_state: 'MANAGED', version: '1.11.0', latest_version: '1.12.0', has_update: true, version_update_url: 'https://example.test/update' },
  ]);
  assert.match(withUpdate, /↑ v1\.12\.0/);
  const updateLinks = [];
  new HTMLRewriter().on('[data-topo-host="extension"] a', {
    element(link) { updateLinks.push(link.getAttribute('href')); },
  }).transform(withUpdate);
  assert.deepEqual(updateLinks, ['https://example.test/update']);
});

test('CLI launch command uses pure agy-studio on default gateway port and prefixes CLOUD_CODE_URL only on custom ports', () => {
  assert.equal(getCliLaunchCommand(8321), 'agy-studio --dangerously-skip-permissions');
  assert.equal(getCliLaunchCommand(0), 'agy-studio --dangerously-skip-permissions');
  assert.equal(getCliLaunchCommand(-1), 'agy-studio --dangerously-skip-permissions');
  assert.equal(getCliLaunchCommand(8322), 'CLOUD_CODE_URL=http://127.0.0.1:8322 agy-studio --dangerously-skip-permissions');
  assert.equal(getCliLaunchCommand(8045), 'CLOUD_CODE_URL=http://127.0.0.1:8045 agy-studio --dangerously-skip-permissions');
});

test('CLI cards link to official manual installation without exposing shell commands', () => {
  // SSR has no backend platform yet: both the cold-start and active CLI card must fail closed.
  for (const sessions of [[], [{ sourceHost: 'cli', requestId: 'cli-1' }]]) {
    const html = renderHosts([{ type: 'cli', is_installed: false }], {}, 'zh-CN', { sessions });
    assert.ok(html.includes(`href="${HOST_OFFICIAL_URL.cli}"`));
    assert.ok(html.includes(zhCN.hostCliInstallManual));
    assert.ok(html.includes(zhCN.hostCliInstallManualHint));
    assert.doesNotMatch(html, /POSIX/);
    assert.doesNotMatch(html, /curl|install\.sh|复制代码/);
  }
});

test('CLI 平台读取合并同窗请求，失败允许重试，仅缓存平台字段', async () => {
  let calls = 0;
  StudioApi.getAppInfo = async () => {
    if (++calls === 1) throw new Error('not ready');
    return { platform: ' darwin ' };
  };
  const { loadRuntimePlatform } = useOverviewStore.getState();
  await Promise.all([loadRuntimePlatform(), loadRuntimePlatform()]);
  assert.equal(calls, 1);
  assert.equal(useOverviewStore.getState().runtimePlatform, undefined);
  await loadRuntimePlatform();
  await loadRuntimePlatform();
  assert.equal(calls, 2);
  assert.equal(useOverviewStore.getState().runtimePlatform, 'darwin');
});

test('CLI upgrade fallback distinguishes Darwin from Windows before platform RPC completes', () => {
  const saved = Object.getOwnPropertyDescriptor(globalThis, 'navigator');
  try {
    for (const [hint, id] of [['Darwin/24.0', 'bash'], ['Win32', 'powershell'], ['Windows NT 10.0', 'powershell']]) {
      Object.defineProperty(globalThis, 'navigator', { configurable: true, value: { userAgent: hint } });
      assert.equal(getCliUpgradeCommands()[0].id, id);
    }
  } finally {
    if (saved) Object.defineProperty(globalThis, 'navigator', saved);
    else delete globalThis.navigator;
  }
});

test('CLI upgrade badge offers platform-specific copy commands and menu trigger', () => {
  assert.deepEqual(
    getCliUpgradeCommands('darwin').map((item) => item.command),
    ['rm -f "$HOME/.local/bin/agy" && curl -fsSL https://antigravity.google/cli/install.sh | bash'],
  );
  assert.deepEqual(
    getCliUpgradeCommands('linux').map((item) => item.command),
    ['rm -f "$HOME/.local/bin/agy" && curl -fsSL https://antigravity.google/cli/install.sh | bash'],
  );
  assert.deepEqual(
    getCliUpgradeCommands('windows').map((item) => item.command),
    [
      'Remove-Item "$env:LOCALAPPDATA\\agy\\bin\\agy.exe" -Force -ErrorAction SilentlyContinue; irm https://antigravity.google/cli/install.ps1 | iex',
      '(if exist "%LOCALAPPDATA%\\agy\\bin\\agy.exe" del /f /q "%LOCALAPPDATA%\\agy\\bin\\agy.exe") && curl -fsSL https://antigravity.google/cli/install.cmd -o install.cmd && install.cmd && del install.cmd',
    ],
  );

  const html = renderHosts([
    { type: 'cli', is_installed: true, version: '1.5.14', has_update: true, latest_version: '1.5.16' },
    { type: 'app', is_installed: true, version: '2.35.0', has_update: true, latest_version: '2.36.0' },
  ]);
  assert.match(html, /aria-haspopup="menu"[^>]*title="[^"]*1\.5\.16[^"]*"/);
  assert.match(html, /↑ v1\.5\.16/);
  assert.match(html, /<a href="https:\/\/antigravity\.google\/download#antigravity-2"[^>]*><span>↑ v2\.36\.0<\/span><\/a>/);
});

test('dispatch table defaults to at most 20 items and keeps dedicated collapse controls', () => {
  const logs = Array.from({ length: 25 }, (_, i) => log(`log-${i}`, {
    timestamp: 1000 + i,
    client_source: `Tool-${i}`,
  }));

  const html = renderToStaticMarkup(React.createElement(TopologyTickerBar, {
    recentLogs: logs,
    onCollapseClick() {},
  }));

  // 1. 验证调度信息折叠按钮与表格独立折叠按钮均存在
  assert.match(html, /折叠调度信息/);
  assert.match(html, /收起调度记录/);

  // 2. 验证默认最多展示 20 条记录（不会出现 21 等越界数字）
  assert.match(html, /全部<\/span><span[^>]*>20<\/span>/);
  const rowMatches = html.match(/dispatch-table-row/g) || [];
  assert.equal(rowMatches.length, 20);
  assert.match(html, /Tool-24/);
  assert.doesNotMatch(html, /Tool-4\b/);

  // 3. 验证顶部调度信息折叠 (isCollapsed=true) 时，仅折叠顶部调度信息栏，绝不隐藏或禁用底部调度记录表格
  const collapsedHtml = renderToStaticMarkup(React.createElement(TopologyTickerBar, {
    recentLogs: logs,
    isCollapsed: true,
    onCollapseClick() {},
  }));
  const [tickerPart, tablePart] = collapsedHtml.split('data-dispatch-table="true"');
  assert.ok(tickerPart && tablePart);
  assert.match(tickerPart, /data-ticker-bar="true"[^>]*aria-hidden="true"/);
  assert.match(tickerPart, /height:0;opacity:0/);
  assert.doesNotMatch(tablePart, /inert=""/);
  assert.doesNotMatch(tablePart.slice(0, tablePart.indexOf('>')), /aria-hidden|inert|height:0/);
  assert.equal((tablePart.match(/dispatch-table-row/g) || []).length, 20);
});

test('target dispatch cards render three non-overlapping rows with route, quota, and elapsed time', () => {
  const html = renderToStaticMarkup(React.createElement(SessionCompactColumn, {
    isDark: false,
    isPrivacy: true,
    onAnchorPositioned() {},
    onIdleAnchorPositioned() {},
    cards: [
      {
        key: 'extension@@resa@example.com@@gemini-3.8-flash-high@@true',
        accountEmailOrProvider: 'resa@example.com',
        modelName: 'gemini-3.8-flash-high',
        inferenceTier: '',
        isOfficial: true,
        quotaBadgeText: '5h 88.42%',
        fiveHourQuotaPercent: 88.42,
        quotaPercent: 88.42,
        quotaWindow: '5h',
        activeSessionCount: 1,
        elapsedSeconds: 23,
        tokenCount: 1615,
        contextTokens: 127700,
        contextBreakdown: null,
        tokensPerSecond: 68.4,
        timeToFirstTokenMs: 789,
        exitAlpha: 1,
        sessionIds: ['s1'],
        requestIds: ['r1'],
        phase: 'STREAMING_BACK',
        clientSourceNames: ['Antigravity for VS Code', 'VS Code'],
        sourceHost: 'extension',
        isSubagent: true,
        isActivelyWorking: true,
      },
      {
        key: 'app@@OpenRouter@@anthropic/claude-sonnet-4@@false',
        accountEmailOrProvider: 'OpenRouter',
        modelName: 'anthropic/claude-sonnet-4',
        inferenceTier: '',
        isOfficial: false,
        quotaBadgeText: 'BYOK',
        fiveHourQuotaPercent: null,
        quotaPercent: null,
        quotaWindow: null,
        activeSessionCount: 1,
        elapsedSeconds: 9,
        tokenCount: null,
        contextTokens: null,
        contextBreakdown: null,
        tokensPerSecond: null,
        timeToFirstTokenMs: null,
        exitAlpha: 1,
        sessionIds: ['s2'],
        requestIds: ['r2'],
        phase: 'THINKING',
        clientSourceNames: ['Antigravity App'],
        sourceHost: 'app',
        isSubagent: false,
        isActivelyWorking: true,
      },
    ],
  }));

  // 第 1 行：脱敏账号 + 子代理徽标 + 阶段状态；第 2 行：客户端 · 模型；第 3 行：已用时间 + 官方额度（不展示瞬态流式上下文/速率/token）
  assert.match(html, /res\*\*\*@example\.com/);
  assert.match(html, /子代理/);
  assert.match(html, /生成回复/);
  assert.match(html, /VS Code · gemini-3\.8-flash-high/);
  assert.doesNotMatch(html, /Antigravity for VS Code,\s*VS Code/);
  assert.match(html, /5h 88\.42%/);
  assert.match(html, /23\.00s/);
  assert.doesNotMatch(html, /tok\/s|1615 tokens|Ctx /);

  // BYOK 卡片不显示额度徽标，保留耗时与等待态
  assert.match(html, /OpenRouter/);
  assert.match(html, /Antigravity App · anthropic\/claude-sonnet-4/);
  assert.match(html, /模型思考/);
  assert.match(html, /9\.00s/);
  assert.doesNotMatch(html, /BYOK/);

  // 即使极端情况官方直连会话缺少任何账号字段，卡片第 1 行也显示「官方默认直连」，绝不渲染空白行
  const fallbackDirectHtml = renderToStaticMarkup(React.createElement(SessionCompactColumn, {
    isDark: false,
    isPrivacy: false,
    onAnchorPositioned() {},
    onIdleAnchorPositioned() {},
    cards: [{
      key: 'app@@@@gemini-3.8-flash-high@@false',
      accountEmailOrProvider: '',
      modelName: 'gemini-3.8-flash-high',
      inferenceTier: '',
      isOfficial: true,
      quotaBadgeText: '',
      fiveHourQuotaPercent: null,
      quotaPercent: null,
      quotaWindow: null,
      activeSessionCount: 1,
      elapsedSeconds: 1,
      tokenCount: null,
      contextTokens: null,
      contextBreakdown: null,
      tokensPerSecond: null,
      timeToFirstTokenMs: null,
      exitAlpha: 1,
      sessionIds: ['s3'],
      requestIds: ['r3'],
      phase: 'THINKING',
      clientSourceNames: ['Antigravity App'],
      sourceHost: 'app',
      isSubagent: false,
      isActivelyWorking: true,
    }],
  }));
  assert.match(fallbackDirectHtml, /官方默认直连/);
  assert.match(fallbackDirectHtml, /Antigravity App · gemini-3\.8-flash-high/);
});

test('third-party in-flight sessions show provider name instead of host Antigravity account', () => {
  const sessions = normalizeTopologySessions(
    [
      {
        request_id: 'req-byok-1',
        session_id: 'sess-byok-1',
        source_host: 'app',
        client_source_name: 'Antigravity App',
        is_official: false,
        account_email: '',
        host_account_email: 'host-user@example.com',
        provider_name: 'Magpie',
        quota_badge_text: 'BYOK',
        model_name: 'GPT-6.2-Sol (MAX)',
        flow_phase: 'THINKING',
        elapsed_seconds: 18,
      },
      {
        request_id: 'req-byok-2',
        session_id: 'sess-byok-2',
        source_host: 'app',
        client_source_name: 'Antigravity App',
        is_official: false,
        account_email: '',
        host_account_email: 'host-user@example.com',
        provider_name: '',
        quota_badge_text: 'BYOK',
        model_name: 'Custom-Model',
        flow_phase: 'THINKING',
        elapsed_seconds: 3,
      },
      {
        request_id: 'req-official-direct',
        session_id: 'sess-official-direct',
        source_host: 'app',
        client_source_name: 'Antigravity App',
        is_official: true,
        account_email: '',
        host_account_email: 'official-host@example.com',
        model_name: 'gemini-4-neon-xhigh',
        flow_phase: 'THINKING',
        elapsed_seconds: 10,
      },
    ],
    () => 1000,
  );

  assert.equal(sessions[0].accountEmailOrProvider, 'Magpie');
  assert.equal(sessions[1].accountEmailOrProvider, '');
  assert.equal(sessions[2].accountEmailOrProvider, 'official-host@example.com');

  const byokCards = aggregateByAccountAndModel(sessions.slice(0, 2));
  const byokHtml = renderToStaticMarkup(React.createElement(SessionCompactColumn, {
    isDark: false,
    isPrivacy: false,
    onAnchorPositioned() {},
    onIdleAnchorPositioned() {},
    cards: byokCards,
  }));
  assert.match(byokHtml, /Magpie/);
  assert.match(byokHtml, /第三方服务/);
  assert.doesNotMatch(byokHtml, /host-user@example\.com|官方默认直连/);

  const officialCards = aggregateByAccountAndModel(sessions.slice(2));
  const officialHtml = renderToStaticMarkup(React.createElement(SessionCompactColumn, {
    isDark: false,
    isPrivacy: false,
    onAnchorPositioned() {},
    onIdleAnchorPositioned() {},
    cards: officialCards,
  }));
  assert.match(officialHtml, /official-host@example\.com/);
});

test('host CDP helper orders three hosts, normalizes vscode alias, and guards argv support', () => {
  const ordered = resolveOrderedHostCdpStatuses([
    {
      host_type: 'vscode',
      name: 'VS Code',
      is_installed: true,
      is_running: true,
      debug_enabled: false,
      argv_configured: false,
      needs_restart: false,
      target_count: 0,
      injected_count: 0,
      is_injected: false,
      state: 'debug_disabled',
    },
    {
      host_type: 'app',
      name: 'Antigravity App',
      is_installed: true,
      is_running: true,
      debug_enabled: true,
      debug_port: 9222,
      argv_configured: false,
      needs_restart: false,
      target_count: 2,
      injected_count: 1,
      is_injected: true,
      state: 'injected',
    },
  ]);

  assert.deepEqual(
    ordered.map((h) => h.hostKey),
    ['app', 'ide', 'extension'],
  );
  assert.equal(ordered[0].resolvedState, 'injected');
  assert.equal(ordered[1].resolvedState, 'not_installed');
  assert.equal(ordered[2].resolvedState, 'debug_disabled');

  assert.equal(supportsArgvDebugEnable('app'), false);
  assert.equal(supportsArgvDebugEnable('ide'), true);
  assert.equal(supportsArgvDebugEnable('extension'), true);

  const summary = summarizeHostCdpOverview(ordered);
  assert.equal(summary.injectedCount, 1);
  assert.equal(summary.debugDisabledCount, 1);
  assert.equal(summary.hasInjected, true);
  assert.equal(summary.hasReady, false);
  assert.equal(summary.hasDebugDisabled, true);

  const cfg = normalizeComposerConfig({ auto_inject: true, optimize_style: 'unknown', optimize_model: 'gemini-3-flash' });
  assert.equal(cfg.auto_inject, true);
  assert.equal(cfg.optimize_style, 'concise');
  assert.equal(cfg.optimize_model, 'gemini-3-flash');
  assert.equal(cfg.optimize_custom_prompt, undefined);
  assert.equal(cfg.optimize_disable_workspace, undefined);
  assert.equal(cfg.optimize_include_rules, undefined);
  assert.equal(cfg.optimize_disable_history, undefined);
  assert.equal(
    buildOptimizeSettingsSummaryMeta(cfg, '已自定义', '仅纯文本', (n) => `${n} 项上下文`, '通用默认'),
    '通用默认 · 2 项上下文',
  );

  const customCfg = normalizeComposerConfig({
    auto_inject: true,
    optimize_custom_prompt: '  保留专有名词\r\n控制在3条以内  ',
    optimize_disable_workspace: true,
    optimize_include_rules: true,
    optimize_disable_history: false,
  });
  assert.equal(customCfg.optimize_custom_prompt, '保留专有名词\n控制在3条以内');
  assert.equal(customCfg.optimize_disable_workspace, true);
  assert.equal(customCfg.optimize_include_rules, true);
  assert.equal(customCfg.optimize_disable_history, undefined);
  assert.equal(
    buildOptimizeSettingsSummaryMeta(customCfg, '已自定义', '仅纯文本', (n) => `${n} 项上下文`),
    '已自定义 · 2 项上下文',
  );
  const plainCfg = normalizeComposerConfig({
    auto_inject: true,
    optimize_disable_workspace: true,
    optimize_disable_history: true,
  });
  assert.equal(
    buildOptimizeSettingsSummaryMeta(plainCfg, '已自定义', '仅纯文本', (n) => `${n} 项上下文`, '通用默认'),
    '通用默认 · 仅纯文本',
  );
});

test('HUD sidebar quota config preserves sidebar preferences and ignores deprecated slot fields', () => {
  const cfg = normalizeComposerConfig({
    hide_pool_quota: true,
    pool_sidebar: {
      enabled: true, expanded: true, show_pool_quota: true, pool_family: 'both', pool_window: '5h',
      show_host_account: true, show_account_quota: true, show_dispatch_account: true, compact_top_bar: true,
    },
    pool_quota_slots: [
      { position: 'footer', family: 'claude', window: 'weekly', show_members: true },
      { position: 'header', family: 'both', window: 'daily' },
      { position: 'fold', family: 'gemini' },
    ],
  });
  // 已移除的历史字段（show_dispatch_account / compact_top_bar / pool_quota_slots）归一化时自动丢弃，不报错。
  assert.deepEqual(cfg.pool_sidebar, {
    enabled: true, expanded: true, show_pool_quota: true, pool_family: 'both', pool_window: '5h',
    show_host_account: true, show_account_quota: true,
  });
  assert.equal(cfg.pool_quota_slots, undefined);
  assert.equal(cfg.hide_pool_quota, true);
  const next = normalizeComposerConfig({ ...cfg, hide_pool_quota: false, auto_inject: true });
  assert.deepEqual(next.pool_sidebar, cfg.pool_sidebar);
  assert.equal(next.hide_pool_quota, undefined);

  // 配置弹窗只负责左侧额度卡片：顶部预览区固定、零 Toggle 开关、无任何输入框槽位项。
  const dialogHtml = renderToStaticMarkup(React.createElement(HostPoolQuotaDialogBody, {
    sidebar: next.pool_sidebar,
    hasAnyVisible: true,
    isSavingConfig: false,
    onUpdateSidebar: () => {},
    onRestoreDefault: () => {},
  }));
  assert.match(dialogHtml, /data-testid="pool-quota-pinned-preview"/);
  assert.match(dialogHtml, /data-testid="pool-quota-scroll-controls"/);
  assert.doesNotMatch(dialogHtml, /role="switch"/);
  assert.match(dialogHtml, /aria-expanded="true"/);
  assert.match(dialogHtml, /默认状态/);
  assert.match(dialogHtml, /展开/);
  assert.match(dialogHtml, /收起/);
  assert.match(dialogHtml, /宿主账号/);
  assert.match(dialogHtml, /宿主额度/);
  assert.doesNotMatch(dialogHtml, /输入框顶部|信息行|折叠时|当前调度账号|精简输入框顶栏|统计行|输入栏/);
});

test('optimization selector follows only the marked default and never substitutes for a saved ID', () => {
  const options = [
    { id: '  ', display_name: 'Invalid' },
    { id: ' model-a ', display_name: ' Official A ', group_name: 'Official' },
    { id: 'model-a', display_name: 'Duplicate' },
    { id: 'byok-b', display_name: ' ', group_name: 'BYOK', is_default: true },
  ];
  const choices = buildOptimizeModelChoices(options);
  assert.deepEqual(choices.map(({ value, id, display_name }) => [value, id, display_name]), [
    ['', 'byok-b', 'byok-b'], // 返回默认保存空串；固定同一个模型仍保存精确 ID。
    ['model-a', 'model-a', 'Official A'],
    ['byok-b', 'byok-b', 'byok-b'],
  ]);
  const render = (activeModel, list) => renderToStaticMarkup(React.createElement(OptimizeModelSelector, {
    activeModel, optimizeModelOptions: list, isSavingConfig: false, onSelectModel: assert.fail,
  }));
  // 同名目录项不能把旧版请求 ID 显示成新版模型。
  const aliasIDs = ['gemini-2.5-flash-lite', 'gemini-3.5-flash-lite'];
  const aliases = aliasIDs.map((id) => ({ id, display_name: 'Gemini 3.5 Flash Lite' }));
  aliases[1].is_default = true;
  assert.ok(render('', aliases).includes(`>默认 · ${aliasIDs[1]}</span>`));
  assert.ok(render('', options).includes('>默认 · byok-b</span>'));
  assert.ok(render('', [{ ...aliases[0], is_default: false }]).includes(zhCN.composerHudOptimizeModelNoDefault));
  for (const [list, label] of [[[], zhCN.composerHudOptimizeModelEmpty], [null, zhCN.composerHudOptimizeModelListUnavailable]]) {
    const html = render('', list);
    assert.ok(html.includes(label) && html.includes('disabled=""'));
  }
  for (const id of aliasIDs) {
    const html = render(id, aliases);
    assert.ok(html.includes(`>${id}</span>`), 'the saved request ID must be visible without hovering');
    assert.ok(html.includes(`aria-label="提示词优化模型: ${id}"`));
  }
  const unavailable = zhCN.composerHudOptimizeModelUnavailable.replace('$model', 'removed-id');
  for (const list of [options, [], [options[0]]]) {
    const html = render('removed-id', list);
    assert.ok(html.includes(unavailable));
    assert.ok(!html.includes('默认 · byok-b'));
    assert.ok(html.includes(list === options ? zhCN.composerHudOptimizeModelChoose : zhCN.composerHudOptimizeModelEmpty));
    assert.equal(html.includes('disabled=""'), list !== options);
  }
  assert.ok(render('byok-b', options).includes('aria-label="提示词优化模型: byok-b"'));
  assert.ok(render('removed-id', null).includes(zhCN.composerHudOptimizeModelListUnavailable));
  assert.ok(!render('removed-id', null).includes(unavailable), 'an RPC failure cannot prove the model was removed');
});

test('下一句预测默认跟随优化模型，关闭后隐藏选择器并保留独立模型', async () => {
  const options = [{ id: 'light', is_default: true }, { id: 'chosen' }, { id: 'custom' }];
  const choices = buildOptimizeModelChoices(options, zhCN.composerHudPredictionFollowOptimize);
  assert.deepEqual(choices.map(({ value }) => value), ['', 'light', 'chosen', 'custom']);
  const store = useHostCdpStore.getState();
  const base = normalizeComposerConfig({ optimize_model: 'chosen' });
  let saved = base;
  StudioApi.saveComposerConfig = async (cfg) => { saved = cfg; };
  StudioService.getComposerConfig = async () => saved;
  store.applyComposerConfig(base);
  const render = (View) => renderToStaticMarkup(React.createElement(View, {
    statuses: [], config: useHostCdpStore.getState().config, optimizeModelOptions: options,
  }));
  for (const View of [HostComposerCdpPanelView, HostComposerCdpDialogContent]) {
    const html = render(View);
    assert.match(html, /role="switch" aria-checked="true" aria-label="下一句预测"/);
    assert.ok(html.includes(zhCN.composerHudPredictionDesc));
    assert.ok(html.includes('aria-label="预测模型: 跟随提示词优化模型"'));
  }
  await store.saveConfig({ prediction_model: ' custom ' });
  await store.saveConfig({ disable_prompt_prediction: true });
  await store.saveConfig({ optimize_model: 'light' });
  assert.deepEqual(saved, { ...base, optimize_model: 'light', prediction_model: 'custom', disable_prompt_prediction: true });
  const off = render(HostComposerCdpDialogContent);
  assert.match(off, /role="switch" aria-checked="false" aria-label="下一句预测"(?! disabled)/);
  assert.ok(!off.includes('aria-label="预测模型:'));
  await store.saveConfig({ disable_prompt_prediction: false });
  assert.ok(render(HostComposerCdpPanelView).includes('aria-label="预测模型: custom"'));
  await store.saveConfig({ prediction_model: '' });
  assert.deepEqual(saved, { ...base, optimize_model: 'light' });
});

test('reloading optimization options does not write or migrate the saved ID', async () => {
  const store = useHostCdpStore.getState();
  let saves = 0;
  StudioApi.saveComposerConfig = async () => { saves++; };
  for (const saved of ['', 'removed-id']) {
    const late = deferred();
    store.applyComposerConfig({ optimize_model: saved });
    StudioService.getPromptOptimizeModelOptions = () => late.promise;
    const oldRequest = store.fetchOptimizeModelOptions();
    const refreshed = [{ id: 'new-default', is_default: true }];
    StudioService.getPromptOptimizeModelOptions = async () => refreshed;
    await store.fetchOptimizeModelOptions();
    late.resolve([{ id: 'older-option', is_default: true }]);
    await oldRequest;
    assert.deepEqual(useHostCdpStore.getState().optimizeModelOptions, refreshed);
    StudioService.getPromptOptimizeModelOptions = async () => { throw new Error('offline'); };
    await store.fetchOptimizeModelOptions();
    assert.equal(useHostCdpStore.getState().optimizeModelOptions, null);
    assert.equal(useHostCdpStore.getState().config.optimize_model, saved);
  }
  assert.equal(saves, 0);
});

test('model options arriving first cannot overwrite an unread HUD configuration', async () => {
  const store = useHostCdpStore.getState();
  const pending = deferred();
  let saved;
  StudioService.getComposerConfig = () => pending.promise;
  StudioApi.saveComposerConfig = async (cfg) => { saved = cfg; };
  const loading = store.fetchConfig();
  const options = [{ id: 'chosen' }];
  StudioApi.getPromptOptimizeModelOptions = async () => options;
  await store.fetchOptimizeModelOptions();
  assert.equal((await store.saveConfig({ optimize_model: 'chosen' })).ok, false);
  assert.equal(saved, undefined);
  for (const View of [HostComposerCdpPanelView, HostComposerCdpDialogContent]) {
    const html = renderToStaticMarkup(React.createElement(View, {
      statuses: [], config: store.config, configLoaded: false, optimizeModelOptions: options,
    }));
    assert.ok(html.includes(zhCN.composerHudConfigNotReady));
    assert.ok(!html.includes('aria-haspopup="menu"') && !html.includes('role="switch"'));
  }
  pending.resolve({ auto_inject: true, optimize_style: 'concise', optimize_model: 'prior' });
  await loading;
  StudioService.getComposerConfig = async () => saved;
  assert.equal((await store.saveConfig({ optimize_model: 'chosen' })).ok, true);
  assert.deepEqual(saved, { auto_inject: true, optimize_style: 'concise', optimize_model: 'chosen' });
});

test('关闭章鱼巡游后修改模型仍保持关闭，重新开启时恢复旧版 HUD 配置格式', async () => {
  const store = useHostCdpStore.getState();
  let saved;
  StudioApi.saveComposerConfig = async (cfg) => { saved = cfg; };
  StudioService.getComposerConfig = async () => saved;
  store.applyComposerConfig({ auto_inject: true });
  await store.saveConfig({ hide_octopus: true });
  await store.saveConfig({ optimize_model: 'chosen' });
  assert.deepEqual(saved, { auto_inject: true, hide_octopus: true, optimize_style: 'concise', optimize_model: 'chosen' });
  await store.saveConfig({ hide_octopus: false });
  assert.deepEqual(saved, { auto_inject: true, optimize_style: 'concise', optimize_model: 'chosen' });
});

test('a written but unconfirmed config is not treated as defaults and refresh restores editing', async () => {
  const store = useHostCdpStore.getState();
  const prior = { auto_inject: true, optimize_style: 'concise', optimize_model: 'prior' };
  store.applyComposerConfig(prior);
  let persisted, writes = 0;
  StudioApi.saveComposerConfig = async (cfg) => { persisted = cfg; writes++; };
  StudioService.getComposerConfig = async () => { throw new Error('offline'); };
  const res = await store.saveConfig({ optimize_model: 'chosen' });
  assert.equal(res.ok, false);
  assert.equal(res.writtenButUnconfirmed, true);
  assert.equal(persisted.optimize_model, 'chosen');
  assert.deepEqual(useHostCdpStore.getState().config, prior);
  assert.equal(useHostCdpStore.getState().configLoaded, false);
  StudioService.getComposerConfig = async () => null;
  await store.fetchConfig();
  assert.equal(useHostCdpStore.getState().configLoaded, false);
  assert.equal((await store.saveConfig({ auto_inject: false })).ok, false);
  assert.equal(writes, 1);
  StudioService.getComposerConfig = async () => persisted;
  await store.fetchConfig();
  assert.equal(useHostCdpStore.getState().configLoaded, true);
  assert.deepEqual(useHostCdpStore.getState().config, persisted);
});

test('HostComposerCdpPanelView renders host states, argv enable CTA, restart hint, inject/stop and styles', async () => {
  const sampleStatuses = [
    {
      host_type: 'app',
      name: 'Antigravity App',
      is_installed: true,
      is_running: true,
      debug_enabled: true,
      debug_port: 9222,
      argv_configured: false,
      needs_restart: false,
      target_count: 1,
      injected_count: 1,
      is_injected: true,
      state: 'injected',
      last_error: 'app/target: Target.setAutoAttach: unsupported',
    },
    {
      host_type: 'ide',
      name: 'Antigravity IDE',
      is_installed: true,
      is_running: true,
      debug_enabled: false,
      argv_configured: false,
      needs_restart: false,
      target_count: 0,
      injected_count: 0,
      is_injected: false,
      state: 'debug_disabled',
      last_error: 'argv.json syntax error',
    },
    {
      host_type: 'extension',
      name: 'VS Code',
      is_installed: true,
      is_running: true,
      debug_enabled: false,
      argv_configured: true,
      needs_restart: true,
      target_count: 0,
      injected_count: 0,
      is_injected: false,
      state: 'debug_disabled',
    },
  ];
  const sampleConfig = {
    auto_inject: true,
    optimize_style: 'coding',
    optimize_model: '',
  };
  const sampleModelOptions = [
    { id: 'gemini-3-flash-low', display_name: 'Gemini 3 Flash (Low)', group_name: 'Gemini 3' },
    { id: 'byok-fast', display_name: 'BYOK Fast', group_name: 'BYOK' },
  ];
  const noop = () => {};

  const html = renderToStaticMarkup(
    React.createElement(HostComposerCdpPanelView, {
      statuses: sampleStatuses,
      statusesLoaded: true,
      config: sampleConfig,
      optimizeModelOptions: sampleModelOptions,
      onRefresh: noop,
      onEnableDebug: noop,
      onInject: noop,
      onStop: noop,
      onSaveConfigPatch: noop,
    }),
  );
  assert.ok(html.includes(zhCN.composerHudTitle));
  assert.ok(html.includes(zhCN.composerHudStateInjected));
  assert.ok(html.includes(zhCN.composerHudStateDebugDisabled));
  assert.ok(html.includes(zhCN.composerHudEnableDebugBtn));
  assert.ok(html.includes(zhCN.composerHudRestartRequiredHint));
  assert.ok(html.includes(zhCN.composerHudStopAllBtn));
  assert.ok(html.includes(zhCN.composerHudAutoInjectLabel));
  assert.ok(html.includes(zhCN.composerHudConcisePolicyBadge));
  assert.ok(!html.includes('结构化'));
  assert.ok(!html.includes('工程向'));
  assert.ok(html.includes(zhCN.composerHudOptimizeModelLabel));
  assert.ok(html.includes(zhCN.composerHudOptimizeModelNoDefault));
  assert.ok(!html.includes(sampleModelOptions[0].display_name));
  assert.ok(!html.includes(sampleStatuses[0].last_error));
  assert.ok(html.includes(sampleStatuses[1].last_error));
  assert.ok(!html.includes('端口 9222'));
  assert.ok(!html.includes('注入目标 1/1'));
  assert.ok(!html.includes('个窗口'));

  const settingsHtml = renderToStaticMarkup(
    React.createElement(HostComposerCdpPanelView, {
      statuses: sampleStatuses,
      statusesLoaded: true,
      config: { ...sampleConfig, optimize_model: sampleModelOptions[0].id },
      optimizeModelOptions: sampleModelOptions,
      onRefresh: noop,
      onEnableDebug: noop,
      onInject: noop,
      onStop: noop,
      onSaveConfigPatch: noop,
    }),
  );
  assert.ok(settingsHtml.includes(zhCN.composerHudConcisePolicyBadge));
  assert.ok(settingsHtml.includes(zhCN.composerHudOptimizeModelDesc));
  assert.ok(settingsHtml.includes(sampleModelOptions[0].display_name));
  assert.ok(settingsHtml.includes(zhCN.composerHudAutoInjectDesc));
  assert.ok(!settingsHtml.includes(sampleStatuses[0].last_error));
  assert.ok(settingsHtml.includes(sampleStatuses[1].last_error));
  assert.ok(settingsHtml.indexOf('data-cdp-host-row="extension"') < settingsHtml.indexOf(zhCN.composerHudManualStopHint));

  const settingsOffHtml = renderToStaticMarkup(
    React.createElement(HostComposerCdpPanelView, {
      statuses: sampleStatuses,
      statusesLoaded: true,
      config: { ...sampleConfig, auto_inject: false },
      activePet: {
        status: 'supported',
        host_theme_mode: 'light',
        theme_name: '小章爱划水',
        pet: { hash: 'octo', mode: 'both', light: { builtin: true, dual_sheet: true, rows_per_mode: 4, display_size: 44, ground_offset_y: 9 } },
      },
      activePetLoaded: true,
      optimizeModelOptions: sampleModelOptions,
      onRefresh: noop,
      onEnableDebug: noop,
      onInject: noop,
      onStop: noop,
      onSaveConfigPatch: noop,
    }),
  );
  assert.ok(!settingsOffHtml.includes(zhCN.composerHudManualStopHint));
  assert.match(settingsOffHtml, /role="switch" aria-checked="true" aria-label="输入框精灵"/);
  assert.ok(settingsOffHtml.includes('小章爱划水'));

  // Verify store enableDebug marks restartNoticeHosts and clears once debug_enabled turns true
  let enabledHost = '';
  StudioApi.enableHostCDPDebug = async (host) => {
    enabledHost = host;
  };
  StudioApi.getHostCDPStatus = async () => [{ ...sampleStatuses[1], argv_configured: true, needs_restart: true }];
  const enableRes = await useHostCdpStore.getState().enableDebug('ide');
  assert.equal(enableRes.ok, true);
  assert.equal(enabledHost, 'ide');
  assert.equal(useHostCdpStore.getState().restartNoticeHosts.ide, true);

  useHostCdpStore.getState().setStatuses([{ ...sampleStatuses[1], debug_enabled: true, state: 'ready' }]);
  assert.equal(useHostCdpStore.getState().restartNoticeHosts.ide, undefined);

  // 未运行宿主开启调试端口时不误弹重启提示
  StudioApi.getHostCDPStatus = async () => [{ ...sampleStatuses[1], is_running: false, argv_configured: true, state: 'not_running' }];
  const enableStoppedRes = await useHostCdpStore.getState().enableDebug('ide');
  assert.equal(enableStoppedRes.ok, true);
  assert.equal(useHostCdpStore.getState().restartNoticeHosts.ide, undefined);

  let injected = '';
  StudioApi.injectHostComposer = async (host) => {
    injected = host;
  };
  const injectRes = await useHostCdpStore.getState().injectHost('all');
  assert.equal(injectRes.ok, true);
  assert.equal(injected, 'all');
  assert.equal(useHostCdpStore.getState().pendingActionHost, null);

  StudioApi.stopHostComposer = async () => {
    throw new Error('stop failed');
  };
  const stopRes = await useHostCdpStore.getState().stopHost('vscode');
  assert.equal(stopRes.ok, false);
  assert.equal(stopRes.error, 'stop failed');
  assert.equal(useHostCdpStore.getState().pendingActionHost, null);
  assert.equal(useHostCdpStore.getState().lastError, 'stop failed');

  // Verify saveConfig rollback on failure
  useHostCdpStore.getState().applyComposerConfig({ auto_inject: false, optimize_style: 'concise', optimize_model: '' });
  StudioApi.saveComposerConfig = async () => {
    throw new Error('disk readonly');
  };
  const failSave = await useHostCdpStore.getState().saveConfig({ optimize_style: 'structured' });
  assert.equal(failSave.ok, false);
  assert.equal(failSave.error, 'disk readonly');
  assert.equal(useHostCdpStore.getState().configLoaded, true);
  assert.equal(useHostCdpStore.getState().config.optimize_style, 'concise');
});

test('HostComposerCdpHeaderControlView and HostComposerCdpDialogContent render compact header states and modal content', () => {
  const noop = () => {};
  const injectedStatuses = [
    {
      host_type: 'app',
      name: 'Antigravity App',
      is_installed: true,
      is_running: true,
      debug_enabled: true,
      debug_port: 63283,
      argv_configured: false,
      needs_restart: false,
      target_count: 2,
      injected_count: 2,
      is_injected: true,
      state: 'injected',
    },
    {
      host_type: 'ide',
      name: 'Antigravity IDE',
      is_installed: true,
      is_running: true,
      debug_enabled: false,
      argv_configured: false,
      needs_restart: false,
      target_count: 0,
      injected_count: 0,
      is_injected: false,
      state: 'debug_disabled',
      last_error: 'argv.json syntax error',
    },
  ];
  const readyStatuses = [
    {
      host_type: 'app',
      name: 'Antigravity App',
      is_installed: true,
      is_running: true,
      debug_enabled: true,
      debug_port: 63283,
      argv_configured: false,
      needs_restart: false,
      target_count: 1,
      injected_count: 0,
      is_injected: false,
      state: 'ready',
    },
  ];
  const attentionStatuses = [
    {
      host_type: 'ide',
      name: 'Antigravity IDE',
      is_installed: true,
      is_running: true,
      debug_enabled: false,
      argv_configured: false,
      needs_restart: false,
      target_count: 0,
      injected_count: 0,
      is_injected: false,
      state: 'debug_disabled',
      last_error: 'argv.json syntax error',
    },
  ];

  const activeHeaderHtml = renderToStaticMarkup(
    React.createElement(HostComposerCdpHeaderControlView, {
      statuses: injectedStatuses,
      statusesLoaded: true,
      onOpenDialog: noop,
    }),
  );
  assert.ok(activeHeaderHtml.includes(zhCN.composerHudHeaderLabel));
  assert.ok(activeHeaderHtml.includes('已启用 1 个'));
  assert.ok(activeHeaderHtml.includes('aria-haspopup="dialog"'));
  assert.equal((activeHeaderHtml.match(/<button/g) ?? []).length, 1);
  assert.ok(!activeHeaderHtml.includes('aria-pressed'));
  assert.ok(activeHeaderHtml.includes(zhCN.composerHudHeaderConfigureTooltip));

  const readyHeaderHtml = renderToStaticMarkup(
    React.createElement(HostComposerCdpHeaderControlView, {
      statuses: readyStatuses,
      statusesLoaded: true,
      onOpenDialog: noop,
    }),
  );
  assert.ok(readyHeaderHtml.includes('1 就绪'));
  assert.ok(readyHeaderHtml.includes('aria-haspopup="dialog"'));

  const attentionHeaderHtml = renderToStaticMarkup(
    React.createElement(HostComposerCdpHeaderControlView, {
      statuses: attentionStatuses,
      statusesLoaded: true,
      onOpenDialog: noop,
    }),
  );
  assert.ok(attentionHeaderHtml.includes(zhCN.composerHudHeaderAttention));

  const idleHeaderHtml = renderToStaticMarkup(
    React.createElement(HostComposerCdpHeaderControlView, {
      statuses: [],
      statusesLoaded: true,
      onOpenDialog: noop,
    }),
  );
  assert.ok(idleHeaderHtml.includes(zhCN.composerHudHeaderIdle));

  const busyClosingHtml = renderToStaticMarkup(
    React.createElement(HostComposerCdpHeaderControlView, {
      statuses: injectedStatuses,
      statusesLoaded: true,
      pendingActionHost: 'all',
      onOpenDialog: noop,
    }),
  );
  assert.ok(busyClosingHtml.includes(zhCN.composerHudHeaderBusy));
  assert.ok(!busyClosingHtml.includes('disabled=""'));

  const loadingHeaderHtml = renderToStaticMarkup(
    React.createElement(HostComposerCdpHeaderControlView, {
      statuses: [], statusesLoaded: false, onOpenDialog: noop,
    }),
  );
  assert.ok(loadingHeaderHtml.includes(zhCN.composerHudHeaderLoading));

  const dialogContentHtml = renderToStaticMarkup(
    React.createElement(HostComposerCdpDialogContent, {
      statuses: injectedStatuses,
      statusesLoaded: true,
      config: { auto_inject: true, hide_octopus: true, optimize_style: 'structured', optimize_model: 'gemini-3-flash' },
      optimizeModelOptions: [
        { id: 'gemini-3-flash', display_name: 'Gemini 3 Flash', group_name: 'Gemini 3' },
      ],
      onRefresh: noop,
      onEnableDebug: noop,
      onInject: noop,
      onStop: noop,
      onSaveConfigPatch: noop,
    }),
  );
  assert.ok(dialogContentHtml.includes(zhCN.composerHudDialogHostsSection));
  assert.ok(dialogContentHtml.includes(zhCN.composerHudDialogPrefsSection));
  assert.ok(dialogContentHtml.includes(zhCN.composerHudConcisePolicyBadge));
  assert.ok(dialogContentHtml.includes(zhCN.composerHudStopAllBtn));
  assert.ok(dialogContentHtml.includes(zhCN.composerHudEnableDebugBtn));
  assert.ok(dialogContentHtml.includes('Gemini 3 Flash'));
  assert.ok(dialogContentHtml.includes(zhCN.composerHudAutoInjectHint));
  assert.ok(dialogContentHtml.includes(zhCN.composerHudManualStopHint));
  assert.ok(dialogContentHtml.indexOf(zhCN.composerHudAutoInjectLabel) < dialogContentHtml.indexOf(zhCN.composerHudDialogHostsSection));
  assert.equal((dialogContentHtml.match(/role="switch"/g) ?? []).length, 5);
  assert.ok(dialogContentHtml.includes(`aria-label="${zhCN.composerHudPoolTitle}"`));
  assert.ok(dialogContentHtml.includes('data-testid="pool-quota-settings-trigger"'));
  assert.ok(dialogContentHtml.includes('aria-haspopup="dialog"'));
  assert.ok(dialogContentHtml.includes(zhCN.composerHudPoolCustomize));
  assert.match(dialogContentHtml, /role="switch" aria-checked="false" aria-label="输入框精灵"/);
  assert.ok(dialogContentHtml.includes(zhCN.composerHudPetUnavailableBadge), '未选中带宠物主题时显示不可用提示并禁用配置');
  assert.match(dialogContentHtml, /data-testid="pet-tuning-trigger"[^>]*disabled/);

  const multiStagePet = {
    status: 'supported',
    host_theme_mode: 'light',
    theme_name: '码农进化论',
    pet_name: 'Dev Evolution',
    pet: {
      hash: 'dev-evo',
      mode: 'both',
      light: {
        sprite_data_url: 'data:image/png;base64,AAAA',
        rows_per_mode: 5,
        display_size: 64,
        facing: 'left',
        rendering: 'auto',
        ground_offset_y: 5,
        stages: [
          { id: 'mid', min_context_pct: 30, sprite_data_url: 'data:image/png;base64,BBBB', rows_per_mode: 5 },
          { id: 'senior', min_context_pct: 60, sprite_data_url: 'data:image/png;base64,CCCC', rows_per_mode: 5 },
        ],
      },
    },
  };
  const singleStagePet = {
    status: 'supported',
    host_theme_mode: 'dark',
    theme_name: '小章爱划水',
    pet: {
      hash: 'octo',
      mode: 'both',
      dark: { builtin: true, dual_sheet: true, rows_per_mode: 4, display_size: 44, facing: 'left', rendering: 'pixelated', ground_offset_y: 9 },
    },
  };

  // 支持宠物的主题下启用“外观与节奏”入口且展示当前配置摘要
  const dialogWithPetHtml = renderToStaticMarkup(React.createElement(HostComposerCdpDialogContent, {
    statuses: injectedStatuses,
    statusesLoaded: true,
    config: normalizeComposerConfig({ auto_inject: true, hide_octopus: false, pet_size_scale: 120, pet_speed_scale: 140, pet_stage_thresholds: [25, 60] }),
    activePet: multiStagePet,
    activePetLoaded: true,
    optimizeModelOptions: [],
    onRefresh: noop, onEnableDebug: noop, onInject: noop, onStop: noop, onSaveConfigPatch: noop,
  }));
  assert.ok(dialogWithPetHtml.includes(zhCN.composerHudPetTuneTitle));
  assert.ok(dialogWithPetHtml.includes('120% · 1.4x · 25/60%'));
  assert.ok(!dialogWithPetHtml.includes(zhCN.composerHudPetUnavailableBadge));

  // 不含宠物的主题禁止开启宠物与调校
  const noPetRowHtml = renderToStaticMarkup(React.createElement(HostPetSettingRow, {
    config: normalizeComposerConfig({ hide_octopus: false }),
    activePet: { status: 'no_pet', theme_name: '北欧雪原' },
    activePetLoaded: true,
    isSavingConfig: false,
    onSaveConfigPatch() {},
  }));
  assert.ok(noPetRowHtml.includes('北欧雪原'));
  assert.match(noPetRowHtml, /data-testid="pet-tuning-trigger"[^>]*disabled/);
  assert.match(noPetRowHtml, /role="switch" aria-checked="false" aria-label="输入框精灵"[^>]*disabled/);

  // 调校弹窗：三形态主题展示形态切换预览与三形态阈值，单形态主题隐藏形态阈值
  const multiDialogHtml = renderToStaticMarkup(React.createElement(HostPetTuningDialogBody, {
    config: normalizeComposerConfig({ pet_size_scale: 125, pet_speed_scale: 140, pet_stage_thresholds: [25, 65] }),
    activePet: multiStagePet,
    isSavingConfig: false,
    onSaveConfigPatch() {},
    onDismiss() {},
  }));
  assert.ok(multiDialogHtml.includes('码农进化论'));
  assert.ok(multiDialogHtml.includes(zhCN.composerHudPetStagesLabel));
  assert.ok(multiDialogHtml.includes(zhCN.composerHudPetResetAll));
  const singleDialogHtml = renderToStaticMarkup(React.createElement(HostPetTuningDialogBody, {
    config: normalizeComposerConfig({ pet_size_scale: 100, pet_speed_scale: 100 }),
    activePet: singleStagePet,
    isSavingConfig: false,
    onSaveConfigPatch() {},
    onDismiss() {},
  }));
  assert.ok(singleDialogHtml.includes('小章爱划水'));
  assert.ok(!singleDialogHtml.includes(zhCN.composerHudPetStagesLabel), '单形态主题不展示形态切换阈值');
  assert.equal(resolveActivePetPreviewModel(multiStagePet, false)?.stages.length, 3);
  assert.equal(resolveActivePetPreviewModel(singleStagePet, false)?.hasStages, false);
  assert.equal(buildPetSummaryMeta(normalizeComposerConfig({ pet_size_scale: 120, pet_speed_scale: 140, pet_stage_thresholds: [25, 60] }), false), '120% · 1.4x');
  assert.equal(normalizePetSpeedScale(100), undefined);
  assert.equal(normalizePetSpeedScale(20), 50);
  assert.equal(normalizePetSpeedScale(260), 200);
  assert.equal(formatSpeedMultiplier(140), '1.4x');
  assert.deepEqual(resolveStagePair([]), null);
  assert.deepEqual(resolveStagePair([40]), [40, 70]);
  assert.deepEqual(resolveStagePair([60, 25]), [25, 60]);
  assert.deepEqual(updateStagePairAt([30, 60], 0, 75), [59, 60]);
  assert.deepEqual(updateStagePairAt([30, 60], 1, 20), [30, 31]);
  assert.match(dialogContentHtml, /role="switch" aria-checked="true" aria-label="聊天文件快捷菜单"/);
  assert.ok(dialogContentHtml.includes(zhCN.composerHudFileActionsDesc));
  assert.match(dialogContentHtml, /data-testid="optimize-settings-trigger"/);
  const optDialogHtml = renderToStaticMarkup(React.createElement(HostOptimizeSettingsDialogBody, {
    draft: { customPrompt: '保持精炼', shortcut: 'Mod+KeyP', includeWorkspace: true, includeRules: false, includeHistory: true },
    charCount: 4,
    disabled: false,
    onChange() {},
  }));
  assert.ok(optDialogHtml.includes(zhCN.composerHudOptimizeCustomPromptLabel));
  assert.ok(optDialogHtml.includes(zhCN.composerHudOptimizeContextWorkspaceLabel));
  assert.ok(optDialogHtml.includes(zhCN.composerHudOptimizeContextRulesLabel));
  assert.ok(optDialogHtml.includes(zhCN.composerHudOptimizeContextHistoryLabel));
  assert.ok(optDialogHtml.includes(zhCN.composerHudOptimizePresetsLabel));
  assert.ok(optDialogHtml.includes('排障修 Bug'));
  assert.ok(optDialogHtml.includes('data-testid="restore-default-optimize-prompt"'));
  assert.ok(optDialogHtml.includes('data-testid="optimize-shortcut-section"'));
  assert.ok(optDialogHtml.includes('data-testid="optimize-shortcut-warning"'));
  assert.ok(optDialogHtml.includes(zhCN.composerHudOptimizePromptStatusCustom));

  // 快捷键归一化、三端键帽格式化与事件录制校验
  assert.equal(normalizeOptimizeShortcut(DEFAULT_OPTIMIZE_SHORTCUT), '');
  assert.equal(normalizeOptimizeShortcut('option+KeyP'), '');
  assert.equal(normalizeOptimizeShortcut('none'), DISABLED_OPTIMIZE_SHORTCUT);
  assert.equal(normalizeOptimizeShortcut('Mod+KeyC'), '');
  assert.deepEqual(formatOptimizeShortcutTokens('', true), ['⌥', 'P']);
  assert.deepEqual(formatOptimizeShortcutTokens('', false), ['Alt', 'P']);
  assert.deepEqual(formatOptimizeShortcutTokens('Mod+Quote', true), ['⌘', "'"]);
  assert.deepEqual(formatOptimizeShortcutTokens('Mod+Quote', false), ['Ctrl', "'"]);
  assert.deepEqual(formatOptimizeShortcutTokens('none', true), []);
  assert.deepEqual(
    captureOptimizeShortcutFromEvent({ code: 'KeyP', altKey: true }, true),
    { status: 'ok', stored: '', softConflict: false },
  );
  assert.deepEqual(
    captureOptimizeShortcutFromEvent({ code: 'KeyP', metaKey: true }, true),
    { status: 'ok', stored: 'Mod+KeyP', softConflict: true },
  );
  assert.deepEqual(
    captureOptimizeShortcutFromEvent({ code: 'KeyC', ctrlKey: true }, false),
    { status: 'error', reason: 'reservedKey' },
  );
  assert.deepEqual(
    captureOptimizeShortcutFromEvent({ code: 'KeyP', shiftKey: true }, true),
    { status: 'error', reason: 'needModifier' },
  );
  assert.deepEqual(captureOptimizeShortcutFromEvent({ code: 'Backspace' }, true), { status: 'disable' });
  assert.deepEqual(captureOptimizeShortcutFromEvent({ code: 'Escape' }, true), { status: 'cancel' });

  // 未自定义时，文本框直接展示通用默认提示词且保存归一化为空串（不污染配置）
  const editableDefault = resolveEditableOptimizePrompt('', 'zh-CN');
  assert.equal(editableDefault, DEFAULT_OPTIMIZE_PROMPT_ZH);
  assert.equal(isDefaultOptimizePromptText(editableDefault), true);
  assert.equal(serializeOptimizePromptForSave(editableDefault), '');
  assert.equal(serializeOptimizePromptForSave('优先使用中文并控制在 3 条内'), '优先使用中文并控制在 3 条内');

  const optDialogDefaultHtml = renderToStaticMarkup(React.createElement(HostOptimizeSettingsDialogBody, {
    draft: { customPrompt: editableDefault, shortcut: '', includeWorkspace: true, includeRules: false, includeHistory: true },
    charCount: editableDefault.length,
    disabled: false,
    onChange() {},
  }));
  assert.ok(optDialogDefaultHtml.includes(DEFAULT_OPTIMIZE_PROMPT_ZH));
  assert.ok(optDialogDefaultHtml.includes(zhCN.composerHudOptimizePromptStatusDefault));
  assert.equal(optDialogDefaultHtml.includes('restore-default-optimize-prompt'), false);

  // 在默认提示词状态下点击场景预设直接替换默认（不冲突），全部取消后自动回落到默认提示词
  const firstPreset = toggleOptimizePresetInPrompt(editableDefault, OPTIMIZE_SCENE_PRESETS[2], 'zh-CN');
  assert.equal(firstPreset.includes(DEFAULT_OPTIMIZE_PROMPT_ZH), false);
  const combined = toggleOptimizePresetInPrompt(firstPreset, OPTIMIZE_SCENE_PRESETS[0], 'zh-CN');
  assert.equal(isOptimizePresetActive(combined, OPTIMIZE_SCENE_PRESETS[2]), true);
  assert.equal(isOptimizePresetActive(combined, OPTIMIZE_SCENE_PRESETS[0]), true);
  const removedOne = toggleOptimizePresetInPrompt(combined, OPTIMIZE_SCENE_PRESETS[2], 'zh-CN');
  assert.equal(isOptimizePresetActive(removedOne, OPTIMIZE_SCENE_PRESETS[2]), false);
  assert.equal(isOptimizePresetActive(removedOne, OPTIMIZE_SCENE_PRESETS[0]), true);
  const removedAll = toggleOptimizePresetInPrompt(removedOne, OPTIMIZE_SCENE_PRESETS[0], 'zh-CN');
  assert.equal(removedAll, DEFAULT_OPTIMIZE_PROMPT_ZH);

  const dialogOffHtml = renderToStaticMarkup(
    React.createElement(HostComposerCdpDialogContent, {
      statuses: injectedStatuses,
      statusesLoaded: true,
      config: { auto_inject: false, optimize_style: 'concise', optimize_model: '' },
      optimizeModelOptions: [],
      onRefresh: noop,
      onEnableDebug: noop,
      onInject: noop,
      onStop: noop,
      onSaveConfigPatch: noop,
    }),
  );
  assert.ok(!dialogOffHtml.includes(zhCN.composerHudManualStopHint));
});

test('overview target cards and ticker attributions keep unified action labels across thinking, auxiliary, and local confirm', () => {
  const baseCard = {
    key: 'ide@@a@example.com@@gemini-3-flash@@false',
    accountEmailOrProvider: 'a@example.com',
    modelName: 'gemini-3-flash',
    inferenceTier: '',
    isOfficial: true,
    quotaBadgeText: '5h 90%',
    fiveHourQuotaPercent: 90,
    quotaPercent: 90,
    quotaWindow: '5h',
    activeSessionCount: 1,
    elapsedSeconds: 5,
    tokenCount: 100,
    contextTokens: 2000,
    contextBreakdown: null,
    tokensPerSecond: 40,
    timeToFirstTokenMs: 200,
    exitAlpha: 1,
    sessionIds: ['s1'],
    requestIds: ['r1'],
    phase: 'STREAMING_BACK',
    actionKind: 'thinking',
    clientSourceNames: ['Antigravity IDE'],
    sourceHost: 'ide',
    isSubagent: false,
    isActivelyWorking: true,
  };

  const thinkingHtml = renderToStaticMarkup(React.createElement(SessionCompactColumn, {
    isDark: false,
    isPrivacy: false,
    onAnchorPositioned() {},
    onIdleAnchorPositioned() {},
    cards: [baseCard],
  }));
  assert.match(thinkingHtml, /模型思考/);

  const compressionHtml = renderToStaticMarkup(React.createElement(SessionCompactColumn, {
    isDark: false,
    isPrivacy: false,
    onAnchorPositioned() {},
    onIdleAnchorPositioned() {},
    cards: [{ ...baseCard, actionKind: 'compression_task' }],
  }));
  assert.match(compressionHtml, /上下文压缩/);

  const confirmHtml = renderToStaticMarkup(React.createElement(SessionCompactColumn, {
    isDark: false,
    isPrivacy: false,
    onAnchorPositioned() {},
    onIdleAnchorPositioned() {},
    cards: [{ ...baseCard, actionKind: 'local_tool', actionLabel: '等待确认', toolCallName: 'run_command' }],
  }));
  assert.match(confirmHtml, /等待确认/);

  const bgHtml = renderToStaticMarkup(React.createElement(SessionCompactColumn, {
    isDark: false,
    isPrivacy: false,
    onAnchorPositioned() {},
    onIdleAnchorPositioned() {},
    cards: [{ ...baseCard, actionKind: 'background_task', backgroundTaskCount: 2, actionTarget: 'Gradle build' }],
  }));
  assert.match(bgHtml, /2 后台任务/);
  assert.match(bgHtml, /title="Gradle build"/);

  const attributions = buildTickerAttributions([
    {
      sessionId: 's1',
      sourceHost: 'ide',
      isOfficial: true,
      accountEmailOrProvider: 'a@example.com',
      quotaBadgeText: '5h 90%',
      fiveHourQuotaPercent: 90,
      quotaPercent: 90,
      quotaWindow: '5h',
      modelName: 'gemini-3-flash',
      inferenceTier: '',
      elapsedSeconds: 1,
      tokenCount: 10,
      contextTokens: 100,
      tokensPerSecond: 10,
      timeToFirstTokenMs: 100,
      exitAlpha: 1,
      startedAtMs: 1000,
      phase: 'DISPATCHING',
      clientSourceName: 'Antigravity IDE',
      requestId: 'req-dispatch',
      isSubagent: false,
      isActivelyWorking: true,
    },
    {
      sessionId: 's2',
      sourceHost: 'ide',
      isOfficial: true,
      accountEmailOrProvider: 'a@example.com',
      quotaBadgeText: '5h 90%',
      fiveHourQuotaPercent: 90,
      quotaPercent: 90,
      quotaWindow: '5h',
      modelName: 'gemini-3-flash',
      inferenceTier: '',
      elapsedSeconds: 2,
      tokenCount: 0,
      contextTokens: 100,
      tokensPerSecond: 0,
      timeToFirstTokenMs: 0,
      exitAlpha: 1,
      startedAtMs: 2000,
      phase: 'STREAMING_BACK',
      actionKind: 'local_tool',
      actionLabel: '等待确认',
      toolCallName: 'run_command',
      clientSourceName: 'Antigravity IDE',
      requestId: 'req-confirm',
      isSubagent: false,
      isActivelyWorking: true,
    },
    {
      sessionId: 's3',
      sourceHost: 'ide',
      isOfficial: true,
      accountEmailOrProvider: 'a@example.com',
      quotaBadgeText: '5h 90%',
      fiveHourQuotaPercent: 90,
      quotaPercent: 90,
      quotaWindow: '5h',
      modelName: 'gemini-3-flash',
      inferenceTier: '',
      elapsedSeconds: 5,
      tokenCount: 0,
      contextTokens: 100,
      tokensPerSecond: 0,
      timeToFirstTokenMs: 0,
      exitAlpha: 1,
      startedAtMs: 3000,
      phase: 'STREAMING_BACK',
      actionKind: 'background_task',
      actionLabel: '后台任务',
      backgroundTaskCount: 1,
      actionTarget: 'Package release build',
      clientSourceName: 'Antigravity IDE',
      requestId: 'local_bg_s3',
      isSubagent: false,
      isActivelyWorking: true,
    },
  ], [], 'zh-CN', false);

  assert.equal(attributions[0].statusText, '分发请求');
  assert.equal(attributions[1].statusText, '等待确认');
  assert.equal(attributions[2].statusText, '后台任务');
  assert.equal(attributions[2].actionTarget, 'Package release build');
  assert.equal(attributions[2].backgroundTaskCount, 1);

  const enAttributions = buildTickerAttributions([
    {
      sessionId: 's4',
      sourceHost: 'ide',
      isOfficial: true,
      accountEmailOrProvider: 'a@example.com',
      quotaBadgeText: '5h 90%',
      fiveHourQuotaPercent: 90,
      quotaPercent: 90,
      quotaWindow: '5h',
      modelName: 'gemini-3-flash',
      inferenceTier: '',
      elapsedSeconds: 5,
      tokenCount: 0,
      contextTokens: 100,
      tokensPerSecond: 0,
      timeToFirstTokenMs: 0,
      exitAlpha: 1,
      startedAtMs: 4000,
      phase: 'STREAMING_BACK',
      actionKind: 'background_task',
      backgroundTaskCount: 2,
      actionTarget: 'CI monitor',
      clientSourceName: 'Antigravity IDE',
      requestId: 'local_bg_s4',
      isSubagent: false,
      isActivelyWorking: true,
    },
  ], [], 'en-US', false);
  assert.equal(enAttributions[0].statusText, '2 Background Tasks');
});

test('resolveModelBrand falls back to protocol vendor and apiProvider for abstract product names', () => {
  assert.equal(
    resolveModelBrand('Agent Mode (Argon)', {
      vendor: 'MODEL_PROVIDER_GOOGLE',
      apiProvider: 'API_PROVIDER_GOOGLE_GEMINI',
      modelId: 'MODEL_PLACEHOLDER_M668',
    }),
    'GEMINI',
  );
  assert.equal(
    resolveModelBrand('DeepSeek-V4.1-Flash', {
      vendor: 'MODEL_PROVIDER_OPENAI',
      apiProvider: 'API_PROVIDER_OPENAI',
      modelId: 'deepseek-v4.1-flash',
    }),
    'DEEPSEEK',
  );
  assert.equal(
    resolveModelBrand('GLM-5.3-Flash', {
      vendor: 'openai-compatible',
      modelId: 'glm-5.3-flash',
    }),
    'CUSTOM',
  );
});

test('TopologyTickerBar merges in-flight subagent and parent session logs into a single parent card', () => {
  const activeSessions = normalizeTopologySessions(
    [
      {
        request_id: 'req-sub-live',
        session_id: 'child-conv-99',
        parent_session_id: 'parent-conv-1',
        subagent_task: '分析拓扑渲染细节',
        source_host: 'app',
        client_source_name: 'Antigravity App',
        account_email: 'worker@example.com',
        is_official: true,
        model_name: 'gemini-4-flash',
        flow_phase: 'THINKING',
        is_subagent: true,
      },
    ],
    () => 5000,
  );
  assert.equal(activeSessions[0].parentSessionId, 'parent-conv-1');
  assert.equal(activeSessions[0].subagentTask, '分析拓扑渲染细节');

  const html = renderToStaticMarkup(
    React.createElement(TopologyTickerBar, {
      activeSessions,
      recentLogs: [
        log('req-parent-done', {
          timestamp: 4000,
          session_id: 'parent-conv-1',
          session_title: '项目可维护性重构与优化',
          client_source: 'Antigravity App',
          routed_account_email: 'worker@example.com',
          is_subagent: false,
          model_id: 'gemini-4-flash',
        }),
        log('req-sub-done', {
          timestamp: 4500,
          session_id: 'child-conv-88',
          session_title: '项目可维护性重构与优化',
          client_source: 'Antigravity App',
          routed_account_email: 'worker@example.com',
          is_subagent: true,
          model_id: 'gemini-4-flash',
          extra_metadata_json: '{"parent_session_id":"parent-conv-1","subagent_task":"检查图标对齐"}',
        }),
      ],
    }),
  );

  // 同一父会话（1 条主会话 + 1 条已完成子代理 + 1 条在途子代理）只渲染为一张卡片（3 条）
  assert.equal(html.match(/项目可维护性重构与优化/g)?.length, 1);
  assert.match(html, /3 条/);
});

test('useOverviewStore setState(initialState, true) resets in-flight proxy locks and refresh buffers', async () => {
  const pending = deferred();
  StudioApi.injectHostProxy = () => pending.promise;
  StudioApi.getHosts = async () => [];
  useOverviewStore.setState({ hosts: [{ type: 'app', integration_state: 'DIRECT' }] });
  const togglePromise = useOverviewStore.getState().toggleHostProxy('app', true);
  assert.equal(useOverviewStore.getState()._hostProxyOperations.app, true);
  useOverviewStore.setState(initialState, true);
  assert.deepEqual(useOverviewStore.getState()._hostProxyOperations, {});
  assert.equal(useOverviewStore.getState()._logsDuringRefresh, null);
  pending.resolve();
  await togglePromise;
});

test('toggleHostProxy ownership guard prevents unsettled round-1 from deleting round-2 lock or rolling back across reset', async () => {
  for (const round1Rejects of [true, false]) {
    const rpc1 = deferred();
    const rpc2 = deferred();
    let getHostsCalls = 0;
    StudioApi.injectHostProxy = () => rpc1.promise;
    StudioApi.restoreHostProxy = () => rpc2.promise;
    StudioApi.getHosts = async () => {
      getHostsCalls++;
      return [{ type: 'standalone_app', integration_state: 'DIRECT' }];
    };

    useOverviewStore.setState({ hosts: [{ type: 'app', integration_state: 'DIRECT' }] });
    const round1 = useOverviewStore.getState().toggleHostProxy('app', true).catch((err) => err);
    assert.deepEqual(useOverviewStore.getState()._hostProxyOperations, { app: true });

    useOverviewStore.setState(initialState, true);
    useOverviewStore.setState({ hosts: [{ type: 'standalone_app', integration_state: 'MANAGED' }] });

    const round2 = useOverviewStore.getState().toggleHostProxy('standalone_app', false);
    assert.deepEqual(useOverviewStore.getState()._hostProxyOperations, { app: true });
    assert.equal(useOverviewStore.getState().hosts[0].integration_state, 'DIRECT');

    if (round1Rejects) rpc1.reject(new Error('late round-1 failure'));
    else rpc1.resolve();
    await round1;

    // Round 1 结算既不能删除 Round 2 的锁，也不能回滚 Round 2 的宿主状态或触发冗余对账。
    assert.deepEqual(useOverviewStore.getState()._hostProxyOperations, { app: true });
    assert.equal(useOverviewStore.getState().hosts[0].integration_state, 'DIRECT');
    assert.equal(getHostsCalls, 0);
    await assert.rejects(useOverviewStore.getState().toggleHostProxy('app', true), { message: currentMessage('hostProxyInProgress') });

    rpc2.resolve();
    await round2;
    assert.deepEqual(useOverviewStore.getState()._hostProxyOperations, {});
    assert.equal(getHostsCalls, 1);
  }

  // Round 1 启动 -> setState(initialState, true) -> 无 Round 2 情况下 Round 1 reject 也不回滚已重置的 hosts
  const orphanRpc = deferred();
  let orphanGetHostsCalls = 0;
  StudioApi.injectHostProxy = () => orphanRpc.promise;
  StudioApi.getHosts = async () => { orphanGetHostsCalls++; return []; };
  useOverviewStore.setState({ hosts: [{ type: 'app', integration_state: 'DIRECT' }] });
  const orphanOp = useOverviewStore.getState().toggleHostProxy('app', true).catch((err) => err);
  useOverviewStore.setState(initialState, true);
  orphanRpc.reject(new Error('orphan failure'));
  await orphanOp;
  assert.deepEqual(useOverviewStore.getState().hosts, []);
  assert.deepEqual(useOverviewStore.getState()._hostProxyOperations, {});
  assert.equal(orphanGetHostsCalls, 0);
});

test('advanceTickerQueue enforces >=1s dwell per item and terminal state, retains queued short requests, and pauses on hover/collapse', () => {
  assert.ok(TICKER_MIN_DWELL_MS >= 1000);
  assert.ok(TICKER_IDLE_HOLD_MS >= TICKER_MIN_DWELL_MS);

  const item = (id, isPending, timestamp = 1000) => ({
    id,
    isPending,
    timestamp,
    responseModel: isPending ? '' : 'gemini-4-neon',
  });

  const state = createTickerQueueState(false);

  // 1. req-1 进入并展示；5 秒后变为终态，同时 req-2 排队，req-1 终态仍需至少停留 MIN_DWELL_MS
  let step = advanceTickerQueue(state, [item('req-1', true, 100)], new Set(['req-1']), false, 0);
  assert.equal(step.currentItem?.id, 'req-1');
  assert.equal(step.queuedCount, 0);

  step = advanceTickerQueue(
    state,
    [item('req-1', false, 100), item('req-2', true, 200)],
    new Set(['req-2']),
    false,
    5000,
  );
  assert.equal(step.currentItem?.id, 'req-1');
  assert.equal(step.currentItem?.isPending, false);
  assert.equal(step.queuedCount, 1);
  assert.equal(step.nextDelayMs, TICKER_MIN_DWELL_MS);

  // 2. 终态停留不足 MIN_DWELL_MS 时绝不提前切走；即使 req-2 也在期间结束（liveIds 归零）也不丢弃队列
  const hoverStartAt = 5000 + TICKER_MIN_DWELL_MS - 200;
  step = advanceTickerQueue(
    state,
    [item('req-1', false, 100), item('req-2', false, 200)],
    new Set(),
    false,
    hoverStartAt,
  );
  assert.equal(step.currentItem?.id, 'req-1');
  assert.equal(step.queuedCount, 1);

  // 3. 鼠标悬停锁定期间不累计停留时间、不切走
  step = advanceTickerQueue(
    state,
    [item('req-1', false, 100), item('req-2', false, 200)],
    new Set(),
    false,
    hoverStartAt,
    { pauseAdvance: true },
  );
  assert.equal(step.currentItem?.id, 'req-1');
  assert.equal(step.nextDelayMs, Infinity);

  const hoverEndAt = hoverStartAt + 3000;
  step = advanceTickerQueue(
    state,
    [item('req-1', false, 100), item('req-2', false, 200)],
    new Set(),
    false,
    hoverEndAt,
    { pauseAdvance: true },
  );
  assert.equal(step.currentItem?.id, 'req-1');
  assert.equal(step.nextDelayMs, Infinity);

  // 移开鼠标后再走完剩余 200ms，平滑切到 req-2
  step = advanceTickerQueue(
    state,
    [item('req-1', false, 100), item('req-2', false, 200)],
    new Set(),
    false,
    hoverEndAt,
    { pauseAdvance: false },
  );
  assert.equal(step.currentItem?.id, 'req-1');
  assert.equal(step.nextDelayMs, 200);

  const switchTo2At = hoverEndAt + 200;
  step = advanceTickerQueue(
    state,
    [item('req-1', false, 100), item('req-2', false, 200)],
    new Set(),
    false,
    switchTo2At,
  );
  assert.equal(step.currentItem?.id, 'req-2');
  assert.equal(step.queuedCount, 0);
  assert.equal(step.nextDelayMs, TICKER_IDLE_HOLD_MS);

  // 4. req-2 处于余韵窗口（已过 MIN_DWELL_MS 但未到 IDLE_HOLD_MS）时，req-3 到来直接切换而不闪回 idle
  step = advanceTickerQueue(
    state,
    [item('req-2', false, 200), item('req-3', true, 300)],
    new Set(['req-3']),
    false,
    switchTo2At + TICKER_MIN_DWELL_MS,
  );
  assert.equal(step.currentItem?.id, 'req-3');
  assert.equal(step.queuedCount, 0);

  // 5. req-3 结束后等待满 IDLE_HOLD_MS 才温和回落空闲态
  const req3DoneAt = switchTo2At + TICKER_MIN_DWELL_MS + 400;
  step = advanceTickerQueue(state, [item('req-3', false, 300)], new Set(), false, req3DoneAt);
  assert.equal(step.currentItem?.id, 'req-3');
  assert.equal(step.nextDelayMs, TICKER_IDLE_HOLD_MS);

  step = advanceTickerQueue(state, [item('req-3', false, 300)], new Set(), false, req3DoneAt + TICKER_IDLE_HOLD_MS);
  assert.equal(step.currentItem, null);
});



test('清理和重试遵守启动选择，预检不可用时保留错误', async () => {
  const notice = useNotificationStore.getState;
  const hostName = 'Antigravity App';
  const t = (key, params) => translateMessage('zh-CN', key, params);
  const mountWithPrompt = (prompt) => {
    let actions;
    function Harness() {
      actions = useHostOperations({ t, s: ZH_DICT });
      if (!actions.preflightPrompt) actions.setPreflightPrompt(prompt);
      return null;
    }
    renderToStaticMarkup(React.createElement(Harness));
    return actions;
  };
  const mixedPrompt = { hostKey: 'app', hostTitle: hostName, action: 'start', result: { status: 'failed', local_gemini_api_key_active: true } };
  const actions = mountWithPrompt(mixedPrompt);
  let launches = 0;
  const host = { type: 'app', is_running: true };
  StudioApi.controlHostProcess = async () => { launches++; return { success: true }; };
  StudioApi.clearHostLocalGeminiApiKey = async () => {};
  StudioApi.getHosts = StudioApi.refreshHosts = async () => [host];
  StudioApi.getUpstreamHealth = async () => ({ status: 'healthy' });
  StudioService.prepareHostLaunch = async () => ({ status: 'ok', reused_recent_sync: true });
  try {
    await actions.handleClearPreflightLocalApiKey(false);
    assert.equal(launches, 0);
    assert.equal(notice().notice?.message, t('hostLocalApiKeyClearedRestartNotice', { hostName }));
    StudioService.prepareHostLaunch = async () => ({ status: 'warning', local_gemini_api_key_active: true });
    await actions.handleRetryPreflightAndLaunch();
    assert.equal(launches, 0);
    StudioService.prepareHostLaunch = async () => ({ status: 'failed', error_kind: 'location_unsupported' });
    await actions.handleRetryPreflightAndLaunch();
    assert.equal(launches, 0);
    assert.equal(notice().notice?.message, ZH_DICT.upstreamHealthStillIssueNotice);
    const pending = deferred();
    StudioService.prepareHostLaunch = () => pending.promise;
    const retry = actions.handleRetryPreflightAndLaunch();
    await actions.handleForceLaunchFromPreflight();
    assert.equal(launches, 0);
    pending.reject(new Error('bridge $& disconnected'));
    await retry;
    assert.equal(notice().notice?.message, t('hostActionFailed', { host: hostName, error: 'bridge $& disconnected' }));
    StudioService.prepareHostLaunch = async () => { throw new Error('bridge disconnected'); };
    await actions.handleClearPreflightLocalApiKey(true);
    assert.equal(launches, 0);
    assert.match(notice().notice?.message, /bridge disconnected/);
    StudioService.prepareHostLaunch = async () => ({ status: 'ok', reused_recent_sync: true });
    await actions.handleClearPreflightLocalApiKey(true);
    assert.equal(launches, 1);

    // 混合失败态（节点异常 + 本地密钥冲突）强制启动应提示跳过预检而非仅保留密钥
    await mountWithPrompt(mixedPrompt).handleForceLaunchFromPreflight();
    assert.equal(launches, 2);
    assert.equal(notice().notice?.message, t('hostLaunchPreflightForceLaunchedNotice', { hostName }));

    // 仅本地密钥警告时强制启动才提示保留本地密钥
    const warningPrompt = { hostKey: 'app', hostTitle: hostName, action: 'start', result: { status: 'warning', local_gemini_api_key_active: true } };
    await mountWithPrompt(warningPrompt).handleForceLaunchFromPreflight();
    assert.equal(launches, 3);
    assert.equal(notice().notice?.message, t('hostLaunchPreflightKeptLocalKeyNotice', { hostName }));
  } finally {
    notice().reset();
  }
});

test('HostComposerCdpPanelView separates inject and stop loading states', () => {
  const partialStatuses = [
    {
      host_type: 'app',
      host_name: 'Antigravity App',
      installed: true,
      running: true,
      debug_enabled: true,
      is_injected: true,
      state: 'injected',
    },
    {
      host_type: 'ide',
      host_name: 'Antigravity IDE',
      installed: true,
      running: true,
      debug_enabled: true,
      is_injected: false,
      state: 'ready',
    },
    {
      host_type: 'vscode',
      host_name: 'VS Code',
      installed: true,
      running: false,
      debug_enabled: false,
      is_injected: false,
      state: 'not_running',
    },
  ];
  const baseProps = {
    statuses: partialStatuses,
    statusesLoaded: true,
    config: { auto_inject: true, optimize_style: 'concise', optimize_model: '' },
    optimizeModelOptions: null,
    restartNoticeHosts: {},
    isProbing: false,
    isSavingConfig: false,
    onRefresh: async () => {},
    onEnableDebug: async () => {},
    onInject: async () => {},
    onStop: async () => {},
    onToggleAutoInject: async () => {},
    onChangeStyle: async () => {},
    onChangeOptimizeModel: async () => {},
  };

  const injectAllHtml = renderToStaticMarkup(React.createElement(HostComposerCdpPanelView, {
    ...baseProps,
    pendingActionHost: 'all',
    pendingActionKind: 'inject',
  }));
  assert.match(injectAllHtml, /启用中\.\.\./);
  assert.match(injectAllHtml, /animate-spin/);
  assert.doesNotMatch(injectAllHtml, /停用中\.\.\./);
  assert.match(injectAllHtml, /全部停用/);

  const injectSingleHtml = renderToStaticMarkup(React.createElement(HostComposerCdpPanelView, {
    ...baseProps,
    pendingActionHost: 'ide',
    pendingActionKind: 'inject',
  }));
  assert.match(injectSingleHtml, /启用中\.\.\./);
  assert.match(injectSingleHtml, /全部启用/);
  assert.doesNotMatch(injectSingleHtml, /停用中\.\.\./);
});

test('useHostCdpStore.injectHost keeps loading until host state transitions to injected', async () => {
  const prevInject = StudioApi.injectHostComposer;
  const prevGetStatus = StudioApi.getHostCDPStatus;
  try {
    StudioApi.injectHostComposer = async () => {};
    StudioApi.getHostCDPStatus = async () => [{
      host_type: 'ide',
      host_name: 'Antigravity IDE',
      installed: true,
      running: true,
      debug_enabled: true,
      is_injected: false,
      state: 'ready',
    }];

    const pendingInject = useHostCdpStore.getState().injectHost('ide');
    await new Promise((resolve) => setTimeout(resolve, 40));

    assert.equal(useHostCdpStore.getState().pendingActionHost, 'ide');
    assert.equal(useHostCdpStore.getState().pendingActionKind, 'inject');

    useHostCdpStore.getState().setStatuses([{
      host_type: 'ide',
      host_name: 'Antigravity IDE',
      installed: true,
      running: true,
      debug_enabled: true,
      is_injected: true,
      state: 'injected',
    }]);

    const result = await pendingInject;
    assert.equal(result.ok, true);
    assert.equal(useHostCdpStore.getState().pendingActionHost, null);
    assert.equal(useHostCdpStore.getState().pendingActionKind, null);
  } finally {
    StudioApi.injectHostComposer = prevInject;
    StudioApi.getHostCDPStatus = prevGetStatus;
  }
});

test('OverviewTopologySection ignores fully retired exit_alpha=0 sessions on the stage', () => {
  const hosts = [
    { type: 'app', is_installed: true, is_running: true, integration_state: 'MANAGED', configuration_state: 'CONFIGURED' },
  ];
  const activeSessions = [
    {
      request_id: 'ghost-retired-1',
      session_id: 'sess-ghost-1',
      source_host: 'app',
      account_email: 'ghost@example.com',
      model_name: 'gemini-4-hydrogen',
      flow_phase: 'COMPLETED',
      exit_alpha: 0,
      is_retiring: true,
    },
    {
      request_id: 'live-req-1',
      session_id: 'sess-live-1',
      source_host: 'app',
      account_email: 'live@example.com',
      model_name: 'gemini-4-neon-xhigh',
      flow_phase: 'THINKING',
      exit_alpha: 1,
      is_retiring: false,
    },
  ];
  const html = renderToStaticMarkup(React.createElement(OverviewTopologySection, {
    hosts,
    activeSessions,
    summary: { proxy_port: 8321, is_running: true, active_reqs: 1 },
  }));

  const targetCardKeys = [];
  let hostPinCount = 0;
  new HTMLRewriter()
    .on('[data-topo-card-key]', {
      element(card) { targetCardKeys.push(card.getAttribute('data-topo-card-key')); },
    })
    .on('[data-topo-host="app"] .studio-topology-pin', {
      element() { hostPinCount += 1; },
    })
    .transform(html);

  assert.equal(targetCardKeys.length, 1, 'exit_alpha=0 ghost session must not occupy a target card slot');
  assert.ok(targetCardKeys[0].includes('live@example.com'));
  assert.equal(hostPinCount, 1, 'exit_alpha=0 ghost session must not render an orphan host pin');
  assert.doesNotMatch(html, /\(2 会话\)/);
  assert.match(html, /\(1 会话\)/);
});
