import assert from 'node:assert/strict';
import { afterEach, test } from 'bun:test';
import React, { act } from 'react';
import { createRoot } from 'react-dom/client';
import { StudioApi } from '../src/ipc/bindings';
import { ProviderEditorDialog } from '../src/screens/Models/dialogs/ProviderEditorDialog';

const originalApi = { ...StudioApi };
const originalWindow = globalThis.window;
const originalAct = globalThis.IS_REACT_ACT_ENVIRONMENT;
let root;
afterEach(async () => {
  if (root) await act(() => root.unmount());
  root = null;
  Object.assign(StudioApi, originalApi);
  globalThis.window = originalWindow;
  globalThis.IS_REACT_ACT_ENVIRONMENT = originalAct;
});

const vertexHost = 'aiplatform.googleapis.com';
const rebind = /重新指定凭据|credential target/i;
const vertex = { id: 'p', name: 'fixture', base_url: `https://${vertexHost}`, protocol: 'gemini_generate_content' };
const model = { binding_id: 'b', provider_model_id: 'fixture', display_name: 'fixture',
  token_limits: { context_window: 4096, output_token_limit: 512 } };


// Mount the real editor and exercise the callbacks passed to its step/footer components.
// Only the DOM leaves and the desktop/upstream side of IPC are omitted.
async function mount(initialProvider = null) {
  globalThis.window = { HTMLIFrameElement: class {} };
  globalThis.IS_REACT_ACT_ENVIRONMENT = true;
  root = createRoot({ nodeType: 1, tagName: 'DIV', nodeName: 'DIV', ownerDocument: { addEventListener() {} }, addEventListener() {} });
  const calls = { catalog: [], generate: [], save: [], debug: [] };
  StudioApi.getProviderPresets = async () => [];
  StudioApi.fetchProviderModels = async p => { calls.catalog.push(p); return { models: [], raw_body: 'fixture' }; };
  StudioApi.testProviderModelInline = async p => { calls.generate.push(p); return { status: 'ok' }; };
  const ui = { calls };
  function Editor() {
    const dialog = ProviderEditorDialog({ initialProvider, initialModels: [model], isDebugMode: true, onDismiss() {},
      onSave: async p => { calls.save.push(p); return null; }, onViewModelCatalog: text => calls.debug.push(text) });
    ui.chrome = React.Children.toArray(dialog.props.children)[0].props;
    ui.step = React.Children.toArray(ui.chrome.children)[0].props;
    return null;
  }
  await act(() => root.render(React.createElement(Editor)));
  return ui;
}

async function enterBase(ui, value) {
  await act(() => ui.step.onBaseUrlChange(value));
  await act(() => ui.step.onBaseUrlBlur(ui.step.baseUrl));
}

test('key first, normalize on blur, same-origin protocol change, then block a new origin before every IPC', async () => {
  const ui = await mount();
  await act(() => ui.step.onSelectCustom('fixture'));
  await act(() => ui.step.onApiKeyChange('fixture-key'));
  await enterBase(ui, 'a.invalid');
  await act(() => ui.step.onProtocolChange('openai_responses'));
  await act(() => ui.chrome.onFetchModels());
  assert.equal(ui.calls.catalog[0].api_key, 'fixture-key');
  assert.equal(ui.calls.catalog[0].generate_endpoint, 'https://a.invalid/v1/responses');
  await act(() => ui.chrome.onFinalSave());
  assert.equal(ui.calls.save[0].api_key, 'fixture-key');

  await enterBase(ui, 'b.invalid');
  await act(() => ui.chrome.onFetchModels());
  assert.match(ui.step.fetchError, rebind);
  await act(() => ui.chrome.onDebugCatalog());
  assert.match(ui.calls.debug.at(-1), rebind);
  await act(() => ui.chrome.onSkipFetch());
  const result = await ui.step.onTestModel('fixture');
  assert.equal(result.success, false);
  assert.match(result.error, rebind);
  await act(() => ui.chrome.onFinalSave());
  assert.match(ui.chrome.saveError, rebind);
  assert.deepEqual([ui.calls.catalog.length, ui.calls.generate.length, ui.calls.save.length], [1, 0, 1]);

  await act(() => ui.chrome.onSelectStep('CONFIG_CONNECTION'));
  await act(() => ui.step.onApiKeyChange(''));
  await act(() => ui.chrome.onDebugCatalog());
  assert.equal(ui.calls.catalog.length, 2);
  assert.equal(ui.calls.catalog[1].api_key, undefined);
});

test('submitting before blur binds a pending key; preset selection cannot move it to another origin', async () => {
  const ui = await mount();
  await act(() => ui.step.onSelectCustom('fixture'));
  await act(() => ui.step.onApiKeyChange('fixture'));
  await act(() => ui.step.onBaseUrlChange('a.invalid'));
  await act(async () => { ui.step.onSubmit(); }); // The text field's Enter callback, without a blur.
  await act(() => ui.chrome.onFinalSave());
  for (const payload of [ui.calls.catalog[0], ui.calls.save[0]]) {
    assert.ok(payload);
    assert.equal(payload.base_url, 'https://a.invalid');
    assert.equal(payload.models_endpoint, 'https://a.invalid/v1/models');
    assert.equal(payload.generate_endpoint, 'https://a.invalid/v1/chat/completions');
    assert.equal(payload.api_key, 'fixture');
  }
  await act(() => ui.chrome.onSelectStep('SELECT_PRESET'));
  await act(() => ui.step.onSelectPreset({ id: 'vertex_ai', name: 'fixture', protocol: vertex.protocol, default_base_url: vertex.base_url }));
  assert.equal(ui.step.gcp.authMode, 'api_key');
  await act(() => ui.chrome.onDebugCatalog());
  assert.match(ui.calls.debug.at(-1), rebind);
  assert.equal(ui.calls.catalog.length, 1);
});

test('editing a saved base without blur never probes the previous automatic endpoints', async () => {
  const ui = await mount({ ...vertex, protocol: 'openai_responses', base_url: 'https://old.invalid',
    models_endpoint: 'https://old.invalid/v1/models', generate_endpoint: 'https://old.invalid/v1/responses', api_key: 'old-key' });
  await act(() => ui.step.onBaseUrlChange('new.invalid'));
  await act(async () => { ui.step.onSubmit(); });
  assert.match(ui.step.fetchError, rebind);
  await act(() => ui.chrome.onSkipFetch());
  assert.match((await ui.step.onTestModel('fixture')).error, rebind);
  await act(() => ui.chrome.onFinalSave());
  assert.match(ui.chrome.saveError, rebind);
  assert.deepEqual([ui.calls.catalog.length, ui.calls.generate.length, ui.calls.save.length], [0, 0, 0]);

  await act(() => ui.chrome.onSelectStep('CONFIG_CONNECTION'));
  await act(() => ui.step.onApiKeyChange('replacement'));
  await act(async () => { ui.step.onSubmit(); });
  const [sent] = ui.calls.catalog;
  assert.equal(sent.api_key, 'replacement');
  assert.equal(sent.base_url, 'https://new.invalid');
  assert.equal(sent.models_endpoint, 'https://new.invalid/v1/models');
  assert.equal(sent.generate_endpoint, 'https://new.invalid/v1/responses');
});

test('preserve a saved custom catalog endpoint and enforce only the origin of the requested probe', async () => {
  const models = 'https://catalog.invalid/custom';
  const ui = await mount({ ...vertex, protocol: 'openai_chat_completions', base_url: 'https://a.invalid',
    models_endpoint: models, api_key: 'fixture' });
  await act(() => ui.step.onBaseUrlChange('b.invalid'));
  await act(() => ui.chrome.onDebugCatalog());
  assert.equal(ui.calls.catalog[0].models_endpoint, models);
  assert.equal(ui.calls.catalog[0].api_key, 'fixture');
  await act(() => ui.chrome.onSkipFetch());
  assert.match((await ui.step.onTestModel('fixture')).error, rebind);
  assert.equal(ui.calls.generate.length, 0);
});

test('file picker on an unchanged incomplete URL can finish; normalization binds once, mode exit discards the file', async () => {
  const ui = await mount();
  await act(() => ui.step.onSelectCustom());
  await act(() => ui.step.onProtocolChange(vertex.protocol));
  await act(() => ui.step.onBaseUrlChange(vertexHost));
  StudioApi.selectGoogleCredentialsFile = async () => ({ path: '/fixture', client_email: 'fixture@invalid', project_id: 'p' });
  await act(() => ui.step.gcp.onPickCredentialsFile());
  assert.equal(ui.step.gcp.serviceAccountEmail, 'fixture@invalid');
  assert.equal(ui.step.gcp.projectId, 'p');
  await act(() => ui.step.onBaseUrlBlur(ui.step.baseUrl));
  await act(() => ui.chrome.onDebugCatalog());
  assert.equal(ui.calls.catalog[0].credentials_file, '/fixture');
  await enterBase(ui, `us-${vertexHost}`);
  await act(() => ui.chrome.onDebugCatalog());
  assert.match(ui.calls.debug.at(-1), rebind);
  assert.equal(ui.calls.catalog.length, 1);
  await act(() => ui.step.gcp.onAuthModeChange('api_key'));
  await act(() => ui.step.gcp.onAuthModeChange('service_account'));
  assert.equal(ui.step.gcp.credentialsFile, '');
  assert.equal(ui.step.gcp.serviceAccountEmail, null);
});

test('latest file selection wins even on the same target; a stale inspection cannot backfill its project', async () => {
  const inspection = Promise.withResolvers(), pick = Promise.withResolvers();
  StudioApi.inspectGoogleCredentialsFile = () => inspection.promise;
  StudioApi.selectGoogleCredentialsFile = () => pick.promise;
  const ui = await mount({ ...vertex, credentials_file: '/saved' });
  let reading, picking;
  await act(() => { reading = ui.step.gcp.onCredentialsFileBlur('/saved'); });
  await act(() => { picking = ui.step.gcp.onPickCredentialsFile(); });
  await act(() => ui.step.gcp.onDropCredentialsFile({ text: async () => JSON.stringify({ type: 'service_account',
    client_email: 'inline@invalid', project_id: 'current', private_key: 'fixture' }) }));
  await act(async () => {
    pick.resolve({ path: '/old', client_email: 'old@invalid', project_id: 'old' });
    inspection.resolve({ client_email: 'older@invalid', project_id: 'older' });
    await Promise.all([reading, picking]);
  });
  assert.equal(ui.step.gcp.credentialsFile, '');
  assert.equal(ui.step.gcp.inlineServiceAccountEmail, 'inline@invalid');
  assert.equal(ui.step.gcp.serviceAccountEmail, null);
  assert.equal(ui.step.gcp.projectId, 'current');
  assert.equal(ui.step.gcp.credentialsError, null);
});

test('late picker/drop/inspection cannot change file, email, validation or project after edits', async () => {
  const ui = await mount(vertex);
  const { promise, resolve } = Promise.withResolvers();
  StudioApi.selectGoogleCredentialsFile = () => promise;
  let picking;
  await act(() => { picking = ui.step.gcp.onPickCredentialsFile(); });
  await enterBase(ui, `us-${vertexHost}`);
  await enterBase(ui, vertex.base_url);
  await act(async () => { resolve({ path: '/stale', client_email: 'stale@invalid', project_id: 'stale' }); await picking; });
  assert.equal(ui.step.gcp.credentialsFile, '');
  assert.equal(ui.step.gcp.serviceAccountEmail, null);
  assert.equal(ui.step.gcp.projectId, '');

  const inspection = Promise.withResolvers(), dropped = Promise.withResolvers();
  StudioApi.inspectGoogleCredentialsFile = () => inspection.promise;
  await act(() => ui.step.gcp.onCredentialsFileChange('/first'));
  let inspecting, dropping;
  await act(() => { inspecting = ui.step.gcp.onCredentialsFileBlur('/first'); });
  await act(() => { dropping = ui.step.gcp.onDropCredentialsFile({ text: () => dropped.promise }); });
  await act(() => ui.step.gcp.onAuthModeChange('api_key'));
  await act(() => ui.step.gcp.onAuthModeChange('service_account'));
  await act(() => ui.step.gcp.onCredentialsFileChange('/current'));
  await act(async () => { inspection.reject(new Error('stale validation')); dropped.resolve('not JSON'); await Promise.all([inspecting, dropping]); });
  assert.equal(ui.step.gcp.credentialsError, null);
  assert.equal(ui.step.gcp.credentialsFile, '/current');
  assert.equal(ui.step.gcp.projectId, '');
});

test('endpoint origin validation and save work without URL.canParse', async () => {
  const originalCanParse = URL.canParse;
  Object.defineProperty(URL, 'canParse', { value: undefined, configurable: true, writable: true });
  try {
    const ui = await mount({ ...vertex, protocol: 'openai_chat_completions', base_url: 'https://a.invalid',
      models_endpoint: '/v1/models', api_key: 'fixture' });
    await act(() => ui.chrome.onFinalSave());
    assert.equal(ui.calls.save.length, 1);
    assert.equal(ui.calls.save[0].api_key, 'fixture');
    await act(() => ui.step.onModelsEndpointChange('file:///etc/passwd'));
    await act(() => ui.chrome.onFetchModels());
    assert.match(ui.step.fetchError, rebind);
    assert.equal(ui.calls.catalog.length, 0);
  } finally {
    Object.defineProperty(URL, 'canParse', { value: originalCanParse, configurable: true, writable: true });
  }
});
