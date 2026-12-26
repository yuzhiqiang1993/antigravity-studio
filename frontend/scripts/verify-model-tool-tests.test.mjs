import assert from 'node:assert/strict';
import { afterEach, spyOn, test } from 'bun:test';
import React, { act } from 'react';
import { createHookRenderer } from './react-hook-harness.mjs';
import { renderToStaticMarkup } from 'react-dom/server';
import { CustomProviderView } from '../src/screens/Models/components/CustomProviderView';
import { ModelTestFailureDetailDialog, resolveFailureDiagnosis } from '../src/screens/Models/dialogs/ModelTestFailureDetailDialog';
import { CatalogModelRowCard } from '../src/screens/Models/dialogs/CatalogModelRowCard';
import { buildFinalProviderModelBindings, toCatalogModelConfig, mergeDiscoveredCatalogModels } from '../src/screens/Models/lib/configMapper';
import * as tooltip from '../src/components/ui/StudioTooltip';
import * as backdrop from '../src/components/ui/StudioModalBackdrop';
import { usePrivacyStore } from '../src/stores/usePrivacyStore';
import { EN_DICT, ZH_DICT } from '../src/i18n';
import { useNotificationStore } from '../src/stores/useNotificationStore';
import { useProviderModelDiscovery } from '../src/screens/Models/dialogs/useProviderModelDiscovery';
import { useModelConnectionTests } from '../src/screens/Models/hooks/useModelConnectionTests';

const renderHook = createHookRenderer();
const originalRuntime = globalThis.mygo;
afterEach(() => {
  globalThis.mygo = originalRuntime;
  useNotificationStore.getState().reset();
  usePrivacyStore.setState(usePrivacyStore.getInitialState());
});

const provider = {
  id: 'p', name: 'Provider', protocol: 'openai_chat_completions', base_url: 'https://p.example.invalid/v1',
  api_key: 'fixture-key', headers: { 'X-First': 'a', 'X-Second': 'b' }, request_timeout_ms: 10000,
};
const target = {
  binding_id: 'a', provider_config_id: 'p', provider_model_id: 'model-a',
  capabilities: { roles: ['agent'], tools: true, input_modalities: ['text'], output_modalities: ['text'], input_mime_types: [], reasoning: { supported: false, levels: [] } },
};
const other = { binding_id: 'b', provider_config_id: 'q', provider_model_id: 'model-b' };
const noToolsModel = {
  binding_id: 'no-tools', provider_config_id: 'p', provider_model_id: 'model-no-tools',
  capabilities: { roles: ['agent'], tools: false, input_modalities: ['text'], output_modalities: ['text'], input_mime_types: [], reasoning: { supported: false, levels: [] } },
};
const imageOnlyModel = {
  binding_id: 'img-only', provider_config_id: 'p', provider_model_id: 'flux-image',
  capabilities: { roles: ['image_generation'], input_modalities: ['text'], output_modalities: ['image'], input_mime_types: [], reasoning: { supported: false, levels: [] } },
};
const config = {
  providers: [provider, { ...provider, id: 'q', base_url: 'https://q.example.invalid/v1' }],
  provider_model_bindings: [target, other],
  outbound_proxy: { mode: 'manual', protocol: 'http', host: 'proxy.example.invalid', port: 3128,
    auth: { username: 'fixture', password: 'fixture-password' } },
};
const labels = { ...ZH_DICT, modelsToolTestNoResult: 'No conclusive result' };
const success = { status: 'success', latency_ms: 1200 };
const missingTool = { status: 'error', status_code: 200, message: 'Missing tool call' };
const toolRequest = (model) => ['StudioService.TestModelConnection', {
  binding_id: model.binding_id,
  check_tools: true,
  tool_probe_stream: true,
}];

async function mount(initial = config) {
  const calls = [];
  globalThis.mygo = {
    callWith: (method, [request]) => {
      const response = Promise.withResolvers();
      calls.push({ args: [method, request], ...response });
      return response.promise;
    },
  };
  let latest;
  function TestHook({ snapshot }) {
    latest = useModelConnectionTests(labels, snapshot);
    return null;
  }
  const render = (snapshot) => renderHook(TestHook, { snapshot });
  await render(initial);
  return {
    calls, render,
    status: (model = target) => latest.toolTestStatuses[model.binding_id],
    connStatus: (model = target) => latest.modelTestStatuses[model.binding_id],
    fastStatus: () => latest.fastTestStatuses[target.binding_id],
    testFast: (...bindings) => act(async () => {
      for (const binding of bindings) void latest.handleTestFast(binding);
    }),
    get detail() { return latest.failureDetail; },
    probe: (...bindings) => act(async () => {
      for (const binding of bindings) void latest.handleTestTools(binding);
    }),
    open: (model, status) => act(() => latest.handleOpenToolTestFailure(model, status)),
    openConn: (model, status) => act(() => latest.handleOpenTestFailure(model, status)),
    testConnection: (...bindings) => act(async () => {
      for (const binding of bindings) void latest.handleTestSingleModel(binding);
    }),
    testProvider: () => act(async () => { void latest.handleTestProvider(provider.id, [target.binding_id]); }),
    retryFailed: (models) => act(async () => { void latest.handleRetryFailedModels(provider.id, models); }),
    renderCards: (models = [target]) => renderToStaticMarkup(React.createElement(CustomProviderView, {
      provider,
      models,
      modelTestStatuses: latest.modelTestStatuses,
      toolTestStatuses: latest.toolTestStatuses,
      isProviderTesting: latest.providerTestingIds.has(provider.id),
      compressionPolicyAssignments: [],
      onEditProvider: () => {},
      onDeleteProvider: () => {},
      onTestProvider: () => {},
      onEditSingleModel: () => {},
      onDeleteSingleModel: () => {},
      onTestSingleModel: latest.handleTestSingleModel,
      onOpenTestFailure: latest.handleOpenTestFailure,
      onTestTools: latest.handleTestTools,
      onOpenToolTestFailure: latest.handleOpenToolTestFailure,
      onToggleModelEnabled: () => {},
      onEditPolicy: () => {},
      onOpenVisionDetail: () => {},
      onOpenReasoningDetail: () => {},
      onOpenInfoDetail: () => {},
    })),
  };
}

function withProvider(patch) {
  return { ...config, providers: [{ ...provider, ...patch }, config.providers[1]] };
}

test('显示 Fast 版本仅对 GPT 对话协议开放，重新探测与编辑可保留和关闭', () => {
  const model = { ...target, provider_model_id: 'openai/gpt-5.4', display_name: 'Custom' };
  const config = toCatalogModelConfig(model);
  const render = (item, protocol) => renderToStaticMarkup(React.createElement(CatalogModelRowCard, { config: item, protocol }));
  const save = (item, protocol) => buildFinalProviderModelBindings([item], [item.id], [model], 'p', protocol)[0];
  assert.match(render(config, 'openai_responses'), /aria-pressed="false"/);
  const saved = save({ ...config, showFast: true }, 'openai_responses');
  assert.equal(saved.binding_id, target.binding_id);
  assert.equal(saved.show_fast, true);
  const { models } = mergeDiscoveredCatalogModels([{ id: config.id }], [toCatalogModelConfig(saved)], provider.protocol);
  assert.match(render(models[0], provider.protocol), /aria-pressed="true"/);
  assert.ok(render(models[0], provider.protocol).includes(ZH_DICT.modelsFastHint));
  assert.ok(!save({ ...models[0], showFast: false }, provider.protocol).show_fast);
  for (const [id, protocol] of [['gpt-image-1', provider.protocol], ['other', provider.protocol], [config.id, 'anthropic_messages']]) {
    const item = { ...models[0], id, name: 'GPT-5.4' };
    assert.ok(!render(item, protocol).includes(ZH_DICT.modelsShowFast));
    assert.ok(!save(item, protocol).show_fast);
  }
});

test('编辑中模型的连通测试只把明确成功的响应显示为通过', async () => {
  let result;
  globalThis.mygo = {
    callWith: async (method) => {
      assert.equal(method, 'StudioService.TestProviderModelInline');
      return result;
    },
  };
  let probe;
  function TestDiscovery() {
    probe = useProviderModelDiscovery({ s: ZH_DICT, initialModels: [], buildDraftProvider: () => provider });
    return null;
  }
  await renderHook(TestDiscovery, {});
  const outcomes = [];
  for (const response of [null, {}, { status: 'pending' }, missingTool, success]) {
    result = response;
    const checked = await probe.handleTestModel(target.provider_model_id);
    outcomes.push(checked.success);
  }
  assert.deepEqual(outcomes, [false, false, false, false, true]);
});

test('关闭 Fast 只清理加速档状态，重新开启后迟到的结果不会覆盖新探测', async () => {
  const fast = { ...target, show_fast: true };
  const enabled = { ...config, provider_model_bindings: [fast, other] };
  const ui = await mount(enabled);
  await ui.testFast(fast, fast);
  await ui.probe(fast);
  await ui.testConnection(fast);
  assert.equal(ui.calls.length, 3);
  assert.deepEqual(ui.calls[0].args, ['StudioService.TestModelConnection', { binding_id: 'a', check_fast: true }]);
  const tool = ui.status();
  const connection = ui.connStatus();
  await ui.render(config);
  assert.equal(ui.fastStatus(), undefined);
  assert.equal(ui.status(), tool);
  assert.equal(ui.connStatus(), connection);

  await ui.render(enabled);
  await ui.testFast(fast);
  const current = ui.fastStatus();
  await act(() => ui.calls[0].resolve(success));
  assert.equal(ui.fastStatus(), current);
  await act(() => {
    ui.calls[1].resolve(success);
    ui.calls[2].resolve(success);
    ui.calls[3].resolve({ ...success, service_tier_status: 'confirmed' });
  });
  assert.equal(ui.fastStatus().serviceTierStatus, 'confirmed');
  assert.equal(ui.status().status, 'SUCCESS');
  assert.equal(ui.connStatus().status, 'SUCCESS');
});

test('单一流式工具探测去重、失败通知、配置刷新保留结果与失败重试', async () => {
  const ui = await mount();
  await ui.probe(target, target, other);
  assert.deepEqual(ui.calls.map(({ args }) => args), [toolRequest(target), toolRequest(other)]);
  await act(() => ui.calls[1].reject(new Error('Probe RPC rejected')));
  assert.equal(ui.status().status, 'PENDING');
  assert.equal(ui.status(other).error, 'Probe RPC rejected');
  const notice = useNotificationStore.getState().notice;
  assert.equal(notice?.kind, 'ERROR');
  assert.ok(notice?.message.includes('Probe RPC rejected'));

  await act(() => ui.calls[0].resolve(missingTool));
  const failure = ui.status();
  assert.deepEqual([failure.status, failure.statusCode, failure.error], ['ERROR', 200, 'Missing tool call']);
  await ui.open(target, failure);
  await ui.render({ ...structuredClone(config), config_revision: 2,
    providers: [{ ...provider, name: 'Renamed', models_endpoint: 'https://p.example.invalid/models',
      headers: { 'X-Second': 'b', 'X-First': 'a' } }, { ...config.providers[1] }],
    provider_model_bindings: [{ ...target, display_name: 'Renamed model', enabled: false }, { ...other }] });
  assert.equal(ui.status(), failure);
  assert.deepEqual([ui.detail.isToolTest, ui.detail.errorMessage], [true, 'Missing tool call']);

  await act(async () => { void ui.detail.onRetry(); void ui.detail.onRetry(); });
  assert.equal(ui.calls.length, 3);
  assert.deepEqual(ui.calls[2].args, toolRequest(target));
  assert.equal(ui.detail, null);
  await act(() => ui.calls[2].resolve(success));
  assert.deepEqual([ui.status().status, ui.status(other).status], ['SUCCESS', 'ERROR']);
});

test('卡片收口为单一工具测试入口、按模型能力过滤且顶部批量控件感知进行中状态', async () => {
  const ui = await mount();
  const idle = ui.renderCards([target, noToolsModel, imageOnlyModel]);
  assert.ok(idle.includes(`aria-label="${ZH_DICT.modelsTestTools} · model-a"`));
  assert.ok(!idle.includes(`${ZH_DICT.modelsTestTools} · model-no-tools`));
  assert.ok(!idle.includes(`${ZH_DICT.modelsTestTools} · flux-image`));

  await ui.probe(target);
  const pendingHtml = ui.renderCards([target]);
  assert.ok(pendingHtml.includes(`aria-label="${ZH_DICT.modelsToolTesting} · model-a"`));
  assert.ok(pendingHtml.includes(ZH_DICT.modelsTesting));

  await act(() => ui.calls[0].resolve(success));
  const successHtml = ui.renderCards([target]);
  assert.ok(successHtml.includes(ZH_DICT.modelsToolTestPassed));
  assert.ok(successHtml.includes('1.20s'));

  await ui.probe(target);
  await act(() => ui.calls[1].resolve(missingTool));
  const failureHtml = ui.renderCards([target]);
  assert.ok(failureHtml.includes(ZH_DICT.modelsToolTestFailureDetails));
  assert.ok(failureHtml.includes(ZH_DICT.modelsRetryToolTestTooltip));
});

test('tools=true 时工具测试需要文本输出，未声明输出时区分生图与聊天角色', async () => {
  const ui = await mount();
  for (const [roles, output_modalities, visible] of [
    [['image_generation'], ['image'], false],
    [['image_generation'], [], false],
    [[], ['image'], false],
    [['image_generation'], ['image', 'text'], true],
    [['image_generation', 'agent'], [], true],
    [['chat'], ['text'], true],
    [['image_generation', 'chat'], [], true],
  ]) {
    const capabilities = { ...target.capabilities, roles, output_modalities };
    const html = ui.renderCards([{ ...target, capabilities }]);
    assert.equal(html.includes(`${ZH_DICT.modelsTestTools} · model-a`), visible, JSON.stringify([roles, output_modalities]));
  }
});

test('工具、普通和批量测试在请求返回时按最新隐私开关发送通知', async () => {
  const ui = await mount();
  const error = 'Denied demo@example.invalid';
  const checkNotice = () => {
    const { notice, dismissNotice } = useNotificationStore.getState();
    assert.equal(notice.kind, 'ERROR');
    assert.ok(notice.message.includes('Denied dem***@example.invalid'));
    assert.ok(!notice.message.includes('demo@example.invalid'));
    dismissNotice();
  };
  await ui.probe(target);
  await ui.testConnection(target);
  usePrivacyStore.setState({ isPrivacyMode: true });
  await act(() => ui.calls[0].resolve({ ...missingTool, message: error }));
  checkNotice();
  await act(() => ui.calls[1].resolve({ status: 'error', error }));
  checkNotice();
  await ui.testProvider();
  await act(() => ui.calls[2].reject(new Error(error)));
  checkNotice();
  await ui.probe(target);
  usePrivacyStore.setState({ isPrivacyMode: false });
  await act(() => ui.calls[3].reject(new Error(error)));
  assert.ok(useNotificationStore.getState().notice.message.includes(error));
});

test('切换隐私开关时已有错误的提示、详情和编辑器内联提示同步脱敏', async () => {
  const ui = await mount();
  const email = 'demo@example.invalid';
  const model = { ...target, display_name: `model ${email}` };
  await ui.testConnection(model);
  await ui.probe(model);
  await act(() => {
    ui.calls[0].reject(new Error(`conn ${email}`));
    ui.calls[1].resolve({ status: 'error', error: `tool ${email}` });
  });
  const connection = ui.detail;
  await ui.open(model, ui.status());
  // 静态渲染从 Zustand 初始快照取值，直接渲染浮层内容以检查实际文案。
  const snapshot = usePrivacyStore.getInitialState();
  const original = snapshot.isPrivacyMode;
  const tip = spyOn(tooltip, 'StudioTooltip').mockImplementation(({ text, children }) => React.createElement('span', { title: text }, children));
  const modal = spyOn(backdrop, 'StudioModalBackdrop').mockImplementation(({ children }) => children);
  try {
    for (const isPrivacyMode of [true, false]) {
      snapshot.isPrivacyMode = isPrivacyMode;
      const shown = isPrivacyMode ? 'dem***@example.invalid' : email;
      const cards = ui.renderCards([model]);
      assert.ok(cards.includes(`异常模型：model ${shown}`));
      const row = renderToStaticMarkup(React.createElement(CatalogModelRowCard, {
        config: { id: 'a', name: 'A', testErrorMessage: `inline ${email}` },
      }));
      assert.ok(row.includes(`inline ${shown}`));
      for (const [label, detail] of [['conn', connection], ['tool', ui.detail]]) {
        const dialog = renderToStaticMarkup(React.createElement(ModelTestFailureDetailDialog, detail));
        assert.ok(cards.includes(`title="${label} ${shown}`));
        assert.ok(dialog.includes(`${label} ${shown}`));
        if (isPrivacyMode) assert.ok(!(cards + dialog + row).includes(email));
      }
    }
  } finally {
    snapshot.isPrivacyMode = original;
    tip.mockRestore();
    modal.mockRestore();
  }
});

test('重试中途改地址后旧批次不再汇总，新批次仍能正常报告恢复', async () => {
  const models = [target, { ...other, provider_config_id: provider.id }];
  const initial = { ...config, provider_model_bindings: models };
  const ui = await mount(initial);
  await ui.retryFailed(models);
  await act(() => ui.calls[0].resolve(success));
  assert.equal(ui.connStatus().status, 'SUCCESS');
  await ui.render({ ...initial, providers: [{ ...provider, base_url: 'https://new.example.invalid/v1' }] });
  await act(() => ui.calls[1].resolve({ status: 'error' }));
  assert.equal(ui.connStatus(), undefined);
  assert.equal(ui.connStatus(other), undefined);
  assert.equal(useNotificationStore.getState().notice, null);
  await ui.render(initial);
  await ui.retryFailed(models);
  await act(() => ui.calls[2].resolve(success));
  const changed = [{ ...target, provider_model_id: 'updated' }, models[1]];
  await ui.render({ ...initial, provider_model_bindings: changed });
  await act(() => ui.calls[3].resolve(success));
  assert.equal(ui.connStatus(), undefined);
  assert.equal(ui.connStatus(other).status, 'SUCCESS');
  assert.equal(useNotificationStore.getState().notice, null);

  await ui.retryFailed(changed);
  await act(() => { ui.calls[4].resolve(success); ui.calls[5].resolve(success); });
  assert.equal(useNotificationStore.getState().notice.message, '全部 2 款异常模型已恢复连通');
});

test('普通连通性测试防重入、配置变化自动失效且与工具测试互不覆盖', async () => {
  const ui = await mount();
  await ui.testConnection(target, target);
  assert.deepEqual(ui.calls.map(({ args }) => args), [['StudioService.TestModelConnection', {
    binding_id: target.binding_id,
    model_id: target.provider_model_id,
  }]]);
  await ui.probe(target);
  await act(() => {
    ui.calls[0].resolve(success);
    ui.calls[1].resolve(missingTool);
  });
  assert.equal(ui.connStatus().status, 'SUCCESS');
  assert.equal(ui.status().status, 'ERROR');

  await ui.testProvider();
  assert.deepEqual(ui.calls[2].args, ['StudioService.TestProviderModels', provider.id]);
  await act(() => ui.calls[2].resolve([{ ...success, binding_id: target.binding_id }]));
  assert.equal(ui.connStatus().status, 'SUCCESS');
  assert.equal(ui.status().status, 'ERROR');

  await ui.render(withProvider({ api_key: 'fixture-key-changed' }));
  assert.equal(ui.connStatus(), undefined);
  assert.equal(ui.status(), undefined);
});

test('连接换回原值后，过期的工具与连通性响应均不会覆盖当前探测', async () => {
  const ui = await mount();
  await ui.probe(target, other);
  await ui.testConnection(target);
  const otherPending = ui.status(other);
  await ui.render(withProvider({ base_url: 'https://new.example.invalid/v1' }));
  assert.equal(ui.status(), undefined);
  assert.equal(ui.connStatus(), undefined);
  assert.equal(ui.status(other), otherPending);
  await ui.render(config);
  await ui.probe(target, target);
  await ui.testConnection(target, target);
  assert.equal(ui.calls.length, 5);
  const currentToolPending = ui.status();
  const currentConnPending = ui.connStatus();
  await act(() => {
    ui.calls[0].resolve(success);
    ui.calls[1].resolve(success);
    ui.calls[2].reject(new Error('Expired conn error'));
  });
  assert.equal(ui.status(), currentToolPending);
  assert.equal(ui.connStatus(), currentConnPending);
  assert.equal(ui.status(other).status, 'SUCCESS');
  await act(() => {
    ui.calls[3].resolve(missingTool);
    ui.calls[4].resolve(success);
  });
  assert.equal(ui.status().error, 'Missing tool call');
  assert.equal(ui.connStatus().status, 'SUCCESS');
});

test('凭据更换后旧失败详情立即清空，旧入口和重试均失效', async () => {
  const ui = await mount();
  await ui.probe(target);
  await act(() => ui.calls[0].resolve(missingTool));
  const failure = ui.status();
  await ui.open(target, failure);
  const retry = ui.detail.onRetry;
  await ui.render(withProvider({ api_key: 'fixture-key-new' }));
  assert.equal(ui.detail, null);
  assert.equal(ui.status(), undefined);
  await ui.open(target, failure);
  await act(async () => { void retry(); });
  assert.equal(ui.detail, null);
  assert.equal(ui.calls.length, 1);
});

test('失败详情诊断映射走中英文 i18n 且对 2xx 工具失败不误报网络错误', () => {
  assert.equal(resolveFailureDiagnosis(401, ZH_DICT), ZH_DICT.modelsTestDiagnosis401);
  assert.equal(resolveFailureDiagnosis(403, EN_DICT), EN_DICT.modelsTestDiagnosis403);
  assert.equal(resolveFailureDiagnosis(429, EN_DICT), EN_DICT.modelsTestDiagnosis429);
  assert.equal(resolveFailureDiagnosis(404, ZH_DICT), ZH_DICT.modelsTestDiagnosis404);
  assert.equal(resolveFailureDiagnosis(0, EN_DICT), EN_DICT.modelsTestDiagnosisNetwork);
  assert.equal(resolveFailureDiagnosis(502, EN_DICT), EN_DICT.modelsTestDiagnosisUpstream);
  assert.equal(resolveFailureDiagnosis(200, ZH_DICT), null);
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
    await ui.testConnection(target, other);
    await act(() => { for (const call of ui.calls) call.resolve(success); });
    await ui.render(next);
    assert.equal(ui.status(), undefined);
    assert.equal(ui.connStatus(), undefined);
    assert.equal(ui.status(other)?.status, invalidateOther ? undefined : 'SUCCESS');
    assert.equal(ui.connStatus(other)?.status, invalidateOther ? undefined : 'SUCCESS');
  });
}
