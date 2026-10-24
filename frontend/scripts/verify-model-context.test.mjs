import assert from 'node:assert/strict';
import test from 'node:test';
import { resolveOfficialContextLimit } from '../src/screens/Models/policyUtils.ts';
import { mergeDiscoveredTokenLimit } from '../src/screens/Models/configMapper.ts';

test('official context uses the catalog window instead of smaller maxTokens', () => {
  assert.equal(resolveOfficialContextLimit({ contextWindow: 10000, maxTokens: 2000, inputTokenLimit: 10000 }), 10000);
  assert.equal(resolveOfficialContextLimit({ contextWindow: null, inputTokenLimit: 8192, maxTokens: 2000 }), 8192);
  assert.equal(resolveOfficialContextLimit({ contextWindow: null, inputTokenLimit: null, maxTokens: 2000 }), 2000);
});

test('discovered limits update catalog values but preserve explicit and legacy settings', () => {
  assert.deepEqual(mergeDiscoveredTokenLimit(128000, 'catalog', 256000), { value: 256000, source: 'catalog' });
  assert.deepEqual(mergeDiscoveredTokenLimit(128000, 'configured', 256000), { value: 128000, source: 'configured' });
  assert.deepEqual(mergeDiscoveredTokenLimit(128000, 'unknown', 256000), { value: 128000, source: 'unknown' });
  assert.deepEqual(mergeDiscoveredTokenLimit(128000, 'estimated', 256000), { value: 256000, source: 'catalog' });
  assert.deepEqual(mergeDiscoveredTokenLimit(128000, 'catalog', null), { value: 128000, source: 'catalog' });
});

test('missing upstream limits stay unset until configured', () => {
  assert.deepEqual(mergeDiscoveredTokenLimit(null, null, null), { value: null, source: 'unknown' });
  assert.deepEqual(mergeDiscoveredTokenLimit(null, null, 65536), { value: 65536, source: 'catalog' });
});
