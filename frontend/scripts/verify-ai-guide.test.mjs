import assert from 'node:assert/strict';
import { afterEach, test } from 'bun:test';
import { act } from 'react';
import { autoSkillTargets, useWelcomeGuide } from '../src/components/onboarding/useWelcomeGuide';
import { explainFailure, failurePrompt } from '../src/domain/activity/failure';
import { EN_DICT, ZH_DICT } from '../src/i18n';
import { createHookRenderer } from './react-hook-harness.mjs';

const renderHook = createHookRenderer();
const original = globalThis.mygo;
afterEach(() => { globalThis.mygo = original; });

test('打开指南只读取本机状态；一键安装按需启用并跳过受保护目录，失败后回读校验', async () => {
  const calls = [];
  const targets = [
    { id: 'agents', status: 'missing' },
    { id: 'codex', detected: true, status: 'outdated' },
    { id: 'claude', detected: true, status: 'custom' },
    { id: 'cursor', detected: false, status: 'missing' },
  ];
  const info = { enabled: false, running: false, cli_status: 'missing', skill_targets: targets };
  let failEnable = true;
  globalThis.mygo = {
    callWith: async (method, args) => {
      calls.push([method, ...args]);
      switch (method) {
        case 'StudioService.GetLocalControlInfo': return structuredClone(info);
        case 'StudioService.GetAppInfo': return { repo_url: 'https://github.com/yuzhiqiang1993/antigravity-studio' };
        case 'StudioService.SetLocalControlEnabled':
          info.enabled = true;
          if (failEnable) throw new Error('无法启用监听');
          info.running = true;
          return structuredClone(info);
        case 'StudioService.InstallLocalControlCLI':
          info.cli_status = 'current';
          return structuredClone(info);
        case 'StudioService.InstallLocalControlSkills':
          return structuredClone(info);
        default:
          throw new Error(method);
      }
    },
  };

  let state;
  function Guide() { state = useWelcomeGuide(); return null; }
  await renderHook(Guide);

  assert.deepEqual(calls, [['StudioService.GetLocalControlInfo'], ['StudioService.GetAppInfo']]);
  assert.equal(state.control.enabled, false);
  assert.equal(state.busy, null);
  assert.deepEqual(autoSkillTargets(targets).map((t) => t.id), ['agents', 'codex']);

  await act(() => state.setup());
  assert.deepEqual(calls[2], ['StudioService.SetLocalControlEnabled', true]);
  assert.ok(state.error && state.control.enabled && !state.control.running);

  failEnable = false;
  await act(() => state.setup());
  assert.ok(calls.some(([m, ids]) => m === 'StudioService.InstallLocalControlSkills' && JSON.stringify(ids) === '["agents","codex"]'));
  assert.ok(state.error, '指南写入未变为 current 时应复核失败');

  targets[0].status = 'current';
  targets[1].status = 'current';
  await act(() => state.refresh());
  assert.equal(state.error, '');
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
