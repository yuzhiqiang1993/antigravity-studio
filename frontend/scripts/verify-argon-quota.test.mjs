import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import ts from 'typescript';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { argonQuotaDisplay, isArgonQuota, standardQuotaGroups } from '../src/domain/quota/argonQuota.ts';
import {
  aggregateFamilyQuota,
  calculatePoolQuotaSummaries,
  formatQuotaPercent,
  normalizedDisplayGroups,
  resolveQuotaPercent,
} from '../src/domain/quota/types.ts';
import { calculateAccountDiagnosis } from '../src/screens/Accounts/displaySorter.ts';
import { familyQuotaBuckets, lowestQuota } from '../src/domain/quota/quotaBuckets.ts';
import { relayAccountWeeklyPercentAcrossFamilies } from '../src/domain/quota/accountPoolRelayLogic.ts';

const now = 1_800_000_000;
const bucket = (id, window, percentage = 80) => ({
  id, family: 'gemini', window, percentage, remainingFraction: percentage / 100,
  resetTimeEpochSeconds: now + 3600, isExhausted: percentage === 0,
});
const standard = {
  family: 'gemini', label: 'Gemini', buckets: [bucket('gemini-5h', '5h'), bucket('gemini-weekly', 'weekly')],
};
const argon = {
  id: 'gemini-argon', family: 'gemini', label: 'Argon',
  buckets: [bucket('gemini-argon-weekly', 'weekly', 0)],
};
const enabled = bucket('gemini-4-argon-high', '5h');
const disabled = { id: 'gemini-4-argon-disabled', disabled: true, window: 'unknown' };

test('独立 weekly 不制造 5h，且与普通 Gemini 保持隔离', () => {
  const snapshot = { groups: [argon, standard], models: [enabled] };
  assert.deepEqual(argonQuotaDisplay(snapshot), { state: 'independent', weekly: argon.buckets[0] });
  assert.deepEqual(normalizedDisplayGroups(snapshot), [standard]);
  assert.equal(argon.buckets.length, 1);
  const summary = aggregateFamilyQuota('gemini', 'Gemini', [{ id: 'a' }], { a: snapshot });
  assert.equal(summary.weekly.overallPercentage, 80);
  assert.equal(summary.fiveHour.overallPercentage, 80);
  assert.equal(relayAccountWeeklyPercentAcrossFamilies(snapshot), 80);
  assert.deepEqual(calculateAccountDiagnosis(snapshot, 'gemini', now),
    calculateAccountDiagnosis({ groups: [standard] }, 'gemini', now));
});

test('紧迫分考虑实际余额，Argon 独立池不借用普通 Gemini 或模型档位的 5h', () => {
  const independent = { ...argon, buckets: [bucket('gemini-argon-weekly', 'weekly', 25)] };
  const snapshot = { groups: [standard, independent], models: [enabled] };
  const score = calculateAccountDiagnosis(snapshot, 'gemini-argon', now);
  assert.equal(score.weeklyScore, 600);
  assert.equal(score.fiveHourScore, null);
  assert.equal(score.combinedScore, 900);
  assert.equal(score.formattedFiveHourScore, '—');
  const gemini = calculateAccountDiagnosis(snapshot, 'gemini', now);
  assert.equal(gemini.weeklyScore, 1920);
  assert.equal(gemini.fiveHourScore, 80);
  assert.equal(gemini.combinedScore, 2960);
  const low = { ...independent, buckets: [{ ...independent.buckets[0], remainingFraction: .001, percentage: 0 }] };
  assert.equal(calculateAccountDiagnosis({ groups: [standard, low], models: [enabled] }, 'gemini-argon', now).weeklyScore, 2.4);
  const minimumTime = { ...independent, buckets: [{ ...independent.buckets[0], resetTimeEpochSeconds: now + 1 }] };
  assert.equal(calculateAccountDiagnosis({ groups: [minimumTime] }, 'gemini-argon', now).weeklyScore, 36000);
});

test('共享 Argon 复用 Gemini 分数，未知或禁用不伪造分数', () => {
  const snapshot = { groups: [standard], models: [enabled] };
  assert.deepEqual(calculateAccountDiagnosis(snapshot, 'gemini-argon', now), calculateAccountDiagnosis(snapshot, 'gemini', now));
  for (const value of [{ groups: [standard] }, { models: [enabled] }, { ...snapshot, models: [disabled] }]) {
    assert.equal(calculateAccountDiagnosis(value, 'gemini-argon', now).combinedScore, null);
  }
});

test('无效或过期窗口显示未知，真实耗尽显示零且不产生 NaN 分数', () => {
  for (const group of ['gemini', 'gemini-argon']) {
    for (const extra of [{ remainingFraction: NaN }, { remainingFraction: Infinity }, { remainingFraction: -.1 },
      { remainingFraction: 1.1 }, { resetTimeEpochSeconds: now }, { resetTimeEpochSeconds: undefined }]) {
      const snapshot = { groups: [{ id: group, family: 'gemini', buckets: [{ ...bucket(group + '-weekly', 'weekly'), ...extra }] }] };
      assert.equal(calculateAccountDiagnosis(snapshot, group, now).combinedScore, null);
    }
    const snapshot = { groups: [{ id: group, family: 'gemini', buckets: [bucket(group + '-weekly', 'weekly', 0)] }] };
    assert.equal(calculateAccountDiagnosis(snapshot, group, now).combinedScore, 0);
    for (const flag of ['isError', 'isForbidden']) {
      assert.equal(calculateAccountDiagnosis({ ...snapshot, [flag]: true }, group, now).combinedScore, null);
    }
  }
});

test('disabled sentinel 优先于残留额度，不显示为 0% 或可用', () => {
  const snapshot = { groups: [argon, standard], models: [enabled, disabled] };
  assert.deepEqual(argonQuotaDisplay(snapshot), { state: 'disabled' });
  assert.deepEqual(argonQuotaDisplay({ models: [{ ...enabled, disabled: true }] }), { state: 'disabled' });
  assert.deepEqual(normalizedDisplayGroups({ models: [disabled] }), []);
});

test('Ultra 无独立桶时，只在有启用模型及共享桶证据时显示共享', () => {
  assert.deepEqual(argonQuotaDisplay({ groups: [standard], models: [enabled] }), { state: 'shared' });
  assert.equal(argonQuotaDisplay({ groups: [standard], models: [] }), null);
  assert.deepEqual(argonQuotaDisplay({ models: [enabled] }), { state: 'unknown' });
  assert.deepEqual(argonQuotaDisplay({ groups: [standard], models: [{ ...enabled, window: 'weekly' }] }),
    { state: 'unknown' });
});

test('旧快照无 groups 时独立 weekly 可显示，但不混入普通族或复制为 5h', () => {
  const legacyArgon = { models: [argon.buckets[0]] };
  assert.deepEqual(argonQuotaDisplay(legacyArgon), { state: 'independent', weekly: argon.buckets[0] });
  assert.deepEqual(normalizedDisplayGroups(legacyArgon), []);
  assert.equal(aggregateFamilyQuota('gemini', 'Gemini', [{ id: 'a' }], { a: legacyArgon }), null);
  const mixed = { models: [argon.buckets[0], ...standard.buckets] };
  assert.deepEqual(normalizedDisplayGroups(mixed)[0].buckets, standard.buckets);
  assert.equal(aggregateFamilyQuota('gemini', 'Gemini', [{ id: 'a' }], { a: mixed }).weekly.overallPercentage, 80);
});

test('旧快照缺 ID 和混合桶也不会让 Argon 污染普通指标', () => {
  const mixed = { ...standard, buckets: [argon.buckets[0], ...standard.buckets] };
  assert.deepEqual(standardQuotaGroups([mixed]), [standard]);
  assert.deepEqual(standardQuotaGroups([{ ...argon, id: undefined }, standard]), [standard]);
  assert.deepEqual(argonQuotaDisplay({ groups: [mixed] }), { state: 'independent', weekly: argon.buckets[0] });
});

test('普通族和 Argon 的代表桶统一取最低实际余量，耗尽为零，平局取更早重置', () => {
  for (const family of ['gemini', 'claude', 'gemini-argon']) {
    for (const window of ['5h', 'weekly']) {
      if (family === 'gemini-argon' && window === '5h') continue;
      const high = bucket(`${family}-high`, window, 90);
      const low = bucket(`${family}-low`, window, 20);
      const earlier = { ...low, id: `${family}-earlier`, resetTimeEpochSeconds: now + 1800 };
      const exhausted = { ...high, id: `${family}-exhausted`, isExhausted: true };
      for (const chosen of [earlier, exhausted]) {
        const slots = [high, low, earlier, ...(chosen === exhausted ? [exhausted] : [])];
        const groups = slots.map((slot) => ({ id: family, family: family === 'claude' ? 'claude' : 'gemini', buckets: [slot] }));
        const snapshot = { groups };
        assert.equal(lowestQuota(slots), chosen);
        if (family === 'gemini-argon') assert.equal(argonQuotaDisplay(snapshot).weekly, chosen);
        else assert.equal(lowestQuota(familyQuotaBuckets(normalizedDisplayGroups(snapshot), family, window)), chosen);
        assert.deepEqual(calculateAccountDiagnosis(snapshot, family, now),
          calculateAccountDiagnosis({ groups: [{ ...groups[0], buckets: [chosen] }] }, family, now));
      }
    }
  }
});

test('普通 5h 跨分组同 ID 保留首项，weekly 不去重', () => {
  for (const family of ['gemini', 'claude']) {
    const first = { ...bucket(`${family}-5h`, '5h', 80), family };
    const duplicate = { ...first, remainingFraction: .01, percentage: 1 };
    const weeklyFirst = { ...first, id: `${family}-weekly`, window: 'weekly' };
    const weeklyDuplicate = { ...weeklyFirst, remainingFraction: .2, percentage: 20 };
    const groups = [{ family, buckets: [first, weeklyFirst] },
      { family, buckets: [duplicate, weeklyDuplicate] }];
    assert.deepEqual(familyQuotaBuckets(groups, family, '5h'), [first]);
    assert.deepEqual(familyQuotaBuckets([...groups].reverse(), family, '5h'), [duplicate]);
    assert.deepEqual(familyQuotaBuckets(groups, family, 'weekly'), [weeklyFirst, weeklyDuplicate]);
    const score = calculateAccountDiagnosis({ groups }, family, now);
    assert.equal(score.fiveHourScore, 80);
    assert.equal(score.weeklyScore, 480);
  }
});

test('models-only 保留全部真实窗口，unknown 不充当 5h，也不复制 weekly', () => {
  for (const family of ['gemini', 'claude']) {
    const five = { ...bucket(`${family}-5h`, '5h', 70), family };
    const weekly = { ...bucket(`${family}-weekly`, 'weekly', 40), family };
    const unknown = { ...bucket(`${family}-unknown`, 'unknown', 90), family };
    const lowerFive = { ...five, id: `${family}-lower`, percentage: 20, remainingFraction: .2 };
    for (const models of [[five], [weekly], [unknown], [unknown, five, weekly, lowerFive]]) {
      const groups = normalizedDisplayGroups({ models });
      assert.deepEqual(groups.flatMap((group) => group.buckets), models);
      for (const window of ['5h', 'weekly']) {
        assert.deepEqual(familyQuotaBuckets(groups, family, window), models.filter((model) => model.window === window));
      }
      const score = calculateAccountDiagnosis({ models }, family, now);
      assert.equal(score.fiveHourScore, models.includes(lowerFive) ? 20 : models.includes(five) ? 70 : null);
      assert.equal(score.weeklyScore, models.includes(weekly) ? 960 : null);
    }
    // 普通族缺失的窗口可从 models 补真实证据，已有分组窗口不被模型档位覆盖。
    const mixed = { groups: [{ family, buckets: [weekly] }], models: [unknown, five, { ...weekly, remainingFraction: .9 }] };
    const normalized = normalizedDisplayGroups(mixed);
    assert.deepEqual(familyQuotaBuckets(normalized, family, '5h'), [five]);
    assert.deepEqual(familyQuotaBuckets(normalized, family, 'weekly'), [weekly]);
    assert.equal(calculateAccountDiagnosis(mixed, family, now).fiveHourScore, 70);
    assert.equal(calculateAccountDiagnosis(mixed, family, now).weeklyScore, 960);
  }
});

test('池汇总分别统计独立 Argon 与共享账号，不重复计入 Gemini', () => {
  const independent = (percentage) => ({ models: [enabled], groups: [standard,
    { ...argon, buckets: [bucket('gemini-argon-weekly', 'weekly', percentage)] }] });
  const quotas = {
    a: independent(75), b: independent(100), shared: { groups: [standard], models: [enabled] },
    disabled: { ...independent(100), models: [disabled] }, excluded: independent(10),
    error: { ...independent(99), isError: true }, invalid: independent(Number.NaN),
  };
  const accounts = Object.keys(quotas).map((id) => ({ id }));
  const summaries = calculatePoolQuotaSummaries(accounts, quotas, new Set(['excluded']));
  const result = summaries.find((summary) => summary.family === 'gemini-argon');
  assert.equal(result.label, 'Argon');
  assert.deepEqual(result.weekly, { remainingSum: 175, validAccounts: 2, exhaustedAccounts: 0, overallPercentage: 87.5 });
  assert.equal(result.sharedAccounts, 1);
  assert.equal(result.fiveHour, null);
  assert.equal(result.effectiveCapacity, null);
  assert.equal(summaries.find((summary) => summary.family === 'gemini').weekly.overallPercentage, 80);
  const filtered = calculatePoolQuotaSummaries(accounts, quotas, new Set(['excluded', 'b']));
  assert.equal(filtered.find((summary) => summary.family === 'gemini-argon').weekly.overallPercentage, 75);
});

test('Argon 耗尽计为零，未知和共享池不伪造独立周额度', () => {
  const exhausted = { models: [enabled], groups: [{ ...argon,
    buckets: [{ ...bucket('gemini-argon-weekly', 'weekly', 90), isExhausted: true }] }] };
  const result = calculatePoolQuotaSummaries([{ id: 'a' }], { a: exhausted }, new Set())[0];
  assert.equal(result.weekly.overallPercentage, 0);
  assert.equal(result.weekly.exhaustedAccounts, 1);
  assert.equal(result.weekly.validAccounts, 1);
  const shared = calculatePoolQuotaSummaries([{ id: 'a' }], {
    a: { groups: [standard], models: [enabled] },
  }, new Set()).find((summary) => summary.family === 'gemini-argon');
  assert.equal(shared.weekly, null);
  assert.equal(shared.sharedAccounts, 1);
  assert.equal(calculatePoolQuotaSummaries([{ id: 'a' }], { a: { models: [enabled] } }, new Set()).length, 0);
});

// 渲染真实配额行，验证占位状态与真实耗尽的区别。
const cardSource = readFileSync(new URL('../src/screens/Accounts/cards/AccountQuotaViews.tsx', import.meta.url), 'utf8');
const cardAST = ts.createSourceFile('AccountQuotaViews.tsx', cardSource, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
let blockInitializer;
function findBlock(node) {
  if (ts.isVariableDeclaration(node) && node.name.getText(cardAST) === 'RingQuotaRow') blockInitializer = node.initializer;
  ts.forEachChild(node, findBlock);
}
findBlock(cardAST);
assert.ok(blockInitializer, 'Argon display component exists');
const blockCode = ts.transpileModule(`const Component = ${blockInitializer.getText(cardAST)};`, {
  compilerOptions: { jsx: ts.JsxEmit.React, target: ts.ScriptTarget.ESNext },
}).outputText;
const Row = new Function('React', 'useTranslation', 'quotaColorVar', 'formatQuotaPercent', 'resetDisplayText', 'useAnimatedQuotaPercentage', 'StudioCircularGauge', `${blockCode}; return Component;`)(
  React, () => ({ t: (key) => key === 'accountsQuotaUnknown' ? '额度待确认' : key, s: {} }),
  (pct) => pct <= 0 ? 'red' : 'green',
  formatQuotaPercent,
  () => ['重置倒计时', '10/30 09:53'],
  (pct) => pct,
  (props) => React.createElement('svg', { 'data-quota': props.percentage, 'data-color': props.barColor }),
);

const renderRow = (props) => renderToStaticMarkup(React.createElement(Row, {
  title: 'Argon 周配额', percentage: 77, isExhausted: false,
  isBlockedByWeekly: false, isDark: false, prominentTitle: true, ...props,
}));

test('无额度显示待确认而非 0%，不残留重置时间；有无额度使用同一高度', () => {
  for (const unavailable of [true, false]) {
    const html = renderRow({ unavailable });
    assert.match(html, /flex h-11 w-full/);
    assert.match(html, /text-\[14px\] font-bold/);
    assert.match(html, unavailable ? /data-quota="0"/ : /data-quota="77"/);
    if (unavailable) {
      assert.doesNotMatch(html, /0%/);
      assert.match(html, /额度待确认/);
      assert.match(html, /data-color="var\(--studio-text-muted, #4B5B70\)"/);
      assert.doesNotMatch(html, /重置倒计时|10\/30/);
    } else {
      assert.match(html, /77\.00%/);
      assert.match(html, /重置倒计时/);
      assert.doesNotMatch(html, /暂不可用/);
    }
  }
  const compactBodySource = readFileSync(new URL('../src/screens/Accounts/cards/AccountCompactCardBody.tsx', import.meta.url), 'utf8');
  const vmSource = readFileSync(new URL('../src/screens/Accounts/cards/useAccountCardViewModel.tsx', import.meta.url), 'utf8');
  assert.match(compactBodySource, /state\.modelTab === 'GEMINI' && hasIndependentArgon && \(/);
  assert.match(vmSource, /const argonWeekly/);
});

test('真实耗尽仍保留重置时间；共享池不显示暂不可用', () => {
  const exhausted = renderRow({ percentage: 0, isExhausted: true });
  assert.match(exhausted, /data-color="red"/);
  assert.match(exhausted, /重置倒计时/);
  assert.doesNotMatch(exhausted, /暂不可用/);
  const shared = renderRow({ descriptionOverride: '与上方 Gemini 共用配额' });
  assert.match(shared, /共用配额/);
  assert.doesNotMatch(shared, /暂不可用|重置倒计时/);
});

test('无权限证据不猜测；错误和禁止快照不展示旧 Argon 额度', () => {
  assert.equal(argonQuotaDisplay(undefined), null);
  assert.equal(argonQuotaDisplay({ models: [], groups: [] }), null);
  assert.equal(argonQuotaDisplay({ groups: [argon], isError: true }), null);
  assert.equal(argonQuotaDisplay({ models: [enabled], isForbidden: true }), null);
});

test('两位小数精度规范：真满额与真耗尽简写整数，非满非空钳制 [0.01, 99.99] 且池聚合消除二次取整', () => {
  assert.equal(formatQuotaPercent(resolveQuotaPercent({ remainingFraction: 1, percentage: 100, isExhausted: false })), '100');
  assert.equal(formatQuotaPercent(resolveQuotaPercent({ remainingFraction: 0.9999763, percentage: 100, isExhausted: false })), '99.99');
  assert.equal(formatQuotaPercent(resolveQuotaPercent({ remainingFraction: 0.9479719, percentage: 95, isExhausted: false })), '94.80');
  assert.equal(formatQuotaPercent(resolveQuotaPercent({ remainingFraction: 0.00003, percentage: 0, isExhausted: false })), '0.01');
  assert.equal(formatQuotaPercent(resolveQuotaPercent({ remainingFraction: 0, percentage: 0, isExhausted: true })), '0');

  const slot = (remainingFraction, percentage) => ({
    models: [enabled],
    groups: [standard, { ...argon, buckets: [{
      id: 'gemini-argon-weekly', family: 'gemini', window: 'weekly',
      remainingFraction, percentage, resetTimeEpochSeconds: now + 3600, isExhausted: remainingFraction <= 0,
    }] }],
  });
  const summaries = calculatePoolQuotaSummaries(
    [{ id: 'lowPos' }, { id: 'nearlyFull' }, { id: 'expired', status: 'EXPIRED' }],
    {
      lowPos: slot(0.003, 0),
      nearlyFull: slot(0.99997, 100),
      expired: slot(1, 100),
    },
    new Set()
  );
  const argonPool = summaries.find((s) => s.family === 'gemini-argon');
  assert.equal(argonPool.weekly.validAccounts, 2);
  assert.equal(argonPool.weekly.exhaustedAccounts, 0);
  assert.equal(formatQuotaPercent(argonPool.weekly.overallPercentage), '50.15');
});

test('isArgonQuota 不硬编码占位符，支持通用 argon 字根与调度组识别', () => {
  assert.equal(isArgonQuota({ id: 'MODEL_PLACEHOLDER_M418' }), false);
  assert.equal(isArgonQuota({ id: 'MODEL_PLACEHOLDER_M418', scheduling_group: 'gemini-argon' }), true);
  assert.equal(isArgonQuota({ id: 'MODEL_PLACEHOLDER_M418', family: 'gemini-argon' }), true);
  assert.equal(isArgonQuota({ id: 'gemini-5-argon-high' }), true);
  assert.equal(isArgonQuota({ id: 'gemini-3.8-flash' }), false);
});
