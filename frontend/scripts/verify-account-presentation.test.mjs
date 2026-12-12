import { test, expect } from 'bun:test';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { useToolbarState } from '../src/screens/Accounts/components/AccountsTopBar.tsx';

test('账号排序提示显示当前方向和反转后的方向', () => {
  function SortHint({ direction }) {
    return useToolbarState({ sortMode: 'EMAIL_ASC', direction, modelTab: 'GEMINI' }).reverseTooltip;
  }
  expect(renderToStaticMarkup(createElement(SortHint, { direction: 'ASC' }))).toContain('升序 → 降序');
  expect(renderToStaticMarkup(createElement(SortHint, { direction: 'DESC' }))).toContain('降序 → 升序');
});
