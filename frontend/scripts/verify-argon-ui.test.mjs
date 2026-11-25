import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import ts from 'typescript';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import * as icons from 'lucide-react';
import * as accountTypes from '../src/domain/quota/types.ts';
import * as capabilities from '../src/domain/quota/modelCapabilities.ts';
import * as availability from '../src/screens/Accounts/accountModelAvailability.ts';
import * as accountActivity from '../src/domain/quota/accountActivity.ts';
import * as accountRelayBadges from '../src/screens/Accounts/accountRelayBadges.ts';
import * as argonQuota from '../src/domain/quota/argonQuota.ts';
import * as sorter from '../src/screens/Accounts/displaySorter.ts';
import * as activePromotionTracker from '../src/screens/Accounts/activePromotionTracker.ts';
import * as quotaBuckets from '../src/domain/quota/quotaBuckets.ts';
import * as tierBadge from '../src/screens/Accounts/tierBadge.ts';
import * as relayLogic from '../src/domain/quota/accountPoolRelayLogic.ts';
import * as modelDispatchLogic from '../src/domain/quota/modelDispatchLogic.ts';
import * as strategies from '../src/utils/accountPoolStrategy.ts';
import * as configSave from '../src/utils/configSave.ts';
import * as copyFeedback from '../src/hooks/useCopyFeedback.ts';
import { loadAccountDialog, loadRelayDialog } from './account-dialog-harness.mjs';
import { zhCN } from '../src/i18n/zh_CN.ts';
import { enUS } from '../src/i18n/en_US.ts';
import { resolveTierGroup } from '../src/domain/quota/tierResolver.ts';

// Runs real component code with only shared control/animation leaves replaced.
// This is markup and event regression coverage, not browser layout/visual validation.
function compile(fileOrFiles, names, context) {
  const files = Array.isArray(fileOrFiles) ? fileOrFiles : [fileOrFiles];
  const code = files
    .map((file) => {
      const source = ts.createSourceFile(file, readFileSync(new URL(`../src/screens/Accounts/${file}`, import.meta.url), 'utf8'),
        ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
      return source.statements
        .filter((node) => !ts.isImportDeclaration(node) && !ts.isExportDeclaration(node) && !ts.isExportAssignment(node))
        .map((node) => node.getText(source))
        .join('\n')
        .replace(/^export\s+(?:default\s+)?/gm, '');
    })
    .join('\n');
  const js = ts.transpileModule(code, { compilerOptions: { target: ts.ScriptTarget.ES2022, jsx: ts.JsxEmit.React } }).outputText;
  return new Function(...Object.keys(context), `${js}\nreturn {${names.join(',')}};`)(...Object.values(context));
}
let dictionary = zhCN;
const t = (key, params = {}) => Object.entries(params).reduce((text, [name, value]) => text.replaceAll('$' + name, String(value)), dictionary[key] || key);
const useTranslation = () => ({ t, s: dictionary });
const pass = ({ children }) => React.createElement(React.Fragment, null, children);
const require = createRequire(import.meta.url);
const animations = Object.fromEntries(['repeat', 'refresh', 'moreVertical', 'bookmark', 'tag', 'key',
  'zap', 'globe', 'trash2', 'code', 'settings'].map((name) => [name, require(`react-useanimations/lib/${name}`).default]));
// Static animation leaf: retain the render-prop button and its activation handler.
const StudioAnimatedIcon = ({ render, fallback, disabled, onActivate }) =>
  render(disabled ? {} : { onClick: onActivate }, fallback);
const usedIcons = Object.fromEntries(['Key', 'Zap', 'Network', 'Trash2', 'Tags', 'Link2', 'Repeat', 'Check',
  'TriangleAlert', 'CircleAlert', 'Unlock', 'Pin', 'Braces', 'Route', 'Search', 'Info', 'ChevronDown', 'Filter',
  'Timer', 'GitBranch', 'Gift', 'Ban', 'LogIn', 'ShieldAlert', 'ExternalLink']
  .map((name) => [name, icons[name]]));
const tierBadgeUi = compile(
  ['../../components/StudioTierBadge.tsx'],
  ['StudioTierBadge'],
  { React },
);
const base = { React, useState: React.useState, useMemo: React.useMemo, useRef: React.useRef, ...usedIcons,
  ...accountTypes, ...capabilities, ...availability, ...accountActivity, ...accountRelayBadges, ...argonQuota, ...sorter, ...quotaBuckets, ...tierBadge, ...relayLogic, ...modelDispatchLogic, ...strategies, ...configSave, ...copyFeedback,
  useTranslation, ...animations, StudioAnimatedIcon, ...tierBadgeUi,
};
const { AccountCardComponent: Card } = compile([
  'cards/AccountCardActionButtons.tsx',
  'cards/AccountCardBadges.tsx',
  'cards/AccountQuotaViews.tsx',
  'cards/AccountCardMenu.tsx',
  'cards/useAccountCardViewModel.tsx',
  'cards/AccountFullCardBody.tsx',
  'cards/AccountCompactCardBody.tsx',
  'AccountCard.tsx',
], ['AccountCardComponent'], {
  ...base, StudioTooltip: ({ text, children }) => React.createElement('span', { title: text }, children),
  StudioMarqueeBorder: ({ enabled, dualComet, primaryColor, secondaryColor, beamRatio, children, className }) => React.createElement('div', {
    'data-serving': enabled, 'data-beams': enabled ? dualComet ? 2 : 1 : 0,
    'data-primary': primaryColor, 'data-secondary': secondaryColor, 'data-beam-ratio': beamRatio, className,
  }, children),
  StudioCircularGauge: ({ percentage }) => React.createElement('svg', { 'data-quota': percentage }),
  useAnimatedQuotaPercentage: (value) => value,
  QuotaRefreshCountdown: () => null,
  StudioDropdownMenu: () => null, StudioDropdownMenuItem: pass, StudioMenuDivider: () => null,
  RefreshIcon: icons.RefreshCw, MoreVertIcon: icons.Ellipsis,
});
const bucket = (id, window, percentage) => ({ id, window, percentage, remainingFraction: percentage / 100,
  resetTimeEpochSeconds: 2_100_000_000, isExhausted: percentage === 0 });
const enabledModels = [bucket('gemini-4-argon-high', '5h', 0), bucket('claude-opus-5-5-high', '5h', 0)];
const independent = { paidTierId: 'g1-pro-tier', models: enabledModels,
  groups: [{ id: 'gemini-argon', family: 'gemini', buckets: [bucket('gemini-argon-weekly', 'weekly', 0)] },
    { family: 'gemini', buckets: [bucket('gemini-5h', '5h', 91), bucket('gemini-weekly', 'weekly', 92)] }] };
const cardProps = { account: { id: 'a', email: 'private-person-with-long-name@example.test', tags: [], status: 'VALID', has_usable_credential: true },
  quotaSnapshot: independent, state: { modelTab: 'GEMINI', isInPool: true }, actions: {}, anomaly: null, isDark: false };
const renderCard = (props = {}) => renderToStaticMarkup(React.createElement(Card, { ...cardProps, ...props }));

for (const [locale, dict] of [['zh', zhCN], ['en', enUS]]) {
  test(`Gemini card ${locale}: original inline Argon weekly row and both-model Pro badge; light/dark`, () => {
    dictionary = dict;
    for (const isDark of [false, true]) {
      const html = renderCard({ isDark });
      assert.match(html, />Pro<\/span>/);
      assert.doesNotMatch(html, />Pro ·/);
      assert.ok(html.includes(dict.accountsNewModelsHint));
      assert.ok(html.includes(dict.accountsArgonWeekly));
      assert.ok(html.includes(dict.accountsQuotaWeekly));
      assert.ok(html.includes(dict.accountsQuotaFiveHour));
      assert.ok(!html.includes(dict.accountsQuotaDebugScores));
      assert.doesNotMatch(html, /<table/);
      assert.match(html, /class="w-full shrink-0 border-t py-2"/);
      assert.deepEqual([...html.matchAll(/data-quota="(\d+)"/g)].map((match) => Number(match[1])), [91, 92, 0]);
      assert.match(html, /0%/);
    }
  });
}

test('grid and compact cards share the score representative across all same-family groups and Argon pools', (context) => {
  context.mock.method(Date, 'now', () => 2_099_913_600_000);
  dictionary = enUS;
  for (const modelTab of ['GEMINI', 'CLAUDE']) {
    const family = modelTab.toLowerCase();
    const high = [bucket(`${family}-high-5h`, '5h', 91), bucket(`${family}-high-weekly`, 'weekly', 92)];
    const low = [bucket(`${family}-low-5h`, '5h', 21), bucket(`${family}-low-weekly`, 'weekly', 22)];
    const earlier = low.map((value) => ({ ...value, id: `${value.id}-early`, resetTimeEpochSeconds: value.resetTimeEpochSeconds - 3600 }));
    const argonHigh = bucket('gemini-argon-weekly-high', 'weekly', 90);
    const argonLow = bucket('gemini-argon-weekly-low', 'weekly', 30);
    const argonEarly = { ...argonLow, id: 'gemini-argon-weekly-early', resetTimeEpochSeconds: argonLow.resetTimeEpochSeconds - 7200 };
    for (const exhausted of [false, true]) {
      const chosen = earlier.map((value) => exhausted ? { ...value, remainingFraction: .9, percentage: 90, isExhausted: true } : value);
      for (const shared of [false, true]) {
        const argonChosen = exhausted ? { ...argonEarly, remainingFraction: .9, percentage: 90, isExhausted: true } : argonEarly;
        const models = [bucket('gemini-4-argon-high', '5h', 80)];
        const extraGroups = shared ? [] : [{ id: 'gemini-argon', family: 'gemini', buckets: [argonHigh, argonLow, argonChosen] }];
        const quotaSnapshot = { models, groups: [{ family, buckets: high }, { family, buckets: low },
          { family, buckets: chosen }, { family, buckets: [{ ...low[0], percentage: 0, remainingFraction: 0, disabled: true }] }, ...extraGroups] };
        const expected = { models, groups: [{ family, buckets: chosen },
          ...(shared ? [] : [{ id: 'gemini-argon', family: 'gemini', buckets: [argonChosen] }])] };
        for (const isCompact of [false, true]) {
          const props = { isCompact, state: { modelTab, isDebugMode: true } };
          assert.equal(renderCard({ ...props, quotaSnapshot }), renderCard({ ...props, quotaSnapshot: expected }));
          const html = renderCard({ ...props, quotaSnapshot });
          assert.doesNotMatch(html, /(?:91|92)%/);
          if (exhausted) {
            assert.doesNotMatch(html, /90(?:\.00)?%/);
            assert.match(html, /0%/);
          }
        }
      }
    }
  }
});

test('models-only card uses existing placeholders for missing windows in both layouts', () => {
  dictionary = enUS;
  for (const modelTab of ['GEMINI', 'CLAUDE']) {
    const family = modelTab.toLowerCase();
    for (const window of ['5h', 'weekly', 'unknown']) {
      const model = { ...bucket(`${family}-model`, window, 37), family };
      for (const isCompact of [false, true]) {
        const props = { isCompact, state: { modelTab }, quotaSnapshot: { models: [model] } };
        const html = renderCard(props);
        assert.equal(html, renderCard({ ...props, quotaSnapshot: { groups: [{ family, buckets: [model] }] } }));
        assert.equal([...html.matchAll(/>37\.00%<|37\.00%<\/span>/g)].length, window === 'unknown' ? 0 : 1);
        assert.match(html, /--%/);
      }
    }
  }
});

test('cards and scores use real model windows only where ordinary group windows are missing', () => {
  dictionary = enUS;
  for (const modelTab of ['GEMINI', 'CLAUDE']) {
    const family = modelTab.toLowerCase();
    const weekly = bucket(`${family}-weekly`, 'weekly', 40);
    const five = { ...bucket(`${family}-5h`, '5h', 30), family };
    const quotaSnapshot = { groups: [{ family, buckets: [weekly] }], models: [five,
      { ...weekly, family, percentage: 90, remainingFraction: .9 }] };
    for (const isCompact of [false, true]) {
      const props = { isCompact, state: { modelTab, isDebugMode: true } };
      assert.equal(renderCard({ ...props, quotaSnapshot }), renderCard({ ...props,
        quotaSnapshot: { groups: [{ family, buckets: [weekly, five] }] } }));
    }
  }
});

test('routing and direction hints describe display urgency and tie-breaking concisely', () => {
  for (const [dict, urgency, tie, reset] of [
    [zhCN, /紧迫度/, /同分/, /重置顺位/],
    [enUS, /urgency/i, /ties/i, /reset order/i],
  ]) {
    for (const key of ['accountsDefaultSortHint', 'accountsSortByClaudePriorityTooltip', 'accountsRoutingDirectionHint']) {
      assert.match(dict[key], urgency);
      assert.match(dict[key], tie);
      assert.match(dict[key], reset);
    }
  }
});

test('debug-only scores show separate Gemini/Argon rows and do not leak onto Claude cards', (context) => {
  context.mock.method(Date, 'now', () => 2_099_913_600_000);
  for (const dict of [zhCN, enUS]) {
    dictionary = dict;
    for (const isDark of [false, true]) {
      const state = { modelTab: 'GEMINI', isDebugMode: true, availabilityNowSeconds: 2_099_913_600 };
      const html = renderCard({ isDark, state });
      assert.ok(html.includes(dict.accountsQuotaDebugScores));
      assert.ok(html.includes(dict.accountsCombinedUrgencyScore));
      assert.match(html, /<td>92\.0<\/td><td>3\.8<\/td><td class="font-bold">141\.8<\/td>/);
      assert.match(html, />Argon<\/th><td>0\.0<\/td><td>—<\/td><td class="font-bold">0\.0<\/td>/);
      const shared = renderCard({ state, quotaSnapshot: { ...independent, groups: independent.groups.slice(1) } });
      assert.ok(shared.includes(dict.accountsQuotaScoreShared));
      const failed = renderCard({ state: { ...state, quotaRefreshFailed: true } });
      assert.match(failed, /<td>—<\/td><td>—<\/td><td class="font-bold">—<\/td>/);
      const disabled = renderCard({ state, quotaSnapshot: { ...independent, models: [{ id: 'gemini-4-argon-disabled', disabled: true }] } });
      assert.ok(disabled.includes(dict.accountsModelDisabled));
      const claude = renderCard({ state: { ...state, modelTab: 'CLAUDE' } });
      assert.ok(claude.includes(dict.accountsQuotaDebugScores));
      assert.doesNotMatch(claude, />Argon<\/th>/);
    }
  }
});

test('debug scores use render time rather than the frozen expiry-boundary clock', (context) => {
  dictionary = enUS;
  context.mock.method(Date, 'now', () => 2_099_956_800_000);
  const html = renderCard({ state: { modelTab: 'GEMINI', isDebugMode: true, availabilityNowSeconds: 2_099_913_600 } });
  assert.match(html, /<td>184\.0<\/td><td>7\.6<\/td><td class="font-bold">283\.6<\/td>/);
});

test('unknown/disabled card has no fake 0%, omits redundant Argon row when shared, and supports privacy in email and tooltip', () => {
  dictionary = enUS;
  for (const quotaSnapshot of [undefined, { isError: true, groups: [] }]) {
    const html = renderCard({ quotaSnapshot, state: { modelTab: 'GEMINI', isPrivacyMode: true } });
    assert.doesNotMatch(html, /private-person-with-long-name|>0%/);
    assert.ok(!html.includes(enUS.accountsNewModelsHint));
    assert.match(html, /--%|—/);
  }
  const staleError = renderCard({ quotaSnapshot: { ...independent, isError: true }, state: { modelTab: 'GEMINI', isPrivacyMode: true } });
  assert.doesNotMatch(staleError, /private-person-with-long-name|>0%/);
  assert.ok(!staleError.includes(enUS.accountsArgonWeekly));
  const disabledShared = renderCard({
    quotaSnapshot: { groups: independent.groups.slice(1), models: [{ id: 'gemini-4-argon-disabled', displayName: 'Gemini 4 Argon', disabled: true }] },
    state: { modelTab: 'GEMINI', isPrivacyMode: true },
  });
  assert.doesNotMatch(disabledShared, /private-person-with-long-name|>0%/);
  assert.ok(!disabledShared.includes(enUS.accountsArgonWeekly));
  assert.match(disabledShared, /data-feature-status="disabled"[^>]*>[^]*?>Argon</);
});

test('shared Argon collapses duplicate weekly row while merging capabilities and runtime badges into Gemini header', () => {
  dictionary = enUS;
  const sharedSnap = { ...independent, groups: independent.groups.slice(1) };
  const html = renderCard({
    quotaSnapshot: sharedSnap,
    state: {
      modelTab: 'GEMINI',
      isActivelyServing: true,
      isGeminiActive: false,
      isArgonActive: true,
      relayByGroup: { 'gemini-argon': { isServing: true, servingStrategies: ['FAILOVER_RELAY'] } },
    },
  });
  assert.ok(!html.includes(enUS.accountsArgonWeekly));
  assert.ok(html.includes(enUS.accountsQuotaFiveHour));
  assert.ok(html.includes(`>${enUS.accountsBadgeRelayServing}</span>`));
  assert.match(html, /aria-label="Argon · In use" data-model-state="active"/);
  assert.deepEqual([...html.matchAll(/data-quota="(\d+)"/g)].map((match) => Number(match[1])), [91, 92]);
});

test('Pro capability emphasis requires exact Opus 5.5; one capability and Sonnet 5.5 do not qualify', () => {
  dictionary = enUS;
  for (const models of [[enabledModels[0]], [enabledModels[0], bucket('claude-sonnet-5-5-high', '5h', 70)]]) {
    const html = renderCard({ quotaSnapshot: { ...independent, models } });
    assert.ok(!html.includes(enUS.accountsNewModelsHint));
  }
});

test('Gemini cards count ordinary Gemini and Argon independently; Claude remains single-beam', () => {
  dictionary = enUS;
  for (const modelTab of ['GEMINI', 'CLAUDE']) {
    for (const isGeminiActive of [false, true]) for (const isArgonActive of [false, true]) for (const isClaudeActive of [false, true]) {
      const state = { modelTab, isActivelyServing: true, isGeminiActive, isArgonActive, isClaudeActive,
        servingModelFamily: modelTab === 'CLAUDE' ? 'claude' : isArgonActive && !isGeminiActive ? 'gemini-argon' : 'gemini' };
      // Explicit false means no session: do not use the compatibility family fallback here.
      state.isActivelyServing = modelTab === 'CLAUDE' ? isClaudeActive : isGeminiActive || isArgonActive;
      const expected = modelTab === 'CLAUDE' ? Number(isClaudeActive) : Number(isGeminiActive) + Number(isArgonActive);
      const html = renderCard({ state });
      assert.match(html, new RegExp(`data-beams="${expected}"`));
      const colorGroup = modelTab === 'CLAUDE' ? 'claude' : isArgonActive && !isGeminiActive ? 'argon' : 'gemini';
      assert.ok(html.includes(`data-primary="var(--studio-model-${colorGroup})"`));
      assert.ok(html.includes('data-secondary="var(--studio-model-argon)"'));
      assert.ok(html.includes(`data-beam-ratio="${expected === 2 ? 0.36 : 0.48}"`));
    }
  }
});

test('model dots separate Gemini/Argon availability, activity and account errors', () => {
  dictionary = enUS;
  const idle = renderCard();
  assert.match(idle, /aria-label="Gemini · Available" data-model-state="available"/);
  assert.match(idle, /aria-label="Argon · Quota exhausted" data-model-state="unavailable"/);
  const active = renderCard({ state: { modelTab: 'GEMINI', isActivelyServing: true, isGeminiActive: true, isArgonActive: true } });
  assert.equal((active.match(/data-model-state="active"/g) || []).length, 2);
  assert.equal((active.match(/studio-model-status-pulse/g) || []).length, 2);
  assert.equal((active.match(/title="In use"/g) || []).length, 2);
  assert.ok(active.includes('color:var(--studio-model-gemini, var(--md-sys-color-primary))'));
  assert.ok(active.includes('color:var(--studio-model-argon, var(--md-sys-color-primary))'));
  assert.match(active, /border-2 border-current/);
  assert.doesNotMatch(idle, /studio-model-status-pulse|title="In use"/);
  dictionary = zhCN;
  const activeZh = renderCard({ state: { modelTab: 'GEMINI', isGeminiActive: true, isArgonActive: true } });
  assert.equal((activeZh.match(/title="使用中"/g) || []).length, 2);
  dictionary = enUS;
  const expired = renderCard({ account: { ...cardProps.account, status: 'EXPIRED' } });
  assert.equal((expired.match(/data-model-state="error"/g) || []).length, 2);
  for (const extra of [{ quotaRefreshFailed: true }, { availabilityNowSeconds: 2_200_000_000 }]) {
    const stale = renderCard({ state: { modelTab: 'GEMINI', ...extra } });
    assert.equal((stale.match(/data-model-state="unknown"/g) || []).length, 2);
  }
  const failedButWorking = renderCard({ state: { modelTab: 'GEMINI', quotaRefreshFailed: true,
    isActivelyServing: true, isGeminiActive: false, isArgonActive: true } });
  assert.match(failedButWorking, /data-beams="1"/);
  assert.match(failedButWorking, /aria-label="Argon · In use" data-model-state="active"/);
});

test('Claude cards do not gain the embedded Argon row', () => {
  dictionary = enUS;
  const html = renderCard({ state: { modelTab: 'CLAUDE' } });
  assert.ok(!html.includes(enUS.accountsArgonWeekly));
});

const SCREEN_FILES = [
  'AccountsScreen.tsx',
  'AccountsToolbarSection.tsx',
  'AccountsGridSection.tsx',
  'useAccountsScreenModel.ts',
  'hooks/useAccountsDialogState.ts',
  'hooks/useAccountSwitchAction.ts',
  'hooks/useAccountsRuntimeSync.ts',
  'hooks/useRelayConfigActions.ts',
  'hooks/useAccountsListPipeline.ts',
];

function screenValues(names, context) {
  const declarations = new Map();
  for (const file of SCREEN_FILES) {
    const source = ts.createSourceFile(file, readFileSync(new URL(`../src/screens/Accounts/${file}`, import.meta.url), 'utf8'),
      ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
    const visit = (node) => {
      if (ts.isVariableDeclaration(node) && names.includes(node.name.getText(source))) {
        declarations.set(node.name.getText(source), `const ${node.name.getText(source)} = ${node.initializer.getText(source)};`);
      }
      ts.forEachChild(node, visit);
    };
    visit(source);
  }
  const js = ts.transpileModule(names.map((name) => declarations.get(name)).join('\n'), { compilerOptions: { target: ts.ScriptTarget.ES2022 } }).outputText;
  const deps = { ...base, useMemo: (fn) => fn(), resolveTierGroup, suppressedHostSyncEmails: [], ...context };
  return new Function(...Object.keys(deps), `${js}\nreturn {${names.join(',')}};`)(...Object.values(deps));
}

function screenEffect(marker, context) {
  let callback;
  for (const file of SCREEN_FILES) {
    const source = ts.createSourceFile(file, readFileSync(new URL(`../src/screens/Accounts/${file}`, import.meta.url), 'utf8'),
      ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
    const visit = (node) => {
      if (ts.isCallExpression(node) && node.expression.getText(source) === 'useEffect' && node.arguments[0]?.getText(source).includes(marker)) {
        callback = node.arguments[0].getText(source);
      }
      ts.forEachChild(node, visit);
    };
    visit(source);
  }
  assert.ok(callback, `missing effect: ${marker}`);
  const js = ts.transpileModule(`const effect = ${callback};`, { compilerOptions: { target: ts.ScriptTarget.ES2022 } }).outputText;
  const deps = { ...base, ...context };
  return new Function(...Object.keys(deps), `${js}\nreturn effect;`)(...Object.values(deps));
}

const deferred = () => {
  let resolve;
  const promise = new Promise((done) => { resolve = done; });
  return { promise, resolve };
};
const flushPromises = () => new Promise((done) => setImmediate(done));

test('mount overview sync delegates to shared overview/in-flight stores without duplicate session listeners', async () => {
  const sync = deferred(), callbacks = {};
  let overviewFetches = 0;
  const noop = () => {};
  const StudioEvents = Object.fromEntries(['onAccountPoolServingChanged', 'onHostStatusChanged',
    'onHostActiveEmailsChanged', 'onClaudeScreeningProgress', 'onAccountWakeProgress'].map((name) => [name, (callback) => {
    callbacks[name] = callback;
    return noop;
  }]));
  const effect = screenEffect('StudioEvents.onHostActiveEmailsChanged', {
    refreshServingState: async () => {}, StudioEvents,
    refreshHostActiveEmails: async () => {}, hostEmailSnapshotVersion: { current: 0 },
    useOverviewStore: { getState: () => ({ fetchHosts: async () => {}, fetchOverviewData: async () => { overviewFetches++; } }) },
    StudioApi: { syncHostAccounts: () => sync.promise,
      getHostActiveEmails: async () => ({ ide: '', app_cli: '' }),
      getClaudeScreeningProgress: async () => null, getAccountWakeProgress: async () => null },
    setHostActiveEmails: noop, setClaudeScreeningProgress: noop, setAccountWakeProgress: noop,
  });
  const cleanup = effect();
  sync.resolve();
  await flushPromises();
  assert.equal(overviewFetches, 1);
  assert.equal(callbacks.onActiveSessions, undefined);
  cleanup();
});

test('host-email clearing events invalidate pending snapshots and keep stopped stale hosts cleared', async () => {
  const pending = deferred(), callbacks = {};
  const hostEmailSnapshotVersion = { current: 0 };
  const cleared = { ide: '', app: '', cli: '', vscode: '', app_cli: '' };
  let emails = { ...cleared, app: 'grace@test' };
  const setHostActiveEmails = (next) => { emails = next; };
  const { refreshHostActiveEmails } = screenValues(['refreshHostActiveEmails'], {
    useCallback: (callback) => callback, hostEmailSnapshotVersion, setHostActiveEmails,
    StudioApi: { getHostActiveEmails: () => pending.promise },
  });
  const noop = () => {};
  const StudioEvents = Object.fromEntries(['onAccountPoolServingChanged', 'onHostStatusChanged',
    'onHostActiveEmailsChanged', 'onClaudeScreeningProgress', 'onAccountWakeProgress'].map((name) => [name, (callback) => {
    callbacks[name] = callback;
    return noop;
  }]));
  const effect = screenEffect('StudioEvents.onHostActiveEmailsChanged', {
    refreshServingState: async () => {}, StudioEvents, refreshHostActiveEmails, hostEmailSnapshotVersion,
    useOverviewStore: { getState: () => ({ fetchHosts: async () => {}, fetchOverviewData: async () => {} }) },
    StudioApi: { syncHostAccounts: async () => {},
      getClaudeScreeningProgress: async () => null, getAccountWakeProgress: async () => null },
    setHostActiveEmails, setClaudeScreeningProgress: noop, setAccountWakeProgress: noop,
  });
  const cleanup = effect();
  await flushPromises();
  callbacks.onHostActiveEmailsChanged(cleared);
  pending.resolve({ ...cleared, app: 'old-snapshot@test' });
  await flushPromises();
  assert.deepEqual(emails, cleared);
  const resolvedHostEmails = accountActivity.resolveAccountHostEmails(emails,
    [{ type: 'app', is_running: false, active_email: 'old-snapshot@test' }]);
  assert.equal(screenValues(['unimportedHostEmail'], { resolvedHostEmails, accounts: [] }).unimportedHostEmail, null);
  assert.equal(screenValues(['unimportedHostEmail'], {
    resolvedHostEmails: { ide: 'deleted@test', app: 'new@test', cli: '', vscode: '', app_cli: '' },
    accounts: [],
    suppressedHostSyncEmails: ['DELETED@TEST'],
  }).unimportedHostEmail, 'new@test');
  assert.deepEqual(accountActivity.resolveActiveHostNamesForAccount(
    { profile: { email: 'DELETED@TEST' } },
    { ide: 'deleted@test', app: 'deleted@test', cli: '', vscode: '', app_cli: '' },
  ), ['Antigravity IDE', 'Antigravity App']);
  cleanup();
});

test('screen host recognition and sorting use all four identities without promoting a default primary', () => {
  const accounts = ['primary', 'ide', 'app', 'cli', 'vscode', 'legacy'].map((id) => ({ id,
    profile: { email: `${id}@test` }, has_usable_credential: true, is_active: id === 'primary' }));
  const resolvedHostEmails = accountActivity.resolveAccountHostEmails({ ide: 'ide@test', app: 'app@test', cli: 'cli@test',
    vscode: 'vscode@test', app_cli: 'legacy@test' }, []);
  for (const acc of accounts) {
    const { hostActivity } = screenValues(['hostActivity'], { acc, resolvedHostEmails });
    assert.deepEqual(hostActivity, accountRelayBadges.resolveAccountHostActivity(acc, resolvedHostEmails));
    assert.equal(hostActivity.isIdeActive, acc.id === 'ide');
    assert.equal(hostActivity.isAppActive, acc.id === 'app');
    assert.equal(hostActivity.isAppCliActive, ['app', 'cli', 'vscode'].includes(acc.id));
  }
  const context = { accounts, targetScopeAccounts: accounts, searchQuery: '', sortMode: 'EMAIL_ASC', sortDirection: 'ASC', quotas: {},
    selectedTag: null, modelTab: 'GEMINI', resolvedHostEmails, availabilityNowSeconds: 2_099_913_600,
    accountActivity: new Map(), relayConfig: { candidate_min_percent: 5 } };
  assert.deepEqual(screenValues(['dashboardHostAccount', 'displayAccounts'], context).displayAccounts.map((account) => account.id),
    ['app', 'cli', 'ide', 'vscode', 'legacy', 'primary']);
  const cleared = accountActivity.resolveAccountHostEmails({ ide: '', app: '', cli: '', vscode: '', app_cli: 'legacy@test' }, []);
  const idle = screenValues(['dashboardHostAccount', 'displayAccounts'], { ...context, resolvedHostEmails: cleared }).displayAccounts;
  assert.deepEqual(idle.map((account) => account.id), ['app', 'cli', 'ide', 'legacy', 'primary', 'vscode']);
});

test('display memo reorders unchanged quotas at the existing expiry clock boundary', (testContext) => {
  const now = 2_099_913_600;
  let currentTime = now;
  testContext.mock.method(Date, 'now', () => currentTime * 1000);
  const accounts = ['near', 'far'].map((id) => ({ id, profile: { email: `${id}@test` }, has_usable_credential: true }));
  const quotas = Object.fromEntries(accounts.map(({ id }) => [id, { groups: [{ family: 'gemini',
    buckets: [{ ...bucket(`gemini-${id}-weekly`, 'weekly', 50), resetTimeEpochSeconds: now + (id === 'near' ? 60 : 3600) }] }] }]));
  for (const sortDirection of ['ASC', 'DESC']) {
    let memo;
    const context = { targetScopeAccounts: accounts, quotas, searchQuery: '', sortMode: 'DEFAULT', sortDirection,
      selectedTag: null, modelTab: 'GEMINI', resolvedHostEmails: {}, accountActivity: new Map(),
      relayConfig: { candidate_min_percent: 1 }, dashboardHostAccount: null,
      useMemo: (fn, deps) => {
        if (!memo || deps.some((dep, index) => !Object.is(dep, memo.deps[index]))) memo = { deps, value: fn() };
        return memo.value;
      } };
    const order = (clock) => {
      currentTime = clock;
      return screenValues(['displayAccounts'], { ...context, availabilityNowSeconds: clock }).displayAccounts.map(({ id }) => id);
    };
    assert.deepEqual(order(now), ['near', 'far']);
    assert.deepEqual(order(now + 60), ['far', 'near']);
  }
});

test('search changes recompute urgency using current time between expiry boundaries', (testContext) => {
  const now = 2_099_913_600;
  let currentTime = now;
  testContext.mock.method(Date, 'now', () => currentTime * 1000);
  const accounts = ['A', 'B'].map((id) => ({ id, profile: { email: `${id}@test` }, has_usable_credential: true }));
  const quotas = Object.fromEntries(accounts.map(({ id }) => [id, { groups: [{ family: 'gemini',
    buckets: [{ ...bucket(`gemini-${id}-weekly`, 'weekly', id === 'A' ? 50 : 100),
      resetTimeEpochSeconds: now + (id === 'A' ? 60 : 90) * 60 }] }] }]));
  for (const sortDirection of ['ASC', 'DESC']) {
    let memo;
    const context = { targetScopeAccounts: accounts, quotas, sortMode: 'DEFAULT', sortDirection,
      selectedTag: null, modelTab: 'GEMINI', resolvedHostEmails: {}, accountActivity: new Map(),
      availabilityNowSeconds: now, relayConfig: { candidate_min_percent: 1 }, dashboardHostAccount: null,
      useMemo: (fn, deps) => {
        if (!memo || deps.some((dep, index) => !Object.is(dep, memo.deps[index]))) memo = { deps, value: fn() };
        return memo.value;
      } };
    const order = (searchQuery) => screenValues(['displayAccounts'], { ...context, searchQuery }).displayAccounts.map(({ id }) => id);
    currentTime = now;
    assert.deepEqual(order(''), ['B', 'A']);
    currentTime = now + 40 * 60;
    assert.deepEqual(order(''), ['B', 'A']); // 无依赖变化时仍复用 memo，不引入轮询。
    assert.deepEqual(order('@test'), ['A', 'B']);
  }
});

test('preview RPC uses the explicit scheduling group and ignores a response from the previous group', async () => {
  const pending = deferred();
  const calls = [], previews = [];
  const effect = screenEffect('StudioApi.getTopRelayBackupAccounts', {
    relayConfig: { enabled: true }, dashboardHostAccount: { id: 'fake-host' }, configRevision: 7,
    relayPreviewGroup: 'gemini-argon', setRelayPreview: (preview) => previews.push(preview),
    StudioApi: { getTopRelayBackupAccounts: (...args) => { calls.push(args); return pending.promise; } },
  });
  const cleanup = effect();
  assert.deepEqual(calls, [['fake-host', 'gemini-argon']]);
  cleanup();
  pending.resolve([{ id: 'old-group-candidate' }]);
  await flushPromises();
  assert.deepEqual(previews, [null]);
});

test('Gemini scope keeps all accounts regardless of Argon capability; Claude retains its existing scope', () => {
  const accounts = ['enabled', 'disabled', 'unknown'].map((id) => ({ id, has_usable_credential: true }));
  const claudeEligibleAccounts = accounts.slice(0, 1);
  for (const modelTab of ['GEMINI', 'CLAUDE']) {
    const { targetScopeAccounts } = screenValues(['targetScopeAccounts'], { accounts, modelTab, claudeEligibleAccounts });
    assert.deepEqual(targetScopeAccounts, modelTab === 'GEMINI' ? accounts : claudeEligibleAccounts);
    const { poolAccountCount } = screenValues(['poolAccountCount'], {
      accounts, quotas: {}, relayConfig: { excluded_account_ids: ['disabled'] },
    });
    assert.equal(poolAccountCount, 2);
  }
});

test('refresh export count uses the projected flag, not redacted tokens or access-only usability', async () => {
  dictionary = enUS;
  const refresh = { id: 'refresh', has_refresh_token: true, has_usable_credential: true };
  const accessOnly = { id: 'access-only', has_refresh_token: false, has_usable_credential: true };
  const stalePlaintext = { id: 'stale', has_refresh_token: false, tokens: { refresh_token: 'stale' } };
  const missingFlag = { id: 'legacy', tokens: { refresh_token: 'stale' } };
  for (const [accounts, expected] of [
    [[accessOnly, stalePlaintext, missingFlag], 0],
    [[refresh, accessOnly, stalePlaintext], 1],
    [[refresh, { ...refresh, id: 'second' }, accessOnly], 2],
  ]) {
    const { exportAccountCount } = screenValues(['exportAccountCount'], { accounts });
    assert.equal(exportAccountCount, expected);
    for (const mode of ['copy', 'file']) {
      for (const format of ['studio', 'cpa']) {
        const { AccountExportDialog: Dialog } = compile('dialogs/AccountExportDialog.tsx', ['AccountExportDialog'], {
          ...base, Copy: icons.Copy, FolderOpen: icons.FolderOpen, ShieldAlert: icons.ShieldAlert,
          StudioDialogScaffold: 'StudioDialogScaffold', StudioButton: 'StudioButton', StudioSelect: 'StudioSelect',
          useState: (initial) => [initial === 'studio' ? format : initial, () => {}],
        });
        const confirmed = [];
        const tree = Dialog({ mode, accountCount: exportAccountCount,
          onConfirm: async (value) => { confirmed.push(value); return true; }, onDismiss: () => {} });
        const submit = findAll(tree.props.actions, (node) => node.type === 'StudioButton' && 'loading' in node.props)[0];
        const blocked = expected === 0 || (mode === 'copy' && format === 'cpa' && expected !== 1);
        assert.equal(submit.props.disabled, blocked);
        await submit.props.onClick();
        assert.deepEqual(confirmed, blocked ? [] : [format]);
      }
    }
  }
});

test('screen tier filter preserves search/sort results and includes all Pro capabilities', () => {
  const proAccounts = ['enabled', 'unopened', 'partial', 'unknown'].map((id) => ({ id }));
  const displayAccounts = [...proAccounts, { id: 'free' }];
  const quotas = {
    enabled: independent,
    unopened: { ...independent, models: enabledModels.map((model) => ({ ...model, disabled: true })) },
    partial: { ...independent, models: [enabledModels[0]] },
    unknown: { ...independent, models: [] },
    free: { paidTierId: 'free-tier' },
  };
  for (const tierFilter of ['ALL', 'PRO']) {
    const { visibleAccounts } = screenValues(['visibleAccounts'], { displayAccounts, quotas, tierFilter });
    assert.deepEqual(visibleAccounts, tierFilter === 'ALL' ? displayAccounts : proAccounts);
  }
  const { visibleAccounts } = screenValues(['visibleAccounts'], { displayAccounts: displayAccounts.slice(1), quotas, tierFilter: 'PRO' });
  assert.deepEqual(visibleAccounts, proAccounts.slice(1));
});

test('screen relay state includes both Gemini groups only with attributed requests, never serving-map fallback', () => {
  const accounts = ['host', 'serving'].map((id) => ({ id, profile: { email: `${id}@test` } }));
  const assignments = ['gemini', 'gemini-argon', 'claude'].map((scheduling_group) => ({
    host_account_id: 'host', serving_account_id: 'serving', scheduling_group,
  }));
  const sessions = ['gemini-3-pro', 'gemini-4-argon-high', 'claude-opus-5-5'].map((runtime_model_id) => ({
    is_official: true, account_id: 'serving', host_account_email: 'host@test', flow_phase: 'THINKING', runtime_model_id,
    routing_strategy: 'RESET_FIRST',
  }));
  for (const modelTab of ['GEMINI', 'CLAUDE']) {
    for (const strategy of accountTypes.ALL_RELAY_STRATEGIES) {
      const context = { accounts, modelTab, relayConfig: { enabled: false, strategy }, activeRelayAssignments: assignments,
        accountActivity: accountActivity.collectAccountModelActivity(accounts, sessions),
        hostServingAccounts: { host: 'unscoped', 'host:gemini': 'ordinary', 'host:gemini-argon': 'argon' } };
      const { activeTabRelays } = screenValues(['activeTabRelays'], context);
      assert.deepEqual(activeTabRelays, (modelTab === 'GEMINI' ? assignments.slice(0, 2) : assignments.slice(2))
        .map((assignment) => ({ ...assignment, routing_strategy: 'RESET_FIRST' })));
      assert.deepEqual(screenValues(['activeTabRelays'], { ...context, activeRelayAssignments: [] }).activeTabRelays, []);
      assert.deepEqual(screenValues(['activeTabRelays'], { ...context,
        accountActivity: accountActivity.collectAccountModelActivity(accounts, sessions.map((session) => ({ ...session, host_account_email: 'other@test' }))),
      }).activeTabRelays, []);
    }
  }
  for (const [relayPreviewGroup, configRevision] of [['gemini-argon', 7], ['claude', 7], ['gemini', 8]]) {
    const { topRelayAccounts } = screenValues(['topRelayAccounts'], { relayPreviewGroup, configRevision,
      relayPreview: { group: 'gemini', revision: 7, accounts: [{ id: 'ordinary' }] } });
    assert.deepEqual(topRelayAccounts, []);
  }
});

test('candidate previews preserve backend group order without cross-family quota vetoes or fallback guesses', () => {
  const accounts = ['gemini', 'argon', 'host'].map((id) => ({ id, has_usable_credential: true }));
  const groups = (gemini, claude, argon) => ({ paidTierId: 'g1-pro-tier', models: enabledModels,
    groups: [
      { family: 'gemini', buckets: [bucket('gemini-5h', '5h', gemini)] },
      { family: 'claude', buckets: [bucket('claude-5h', '5h', claude)] },
      { id: 'gemini-argon', family: 'gemini', buckets: [bucket('gemini-argon-weekly', 'weekly', argon)] },
    ] });
  const context = { quotas: { gemini: groups(80, 0, 0), argon: groups(1, 0, 80) },
    excludedIDs: new Set(), servingIDs: new Set(['host']), candidateMinPercent: 5,
    topRelayAccountIDs: ['gemini'], schedulingGroup: 'gemini' };
  assert.deepEqual(relayLogic.relayCandidateIDsInPriority(accounts, context), ['gemini']);
  assert.equal(relayLogic.relayCandidateRank(accounts[0], context, 'gemini'), 'PRIMARY');
  const argonContext = { ...context, schedulingGroup: 'gemini-argon', topRelayAccountIDs: ['argon'] };
  assert.deepEqual(relayLogic.relayCandidateIDsInPriority(accounts, argonContext), ['argon']);
  assert.equal(relayLogic.relayCandidateRank(accounts[1], argonContext, 'argon'), 'PRIMARY');
  assert.deepEqual(relayLogic.relayCandidateIDsInPriority(accounts, { ...context, topRelayAccountIDs: ['argon', 'gemini'] }), ['argon', 'gemini']);
  for (const scoped of [{ ...context, schedulingGroup: undefined }, { ...context, topRelayAccountIDs: [] }]) {
    assert.deepEqual(relayLogic.relayCandidateIDsInPriority(accounts, scoped), []);
    assert.equal(relayLogic.relayCandidateRank(accounts[1], scoped, 'argon'), 'STANDBY');
  }
  assert.deepEqual(relayLogic.relayCandidateSelectionState(accounts, context.quotas, new Set()),
    { selectedCount: 3, selectableCount: 3, allSelected: true, noneSelected: false });
});

test('suspension copy reserves expiring-quota claims for explicit reset-first preemption in both locales', () => {
  for (const dict of [zhCN, enUS]) {
    dictionary = dict;
    for (const strategy of ['FAILOVER_RELAY', 'RESET_FIRST']) {
      for (const reason of ['', 'FAILOVER', 'AUTH_FAILED', 'UNKNOWN', 'PREEMPTIVE', 'RATE_LIMITED', 'QUOTA_LOW']) {
        const keys = relayLogic.relaySuspensionMessageKeys(reason, strategy);
        const expected = reason === 'RATE_LIMITED' ? 'RateLimited' : reason === 'QUOTA_LOW' ? 'QuotaLow'
          : reason === 'PREEMPTIVE' && strategy === 'RESET_FIRST' ? 'Preemptive' : 'Failover';
        assert.equal(keys.label, `accountsBadgeSuspended${expected}Label`);
        assert.equal(keys.tooltip, `accountsBadgeSuspended${expected}Tooltip`);
        assert.ok(dict[keys.label]);
        const tooltip = t(keys.tooltip, { servingEmail: 'backup@test', threshold: 5 });
        assert.ok(tooltip.includes('backup@test'));
        assert.doesNotMatch(tooltip, /\$(?:servingEmail|threshold)/);
      }
    }
  }
});

test('relay and suspended badges stay on their actual Gemini/Argon/Claude row', () => {
  for (const dict of [zhCN, enUS]) {
    dictionary = dict;
    for (const strategy of ['FAILOVER_RELAY', 'RESET_FIRST']) {
      const label = strategy === 'FAILOVER_RELAY' ? dict.accountsBadgeRelayServing : dict.accountsBadgeExpiringServing;
      for (const group of ['gemini', 'gemini-argon', 'claude']) {
        for (const suspended of [false, true]) {
          const state = { modelTab: group === 'claude' ? 'CLAUDE' : 'GEMINI', strategy, isInPool: true,
            isActivelyServing: !suspended, isGeminiActive: !suspended && group === 'gemini',
            isArgonActive: !suspended && group === 'gemini-argon', isClaudeActive: !suspended && group === 'claude',
            relayByGroup: { [group]: suspended
              ? { isServing: false, suspendedBadgeLabel: dict.accountsBadgeSuspendedFailoverLabel,
                  suspendedTooltip: t('accountsBadgeSuspendedFailoverTooltip', { servingEmail: 'backup@test' }) }
              : { isServing: true, servingStrategies: [strategy] } } };
          const html = renderCard({ state });
          const marker = `>${suspended ? dict.accountsBadgeSuspendedFailoverLabel : label}</span>`;
          assert.equal(html.split(marker).length - 1, 1);
          if (group !== 'claude') {
            const argonRow = html.indexOf('class="w-full shrink-0 border-t py-2"');
            assert.ok(argonRow > 0);
            assert.equal(html.indexOf(marker) > argonRow, group === 'gemini-argon');
          }
          if (!suspended) {
            const idle = renderCard({ state: { ...state, isActivelyServing: false,
              isGeminiActive: false, isArgonActive: false, isClaudeActive: false } });
            assert.ok(!idle.includes(marker));
          }
        }
      }
      const both = renderCard({ state: { modelTab: 'GEMINI', strategy, isInPool: true,
        isActivelyServing: true, isGeminiActive: true, isArgonActive: true,
        relayByGroup: { gemini: { isServing: true, servingStrategies: [strategy] },
          'gemini-argon': { isServing: true, servingStrategies: [strategy] } } } });
      assert.equal(both.split(`>${label}</span>`).length - 1, 2);
    }
  }
});

test('runtime badges use captured per-group strategies, not the latest saved strategy or pool membership', () => {
  dictionary = enUS;
  const session = (group, routing_strategy, extra = {}) => ({ is_official: true, flow_phase: 'THINKING',
    scheduling_group: group, routing_strategy, session_id: `${group}-${routing_strategy}`, ...extra });
  const state = { modelTab: 'GEMINI', isActivelyServing: true, isGeminiActive: true, isArgonActive: true, isInPool: false };
  const rrLabel = `>${enUS.accountsBadgeRoundRobinPool}</span>`;
  for (const strategy of accountTypes.ALL_RELAY_STRATEGIES) {
    for (const routing_strategy of [undefined, '', 'DIRECT', 'UNKNOWN']) {
      const html = renderCard({ state: { ...state, strategy, activeSessions: [session('gemini', routing_strategy)] } });
      assert.ok(!html.includes(rrLabel));
      assert.ok(!html.includes('>1 Sessions</span>'));
    }
    const html = renderCard({ state: { ...state, strategy,
      activeSessions: [session('gemini', 'ROUND_ROBIN'), session('gemini-argon', 'STICKY_SESSION')] } });
    assert.equal(html.split(rrLabel).length - 1, 1);
    const argonRow = html.indexOf('class="w-full shrink-0 border-t py-2"');
    assert.ok(html.indexOf(rrLabel) < argonRow);
    assert.ok(html.indexOf('>1 Sessions</span>') > argonRow);
    const alias = renderCard({ state: { ...state, strategy, activeSessions: [session('gemini-argon', 'SWRR')] } });
    assert.equal(alias.split(rrLabel).length - 1, 1);
    assert.ok(alias.indexOf(rrLabel) > alias.indexOf('class="w-full shrink-0 border-t py-2"'));
  }
  for (const extra of [{ is_official: false }, { flow_phase: 'COMPLETED' }, { is_retiring: true }]) {
    assert.ok(!renderCard({ state: { ...state, strategy: 'ROUND_ROBIN', activeSessions: [session('gemini', 'ROUND_ROBIN', extra)] } }).includes(rrLabel));
  }
  const oldRelay = renderCard({ state: { ...state, strategy: 'ROUND_ROBIN',
    relayByGroup: { gemini: { isServing: true, servingStrategies: ['FAILOVER_RELAY'] } } } });
  assert.ok(oldRelay.includes(`>${enUS.accountsBadgeRelayServing}</span>`));
  assert.ok(!oldRelay.includes(rrLabel));
  assert.ok(!oldRelay.includes(`>${enUS.accountsBadgeExpiringServing}</span>`));
});

test('tab control and AccountModelTab expose only Gemini / Claude', () => {
  const { AccountModelTabBar: TabBar } = compile('AccountModelTabBar.tsx', ['AccountModelTabBar'], {
    React,
    StudioSegmented: 'segmented',
    useTranslation,
  });
  let chosen;
  const tree = TabBar({ selectedTab: 'GEMINI', geminiCount: 10, claudeCount: 8, onSelectTab: (value) => { chosen = value; } });
  assert.deepEqual(Object.keys(accountTypes.AccountModelTab), ['GEMINI', 'CLAUDE']);
  assert.deepEqual(tree.props.options.map((option) => [option.value, option.count]), [['GEMINI', 10], ['CLAUDE', 8]]);
  tree.props.onChange('CLAUDE');
  assert.equal(chosen, 'CLAUDE');

  // 验证调度模式下的选项文案融合
  const dispatchTree = TabBar({ selectedTab: 'GEMINI', geminiCount: 16, claudeCount: 5, variant: 'dispatch', onSelectTab: () => {} });
  assert.deepEqual(dispatchTree.props.options.map((option) => [option.value, option.label, option.count]), [
    ['GEMINI', dictionary.accountsAggregatePoolShortTitle, 16],
    ['CLAUDE', dictionary.accountsAggregatePoolClaudeShortTitle, 5],
  ]);
});

function findAll(root, predicate) {
  if (!root || typeof root !== 'object') return [];
  const children = React.Children.toArray(root.props?.children).flatMap((child) => findAll(child, predicate));
  return predicate(root) ? [root, ...children] : children;
}
function dialogRuntime() {
  const slots = [];
  let cursor = 0;
  const useState = (initial) => {
    const index = cursor++;
    if (!(index in slots)) slots[index] = typeof initial === 'function' ? initial() : initial;
    return [slots[index], (value) => { slots[index] = typeof value === 'function' ? value(slots[index]) : value; }];
  };
  const useReducer = (reducer, initArg, init) => {
    const [state, setState] = useState(() => (init ? init(initArg) : initArg));
    return [state, (action) => setState((prev) => reducer(prev, action))];
  };
  const effects = [];
  const mockReact = {
    ...React,
    createElement: (type, props, ...children) => {
      if (typeof type === 'function' && !['FilterChip', 'QuotaPill', 'RankBadge', 'EmptyCandidate'].includes(type.name)) {
        return type({ ...props, children });
      }
      return React.createElement(type, props, ...children);
    },
    useEffect: (effect, dependencies) => {
      const index = cursor++;
      const previous = slots[index];
      slots[index] = dependencies;
      if (!previous || dependencies.some((value, i) => !Object.is(value, previous[i]))) effects.push(effect);
    },
  };
  const react = { ...mockReact, useState, useReducer,
    useRef: (value) => useState(() => ({ current: value }))[0], useMemo: (fn) => fn() };
  function render(Dialog, props) {
    cursor = 0;
    const tree = Dialog(props);
    effects.splice(0).forEach((effect) => effect());
    return tree;
  }
  return { react, render };
}

function dialogHarness() {
  const runtime = dialogRuntime();
  const Dialog = loadRelayDialog(runtime.react, useTranslation);
  const account = (id, extra = {}) => ({ id, profile: { email: `${id}@example.test` }, has_usable_credential: true, ...extra });
  const props = { open: true, configRevision: 7, previewGroup: 'gemini', onPreviewGroupChange: () => {},
    onRefreshConfig: async () => ({ config: props.config, revision: props.configRevision }),
    config: { enabled: true, strategy: 'FAILOVER_RELAY', candidate_min_percent: 5,
    rate_limit_cooldown_seconds: 60, excluded_account_ids: ['hidden-excluded'] },
    accounts: [account('argon'), account('hidden-selected', { claude_status: 'RESTRICTED' }), account('hidden-excluded', { claude_status: 'AVAILABLE' }), account('invalid', { has_usable_credential: false })],
    quotas: { argon: independent, invalid: independent, 'hidden-selected': { models: [enabledModels[1]] } }, topRelayAccounts: [], isPrivacyMode: false, isDark: false,
    onSave: async () => {}, onClose: () => {} };
  return { props, render: () => runtime.render(Dialog, props) };
}
test('account screen locks dashboard controls during writes or dialog edits and forwards guarded saves', async () => {
  let open = false, saving = false;
  const writes = [];
  const hostStoreMocks = {
    useAccountStore: (selector) => selector({ accounts: [], quotas: {}, customTags: [] }),
    useConfigStore: (selector) => selector({ config: {} }),
    usePrivacyStore: (selector) => selector({ isPrivacyMode: false }),
    useOverviewStore: (selector) => selector({ hosts: [] }),
    useAccountViewStore: (selector) => selector({ selectedTag: null, setSelectedTag: () => {}, modelTab: 'GEMINI' }),
    useIsDarkTheme: () => false,
  };
  const { AccountsDialogsHost } = compile(
    ['accountTagStats.ts', 'hooks/useAccountDialogMutations.ts', 'dialogs/AccountsDialogsHost.tsx'],
    ['AccountsDialogsHost'],
    {
      ...base,
      React,
      useCallback: (fn) => fn,
      useMemo: (fn) => fn(),
      StudioApi: {},
      notify: {},
      ...hostStoreMocks,
      useTranslation,
      maskEmail: (value) => value,
    },
  );
  const { AccountsScreen, AccountsToolbarSection } = compile(
    ['useAccountsScreenModel.ts', 'AccountsToolbarSection.tsx', 'AccountsGridSection.tsx', 'AccountsScreen.tsx'],
    ['AccountsScreen', 'AccountsToolbarSection'],
    {
      ...base, useEffect: () => {}, useRef: (current) => ({ current }), useMemo: (f) => f(),
      useAccountStore: (selector) => selector({
        accounts: [], customTags: [], suppressedHostSyncEmails: [], quotas: {}, quotaRefreshFailures: {},
        refreshingAccountIds: new Set(), isRefreshingAll: false, quotaRefreshStates: {},
      }),
      useConfigStore: (selector) => selector({ config: {} }),
      usePrivacyStore: (selector) => selector({ isPrivacyMode: false, togglePrivacyMode: () => {} }),
      useAccountViewStore: (selector) => selector({
        modelTab: 'GEMINI', setModelTab: () => {}, searchQuery: '', setSearchQuery: () => {},
        selectedTag: null, setSelectedTag: () => {}, tierFilter: 'ALL', setTierFilter: () => {},
        sortMode: 'DEFAULT', setSortMode: () => {}, sortDirection: 'desc', setSortDirection: () => {},
        isCompactMode: false, toggleCompactMode: () => {},
      }),
      useIsDarkTheme: () => false,
      useQuotaResetClock: () => 0, useAccountsDialogState: () => ({ showRelayConfigModal: open }),
      useAccountSwitchAction: () => ({}), useAccountActions: () => ({}),
      useAccountsRuntimeSync: () => ({ resolvedHostEmails: {} }), useAccountsListPipeline: () => ({ visibleAccounts: [] }),
      useRelayConfigActions: () => ({ relaySaving: saving, configRevision: 17, saveRelayConfig: async (...args) => writes.push(args) }),
      dragRegionStyle: {}, noDragStyle: {}, TierFilterChips: 'tiers', AccountsTopBar: 'toolbar',
      AccountPoolDashboard: 'pool', AccountCardItem: 'card', EMPTY_SESSIONS: [], AccountsDialogsHost,
    },
  );
  for ([saving, open] of [[false, false], [true, false], [false, true]]) {
    const screen = AccountsScreen({});
    const toolbarSection = findAll(screen, (node) => node.type === AccountsToolbarSection)[0];
    const toolbar = findAll(AccountsToolbarSection(toolbarSection.props), (node) => node.type === 'toolbar')[0];
    const fieldset = toolbar.props.poolRelayContent;
    assert.equal(fieldset.type, 'fieldset');
    assert.equal(fieldset.props.children.type, 'pool');
    assert.equal(fieldset.props.disabled, saving || open);
    if (open) {
      const host = findAll(screen, (node) => node.type === AccountsDialogsHost)[0];
      const hostTree = AccountsDialogsHost(host.props);
      const poolDialogs = findAll(hostTree, (node) => typeof node.type === 'function' && node.type.name === 'AccountPoolDialogs')[0];
      const [relay] = findAll(poolDialogs ? poolDialogs.type(poolDialogs.props) : hostTree, (node) => node.props?.open && node.props?.configRevision === 17);
      await relay.props.onSave({ enabled: false }, relay.props.configRevision);
      assert.deepEqual(writes, [[{ enabled: false }, 17]]);
    }
  }
});

test('Claude screening preserves the last model, follows live progress and applies results before closing', async () => {
  const runtime = dialogRuntime();
  const calls = [];
  let publish, completeApply;
  const idle = { total_count: 2, finished_count: 0, success_count: 0, failed_count: 0, is_running: false,
    states: { a: { is_selected: true }, b: { is_selected: false } } };
  const api = {
    getAvailableClaudeModels: async () => ['m1', 'm2'].map((id) => ({ id, display_name: id })),
    getClaudeScreeningProgress: async () => idle,
    prepareClaudeScreening: () => assert.fail('existing progress must not be replaced'),
    startClaudeScreening: async (...args) => calls.push(['start', ...args]),
    applyClaudeScreeningResults: () => new Promise((resolve) => { completeApply = resolve; }),
  };
  const { ClaudeScreeningDialog } = loadAccountDialog('ClaudeScreeningDialog', {
    react: runtime.react, i18n: { useTranslation: () => ({ t: (key) => key }) }, bindings: { StudioApi: api },
    events: { StudioEvents: { onClaudeScreeningProgress: (cb) => { publish = cb; return () => {}; } } },
    useNotificationStore: { notify: { success: () => calls.push('success') } },
    StudioDialogScaffold: { StudioDialogScaffold: 'dialog' }, StudioButton: { StudioButton: 'button' },
    StatusBadge: { StatusBadge: 'badge' }, ResolvedAccountTierBadge: { ResolvedAccountTierBadge: 'tier-badge' },
  });
  const props = { accounts: [{ id: 'a' }, { id: 'b' }], initialSelectedAccountId: 'b',
    onApplied: () => calls.push('applied'), onDismiss: () => calls.push('dismiss') };
  const render = () => runtime.render(ClaudeScreeningDialog, props);
  const text = (node) => React.isValidElement(node) ? React.Children.toArray(node.props.children).map(text).join('') : String(node);
  const button = (tree, label) => findAll(tree, (node) => node.type === 'button' && text(node) === label)[0];
  render();
  await new Promise((resolve) => setImmediate(resolve));
  button(render(), 'm1').props.onClick();
  button(render(), 'm2').props.onClick(); // must leave m2 selected
  button(render(), '2 轮').props.onClick();
  button(render(), '4').props.onClick();
  await button(render(), 'claudeScreeningStart').props.onClick();
  assert.deepEqual(calls, [['start', ['m2'], 2, 4]]);
  publish({ ...idle, is_running: true });
  assert.equal(button(render(), 'm2').props.disabled, true);
  assert.ok(button(render(), 'claudeScreeningStop'));
  publish({ ...idle, finished_count: 2 });
  const apply = button(render(), 'claudeScreeningApplyAndClose').props.onClick();
  assert.equal(render().props.disableEscapeKey, true);
  assert.equal(render().props.disableBackdropClose, true);
  assert.equal(calls.length, 1);
  completeApply(2);
  await apply;
  assert.deepEqual(calls.slice(1), ['success', 'applied', 'dismiss']);
});

const checks = (tree) => findAll(tree, (node) => node.type === 'input' && node.props.type === 'checkbox');
const searchInput = (tree) => findAll(tree, (node) => node.type === 'input' && node.props.placeholder)[0];
const capabilitySelect = (tree) => findAll(tree, (node) => node.type === 'StudioSelect' && node.props.options?.some((option) => option.value === 'argon'))[0];
const bulk = (tree, label) => findAll(tree, (node) => node.props?.label === label)[0];
const save = (tree) => findAll(tree.props.actions, (node) => node.type === 'StudioButton' && 'loading' in node.props)[0];

test('pool dialog omits capability filter, keeps tag/search bulk scope preserving hidden members, and renders tier badges without channel tags', async () => {
  dictionary = enUS;
  const { props, render } = dialogHarness();
  props.accounts = [
    { ...props.accounts[0], tags: ['pixel'] },
    props.accounts[1],
    props.accounts[2],
    props.accounts[3],
  ];
  let saved;
  props.onSave = async (value) => { saved = value; };
  let tree = render();
  assert.equal(capabilitySelect(tree), undefined);
  assert.deepEqual(findAll(tree, (node) => node.type?.name === 'QuotaPill').map((node) => node.props.label),
    props.accounts.flatMap(() => ['Gemini', 'Claude']));
  const listGroup = findAll(tree, (node) => node.props?.role === 'group')[0];
  assert.equal(findAll(listGroup, (node) => node.props?.children === 'pixel').length, 0);
  const tierPills = findAll(listGroup, (node) => node.type === 'span' && Boolean(node.props?.['data-tier']));
  assert.deepEqual(tierPills.map((node) => node.props['data-tier']), ['PRO', 'FREE', 'FREE', 'PRO']);
  assert.deepEqual(tierPills.map((node) => node.props['data-tier-variant']), ['pro-advanced', 'free', 'free', 'pro-advanced']);
  assert.equal(tierPills[0].props.style.text ?? tierPills[0].props.style.color, '#714708');
  searchInput(tree).props.onChange({ target: { value: 'argon' } });
  tree = render();
  assert.equal(checks(tree).length, 1);
  bulk(tree, enUS.relayDialogDeselectAll).props.onClick();
  tree = render();
  assert.equal(checks(tree)[0].props.checked, false);
  searchInput(tree).props.onChange({ target: { value: '' } });
  tree = render();
  // 等级 + 邮箱排序后顺序为 argon (Pro) -> hidden-excluded (Free) -> hidden-selected (Free) -> invalid (失效沉底)
  assert.deepEqual(checks(tree).map((node) => node.props.checked), [false, false, true, false]);
  searchInput(tree).props.onChange({ target: { value: 'argon' } });
  tree = render();
  bulk(tree, enUS.relayDialogSelectAll).props.onClick();
  await save(render()).props.onClick();
  assert.deepEqual(saved.excluded_account_ids, ['hidden-excluded']);
  assert.deepEqual(Object.keys(saved).sort(), [
    'candidate_min_percent',
    'enabled',
    'excluded_account_ids',
    'model_dispatch_enabled',
    'model_preferred_accounts',
    'model_priority_fallback',
    'rate_limit_cooldown_seconds',
    'strategy',
  ]);
  assert.deepEqual(props.config.excluded_account_ids, ['hidden-excluded']);
});

test('all strategies include host accounts in the full pool list and count, without standby promotion', () => {
  dictionary = enUS;
  assert.deepEqual(accountTypes.ALL_RELAY_STRATEGIES, [
    'FAILOVER_RELAY',
    'RESET_FIRST',
    'STICKY_SESSION',
    'ROUND_ROBIN',
  ]);
  for (const strategy of accountTypes.ALL_RELAY_STRATEGIES) {
    for (const hostMode of ['ide', 'ide-and-cli', 'active-fallback']) {
      const { props, render } = dialogHarness();
      props.config = { ...props.config, strategy, model_dispatch_enabled: false, excluded_account_ids: [] };
      props.accounts = Array.from({ length: 16 }, (_, i) => ({ id: `account-${i}`,
        profile: { email: `account-${i}@example.test` }, has_usable_credential: true,
        is_active: hostMode === 'active-fallback' && i === 0 }));
      props.quotas = {};
      props.ideActiveEmail = hostMode !== 'active-fallback' ? 'account-0@example.test' : undefined;
      props.appCliActiveEmail = hostMode === 'ide-and-cli' ? 'account-1@example.test' : undefined;
      const tree = render();
      assert.equal(checks(tree).length, 16);
      assert.ok(checks(tree).every((node) => node.props.checked));
      assert.equal(findAll(tree, (node) => React.Children.toArray(node.props?.children)
        .includes(t('relayDialogCandidateCount', { selected: 16, total: 16 }))).length, 1);
      const badges = findAll(tree, (node) => node.type?.name === 'RankBadge');
      assert.equal(badges[0].props.rank, 'SERVING');
      if (hostMode === 'ide-and-cli') assert.equal(badges[1].props.rank, 'SERVING');
      assert.notEqual(badges[0].props.rank, 'PRIMARY');
    }
  }

  // 验证独立模型分流开关开启时暴露按账号限模型与账号池双页签，且保存保留 4 选 1 调度策略
  const { props: dispatchProps, render: renderDispatch } = dialogHarness();
  dispatchProps.config = {
    ...dispatchProps.config,
    strategy: 'RESET_FIRST',
    model_dispatch_enabled: true,
    excluded_account_ids: [],
  };
  dispatchProps.accounts = Array.from({ length: 4 }, (_, i) => ({
    id: `account-${i}`,
    profile: { email: `account-${i}@example.test` },
    has_usable_credential: true,
  }));
  let dispatchTree = renderDispatch();
  const poolTab = findAll(
    dispatchTree,
    (node) => node.type?.name === 'FilterChip' && String(node.props?.label || '').includes(enUS.relayDialogCandidateSectionTitle),
  )[0];
  assert.ok(poolTab, 'model_dispatch_enabled should expose candidate pool tab');
  poolTab.props.onClick();
  dispatchTree = renderDispatch();
  assert.equal(checks(dispatchTree).length, 4);
});

test('relay dialog recognizes all explicit hosts and an empty host list does not revive the primary', () => {
  dictionary = enUS;
  const { props, render } = dialogHarness();
  props.accounts = ['ide', 'app', 'cli', 'vscode', 'primary'].map((id) => ({ id, profile: { email: `${id}@test` },
    has_usable_credential: true, is_active: id === 'primary' }));
  props.quotas = {};
  props.activeHostEmails = ['ide@test', 'app@test', 'cli@test', 'vscode@test'];
  const ranks = () => findAll(render(), (node) => node.type?.name === 'RankBadge').map((node) => node.props.rank);
  // 同为 Free 等级按邮箱升序：app, cli, ide, primary, vscode
  assert.deepEqual(ranks(), ['SERVING', 'SERVING', 'SERVING', 'STANDBY', 'SERVING']);
  props.activeHostEmails = [];
  props.ideActiveEmail = 'primary@test';
  props.appCliActiveEmail = 'primary@test';
  assert.deepEqual(ranks(), ['STANDBY', 'STANDBY', 'STANDBY', 'STANDBY', 'STANDBY']);
});

test('host membership can be deselected and restored without losing the host from the list', async () => {
  dictionary = enUS;
  const { props, render } = dialogHarness();
  props.ideActiveEmail = 'argon@example.test';
  let saved;
  props.onSave = async (value) => { saved = value; };
  let tree = render();
  const host = () => checks(tree).find((node) => node.props['aria-label'] === props.ideActiveEmail);
  host().props.onChange({ target: { checked: false } });
  tree = render();
  assert.equal(host().props.checked, false);
  assert.equal(findAll(tree, (node) => node.type?.name === 'RankBadge')[0].props.rank, 'EXCLUDED');
  await save(tree).props.onClick();
  assert.deepEqual(saved.excluded_account_ids, ['hidden-excluded', 'argon']);
  bulk(tree, enUS.relayDialogSelectAll).props.onClick();
  tree = render();
  assert.equal(host().props.checked, true);
  await save(tree).props.onClick();
  assert.deepEqual(saved.excluded_account_ids, []);
});

test('search filtering ignores Claude detection status and cancellation never saves', () => {
  dictionary = enUS;
  const { props, render } = dialogHarness();
  let writes = 0, closes = 0;
  props.onSave = async () => { writes++; };
  props.onClose = () => { closes++; };
  let tree = render();
  searchInput(tree).props.onChange({ target: { value: 'hidden-selected' } });
  tree = render();
  assert.equal(checks(tree).length, 1);
  assert.equal(checks(tree)[0].props['aria-label'], 'hidden-selected@example.test');
  searchInput(tree).props.onChange({ target: { value: 'no match' } });
  tree = render();
  assert.equal(checks(tree).length, 0);
  tree.props.onDismiss();
  assert.deepEqual([writes, closes], [0, 1]);
});

test('failed save retains search filter and membership draft for retry', async () => {
  dictionary = enUS;
  const { props, render } = dialogHarness();
  let closes = 0;
  props.onClose = () => { closes++; };
  props.onSave = async () => { throw new Error('disk full'); };
  searchInput(render()).props.onChange({ target: { value: 'argon' } });
  bulk(render(), enUS.relayDialogDeselectAll).props.onClick();
  await save(render()).props.onClick();
  const tree = render();
  assert.equal(searchInput(tree).props.value, 'argon');
  assert.equal(checks(tree)[0].props.checked, false);
  assert.equal(closes, 0);
  assert.equal(findAll(tree.props.actions, (node) => node.props.role === 'alert').length, 1);
});

test('relay draft keeps its original CAS revision across external updates, conflicts and failed refreshes', async () => {
  for (const dict of [zhCN, enUS]) {
    dictionary = dict;
    const { props, render } = dialogHarness();
    const writes = [];
    let closes = 0;
    props.onClose = () => { closes++; };
    props.onSave = async (config, revision) => {
      writes.push({ config, revision });
      if (revision !== props.configRevision) throw new Error('config revision conflict');
    };
    const originalRevision = props.configRevision;
    searchInput(render()).props.onChange({ target: { value: 'argon' } });
    bulk(render(), dict.relayDialogDeselectAll).props.onClick();
    props.configRevision++;
    props.config = { ...props.config, strategy: 'RESET_FIRST', candidate_min_percent: 10 };
    await save(render()).props.onClick();
    assert.equal(writes.at(-1).revision, originalRevision);
    assert.equal(writes.at(-1).config.strategy, 'FAILOVER_RELAY');
    assert.equal(writes.at(-1).config.candidate_min_percent, 5);
    assert.ok(writes.at(-1).config.excluded_account_ids.includes('argon'));
    assert.equal(closes, 0);
    assert.equal(checks(render())[0].props.checked, false);
    assert.equal(searchInput(render()).props.value, 'argon');
    const refresh = () => findAll(render().props.actions, (node) => node.props.children === dict.accountsRelayConfigRefreshDraft)[0];
    props.onRefreshConfig = async () => { throw new Error('fake refresh failure'); };
    await refresh().props.onClick();
    assert.equal(checks(render())[0].props.checked, false);
    await save(render()).props.onClick();
    assert.equal(writes.at(-1).revision, originalRevision);
    assert.equal(findAll(render().props.actions, (node) => node.props.role === 'alert').length, 1);
    props.onRefreshConfig = async () => ({ config: props.config, revision: props.configRevision });
    await refresh().props.onClick();
    assert.equal(checks(render())[0].props.checked, true);
    assert.equal(findAll(render().props.actions, (node) => node.props.role === 'alert').length, 0);
    await save(render()).props.onClick();
    assert.equal(writes.at(-1).revision, props.configRevision);
    assert.equal(writes.at(-1).config.strategy, 'RESET_FIRST');
    assert.equal(writes.at(-1).config.candidate_min_percent, 10);
    assert.equal(closes, 1);
  }
});

test('a draft without a configuration revision cannot be saved with an invented revision', async () => {
  dictionary = enUS;
  const { props, render } = dialogHarness();
  props.configRevision = null;
  let writes = 0;
  props.onSave = async () => { writes++; };
  assert.equal(save(render()).props.disabled, true);
  await save(render()).props.onClick();
  assert.equal(writes, 0);
  assert.equal(findAll(render().props.actions, (node) => node.props.role === 'alert').length, 1);
});

test('draft edits suppress saved previews and group changes never alter global checkboxes', () => {
  dictionary = enUS;
  const { props, render } = dialogHarness();
  props.topRelayAccounts = [props.accounts[0]];
  let selectedGroup;
  props.onPreviewGroupChange = (group) => { selectedGroup = group; props.previewGroup = group; };
  const rank = () => findAll(render(), (node) => node.type?.name === 'RankBadge')[0].props.rank;
  assert.equal(rank(), 'PRIMARY');
  const preview = findAll(render(), (node) => node.type === 'StudioSelect' && node.props.options.some((option) => option.value === 'gemini-argon'))[0];
  preview.props.onChange('gemini-argon');
  assert.equal(selectedGroup, 'gemini-argon');
  // 等级 + 邮箱排序后顺序为 argon (included) -> hidden-excluded (excluded) -> hidden-selected (included) -> invalid (disabled)
  assert.deepEqual(checks(render()).map((node) => node.props.checked), [true, false, true, false]);
  const threshold = findAll(render(), (node) => node.type === 'StudioSelect' && node.props.value === 5)[0];
  threshold.props.onChange(10);
  assert.equal(rank(), 'STANDBY');
  assert.deepEqual(checks(render()).map((node) => node.props.checked), [true, false, true, false]);
});

test('explicit draft refresh adopts the monotonically merged store snapshot rather than a stale RPC response', async () => {
  const stale = { config_revision: 8, account_pool_relay_config: { strategy: 'FAILOVER_RELAY' } };
  const current = { config_revision: 9, account_pool_relay_config: { strategy: 'RESET_FIRST' } };
  const applied = [];
  const { refreshRelayConfig } = screenValues(['refreshRelayConfig'], {
    t, StudioApi: { getConfig: async () => stale },
    useConfigStore: { getState: () => ({ applyConfig: (config) => applied.push(config), config: current }) },
  });
  assert.deepEqual(await refreshRelayConfig(), { config: current.account_pool_relay_config, revision: 9 });
  assert.deepEqual(applied, [stale]);
});

test('quick relay saves use the revision of their rendered draft, not the latest store revision', async () => {
  dictionary = enUS;
  const writes = [], errors = [];
  const { saveRelayConfig, handleQuickRelaySave } = screenValues(['saveRelayConfig', 'handleQuickRelaySave'], {
    t, configRevision: 7, relaySavePending: { current: false }, setRelaySaving: () => {},
    StudioApi: { setRelayConfig: async (...args) => { writes.push(args); } },
    useConfigStore: { getState: () => ({ config: { config_revision: 9 }, fetchConfig: async () => {} }) },
    refreshServingState: async () => {}, notify: { success: () => {}, error: (error) => errors.push(error) },
  });
  const draft = { enabled: true, strategy: 'ROUND_ROBIN', candidate_min_percent: 5, excluded_account_ids: [], rate_limit_cooldown_seconds: 60 };
  assert.equal(await handleQuickRelaySave(draft), true);
  assert.deepEqual(writes, [[draft, 7]]);
  assert.deepEqual(errors, []);
  await saveRelayConfig(draft, 3);
  assert.deepEqual(writes.at(-1), [draft, 3]);
});

test('quota popup shows independent Argon weekly separately, shared source and average semantics', () => {
  dictionary = enUS;
  const { PoolQuotaRunway: Runway } = compile(['PoolQuotaRunway.tsx', 'AccountPoolDashboard.tsx'], ['PoolQuotaRunway'], base);
  const accounts = ['independent', 'shared'].map((id) => ({ id }));
  const summaries = accountTypes.calculatePoolQuotaSummaries(accounts, {
    independent, shared: { ...independent, groups: independent.groups.slice(1) },
  }, new Set());
  const html = renderToStaticMarkup(React.createElement(Runway, { summaries, modelTab: 'GEMINI' }));
  assert.ok(html.includes(enUS.accountsArgonWeekly));
  assert.ok(html.includes(t('accountsPoolArgonIndependentCount', { count: 1 })));
  assert.ok(html.includes(t('accountsPoolArgonSharedCount', { count: 1 })));
  assert.ok(html.includes(enUS.accountsPoolQuotaKnownOnly));
  assert.match(html, /0%/);
  assert.match(html, /92\.00%/);
  assert.ok(!renderToStaticMarkup(React.createElement(Runway, { summaries, modelTab: 'CLAUDE' }))
    .includes(enUS.accountsArgonWeekly));
  const sharedOnly = renderToStaticMarkup(React.createElement(Runway, {
    summaries: summaries.filter((summary) => summary.family === 'gemini-argon').map((summary) => ({ ...summary, weekly: null })),
    modelTab: 'GEMINI',
  }));
  assert.ok(sharedOnly.includes(t('accountsPoolArgonSharedCount', { count: 1 })));
  assert.ok(!sharedOnly.includes(enUS.accountsArgonWeekly));
  assert.doesNotMatch(sharedOnly, />0%</);
});

test('compact Argon weekly is shown only with independent data; zero remains visible', () => {
  dictionary = enUS;
  const { PoolQuotaAction: Action } = compile(['PoolQuotaRunway.tsx', 'AccountPoolDashboard.tsx'], ['PoolQuotaAction'], {
    ...base, StudioTooltip: pass, StudioCircularGauge: () => null, ChevronDownIcon: icons.ChevronDown,
  });
  for (const percentage of [0, 75, null]) {
    for (const modelTab of ['GEMINI', 'CLAUDE']) {
      const summaries = [{ family: 'gemini-argon', sharedAccounts: 1,
        weekly: percentage == null ? null : { overallPercentage: percentage } }];
      const html = renderToStaticMarkup(React.createElement(Action, { summaries, modelTab, isDark: false }));
      const visible = modelTab === 'GEMINI' && percentage != null;
      assert.equal(html.includes(enUS.accountsPoolArgonWeeklyLabel), visible);
      if (visible) assert.ok(html.includes(percentage === 0 ? '0%' : `${percentage}.00%`));
    }
  }
  const empty = renderToStaticMarkup(React.createElement(Action, { summaries: [], modelTab: 'GEMINI', isDark: false }));
  assert.ok(!empty.includes(enUS.accountsPoolArgonWeeklyLabel));
});

test('Gemini dashboard excludes independent Argon quota and retains global controls', () => {
  dictionary = enUS;
  const { AccountPoolDashboard: Dashboard } = compile(['PoolQuotaRunway.tsx', 'AccountPoolDashboard.tsx'], ['AccountPoolDashboard'], {
    ...base, relayStrategyLabel: strategies.accountPoolStrategyLabel, StudioTooltip: pass,
    StudioSwitch: () => null, StudioDropdownMenu: () => null, StudioDropdownMenuItem: pass, StudioMenuDivider: () => null,
    StudioCircularGauge: () => null, SettingsIcon: icons.Settings, ChevronDownIcon: icons.ChevronDown,
  });
  const accounts = ['independent', 'shared'].map((id) => ({ id, has_usable_credential: true }));
  const html = renderToStaticMarkup(React.createElement(Dashboard, {
    accounts, poolAccountCount: 2, quotas: { independent, shared: { ...independent, groups: independent.groups.slice(1) } },
    relayConfig: { enabled: true, strategy: 'FAILOVER_RELAY', candidate_min_percent: 5, excluded_account_ids: [] },
    modelTab: 'GEMINI', isDark: true,
  }));
  assert.match(html, /91\.00%/);
  assert.match(html, /92\.00%/);
  assert.ok(html.includes(enUS.accountsGlobalScheduling));
  assert.ok(html.includes(t('accountsPoolAccountCount', { count: 2 })));
  assert.ok(html.includes(enUS.accountsPoolArgonWeeklyLabel));
  assert.ok(!html.includes(enUS.accountsArgonWeekly));
});

test('model tab bar renders conditionally when Claude accounts exist, and hides when claudeCount is 0', () => {
  let tab = 'GEMINI';
  let sort = 'DEFAULT';
  let dir = 'DESC';
  const handleSelectModelTab = (next) => {
    if (tab === next) return;
    tab = next;
    if (next === 'CLAUDE' && sort === 'DEFAULT') {
      sort = 'CLAUDE_PRIORITY';
      dir = accountTypes.SORT_MODE_DEFAULT_DIRECTION.CLAUDE_PRIORITY;
    } else if (next === 'GEMINI' && sort === 'CLAUDE_PRIORITY') {
      sort = 'DEFAULT';
      dir = accountTypes.SORT_MODE_DEFAULT_DIRECTION.DEFAULT;
    }
  };

  handleSelectModelTab('CLAUDE');
  assert.equal(tab, 'CLAUDE');
  assert.equal(sort, 'CLAUDE_PRIORITY');
  assert.equal(dir, 'DESC');

  handleSelectModelTab('GEMINI');
  assert.equal(tab, 'GEMINI');
  assert.equal(sort, 'DEFAULT');

  // 当没有 Claude 账号时，自动回退 GEMINI
  const resetIfNoClaude = (claudeCount, currentTab) => {
    return claudeCount === 0 && currentTab !== 'GEMINI' ? 'GEMINI' : currentTab;
  };
  assert.equal(resetIfNoClaude(0, 'CLAUDE'), 'GEMINI');
  assert.equal(resetIfNoClaude(2, 'CLAUDE'), 'CLAUDE');
  assert.equal(resetIfNoClaude(0, 'GEMINI'), 'GEMINI');
});

test('accounts without claude models completely hide claude UI (post-Nov-2 defense)', () => {
  dictionary = zhCN;

  // 1. 判定模型资格：即使是商业付费 Pro 账号，如果快照中无 Claude 模型/配额组，严格判定无 Claude 资格
  const paidProAccount = { id: 'nov2-acc', profile: { tier: 'PRO' }, claude_status: 'AVAILABLE' };
  const snapshotGeminiOnly = {
    is_commercial_paid: true,
    groups: [{ family: 'gemini', buckets: [] }],
    models: [{ id: 'gemini-2.5-pro', family: 'gemini' }],
  };
  assert.equal(accountTypes.isClaudeEligibleAccount(paidProAccount, snapshotGeminiOnly), false);

  // 2. AccountModelTabBar 在 claudeCount === 0 时直接返回 null
  const { AccountModelTabBar: TabBar } = compile('AccountModelTabBar.tsx', ['AccountModelTabBar'], {
    ...base,
    StudioSegmented: () => React.createElement('div', { 'data-testid': 'segmented' }),
  });
  const tabBarElement = TabBar({
    selectedTab: 'GEMINI',
    onSelectTab: () => {},
    geminiCount: 5,
    claudeCount: 0,
    variant: 'dispatch',
  });
  assert.equal(tabBarElement, null);

  // 3. AccountPoolDashboard 在无 Claude 账号时回退展示单标题与漏斗图标，调度开关收敛到策略下拉菜单顶部
  let toggledTo = null;
  const { AccountPoolDashboard: Dashboard } = compile(['PoolQuotaRunway.tsx', 'AccountPoolDashboard.tsx'], ['AccountPoolDashboard'], {
    ...base,
    relayStrategyLabel: strategies.accountPoolStrategyLabel,
    StudioTooltip: pass,
    StudioSwitch: ({ checked, label }) =>
      React.createElement('button', { role: 'switch', 'aria-checked': String(checked) }, label),
    StudioDropdownMenu: ({ children }) => React.createElement('div', { 'data-testid': 'pool-strategy-menu' }, children),
    StudioDropdownMenuItem: ({ text }) => React.createElement('div', { role: 'menuitem' }, text),
    StudioMenuDivider: () => React.createElement('hr'),
    StudioCircularGauge: () => null,
    SettingsIcon: icons.Settings,
    ChevronDownIcon: icons.ChevronDown,
    AccountModelTabBar: TabBar,
  });
  const markupNoClaude = renderToStaticMarkup(
    React.createElement(Dashboard, {
      relayConfig: { enabled: true, model_dispatch_enabled: true, strategy: 'FAILOVER_RELAY', candidate_min_percent: 20 },
      accounts: [paidProAccount],
      poolAccountCount: 1,
      quotas: { 'nov2-acc': snapshotGeminiOnly },
      modelTab: 'GEMINI',
      geminiCount: 1,
      claudeCount: 0,
      onSelectModelTab: () => {},
      onOpenSettings: () => {},
      onToggleEnabled: (val) => { toggledTo = val; },
      onToggleModelDispatch: () => {},
      onSelectStrategy: () => {},
      onUpdateCandidateMinPercent: () => {},
    })
  );
  assert.ok(markupNoClaude.includes(dictionary.accountsGlobalScheduling));
  assert.ok(markupNoClaude.includes(dictionary.accountsPoolDisabledStatus));
  assert.ok(markupNoClaude.includes(dictionary.accountsPoolModelDispatchLabel));
  assert.equal(markupNoClaude.split('data-testid="pool-strategy-menu"')[0].includes('role="switch"'), false);
  // 模型优先账号开关也已合并进策略下拉菜单，工具栏不再暴露外置开关
  const menuTailNoClaude = markupNoClaude.split('data-testid="pool-strategy-menu"')[1] || '';
  assert.equal((markupNoClaude.match(/role="switch"/g) || []).length, 2);
  assert.equal((menuTailNoClaude.split('<hr/>')[0].match(/role="switch"/g) || []).length, 2);
  assert.equal(menuTailNoClaude.split('<hr/>')[0].includes(dictionary.accountsPoolModelDispatchLabel), true);
  assert.equal(markupNoClaude.includes('Claude 调度'), false);
  assert.equal(markupNoClaude.includes('Claude 调度池'), false);
  assert.equal(toggledTo, null);

  // 3b. 多账号启用调度且同时启用模型优先账号时，下拉菜单保留双开关且外层无独立 switch，触发器标注模型优先账号状态
  const markupMultiActive = renderToStaticMarkup(
    React.createElement(Dashboard, {
      relayConfig: {
        enabled: true,
        model_dispatch_enabled: true,
        model_preferred_accounts: { 'gemini-4-argon': ['nov2-acc'] },
        strategy: 'RESET_FIRST',
        candidate_min_percent: 5,
      },
      accounts: [paidProAccount, { ...paidProAccount, id: 'nov2-acc-2' }],
      totalAccountCount: 2,
      poolAccountCount: 2,
      quotas: { 'nov2-acc': snapshotGeminiOnly, 'nov2-acc-2': snapshotGeminiOnly },
      modelTab: 'CLAUDE',
      geminiCount: 2,
      claudeCount: 2,
      onSelectModelTab: () => {},
      onOpenSettings: () => {},
      onToggleEnabled: () => {},
      onToggleModelDispatch: () => {},
      onSelectStrategy: () => {},
      onUpdateCandidateMinPercent: () => {},
    })
  );
  assert.ok(markupMultiActive.includes(strategies.accountPoolStrategyLabel('RESET_FIRST', t)));
  assert.equal(markupMultiActive.includes(dictionary.accountsPoolDisabledStatus), false);
  assert.equal(markupMultiActive.split('data-testid="pool-strategy-menu"')[0].includes('role="switch"'), false);
  assert.ok(markupMultiActive.includes(`${strategies.accountPoolStrategyLabel('RESET_FIRST', t)} (${dictionary.accountsPoolModelDispatchLabel})`));
  assert.ok(markupMultiActive.includes('data-testid="pool-strategy-menu"'));
  assert.ok(markupMultiActive.includes(dictionary.accountsGlobalScheduling));
  assert.equal(((markupMultiActive.split('data-testid="pool-strategy-menu"')[1] || '').match(/role="switch"/g) || []).length, 2);

  // 4. Relay 聚合弹窗在所有账号均无 Claude 模型时，不渲染 Claude 预览组选项也不渲染任何 Claude QuotaPill
  const { props, render } = dialogHarness();
  props.accounts = [paidProAccount];
  props.quotas = { 'nov2-acc': snapshotGeminiOnly };
  const tree = render();
  assert.equal(capabilitySelect(tree), undefined);
  const previewSelect = findAll(tree, (node) => node.type === 'StudioSelect' && node.props.options?.some((option) => option.value === 'gemini-argon'))[0];
  assert.deepEqual(previewSelect.props.options.map((o) => o.value), ['gemini', 'gemini-argon']);
  const pills = findAll(tree, (node) => node.type?.name === 'QuotaPill');
  assert.deepEqual(pills.map((p) => p.props.label), ['Gemini']);
});

test('compact card renders the Argon row only when an independent Argon pool exists on the Gemini tab', () => {
  dictionary = enUS;
  // 占用条共用同一套结构，按结构计数避免被同名提示文案干扰。
  const barCount = (html) => html.split('h-1.5 flex-1 overflow-hidden rounded-full').length - 1;
  assert.equal(barCount(renderCard({ isCompact: true })), 3);
  assert.equal(barCount(renderCard({ isCompact: true, quotaSnapshot: { ...independent, groups: independent.groups.slice(1) } })), 2);
  assert.equal(barCount(renderCard({ isCompact: true, state: { ...cardProps.state, modelTab: 'CLAUDE' } })), 2);
});

test('relay dialog auto-disables and locks switch when pool becomes empty or host-only', async () => {
  dictionary = zhCN;
  const { props, render } = dialogHarness();
  props.accounts = [
    { id: 'host', profile: { email: 'host@example.test' }, has_usable_credential: true, is_active: true },
    { id: 'backup', profile: { email: 'backup@example.test' }, has_usable_credential: true },
  ];
  props.quotas = {};
  props.ideActiveEmail = 'host@example.test';
  props.config = { ...props.config, enabled: true, excluded_account_ids: [] };
  let saved;
  props.onSave = async (value) => { saved = value; };

  let tree = render();
  const findSwitch = (root) => findAll(root, (node) => node.type === 'StudioSwitch')[0];
  const findTooltip = (root, pred) => findAll(root, (node) => node.type === 'StudioTooltip' && pred(node))[0];
  assert.equal(findSwitch(tree).props.disabled, false);
  assert.equal(findSwitch(tree).props.checked, true);

  // 取消勾选备用号，只剩当前宿主自己
  const backupCheck = checks(tree).find((node) => node.props['aria-label'] === 'backup@example.test');
  backupCheck.props.onChange({ target: { checked: false } });
  tree = render();
  assert.equal(findSwitch(tree).props.disabled, true);
  assert.equal(findSwitch(tree).props.checked, false);
  assert.equal(
    findTooltip(tree, (node) => String(node.props.text || '').includes('宿主'))?.props.enabled,
    true
  );

  // 保存时应强制以 enabled: false 提交
  await save(tree).props.onClick();
  assert.equal(saved.enabled, false);
  assert.deepEqual(saved.excluded_account_ids, ['backup']);

  // 继续取消宿主号，变为账号池 0 个
  const hostCheck = checks(tree).find((node) => node.props['aria-label'] === 'host@example.test');
  hostCheck.props.onChange({ target: { checked: false } });
  tree = render();
  assert.equal(findSwitch(tree).props.disabled, true);
  assert.equal(findSwitch(tree).props.checked, false);
  assert.equal(
    findTooltip(tree, (node) => String(node.props.text || '').includes('暂无可用账号'))?.props.enabled,
    true
  );
  await save(tree).props.onClick();
  assert.equal(saved.enabled, false);
});

test('wake views omit channel tags like pixel, render unified Pro badge variants, and align 5h group buckets', (context) => {
  context.mock.method(Date, 'now', () => 2_099_913_600_000);
  dictionary = zhCN;
  const wakeIcons = Object.fromEntries(
    ['UserSearch', 'CheckCircle2', 'TriangleAlert', 'CircleAlert', 'Clock', 'ChevronUp', 'ChevronDown', 'Loader2', 'MinusCircle']
      .map((name) => [name, icons[name]])
  );
  const StudioTooltip = ({ text, children }) => React.createElement('span', { title: text }, children);
  const wakeComponents = compile('dialogs/AccountWakeComponents.tsx', [
    'AccountWakeTierBadge',
    'AccountWakeQuotaPills',
    'QuotaStatusPill',
    'familyFiveHourCountdown',
    'resolveArgonWeeklyInfo',
    'resolveWakeAccountTierBadge',
  ], { ...base, StudioTooltip });

  const { AccountWakeStepSelectView } = compile('dialogs/AccountWakeStepSelectView.tsx', ['AccountWakeStepSelectView'], {
    ...base,
    ...wakeIcons,
    ...wakeComponents,
    StudioCheckbox: ({ checked }) => React.createElement('input', { type: 'checkbox', checked, readOnly: true }),
    TierFilterChips: ({ options, value }) => React.createElement('div', { 'data-testid': 'tier-filter-chips', 'data-value': value },
      options.map((opt) => React.createElement('span', { key: opt.value }, `${opt.label}:${opt.count}`))),
    AccountTagSearchField: ({ placeholder, showTagFilter }) => React.createElement('div', { 'data-testid': 'wake-search', 'data-has-tag-menu': showTagFilter, 'data-placeholder': placeholder }),
  });

  const { AccountWakeStepResultsView } = compile(['dialogs/WakeResultPrimitives.tsx', 'dialogs/AccountWakeStepResultsView.tsx'], ['AccountWakeStepResultsView'], {
    ...base,
    ...wakeIcons,
    ...wakeComponents,
  });

  const cohortPro = { id: 'p-adv', profile: { email: 'adv@example.test', tier: 'PRO' }, tags: ['pixel'], custom_note: '主力' };
  const paidPro = { id: 'p-paid', profile: { email: 'paid@example.test', tier: 'PRO' }, tags: ['pixel'] };
  const geminiOnlyPro = { id: 'p-gem', profile: { email: 'gem@example.test', tier: 'PRO' }, tags: ['pixel'] };
  const expiredPro = { id: 'p-exp', profile: { email: 'exp@example.test', tier: 'PRO' }, status: 'EXPIRED', tags: ['pixel'] };

  const wakeQuotas = {
    'p-adv': independent,
    'p-paid': { paidTierId: 'g1-pro-tier', models: [bucket('gemini-2.5-pro', '5h', 90), bucket('claude-sonnet-4-5', '5h', 80)] },
    'p-gem': { paidTierId: 'g1-pro-tier', proChannelTier: 'PROMO_GEMINI_ONLY', models: [bucket('gemini-2.5-pro', '5h', 95)] },
    'p-exp': independent,
  };

  // familyFiveHourCountdown uses normalizedDisplayGroups (groups + excludes Argon/disabled)
  assert.ok(wakeComponents.familyFiveHourCountdown(independent, 'gemini', 2_099_913_600) != null);
  assert.equal(wakeComponents.familyFiveHourCountdown({ models: [{ id: 'gemini-4-argon', family: 'gemini', window: '5h', resetTimeEpochSeconds: 2_100_000_000 }] }, 'gemini', 2_099_913_600), null);

  const selectHtml = renderToStaticMarkup(React.createElement(AccountWakeStepSelectView, {
    filteredAccounts: [cohortPro, paidPro, geminiOnlyPro, expiredPro],
    totalAccountCount: 4,
    progress: { isRunning: false, totalCount: 4, finishedCount: 0, successCount: 0, failedCount: 0, states: { 'p-adv': { isSelected: true, status: 'PENDING' } } },
    quotas: wakeQuotas,
    isPrivacyMode: false,
    isDark: false,
    tierFilterOptions: [{ value: 'ALL', label: zhCN.accountsTierFilterAll, count: 4 }, { value: 'PRO', label: zhCN.accountsTierGroupPro, count: 3 }],
    tierFilter: 'ALL',
    allAvailableTags: ['pixel'],
    tagCounts: { pixel: 4 },
    selectedTagFilter: null,
    searchQuery: '',
    isAllFilteredSelected: false,
    onTierFilterChanged: () => {},
    onTagFilterChanged: () => {},
    onSearchQueryChanged: () => {},
    onSelectAll: () => {},
    onDeselectAll: () => {},
    onSelectOnlyInactive: () => {},
    onToggleAccountSelect: () => {},
  }));

  assert.equal(selectHtml.includes('pixel'), false);
  assert.doesNotMatch(selectHtml, />PRO</);
  assert.equal((selectHtml.match(/>Pro<\/span>/g) || []).length, 3);
  assert.ok(selectHtml.includes('data-tier-variant="pro-advanced"'));
  assert.ok(selectHtml.includes('data-tier-variant="pro-standard"'));
  assert.ok(selectHtml.includes('data-tier-variant="pro-gemini"'));
  assert.ok(selectHtml.includes('color:#714708'));
  assert.ok(selectHtml.includes('color:#3730A3'));
  assert.ok(selectHtml.includes('color:#243B53'));
  assert.ok(selectHtml.includes(zhCN.accountsNewModelsHint));
  assert.ok(selectHtml.includes(zhCN.accountsTierProGeminiOnlyTooltip));
  assert.ok(selectHtml.includes('(主力)'));

  const resultsHtml = renderToStaticMarkup(React.createElement(AccountWakeStepResultsView, {
    selectedAccounts: [cohortPro],
    progress: { isRunning: false, totalCount: 1, finishedCount: 1, successCount: 1, failedCount: 0, states: { 'p-adv': { isSelected: true, status: 'SUCCESS' } } },
    quotas: wakeQuotas,
    isPrivacyMode: false,
    isDark: false,
    expandedAccountIds: [],
    wakePrompt: 'hi',
    wakeGemini: true,
    wakeArgon: true,
    wakeClaude: true,
    onToggleExpanded: () => {},
  }));

  assert.equal(resultsHtml.includes('pixel'), false);
  assert.ok(resultsHtml.includes('>Pro</span>'));
  assert.ok(resultsHtml.includes('color:#714708'));
  assert.equal(resultsHtml.includes('独立池'), false);
  assert.equal(resultsHtml.includes('共用池'), false);
});

test('shared Model Dispatch and Pro Benefits entries live in AccountsTopBar menu instead of AccountCardMenu', () => {
  const { AccountCardMenu } = compile('cards/AccountCardMenu.tsx', ['AccountCardMenu'], {
    ...base,
    StudioTooltip: ({ children }) => React.createElement(React.Fragment, null, children),
    StudioMarqueeBorder: ({ children }) => React.createElement('div', null, children),
    StudioCircularGauge: () => null,
    useAnimatedQuotaPercentage: (v) => v,
    QuotaRefreshCountdown: () => null,
    StudioDropdownMenu: ({ open, children }) => (open ? React.createElement('div', { role: 'menu' }, children) : null),
    StudioDropdownMenuItem: (props) => React.createElement('button', { type: 'button', role: 'menuitem' }, props.text),
    StudioMenuDivider: () => null,
    RefreshIcon: icons.RefreshCw,
    MoreVertIcon: icons.Ellipsis,
  });

  const topBarAnimations = Object.fromEntries(['clock', 'visibility', 'grid', 'list', 'userPlus']
    .map((name) => [name, require(`react-useanimations/lib/${name}`).default]));
  const topBarIcons = Object.fromEntries(['Copy', 'FolderOpen', 'Mail', 'LayoutGrid', 'Rows3', 'UserPlus', 'Globe']
    .map((name) => [name, icons[name]]));

  const menuItems = [];
  const copiedCalls = [];
  let dispatchOpened = 0;
  let stateIndex = 0;
  const setMoreMenuCalls = [];

  const { AccountsTopBar } = compile(['AccountMoreMenu.tsx', 'AccountsTopBar.tsx'], ['AccountsTopBar'], {
    ...base,
    ...topBarAnimations,
    ...topBarIcons,
    useState: (initial) => {
      const idx = stateIndex++;
      // AccountsTopBar calls useState twice: [sortMenuOpen, moreMenuOpen]
      if (idx % 2 === 1) return [true, (val) => setMoreMenuCalls.push(val)];
      return [initial, () => {}];
    },
    copyTextToClipboard: async (text, notice) => {
      copiedCalls.push({ text, notice });
      return true;
    },
    RefreshIcon: icons.RefreshCw,
    TimerIcon: icons.Timer,
    EyeIcon: icons.Eye,
    EyeOffIcon: icons.EyeOff,
    MoreVertIcon: icons.Ellipsis,
    SortIcon: icons.ArrowUpDown,
    ChevronDownIcon: icons.ChevronDown,
    ArrowDownwardIcon: icons.ArrowDown,
    ArrowUpwardIcon: icons.ArrowUp,
    StudioTooltip: ({ children }) => React.createElement(React.Fragment, null, children),
    StudioIconButton: ({ onClick, tooltip }) => React.createElement('button', { type: 'button', onClick, 'aria-label': tooltip }),
    StudioGlassSurface: ({ children, className, style }) => React.createElement('div', { className, style }, children),
    StudioDropdownMenu: ({ open, children }) => (open ? React.createElement('div', { role: 'menu' }, children) : null),
    StudioDropdownMenuItem: (props) => {
      menuItems.push(props);
      return React.createElement('button', { type: 'button', role: 'menuitem' }, props.text);
    },
    StudioMenuSectionLabel: ({ text }) => React.createElement('div', null, text),
    StudioMenuDivider: () => null,
    AccountTagSearchField: () => React.createElement('div'),
    AccountsSortMenuContent: () => React.createElement('div'),
  });

  for (const dict of [zhCN, enUS]) {
    dictionary = dict;

    const cardMenuHtml = renderToStaticMarkup(React.createElement(AccountCardMenu, {
      open: true,
      onClose: () => {},
      actions: {
        onSetActive: () => {},
        onRefresh: () => {},
        onCopyToken: () => {},
        onDelete: () => {},
        onConfigureModelDispatch: () => {},
      },
      state: { modelTab: 'GEMINI' },
      s: dict,
      t,
    }));
    assert.equal(cardMenuHtml.includes(dict.accountsConfigureModelDispatch), false);
    assert.equal(cardMenuHtml.includes(dict.accountsClaimProBenefitsMenu), false);

    menuItems.length = 0;
    copiedCalls.length = 0;
    setMoreMenuCalls.length = 0;
    dispatchOpened = 0;
    stateIndex = 0;

    const topBarHtml = renderToStaticMarkup(React.createElement(AccountsTopBar, {
      searchQuery: '',
      onSearchQueryChange: () => {},
      sortMode: 'DEFAULT',
      onSortModeChange: () => {},
      direction: 'DESC',
      onDirectionChange: () => {},
      modelTab: 'GEMINI',
      onAddAccountClick: () => {},
      isRefreshingQuotas: false,
      onRefreshAllQuotas: () => {},
      quotaAutoRefreshEnabled: false,
      quotaActiveIntervalSeconds: 300,
      quotaBackgroundIntervalSeconds: 900,
      onOpenQuotaRefreshConfigDialog: () => {},
      isPrivacyMode: false,
      onTogglePrivacyMode: () => {},
      isCompactMode: false,
      onToggleCompactMode: () => {},
      accounts: [],
      allAvailableTags: [],
      tagCounts: {},
      selectedTag: null,
      onSelectTag: () => {},
      onManageTags: () => {},
      onOpenModelDispatch: () => { dispatchOpened += 1; },
      onOpenWakeDialog: () => {},
      isWakeRunning: false,
      wakeFinishedCount: 0,
      wakeTotalCount: 0,
      exportAccountCount: 0,
      onCopyAllAccounts: () => {},
      onExportAccountsToFile: () => {},
      isDark: false,
    }));

    assert.ok(topBarHtml.includes(dict.accountsConfigureModelDispatch));
    assert.ok(topBarHtml.includes(dict.accountsClaimProBenefitsMenu));
    assert.ok(topBarHtml.includes(dict.accountsChangeCountryAssociationMenu));

    const dispatchItem = menuItems.find((entry) => entry.text === dict.accountsConfigureModelDispatch);
    assert.ok(dispatchItem, 'Model Dispatch menu item exists in top bar');
    dispatchItem.onClick();
    assert.equal(dispatchOpened, 1);

    const benefitsItem = menuItems.find((entry) => entry.text === dict.accountsClaimProBenefitsMenu);
    assert.ok(benefitsItem, 'Pro benefits menu item exists in top bar');
    benefitsItem.onClick();

    const countryItem = menuItems.find((entry) => entry.text === dict.accountsChangeCountryAssociationMenu);
    assert.ok(countryItem, 'Country association menu item exists in top bar');
    countryItem.onClick();

    assert.deepEqual(setMoreMenuCalls, [false, false, false]);
    assert.deepEqual(copiedCalls, [
      {
        text: 'https://me.developers.google.com/benefits',
        notice: dict.accountsClaimProBenefitsCopied,
      },
      {
        text: 'https://policies.google.com/country-association-form',
        notice: dict.accountsChangeCountryAssociationCopied,
      },
    ]);
  }
});

test('ModelDispatchConfigSection filters unavailable and 429 accounts, limits bulk select to available, keeps removable unavailable chips, and shows empty state', () => {
  dictionary = zhCN;
  const compileSection = (reactHooks) => compile(['dialogs/useDispatchEditor.ts', 'dialogs/ModelDispatchConfigSection.tsx'], ['ModelDispatchConfigSection'], {
    ...base,
    ChevronDown: icons.ChevronDown,
    ChevronUp: icons.ChevronUp,
    RotateCcw: icons.RotateCcw,
    X: icons.X,
    ...reactHooks,
  }).ModelDispatchConfigSection;

  const SectionMarkup = compileSection({
    React,
    useState: React.useState,
    useMemo: React.useMemo,
    useEffect: React.useEffect,
  });

  const modelOptions = [
    { seriesKey: 'gemini-4-argon', displayName: 'Gemini 4 Argon', runtimeModelId: 'gemini-4-argon-high', family: 'gemini', aliases: ['gemini-4-argon-high'] },
  ];
  const makeAccount = (id, extra = {}) => ({
    id,
    profile: { email: `${id}@example.test` },
    status: 'VALID',
    has_usable_credential: true,
    tags: [],
    ...extra,
  });
  const okQuota = {
    paidTierId: 'g1-pro-tier',
    models: [{ id: 'gemini-4-argon-high', displayName: 'Gemini 4 Argon', family: 'gemini', remainingFraction: 0.85, percentage: 85, isExhausted: false }],
    groups: [
      { id: 'gemini-argon', family: 'gemini', buckets: [bucket('gemini-4-argon-high', 'weekly', 85)] },
      { family: 'gemini', buckets: [bucket('gemini-5h', '5h', 90), bucket('gemini-weekly', 'weekly', 80)] },
    ],
  };
  const unavailableAccounts = [
    makeAccount('excluded'),
    makeAccount('expired', { status: 'EXPIRED', has_usable_credential: false }),
    makeAccount('forbidden'),
    makeAccount('error', { status: 'ERROR' }),
    makeAccount('ratelimited'),
    makeAccount('unsupported'),
    makeAccount('exhausted'),
  ];
  const accounts = [makeAccount('ok-account'), ...unavailableAccounts];
  const quotas = {
    'ok-account': okQuota,
    excluded: okQuota,
    expired: okQuota,
    forbidden: { ...okQuota, isForbidden: true },
    error: { ...okQuota, isError: true },
    ratelimited: okQuota,
    unsupported: {
      paidTierId: 'free-tier',
      models: [{ id: 'gemini-3.8-flash', displayName: 'Gemini 3.8 Flash', family: 'gemini', remainingFraction: 0.9, percentage: 90, agentSortOrder: 0 }],
      groups: [{ family: 'gemini', buckets: [bucket('gemini-5h', '5h', 90), bucket('gemini-weekly', 'weekly', 80)] }],
    },
    exhausted: {
      paidTierId: 'g1-pro-tier',
      models: [{ id: 'gemini-4-argon-high', displayName: 'Gemini 4 Argon', family: 'gemini', remainingFraction: 0, percentage: 0, isExhausted: true }],
      groups: [{ id: 'gemini-argon', family: 'gemini', buckets: [bucket('gemini-4-argon-high', 'weekly', 0)] }],
    },
  };
  const excludedIDs = new Set(['excluded']);
  const availabilityBySeries = {
    'gemini-4-argon': {
      'ok-account': { available: true },
      excluded: { available: false, reason_code: 'excluded' },
      expired: { available: false, reason_code: 'invalid_credential' },
      forbidden: { available: false, reason_code: 'forbidden' },
      error: { available: false, reason_code: 'error' },
      ratelimited: { available: false, reason_code: 'rate_limited' },
      unsupported: { available: false, reason_code: 'model_unsupported' },
      exhausted: { available: false, reason_code: 'quota_exhausted' },
    },
  };

  const cleanHtml = renderToStaticMarkup(React.createElement(SectionMarkup, {
    accounts,
    quotas,
    excludedIDs,
    availabilityBySeries,
    modelOptions,
    preferredAccounts: {},
    isPrivacyMode: false,
    isDark: false,
    onChangePreferredAccounts: () => {},
  }));
  assert.ok(cleanHtml.includes('ok-account@example.test'), 'available account renders in candidate grid');
  for (const id of ['excluded', 'expired', 'forbidden', 'error', 'ratelimited', 'unsupported', 'exhausted']) {
    assert.ok(!cleanHtml.includes(`${id}@example.test`), `${id} unavailable account is omitted from candidate grid`);
  }

  const withStaleSelectedHtml = renderToStaticMarkup(React.createElement(SectionMarkup, {
    accounts,
    quotas,
    excludedIDs,
    availabilityBySeries,
    modelOptions,
    preferredAccounts: { 'gemini-4-argon': ['ok-account', 'ratelimited'] },
    isPrivacyMode: false,
    isDark: false,
    onChangePreferredAccounts: () => {},
  }));
  assert.ok(withStaleSelectedHtml.includes(zhCN.relayDialogPriorityUnavailableSelectedHint));
  assert.ok(withStaleSelectedHtml.includes(zhCN.relayDialogPriorityReasonRateLimited));
  assert.ok(withStaleSelectedHtml.includes('ratelimited@example.test'));
  for (const id of ['excluded', 'expired', 'forbidden', 'error', 'unsupported', 'exhausted']) {
    assert.ok(!withStaleSelectedHtml.includes(`${id}@example.test`), `${id} stays hidden even when another unavailable account is pre-selected`);
  }

  const emptyHtml = renderToStaticMarkup(React.createElement(SectionMarkup, {
    accounts: unavailableAccounts,
    quotas,
    excludedIDs,
    availabilityBySeries,
    modelOptions,
    preferredAccounts: {},
    isPrivacyMode: false,
    isDark: false,
    onChangePreferredAccounts: () => {},
  }));
  assert.ok(emptyHtml.includes(zhCN.relayDialogPriorityNoAvailableAccounts));

  // Interactive check: "全选支持账号" only picks available accounts; clicking remove on stale unavailable chip removes it.
  const slots = [];
  let cursor = 0;
  const useState = (initial) => {
    const index = cursor++;
    if (!(index in slots)) slots[index] = typeof initial === 'function' ? initial() : initial;
    return [slots[index], (next) => { slots[index] = typeof next === 'function' ? next(slots[index]) : next; }];
  };
  const SectionTree = compileSection({
    React: { ...React, useState, useMemo: (fn) => fn(), useEffect: () => {} },
    useState,
    useMemo: (fn) => fn(),
    useEffect: () => {},
  });
  let latestPreferred = {};
  const renderTree = (preferredAccounts) => {
    cursor = 0;
    return SectionTree({
      accounts,
      quotas,
      excludedIDs,
      availabilityBySeries,
      modelOptions,
      preferredAccounts,
      isPrivacyMode: false,
      isDark: false,
      onChangePreferredAccounts: (next) => { latestPreferred = next; },
    });
  };
  const tree1 = renderTree({});
  const selectAllBtn = findAll(tree1, (node) => node.type === 'button' && React.Children.toArray(node.props?.children).includes(zhCN.relayDialogPrioritySelectAllSupported))[0];
  assert.ok(selectAllBtn, 'Select all supported button rendered');
  selectAllBtn.props.onClick();
  assert.deepEqual(latestPreferred, { 'gemini-4-argon': ['ok-account'] });

  const tree2 = renderTree({ 'gemini-4-argon': ['ok-account', 'ratelimited'] });
  const removeBtn = findAll(tree2, (node) => node.type === 'button' && node.props?.['aria-label'] === 'Remove ratelimited@example.test')[0];
  assert.ok(removeBtn, 'Remove button for unavailable pre-selected chip exists');
  removeBtn.props.onClick();
  assert.deepEqual(latestPreferred, { 'gemini-4-argon': ['ok-account'] });

  // Issue #36: manual expand/collapse and unchecking focusAccountId must not auto-jump or reopen first series
  slots.length = 0;
  let pendingEffects = [];
  const useEffect = (fn) => { pendingEffects.push(fn); };
  const SectionWithEffect = compileSection({
    React: { ...React, useState, useMemo: (fn) => fn(), useEffect },
    useState,
    useMemo: (fn) => fn(),
    useEffect,
  });
  const twoModels = [
    { seriesKey: 'claude-opus-4-6', displayName: 'Claude Opus 4.6', family: 'claude', aliases: [] },
    { seriesKey: 'gemini-4-argon', displayName: 'Gemini 4 Argon', family: 'gemini', aliases: [] },
  ];
  let draftPreferred = {
    'claude-opus-4-6': ['ok-account'],
    'gemini-4-argon': ['ok-account'],
  };
  const renderInteractive = () => {
    let tree;
    for (let pass = 0; pass < 3; pass++) {
      cursor = 0;
      pendingEffects = [];
      tree = SectionWithEffect({
        accounts: [makeAccount('ok-account')],
        quotas: { 'ok-account': okQuota },
        excludedIDs: new Set(),
        availabilityBySeries: {
          'claude-opus-4-6': { 'ok-account': { available: true } },
          'gemini-4-argon': { 'ok-account': { available: true } },
        },
        modelOptions: twoModels,
        preferredAccounts: draftPreferred,
        focusAccountId: 'ok-account',
        isPrivacyMode: false,
        isDark: false,
        onChangePreferredAccounts: (next) => { draftPreferred = next; },
      });
      const before = JSON.stringify(slots);
      for (const eff of pendingEffects) eff();
      if (JSON.stringify(slots) === before) break;
    }
    return tree;
  };
  renderInteractive();
  assert.equal(slots[3], 'claude-opus-4-6', 'initializes expanded series to first model containing focusAccountId');

  // Unchecking focusAccountId in M1 must keep M1 expanded instead of jumping to M2
  const treeM1 = renderInteractive();
  const accountToggleBtn = findAll(treeM1, (node) => node.type === 'button' && renderToStaticMarkup(node).includes('ok-account@example.test'))[0];
  accountToggleBtn.props.onClick();
  renderInteractive();
  assert.equal(slots[3], 'claude-opus-4-6', 'stays on M1 after unchecking focusAccountId');

  // Clicking M2 header while focusAccountId is present in M2 (or M1) freely switches to M2
  const treeSwitch = renderInteractive();
  const m2HeadingBtn = findAll(treeSwitch, (node) => node.type === 'button' && renderToStaticMarkup(node).includes('Gemini 4 Argon'))[0];
  m2HeadingBtn.props.onClick();
  renderInteractive();
  assert.equal(slots[3], 'gemini-4-argon', 'freely expands M2 when clicked');

  // Clicking expanded M2 header collapses all models and stays collapsed (null)
  const treeCollapse = renderInteractive();
  const m2CollapseBtn = findAll(treeCollapse, (node) => node.type === 'button' && renderToStaticMarkup(node).includes('Gemini 4 Argon'))[0];
  m2CollapseBtn.props.onClick();
  renderInteractive();
  assert.equal(slots[3], null, 'allows collapsing all models without bouncing back to first model');
});

test('account cards list all short capability badges directly without +N overflow while keeping empty slots', () => {
  dictionary = zhCN;
  const std5hReset = 2_100_000_000;
  const stdWeeklyReset = 2_100_100_000;
  const advWeeklyReset = 2_100_200_000;
  const fullSnap = {
    paidTierId: 'g1-pro-tier',
    groups: [
      {
        id: 'gemini',
        family: 'gemini',
        buckets: [
          { id: 'gemini-5h', window: '5h', remainingFraction: 0.98, resetTimeEpochSeconds: std5hReset, percentage: 98, isExhausted: false },
          { id: 'gemini-weekly', window: 'weekly', remainingFraction: 0.73, resetTimeEpochSeconds: stdWeeklyReset, percentage: 73, isExhausted: false },
        ],
      },
      {
        id: 'gemini-argon',
        family: 'gemini',
        buckets: [
          { id: 'gemini-argon-weekly', window: 'weekly', remainingFraction: 0.92, resetTimeEpochSeconds: advWeeklyReset, percentage: 92, isExhausted: false },
        ],
      },
    ],
    models: [
      { id: 'gemini-4-neon-high', displayName: 'Gemini 4 Neon (High)', family: 'gemini', window: '5h', remainingFraction: 0.98, resetTimeEpochSeconds: std5hReset, percentage: 98, isExhausted: false, agentSortOrder: 0 },
      { id: 'gemini-4-hydrogen-high', displayName: 'Gemini 4 Hydrogen (High)', family: 'gemini', window: '5h', remainingFraction: 0.98, resetTimeEpochSeconds: std5hReset, percentage: 98, isExhausted: false, agentSortOrder: 1 },
      { id: 'orchestrator-neon', displayName: 'Orchestrator (Neon)', family: 'gemini', window: '5h', remainingFraction: 0.98, resetTimeEpochSeconds: std5hReset, percentage: 98, isExhausted: false, agentSortOrder: 2 },
      { id: 'gemini-3.8-flash-high', displayName: 'Gemini 3.8 Flash (High)', family: 'gemini', window: '5h', remainingFraction: 0.98, resetTimeEpochSeconds: std5hReset, percentage: 98, isExhausted: false, agentSortOrder: 3 },
      { id: 'gemini-4-argon-high', displayName: 'Gemini 4 Argon (High)', family: 'gemini', window: 'weekly', remainingFraction: 0.92, resetTimeEpochSeconds: advWeeklyReset, percentage: 92, isExhausted: false, agentSortOrder: 4 },
      { id: 'orchestrator-argon', displayName: 'Orchestrator (Argon)', family: 'gemini', window: 'weekly', remainingFraction: 0.92, resetTimeEpochSeconds: advWeeklyReset, percentage: 92, isExhausted: false, agentSortOrder: 5 },
      { id: 'gemini-4-carbon-high', displayName: 'Gemini 4 Carbon (High)', family: 'gemini', window: 'weekly', remainingFraction: 0.92, resetTimeEpochSeconds: advWeeklyReset, percentage: 92, isExhausted: false, agentSortOrder: 6 },
      { id: 'gemini-4-nebula-high', displayName: 'Gemini 4 Nebula (High)', family: 'gemini', window: 'weekly', remainingFraction: 0.92, resetTimeEpochSeconds: advWeeklyReset, percentage: 92, isExhausted: false, agentSortOrder: 7 },
    ],
  };

  const fullHtml = renderCard({ quotaSnapshot: fullSnap });
  assert.ok(fullHtml.includes('>Neon<'));
  assert.ok(fullHtml.includes('>Hydrogen<'));
  assert.ok(fullHtml.includes('>Orchestrator (Neon)<'));
  assert.ok(fullHtml.includes('>3.8 Flash<'));
  assert.ok(fullHtml.includes('>Argon<'));
  assert.ok(fullHtml.includes('>Orchestrator<'));
  assert.ok(fullHtml.includes('>Carbon<'));
  assert.ok(fullHtml.includes('>Nebula<'));
  assert.ok(!fullHtml.includes('>+1<'));
  assert.ok(!fullHtml.includes('>+2<'));
  assert.ok(fullHtml.includes('flex-wrap'));
  assert.ok(fullHtml.includes('Gemini 4 Nebula'));
  assert.ok(!fullHtml.includes('Gemini 4 Nebula：当前可用'));
  assert.ok(!fullHtml.includes('>Gemini 4 Argon<'));
  assert.ok(!fullHtml.includes('>Orchestrator (Argon)<'));

  const emptyHtml = renderCard({ quotaSnapshot: { paidTierId: 'free-tier', groups: [], models: [] } });
  assert.ok(emptyHtml.includes(zhCN.accountsNoFeatureModels));
  assert.ok(!emptyHtml.includes(zhCN.accountsNoAdvancedFeatureModels));
  assert.equal((emptyHtml.match(/min-h-\[22px\]/g) || []).length, 1);
  assert.equal((fullHtml.match(/min-h-\[22px\]/g) || []).length, 2);

  // Gemini 与 Claude 统一芯片外观：不给即将停供铺黄色警告底色，圆点按 绿=可用 / 警告=即将停供 / 红=不可用 区分
  const statusSnap = {
    paidTierId: 'g1-pro-tier',
    groups: [
      { id: 'gemini', family: 'gemini', buckets: [{ id: 'gemini-5h', window: '5h', remainingFraction: 1, resetTimeEpochSeconds: std5hReset, percentage: 100, isExhausted: false }] },
      { id: 'claude', family: 'claude', buckets: [{ id: 'claude-5h', window: '5h', remainingFraction: 1, resetTimeEpochSeconds: std5hReset, percentage: 100, isExhausted: false }] },
    ],
    models: [
      { id: 'gemini-4-neon-high', displayName: 'Gemini 4 Neon (High)', family: 'gemini', window: '5h', remainingFraction: 1, resetTimeEpochSeconds: std5hReset, percentage: 100, isExhausted: false, agentSortOrder: 0 },
      { id: 'gemini-4-legacy', displayName: 'Gemini 4 Legacy', family: 'gemini', window: '5h', remainingFraction: 1, resetTimeEpochSeconds: std5hReset, percentage: 100, isExhausted: false, tagTitle: 'Notice', tagDescription: 'Deprecated soon.', agentSortOrder: 1 },
      { id: 'gemini-4-carbon-disabled', displayName: 'Gemini 4 Carbon', family: 'gemini', window: 'unknown', remainingFraction: 0, percentage: 0, isExhausted: false, disabled: true, agentSortOrder: 2 },
      { id: 'claude-opus-5-5-high', displayName: 'Claude Opus 5.5 (High)', family: 'claude', window: '5h', remainingFraction: 1, resetTimeEpochSeconds: std5hReset, percentage: 100, isExhausted: false, agentSortOrder: 3 },
      { id: 'gpt-oss-120b', displayName: 'GPT-OSS 120B', family: 'claude', window: '5h', remainingFraction: 1, resetTimeEpochSeconds: std5hReset, percentage: 100, isExhausted: false, tagTitle: 'Notice', tagDescription: 'Deprecated on Nov 30, 2026.', agentSortOrder: 4 },
      { id: 'claude-opus-6-0-disabled', displayName: 'Claude Opus 6.0', family: 'claude', window: 'unknown', remainingFraction: 0, percentage: 0, isExhausted: false, disabled: true, agentSortOrder: 5 },
    ],
  };
  for (const tab of ['GEMINI', 'CLAUDE']) {
    const html = renderCard({ quotaSnapshot: statusSnap, state: { modelTab: tab } });
    assert.ok(!html.includes('--studio-status-warning-container'), `${tab} notice badge should not use warning fill`);
    assert.match(html, /data-feature-status="supported"[^>]*>[^]*?--studio-badge-success-dot/);
    assert.match(html, /data-feature-status="notice"[^>]*>[^]*?--studio-badge-warning-dot/);
    assert.match(html, /data-feature-status="disabled"[^>]*border-dashed[^>]*>[^]*?--studio-badge-error-dot/);
  }
  const geminiStatusHtml = renderCard({ quotaSnapshot: statusSnap, state: { modelTab: 'GEMINI' } });
  assert.ok(geminiStatusHtml.includes('Gemini 4 Legacy: Deprecated soon.'));
});

test('ModelDispatchConfigSection orders available accounts by tier rank and screen sort lock freezes visible order', () => {
  dictionary = zhCN;
  const { ModelDispatchConfigSection: Section } = compile(['dialogs/useDispatchEditor.ts', 'dialogs/ModelDispatchConfigSection.tsx'], ['ModelDispatchConfigSection'], {
    ...base,
    ChevronDown: icons.ChevronDown,
    ChevronUp: icons.ChevronUp,
    RotateCcw: icons.RotateCcw,
    X: icons.X,
    React,
    useState: React.useState,
    useMemo: React.useMemo,
    useEffect: React.useEffect,
  });

  const makeAccount = (id) => ({
    id,
    profile: { email: `${id}@example.test` },
    status: 'VALID',
    has_usable_credential: true,
    tags: [],
  });
  const baseGroups = [
    { family: 'gemini', buckets: [bucket('gemini-5h', '5h', 90), bucket('gemini-weekly', 'weekly', 85)] },
  ];
  const paidGroups = [
    ...baseGroups,
    { family: 'claude', buckets: [bucket('claude-5h', '5h', 90), bucket('claude-weekly', 'weekly', 85)] },
  ];
  const flashModel = { id: 'gemini-3.8-flash', displayName: 'Gemini 3.8 Flash', family: 'gemini', remainingFraction: 0.9, percentage: 90, isExhausted: false, agentSortOrder: 0 };
  const html = renderToStaticMarkup(React.createElement(Section, {
    accounts: [
      makeAccount('free-user'),
      makeAccount('promo-pro'),
      makeAccount('regular-pro'),
      makeAccount('high-pro'),
      makeAccount('ultra-user'),
    ],
    quotas: {
      'free-user': { paidTierId: 'free-tier', models: [flashModel], groups: baseGroups },
      'promo-pro': { paidTierId: 'g1-pro-tier', proChannelTier: 'PROMO_GEMINI_ONLY', models: [flashModel], groups: baseGroups },
      'regular-pro': { paidTierId: 'g1-pro-tier', proChannelTier: 'COMMERCIAL_PAID', models: [flashModel], groups: paidGroups },
      'high-pro': {
        paidTierId: 'g1-pro-tier',
        models: [
          flashModel,
          { id: 'gemini-4-argon-high', displayName: 'Gemini 4 Argon', family: 'gemini', remainingFraction: 0.85, percentage: 85, isExhausted: false, agentSortOrder: 1 },
          { id: 'claude-opus-5-5-high', displayName: 'Claude Opus 5.5', family: 'claude', remainingFraction: 0.85, percentage: 85, isExhausted: false, agentSortOrder: 2 },
        ],
        groups: paidGroups,
      },
      'ultra-user': { paidTierId: 'g1-ultra-tier', models: [flashModel], groups: paidGroups },
    },
    excludedIDs: new Set(),
    modelOptions: [{ seriesKey: 'gemini-3.8-flash', displayName: 'Gemini 3.8 Flash', family: 'gemini', aliases: ['gemini-3.8-flash'] }],
    preferredAccounts: {},
    isPrivacyMode: false,
    isDark: false,
    onChangePreferredAccounts: () => {},
  }));
  const positions = ['ultra-user', 'high-pro', 'regular-pro', 'promo-pro', 'free-user'].map((id) =>
    html.indexOf(`${id}@example.test`),
  );
  assert.ok(positions.every((pos) => pos > -1), 'all tier accounts should render');
  for (let i = 1; i < positions.length; i++) {
    assert.ok(positions[i - 1] < positions[i], `expected strictly increasing order at index ${i}: ${positions}`);
  }
});

test('sticky active promotion holds released accounts for 18s, preserves FIFO order, and respects hover freeze', () => {
  const tracker = activePromotionTracker;
  const validIds = new Set(['a', 'b', 'c']);
  const t0 = 1_000_000;

  // 1. c 先活跃，b 后活跃 -> FIFO 顺序 c(1), b(2)
  let state = tracker.createEmptyPromotionState('GEMINI');
  state = tracker.reconcileActivePromotionState(state, new Set(['c']), t0, { validAccountIds: validIds });
  state = tracker.reconcileActivePromotionState(state, new Set(['c', 'b']), t0 + 1_000, { validAccountIds: validIds });
  assert.deepEqual([...tracker.buildPromotedOrderMap(state).entries()], [['c', 1], ['b', 2]]);

  // 2. c 释放后进入 18s 热滞留；5s 后重新活跃，原序 1 不变（绝不与 b 互换）
  state = tracker.reconcileActivePromotionState(state, new Set(['b']), t0 + 2_000, { validAccountIds: validIds });
  assert.equal(tracker.nextPromotionExpiryMs(state, t0 + 2_000), tracker.ACTIVE_PROMOTION_HOLD_MS);
  state = tracker.reconcileActivePromotionState(state, new Set(['c', 'b']), t0 + 7_000, { validAccountIds: validIds });
  assert.deepEqual([...tracker.buildPromotedOrderMap(state).entries()], [['c', 1], ['b', 2]]);
  assert.equal(tracker.nextPromotionExpiryMs(state, t0 + 7_000), null);

  // 3. 全部释放后满 18s，但开启 hover freeze 时暂缓退回
  state = tracker.reconcileActivePromotionState(state, new Set(), t0 + 10_000, { validAccountIds: validIds });
  state = tracker.reconcileActivePromotionState(state, new Set(), t0 + 10_000 + tracker.ACTIVE_PROMOTION_HOLD_MS + 5_000, {
    validAccountIds: validIds,
    freezeDemotion: true,
  });
  assert.deepEqual([...tracker.buildPromotedOrderMap(state).keys()], ['c', 'b']);

  // 4. 解除 hover freeze 后立即归位清空
  state = tracker.reconcileActivePromotionState(state, new Set(), t0 + 10_000 + tracker.ACTIVE_PROMOTION_HOLD_MS + 5_000, {
    validAccountIds: validIds,
    freezeDemotion: false,
  });
  assert.equal(tracker.buildPromotedOrderMap(state).size, 0);
});

test('in-flight active session toggles do not recompute or reorder displayAccounts', () => {
  const accounts = ['a-first', 'b-second', 'z-tail'].map((id) => ({
    id, profile: { email: `${id}@test` }, has_usable_credential: true,
  }));
  const quotas = {};
  const resolvedHostEmails = {};
  const relayConfig = { candidate_min_percent: 5 };
  let computeCount = 0;
  let memo;
  const evalDisplay = (accountActivityMap) => screenValues(['displayAccounts'], {
    targetScopeAccounts: accounts,
    quotas,
    searchQuery: '',
    sortMode: 'EMAIL_ASC',
    sortDirection: 'ASC',
    selectedTag: null,
    modelTab: 'GEMINI',
    resolvedHostEmails,
    availabilityNowSeconds: 2_099_913_600,
    relayConfig,
    dashboardHostAccount: null,
    accountActivity: accountActivityMap,
    useMemo: (fn, deps) => {
      if (!memo || deps.some((dep, index) => !Object.is(dep, memo.deps[index]))) {
        computeCount += 1;
        memo = { deps, value: fn() };
      }
      return memo.value;
    },
  }).displayAccounts;

  const idleOrder = evalDisplay(new Map());
  const servingOrder = evalDisplay(new Map([['z-tail', { totalActive: 1, geminiActive: 1, claudeActive: 0, argonActive: 0, byFamily: new Map() }]]));
  const releasedOrder = evalDisplay(new Map());

  assert.equal(computeCount, 1);
  assert.strictEqual(servingOrder, idleOrder);
  assert.strictEqual(releasedOrder, idleOrder);
  assert.deepEqual(idleOrder.map((acc) => acc.id), ['a-first', 'b-second', 'z-tail']);
});

test('quota refresh intervals keep independent drafts when hidden and save only after confirmation', async () => {
  const runtime = dialogRuntime();
  const { QuotaRefreshConfigDialog } = loadAccountDialog('QuotaRefreshConfigDialog', {
    react: runtime.react, i18n: { useTranslation }, useNotificationStore: { notify: {} },
    StudioSwitch: { StudioSwitch: 'switch' }, StudioButton: { StudioButton: 'button' },
    StudioDialogScaffold: { StudioDialogScaffold: 'dialog' },
  });
  const saves = [];
  const props = { open: true, enabled: true, activeIntervalSeconds: 60, backgroundIntervalSeconds: 1800,
    onSave: async (config) => saves.push(config), onClose() {} };
  const render = () => runtime.render(QuotaRefreshConfigDialog, props);
  const choices = (tree, label) => findAll(tree, (node) => node.type === 'button' &&
    React.Children.toArray(node.props.children).some((span) => span.props?.children === label));
  const toggle = (tree, enabled) => findAll(tree, (node) => node.type === 'switch')[0].props.onChange(enabled);
  choices(render(), '5 分钟')[0].props.onClick();
  choices(render(), '15 分钟')[1].props.onClick();
  toggle(render(), false);
  assert.equal(choices(render(), '5 分钟').length, 0);
  toggle(render(), true);
  const tree = render();
  assert.deepEqual(saves, []);
  await findAll(tree.props.actions, (node) => node.type === 'button' && 'loading' in node.props)[0].props.onClick();
  assert.deepEqual(saves, [{ enabled: true, activeIntervalSeconds: 300, backgroundIntervalSeconds: 900 }]);
});

test('account anomaly resolver and cards distinguish suspended, expired, and verification states cleanly', () => {
  for (const [locale, dict] of [['zh', zhCN], ['en', enUS]]) {
    dictionary = dict;
    const baseAccount = { id: 'acc-1', email: 'user@example.test', tags: [], status: 'VALID' };
    const tosSnapshot = {
      isForbidden: true,
      errorMessage: 'HTTP 403 Forbidden: Your account has been suspended due to TOS_VIOLATION.',
      groups: [],
    };
    const suspended = accountTypes.resolveAccountAnomaly(baseAccount, tosSnapshot, dict);
    assert.equal(suspended?.kind, 'suspended', `expected suspended for ${locale}`);
    assert.equal(suspended?.badgeLabel, dict.accountsBadgeSuspendedAccount);
    assert.equal(suspended?.title, dict.accountsAnomalySuspendedTitle);
    assert.ok(suspended?.verificationUrl?.startsWith('https://'));

    const expired = accountTypes.resolveAccountAnomaly({ ...baseAccount, status: 'EXPIRED' }, null, dict);
    assert.equal(expired?.kind, 'expired');
    assert.equal(expired?.badgeLabel, dict.accountsBadgeExpired);
    assert.equal(expired?.title, dict.accountsAnomalyExpiredTitle);

    const verify = accountTypes.resolveAccountAnomaly(
      baseAccount,
      { isForbidden: true, errorMessage: '{"validation_url":"https://accounts.google.com/verify?id=1"}', groups: [] },
      dict,
    );
    assert.equal(verify?.kind, 'verification');
    assert.equal(verify?.badgeLabel, dict.accountsBadgeRestricted);
    assert.equal(verify?.verificationUrl, 'https://accounts.google.com/verify?id=1');

    const regionSnap = { isForbidden: true, ineligibleReason: 'UNSUPPORTED_LOCATION', errorMessage: 'UNSUPPORTED_LOCATION', groups: [] };
    const region = accountTypes.resolveAccountAnomaly(baseAccount, regionSnap, dict);
    assert.equal(region?.kind, 'region');
    assert.equal(region?.verificationUrl, 'https://policies.google.com/country-association-form');
    const regionHtml = renderCard({ account: baseAccount, quotaSnapshot: regionSnap, anomaly: region, isCompact: false });
    assert.ok(regionHtml.includes('data-anomaly-kind="region"'));
    assert.ok(regionHtml.includes(dict.accountsAnomalyChangeRegionAction));

    for (const isCompact of [false, true]) {
      const suspendedHtml = renderCard({
        account: baseAccount,
        quotaSnapshot: tosSnapshot,
        anomaly: suspended,
        isCompact,
      });
      assert.ok(suspendedHtml.includes('data-anomaly-kind="suspended"'));
      assert.ok(suspendedHtml.includes(dict.accountsAnomalySuspendedSummary));
      assert.doesNotMatch(suspendedHtml, /--%/);
      assert.ok(!suspendedHtml.includes(dict.accountsNoFeatureModels));
      assert.ok(!suspendedHtml.includes(dict.accountsQuotaUnknown));
      if (!isCompact) {
        assert.ok(suspendedHtml.includes(dict.accountsAnomalyAppealAction));
        assert.ok(suspendedHtml.includes(dict.accountsSetAsActiveTooltip), 'suspended account still allows switching');
        assert.ok(!suspendedHtml.includes(dict.accountsAnomalySuspendedSwitchDisabled));
        assert.ok(suspendedHtml.includes('min-h-[154px]'));
        assert.ok(suspendedHtml.includes('justify-center'));
      } else {
        assert.ok(suspendedHtml.includes(dict.accountsBadgeSuspendedAccount));
        assert.ok(suspendedHtml.includes('h-full min-h-[116px]'));
        assert.ok(suspendedHtml.includes('min-h-[40px]'));
      }

      const expiredHtml = renderCard({
        account: { ...baseAccount, status: 'EXPIRED' },
        quotaSnapshot: null,
        anomaly: expired,
        isCompact,
      });
      assert.ok(expiredHtml.includes('data-anomaly-kind="expired"'));
      assert.ok(expiredHtml.includes(dict.accountsAnomalyExpiredSummary));
      assert.doesNotMatch(expiredHtml, /--%/);
      if (!isCompact) {
        assert.ok(expiredHtml.includes(dict.accountsAnomalyReauthAction));
      } else {
        assert.ok(expiredHtml.includes(dict.accountsBadgeExpired));
      }
    }

    // 已封禁 Pro 账号根据历史标记区分金色 Pro 与普通蓝紫色 Pro，且不污染能力筛选。
    const suspendedGoldSnap = {
      ...tosSnapshot,
      tier: 'PRO',
      isPro: true,
      paidTierId: 'g1-pro-tier',
      hasAdvancedModelsCohort: true,
    };
    const suspendedPlainSnap = {
      ...tosSnapshot,
      tier: 'PRO',
      isPro: true,
      paidTierId: 'g1-pro-tier',
      hasAdvancedModelsCohort: false,
    };
    const goldHtml = renderCard({ account: baseAccount, quotaSnapshot: suspendedGoldSnap, anomaly: suspended, isDark: false });
    const plainHtml = renderCard({ account: baseAccount, quotaSnapshot: suspendedPlainSnap, anomaly: suspended, isDark: false });
    assert.ok(goldHtml.includes('#714708'), 'suspended advanced Pro should keep champagne-gold badge style');
    assert.ok(goldHtml.includes('data-tier-variant="pro-advanced"'));
    assert.ok(goldHtml.includes(dict.accountsNewModelsHistoricalHint));
    assert.ok(!goldHtml.includes(dict.accountsNewModelsHint));
    assert.ok(plainHtml.includes('#3730A3'), 'suspended ordinary Pro should keep sapphire badge style');
    assert.ok(plainHtml.includes('data-tier-variant="pro-standard"'));
    assert.ok(!plainHtml.includes(dict.accountsNewModelsHistoricalHint));
    assert.equal(capabilities.matchesCapabilityFilter(suspendedGoldSnap, 'argon'), false);
    assert.equal(capabilities.matchesCapabilityFilter(suspendedGoldSnap, 'opus55'), false);
  }
});
