import assert from 'node:assert/strict';
import { test } from 'bun:test';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { ZH_DICT as s } from '../src/i18n';
import { PerformanceResourcePanels } from '../src/screens/Settings/sections/PerformanceSettingsSection.tsx';

const render = (snapshot) => renderToStaticMarkup(React.createElement(PerformanceResourcePanels, { snapshot }));
const base = {
  process_cpu_percent: null, normalized_cpu_percent: null, system_cpu_percent: null, physical_rss_bytes: null,
  available_processors: 4, heap_alloc_bytes: 2 * 1024 * 1024, heap_sys_bytes: 4 * 1024 * 1024, sys_bytes: 8 * 1024 * 1024,
};
const bars = (html) => (html.match(/transition-\[width\]/g) ?? []).length;

test('missing snapshot never presents zero, idle or a progress bar', () => {
  const html = render(null);
  assert.ok(html.includes('—'));
  assert.ok(!html.includes('0.0%'));
  assert.ok(!html.includes('0 MB'));
  assert.ok(!html.includes(s.settingsCpuStatusIdle));
  assert.ok(!html.includes(s.settingsCpuStatusActive));
  assert.equal(bars(html), 0);
});

test('unsupported OS metrics keep Go runtime values without CPU status', () => {
  const html = render(base);
  assert.ok(html.includes(`${s.settingsSystemCpuLabel}: —`));
  assert.ok(html.includes(`${s.settingsProcessCpuPerCoreLabel}: —`));
  assert.ok(html.includes(`${s.settingsGoHeapLabel}: 2 MB`));
  assert.ok(html.includes(`${s.settingsGoRuntimeSysLabel}: 8 MB`));
  assert.ok(!html.includes('0.0%'));
  assert.ok(!html.includes(s.settingsCpuStatusIdle));
  assert.ok(!html.includes(s.settingsCpuStatusActive));
  assert.equal(bars(html), 1); // Only the independently available Go heap ratio.
});

test('successfully sampled zero stays zero and can be idle', () => {
  const html = render({ ...base, process_cpu_percent: 0, normalized_cpu_percent: 0, system_cpu_percent: 0, physical_rss_bytes: 0 });
  assert.ok(html.includes('0.0%'));
  assert.ok(html.includes('0 MB'));
  assert.ok(html.includes(s.settingsCpuStatusIdle));
  assert.ok(!html.includes('—'));
  assert.equal(bars(html), 2);
});

test('individual failures do not hide available samples or manufacture idle', () => {
  const missingProcess = render({ ...base, system_cpu_percent: 12.5, physical_rss_bytes: 3 * 1024 * 1024 });
  assert.ok(missingProcess.includes(`${s.settingsSystemCpuLabel}: 12.5%`));
  assert.ok(missingProcess.includes('3 MB'));
  assert.ok(!missingProcess.includes(s.settingsCpuStatusIdle));
  assert.ok(!missingProcess.includes(s.settingsCpuStatusActive));
  assert.equal(bars(missingProcess), 1);

  const missingSystem = render({ ...base, process_cpu_percent: 40, normalized_cpu_percent: 10 });
  assert.ok(missingSystem.includes('10.0%'));
  assert.ok(missingSystem.includes(`${s.settingsProcessCpuPerCoreLabel}: 40.0%`));
  assert.ok(missingSystem.includes(`${s.settingsSystemCpuLabel}: —`));
  assert.ok(missingSystem.includes(s.settingsCpuStatusActive));
  assert.equal(bars(missingSystem), 2);
});
