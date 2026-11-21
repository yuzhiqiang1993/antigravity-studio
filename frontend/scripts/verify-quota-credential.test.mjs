import assert from 'node:assert/strict';
import { test } from 'node:test';
import { isSnapshotCredentialExpired } from '../src/domain/quota/poolQuotaAggregator.ts';
import { resolveTierGroup } from '../src/domain/quota/tierResolver.ts';

test('quota badge and tier filter agree on refresh errors even with cached paid tier evidence', () => {
  for (const [errorMessage, expired] of [
    ['Access Token 续签失败: INVALID GRANT', true],
    ['账号暂无可用凭据', true],
    ['access TOKEN 已失效', true],
    ['HTTP 403 Forbidden', false],
    ['HTTP 503: upstream timed out', false],
    ['permission revoked', false], // Not evidence that the token was revoked.
    [null, false],
  ]) {
    const snapshot = { paidTierId: 'g1-pro-tier', errorMessage };
    assert.equal(isSnapshotCredentialExpired(snapshot), expired, errorMessage);
    assert.equal(resolveTierGroup(snapshot), expired ? 'UNAVAILABLE' : 'PRO', errorMessage);
  }
});
