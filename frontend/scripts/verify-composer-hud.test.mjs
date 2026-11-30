import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';
import { test } from 'bun:test';
import { assembleHudSource, HUD_DIR, HUD_PART_FILES } from './build-hud.mjs';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const hudSourcePath = path.resolve(__dirname, '../../pkg/host/composer_hud.js');
const hudSource = fs.readFileSync(hudSourcePath, 'utf8');

test('composer_hud.js stays synchronized with modular pkg/host/hud/* parts', () => {
  const sources = fs.readdirSync(HUD_DIR).filter(name => /\.(?:js|css)$/.test(name));
  assert.deepEqual([...HUD_PART_FILES].sort(), sources.sort(), 'each HUD source must be assembled exactly once');
  assert.equal(hudSource, assembleHudSource(), 'pkg/host/composer_hud.js is out of sync with pkg/host/hud/*; run build:hud');
});

function createFakeDOMSandbox(options = {}) {
  const listeners = new Map();
  let footerWidth = options.footerWidth ?? 720;
  let rafSeq = 0;
  const rafQueue = new Map();
  const resizeCallbacks = [];
  const bridgeCalls = [];
  const storage = new Map(Object.entries(options.storage || {}));
  let nowMs = options.initialNowMs ?? 1700000000000;
  let intervalSeq = 0;
  const intervals = new Map();

  class FakeDate extends Date {
    constructor(...args) {
      super(...(args.length === 0 ? [nowMs] : args));
    }
    static now() {
      return nowMs;
    }
  }
  const fakeSetInterval = (fn, ms) => {
    const id = ++intervalSeq;
    intervals.set(id, { fn, ms: Math.max(1, Number(ms) || 50), acc: 0 });
    return id;
  };
  const fakeClearInterval = (id) => {
    intervals.delete(id);
  };
  const advanceTime = (deltaMs) => {
    const step = 25;
    let rem = Math.max(0, Number(deltaMs) || 0);
    while (rem > 0) {
      const dt = Math.min(step, rem);
      nowMs += dt;
      rem -= dt;
      for (const entry of Array.from(intervals.values())) {
        entry.acc += dt;
        if (entry.acc >= entry.ms) {
          entry.acc %= entry.ms;
          entry.fn();
        }
      }
    }
  };

  class FakeClassList {
    constructor(el) {
      this.el = el;
      this.set = new Set();
    }
    _sync() {
      this.el.className = Array.from(this.set).join(' ');
    }
    add(...tokens) {
      for (const t of tokens) if (t) this.set.add(t);
      this._sync();
    }
    remove(...tokens) {
      for (const t of tokens) this.set.delete(t);
      this._sync();
    }
    contains(token) {
      return this.set.has(token);
    }
  }

  class FakeElement {
    constructor(tagName, namespace = '') {
      this.tagName = String(tagName || 'div').toUpperCase();
      this.namespace = namespace;
      this.attributes = new Map();
      this.style = {
        getPropertyValue(name) { return this[name] || ''; },
        setProperty(name, value) { this[name] = value; },
        removeProperty(name) { delete this[name]; },
      };
      this.children = [];
      this.parentNode = null;
      this.parentElement = null;
      this.className = '';
      this.classList = new FakeClassList(this);
      this._textContent = '';
      this.id = '';
      this.type = '';
      this.title = '';
      this.disabled = false;
      this.isConnected = true;
      this.evListeners = new Map();
    }
    set className(val) {
      this._className = String(val || '');
      if (this.classList) {
        this.classList.set = new Set(this._className.split(/\s+/).filter(Boolean));
      }
    }
    get className() {
      return this._className || '';
    }
    set textContent(val) {
      this._textContent = val === undefined || val === null ? '' : String(val);
    }
    get textContent() {
      if (this._textContent) return this._textContent;
      return this.children.map((c) => c.textContent).join('');
    }
    setAttribute(k, v) {
      this.attributes.set(k, String(v));
      if (k === 'class') this.className = String(v);
      if (k === 'id') this.id = String(v);
    }
    removeAttribute(k) {
      this.attributes.delete(k);
    }
    getAttribute(k) {
      return this.attributes.has(k) ? this.attributes.get(k) : null;
    }
    get firstChild() {
      return this.children[0] || null;
    }
    appendChild(child) {
      if (child.parentNode && child.parentNode !== this) {
        child.parentNode.removeChild(child);
      }
      child.parentNode = this;
      child.parentElement = this;
      this.children.push(child);
      return child;
    }
    insertBefore(newNode, refNode) {
      if (!refNode) return this.appendChild(newNode);
      if (newNode.parentNode && newNode.parentNode !== this) {
        newNode.parentNode.removeChild(newNode);
      }
      const idx = this.children.indexOf(refNode);
      newNode.parentNode = this;
      newNode.parentElement = this;
      if (idx === -1) this.children.push(newNode);
      else this.children.splice(idx, 0, newNode);
      return newNode;
    }
    removeChild(child) {
      const idx = this.children.indexOf(child);
      if (idx >= 0) {
        this.children.splice(idx, 1);
        child.parentNode = null;
        child.parentElement = null;
        const markDisconnected = (node) => {
          node.isConnected = false;
          for (const ch of node.children || []) markDisconnected(ch);
        };
        markDisconnected(child);
      }
      return child;
    }
    addEventListener(type, fn) {
      if (!this.evListeners.has(type)) this.evListeners.set(type, new Set());
      this.evListeners.get(type).add(fn);
    }
    removeEventListener(type, fn) {
      this.evListeners.get(type)?.delete(fn);
    }
    focus() {}
    dispatchEvent(ev) {
      const fns = this.evListeners.get(ev?.type);
      if (fns) {
        for (const fn of fns) fn(ev);
      }
    }
    click() {
      const fns = this.evListeners.get('click');
      if (fns) {
        const ev = { preventDefault() {}, stopPropagation() {} };
        for (const fn of fns) fn(ev);
      }
    }
    contains(other) {
      let cur = other;
      while (cur) {
        if (cur === this) return true;
        cur = cur.parentNode;
      }
      return false;
    }
    getBoundingClientRect() {
      return { left: 120, top: 600, width: footerWidth, height: 32 };
    }
    closest(selector) {
      let cur = this;
      while (cur) {
        if (matchesSimpleSelector(cur, selector)) return cur;
        cur = cur.parentElement;
      }
      return null;
    }
    querySelector(selector) {
      return this.querySelectorAll(selector)[0] || null;
    }
    querySelectorAll(selector) {
      const out = [];
      const walk = (node) => {
        for (const ch of node.children) {
          if (matchesSimpleSelector(ch, selector)) out.push(ch);
          walk(ch);
        }
      };
      walk(this);
      return out;
    }
  }

  function matchesSimpleSelector(el, selectorList) {
    const parts = selectorList.split(',').map((s) => s.trim()).filter(Boolean);
    return parts.some((part) => {
      if (part === '[data-studio-hud="1"]') return el.getAttribute('data-studio-hud') === '1';
      if (part === '[data-studio-hud-top="1"]') return el.getAttribute('data-studio-hud-top') === '1';
      if (part === '[data-studio-hud-marquee="1"]') return el.getAttribute('data-studio-hud-marquee') === '1';
      if (part === '.agy-studio-hud-fold-btn') return el.classList.contains('agy-studio-hud-fold-btn');
      if (part === '.agy-studio-hud-top-fold') return el.classList.contains('agy-studio-hud-top-fold');
      if (part === '.agy-studio-hud-quota-pill') return el.classList.contains('agy-studio-hud-quota-pill');
      if (part === '.agy-studio-hud-seg') return el.classList.contains('agy-studio-hud-seg');
      if (part === '.agy-studio-hud-pct') return el.classList.contains('agy-studio-hud-pct');
      if (part === '.agy-studio-hud-cap') return el.classList.contains('agy-studio-hud-cap');
      if (part === '.surface-composer-card .agy-composer-footer') {
        return el.classList.contains('agy-composer-footer') && Boolean(el.parentElement?.closest('.surface-composer-card'));
      }
      if (part === '.surface-composer-card') return el.classList.contains('surface-composer-card');
      if (part === '.agy-composer-footer') return el.classList.contains('agy-composer-footer');
      if (part === '[data-testid="agent-input-box"]') return el.getAttribute('data-testid') === 'agent-input-box';
      if (part === '[data-testid="conversation-view"]') return el.getAttribute('data-testid') === 'conversation-view';
      if (part === '[data-testid="home-greeting"]') return el.getAttribute('data-testid') === 'home-greeting';
      if (part === '[data-testid="home-view"]') return el.getAttribute('data-testid') === 'home-view';
      if (part === '[data-testid="new-chat-view"]') return el.getAttribute('data-testid') === 'new-chat-view';
      if (part === '[data-media-drop-scope]') return el.getAttribute('data-media-drop-scope') !== null;
      if (part === '[data-testid="conversation-row-sidebar"][data-selected="true"][data-cascade-id]') {
        return el.getAttribute('data-testid') === 'conversation-row-sidebar' &&
          el.getAttribute('data-selected') === 'true' &&
          Boolean(el.getAttribute('data-cascade-id'));
      }
      if (part === 'button[data-testid="model-selector-trigger"]') {
        return el.tagName === 'BUTTON' && el.getAttribute('data-testid') === 'model-selector-trigger';
      }
      if (part === 'button[data-testid="permissions-selector-trigger"]') {
        return el.tagName === 'BUTTON' && el.getAttribute('data-testid') === 'permissions-selector-trigger';
      }
      if (part === 'button') return el.tagName === 'BUTTON';
      if (part === '[role="button"]') return el.getAttribute('role') === 'button';
      if (/^[a-z][a-z0-9-]*$/i.test(part)) return el.tagName === part.toUpperCase();
      if (part.includes('[contenteditable="true"]')) return el.getAttribute('contenteditable') === 'true';
      if (part.includes('data-cascade-id')) return Boolean(el.getAttribute('data-cascade-id'));
      if (part.startsWith('.') && !part.includes(' ')) return el.classList.contains(part.slice(1));
      return false;
    });
  }

  const documentEl = new FakeElement('html');
  const head = new FakeElement('head');
  const body = new FakeElement('body');
  documentEl.appendChild(head);
  documentEl.appendChild(body);

  const convView = new FakeElement('div');
  convView.setAttribute('data-testid', 'conversation-view');
  convView.setAttribute('data-cascade-id', options.cascadeId ?? '');
  const card = new FakeElement('div');
  card.className = 'surface-composer-card';
  const input = new FakeElement('div');
  input.setAttribute('contenteditable', 'true');
  const footer = new FakeElement('div');
  footer.className = 'agy-composer-footer';
  const modelBtn = new FakeElement('button');
  modelBtn.setAttribute('data-testid', 'model-selector-trigger');
  modelBtn.setAttribute('data-context-window', '200K');
  modelBtn.textContent = 'Gemini 4 Hydrogen Extra';
  const permBtn = new FakeElement('button');
  permBtn.setAttribute('data-testid', 'permissions-selector-trigger');
  permBtn.textContent = 'Turbo';

  footer.appendChild(modelBtn);
  footer.appendChild(permBtn);
  card.appendChild(input);
  card.appendChild(footer);
  convView.appendChild(card);
  body.appendChild(convView);

  const documentObj = {
    documentElement: documentEl,
    head,
    body,
    hidden: false,
    createElement: (tag) => new FakeElement(tag),
    createElementNS: (ns, tag) => new FakeElement(tag, ns),
    getElementById: (id) => {
      const stack = [documentEl];
      while (stack.length) {
        const cur = stack.shift();
        if (cur.id === id) return cur;
        stack.push(...cur.children);
      }
      return null;
    },
    querySelector: (sel) => documentEl.querySelector(sel),
    querySelectorAll: (sel) => documentEl.querySelectorAll(sel),
    addEventListener: (t, fn) => {
      if (!listeners.has(t)) listeners.set(t, new Set());
      listeners.get(t).add(fn);
    },
    removeEventListener: (t, fn) => listeners.get(t)?.delete(fn),
    dispatchEvent: (ev) => {
      for (const fn of listeners.get(ev.type) || []) fn(ev);
    },
  };

  const windowObj = {
    innerWidth: 1024,
    __studioHudLang: options.initialLang || '',
    location: { href: 'https://127.0.0.1:9000/', pathname: '/', search: '', hash: '' },
    history: {
      pushState: () => {},
      replaceState: () => {},
    },
    getComputedStyle: options.getComputedStyle || (() => ({ backgroundColor: 'rgb(255, 255, 255)', color: 'rgb(32, 33, 36)' })),
    addEventListener: (t, fn) => {
      if (!listeners.has(`win:${t}`)) listeners.set(`win:${t}`, new Set());
      listeners.get(`win:${t}`).add(fn);
    },
    removeEventListener: (t, fn) => listeners.get(`win:${t}`)?.delete(fn),
    requestAnimationFrame: (cb) => {
      const id = ++rafSeq;
      rafQueue.set(id, cb);
      return id;
    },
    cancelAnimationFrame: (id) => {
      rafQueue.delete(id);
    },
    __studioBridge: (payloadJson) => {
      bridgeCalls.push(JSON.parse(payloadJson));
    },
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
    },
  };

  const mutationObservers = [];
  class FakeMutationObserver {
    constructor(cb) {
      this.cb = cb;
      this.targets = new Map();
      mutationObservers.push(this);
    }
    observe(node, options) { this.targets.set(node, options); }
    disconnect() { this.targets.clear(); }
  }
  class FakeResizeObserver {
    constructor(cb) {
      resizeCallbacks.push(cb);
    }
    observe() {}
    disconnect() {}
  }

  const sandbox = {
    window: windowObj,
    document: documentObj,
    navigator: {},
    URLSearchParams,
    ResizeObserver: FakeResizeObserver,
    MutationObserver: FakeMutationObserver,
    setTimeout,
    clearTimeout,
    setInterval: fakeSetInterval,
    clearInterval: fakeClearInterval,
    Object,
    Array,
    Math,
    Number,
    String,
    Boolean,
    JSON,
    Map,
    Set,
    Error,
    Promise,
    Date: FakeDate,
    RegExp,
  };
  const originalHistory = { ...windowObj.history };
  vm.createContext(sandbox);
  vm.runInContext(hudSource, sandbox);

  const flushRAF = () => {
    const items = Array.from(rafQueue.entries());
    rafQueue.clear();
    for (const [, cb] of items) cb(performance.now());
  };

  const setFooterWidth = (w) => {
    footerWidth = w;
    for (const cb of resizeCallbacks) cb();
  };

  const hud = () => footer.querySelector('[data-studio-hud="1"]');
  const topHud = () => convView.querySelector('[data-studio-hud-top="1"]');
  const marquee = () => documentObj.querySelector('[data-studio-hud-marquee="1"]');

  return {
    window: windowObj,
    document: documentObj,
    convView,
    card,
    input,
    footer,
    hud,
    topHud,
    marquee,
    flushRAF,
    advanceTime,
    activeIntervalCount: () => intervals.size,
    globalListenerCount: () => Array.from(listeners.values()).reduce((n, set) => n + set.size, 0),
    originalHistory,
    mutationObservers,
    triggerMutations: (mutations = [{ target: input, type: 'childList' }]) => {
      for (const obs of mutationObservers) {
        const relevant = mutations.filter((mutation) => [...obs.targets].some(([node, options]) => {
          if (node !== mutation.target && !(options.subtree && node.contains(mutation.target))) return false;
          if (mutation.type === 'attributes') {
            return options.attributes && (!options.attributeFilter || options.attributeFilter.includes(mutation.attributeName));
          }
          return options.childList;
        }));
        if (relevant.length) obs.cb(relevant);
      }
    },
    setFooterWidth,
    bridgeCalls,
    storage,
    pendingRAFCount: () => rafQueue.size,
  };
}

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

function rowTextMap(hud) {
  const map = new Map();
  const walk = (node) => {
    if (node.classList?.contains('agy-studio-hud-row')) {
      const hidden = node.classList.contains('is-hidden');
      const label = node.children[0]?.children?.[1]?.textContent || '';
      const val = node.children[1]?.textContent || '';
      map.set(label, { hidden, val });
    }
    for (const ch of node.children || []) walk(ch);
  };
  walk(hud);
  return map;
}

function matrixTextMap(hud) {
  const map = new Map();
  const walk = (node) => {
    if (node.classList?.contains('agy-studio-hud-tm-row')) {
      const label = node.children[0]?.textContent || '';
      const turnNode = node.children[1];
      const sessNode = node.children[2];
      map.set(label, {
        turnVal: turnNode?.children?.[0]?.textContent || '',
        turnNote: turnNode?.children?.[1]?.classList?.contains('is-hidden') ? '' : (turnNode?.children?.[1]?.textContent || ''),
        sessVal: sessNode?.children?.[0]?.textContent || '',
        sessNote: sessNode?.children?.[1]?.classList?.contains('is-hidden') ? '' : (sessNode?.children?.[1]?.textContent || ''),
      });
    } else if (node.classList?.contains('agy-studio-hud-ps-cell')) {
      const label = node.children[0]?.textContent || '';
      const turnVal = node.children[1]?.textContent || '';
      const avgVal = node.children[2]?.children?.[1]?.textContent || '';
      map.set(label, {
        turnVal,
        turnNote: '',
        sessVal: avgVal,
        sessNote: '',
      });
    }
    for (const ch of node.children || []) walk(ch);
  };
  walk(hud);
  return map;
}

function statTextMap(hud) {
  const map = new Map();
  const walk = (node) => {
    if (node.classList?.contains('agy-studio-hud-stat')) {
      const label = node.children[0]?.textContent || '';
      const val = node.children[1]?.textContent || '';
      map.set(label, val);
    }
    for (const ch of node.children || []) walk(ch);
  };
  walk(hud);
  return map;
}

function kvTextMap(root) {
  const map = new Map();
  const walk = (node) => {
    if (node.classList?.contains('agy-studio-hud-kv')) {
      const k = node.children[0]?.textContent || '';
      const v = node.children[1]?.textContent || '';
      map.set(k, v);
    }
    for (const ch of node.children || []) walk(ch);
  };
  walk(root);
  return map;
}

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
  assert.equal(optBtn.getAttribute('aria-label'), '优化提示词（跟随默认轻量模型）');
  const optTipTitle = optBtn.querySelector('.agy-studio-hud-opt-tip-title');
  const optTipModel = optBtn.querySelector('.agy-studio-hud-opt-tip-model');
  assert.equal(optTipTitle?.textContent, '优化提示词');
  assert.equal(optTipModel?.textContent, '跟随默认轻量模型');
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
  assert.equal(optTipTitle?.textContent, '正在优化 · 点击停止');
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
  assert.equal(doneKV.get('费用'), '$0.082');

  const doneCtxStats = statTextMap(hud);
  assert.equal(doneCtxStats.get('已用上下文'), '136K');
  assert.equal(doneCtxStats.get('窗口上限'), '200K');
  assert.equal(doneCtxStats.get('可用余量'), '64K');

  const doneMx = matrixTextMap(topHud);
  assert.equal(doneMx.get('输入')?.turnVal, '136K');
  assert.equal(doneMx.get('输入')?.turnNote, '未缓存 36K');
  assert.equal(doneMx.get('输出')?.turnVal, '2.5K');
  assert.equal(doneMx.get('输出')?.turnNote, '思考 900');
  assert.equal(doneMx.get('缓存')?.turnVal, '66% · 读 90K');
  assert.equal(doneMx.get('缓存')?.turnNote, '写入 10K');
  assert.equal(doneMx.get('首字')?.turnVal, '13.98 s');
  assert.equal(doneMx.get('耗时')?.turnVal, '21.50 s');
  assert.equal(topHud.querySelector('.agy-studio-hud-hero-v')?.textContent, '328K');

  // Interactive fold via top fold button -> collapsed state + summary popover + persistence
  topFoldBtn.click();
  assert.equal(topHud.classList.contains('is-collapsed'), true);
  assert.equal(hud.classList.contains('is-collapsed'), true);
  assert.equal(foldBtn.classList.contains('is-expanded'), false);
  assert.equal(env.storage.get('agy_studio_hud_top_collapsed'), '1');
  assert.match(foldBtn.textContent, /136K \/ 2\.5K/);
  assert.match(foldBtn.textContent, /66%·90K/);
  assert.match(foldBtn.textContent, /328K · \$0\.082/);

  // Re-expand via bottom fold button
  foldBtn.click();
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
      display_model: 'gemini-3-pro-preview-05',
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
  assert.equal(topHud.querySelector('.agy-studio-hud-quota-pill')?.textContent, '5h 82%');
  assert.equal(topHud.querySelector('.agy-studio-hud-model-chip')?.textContent, 'gemini-3-pro-preview-05');

  // Verify popover hop drawer & model chain
  const hopBox = topHud.querySelector('.agy-studio-hud-hop-box');
  assert.equal(hopBox?.classList.contains('is-hidden'), false);
  assert.match(topHud.querySelector('.agy-studio-hud-hop-reason')?.textContent || '', /主账号暂不可用，切至备用账号/);
  const modelChain = topHud.querySelector('.agy-studio-hud-model-chain');
  assert.equal(modelChain?.classList.contains('is-hidden'), false);
  assert.match(modelChain?.textContent || '', /请求模型.*gemini-3-pro/);
  assert.match(modelChain?.textContent || '', /运行变体.*gemini-3-pro-high/);
  assert.match(modelChain?.textContent || '', /上游实际.*gemini-3-pro-preview-05/);

  // Verify collapsed summary includes 调度路由
  const foldBtn = topHud.querySelector('.agy-studio-hud-fold-btn');
  foldBtn.click();
  assert.match(foldBtn.textContent, /故障转移/);
  assert.match(foldBtn.textContent, /backup@example\.com/);
  assert.match(foldBtn.textContent, /gemini-3-pro-preview-05/);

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
  assert.match(netChip?.title || '', /上下文安全/);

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
  assert.equal(firstCard?.querySelector('.agy-studio-hud-sa-policy')?.title, 'global:official_default');
  assert.equal(firstCard?.querySelector('.agy-studio-hud-sa-target')?.textContent, '↳ config.ts');
  assert.equal(firstCard?.querySelector('.agy-studio-hud-sa-live-stats')?.textContent, '9.3s · 192 t/s');
  assert.equal(firstCard?.querySelector('.agy-studio-hud-sa-stats')?.textContent, '146K · $0.102');

  assert.equal(secondCard?.querySelector('.agy-studio-hud-sa-name')?.textContent, 'frontend-ui');
  assert.equal(secondCard?.querySelector('.agy-studio-hud-sa-kind')?.textContent, 'worker');
  assert.equal(secondCard?.querySelector('.agy-studio-hud-sa-relay-mark'), null);
  assert.equal(secondCard?.querySelector('.agy-studio-hud-sa-acc')?.textContent, 'peeracct@unit.test');
  assert.equal(secondCard?.querySelector('.agy-studio-hud-sa-quota')?.classList.contains('is-warn'), true);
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
  assert.equal(mx.get('缓存')?.sessVal, '43% · 读 200K');
  assert.equal(mx.get('缓存')?.sessNote, '写入 10K');
  assert.equal(mx.get('输出')?.sessVal, '52K');
  assert.equal(mx.get('输出')?.sessNote, '思考 12K');
  assert.equal(mx.get('首字')?.sessVal, '6.82 s');
  assert.equal(mx.get('耗时')?.sessVal, '12.45 s');
  assert.equal(mx.get('速率')?.sessVal, '245.6 t/s');
  const summary = env.hud().querySelector('.agy-studio-hud-session-avg');
  assert.equal(summary.classList.contains('is-hidden'), false);
  assert.doesNotMatch(summary.textContent, /均值/);
  assert.deepEqual([...kvTextMap(summary)], [['首字', '6.82 s'], ['耗时', '12.45 s'], ['速率', '246 t/s']]);
  assert.equal(topHud.querySelector('.agy-studio-hud-metrics-tail')?.textContent, '14 轮对话 · 29 次模型调用');
  const heroText = topHud.querySelector('.agy-studio-hud-hero-grid')?.textContent || '';
  assert.match(heroText, /总用量.*512K/);
  assert.match(heroText, /累计费用.*\$0\.34/);
  assert.match(heroText, /本轮 \$0\.012/);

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
  assert.equal(enHud.querySelector('.agy-studio-hud-opt-tip-model').textContent, 'Use the default lightweight model');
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
  assert.equal(foldBtn.title, 'Collapse top live telemetry bar');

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
