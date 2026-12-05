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

test('buildSwitchConfirmPayload respects per-host restart selection and running status', () => {
  const hosts = [
    { type: 'ide', is_running: true },
    { type: 'app', is_running: true },
    { type: 'vscode', is_running: false },
  ];
  assert.deepEqual(
    dialogs.buildSwitchConfirmPayload(hosts, { ide: true, app: false, extension: true }),
    {
      applyToIde: true,
      applyToAppCli: true,
      restartIde: true,
      restartApp: false,
      restartVsCode: false,
    },
  );
  assert.deepEqual(
    dialogs.buildSwitchConfirmPayload(
      [{ type: 'extension', is_running: true }],
      { ide: true, app: true, extension: false },
    ),
    {
      applyToIde: true,
      applyToAppCli: true,
      restartIde: false,
      restartApp: false,
      restartVsCode: false,
    },
  );
});
