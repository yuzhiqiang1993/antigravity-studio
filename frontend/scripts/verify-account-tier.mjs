import assert from 'node:assert/strict';
import { test } from 'node:test';

const {
  resolveAccountTier,
  isPaidTier,
  resolveTierGroup,
  resolveUltraTier,
  resolveAccountQuotaWeight,
} = await import(
  '../src/domain/quota/tierResolver.ts'
);
const { resolveAccountTierSortRank, sortAccountsByTier } = await import(
  '../src/domain/quota/tierBadgeStyle.ts'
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
  assert.equal(resolveTierGroup(null, 'ERROR'), 'UNAVAILABLE');
  assert.equal(resolveTierGroup({ paidTierId: 'g1-pro-tier' }, 'ERROR'), 'UNAVAILABLE');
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

test('sortAccountsByTier orders Ultra > Enterprise > high Pro > regular Pro > Gemini-only Pro > Free and sorts ties by email', () => {
  const accounts = [
    { id: 'free-b', profile: { email: 'b-free@dev.test' } },
    { id: 'pro-gemini-only', profile: { email: 'a-promo@dev.test' } },
    { id: 'pro-regular-b', profile: { email: 'z-pro@dev.test' } },
    { id: 'free-a', profile: { email: 'a-free@dev.test' } },
    { id: 'pro-cohort', profile: { email: 'm-cohort@dev.test' } },
    { id: 'ultra-b', profile: { email: 'z-ultra@dev.test' } },
    { id: 'enterprise', profile: { email: 'e-ent@dev.test' } },
    { id: 'pro-regular-a', profile: { email: 'a-pro@dev.test' } },
    { id: 'ultra-a', profile: { email: 'a-ultra@dev.test' } },
  ];
  const quotas = {
    'ultra-a': { paidTierId: 'g1-ultra-tier' },
    'ultra-b': { paidTierId: 'g1-ultra-tier' },
    enterprise: { currentTierId: 'enterprise-tier' },
    'pro-cohort': {
      paidTierId: 'g1-pro-tier',
      models: [
        { id: 'gemini-4-argon-high', disabled: false },
        { id: 'claude-opus-5-5-high', disabled: false },
      ],
    },
    'pro-regular-a': { paidTierId: 'g1-pro-tier', proChannelTier: 'COMMERCIAL_PAID' },
    'pro-regular-b': {
      paidTierId: 'g1-pro-tier',
      hasAdvancedModelsCohort: true, // 历史脏标记不得覆盖正常快照实时模型结论
      models: [
        { id: 'gemini-4-hydrogen-sonar', displayName: 'gemini-4-hydrogen-sonar', disabled: false },
        { id: 'gemini-4-argon-disabled', displayName: 'Gemini 4 Argon', disabled: true },
        { id: 'gemini-4-carbon-disabled', displayName: 'Gemini 4 Carbon', disabled: true },
        { id: 'gemini-4-hydrogen-disabled', displayName: 'Gemini 4 Hydrogen', disabled: true },
        { id: 'gemini-4-neon-disabled', displayName: 'Gemini 4 Neon', disabled: true },
        { id: 'claude-opus-4-6-thinking', displayName: 'Claude Opus 4.6 (Thinking)', disabled: false },
      ],
    },
    'pro-gemini-only': { paidTierId: 'g1-pro-tier', proChannelTier: 'PROMO_GEMINI_ONLY' },
    'free-a': { paidTierId: 'free-tier' },
    'free-b': { paidTierId: 'free-tier' },
  };
  assert.equal(resolveAccountTierSortRank(quotas['ultra-a']), 0);
  assert.equal(resolveAccountTierSortRank(quotas.enterprise), 1);
  assert.equal(resolveAccountTierSortRank(quotas['pro-cohort']), 2);
  assert.equal(resolveAccountTierSortRank(quotas['pro-regular-a']), 3);
  assert.equal(resolveAccountTierSortRank(quotas['pro-regular-b']), 3);
  assert.equal(resolveAccountTierSortRank(quotas['pro-gemini-only']), 4);
  assert.equal(resolveAccountTierSortRank(quotas['free-a']), 5);

  const ordered = sortAccountsByTier(accounts, quotas).map((acc) => acc.id);
  assert.deepEqual(ordered, [
    'ultra-a',
    'ultra-b',
    'enterprise',
    'pro-cohort',
    'pro-regular-a',
    'pro-regular-b',
    'pro-gemini-only',
    'free-a',
    'free-b',
  ]);
});

test('ultra tier inference prefers manual mark, then paidTierId, then defaults to 5x, and weights only ULTRA accounts', () => {
  assert.deepEqual(resolveUltraTier({ paidTierId: 'g1-ultra-lite-tier' }), {
    tier: '5x',
    multiplier: 5,
    source: 'inferred',
  });
  assert.deepEqual(resolveUltraTier({ paidTierId: 'g1-ultra-tier' }), {
    tier: '20x',
    multiplier: 20,
    source: 'inferred',
  });
  assert.deepEqual(resolveUltraTier({ tier: 'ULTRA' }), {
    tier: '5x',
    multiplier: 5,
    source: 'default',
  });
  assert.deepEqual(resolveUltraTier({ paidTierId: 'g1-ultra-tier' }, '5x'), {
    tier: '5x',
    multiplier: 5,
    source: 'manual',
  });
  assert.deepEqual(resolveUltraTier({ paidTierId: 'g1-ultra-lite-tier' }, '20x'), {
    tier: '20x',
    multiplier: 20,
    source: 'manual',
  });

  assert.equal(resolveAccountQuotaWeight({ paidTierId: 'g1-ultra-lite-tier' }, 'ULTRA'), 5);
  assert.equal(resolveAccountQuotaWeight({ paidTierId: 'g1-ultra-tier' }, 'ULTRA'), 20);
  assert.equal(resolveAccountQuotaWeight({ paidTierId: 'g1-pro-tier' }, 'PRO', '20x'), 1);
  assert.equal(resolveAccountQuotaWeight({ paidTierId: 'free-tier' }, 'FREE', '5x'), 0.25);

  const ordered = sortAccountsByTier(
    [
      { id: 'u5-a', ultra_tier: '5x', profile: { email: 'a@dev.test', tier: 'ULTRA' } },
      { id: 'u20-z', ultra_tier: '20x', profile: { email: 'z@dev.test', tier: 'ULTRA' } },
    ],
    {
      'u5-a': { paidTierId: 'g1-ultra-tier' },
      'u20-z': { paidTierId: 'g1-ultra-lite-tier' },
    },
  ).map((acc) => acc.id);
  assert.deepEqual(ordered, ['u20-z', 'u5-a']);
});
