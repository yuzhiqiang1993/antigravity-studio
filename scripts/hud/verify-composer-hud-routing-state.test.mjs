import assert from 'node:assert/strict';
import { test } from 'bun:test';
import { createFakeDOMSandbox } from './composer-hud-harness.mjs';

test('BYOK 顶栏与调度弹窗展示同一推理档位，隐藏内部路由标识', () => {
  const convId = '11111111-1111-4111-8111-111111111111';
  const env = createFakeDOMSandbox({ cascadeId: convId });
  env.window.__studioOnMetricsUpdate({
    conversation_id: convId,
    source_kind: 'gateway',
    updated_at: 5000,
    routing: {
      strategy_label: 'BYOK', provider_name: 'Magpie', quota_badge: 'BYOK',
      requested_model_id: 'byok-gpt-6-2-astra-ed9e8edc-max', runtime_model_id: 'MODEL_PLACEHOLDER_M995',
      upstream_model_id: 'gpt-6.2-astra', display_model: 'GPT-6.2-Astra Max',
    },
  });
  env.flushRAF();
  const top = env.topHud();
  const chip = top.querySelector('.agy-studio-hud-model-chip');
  const details = top.querySelector('.agy-studio-hud-hop-box');
  assert.equal(chip.textContent, 'GPT-6.2-Astra Max');
  assert.equal(chip.title, chip.textContent);
  assert.equal(details.querySelector('.is-model').textContent, chip.textContent);
  assert.equal(details.querySelector('.is-upstream').textContent, 'gpt-6.2-astra');
  assert.equal(details.querySelector('.is-response').textContent, '上游未回报');
  assert.equal(details.querySelector('.agy-studio-hud-pipe-quota').classList.contains('is-hidden'), true);
  assert.match(details.textContent, /调用模型/);
  assert.match(details.textContent, /实际发往/);
  assert.match(details.textContent, /实际响应/);
  assert.doesNotMatch(details.textContent, /ed9e8edc|PLACEHOLDER/);
  env.window.__studioOnMetricsUpdate({
    conversation_id: convId, source_kind: 'gateway', updated_at: 6000,
    routing: { display_model: 'GPT-6.2-Astra Max', response_model_id: 'MODEL_PLACEHOLDER_M995' },
  });
  env.flushRAF();
  assert.equal(details.querySelector('.is-upstream').textContent, '未记录');
  assert.equal(details.querySelector('.is-response').textContent, '内部标识');
  assert.doesNotMatch(details.textContent, /M995|ed9e8edc/);
  env.window.__studioOnMetricsUpdate({
    conversation_id: convId, source_kind: 'gateway', updated_at: 7000,
    routing: { response_model_id: 'provider/reported-only' },
    performance: { model_id: 'provider/reported-only' },
  });
  env.flushRAF();
  assert.equal(details.querySelector('.is-model').textContent, '未记录');
  assert.equal(details.querySelector('.is-upstream').textContent, '未记录');
  assert.equal(details.querySelector('.is-response').textContent, 'provider/reported-only');
  env.window.__studioHudUnmount();
});

test('composer_hud renders dual-tier routing brow, full routing popover drawer, and guards against stale slow pull replies', async () => {
  const env = createFakeDOMSandbox({ cascadeId: '11111111-1111-4111-8111-111111111111' });
  const topHud = env.topHud();
  const hud = env.hud();

  // Trigger a pending slow pull (get_metrics), then arrive a newer CDP push before pull resolves
  const initGetCall = env.bridgeCalls.find((c) => c.action === 'get_metrics');
  assert.ok(initGetCall, 'initial mount should request get_metrics');

  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    source_label: '网关实时',
    updated_at: 5000,
    context: { used_tokens: 120000, limit_tokens: 200000, used_percent: 60 },
    performance: {
      input_tokens: 30000,
      cache_read_tokens: 90000,
      output_tokens: 1800,
      first_token_ms: 920,
      duration_ms: 4200,
      tokens_per_second: 165.4,
      session_total_tokens: 250000,
      session_cost_usd: 0.041,
      status: 'ok',
      source_label: '网关实时',
    },
    routing: {
      strategy: 'FAILOVER_RELAY',
      strategy_label: '故障转移',
      is_official: true,
      is_relayed: true,
      account_email: 'backup@example.com',
      host_account_email: 'primary@example.com',
      quota_badge: '5h 82%',
      requested_model_id: 'gemini-3-pro',
      runtime_model_id: 'gemini-3-pro-high',
      upstream_model_id: 'gemini-3-pro-preview-05',
      response_model_id: 'gemini-3-pro-preview-05',
      display_model: 'Gemini 3 Pro (High)',
      decision_reason: '主账号暂不可用，切至备用账号：backup@example.com（已重试 1 次）',
      retry_count: 1,
    },
  });
  env.flushRAF();

  // Stale slow pull resolves with outdated 宿主 RPC snapshot (smaller updated_at & older reqGen)
  env.window.__studioOnBridgeReply(
    initGetCall.reqId,
    JSON.stringify({
      conversation_id: '11111111-1111-4111-8111-111111111111',
      source_kind: 'rpc',
      source_label: '实时同步',
      updated_at: 3000,
      context: { used_tokens: 10000, limit_tokens: 200000, used_percent: 5 },
      performance: { input_tokens: 10000, output_tokens: 100, status: 'ok', source_label: '实时同步' },
    })
  );
  await Promise.resolve();
  env.flushRAF();

  // Must keep pushed gateway & routing telemetry with idle "空闲中" chip
  assert.equal(topHud.querySelector('.agy-studio-hud-src-chip')?.classList.contains('is-hidden'), false);
  assert.equal(topHud.querySelector('.agy-studio-hud-src-chip')?.classList.contains('is-idle'), true);
  assert.equal(topHud.querySelector('.agy-studio-hud-src-chip')?.textContent, '空闲中');
  assert.equal(topHud.querySelector('.agy-studio-hud-pop-badge')?.textContent, '网关实时');
  const strategyTag = topHud.querySelector('.agy-studio-hud-strategy-tag');
  assert.equal(strategyTag?.textContent, '故障转移');
  assert.equal(strategyTag?.classList.contains('is-relay'), true);
  assert.equal(topHud.querySelector('.agy-studio-hud-relay-mark')?.classList.contains('is-hidden'), false);
  assert.equal(topHud.querySelector('.agy-studio-hud-account-name')?.textContent, 'backup@example.com');
  assert.match(topHud.querySelector('.agy-studio-hud-account-pill')?.title || '', /backup@example\.com/);
  assert.equal(topHud.querySelector('.agy-studio-hud-quota-pill')?.textContent, '5h 82%');
  assert.equal(topHud.querySelector('.agy-studio-hud-model-chip')?.textContent, 'Gemini 3 Pro (High)');

  // The popover shows the same model as the chip.
  const hopBox = topHud.querySelector('.agy-studio-hud-hop-box');
  assert.equal(hopBox?.classList.contains('is-hidden'), false);
  assert.match(topHud.querySelector('.agy-studio-hud-hop-reason')?.textContent || '', /主账号暂不可用，切至备用账号/);
  assert.equal(hopBox.querySelector('.is-model').textContent, 'Gemini 3 Pro (High)');
  assert.equal(hopBox.querySelector('.is-upstream').textContent, 'gemini-3-pro-preview-05');
  assert.equal(hopBox.querySelector('.is-response').textContent, 'gemini-3-pro-preview-05');
  assert.doesNotMatch(hopBox.textContent, /请求模型|运行变体|上游实际/);

  // Verify collapsed summary includes 调度路由
  const foldBtn = topHud.querySelector('.agy-studio-hud-fold-btn');
  const foldPop = topHud.querySelector('.agy-studio-hud-fold-pop');
  foldBtn.click();
  assert.ok(foldPop);
  assert.equal(foldBtn.textContent, '');
  assert.match(foldPop.textContent, /5h 82%/);
  assert.match(foldPop.textContent, /故障转移/);
  assert.match(foldPop.textContent, /backup@example\.com/);
  assert.match(foldPop.textContent, /Gemini 3 Pro \(High\)/);

  // Inactive RPC & local transcript snapshots show "空闲中" chip while preserving data source in popover badge and hiding "未经网关"
  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'rpc',
    source_label: '实时同步',
    updated_at: 6000,
    context: { used_tokens: 20000, limit_tokens: 200000, used_percent: 10 },
    performance: { input_tokens: 20000, output_tokens: 300, status: 'ok', source_label: '实时同步' },
    routing: {
      strategy: 'DIRECT_BYPASS',
      strategy_label: '未经网关',
      display_model: 'gemini-4-hydrogen',
      decision_reason: '该会话最新轮次未经过 Studio 代理网关，无法观测上游调度与账号配额',
    },
  });
  env.flushRAF();
  assert.equal(topHud.querySelector('.agy-studio-hud-src-chip')?.classList.contains('is-hidden'), false);
  assert.equal(topHud.querySelector('.agy-studio-hud-src-chip')?.classList.contains('is-idle'), true);
  assert.equal(topHud.querySelector('.agy-studio-hud-src-chip')?.textContent, '空闲中');
  assert.equal(topHud.querySelector('.agy-studio-hud-strategy-tag')?.classList.contains('is-hidden'), true);
  assert.equal(topHud.querySelector('.agy-studio-hud-model-chip')?.classList.contains('is-hidden'), false);
  assert.equal(topHud.querySelector('.agy-studio-hud-model-chip')?.textContent, 'gemini-4-hydrogen');
  assert.doesNotMatch(topHud.textContent, /已就绪|未经网关|未经过 Studio 代理网关/);
  assert.equal(topHud.querySelector('.agy-studio-hud-pop-badge')?.textContent, '实时同步');

  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'transcript',
    source_label: '本地估算',
    updated_at: 7000,
    context: { used_tokens: 15000, limit_tokens: 200000, used_percent: 7.5, model_id: 'gemini-4-hydrogen' },
    performance: null,
  });
  env.flushRAF();
  assert.equal(topHud.querySelector('.agy-studio-hud-src-chip')?.classList.contains('is-hidden'), false);
  assert.equal(topHud.querySelector('.agy-studio-hud-src-chip')?.textContent, '空闲中');
  assert.equal(topHud.querySelector('.agy-studio-hud-model-chip')?.textContent, 'gemini-4-hydrogen');
  assert.doesNotMatch(topHud.textContent, /已就绪|未经网关/);
  assert.equal(topHud.querySelector('.agy-studio-hud-pop-badge')?.textContent, '本地估算');

  // 8-way error classification & recoverable context safety tooltip
  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    source_label: '网关实时',
    updated_at: 8000,
    context: { used_tokens: 18000, limit_tokens: 200000, used_percent: 9 },
    performance: {
      input_tokens: 18000,
      output_tokens: 120,
      status: 'network_error',
      error_hint: 'context deadline exceeded',
      source_label: '网关实时',
    },
  });
  env.flushRAF();
  const netChip = topHud.querySelector('.agy-studio-hud-src-chip');
  assert.equal(netChip?.textContent, '网络中断');
  assert.equal(netChip?.classList.contains('is-warn'), true);
  assert.match(netChip?.title || '', /已保留上轮上下文/);

  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    source_label: '网关实时',
    updated_at: 9000,
    context: { used_tokens: 18000, limit_tokens: 200000, used_percent: 9 },
    performance: {
      input_tokens: 18000,
      output_tokens: 0,
      status: 'context_overflow',
      error_hint: 'prompt is too long',
      source_label: '网关实时',
    },
  });
  env.flushRAF();
  assert.equal(netChip?.textContent, '上下文超限');
  assert.equal(netChip?.classList.contains('is-danger'), true);

  // Hysteresis breakpoint check: enter <520, stay at 525, exit >=536
  env.setFooterWidth(515);
  assert.equal(hud.classList.contains('is-narrow'), true);
  env.setFooterWidth(525);
  assert.equal(hud.classList.contains('is-narrow'), true);
  env.setFooterWidth(536);
  assert.equal(hud.classList.contains('is-narrow'), false);

  env.window.__studioHudUnmount();
});

test('composer_hud ignores red low-quota icon in model selector while keeping compact red stop button fallback', async () => {
  const redNodes = new Set();
  const env = createFakeDOMSandbox({
    cascadeId: '44444444-4444-4444-8444-444444444444',
    footerWidth: 720,
    getComputedStyle: (el) => {
      if (redNodes.has(el)) {
        return {
          display: 'inline-block',
          visibility: 'visible',
          opacity: '1',
          backgroundColor: el.tagName === 'DIV' ? 'rgb(222, 85, 85)' : 'rgba(0, 0, 0, 0)',
          color: 'rgb(222, 85, 85)',
          fill: el.tagName === 'SVG' ? 'rgb(222, 85, 85)' : 'none',
          stroke: 'none',
        };
      }
      return {
        display: 'flex',
        visibility: 'visible',
        opacity: '1',
        backgroundColor: 'rgba(0, 0, 0, 0)',
        color: 'rgb(32, 33, 36)',
        fill: 'none',
        stroke: 'none',
      };
    },
  });

  // 1. 构造宿主模型选择器（含 14x14 红色低额度仪表盘 SVG）
  const modelBtn = env.document.createElement('button');
  modelBtn.setAttribute('data-testid', 'model-selector-trigger');
  modelBtn.setAttribute('aria-label', 'Select model, current: Gemini 4 Neon High');
  modelBtn.setAttribute('aria-haspopup', 'menu');
  modelBtn.getBoundingClientRect = () => ({ width: 168, height: 28, left: 40, top: 0, right: 208, bottom: 28 });
  const modelLabel = env.document.createElement('span');
  modelLabel.textContent = 'Gemini 4 Neon High';
  const lowQuotaSvg = env.document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  lowQuotaSvg.getBoundingClientRect = () => ({ width: 14, height: 14, left: 170, top: 7, right: 184, bottom: 21 });
  redNodes.add(lowQuotaSvg);
  modelBtn.appendChild(modelLabel);
  modelBtn.appendChild(lowQuotaSvg);
  env.footer.insertBefore(modelBtn, env.footer.firstChild);

  env.flushRAF();
  env.triggerMutations([{ target: env.footer }]);
  await new Promise((resolve) => setTimeout(resolve, 75));
  env.flushRAF();

  const topHud = env.topHud();
  assert.ok(topHud);
  const baseIntervalCount = env.activeIntervalCount();
  const getDurValNode = () => {
    const kvs = topHud.querySelectorAll('.agy-studio-hud-kv');
    for (const kv of kvs) {
      if (kv.children[0]?.textContent === '耗时') {
        return kv.children[1] || null;
      }
    }
    return null;
  };
  // 空白/新打开会话下，不得被模型选择器的红色低额度图标误判为“运行中”
  assert.notEqual(topHud.querySelector('.agy-studio-hud-src-chip')?.textContent, '运行中');
  assert.equal(topHud.classList.contains('is-streaming'), false);
  assert.equal(getDurValNode()?.classList.contains('is-live'), false);

  // 收到历史已完成会话快照（status: 'ok'）后，仍应保持“空闲中”且不启动实时耗时计时器
  env.window.__studioOnMetricsUpdate({
    conversation_id: '44444444-4444-4444-8444-444444444444',
    source_kind: 'gateway',
    source_label: '网关实时',
    updated_at: 1000,
    context: { used_tokens: 41400, limit_tokens: 512000, used_percent: 8.1 },
    performance: {
      input_tokens: 41400,
      output_tokens: 870,
      first_token_ms: 30520,
      duration_ms: 33030,
      tokens_per_second: 30.5,
      status: 'ok',
      source_label: '网关实时',
    },
  });
  env.flushRAF();
  env.advanceTime(2500);
  env.flushRAF();
  assert.equal(topHud.querySelector('.agy-studio-hud-src-chip')?.textContent, '空闲中');
  assert.equal(topHud.classList.contains('is-streaming'), false);
  assert.equal(getDurValNode()?.classList.contains('is-live'), false);
  assert.equal(getDurValNode()?.textContent, '33.03s');
  assert.equal(env.activeIntervalCount(), baseIntervalCount);

  // 2. 无语义标签但符合特征的紧凑纯图标红色停止按钮（28x28，内含 10x10 红色方块）仍能正确触发“运行中”与实时耗时
  const rawStopBtn = env.document.createElement('button');
  rawStopBtn.getBoundingClientRect = () => ({ width: 28, height: 28, left: 684, top: 0, right: 712, bottom: 28 });
  const stopSquare = env.document.createElement('div');
  stopSquare.getBoundingClientRect = () => ({ width: 10, height: 10, left: 693, top: 9, right: 703, bottom: 19 });
  redNodes.add(stopSquare);
  rawStopBtn.appendChild(stopSquare);
  env.footer.appendChild(rawStopBtn);
  env.triggerMutations([{ target: env.footer }]);
  await new Promise((resolve) => setTimeout(resolve, 75));
  env.flushRAF();

  assert.equal(topHud.querySelector('.agy-studio-hud-src-chip')?.textContent, '运行中');
  assert.equal(topHud.classList.contains('is-streaming'), true);
  assert.equal(getDurValNode()?.classList.contains('is-live'), true);
  assert.equal(env.activeIntervalCount(), baseIntervalCount + 1, 'real host stop button should start live duration timer');
  env.advanceTime(1250);
  env.flushRAF();
  assert.equal(getDurValNode()?.textContent, '1.25s');

  // 移除停止按钮后恢复空闲并清理实时定时器
  env.footer.removeChild(rawStopBtn);
  env.triggerMutations([{ target: env.footer }]);
  await new Promise((resolve) => setTimeout(resolve, 75));
  env.flushRAF();
  assert.equal(topHud.querySelector('.agy-studio-hud-src-chip')?.textContent, '空闲中');
  assert.equal(topHud.classList.contains('is-streaming'), false);
  assert.equal(getDurValNode()?.classList.contains('is-live'), false);
  assert.equal(env.activeIntervalCount(), baseIntervalCount);

  env.window.__studioHudUnmount();
  assert.equal(env.activeIntervalCount(), 0);
});

test('composer_hud clears stale metrics on new chat home view and keeps prompt optimize button on text input', async () => {
  const convOld = 'c0de0002-0000-4000-8000-000000000002';
  const env = createFakeDOMSandbox({ cascadeId: convOld, footerWidth: 720 });
  const body = env.convView.parentNode;

  // 侧边栏保留已选中的旧会话行（模拟切换到全新会话时宿主侧边栏仍保留 data-selected="true"）
  const sidebarRow = env.document.createElement('div');
  sidebarRow.setAttribute('data-testid', 'conversation-row-sidebar');
  sidebarRow.setAttribute('data-selected', 'true');
  sidebarRow.setAttribute('data-cascade-id', convOld);
  body.appendChild(sidebarRow);

  // 1. 先在旧会话中渲染完整的 HUD（顶条路由 + 41 轮对话 + 上下文环 + 底栏均耗时）
  env.window.__studioOnMetricsUpdate({
    conversation_id: convOld,
    source_kind: 'gateway',
    source_label: '网关实时',
    updated_at: 1000,
    context: { used_tokens: 119000, limit_tokens: 512000, used_percent: 23 },
    routing: {
      strategy_label: '重置优先',
      account_email: 'primary-account@example.test',
      quota_badge: '5h 82.30%',
      display_model: 'gemini-4-neon-xhigh',
    },
    performance: {
      input_tokens: 119000,
      output_tokens: 1100,
      first_token_ms: 12150,
      duration_ms: 17510,
      tokens_per_second: 109,
      session_avg_first_token_ms: 12150,
      session_avg_duration_ms: 17510,
      session_avg_tokens_per_second: 264,
      session_steps_count: 41,
      session_request_count: 439,
      session_total_tokens: 117300000,
      session_cost_usd: 87.068,
      status: 'ok',
      source_label: '网关实时',
    },
  });
  env.flushRAF();
  assert.equal(env.topHud().classList.contains('is-empty'), false);
  assert.equal(env.hud().classList.contains('is-empty'), false);
  assert.equal(env.hud().querySelector('.agy-studio-hud-seg').classList.contains('is-hidden'), false);
  assert.equal(env.hud().querySelector('.agy-studio-hud-session-avg').classList.contains('is-hidden'), false);

  // 2. 模拟切换到全新会话主页（.agy-home + home-greeting，无 conversation-view，
  //    且局部 Composer Fiber 显式传 cascadeId: undefined / inExistingConversation: false，外层 Layout Fiber 仍残留旧 cascadeId）
  body.removeChild(env.convView);
  const homeRoot = env.document.createElement('div');
  homeRoot.className = 'agy-home w-full h-full flex';
  const dropScope = env.document.createElement('div');
  dropScope.setAttribute('data-media-drop-scope', '');
  const greeting = env.document.createElement('div');
  greeting.setAttribute('data-testid', 'home-greeting');
  greeting.textContent = "Good to see you, Developer. What's next?";
  const homeCard = env.document.createElement('div');
  homeCard.className = 'surface-composer-card';
  const homeInput = env.document.createElement('div');
  homeInput.setAttribute('contenteditable', 'true');
  const homeFooter = env.document.createElement('div');
  homeFooter.className = 'agy-composer-footer';
  const homeModelBtn = env.document.createElement('button');
  homeModelBtn.setAttribute('data-testid', 'model-selector-trigger');
  homeModelBtn.textContent = 'Gemini 4 Neon High';
  homeFooter.appendChild(homeModelBtn);
  homeCard.appendChild(homeInput);
  homeCard.appendChild(homeFooter);
  dropScope.appendChild(greeting);
  dropScope.appendChild(homeCard);
  homeRoot.appendChild(dropScope);
  body.appendChild(homeRoot);

  // 模拟 React Fiber：局部 Composer 显式无会话，外层 Layout 仍有旧会话 ID
  const outerLayoutFiber = { memoizedProps: { cascadeId: convOld }, return: null };
  const localComposerFiber = {
    memoizedProps: { cascadeId: undefined, draftScopeKey: '__home__', inExistingConversation: false },
    return: outerLayoutFiber,
  };
  homeFooter['__reactFiber$test'] = localComposerFiber;

  const beforeBridgeLen = env.bridgeCalls.length;
  env.triggerMutations([{ target: body }]);
  await new Promise((resolve) => setTimeout(resolve, 75));
  env.flushRAF();

  const newHud = homeFooter.querySelector('[data-studio-hud="1"]');
  const newTop = dropScope.querySelector('[data-studio-hud-top="1"]') || env.document.querySelector('[data-studio-hud-top="1"]');
  assert.ok(newHud, 'HUD host container should mount on new chat footer for prompt optimize entry');
  assert.ok(newTop, 'Top HUD node should remain in empty hidden state');
  assert.equal(newTop.classList.contains('is-empty'), true, 'New chat must hide top HUD strip completely');
  assert.equal(newHud.classList.contains('is-empty'), true, 'New chat must hide bottom HUD telemetry');
  assert.equal(newHud.querySelector('.agy-studio-hud-seg').classList.contains('is-hidden'), true);
  assert.equal(newHud.querySelector('.agy-studio-hud-session-avg').classList.contains('is-hidden'), true);

  // 确认 get_metrics 请求发送的是空 conversationId，绝不借用侧边栏或外层 Fiber 的旧 ID
  const getMetricsCalls = env.bridgeCalls.slice(beforeBridgeLen).filter((c) => c.action === 'get_metrics');
  assert.ok(getMetricsCalls.length >= 1);
  assert.equal(getMetricsCalls[getMetricsCalls.length - 1].conversationId, '');

  // 即使后台继续广播旧会话的实时更新，新会话 HUD 也必须保持空白隐藏
  env.window.__studioOnMetricsUpdate({
    conversation_id: convOld,
    source_kind: 'gateway',
    updated_at: 2000,
    context: { used_tokens: 125000, limit_tokens: 512000, used_percent: 24 },
    performance: { input_tokens: 125000, output_tokens: 1200, status: 'ok' },
  });
  env.flushRAF();
  assert.equal(newTop.classList.contains('is-empty'), true);
  assert.equal(newHud.classList.contains('is-empty'), true);

  // 3. 无输入文字时优化按钮隐藏；输入文字后优化按钮显示且点击可用，同时仍不展示 HUD 统计信息
  const optBtn = newHud.querySelector('.agy-studio-hud-btn');
  assert.ok(optBtn);
  assert.equal(optBtn.classList.contains('is-hidden'), true);

  homeInput.textContent = '帮我排查新会话 HUD 残留问题';
  env.document.dispatchEvent({ type: 'input', target: homeInput });
  assert.equal(optBtn.classList.contains('is-hidden'), false, 'Typing text in new chat must show optimize prompt button');
  assert.equal(newTop.classList.contains('is-empty'), true, 'Typing in new chat must still keep top HUD hidden');
  assert.equal(newHud.classList.contains('is-empty'), true, 'Bottom HUD remains telemetry-empty while showing optimize button');

  const beforeOptLen = env.bridgeCalls.length;
  optBtn.click();
  const optCall = env.bridgeCalls.slice(beforeOptLen).find((c) => c.action === 'optimize_prompt');
  assert.ok(optCall, 'Clicking optimize button in new chat should invoke optimize_prompt');
  assert.equal(optCall.conversationId, '');
  assert.equal(optCall.text, '帮我排查新会话 HUD 残留问题');

  // 4. 即使没有 .agy-home / home-greeting（如移动端首页 pdd），只要 Composer Fiber 显式声明 conversationId: undefined，
  //    也绝不能穿透拿到外层 Layout 的旧 cascadeId 或侧边栏选中行
  homeRoot.className = 'w-full h-full flex';
  dropScope.removeChild(greeting);
  homeFooter['__reactFiber$test'] = {
    memoizedProps: { conversationId: undefined },
    return: outerLayoutFiber,
  };
  const beforeMobileLen = env.bridgeCalls.length;
  env.window.__studioOnMetricsUpdate({ request_refresh: true });
  const mobileMetricsCalls = env.bridgeCalls.slice(beforeMobileLen).filter((c) => c.action === 'get_metrics');
  assert.ok(mobileMetricsCalls.length >= 1);
  assert.equal(mobileMetricsCalls[mobileMetricsCalls.length - 1].conversationId, '');
  assert.equal(newTop.classList.contains('is-empty'), true);

  env.window.__studioHudUnmount();
});

test('composer_hud forwards domModelLabel and clears stale pool account/model on disconnect refresh or bridge timeout', async () => {
  const convId = '77777777-7777-4777-8777-777777777777';
  const env = createFakeDOMSandbox({ cascadeId: convId });
  const initCall = env.bridgeCalls.findLast((c) => c.action === 'get_metrics');
  assert.ok(initCall);
  assert.equal(initCall.domModelLabel, 'Gemini 4 Hydrogen Extra');

  // 1. 模拟接入 Studio 时的账号池调度状态
  env.window.__studioOnBridgeReply(
    initCall.reqId,
    JSON.stringify({
      conversation_id: convId,
      source_kind: 'gateway',
      source_label: '网关实时',
      updated_at: 1000,
      context: { used_tokens: 280000, limit_tokens: 1000000, used_percent: 28, model_id: 'gemini-4-hydrogen-xhigh' },
      performance: {
        input_tokens: 280000,
        output_tokens: 10900,
        session_total_tokens: 255300000,
        session_cost_usd: 80.92,
        quota_badge: '5h 40.78%',
        model_id: 'gemini-4-hydrogen-xhigh',
        status: 'ok',
        source_label: '网关实时',
      },
      routing: {
        strategy: 'RESET_FIRST',
        strategy_label: '重置优先',
        is_official: true,
        is_relayed: true,
        account_email: 'pool-account@example.test',
        host_account_email: 'owner@example.test',
        quota_badge: '5h 40.78%',
        requested_model_id: 'gemini-4-hydrogen-xhigh',
        runtime_model_id: 'gemini-4-hydrogen-xhigh',
        display_model: 'gemini-4-hydrogen-xhigh',
      },
    })
  );
  await new Promise((resolve) => setTimeout(resolve, 10));
  env.flushRAF();

  const topHud = env.topHud();
  assert.ok(topHud);
  assert.equal(topHud.querySelector('.agy-studio-hud-strategy-tag')?.textContent, '重置优先');
  assert.equal(topHud.querySelector('.agy-studio-hud-account-name')?.textContent, 'pool-account@example.test');
  assert.equal(topHud.querySelector('.agy-studio-hud-quota-pill')?.textContent, '5h 40.78%');
  assert.equal(topHud.querySelector('.agy-studio-hud-model-chip')?.classList.contains('is-hidden'), false);
  assert.equal(topHud.querySelector('.agy-studio-hud-model-chip')?.textContent, 'gemini-4-hydrogen-xhigh');

  // 2. 用户切换模型为 Orchestrator Gemini 4 Carbon High，且收到刷新信标或通信超时失联：
  // 主动携带最新 domModelLabel，并在失联时自动清除残留的策略、池账号与配额，同步当前选中模型
  const modelBtn = env.footer.querySelector('button[data-testid="model-selector-trigger"]');
  modelBtn.textContent = 'Orchestrator Gemini 4 Carbon High';
  env.window.__studioOnMetricsUpdate(JSON.stringify({ request_refresh: true, updated_at: 2000 }));
  const refreshCall = env.bridgeCalls.findLast((c) => c.action === 'get_metrics');
  assert.ok(refreshCall);
  assert.equal(refreshCall.domModelLabel, 'Orchestrator Gemini 4 Carbon High');

  env.window.__studioOnBridgeReply(refreshCall.reqId, JSON.stringify({ ok: false, error: '请求 Studio 后端超时' }));
  await new Promise((resolve) => setTimeout(resolve, 10));
  env.flushRAF();

  assert.equal(topHud.querySelector('.agy-studio-hud-strategy-tag')?.classList.contains('is-hidden'), true);
  assert.equal(topHud.querySelector('.agy-studio-hud-account-pill')?.classList.contains('is-hidden'), true);
  assert.equal(topHud.querySelector('.agy-studio-hud-quota-pill')?.classList.contains('is-hidden'), true);
  assert.equal(topHud.querySelector('.agy-studio-hud-model-chip')?.textContent, 'gemini-4-carbon-high');
  assert.doesNotMatch(topHud.textContent, /重置优先|pool-account|40\.78%/);
  assert.equal(env.hud().querySelector('.agy-studio-hud-cap').textContent, '');

  // 3. 直连态（source_label: 本地记录）下浮窗不展示冗余的「本地记录」徽章，避免误导用户
  env.window.__studioOnMetricsUpdate(
    JSON.stringify({
      conversation_id: convId,
      source_kind: 'session_db',
      source_label: '本地记录',
      updated_at: 3000,
      context: { used_tokens: 227000, limit_tokens: 512000, used_percent: 44, source_label: '本地记录', model_id: 'gemini-4-carbon-high' },
      performance: {
        input_tokens: 227000,
        output_tokens: 166,
        status: 'ok',
        source_label: '本地记录',
        model_id: 'gemini-4-carbon-high',
      },
      routing: { is_official: true, display_model: 'gemini-4-carbon-high' },
    })
  );
  env.flushRAF();
  assert.doesNotMatch(topHud.textContent, /本地记录/);
  assert.doesNotMatch(env.hud().textContent, /本地记录/);
  assert.equal(env.hud().querySelector('.agy-studio-hud-pop-src')?.classList.contains('is-hidden'), true);

  env.window.__studioHudUnmount();
});

test('HUD masks routed, host, and subagent emails when Antigravity Hide name and email is enabled', () => {
  const convId = '33333333-3333-4333-8333-333333333333';
  const env = createFakeDOMSandbox({ cascadeId: convId });
  let hideAccountInfo = true;
  env.footer['__reactFiber$test'] = {
    memoizedProps: {
      value: {
        getState() {
          return {
            getPrefValue(key) {
              return key === 'hideAccountInfo' ? hideAccountInfo : undefined;
            },
          };
        },
      },
    },
    return: null,
  };

  const topHud = env.topHud();
  const payload = {
    conversation_id: convId,
    source_kind: 'gateway',
    updated_at: 2000,
    context: { used_tokens: 64000, limit_tokens: 512000, used_percent: 12 },
    performance: { status: 'streaming', input_tokens: 64000, output_tokens: 120 },
    routing: {
      strategy: 'STICKY_SESSION',
      strategy_label: '粘性会话',
      is_relayed: true,
      account_email: 'alice.secret@example.test',
      host_account_email: 'bob.host@example.com',
      decision_reason: '沿用当前会话绑定账号: alice.secret@example.test',
      display_model: 'gemini-4-neon-high',
      quota_badge: '88%',
    },
    subagents: {
      active_count: 1,
      items: [{
        id: 'sa-1',
        role: 'Researcher',
        status: 'streaming',
        strategy: 'FAILOVER',
        strategy_label: '故障转移',
        is_relayed: true,
        account_email: 'worker.pool@example.test',
        host_account_email: 'bob.host@example.com',
        quota_badge: '92%',
      }],
    },
  };

  env.window.__studioOnMetricsUpdate(JSON.stringify(payload));
  env.flushRAF();

  const accPill = topHud.querySelector('.agy-studio-hud-account-pill');
  const accName = topHud.querySelector('.agy-studio-hud-account-name');
  const hopAccNodes = topHud.querySelectorAll('.agy-studio-hud-hop-node').filter((n) => n.classList.contains('is-acc'));
  const subAcc = topHud.querySelector('.agy-studio-hud-sa-acc');

  assert.equal(accName.textContent, 'alic***ret@example.test');
  assert.equal(hopAccNodes.length, 2);
  assert.equal(hopAccNodes[0].textContent, 'alic***ret@example.test');
  assert.equal(hopAccNodes[1].textContent, 'alic***ret@example.test');
  assert.equal(subAcc.textContent, 'work***ool@example.test');
  assert.doesNotMatch(topHud.textContent, /alice\.secret|bob\.host|worker\.pool/);
  assert.doesNotMatch(accPill.title, /alice\.secret|bob\.host/);
  assert.doesNotMatch(subAcc.title, /worker\.pool|bob\.host/);

  // 关闭宿主隐藏姓名邮箱开关后，下次渲染恢复明文
  hideAccountInfo = false;
  env.window.__studioOnMetricsUpdate(JSON.stringify({ ...payload, updated_at: 2100 }));
  env.flushRAF();
  assert.equal(accName.textContent, 'alice.secret@example.test');
  assert.equal(topHud.querySelector('.agy-studio-hud-sa-acc').textContent, 'worker.pool@example.test');

  // 顶栏一键隐私按钮：点击即刻脱敏并持久化，再次点击恢复明文
  const privacyBtn = topHud.querySelector('.agy-studio-hud-privacy-btn');
  assert.ok(privacyBtn);
  assert.equal(privacyBtn.getAttribute('aria-pressed'), 'false');
  privacyBtn.click();
  assert.equal(privacyBtn.getAttribute('aria-pressed'), 'true');
  assert.equal(privacyBtn.classList.contains('is-active'), true);
  assert.equal(env.storage.get('agy_studio_hud_privacy'), '1');
  assert.equal(accName.textContent, 'alic***ret@example.test');
  assert.equal(topHud.querySelector('.agy-studio-hud-sa-acc').textContent, 'work***ool@example.test');
  assert.doesNotMatch(topHud.textContent, /alice\.secret|bob\.host|worker\.pool/);

  privacyBtn.click();
  assert.equal(privacyBtn.getAttribute('aria-pressed'), 'false');
  assert.equal(env.storage.get('agy_studio_hud_privacy'), '0');
  assert.equal(accName.textContent, 'alice.secret@example.test');

  env.window.__studioHudUnmount();
});

test('HUD uses the decision key across languages even if the detailed reason changes', () => {
  const env = createFakeDOMSandbox({ cascadeId: '11111111-1111-4111-8111-111111111111' });
  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    language: 'ja-JP', source_kind: 'gateway', updated_at: 1000,
    context: { used_tokens: 80000, limit_tokens: 512000, used_percent: 16 },
    performance: { status: 'ok', input_tokens: 80000, output_tokens: 500 },
    routing: {
      account_email: 'test@example.test', strategy: 'RESET_FIRST', strategy_label: 'Reset First',
      decision_reason: 'test@example.test に送信しました', decision_reason_key: 'routeWeeklyReset',
    },
  });
  env.flushRAF();
  const reason = env.topHud().querySelector('.agy-studio-hud-hop-reason');
  assert.equal(reason.textContent, '週次リセットが早い順');
  env.window.__studioOnMetricsUpdate({ request_refresh: true, language: 'ko-KR' });
  env.flushRAF();
  assert.equal(reason.textContent, '주간 초기화가 빠른 순');
  env.window.__studioHudUnmount();
});

test('HUD perf popover refines decision reason copy without duplicate email in zh-CN and en-US', () => {
  const convId = '44444444-4444-4444-8444-444444444444';
  const env = createFakeDOMSandbox({ cascadeId: convId });
  const topHud = env.topHud();

  env.window.__studioOnMetricsUpdate({
    conversation_id: convId,
    source_kind: 'gateway',
    source_label: '网关实时',
    updated_at: 1000,
    context: { used_tokens: 80000, limit_tokens: 512000, used_percent: 16 },
    performance: { status: 'ok', input_tokens: 80000, output_tokens: 500 },
    routing: {
      strategy: 'RESET_FIRST',
      strategy_label: '重置优先',
      account_email: 'reset.owner@example.test',
      display_model: 'gemini-4-hydrogen',
      decision_reason: '按周额度重置时间优先分配给 reset.owner@example.test',
    },
  });
  env.flushRAF();

  const reasonNode = topHud.querySelector('.agy-studio-hud-hop-reason');
  assert.equal(reasonNode?.textContent, '按周重置时间优先');
  assert.equal(reasonNode?.classList.contains('is-hidden'), false);
  env.window.__studioOnMetricsUpdate({ request_refresh: true, language: 'ja-JP' });
  env.flushRAF();
  assert.equal(reasonNode.textContent, '週次リセットが早い順');
  assert.equal(topHud.querySelector('.agy-studio-hud-strategy-tag').textContent, 'リセット順');
  env.window.__studioOnMetricsUpdate({ request_refresh: true, language: 'fr-FR' });
  env.flushRAF();
  assert.equal(reasonNode.textContent, 'Earliest weekly reset');
  assert.equal(topHud.querySelector('.agy-studio-hud-strategy-tag').textContent, 'Reset First');
  assert.doesNotMatch(topHud.textContent, /[\u4e00-\u9fff]/);

  env.window.__studioOnMetricsUpdate({
    conversation_id: convId,
    language: 'en-US',
    source_kind: 'gateway',
    source_label: 'Gateway Live',
    updated_at: 2000,
    context: { used_tokens: 80000, limit_tokens: 512000, used_percent: 16 },
    performance: { status: 'ok', input_tokens: 80000, output_tokens: 500 },
    routing: {
      strategy: 'RESET_FIRST',
      strategy_label: 'Reset First',
      account_email: 'reset.owner@example.test',
      display_model: 'gemini-4-hydrogen',
      decision_reason: 'Prioritized by earliest weekly reset: reset.owner@example.test',
    },
  });
  env.flushRAF();

  assert.equal(reasonNode?.textContent, 'Earliest weekly reset');
  assert.equal(/[\u4e00-\u9fff]/.test(topHud.textContent || ''), false);

  env.window.__studioHudUnmount();
});
