import assert from 'node:assert/strict';
import { test } from 'bun:test';
import { createFakeDOMSandbox } from './composer-hud-harness.mjs';

test('composer_hud preserves inline skill chip DOM nodes around rewritten prompt text', async () => {
  const env = createFakeDOMSandbox({ cascadeId: '11111111-1111-4111-8111-111111111111' });
  const hud = env.hud();
  const optBtn = hud.querySelector('.agy-studio-hud-btn');
  assert.ok(optBtn);

  // 构造带 <span contenteditable="false"> Skill 药丸的富文本编辑器结构
  const FakeEl = env.input.constructor;
  const p = new FakeEl('p');
  const textSpan = new FakeEl('span');
  textSpan.textContent = '帮我优化提示词排版并保留 skill  ';
  const skillChip = new FakeEl('span');
  skillChip.setAttribute('data-lexical-decorator', 'true');
  skillChip.setAttribute('contenteditable', 'false');
  skillChip.textContent = 'humanizer-zh';
  p.appendChild(textSpan);
  p.appendChild(skillChip);
  env.input.appendChild(p);
  env.input.focus = () => { env.document.activeElement = env.input; };

  let currentRange = null;
  const fakeSel = {
    rangeCount: 0,
    isCollapsed: true,
    anchorNode: null,
    focusNode: null,
    removeAllRanges() {
      this.rangeCount = 0;
      this.isCollapsed = true;
      currentRange = null;
    },
    addRange(r) {
      this.rangeCount = 1;
      this.isCollapsed = Boolean(r.collapsed);
      this.anchorNode = env.input;
      this.focusNode = env.input;
      currentRange = r;
    },
    toString() {
      return currentRange ? currentRange.toString() : '';
    },
  };
  env.window.getSelection = () => fakeSel;
  env.document.createRange = () => ({
    startBeforeChip: false,
    endBeforeChip: false,
    collapsed: false,
    selectNodeContents() {},
    setStart() { this.startBeforeChip = true; },
    setStartAfter() { this.startBeforeChip = false; this.collapsed = true; },
    setEnd() { this.collapsed = false; },
    setEndBefore(node) {
      this.endBeforeChip = node === skillChip;
      this.collapsed = !textSpan.textContent;
    },
    setEndAfter() { this.collapsed = true; },
    collapse() { this.collapsed = true; },
    toString() {
      return this.endBeforeChip ? textSpan.textContent : '';
    },
  });
  env.document.execCommand = (cmd, _ui, val) => {
    if (cmd === 'insertText' && currentRange?.endBeforeChip) {
      if (!currentRange.collapsed) {
        textSpan.textContent = String(val);
        currentRange.collapsed = true;
      } else {
        textSpan.textContent += String(val);
      }
      return true;
    }
    if (cmd === 'insertLineBreak' && currentRange?.endBeforeChip) {
      textSpan.textContent += '\n';
      return true;
    }
    return false;
  };

  env.document.dispatchEvent({ type: 'input', target: env.input });
  optBtn.click();
  const optCall = env.bridgeCalls.findLast((c) => c.action === 'optimize_prompt');
  assert.ok(optCall);
  assert.equal(
    optCall.text,
    '帮我优化提示词排版并保留 skill  [[CHIP_0:humanizer-zh]]',
    'inline skill chip must be serialized as [[CHIP_0:...]] token before sending to optimizer'
  );

  env.window.__studioOnBridgeReply(
    optCall.reqId,
    JSON.stringify({
      optimized_text: '请按以下要求优化提示词：\n1. 排版清晰合理\n2. 原样保留以下 skill：\n\n[[CHIP_0:humanizer-zh]]',
      model_id: 'gemini-3-flash',
      duration_ms: 150,
    })
  );
  await new Promise((resolve) => setTimeout(resolve, 90));

  assert.equal(p.children.includes(skillChip), true, 'live skill chip node must stay mounted in editor');
  assert.equal(skillChip.textContent, 'humanizer-zh', 'skill chip content must remain unmodified');
  assert.equal(
    textSpan.textContent,
    '请按以下要求优化提示词：\n1. 排版清晰合理\n2. 原样保留以下 skill：\n\n',
    'only surrounding text should be updated with clean multi-line formatting'
  );
  assert.equal(optBtn.classList.contains('is-success'), true);

  env.window.__studioHudUnmount();
});

test('composer_hud preserves mid-sentence Lexical skill nodes atomically via __lexicalEditor state', async () => {
  const env = createFakeDOMSandbox({ cascadeId: '11111111-1111-4111-8111-111111111111' });
  const hud = env.hud();
  const optBtn = hud.querySelector('.agy-studio-hud-btn');
  assert.ok(optBtn);

  const skillNodeJSON = {
    type: 'skill',
    version: 1,
    skillName: 'git-commit-helper',
    metadata: { source: 'global', path: '/skills/git-commit-helper/SKILL.md' },
  };
  let currentLexicalJSON = {
    root: {
      type: 'root',
      version: 1,
      direction: 'ltr',
      format: '',
      indent: 0,
      children: [
        {
          type: 'paragraph',
          version: 1,
          direction: 'ltr',
          format: '',
          indent: 0,
          textFormat: 0,
          children: [
            { type: 'text', version: 1, detail: 0, format: 0, mode: 'normal', style: '', text: '很好,我来测试一下,你使用 ' },
            skillNodeJSON,
            { type: 'text', version: 1, detail: 0, format: 0, mode: 'normal', style: '', text: ' 提交一版代码' },
          ],
        },
      ],
    },
  };
  const syncDomFromLexical = (stateJSON) => {
    env.input.textContent = stateJSON.root.children
      .map((p) => (p.children || []).map((c) => (c.type === 'text' ? c.text : (c.skillName || ''))).join(''))
      .join('\n');
  };
  syncDomFromLexical(currentLexicalJSON);
  let setEditorStateCount = 0;
  env.input.__lexicalEditor = {
    _config: { namespace: 'antigravity-composer' },
    getEditorState() {
      return {
        toJSON() {
          return JSON.parse(JSON.stringify(currentLexicalJSON));
        },
      };
    },
    parseEditorState(json) {
      // 跨 vm 沙箱 realm 传入的 JSON 对象原型与主 realm 不同，归一化回宿主 realm 以避免严格 deepEqual 误报原型不等。
      return { __parsed: JSON.parse(JSON.stringify(json)) };
    },
    setEditorState(parsed) {
      setEditorStateCount += 1;
      currentLexicalJSON = parsed.__parsed;
      syncDomFromLexical(currentLexicalJSON);
    },
    focus() {},
  };

  env.document.dispatchEvent({ type: 'input', target: env.input });
  optBtn.click();
  const optCall = env.bridgeCalls.findLast((c) => c.action === 'optimize_prompt');
  assert.ok(optCall);
  assert.equal(optCall.text, '很好,我来测试一下,你使用 [[CHIP_0:git-commit-helper]] 提交一版代码');

  env.window.__studioOnBridgeReply(
    optCall.reqId,
    JSON.stringify({
      optimized_text: '使用 [[CHIP_0:git-commit-helper]] 检查变更并提交代码：\n1. 拆分独立原子提交\n2. 保持默认不推送',
      model_id: 'gemini-3-flash',
      duration_ms: 140,
    })
  );
  await new Promise((resolve) => setTimeout(resolve, 40));

  assert.equal(setEditorStateCount, 1, 'should apply reconstructed Lexical state atomically in one transaction');
  assert.equal(currentLexicalJSON.root.children.length, 3);
  assert.deepEqual(currentLexicalJSON.root.children[0].children, [
    { type: 'text', version: 1, detail: 0, format: 0, mode: 'normal', style: '', text: '使用 ' },
    skillNodeJSON,
    { type: 'text', version: 1, detail: 0, format: 0, mode: 'normal', style: '', text: ' 检查变更并提交代码：' },
  ]);
  assert.equal(currentLexicalJSON.root.children[1].children[0].text, '1. 拆分独立原子提交');
  assert.equal(currentLexicalJSON.root.children[2].children[0].text, '2. 保持默认不推送');
  assert.equal(optBtn.classList.contains('is-success'), true);

  env.window.__studioHudUnmount();
});

test('composer_hud preserves contextScopeItemMention chip via update() in tree-shaken Lexical bundle without parseEditorState', async () => {
  const env = createFakeDOMSandbox({ cascadeId: '11111111-1111-4111-8111-111111111111' });
  const hud = env.hud();
  const optBtn = hud.querySelector('.agy-studio-hud-btn');
  assert.ok(optBtn);

  // 模拟 Antigravity IDE 真实 Lexical 精简包：无 parseEditorState、无 getChildren，仅提供 _nodes / update / getFirstChild / getNextSibling
  const FakeEl = env.input.constructor;
  const domChip = new FakeEl('span');
  domChip.setAttribute('data-lexical-decorator', 'true');
  domChip.setAttribute('contenteditable', 'false');
  domChip.textContent = 'git-commit-helper';
  env.input.appendChild(domChip);

  let nextKeySeq = 10;
  class MockNode {
    constructor(type, key) {
      this.__type = type;
      this.__key = key || String(++nextKeySeq);
      this.__parent = null;
      this.__children = [];
    }
    getType() { return this.__type; }
    getKey() { return this.__key; }
    getFirstChild() { return this.__children[0] || null; }
    getNextSibling() {
      if (!this.__parent) return null;
      const idx = this.__parent.__children.indexOf(this);
      return idx >= 0 ? (this.__parent.__children[idx + 1] || null) : null;
    }
    remove() {
      if (!this.__parent) return;
      const idx = this.__parent.__children.indexOf(this);
      if (idx >= 0) this.__parent.__children.splice(idx, 1);
      this.__parent = null;
    }
    append(...nodes) {
      for (const n of nodes) {
        n.remove();
        n.__parent = this;
        this.__children.push(n);
      }
    }
    getTextContent() {
      return this.__children.map((c) => c.getTextContent()).join('');
    }
    exportJSON() {
      return { type: this.__type, version: 1, children: this.__children.map((c) => c.exportJSON()) };
    }
  }
  class MockRoot extends MockNode {
    constructor() { super('root', 'root'); }
    selectEnd() { this.selectedEnd = true; }
  }
  class MockParagraph extends MockNode {
    constructor() { super('paragraph'); }
    static importJSON() { return new MockParagraph(); }
    exportJSON() {
      return { type: 'paragraph', version: 1, direction: 'ltr', format: '', indent: 0, textFormat: 0, textStyle: '', children: this.__children.map((c) => c.exportJSON()) };
    }
  }
  class MockText extends MockNode {
    constructor(text) { super('text'); this.__text = String(text || ''); }
    static importJSON(j) { return new MockText(j.text); }
    getTextContent() { return this.__text; }
    exportJSON() { return { type: 'text', version: 1, detail: 0, format: 0, mode: 'normal', style: '', text: this.__text }; }
  }
  class MockContextChip extends MockNode {
    constructor(data) {
      super('contextScopeItemMention', 'chip-live-1');
      this.__trigger = '@';
      this.__value = 'contextScopeItemMention';
      this.__data = data;
      this._component = { name: 'LiveSkillDecoratorComponent' };
    }
    static importJSON(j) { return new MockContextChip(j.data); }
    getTextContent() { return '@contextScopeItemMention'; }
    exportJSON() {
      return { trigger: this.__trigger, value: this.__value, data: this.__data, type: 'contextScopeItemMention', version: 1 };
    }
  }

  const root = new MockRoot();
  const initialPara = new MockParagraph();
  const liveChip = new MockContextChip({ raw: 'opaque-protobuf-skill-payload' });
  initialPara.append(new MockText('很好,我来测试一下,你使用 '), liveChip, new MockText(' 提交一版代码'));
  root.append(initialPara);

  const nodeMap = new Map([['root', root], [liveChip.getKey(), liveChip]]);
  const stateObj = {
    _nodeMap: nodeMap,
    read(fn) { return fn(); },
    toJSON() { return { root: root.exportJSON() }; },
  };
  let discreteUpdates = 0;
  env.input.__lexicalEditor = {
    _config: { namespace: 'Input' },
    _pendingEditorState: stateObj,
    _nodes: new Map([
      ['root', { klass: MockRoot }],
      ['paragraph', { klass: MockParagraph }],
      ['text', { klass: MockText }],
      ['contextScopeItemMention', { klass: MockContextChip }],
    ]),
    getEditorState() { return stateObj; },
    update(fn, opts) {
      if (opts && opts.discrete) discreteUpdates += 1;
      fn();
    },
    focus() {},
  };

  env.document.dispatchEvent({ type: 'input', target: env.input });
  optBtn.click();
  const optCall = env.bridgeCalls.findLast((c) => c.action === 'optimize_prompt');
  assert.ok(optCall);
  assert.equal(optCall.text, '很好,我来测试一下,你使用 [[CHIP_0:git-commit-helper]] 提交一版代码');

  env.window.__studioOnBridgeReply(
    optCall.reqId,
    JSON.stringify({
      optimized_text: '使用 [[CHIP_0:git-commit-helper]] 检查变更并提交一版代码。',
      model_id: 'gemini-3-flash',
      duration_ms: 110,
    })
  );
  await new Promise((resolve) => setTimeout(resolve, 20));

  assert.equal(discreteUpdates, 1, 'must update via discrete lexicalEditor.update()');
  const finalParas = [];
  for (let p = root.getFirstChild(); p; p = p.getNextSibling()) finalParas.push(p);
  assert.equal(finalParas.length, 1);
  const children = [];
  for (let ch = finalParas[0].getFirstChild(); ch; ch = ch.getNextSibling()) children.push(ch);
  assert.equal(children.length, 3);
  assert.equal(children[0].getTextContent(), '使用 ');
  assert.equal(children[1], liveChip, 'must re-parent the exact live skill node instance with _component & schema intact');
  assert.equal(children[2].getTextContent(), ' 检查变更并提交一版代码。');
  assert.equal(root.selectedEnd, true);
  assert.equal(optBtn.classList.contains('is-success'), true);

  env.window.__studioHudUnmount();
});

test('composer_hud ignores images and ghost-text during prompt optimization and only processes user text', async () => {
  const env = createFakeDOMSandbox({ cascadeId: '11111111-1111-4111-8111-111111111111' });
  const hud = env.hud();
  const optBtn = hud.querySelector('.agy-studio-hud-btn');
  assert.ok(optBtn);

  // 场景 A：Lexical 内同时存在文字、Skill 节点、图片附件节点（含 base64）和 ghost-text，且仅处理文字与 Skill
  let nextKeySeq = 20;
  class MockNode {
    constructor(type, key) {
      this.__type = type;
      this.__key = key || String(++nextKeySeq);
      this.__parent = null;
      this.__children = [];
    }
    getType() { return this.__type; }
    getKey() { return this.__key; }
    getFirstChild() { return this.__children[0] || null; }
    getNextSibling() {
      if (!this.__parent) return null;
      const idx = this.__parent.__children.indexOf(this);
      return idx >= 0 ? (this.__parent.__children[idx + 1] || null) : null;
    }
    remove() {
      if (!this.__parent) return;
      const idx = this.__parent.__children.indexOf(this);
      if (idx >= 0) this.__parent.__children.splice(idx, 1);
      this.__parent = null;
    }
    append(...nodes) {
      for (const n of nodes) {
        n.remove();
        n.__parent = this;
        this.__children.push(n);
      }
    }
    getTextContent() {
      return this.__children.map((c) => c.getTextContent()).join('');
    }
    exportJSON() {
      return { type: this.__type, version: 1, children: this.__children.map((c) => c.exportJSON()) };
    }
  }
  class MockRoot extends MockNode {
    constructor() { super('root', 'root'); }
    selectEnd() { this.selectedEnd = true; }
  }
  class MockParagraph extends MockNode {
    constructor() { super('paragraph'); }
    static importJSON() { return new MockParagraph(); }
  }
  class MockText extends MockNode {
    constructor(text) { super('text'); this.__text = text; }
    getTextContent() { return this.__text; }
    exportJSON() { return { type: 'text', version: 1, detail: 0, format: 0, mode: 'normal', style: '', text: this.__text }; }
    static importJSON(j) { return new MockText(j.text || ''); }
  }
  class MockSkillChip extends MockNode {
    constructor(name) { super('contextScopeItemMention'); this.__name = name; }
    getTextContent() { return this.__name; }
    exportJSON() { return { type: 'contextScopeItemMention', version: 1, skillName: this.__name }; }
  }
  class MockImageAttachment extends MockNode {
    constructor() {
      super('image');
      this.__src = 'data:image/png;base64,' + 'A'.repeat(2048);
    }
    getTextContent() { return 'screenshot.png'; }
    exportJSON() {
      throw new Error('must not eagerly exportJSON() on image node when type already identifies media');
    }
  }
  class MockGhostText extends MockNode {
    constructor() { super('ghost-text'); }
    getTextContent() { return ' 自动补全幽灵提示'; }
  }

  const root = new MockRoot();
  const para = new MockParagraph();
  const liveSkill = new MockSkillChip('humanizer-zh');
  const liveImage = new MockImageAttachment();
  const liveGhost = new MockGhostText();
  para.append(new MockText('帮我润色这段描述 '), liveSkill, new MockText(' 再输出'), liveGhost);
  root.append(para, liveImage);

  const nodeMap = new Map();
  const indexTree = (n) => {
    nodeMap.set(n.getKey(), n);
    for (const c of n.__children) indexTree(c);
  };
  indexTree(root);

  let toJsonCallCount = 0;
  const editorState = {
    _nodeMap: nodeMap,
    read(fn) { fn(); },
    toJSON() {
      toJsonCallCount += 1;
      return { root: root.exportJSON() };
    },
  };
  env.input.textContent = '帮我润色这段描述 humanizer-zh 再输出';
  env.input.__lexicalEditor = {
    _nodes: new Map([
      ['paragraph', { klass: MockParagraph }],
      ['text', { klass: MockText }],
    ]),
    getEditorState() { return editorState; },
    update(fn) {
      fn();
      nodeMap.clear();
      indexTree(root);
      env.input.textContent = root.__children
        .map((c) => (c.getType() === 'paragraph' ? c.getTextContent() : ''))
        .filter(Boolean)
        .join('\n');
    },
    focus() {},
  };

  optBtn.click();
  const optCall = env.bridgeCalls.findLast((c) => c.action === 'optimize_prompt');
  assert.ok(optCall);
  assert.equal(toJsonCallCount, 0, 'must not call full editorState.toJSON() when liveRoot path is available');
  assert.equal(
    optCall.text,
    '帮我润色这段描述 [[CHIP_0:humanizer-zh]] 再输出',
    'optimize request must include only user text and skill chip, excluding image/base64 and ghost-text'
  );
  assert.equal(optCall.text.includes('screenshot.png'), false);
  assert.equal(optCall.text.includes('data:image/'), false);

  env.window.__studioOnBridgeReply(
    optCall.reqId,
    JSON.stringify({
      optimized_text: '请结合 [[CHIP_0:humanizer-zh]] 润色上述内容并输出结果。',
      model_id: 'gemini-3-flash',
      duration_ms: 95,
    })
  );
  await new Promise((resolve) => setTimeout(resolve, 30));

  assert.equal(optBtn.classList.contains('is-success'), true);
  assert.equal(root.__children.includes(liveImage), true, 'text rewrite must keep the untouched live image node intact');
  assert.equal(root.__children[0].__children.includes(liveSkill), true, 'skill node must remain intact');

  // 场景 B：无 Lexical 时 DOM fallback 内存在 <img> 预览块，也必须仅抽取用户输入的文字
  const FakeEl = env.input.constructor;
  env.input.__lexicalEditor = null;
  env.input.children = [];
  env.input.textContent = '';

  const imgWrapper = new FakeEl('span');
  imgWrapper.setAttribute('contenteditable', 'false');
  const imgTag = new FakeEl('img');
  imgTag.setAttribute('src', 'data:image/png;base64,BBBB');
  const imgLabel = new FakeEl('span');
  imgLabel.textContent = 'preview-card.png';
  imgWrapper.appendChild(imgTag);
  imgWrapper.appendChild(imgLabel);

  const userPara = new FakeEl('p');
  userPara.textContent = '仅优化这句用户文字';
  env.input.appendChild(imgWrapper);
  env.input.appendChild(userPara);

  optBtn.click();
  const optCallDom = env.bridgeCalls.findLast((c) => c.action === 'optimize_prompt' && c.reqId !== optCall.reqId);
  assert.ok(optCallDom);
  assert.equal(optCallDom.text, '仅优化这句用户文字');

  env.window.__studioHudUnmount();
});
