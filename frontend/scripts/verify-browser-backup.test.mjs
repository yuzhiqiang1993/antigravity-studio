import assert from 'node:assert/strict';
import { afterEach, test } from 'bun:test';
import React, { act } from 'react';
import { createHookRenderer } from './react-hook-harness.mjs';
import { SyncConfirmDialog } from '../src/screens/Backup/dialogs/SyncConfirmDialog';
import { ImportBackupDialog } from '../src/screens/Backup/dialogs/ImportBackupDialog';
import { StudioApi } from '../src/ipc/bindings';
import { createBrowserProfileFormDraft, isBrowserProfileDraftValid, buildUpdateProfileRequest } from '../src/components/browser/profileFormDraft';
import { BrowserProfileConfigForm } from '../src/components/browser/BrowserProfileConfigForm';
import { useNotificationStore } from '../src/stores/useNotificationStore';

const render = createHookRenderer();
const original = { ...StudioApi };
const noop = () => {};
const children = (el) => React.Children.toArray(el.props.children).filter(React.isValidElement);
const submit = (el) => children(el.props.actions).at(-1).props;

afterEach(() => {
  Object.assign(StudioApi, original);
  useNotificationStore.getState().reset();
});

test('恢复的自定义环境需要选择本机同内核浏览器，正常环境不提交浏览器变更', async () => {
  const editingProfile = { id: 'p', name: 'work', browser_id: 'custom_old', browser_engine: 'chromium', needs_browser: true };
  const draft = createBrowserProfileFormDraft({ mode: 'edit', editingProfile });
  assert.equal(draft.browserId, '');
  assert.equal(isBrowserProfileDraftValid('edit', draft, false), false);
  const browsers = ['chromium', 'gecko'].map(engine => ({ id: engine, engine, available: true, supports_profiles: true }));
  let picker;
  function Probe() {
    const form = BrowserProfileConfigForm({ mode: 'edit', draft, editingProfile, browsers, accounts: [], localProxyHints: [], onChange: noop });
    const fields = children(children(form)[0])[0];
    picker = children(children(fields)[1])[1].props;
    return null;
  }
  await render(Probe);
  assert.equal(picker.locked, false);
  assert.deepEqual(picker.profileBrowsers.map(b => b.id), ['chromium']);
  draft.browserId = 'chromium';
  assert.equal(isBrowserProfileDraftValid('edit', draft, false), true);
  assert.equal(buildUpdateProfileRequest('p', draft, false).browser_id, 'chromium');
  draft.needsBrowser = false;
  assert.equal(buildUpdateProfileRequest('p', draft, false).browser_id, undefined);
});

test('浏览器与 BYOK 冲突分别确认，不互相代选', async () => {
  let tree;
  let choices;
  const preview = {
    scope: { accounts: true, byok: true, include_account_browser: true },
    browser_conflicts: 1, byok: { conflict: true }, has_changes: true, warnings: [],
  };
  function Probe() {
    tree = SyncConfirmDialog({ preview, isSyncing: false, onDismiss: noop, onConfirm: (...args) => { choices = args; } });
    return null;
  }
  await render(Probe);
  const options = () => children(tree.props.children).filter(el => el.props.onChange);
  assert.equal(submit(tree).disabled, true);
  assert.equal(options().length, 2);
  await act(() => options()[0].props.onChange('use_local'));
  assert.equal(submit(tree).disabled, true);
  await act(() => options()[1].props.onChange('use_remote'));
  assert.equal(submit(tree).disabled, false);
  submit(tree).onClick();
  assert.deepEqual(choices, ['use_remote', 'use_local']);
});

test('恢复浏览器需单独勾选，换文件重置选择，关闭账号后不提交隐藏选项', async () => {
  const calls = [];
  StudioApi.inspectEncryptedBackup = async () => ({ has_accounts: true, has_byok: true, browser_count: 2, encrypted: false });
  StudioApi.importEncryptedBackup = async (req) => { calls.push(req); return { accounts_added: 0, accounts_updated: 0, accounts_deleted: 0, browsers_restored: 0 }; };
  let tree;
  function Probe() {
    tree = ImportBackupDialog({ hasVaultPassphrase: false, onDismiss: noop, onImported: async () => {} });
    return null;
  }
  await render(Probe);
  const form = () => children(tree.props.children).find(el => el.props.inspect)?.props;
  const inspect = async (path) => {
    await act(() => children(children(tree.props.children)[0])[0].props.onValueChange(path));
    await act(async () => { submit(tree).onClick(); });
  };
  await inspect('first.agysync');
  assert.equal(form().includeBrowser, false);
  await act(() => form().onIncludeBrowserChange(true));
  await act(async () => { submit(tree).onClick(); });
  await inspect('second.agysync');
  assert.equal(form().includeBrowser, false);
  await act(() => form().onIncludeBrowserChange(true));
  await act(() => form().onImportAccountsChange(false));
  await act(async () => { submit(tree).onClick(); });
  assert.deepEqual(calls.map(req => [req.import_accounts, req.include_account_browser]), [[true, true], [false, false]]);
});
