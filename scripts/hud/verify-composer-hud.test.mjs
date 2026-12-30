import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';
import { test } from 'bun:test';
import { HUD_OUTPUT_PATH, HUD_DIR, HUD_PART_FILES, HUD_LANGUAGE_TAGS, HUD_OPTIONAL_MODULES, assembleHudModuleChunk } from './build-hud.mjs';
import { hudCoreSource, hudSource, createFakeDOMSandbox, matrixTextMap, statTextMap, kvTextMap } from './composer-hud-harness.mjs';

test('composer_hud.js stays synchronized with modular pkg/host/hud/* parts', () => {
  const sources = fs.readdirSync(HUD_DIR).filter(name => /\.(?:js|css)$/.test(name));
  assert.deepEqual([...HUD_PART_FILES].sort(), sources.sort(), 'each HUD source must be assembled exactly once');
  assert.equal(fs.readFileSync(HUD_OUTPUT_PATH, 'utf8'), hudCoreSource, 'pkg/host/composer_hud.js is out of sync with pkg/host/hud/*; run build:hud');
  for (const [name, spec] of Object.entries(HUD_OPTIONAL_MODULES)) {
    assert.equal(fs.readFileSync(spec.outputPath, 'utf8'), assembleHudModuleChunk(name), `${spec.repoRelPath} is out of sync; run build:hud`);
  }
});

test('核心精简 HUD（不带可选模块）可独立挂载、渲染遥测与安全卸载', async () => {
  const env = createFakeDOMSandbox({ source: hudCoreSource, cascadeId: '11111111-1111-4111-8111-111111111111' });
  try {
    assert.ok(env.hud(), '精简核心 HUD 应成功挂载');
    assert.ok(hudCoreSource.length < hudSource.length - 100000, '精简核心体积应显著小于全量包');
    env.window.__studioOnBridgeReply(env.bridgeCalls[0].reqId, {
      conversation_id: '11111111-1111-4111-8111-111111111111',
      source_kind: 'gateway',
      updated_at: 1000,
      octopus_mode: 'both',
      prediction_enabled: true,
      file_actions_enabled: true,
      performance: { status: 'ok', output_tokens: 120, duration_ms: 800 },
    });
    await Promise.resolve();
    env.flushRAF();
    assert.equal(env.document.body.children.find((n) => n.classList.contains('agy-studio-octo')), undefined, '未加载精灵模块时不应挂载精灵');
  } finally {
    env.window.__studioHudUnmount();
  }
});

test('流式连续推送相同配额与布局时复用配额 DOM 节点、跳过重复重排且弹窗惰性渲染', async () => {
  const conv = '11111111-1111-4111-8111-111111111112';
  const env = createFakeDOMSandbox({ cascadeId: conv, footerWidth: 720, language: 'zh-CN' });
  try {
    const makeSnap = (ts, outTok) => ({
      conversation_id: conv,
      source_kind: 'gateway',
      updated_at: ts,
      language: 'zh-CN',
      context: { used_tokens: 12000, limit_tokens: 200000, used_percent: 6 },
      quota: {
        account_email: 'perf@example.test',
        active_family: 'gemini',
        families: [{ family: 'gemini', five_hour: { remaining_percent: 82 }, weekly: { remaining_percent: 64 } }],
      },
      performance: { status: 'streaming', output_tokens: outTok, duration_ms: 500 + outTok, tokens_per_second: 42.5 },
    });
    env.window.__studioOnBridgeReply(env.bridgeCalls[0].reqId, makeSnap(1000, 120));
    await Promise.resolve();
    env.flushRAF();

    const topHud = env.topHud();
    const pill = topHud.querySelector('.agy-studio-hud-quota-pill');
    const firstChildRef = pill.firstChild;
    assert.ok(firstChildRef, '配额胶囊应渲染子节点');
    // 弹窗未打开时惰性跳过详情写入
    const quotaPop = topHud.querySelector('.agy-studio-hud-quota-pop');
    assert.equal(quotaPop.querySelector('.agy-studio-hud-quota-acc').textContent, '');

    let footerReads = 0;
    const origRect = env.footer.getBoundingClientRect;
    env.footer.getBoundingClientRect = function () { footerReads++; return origRect.call(this); };

    // 连续 3 帧流式输出（配额和底栏元素位数均不变）
    for (let i = 1; i <= 3; i++) {
      env.window.__studioOnMetricsUpdate(makeSnap(1000 + i * 110, 120 + i * 10));
      env.flushRAF();
    }
    assert.equal(pill.firstChild, firstChildRef, '配额未变时应复用既有 DOM 节点避免拆建');
    assert.equal(footerReads, 0, '底栏元素显隐与位数未变时流式帧不应触发底栏同步重排');

    // 点击打开配额弹窗时应立即惰性渲染最新详情
    topHud.querySelector('.agy-studio-hud-quota-trigger').click();
    assert.equal(quotaPop.classList.contains('is-open'), true);
    assert.match(quotaPop.querySelector('.agy-studio-hud-quota-acc').textContent, /perf@example\.test/);
  } finally {
    env.window.__studioHudUnmount();
  }
});

test('HUD 词典的键和占位符一致，插值不重复替换参数内容', () => {
  const context = vm.createContext({ HUD_LANGUAGE_TAGS, state: { language: 'zh-CN' } });
  for (const file of HUD_PART_FILES.filter(name => name === 'hud_language.js' || name.startsWith('hud_messages_'))) {
    vm.runInContext(fs.readFileSync(`${HUD_DIR}/${file}`, 'utf8'), context);
  }
  assert.deepEqual(Object.keys(context.HUD_I18N).sort(), [...new Set(Object.values(HUD_LANGUAGE_TAGS))].sort());
  for (const [raw, expected] of [['zh-HK', 'zh-TW'], ['zh_Hant_TW.UTF-8', 'zh-TW'], ['zh-Hans', 'zh-CN'],
    ['ja_JP', 'ja'], ['ko-KR', 'ko'],
    ['es-MX', 'es'], ['pt_BR.UTF-8', 'pt-BR'], ['pt-PT', 'pt-BR'],
    ['id_ID.UTF-8', 'id'], ['vi-VN', 'vi'],
    ['ru_RU.UTF-8', 'ru'], ['fr', 'en-US'], ['', 'zh-CN']]) {
    assert.equal(context.normalizeHudLang(raw), expected, raw);
  }
  const reference = context.HUD_I18N['en-US'];
  const params = text => (text.match(/\{\w+\}/g) || []).sort().join(',');
  for (const [language, messages] of Object.entries(context.HUD_I18N)) {
    assert.deepEqual(Object.keys(messages).sort(), Object.keys(reference).sort(), language);
    for (const [key, text] of Object.entries(messages)) {
      assert.ok(text.trim(), `${language}.${key}`);
      assert.equal(params(text), params(reference[key]), `${language}.${key}`);
    }
  }
  for (const [locale, forms] of Object.entries(context.HUD_PLURALS)) {
    for (const [key, variants] of Object.entries(forms)) {
      assert.ok(reference[key], key);
      for (const [category, text] of Object.entries(variants)) {
        if (category === 'param') continue;
        assert.ok(new Intl.PluralRules(locale).resolvedOptions().pluralCategories.includes(category));
        assert.equal(params(text), params(reference[key]), `${locale}.${key}.${category}`);
      }
    }
  }
  context.state.language = 'en-US';
  assert.equal(context.tHud('steps', { count: 1 }), '1 turn');
  assert.equal(context.tHud('steps', { count: 2 }), '2 turns');
  context.state.language = 'ru';
  assert.equal(context.tHud('steps', { count: 21 }), '21 ход');
  assert.equal(context.tHud('steps', { count: 22 }), '22 хода');
  assert.equal(context.tHud('steps', { count: 25 }), '25 ходов');
  context.state.language = 'zh-CN';
  assert.equal(context.tHud('relayAccountTip', { host: '{acc}', acc: 'test' }), '宿主 {acc} ⇄ 实际 test');
  delete context.HUD_I18N['zh-CN'].newChat;
  assert.equal(context.tHud('newChat'), 'New Chat');
  assert.equal(context.tHud('missingKey'), 'missingKey');
});

test('HUD 自身更新不读输入框布局，混合批次只查一次，卸载后保留宿主追加的导航包装', () => {
  const env = createFakeDOMSandbox({ cascadeId: '11111111-1111-4111-8111-111111111111' });
  const read = env.input.getBoundingClientRect;
  let layouts = 0;
  env.input.getBoundingClientRect = function () { layouts++; return read.call(this); };
  const own = { target: env.hud(), type: 'childList' };
  env.triggerMutations([own]);
  assert.equal(layouts, 0);
  env.triggerMutations([own, { target: env.input, type: 'childList' }]);
  assert.equal(layouts, 1);
  const history = env.window.history;
  const keys = ['pushState', 'replaceState'];
  const wrappers = keys.map(key => {
    const original = history[key];
    history[key] = function (...args) { return original.apply(this, args); };
    return history[key];
  });
  env.window.__studioHudUnmount();
  keys.forEach((key, i) => {
    assert.equal(history[key], wrappers[i]);
    history[key]({}, '', '/after-unmount');
  });
  env.triggerMutations();
  assert.equal(layouts, 1);
  assert.equal(env.activeIntervalCount(), 0);
  assert.equal(env.globalListenerCount(), 0);
});

test('composer_hud renders v2 seamless dock layout, merged context ratio, and persistent expand/collapse states', async () => {
  const env = createFakeDOMSandbox({ cascadeId: '11111111-1111-4111-8111-111111111111' });
  const hud = env.hud();
  const topHud = env.topHud();
  const foldBtn = topHud.querySelector('.agy-studio-hud-fold-btn');
  const topFoldBtn = topHud.querySelector('.agy-studio-hud-top-fold');
  assert.ok(hud, 'HUD must mount into .agy-composer-footer');
  assert.ok(topHud, 'Top strip must mount above composer card');
  assert.ok(foldBtn && topFoldBtn, 'Top-right expand/collapse fold buttons must exist inside top bar');
  assert.equal(hud.querySelector('.agy-studio-hud-fold-btn'), null, 'Bottom footer must not carry fold button');
  assert.equal(hud.querySelector('.agy-studio-hud-sep')?.classList.contains('is-hidden'), true, 'Separator stays hidden while optimize button is hidden');
  assert.equal(hud.getAttribute('data-theme'), 'light');
  assert.equal(topHud.getAttribute('data-theme'), 'light');
  assert.equal(topHud.parentNode, env.convView, 'Top strip should sit inside conversation container');
  assert.ok(
    env.convView.children.indexOf(topHud) < env.convView.children.indexOf(env.card),
    'Top strip must appear strictly above .surface-composer-card'
  );

  // 默认展开校验
  assert.equal(topHud.classList.contains('is-collapsed'), false);
  assert.equal(hud.classList.contains('is-collapsed'), false);
  assert.equal(foldBtn.classList.contains('is-expanded'), true);

  // 1. Initial empty/syncing snapshot & upgraded Sparkles SVG icon + custom hover tooltip hidden when input empty
  const optBtn = hud.querySelector('.agy-studio-hud-btn');
  assert.ok(optBtn, 'Optimize button must exist inside HUD');
  const sparkEl = optBtn.querySelector('.agy-studio-hud-spark');
  const sparkSvg = optBtn.querySelector('.agy-studio-hud-spark-svg');
  assert.ok(sparkEl && sparkSvg, 'Optimize button must render upgraded SVG icon');
  assert.equal(sparkEl.textContent, '', 'Optimize icon slot must not fall back to raw text');
  assert.equal(sparkSvg.getAttribute('width'), '13');
  assert.equal(sparkSvg.getAttribute('height'), '13');
  assert.equal(optBtn.getAttribute('aria-label'), '优化提示词（默认轻量模型）');
  const optTipTitle = optBtn.querySelector('.agy-studio-hud-opt-tip-title');
  const optTipModel = optBtn.querySelector('.agy-studio-hud-opt-tip-model');
  assert.equal(optTipTitle?.textContent, '优化提示词');
  assert.equal(optTipModel?.textContent, '默认轻量模型');
  assert.equal(optBtn.classList.contains('is-hidden'), true, 'Optimize icon must stay hidden while input is empty');
  assert.ok(topHud.classList.contains('is-empty') && hud.classList.contains('is-empty'), 'Empty telemetry should not occupy either HUD slot');
  assert.ok(hud.querySelector('.agy-studio-hud-seg').classList.contains('is-hidden'), 'No context percentage placeholder before data arrives');
  assert.doesNotMatch(hud.textContent, /t\/s/);

  // Typing shows optimize icon immediately; clearing via DOM mutation hides it immediately
  env.input.textContent = '帮我重构登录流程';
  env.document.dispatchEvent({ type: 'input', target: env.input });
  assert.equal(optBtn.classList.contains('is-hidden'), false, 'Optimize icon must show once input has non-empty text');
  env.input.textContent = '   ';
  env.triggerMutations([{ target: env.input }]);
  assert.equal(optBtn.classList.contains('is-hidden'), true, 'Optimize icon must hide immediately when input is cleared');

  // Re-populate input and verify configured optimize_model tooltip updates immediately
  env.input.textContent = '优化这条提示词';
  env.document.dispatchEvent({ type: 'input', target: env.input });
  assert.equal(optBtn.classList.contains('is-hidden'), false);
  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'empty',
    optimize_model: 'gemini-3-flash',
    context: null,
    performance: null,
  });
  env.flushRAF();
  assert.equal(optTipTitle?.textContent, '优化提示词');
  assert.equal(optTipModel?.textContent, 'gemini-3-flash');
  assert.ok(hud.classList.contains('is-empty') && topHud.classList.contains('is-empty'), 'Optimize configuration alone must not reveal telemetry');
  assert.equal(optBtn.getAttribute('aria-label'), '优化提示词（gemini-3-flash）');

  // Clicking optimize button transitions tooltip & SVG icon across loading -> success
  optBtn.click();
  assert.equal(optBtn.classList.contains('is-loading'), true);
  assert.equal(optTipTitle?.textContent, '优化中 · 点击停止');
  assert.equal(optTipModel?.classList.contains('is-hidden'), true);
  const optCalls = env.bridgeCalls.filter((c) => c.action === 'optimize_prompt');
  assert.equal(optCalls.length, 1, 'one click should start exactly one optimization');
  const [optCall] = optCalls;
  env.window.__studioOnBridgeReply(
    optCall.reqId,
    JSON.stringify({ optimized_text: '请精确重构提示词并附带单测。', model_id: 'gemini-3-flash', duration_ms: 320 })
  );
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.equal(optBtn.classList.contains('is-success'), true);
  assert.equal(optTipTitle?.textContent, '提示词已优化');
  assert.equal(env.input.textContent, '请精确重构提示词并附带单测。');

  env.input.textContent = '';
  env.document.dispatchEvent({ type: 'input', target: env.input });
  assert.equal(optBtn.classList.contains('is-hidden'), true);
  assert.equal(topHud.classList.contains('is-empty'), true);
  assert.match(topHud.textContent, /新会话|同步中/);
  const initKV = kvTextMap(topHud);
  assert.equal(initKV.has('上下文'), false, 'Top strip should no longer repeat 上下文');
  assert.equal(initKV.get('输入'), '-');
  assert.equal(initKV.get('输出'), '-');
  assert.equal(initKV.get('缓存'), '-');
  assert.equal(initKV.get('TTFT'), '-');
  assert.equal(initKV.get('耗时'), '-');
  assert.equal(initKV.get('用量'), '-');
  const initMx = matrixTextMap(topHud);
  assert.equal(initMx.get('输入')?.turnVal, '-');
  assert.equal(initMx.get('输出')?.turnVal, '-');
  assert.equal(initMx.get('缓存')?.turnVal, '-');
  assert.equal(initMx.get('首字')?.turnVal, '-');
  assert.equal(initMx.get('耗时')?.turnVal, '-');
  assert.equal(topHud.querySelector('.agy-studio-hud-hero-grid')?.textContent?.includes('总用量-'), true);

  // Reject telemetry belonging to another conversation
  env.window.__studioOnMetricsUpdate({
    conversation_id: '22222222-2222-4222-8222-222222222222',
    source_kind: 'gateway',
    source_label: '网关实时',
    context: { used_tokens: 99999, limit_tokens: 100000, used_percent: 99.9 },
    performance: { input_tokens: 99999, output_tokens: 1200, session_total_tokens: 99999, status: 'ok' },
  });
  env.flushRAF();
  assert.equal(matrixTextMap(topHud).get('输入')?.turnVal, '-');

  // 2. Burst streaming updates coalesce through a single rAF frame & show precise action labels
  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    source_label: '生成中',
    context: { used_tokens: 50000, limit_tokens: 200000, used_percent: 25 },
    performance: { input_tokens: 10000, cache_read_tokens: 40000, output_tokens: 0, status: 'streaming', source_label: '生成中' },
  });
  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    source_label: '上下文压缩',
    context: { used_tokens: 60000, limit_tokens: 200000, used_percent: 30 },
    performance: {
      input_tokens: 12000,
      cache_read_tokens: 48000,
      output_tokens: 240,
      first_token_ms: 420,
      tokens_per_second: 112.4,
      session_total_tokens: 60240,
      quota_badge: '5h 98%',
      status: 'streaming',
      action_kind: 'compression_task',
      action_label: '上下文压缩',
      source_label: '上下文压缩',
    },
  });
  assert.equal(env.pendingRAFCount(), 1, 'multiple burst pushes should coalesce to 1 rAF');
  env.flushRAF();
  assert.equal(hud.classList.contains('is-streaming'), true);
  assert.equal(topHud.classList.contains('is-streaming'), true);
  assert.equal(topHud.classList.contains('is-empty'), false);
  assert.equal(env.marquee(), null, 'Marquee border animation must remain removed even while streaming');
  assert.equal(hud.querySelectorAll('.agy-studio-hud-seg').length, 1);
  assert.equal(hud.querySelector('.agy-studio-hud-seg').classList.contains('is-hidden'), false);
  assert.equal(hud.querySelector('.agy-studio-hud-pct')?.textContent, '30%');
  assert.equal(hud.querySelector('.agy-studio-hud-cap')?.textContent, '60K/200K');
  assert.equal(hud.querySelector('.agy-studio-hud-cap')?.classList.contains('is-hidden'), false);
  const streamKV = kvTextMap(topHud);
  assert.equal(streamKV.get('TTFT'), '420ms');
  assert.equal(streamKV.get('速率'), '112 t/s');
  assert.equal(streamKV.get('用量'), '60.2K');
  assert.match(topHud.textContent, /上下文压缩/);
  assert.equal(topHud.querySelector('.agy-studio-hud-quota-pill')?.textContent, '5h 98%');

  // 2b. Streaming pre-first-token thinking step shows "-" for TTFT (even if fallback carried), live 0.00s for duration, and ~session avg for TPS
  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    source_label: '模型思考',
    context: { used_tokens: 60000, limit_tokens: 200000, used_percent: 30 },
    performance: {
      input_tokens: 12000,
      cache_read_tokens: 48000,
      output_tokens: 800,
      first_token_ms: 5200,
      first_token_fallback_used: true,
      duration_ms: 0,
      started_at_ms: 1700000005000,
      tokens_per_second: 185.4,
      tps_fallback_used: true,
      status: 'streaming',
      action_kind: 'thinking',
      action_label: '模型思考',
      source_label: '模型思考',
    },
  });
  env.flushRAF();
  const avgKV = kvTextMap(topHud);
  assert.equal(avgKV.get('TTFT'), '-');
  assert.equal(avgKV.get('耗时'), '0.00s');
  assert.equal(avgKV.get('速率'), '~185 t/s');
  const avgMx = matrixTextMap(topHud);
  assert.equal(avgMx.get('首字')?.turnVal, '-');
  assert.equal(avgMx.get('耗时')?.turnVal, '0.00 s');
  assert.equal(avgMx.get('速率')?.turnVal, '-');
  assert.equal(avgMx.get('速率')?.turnNote, '');
  assert.equal(avgMx.get('速率')?.sessVal, '185.4 t/s');
  assert.ok(hud.querySelector('.agy-studio-hud-session-avg').classList.contains('is-hidden'), 'No explicit session averages in this snapshot');

  // Live duration stopwatch ticks upward from 0.00s smoothly and displays real TTFT once first token arrives
  env.advanceTime(1250);
  assert.equal(kvTextMap(topHud).get('耗时'), '1.25s');
  assert.equal(matrixTextMap(topHud).get('耗时')?.turnVal, '1.25 s');
  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    source_label: '生成回复',
    context: { used_tokens: 60000, limit_tokens: 200000, used_percent: 30 },
    performance: {
      input_tokens: 12000,
      cache_read_tokens: 48000,
      output_tokens: 920,
      first_token_ms: 1250,
      duration_ms: 1250,
      started_at_ms: 1700000005000,
      tokens_per_second: 188.0,
      status: 'streaming',
      action_kind: 'responding',
      action_label: '生成回复',
      source_label: '生成回复',
    },
  });
  env.flushRAF();
  assert.equal(kvTextMap(topHud).get('TTFT'), '1.25s');
  assert.equal(kvTextMap(topHud).get('耗时'), '1.25s');

  // Tool call action label + target tooltip (new started_at_ms resets stopwatch to 0.00s)
  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    source_label: '查看文件',
    context: { used_tokens: 60000, limit_tokens: 200000, used_percent: 30 },
    performance: {
      input_tokens: 12000,
      cache_read_tokens: 48000,
      output_tokens: 260,
      duration_ms: 0,
      started_at_ms: 1700000009000,
      status: 'streaming',
      action_kind: 'tool_call',
      action_label: '查看文件',
      action_target: 'composer_hud.js',
      source_label: '查看文件',
    },
  });
  env.flushRAF();
  assert.equal(kvTextMap(topHud).get('耗时'), '0.00s');
  assert.match(topHud.textContent, /查看文件/);
  assert.equal(topHud.querySelector('.agy-studio-hud-src-chip')?.title, '查看文件 · composer_hud.js');
  assert.equal(hud.querySelector('.agy-studio-hud-pop-src')?.classList.contains('is-live'), true);

  // Completed / inactive session shows session averages (~5.20s / ~11.50s / 会话均值)
  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    source_label: '网关实时',
    context: { used_tokens: 60000, limit_tokens: 200000, used_percent: 30 },
    performance: {
      input_tokens: 12000,
      cache_read_tokens: 48000,
      output_tokens: 270,
      first_token_ms: 5200,
      first_token_fallback_used: true,
      duration_ms: 11500,
      duration_fallback_used: true,
      status: 'ok',
      source_label: '网关实时',
    },
  });
  env.flushRAF();
  assert.equal(kvTextMap(topHud).get('TTFT'), '~5.20s');
  assert.equal(kvTextMap(topHud).get('耗时'), '~11.50s');
  const fbMx = matrixTextMap(topHud);
  assert.equal(fbMx.get('首字')?.turnVal, '-');
  assert.equal(fbMx.get('首字')?.turnNote, '');
  assert.equal(fbMx.get('首字')?.sessVal, '5.20 s');
  assert.equal(fbMx.get('耗时')?.turnVal, '-');
  assert.equal(fbMx.get('耗时')?.turnNote, '');
  assert.equal(fbMx.get('耗时')?.sessVal, '11.50 s');

  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    source_label: '生成中',
    context: { used_tokens: 60000, limit_tokens: 200000, used_percent: 30 },
    performance: { input_tokens: 12000, cache_read_tokens: 48000, output_tokens: 270, status: 'streaming', source_label: '生成中' },
  });
  env.flushRAF();
  assert.match(topHud.textContent, /生成回复/);

  // 3. Completed state: 13976 ms formats cleanly to 13.98s + complete input/output/cache/usage/quota metadata
  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    source_label: '网关实时',
    context: {
      used_tokens: 136000,
      limit_tokens: 200000,
      remaining_tokens: 64000,
      used_percent: 68,
      breakdown_kind: 'gateway_5',
      system_prompt_tokens: 10000,
      tools_tokens: 30000,
      mcp_tokens: 8000,
      skills_tokens: 2000,
      messages_tokens: 86000,
      model_id: 'gemini-4-hydrogen-extra',
    },
    performance: {
      input_tokens: 36000,
      cache_read_tokens: 90000,
      cache_write_tokens: 10000,
      output_tokens: 2500,
      reasoning_tokens: 900,
      first_token_ms: 13976,
      duration_ms: 21500,
      tokens_per_second: 300,
      estimated_cost_usd: 0.0185,
      session_cost_usd: 0.082,
      session_total_tokens: 328000,
      quota_badge: '5h 98%',
      status: 'ok',
      source_label: '网关实时',
    },
  });
  env.flushRAF();

  assert.equal(hud.classList.contains('is-streaming'), false);
  assert.equal(topHud.classList.contains('is-streaming'), false);
  assert.equal(env.marquee(), null);
  assert.equal(topHud.querySelector('.agy-studio-hud-src-chip')?.classList.contains('is-hidden'), false);
  assert.equal(topHud.querySelector('.agy-studio-hud-src-chip')?.classList.contains('is-idle'), true);
  assert.equal(topHud.querySelector('.agy-studio-hud-src-chip')?.textContent, '空闲中');
  assert.doesNotMatch(topHud.textContent, /已就绪|未经网关/);
  assert.equal(topHud.querySelector('.agy-studio-hud-pop-badge')?.textContent, '网关实时');
  assert.equal(hud.querySelector('.agy-studio-hud-pct')?.textContent, '68%');
  assert.equal(hud.querySelector('.agy-studio-hud-cap')?.textContent, '136K/200K');
  assert.doesNotMatch(topHud.textContent, /13976 ms/);

  const doneKV = kvTextMap(topHud);
  assert.equal(doneKV.get('输入'), '136K');
  assert.equal(doneKV.get('输出'), '2.5K');
  assert.equal(doneKV.get('缓存'), '66%·90K');
  assert.equal(doneKV.get('TTFT'), '13.98s');
  assert.equal(doneKV.get('耗时'), '21.50s');
  assert.equal(doneKV.get('速率'), '300 t/s');
  assert.equal(doneKV.get('用量'), '328K');
  assert.equal(doneKV.get('费用'), '$0.08');

  assert.equal(hud.querySelector('.agy-studio-hud-ctx-pct')?.textContent, '已用 68%');
  assert.equal(hud.querySelector('.agy-studio-hud-ctx-ratio')?.textContent, '136K / 200K');
  assert.match(hud.querySelector('.agy-studio-hud-ctx-pop')?.textContent || '', /剩余.*64K/);

  const doneMx = matrixTextMap(topHud);
  assert.equal(doneMx.get('输入')?.turnVal, '136K');
  assert.equal(doneMx.get('输入')?.turnNote, '未缓存 36K');
  assert.equal(doneMx.get('输出')?.turnVal, '2.5K');
  assert.equal(doneMx.get('输出')?.turnNote, '思考 900');
  assert.equal(doneMx.get('缓存')?.turnVal, '90K');
  assert.equal(doneMx.get('缓存')?.turnNote, '命中 66% · 写 10K');
  assert.equal(doneMx.get('首字')?.turnVal, '13.98 s');
  assert.equal(doneMx.get('耗时')?.turnVal, '21.50 s');
  assert.equal(topHud.querySelector('.agy-studio-hud-hero-v')?.textContent, '328K');

  // Interactive fold via top fold button -> collapsed state + summary popover + persistence
  topFoldBtn.click();
  assert.equal(topHud.classList.contains('is-collapsed'), true);
  assert.equal(hud.classList.contains('is-collapsed'), true);
  assert.equal(foldBtn.classList.contains('is-expanded'), false);
  assert.equal(env.storage.get('agy_studio_hud_top_collapsed'), '1');
  const foldWrap = topHud.querySelector('.agy-studio-hud-fold-wrap');
  const foldPop = topHud.querySelector('.agy-studio-hud-fold-pop');
  assert.ok(foldWrap);
  assert.ok(foldPop);
  assert.equal(foldPop.classList.contains('is-open'), false, '收起瞬间不得立刻弹出概览浮层');
  foldWrap.dispatchEvent({ type: 'mouseenter' });
  await new Promise((r) => setTimeout(r, 320));
  assert.equal(foldPop.classList.contains('is-open'), false, '光标未移出时收起抑制必须持续生效');
  foldWrap.dispatchEvent({ type: 'mouseleave' });
  foldWrap.dispatchEvent({ type: 'mouseenter' });
  assert.equal(foldPop.classList.contains('is-open'), false, '移入初期应有防误触延迟');
  await new Promise((r) => setTimeout(r, 320));
  assert.equal(foldPop.classList.contains('is-open'), true, '移出再悬停满延迟后应展示概览浮层');
  assert.match(foldPop.textContent, /136K \/ 2\.5K/);
  assert.match(foldPop.textContent, /66%·90K/);
  assert.match(foldPop.textContent, /328K · \$0\.08/);

  // Re-expand via fold button -> 立即关闭概览浮层且不再闪烁
  foldBtn.click();
  assert.equal(foldPop.classList.contains('is-open'), false);
  assert.equal(topHud.classList.contains('is-collapsed'), false);
  assert.equal(hud.classList.contains('is-collapsed'), false);
  assert.equal(foldBtn.classList.contains('is-expanded'), true);
  assert.equal(env.storage.get('agy_studio_hud_top_collapsed'), '0');

  // 4. Zero/missing cache + rate limit degradation
  env.window.__studioOnMetricsUpdate({
    conversation_id: '11111111-1111-4111-8111-111111111111',
    source_kind: 'gateway',
    source_label: '网关实时',
    context: { used_tokens: 4000, limit_tokens: 200000, used_percent: 2 },
    performance: {
      input_tokens: 4000,
      output_tokens: 0,
      cache_read_tokens: 0,
      cache_write_tokens: 0,
      reasoning_tokens: 0,
      first_token_ms: 0,
      duration_ms: 0,
      status: 'rate_limited',
      error_hint: '429 quota exceeded',
      source_label: '网关实时',
    },
  });
  env.flushRAF();
  assert.match(topHud.textContent, /限流 \(429\)/);
  const degKV = kvTextMap(topHud);
  assert.equal(degKV.get('输出'), '-');
  assert.equal(degKV.get('缓存'), '-');
  assert.equal(degKV.get('TTFT'), '-');
  assert.equal(degKV.get('耗时'), '-');
  const degMx = matrixTextMap(topHud);
  assert.equal(degMx.get('输入')?.turnVal, '4K');
  assert.equal(degMx.get('输出')?.turnVal, '-');
  assert.equal(degMx.get('缓存')?.turnVal, '-');
  assert.equal(degMx.get('首字')?.turnVal, '-');
  assert.equal(degMx.get('耗时')?.turnVal, '-');
  const quotaPill = topHud.querySelector('.agy-studio-hud-quota-pill');
  assert.equal(quotaPill?.classList?.contains('is-hidden'), true);

  // 5. Responsive width breakpoints & clean dual unmount
  env.setFooterWidth(720);
  assert.equal(topHud.classList.contains('is-medium'), false);
  assert.equal(topHud.classList.contains('is-narrow'), false);
  assert.equal(topHud.classList.contains('is-compact'), false);
  env.setFooterWidth(600);
  assert.equal(topHud.classList.contains('is-medium'), true);
  assert.equal(topHud.classList.contains('is-narrow'), false);
  env.setFooterWidth(460);
  assert.equal(hud.classList.contains('is-narrow'), true);
  assert.equal(topHud.classList.contains('is-medium'), true);
  assert.equal(topHud.classList.contains('is-narrow'), true);
  assert.equal(hud.classList.contains('is-compact'), false);
  assert.equal(topHud.classList.contains('is-compact'), false);
  env.setFooterWidth(340);
  assert.equal(hud.classList.contains('is-compact'), true);
  assert.equal(topHud.classList.contains('is-compact'), true);
  assert.ok(topHud.querySelector('.agy-studio-hud-top-usage'));
  assert.ok(topHud.querySelector('.agy-studio-hud-m-out'));
  assert.ok(topHud.querySelector('.agy-studio-hud-m-ttft'));
  assert.ok(topHud.querySelector('.agy-studio-hud-m-cache'));

  env.window.__studioHudUnmount();
  assert.equal(env.hud(), null);
  assert.equal(env.topHud(), null);
  assert.equal(env.marquee(), null);
  assert.equal(env.pendingRAFCount(), 0);
  assert.equal(env.activeIntervalCount(), 0);
  assert.equal(env.globalListenerCount(), 0);
  assert.equal(env.window.history.pushState, env.originalHistory.pushState);
  assert.equal(env.window.history.replaceState, env.originalHistory.replaceState);
});

test('composer_hud restores persisted collapsed preference across reloads', () => {
  const env = createFakeDOMSandbox({
    cascadeId: '11111111-1111-4111-8111-111111111111',
    storage: { agy_studio_hud_top_collapsed: '1' },
  });
  assert.equal(env.topHud().classList.contains('is-collapsed'), true);
  assert.equal(env.hud().classList.contains('is-collapsed'), true);
  assert.equal(env.topHud().querySelector('.agy-studio-hud-fold-btn').classList.contains('is-expanded'), false);
  env.window.__studioHudUnmount();
});
