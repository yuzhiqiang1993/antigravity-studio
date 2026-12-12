import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { afterAll, mock, test } from 'bun:test';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { zhCN } from '../src/i18n/locales/zh-CN/index.ts';
import { enUS } from '../src/i18n/locales/en-US/index.ts';

mock.module('../src/components/ui/StudioDialogScaffold.tsx', () => ({
  StudioDialogScaffold: ({ title, children, actions }) => React.createElement(React.Fragment, null, title, children, actions),
}));
mock.module('../src/i18n/index.ts', () => ({ useTranslation: () => ({ t: (key) => zhCN[key] ?? key }) }));
afterAll(() => mock.restore());
const dialogs = await import('../src/screens/Accounts/dialogs/AccountSwitchDialog.tsx');

test('only the pre-switch confirmation dialog remains', () => {
  assert.equal(dialogs.AccountSwitchResultDialog, undefined);
  const html = renderToStaticMarkup(React.createElement(dialogs.AccountSwitchDialog, {
    targetAccount: { id: 'target', profile: { email: 'target@example.com' } },
    hosts: [], onRefreshHosts: async () => null, isPrivacyMode: false,
    isSwitching: false, isDark: false, onConfirm() {}, onDismiss() {},
  }));
  assert.ok(html.includes(zhCN.accountsSwitchDialogTitle));
  const screen = readFileSync(new URL('../src/screens/Accounts/AccountsScreen.tsx', import.meta.url), 'utf8');
  assert.doesNotMatch(screen, /AccountSwitchResultDialog|setSwitchResult/);
});

test('result messages are brief and explain activation without referring to removed details', () => {
  assert.ok(zhCN.accountsHostSwitchSuccess.includes('启动或重启应用后生效'));
  assert.ok(enUS.accountsHostSwitchSuccess.includes('Start or restart'));
  for (const strings of [zhCN, enUS]) {
    for (const key of ['accountsHostSwitchSuccess', 'accountsHostSwitchFailed', 'noticeSwitchPartial', 'accountsSwitchPrimaryNotUpdated']) {
      assert.doesNotMatch(strings[key], /逐项结果|查看切换结果|itemized results/i);
    }
  }
});

test('buildSwitchPlan respects per-host restart selection and running status', () => {
  const selection = { ide: true, app: true, extension: true };
  const conflicting = [{ type: 'vscode', is_running: false }, { type: 'extension', is_running: true }];
  for (const records of [conflicting, [...conflicting].reverse()]) {
    const plan = dialogs.buildSwitchPlan(records, selection);
    assert.equal(plan.conflict, true);
    assert.deepEqual(plan.runningHosts, []);
    assert.equal(plan.payload.restartVsCode, false);
  }
  const confirmed = dialogs.buildSwitchPlan([
    { type: 'vscode', is_running: true }, { type: 'extension', is_running: true }, { type: 'cli', is_running: true },
  ], selection);
  assert.deepEqual(confirmed.runningHosts.map((host) => host.key), ['extension']);
  assert.equal(confirmed.cliRunning, true);
  assert.equal(confirmed.payload.restartVsCode, true);
  const hosts = [
    { type: 'ide', is_running: true },
    { type: 'app', is_running: true },
    { type: 'vscode', is_running: false },
  ];
  assert.deepEqual(
    dialogs.buildSwitchPlan(hosts, { ide: true, app: false, extension: true }).payload,
    {
      applyToIde: true,
      applyToAppCli: true,
      restartIde: true,
      restartApp: false,
      restartVsCode: false,
    },
  );
  assert.deepEqual(
    dialogs.buildSwitchPlan(
      [{ type: 'extension', is_running: true }],
      { ide: true, app: true, extension: false },
    ).payload,
    {
      applyToIde: true,
      applyToAppCli: true,
      restartIde: false,
      restartApp: false,
      restartVsCode: false,
    },
  );
});
