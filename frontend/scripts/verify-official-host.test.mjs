import assert from 'node:assert/strict';
import test from 'node:test';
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

test('host preference normalizes vscode alias and invalid values', () => {
  assert.equal(normalizeOfficialCatalogHostPreference('vscode'), 'extension');
  assert.equal(normalizeOfficialCatalogHostPreference('CLI'), 'cli');
  assert.equal(normalizeOfficialCatalogHostPreference('unknown'), 'auto');
});
