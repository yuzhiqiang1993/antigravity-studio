import assert from 'node:assert/strict';
import { afterAll, mock, test } from 'bun:test';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { L6_SETTINGS_ZH as s } from '../src/i18n/l6_settings.ts';

const languageDescriptor = Object.getOwnPropertyDescriptor(navigator, 'language');
Object.defineProperty(navigator, 'language', { configurable: true, value: 'zh-CN' });
afterAll(() => {
  if (languageDescriptor) Object.defineProperty(navigator, 'language', languageDescriptor);
  else delete navigator.language;
  mock.restore();
});

// Render real dialog decisions without a DOM portal, IPC, downloads or installers.
mock.module('../src/components/StudioDialogScaffold.tsx', () => ({
  StudioDialogScaffold: ({ children, actions }) => React.createElement(React.Fragment, null, children, actions),
}));
mock.module('../src/i18n/index.ts', () => ({ useTranslation: () => ({ s }) }));
const { UpdateDialog, getUpdateAssetPresentation } = await import('../src/screens/Settings/dialogs/UpdateDialog.tsx');
const idle = { status: 'idle', bytes_downloaded: 0, total_bytes: 0, progress_ratio: 0, speed_bytes_per_sec: 0 };
const release = (name = '', signed = true, canLaunch = false, canAutoInstall = false) => ({
  has_update: true, current_version: '1.1.0', latest_version: '1.2.0',
  release_notes: '', release_url: 'https://example.invalid/releases', published_at: '',
  asset_name: name, download_url: name && signed ? `https://example.invalid/${encodeURIComponent(name)}` : '',
  can_launch: canLaunch, can_auto_install: canAutoInstall,
});
const render = (result, state = idle) => renderToStaticMarkup(React.createElement(UpdateDialog, {
  result, downloadState: state, onDismiss() {}, onIgnore() {},
}));

test('no matching asset or missing signing metadata offers releases, never download/retry', () => {
  for (const status of ['idle', 'failed', 'completed']) {
    for (const result of [release(), release('Antigravity Studio Setup 1.2.0 amd64.exe', false)]) {
      const html = render(result, { ...idle, status });
      assert.ok(html.includes(s.updateDialogRestrictedOpenReleases));
      assert.ok(!html.includes(s.updateDialogDownloadNow));
      assert.ok(!html.includes(s.updateDialogRetryDownload));
      assert.ok(!html.includes(s.updateDialogInstallNow));
      assert.ok(html.includes(result.asset_name ? s.updateDialogMissingSignature : s.updateDialogNoCompatibleAsset));
    }
  }
});

test('Linux packages download but never offer installer execution or Mac instructions', () => {
  for (const [name, guide] of [
    ['antigravity-studio_1.2.0_amd64.deb', s.updateDialogDebGuide],
    ['antigravity-studio-1.2.0-linux-arm64.tar.gz', s.updateDialogArchiveGuide],
    ['legacy.AppImage', s.updateDialogManualGuide],
  ]) {
    const result = release(name);
    assert.ok(render(result).includes(s.updateDialogDownloadNow));
    const html = render(result, { ...idle, status: 'completed', file_path: `/tmp/更新 空格/${name}` });
    assert.ok(html.includes(guide));
    assert.ok(html.includes(s.updateDialogShowInFolder));
    assert.ok(!html.includes(s.updateDialogInstallNow));
    assert.ok(!html.includes('Applications'));
  }
});

test('only exact current MyGo DMG/Setup names offer opening, stale downloads cannot install', () => {
  for (const name of ['Antigravity Studio 1.2.0 arm64.dmg', 'Antigravity Studio 1.2.0.dmg', 'Antigravity Studio Setup 1.2.0 amd64.exe']) {
    const result = release(name, true, true, false);
    const state = { ...idle, status: 'completed', file_path: `C:\\更新 空格\\${name}` };
    assert.equal(getUpdateAssetPresentation(result, state).canLaunch, true);
    assert.ok(render(result, state).includes(s.updateDialogInstallNow));
    assert.ok(!render(result, { ...state, file_path: '/tmp/old-package.exe' }).includes(s.updateDialogInstallNow));
    // The legacy event lacks asset_name; the selected URL preserves its name.
    assert.equal(getUpdateAssetPresentation({ ...result, asset_name: undefined }, state).name, name);
  }
  for (const name of ['Antigravity Studio.exe', 'Antigravity-Studio-1.2.0-windows-x64.exe', 'Antigravity Studio Setup 1.2.0 amd64Xexe', 'Antigravity Studio Setup 1.3.0 amd64.exe']) {
    assert.equal(getUpdateAssetPresentation(release(name), idle).canLaunch, false, name);
  }
});
