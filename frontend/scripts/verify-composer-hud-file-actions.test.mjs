import assert from 'node:assert/strict';
import { test } from 'bun:test';
import { createFakeDOMSandbox } from './composer-hud-harness.mjs';

function dispatchContextMenu(env, target, extra = {}) {
  let prevented = false;
  let stopped = false;
  env.document.dispatchEvent({
    type: 'contextmenu',
    target,
    clientX: extra.clientX ?? 240,
    clientY: extra.clientY ?? 180,
    shiftKey: Boolean(extra.shiftKey),
    isTrusted: extra.isTrusted ?? true,
    preventDefault() { prevented = true; },
    stopPropagation() { stopped = true; },
  });
  return { prevented, stopped };
}

function menuItemTexts(menu) {
  return menu.querySelectorAll('.agy-studio-hud-fm-item').map((el) => el.textContent);
}

test('composer_hud file actions: right-click file link opens menu, supports reveal/open_with/batch copy and cleans up', async () => {
  const env = createFakeDOMSandbox({ cascadeId: '22222222-2222-4222-8222-222222222222' });

  // 同步平台为 darwin 且启用文件菜单
  const metricsCall = env.bridgeCalls.find((c) => c.action === 'get_metrics');
  assert.ok(metricsCall, 'initial get_metrics should be sent');
  env.window.__studioOnBridgeReply(
    metricsCall.reqId,
    JSON.stringify({
      conversation_id: '22222222-2222-4222-8222-222222222222',
      language: 'zh-CN',
      file_actions_enabled: true,
      file_actions_platform: 'darwin',
      source_kind: 'empty',
    })
  );
  await new Promise((resolve) => setTimeout(resolve, 0));

  const article = env.document.createElement('article');
  const link1 = env.document.createElement('a');
  link1.setAttribute('href', 'file:///Users/demo/exports/clip.mp4#L10-L20');
  link1.textContent = 'clip.mp4';
  const link2 = env.document.createElement('a');
  link2.setAttribute('href', 'file:///Users/demo/exports/cover.png');
  link2.textContent = 'cover.png';
  article.appendChild(link1);
  article.appendChild(link2);
  env.convView.appendChild(article);

  // Shift+右键必须放行原生菜单
  const shiftRes = dispatchContextMenu(env, link1, { shiftKey: true });
  assert.equal(shiftRes.prevented, false);
  assert.equal(env.document.querySelector('.agy-studio-hud-file-menu'), null);

  // 正常右键命中 file:// 链接并请求 inspect
  const hitRes = dispatchContextMenu(env, link1);
  assert.equal(hitRes.prevented, true);
  assert.equal(hitRes.stopped, true);
  const menu = env.document.querySelector('.agy-studio-hud-file-menu');
  assert.ok(menu && menu.classList.contains('is-open'), 'file action menu must open');

  const inspectCalls = env.bridgeCalls.filter((c) => c.action === 'file_action_inspect');
  assert.equal(inspectCalls.length, 1);
  assert.equal(inspectCalls[0].path, 'file:///Users/demo/exports/clip.mp4#L10-L20');
  assert.equal(inspectCalls[0].includeApps, false);

  env.window.__studioOnBridgeReply(
    inspectCalls[0].reqId,
    JSON.stringify({
      ok: true,
      path: '/Users/demo/exports/clip.mp4',
      name: 'clip.mp4',
      dir: '/Users/demo/exports',
      ext: '.mp4',
      exists: true,
      is_directory: false,
      size: 2048000,
      size_formatted: '1.95 MB',
      is_text: false,
      platform: 'darwin',
    })
  );
  await new Promise((resolve) => setTimeout(resolve, 0));

  const texts = menuItemTexts(menu);
  assert.ok(texts[0].includes('在 Finder 中显示'), 'Finder reveal must be the primary first action');
  assert.ok(texts.some((t) => t.includes('打开方式')), 'macOS menu should include Open With');
  assert.ok(texts.some((t) => t.includes('复制本条消息全部文件 (2)')), 'sibling files in same message must be aggregated');
  assert.ok(texts.some((t) => t.includes('另存为')), 'menu must include Save As');

  // 点击「打开方式」懒加载关联应用并触发 open_with
  const openWithToggle = menu.querySelectorAll('.agy-studio-hud-fm-item').find((el) => el.textContent.includes('打开方式'));
  openWithToggle.click();
  const appInspectCalls = env.bridgeCalls.filter((c) => c.action === 'file_action_inspect' && c.includeApps === true);
  assert.equal(appInspectCalls.length, 1);
  env.window.__studioOnBridgeReply(
    appInspectCalls[0].reqId,
    JSON.stringify({
      ok: true,
      path: '/Users/demo/exports/clip.mp4',
      name: 'clip.mp4',
      dir: '/Users/demo/exports',
      ext: '.mp4',
      exists: true,
      is_directory: false,
      size: 2048000,
      size_formatted: '1.95 MB',
      is_text: false,
      platform: 'darwin',
      default_app: { name: 'QuickTime Player', path: '/System/Applications/QuickTime Player.app', is_default: true },
      apps: [
        { name: 'QuickTime Player', path: '/System/Applications/QuickTime Player.app', is_default: true },
        { name: 'IINA', path: '/Applications/IINA.app', is_default: false },
      ],
    })
  );
  await new Promise((resolve) => setTimeout(resolve, 0));

  env.window.__studioOnMetricsUpdate({ request_refresh: true, language: 'de-DE' });
  env.flushRAF();
  assert.match(menu.textContent, /Reveal in Finder/);
  assert.match(menu.textContent, /Copy All Files in Message \(2\)/);
  env.window.__studioOnMetricsUpdate({ request_refresh: true, language: 'ZH_Hant_TW.UTF-8' });
  env.flushRAF();
  assert.match(menu.textContent, /在 Finder 中顯示/);
  assert.equal(env.bridgeCalls.filter(c => c.action === 'file_action_inspect').length, 2);
  const iinaBtn = menu.querySelectorAll('.agy-studio-hud-fm-item').find((el) => el.textContent.includes('IINA'));
  assert.ok(iinaBtn, 'Open With submenu should render associated apps');
  iinaBtn.click();
  const runCalls = env.bridgeCalls.filter((c) => c.action === 'file_action_run');
  assert.equal(runCalls.length, 1);
  assert.equal(runCalls[0].fileAction, 'open_with');
  assert.equal(runCalls[0].path, '/Users/demo/exports/clip.mp4');
  assert.equal(runCalls[0].appPath, '/Applications/IINA.app');

  env.window.__studioOnBridgeReply(
    runCalls[0].reqId,
    JSON.stringify({ ok: true, message: '已在 IINA 中打开' })
  );
  await new Promise((resolve) => setTimeout(resolve, 0));
  const toast = env.document.querySelector('.agy-studio-hud-file-toast');
  assert.ok(toast && toast.classList.contains('is-visible') && toast.textContent.includes('IINA'));

  env.window.__studioOnMetricsUpdate({ request_refresh: true, language: 'zh-CN' });
  env.flushRAF();
  // 再次右键并点击批量复制
  dispatchContextMenu(env, link1);
  const batchBtn = menu.querySelectorAll('.agy-studio-hud-fm-item').find((el) => el.textContent.includes('复制本条消息全部文件 (2)'));
  assert.ok(batchBtn);
  batchBtn.click();
  const batchCall = env.bridgeCalls.filter((c) => c.action === 'file_action_run').at(-1);
  assert.equal(batchCall.fileAction, 'copy_files');
  assert.deepEqual(batchCall.paths, [
    'file:///Users/demo/exports/clip.mp4#L10-L20',
    'file:///Users/demo/exports/cover.png',
  ]);

  // 卸载后所有 Portal 与全局监听归零
  env.window.__studioHudUnmount();
  assert.equal(env.document.querySelector('.agy-studio-hud-file-menu'), null);
  assert.equal(env.document.querySelector('.agy-studio-hud-file-toast'), null);
  assert.equal(env.globalListenerCount(), 0);
});

test('composer_hud file actions: supports img/code absolute paths, ignores non-file code, and honors disable toggle', async () => {
  const env = createFakeDOMSandbox({ cascadeId: '33333333-3333-4333-8333-333333333333' });

  const img = env.document.createElement('img');
  img.setAttribute('src', 'file:///Users/demo/out.png');
  const codePath = env.document.createElement('code');
  codePath.textContent = '/Users/demo/Desktop/final.pdf';
  const apiRoute = env.document.createElement('code');
  apiRoute.textContent = '/api/v1/users/profile';
  env.convView.appendChild(img);
  env.convView.appendChild(codePath);
  env.convView.appendChild(apiRoute);

  assert.equal(dispatchContextMenu(env, apiRoute).prevented, false, 'non-local API route code must not be intercepted');
  assert.equal(dispatchContextMenu(env, img).prevented, true, 'local file:// image should trigger file menu');
  assert.equal(dispatchContextMenu(env, codePath).prevented, true, 'absolute local path code should trigger file menu');

  // 后端下发 file_actions_enabled=false 时立即关闭且不再拦截
  const metricsCall = env.bridgeCalls.find((c) => c.action === 'get_metrics');
  env.window.__studioOnBridgeReply(
    metricsCall.reqId,
    JSON.stringify({
      conversation_id: '33333333-3333-4333-8333-333333333333',
      language: 'zh-CN',
      file_actions_enabled: false,
      file_actions_platform: 'darwin',
      source_kind: 'empty',
    })
  );
  await new Promise((resolve) => setTimeout(resolve, 0));

  assert.equal(env.document.querySelector('.agy-studio-hud-file-menu'), null, 'disabling toggle must close active menu');
  assert.equal(dispatchContextMenu(env, img).prevented, false, 'disabled toggle must not intercept right-click');

  env.window.__studioHudUnmount();
  assert.equal(env.globalListenerCount(), 0);
});
