import assert from 'node:assert/strict';
import { test } from 'bun:test';
import { createFakeDOMSandbox } from './composer-hud-harness.mjs';

test('composer_hud optimizes prompt without requiring manual select-all and guards stale writebacks', async () => {
  const env = createFakeDOMSandbox({ cascadeId: '11111111-1111-4111-8111-111111111111' });
  const hud = env.hud();
  const optBtn = hud.querySelector('.agy-studio-hud-btn');
  assert.ok(optBtn);

  // 1. mousedown 阻止按钮抢夺输入框焦点
  let mousedownDefaultPrevented = false;
  optBtn.dispatchEvent({
    type: 'mousedown',
    preventDefault() { mousedownDefaultPrevented = true; },
  });
  assert.equal(mousedownDefaultPrevented, true, 'mousedown on optimize button must prevent focus steal');

  // 2. 模拟 Lexical/ProseMirror 富文本行为：未先全选直接 insertText 会失败，只有经 selectAll 后 insertText 才替换全文
  let editorSelectedAll = false;
  let editorInternalText = '未选中的原始提示词';
  let directTextAssignCount = 0;
  const origDesc = Object.getOwnPropertyDescriptor(Object.getPrototypeOf(env.input), 'textContent');
  Object.defineProperty(env.input, 'textContent', {
    configurable: true,
    get() { return origDesc.get.call(this); },
    set(val) {
      directTextAssignCount += 1;
      origDesc.set.call(this, val);
    },
  });
  env.input.textContent = editorInternalText;
  directTextAssignCount = 0;
  env.input.focus = () => { env.document.activeElement = env.input; };

  const fakeRange = {
    selectNodeContents() {},
    setStart() {},
    setEnd() {},
    collapse() { editorSelectedAll = false; },
  };
  const fakeSel = {
    rangeCount: 0,
    isCollapsed: true,
    anchorNode: null,
    focusNode: null,
    removeAllRanges() {
      this.rangeCount = 0;
      this.isCollapsed = true;
      editorSelectedAll = false;
    },
    addRange() {
      this.rangeCount = 1;
      this.isCollapsed = false;
      this.anchorNode = env.input;
      this.focusNode = env.input;
      editorSelectedAll = true;
    },
    toString() {
      return editorSelectedAll ? editorInternalText : '';
    },
  };
  env.window.getSelection = () => fakeSel;
  env.document.createRange = () => fakeRange;
  const execCalls = [];
  env.document.execCommand = (cmd, _ui, val) => {
    execCalls.push(cmd);
    if (cmd === 'selectAll') {
      fakeSel.addRange(fakeRange);
      return true;
    }
    if (cmd === 'insertText') {
      if (!editorSelectedAll) {
        return false;
      }
      editorInternalText = String(val);
      origDesc.set.call(env.input, editorInternalText);
      return true;
    }
    return false;
  };

  env.document.dispatchEvent({ type: 'input', target: env.input });
  optBtn.click();
  const optCall1 = env.bridgeCalls.findLast((c) => c.action === 'optimize_prompt');
  assert.ok(optCall1);
  env.window.__studioOnBridgeReply(
    optCall1.reqId,
    JSON.stringify({ optimized_text: '全量替换后的高质量提示词', model_id: 'gemini-3-flash', duration_ms: 180 })
  );
  await new Promise((resolve) => setTimeout(resolve, 80));

  assert.ok(execCalls.includes('selectAll'), 'should issue selectAll before replacing');
  assert.ok(execCalls.includes('insertText'), 'should use execCommand insertText');
  assert.equal(directTextAssignCount, 0, 'should not nuke rich editor DOM with direct textContent write when insertText succeeds');
  assert.equal(env.input.textContent, '全量替换后的高质量提示词');
  assert.equal(optBtn.classList.contains('is-success'), true);

  // 3. 多行排版写入应通过 insertLineBreak 保持换行，且不会重复插入多份结果
  const multiCalls = [];
  env.document.execCommand = (cmd, _ui, val) => {
    multiCalls.push({ cmd, val });
    if (cmd === 'selectAll') {
      fakeSel.addRange(fakeRange);
      return true;
    }
    if (cmd === 'insertText') {
      if (editorSelectedAll) {
        editorInternalText = String(val);
        editorSelectedAll = false;
      } else {
        editorInternalText += String(val);
      }
      origDesc.set.call(env.input, editorInternalText);
      return true;
    }
    if (cmd === 'insertLineBreak') {
      editorInternalText += '\n';
      origDesc.set.call(env.input, editorInternalText);
      return true;
    }
    return false;
  };
  let pasteCount = 0;
  env.input.addEventListener('paste', () => { pasteCount += 1; });
  optBtn.click();
  const optCallMulti = env.bridgeCalls.findLast((c) => c.action === 'optimize_prompt');
  assert.ok(optCallMulti && optCallMulti.reqId !== optCall1.reqId);
  env.window.__studioOnBridgeReply(
    optCallMulti.reqId,
    JSON.stringify({ optimized_text: '优化要求：\n1. 排版清晰\n2. 避免冗余', model_id: 'gemini-3-flash', duration_ms: 120 })
  );
  await new Promise((resolve) => setTimeout(resolve, 90));
  assert.equal(env.input.textContent, '优化要求：\n1. 排版清晰\n2. 避免冗余');
  assert.equal(pasteCount, 0, 'should not fire duplicate paste fallback once insertLinesViaExecCommand succeeds');
  assert.equal(multiCalls.filter((c) => c.cmd === 'insertLineBreak').length, 2);

  // 4. 请求在途期间若输入框被清空（如用户已发送），返回后不得把内容塞回空输入框
  optBtn.click();
  const optCall2 = env.bridgeCalls.findLast((c) => c.action === 'optimize_prompt');
  assert.ok(optCall2 && optCall2.reqId !== optCallMulti.reqId);
  origDesc.set.call(env.input, '');
  editorInternalText = '';
  env.window.__studioOnBridgeReply(
    optCall2.reqId,
    JSON.stringify({ optimized_text: '不应回填的内容', model_id: 'gemini-3-flash', duration_ms: 90 })
  );
  await new Promise((resolve) => setTimeout(resolve, 40));
  assert.equal(env.input.textContent, '', 'must not write optimized prompt back into cleared/sent input');

  env.window.__studioHudUnmount();
});

test('composer_hud clears a stale optimization model and surfaces the server selection error without changing input', async () => {
  const conversation_id = '11111111-1111-4111-8111-111111111111';
  const env = createFakeDOMSandbox({ cascadeId: conversation_id });
  const btn = env.hud().querySelector('.agy-studio-hud-btn');
  const update = (fields) => {
    env.window.__studioOnMetricsUpdate({ conversation_id, source_kind: 'empty', ...fields });
    env.flushRAF();
    return btn.getAttribute('aria-label');
  };
  // Go may omit optimize_model when the configuration is empty.
  for (const empty of [{ optimize_model: ' ' }, {}]) {
    assert.equal(update({ optimize_model: 'fixture-model' }), '优化提示词（fixture-model）');
    assert.equal(update(empty), '优化提示词（默认轻量模型）');
  }
  const original = '测试输入';
  env.input.textContent = original;
  env.document.dispatchEvent({ type: 'input', target: env.input });
  btn.click();
  const requests = env.bridgeCalls.filter((c) => c.action === 'optimize_prompt');
  assert.equal(requests.length, 1);
  const [req] = requests;
  assert.deepEqual(req, { action: 'optimize_prompt', reqId: req.reqId, text: original, conversationId: conversation_id });
  const error = '请先在 Studio 设置中选择提示词优化模型';
  env.window.__studioOnBridgeReply(req.reqId, JSON.stringify({ ok: false, error }));
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.equal(env.hud().querySelector('.agy-studio-hud-toast').textContent, error);
  assert.equal(btn.classList.contains('is-error'), true);
  assert.equal(env.input.textContent, original);
  env.window.__studioHudUnmount();
});

test('composer_hud allows user to stop in-flight optimization immediately and ignores late replies', async () => {
  const env = createFakeDOMSandbox({ cascadeId: '11111111-1111-4111-8111-111111111111' });
  const hud = env.hud();
  const optBtn = hud.querySelector('.agy-studio-hud-btn');
  const toast = hud.querySelector('.agy-studio-hud-toast');
  assert.ok(optBtn && toast);

  env.input.textContent = '原始待优化内容';
  env.document.dispatchEvent({ type: 'input', target: env.input });

  // 点击开始优化
  optBtn.click();
  assert.equal(optBtn.classList.contains('is-loading'), true);
  const optCall = env.bridgeCalls.findLast((c) => c.action === 'optimize_prompt');
  assert.ok(optCall);

  // 优化进行中再次点击按钮主动停止
  optBtn.click();
  assert.equal(optBtn.classList.contains('is-loading'), false, 'clicking optimize button during loading should stop immediately');
  assert.match(toast.textContent, /已停止优化/);
  const cancelCall = env.bridgeCalls.findLast((c) => c.action === 'cancel_optimize');
  assert.ok(cancelCall, 'stopping optimize should notify backend with cancel_optimize');
  assert.equal(cancelCall.targetReqId, optCall.reqId);

  // 旧请求即使延迟返回也不得覆盖输入框或切回成功态
  env.window.__studioOnBridgeReply(
    optCall.reqId,
    JSON.stringify({ optimized_text: '被取消后延迟到达的内容', model_id: 'gemini-3-flash', duration_ms: 500 })
  );
  await new Promise((resolve) => setTimeout(resolve, 20));
  assert.equal(env.input.textContent, '原始待优化内容');
  assert.equal(optBtn.classList.contains('is-success'), false);

  env.window.__studioHudUnmount();
});

test('composer_hud isolates prompt optimization progress across conversation switches', async () => {
  const convA = '11111111-1111-4111-8111-111111111111';
  const convB = '22222222-2222-4222-8222-222222222222';
  const env = createFakeDOMSandbox({ cascadeId: convA });
  const hud = env.hud();
  const optBtn = hud.querySelector('.agy-studio-hud-btn');
  const toast = hud.querySelector('.agy-studio-hud-toast');
  const tipTitle = hud.querySelector('.agy-studio-hud-opt-tip-title');
  assert.ok(optBtn && toast && tipTitle);

  // 会话 A 只有性能快照；顶栏可用，但不显示没有读数的上下文圆环。
  env.window.__studioOnMetricsUpdate({ conversation_id: convA, source_kind: 'gateway', performance: { duration_ms: 800 } });
  env.flushRAF();
  assert.equal(env.topHud().classList.contains('is-empty'), false);
  assert.ok(hud.querySelector('.agy-studio-hud-seg').classList.contains('is-hidden'));

  // 1. 在会话 A 中发起提示词增强
  env.input.textContent = '会话 A 待优化内容';
  env.document.dispatchEvent({ type: 'input', target: env.input });
  optBtn.click();
  assert.equal(optBtn.classList.contains('is-loading'), true);
  assert.equal(tipTitle.textContent, '优化中 · 点击停止');
  const optCallA = env.bridgeCalls.findLast((c) => c.action === 'optimize_prompt');
  assert.ok(optCallA);

  // 2. 切换到空白会话 B：按钮应立即解除 loading 并随空输入隐藏，不继承会话 A 进度
  env.convView.setAttribute('data-cascade-id', convB);
  env.input.textContent = '';
  env.triggerMutations();
  env.window.__studioOnMetricsUpdate({ conversation_id: convA, source_kind: 'gateway', performance: { duration_ms: 900 } });
  env.flushRAF();
  assert.ok(env.topHud().classList.contains('is-empty') && hud.classList.contains('is-empty'), 'A late update for A must not reveal telemetry in empty B');
  assert.equal(optBtn.classList.contains('is-loading'), false, 'switching to conv B must not inherit conv A loading state');
  assert.equal(optBtn.classList.contains('is-hidden'), true, 'empty conv B must hide optimize button even while conv A is optimizing');
  assert.equal(tipTitle.textContent, '优化提示词');

  // 3. 在会话 B 中输入并独立发起优化，再点击停止应仅取消会话 B
  env.input.textContent = '会话 B 自己的提示词';
  env.document.dispatchEvent({ type: 'input', target: env.input });
  assert.equal(optBtn.classList.contains('is-hidden'), false);
  assert.equal(optBtn.classList.contains('is-loading'), false);

  optBtn.click();
  assert.equal(optBtn.classList.contains('is-loading'), true);
  const optCallB = env.bridgeCalls.findLast((c) => c.action === 'optimize_prompt');
  assert.ok(optCallB && optCallB.reqId !== optCallA.reqId, 'conv B should launch its own optimize request');

  optBtn.click();
  assert.equal(optBtn.classList.contains('is-loading'), false);
  const cancelCallB = env.bridgeCalls.findLast((c) => c.action === 'cancel_optimize');
  assert.ok(cancelCallB && cancelCallB.targetReqId === optCallB.reqId, 'stopping in conv B must only cancel conv B');

  // 4. 切回仍在优化中的会话 A，应恢复会话 A 自身的 loading 状态
  env.convView.setAttribute('data-cascade-id', convA);
  env.input.textContent = '会话 A 待优化内容';
  env.triggerMutations();
  assert.equal(optBtn.classList.contains('is-loading'), true, 'returning to conv A while still in flight must restore conv A loading state');
  assert.equal(tipTitle.textContent, '优化中 · 点击停止');

  // 5. 切到会话 B 后会话 A 在后台报错/超时，不得把会话 B 染红或弹会话 A 的提示
  env.convView.setAttribute('data-cascade-id', convB);
  env.input.textContent = '会话 B 自己的提示词';
  env.triggerMutations();
  toast.textContent = '';
  toast.classList.remove('is-show');
  env.window.__studioOnBridgeReply(optCallA.reqId, '', '请求 Studio 后端超时');
  await new Promise((resolve) => setTimeout(resolve, 20));
  assert.equal(optBtn.classList.contains('is-error'), false, 'conv A background error must not affect conv B button');
  assert.equal(optBtn.classList.contains('is-loading'), false);
  assert.equal(toast.textContent, '', 'conv A background error must not pop toast on conv B');

  // 6. 再次切回会话 A，因后台已结束不应卡在 loading
  env.convView.setAttribute('data-cascade-id', convA);
  env.triggerMutations();
  assert.equal(optBtn.classList.contains('is-loading'), false, 'conv A should not stay stuck in loading after finishing off-screen');

  env.window.__studioHudUnmount();
});

test('composer_hud short-circuits trivial inputs, blocks oversized prompts, and deduplicates or fixes full-width chip tokens', async () => {
  const env = createFakeDOMSandbox({ cascadeId: '11111111-1111-4111-8111-111111111111' });
  const hud = env.hud();
  const optBtn = hud.querySelector('.agy-studio-hud-btn');
  const toast = hud.querySelector('.agy-studio-hud-toast');
  assert.ok(optBtn && toast);

  // 1. 纯斜杠命令直接零延迟提示“已足够清晰”，不发后端请求
  env.input.textContent = '/git-commit-helper';
  env.document.dispatchEvent({ type: 'input', target: env.input });
  const beforeSlashCalls = env.bridgeCalls.filter((c) => c.action === 'optimize_prompt').length;
  optBtn.click();
  assert.equal(env.bridgeCalls.filter((c) => c.action === 'optimize_prompt').length, beforeSlashCalls);
  assert.match(toast.textContent, /挺清楚，不用改/);

  // 2. 超长文本（>24000 字符）在前端直接拦截，不发后端请求
  env.input.textContent = 'a'.repeat(24001);
  env.document.dispatchEvent({ type: 'input', target: env.input });
  optBtn.click();
  assert.equal(env.bridgeCalls.filter((c) => c.action === 'optimize_prompt').length, beforeSlashCalls);
  assert.match(toast.textContent, /24000/);

  // 3. 仅有单个 Skill 芯片而无自然语言描述时同样直接短路
  const FakeEl = env.input.constructor;
  env.input.textContent = '';
  env.input.children = [];
  const onlyChip = new FakeEl('span');
  onlyChip.setAttribute('data-lexical-decorator', 'true');
  onlyChip.setAttribute('contenteditable', 'false');
  onlyChip.textContent = 'humanizer-zh';
  env.input.appendChild(onlyChip);
  env.document.dispatchEvent({ type: 'input', target: env.input });
  optBtn.click();
  assert.equal(env.bridgeCalls.filter((c) => c.action === 'optimize_prompt').length, beforeSlashCalls);
  assert.match(toast.textContent, /挺清楚，不用改/);

  // 4. Lexical 芯片回写兼容模型返回的全角冒号与重复芯片引用
  env.input.children = [];
  const liveSkill = {
    __key: 'chip-k1',
    getKey: () => 'chip-k1',
    getType: () => 'skill',
    exportJSON: () => ({ type: 'skill', version: 1, skillName: 'humanizer-zh' }),
    remove() {},
  };
  const liveText = {
    __key: 'txt-k1',
    getKey: () => 'txt-k1',
    getType: () => 'text',
    getTextContent: () => '帮我润色这段话 ',
    exportJSON: () => ({ detail: 0, format: 0, mode: 'normal', style: '', text: '帮我润色这段话 ', type: 'text', version: 1 }),
  };
  const makePara = (children = []) => ({
    __children: children,
    getType: () => 'paragraph',
    getFirstChild() { return this.__children[0] || null; },
    getChildren() { return this.__children.slice(); },
    append(...nodes) { this.__children.push(...nodes); },
    remove() {},
    exportJSON: () => ({ children: [], direction: 'ltr', format: '', indent: 0, type: 'paragraph', version: 1, textFormat: 0, textStyle: '' }),
  });
  const initPara = makePara([liveText, liveSkill]);
  liveText.getNextSibling = () => liveSkill;
  liveSkill.getNextSibling = () => null;
  initPara.getNextSibling = () => null;

  const root = {
    __children: [initPara],
    getFirstChild() { return this.__children[0] || null; },
    getChildren() { return this.__children.slice(); },
    append(...nodes) { this.__children.push(...nodes); },
    selectEnd() {},
  };
  const nodeMap = new Map([['root', root], ['chip-k1', liveSkill], ['txt-k1', liveText]]);
  const domChip = new FakeEl('span');
  domChip.setAttribute('data-lexical-decorator', 'true');
  domChip.setAttribute('contenteditable', 'false');
  domChip.textContent = 'humanizer-zh';
  env.input.appendChild(domChip);

  class ParagraphKlass {
    static importJSON() { return makePara([]); }
  }
  class TextKlass {
    static importJSON(json) {
      return {
        getType: () => 'text',
        getTextContent: () => json.text,
        exportJSON: () => ({ ...json }),
      };
    }
  }
  const syncChildrenLinks = () => {
    for (let i = 0; i < root.__children.length; i++) {
      const p = root.__children[i];
      p.getNextSibling = () => root.__children[i + 1] || null;
      if (Array.isArray(p.__children)) {
        for (let j = 0; j < p.__children.length; j++) {
          p.__children[j].getNextSibling = () => p.__children[j + 1] || null;
        }
      }
    }
  };
  env.input.__lexicalEditor = {
    _nodes: new Map([['paragraph', { klass: ParagraphKlass }], ['text', { klass: TextKlass }]]),
    getElementByKey: (k) => (k === 'chip-k1' ? domChip : null),
    getEditorState: () => ({
      _nodeMap: nodeMap,
      read(fn) { syncChildrenLinks(); fn(); },
    }),
    update(fn) {
      root.__children = [];
      fn();
      syncChildrenLinks();
    },
    focus() {},
  };

  optBtn.click();
  const optCall = env.bridgeCalls.findLast((c) => c.action === 'optimize_prompt');
  assert.ok(optCall);
  env.window.__studioOnBridgeReply(
    optCall.reqId,
    JSON.stringify({
      optimized_text: '请结合 [[CHIP_0：humanizer-zh]] 润色文本，避免重复 [[CHIP_0:humanizer-zh]]。',
      model_id: 'gemini-3-flash',
      duration_ms: 90,
    })
  );
  await new Promise((resolve) => setTimeout(resolve, 30));
  assert.equal(optBtn.classList.contains('is-success'), true);
  const chipInstances = root.__children[0].__children.filter((n) => n === liveSkill);
  assert.equal(chipInstances.length, 1, 'duplicate chip reference must be deduplicated so live chip mounts once');

  env.window.__studioHudUnmount();
});

test('composer_hud offers one-click undo toast after write-back and guards user edits before restoring', async () => {
  const env = createFakeDOMSandbox({ cascadeId: '33333333-3333-4333-8333-333333333333' });
  const hud = env.hud();
  const optBtn = hud.querySelector('.agy-studio-hud-btn');
  const toast = hud.querySelector('.agy-studio-hud-toast');
  assert.ok(optBtn && toast);

  let editorSelectedAll = false;
  let editorInternalText = '帮我看下这里为什么报错';
  const origDesc = Object.getOwnPropertyDescriptor(Object.getPrototypeOf(env.input), 'textContent');
  origDesc.set.call(env.input, editorInternalText);
  env.input.focus = () => { env.document.activeElement = env.input; };
  const fakeRange = { selectNodeContents() {}, setStart() {}, setEnd() {}, collapse() { editorSelectedAll = false; } };
  const fakeSel = {
    rangeCount: 0, isCollapsed: true, anchorNode: null, focusNode: null,
    removeAllRanges() { this.rangeCount = 0; this.isCollapsed = true; editorSelectedAll = false; },
    addRange() { this.rangeCount = 1; this.isCollapsed = false; this.anchorNode = env.input; this.focusNode = env.input; editorSelectedAll = true; },
    toString() { return editorSelectedAll ? editorInternalText : ''; },
  };
  env.window.getSelection = () => fakeSel;
  env.document.createRange = () => fakeRange;
  env.document.execCommand = (cmd, _ui, val) => {
    if (cmd === 'selectAll') { fakeSel.addRange(fakeRange); return true; }
    if (cmd === 'insertText') {
      if (!editorSelectedAll) return false;
      editorInternalText = String(val);
      origDesc.set.call(env.input, editorInternalText);
      return true;
    }
    return false;
  };

  // 1. 优化写回后弹出带「还原」按钮的 Toast，点击可精准还原原草稿
  env.document.dispatchEvent({ type: 'input', target: env.input });
  optBtn.click();
  const call1 = env.bridgeCalls.findLast((c) => c.action === 'optimize_prompt');
  env.window.__studioOnBridgeReply(
    call1.reqId,
    JSON.stringify({ optimized_text: '请排查当前报错的根本原因并给出分析（暂不修改代码）。', model_id: 'gemini-3-flash', duration_ms: 150 })
  );
  await new Promise((resolve) => setTimeout(resolve, 60));
  assert.equal(env.input.textContent, '请排查当前报错的根本原因并给出分析（暂不修改代码）。');
  assert.equal(toast.classList.contains('has-action'), true);
  const undoBtn = toast.querySelector('.agy-studio-hud-toast-action');
  assert.ok(undoBtn && undoBtn.textContent === '还原');

  undoBtn.click();
  await new Promise((resolve) => setTimeout(resolve, 60));
  assert.equal(env.input.textContent, '帮我看下这里为什么报错');
  assert.match(toast.textContent, /已还原原草稿/);

  // 2. 若用户在写回后手动修改了输入框，再点「还原」不得覆盖用户的新内容
  optBtn.click();
  const call2 = env.bridgeCalls.findLast((c) => c.action === 'optimize_prompt');
  env.window.__studioOnBridgeReply(
    call2.reqId,
    JSON.stringify({ optimized_text: '改写版本二', model_id: 'gemini-3-flash', duration_ms: 90 })
  );
  await new Promise((resolve) => setTimeout(resolve, 60));
  const undoBtn2 = toast.querySelector('.agy-studio-hud-toast-action');
  assert.ok(undoBtn2);
  editorInternalText = '用户手工又追加了新要求';
  origDesc.set.call(env.input, editorInternalText);
  undoBtn2.click();
  await new Promise((resolve) => setTimeout(resolve, 40));
  assert.equal(env.input.textContent, '用户手工又追加了新要求');
  assert.match(toast.textContent, /保留当前输入/);

  env.window.__studioHudUnmount();
});

test('composer_hud supports combinable quick scene presets via menu trigger or right-click and forwards whitelisted IDs', async () => {
  const env = createFakeDOMSandbox({ cascadeId: '44444444-4444-4444-8444-444444444444' });
  const hud = env.hud();
  const optBtn = hud.querySelector('.agy-studio-hud-btn');
  const menuBtn = hud.querySelector('.agy-studio-hud-opt-menu-btn');
  assert.ok(optBtn && menuBtn);
  assert.equal(menuBtn.classList.contains('is-hidden'), true);

  env.input.textContent = '帮我看看为啥偶发超时';
  env.document.dispatchEvent({ type: 'input', target: env.input });
  assert.equal(menuBtn.classList.contains('is-hidden'), false);

  // 点击分体箭头展开模板浮层，未选态应标明「通用默认」，随后多选叠加「排障修 Bug」+「极简直给」
  menuBtn.click();
  const pop = env.document.body.querySelector('.agy-studio-hud-opt-pop');
  assert.ok(pop && pop.classList.contains('is-open'));
  assert.equal(pop.querySelector('.agy-studio-hud-opt-pop-count').textContent, '通用默认');
  const findPresetChip = (id) => pop.querySelectorAll('.agy-studio-hud-opt-pop-chip').find((n) => n.getAttribute('data-opt-preset') === id);
  const bugfixChip = findPresetChip('bugfix');
  const minimalChip = findPresetChip('minimal');
  assert.ok(bugfixChip && minimalChip);
  bugfixChip.click();
  findPresetChip('minimal').click();
  assert.equal(menuBtn.classList.contains('has-presets'), true);

  env.window.__studioOnMetricsUpdate({ request_refresh: true, language: 'fr-FR' });
  env.flushRAF();
  assert.equal(menuBtn.getAttribute('aria-label'), 'Scene presets (2 active)');
  assert.equal(findPresetChip('minimal').querySelector('.agy-studio-hud-opt-pop-chip-name').textContent, 'Ultra Brief');
  assert.equal(findPresetChip('bugfix').getAttribute('aria-pressed'), 'true');
  assert.equal(pop.querySelector('.agy-studio-hud-opt-pop-count').textContent, '2 active');

  // 点「立即优化」触发 optimize_prompt 并携带白名单 presetIds
  const runBtn = pop.querySelector('.agy-studio-hud-opt-pop-run');
  assert.ok(runBtn);
  runBtn.click();
  assert.equal(pop.classList.contains('is-open'), false);
  const req1 = env.bridgeCalls.findLast((c) => c.action === 'optimize_prompt');
  assert.deepEqual(req1.presetIds, ['bugfix', 'minimal']);
  env.window.__studioOnBridgeReply(req1.reqId, JSON.stringify({ optimized_text: '请先定位超时根因并给最小修复方案。' }));
  await new Promise((resolve) => setTimeout(resolve, 20));

  // 右键星形按钮同样可呼出浮层，清空后再次优化不再带 presetIds
  optBtn.dispatchEvent({ type: 'contextmenu', preventDefault() {}, stopPropagation() {} });
  assert.equal(pop.classList.contains('is-open'), true);
  const clearBtn = pop.querySelector('.agy-studio-hud-opt-pop-clear');
  assert.ok(clearBtn);
  clearBtn.click();
  assert.equal(menuBtn.classList.contains('has-presets'), false);

  // Studio 保存自定义提示词后推送 optimize_custom=true，浮层同步展示「已自定义」
  env.window.__studioOnMetricsUpdate({
    conversation_id: '44444444-4444-4444-8444-444444444444',
    source_kind: 'empty',
    language: 'zh-CN',
    optimize_model: 'gemini-3-flash',
    optimize_custom: true,
    updated_at: Date.now(),
  });
  env.flushRAF();
  assert.equal(pop.querySelector('.agy-studio-hud-opt-pop-count').textContent, '已自定义');

  pop.querySelector('.agy-studio-hud-opt-pop-run').click();
  const req2 = env.bridgeCalls.findLast((c) => c.action === 'optimize_prompt');
  assert.equal('presetIds' in req2, false);

  env.window.__studioHudUnmount();
});

test('composer_hud triggers and cancels prompt optimization via configurable cross-platform shortcut inside composer scope only', async () => {
  const convId = '55555555-5555-4555-8555-555555555555';
  const env = createFakeDOMSandbox({ cascadeId: convId });
  const hud = env.hud();
  const optKbd = hud.querySelector('.agy-studio-hud-opt-tip-kbd');
  assert.ok(optKbd);

  const fireKey = (target, opts) => {
    let prevented = false;
    let stopped = false;
    env.document.dispatchEvent({
      type: 'keydown',
      target,
      code: '',
      key: '',
      altKey: false,
      ctrlKey: false,
      metaKey: false,
      shiftKey: false,
      repeat: false,
      isComposing: false,
      preventDefault() { prevented = true; },
      stopPropagation() { stopped = true; },
      stopImmediatePropagation() { stopped = true; },
      ...opts,
    });
    return { prevented, stopped };
  };

  // 1. 输入框为空时默认 Alt+P 放行，不拦截宿主事件
  const emptyRes = fireKey(env.input, { code: 'KeyP', key: 'p', altKey: true });
  assert.equal(emptyRes.prevented, false);
  assert.equal(env.bridgeCalls.filter((c) => c.action === 'optimize_prompt').length, 0);

  // 2. 焦点在输入框外部（document.body）即使输入框有字也放行
  env.input.textContent = '帮我排查为什么偶发超时';
  env.document.dispatchEvent({ type: 'input', target: env.input });
  const outsideRes = fireKey(env.document.body, { code: 'KeyP', key: 'p', altKey: true });
  assert.equal(outsideRes.prevented, false);
  assert.equal(env.bridgeCalls.filter((c) => c.action === 'optimize_prompt').length, 0);

  // 3. IME 组合输入或 repeat 连发时放行
  assert.equal(fireKey(env.input, { code: 'KeyP', altKey: true, isComposing: true }).prevented, false);
  assert.equal(fireKey(env.input, { code: 'KeyP', altKey: true, repeat: true }).prevented, false);

  // 4. 输入框聚焦且有内容时按 Alt+P 拦截并触发优化，优化中再按一次立即取消
  const startRes = fireKey(env.input, { code: 'KeyP', key: 'π', altKey: true });
  assert.equal(startRes.prevented, true);
  assert.equal(startRes.stopped, true);
  assert.equal(env.bridgeCalls.filter((c) => c.action === 'optimize_prompt').length, 1);

  const cancelRes = fireKey(env.input, { code: 'KeyP', key: 'π', altKey: true });
  assert.equal(cancelRes.prevented, true);
  assert.equal(env.bridgeCalls.filter((c) => c.action === 'cancel_optimize').length, 1);

  // 5. 热更新自定义快捷键（Alt+Shift+KeyO）后立即生效且旧默认键不再触发
  env.window.__studioOnMetricsUpdate({
    conversation_id: convId,
    source_kind: 'empty',
    language: 'zh-CN',
    optimize_shortcut: 'Alt+Shift+KeyO',
    updated_at: Date.now(),
  });
  env.flushRAF();
  assert.equal(optKbd.classList.contains('is-hidden'), false);
  assert.match(optKbd.textContent, /O$/);
  assert.equal(fireKey(env.input, { code: 'KeyP', altKey: true }).prevented, false);
  const customRes = fireKey(env.input, { code: 'KeyO', altKey: true, shiftKey: true });
  assert.equal(customRes.prevented, true);
  const customReq = env.bridgeCalls.findLast((c) => c.action === 'optimize_prompt');
  env.window.__studioOnBridgeReply(customReq.reqId, JSON.stringify({ optimized_text: '请排查偶发超时根因。' }));
  await new Promise((resolve) => setTimeout(resolve, 20));

  // 6. 热更新为 none 禁用后隐藏键帽且不再拦截按键
  env.window.__studioOnMetricsUpdate({
    conversation_id: convId,
    source_kind: 'empty',
    language: 'zh-CN',
    optimize_shortcut: 'none',
    updated_at: Date.now() + 10,
  });
  env.flushRAF();
  assert.equal(optKbd.classList.contains('is-hidden'), true);
  assert.equal(fireKey(env.input, { code: 'KeyO', altKey: true, shiftKey: true }).prevented, false);

  env.window.__studioHudUnmount();
});
