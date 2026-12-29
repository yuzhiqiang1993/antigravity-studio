import assert from 'node:assert/strict';
import { test } from 'bun:test';
import { createFakeDOMSandbox, matrixTextMap, kvTextMap } from './composer-hud-harness.mjs';

test('子代理模型按各自请求展示，实际回包到达后刷新对应卡片', () => {
  const convId = '11111111-1111-4111-8111-111111111111';
  const env = createFakeDOMSandbox({ cascadeId: convId });
  const items = [
    { id: 'child-a', role: '活动日志展示', status: 'streaming', model_id: 'MODEL_PLACEHOLDER_M995',
      display_model: 'GPT-6.2-Astra (Max)', upstream_model_id: 'gpt-6.2-astra',
      strategy_label: 'BYOK', quota_badge: 'BYOK', provider_name: 'Magpie' },
    { id: 'child-b', role: '拓扑模型展示', status: 'streaming', display_model: 'MODEL_PLACEHOLDER_M995',
      policy_match: 'global:official_default' },
  ];
  function update(updated_at) {
    env.window.__studioOnMetricsUpdate({ conversation_id: convId, updated_at, source_kind: 'gateway',
      routing: { display_model: 'Parent model' }, subagents: { active_count: 2, total_count: 2, items } });
    env.flushRAF();
    return env.topHud().querySelector('.agy-studio-hud-sa-list').children;
  }
  let cards = update(1000);
  const model = (card) => card.querySelector('.agy-studio-hud-sa-model');
  assert.equal(model(cards[0]).textContent, 'GPT-6.2-Astra (Max)');
  assert.match(model(cards[0]).title, /实际发往 · gpt-6.2-astra\n实际响应 · 上游未回报/);
  assert.equal(cards[0].querySelector('.agy-studio-hud-sa-quota'), null);
  assert.equal(model(cards[1]).textContent, '未记录');
  assert.doesNotMatch(model(cards[1]).title, /PLACEHOLDER|child-b|Parent model|Astra/);
  items[0].response_model_id = 'provider-snapshot';
  cards = update(2000);
  assert.equal(model(cards[0]).textContent, 'GPT-6.2-Astra (Max) → provider-snapshot');
  assert.match(model(cards[0]).title, /实际响应 · provider-snapshot/);
  assert.equal(model(cards[1]).textContent, '未记录');
  env.window.__studioHudUnmount();
});

test('composer_hud shows active subagents, hides finished-only history pills, and tracks host stop button state', async () => {
  const env = createFakeDOMSandbox({ cascadeId: '11111111-1111-4111-8111-111111111111' });
  const topHud = env.topHud();
  const hud = env.hud();

  // 1. Finished historical subagents (active_count === 0) must NOT clutter top bar with "N 子代理"
  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    source_label: '网关实时',
    updated_at: 1000,
    context: { used_tokens: 40000, limit_tokens: 200000, used_percent: 20, model_id: 'gemini-4-hydrogen' },
    performance: { input_tokens: 40000, output_tokens: 300, status: 'ok', source_label: '网关实时' },
    subagents: {
      total_count: 8,
      active_count: 0,
      done_count: 8,
      total_tokens: 90000,
      estimated_cost_usd: 0.12,
      items: [{ id: 's-old', role: 'cdp-engine', status: 'done', action_label: '待命 / 已完成' }],
    },
  });
  env.flushRAF();
  const subPill = topHud.querySelector('.agy-studio-hud-subagent-trigger');
  const subPop = topHud.querySelector('.agy-studio-hud-subagent-pop');
  assert.ok(subPill && subPop);
  assert.equal(subPop.parentElement?.classList.contains('agy-studio-hud-top-inner'), true);
  assert.equal(subPill?.classList.contains('is-hidden'), true);
  assert.equal(topHud.querySelector('.agy-studio-hud-src-chip')?.textContent, '空闲中');

  // 2. Host Stop/Cancel button active between LLM turns -> shows "运行中" instead of false "空闲中"
  const stopBtn = env.document.createElement('button');
  stopBtn.setAttribute('data-testid', 'cancel-button');
  env.footer.appendChild(stopBtn);
  env.triggerMutations([{ target: env.footer }]);
  await new Promise((resolve) => setTimeout(resolve, 75));
  env.flushRAF();
  assert.equal(topHud.querySelector('.agy-studio-hud-src-chip')?.textContent, '运行中');
  assert.equal(topHud.querySelector('.agy-studio-hud-src-chip')?.classList.contains('is-live'), true);
  assert.equal(topHud.classList.contains('is-streaming'), true);

  // Removing stop button returns cleanly to "空闲中"
  env.footer.removeChild(stopBtn);
  env.triggerMutations([{ target: env.footer }]);
  await new Promise((resolve) => setTimeout(resolve, 75));
  env.flushRAF();
  assert.equal(topHud.querySelector('.agy-studio-hud-src-chip')?.textContent, '空闲中');
  assert.equal(topHud.classList.contains('is-streaming'), false);

  // 3. Single and parallel active subagents take priority when parent waits, and never leak finished items
  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    source_label: '网关实时',
    updated_at: 2000,
    context: { used_tokens: 40000, limit_tokens: 200000, used_percent: 20 },
    performance: { input_tokens: 40000, output_tokens: 300, status: 'ok', source_label: '网关实时' },
    subagents: {
      total_count: 9,
      active_count: 1,
      done_count: 8,
      items: [
        { id: 's-1', role: 'UI Visual Reviewer', status: 'streaming', action_label: '查看文件', duration_ms: 14200 },
        { id: 's-old', role: 'cdp-engine', status: 'done', action_label: '待命 / 已完成' },
      ],
    },
  });
  env.flushRAF();
  assert.equal(topHud.querySelector('.agy-studio-hud-src-chip')?.textContent, '子代理运行中');
  assert.equal(subPill?.classList.contains('is-hidden'), false);
  assert.equal(subPill?.querySelector('.agy-studio-hud-sa-label')?.textContent, '1 个子代理');
  assert.equal(subPop?.querySelector('.agy-studio-hud-pop-src')?.textContent, '1 运行中');
  assert.equal(subPop?.querySelector('.agy-studio-hud-sa-list')?.children.length, 1);
  assert.match(subPop?.querySelector('.agy-studio-hud-sa-name')?.textContent || '', /UI Visual Reviewer/);
  assert.equal(subPop?.querySelector('.agy-studio-hud-sa-state')?.textContent, '查看文件');
  assert.equal(subPop?.querySelector('.agy-studio-hud-sa-live-stats')?.textContent, '14.2s');
  assert.equal(topHud.querySelector('.agy-studio-hud-fold-btn')?.classList.contains('is-live'), true);

  // 点击子代理胶囊展示详情弹窗，点击弹窗内部保持打开
  assert.equal(subPop.classList.contains('is-open'), false);
  subPill.click();
  assert.equal(subPop.classList.contains('is-open'), true);
  subPop.dispatchEvent({ type: 'click', target: subPop });
  assert.equal(subPop.classList.contains('is-open'), true);

  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    source_label: '网关实时',
    updated_at: 3000,
    context: { used_tokens: 40000, limit_tokens: 200000, used_percent: 20 },
    performance: { input_tokens: 40000, output_tokens: 300, status: 'ok', source_label: '网关实时' },
    subagents: {
      total_count: 10,
      active_count: 2,
      done_count: 8,
      total_tokens: 185000,
      estimated_cost_usd: 0.145,
      items: [
        {
          id: 's-1',
          role: 'Tencent Cloud Browser Navigator',
          type_name: 'browser',
          status: 'streaming',
          action_label: '编辑文件',
          action_target: '/workspace/fixture/src/config.ts',
          display_model: 'gemini-4-hydrogen-tiered-high',
          policy_match: 'global:official_default',
          strategy: 'RESET_FIRST',
          strategy_label: '重置优先',
          is_official: true,
          is_relayed: true,
          account_email: 'relayacct@unit.test',
          host_account_email: 'hostacct.id.test@unit.test',
          quota_badge: '5h 82.40%',
          duration_ms: 9300,
          tokens_per_second: 192,
          total_tokens: 146000,
          estimated_cost_usd: 0.102,
        },
        {
          id: 's-2',
          role: 'frontend-ui',
          type_name: 'worker',
          status: 'streaming',
          action_label: '模型思考',
          display_model: 'claude-sonnet-4-6',
          policy_match: 'role:worker',
          strategy: 'STICKY_SESSION',
          strategy_label: '粘性会话',
          is_official: true,
          is_relayed: false,
          account_email: 'peeracct@unit.test',
          quota_badge: '5h 14.50%',
          duration_ms: 8100,
          total_tokens: 39000,
          estimated_cost_usd: 0.043,
        },
      ],
    },
  });
  env.flushRAF();
  assert.equal(topHud.querySelector('.agy-studio-hud-src-chip')?.textContent, '2 代理并行');
  assert.equal(subPill?.querySelector('.agy-studio-hud-sa-label')?.textContent, '2 个子代理');
  assert.equal(subPop?.querySelector('.agy-studio-hud-sa-list')?.children.length, 2);
  const firstCard = subPop?.querySelector('.agy-studio-hud-sa-list')?.children[0];
  const secondCard = subPop?.querySelector('.agy-studio-hud-sa-list')?.children[1];
  assert.equal(firstCard?.querySelector('.agy-studio-hud-sa-name')?.textContent, 'Tencent Cloud Browser Navigator');
  assert.equal(firstCard?.querySelector('.agy-studio-hud-sa-kind')?.textContent, 'browser');
  assert.equal(firstCard?.querySelector('.agy-studio-hud-sa-state')?.textContent, '编辑文件');
  assert.equal(firstCard?.querySelector('.agy-studio-hud-sa-strat')?.textContent, '重置优先');
  assert.equal(firstCard?.querySelector('.agy-studio-hud-relay-mark')?.textContent, '⇄');
  assert.equal(firstCard?.querySelector('.agy-studio-hud-sa-acc')?.textContent, 'relayacct@unit.test');
  assert.equal(firstCard?.querySelector('.agy-studio-hud-sa-quota')?.textContent, '5h 82.40%');
  assert.equal(firstCard?.querySelector('.agy-studio-hud-sa-quota')?.classList.contains('is-ok'), true);
  assert.equal(firstCard?.querySelector('.agy-studio-hud-sa-model')?.textContent, 'gemini-4-hydrogen-tiered-high');
  assert.equal(firstCard?.querySelector('.agy-studio-hud-sa-policy')?.textContent, '全局默认');
  assert.equal(firstCard?.querySelector('.agy-studio-hud-sa-target')?.textContent, '↳ config.ts');
  assert.equal(firstCard?.querySelector('.agy-studio-hud-sa-live-stats')?.textContent, '9.3s · 192 t/s');
  assert.equal(firstCard?.querySelector('.agy-studio-hud-sa-stats')?.textContent, '146K · $0.10');

  assert.equal(secondCard?.querySelector('.agy-studio-hud-sa-name')?.textContent, 'frontend-ui');
  assert.equal(secondCard?.querySelector('.agy-studio-hud-sa-kind')?.textContent, 'worker');
  assert.equal(secondCard?.querySelector('.agy-studio-hud-sa-relay-mark'), null);
  assert.equal(secondCard?.querySelector('.agy-studio-hud-sa-acc')?.textContent, 'peeracct@unit.test');
  assert.equal(secondCard?.querySelector('.agy-studio-hud-sa-quota')?.classList.contains('is-danger'), true);
  assert.equal(secondCard?.querySelector('.agy-studio-hud-sa-policy')?.textContent, '角色规则 · worker');

  // 当活跃子代理全部结束时，胶囊隐藏且已打开的子代理弹窗随之收起
  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    source_label: '网关实时',
    updated_at: 4000,
    context: { used_tokens: 40000, limit_tokens: 200000, used_percent: 20 },
    performance: { input_tokens: 40000, output_tokens: 300, status: 'ok', source_label: '网关实时' },
    subagents: { total_count: 10, active_count: 0, done_count: 10, items: [] },
  });
  env.flushRAF();
  assert.equal(subPill?.classList.contains('is-hidden'), true);
  assert.equal(subPop.classList.contains('is-open'), false);

  env.window.__studioHudUnmount();
});

test('composer_hud opens perf popover when hovering metrics row and displays session steps and average latencies', async () => {
  const env = createFakeDOMSandbox({ cascadeId: '11111111-1111-4111-8111-111111111111' });
  const topHud = env.topHud();
  const perfPop = topHud.querySelector('.agy-studio-hud-perf-pop');
  const metricsRow = topHud.querySelector('.agy-studio-hud-metrics-row');
  const topTrigger = topHud.querySelector('.agy-studio-hud-top-trigger');
  const subPill = topHud.querySelector('.agy-studio-hud-subagent-trigger');
  const subPop = topHud.querySelector('.agy-studio-hud-subagent-pop');
  assert.ok(perfPop && metricsRow && topTrigger && subPill && subPop);

  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    source_label: '生成回复',
    context: { used_tokens: 80000, limit_tokens: 200000, used_percent: 40, steps_count: 14 },
    performance: {
      input_tokens: 80000,
      cache_read_tokens: 60000,
      output_tokens: 520,
      first_token_ms: 1450,
      duration_ms: 3200,
      started_at_ms: 1700000005000,
      tokens_per_second: 195.2,
      session_steps_count: 14,
      session_request_count: 29,
      session_avg_first_token_ms: 6820,
      session_avg_duration_ms: 12450,
      session_avg_tokens_per_second: 245.6,
      session_input_tokens: 250000,
      session_cache_read_tokens: 200000,
      session_cache_write_tokens: 10000,
      session_output_tokens: 52000,
      session_reasoning_tokens: 12000,
      session_total_tokens: 512000,
      estimated_cost_usd: 0.012,
      session_cost_usd: 0.34,
      status: 'streaming',
      action_kind: 'responding',
      action_label: '生成回复',
      source_label: '生成回复',
    },
    subagents: {
      total_count: 1,
      active_count: 1,
      done_count: 0,
      items: [{ id: 's-1', role: 'verifier', status: 'streaming', action_label: '执行命令' }],
    },
  });
  env.flushRAF();

  const mx = matrixTextMap(topHud);
  assert.equal(mx.get('输入')?.turnVal, '140K');
  assert.equal(mx.get('输入')?.sessVal, '460K');
  assert.equal(mx.get('输入')?.sessNote, '未缓存 250K');
  assert.equal(mx.get('缓存')?.sessVal, '200K');
  assert.equal(mx.get('缓存')?.sessNote, '命中 43% · 写 10K');
  assert.equal(topHud.querySelector('.agy-studio-hud-m-cache')?.querySelector('.agy-studio-hud-v')?.classList.contains('is-ok'), false, '本轮缓存命中 36% 处于中性区间');
  assert.equal(mx.get('输出')?.sessVal, '52K');
  assert.equal(mx.get('输出')?.sessNote, '思考 12K');
  assert.equal(mx.get('首字')?.sessVal, '6.82 s');
  assert.equal(mx.get('耗时')?.sessVal, '12.45 s');
  assert.equal(mx.get('速率')?.sessVal, '245.6 t/s');
  const summary = env.hud().querySelector('.agy-studio-hud-session-avg');
  assert.equal(summary.classList.contains('is-hidden'), false);
  assert.doesNotMatch(summary.textContent, /均值/);
  assert.deepEqual([...kvTextMap(summary)], [['首字', '6.82 s'], ['耗时', '12.45 s'], ['速率', '246 t/s']]);
  assert.equal(topHud.querySelector('.agy-studio-hud-metrics-tail')?.textContent, '14 轮 · 29 次调用');
  assert.match(topHud.querySelector('.agy-studio-hud-metrics-tail')?.title || '', /14 轮对话.*29 次/);
  const totalsText = topHud.querySelector('.agy-studio-hud-metrics-totals')?.textContent || '';
  assert.match(totalsText, /512K/);
  assert.match(totalsText, /\$0\.34/);
  assert.equal(topHud.querySelector('.agy-studio-hud-top-right')?.querySelector('.agy-studio-hud-top-usage'), null, '用量与费用应归位至第 2 行右侧');
  const heroText = topHud.querySelector('.agy-studio-hud-hero-grid')?.textContent || '';
  assert.match(heroText, /总用量.*512K/);
  assert.match(heroText, /累计费用.*\$0\.34/);
  assert.match(heroText, /本轮 \$0\.01/);

  const ctxSeg = env.document.querySelector('.agy-studio-hud-seg');
  const ctxPop = ctxSeg?.querySelector('.agy-studio-hud-popover');
  assert.ok(ctxSeg && ctxPop);

  // 鼠标移入触发区不再触发弹窗，防止无意识悬浮误触
  assert.equal(perfPop.classList.contains('is-open'), false);
  assert.equal(ctxSeg.classList.contains('is-open'), false);
  assert.equal(subPop.classList.contains('is-open'), false);
  metricsRow.dispatchEvent({ type: 'mouseenter' });
  topTrigger.dispatchEvent({ type: 'mouseenter' });
  ctxSeg.dispatchEvent({ type: 'mouseenter' });
  subPill.dispatchEvent({ type: 'mouseenter' });
  assert.equal(perfPop.classList.contains('is-open'), false);
  assert.equal(ctxSeg.classList.contains('is-open'), false);
  assert.equal(subPop.classList.contains('is-open'), false);

  // 点击第二行指标区切换打开，点击弹窗本体不关闭，再次点击关闭
  metricsRow.click();
  assert.equal(perfPop.classList.contains('is-open'), true);
  perfPop.dispatchEvent({ type: 'click', target: perfPop });
  assert.equal(perfPop.classList.contains('is-open'), true);
  metricsRow.click();
  assert.equal(perfPop.classList.contains('is-open'), false);

  // 点击顶部主触发条打开 perfPop；点击子代理胶囊与上下文区时互斥切换；点击外部与 Escape 均关闭
  topTrigger.click();
  assert.equal(perfPop.classList.contains('is-open'), true);
  subPill.click();
  assert.equal(perfPop.classList.contains('is-open'), false);
  assert.equal(subPop.classList.contains('is-open'), true);
  subPop.dispatchEvent({ type: 'click', target: subPop });
  assert.equal(subPop.classList.contains('is-open'), true);
  ctxSeg.click();
  assert.equal(subPop.classList.contains('is-open'), false);
  assert.equal(ctxSeg.classList.contains('is-open'), true);
  ctxSeg.dispatchEvent({ type: 'click', target: ctxPop });
  assert.equal(ctxSeg.classList.contains('is-open'), true);
  env.document.dispatchEvent({ type: 'keydown', key: 'Escape' });
  assert.equal(ctxSeg.classList.contains('is-open'), false);

  topTrigger.click();
  assert.equal(perfPop.classList.contains('is-open'), true);
  env.document.dispatchEvent({ type: 'click', target: env.document.body });
  assert.equal(perfPop.classList.contains('is-open'), false);

  for (const [ms, expected] of [[999, '999 ms'], [1000, '1.00 s'], [119_499, '1m 59s'], [119_999, '2m 0s']]) {
    env.window.__studioOnMetricsUpdate({
      conversation_id: '11111111-1111-4111-8111-111111111111',
      source_kind: 'gateway',
      performance: { session_avg_duration_ms: ms },
    });
    env.flushRAF();
    assert.equal(kvTextMap(summary).get('耗时'), expected, `footer average for ${ms} ms`);
    assert.equal(matrixTextMap(topHud).get('耗时')?.sessVal, expected, `popover average for ${ms} ms`);
  }

  env.window.__studioHudUnmount();
});

test('composer_hud supports en-US initialization and hot language switching without leftover Chinese UI labels', () => {
  const hasHan = (txt) => /[\u4e00-\u9fff]/.test(String(txt || ''));

  // 场景 A：以 en-US 初始注入，首帧静态 DOM 与空状态即显示英文
  const enEnv = createFakeDOMSandbox({ cascadeId: '', initialLang: 'en-US' });
  const enHud = enEnv.hud();
  const enTop = enEnv.topHud();
  assert.ok(enHud && enTop);

  const enChip = enTop.querySelector('.agy-studio-hud-src-chip');
  assert.equal(enChip.textContent, 'New Chat');
  assert.equal(hasHan(enHud.textContent), false, `HUD footer should have no Chinese in en-US: ${enHud.textContent}`);
  assert.equal(hasHan(enTop.textContent), false, `HUD top bar should have no Chinese in en-US: ${enTop.textContent}`);
  assert.equal(enHud.querySelector('.agy-studio-hud-opt-tip-title').textContent, 'Polish Prompt');
  assert.equal(enHud.querySelector('.agy-studio-hud-opt-tip-model').textContent, 'Default lightweight model');
  enEnv.window.__studioOnMetricsUpdate({ request_refresh: true, language: 'zh-HK' });
  enEnv.flushRAF();
  assert.equal(enChip.textContent, '新對話');
  enEnv.window.__studioOnMetricsUpdate({ request_refresh: true, language: 'zhx' });
  enEnv.flushRAF();
  assert.equal(enChip.textContent, 'New Chat');
  enEnv.window.__studioOnMetricsUpdate({ request_refresh: true, language: '' });
  enEnv.flushRAF();
  assert.equal(enChip.textContent, 'New Chat');
  enEnv.window.__studioHudUnmount();

  // 场景 B：默认中文挂载后，通过热刷新信标与指标推送切换到 en-US，再切回 zh-CN
  const convId = 'aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee';
  const env = createFakeDOMSandbox({ cascadeId: convId });
  const hud = env.hud();
  const top = env.topHud();
  const optBtn = hud.querySelector('.agy-studio-hud-btn');
  const toast = hud.querySelector('.agy-studio-hud-toast');
  const foldBtn = top.querySelector('.agy-studio-hud-fold-btn');

  assert.equal(hud.querySelector('.agy-studio-hud-opt-tip-title').textContent, '优化提示词');

  // 热切换语言信标（request_refresh: true, language: 'en-US'）
  env.window.__studioOnMetricsUpdate(
    JSON.stringify({
      request_refresh: true,
      language: 'en-US',
      updated_at: 2000,
    })
  );
  env.flushRAF();

  assert.equal(hud.querySelector('.agy-studio-hud-opt-tip-title').textContent, 'Polish Prompt');
  assert.equal(foldBtn.title, 'Collapse top bar');

  // 下发完整 en-US 指标与子代理
  env.window.__studioOnMetricsUpdate(
    JSON.stringify({
      conversation_id: convId,
      language: 'en-US',
      source_kind: 'gateway',
      source_label: 'Gateway Live',
      context: {
        used_tokens: 98200,
        limit_tokens: 200000,
        remaining_tokens: 101800,
        used_percent: 49.1,
        breakdown_kind: 'total_only',
        source_kind: 'gateway',
        source_label: 'Gateway Live',
        steps_count: 39,
        model_id: 'gemini-4-hydrogen',
      },
      performance: {
        first_token_ms: 3120,
        duration_ms: 5200,
        tokens_per_second: 374,
        input_tokens: 2300,
        output_tokens: 589,
        cache_read_tokens: 95900,
        estimated_cost_usd: 0.012,
        session_cost_usd: 0.45,
        session_total_tokens: 2240000,
        session_steps_count: 39,
        session_request_count: 39,
        model_id: 'gemini-4-hydrogen',
        status: 'ok',
        source_kind: 'gateway',
        source_label: 'Gateway Live',
      },
      routing: {
        strategy: 'FAILOVER_RELAY',
        strategy_label: 'Failover',
        is_official: true,
        is_relayed: true,
        account_email: 'backup@example.com',
        host_account_email: 'main@example.com',
        display_model: 'gemini-4-hydrogen',
        decision_reason: 'Primary unavailable, failed over to: backup@example.com',
      },
      subagents: {
        total_count: 1,
        active_count: 1,
        total_tokens: 1200,
        estimated_cost_usd: 0.002,
        items: [
          {
            id: 'sub-1',
            role: 'Explorer',
            status: 'streaming',
            action_label: 'Search Files',
            display_model: 'gemini-3-flash',
          },
        ],
      },
      updated_at: 3000,
    })
  );
  env.flushRAF();

  const srcChip = top.querySelector('.agy-studio-hud-src-chip');
  assert.equal(srcChip.textContent, 'Subagent Running');
  assert.equal(hasHan(hud.textContent), false, `HUD footer must contain zero Chinese after en-US switch: ${hud.textContent}`);
  assert.equal(hasHan(top.textContent), false, `HUD top bar must contain zero Chinese after en-US switch: ${top.textContent}`);
  assert.match(top.textContent, /Usage\s*2\.24M/);
  assert.match(top.textContent, /Input\s*98\.2K/);
  assert.match(top.textContent, /Output\s*589/);
  assert.match(top.textContent, /Cache\s*98%·95\.9K/);
  assert.match(top.textContent, /Duration\s*5\.20s/);
  assert.match(top.textContent, /Speed\s*374 t\/s/);
  assert.match(top.textContent, /39 turns/);
  assert.match(top.textContent, /1 Subagent/);

  // 活跃子代理结束后应展示 Idle，再切回 zh-CN 应恢复中文展示
  env.window.__studioOnMetricsUpdate(
    JSON.stringify({
      conversation_id: convId,
      language: 'en-US',
      source_kind: 'gateway',
      source_label: 'Gateway Live',
      context: {
        used_tokens: 98200,
        limit_tokens: 200000,
        remaining_tokens: 101800,
        used_percent: 49.1,
        breakdown_kind: 'total_only',
        source_kind: 'gateway',
        source_label: 'Gateway Live',
        steps_count: 39,
        model_id: 'gemini-4-hydrogen',
      },
      performance: {
        first_token_ms: 3120,
        duration_ms: 5200,
        tokens_per_second: 374,
        input_tokens: 2300,
        output_tokens: 589,
        cache_read_tokens: 95900,
        estimated_cost_usd: 0.012,
        session_cost_usd: 0.45,
        session_total_tokens: 2240000,
        session_steps_count: 39,
        session_request_count: 39,
        model_id: 'gemini-4-hydrogen',
        status: 'ok',
        source_kind: 'gateway',
        source_label: 'Gateway Live',
      },
      subagents: null,
      updated_at: 3500,
    })
  );
  env.flushRAF();
  assert.equal(srcChip.textContent, 'Idle');

  // 触发中文缺失测试：en-US 模式下点击优化与停止应显示英文 Toast
  env.input.textContent = 'Check latency spikes';
  env.document.dispatchEvent({ type: 'input', target: env.input });
  optBtn.click();
  assert.equal(hud.querySelector('.agy-studio-hud-opt-tip-title').textContent, 'Polishing · Click to stop');
  optBtn.click();
  assert.equal(toast.textContent, 'Stopped prompt polish');

  // 切回 zh-CN 应恢复中文展示
  env.window.__studioOnMetricsUpdate(
    JSON.stringify({
      request_refresh: true,
      language: 'zh-CN',
      updated_at: 4000,
    })
  );
  env.flushRAF();
  assert.equal(hud.querySelector('.agy-studio-hud-opt-tip-title').textContent, '优化提示词');
  assert.equal(srcChip.textContent, '空闲中');
  assert.match(top.textContent, /39 轮对话/);

  env.window.__studioHudUnmount();
});

test('输入框顶栏不再显示账号池微胶囊与顶栏设置按钮，历史槽位自动忽略且侧栏详情浮层正常工作', () => {
  const id = '44444444-4444-4444-8444-444444444444';
  const env = createFakeDOMSandbox({ cascadeId: id, language: 'zh-CN' });
  const sidebar = env.document.createElement('aside');
  sidebar.setAttribute('data-testid', 'app-sidebar');
  const convRow = env.document.createElement('div');
  convRow.setAttribute('data-testid', 'conversation-row-sidebar');
  sidebar.appendChild(convRow);
  env.document.body.insertBefore(sidebar, env.convView);

  const top = env.topHud();
  assert.equal(top.querySelector('.agy-studio-hud-pool-header'), null, '顶栏不再渲染账号池微胶囊');
  assert.equal(top.querySelector('.agy-studio-hud-pool-fold'), null, '折叠态耳标不再渲染账号池');
  assert.equal(top.querySelector('.agy-studio-hud-top-settings'), null, '顶栏不再渲染设置入口');
  assert.equal(top.querySelector('.agy-studio-hud-pool-metrics'), null);
  assert.equal(env.hud().querySelector('.agy-studio-hud-pool-footer'), null);

  const snapshot = {
    conversation_id: id, source_kind: 'gateway', updated_at: 5000,
    performance: { status: 'ok', input_tokens: 1000, output_tokens: 200 },
    routing: { is_official: true, display_model: 'Gemini' },
    pool_quota: {
      threshold: 5,
      sidebar: { enabled: true, expanded: true, show_pool_quota: true, pool_family: 'both', show_pool_members: true },
      slots: [
        { position: 'header', family: 'both', window: '5h', show_members: true },
        { position: 'fold', family: 'claude', window: 'weekly', show_members: true },
      ],
      families: [
        { family: 'gemini', members: 6, available: 3, five_hour: { remaining: 118, capacity: 570 }, weekly: { remaining: 282, capacity: 570 } },
        { family: 'claude', members: 2, available: 1, five_hour: { remaining: 86, capacity: 190 }, weekly: { remaining: 0.048, capacity: 190 } },
      ],
    },
  };
  const push = (data) => { env.window.__studioOnMetricsUpdate(data); env.flushRAF(); };
  push(snapshot);
  const panel = sidebar.querySelector('[data-studio-hud-sidebar="1"]');
  const poolBtn = panel.querySelector('.agy-studio-hud-sb-pool-sec');
  assert.equal(top.classList.contains('has-pool-header'), false);
  assert.equal(top.classList.contains('has-pool-fold'), false);
  assert.match(poolBtn.textContent, /Gemini.*5h 118% · 周 282%.*3\/6/);
  assert.match(poolBtn.textContent, /Claude.*5h 86% · 周 0\.05%.*1\/2/);
  poolBtn.click();
  const pop = env.document.querySelector('.agy-studio-hud-pool-pop');
  assert.equal(poolBtn.getAttribute('aria-expanded'), 'true');
  assert.match(pop.textContent, /118% \/ 570%/);
  assert.match(pop.textContent, /可用 3\/6/);
  assert.equal(pop.querySelector('.agy-studio-hud-quota-bar-fill').style.width, '20.70%');
  assert.match(pop.querySelector('.agy-studio-hud-quota-foot').textContent, /每号预留 5%/);
  push({ ...snapshot, updated_at: 5500, pool_quota: {
    ...snapshot.pool_quota, five_hour_threshold: 10, weekly_threshold: 2,
  } });
  assert.match(pop.querySelector('.agy-studio-hud-quota-foot').textContent, /5h.*10%.*周.*2%/);
  push({ ...snapshot, updated_at: 5600, pool_quota: {
    ...snapshot.pool_quota, fiveHourThreshold: 10, weeklyThreshold: 2,
  } });
  assert.match(pop.querySelector('.agy-studio-hud-quota-foot').textContent, /5h.*10%.*周.*2%/);
  env.document.dispatchEvent({ type: 'keydown', key: 'Escape' });
  assert.equal(pop.classList.contains('is-open'), false);
  push({
    ...snapshot, language: 'en-US', updated_at: 6000,
    pool_quota: { ...snapshot.pool_quota, active_family: 'claude', threshold: 0, five_hour_threshold: 0, weekly_threshold: 0 },
  });
  poolBtn.click();
  assert.match(pop.textContent, /Paused/);
  for (const routing of [
    { is_official: false, provider_name: 'Magpie', display_model: 'Claude' },
    { is_official: false, strategy: 'BYOK', display_model: 'Gemini' },
    null,
  ]) {
    push({ ...snapshot, updated_at: 6100, routing });
    assert.equal(panel.classList.contains('is-hidden'), false, '非订阅模型与无路由会话仍完整展示账号池卡片');
    assert.match(poolBtn.textContent, /Gemini.*5h 118% · Wk 282%/);
  }
  push({ ...snapshot, source_kind: 'empty', updated_at: 6200 });
  assert.equal(panel.classList.contains('is-hidden'), false, '新会话快照带账号池数据时同样完整展示');
  assert.ok(!env.bridgeCalls.some((c) => c.action === 'save_display_prefs'));
  push({ ...snapshot, updated_at: 6300, pool_quota: { ...snapshot.pool_quota, families: [] } });
  assert.equal(panel.classList.contains('is-hidden'), true);
  assert.equal(pop.classList.contains('is-open'), false);
  env.window.__studioHudUnmount();
  assert.equal(env.document.querySelector('.agy-studio-hud-pool-pop'), null);
});

test('左侧边栏仅展示账号池与宿主账号/宿主额度，输入框照常完整显示调度与选号且不叠放账号池', () => {
  const id = '55555555-5555-4555-8555-555555555555';
  const env = createFakeDOMSandbox({ cascadeId: id, language: 'zh-CN' });
  const sidebar = env.document.createElement('aside');
  sidebar.setAttribute('data-testid', 'app-sidebar');
  const convRow = env.document.createElement('div');
  convRow.setAttribute('data-testid', 'conversation-row-sidebar');
  const settingsWrap = env.document.createElement('div');
  const settingsBtn = env.document.createElement('button');
  settingsBtn.textContent = '设置';
  settingsWrap.appendChild(settingsBtn);
  sidebar.appendChild(convRow);
  sidebar.appendChild(settingsWrap);
  env.document.body.insertBefore(sidebar, env.convView);

  const nowSec = Math.floor(1700000000000 / 1000);
  const payload = {
    conversation_id: id, source_kind: 'gateway', updated_at: 8000,
    performance: { status: 'ok', input_tokens: 1200, output_tokens: 300 },
    routing: {
      is_official: true, is_relayed: true, strategy_label: '重置优先',
      host_account_email: 'host.user@gmail.com', account_email: 'relay.user@gmail.com',
      display_model: 'gemini-4-neon',
    },
    quota: {
      account_email: 'relay.user@gmail.com', is_relayed: true, active_family: 'gemini',
      families: [{ family: 'gemini', five_hour: { remaining_percent: 26, reset_at_seconds: nowSec + 3600 }, weekly: { remaining_percent: 79, reset_at_seconds: nowSec + 86400 } }],
    },
    pool_quota: {
      threshold: 5, active_family: 'gemini', host_account: 'host.user@gmail.com',
      host_quota: {
        account_email: 'host.user@gmail.com', is_relayed: false, active_family: 'gemini',
        families: [
          { family: 'gemini', five_hour: { remaining_percent: 68, reset_at_seconds: nowSec + 5400 }, weekly: { remaining_percent: 73, reset_at_seconds: nowSec + 172800 } },
          { family: 'claude', five_hour: { remaining_percent: 90, reset_at_seconds: nowSec + 7200 }, weekly: { remaining_percent: 85, reset_at_seconds: nowSec + 259200 } },
        ],
      },
      sidebar: {
        enabled: true, show_pool_quota: true, pool_family: 'both', show_pool_members: true,
        show_host_account: true, show_account_quota: true,
      },
      families: [
        { family: 'gemini', members: 9, available: 3, five_hour: { remaining: 211, capacity: 855 }, weekly: { remaining: 377, capacity: 855 } },
        { family: 'claude', members: 4, available: 2, five_hour: { remaining: 86, capacity: 380 }, weekly: { remaining: 159, capacity: 380 } },
      ],
    },
  };
  env.window.__studioOnMetricsUpdate(payload);
  env.flushRAF();

  const panel = sidebar.querySelector('[data-studio-hud-sidebar="1"]');
  assert.ok(panel, '侧边栏卡片应已挂载');
  assert.equal(sidebar.children.indexOf(panel) + 1, sidebar.children.indexOf(settingsWrap), '侧边栏卡片必须插入在「设置」容器正上方');
  assert.equal(panel.classList.contains('is-hidden'), false);
  const foldCard = panel.querySelector('.agy-studio-hud-sb-toggle');
  assert.equal(foldCard.getAttribute('aria-expanded'), 'false');
  assert.equal(panel.classList.contains('is-collapsed'), true);
  assert.match(panel.querySelector('.agy-studio-hud-sb-summary').textContent, /Gemini.*5h 211%.*周 377%/);
  foldCard.click();
  assert.equal(foldCard.getAttribute('aria-expanded'), 'true');
  assert.equal(panel.classList.contains('is-collapsed'), false);
  assert.equal(env.topHud().classList.contains('is-collapsed'), false);
  assert.deepEqual(env.bridgeCalls.at(-1).pool_sidebar, { ...payload.pool_quota.sidebar, expanded: true });
  assert.equal(panel.querySelectorAll('.agy-studio-hud-sb-fam-row').length, 2, '双池各占紧凑单行');
  assert.match(panel.textContent, /Gemini.*5h 211% · 周 377%.*3\/9/);
  assert.match(panel.textContent, /Claude.*5h 86% · 周 159%.*2\/4/);
  assert.match(panel.textContent, /宿主.*host\.user@gmail\.com/);
  assert.match(panel.textContent, /额度.*5h 68% · 周 73%/);
  assert.doesNotMatch(panel.textContent, /调度 ⇄|relay\.user@gmail\.com|重置优先/, '左侧卡片不重复展示调度策略与接力账号');

  // 输入框顶栏第 1 行左侧完整展示策略、接力账号与模型名，右侧对齐展示双窗单号额度，不再叠放账号池胶囊与顶栏设置按钮。
  assert.match(env.topHud().textContent, /重置优先/);
  assert.equal(env.topHud().querySelector('.agy-studio-hud-account-name').textContent, 'relay.user@gmail.com');
  assert.match(env.topHud().querySelector('.agy-studio-hud-account-pill').title, /relay\.user@gmail\.com/);
  assert.equal(env.topHud().querySelector('.agy-studio-hud-model-chip').classList.contains('is-hidden'), false);
  assert.equal(env.topHud().querySelector('.agy-studio-hud-model-chip').textContent, 'gemini-4-neon');
  const topQuotaBtn = env.topHud().querySelector('.agy-studio-hud-top-right')?.querySelector('.agy-studio-hud-quota-trigger');
  assert.ok(topQuotaBtn, '双窗单号额度应归位至第 1 行右侧与控制按钮配重对齐');
  assert.equal(topQuotaBtn.classList.contains('is-hidden'), false);
  assert.match(topQuotaBtn.textContent, /5h 26% · 周 79%/);
  assert.equal(env.topHud().querySelector('.agy-studio-hud-pool-header'), null);
  assert.equal(env.topHud().querySelector('.agy-studio-hud-top-settings'), null);

  // 点击左侧「额度」打开宿主本人的双池配额浮层（不重复嵌入账号池），切到顶栏额度打开接力号浮层并同屏展示账号池额度。
  const sbQuotaBtn = panel.querySelector('.agy-studio-hud-sb-quota-btn');
  sbQuotaBtn.click();
  const quotaPop = env.document.querySelector('.agy-studio-hud-quota-pop');
  assert.ok(quotaPop && quotaPop.classList.contains('is-open'));
  assert.equal(quotaPop.getAttribute('data-sb-anchor'), '1');
  assert.match(quotaPop.textContent, /host\.user@gmail\.com/);
  assert.match(quotaPop.textContent, /68\.00%/);
  assert.doesNotMatch(quotaPop.textContent, /relay\.user@gmail\.com/);
  assert.equal(quotaPop.querySelector('.agy-studio-hud-quota-poolsec').classList.contains('is-hidden'), true);
  topQuotaBtn.click();
  assert.equal(quotaPop.classList.contains('is-open'), true);
  assert.equal(quotaPop.getAttribute('data-sb-anchor'), null);
  assert.match(quotaPop.textContent, /relay\.user@gmail\.com/);
  assert.match(quotaPop.textContent, /26\.00%/);
  assert.doesNotMatch(quotaPop.textContent, /host\.user@gmail\.com/);
  const embedPoolSec = quotaPop.querySelector('.agy-studio-hud-quota-poolsec');
  assert.equal(embedPoolSec.classList.contains('is-hidden'), false, '顶栏额度弹窗应同屏嵌入账号池双池额度');
  assert.match(embedPoolSec.textContent, /账号池.*调度中.*每号预留 5%/);
  assert.match(embedPoolSec.textContent, /Gemini.*可用 3\/9.*211%.*\/ 855%.*377%.*\/ 855%/);
  assert.match(embedPoolSec.textContent, /Claude.*可用 2\/4.*86%.*\/ 380%.*159%.*\/ 380%/);
  assert.match(quotaPop.querySelector('.agy-studio-hud-quota-foot').textContent, /1 Pro = 100%/);
  topQuotaBtn.click();
  assert.equal(quotaPop.classList.contains('is-open'), false);

  // 点击左侧卡片独立设置按钮 -> 只负责左侧卡片自身配置（收起/展开 + 3 项勾选槽 + 池参数 + 隐藏卡片），同步至 Studio
  const sbGear = panel.querySelector('.agy-studio-hud-sb-gear');
  assert.ok(sbGear, '左侧卡片右上角应有独立设置入口');
  sbGear.click();
  const cfgPop = env.document.querySelector('.agy-studio-hud-cfg-pop');
  assert.ok(cfgPop && cfgPop.classList.contains('is-open'), '点击左侧设置按钮应弹出配置浮层');
  assert.match(cfgPop.textContent, /左侧额度卡片/);
  assert.deepEqual(
    Array.from(cfgPop.querySelector('.agy-studio-hud-cfg-options').querySelectorAll('.agy-studio-hud-cfg-option')).map((b) => b.textContent),
    ['账号池', '宿主账号', '宿主额度'],
  );
  assert.doesNotMatch(cfgPop.textContent, /输入框顶部|信息行|折叠时|精简顶栏/);
  const hostOpt = cfgPop.querySelectorAll('.agy-studio-hud-cfg-option').find((b) => b.textContent === '宿主账号');
  assert.ok(hostOpt);
  hostOpt.click();
  const saveCall1 = env.bridgeCalls.findLast((c) => c.action === 'save_display_prefs');
  assert.ok(saveCall1, '修改侧栏配置应调用 save_display_prefs 同步至 Studio');
  assert.equal(saveCall1.pool_sidebar.show_host_account, false);
  assert.equal(panel.querySelector('.agy-studio-hud-sb-row-host').classList.contains('is-hidden'), true);
  // 模拟 Go 回读，false 和跟随模型的空字符串会被 omitempty 省略。
  const persisted = { ...saveCall1.pool_sidebar };
  delete persisted.show_host_account;
  delete persisted.pool_family;
  env.window.__studioOnMetricsUpdate({ ...payload, updated_at: 8500,
    pool_quota: { ...payload.pool_quota, sidebar: persisted, active_family: 'claude' } });
  env.flushRAF();
  const restoredHost = cfgPop.querySelectorAll('.agy-studio-hud-cfg-option').find((b) => b.textContent === '宿主账号');
  assert.equal(restoredHost.getAttribute('aria-pressed'), 'false');
  assert.equal(panel.querySelectorAll('.agy-studio-hud-sb-fam-row').length, 1);
  assert.match(panel.querySelector('.agy-studio-hud-sb-summary').textContent, /Claude/);
  restoredHost.click();
  assert.equal(panel.querySelector('.agy-studio-hud-sb-row-host').classList.contains('is-hidden'), false);
  assert.equal(env.bridgeCalls.at(-1).pool_sidebar.show_host_account, true);
  foldCard.click();
  assert.equal(foldCard.getAttribute('aria-expanded'), 'false');
  assert.equal(env.bridgeCalls.at(-1).pool_sidebar.expanded, false);
  assert.equal(env.bridgeCalls.at(-1).pool_sidebar.pool_family, undefined);
  assert.equal(cfgPop.classList.contains('is-open'), false);

  // 隐私模式下宿主邮箱自动脱敏；旧快照缺 host_quota 且发生跨号接力时绝不误用接力号额度。
  env.window.__studioOnMetricsUpdate({
    ...payload, updated_at: 9000, privacy_mode: true,
    pool_quota: { ...payload.pool_quota, host_quota: undefined, host_disabled: true },
  });
  env.flushRAF();
  assert.match(panel.querySelector('.agy-studio-hud-sb-row-host').textContent, /宿主.*已禁用.*hos\*\*\*er@gmail\.com/);
  assert.equal(panel.querySelector('.agy-studio-hud-sb-quota-btn').classList.contains('is-hidden'), true);

  // BYOK 路由下左侧卡片继续完整展示账号池、宿主账号与宿主额度；输入框继续完整展示 Magpie 与模型名。
  const byok = { ...payload, updated_at: 9200,
    routing: { is_official: false, provider_name: 'Magpie', display_model: 'GPT', strategy_label: 'BYOK', host_account_email: 'host.user@gmail.com' },
    quota: undefined,
  };
  env.window.__studioOnMetricsUpdate(byok);
  env.flushRAF();
  assert.equal(panel.querySelector('.agy-studio-hud-sb-pool-sec').classList.contains('is-hidden'), false);
  assert.match(panel.textContent, /Gemini.*5h 211% · 周 377%.*3\/9/);
  assert.match(panel.querySelector('.agy-studio-hud-sb-title').textContent, /账号池额度/);
  assert.match(panel.querySelector('.agy-studio-hud-sb-row-host').textContent, /host\.user@gmail\.com/);
  assert.match(panel.querySelector('.agy-studio-hud-sb-quota-btn').textContent, /5h 68% · 周 73%/);
  assert.equal(env.topHud().querySelector('.agy-studio-hud-account-name').textContent, 'Magpie');
  assert.equal(env.topHud().querySelector('.agy-studio-hud-model-chip').classList.contains('is-hidden'), false, 'BYOK 顶栏应保留实际模型名');
  assert.equal(env.topHud().querySelector('.agy-studio-hud-model-chip').textContent, 'GPT');
  sbGear.click();
  assert.match(cfgPop.textContent, /实时同步至 Studio/);
  assert.doesNotMatch(cfgPop.textContent, /仅在官方订阅时显示/);
  env.window.__studioOnMetricsUpdate({ ...byok, updated_at: 9300, pool_quota: {
    ...byok.pool_quota, sidebar: { enabled: true, show_pool_quota: true } } });
  env.flushRAF();
  assert.equal(panel.classList.contains('is-hidden'), false, '仅选账号池时 BYOK 仍正常展示账号池卡片');
  // 折叠态样式不得在 collapse-inner 残留固定 padding-top，确保单行垂直居中。
  const styleText = env.document.getElementById('agy-studio-hud-style')?.textContent || '';
  assert.match(styleText, /\.agy-studio-hud-sb-collapse\{[^}]*margin-top:6px/);
  assert.match(styleText, /\.agy-studio-hud-sidebar\.is-collapsed \.agy-studio-hud-sb-collapse\{[^}]*margin-top:0/);
  assert.doesNotMatch(styleText, /\.agy-studio-hud-sb-collapse-inner\{[^}]*padding-top:/);

  // 切回官方订阅，验证设置行右侧常驻入口可一键隐藏左侧卡片，并在隐藏后一键恢复且双向同步至 Studio。
  env.window.__studioOnMetricsUpdate({ ...payload, updated_at: 9500 });
  env.flushRAF();
  const launcher = env.document.querySelector('.agy-studio-hud-sb-launcher');
  assert.ok(launcher && !launcher.classList.contains('is-hidden'), '设置行右侧应挂载左侧卡片显隐入口');
  assert.equal(launcher.getAttribute('aria-pressed'), 'true');
  launcher.click();
  assert.equal(env.bridgeCalls.at(-1).hide_pool_quota, true);
  assert.equal(panel.classList.contains('is-hidden'), true);
  assert.equal(launcher.getAttribute('aria-pressed'), 'false');
  assert.equal(launcher.classList.contains('is-hidden'), false, '卡片隐藏后设置右侧入口必须保持可见以便随时恢复');
  launcher.click();
  assert.equal(env.bridgeCalls.at(-1).hide_pool_quota, false);
  assert.equal(panel.classList.contains('is-hidden'), false);
  assert.equal(launcher.getAttribute('aria-pressed'), 'true');

  // 侧边栏不可见（如 IDE / VS Code 或收起侧栏）时，设置行右侧入口同步隐藏，输入框顶栏依然保持干净不挤占空间。
  sidebar.parentNode.removeChild(sidebar);
  env.window.__studioOnMetricsUpdate({ ...payload, updated_at: 10000 });
  env.flushRAF();
  assert.equal(launcher.classList.contains('is-hidden'), true);
  assert.equal(env.topHud().querySelector('.agy-studio-hud-pool-header'), null);
  assert.equal(env.topHud().querySelector('.agy-studio-hud-account-name').textContent, 'relay.user@gmail.com');

  env.window.__studioHudUnmount();
  assert.equal(env.document.querySelector('[data-studio-hud-sidebar="1"]'), null);
  assert.equal(env.document.querySelector('.agy-studio-hud-sb-launcher'), null);
  assert.equal(env.document.querySelector('.agy-studio-hud-cfg-pop'), null);
});

test('HUD keeps context popover pure and renders dual-window top quota trigger, dedicated dual-pool popover, and empty-chat quota-only mode', async () => {
  const convId = '44444444-4444-4444-8444-444444444444';
  const nowSec = Math.floor(1700000000000 / 1000);
  const env = createFakeDOMSandbox({
    cascadeId: convId,
    initialNowMs: 1700000000000,
    language: 'en-US',
  });

  const hud = env.hud();
  const topHud = env.topHud();
  env.window.__studioOnMetricsUpdate(
    JSON.stringify({
      conversation_id: convId,
      language: 'en-US',
      privacy_mode: true,
      source_kind: 'gateway',
      updated_at: 5000,
      context: {
        used_tokens: 384000,
        limit_tokens: 512000,
        remaining_tokens: 128000,
        used_percent: 75,
        breakdown_kind: 'gateway_5',
        system_prompt_tokens: 12000,
        tools_tokens: 24000,
        mcp_tokens: 8000,
        skills_tokens: 4000,
        messages_tokens: 336000,
        model_id: 'byok-gpt-6-2-astra-ed9e8edc-max',
        model_display_name: 'GPT-6.2-Astra Max',
      },
      performance: { status: 'ok', input_tokens: 384000, output_tokens: 600 },
      quota: {
        account_email: 'quota.owner@example.test',
        is_relayed: true,
        active_family: 'gemini',
        families: [
          {
            family: 'gemini',
            weekly: { remaining_percent: 54.12, reset_at_seconds: nowSec + 4 * 86400 + 4 * 3600 },
            five_hour: { remaining_percent: 18.69, reset_at_seconds: nowSec + 2 * 3600 + 30 * 60 },
          },
          {
            family: 'claude',
            weekly: { remaining_percent: 100, reset_at_seconds: nowSec + 4 * 86400 + 4 * 3600 },
            five_hour: { remaining_percent: 0, is_exhausted: true },
          },
        ],
      },
    })
  );
  env.flushRAF();

  // 1. 上下文浮层纯粹只展示堆叠条与 Free 余量，不再混排账号配额
  const ctxPop = hud.querySelector('.agy-studio-hud-ctx-pop');
  assert.equal(ctxPop.querySelector('.agy-studio-hud-ctx-model').textContent, 'GPT-6.2-Astra Max');
  assert.equal(ctxPop.querySelector('.agy-studio-hud-ctx-pct').textContent, '75% used');
  assert.equal(ctxPop.querySelector('.agy-studio-hud-ctx-ratio').textContent, '384K / 512K');
  assert.equal(ctxPop.querySelector('.agy-studio-hud-bar-segs').classList.contains('is-hidden'), false);
  assert.equal(ctxPop.querySelector('.agy-studio-hud-bar-fill').classList.contains('is-hidden'), true);
  const visibleSegs = ctxPop.querySelectorAll('.agy-studio-hud-bar-seg').filter((s) => !s.classList.contains('is-hidden'));
  assert.equal(visibleSegs.length, 5);
  assert.match(ctxPop.textContent, /Free/);
  assert.match(ctxPop.textContent, /128K/);
  assert.equal(ctxPop.querySelector('.agy-studio-hud-usage-sec'), null);

  // 2. 顶栏独立双窗配额触发器展示当前激活池 5h + Wk 并按 Studio App 规则着色（>=70 绿 / 30..69 橙 / <30 红）
  const quotaTrigger = topHud.querySelector('.agy-studio-hud-quota-trigger');
  assert.ok(quotaTrigger);
  assert.equal(quotaTrigger.classList.contains('is-hidden'), false);
  const quotaPill = topHud.querySelector('.agy-studio-hud-quota-pill');
  assert.equal(quotaPill.classList.contains('is-hidden'), false);
  assert.equal(quotaPill.textContent, '5h 19% · Wk 54%');
  const qwins = quotaPill.querySelectorAll('.agy-studio-hud-qwin');
  assert.equal(qwins.length, 2);
  assert.equal(qwins[0].classList.contains('is-danger'), true, '18.69% (<30%) 对齐 Studio App 应为红色 danger');
  assert.equal(qwins[1].classList.contains('is-warn'), true, '54.12% (30..69%) 对齐 Studio App 应为橙色 warn');

  // 3. 点击触发器展开专属双池配额浮层，校验脱敏、倒计时、阈值着色与互斥跳转
  const quotaPop = topHud.querySelector('.agy-studio-hud-quota-pop');
  assert.ok(quotaPop);
  quotaTrigger.click();
  assert.equal(quotaPop.classList.contains('is-open'), true);
  assert.equal(quotaPop.querySelector('.agy-studio-hud-quota-acc').textContent, '⇄ quot***ner@example.test');
  assert.doesNotMatch(quotaPop.textContent, /quota\.owner/);
  assert.match(quotaPop.textContent, /Gemini/);
  assert.match(quotaPop.textContent, /Claude/);
  assert.match(quotaPop.textContent, /54\.12%/);
  assert.match(quotaPop.textContent, /Resets in 4d 4h/);
  assert.match(quotaPop.textContent, /18\.69%/);
  assert.match(quotaPop.textContent, /Resets in 2h 30m/);
  assert.match(quotaPop.textContent, /100%/);
  assert.match(quotaPop.textContent, /0%/);

  const okPcts = quotaPop.querySelectorAll('.agy-studio-hud-quota-win-pct').filter((n) => n.classList.contains('is-ok'));
  const warnPcts = quotaPop.querySelectorAll('.agy-studio-hud-quota-win-pct').filter((n) => n.classList.contains('is-warn'));
  const dangerPcts = quotaPop.querySelectorAll('.agy-studio-hud-quota-win-pct').filter((n) => n.classList.contains('is-danger'));
  assert.equal(okPcts.length, 1, '100% 为健康绿 ok');
  assert.equal(warnPcts.length, 1, '54.12% 为警告橙 warn');
  assert.equal(dangerPcts.length, 2, '18.69% 与 0% 均为危急红 danger');

  // 点击浮层底部跳转按钮，平滑切至调度详情浮层并关闭配额浮层
  const jumpBtn = quotaPop.querySelector('.agy-studio-hud-quota-jump');
  assert.ok(jumpBtn);
  jumpBtn.click();
  assert.equal(quotaPop.classList.contains('is-open'), false);
  assert.equal(env.document.querySelector('.agy-studio-hud-perf-pop').classList.contains('is-open'), true);

  // 4. 单窗场景绝不复制 5h 补造周额度
  env.window.__studioOnMetricsUpdate({
    conversation_id: convId,
    source_kind: 'gateway',
    updated_at: 6000,
    performance: { status: 'ok', input_tokens: 1000, output_tokens: 200 },
    quota: {
      account_email: 'single@example.com',
      active_family: 'gemini',
      families: [{ family: 'gemini', five_hour: { remaining_percent: 88, reset_at_seconds: nowSec + 3600 } }],
    },
  });
  env.flushRAF();
  assert.equal(quotaPill.textContent, '5h 88%');
  assert.equal(topHud.querySelectorAll('.agy-studio-hud-qbar-track').length, 0, '顶栏额度触发器不渲染冗余迷你横杠');

  // 5. 未发消息的新会话（source_kind=empty 且带 quota）进入轻态 is-quota-only，顶栏依然可读双窗配额
  env.window.__studioHudUnmount();
  const emptyEnv = createFakeDOMSandbox({
    cascadeId: '',
    initialNowMs: 1700000000000,
    language: 'en-US',
  });
  const initCall = emptyEnv.bridgeCalls.find((c) => c.action === 'get_metrics');
  assert.ok(initCall);
  emptyEnv.window.__studioOnBridgeReply(
    initCall.reqId,
    JSON.stringify({
      conversation_id: '',
      language: 'zh-CN',
      source_kind: 'empty',
      updated_at: 7000,
      quota: {
        account_email: 'fresh@example.com',
        active_family: 'claude',
        families: [
          {
            family: 'claude',
            five_hour: { remaining_percent: 92, reset_at_seconds: nowSec + 7200 },
            weekly: { remaining_percent: 71, reset_at_seconds: nowSec + 3 * 86400 },
          },
        ],
      },
    })
  );
  await Promise.resolve();
  await Promise.resolve();
  emptyEnv.flushRAF();
  const emptyTop = emptyEnv.topHud();
  assert.equal(emptyTop.classList.contains('is-empty'), false);
  assert.equal(emptyTop.classList.contains('is-quota-only'), true);
  assert.equal(emptyTop.querySelector('.agy-studio-hud-quota-pill')?.textContent, '5h 92% · 周 71%');
  assert.equal(emptyTop.querySelector('.agy-studio-hud-account-name')?.textContent, 'fresh@example.com');
  assert.equal(emptyTop.querySelector('.agy-studio-hud-account-pill')?.title, 'fresh@example.com');
  emptyEnv.window.__studioHudUnmount();
});

test('composer_hud renders ≈ prefix and window/split-P50 tooltips for estimated output speed', () => {
  const convId = '55555555-5555-4555-8555-555555555555';
  const env = createFakeDOMSandbox({ cascadeId: convId });
  const topHud = env.topHud();
  const hud = env.hud();

  env.window.__studioOnMetricsUpdate({
    conversation_id: convId,
    source_kind: 'gateway',
    source_label: '网关实时',
    updated_at: 6000,
    context: { used_tokens: 50000, limit_tokens: 200000, used_percent: 25 },
    performance: {
      input_tokens: 50000,
      output_tokens: 125,
      reasoning_tokens: 120,
      first_token_ms: 6010,
      duration_ms: 6900,
      generation_duration_ms: 580,
      tokens_per_second: 403.3,
      tps_estimated: true,
      end_to_end_tokens_per_second: 35.5,
      session_avg_first_token_ms: 5500,
      session_avg_duration_ms: 11200,
      session_avg_tokens_per_second: 213.8,
      session_tps_estimated: true,
      session_exact_p50_tps: 55.8,
      session_exact_tps_samples: 3,
      session_estimated_p50_tps: 213.8,
      session_estimated_tps_samples: 12,
      status: 'ok',
      source_label: '网关实时',
    },
    subagents: {
      total_count: 1,
      active_count: 1,
      done_count: 0,
      items: [
        {
          id: 'sub-est',
          role: 'research',
          status: 'streaming',
          action_label: '检索代码',
          duration_ms: 4200,
          tokens_per_second: 310,
          tps_estimated: true,
        },
      ],
    },
  });
  env.flushRAF();

  assert.match(topHud.textContent, /速率\s*≈403 t\/s/);
  const mx = matrixTextMap(topHud);
  assert.equal(mx.get('速率')?.turnVal, '≈403.3 t/s');
  assert.equal(mx.get('速率')?.sessVal, '≈213.8 t/s');
  const summary = hud.querySelector('.agy-studio-hud-session-avg');
  assert.equal(kvTextMap(summary).get('速率'), '≈214 t/s');
  const subCard = topHud.querySelector('.agy-studio-hud-sa-live-stats');
  assert.equal(subCard?.textContent, '4.2s · ≈310 t/s');

  env.window.__studioHudUnmount();
});

test('工作窗口待确认时只显示用量，确认后更新页脚与详情', () => {
  const convId = '11111111-1111-4111-8111-111111111111';
  const env = createFakeDOMSandbox({ cascadeId: convId });
  const text = (selector) => env.hud().querySelector(selector).textContent;
  function frame(context) {
    env.window.__studioOnMetricsUpdate({ conversation_id: convId, source_kind: 'gateway',
      context: { used_tokens: 76600, physical_context_limit: 1048576, ...context } });
    env.flushRAF();
  }
  frame({ limit_tokens: 0, used_percent: 0 });
  assert.equal(text('.agy-studio-hud-cap'), '76.6K');
  assert.equal(text('.agy-studio-hud-pct'), '--%');
  assert.equal(text('.agy-studio-hud-ctx-pct'), '--%');
  assert.equal(text('.agy-studio-hud-ctx-ratio'), '76.6K');
  frame({ limit_tokens: 200000, used_percent: 38.3 });
  assert.equal(text('.agy-studio-hud-cap'), '76.6K/200K');
  assert.equal(text('.agy-studio-hud-pct'), '38%');
  assert.match(text('.agy-studio-hud-ctx-ratio'), /200K/);
  env.window.__studioHudUnmount();
});

test('宽侧栏（>440px）、嵌套外层容器及分屏重建输入区时，底部额度入口保持可见且语言绑定不丢失', async () => {
  const convId = '77777777-7777-4777-8777-777777777777';
  const env = createFakeDOMSandbox({ cascadeId: convId, language: 'zh-CN' });
  env.window.innerWidth = 1512;
  env.window.innerHeight = 900;

  // 构造无 data-testid="app-sidebar" 的真实 DOM：外层 flex-col 壳子 + 580px 宽内层侧栏 + 设置按钮
  const outerShell = env.document.createElement('div');
  const innerSidebar = env.document.createElement('div');
  const scrollList = env.document.createElement('div');
  const convRow = env.document.createElement('div');
  convRow.setAttribute('data-testid', 'conversation-row-sidebar');
  const settingsWrap = env.document.createElement('div');
  const settingsBtn = env.document.createElement('button');
  settingsBtn.textContent = '设置';
  settingsWrap.appendChild(settingsBtn);
  scrollList.appendChild(convRow);
  innerSidebar.appendChild(scrollList);
  innerSidebar.appendChild(settingsWrap);
  outerShell.appendChild(innerSidebar);
  env.document.body.insertBefore(outerShell, env.convView);

  let sidebarWidth = 580;
  const sidebarRect = () => ({ left: 0, top: 0, right: sidebarWidth, bottom: 900, width: sidebarWidth, height: 900 });
  outerShell.getBoundingClientRect = sidebarRect;
  innerSidebar.getBoundingClientRect = sidebarRect;
  scrollList.getBoundingClientRect = () => ({ left: 0, top: 0, right: sidebarWidth, bottom: 840, width: sidebarWidth, height: 840 });
  convRow.getBoundingClientRect = () => ({ left: 8, top: 80, right: sidebarWidth - 8, bottom: 112, width: sidebarWidth - 16, height: 32 });
  settingsBtn.getBoundingClientRect = () => ({ left: 16, top: 856, right: 92, bottom: 884, width: 76, height: 28 });

  const prevGetCS = env.window.getComputedStyle;
  env.window.getComputedStyle = (node) => {
    if (node === outerShell || node === innerSidebar) return { display: 'flex', flexDirection: 'column', position: 'relative' };
    if (node === settingsWrap) return { display: 'block', position: 'fixed' };
    return prevGetCS(node);
  };

  const payload = {
    conversation_id: convId,
    source_kind: 'gateway',
    updated_at: 1000,
    performance: { status: 'ok', input_tokens: 1000, output_tokens: 200 },
    routing: { is_official: true, display_model: 'gemini-4-neon', host_account_email: 'host@gmail.com' },
    pool_quota: {
      hidden: true,
      threshold: 5,
      active_family: 'gemini',
      sidebar: { enabled: true, show_pool_quota: true, pool_family: 'both', show_host_account: true, show_account_quota: true },
      families: [{ family: 'gemini', members: 4, available: 3, five_hour: { remaining: 240, capacity: 380 }, weekly: { remaining: 310, capacity: 380 } }],
    },
  };
  env.window.__studioOnMetricsUpdate(payload);
  env.flushRAF();

  const launcher = env.document.querySelector('.agy-studio-hud-sb-launcher');
  assert.ok(launcher, '宽侧栏（580px）隐藏态下必须挂载底部额度入口');
  assert.equal(launcher.classList.contains('is-hidden'), false);
  assert.equal(launcher.style.left, '570px');
  assert.equal(launcher.textContent, '额度');

  // 拖动加宽侧栏至 620px 时入口实时跟随右缘
  sidebarWidth = 620;
  env.triggerResizeFor(innerSidebar);
  assert.equal(launcher.style.left, '610px');

  // 模拟打开右侧编辑器分屏导致输入区 HUD 重建（!hasValidHud），入口不应被 portal 清理误删且 i18n 仍生效
  const oldHud = env.hud();
  oldHud.parentNode.removeChild(oldHud);
  env.triggerMutations([{ target: env.footer, type: 'childList' }]);
  await new Promise((r) => setTimeout(r, 40));
  assert.notEqual(env.hud(), oldHud, '应已触发 HUD 重建');
  assert.equal(launcher.parentNode, env.document.body, '输入区重建不得移除底部额度入口');
  assert.equal(launcher.classList.contains('is-hidden'), false);

  // 切换语言后入口文案依然保持响应，点击可一键恢复卡片并插入到内层侧栏的设置行正上方
  env.window.__studioOnMetricsUpdate({ ...payload, language: 'en-US', updated_at: 2000 });
  env.flushRAF();
  assert.equal(launcher.textContent, 'Quota');
  launcher.click();
  const panel = innerSidebar.querySelector('[data-studio-hud-sidebar="1"]');
  assert.ok(panel && !panel.classList.contains('is-hidden'), '卡片应精确挂载到内层侧栏而非被外层壳子阻断');
  assert.equal(innerSidebar.children.indexOf(panel) + 1, innerSidebar.children.indexOf(settingsWrap));

  env.window.__studioHudUnmount();
  assert.equal(env.document.querySelector('.agy-studio-hud-sb-launcher'), null);
});
