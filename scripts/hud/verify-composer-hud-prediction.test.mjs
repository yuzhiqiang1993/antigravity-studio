import assert from 'node:assert/strict';
import { test } from 'bun:test';
import { createFakeDOMSandbox } from './composer-hud-harness.mjs';

const conversation = '33333333-3333-4333-8333-333333333333';
const suggestion = '把这两种方案的耗时列出来';

async function composer() {
  const env = createFakeDOMSandbox({ cascadeId: conversation });
  let ts = 0;
  const snapshot = (status, active = 0) => ({
    conversation_id: conversation, updated_at: ++ts, source_kind: 'gateway',
    performance: { status }, subagents: { active_count: active },
  });
  async function preference(enabled) {
    const call = env.bridgeCalls.findLast(c => c.action === 'get_metrics');
    env.window.__studioOnBridgeReply(call.reqId, { ...snapshot('ok'), prediction_enabled: enabled });
    await Promise.resolve();
    env.flushRAF();
  }
  await preference(true);
  const push = (...args) => {
    env.window.__studioOnMetricsUpdate(snapshot(...args));
    env.flushRAF();
  };
  const key = (value, opts = {}) => {
    let taken = false;
    env.document.dispatchEvent({ type: 'keydown', key: value, target: env.input, ...opts,
      preventDefault() { taken = true; }, stopPropagation() {} });
    return taken;
  };
  const requests = () => env.bridgeCalls.filter(c => c.action === 'predict_prompt');
  const reply = async (call, payload = { text: suggestion }) => {
    env.window.__studioOnBridgeReply(call.reqId, typeof payload === 'string' ? { text: payload } : payload);
    await Promise.resolve();
    await Promise.resolve();
  };
  return { ...env, push, key, requests, reply, preference, ghost: () => env.card.querySelector('.agy-studio-prediction') };
}

const settle = (ms = 510) => new Promise(resolve => setTimeout(resolve, ms));

test('历史快照、工具间隙和活跃子代理不预测，最终成功只展示灰字，Tab 采纳且不发送', async () => {
  const e = await composer();
  try {
    e.push('ok');
    await settle();
    assert.equal(e.requests().length, 0);
    e.push('streaming');
    e.push('ok');
    e.push('streaming');
    e.push('ok', 1);
    await settle();
    assert.equal(e.requests().length, 0);
    e.push('ok');
    e.push('ok');
    await settle();
    assert.equal(e.requests().length, 1);
    const call = e.requests()[0];
    assert.equal(call.conversationId, conversation);
    assert.equal(call.text, undefined);
    assert.ok(call.sinceMs > 0);
    assert.ok(call.endedMs >= call.sinceMs);
    await e.reply(call);
    assert.equal(e.input.textContent, '');
    assert.equal(e.ghost()?.children[0].textContent, suggestion);
    assert.equal(e.key('Tab', { shiftKey: true }), false);
    assert.equal(e.key('Tab', { target: e.footer }), false);
    assert.equal(e.key('Tab'), true);
    assert.equal(e.ghost(), null);
    assert.equal(e.input.textContent, suggestion);
    assert.equal(e.key('Tab'), false);
    assert.equal(e.bridgeCalls.length, 2);
  } finally { e.window.__studioHudUnmount(); }
});

test('已生成候选后输入文字会隐藏，清空所有文字后立即复显且不重调模型；Esc 彻底忽略本轮', async () => {
  const e = await composer();
  try {
    e.push('streaming');
    e.push('ok');
    await settle();
    assert.equal(e.requests().length, 1);
    await e.reply(e.requests()[0]);
    assert.equal(e.ghost()?.children[0].textContent, suggestion);

    // 1. 用户输入文字 -> 隐藏灰字，但不销毁缓存
    e.input.textContent = '我想先改配置';
    e.document.dispatchEvent({ type: 'input', target: e.input });
    assert.equal(e.ghost(), null);

    // 2. 用户把文字全部清空 -> 立即复显缓存建议，不重发请求
    e.input.textContent = '';
    e.document.dispatchEvent({ type: 'input', target: e.input });
    assert.equal(e.ghost()?.children[0].textContent, suggestion);
    assert.equal(e.requests().length, 1);

    // 3. Tab 采纳后再全删空 -> 同样可复显
    assert.equal(e.key('Tab'), true);
    assert.equal(e.input.textContent, suggestion);
    assert.equal(e.ghost(), null);
    e.input.textContent = '';
    e.document.dispatchEvent({ type: 'input', target: e.input });
    assert.equal(e.ghost()?.children[0].textContent, suggestion);
    assert.equal(e.requests().length, 1);

    // 4. Esc 明确忽略 -> 之后再输入并清空，本轮不再复显
    e.key('Escape');
    assert.equal(e.ghost(), null);
    e.input.textContent = '随便打点字';
    e.document.dispatchEvent({ type: 'input', target: e.input });
    e.input.textContent = '';
    e.document.dispatchEvent({ type: 'input', target: e.input });
    assert.equal(e.ghost(), null);
    assert.equal(e.requests().length, 1);
  } finally { e.window.__studioHudUnmount(); }
});

test('窗口后台失焦不中断预测，有排队消息时不触发，转录未落盘支持短暂补查', async () => {
  const e = await composer();
  try {
    // 1. 有排队消息（Fiber 队列非空）时不触发预测
    e.card.__reactFiber$test = { memoizedProps: { queuedMessages: [{ text: '排队中的消息' }] }, return: null };
    e.push('streaming');
    e.push('ok');
    await settle();
    assert.equal(e.requests().length, 0, 'queued message must suppress prediction');

    // 2. 队列清空、且回复期间窗口不在焦点，结束后依然触发；遇到 pending 时自动补查一次
    e.card.__reactFiber$test = { memoizedProps: { queuedMessages: [] }, return: null };
    e.document.hasFocus = () => false;
    e.document.hidden = true;
    e.push('streaming');
    e.push('ok');
    await settle();
    assert.equal(e.requests().length, 1);
    await e.reply(e.requests()[0], { pending: true });
    assert.equal(e.ghost(), null);
    await settle(860);
    assert.equal(e.requests().length, 2);
    await e.reply(e.requests()[1], { text: suggestion });
    assert.equal(e.ghost()?.children[0].textContent, suggestion);
  } finally { e.window.__studioHudUnmount(); }
});

test('输入、IME、Esc、会话切换、关闭开关和卸载可取消在途请求，晚到回复无效', async () => {
  await Promise.all(['beforeinput', 'compositionstart', 'Escape', 'switch', 'disable', 'unmount'].map(async action => {
    const e = await composer();
    try {
      e.push('streaming');
      e.push('ok');
      await settle();
      const call = e.requests()[0];
      assert.ok(call, action);
      if (action === 'Escape') e.key('Escape');
      else if (action === 'switch') {
        e.convView.setAttribute('data-cascade-id', 'another-conversation');
        e.window.history.pushState({}, '', '/');
      } else if (action === 'disable') {
        e.window.__studioOnMetricsUpdate({ request_refresh: true });
        await e.preference(false);
      } else if (action === 'unmount') e.window.__studioHudUnmount();
      else e.document.dispatchEvent({ type: action, target: e.input });
      assert.ok(e.bridgeCalls.some(c => c.action === 'cancel_prediction' && c.targetReqId === call.reqId), action);
      e.input.textContent = '自己输入的内容';
      if (action !== 'unmount') await e.reply(call);
      assert.equal(e.ghost(), null, action);
      assert.equal(e.input.textContent, '自己输入的内容');
      assert.equal(e.key('Tab'), false);
    } finally { e.window.__studioHudUnmount?.(); }
  }));
});

test('出错、已取消、已有草稿、仅附件、非空原生提示和关闭后的新回合均不请求；空辅助 Lexical 节点允许预测', async () => {
  await Promise.all(['error', 'canceled', 'draft', 'image', 'native', 'disable'].map(async action => {
    const e = await composer();
    try {
      if (action === 'image') e.input.appendChild(e.document.createElement('img'));
      if (action === 'draft') e.input.textContent = '下一条';
      if (action === 'native') e.input.__lexicalEditor = {
        getEditorState: () => ({ _nodeMap: new Map([['hint', { getType: () => 'ghost-text', __text: '宿主自带补全' }]]) }),
        _nodes: new Map(), update() {},
      };
      if (action === 'disable') {
        e.window.__studioOnMetricsUpdate({ request_refresh: true });
        await e.preference(false);
      }
      e.push('streaming');
      e.push(['error', 'canceled'].includes(action) ? action : 'ok');
      await settle();
      assert.equal(e.requests().length, 0, action);
    } finally { e.window.__studioHudUnmount(); }
  }));

  // 空 Lexical 编辑器包含 linebreak / artificial / 空 ghost-text 节点时，仍判定为空并允许触发预测
  const e = await composer();
  try {
    e.input.__lexicalEditor = {
      getEditorState: () => ({
        _nodeMap: new Map([
          ['root', { getType: () => 'root' }],
          ['p1', { getType: () => 'paragraph' }],
          ['br', { getType: () => 'linebreak' }],
          ['aux', { getType: () => 'artificial' }],
          ['emptyGhost', { getType: () => 'ghost-text', __text: '' }],
        ]),
      }),
      _nodes: new Map(), update() {},
    };
    e.push('streaming');
    e.push('ok');
    await settle();
    assert.equal(e.requests().length, 1);
  } finally { e.window.__studioHudUnmount(); }
});

test('宿主占位文字在多层容器、前置装饰层、Grid 叠放与异步重挂场景下均被隐藏且不误伤非重叠文案', async () => {
  const rects = new WeakMap();
  const styles = new WeakMap();
  const e = await composer();
  const origGetStyle = e.window.getComputedStyle;
  e.window.getComputedStyle = (node) => styles.get(node) || origGetStyle(node);
  const setBox = (node, rect, style = {}) => {
    rects.set(node, rect);
    node.getBoundingClientRect = () => rects.get(node);
    styles.set(node, { backgroundColor: 'rgba(0, 0, 0, 0)', color: 'rgb(32, 33, 36)', ...style });
  };
  try {
    // 构造多层容器：card -> editorShell(relative) -> [前置无字装饰层, scrollWrap -> input(含内部装饰), 外层 placeholder, 输入框上方提示条, 右侧按钮]
    const editorShell = e.document.createElement('div');
    const deco = e.document.createElement('div');
    deco.className = 'pointer-events-none absolute inset-0';
    const scrollWrap = e.document.createElement('div');
    const innerDeco = e.document.createElement('span');
    innerDeco.className = 'pointer-events-none';
    e.input.appendChild(innerDeco);
    const placeholder = e.document.createElement('div');
    placeholder.className = 'custom-hint-overlay';
    placeholder.textContent = 'Ask anything, @ to mention';
    const aboveHint = e.document.createElement('div');
    aboveHint.className = 'pointer-events-none';
    aboveHint.textContent = '上方辅助提示';
    const rightBtn = e.document.createElement('button');
    rightBtn.textContent = '快捷';

    e.card.removeChild(e.input);
    e.input.isConnected = true;
    innerDeco.isConnected = true;
    scrollWrap.appendChild(e.input);
    editorShell.appendChild(deco);
    editorShell.appendChild(scrollWrap);
    editorShell.appendChild(placeholder);
    editorShell.appendChild(aboveHint);
    editorShell.appendChild(rightBtn);
    e.card.insertBefore(editorShell, e.footer);

    setBox(editorShell, { left: 100, top: 560, width: 600, height: 80 }, { position: 'relative' });
    setBox(scrollWrap, { left: 100, top: 590, width: 560, height: 40 }, { position: 'static' });
    setBox(e.input, { left: 108, top: 594, width: 540, height: 32 }, { paddingLeft: '8px', paddingTop: '4px' });
    setBox(deco, { left: 100, top: 560, width: 600, height: 80 }, { position: 'absolute', pointerEvents: 'none' });
    setBox(placeholder, { left: 116, top: 598, width: 220, height: 20 }, { position: 'static', pointerEvents: 'none' });
    setBox(aboveHint, { left: 108, top: 564, width: 120, height: 18 }, { position: 'absolute', pointerEvents: 'none' });
    setBox(rightBtn, { left: 640, top: 596, width: 48, height: 24 }, { position: 'absolute' });
    setBox(e.footer, { left: 100, top: 644, width: 600, height: 32 }, { position: 'static' });

    e.push('streaming');
    e.push('ok');
    await settle();
    await e.reply(e.requests()[0]);

    assert.equal(e.ghost()?.parentNode, editorShell, 'ghost 应挂载到最近定位祖先而非 static 滚动壳');
    assert.equal(placeholder.getAttribute('data-studio-placeholder'), '', '越过前置装饰层与多层包装后仍须隐藏宿主占位文字');
    assert.equal(e.input.getAttribute('data-studio-predicting'), '');
    assert.equal(aboveHint.getAttribute('data-studio-placeholder'), null, '不与输入区重叠的提示条不得被误隐藏');
    assert.equal(rightBtn.getAttribute('data-studio-placeholder'), null, '交互按钮不得被误隐藏');

    // 模拟输入文字后全删清空，且宿主占位节点在清空后才异步挂载（或轮播替换）
    e.input.textContent = '临时内容';
    e.document.dispatchEvent({ type: 'input', target: e.input });
    assert.equal(e.ghost(), null);
    assert.equal(placeholder.getAttribute('data-studio-placeholder'), null, '隐藏预测后须立即还原宿主占位属性');

    editorShell.removeChild(placeholder);
    e.input.textContent = '';
    e.document.dispatchEvent({ type: 'input', target: e.input });
    assert.equal(e.ghost()?.children[0].textContent, suggestion);

    // React 异步重新挂载了一个新的无特殊类名占位节点（Grid 同格叠放）
    const latePlaceholder = e.document.createElement('div');
    latePlaceholder.textContent = '继续提问...';
    scrollWrap.appendChild(latePlaceholder);
    setBox(latePlaceholder, { left: 116, top: 598, width: 140, height: 20 }, { position: 'static' });
    e.triggerMutations([{ target: scrollWrap, type: 'childList', addedNodes: [latePlaceholder], removedNodes: [] }]);
    assert.equal(latePlaceholder.getAttribute('data-studio-placeholder'), '', '异步挂载的新占位节点须立即被隐藏');

    // 隐藏或 Esc 清除后，所有残留标记与局部 observer 均须清理
    e.key('Escape');
    assert.equal(e.ghost(), null);
    assert.equal(latePlaceholder.getAttribute('data-studio-placeholder'), null);
    assert.equal(e.input.getAttribute('data-studio-predicting'), null);
  } finally { e.window.__studioHudUnmount(); }
  assert.ok(e.mutationObservers.every(obs => obs.targets.size === 0), '卸载后局部 placeholder observer 必须断开');
});

test('跨会话切回、轮次步数推进、发送极速结束与开关延迟回包均能补触发预测，支持右方向键采纳', async () => {
  // 1. 跨会话切走再切回：A 运行中切去 B，切回 A 时已是 ok，立即补触发预测，且支持 ArrowRight 采纳
  const e = await composer();
  try {
    const otherConv = '44444444-4444-4444-8444-444444444444';
    e.push('streaming');
    e.convView.setAttribute('data-cascade-id', otherConv);
    e.window.history.pushState({}, '', '/');
    const otherReq = e.bridgeCalls.findLast(c => c.action === 'get_metrics');
    e.window.__studioOnBridgeReply(otherReq.reqId, {
      conversation_id: otherConv, updated_at: 100, source_kind: 'gateway',
      performance: { status: 'ok', session_steps_count: 2 }, prediction_enabled: true,
    });
    await Promise.resolve();
    e.flushRAF();
    await settle(380);
    assert.equal(e.requests().length, 0, '切换到历史会话 B 不应触发预测');

    e.convView.setAttribute('data-cascade-id', conversation);
    e.window.history.pushState({}, '', '/');
    const backReq = e.bridgeCalls.findLast(c => c.action === 'get_metrics');
    e.window.__studioOnBridgeReply(backReq.reqId, {
      conversation_id: conversation, updated_at: 200, source_kind: 'gateway',
      performance: { status: 'ok', session_steps_count: 5, timestamp: 1700000005000 }, prediction_enabled: true,
    });
    await Promise.resolve();
    e.flushRAF();
    await settle(380);
    assert.equal(e.requests().length, 1, '切回已完成会话 A 须自动补触发预测');
    await e.reply(e.requests()[0], { text: '运行一下单测' });
    assert.equal(e.ghost()?.children[0].textContent, '运行一下单测');
    assert.equal(e.key('ArrowRight'), true, '空输入框显示预测时 ArrowRight 应采纳草稿');
    assert.equal(e.input.textContent, '运行一下单测');
    assert.equal(e.key('ArrowRight'), false, '输入框非空时 ArrowRight 不得被拦截');

    // 2. 轮询间隙错过极短 streaming 帧：仅 ok 帧轮次步数推进即可触发新一轮预测
    e.input.textContent = '';
    e.document.dispatchEvent({ type: 'input', target: e.input });
    e.window.__studioOnMetricsUpdate({
      conversation_id: conversation, updated_at: 201, source_kind: 'gateway',
      performance: { status: 'ok', session_steps_count: 8, timestamp: 1700000010000 },
    });
    e.flushRAF();
    await settle(380);
    assert.equal(e.requests().length, 2, '错过 streaming 帧时步数推进应兜底触发预测');
    assert.equal(e.requests()[1].sinceMs, 0);
    await e.reply(e.requests()[1], { text: '把改动提交吧' });
    assert.equal(e.ghost()?.children[0].textContent, '把改动提交吧');
  } finally { e.window.__studioHudUnmount(); }

  // 3. 新建空白会话发首句后跳入新 convId，即使直接收到 ok 且开关延迟回包，也须触发一次预测
  const freshConv = '55555555-5555-4555-8555-555555555555';
  const fresh = createFakeDOMSandbox({ cascadeId: '' });
  try {
    fresh.input.textContent = '帮我排查一下预测触发时机';
    fresh.document.dispatchEvent({ type: 'keydown', key: 'Enter', target: fresh.input, preventDefault() {}, stopPropagation() {} });
    fresh.input.textContent = '';
    fresh.convView.setAttribute('data-cascade-id', freshConv);
    fresh.window.history.pushState({}, '', '/');
    // 模拟 ok 推送早于 get_metrics(prediction_enabled=true) 到达
    fresh.window.__studioOnMetricsUpdate({
      conversation_id: freshConv, updated_at: 10, source_kind: 'gateway',
      performance: { status: 'ok', session_steps_count: 2 },
    });
    fresh.flushRAF();
    const metricsCall = fresh.bridgeCalls.findLast(c => c.action === 'get_metrics');
    fresh.window.__studioOnBridgeReply(metricsCall.reqId, {
      conversation_id: freshConv, updated_at: 11, source_kind: 'gateway',
      performance: { status: 'ok', session_steps_count: 2 }, prediction_enabled: true,
    });
    await Promise.resolve();
    fresh.flushRAF();
    // 推进沙盒虚拟时钟跨过发送冷却(600ms)，并等待冷却复查与防抖(320ms)结束后自动补发
    fresh.advanceTime(650);
    await settle(1050);
    const reqs = fresh.bridgeCalls.filter(c => c.action === 'predict_prompt');
    assert.equal(reqs.length, 1, '新会话首轮极速结束且开关晚到后须自动补发预测');
    assert.equal(reqs[0].conversationId, freshConv);
  } finally { fresh.window.__studioHudUnmount(); }
});
