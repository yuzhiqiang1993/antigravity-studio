import assert from 'node:assert/strict';
import { afterEach, test } from 'bun:test';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { StudioApi } from '../src/ipc/bindings.ts';
import { useOverviewStore } from '../src/stores/useOverviewStore.ts';
import { TopologyTickerBar } from '../src/screens/Overview/TopologyTickerBar.tsx';
import { HostChannelColumn, getCliInstallCommand, getCliLaunchCommand } from '../src/screens/Overview/components/HostChannelColumn.tsx';
import { HOST_OFFICIAL_URL } from '../src/screens/Overview/types.ts';
import { zhCN } from '../src/i18n/zh_CN.ts';

const originalApi = { ...StudioApi };
const initialState = useOverviewStore.getState();
afterEach(() => {
  Object.assign(StudioApi, originalApi);
  useOverviewStore.setState(initialState, true);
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

test('dispatch table uses captured identity, handles missing fields and masks accounts', () => {
  const render = (logs, isPrivacy = false) => renderToStaticMarkup(React.createElement(TopologyTickerBar, {
    recentLogs: logs, latestEvent: null, isPrivacy,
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
  const upstreamMapped = render([log('upstream', {
    model_identity_json: '{"requested_model_id":"gemini-4-argon-medium","response_model_id":"gemini-4-argon-trial"}',
  })]);
  assert.match(upstreamMapped, /gemini-4-argon-medium/);
  assert.match(upstreamMapped, /gemini-4-argon-trial/);
  const failed = render([log('failed', { error_source: 'UPSTREAM_TRANSPORT' })]);
  assert.match(failed, /bg-rose-500/);
  const byok = render([log('byok', { is_official_passthrough: false, provider_name: 'Local provider' })]);
  assert.match(byok, /Local provider/);
  assert.doesNotMatch(byok, /review@example\.test|粘性会话/);

  const strategyHtml = render([
    log('s1', { routing_strategy: 'RESET_FIRST' }),
    log('s2', { routing_strategy: 'FAILOVER_RELAY' }),
  ]);
  assert.match(strategyHtml, /重置优先/);
  assert.match(strategyHtml, /故障转移/);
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
  await assert.rejects(store.toggleHostProxy('standalone_app', true), /already in progress/);
  assert.deepEqual(calls, [['restore', 'app']]);
  useOverviewStore.setState({ hosts: [
    { ...app, integration_state: 'DIRECT', version: '2' },
    { ...ide, integration_state: 'MANAGED' },
  ] });
  const error = new Error('restore failed');
  restore.reject(error);
  await Promise.resolve();
  const hosts = useOverviewStore.getState().hosts;
  assert.equal(hosts[0].integration_state, 'MANAGED');
  assert.equal(hosts[0].version, '2');
  assert.equal(hosts[1].integration_state, 'MANAGED');
  await assert.rejects(store.toggleHostProxy('app', true), /already in progress/);
  refresh.resolve(hosts);
  assert.equal(await failed, error);
  StudioApi.getHosts = async () => hosts;
  await store.toggleHostProxy('app', true);
  assert.deepEqual(calls, [['restore', 'app'], ['inject', 'app']]);
});

test('compact hosts retain path and process controls, and busy controls cannot reconnect', () => {
  const render = (hosts, operatingHost = null) => renderToStaticMarkup(React.createElement(HostChannelColumn, {
    hosts, actualPort: 8321, isDark: false, operatingHost,
    onToggleProxy() {}, onControlHost() {}, onRefreshHost() {}, onConfigurePath() {}, onAnchorPositioned() {},
  }));
  assert.match(render([]), /aria-label="配置路径"/);
  const direct = { type: 'app', is_installed: true, is_running: true, integration_state: 'DIRECT' };
  const html = render([direct]);
  assert.match(html, /aria-label="重启"/);
  assert.match(html, /aria-label="关闭"/);
  for (const type of ['app', 'extension', 'ide']) {
    for (const integration_state of ['DIRECT', 'MANAGED']) {
      const stopped = render([{ ...direct, type, integration_state, is_running: false }]);
      assert.match(stopped, /class="lucide lucide-play/, `${type}: stopped host can launch`);
      assert.doesNotMatch(stopped, /aria-label="重启"|aria-label="关闭"|title="重启此软件进程"|title="退出\/强制关闭此软件进程"/,
        `${type}: stopped host hides restart and terminate`);
      const running = render([{ ...direct, type, integration_state }]);
      assert.match(running, /aria-label="重启"|title="重启此软件进程"/, `${type}: running host can restart`);
      assert.match(running, /aria-label="关闭"|title="退出\/强制关闭此软件进程"/, `${type}: running host can terminate`);
      assert.doesNotMatch(running, /class="lucide lucide-play/, `${type}: running host hides launch`);
    }
  }
  const busy = render([direct], 'app').match(/<button\b[^>]*>[\s\S]*?<\/button>/g) || [];
  for (const label of ['接入', '重启', '关闭']) {
    const button = busy.find((item) => item.includes(label));
    assert.ok(button, label);
    assert.match(button, /disabled=""/, label);
  }
  const cli = render([{ ...direct, type: 'cli', integration_state: 'MANAGED' }]);
  assert.match(cli, /aria-label="关闭"/);
  assert.match(cli, /启动命令/);
});

test('CLI launch command uses pure agy-studio on default gateway port and prefixes CLOUD_CODE_URL only on custom ports', () => {
  assert.equal(getCliLaunchCommand(8321), 'agy-studio --dangerously-skip-permissions');
  assert.equal(getCliLaunchCommand(0), 'agy-studio --dangerously-skip-permissions');
  assert.equal(getCliLaunchCommand(-1), 'agy-studio --dangerously-skip-permissions');
  assert.equal(getCliLaunchCommand(8322), 'CLOUD_CODE_URL=http://127.0.0.1:8322 agy-studio --dangerously-skip-permissions');
  assert.equal(getCliLaunchCommand(8045), 'CLOUD_CODE_URL=http://127.0.0.1:8045 agy-studio --dangerously-skip-permissions');
});

test('CLI install command is POSIX-only and unknown platform renders official manual installation', () => {
  for (const platform of ['darwin', 'linux']) {
    assert.equal(getCliInstallCommand(platform), 'curl -fsSL https://antigravity.google/install.sh | bash');
  }
  for (const platform of ['windows', '', undefined, null, 'unknown', 'win32', 'plan9']) {
    assert.equal(getCliInstallCommand(platform), null, String(platform));
  }

  // SSR has no backend platform yet: both the cold-start and active CLI card must fail closed.
  for (const activeSessionCounts of [{}, { cli: 1 }]) {
    const html = renderToStaticMarkup(React.createElement(HostChannelColumn, {
      hosts: [], activeSessionCounts, actualPort: 8321, isDark: false,
      onToggleProxy() {}, onControlHost() {}, onRefreshHost() {}, onAnchorPositioned() {},
    }));
    assert.ok(html.includes(`href="${HOST_OFFICIAL_URL.cli}"`));
    assert.ok(html.includes(zhCN.hostCliInstallManual));
    assert.ok(html.includes(zhCN.hostCliInstallManualHint));
    assert.ok(!html.includes(zhCN.hostCliInstallPosix));
    assert.doesNotMatch(html, /curl|install\.sh|复制代码/);
  }
});

test('dispatch table defaults to at most 20 items and keeps dedicated collapse controls', () => {
  const logs = Array.from({ length: 25 }, (_, i) => log(`log-${i}`, {
    timestamp: 1000 + i,
    client_source: `Tool-${i}`,
  }));

  const html = renderToStaticMarkup(React.createElement(TopologyTickerBar, {
    recentLogs: logs,
    latestEvent: null,
    onCollapseClick() {},
  }));

  // 1. 验证调度信息折叠按钮与表格独立折叠按钮均存在
  assert.match(html, /折叠调度信息/);
  assert.match(html, /收起调度记录/);

  // 2. 验证默认最多展示 20 条记录（不会出现 21 等越界数字）
  assert.match(html, /全部 \(20\)/);
  const rowMatches = html.match(/dispatch-table-row/g) || [];
  assert.equal(rowMatches.length, 20);
  assert.match(html, /Tool-24/);
  assert.doesNotMatch(html, /Tool-4\b/);

  // 3. 验证顶部调度信息折叠 (isCollapsed=true) 时，仅折叠顶部调度信息栏，绝不隐藏或禁用底部调度记录表格
  const collapsedHtml = renderToStaticMarkup(React.createElement(TopologyTickerBar, {
    recentLogs: logs,
    latestEvent: null,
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
