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
