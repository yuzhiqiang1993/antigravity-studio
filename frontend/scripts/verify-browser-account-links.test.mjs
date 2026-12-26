import assert from 'node:assert/strict';
import { afterEach, spyOn, test } from 'bun:test';
import React, { act } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { createHookRenderer } from './react-hook-harness.mjs';
import { AccountsScreen } from '../src/screens/Accounts/AccountsScreen';
import * as accountModel from '../src/screens/Accounts/hooks/useAccountsScreenModel';
import { BrowserProfilesDialog } from '../src/components/browser/BrowserProfilesDialog';
import { useUsageStore } from '../src/stores/useUsageStore';
import { AccountCardActionsCluster } from '../src/screens/Accounts/cards/AccountCardActionsCluster';
import { AccountCardMenu } from '../src/screens/Accounts/cards/AccountCardMenu';
import { AccountQuickLinksDialog } from '../src/screens/Accounts/dialogs/AccountQuickLinksDialog';
import { AddAccountModal } from '../src/screens/Accounts/dialogs/AddAccountModal';
import { AccountAnomalyDialog } from '../src/screens/Accounts/dialogs/AccountAnomalyDialog';
import { DebugResponseInspector } from '../src/screens/Accounts/dialogs/DebugResponseInspector';
import { CopyLinkButton, ExternalLinkActions } from '../src/components/browser/ExternalLinkActions';
import { BrowserTargetPicker } from '../src/components/browser/BrowserTargetPicker';
import { BrowserLoginWarningBanner } from '../src/components/browser/BrowserCustomProxyFields';
import { useBrowserProfileStore } from '../src/stores/useBrowserProfileStore';
import { usePrivacyStore } from '../src/stores/usePrivacyStore';
import { useNotificationStore } from '../src/stores/useNotificationStore';
import { StudioApi } from '../src/ipc/bindings';
import { StudioEvents } from '../src/ipc/events';
import { ZH_DICT } from '../src/i18n';

const render = createHookRenderer();
const originalApi = { ...StudioApi };
const originalEvents = { ...StudioEvents };
const originalStore = useBrowserProfileStore.getState();
const originalClipboard = Object.getOwnPropertyDescriptor(navigator, 'clipboard');
const account = { id: 'a', profile: { email: 'alice@example.invalid' } };
const bound = { mode: 'system_profile', browser_id: 'chrome', profile_directory: 'Profile 2' };
const system = { mode: 'system_default' };
const snapshot = {
  default_target: system, account_bindings: { a: bound }, browsers: [], managed_profiles: [],
  system_profiles: [{ ...bound, engine: 'chromium', detected_email: 'other@example.invalid' }],
};
const noop = () => {};
const url = 'https://example.invalid/verify';

function find(node, match) {
  if (Array.isArray(node)) {
    for (const child of node) {
      const result = find(child, match);
      if (result) return result;
    }
  }
  if (React.isValidElement(node)) return match(node.props, node.type) ? node : find(node.props.children, match);
}

function captureClipboard() {
  const writes = [];
  Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: async (text) => { writes.push(text); } } });
  return writes;
}

afterEach(() => {
  Object.assign(StudioApi, originalApi);
  Object.assign(StudioEvents, originalEvents);
  useBrowserProfileStore.setState(originalStore, true);
  usePrivacyStore.setState({ isPrivacyMode: false });
  useNotificationStore.getState().reset();
  if (originalClipboard) Object.defineProperty(navigator, 'clipboard', originalClipboard);
  else delete navigator.clipboard;
});

test('浏览器并发读共享结果，写入后合并补读且丢弃写前的快照或错误', async () => {
  const store = useBrowserProfileStore.getState;
  const old = Promise.withResolvers(), retry = Promise.withResolvers();
  let reads = 0, saved = false;
  StudioApi.listBrowserEnvironment = () => [old.promise, retry.promise, Promise.resolve(snapshot)][reads++];
  StudioApi.bindAccountBrowserProfile = StudioApi.setDefaultExternalBrowser = async () => {};
  const initial = store().refresh();
  const joined = store().refresh();
  const save = store().bindAccountTarget('a', bound).then(() => { saved = true; });
  const change = store().setDefaultTarget(system);
  await Promise.resolve();
  assert.equal(reads, 1);
  await act(async () => old.resolve({ ...snapshot, account_bindings: {} }));
  assert.deepEqual([reads, saved, store().snapshot, store().loading], [2, false, null, true]);
  const another = store().bindAccountTarget('a', bound);
  await Promise.resolve();
  retry.reject(new Error('过期错误'));
  const results = await Promise.all([initial, joined, save, change, another]);
  assert.deepEqual(results.slice(0, 2), [snapshot, snapshot]);
  assert.deepEqual([reads, saved, store().snapshot, store().loading, store().error], [3, true, snapshot, false, null]);
});

test('浏览器写入失败不刷新，读取失败保留已有快照且可以重试', async () => {
  const store = useBrowserProfileStore.getState;
  useBrowserProfileStore.setState({ loaded: true, snapshot });
  let reads = 0;
  StudioApi.listBrowserEnvironment = async () => { reads++; throw new Error('读取失败'); };
  StudioApi.bindAccountBrowserProfile = async () => { throw new Error('写入失败'); };
  await assert.rejects(store().bindAccountTarget('a', bound), /写入失败/);
  assert.equal(reads, 0);
  StudioApi.closeAllManagedBrowserProfiles = async () => 2;
  assert.equal(await store().closeAllManagedProfiles(), 2);
  assert.deepEqual([store().snapshot, store().loading, store().error], [snapshot, false, '读取失败']);
  const updated = { ...snapshot, account_bindings: {} };
  StudioApi.listBrowserEnvironment = async () => updated;
  assert.equal(await store().ensureLoaded(), updated);
  assert.equal(store().error, null);
});

test('账号页与浏览器弹窗只保留一组轮询和焦点刷新，关闭后恢复，卸载后清理', async () => {
  const originalDocument = globalThis.document;
  const usage = useUsageStore.getState();
  const relay = spyOn(accountModel, 'useScreenRelay').mockReturnValue({});
  const list = spyOn(accountModel, 'useAccountList').mockReturnValue({});
  const intervals = new Set(), focus = new Set();
  let dialogs, reads = 0;
  function Dialog() { BrowserProfilesDialog({ onClose: noop }); return null; }
  function Probe() {
    window.addEventListener = (name, cb) => { if (name === 'focus') focus.add(cb); };
    window.removeEventListener = (_, cb) => focus.delete(cb);
    window.setInterval = (cb, ms) => { assert.equal(ms, 5000); intervals.add(cb); return cb; };
    window.clearInterval = cb => intervals.delete(cb);
    dialogs = find(AccountsScreen({}), p => p.dialogs).props.dialogs;
    return dialogs.showBrowserProfilesModal ? React.createElement(Dialog) : null;
  }
  try {
    globalThis.document = new EventTarget();
    useUsageStore.setState({ quotaValueLoading: true });
    useBrowserProfileStore.setState({
      snapshot: { ...snapshot, managed_profiles: [{ is_running: true }] }, loaded: true,
      refresh: async () => { reads++; },
    });
    await render(Probe);
    assert.equal(intervals.size, 1);
    await act(() => dialogs.setShowBrowserProfilesModal(true));
    assert.deepEqual([reads, intervals.size], [1, 1]);
    document.hidden = true;
    intervals.forEach(cb => cb());
    assert.equal(reads, 1);
    document.hidden = false;
    intervals.forEach(cb => cb());
    await act(() => focus.forEach(cb => cb()));
    assert.equal(reads, 3);
    await act(() => dialogs.setShowBrowserProfilesModal(false));
    assert.equal(intervals.size, 1);
    await act(() => focus.forEach(cb => cb()));
    assert.equal(reads, 4);
    await act(() => useBrowserProfileStore.setState({ snapshot }));
    assert.equal(intervals.size, 0);
    await render(Dialog);
    assert.deepEqual([reads, intervals.size], [5, 1]);
    await render(() => null);
    assert.deepEqual([intervals.size, focus.size], [0, 0]);
  } finally {
    await render(() => null);
    relay.mockRestore();
    list.mockRestore();
    globalThis.document = originalDocument;
    useUsageStore.setState(usage, true);
  }
});

test('常用链接加载前后都按账号打开，仅显式选择才覆盖后端绑定', async () => {
  const calls = [];
  useBrowserProfileStore.setState({ snapshot: null, ensureLoaded: noop });
  StudioApi.openExternalURLForAccount = async (...args) => { calls.push(args); return { opened: true }; };
  let tree;
  function Probe() { tree = AccountQuickLinksDialog({ account, onClose: noop }); return null; }
  await render(Probe);
  const open = () => find(tree, p => p.groups).props.onOpen(url);
  open();
  await act(() => useBrowserProfileStore.setState({ snapshot }));
  open();
  const picker = find(tree, p => p.onSelectTarget).props;
  assert.deepEqual(picker.effectiveTarget, bound);
  await act(() => picker.onSelectTarget(system));
  open();
  assert.deepEqual(calls, [[url, 'a', null], [url, 'a', null], [url, 'a', system]]);
});

test('等值快照不重绘账号卡片，启动单个环境只更新对应开关', async () => {
  const ids = Array.from({ length: 40 }, (_, i) => `account-${i}`);
  const renders = [];
  const environment = running => ({
    ...snapshot,
    account_bindings: Object.fromEntries(ids.map(id => [id, { mode: 'managed_profile', profile_id: id }])),
    managed_profiles: ids.map(id => ({ id, browser_id: 'chrome', browser_name: 'Chrome', name: id, is_running: id === running })),
  });
  function Card({ id }) {
    renders.push(id);
    AccountCardActionsCluster({
      vm: { account: { id }, t: k => k, s: ZH_DICT, bankedResetSummary: {} },
      menuOpen: false, state: {}, actions: {},
    });
    return null;
  }
  useBrowserProfileStore.setState({ snapshot: environment() });
  await render(() => ids.map(id => React.createElement(Card, { id, key: id })));
  renders.length = 0;
  await act(() => useBrowserProfileStore.setState({ snapshot: environment() }));
  assert.deepEqual(renders, []);
  await act(() => useBrowserProfileStore.setState({ snapshot: environment(ids[9]) }));
  assert.deepEqual(renders, [ids[9]]);
  await render(() => null);
});

test('账号菜单分组保留常用操作，重新授权先收起菜单再请求打开浏览器', () => {
  const calls = [];
  useBrowserProfileStore.setState({ snapshot });
  const menu = AccountCardMenu({
    accountId: account.id, open: true, onClose: () => calls.push('close'), state: {},
    actions: {
      onTogglePin: noop, onCheckAvailability: noop, onCopyToken: noop, onDelete: noop,
      onReauth: openBrowser => calls.push(openBrowser),
    },
    s: ZH_DICT, t: key => ZH_DICT[key],
  });
  const html = renderToStaticMarkup(menu.props.children);
  for (const text of [ZH_DICT.accountsMenuManage, ZH_DICT.accountsMenuQuota, ZH_DICT.accountsMenuBrowser,
    ZH_DICT.accountsCopyToken, ZH_DICT.browserActionOpenBrowser, ZH_DICT.accountsDeleteThisTooltip]) {
    assert.ok(html.includes(text));
  }
  assert.ok(!html.includes(ZH_DICT.assistantCopyCheck));
  find(menu, p => p.text && renderToStaticMarkup(p.text).includes(ZH_DICT.accountsBrowserReauth)).props.onClick();
  assert.deepEqual(calls, ['close', true]);
});

test('快捷重新授权只启动一次，取消后不重启，切换浏览器仅覆盖本轮目标', async () => {
  const calls = [];
  StudioEvents.onOAuthCompleted = () => noop;
  StudioApi.waitForOAuthResult = () => new Promise(noop);
  StudioApi.startAccountReauthorizationWithOptions = async (id, opts) => {
    calls.push([id, opts]);
    return { auth_url: url, state: 'quick', browser_open: { opened: true } };
  };
  StudioApi.cancelOAuthFlow = async () => { calls.push('cancel'); };
  useBrowserProfileStore.setState({ snapshot, ensureLoaded: noop });
  let tree;
  function Probe() {
    tree = AddAccountModal({ isOpen: true, reauthAccountId: 'a', autoOpenBrowser: true, onClose: noop, onSuccess: noop });
    return null;
  }
  const StrictProbe = () => React.createElement(React.StrictMode, null, React.createElement(Probe));
  await render(StrictProbe);
  await act(() => new Promise(resolve => setTimeout(resolve, 0)));
  assert.deepEqual(calls, [['a', { open_browser: true, target: undefined, auto_bind_account: false }]]);
  const bar = () => find(tree, p => p.onTargetChange).props;
  assert.deepEqual(bar().target, bound);
  assert.equal(bar().bindingLocked, true);
  await act(async () => bar().onTargetChange(system));
  await render(StrictProbe);
  await act(() => new Promise(resolve => setTimeout(resolve, 0)));
  assert.deepEqual(calls.slice(1), ['cancel']);
  await act(async () => find(tree, p => p.onClick && p.children?.props?.children === ZH_DICT.accountsAddOpenBrowser).props.onClick());
  assert.deepEqual(calls[2], ['a', { open_browser: true, target: system, auto_bind_account: false }]);
  assert.deepEqual(useBrowserProfileStore.getState().snapshot.account_bindings.a, bound);
});

test('补授权不覆盖已绑定的浏览器，复制已打开的新增账号授权链接只撤销当次绑定', async () => {
  const calls = [];
  const writes = captureClipboard();
  StudioEvents.onOAuthCompleted = () => noop;
  StudioApi.waitForOAuthResult = () => new Promise(noop);
  StudioApi.startAccountReauthorizationWithOptions = async (id, opts) => {
    calls.push([id, opts]);
    return { auth_url: url, state: 'one', browser_open: { opened: true } };
  };
  StudioApi.startGoogleOAuthWithOptions = async (opts) => {
    calls.push(['new', opts]);
    return { auth_url: url, state: 'two', browser_open: { opened: true } };
  };
  StudioApi.cancelOAuthFlow = async () => { calls.push(['cancel']); };
  StudioApi.skipOAuthBrowserBinding = async (state) => { calls.push(['skip', state]); };
  useBrowserProfileStore.setState({ ensureLoaded: noop });
  let tree;
  function Probe(props) { tree = AddAccountModal({ isOpen: true, onClose: noop, onSuccess: noop, ...props }); return null; }
  await render(Probe, { reauthAccountId: 'a' });
  const click = (label) => act(async () => find(tree, p => p.onClick && p.children?.props?.children === label).props.onClick());
  await click(ZH_DICT.accountsAddOpenBrowser);
  assert.deepEqual(calls[0], ['a', { open_browser: true, target: undefined, auto_bind_account: false }]);
  await render(Probe, {});
  await act(async () => find(tree, p => p.onTargetChange).props.onTargetChange(bound));
  assert.deepEqual(calls[1], ['cancel']);
  await click(ZH_DICT.accountsAddOpenBrowser);
  assert.deepEqual(calls[2], ['new', { open_browser: true, target: bound, auto_bind_account: true }]);
  await click(ZH_DICT.accountsAddReopenBrowser);
  assert.deepEqual(calls[3], calls[2]);
  await click(ZH_DICT.accountsAddCopyAuthUrl);
  assert.deepEqual(calls[4], ['skip', 'two']);
  assert.deepEqual(writes, [url]);
});

test('异常辅助链接可独立复制，调试申诉沿用账号 ID', async () => {
  const writes = captureClipboard();
  const calls = [];
  const links = ['terms', 'payments', 'age'].map(label => ({ label, url: `${url}/${label}` }));
  useBrowserProfileStore.setState({ openExternalUrl: async (...args) => { calls.push(args); } });
  let actions, buttons, copy;
  function Probe() {
    const tree = AccountAnomalyDialog({ accountId: 'a', accountEmail: account.profile.email, onDismiss: noop,
      anomaly: { kind: 'region', checkLinks: links }, onOpenExternalUrl: async (link) => { calls.push(link); return { opened: true }; } });
    const card = find(tree, p => p.anomaly);
    const row = find(card.type(card.props), p => p.links);
    actions = row.type(row.props).props.children;
    buttons = ExternalLinkActions(actions[0].props).props.children;
    copy = CopyLinkButton(buttons[1].props);
    return null;
  }
  await render(Probe);
  assert.deepEqual(actions.map(a => a.props.url), links.map(link => link.url));
  let stopped = false;
  await act(async () => copy.props.onClick({ stopPropagation: () => { stopped = true; } }));
  assert.ok(stopped);
  assert.deepEqual(writes, [links[0].url]);
  assert.deepEqual(calls, []);
  buttons[0].props.onClick();
  assert.deepEqual(calls, [links[0].url]);
  const debug = renderToStaticMarkup(React.createElement(DebugResponseInspector, { accountId: 'a', accountEmail: account.profile.email,
    attempt: { statusCode: 403, endpoint: 'loadCodeAssist' }, banned: true, appealUrl: url, detailBody: '', detailTab: 'response' }));
  assert.ok(debug.includes(ZH_DICT.accountsDebugApiAppealAction));
  assert.ok(!debug.includes('target="_blank"'));
  let appeal;
  function Inspect() {
    const tree = DebugResponseInspector({ accountId: 'a', attempt: { statusCode: 403 }, banned: true, appealUrl: url });
    appeal = find(tree, (_, type) => type === ExternalLinkActions);
    return null;
  }
  await render(Inspect);
  appeal.props.onOpen(appeal.props.url);
  assert.deepEqual(calls[1], [url, { accountId: 'a', silentSuccess: true }]);
});

test('浏览器搜索按分组过滤，尊重邮箱脱敏，确认选择后清空搜索', async () => {
  const saved = [];
  const profiles = {
    ...snapshot,
    browsers: [{ id: 'edge', name: 'Edge', available: true }],
    managed_profiles: [{
      id: 'work', name: '设计组', browser_name: 'Chrome', browser_available: true,
      detected_email: 'designer@example.invalid', effective_proxy: 'http://127.0.0.1:7892', fingerprint_id: 'A1B2C3D4',
    }],
  };
  let menu, sections;
  function Probe() {
    const picker = BrowserTargetPicker({ snapshot: profiles, value: bound, onChange: target => saved.push(target) });
    menu = find(picker, p => p.onQueryChange).props;
    const groups = find(picker, p => p.directBrowsers);
    sections = groups.type(groups.props);
    return null;
  }
  await render(Probe);
  const search = async (query) => {
    await act(() => menu.onQueryChange(query));
    return renderToStaticMarkup(sections);
  };
  assert.match(await search('  Profile 2  '), /other@example.invalid/);
  assert.match(await search('EDGE'), />Edge</);
  assert.match(await search('designer@'), /设计组/);
  await act(() => usePrivacyStore.setState({ isPrivacyMode: true }));
  assert.ok(renderToStaticMarkup(sections).includes(ZH_DICT.browserEmptySearch));
  const result = await search(' chroME  设计 7892 #a1b2 ');
  assert.ok(result.includes('设计组') && !result.includes('Edge'));
  assert.deepEqual(saved, []);
  await act(() => find(sections, p => p.text?.includes('设计组')).props.onClick());
  assert.deepEqual(saved, [{ mode: 'managed_profile', profile_id: 'work' }]);
  assert.equal(menu.query, '');
});

test('手填配置只在确认时应用，清空后使用该浏览器的默认配置', async () => {
  const saved = [];
  const browsers = [{ id: 'chrome', name: 'Chrome', available: true, supports_profiles: true }];
  let field;
  function Probe() {
    const picker = BrowserTargetPicker({ snapshot: { ...snapshot, browsers }, value: bound, onChange: target => saved.push(target) });
    const manual = find(picker, p => p.onSelect && p.value && !p.directBrowsers);
    field = manual.type(manual.props);
    return null;
  }
  await render(Probe);
  await act(() => field.props.onClick());
  const input = () => find(field, p => p.onValueChange).props;
  await act(() => input().onValueChange('  Profile 3  '));
  assert.deepEqual(saved, []);
  await act(() => input().onEnter());
  assert.deepEqual(saved[0], { ...bound, profile_directory: 'Profile 3' });
  await act(() => input().onValueChange(''));
  await act(() => input().onEnter());
  assert.equal(saved[1].profile_directory, undefined);
});

test('明确错号、未知和匹配分开提示，隐私模式隐藏邮箱', async () => {
  // Zustand 服务端渲染固定使用初始快照，需挂载组件才能验证切换隐私模式后的状态。
  let banner;
  function Probe(props) {
    banner = BrowserLoginWarningBanner({ snapshot, hasExplicitBinding: true, ...props });
    return null;
  }
  await render(Probe, { target: bound, accountEmail: 'other@example.invalid' });
  assert.equal(banner, null);
  await render(Probe, { target: { ...bound, browser_id: 'firefox' }, accountEmail: account.profile.email });
  assert.ok(renderToStaticMarkup(banner).includes(ZH_DICT.browserLoginWarningUnknown));
  await render(Probe, { target: bound, accountEmail: account.profile.email });
  assert.ok(renderToStaticMarkup(banner).includes('other@example.invalid'));
  await act(() => usePrivacyStore.setState({ isPrivacyMode: true }));
  const html = renderToStaticMarkup(banner);
  assert.ok(html.includes('oth***@example.invalid') && !html.includes('other@example.invalid'));
});
