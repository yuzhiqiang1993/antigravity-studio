import assert from 'node:assert/strict';
import test from 'node:test';
import { useConfigStore } from '../src/stores/useConfigStore.ts';
import { useModelStore } from '../src/stores/useModelStore.ts';
import { StudioApi } from '../src/ipc/bindings.ts';
import { resolveAccountHostEmails } from '../src/domain/quota/accountActivity.ts';
import {
  normalizeOfficialCatalogHostPreference,
  resolveOfficialCatalogHostState,
} from '../src/screens/Models/officialHost.ts';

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
    await assert.rejects(read, /source changed/);
    assert.equal(store().officialCatalog, null);

    let resolveSync;
    StudioApi.syncOfficialModels = () => new Promise((resolve) => { resolveSync = resolve; });
    const sync = store().refreshOfficialCatalog();
    store().suspendCatalog(true);
    resolveSync();
    await assert.rejects(sync, /source changed/);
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
    await assert.rejects(store().refreshOfficialCatalog(), /not confirmed/);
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
