import assert from 'node:assert/strict';
import test from 'node:test';
import { accountCapabilities, matchesCapabilityFilter, runtimeSchedulingGroup } from '../src/screens/Accounts/modelCapabilities.ts';
import { argonQuotaDisplay } from '../src/screens/Accounts/argonQuota.ts';
import { calculateAccountDiagnosis, calculateDisplayAccounts } from '../src/screens/Accounts/displaySorter.ts';
import { isServingInCurrentTab, modelTabFamilyKey } from '../src/screens/Accounts/types.ts';
import { accountSessionSignature, collectAccountModelActivity, collectActiveAccountRelays } from '../src/screens/Accounts/accountActivity.ts';

const now = 1_800_000_000;
const model = (id, percentage = 80, extra = {}) => ({ id, window: '5h', percentage, remainingFraction: percentage / 100, isExhausted: percentage === 0, ...extra });
const argon = model('gemini-4-argon-high');
const opus = model('claude-opus-5-5-high');
const snapshot = (...models) => ({ models, groups: [] });
const disabled = (entry) => ({ ...entry, disabled: true });
const pool = (id, percentage) => ({ id, family: 'gemini', buckets: [model(`${id}-weekly`, percentage, { window: 'weekly', resetTimeEpochSeconds: now + 86400 })] });

for (const [a, o, cohort] of [
  ['supported', 'supported', 'enabled'], ['supported', 'disabled', 'partial'], ['supported', 'unknown', 'partial'],
  ['disabled', 'supported', 'partial'], ['unknown', 'supported', 'partial'], ['disabled', 'disabled', 'unopened'],
  ['disabled', 'unknown', 'unknown'], ['unknown', 'disabled', 'unknown'], ['unknown', 'unknown', 'unknown'],
]) test(`fixed cohort: Argon ${a}, Opus 5.5 ${o} -> ${cohort}`, () => {
  const evidence = (value, entry) => value === 'unknown' ? [] : [value === 'disabled' ? disabled(entry) : entry];
  assert.deepEqual(accountCapabilities(snapshot(...evidence(a, argon), ...evidence(o, opus))), { argon: a, opus55: o, cohort });
});

test('capabilities survive exhaustion, zero balances, stale resets and cooldown', () => {
  const cases = [snapshot(argon, opus), snapshot(model(argon.id, 0), model(opus.id, 0)),
    { ...snapshot({ ...argon, window: 'unknown', resetTimeEpochSeconds: 1 }, opus), cooldown_until: now + 99999 }];
  for (const value of cases) {
    assert.equal(accountCapabilities(value).cohort, 'enabled');
    assert.equal(matchesCapabilityFilter(value, 'argon'), true);
    assert.equal(matchesCapabilityFilter(value, 'opus55'), true);
  }
});

test('missing/error/forbidden snapshots are unknown, not unopened; summary quota is not permission', () => {
  for (const value of [undefined, null, snapshot(), { ...snapshot(argon, opus), isError: true },
    { ...snapshot(argon, opus), isForbidden: true }, { models: [], groups: [pool('gemini-argon', 99)] }]) {
    assert.deepEqual(accountCapabilities(value), { argon: 'unknown', opus55: 'unknown', cohort: 'unknown' });
  }
});

test('only exact Opus 5.5 and Argon model identities count, not labels, sibling versions or placeholders', () => {
  for (const id of ['claude-sonnet-5-5-high', 'claude-haiku-5.5', 'claude-opus-5-50', 'claude-opus-5-5high',
    'not-claude-opus-5-5', 'MODEL_PLACEHOLDER_M402']) {
    assert.equal(accountCapabilities(snapshot(argon, { ...model(id), displayName: 'Claude Opus 5.5' })).cohort, 'partial');
  }
  for (const id of ['MODEL_PLACEHOLDER_M417', 'gemini-argon-weekly', 'not-gemini-4-argon-high', 'gemini-4-argon-weekly']) {
    assert.equal(accountCapabilities(snapshot(model(id))).argon, 'unknown');
  }
  assert.equal(accountCapabilities(snapshot(model('Claude-Opus-5.5-high'))).opus55, 'supported');
});

test('disabled sentinel wins over residual enabled variants; individual variants remain distinct', () => {
  assert.equal(accountCapabilities(snapshot(argon, disabled(model('gemini-4-argon-disabled')))).argon, 'disabled');
  assert.equal(accountCapabilities(snapshot(disabled(argon), model('gemini-4-argon-low'))).argon, 'supported');
  assert.equal(accountCapabilities(snapshot(disabled(argon))).argon, 'disabled');
});

test('capability menu filters Argon and exact Opus 5.5 independently without mutating evidence', () => {
  const value = snapshot(argon);
  const before = JSON.stringify(value);
  assert.equal(matchesCapabilityFilter(undefined, 'all'), true);
  assert.equal(matchesCapabilityFilter(value, 'argon'), true);
  assert.equal(matchesCapabilityFilter(value, 'opus55'), false);
  assert.equal(matchesCapabilityFilter(snapshot(opus), 'opus55'), true);
  assert.equal(matchesCapabilityFilter(snapshot(opus), 'argon'), false);
  assert.equal(matchesCapabilityFilter(snapshot(model('claude-sonnet-5-5-high')), 'opus55'), false);
  assert.equal(JSON.stringify(value), before);
});

test('inline Argon weekly evidence stays separate from Gemini sorting and urgency', () => {
  const a = { ...snapshot(argon), paidTierId: 'g1-pro-tier', groups: [pool('gemini-argon', 20), pool('gemini', 99)] };
  const b = { ...snapshot(argon), paidTierId: 'g1-pro-tier', groups: [pool('gemini-argon', 80), pool('gemini', 0)] };
  assert.equal(argonQuotaDisplay(a).weekly.window, 'weekly');
  assert.equal(argonQuotaDisplay(a).weekly.percentage, 20);
  assert.deepEqual(calculateAccountDiagnosis(a, 'gemini', now),
    calculateAccountDiagnosis({ ...a, groups: a.groups.slice(1) }, 'gemini', now));
  const accounts = ['a', 'b'].map((id) => ({ id, profile: { email: `${id}@test` }, has_usable_credential: true }));

  assert.deepEqual(calculateDisplayAccounts(accounts, '', 'GEMINI_WEEKLY_QUOTA_DESC', 'DESC', { a, b }, null, 'GEMINI', now).map((a) => a.id), ['a', 'b']);
});

test('shared Argon requires actual shared evidence; unknown/disabled evidence creates no weekly quota', () => {
  const standard = { family: 'gemini', buckets: [model('gemini-5h', 45), ...pool('gemini', 70).buckets] };
  assert.deepEqual(argonQuotaDisplay({ ...snapshot(argon), groups: [standard] }), { state: 'shared' });
  assert.deepEqual(argonQuotaDisplay(snapshot(argon)), { state: 'unknown' });
  assert.deepEqual(argonQuotaDisplay({ ...snapshot(disabled(argon)), groups: [standard] }), { state: 'disabled' });
  assert.equal(argonQuotaDisplay({ models: [], groups: [standard] }), null);
});

test('redacted refresh and access-only accounts stay available; plaintext tokens cannot override credential flags', () => {
  const accounts = [
    { id: 'invalid', has_usable_credential: false, has_refresh_token: false, tokens: { refresh_token: 'stale' } },
    { id: 'refresh', has_usable_credential: true, has_refresh_token: true },
    { id: 'access-only', has_usable_credential: true, has_refresh_token: false },
  ];
  assert.deepEqual(calculateDisplayAccounts(accounts, '', 'EMAIL_ASC', 'ASC', {}, null, 'GEMINI', now,
    { pinActive: false }).map((account) => account.id), ['access-only', 'refresh', 'invalid']);
});

test('working activity uses authoritative account IDs and separates all three groups', () => {
  const accounts = [{ id: 'a', profile: { email: 'a@test' } }, { id: 'b', profile: { email: 'b@test' } }];
  const working = { is_official: true, flow_phase: 'THINKING', exit_alpha: 1, account_id: 'a', runtime_model_id: 'gemini-3-pro' };
  const sessions = [working, { ...working, runtime_model_id: 'gemini-4-argon-high', account_email: 'b@test' },
    { ...working, runtime_model_id: 'claude-opus-5-5', account_id: undefined, account_email: ' B@Test ' }];
  const activity = collectAccountModelActivity(accounts, sessions);
  assert.deepEqual([activity.get('a').gemini, activity.get('a').argon, activity.get('a').claude], [true, true, false]);
  assert.deepEqual([activity.get('b').gemini, activity.get('b').argon, activity.get('b').claude], [false, false, true]);
  for (const extra of [{ is_official: false }, { is_retiring: true }, { exit_alpha: 0.79 }, { flow_phase: 'COMPLETED' },
    { account_id: 'unknown', account_email: 'a@test' }, { exit_alpha: NaN }]) {
    assert.equal(collectAccountModelActivity(accounts, [{ ...working, ...extra }]).size, 0);
  }
  assert.equal(collectAccountModelActivity(accounts, [{ ...working, is_official: undefined, quota_badge_text: 'BYOK' }]).size, 0);
});

test('event dedup ignores progress but tracks group, identity and fade boundaries', () => {
  const session = { session_id: 's', is_official: true, flow_phase: 'THINKING', exit_alpha: 1,
    account_id: 'a', runtime_model_id: 'gemini-3-pro', tokens_per_second: 1 };
  assert.equal(accountSessionSignature(session), accountSessionSignature({ ...session, tokens_per_second: 200, elapsed_seconds: 5 }));
  for (const extra of [{ runtime_model_id: 'gemini-4-argon-high' }, { account_id: 'b' }, { is_official: false },
    { is_retiring: true }, { exit_alpha: 0.79 }, { host_account_email: 'another@test' }]) {
    assert.notEqual(accountSessionSignature(session), accountSessionSignature({ ...session, ...extra }));
  }
});

test('relay activation requires the same source host, serving account and scheduling group', () => {
  const accounts = ['host', 'other', 'serving'].map((id) => ({ id, profile: { email: `${id}@test` } }));
  const assignment = { host_account_id: 'host', serving_account_id: 'serving', family: 'gemini' };
  const session = { is_official: true, flow_phase: 'THINKING', exit_alpha: 1,
    account_id: 'serving', host_account_email: ' HOST@Test ', runtime_model_id: 'gemini-3-pro' };
  const active = (sessions, assignments = [assignment]) =>
    collectActiveAccountRelays(accounts, assignments, collectAccountModelActivity(accounts, sessions));
  assert.deepEqual(active([session]), [assignment]);
  for (const extra of [{ host_account_email: 'other@test' }, { host_account_email: '' },
    { account_id: 'other' }, { account_id: 'unknown', account_email: 'serving@test' },
    { runtime_model_id: 'gemini-4-argon-high' }, { runtime_model_id: 'claude-opus-5-5' },
    { is_official: false }, { is_retiring: true }, { flow_phase: 'COMPLETED' }, { exit_alpha: 0.79 }]) {
    assert.deepEqual(active([{ ...session, ...extra }]), [], JSON.stringify(extra));
  }
  assert.deepEqual(active([]), []);
  const argon = { ...assignment, scheduling_group: 'gemini-argon' };
  const claude = { ...assignment, family: 'claude' };
  assert.deepEqual(active([{ ...session, runtime_model_id: 'gemini-4-argon-high' }], [assignment, argon]), [argon]);
  assert.deepEqual(active([{ ...session, runtime_model_id: 'claude-opus-5-5' }], [assignment, argon, claude]), [claude]);
});

test('runtime serving is group-scoped while model family remains gemini', () => {
  assert.equal(modelTabFamilyKey('GEMINI'), 'gemini');
  assert.equal(modelTabFamilyKey('CLAUDE'), 'claude');
  assert.equal(runtimeSchedulingGroup({ family: 'gemini', model_id: argon.id }), 'gemini-argon');
  assert.equal(runtimeSchedulingGroup({ family: 'gemini-argon' }), 'gemini-argon');
  assert.equal(runtimeSchedulingGroup({ family: 'gemini', scheduling_group: 'gemini-argon' }), 'gemini-argon');
  assert.equal(runtimeSchedulingGroup({ runtime_model_id: argon.id, requested_model_id: 'gemini-3-pro', model_name: 'Custom alias' }), 'gemini-argon');
  assert.equal(runtimeSchedulingGroup({ scheduling_group: 'gemini', model_id: argon.id }), 'gemini');
  assert.equal(runtimeSchedulingGroup({ model_name: 'MODEL_PLACEHOLDER_M418' }), 'gemini-argon');
  assert.equal(runtimeSchedulingGroup({ family: 'gemini' }), 'gemini');
  assert.equal(runtimeSchedulingGroup({}), null);
  const state = { modelTab: 'GEMINI', isActivelyServing: true, servingModelFamily: 'gemini-argon' };
  assert.equal(isServingInCurrentTab(state), true);
  assert.equal(isServingInCurrentTab({ ...state, modelTab: 'CLAUDE' }), false);
  assert.equal(isServingInCurrentTab({ ...state, servingModelFamily: 'gemini' }), true);
});
