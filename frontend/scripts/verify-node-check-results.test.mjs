import { test, expect, mock } from 'bun:test';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { NodeCheckResults, nodeResultGroup } from '../src/components/network/NodeCheckResults.tsx';
import { useNodeCheckStore } from '../src/stores/useNodeCheckStore.ts';
import { useThemeStore } from '../src/stores/useThemeStore.ts';

mock.module('../src/components/ui/StudioDialogScaffold.tsx', () => ({
  StudioDialogScaffold: ({ children, actions }) => createElement('div', null, children, actions),
}));
const { NodeCheckDialog } = await import('../src/components/network/NodeCheckDialog.tsx');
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
    result('transfer', { name: 'Only screened candidate', success: 3, worst_ms: 238, transfers: 1 }),
  ];
  const html = render(results);
  expect(html).toContain('实测不可用 2');
  expect(html).toContain('待确认 3');
  expect(html).toContain('暂不支持测这类协议 81');
  expect(html).toContain('内核组件异常 1');
  expect(html).toContain('全部节点明细 · 87');
  expect(html).toContain('连测 3/3 通');
  expect(html).toContain('下载校验 1/2');
  expect(html.indexOf('Only screened candidate')).toBeLessThan(html.indexOf('协议参数暂不支持检测'));
  expect(html).not.toContain('实测不可用 84');
});

test('English summaries preserve pending states and keep unsupported advice out of every row', () => {
  const html = render([result('certificate'), result('region_limited'), result('unsupported_protocol')], 'en-US');
  expect(html).toContain('Measured failures 1');
  expect(html).toContain('Needs confirmation 1');
  expect(html).toContain('TLS certificate validation failed');
  expect(html).toContain('Protocol options not yet supported');
  expect(html).not.toContain('Check another route or use');
});

test('standard TLS compatibility is explained without being classified as unsupported', () => {
  const html = render([result('passed', { compatibility: true, rank: 1, success: 3, transfers: 2 })]);
  expect(html).toContain('稳定可用 1');
  expect(html).toContain('采用标准 TLS，保持证书校验，未复现客户端指纹。');
  expect(html).toContain('标准 TLS 兼容检测');
  expect(html).not.toContain('协议参数暂不支持检测');
});

test('waiting sessions and live active nodes render step progress and recent feed clearly', () => {
  const initial = useNodeCheckStore.getInitialState();
  const previous = initial.snapshot;
  initial.snapshot = {
    ...snapshot([]),
    stage: 'waiting',
    total: 10,
    completed: 3,
    active: [{ provider: 'SubA', name: 'JP-01', protocol: 'trojan', region: 'JP', step: 'requests', current: 2, total: 3, latency_ms: 158 }],
    recent: [result('unsupported', { provider: 'SubA', name: 'HK-02', region: 'HK', latency_ms: 68 })],
  };
  try {
    const dialog = renderToStaticMarkup(createElement(NodeCheckDialog, { onDismiss() {} }));
    expect(dialog).toContain('等当前对话结束再测速');
    expect(dialog).toContain('停止筛选');
    expect(dialog).toContain('转到后台');
    expect(dialog).toContain('JP-01');
    expect(dialog).toContain('连测 2/3 · 158 ms');
    expect(dialog).toContain('HK-02');
    expect(dialog).toContain('不在官方支持地区');
    expect(dialog).not.toContain('重新筛选');
    const card = renderToStaticMarkup(createElement(NodeCheckCard));
    expect(card).toContain('查看进度');
    expect(card).toContain('正测：JP-01');
  } finally {
    initial.snapshot = previous;
  }
});

test('completed report stays directly readable on card and survives cancelling a follow-up check', () => {
  const completed = snapshot([
    result('passed', { name: 'JP-Primary', region: 'JP', rank: 1, success: 10, transfers: 2, worst_ms: 165, bytes_per_sec: 8_388_608 }),
    result('unreachable', { name: 'SG-Down', region: 'SG' }),
  ]);
  completed.checked_at = Date.now();
  const prevState = useNodeCheckStore.getState();
  const initial = useNodeCheckStore.getInitialState();
  const prevInitial = {
    snapshot: initial.snapshot,
    lastCompletedSnapshot: initial.lastCompletedSnapshot,
    dialogView: initial.dialogView,
  };
  const syncServerSnapshot = () => {
    const live = useNodeCheckStore.getState();
    initial.snapshot = live.snapshot;
    initial.lastCompletedSnapshot = live.lastCompletedSnapshot;
    initial.dialogView = live.dialogView;
  };
  try {
    useNodeCheckStore.setState({
      snapshot: { ...completed, run_id: 1, revision: 1 },
      lastCompletedSnapshot: null,
      dialogOpen: false,
      dialogView: 'setup',
    });
    useNodeCheckStore.getState().apply({ ...completed, run_id: 2, revision: 1 });
    useNodeCheckStore.getState().openDialog('results');
    syncServerSnapshot();

    const card = renderToStaticMarkup(createElement(NodeCheckCard));
    expect(card).toContain('JP-Primary');
    expect(card).toContain('查看明细');
    expect(card).toContain('重新筛选');

    // 新任务取消后，仍然能直接看到上一次完整筛选结果，而不必重跑。
    useNodeCheckStore.getState().apply({ ...snapshot([]), run_id: 3, revision: 1, stage: 'cancelled' });
    syncServerSnapshot();
    const dialogAfterCancel = renderToStaticMarkup(createElement(NodeCheckDialog, { onDismiss() {} }));
    expect(dialogAfterCancel).toContain('JP-Primary');
    expect(dialogAfterCancel).toContain('筛选结果');
    expect(dialogAfterCancel).toContain('重新筛选');

    // 切去重新筛选后，依然有返回上次结果的入口。
    useNodeCheckStore.getState().setDialogView('setup');
    syncServerSnapshot();
    const setupWithHistory = renderToStaticMarkup(createElement(NodeCheckDialog, { onDismiss() {} }));
    expect(setupWithHistory).toContain('返回上次结果');
  } finally {
    useNodeCheckStore.setState(prevState, true);
    initial.snapshot = prevInitial.snapshot;
    initial.lastCompletedSnapshot = prevInitial.lastCompletedSnapshot;
    initial.dialogView = prevInitial.dialogView;
  }
});

test('ranking list orders all passed nodes beyond top 3 and surfaces extra count on card', () => {
  const results = [
    result('passed', { name: 'JP-Fast', region: 'JP', exit_group: 'E01', rank: 1, success: 10, transfers: 2, mean_ms: 112, worst_ms: 145, bytes_per_sec: 10_485_760 }),
    result('passed', { name: 'SG-Backup', region: 'SG', exit_group: 'E02', rank: 2, success: 10, transfers: 2, mean_ms: 130, worst_ms: 170, bytes_per_sec: 8_388_608 }),
    result('passed', { name: 'US-Backup', region: 'US', exit_group: 'E03', rank: 3, success: 10, transfers: 2, mean_ms: 168, worst_ms: 210, bytes_per_sec: 6_291_456 }),
    result('passed', { name: 'TW-Fourth', region: 'TW', exit_group: 'E04', rank: 0, success: 10, transfers: 2, mean_ms: 195, worst_ms: 260, bytes_per_sec: 5_242_880 }),
    result('unreachable', { name: 'HK-Down', region: 'HK' }),
  ];
  const html = render(results);
  expect(html).toContain('可用节点排名 · 4');
  expect(html).toContain('#1');
  expect(html).toContain('#2');
  expect(html).toContain('#3');
  expect(html).toContain('#4');
  expect(html).toContain('平均 112 ms');
  expect(html.indexOf('JP-Fast')).toBeLessThan(html.indexOf('SG-Backup'));
  expect(html.indexOf('SG-Backup')).toBeLessThan(html.indexOf('US-Backup'));
  expect(html.indexOf('US-Backup')).toBeLessThan(html.indexOf('TW-Fourth'));

  const initial = useNodeCheckStore.getInitialState();
  const prevSnapshot = initial.snapshot;
  const prevLast = initial.lastCompletedSnapshot;
  initial.snapshot = snapshot(results);
  initial.lastCompletedSnapshot = snapshot(results);
  try {
    const card = renderToStaticMarkup(createElement(NodeCheckCard));
    expect(card).toContain('#1 推荐主力');
    expect(card).toContain('还有 1 个可用节点，点击查看完整排名');
  } finally {
    initial.snapshot = prevSnapshot;
    initial.lastCompletedSnapshot = prevLast;
  }
});
