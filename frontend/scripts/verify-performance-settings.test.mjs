import assert from 'node:assert/strict';
import { test } from 'bun:test';
import React, { act } from 'react';
import { createHookRenderer } from './react-hook-harness.mjs';
import { useVisibilityAwarePolling } from '../src/hooks/usePageVisibility.ts';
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

const renderHook = createHookRenderer();

test('性能采样跨隐藏和恢复只执行一次，完成后按最新间隔计时', async () => {
  const pending = Promise.withResolvers();
  const timers = new Map();
  let calls = 0, completions = 0, nextTimer = 0;
  function Harness({ visible, interval }) {
    window.setTimeout = (_fn, delay) => { timers.set(++nextTimer, delay); return nextTimer; };
    window.clearTimeout = (id) => timers.delete(id);
    useVisibilityAwarePolling(visible, () => {
      calls++;
      return pending.promise;
    }, interval, { pollOnMount: true, onPollFinished: () => { completions++; } });
    return null;
  }
  await renderHook(Harness, { visible: true, interval: 2000 });
  await renderHook(Harness, { visible: false, interval: 2000 });
  await renderHook(Harness, { visible: true, interval: 5000 });
  await act(async () => pending.resolve());
  assert.deepEqual([calls, completions, ...timers.values()], [1, 1, 5000]);
  await renderHook(() => null);
  assert.equal(timers.size, 0);
});
