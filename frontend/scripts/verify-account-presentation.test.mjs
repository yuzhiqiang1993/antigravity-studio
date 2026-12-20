import { test, expect } from 'bun:test';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { collectInactiveWakeAccountIds, wakeWindowStatuses } from '../src/domain/quota/wakeWindows.ts';
import { relayAccountPercents } from '../src/domain/quota/accountPoolRelayLogic.ts';
import { calculatePoolQuotaSummaries, formatPoolCapacityPercent } from '../src/domain/quota/poolQuotaAggregator.ts';
import { buildAccountQuotaDisplay } from '../src/tray/trayDispatchHelpers.tsx';
import { ZH_DICT } from '../src/i18n/lookup.ts';
import { AccountCardItem } from '../src/screens/Accounts/components/AccountCardItem.tsx';
import { RingQuotaMatrixBlock } from '../src/screens/Accounts/cards/AccountQuotaViews.tsx';
import { useToolbarState } from '../src/screens/Accounts/components/AccountsTopBar.tsx';

test('账号排序提示显示当前方向和反转后的方向', () => {
  function SortHint({ direction }) {
    return useToolbarState({ sortMode: 'EMAIL_ASC', direction, modelTab: 'GEMINI' }).reverseTooltip;
  }
  expect(renderToStaticMarkup(createElement(SortHint, { direction: 'ASC' }))).toContain('升序 → 降序');
  expect(renderToStaticMarkup(createElement(SortHint, { direction: 'DESC' }))).toContain('降序 → 升序');
});

test('5 小时额度受周额度限制时显示剩余时间，缺失重置时间时不显示空括号', () => {
  const fiveHour = { id: 'f', window: '5h', remainingFraction: 1 };
  function render(resetTimeEpochSeconds) {
    const weekly = { id: 'w', window: 'weekly', remainingFraction: 0, resetTimeEpochSeconds };
    return renderToStaticMarkup(createElement(RingQuotaMatrixBlock, {
      modelTab: 'GEMINI', availability: { state: 'unavailable', reason: 'exhausted' },
      hasQuotaGroup: true, fiveHour, weekly,
    }));
  }
  const reset = Math.floor(Date.now() / 1000) + 26 * 3600 + 1800;
  expect(render(reset)).toContain('待周重置 (1 天 2 小时)');
  expect(render(undefined)).not.toContain('待周重置 ()');
});

test('候选、池汇总和托盘同时读取分组及模型中分开的真实额度窗口', () => {
  const account = { id: 'a', has_usable_credential: true };
  const five = { id: 'five', family: 'gemini', window: '5h', remainingFraction: 0.8 };
  const weekly = { id: 'week', family: 'gemini', window: 'weekly', remainingFraction: 0 };
  const group = { family: 'gemini', buckets: [five] };
  const copy = { dispatch: { fiveHourPrefix: '5h', weeklyPrefix: '周' } };
  for (const snapshot of [
    { groups: [group, { family: 'gemini', buckets: [weekly] }] },
    { groups: [group], models: [weekly, { ...five, remainingFraction: 0.01 }] },
  ]) {
    expect(relayAccountPercents(snapshot).gemini).toBe(0);
    const [summary] = calculatePoolQuotaSummaries([account], { a: snapshot }, new Set());
    expect(summary.fiveHour.overallPercentage).toBe(80);
    expect(summary.weekly.overallPercentage).toBe(0);
    expect(summary.effectiveCapacity.overallPercentage).toBe(0);
    expect(buildAccountQuotaDisplay(account, snapshot, copy).text).toBe('5h 80% · 周 0%');
  }
});

test('唤醒筛选和倒计时共用未过期的真实 5h 桶，托盘仍保留正余量整数显示', () => {
  const acc = { id: 'a', has_usable_credential: true };
  const now = 100;
  const buckets = [
    { id: 'week', window: 'weekly', remainingFraction: 0.8, resetTimeEpochSeconds: 800 },
    { id: 'past', window: '5h', remainingFraction: 0.0001, resetTimeEpochSeconds: now },
    { id: 'off', window: '5h', remainingFraction: 0, resetTimeEpochSeconds: 340, disabled: true },
  ];
  const snap = { groups: [{ family: 'gemini', buckets }] };
  const flags = { wakeGemini: true, wakeClaude: false, nowEpochSeconds: now };
  const status = () => wakeWindowStatuses(acc, snap, now, key => ZH_DICT[key], false).gemini;
  expect(status().tone).toBe('inactive');
  expect(collectInactiveWakeAccountIds([acc], { a: snap }, flags)).toEqual(['a']);
  const next = { groups: [{ family: 'gemini', buckets: [
    ...buckets,
    { id: 'large', window: '5h', remainingFraction: 0.7, resetTimeEpochSeconds: 220 },
    { id: 'small', window: '5h', remainingFraction: 0.15, resetTimeEpochSeconds: 700 },
  ] }] };
  expect(wakeWindowStatuses(acc, next, now, key => ZH_DICT[key], false).gemini.text).toBe('5H · 10m');
  expect(collectInactiveWakeAccountIds([acc], { a: next }, flags)).toEqual([]);
  const copy = { dispatch: { fiveHourPrefix: '5h', weeklyPrefix: '周' } };
  expect(buildAccountQuotaDisplay(acc, next, copy).text).toBe('5h 1% · 周 80%');
});

test('账号徽标仅统计当前模型组正在工作的会话，同一粘性会话只计一次', () => {
  const sticky = { group: 'gemini', session_id: 's', routing_strategy: 'STICKY_SESSION', phase: 'THINKING' };
  const activeSessions = [
    sticky, { ...sticky }, { ...sticky, session_id: 'retiring', is_retiring: true },
    { ...sticky, session_id: 'other', group: 'claude', routing_strategy: 'SWRR' },
  ];
  const render = (modelTab) => renderToStaticMarkup(createElement(AccountCardItem, {
    acc: { id: 'a', profile: { email: 'a@example.invalid' }, status: 'ACTIVE', has_usable_credential: true },
    modelTab, activeSessions, isActivelyServing: true, isGeminiActive: true, isClaudeActive: true,
    handlers: {}, s: ZH_DICT,
  }));
  const gemini = render('GEMINI');
  expect(gemini).toContain('1 个会话');
  expect(gemini).not.toContain('均衡池');
  const claude = render('CLAUDE');
  expect(claude).toContain('均衡池');
  expect(claude).not.toContain('个会话');
});

test('号池额度按 Pro=1x、Ultra 5x=5x、Ultra 20x=20x 加权计算并输出等效容量', () => {
  const pro = { id: 'pro', profile: { tier: 'PRO' }, has_usable_credential: true };
  const ultraAutoLite = { id: 'ultra', profile: { tier: 'ULTRA' }, has_usable_credential: true };
  const quotas = {
    pro: {
      paidTierId: 'g1-pro-tier',
      groups: [{
        family: 'gemini',
        buckets: [
          { id: 'f', family: 'gemini', window: '5h', remainingFraction: 0.2254 },
          { id: 'w', family: 'gemini', window: 'weekly', remainingFraction: 0.0424 },
        ],
      }],
    },
    ultra: {
      paidTierId: 'g1-ultra-lite-tier',
      groups: [{
        family: 'gemini',
        buckets: [
          { id: 'f', family: 'gemini', window: '5h', remainingFraction: 0.913 },
          { id: 'w', family: 'gemini', window: 'weekly', remainingFraction: 0.8722 },
        ],
      }],
    },
  };

  const [as5x] = calculatePoolQuotaSummaries([pro, ultraAutoLite], quotas, new Set());
  expect(as5x.fiveHour.validAccounts).toBe(2);
  expect(as5x.fiveHour.totalWeight).toBe(6);
  expect(as5x.fiveHour.overallPercentage).toBe(79.84);
  expect(as5x.weekly.totalWeight).toBe(6);
  expect(as5x.weekly.overallPercentage).toBe(73.39);

  const [as20x] = calculatePoolQuotaSummaries([pro, { ...ultraAutoLite, ultra_tier: '20x' }], quotas, new Set());
  expect(as20x.fiveHour.validAccounts).toBe(2);
  expect(as20x.fiveHour.totalWeight).toBe(21);
  expect(as20x.fiveHour.overallPercentage).toBe(88.03);
  expect(as20x.effectiveFiveHour.overallPercentage).toBe(88.03);
  expect(as20x.weekly.totalWeight).toBe(21);
  expect(as20x.weekly.overallPercentage).toBe(83.27);
  expect(as20x.tierBreakdown).toEqual({ ultra20x: 1, ultra5x: 0, pro: 1, enterprise: 0, free: 0 });
});

test('周耗尽锁死 5h、Free 0.25x 仅周窗口、阈值受限与凭据/Claude 过滤均按真实口径统计', () => {
  const nowSec = 1_700_000_000;
  const accounts = [
    { id: 'u20', profile: { email: 'u20@test.dev', tier: 'ULTRA' }, has_usable_credential: true },
    { id: 'pro-low', profile: { email: 'pro-low@test.dev', tier: 'PRO' }, claude_status: 'RESTRICTED', has_usable_credential: true },
    { id: 'free', profile: { email: 'free@test.dev', tier: 'FREE' }, has_usable_credential: true },
    { id: 'no-cred', profile: { email: 'nocred@test.dev', tier: 'PRO' }, has_usable_credential: false },
  ];
  const quotas = {
    u20: {
      paidTierId: 'g1-ultra-tier',
      groups: [
        {
          family: 'gemini',
          buckets: [
            { id: 'g5', family: 'gemini', window: '5h', remainingFraction: 1, resetTimeEpochSeconds: nowSec + 3600 },
            { id: 'gw', family: 'gemini', window: 'weekly', remainingFraction: 0, resetTimeEpochSeconds: nowSec + 7200 },
          ],
        },
        {
          family: 'claude',
          buckets: [
            { id: 'c5', family: 'claude', window: '5h', remainingFraction: 0.5, resetTimeEpochSeconds: nowSec + 1800 },
            { id: 'cw', family: 'claude', window: 'weekly', remainingFraction: 0.8 },
          ],
        },
      ],
    },
    'pro-low': {
      paidTierId: 'g1-pro-tier',
      groups: [
        {
          family: 'gemini',
          buckets: [
            { id: 'g5', family: 'gemini', window: '5h', remainingFraction: 0.04, resetTimeEpochSeconds: nowSec + 1200 },
            { id: 'gw', family: 'gemini', window: 'weekly', remainingFraction: 0.5 },
          ],
        },
        {
          family: 'claude',
          buckets: [{ id: 'c5', family: 'claude', window: '5h', remainingFraction: 1 }],
        },
      ],
    },
    free: {
      paidTierId: 'free-tier',
      groups: [{
        family: 'gemini',
        buckets: [{ id: 'gw', family: 'gemini', window: 'weekly', remainingFraction: 0.8 }],
      }],
    },
    'no-cred': {
      paidTierId: 'g1-pro-tier',
      groups: [{
        family: 'gemini',
        buckets: [
          { id: 'g5', family: 'gemini', window: '5h', remainingFraction: 1 },
          { id: 'gw', family: 'gemini', window: 'weekly', remainingFraction: 1 },
        ],
      }],
    },
  };

  const summaries = calculatePoolQuotaSummaries(accounts, quotas, new Set(), {
    candidateMinPercent: 5,
    nowEpochSeconds: nowSec,
  });
  const gemini = summaries.find((s) => s.family === 'gemini');
  const claude = summaries.find((s) => s.family === 'claude');

  // no-cred 被排除；Gemini 共 3 个入池账号（u20=20, pro-low=1, free=0.25）
  expect(gemini.totalPoolMembers).toBe(3);
  expect(gemini.schedulableMembers).toBe(1); // 仅 free 高于 5% 阈值
  expect(gemini.tierBreakdown).toEqual({ ultra20x: 1, ultra5x: 0, pro: 1, enterprise: 0, free: 1 });
  // 有效 5h 仅含 u20(周耗尽锁死→0) 与 pro-low(4%<=5%阈值→0)：全员受限归 0，不伪装正余量
  expect(gemini.effectiveThreshold).toBe(5);
  expect(gemini.totalCapacityPercent).toBe(2125);
  expect(gemini.schedulableCapacityPercent).toBe(2018.75);
  expect(gemini.effectiveFiveHour.validAccounts).toBe(2);
  expect(gemini.effectiveFiveHour.totalWeight).toBe(21);
  expect(gemini.effectiveFiveHour.totalCapacityPercent).toBe(1995);
  expect(gemini.effectiveFiveHour.remainingCapacityPercent).toBe(0);
  expect(gemini.effectiveFiveHour.overallPercentage).toBe(0);
  expect(gemini.effectiveFiveHour.weeklyLockedAccounts).toBe(1);
  expect(gemini.effectiveFiveHour.belowThresholdAccounts).toBe(1);
  expect(gemini.effectiveFiveHour.schedulableAccounts).toBe(0);
  expect(gemini.effectiveFiveHour.earliestResetAt).toBe(nowSec + 1200);
  // 周额度扣除 5% 保留区：Free(0.25×75%=18.75) + pro-low(1×45%=45) + u20(0) => 63.75 / 2018.75 = 3.16%
  expect(gemini.weekly.totalWeight).toBe(21.25);
  expect(gemini.weekly.totalCapacityPercent).toBe(2018.75);
  expect(gemini.weekly.remainingCapacityPercent).toBe(63.75);
  expect(gemini.weekly.remainingWeight).toBe(0.64);
  expect(gemini.weekly.overallPercentage).toBe(3.16);
  // Claude 池过滤掉 RESTRICTED 的 pro-low 与 Free，只剩 u20（50%-5%=45%，分母 20×95%=1900%）
  expect(claude.totalPoolMembers).toBe(1);
  expect(claude.totalCapacityPercent).toBe(2000);
  expect(claude.schedulableCapacityPercent).toBe(1900);
  expect(claude.effectiveFiveHour.totalWeight).toBe(20);
  expect(claude.effectiveFiveHour.remainingWeight).toBe(9);
  expect(claude.effectiveFiveHour.remainingCapacityPercent).toBe(900);
  expect(claude.effectiveFiveHour.totalCapacityPercent).toBe(1900);
  expect(claude.effectiveFiveHour.overallPercentage).toBe(47.37);

  // Pro=100% 累加百分比格式化边界：满额、零、微弱正余量、接近满额及小数上限不越界
  expect(formatPoolCapacityPercent({ remainingCapacityPercent: 1970.68, totalCapacityPercent: 2300, overallPercentage: 85.68 })).toBe('1971');
  expect(formatPoolCapacityPercent({ remainingCapacityPercent: 2299.8, totalCapacityPercent: 2300, overallPercentage: 99.99 })).toBe('2299');
  expect(formatPoolCapacityPercent({ remainingCapacityPercent: 2300, totalCapacityPercent: 2300, overallPercentage: 100 })).toBe('2300');
  expect(formatPoolCapacityPercent({ remainingCapacityPercent: 23.75, totalCapacityPercent: 23.75, overallPercentage: 100 })).toBe('23.75');
  expect(formatPoolCapacityPercent({ remainingCapacityPercent: 23.5, totalCapacityPercent: 23.75, overallPercentage: 98.95 })).toBe('23');
  expect(formatPoolCapacityPercent({ remainingCapacityPercent: 0.25, totalCapacityPercent: 25, overallPercentage: 1 })).toBe('0.25');
  expect(formatPoolCapacityPercent({ remainingCapacityPercent: 0, totalCapacityPercent: 2300, overallPercentage: 0 })).toBe('0');
});

test('周低于阈值锁死 5h、扣除阈值保留区与关闭调度退化为物理容量', () => {
  const nowSec = 1_700_000_000;
  const makePro = (id) => ({ id, profile: { email: `${id}@test.dev`, tier: 'PRO' }, has_usable_credential: true });
  const makeSnap = (five, week, fiveResetOffset = 3600, weekResetOffset = 86400) => ({
    paidTierId: 'g1-pro-tier',
    groups: [{
      family: 'gemini',
      buckets: [
        { id: 'g5', family: 'gemini', window: '5h', remainingFraction: five, resetTimeEpochSeconds: nowSec + fiveResetOffset },
        { id: 'gw', family: 'gemini', window: 'weekly', remainingFraction: week, resetTimeEpochSeconds: nowSec + weekResetOffset },
      ],
    }],
  });

  const accounts = [makePro('ready1'), makePro('ready2'), makePro('weekLow'), makePro('fiveLow')];
  const quotas = {
    ready1: makeSnap(0.9344, 0.9836),
    ready2: makeSnap(0.3977, 0.8311),
    weekLow: makeSnap(1, 0.0432, 14400, 172800),
    fiveLow: makeSnap(0.0371, 0.6855, 2100, 500000),
  };

  // 开启调度（5% 阈值）：4 Pro 可调度上限 380%
  const [active] = calculatePoolQuotaSummaries(accounts, quotas, new Set(), {
    candidateMinPercent: 5,
    relayEnabled: true,
    nowEpochSeconds: nowSec,
  });
  expect(active.schedulableMembers).toBe(2);
  expect(active.schedulableCapacityPercent).toBe(380);
  // 5h 净可调度：(93.44-5) + (39.77-5) = 123.21 / 380 = 32.42%
  expect(active.effectiveFiveHour.remainingCapacityPercent).toBe(123.21);
  expect(active.effectiveFiveHour.totalCapacityPercent).toBe(380);
  expect(active.effectiveFiveHour.overallPercentage).toBe(32.42);
  expect(active.effectiveFiveHour.weeklyLockedAccounts).toBe(1);
  expect(active.effectiveFiveHour.belowThresholdAccounts).toBe(1);
  expect(active.effectiveFiveHour.schedulableAccounts).toBe(2);
  expect(active.effectiveFiveHour.earliestResetAt).toBe(nowSec + 2100);
  // 周净可调度：(98.36-5) + (83.11-5) + (68.55-5) = 235.02 / 380 = 61.85%（fiveLow 周仍计入，weekLow 归 0）
  expect(active.weekly.remainingCapacityPercent).toBe(235.02);
  expect(active.weekly.totalCapacityPercent).toBe(380);
  expect(active.weekly.belowThresholdAccounts).toBe(1);
  expect(active.weekly.earliestResetAt).toBe(nowSec + 172800);
  // 成员状态：weekLow 标 weekly_locked 且有效 5h 归 0；fiveLow 标 below_threshold
  expect(active.members.find((m) => m.accountId === 'weekLow').status).toBe('weekly_locked');
  expect(active.members.find((m) => m.accountId === 'weekLow').effectiveFiveHourPercent).toBe(0);
  expect(active.members.find((m) => m.accountId === 'fiveLow').status).toBe('below_threshold');

  // 关闭调度：阈值不生效，退化为物理容量 400%，weekLow(4.32%) 不锁死 5h
  const [paused] = calculatePoolQuotaSummaries(accounts, quotas, new Set(), {
    candidateMinPercent: 5,
    relayEnabled: false,
    nowEpochSeconds: nowSec,
  });
  expect(paused.effectiveThreshold).toBe(0);
  expect(paused.schedulableCapacityPercent).toBe(400);
  expect(paused.effectiveFiveHour.totalCapacityPercent).toBe(400);
  expect(paused.effectiveFiveHour.remainingCapacityPercent).toBe(236.92);
  expect(paused.effectiveFiveHour.weeklyLockedAccounts).toBe(0);

  // 高阈值贴线（20% 阈值，单号剩 21%）：净余量 1 / 80 = 1.25%，满血仍为 100%
  const [nearFloor] = calculatePoolQuotaSummaries([makePro('edge')], { edge: makeSnap(0.21, 1) }, new Set(), {
    candidateMinPercent: 20,
    relayEnabled: true,
    nowEpochSeconds: nowSec,
  });
  expect(nearFloor.effectiveFiveHour.remainingCapacityPercent).toBe(1);
  expect(nearFloor.effectiveFiveHour.totalCapacityPercent).toBe(80);
  expect(nearFloor.effectiveFiveHour.overallPercentage).toBe(1.25);
  expect(nearFloor.weekly.remainingCapacityPercent).toBe(80);
  expect(nearFloor.weekly.overallPercentage).toBe(100);
});
