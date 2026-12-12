import { test, expect } from 'bun:test';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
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
      groups: [{ family: 'gemini', buckets: [fiveHour, weekly] }],
    }));
  }
  const reset = Math.floor(Date.now() / 1000) + 26 * 3600 + 1800;
  expect(render(reset)).toContain('待周重置 (1 天 2 小时)');
  expect(render(undefined)).not.toContain('待周重置 ()');
});
