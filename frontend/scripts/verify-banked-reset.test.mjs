import assert from 'node:assert/strict';
import test from 'node:test';
import {
  countAvailableBankedResets,
  describeBankedResetCoverage,
  getActiveBankedResets,
  hasQuotaToSpareForReset,
  resolveGroupCongestionState,
  resolveModelCongestionState,
} from '../src/domain/quota/bankedResetUtils.ts';

const nowMs = 1_800_000_000_000;
const nowSec = Math.floor(nowMs / 1000);

function makeSnapshot(overrides = {}) {
  return {
    accountId: 'acc-1',
    email: 'a@example.test',
    fetchedAt: nowMs,
    models: [],
    groups: [
      {
        id: 'grp-claude',
        family: 'claude',
        label: 'Claude',
        displayName: 'Claude 4.6',
        buckets: [
          {
            id: 'bucket-claude-5h',
            displayName: 'Claude',
            window: '5h',
            percentage: 15,
            remainingFraction: 0.15,
            isExhausted: false,
            disabled: false,
          },
          {
            id: 'bucket-claude-weekly',
            displayName: 'Claude',
            window: 'weekly',
            percentage: 45,
            remainingFraction: 0.45,
            isExhausted: false,
            disabled: false,
          },
        ],
      },
    ],
    isForbidden: false,
    isError: false,
    ...overrides,
  };
}

test('getActiveBankedResets filters expired and empty vouchers and sorts claimable/earliest first', () => {
  const snap = makeSnapshot({
    bankedResets: [
      { resetId: 'expired', claimable: true, remainingCount: 2, expireTimeEpochSeconds: nowSec - 10 },
      { resetId: 'empty', claimable: true, remainingCount: 0, expireTimeEpochSeconds: nowSec + 100 },
      { resetId: 'blocked', claimable: false, remainingCount: 1, expireTimeEpochSeconds: nowSec + 50 },
      { resetId: 'later', claimable: true, remainingCount: 1, expireTimeEpochSeconds: nowSec + 500 },
      { resetId: 'sooner', claimable: true, remainingCount: 2, expireTimeEpochSeconds: nowSec + 200 },
    ],
  });

  const active = getActiveBankedResets(snap, nowMs);
  assert.deepEqual(active.map((r) => r.resetId), ['sooner', 'later', 'blocked']);
  assert.deepEqual(countAvailableBankedResets(snap, nowMs), {
    claimableCount: 3,
    activeCount: 4,
  });
});

test('describeBankedResetCoverage maps bucketIds to human-readable labels', () => {
  const snap = makeSnapshot();
  const labels = describeBankedResetCoverage(
    {
      resetId: 'r-1',
      claimable: true,
      remainingCount: 1,
      bucketIds: ['bucket-claude-5h', 'grp-claude', 'unknown-bucket'],
    },
    snap,
  );
  assert.deepEqual(labels, ['Claude (5h)', 'Claude 4.6', 'unknown-bucket']);
});

test('hasQuotaToSpareForReset warns only when all covered buckets have >= 20% remaining', () => {
  const snap = makeSnapshot();
  assert.equal(
    hasQuotaToSpareForReset(
      { resetId: 'low', claimable: true, remainingCount: 1, bucketIds: ['bucket-claude-5h'] },
      snap,
    ),
    false,
  );
  assert.equal(
    hasQuotaToSpareForReset(
      { resetId: 'high', claimable: true, remainingCount: 1, bucketIds: ['bucket-claude-weekly'] },
      snap,
    ),
    true,
  );
  assert.equal(
    hasQuotaToSpareForReset(
      { resetId: 'mixed', claimable: true, remainingCount: 1, bucketIds: ['bucket-claude-5h', 'bucket-claude-weekly'] },
      snap,
    ),
    false,
  );
});

test('拥堵状态忽略继承属性，优先精确模型 ID，大小写回退取首条', () => {
  const snapshots = [makeSnapshot({
    modelAvailabilities: {
      CONSTRUCTOR: 'HIGH_TRAFFIC',
      __PROTO__: 'CONGESTED',
      'Model-A': 'HIGH_TRAFFIC',
      'model-a': 'CONGESTED',
    },
  })];
  assert.equal(resolveModelCongestionState('constructor', snapshots), 'HIGH_TRAFFIC');
  assert.equal(resolveModelCongestionState('__proto__', snapshots), 'CONGESTED');
  assert.equal(resolveModelCongestionState('toString', snapshots), null);
  assert.equal(resolveModelCongestionState('MODEL-A', snapshots), 'HIGH_TRAFFIC');
  assert.equal(resolveModelCongestionState('model-a', snapshots), 'CONGESTED');
});

test('resolveModelCongestionState & resolveGroupCongestionState prioritize CONGESTED over HIGH_TRAFFIC and skip error/forbidden snapshots', () => {
  const snapshots = [
    makeSnapshot({
      accountId: 'err',
      isError: true,
      modelAvailabilities: { 'claude-sonnet-4-6': 'CONGESTED' },
    }),
    makeSnapshot({
      accountId: 'forbidden',
      isForbidden: true,
      modelAvailabilities: { 'gemini-3-flash': 'CONGESTED' },
    }),
    makeSnapshot({
      accountId: 'ok-1',
      modelAvailabilities: {
        'Claude-Sonnet-4-6': 'high_traffic',
        'gemini-3-flash': 'OPERATIONAL',
      },
    }),
    makeSnapshot({
      accountId: 'ok-2',
      modelAvailabilities: {
        'claude-sonnet-4-6-thinking': 'CONGESTED',
      },
    }),
  ];

  assert.equal(resolveModelCongestionState('claude-sonnet-4-6', snapshots), 'HIGH_TRAFFIC');
  assert.equal(resolveModelCongestionState('gemini-3-flash', snapshots), null);
  assert.equal(
    resolveGroupCongestionState(['claude-sonnet-4-6', 'claude-sonnet-4-6-thinking'], snapshots),
    'CONGESTED',
  );
});
