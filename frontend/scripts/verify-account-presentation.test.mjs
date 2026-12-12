import { test, expect } from 'bun:test';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { relayAccountPercents } from '../src/domain/quota/accountPoolRelayLogic.ts';
import { calculatePoolQuotaSummaries } from '../src/domain/quota/poolQuotaAggregator.ts';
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
