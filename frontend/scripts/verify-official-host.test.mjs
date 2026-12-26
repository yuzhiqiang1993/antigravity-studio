import assert from 'node:assert/strict';
import { test } from 'bun:test';
import { useConfigStore } from '../src/stores/useConfigStore.ts';
import { useModelStore } from '../src/stores/useModelStore.ts';
import { currentMessage } from '../src/i18n/index.ts';
import { StudioApi } from '../src/ipc/bindings.ts';
import { resolveAccountHostEmails } from '../src/domain/quota/accountActivity.ts';
import {
  normalizeOfficialCatalogHostPreference,
  resolveOfficialCatalogHostState,
} from '../src/domain/model/officialHost.ts';
import {
  buildOfficialCatalogAccountOptions,
  resolveOfficialCatalogAccountAvailability,
} from '../src/domain/model/officialCatalogAccounts.ts';
import { ZH_DICT } from '../src/i18n/lookup.ts';

test('single installed host is selected automatically regardless of saved preference', () => {
  const res = resolveOfficialCatalogHostState('ide', [
    { type: 'app', is_installed: false, is_running: false, version: '' },
    { type: 'cli', is_installed: true, is_running: false, version: '1.5.9' },
    { type: 'ide', is_installed: false, is_running: false, version: '' },
  ]);
  assert.equal(res.effectiveHost, 'cli');
  assert.equal(res.canSwitch, false);
  assert.equal(res.isManual, false);
});

test('multiple installed hosts prefer running hosts and App > CLI > Extension > IDE priority', () => {
  const hosts = [
    { type: 'app', is_installed: true, is_running: false, version: '2.32.1' },
    { type: 'cli', is_installed: true, is_running: true, version: '1.5.9' },
    { type: 'vscode', is_installed: true, is_running: true, version: '1.12.0' },
    { type: 'ide', is_installed: true, is_running: true, version: '2.7.0' },
  ];

  // Auto: App idle, CLI/Extension/IDE running -> CLI
  const runningCli = resolveOfficialCatalogHostState('auto', hosts);
  assert.equal(runningCli.effectiveHost, 'cli');
  assert.equal(runningCli.canSwitch, true);
  assert.equal(runningCli.isManual, false);
  assert.deepEqual(
    runningCli.installedHosts.map((h) => h.type),
    ['app', 'cli', 'extension', 'ide'],
  );

  // Auto: only Extension & IDE running -> extension
  const runningExt = resolveOfficialCatalogHostState('', [
    { ...hosts[0], is_running: false },
    { ...hosts[1], is_running: false },
    { ...hosts[2], is_running: true },
    { ...hosts[3], is_running: true },
  ]);
  assert.equal(runningExt.effectiveHost, 'extension');

  // Auto: none running -> App > CLI > Extension > IDE
  const noneRunning = resolveOfficialCatalogHostState(undefined, hosts.map((h) => ({ ...h, is_running: false })));
  assert.equal(noneRunning.effectiveHost, 'app');

  // Manual override locks to selected installed host
  const manualIde = resolveOfficialCatalogHostState('ide', hosts);
  assert.equal(manualIde.effectiveHost, 'ide');
  assert.equal(manualIde.isManual, true);

  // Uninstalled manual selection falls back to auto running priority
  const uninstalledManual = resolveOfficialCatalogHostState('app', hosts.slice(1));
  assert.equal(uninstalledManual.effectiveHost, 'cli');
  assert.equal(uninstalledManual.isManual, false);
});

test('default catalog identity follows the effective host, including explicit logout', () => {
  const hosts = [{ type: 'vscode', is_installed: true, is_running: true, active_email: 'stale@test' }];
  const host = resolveOfficialCatalogHostState('auto', hosts).effectiveHost;
  const key = host === 'extension' ? 'vscode' : host;
  assert.equal(resolveAccountHostEmails({ vscode: ' Current@Test ', ide: 'other@test' }, hosts)[key], 'current@test');
  assert.equal(resolveAccountHostEmails({ vscode: '' }, hosts)[key], '');
});

test('catalog switching rejects stale reads and syncs; read failures propagate', async () => {
  const originalRead = StudioApi.getOfficialCatalog;
  const originalSync = StudioApi.syncOfficialModels;
  const initialConfig = useConfigStore.getState();
  const initial = useModelStore.getState();
  const store = () => useModelStore.getState();
  try {
    store().setCatalogSource('account-a');
    let resolveRead;
    StudioApi.getOfficialCatalog = () => new Promise((resolve) => { resolveRead = resolve; });
    const read = store().fetchOfficialCatalog();
    store().setCatalogSource('account-b');
    resolveRead({ models: [{ catalog_model_id: 'old' }] });
    await assert.rejects(read, { message: currentMessage('storeCatalogSourceChanged') });
    assert.equal(store().officialCatalog, null);

    let resolveSync;
    StudioApi.syncOfficialModels = () => new Promise((resolve) => { resolveSync = resolve; });
    const sync = store().refreshOfficialCatalog();
    store().suspendCatalog(true);
    resolveSync();
    await assert.rejects(sync, { message: currentMessage('storeCatalogSourceChanged') });
    assert.equal(store().officialCatalog, null);
    store().suspendCatalog(false);

    StudioApi.syncOfficialModels = async () => {};
    StudioApi.getOfficialCatalog = async () => { throw new Error('read failed'); };
    await assert.rejects(store().fetchOfficialCatalog(), /read failed/);
    await assert.rejects(store().refreshOfficialCatalog(), /read failed/);
    assert.equal(store().catalogRefreshing, false);

    StudioApi.getOfficialCatalog = async () => ({ models: [{ catalog_model_id: 'new' }] });
    await store().refreshOfficialCatalog();
    assert.equal(store().officialCatalog.models[0].catalog_model_id, 'new');
    useConfigStore.getState().applyConfig({ config_revision: 1, official_catalog_account_id: 'account-c' });
    assert.equal(store().officialCatalog, null);
    assert.equal(useConfigStore.getState().config.official_catalog_account_id, 'account-c');
    useConfigStore.getState().applyConfig({ config_revision: 0, official_catalog_account_id: 'account-a' });
    assert.equal(useConfigStore.getState().config.official_catalog_account_id, 'account-c');
    store().suspendCatalog(true);
    await store().fetchOfficialCatalog();
    assert.equal(store().officialCatalog, null);
    await assert.rejects(store().refreshOfficialCatalog(), { message: currentMessage('storeCatalogUnconfirmed') });
  } finally {
    StudioApi.getOfficialCatalog = originalRead;
    StudioApi.syncOfficialModels = originalSync;
    useConfigStore.setState(initialConfig, true);
    useModelStore.setState(initial, true);
  }
});

test('host preference normalizes vscode alias and invalid values', () => {
  assert.equal(normalizeOfficialCatalogHostPreference('vscode'), 'extension');
  assert.equal(normalizeOfficialCatalogHostPreference('CLI'), 'cli');
  assert.equal(normalizeOfficialCatalogHostPreference('unknown'), 'auto');
});

function makeCatalogAccount(id, email, overrides = {}) {
  return {
    id,
    status: 'STANDBY',
    has_usable_credential: true,
    profile: { email, tier: 'PRO' },
    ...overrides,
  };
}

test('official catalog account options keep healthy accounts (including 0% quota and new accounts) on top without divider', () => {
  const accounts = [
    makeCatalogAccount('free-new', 'new@dev.test', { has_usable_credential: undefined, profile: { email: 'new@dev.test', tier: 'FREE' } }),
    makeCatalogAccount('pro-zero', 'zero@dev.test'),
    makeCatalogAccount('ultra', 'ultra@dev.test', { profile: { email: 'ultra@dev.test', tier: 'ULTRA' } }),
  ];
  const quotas = {
    ultra: { paidTierId: 'g1-ultra-tier' },
    'pro-zero': {
      paidTierId: 'g1-pro-tier',
      groups: [{ family: 'gemini', buckets: [{ window: '5h', percentage: 0, remainingFraction: 0, isExhausted: true }] }],
    },
  };

  const options = buildOfficialCatalogAccountOptions({
    accounts,
    quotas,
    currentEmail: 'zero@dev.test',
    selectedAccountID: '',
    isPrivacyMode: false,
    s: ZH_DICT,
  });

  assert.deepEqual(options.map((opt) => opt.value), ['', 'ultra', 'pro-zero', 'free-new']);
  assert.equal(options[0].statusLabel, undefined);
  assert.equal(options.some((opt) => opt.dividerBefore || opt.sectionLabel || opt.disabled), false);
});

test('official catalog account availability classifies and orders unavailable accounts with badges and disabled states', () => {
  const accounts = [
    makeCatalogAccount('healthy-pro', 'healthy@dev.test'),
    makeCatalogAccount('suspended', 'suspended@dev.test', { status: 'ERROR', last_error_message: 'TOS_VIOLATION' }),
    makeCatalogAccount('expired', 'expired@dev.test', { status: 'EXPIRED' }),
    makeCatalogAccount('no-cred', 'nocred@dev.test', { has_usable_credential: false }),
    makeCatalogAccount('verify', 'verify@dev.test'),
    makeCatalogAccount('no-license', 'nolicense@dev.test'),
    makeCatalogAccount('region', 'region@dev.test'),
    makeCatalogAccount('sync-error', 'syncerr@dev.test', { status: 'ERROR', last_error_message: 'request timeout' }),
    makeCatalogAccount('sync-error-nocred', 'syncnocred@dev.test', {
      status: 'ERROR',
      has_usable_credential: false,
      last_error_message: 'request timeout',
    }),
  ];
  const quotas = {
    'healthy-pro': { paidTierId: 'g1-pro-tier' },
    suspended: { paidTierId: 'g1-pro-tier', isForbidden: true, errorMessage: 'service has been disabled' },
    verify: { paidTierId: 'g1-pro-tier', isForbidden: true, errorMessage: 'HTTP 403 Forbidden' },
    'no-license': { isForbidden: true, errorMessage: 'SUBSCRIPTION_REQUIRED' },
    region: { isForbidden: true, ineligibleReason: 'UNSUPPORTED_LOCATION', errorMessage: 'region blocked' },
  };

  assert.equal(resolveOfficialCatalogAccountAvailability(accounts[0], quotas['healthy-pro'], ZH_DICT).available, true);
  assert.deepEqual(
    {
      available: resolveOfficialCatalogAccountAvailability(accounts[7], undefined, ZH_DICT).available,
      selectable: resolveOfficialCatalogAccountAvailability(accounts[7], undefined, ZH_DICT).selectable,
    },
    { available: false, selectable: true },
  );
  assert.equal(resolveOfficialCatalogAccountAvailability(accounts[8], undefined, ZH_DICT).selectable, false);

  const options = buildOfficialCatalogAccountOptions({
    accounts,
    quotas,
    currentEmail: 'suspended@dev.test',
    selectedAccountID: '',
    isPrivacyMode: false,
    s: ZH_DICT,
  });

  // 首项「当前应用」保留可选并带出宿主账号状态，随后为健康账号，最后是不可用分区（临时同步失败排在确认不可用之前）
  assert.equal(options[0].value, '');
  assert.equal(options[0].disabled, undefined);
  assert.equal(options[0].statusLabel, ZH_DICT.accountsBadgeSuspendedAccount);
  assert.equal(options[0].statusTone, 'error');

  assert.equal(options[1].value, 'healthy-pro');
  assert.equal(options[1].dividerBefore, undefined);

  assert.equal(options[2].value, 'sync-error');
  assert.equal(options[2].dividerBefore, true);
  assert.equal(options[2].sectionLabel, '不可用 (8)');
  assert.equal(options[2].disabled, false);
  assert.equal(options[2].statusLabel, ZH_DICT.accountsBadgeError);
  assert.equal(options[2].statusTone, 'warning');

  const disabledMap = Object.fromEntries(options.slice(3).map((opt) => [opt.value, opt]));
  assert.equal(disabledMap.suspended.disabled, true);
  assert.equal(disabledMap.suspended.statusLabel, ZH_DICT.accountsBadgeSuspendedAccount);
  assert.equal(disabledMap.suspended.statusTone, 'error');

  assert.equal(disabledMap.expired.disabled, true);
  assert.equal(disabledMap.expired.statusLabel, ZH_DICT.accountsBadgeExpired);
  assert.equal(disabledMap.expired.statusTone, 'warning');

  assert.equal(disabledMap['no-cred'].disabled, true);
  assert.equal(disabledMap['no-cred'].statusLabel, ZH_DICT.accountsBadgeExpired);
  assert.equal(disabledMap['no-cred'].statusTone, 'warning');

  assert.equal(disabledMap.verify.disabled, true);
  assert.equal(disabledMap.verify.statusLabel, ZH_DICT.accountsBadgeRestricted);
  assert.equal(disabledMap.verify.statusTone, 'warning');

  assert.equal(disabledMap['no-license'].disabled, true);
  assert.equal(disabledMap['no-license'].statusLabel, ZH_DICT.accountsBadgeNoLicense);
  assert.equal(disabledMap['no-license'].statusTone, 'error');

  assert.equal(disabledMap.region.disabled, true);
  assert.equal(disabledMap.region.statusLabel, ZH_DICT.accountsBadgeRegionUnsupported);
  assert.equal(disabledMap.region.statusTone, 'error');

  assert.equal(disabledMap['sync-error-nocred'].disabled, true);
  assert.equal(disabledMap['sync-error-nocred'].statusLabel, ZH_DICT.accountsBadgeExpired);
});
