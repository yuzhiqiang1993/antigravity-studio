import assert from 'node:assert/strict';
import { afterEach, test } from 'bun:test';
import React, { act } from 'react';
import { createRoot } from 'react-dom/client';
import { renderToStaticMarkup } from 'react-dom/server';
import { CustomProviderView } from '../src/screens/Models/components/CustomProviderView';
import { ZH_DICT } from '../src/i18n';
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
const nonStreaming = 'non-streaming';
const streaming = 'streaming';
const toolRequest = (model, mode = nonStreaming) => ['StudioService.TestModelConnection', {
  binding_id: model.binding_id,
  check_tools: true,
  ...(mode === streaming ? { tool_probe_stream: true } : {}),
}];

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
    status: (model = target, mode = nonStreaming) => latest.toolTestStatuses[model.binding_id]?.[mode],
    get detail() { return latest.failureDetail; },
    probe: (...bindings) => act(async () => {
      for (const binding of bindings) void latest.handleTestTools(binding, nonStreaming);
    }),
    probeStreaming: (...bindings) => act(async () => {
      for (const binding of bindings) void latest.handleTestTools(binding, streaming);
    }),
    open: (model, status, mode = nonStreaming) => act(() => latest.handleOpenToolTestFailure(model, mode, status)),
    testConnection: (model) => act(async () => { void latest.handleTestSingleModel(model); }),
    testProvider: () => act(async () => { void latest.handleTestProvider(provider.id, [target.binding_id]); }),
    renderCards: () => renderToStaticMarkup(React.createElement(CustomProviderView, {
      provider,
      models: [target],
      modelTestStatuses: latest.modelTestStatuses,
      toolTestStatuses: latest.toolTestStatuses,
      isProviderTesting: false,
      compressionPolicyAssignments: [],
      onTestTools: latest.handleTestTools,
      onOpenToolTestFailure: latest.handleOpenToolTestFailure,
    })),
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
  assert.equal(ui.status().status, 'PENDING');
  assert.equal(ui.status(other).error, 'Probe RPC rejected');
  await act(() => ui.calls[0].resolve(missingTool));
  const failure = ui.status();
  assert.deepEqual([failure.status, failure.statusCode, failure.error], ['ERROR', 200, 'Missing tool call']);
  await ui.open(target, failure);
  await ui.render({ ...structuredClone(config), config_revision: 2,
    providers: [{ ...provider, name: 'Renamed', models_endpoint: 'https://p.example.invalid/models',
      headers: { 'X-Second': 'b', 'X-First': 'a' } }, { ...config.providers[1] }],
    provider_model_bindings: [{ ...target, display_name: 'Renamed model', enabled: false }, { ...other }] });
  assert.equal(ui.status(), failure);
  assert.deepEqual([ui.detail.toolTestMode, ui.detail.errorMessage], [nonStreaming, 'Missing tool call']);
  await act(async () => { void ui.detail.onRetry(); });
  assert.deepEqual(ui.calls[2].args, toolRequest(target));
  assert.equal(ui.detail, null);
  await act(() => ui.calls[2].resolve(success));
  assert.deepEqual([ui.status().status, ui.status(other).status], ['SUCCESS', 'ERROR']);
});

test('卡片按需发起流式和非流式探测，同模型的结果和失败重试各自更新', async () => {
  const ui = await mount();
  const idle = ui.renderCards();
  assert.ok(idle.includes(`aria-label="${ZH_DICT.modelsTestTools} · model-a"`));
  assert.ok(idle.includes(`aria-label="${ZH_DICT.modelsTestStreamingTools} · model-a"`));
  assert.equal(ui.calls.length, 0);

  await ui.probeStreaming(target, target);
  assert.deepEqual(ui.calls.map(({ args }) => args), [toolRequest(target, streaming)]);
  assert.equal(ui.status(target, streaming).status, 'PENDING');
  assert.equal(ui.status(), undefined);
  const streamingPending = ui.renderCards();
  assert.ok(streamingPending.includes(`aria-label="${ZH_DICT.modelsTestTools} · model-a"`));
  assert.ok(streamingPending.includes(`aria-label="${ZH_DICT.modelsStreamingToolTesting} · model-a"`));

  await ui.probe(target, target);
  assert.deepEqual(ui.calls.map(({ args }) => args), [toolRequest(target, streaming), toolRequest(target)]);
  await act(() => ui.calls[0].resolve(missingTool));
  const streamingFailure = ui.status(target, streaming);
  assert.equal(streamingFailure.status, 'ERROR');
  assert.equal(ui.status().status, 'PENDING');
  await ui.open(target, streamingFailure, nonStreaming);
  assert.equal(ui.detail, null);
  await ui.open(target, streamingFailure, streaming);
  const detail = ui.detail;
  assert.deepEqual([detail.toolTestMode, detail.errorMessage], [streaming, 'Missing tool call']);
  await act(() => ui.calls[1].resolve(success));
  assert.equal(ui.detail, detail);
  const nonStreamingSuccess = ui.status();
  const results = ui.renderCards();
  assert.ok(results.includes(ZH_DICT.modelsToolTestPassed));
  assert.ok(results.includes(ZH_DICT.modelsStreamingToolTestFailureDetails));

  await act(async () => { void detail.onRetry(); void detail.onRetry(); });
  assert.equal(ui.calls.length, 3);
  assert.deepEqual(ui.calls[2].args, toolRequest(target, streaming));
  assert.equal(ui.detail, null);
  assert.equal(ui.status(), nonStreamingSuccess);
  await act(() => ui.calls[2].resolve(success));
  assert.equal(ui.status(target, streaming).status, 'SUCCESS');
  assert.equal(ui.status(), nonStreamingSuccess);
});

test('普通连通性和批量测试不会请求工具探测或覆盖两种工具探测结果', async () => {
  const ui = await mount();
  await ui.probe(target);
  await ui.probeStreaming(target);
  await ui.testConnection(target);
  assert.deepEqual(ui.calls[2].args, ['StudioService.TestModelConnection', {
    binding_id: target.binding_id,
    model_id: target.provider_model_id,
  }]);
  await act(() => {
    ui.calls[0].resolve(success);
    ui.calls[1].resolve(missingTool);
    ui.calls[2].resolve(success);
  });
  const nonStreamingResult = ui.status();
  const streamingResult = ui.status(target, streaming);
  await ui.testProvider();
  assert.deepEqual(ui.calls[3].args, ['StudioService.TestProviderModels', provider.id]);
  await act(() => ui.calls[3].resolve([{ ...success, binding_id: target.binding_id }]));
  assert.equal(ui.status(), nonStreamingResult);
  assert.equal(ui.status(target, streaming), streamingResult);
});

test('连接换回原值后，过期的成功和异常均不会覆盖当前探测', async () => {
  const ui = await mount();
  await ui.probe(target, other);
  await ui.probeStreaming(target);
  const otherPending = ui.status(other);
  await ui.render(withProvider({ base_url: 'https://new.example.invalid/v1' }));
  assert.equal(ui.status(), undefined);
  assert.equal(ui.status(target, streaming), undefined);
  assert.equal(ui.status(other), otherPending);
  await ui.probe(target);
  await ui.render(config);
  await ui.probe(target, target);
  await ui.probeStreaming(target, target);
  assert.equal(ui.calls.length, 6);
  const currentPending = ui.status();
  const currentStreamingPending = ui.status(target, streaming);
  await act(() => {
    ui.calls[0].resolve(success);
    ui.calls[1].resolve(success);
    ui.calls[2].resolve(success);
    ui.calls[3].reject(new Error('Expired RPC error'));
  });
  assert.equal(ui.status(), currentPending);
  assert.equal(ui.status(target, streaming), currentStreamingPending);
  assert.equal(ui.status(other).status, 'SUCCESS');
  await act(() => {
    ui.calls[4].resolve(missingTool);
    ui.calls[5].resolve(success);
  });
  assert.equal(ui.status().error, 'Missing tool call');
  assert.equal(ui.status(target, streaming).status, 'SUCCESS');
});

for (const mode of [nonStreaming, streaming]) {
  test(`凭据更换后 ${mode} 的旧失败详情关闭，旧入口和重试均失效`, async () => {
    const ui = await mount();
    await (mode === streaming ? ui.probeStreaming(target) : ui.probe(target));
    await act(() => ui.calls[0].resolve(missingTool));
    const failure = ui.status(target, mode);
    await ui.open(target, failure, mode);
    const retry = ui.detail.onRetry;
    await ui.render(withProvider({ api_key: 'fixture-key-new' }));
    assert.equal(ui.detail, null);
    assert.equal(ui.status(target, mode), undefined);
    await ui.open(target, failure, mode);
    await act(async () => { void retry(); });
    assert.equal(ui.detail, null);
    assert.equal(ui.calls.length, 1);
  });
}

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
    assert.equal(ui.status(), undefined);
    assert.equal(ui.status(other)?.status, invalidateOther ? undefined : 'SUCCESS');
  });
}
