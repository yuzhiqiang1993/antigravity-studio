import assert from 'node:assert/strict';
import { test } from 'node:test';

const { resolveAccountTier, isPaidTier, resolveTierGroup } = await import(
  '../src/screens/Accounts/tierResolver.ts'
);

test('paidTier g1-pro-tier is PRO even when currentTier is free-tier', () => {
  assert.equal(
    resolveAccountTier({
      currentTierId: 'free-tier',
      tierName: 'Antigravity',
      paidTierId: 'g1-pro-tier',
      paidTierName: 'Google AI Pro',
    }),
    'PRO',
  );
});

test('paidTier free-tier is FREE', () => {
  assert.equal(
    resolveAccountTier({
      currentTierId: 'free-tier',
      tierName: 'Antigravity',
      paidTierId: 'free-tier',
      paidTierName: 'Antigravity Starter Quota',
    }),
    'FREE',
  );
});

test('no entitlement (ineligible region) is FREE, never PRO', () => {
  assert.equal(resolveAccountTier({}), 'FREE');
  assert.equal(resolveAccountTier({ tier: 'FREE', isPro: false }), 'FREE');
});

test('no snapshot shows nothing', () => {
  assert.equal(resolveAccountTier(null), null);
  assert.equal(resolveAccountTier(undefined), null);
});

test('ultra / enterprise tiers map correctly', () => {
  assert.equal(resolveAccountTier({ paidTierId: 'g1-ultra-tier' }), 'ULTRA');
  assert.equal(resolveAccountTier({ paidTierId: 'g1-ultra-tier', paidTierName: 'Google AI Ultra' }), 'ULTRA');
  assert.equal(resolveAccountTier({ currentTierId: 'enterprise-tier' }), 'ENTERPRISE');
});

test('standard-tier with no paid evidence is treated as licensed PRO', () => {
  assert.equal(resolveAccountTier({ currentTierId: 'standard-tier', tierName: 'Antigravity' }), 'PRO');
});

test('legacy snapshots still resolve when they carry a backend tier', () => {
  assert.equal(resolveAccountTier({ tier: 'PRO', isPro: true }), 'PRO');
  assert.equal(
    resolveAccountTier({
      currentTierId: 'free-tier',
      tierName: 'Antigravity',
      tier: 'PRO',
      isPro: true,
    }),
    'PRO',
  );
  assert.equal(resolveAccountTier({ tier: 'FREE', isPro: false }), 'FREE');
});

test('paid tier predicate', () => {
  assert.equal(isPaidTier('PRO'), true);
  assert.equal(isPaidTier('ULTRA'), true);
  assert.equal(isPaidTier('ENTERPRISE'), true);
  assert.equal(isPaidTier('FREE'), false);
  assert.equal(isPaidTier(null), false);
});

test('tier groups split paid plans from unusable accounts', () => {
  assert.equal(resolveTierGroup(null), 'UNKNOWN');
  assert.equal(resolveTierGroup({ paidTierId: 'g1-ultra-tier' }), 'ULTRA');
  assert.equal(resolveTierGroup({ paidTierId: 'g1-pro-tier' }), 'PRO');
  assert.equal(resolveTierGroup({ paidTierId: 'free-tier' }), 'FREE');
  assert.equal(resolveTierGroup({ currentTierId: 'enterprise-tier' }), 'PRO');
});

test('tier groups mark forbidden, expired and tier-less accounts unavailable', () => {
  assert.equal(resolveTierGroup(null, 'EXPIRED'), 'UNAVAILABLE');
  assert.equal(resolveTierGroup({ paidTierId: 'g1-pro-tier', errorMessage: 'token expired' }), 'UNAVAILABLE');
  assert.equal(resolveTierGroup({ paidTierId: 'g1-pro-tier', isForbidden: true }), 'UNAVAILABLE');
  assert.equal(resolveTierGroup({ paidTierId: 'g1-pro-tier' }, 'EXPIRED'), 'UNAVAILABLE');
  assert.equal(
    resolveTierGroup({ paidTierId: 'g1-pro-tier', errorMessage: 'HTTP 401 Unauthorized' }),
    'UNAVAILABLE'
  );
  assert.equal(resolveTierGroup({ isForbidden: true }), 'UNAVAILABLE');
  assert.equal(resolveTierGroup({}), 'UNAVAILABLE');
});

test('legacy snapshots with quota data still count as free', () => {
  assert.equal(
    resolveTierGroup({ tier: 'FREE', isPro: false, groups: [{ buckets: [] }] }),
    'FREE'
  );
});
