import assert from 'node:assert/strict';
import test from 'node:test';
import { resolveAccountModelAvailability as resolve } from '../src/screens/Accounts/accountModelAvailability.ts';
import { toUiModel } from '../src/screens/Accounts/types.ts';

const now = 1_800_000_000;
const account = {
  id: 'a', email: 'a@example.test', name: 'A', tier: 'PRO', status: 'ACTIVE',
  claudeStatus: 'UNTESTED', geminiStatus: 'UNTESTED', tags: [], lastUpdated: 0,
  weight: 0, proChannelTier: 'COMMERCIAL_PAID', has_usable_credential: true,
};
const quota = (id, percentage = 80, extra = {}) => ({
  id, displayName: id, window: 'weekly', percentage, remainingFraction: percentage / 100,
  isExhausted: percentage === 0, resetTimeEpochSeconds: now + 86400, ...extra,
});
const pool = (id, percentage = 80, buckets = [quota(`${id}-weekly`, percentage)]) => ({
  id, family: id === 'gemini-argon' ? 'gemini' : id, label: id, displayName: id, buckets,
});
const argonModel = quota('gemini-4-argon-high', 80, { window: '5h' });
const snapshot = (groups = [], models = [], extra = {}) => ({
  accountId: 'a', email: account.email, fetchedAt: now * 1000, tier: 'PRO', isPro: true,
  proChannelTier: 'COMMERCIAL_PAID', groups, models, isError: false, isForbidden: false, ...extra,
});
const result = (value, group = 'gemini', overrides = {}, active = false) => resolve({ ...account, ...overrides }, value, group, active, now);
const unknown = { state: 'unknown', reason: 'unknown' };
const available = { state: 'available', reason: 'available' };
const exhausted = { state: 'unavailable', reason: 'exhausted' };
const disabled = { state: 'unavailable', reason: 'disabled' };
const error = { state: 'error', reason: 'account-error' };

test('UI projection preserves authoritative credential usability without copying credentials', () => {
  const value = snapshot([pool('gemini'), pool('claude'), pool('gemini-argon')], [argonModel]);
  for (const flags of [
    { has_usable_credential: true, has_refresh_token: true },
    { has_usable_credential: true, has_refresh_token: false },
    { has_usable_credential: false, has_refresh_token: true },
    { has_usable_credential: false },
    {},
  ]) {
    const card = toUiModel({ id: 'a', status: 'ACTIVE', ...flags, tokens: { refresh_token: 'fake-stale-token' } });
    assert.equal(card.has_usable_credential, flags.has_usable_credential === true);
    assert.equal('tokens' in card, false);
    for (const group of ['gemini', 'claude', 'gemini-argon']) {
      assert.deepEqual(resolve(card, value, group, false, now), flags.has_usable_credential === true ? available : error);
      assert.deepEqual(resolve(card, value, group, true, now), { state: 'active', reason: 'using' });
    }
  }
});

test('absent data and historical AVAILABLE do not prove permission or quota', () => {
  for (const group of ['gemini', 'gemini-argon', 'claude']) {
    for (const value of [undefined, null, snapshot()]) {
      assert.deepEqual(result(value, group, { geminiStatus: 'AVAILABLE', claudeStatus: 'AVAILABLE' }), unknown);
    }
  }
  assert.deepEqual(result(snapshot([], [argonModel]), 'gemini-argon'), unknown);
  // An Argon summary alone is not model permission evidence.
  assert.deepEqual(result(snapshot([pool('gemini-argon')]), 'gemini-argon'), unknown);
});

test('real normal quota groups prove capability, including weekly-only and low positive balances', () => {
  for (const group of ['gemini', 'claude']) {
    assert.deepEqual(result(snapshot([pool(group, 0.1)]), group), available);
    assert.deepEqual(result(snapshot([pool(group, 0)]), group), exhausted);
    assert.deepEqual(result(snapshot([], [quota(`${group}-weekly`)]), group), available);
  }
});

test('positive authoritative fraction remains available even when display percentage rounds to zero', () => {
  for (const group of ['gemini', 'claude', 'gemini-argon']) {
    const bucket = quota(`${group}-weekly`, 0, { remainingFraction: 0.004, isExhausted: false });
    assert.deepEqual(result(snapshot([pool(group, 0, [bucket])], [argonModel]), group), available);
    assert.deepEqual(result(snapshot([pool(group, 0, [{ ...bucket, isExhausted: true }])], [argonModel]), group), exhausted);
    assert.deepEqual(result(snapshot([pool(group, 0, [{ ...bucket, percentage: 1, remainingFraction: 0 }])], [argonModel]), group), exhausted);
  }
});

test('working overrides both zero quota and confirmed account errors in every group', () => {
  const value = snapshot([pool('gemini', 0), pool('claude', 0), pool('gemini-argon', 0)], [argonModel], { isForbidden: true });
  for (const group of ['gemini', 'gemini-argon', 'claude']) {
    assert.deepEqual(result(value, group, { status: 'EXPIRED' }, true), { state: 'active', reason: 'using' });
    assert.deepEqual(result(null, group, {}, true), { state: 'active', reason: 'using' });
  }
});

test('confirmed credential and account-level forbidden errors are red; generic failures are not', () => {
  const healthy = snapshot([pool('gemini')]);
  for (const group of ['gemini', 'gemini-argon', 'claude']) {
    assert.deepEqual(result(healthy, group, { status: 'EXPIRED' }), error);
    assert.deepEqual(result({ ...healthy, isForbidden: true }, group), error);
    for (const errorMessage of ['HTTP 401 Unauthorized', 'invalid_grant', 'token revoked', 'Token 已失效', 'account banned']) {
      assert.deepEqual(result({ ...healthy, isError: true, errorMessage }, group), error);
    }
    for (const lastErrorMessage of ['token revoked', 'account banned', 'account disabled']) {
      assert.deepEqual(result(healthy, group, { status: 'ERROR', lastErrorMessage }), error);
    }
    for (const errorMessage of ['request timeout', 'connection refused', 'upstream 503', 'HTTP 403 Forbidden', 'Claude model permission denied']) {
      assert.deepEqual(result({ ...healthy, isError: true, errorMessage }, group), unknown);
      assert.deepEqual(result(healthy, group, { status: 'ERROR', lastErrorMessage: errorMessage }), unknown);
    }
    assert.deepEqual(result({ ...healthy, isForbidden: true, errorMessage: 'connection timeout' }, group), unknown);
  }
});

test('historical screening statuses neither override current evidence nor establish live permission', () => {
  for (const status of ['RESTRICTED', 'RATE_LIMITED', 'AVAILABLE']) {
    const historical = { geminiStatus: status, claudeStatus: status };
    for (const group of ['gemini', 'claude', 'gemini-argon']) {
      assert.deepEqual(result(snapshot([pool('gemini'), pool('claude'), pool('gemini-argon')], [argonModel]), group, historical), available);
      assert.deepEqual(result(snapshot([pool('gemini', 0), pool('claude', 0), pool('gemini-argon', 0)], [argonModel]), group, historical), exhausted);
      for (const missing of [null, undefined, snapshot(), snapshot([], [], { isError: true, errorMessage: 'timeout' })]) {
        assert.deepEqual(result(missing, group, historical), unknown);
      }
    }
  }
});

test('explicit current Claude denial stays grey and local; a disabled variant does not disable other Claude models', () => {
  const value = snapshot([pool('gemini'), pool('claude'), pool('gemini-argon')], [
    argonModel, quota('claude-disabled', 0, { disabled: true }),
  ]);
  assert.deepEqual(result(value, 'claude'), disabled);
  assert.deepEqual(result(value, 'gemini'), available);
  assert.deepEqual(result(value, 'gemini-argon'), available);
  assert.deepEqual(result(snapshot([pool('claude')], [
    quota('claude-opus-5-5-disabled', 0, { disabled: true }), quota('claude-sonnet-5'),
  ]), 'claude'), available);
});

test('authoritative account-wide license/region rejection is red, not a group-model denial', () => {
  for (const evidence of [
    { errorMessage: 'SUBSCRIPTION_REQUIRED: account does not have a valid license' },
    { ineligibleReason: 'UNSUPPORTED_LOCATION', errorMessage: 'unsupported location' },
  ]) {
    for (const group of ['gemini', 'gemini-argon', 'claude']) {
      assert.deepEqual(result(snapshot([], [], { ...evidence, isForbidden: true }), group), error);
      assert.deepEqual(result(snapshot([], [], { ...evidence, isForbidden: true }), group, {}, true), { state: 'active', reason: 'using' });
      // Ineligible alternative tiers or raw error text alone do not negate valid current evidence.
      assert.deepEqual(result(snapshot([pool('gemini'), pool('claude'), pool('gemini-argon')], [argonModel], evidence), group), available);
    }
  }
});

test('independent Argon weekly quota and normal families are isolated', () => {
  const value = snapshot([pool('gemini', 0), pool('claude', 0), pool('gemini-argon', 70)], [argonModel]);
  assert.deepEqual(result(value), exhausted);
  assert.deepEqual(result(value, 'claude'), exhausted);
  assert.deepEqual(result(value, 'gemini-argon'), available);
  const reverse = snapshot([pool('gemini'), pool('claude'), pool('gemini-argon', 0)], [argonModel]);
  assert.deepEqual(result(reverse), available);
  assert.deepEqual(result(reverse, 'claude'), available);
  assert.deepEqual(result(reverse, 'gemini-argon'), exhausted);
  assert.deepEqual(result(snapshot([pool('gemini-argon')], [argonModel])), unknown);
});

test('shared Argon uses actual Gemini windows, never the model balance or Claude quota', () => {
  const shared = (weekly, fiveHour) => snapshot([pool('gemini', weekly, [
    quota('gemini-weekly', weekly), quota('gemini-5h', fiveHour, { window: '5h' }),
  ]), pool('claude', 0)], [{ ...argonModel, percentage: 0, remainingFraction: 0, isExhausted: true }]);
  assert.deepEqual(result(shared(80, 30), 'gemini-argon'), available);
  assert.deepEqual(result(shared(80, 0), 'gemini-argon'), exhausted);
  assert.deepEqual(result(shared(0, 30), 'gemini-argon'), exhausted);
  assert.deepEqual(result(snapshot([pool('gemini')]), 'gemini-argon'), unknown);
});

test('past resets, including old exhausted balances, are unknown instead of guessed reset capacity', () => {
  for (const group of ['gemini', 'claude', 'gemini-argon']) {
    for (const percentage of [0, 80]) {
      const bucket = quota(`${group}-weekly`, percentage, { resetTimeEpochSeconds: now });
      assert.deepEqual(result(snapshot([pool(group, percentage, [bucket])], [argonModel]), group), unknown);
    }
  }
  assert.deepEqual(result(snapshot([pool('gemini', 80, [quota('gemini-weekly', 80, {
    resetTimeEpochSeconds: undefined, resetTimeIso: new Date((now - 1) * 1000).toISOString(),
  })])])), unknown);
});

test('nonfinite, missing, out-of-range quota and malformed resets never become zero or green', () => {
  for (const fields of [
    { percentage: NaN }, { percentage: Infinity }, { percentage: undefined }, { percentage: -1 }, { percentage: 101 },
    { remainingFraction: NaN }, { remainingFraction: Infinity }, { remainingFraction: undefined },
    { remainingFraction: -0.1 }, { remainingFraction: 1.1 }, { resetTimeEpochSeconds: NaN },
    { resetTimeEpochSeconds: undefined, resetTimeIso: 'invalid' }, { window: 'unknown' },
  ]) {
    for (const group of ['gemini', 'claude', 'gemini-argon']) {
      assert.deepEqual(result(snapshot([pool(group, 80, [quota(`${group}-weekly`, 80, fields)])], [argonModel]), group), unknown);
    }
  }
});

test('disabled evidence wins over residual quotas, but stays group-scoped and does not mutate inputs', () => {
  const value = snapshot([pool('gemini'), pool('claude'), pool('gemini-argon')], [
    argonModel, quota('gemini-4-argon-disabled', 0, { disabled: true }),
  ]);
  const before = structuredClone(value);
  assert.deepEqual(result(value, 'gemini-argon'), disabled);
  assert.deepEqual(result(value), available);
  assert.deepEqual(result(value, 'claude'), available);
  assert.deepEqual(value, before);
  assert.deepEqual(result(snapshot([pool('claude')], [quota('claude-sonnet', 80, { disabled: true })]), 'claude'), disabled);
});
