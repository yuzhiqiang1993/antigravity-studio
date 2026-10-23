import assert from 'node:assert/strict';
import test from 'node:test';
import { claudeModelVersions } from '../src/screens/Accounts/claudeModelVersions.ts';

const models = (...ids) => ids.map((id) => ({ id }));

test('4.6 的 Opus、Sonnet 合并为一个版本', () => {
  assert.deepEqual(claudeModelVersions(models('claude-opus-4-6-thinking', 'claude-sonnet-4-6')), ['4.6']);
});

test('5.5 各推理档位只显示一个版本', () => {
  assert.deepEqual(claudeModelVersions(models(
    'claude-opus-5-5-low', 'claude-opus-5-5-medium', 'claude-opus-5-5-high',
    'claude-sonnet-5-5-low', 'claude-sonnet-5-5-medium', 'claude-sonnet-5-5-high',
  )), ['5.5']);
});

test('混合版本全部保留，按版本数值降序排列', () => {
  assert.deepEqual(claudeModelVersions(models(
    'claude-sonnet-4-6', 'claude-opus-5-5-high', 'claude-sonnet-5-10-high', 'claude-haiku-3-5',
  )), ['5.10', '5.5', '4.6', '3.5']);
});

test('缺少模型列表或只有 Gemini/GPT 时，不猜测 Claude 版本', () => {
  for (const input of [undefined, null, [], models('gemini-3.8-flash-high', 'gpt-oss-120b-medium')]) {
    assert.deepEqual(claudeModelVersions(input), []);
  }
});

test('只认完整 Claude 模型 ID，不从显示名称或占位枚举猜版本', () => {
  assert.deepEqual(claudeModelVersions([
    { id: 'MODEL_PLACEHOLDER_M402', displayName: 'Claude Opus 5.5 (High)' },
    { id: 'claude-opus-5-5high' },
    { id: 'not-claude-opus-5-5-high' },
  ]), []);
  assert.deepEqual(claudeModelVersions(models('Claude-Opus-5.5-high')), ['5.5']);
});
