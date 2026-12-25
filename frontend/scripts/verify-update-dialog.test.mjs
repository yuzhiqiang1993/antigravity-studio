import assert from 'node:assert/strict';
import { afterAll, afterEach, spyOn, test } from 'bun:test';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { ZH_SETTINGS as s } from '../src/i18n/locales/zh-CN/settings.ts';
import * as scaffold from '../src/components/ui/StudioDialogScaffold.tsx';
import { UpdateDialog } from '../src/components/update/UpdateDialog.tsx';
import { useUpdateStore } from '../src/stores/useUpdateStore.ts';
import { StudioApi } from '../src/ipc/bindings.ts';
import {
  getUpdateAssetPresentation,
  buildUpdateMetaParts,
  countLiveInFlightSessions,
  getDownloadProgressInfo,
  isDownloadConnecting,
  isSignificantlyBehind,
  resolveUpdatePolicyNotice,
} from '../src/domain/update/updatePresentation.ts';

// Render the real content without a DOM portal.
let lastScaffoldProps = null;
const dialog = spyOn(scaffold, 'StudioDialogScaffold').mockImplementation((props) => {
  lastScaffoldProps = props;
  return React.createElement(React.Fragment, null, props.children, props.actions);
});
afterAll(() => dialog.mockRestore());

const updateApi = {
  getUpdateSnapshot: StudioApi.getUpdateSnapshot,
  ignoreUpdateVersion: StudioApi.ignoreUpdateVersion,
  checkForUpdate: StudioApi.checkForUpdate,
  getUpdateDownloadState: StudioApi.getUpdateDownloadState,
};
afterEach(() => {
  Object.assign(StudioApi, updateApi);
  useUpdateStore.getState().reset();
});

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

test('downloading never locks modal dismissal and offers background download with structured markdown', () => {
  const result = {
    ...release('Antigravity-Studio-1.2.0-macos-arm64.dmg', true, true, true),
    published_at: '2026-11-18T10:00:00Z',
    asset_size: 40_000_000,
    release_notes: '### 中文\n## 新特性\n- 支持 **后台下载** 与 `QuotaPoller` 优化\n### English\n- Supports background download',
  };
  const html = render(result, {
    ...idle,
    status: 'downloading',
    bytes_downloaded: 12_000_000,
    total_bytes: 40_000_000,
    progress_ratio: 0.3,
    speed_bytes_per_sec: 2_097_152,
  });
  assert.equal(Boolean(lastScaffoldProps?.disableBackdropClose), false);
  assert.equal(Boolean(lastScaffoldProps?.disableEscapeKey), false);
  assert.ok(html.includes(s.updateDialogBackgroundDownload));
  assert.ok(html.includes(s.updateDialogCancelDownload));
  assert.ok(html.includes('<strong>后台下载</strong>') || html.includes('后台下载</strong>'));
  assert.ok(html.includes('QuotaPoller</code>'));
});

test('update presentation guards handle retiring sessions, unknown totals and empty meta', () => {
  assert.equal(countLiveInFlightSessions([
    { id: '1', is_retiring: false },
    { id: '2', is_retiring: true },
    { id: '3' },
  ]), 2);

  assert.deepEqual(
    getDownloadProgressInfo({ ...idle, status: 'downloading', total_bytes: 0, progress_ratio: -1 }),
    { hasTotal: false, percent: null, ratio: null },
  );

  assert.deepEqual(
    buildUpdateMetaParts({ publishedAt: '', assetSize: 0, signatureLabel: '支持签名校验' }),
    ['支持签名校验'],
  );

  assert.equal(isDownloadConnecting({ ...idle, status: 'downloading', bytes_downloaded: 0, progress_ratio: -1 }), true);
  assert.equal(isDownloadConnecting({ ...idle, status: 'downloading', bytes_downloaded: 1024, progress_ratio: 0.1 }), false);
  assert.equal(isDownloadConnecting({ ...idle, status: 'idle', bytes_downloaded: 0, progress_ratio: -1 }), false);
});

test('connecting phase shows verifying state without 0 KB/s and allows cancellation', () => {
  useUpdateStore.getState().reset();
  const result = release('Antigravity-Studio-1.2.0-macos-arm64.dmg', true, true, true);
  const html = render(result, {
    ...idle,
    status: 'downloading',
    bytes_downloaded: 0,
    total_bytes: 40_000_000,
    progress_ratio: -1,
    speed_bytes_per_sec: 0,
  });
  assert.ok(html.includes(s.updateDialogConnecting));
  assert.ok(!html.includes('0 KB/s'));
  assert.ok(html.includes(s.updateDialogCancelDownload));
  assert.equal(Boolean(lastScaffoldProps?.disableBackdropClose), false);
});

test('update store resets stale state on version change and unlocks install on failure', () => {
  const result = release('Antigravity-Studio-1.2.0-macos-arm64.dmg', true, true, true);
  useUpdateStore.getState().reset();
  useUpdateStore.getState().applyEvent(result);

  // 收到下载失败或空闲事件时应自动解锁安装态并清理自动安装错误
  useUpdateStore.setState({
    downloadState: { ...idle, status: 'completed', file_path: `/tmp/${result.asset_name}` },
    installing: true,
    autoInstallError: '当前应用目录不可写',
  });
  useUpdateStore.getState().setDownloadState({ ...idle, status: 'failed', error: '更新包不存在或为空' });
  assert.equal(useUpdateStore.getState().installing, false);
  assert.equal(useUpdateStore.getState().autoInstallError, null);
  assert.equal(useUpdateStore.getState().downloadState.status, 'failed');

  // 收到更高版本号的 update_available 事件时应自动清空旧版本残留状态
  useUpdateStore.setState({
    downloadState: { ...idle, status: 'downloading', bytes_downloaded: 1024, total_bytes: 4096, progress_ratio: 0.25 },
    autoInstallError: 'old install error',
  });
  useUpdateStore.getState().applyEvent({ ...result, latest_version: '1.3.0' });
  assert.equal(useUpdateStore.getState().downloadState.status, 'idle');
  assert.equal(useUpdateStore.getState().autoInstallError, null);
  assert.equal(useUpdateStore.getState().activeRelease?.latest_version, '1.3.0');

  useUpdateStore.getState().reset();
});

test('late update snapshots cannot replace a newer version or restore a cleared release', async () => {
  const previous = release();
  const next = { ...previous, latest_version: '1.3.0' };
  StudioApi.getUpdateSnapshot = async () => ({ release: previous, download_state: idle });
  for (const initial of [null, previous]) {
    useUpdateStore.getState().reset();
    if (initial) useUpdateStore.getState().applyEvent(initial);
    const pending = useUpdateStore.getState().syncFromSnapshot();
    useUpdateStore.getState().applyEvent(next);
    await pending;
    assert.equal(useUpdateStore.getState().activeRelease?.latest_version, '1.3.0');
  }

  const pending = useUpdateStore.getState().syncFromSnapshot();
  useUpdateStore.getState().applyEvent({ ...previous, has_update: false });
  await pending;
  assert.equal(useUpdateStore.getState().activeRelease, null);
  assert.equal(useUpdateStore.getState().hasNewVersionBadge, false);
});

test('overlapping reads keep the most recently requested version and download progress', async () => {
  const store = useUpdateStore.getState;
  const previous = release();
  const next = { ...previous, latest_version: '1.3.0' };
  StudioApi.getUpdateSnapshot = async () => ({ release: previous, download_state: idle });
  const first = store().syncFromSnapshot();
  StudioApi.getUpdateSnapshot = async () => ({ release: next, download_state: idle });
  await Promise.all([first, store().syncFromSnapshot()]);
  assert.equal(store().activeRelease.latest_version, '1.3.0');

  StudioApi.getUpdateDownloadState = async () => idle;
  const stale = store().refreshDownloadState();
  StudioApi.getUpdateDownloadState = async () => ({ ...idle, status: 'downloading', bytes_downloaded: 512 });
  await Promise.all([stale, store().refreshDownloadState()]);
  assert.equal(store().downloadState.bytes_downloaded, 512);
});

test('ignoring a release does not clear a newer release that arrived while saving', async () => {
  useUpdateStore.getState().applyEvent(release());
  StudioApi.ignoreUpdateVersion = async () => {};
  const pending = useUpdateStore.getState().ignoreActiveVersion();
  useUpdateStore.getState().applyEvent({ ...release(), latest_version: '1.3.0' });
  await pending;
  assert.equal(useUpdateStore.getState().activeRelease?.latest_version, '1.3.0');
});

test('a stale download query after a manual check cannot re-open a cleared release', async () => {
  StudioApi.checkForUpdate = async () => release();
  StudioApi.getUpdateDownloadState = async () => {
    useUpdateStore.getState().applyEvent({ ...release(), has_update: false });
    return { ...idle, status: 'completed' };
  };
  await useUpdateStore.getState().checkForUpdates(true);
  assert.equal(useUpdateStore.getState().activeRelease, null);
  assert.equal(useUpdateStore.getState().showUpdateDialog, false);
  assert.equal(useUpdateStore.getState().downloadState.status, 'idle');
});

test('download progress can arrive before the first snapshot supplies release metadata', async () => {
  StudioApi.getUpdateSnapshot = async () => ({ release: release(), download_state: idle });
  const pending = useUpdateStore.getState().syncFromSnapshot();
  useUpdateStore.getState().setDownloadState({ ...idle, status: 'downloading', bytes_downloaded: 512 });
  await pending;
  assert.equal(useUpdateStore.getState().activeRelease?.latest_version, '1.2.0');
  assert.equal(useUpdateStore.getState().downloadState.bytes_downloaded, 512);
});

test('only the update RPC error tag controls the manual rate limit dialog', async () => {
  for (const [message, restricted, display] of [
    ['[rate_limited] retry later', true, 'retry later'],
    ['[server_error] retry later', false, 'retry later'],
    ['[network_error] upstream [rate_limited]', false, 'upstream [rate_limited]'],
  ]) {
    StudioApi.checkForUpdate = async () => { throw new Error(message); };
    await useUpdateStore.getState().checkForUpdates(true);
    assert.equal(useUpdateStore.getState().showUpdateRestrictedDialog, restricted);
    assert.equal(useUpdateStore.getState().updateRestrictedError, display);
  }
});

test('required update locks dialog dismissal, blocks ignore, and preserves escape hatches', async () => {
  const required = {
    ...release('Antigravity-Studio-1.2.0-macos-arm64.dmg', true, true, true),
    enforcement: 'required',
    min_supported_version: '1.2.0',
    policy_notice: '底层协议变更，请立即升级。',
    policy_notice_en: 'Protocol changed. Update required.',
  };

  useUpdateStore.getState().applyEvent(required);
  assert.equal(useUpdateStore.getState().showUpdateDialog, true);
  useUpdateStore.getState().dismissUpdateDialog();
  assert.equal(useUpdateStore.getState().showUpdateDialog, true);
  useUpdateStore.getState().setBeaconMinimized(true);
  assert.equal(useUpdateStore.getState().beaconMinimized, false);

  let ignoreCalls = 0;
  StudioApi.ignoreUpdateVersion = async () => { ignoreCalls++; };
  await useUpdateStore.getState().ignoreActiveVersion();
  assert.equal(ignoreCalls, 0);

  const html = render(required, idle);
  assert.equal(lastScaffoldProps?.hideCloseButton, true);
  assert.equal(lastScaffoldProps?.disableBackdropClose, true);
  assert.equal(lastScaffoldProps?.disableEscapeKey, true);
  assert.equal(lastScaffoldProps?.zIndex, 9995);
  assert.ok(html.includes('底层协议变更，请立即升级。'));
  assert.ok(html.includes(s.updateDialogRestrictedOpenReleases));
  assert.ok(html.includes(s.updateDialogQuitApp));
  assert.ok(!html.includes(s.updateDialogIgnoreVersion));
  assert.ok(!html.includes(s.updateDialogLater));

  // 强更下载中允许取消下载以切回手动下载，但不提供后台下载按钮
  const dlHtml = render(required, { ...idle, status: 'downloading', bytes_downloaded: 1024, total_bytes: 4096, progress_ratio: 0.25 });
  assert.ok(dlHtml.includes(s.updateDialogCancelDownload));
  assert.ok(!dlHtml.includes(s.updateDialogBackgroundDownload));
});

test('recommended update hides ignore and ready optional update auto-prompts once per version', () => {
  const recommended = {
    ...release('Antigravity-Studio-1.2.0-macos-arm64.dmg', true, true, true),
    enforcement: 'recommended',
    min_recommended_version: '1.2.0',
    policy_notice: '建议升级以修复稳定性问题。',
  };
  useUpdateStore.getState().applyEvent(recommended);
  assert.equal(useUpdateStore.getState().showUpdateDialog, true);
  useUpdateStore.getState().dismissUpdateDialog();
  assert.equal(useUpdateStore.getState().showUpdateDialog, false);
  // 同版本再次收到事件不再重复打扰
  useUpdateStore.getState().applyEvent(recommended);
  assert.equal(useUpdateStore.getState().showUpdateDialog, false);

  const recHtml = render(recommended, idle);
  assert.equal(Boolean(lastScaffoldProps?.hideCloseButton), false);
  assert.ok(recHtml.includes(s.updateDialogLater));
  assert.ok(!recHtml.includes(s.updateDialogIgnoreVersion));
  assert.ok(recHtml.includes('建议升级以修复稳定性问题。'));

  // 普通更新预下载完成就绪后温和自弹一次，用户关闭后不再反复弹
  useUpdateStore.getState().reset();
  const optional = release('Antigravity-Studio-1.2.0-macos-arm64.dmg', true, true, true);
  useUpdateStore.getState().applyEvent(optional);
  assert.equal(useUpdateStore.getState().showUpdateDialog, false);
  const readyState = { ...idle, status: 'completed', file_path: `/tmp/${optional.asset_name}` };
  useUpdateStore.getState().setDownloadState(readyState);
  assert.equal(useUpdateStore.getState().showUpdateDialog, true);
  useUpdateStore.getState().dismissUpdateDialog();
  useUpdateStore.getState().setDownloadState(readyState);
  assert.equal(useUpdateStore.getState().showUpdateDialog, false);

  assert.equal(isSignificantlyBehind('1.25.0', '1.27.0'), true);
  assert.equal(isSignificantlyBehind('1.26.0', '1.27.0'), false);
  assert.equal(resolveUpdatePolicyNotice({ ...recommended, policy_notice_en: 'Recommended EN' }, 'en-US'), 'Recommended EN');
});
