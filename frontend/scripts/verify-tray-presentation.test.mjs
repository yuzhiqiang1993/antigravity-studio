import { expect, test } from 'bun:test';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { getTrayCopy } from '../src/tray/trayTokens.ts';
import { TrayDispatchRowItem } from '../src/tray/TrayDispatchRowItem.tsx';
import { TrayUsageView } from '../src/tray/TrayUsageView.tsx';

for (const [language, date, sessions, tasks, failure] of [
  ['zh-CN', '10月23日', '2,345 个会话', '3 后台任务', '失败 (429)'],
  ['en-US', 'Oct 23', '2,345 sess', '3 Bg Tasks', 'Err 429'],
  ['zh-TW', '10月23日', '2,345 個對話', '3 背景任務', '失敗 (429)'],
  ['ja', '10月23日', '2,345 セッション', 'バックグラウンド 3 件', '失敗 (429)'],
  ['ko', '10월 23일', '세션 2,345개', '백그라운드 3개', '실패 (429)'],
]) {
  test(`托盘用量和调度保留短标签、日期和数值精度 (${language})`, () => {
    const copy = getTrayCopy(language);
    const usage = renderToStaticMarkup(createElement(TrayUsageView, {
      copy, timeRange: '7d', isDark: false, loadFailed: false, onTimeRangeChange() {},
      stats: {
        total_conversations: 2345, total_calls: 12345, estimated_cost_usd: 1.25, cny_rate: 7.2,
        daily_buckets: [{ date: '2026-10-23', total_tokens: 5678 }],
      },
    }));
    for (const text of [date, sessions, '12.3K', '¥9.00', '$1.25']) expect(usage).toContain(text);

    const row = (status) => renderToStaticMarkup(createElement(TrayDispatchRowItem, {
      copy, isExpanded: false, isDark: false, onToggle() {},
      dispatch: { source: 'Antigravity IDE', durationMs: 1250, timeStr: '13:46:52', ...status },
    }));
    const pending = row({ isPending: true, actionKind: 'background_task', backgroundTaskCount: 3,
      statusText: copy.t('activityBackgroundTaskCount', { count: 3 }) });
    expect(pending).toContain(`>${tasks}<`);
    const error = row({ statusTone: 'error', statusText: 'HTTP (429)' });
    expect(error).toContain(`>${failure}<`);
    expect(error).toContain('HTTP (429) · 1.25s');
    expect(error).toContain(copy.s.modelsRouteRequested);
  });
}
