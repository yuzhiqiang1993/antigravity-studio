import vm from 'node:vm';
import { assembleHudSource, assembleHudLocaleBootstrapSource } from './build-hud.mjs';

export const hudCoreSource = assembleHudSource();
export const hudSource = assembleHudSource({ includeAllModules: true });
export const hudLocaleBootstrapSource = assembleHudLocaleBootstrapSource();

// Rich-text writeback waits for selection and editor updates before reporting success.
export async function waitForOptimizeSuccess(button) {
  const deadline = performance.now() + 1500;
  while (!button.classList.contains('is-success')) {
    if (button.classList.contains('is-error')) throw new Error('Prompt optimization failed');
    if (performance.now() >= deadline) throw new Error('Timed out waiting for prompt writeback');
    await new Promise((resolve) => setTimeout(resolve, 5));
  }
}

export function createFakeDOMSandbox(options = {}) {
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
      if (part === '[data-studio-hud-sidebar="1"]') return el.getAttribute('data-studio-hud-sidebar') === '1';
      if (part === '[data-testid="app-sidebar"]') return el.getAttribute('data-testid') === 'app-sidebar';
      if (part === '[data-studio-sidebar-anchor="1"]') return el.getAttribute('data-studio-sidebar-anchor') === '1';
      if (part === '[data-testid="conversation-row-sidebar"]') return el.getAttribute('data-testid') === 'conversation-row-sidebar';
      if (part === '[data-studio-hud-marquee="1"]') return el.getAttribute('data-studio-hud-marquee') === '1';
      if (part === '[data-studio-hud-portal="1"]' || part === '[data-studio-hud-portal]') return el.getAttribute('data-studio-hud-portal') !== null;
      if (part === "a[href^='file://']" || part === 'a[href^="file://"]') {
        return el.tagName === 'A' && /^file:\/\//i.test(el.getAttribute('href') || '');
      }
      if (part === "img[src^='file://']" || part === 'img[src^="file://"]') {
        return el.tagName === 'IMG' && /^file:\/\//i.test(el.getAttribute('src') || '');
      }
      if (part === '[data-file-path]') return Boolean(el.getAttribute('data-file-path'));
      if (part === '[data-filepath]') return Boolean(el.getAttribute('data-filepath'));
      if (part === "[data-uri^='file://']") return /^file:\/\//i.test(el.getAttribute('data-uri') || '');
      if (part === "[role='article']" || part === '[role="article"]') return el.getAttribute('role') === 'article';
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
      if (part === '[data-testid="context-usage-indicator"]') return el.getAttribute('data-testid') === 'context-usage-indicator';
      if (part === '[data-testid="settings-nav-item-Account"]') return el.getAttribute('data-testid') === 'settings-nav-item-Account';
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
  const resizeObservers = [];
  class FakeResizeObserver {
    constructor(cb) {
      this.cb = cb;
      this.targets = new Set();
      resizeObservers.push(this);
      resizeCallbacks.push(cb);
    }
    observe(node) { if (node) this.targets.add(node); }
    unobserve(node) { this.targets.delete(node); }
    disconnect() { this.targets.clear(); }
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
  if (!options.coreLocaleOnly) {
    vm.runInContext(hudLocaleBootstrapSource, sandbox);
  }
  vm.runInContext(options.source || hudSource, sandbox);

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
    resizeObservers,
    triggerResizeFor: (node) => {
      for (const obs of resizeObservers) {
        if (obs.targets.has(node)) obs.cb();
      }
    },
    bridgeCalls,
    storage,
    pendingRAFCount: () => rafQueue.size,
  };
}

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

export function matrixTextMap(hud) {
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

export function statTextMap(hud) {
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

export function kvTextMap(root) {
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
