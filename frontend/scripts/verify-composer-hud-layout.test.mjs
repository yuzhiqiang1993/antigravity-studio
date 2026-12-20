import assert from 'node:assert/strict';
import { test } from 'bun:test';
import { createFakeDOMSandbox } from './composer-hud-harness.mjs';

test('HUD samples local surfaces and follows theme changes and input replacement without styling the host', async () => {
  const env = createFakeDOMSandbox({
    getComputedStyle(node) {
      const input = node.getAttribute('contenteditable') === 'true';
      const card = node.classList.contains('surface-composer-card');
      return {
        color: 'rgb(32, 33, 36)',
        backgroundColor: input ? 'rgba(255, 255, 255, 0.5)' : card ? 'rgb(246, 244, 240)' : 'rgb(220, 220, 220)',
        backgroundImage: 'none',
      };
    },
  });
  try {
    const top = env.topHud();
    assert.equal(top.style.getPropertyValue('--hud-host-surface'), 'rgb(251, 250, 248)');
    assert.equal(env.hud().style.getPropertyValue('--hud-host-surface'), 'rgb(251, 250, 248)');
    assert.equal(top.classList.contains('has-host-surface'), true);
    assert.equal(top.getAttribute('data-theme'), 'light');
    assert.equal(env.card.style.getPropertyValue('--hud-host-surface'), '');
    assert.equal(env.convView.style.getPropertyValue('--hud-host-surface'), '');
    const observer = env.mutationObservers.find((obs) => obs.targets.has(env.input));
    assert.ok(observer?.targets.has(env.card), 'local theme ancestors must be observed');
    assert.equal(observer.targets.has(top), false, 'HUD style writes must not feed back into theme sampling');

    env.window.getComputedStyle = (node) => ({
      color: 'rgb(224, 224, 224)',
      backgroundColor: node === env.card ? 'rgb(24, 28, 32)' : 'rgba(0, 0, 0, 0)',
      backgroundImage: 'none',
    });
    env.triggerMutations([{ target: env.card, type: 'attributes', attributeName: 'style' }]);
    assert.equal(top.style.getPropertyValue('--hud-host-surface'), 'rgb(24, 28, 32)');
    assert.equal(top.getAttribute('data-theme'), 'dark');
    assert.equal(top.style.getPropertyValue('--hud-host-fg'), 'rgb(224, 224, 224)');

    const replacement = env.document.createElement('div');
    replacement.setAttribute('contenteditable', 'true');
    env.card.removeChild(env.input);
    env.input.isConnected = false;
    env.card.insertBefore(replacement, env.footer);
    env.triggerMutations([{ target: env.card, type: 'childList' }]);
    await new Promise((resolve) => setTimeout(resolve, 40));
    assert.equal(observer.targets.has(env.input), false);
    assert.equal(observer.targets.has(replacement), true, 'theme observer must follow input replacement with the same footer');

    env.window.getComputedStyle = () => ({ backgroundImage: 'linear-gradient(white, black)' });
    env.triggerMutations([{ target: replacement, type: 'attributes', attributeName: 'class' }]);
    assert.equal(top.classList.contains('has-host-surface'), false);
    assert.equal(top.style.getPropertyValue('--hud-host-surface'), '', 'unsupported surfaces must not retain a stale sampled color');
  } finally {
    env.window.__studioHudUnmount();
  }
  assert.ok(env.mutationObservers.every((obs) => obs.targets.size === 0), 'all theme observers must be disconnected on unmount');
});

test('HUD adapts to light wallpaper custom themes, rejects low-contrast foregrounds, and tracks head style swaps', () => {
  let themeState = {
    mode: 'light-wallpaper',
    cardBg: 'rgba(255, 255, 255, 0.92)',
    parentBgImg: 'url("data:image/svg+xml;base64,PHN2Zz48L3N2Zz4=")',
    fg: '#243242',
    primary: '#276382',
    rootBg: '#f6f8fb',
  };
  const env = createFakeDOMSandbox({
    getComputedStyle(node) {
      const isRoot = node.tagName === 'HTML';
      const isCard = node.classList.contains('surface-composer-card');
      const isConv = node.getAttribute('data-testid') === 'conversation-view';
      const vars = {
        '--background': themeState.rootBg,
        '--foreground': themeState.fg,
        '--primary': themeState.primary,
      };
      return {
        color: themeState.fg,
        backgroundColor: isCard ? themeState.cardBg : 'rgba(0, 0, 0, 0)',
        backgroundImage: isConv ? themeState.parentBgImg : 'none',
        getPropertyValue(name) {
          return isRoot ? (vars[name] || '') : '';
        },
      };
    },
  });
  try {
    // 1. 浅色自定义主题 + 半透明卡片 + 父容器壁纸 + Tailwind dark: 类名干扰：必须准确识别为 light 并跟随主题主色
    env.document.documentElement.className = 'antialiased dark:bg-slate-950';
    env.triggerMutations([{ target: env.document.documentElement, type: 'attributes', attributeName: 'class' }]);
    const top = env.topHud();
    const hud = env.hud();
    assert.equal(top.getAttribute('data-theme'), 'light');
    assert.equal(hud.getAttribute('data-theme'), 'light');
    assert.equal(top.classList.contains('has-host-surface'), true);
    assert.equal(top.style.getPropertyValue('--hud-host-surface'), 'rgb(255, 255, 255)');
    assert.equal(top.style.getPropertyValue('--hud-host-fg'), '#243242');
    assert.equal(top.style.getPropertyValue('--hud-host-accent'), 'rgb(39, 99, 130)');

    // 2. 纯壁纸透明卡片（alpha=0）：不留过期表面色，但凭深色前景色与 --background 仍准确判定为 light，绝不落入暗色白字隐身
    themeState = {
      mode: 'pure-wallpaper-light',
      cardBg: 'rgba(0, 0, 0, 0)',
      parentBgImg: 'url("data:image/svg+xml;base64,PHN2Zz48L3N2Zz4=")',
      fg: '#243242',
      primary: '#276382',
      rootBg: '#f6f8fb',
    };
    env.triggerMutations([{ target: env.card, type: 'attributes', attributeName: 'style' }]);
    env.flushRAF();
    assert.equal(top.classList.contains('has-host-surface'), false);
    assert.equal(top.style.getPropertyValue('--hud-host-surface'), '');
    assert.equal(top.getAttribute('data-theme'), 'light');
    assert.equal(top.style.getPropertyValue('--hud-host-fg'), '#243242');

    // 3. 异常低对比度前景色（白字落白底）：自动丢弃 --hud-host-fg，由浅色保底高对比色接管防止隐身
    themeState = {
      mode: 'low-contrast-guard',
      cardBg: 'rgb(255, 255, 255)',
      parentBgImg: 'none',
      fg: '#f1f5f9',
      primary: '#276382',
      rootBg: '#ffffff',
    };
    env.triggerMutations([{ target: env.card, type: 'attributes', attributeName: 'style' }]);
    env.flushRAF();
    assert.equal(top.getAttribute('data-theme'), 'light');
    assert.equal(top.style.getPropertyValue('--hud-host-fg'), '', 'low-contrast foreground must be rejected on light surface');

    // 4. <head> 动态注入/更新暗色主题 <style>：立即响应切换为 dark 与暗色强调色
    themeState = {
      mode: 'dark-plugin',
      cardBg: '#1c2533',
      parentBgImg: 'url("data:image/svg+xml;base64,PHN2Zz48L3N2Zz4=")',
      fg: '#e7eef7',
      primary: '#7cc4e6',
      rootBg: '#141b26',
    };
    const hostStyle = env.document.createElement('style');
    env.document.head.appendChild(hostStyle);
    env.triggerMutations([{ target: env.document.head, type: 'childList', addedNodes: [hostStyle], removedNodes: [] }]);
    env.flushRAF();
    assert.equal(top.getAttribute('data-theme'), 'dark');
    assert.equal(top.style.getPropertyValue('--hud-host-surface'), 'rgb(28, 37, 51)');
    assert.equal(top.style.getPropertyValue('--hud-host-fg'), '#e7eef7');
    assert.equal(top.style.getPropertyValue('--hud-host-accent'), 'rgb(124, 196, 230)');
  } finally {
    env.window.__studioHudUnmount();
  }
  assert.ok(env.mutationObservers.every((obs) => obs.targets.size === 0), 'all theme observers including head observer must disconnect');
});

test('composer_hud preserves host left/right footer widths and progressively trims or hides HUD when space is tight', () => {
  const env = createFakeDOMSandbox({ cascadeId: '11111111-1111-4111-8111-111111111111', footerWidth: 760 });
  const FakeEl = env.footer.constructor;
  const hud = env.hud();
  assert.ok(hud);

  // 还原真实 Antigravity IDE 底栏结构：leftGroup(flex-1: + 按钮 + 模型选择触发器) + HUD + rightGroup(shrink-0)
  const leftGroup = new FakeEl('div');
  leftGroup.className = 'flex min-w-0 flex-1 items-center gap-0';
  const plusBtn = new FakeEl('button');
  const modelWrap = new FakeEl('div');
  modelWrap.className = 'flex items-center gap-0 min-w-0';
  const modelBtn = env.footer.querySelector('button[data-testid="model-selector-trigger"]');
  const modelLabelSpan = new FakeEl('span');
  modelLabelSpan.className = 'min-w-0 overflow-hidden text-ellipsis whitespace-nowrap';
  modelLabelSpan.textContent = 'Gemini 4 Neon Medium';
  modelBtn.appendChild(modelLabelSpan);
  modelWrap.appendChild(modelBtn);
  leftGroup.appendChild(plusBtn);
  leftGroup.appendChild(modelWrap);

  const rightGroup = new FakeEl('div');
  rightGroup.className = 'shrink-0 flex items-center gap-0.5';
  const permBtn = env.footer.querySelector('button[data-testid="permissions-selector-trigger"]');
  rightGroup.appendChild(permBtn);

  env.footer.children = [];
  env.footer.appendChild(leftGroup);
  env.footer.appendChild(hud);
  env.footer.appendChild(rightGroup);

  // 填充完整遥测与会话均值，使 HUD 处于最宽形态
  env.window.__studioOnMetricsUpdate(
    JSON.stringify({
      conversation_id: '11111111-1111-4111-8111-111111111111',
      source_kind: 'gateway',
      context: {
        used_tokens: 423000,
        limit_tokens: 512000,
        used_percent: 83,
      },
      performance: {
        status: 'streaming',
        session_avg_first_token_ms: 14220,
        session_avg_duration_ms: 19540,
        session_avg_tokens_per_second: 214,
      },
      updated_at: 5000,
    })
  );
  env.flushRAF();

  const sessionAvg = hud.querySelector('.agy-studio-hud-session-avg');
  const avgItems = sessionAvg.children;
  const ctxSeg = hud.querySelector('.agy-studio-hud-seg');
  const hudSep = hud.querySelector('.agy-studio-hud-sep');
  const optBtn = hud.querySelector('.agy-studio-hud-btn');
  assert.equal(hud.querySelector('.agy-studio-hud-fold-btn'), null, 'Bottom footer must not carry fold button');

  // 模拟真实盒模型宽度：左侧原生红框自然宽 28 + 160 = 188px（即使被压缩到 110px，span.scrollWidth 仍暴露完整 112px 所需宽度）
  let leftSqueezed = false;
  plusBtn.getBoundingClientRect = () => ({ width: 28, height: 28 });
  modelLabelSpan.getBoundingClientRect = () => ({ width: leftSqueezed ? 44 : 112, height: 18 });
  Object.defineProperty(modelLabelSpan, 'clientWidth', { get: () => (leftSqueezed ? 44 : 112) });
  Object.defineProperty(modelLabelSpan, 'scrollWidth', { get: () => 112 });
  modelBtn.getBoundingClientRect = () => ({ width: leftSqueezed ? 92 : 160, height: 28 });
  modelWrap.getBoundingClientRect = () => ({ width: leftSqueezed ? 92 : 160, height: 28 });
  leftGroup.getBoundingClientRect = () => ({ width: leftSqueezed ? 120 : 225, height: 28 });
  rightGroup.getBoundingClientRect = () => ({ width: 143, height: 28 });
  permBtn.getBoundingClientRect = () => ({ width: 143, height: 28 });

  // 按当前 HUD 生效档位模拟各子块实际宽度（精确对应浏览器 display:none 后的重排宽度）
  avgItems[0].getBoundingClientRect = () => (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow') ? { width: 0, height: 0 } : { width: 69, height: 12 });
  avgItems[1].getBoundingClientRect = () => (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow') || hud.classList.contains('is-trim-avg-2') ? { width: 0, height: 0 } : { width: 60, height: 12 });
  avgItems[2].getBoundingClientRect = () => (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow') || hud.classList.contains('is-trim-avg-1') || hud.classList.contains('is-trim-avg-2') ? { width: 0, height: 0 } : { width: 56, height: 12 });
  sessionAvg.getBoundingClientRect = () => {
    if (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow')) return { width: 0, height: 0 };
    if (hud.classList.contains('is-trim-avg-2')) return { width: 76, height: 24 };
    if (hud.classList.contains('is-trim-avg-1')) return { width: 142, height: 24 };
    return { width: 204, height: 24 };
  };
  ctxSeg.getBoundingClientRect = () => {
    if (hud.classList.contains('is-minimal')) return { width: 0, height: 0 };
    if (hud.classList.contains('is-compact')) return { width: 23, height: 24 };
    if (hud.classList.contains('is-narrow')) return { width: 54, height: 24 };
    return { width: 121, height: 24 };
  };
  hudSep.getBoundingClientRect = () => (hud.classList.contains('is-minimal') || optBtn.classList.contains('is-hidden') ? { width: 0, height: 0 } : { width: 1, height: 11 });
  optBtn.getBoundingClientRect = () => (optBtn.classList.contains('is-hidden') ? { width: 0, height: 0 } : { width: hud.classList.contains('is-compact') ? 22 : 24, height: 24 });

  const origGetComputedStyle = env.window.getComputedStyle;
  env.window.getComputedStyle = (el) => {
    if (el === env.footer) return { display: 'flex', paddingLeft: '2px', paddingRight: '2px', columnGap: '4px', gap: '4px', backgroundColor: 'rgb(255, 255, 255)' };
    if (el === leftGroup) return { display: 'flex', flexGrow: '1', paddingLeft: '0px', paddingRight: '0px', columnGap: '0px', gap: '0px' };
    if (el === rightGroup) return { display: 'flex', flexGrow: '0', paddingLeft: '0px', paddingRight: '0px', columnGap: '2px', gap: '2px' };
    if (el === modelLabelSpan) return { display: 'inline', overflow: 'hidden', overflowX: 'hidden' };
    if (el === hud) {
      return {
        display: hud.classList.contains('is-hud-clipped') ? 'none' : 'inline-flex',
        paddingLeft: '2px',
        paddingRight: '2px',
        columnGap: hud.classList.contains('is-compact') ? '1px' : '2px',
        gap: hud.classList.contains('is-compact') ? '1px' : '2px',
      };
    }
    if (el === hudSep) {
      return {
        display: (hud.classList.contains('is-minimal') || hudSep.classList.contains('is-hidden')) ? 'none' : 'block',
        marginLeft: hud.classList.contains('is-compact') ? '2px' : '4px',
        marginRight: hud.classList.contains('is-compact') ? '2px' : '4px',
      };
    }
    if (el === sessionAvg && (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow'))) return { display: 'none' };
    if (el === ctxSeg && hud.classList.contains('is-minimal')) return { display: 'none' };
    if (el === optBtn && optBtn.classList.contains('is-hidden')) return { display: 'none' };
    return origGetComputedStyle(el);
  };

  // hostReserved = 188(left) + 143(right) + 4(footer pad) + 8(2 gaps) + 4(margin) = 347px
  // 1. 宽底栏（760px -> budget 413px >= 331px）：完整展示全部内容
  env.setFooterWidth(760);
  assert.equal(hud.style.display || '', '');
  assert.equal(hud.classList.contains('is-trim-avg-1'), false);
  assert.equal(hud.classList.contains('is-hide-avg'), false);
  assert.equal(hud.classList.contains('is-hud-clipped'), false);

  // 2. 中等底栏（670px -> budget 323px），即使模拟左侧红框当前处于被挤窄状态，仍能准确还原 188px 需求并先裁掉「速率」
  leftSqueezed = true;
  env.setFooterWidth(670);
  assert.equal(hud.classList.contains('is-trim-avg-1'), true, 'should trim 3rd session avg item first instead of squeezing host left group');
  assert.equal(hud.classList.contains('is-hide-avg'), false);
  assert.equal(hud.style.maxWidth, '323px');

  // 3. 继续收窄（540px -> budget 193px < 203px）：整组隐藏底部均值，保留上下文环+占比+容量
  env.setFooterWidth(540);
  assert.equal(hud.classList.contains('is-hide-avg'), true);
  assert.equal(hud.classList.contains('is-narrow'), false);
  assert.equal(hud.style.maxWidth, '193px');

  // 4. 收窄到 460px（budget 113px < 125px）：进入 is-narrow 隐藏容量文本，保留圆环+百分比
  env.setFooterWidth(460);
  assert.equal(hud.classList.contains('is-narrow'), true);
  assert.equal(hud.classList.contains('is-compact'), false);

  // 5. 收窄到 395px（budget 48px < 58px）：进入 is-compact 隐藏百分比，仅保留圆环
  env.setFooterWidth(395);
  assert.equal(hud.classList.contains('is-compact'), true);
  assert.equal(hud.classList.contains('is-minimal'), false);

  // 6. 极端窄（365px -> budget 18px < 23px）：彻底隐藏 HUD，100% 保证宿主红框不被挤压
  env.setFooterWidth(365);
  assert.equal(hud.classList.contains('is-hud-clipped'), true);

  // 6b. 当用户正在输入文字（optBtn 显示）且宽度 390px（budget 43px < 52px）时，进入 is-minimal 保留优化按钮；低于 22px 才整体隐藏
  env.input.textContent = 'Check prompt';
  env.document.dispatchEvent({ type: 'input', target: env.input });
  assert.equal(hudSep.classList.contains('is-hidden'), false);
  env.setFooterWidth(390);
  assert.equal(hud.classList.contains('is-minimal'), true);
  assert.equal(hud.classList.contains('is-hud-clipped'), false);
  env.setFooterWidth(365);
  assert.equal(hud.classList.contains('is-hud-clipped'), true);
  env.input.textContent = '';
  env.document.dispatchEvent({ type: 'input', target: env.input });
  assert.equal(hudSep.classList.contains('is-hidden'), true);

  // 7. 重新拉宽到 760px：自动恢复完整 HUD 展示
  leftSqueezed = false;
  env.setFooterWidth(760);
  assert.equal(hud.classList.contains('is-hud-clipped'), false);
  assert.equal(hud.classList.contains('is-hide-avg'), false);
  assert.equal(hud.classList.contains('is-trim-avg-1'), false);

  // 8. 连续逐像素拖拽窗口（含临界点小幅往返抖动）：不得反复切换 display:none 或来回翻动 classList 引起闪烁
  env.setFooterWidth(665);
  assert.equal(hud.classList.contains('is-trim-avg-1'), true);
  let displayNoneWrites = 0;
  let classMutations = 0;
  let displayVal = hud.style.display || '';
  Object.defineProperty(hud.style, 'display', {
    configurable: true,
    get: () => displayVal,
    set: (v) => {
      if (v === 'none') displayNoneWrites += 1;
      displayVal = v;
    },
  });
  const origAdd = hud.classList.add.bind(hud.classList);
  const origRemove = hud.classList.remove.bind(hud.classList);
  hud.classList.add = (...args) => {
    for (const cls of args) {
      if (!hud.classList.contains(cls)) classMutations += 1;
    }
    return origAdd(...args);
  };
  hud.classList.remove = (...args) => {
    for (const cls of args) {
      if (hud.classList.contains(cls)) classMutations += 1;
    }
    return origRemove(...args);
  };
  // 8a. 同一档位内逐像素连续拖拽：不得切换 display:none，也不得产生任何 classList 变更
  for (const dragW of [665, 663, 661, 659, 657, 660, 664, 658]) {
    env.setFooterWidth(dragW);
  }
  assert.equal(displayNoneWrites, 0, 'continuous border dragging must never toggle hud display:none');
  assert.equal(classMutations, 0, 'dragging within same tier/hysteresis must not mutate HUD classes or flicker');

  // 8b. 跨越阈值降入 is-trim-avg-2 后在迟滞带内（610~628px）来回抖动，应保持稳定不回弹闪烁
  env.setFooterWidth(610);
  assert.equal(hud.classList.contains('is-trim-avg-2'), true);
  classMutations = 0;
  for (const jitterW of [612, 616, 622, 628, 618, 611]) {
    env.setFooterWidth(jitterW);
  }
  assert.equal(displayNoneWrites, 0);
  assert.equal(classMutations, 0, 'jittering inside hysteresis band after downshift must not oscillate');
  assert.equal(hud.classList.contains('is-trim-avg-2'), true);

  env.window.__studioHudUnmount();
});

test('composer_hud utilizes remaining footer space without blank gap for long model names and updates cleanly on model switch', async () => {
  const env = createFakeDOMSandbox({ cascadeId: '11111111-1111-4111-8111-111111111111', footerWidth: 758 });
  const FakeEl = env.footer.constructor;
  const hud = env.hud();
  const topHud = env.topHud();
  assert.ok(hud && topHud);
  assert.ok(topHud.querySelector('.agy-studio-hud-fold-btn'));
  assert.equal(hud.querySelector('.agy-studio-hud-fold-btn'), null);

  const leftGroup = new FakeEl('div');
  leftGroup.className = 'flex min-w-0 flex-1 items-center gap-0';
  const plusBtn = new FakeEl('button');
  const modelBtn = env.footer.querySelector('button[data-testid="model-selector-trigger"]');
  modelBtn.textContent = 'Orchestrator Gemini 4 Argon High';
  leftGroup.appendChild(plusBtn);
  leftGroup.appendChild(modelBtn);

  const rightGroup = new FakeEl('div');
  rightGroup.className = 'shrink-0 flex items-center gap-0.5';
  const permBtn = env.footer.querySelector('button[data-testid="permissions-selector-trigger"]');
  rightGroup.appendChild(permBtn);

  env.footer.children = [];
  env.footer.appendChild(leftGroup);
  env.footer.appendChild(hud);
  env.footer.appendChild(rightGroup);

  let modelWidth = 222; // Orchestrator Gemini 4 Argon High
  let rightWidth = 183; // Turbo + mic + stop
  plusBtn.getBoundingClientRect = () => ({ width: 28, height: 28 });
  modelBtn.getBoundingClientRect = () => ({ width: modelWidth, height: 28 });
  leftGroup.getBoundingClientRect = () => ({ width: 325, height: 28 });
  rightGroup.getBoundingClientRect = () => ({ width: rightWidth, height: 28 });
  permBtn.getBoundingClientRect = () => ({ width: 79, height: 28 });

  const sessionAvg = hud.querySelector('.agy-studio-hud-session-avg');
  const avgItems = sessionAvg.children;
  const ctxSeg = hud.querySelector('.agy-studio-hud-seg');
  const optBtn = hud.querySelector('.agy-studio-hud-btn');

  // 真实指标尺寸：首字=56，耗时=62，速率=56（gap 6 + 1px ::after => 63 / 131 / 193）；ctx=121
  avgItems[0].getBoundingClientRect = () => (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow') ? { width: 0, height: 0 } : { width: 56, height: 12 });
  avgItems[1].getBoundingClientRect = () => (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow') || hud.classList.contains('is-trim-avg-2') ? { width: 0, height: 0 } : { width: 62, height: 12 });
  avgItems[2].getBoundingClientRect = () => (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow') || hud.classList.contains('is-trim-avg-1') || hud.classList.contains('is-trim-avg-2') ? { width: 0, height: 0 } : { width: 56, height: 12 });
  sessionAvg.getBoundingClientRect = () => {
    if (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow')) return { width: 0, height: 0 };
    if (hud.classList.contains('is-trim-avg-2')) return { width: 63, height: 24 };
    if (hud.classList.contains('is-trim-avg-1')) return { width: 131, height: 24 };
    return { width: 193, height: 24 };
  };
  ctxSeg.getBoundingClientRect = () => (hud.classList.contains('is-minimal') ? { width: 0, height: 0 } : { width: 121, height: 24 });
  optBtn.getBoundingClientRect = () => (optBtn.classList.contains('is-hidden') ? { width: 0, height: 0 } : { width: 24, height: 24 });

  const origGetComputedStyle = env.window.getComputedStyle;
  env.window.getComputedStyle = (el) => {
    if (el === env.footer) return { display: 'flex', paddingLeft: '2px', paddingRight: '2px', columnGap: '4px', gap: '4px', backgroundColor: 'rgb(255, 255, 255)' };
    if (el === leftGroup) return { display: 'flex', flexGrow: '1', paddingLeft: '0px', paddingRight: '0px', columnGap: '0px', gap: '0px' };
    if (el === rightGroup) return { display: 'flex', flexGrow: '0', paddingLeft: '0px', paddingRight: '0px', columnGap: '2px', gap: '2px' };
    if (el === hud) return { display: 'inline-flex', paddingLeft: '2px', paddingRight: '2px', columnGap: '2px', gap: '2px' };
    if (el === sessionAvg && (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow'))) return { display: 'none' };
    if (el === optBtn && optBtn.classList.contains('is-hidden')) return { display: 'none' };
    return origGetComputedStyle(el);
  };

  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    context: { used_tokens: 283000, limit_tokens: 512000, used_percent: 55 },
    performance: {
      status: 'streaming',
      session_avg_first_token_ms: 6720,
      session_avg_duration_ms: 14380,
      session_avg_tokens_per_second: 191,
    },
    updated_at: 6000,
  });
  env.flushRAF();

  // 长模型文案下 budget = 758 - (250 + 183 + 4 + 8 + 4) = 309px；移除底栏折叠按钮后可完整容纳「首字 + 耗时 + 上下文环」（258px）
  assert.equal(hud.classList.contains('is-hide-avg'), false);
  assert.equal(hud.classList.contains('is-trim-avg-2'), false, 'must not drop down to single avg item and leave blank space');
  assert.equal(hud.classList.contains('is-trim-avg-1'), true);

  // 先切为超长模型名挤压至仅剩单指标，再切回正常短模型名：签名变更后应立即免迟滞恢复三项全量指标
  modelBtn.textContent = 'Orchestrator Gemini 4 Argon Ultra Preview';
  modelWidth = 310; // budget = 758 - 537 = 221px -> is-trim-avg-2 (63 + 121 + 6 = 190px)
  env.triggerMutations([{ target: modelBtn }]);
  await new Promise((resolve) => setTimeout(resolve, 75));
  env.flushRAF();
  assert.equal(hud.classList.contains('is-trim-avg-2'), true);

  modelBtn.textContent = 'Gemini 4 Neon';
  modelWidth = 140; // budget = 758 - 367 = 391px >= 320px -> 立刻恢复完整三项均值
  env.triggerMutations([{ target: modelBtn }]);
  await new Promise((resolve) => setTimeout(resolve, 75));
  env.flushRAF();
  assert.equal(hud.classList.contains('is-trim-avg-1'), false);
  assert.equal(hud.classList.contains('is-trim-avg-2'), false);
  assert.equal(hud.classList.contains('is-hide-avg'), false);

  env.window.__studioHudUnmount();
});

test('composer_hud unwraps nested flex spacers, groups ctx seg text baseline, and detects clipped sessionAvg overflow', async () => {
  const env = createFakeDOMSandbox({ cascadeId: '11111111-1111-4111-8111-111111111111', footerWidth: 753 });
  const FakeEl = env.footer.constructor;
  const hud = env.hud();

  const leftOuter = new FakeEl('div');
  leftOuter.className = 'flex min-w-0 flex-1 items-center gap-0';
  const leftInner = new FakeEl('div');
  leftInner.className = 'flex min-w-0 flex-1 items-center';
  const plusBtn = new FakeEl('button');
  const modelBtn = env.footer.querySelector('button[data-testid="model-selector-trigger"]');
  modelBtn.textContent = 'Gemini 4 Hydrogen Extra High';
  const emptySpacer = new FakeEl('div');
  emptySpacer.className = 'flex-1';
  leftInner.appendChild(plusBtn);
  leftInner.appendChild(modelBtn);
  leftInner.appendChild(emptySpacer);
  leftOuter.appendChild(leftInner);

  const rightGroup = new FakeEl('div');
  rightGroup.className = 'shrink-0 flex items-center';
  const permBtn = env.footer.querySelector('button[data-testid="permissions-selector-trigger"]');
  rightGroup.appendChild(permBtn);

  env.footer.children = [];
  env.footer.appendChild(leftOuter);
  env.footer.appendChild(hud);
  env.footer.appendChild(rightGroup);

  plusBtn.getBoundingClientRect = () => ({ width: 28, height: 28 });
  modelBtn.getBoundingClientRect = () => ({ width: 195, height: 28 });
  emptySpacer.getBoundingClientRect = () => ({ width: 120, height: 28 });
  leftInner.getBoundingClientRect = () => ({ width: 343, height: 28 });
  leftOuter.getBoundingClientRect = () => ({ width: 343, height: 28 });
  rightGroup.getBoundingClientRect = () => ({ width: 192, height: 28 });
  permBtn.getBoundingClientRect = () => ({ width: 192, height: 28 });

  const sessionAvg = hud.querySelector('.agy-studio-hud-session-avg');
  const avgItems = sessionAvg.children;
  const ctxSeg = hud.querySelector('.agy-studio-hud-seg');
  const segText = ctxSeg.children[1];
  assert.ok(segText?.classList.contains('agy-studio-hud-seg-text'), 'context pct and cap should share a baseline-aligned seg-text container');
  assert.ok(segText.contains(ctxSeg.querySelector('.agy-studio-hud-pct')));
  assert.ok(segText.contains(ctxSeg.querySelector('.agy-studio-hud-cap')));

  let ctxW = 115;
  let unclippedAvgW = 197;
  avgItems[0].getBoundingClientRect = () => (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow') ? { width: 0, height: 0 } : { width: 60, height: 14 });
  avgItems[1].getBoundingClientRect = () => (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow') || hud.classList.contains('is-trim-avg-2') ? { width: 0, height: 0 } : { width: 60, height: 14 });
  avgItems[2].getBoundingClientRect = () => (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow') || hud.classList.contains('is-trim-avg-1') || hud.classList.contains('is-trim-avg-2') ? { width: 0, height: 0 } : { width: 61, height: 14 });
  sessionAvg.getBoundingClientRect = () => {
    if (hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow')) return { width: 0, height: 0 };
    if (hud.classList.contains('is-trim-avg-2')) return { width: 66, height: 24 };
    if (hud.classList.contains('is-trim-avg-1')) return { width: 131, height: 24 };
    return { width: Math.min(unclippedAvgW, 180), height: 24 };
  };
  Object.defineProperty(sessionAvg, 'scrollWidth', {
    configurable: true,
    get: () => (hud.classList.contains('is-trim-avg-1') ? 131 : (hud.classList.contains('is-trim-avg-2') ? 66 : unclippedAvgW)),
  });
  ctxSeg.getBoundingClientRect = () => ({ width: ctxW, height: 24 });

  const origGetComputedStyle = env.window.getComputedStyle;
  env.window.getComputedStyle = (el) => {
    if (el === env.footer) return { display: 'flex', paddingLeft: '0px', paddingRight: '0px', columnGap: '4px', gap: '4px', backgroundColor: 'rgb(255, 255, 255)' };
    if (el === leftOuter || el === leftInner || el === emptySpacer) return { display: 'flex', flexGrow: '1', paddingLeft: '0px', paddingRight: '0px', columnGap: '0px', gap: '0px' };
    if (el === rightGroup) return { display: 'flex', flexGrow: '0', paddingLeft: '0px', paddingRight: '0px', columnGap: '2px', gap: '2px' };
    if (el === hud) return { display: 'inline-flex', paddingLeft: '1px', paddingRight: '1px', columnGap: '2px', gap: '2px' };
    if (el === sessionAvg) return { display: hud.classList.contains('is-hide-avg') || hud.classList.contains('is-narrow') ? 'none' : 'inline-flex', columnGap: '5px', gap: '5px' };
    return origGetComputedStyle(el);
  };

  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    context: { used_tokens: 78400, limit_tokens: 512000, used_percent: 15 },
    performance: {
      status: 'streaming',
      session_avg_first_token_ms: 13480,
      session_avg_duration_ms: 19400,
      session_avg_tokens_per_second: 207,
    },
    updated_at: 7000,
  });
  env.flushRAF();

  assert.equal(hud.classList.contains('is-trim-avg-1'), false, 'nested flex-1 spacer must not hide speed metric');
  assert.equal(hud.style.maxWidth, '326px');

  ctxW = 140;
  unclippedAvgW = 210;
  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    context: { used_tokens: 512000, limit_tokens: 512000, used_percent: 100 },
    performance: {
      status: 'streaming',
      session_avg_first_token_ms: 13480,
      session_avg_duration_ms: 19400,
      session_avg_tokens_per_second: 207,
    },
    updated_at: 8000,
  });
  env.flushRAF();
  assert.equal(hud.classList.contains('is-trim-avg-1'), true, 'overflowing tier-0 metrics must downshift instead of visually clipping');

  env.window.__studioHudUnmount();
});

test('HUD defers footer context ring to top bar when Antigravity native context indicator is visible', () => {
  const env = createFakeDOMSandbox({
    footerWidth: 680,
    cascadeId: '22222222-2222-4222-8222-222222222222',
  });

  const hud = env.hud();
  const topHud = env.topHud();
  const ctxSeg = hud.querySelector('.agy-studio-hud-seg');
  const ctxPop = hud.querySelector('.agy-studio-hud-ctx-pop');
  const topCtxBtn = topHud.querySelector('.agy-studio-hud-top-ctx');

  env.window.__studioOnMetricsUpdate({
    conversation_id: '22222222-2222-4222-8222-222222222222',
    source_kind: 'gateway',
    context: { used_tokens: 120000, limit_tokens: 512000, used_percent: 23 },
    performance: { status: 'ok', input_tokens: 120000, output_tokens: 800 },
    updated_at: 1000,
  });
  env.flushRAF();

  assert.equal(hud.classList.contains('is-native-ctx'), false);
  assert.equal(topHud.classList.contains('is-footer-ctx-hidden'), false);

  // 开启 2.38.0 原生上下文指示器：底栏自动收起重复上下文环，顶栏切换展示 topCtxBtn 并支持固定锚点弹窗
  const nativeBtn = env.document.createElement('button');
  nativeBtn.setAttribute('data-testid', 'context-usage-indicator');
  nativeBtn.getBoundingClientRect = () => ({ left: 520, top: 600, width: 28, height: 28 });
  env.footer.appendChild(nativeBtn);
  env.setFooterWidth(681);

  assert.equal(hud.classList.contains('is-native-ctx'), true);
  assert.equal(topHud.classList.contains('is-footer-ctx-hidden'), true);
  assert.equal(topCtxBtn.classList.contains('is-hidden'), false);

  topCtxBtn.click();
  assert.equal(ctxSeg.classList.contains('is-open'), true);
  assert.equal(ctxPop.classList.contains('is-fixed-anchor'), true);

  // 关闭原生上下文指示器后自动恢复底栏展示
  env.footer.removeChild(nativeBtn);
  env.setFooterWidth(680);
  assert.equal(hud.classList.contains('is-native-ctx'), false);
  assert.equal(topHud.classList.contains('is-footer-ctx-hidden'), false);

  env.window.__studioHudUnmount();
});
