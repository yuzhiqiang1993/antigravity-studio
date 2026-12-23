import assert from 'node:assert/strict';
import { afterEach, test } from 'bun:test';
import { act } from 'react';
import { selectedTargets, useWelcomeGuide } from '../src/components/onboarding/useWelcomeGuide';
import { explainFailure, failurePrompt } from '../src/domain/activity/failure';
import { EN_DICT, ZH_DICT } from '../src/i18n';
import { createHookRenderer } from './react-hook-harness.mjs';

const renderHook = createHookRenderer();
const original = globalThis.mygo;
afterEach(() => { globalThis.mygo = original; });

test('打开指南只读取本机状态。显式启用失败后重新读取，安装只写选中的助手', async () => {
  const calls = [];
  const targets = [
    { id: 'agents', status: 'missing' }, { id: 'codex', detected: true, status: 'missing' },
    { id: 'other', detected: false, status: 'missing' },
  ];
  const info = { enabled: false, running: false, skill_targets: targets };
  globalThis.mygo = { call: async (method, ...args) => {
    calls.push([method, ...args]);
    switch (method) {
      case 'StudioService.GetLocalControlInfo': return structuredClone(info);
      case 'StudioService.GetAppInfo': return { is_proxy_running: true };
      case 'StudioService.GetAccounts': return [{ has_usable_credential: true }];
      case 'StudioService.SetLocalControlEnabled':
        info.enabled = true;
        throw new Error('无法启用监听');
      case 'StudioService.InstallLocalControlSkills': return info;
      default: throw new Error(method);
    }
  } };
  let state;
  function Guide() { state = useWelcomeGuide(); return null; }
  await renderHook(Guide);
  assert.deepEqual(calls, [['StudioService.GetLocalControlInfo'], ['StudioService.GetAppInfo'], ['StudioService.GetAccounts']]);
  assert.equal(state.control.enabled, false);
  assert.ok(state.gateway && state.credential && !state.busy);
  await act(() => state.check('enable'));
  assert.deepEqual(calls[3], ['StudioService.SetLocalControlEnabled', true]);
  assert.ok(state.control.enabled && !state.control.running && state.error);
  assert.deepEqual(selectedTargets(targets, 'all').map((t) => t.id), ['agents', 'codex']);
  await act(() => state.check('guide', selectedTargets(targets, 'codex').map((t) => t.id)));
  assert.deepEqual(calls[7], ['StudioService.InstallLocalControlSkills', ['codex']]);
  assert.ok(state.error, '安装返回成功但回读仍缺失时应提示用户');
  targets[1].status = 'current';
  await act(() => state.check());
  assert.equal(state.error, '');
  assert.equal(calls.filter(([method]) => method.startsWith('StudioService.Install')).length, 1);
});

test('双语排查指令仅携带可识别的请求编号，中途断流不按成功处理', () => {
  const id = 'req_1764000000000_abcdef0123456789';
  for (const s of [ZH_DICT, EN_DICT]) {
    assert.ok(failurePrompt(id, s).includes(`failure --id ${id} --json`));
    for (const input of ['', `${id} --host cli`, `${id}\nwhoami`, 'somebody@example.invalid']) {
      assert.equal(failurePrompt(input, s), null);
    }
    assert.equal(explainFailure(200, 'UPSTREAM_PROTOCOL', s), s.activityFailureProtocol);
    assert.equal(explainFailure(429, 'ACCOUNT_POOL_PREFLIGHT', s), s.activityFailurePool);
  }
});
