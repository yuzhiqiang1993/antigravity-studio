import assert from 'node:assert/strict';
import test from 'node:test';
import { readableModelName } from '../src/domain/model/modelDisplayName.ts';
import {
  accountCapabilities,
  extractFeatureCapabilities,
  formatCompactFeatureLabel,
  formatFeatureCapabilityTooltip,
  matchesCapabilityFilter,
  runtimeSchedulingGroup,
} from '../src/domain/quota/modelCapabilities.ts';
import { calculateDisplayAccounts } from '../src/domain/quota/displaySorter.ts';
import { isServingInCurrentTab, modelTabFamilyKey, normalizedDisplayGroups } from '../src/domain/quota/types.ts';
import { accountSessionSignature, collectAccountModelActivity, collectActiveAccountRelays, resolveAccountHostEmails } from '../src/domain/quota/accountActivity.ts';

const now = 1_800_000_000;
const model = (id, percentage = 80, extra = {}) => ({ id, window: '5h', percentage, remainingFraction: percentage / 100, isExhausted: percentage === 0, ...extra });
const argon = model('gemini-4-argon-high');
const opus = model('claude-opus-5-5-high');
const snapshot = (...models) => ({ models, groups: [] });
const disabled = (entry) => ({ ...entry, disabled: true });
const pool = (id, percentage) => ({ id, family: 'gemini', buckets: [model(`${id}-weekly`, percentage, { window: 'weekly', resetTimeEpochSeconds: now + 86400 })] });

test('host identities stay independent and explicit empty keys suppress legacy and stale detail fallbacks', () => {
  const empty = { ide: '', app: '', cli: '', vscode: '', app_cli: '' };
  const detailed = ['ide', 'app', 'cli', 'vscode'].map((type) => ({ type, is_running: true, active_email: `stale-${type}@test` }));
  assert.deepEqual(resolveAccountHostEmails({ ide: ' IDE@Test ', app: 'app@test', cli: 'cli@test', vscode: 'vscode@test', app_cli: 'wrong@test' }, detailed),
    { ide: 'ide@test', app: 'app@test', cli: 'cli@test', vscode: 'vscode@test', app_cli: '' });
  assert.deepEqual(resolveAccountHostEmails({ ...empty, app_cli: 'wrong@test' }, detailed), empty);
  assert.deepEqual(resolveAccountHostEmails({}, detailed.map((host) => ({ ...host, is_running: false }))), empty);
  const cliOnly = resolveAccountHostEmails({ ...empty, cli: 'cli@test', app_cli: 'cli@test' }, detailed);
  assert.deepEqual(cliOnly, { ...empty, cli: 'cli@test' });
});

test('missing host keys use only same-host running evidence; legacy merged identity never becomes an App identity', () => {
  const legacy = resolveAccountHostEmails({ ide: 'ide@test', app_cli: 'legacy@test' }, []);
  assert.deepEqual(legacy, { ide: 'ide@test', app: '', cli: '', vscode: '', app_cli: 'legacy@test' });
  const current = resolveAccountHostEmails({ ide: '', app: '', app_cli: 'wrong@test' }, [
    { type: 'ide', is_running: true, active_email: 'stale-ide@test' },
    { type: 'app', is_running: true, active_email: 'stale-app@test' },
    { type: 'cli', is_running: true, active_email: 'cli@test' },
    { type: 'extension', is_running: true, active_email: 'vscode@test' },
    { type: 'other', is_running: true, active_email: 'other@test' },
  ]);
  assert.deepEqual(current, { ide: '', app: '', cli: 'cli@test', vscode: 'vscode@test', app_cli: '' });
});

test('backend grace identities remain authoritative until an explicit clearing payload arrives', () => {
  const hosts = [{ type: 'app', is_running: false, active_email: 'old-app@test' }];
  assert.equal(resolveAccountHostEmails({ app: 'grace-app@test' }, hosts).app, 'grace-app@test');
  assert.equal(resolveAccountHostEmails({ app: '', app_cli: 'old-app@test' }, hosts).app, '');
  assert.equal(resolveAccountHostEmails({ app: '', app_cli: 'old-app@test' }, hosts).app_cli, '');
});

test('sorting pins every confirmed host and explicit empty identities never fall back to a primary or legacy alias', () => {
  const accounts = ['z-ide', 'y-app', 'x-cli', 'w-vscode', 'a-idle', 'b-legacy'].map((id) => ({
    id, profile: { email: `${id}@test` }, has_usable_credential: true,
  }));
  const sorted = (activeHostEmails) => calculateDisplayAccounts(accounts, '', 'EMAIL_ASC', 'ASC', {}, null, 'GEMINI', now, {
    activeHostEmails, ideActiveEmail: 'b-legacy@test', appCliActiveEmail: 'b-legacy@test', fallbackHostAccountId: 'z-ide',
  }).map((account) => account.id);
  assert.deepEqual(sorted([' Z-IDE@Test ', 'y-app@test', 'x-cli@test', 'w-vscode@test']),
    ['w-vscode', 'x-cli', 'y-app', 'z-ide', 'a-idle', 'b-legacy']);
  const alphabetical = ['a-idle', 'b-legacy', 'w-vscode', 'x-cli', 'y-app', 'z-ide'];
  assert.deepEqual(sorted([]), alphabetical);
  assert.deepEqual(sorted(['', '   ']), alphabetical);
  assert.deepEqual(sorted(['unknown@test']), alphabetical);
});

test('omitted host list preserves legacy and fallback priority and keeps active sessions decoupled from card order', () => {
  const accounts = ['z-primary', 'y-serving', 'b-legacy', 'a-idle'].map((id) => ({
    id, profile: { email: `${id}@test` }, has_usable_credential: true,
  }));
  const sorted = (options, direction = 'ASC') => calculateDisplayAccounts(
    accounts, '', 'EMAIL_ASC', direction, {}, null, 'GEMINI', now, options,
  ).map((account) => account.id);
  const alphabetical = ['a-idle', 'b-legacy', 'y-serving', 'z-primary'];
  const fallback = { fallbackHostAccountId: 'z-primary' };
  const fallbackOrder = ['z-primary', 'a-idle', 'b-legacy', 'y-serving'];
  assert.deepEqual(sorted(undefined), alphabetical);
  assert.deepEqual(sorted(fallback), fallbackOrder);
  for (const activeHostEmails of [undefined, null]) {
    assert.deepEqual(sorted({ ...fallback, activeHostEmails }), fallbackOrder);
  }
  assert.deepEqual(sorted({ ...fallback, ideActiveEmail: 'b-legacy@test' }),
    ['b-legacy', 'a-idle', 'y-serving', 'z-primary']);
  assert.deepEqual(sorted({ ...fallback, ideActiveEmail: 'unknown@test' }), alphabetical);
  assert.deepEqual(sorted({ ...fallback, activeHostEmails: [] }), alphabetical);
  assert.deepEqual(sorted({ ...fallback, activeHostEmails: ['b-legacy@test'], pinActive: false }), alphabetical);
  assert.deepEqual(sorted({ ...fallback, activeHostEmails: [] }, 'DESC'), [...alphabetical].reverse());
});

for (const [a, o, cohort] of [
  ['supported', 'supported', 'enabled'], ['supported', 'disabled', 'partial'], ['supported', 'unknown', 'partial'],
  ['disabled', 'supported', 'partial'], ['unknown', 'supported', 'partial'], ['disabled', 'disabled', 'unopened'],
  ['disabled', 'unknown', 'unknown'], ['unknown', 'disabled', 'unknown'], ['unknown', 'unknown', 'unknown'],
]) test(`fixed cohort: advanced Gemini ${a}, Opus 5.5 ${o} -> ${cohort}`, () => {
  const evidence = (value, entry) => value === 'unknown' ? [] : [value === 'disabled' ? disabled(entry) : entry];
  assert.deepEqual(accountCapabilities(snapshot(...evidence(a, argon), ...evidence(o, opus))), { advancedGemini: a, opus55: o, cohort });
});

test('capabilities survive exhaustion, zero balances, stale resets and cooldown', () => {
  const cases = [snapshot(argon, opus), snapshot(model(argon.id, 0), model(opus.id, 0)),
    { ...snapshot({ ...argon, window: 'unknown', resetTimeEpochSeconds: 1 }, opus), cooldown_until: now + 99999 }];
  for (const value of cases) {
    assert.equal(accountCapabilities(value).cohort, 'enabled');
    assert.equal(matchesCapabilityFilter(value, 'opus55'), true);
  }
});

test('missing/error/forbidden snapshots are unknown, not unopened; summary quota is not permission', () => {
  for (const value of [undefined, null, snapshot(), { ...snapshot(argon, opus), isError: true },
    { ...snapshot(argon, opus), isForbidden: true }, { models: [], groups: [pool('gemini', 99)] }]) {
    assert.deepEqual(accountCapabilities(value), { advancedGemini: 'unknown', opus55: 'unknown', cohort: 'unknown' });
  }
});

test('only exact Opus 5.5 and Gemini 4+ model identities count, not labels, sibling versions or placeholders', () => {
  for (const id of ['claude-sonnet-5-5-high', 'claude-haiku-5.5', 'claude-opus-5-50', 'claude-opus-5-5high',
    'not-claude-opus-5-5', 'MODEL_PLACEHOLDER_M402']) {
    assert.equal(accountCapabilities(snapshot(argon, { ...model(id), displayName: 'Claude Opus 5.5' })).cohort, 'partial');
  }
  for (const id of ['MODEL_PLACEHOLDER_M417', 'gemini-weekly', 'not-gemini-4-argon-high', 'gemini-4-argon-weekly']) {
    assert.equal(accountCapabilities(snapshot(model(id))).advancedGemini, 'unknown');
  }
  assert.equal(accountCapabilities(snapshot(model('Claude-Opus-5.5-high'))).opus55, 'supported');
  assert.equal(accountCapabilities(snapshot(model('claude-opus-6-0-high'))).opus55, 'supported');
  assert.equal(accountCapabilities(snapshot(model('gemini-5-argon-low'))).advancedGemini, 'supported');
  assert.equal(accountCapabilities(snapshot(model('gemini-4-neon-high'))).advancedGemini, 'supported');
  assert.equal(accountCapabilities(snapshot(model('gemini-helium-high'))).advancedGemini, 'supported');
  assert.equal(accountCapabilities(snapshot(model('gemini-helium-tiered-xhigh'))).advancedGemini, 'supported');
  assert.equal(accountCapabilities(snapshot(model('claude-opus-4-6-thinking'), disabled(model('claude-opus-5-5-disabled')))).opus55, 'disabled');
});

test('disabled sentinel wins over residual enabled variants; individual variants remain distinct', () => {
  assert.equal(accountCapabilities(snapshot(argon, disabled(model('gemini-4-argon-disabled')))).advancedGemini, 'disabled');
  assert.equal(accountCapabilities(snapshot(disabled(argon), model('gemini-4-argon-low'))).advancedGemini, 'supported');
  assert.equal(accountCapabilities(snapshot(disabled(argon))).advancedGemini, 'disabled');
});

test('capability menu filters Opus 5.5 and Hydrogen independently without mutating evidence', () => {
  const hydrogen = model('gemini-4-hydrogen-high', 80, { displayName: 'Gemini 4 Hydrogen (High)', family: 'gemini' });
  const value = snapshot(hydrogen);
  const before = JSON.stringify(value);
  assert.equal(matchesCapabilityFilter(undefined, 'all'), true);
  assert.equal(matchesCapabilityFilter(value, 'hydrogen'), true);
  assert.equal(matchesCapabilityFilter(value, 'opus55'), false);
  assert.equal(matchesCapabilityFilter(snapshot(opus), 'opus55'), true);
  assert.equal(matchesCapabilityFilter(snapshot(opus), 'hydrogen'), false);
  assert.equal(matchesCapabilityFilter(snapshot(model('claude-sonnet-5-5-high')), 'opus55'), false);
  assert.equal(JSON.stringify(value), before);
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

test('working activity uses authoritative account IDs and separates unified Gemini and Claude groups', () => {
  const accounts = [{ id: 'a', profile: { email: 'a@test' } }, { id: 'b', profile: { email: 'b@test' } }];
  const working = { is_official: true, flow_phase: 'THINKING', exit_alpha: 1, account_id: 'a', runtime_model_id: 'gemini-3-pro' };
  const sessions = [working, { ...working, runtime_model_id: 'gemini-4-argon-high', account_email: 'b@test' },
    { ...working, runtime_model_id: 'claude-opus-5-5', account_id: undefined, account_email: ' B@Test ' }];
  const activity = collectAccountModelActivity(accounts, sessions);
  assert.deepEqual([activity.get('a').gemini, activity.get('a').claude], [true, false]);
  assert.deepEqual([activity.get('b').gemini, activity.get('b').claude], [false, true]);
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
  for (const extra of [{ runtime_model_id: 'claude-opus-5-5' }, { account_id: 'b' }, { is_official: false },
    { is_retiring: true }, { exit_alpha: 0.79 }, { host_account_email: 'another@test' },
    { routing_strategy: 'ROUND_ROBIN' }, { routing_strategy: 'RESET_FIRST' }]) {
    assert.notEqual(accountSessionSignature(session), accountSessionSignature({ ...session, ...extra }));
  }
});

test('relay activation requires the same source host, serving account and scheduling group', () => {
  const accounts = ['host', 'other', 'serving'].map((id) => ({ id, profile: { email: `${id}@test` } }));
  const assignment = { host_account_id: 'host', serving_account_id: 'serving', family: 'gemini' };
  const session = { is_official: true, flow_phase: 'THINKING', exit_alpha: 1, routing_strategy: 'FAILOVER_RELAY',
    account_id: 'serving', host_account_email: ' HOST@Test ', runtime_model_id: 'gemini-3-pro' };
  const captured = (assignment, routing_strategy = 'FAILOVER_RELAY') => ({ ...assignment, routing_strategy });
  const active = (sessions, assignments = [assignment]) =>
    collectActiveAccountRelays(accounts, assignments, collectAccountModelActivity(accounts, sessions));
  assert.deepEqual(active([session]), [captured(assignment)]);
  assert.deepEqual(active([session, { ...session }]), [captured(assignment)]);
  assert.deepEqual(active([{ ...session, runtime_model_id: 'gemini-4-argon-high' }]), [captured(assignment)]);
  assert.deepEqual(active([session, { ...session, routing_strategy: 'RESET_FIRST' }]),
    [captured(assignment), captured(assignment, 'RESET_FIRST')]);
  for (const routing_strategy of ['', undefined, 'DIRECT', 'ROUND_ROBIN', 'STICKY_SESSION', 'unknown']) {
    assert.deepEqual(active([{ ...session, routing_strategy }]), []);
  }
  for (const extra of [{ host_account_email: 'other@test' }, { host_account_email: '' },
    { account_id: 'other' }, { account_id: 'unknown', account_email: 'serving@test' },
    { runtime_model_id: 'claude-opus-5-5' },
    { is_official: false }, { is_retiring: true }, { flow_phase: 'COMPLETED' }, { exit_alpha: 0.79 }]) {
    assert.deepEqual(active([{ ...session, ...extra }]), [], JSON.stringify(extra));
  }
  assert.deepEqual(active([]), []);
  const claude = { ...assignment, family: 'claude' };
  assert.deepEqual(active([{ ...session, runtime_model_id: 'claude-opus-5-5' }], [assignment, claude]), [captured(claude)]);
});

test('runtime serving is scoped to unified gemini and claude groups', () => {
  assert.equal(modelTabFamilyKey('GEMINI'), 'gemini');
  assert.equal(modelTabFamilyKey('CLAUDE'), 'claude');
  assert.equal(runtimeSchedulingGroup({ family: 'gemini', model_id: argon.id }), 'gemini');
  assert.equal(runtimeSchedulingGroup({ runtime_model_id: argon.id, requested_model_id: 'gemini-3-pro', model_name: 'Custom alias' }), 'gemini');
  assert.equal(runtimeSchedulingGroup({ scheduling_group: 'gemini', model_id: argon.id }), 'gemini');
  assert.equal(runtimeSchedulingGroup({ model_name: 'MODEL_PLACEHOLDER_M418' }), null);
  assert.equal(runtimeSchedulingGroup({ model_name: 'MODEL_PLACEHOLDER_M418', scheduling_group: 'gemini' }), 'gemini');
  assert.equal(runtimeSchedulingGroup({ model_name: 'MODEL_PLACEHOLDER_M418', canonical_model_id: 'gemini-4-argon-medium' }), 'gemini');
  assert.equal(runtimeSchedulingGroup({ family: 'gemini' }), 'gemini');
  assert.equal(runtimeSchedulingGroup({ model_id: 'claude-opus-5-5' }), 'claude');
  assert.equal(runtimeSchedulingGroup({}), null);
  const state = { modelTab: 'GEMINI', isActivelyServing: true, servingModelFamily: 'gemini' };
  assert.equal(isServingInCurrentTab(state), true);
  assert.equal(isServingInCurrentTab({ ...state, modelTab: 'CLAUDE' }), false);
});

test('feature capabilities derive versions and status dynamically from API models and tags', () => {
  const std5hReset = 1_794_544_238;
  const stdWeeklyReset = 1_794_654_300;
  const snapshot = {
    groups: [
      {
        id: 'gemini',
        family: 'gemini',
        buckets: [
          { id: 'gemini-5h', window: '5h', remainingFraction: 0.1659, resetTimeEpochSeconds: std5hReset },
          { id: 'gemini-weekly', window: 'weekly', remainingFraction: 0.4895, resetTimeEpochSeconds: stdWeeklyReset },
        ],
      },
    ],
    models: [
      { id: 'gemini-3-flash', displayName: 'Gemini 3 Flash', family: 'gemini', window: '5h', remainingFraction: 0.1659, resetTimeEpochSeconds: std5hReset, percentage: 17, isExhausted: false },
      { id: 'gemini-3.8-flash-tiered', displayName: 'gemini-3.8-flash-tiered', family: 'gemini', window: '5h', remainingFraction: 0.1659, resetTimeEpochSeconds: std5hReset, percentage: 17, isExhausted: false },
      { id: 'gemini-3.8-flash-medium', displayName: 'Gemini 3.8 Flash (Medium)', family: 'gemini', window: '5h', remainingFraction: 0.1659, resetTimeEpochSeconds: std5hReset, percentage: 17, isExhausted: false, agentSortOrder: 3 },
      { id: 'gemini-4-hydrogen-high', displayName: 'Gemini 4 Hydrogen (High)', family: 'gemini', window: '5h', remainingFraction: 0.1659, resetTimeEpochSeconds: std5hReset, percentage: 17, isExhausted: false, tagTitle: 'New', agentSortOrder: 1 },
      { id: 'orchestrator-argon', displayName: 'Orchestrator (Argon)', family: 'gemini', window: '5h', remainingFraction: 0.1659, resetTimeEpochSeconds: std5hReset, percentage: 17, isExhausted: false, tagTitle: 'New', agentSortOrder: 2 },
      { id: 'gemini-4-argon-high', displayName: 'Gemini 4 Argon (High)', family: 'gemini', window: '5h', remainingFraction: 0.1659, resetTimeEpochSeconds: std5hReset, percentage: 17, isExhausted: false, tagTitle: 'New', agentSortOrder: 0 },
      { id: 'gemini-4-carbon-disabled', displayName: 'Gemini 4 Carbon', family: 'gemini', window: 'unknown', remainingFraction: 0, percentage: 0, isExhausted: false, disabled: true, tagTitle: 'Unavailable', tagDescription: 'Ultra only', agentSortOrder: 5 },
      { id: 'claude-opus-6-0-high', displayName: 'Claude Opus 6.0 (High)', family: 'claude', window: '5h', remainingFraction: 1, percentage: 100, isExhausted: false, tagTitle: 'New', agentSortOrder: 4 },
    ],
  };

  const features = extractFeatureCapabilities(snapshot);
  assert.deepEqual(features.map((f) => f.displayName), [
    'Gemini 4 Argon',
    'Gemini 4 Hydrogen',
    'Orchestrator (Argon)',
    'Gemini 3.8 Flash',
    'Claude Opus 6.0',
    'Gemini 4 Carbon',
  ]);
  const byName = Object.fromEntries(features.map((f) => [f.displayName, f]));
  assert.equal(byName['Gemini 4 Hydrogen'].status, 'supported');
  assert.equal(byName['Gemini 3.8 Flash'].status, 'supported');
  assert.equal(byName['Gemini 4 Argon'].status, 'supported');
  assert.equal(byName['Orchestrator (Argon)'].status, 'supported');
  assert.equal(byName['Gemini 4 Carbon'].status, 'disabled');
  assert.equal(byName['Claude Opus 6.0'].family, 'claude');
  assert.equal(byName['Claude Opus 6.0'].status, 'supported');
  assert.equal(byName['Gemini 3 Flash'], undefined);
  assert.equal(byName['gemini-3.8-flash-tiered'], undefined);

  const disabledSnapshot = {
    groups: [],
    models: [
      { id: 'gemini-3.8-flash-high', displayName: 'Gemini 3.8 Flash (High)', family: 'gemini', window: '5h', remainingFraction: 1, percentage: 100, isExhausted: false, agentSortOrder: 0 },
      { id: 'gemini-3.8-flash-tiered', displayName: 'gemini-3.8-flash-tiered', family: 'gemini', window: '5h', remainingFraction: 1, percentage: 100, isExhausted: false },
      { id: 'gemini-4-carbon-disabled', displayName: 'Gemini 4 Carbon', family: 'gemini', window: 'unknown', remainingFraction: 0, percentage: 0, isExhausted: false, disabled: true, tagTitle: 'Unavailable', tagDescription: 'Gemini 4 Carbon is currently available to Ultra plan subscribers.', agentSortOrder: 1 },
      { id: 'gemini-4-argon-disabled', displayName: 'Gemini 4 Argon', family: 'gemini', window: 'unknown', remainingFraction: 0, percentage: 0, isExhausted: false, disabled: true, tagTitle: 'Unavailable', tagDescription: 'Gemini 4 Argon is currently available to Ultra and paid Pro plan subscribers.', agentSortOrder: 2 },
      { id: 'gemini-4-hydrogen-disabled', displayName: 'Gemini 4 Hydrogen', family: 'gemini', window: 'unknown', remainingFraction: 0, percentage: 0, isExhausted: false, disabled: true, tagTitle: 'Unavailable', tagDescription: 'Gemini 4 Hydrogen is currently available to paid Pro and Ultra subscribers.', agentSortOrder: 3 },
    ],
  };
  const disabledByName = Object.fromEntries(extractFeatureCapabilities(disabledSnapshot).map((f) => [f.displayName, f]));
  assert.equal(disabledByName['gemini-3.8-flash-tiered'], undefined);
  assert.equal(disabledByName['Gemini 3.8 Flash'].status, 'supported');
  assert.equal(disabledByName['Gemini 4 Hydrogen'].status, 'disabled');
  assert.equal(disabledByName['Gemini 4 Argon'].status, 'disabled');
  assert.equal(disabledByName['Gemini 4 Carbon'].status, 'disabled');
});

test('formatFeatureCapabilityTooltip renders raw upstream tagDescription or tagTitle without hardcoded translation', () => {
  const carbon = {
    key: 'gemini-4-carbon',
    displayName: 'Gemini 4 Carbon',
    family: 'gemini',
    status: 'disabled',
    tagTitle: 'Unavailable',
    tagDescription: 'Gemini 4 Carbon is currently available to Ultra plan subscribers.',
  };
  assert.equal(
    formatFeatureCapabilityTooltip(carbon),
    'Gemini 4 Carbon: Gemini 4 Carbon is currently available to Ultra plan subscribers.',
  );

  const leavingFlash = {
    key: 'gemini-3-8-flash',
    displayName: 'Gemini 3.8 Flash',
    family: 'gemini',
    status: 'notice',
    tagTitle: 'Leaving Soon',
    tagDescription: 'Use Hydrogen for better quality with lower quota usage. Leaving on Nov 30.',
  };
  assert.equal(
    formatFeatureCapabilityTooltip(leavingFlash),
    'Gemini 3.8 Flash: Use Hydrogen for better quality with lower quota usage. Leaving on Nov 30.',
  );

  const titleOnly = {
    key: 'gemini-4-neon',
    displayName: 'Gemini 4 Neon',
    family: 'gemini',
    status: 'supported',
    tagTitle: 'New',
  };
  assert.equal(formatFeatureCapabilityTooltip(titleOnly), 'Gemini 4 Neon: New');

  const supportedPlain = {
    key: 'gemini-4-hydrogen',
    displayName: 'Gemini 4 Hydrogen',
    family: 'gemini',
    status: 'supported',
  };
  assert.equal(formatFeatureCapabilityTooltip(supportedPlain), 'Gemini 4 Hydrogen');
});

test('non-gemini prefixed Gemini family models route into unified gemini group', () => {
  assert.equal(runtimeSchedulingGroup({ canonical_model_id: 'MODEL_PLACEHOLDER_M901', display_name: 'Agent Synth (Argon)', family: 'gemini' }), 'gemini');
  assert.equal(runtimeSchedulingGroup({ canonical_model_id: 'agent-synth-argon', family: 'gemini' }), 'gemini');
  assert.equal(runtimeSchedulingGroup({ canonical_model_id: 'agent-synth-carbon', display_name: 'Agent Synth (Carbon)', family: 'gemini' }), 'gemini');
  assert.equal(runtimeSchedulingGroup({ model_id: 'gemini-pro-orchestrator-g1-pro' }), 'gemini');
});

test('compact feature labels strip redundant family prefixes while keeping disambiguating qualifiers', () => {
  assert.equal(formatCompactFeatureLabel({ displayName: 'Gemini 4 Neon', family: 'gemini' }), 'Neon');
  assert.equal(formatCompactFeatureLabel({ displayName: 'Gemini 4 Hydrogen', family: 'gemini' }), 'Hydrogen');
  assert.equal(formatCompactFeatureLabel({ displayName: 'Orchestrator (Neon)', family: 'gemini' }), 'Orchestrator (Neon)');
  assert.equal(formatCompactFeatureLabel({ displayName: 'Gemini 3.8 Flash', family: 'gemini' }), '3.8 Flash');
  assert.equal(formatCompactFeatureLabel({ displayName: 'Gemini 4 Argon', family: 'gemini' }), 'Argon');
  assert.equal(formatCompactFeatureLabel({ displayName: 'Orchestrator (Argon)', family: 'gemini' }), 'Orchestrator (Argon)');
  assert.equal(formatCompactFeatureLabel({ displayName: 'Gemini 4 Carbon', family: 'gemini' }), 'Carbon');
  assert.equal(formatCompactFeatureLabel({ displayName: 'Orchestrator (Carbon)', family: 'gemini' }), 'Orchestrator (Carbon)');
  assert.equal(formatCompactFeatureLabel({ displayName: 'Claude Opus 5.5', family: 'claude' }), 'Opus 5.5');
});

test('unified Gemini pool keeps standard 5h/weekly quota and lists all Gemini models together', () => {
  const fiveHourReset = now + 3 * 3600;
  const weeklyReset = now + 5 * 86400;
  const sharedModels = [
    { id: 'gemini-4-neon-high', displayName: 'Gemini 4 Neon (High)', family: 'gemini', window: '5h', remainingFraction: 0.96, percentage: 96, resetTimeEpochSeconds: fiveHourReset, isExhausted: false, agentSortOrder: 0 },
    { id: 'gemini-4-hydrogen-high', displayName: 'Gemini 4 Hydrogen (High)', family: 'gemini', window: '5h', remainingFraction: 0.96, percentage: 96, resetTimeEpochSeconds: fiveHourReset, isExhausted: false, agentSortOrder: 1 },
    { id: 'gemini-3.8-flash-medium', displayName: 'Gemini 3.8 Flash (Medium)', family: 'gemini', window: '5h', remainingFraction: 0.96, percentage: 96, resetTimeEpochSeconds: fiveHourReset, isExhausted: false, agentSortOrder: 2 },
    { id: 'gemini-4-argon-high', displayName: 'Gemini 4 Argon (High)', family: 'gemini', window: '5h', remainingFraction: 0.96, percentage: 96, resetTimeEpochSeconds: fiveHourReset, isExhausted: false, agentSortOrder: 3 },
    { id: 'gemini-pro-orchestrator-argon', displayName: 'Orchestrator (Argon)', family: 'gemini', window: '5h', remainingFraction: 0.96, percentage: 96, resetTimeEpochSeconds: fiveHourReset, isExhausted: false, agentSortOrder: 4 },
    { id: 'gemini-4-carbon-high', displayName: 'Gemini 4 Carbon (High)', family: 'gemini', window: '5h', remainingFraction: 0.96, percentage: 96, resetTimeEpochSeconds: fiveHourReset, isExhausted: false, agentSortOrder: 5 },
  ];
  const sharedBuckets = [
    { id: 'gemini-5h', displayName: 'Gemini Models', family: 'gemini', window: '5h', remainingFraction: 0.96, percentage: 96, resetTimeEpochSeconds: fiveHourReset, isExhausted: false },
    { id: 'gemini-weekly', displayName: 'Gemini Models', family: 'gemini', window: 'weekly', remainingFraction: 0.94, percentage: 94, resetTimeEpochSeconds: weeklyReset, isExhausted: false },
  ];

  const cleanUltra = {
    paidTierId: 'g1-ultra-tier',
    groups: [{ id: 'gemini', family: 'gemini', label: 'Gemini', displayName: 'Gemini Models', buckets: sharedBuckets }],
    models: sharedModels,
  };

  const displayGroups = normalizedDisplayGroups(cleanUltra);
  const geminiGroup = displayGroups.find((g) => g.family === 'gemini');
  assert.ok(geminiGroup, 'missing unified gemini group');
  assert.equal(geminiGroup.buckets.find((b) => b.window === '5h')?.percentage, 96);
  assert.equal(geminiGroup.buckets.find((b) => b.window === 'weekly')?.percentage, 94);

  const byName = Object.fromEntries(extractFeatureCapabilities(cleanUltra).map((f) => [f.displayName, f]));
  for (const name of ['Gemini 4 Neon', 'Gemini 4 Hydrogen', 'Gemini 3.8 Flash', 'Gemini 4 Argon', 'Orchestrator (Argon)', 'Gemini 4 Carbon']) {
    assert.equal(byName[name]?.family, 'gemini', name);
    assert.equal(byName[name]?.status, 'supported', name);
  }
});

test('advanced Gemini 4+ cohort, low-end Pro sonar/4.6 exclusion, raw notice tooltips, and Gemini RESTRICTED sink', () => {
  // 1. 基础 gemini-4-argon-disabled 存在时，活跃的新一代 Gemini 4 主力或编排器 + Opus 5.5 仍识别 cohort='enabled'
  const sunsetDisabled = disabled(model('gemini-4-argon-disabled'));
  assert.equal(accountCapabilities(snapshot(sunsetDisabled, model('gemini-4-neon-high'), opus)).cohort, 'enabled');
  assert.equal(accountCapabilities(snapshot(sunsetDisabled, model('gemini-4-carbon-xhigh'), model('claude-opus-5-5-max'))).cohort, 'enabled');
  assert.equal(accountCapabilities(snapshot(sunsetDisabled, model('gemini-4-neon-high'), opus, disabled(model('claude-opus-6-0-disabled')))).cohort, 'enabled');
  assert.equal(accountCapabilities(snapshot(sunsetDisabled, model('gemini-pro-orchestrator-argon'), opus)).advancedGemini, 'supported');
  assert.equal(accountCapabilities(snapshot(sunsetDisabled, model('gemini-pro-orchestrator-argon'), opus)).cohort, 'enabled');

  // 2. 低端 Pro 含内部辅助模型 gemini-4-hydrogen-sonar 与旧代 claude-opus-4-6-thinking 时，不得误判为高阶 Pro 队列
  const lowEndProSnap = snapshot(
    { ...model('gemini-4-hydrogen-sonar'), displayName: 'gemini-4-hydrogen-sonar' },
    { ...model('gemini-4-argon-sonar'), displayName: 'gemini-4-argon-sonar' },
    disabled(model('gemini-4-argon-disabled')),
    disabled(model('gemini-4-carbon-disabled')),
    disabled(model('gemini-4-hydrogen-disabled')),
    disabled(model('gemini-4-neon-disabled')),
    model('gemini-3.8-flash-high'),
    model('claude-opus-4-6-thinking'),
  );
  assert.deepEqual(accountCapabilities(lowEndProSnap), { advancedGemini: 'disabled', opus55: 'unknown', cohort: 'unknown' });

  // 3. Leaving Soon / Retiring Soon / Deprecated 标签识别为 notice，且悬浮提示原样保留上游英文文案
  const leavingSnap = {
    groups: [],
    models: [
      { id: 'gemini-4-argon-high', displayName: 'Gemini 4 Argon (High)', family: 'gemini', window: '5h', remainingFraction: 0.9, percentage: 90, isExhausted: false, tagTitle: 'Leaving Soon', tagDescription: 'Leaving soon on 2026-11-30. Switch to Gemini 4 Neon for agent tasks.', agentSortOrder: 0 },
      { id: 'claude-sonnet-4-6', displayName: 'Claude Sonnet 4.6', family: 'claude', window: '5h', remainingFraction: 0.9, percentage: 90, isExhausted: false, tagTitle: 'Notice', tagDescription: 'Claude Sonnet 4.6 is retiring soon for Pro and Ultra subscribers. Upgrade to Claude Sonnet 4.7 instead of 4.6.', agentSortOrder: 1 },
    ],
  };
  const feats = extractFeatureCapabilities(leavingSnap);
  assert.equal(feats[0].status, 'notice');
  assert.equal(feats[1].status, 'notice');
  assert.equal(
    formatFeatureCapabilityTooltip(feats[0]),
    'Gemini 4 Argon: Leaving soon on 2026-11-30. Switch to Gemini 4 Neon for agent tasks.',
  );
  assert.equal(
    formatFeatureCapabilityTooltip(feats[1]),
    'Claude Sonnet 4.6: Claude Sonnet 4.6 is retiring soon for Pro and Ultra subscribers. Upgrade to Claude Sonnet 4.7 instead of 4.6.',
  );

  // 4. gemini_status === 'RESTRICTED' 在 GEMINI 页签下沉底不可用层
  const accounts = [
    { id: 'a-restricted', profile: { email: 'a@test' }, has_usable_credential: true, gemini_status: 'RESTRICTED' },
    { id: 'b-healthy', profile: { email: 'b@test' }, has_usable_credential: true, gemini_status: 'AVAILABLE' },
  ];
  const quotas = {
    'a-restricted': { groups: [pool('gemini', 95)] },
    'b-healthy': { groups: [pool('gemini', 40)] },
  };
  assert.deepEqual(
    calculateDisplayAccounts(accounts, '', 'DEFAULT', 'ASC', quotas, null, 'GEMINI', now, { pinActive: false }).map((acc) => acc.id),
    ['b-healthy', 'a-restricted'],
  );
});

test('模型名称优先保留请求快照，旧记录可从精确配置或目录 ID 恢复', () => {
  const catalog = 'byok-gpt-6-2-astra-ed9e8edc-max';
  const runtime = 'MODEL_PLACEHOLDER_M995';
  const config = { model_route_variants: [{ catalog_model_id: catalog, runtime_model_id: runtime, display_name: '重命名的模型 (Max)' }] };
  assert.equal(readableModelName(catalog, 'GPT-6.2-Astra (High)', config), 'GPT-6.2-Astra (High)');
  assert.equal(readableModelName(`models/${catalog}`, runtime, config), '重命名的模型 (Max)');
  assert.equal(readableModelName(catalog, '', null), 'gpt-6-2-astra-max');
  assert.equal(readableModelName(runtime, '', null), '');
  assert.equal(readableModelName(catalog, '', null, false), '');
});
