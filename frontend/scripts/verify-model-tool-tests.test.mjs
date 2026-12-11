import assert from 'node:assert/strict';
import { afterEach, test } from 'bun:test';
import React, { act } from 'react';
import { createRoot } from 'react-dom/client';
import { useModelConnectionTests } from '../src/screens/Models/hooks/useModelConnectionTests';

const originalWindow = globalThis.window;
const originalAct = globalThis.IS_REACT_ACT_ENVIRONMENT;
const originalRuntime = globalThis.mygo;
let root;
afterEach(async () => {
  if (root) await act(() => root.unmount());
  root = null;
  globalThis.window = originalWindow;
  globalThis.IS_REACT_ACT_ENVIRONMENT = originalAct;
  globalThis.mygo = originalRuntime;
});

const provider = {
  id: 'p', name: 'Provider', protocol: 'openai_chat_completions', base_url: 'https://p.example.invalid/v1',
  api_key: 'fixture-key', headers: { 'X-First': 'a', 'X-Second': 'b' }, request_timeout_ms: 10000,
};
const target = { binding_id: 'a', provider_config_id: 'p', provider_model_id: 'model-a' };
const other = { binding_id: 'b', provider_config_id: 'q', provider_model_id: 'model-b' };
const config = {
  providers: [provider, { ...provider, id: 'q', base_url: 'https://q.example.invalid/v1' }],
  provider_model_bindings: [target, other],
  outbound_proxy: { mode: 'manual', protocol: 'http', host: 'proxy.example.invalid', port: 3128,
    auth: { username: 'fixture', password: 'fixture-password' } },
};
const labels = { modelsToolTestNoResult: 'No conclusive result' };
const success = { status: 'success', latency_ms: 12 };
const missingTool = { status: 'error', status_code: 200, message: 'Missing tool call' };
const toolRequest = (model) => ['StudioService.TestModelConnection', { binding_id: model.binding_id, check_tools: true }];

async function mount(initial = config) {
  globalThis.window = { HTMLIFrameElement: class {} };
  globalThis.IS_REACT_ACT_ENVIRONMENT = true;
  root = createRoot({ nodeType: 1, tagName: 'DIV', nodeName: 'DIV', ownerDocument: { addEventListener() {} }, addEventListener() {} });
  const calls = [];
  globalThis.mygo = {
    call: (method, request) => {
      const response = Promise.withResolvers();
      calls.push({ args: [method, request], ...response });
      return response.promise;
    },
  };
  let latest;
  function TestHook({ snapshot }) {
    latest = useModelConnectionTests(labels, snapshot, 8321);
    return null;
  }
  const render = (snapshot) => act(() => root.render(React.createElement(TestHook, { snapshot })));
  await render(initial);
  return {
    calls, render,
    get status() { return latest.toolTestStatuses; },
    get detail() { return latest.failureDetail; },
    probe: (...bindings) => act(async () => {
      for (const binding of bindings) void latest.handleTestTools(binding);
    }),
    open: (model, status) => act(() => latest.handleOpenToolTestFailure(model, status)),
  };
}

function withProvider(patch) {
  return { ...config, providers: [{ ...provider, ...patch }, config.providers[1]] };
}

test('工具探测去重，配置刷新仍保留结果，当前失败可重试', async () => {
  const ui = await mount();
  await ui.probe(target, target, other);
  assert.deepEqual(ui.calls.map(({ args }) => args), [toolRequest(target), toolRequest(other)]);
  await act(() => ui.calls[1].reject(new Error('Probe RPC rejected')));
  assert.equal(ui.status.a.status, 'PENDING');
  assert.equal(ui.status.b.error, 'Probe RPC rejected');
  await act(() => ui.calls[0].resolve(missingTool));
  const failure = ui.status.a;
  assert.deepEqual([failure.status, failure.statusCode, failure.error], ['ERROR', 200, 'Missing tool call']);
  await ui.open(target, failure);
  await ui.render({ ...structuredClone(config), config_revision: 2,
    providers: [{ ...provider, name: 'Renamed', models_endpoint: 'https://p.example.invalid/models',
      headers: { 'X-Second': 'b', 'X-First': 'a' } }, { ...config.providers[1] }],
    provider_model_bindings: [{ ...target, display_name: 'Renamed model', enabled: false }, { ...other }] });
  assert.equal(ui.status.a, failure);
  assert.deepEqual([ui.detail.isToolTest, ui.detail.errorMessage], [true, 'Missing tool call']);
  await act(async () => { void ui.detail.onRetry(); });
  assert.deepEqual(ui.calls[2].args, toolRequest(target));
  assert.equal(ui.detail, null);
  await act(() => ui.calls[2].resolve(success));
  assert.deepEqual([ui.status.a.status, ui.status.b.status], ['SUCCESS', 'ERROR']);
});

test('连接换回原值后，过期的成功和异常均不会覆盖当前探测', async () => {
  const ui = await mount();
  await ui.probe(target, other);
  const otherPending = ui.status.b;
  await ui.render(withProvider({ base_url: 'https://new.example.invalid/v1' }));
  assert.equal(ui.status.a, undefined);
  assert.equal(ui.status.b, otherPending);
  await ui.probe(target);
  await ui.render(config);
  await ui.probe(target, target);
  assert.equal(ui.calls.length, 4);
  const currentPending = ui.status.a;
  await act(() => {
    ui.calls[0].resolve(success);
    ui.calls[1].resolve(success);
    ui.calls[2].reject(new Error('Expired RPC error'));
  });
  assert.equal(ui.status.a, currentPending);
  assert.equal(ui.status.b.status, 'SUCCESS');
  await act(() => ui.calls[3].resolve(missingTool));
  assert.equal(ui.status.a.error, 'Missing tool call');
});

test('凭据更换后，旧失败详情关闭且旧入口和重试均失效', async () => {
  const ui = await mount();
  await ui.probe(target);
  await act(() => ui.calls[0].resolve(missingTool));
  const failure = ui.status.a;
  await ui.open(target, failure);
  const retry = ui.detail.onRetry;
  await ui.render(withProvider({ api_key: 'fixture-key-new' }));
  assert.equal(ui.detail, null);
  assert.equal(ui.status.a, undefined);
  await ui.open(target, failure);
  await act(async () => { void retry(); });
  assert.equal(ui.detail, null);
  assert.equal(ui.calls.length, 1);
});

for (const [name, next, invalidateOther] of [
  ['协议', withProvider({ protocol: 'openai_responses' }), false],
  ['生成端点', withProvider({ generate_endpoint: 'https://p.example.invalid/probe' }), false],
  ['自定义请求头', withProvider({ header_overrides: { Authorization: 'fixture-override' } }), false],
  ['服务账号', withProvider({ credentials_file: 'fixture.json', gcp_project_id: 'project', gcp_location: 'global' }), false],
  ['模型 ID', { ...config, provider_model_bindings: [{ ...target, provider_model_id: 'new-upstream' }, other] }, false],
  ['出站代理', { ...config, outbound_proxy: { ...config.outbound_proxy, port: 1080 } }, true],
]) {
  test(`${name}变化会清除受影响的探测结果`, async () => {
    const ui = await mount();
    await ui.probe(target, other);
    await act(() => { for (const call of ui.calls) call.resolve(success); });
    await ui.render(next);
    assert.equal(ui.status.a, undefined);
    assert.equal(ui.status.b?.status, invalidateOther ? undefined : 'SUCCESS');
  });
}
