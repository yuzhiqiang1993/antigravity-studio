import { test, expect, mock } from 'bun:test';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { NodeCheckResults, nodeResultGroup } from '../src/screens/Settings/dialogs/NodeCheckResults.tsx';
import { useNodeCheckStore } from '../src/stores/useNodeCheckStore.ts';
import { useThemeStore } from '../src/stores/useThemeStore.ts';

mock.module('../src/components/ui/StudioDialogScaffold.tsx', () => ({
  StudioDialogScaffold: ({ children, actions }) => createElement('div', null, children, actions),
}));
const { NodeCheckDialog } = await import('../src/screens/Settings/dialogs/NodeCheckDialog.tsx');
const { NodeCheckCard } = await import('../src/screens/Settings/components/NodeCheckCard.tsx');

const result = (status, extra = {}) => ({
  provider: 'Fixture provider', name: 'Fixture node', protocol: 'trojan', region: '',
  exit_group: '', exit_changed: false, compatibility: false, status, rank: 0, latency_ms: 120,
  success: 0, worst_ms: 0, mean_ms: 0, bytes_per_sec: 0, transfers: 0, ...extra,
});
const snapshot = (results) => ({
  run_id: 1, revision: 1, stage: 'completed', total: results.length,
  completed: results.length, skipped: 56, notices: 2, qualified: 1, error: '', results,
});

function render(results, language = 'zh-CN') {
  const initial = useThemeStore.getInitialState();
  const previous = initial.language;
  initial.language = language;
  try {
    return renderToStaticMarkup(createElement(NodeCheckResults, { snapshot: snapshot(results) }));
  } finally {
    initial.language = previous;
  }
}

test('unmeasured, rate-limited and excluded nodes are not counted as measured failures', () => {
  for (const status of ['candidate', 'region_unknown', 'region_limited', 'deferred', 'rate_limited', 'busy', '']) {
    expect(nodeResultGroup(status)).toBe('pending');
  }
  expect(nodeResultGroup('unsupported')).toBe('region');
  expect(nodeResultGroup('unsupported_protocol')).toBe('unsupported');
  expect(nodeResultGroup('kernel')).toBe('component');
  for (const status of ['unreachable', 'unstable', 'transfer', 'certificate']) {
    expect(nodeResultGroup(status)).toBe('failed');
  }
});

test('mixed result summary counts only actual failures and explains deep retest outcomes first', () => {
  const results = [
    ...Array.from({ length: 81 }, () => result('unsupported_protocol')),
    result('kernel'), result('region_unknown'), result('deferred'), result('rate_limited'),
    result('unreachable'),
    result('transfer', { name: 'Only screened candidate', success: 10, worst_ms: 238, transfers: 1 }),
  ];
  const html = render(results);
  expect(html).toContain('实测未通过 2');
  expect(html).toContain('待确认 / 待复测 3');
  expect(html).toContain('暂不支持检测 81');
  expect(html).toContain('检测组件异常 1');
  expect(html).toContain('全部检测明细 · 87');
  expect(html).toContain('连续请求 10/10 成功');
  expect(html).toContain('完整传输 1/2');
  expect(html.indexOf('Only screened candidate')).toBeLessThan(html.indexOf('协议参数暂不支持检测'));
  expect(html).not.toContain('未通过 84');
});

test('English summaries preserve pending states and keep unsupported advice out of every row', () => {
  const html = render([result('certificate'), result('region_limited'), result('unsupported_protocol')], 'en-US');
  expect(html).toContain('Measured failures 1');
  expect(html).toContain('Needs confirmation / retest 1');
  expect(html).toContain('TLS certificate validation failed');
  expect(html).toContain('Protocol options not yet supported');
  expect(html).not.toContain('Check another route or use');
});


test('standard TLS compatibility is explained without being classified as unsupported', () => {
  const html = render([result('passed', { compatibility: true, rank: 1, success: 10, transfers: 2 })]);
  expect(html).toContain('复测通过 1');
  expect(html).toContain('采用标准 TLS，保持证书校验，未复现客户端指纹。');
  expect(html).toContain('标准 TLS 兼容检测');
  expect(html).not.toContain('协议参数暂不支持检测');
});

test('waiting sessions can be cancelled or left in the background and the card opens progress', () => {
  const initial = useNodeCheckStore.getInitialState();
  const previous = initial.snapshot;
  initial.snapshot = { ...snapshot([]), stage: 'waiting' };
  try {
    const dialog = renderToStaticMarkup(createElement(NodeCheckDialog, { onDismiss() {} }));
    expect(dialog).toContain('等待在途会话结束');
    expect(dialog).toContain('取消检测');
    expect(dialog).toContain('后台运行');
    expect(dialog).not.toContain('重新体检');
    const card = renderToStaticMarkup(createElement(NodeCheckCard));
    expect(card).toContain('查看检测进度');
  } finally {
    initial.snapshot = previous;
  }
});
