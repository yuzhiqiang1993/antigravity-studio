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
    assert.equal(update(empty), '优化提示词（跟随默认轻量模型）');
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
  assert.match(toast.textContent, /已停止提示词增强/);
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
  assert.equal(tipTitle.textContent, '正在优化 · 点击停止');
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
  assert.equal(tipTitle.textContent, '正在优化 · 点击停止');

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
  assert.match(toast.textContent, /已足够清晰/);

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
  assert.match(toast.textContent, /已足够清晰/);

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
