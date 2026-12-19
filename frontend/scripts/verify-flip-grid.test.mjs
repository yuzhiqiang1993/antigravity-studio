import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import ts from 'typescript';
import { quotaResetSeconds } from '../src/domain/quota/quotaBuckets.ts';

// Execute the actual hooks with deterministic hook/DOM/WAAPI doubles. This is
// lifecycle and coordinate regression coverage, not browser or visual validation.
const js = ['useReducedMotion.ts', 'useFlipGridAnimation.ts', 'useQuotaResetClock.ts'].map((name) => {
  const file = new URL(`../src/hooks/${name}`, import.meta.url);
  const source = ts.createSourceFile(file.pathname, readFileSync(file, 'utf8'), ts.ScriptTarget.Latest, true);
  const code = source.statements.filter((node) => !ts.isImportDeclaration(node))
    .map((node) => node.getText(source)).join('\n').replace(/^export /gm, '');
  return ts.transpileModule(code, { compilerOptions: { target: ts.ScriptTarget.ES2022 } }).outputText;
}).join('\n');

function harness(env, component, afterRender = () => {}) {
  const slots = [];
  let cursor = 0;
  let busy = false;
  let dirty = false;
  let mounted = true;
  let props;
  let output;
  const equal = (a, b) => a && b && a.length === b.length && a.every((value, index) => Object.is(value, b[index]));
  const hooks = {
    useRef(initial) {
      const index = cursor++;
      return slots[index] ??= { current: initial };
    },
    useState(initial) {
      const index = cursor++;
      const slot = slots[index] ??= { value: typeof initial === 'function' ? initial() : initial };
      return [slot.value, (update) => {
        assert.ok(mounted, 'no state update after unmount');
        const value = typeof update === 'function' ? update(slot.value) : update;
        if (Object.is(value, slot.value)) return;
        slot.value = value;
        dirty = true;
        if (!busy) render(props);
      }];
    },
    useLayoutEffect(create, deps) {
      const index = cursor++;
      const slot = slots[index] ??= {};
      if (!equal(slot.deps, deps)) Object.assign(slot, { create, deps, pending: true });
    },
  };
  const useSyncExternalStore = (subscribe, getSnapshot) => {
    const [value, setValue] = hooks.useState(getSnapshot);
    hooks.useLayoutEffect(() => {
      const sync = () => setValue(getSnapshot());
      const unsubscribe = subscribe(sync);
      sync();
      return unsubscribe;
    }, [subscribe, getSnapshot]);
    return value;
  };
  const api = new Function(...Object.keys(hooks), 'quotaResetSeconds', 'useSyncExternalStore', 'useThemeStore',
    'window', 'document', 'ResizeObserver', 'setTimeout', 'clearTimeout', 'performance',
    `${js}\nreturn {useReducedMotion, useCoalescedGridOrder, useFlipGridAnimation, useQuotaResetClock};`)(
    ...Object.values(hooks), quotaResetSeconds, useSyncExternalStore, env.themeStore, env.window, env.document, env.ResizeObserver,
    env.setTimeout ?? setTimeout, env.clearTimeout ?? clearTimeout, env.performance,
  );
  function render(next) {
    props = next;
    busy = true;
    do {
      dirty = false;
      cursor = 0;
      output = component(api, props);
      afterRender(output, props);
      for (const slot of slots) {
        if (!slot.pending) continue;
        slot.pending = false;
        slot.cleanup?.();
        slot.cleanup = slot.create();
      }
    } while (dirty);
    busy = false;
    return output;
  }
  return {
    render,
    get output() { return output; },
    strictReplay() {
      busy = true;
      for (const slot of slots) slot.cleanup?.();
      for (const slot of slots) if (slot.create) slot.cleanup = slot.create();
      busy = false;
      if (dirty) render(props);
    },
    unmount() {
      for (const slot of slots) slot.cleanup?.();
      mounted = false;
    },
  };
}

function environment() {
  let monotonicNow = 0;
  let theme = { reduceMotion: false };
  const themeListeners = new Set();
  const mediaListeners = new Set();
  const resizeListeners = new Set();
  const focusListeners = new Set();
  const visibilityListeners = new Set();
  const windowListeners = { resize: resizeListeners, focus: focusListeners };
  const observers = [];
  const media = { matches: false,
    addEventListener: (_type, listener) => mediaListeners.add(listener),
    removeEventListener: (_type, listener) => mediaListeners.delete(listener) };
  const env = {
    // Independent of mocked timers: placement tests explicitly age each binding.
    performance: { now: () => monotonicNow },
    advanceTime(ms) { monotonicNow += ms; },
    themeStore: {
      getState: () => theme,
      subscribe: (listener) => {
        themeListeners.add(listener);
        return () => themeListeners.delete(listener);
      },
    },
    appReduce(reduceMotion) {
      const previous = theme;
      theme = { reduceMotion };
      [...themeListeners].forEach((fn) => fn(theme, previous));
    },
    window: { matchMedia: () => media,
      addEventListener: (type, listener) => windowListeners[type].add(listener),
      removeEventListener: (type, listener) => windowListeners[type].delete(listener) },
    document: { visibilityState: 'visible',
      addEventListener: (type, listener) => { assert.equal(type, 'visibilitychange'); visibilityListeners.add(listener); },
      removeEventListener: (type, listener) => { assert.equal(type, 'visibilitychange'); visibilityListeners.delete(listener); } },
    ResizeObserver: class {
      targets = new Set();
      constructor(callback) { this.callback = callback; observers.push(this); }
      observe(element) { this.targets.add(element); }
      disconnect() { this.targets.clear(); }
    },
    reduce(value) { media.matches = value; [...mediaListeners].forEach((fn) => fn()); },
    resize() { [...resizeListeners].forEach((fn) => fn()); },
    focus() { [...focusListeners].forEach((fn) => fn()); },
    visibility(state) { env.document.visibilityState = state; [...visibilityListeners].forEach((fn) => fn()); },
    assertClockListeners(count) {
      assert.equal(focusListeners.size, count);
      assert.equal(visibilityListeners.size, count);
    },
    observeResize() { observers.filter((o) => o.targets.size).forEach((o) => o.callback()); },
    captureObserverCallbacks() { return observers.map((o) => o.callback); },
    assertBound(container, children = []) {
      const active = observers.filter((o) => o.targets.size);
      assert.equal(resizeListeners.size, container ? 1 : 0, 'one resize listener per attached container');
      assert.equal(active.length, container ? 1 : 0, 'one observer per attached container');
      if (container) {
        assert.equal(active[0].targets.size, children.length + 1);
        for (const target of [container, ...children]) assert.ok(active[0].targets.has(target));
      }
    },
    assertClean() {
      assert.equal(themeListeners.size, 0);
      assert.equal(mediaListeners.size, 0);
      assert.equal(resizeListeners.size, 0);
      assert.equal(focusListeners.size, 0);
      assert.equal(visibilityListeners.size, 0);
      assert.ok(observers.every((o) => o.targets.size === 0));
    },
  };
  return env;
}

const items = (ids, version = 0) => [...ids].map((id) => ({ id, version }));
const idsOf = (values) => values.map(({ id }) => id).join('');
function orderHarness(env = environment()) {
  const hook = harness(env, (api, { items, resetKey = '' }) => api.useCoalescedGridOrder(items, resetKey));
  return { hook, env, render: (ids, version = 0, resetKey = '') => hook.render({ items: items(ids, version), resetKey }) };
}

function clock(t) {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  return (ms) => t.mock.timers.tick(ms);
}

test('A→B→C coalesces before DOM render; latest objects are immediate, same-order data does not postpone', (t) => {
  const tick = clock(t);
  const { hook, render } = orderHarness();
  assert.equal(idsOf(render('abc')), 'abc');
  assert.equal(idsOf(render('bac', 1)), 'abc');
  tick(60);
  const latest = items('cba', 2);
  hook.render({ items: latest });
  assert.equal(idsOf(hook.output), 'abc');
  assert.ok(hook.output.every((item) => latest.includes(item)), 'not stale item objects');
  tick(100);
  render('cba', 3);
  assert.ok(hook.output.every(({ version }) => version === 3));
  tick(19);
  assert.equal(idsOf(hook.output), 'abc');
  tick(1);
  assert.equal(idsOf(hook.output), 'cba');
  assert.ok(hook.output.every(({ version }) => version === 3));
  hook.unmount();
});

test('continuous reorders commit the newest order at the 300ms maximum', (t) => {
  const tick = clock(t);
  const { hook, render } = orderHarness();
  render('abc');
  render('bac');
  tick(100);
  render('bca');
  tick(100);
  render('cab');
  tick(99);
  render('cba');
  assert.equal(idsOf(hook.output), 'abc');
  tick(1);
  assert.equal(idsOf(hook.output), 'cba');
  render('bac');
  tick(120);
  assert.equal(idsOf(hook.output), 'bac', 'a new burst receives a new trailing window');
  hook.unmount();
});

for (const [name, next, resetKey] of [
  ['addition', 'abcd', ''], ['removal', 'ac', ''], ['remove all', '', ''], ['replacement', 'abd', ''],
  ['search', 'cba', 'search=x'], ['tab', 'cba', 'tab=claude'], ['filter', 'cba', 'filter=pro'],
]) {
  test(`${name} bypasses pending order on the first render and discards old timers`, (t) => {
    const tick = clock(t);
    const { hook, render } = orderHarness();
    render('abc');
    render('bac');
    tick(50);
    assert.equal(idsOf(render(next, 2, resetKey)), next);
    tick(500);
    assert.equal(idsOf(hook.output), next);
    hook.unmount();
  });
}

test('returning to committed order cancels a burst; reduced motion flushes pending order immediately', (t) => {
  const tick = clock(t);
  const { hook, env, render } = orderHarness();
  render('abc');
  render('bac');
  tick(50);
  render('abc');
  tick(500);
  assert.equal(idsOf(hook.output), 'abc');
  render('cba');
  env.appReduce(true);
  assert.equal(idsOf(hook.output), 'cba');
  assert.equal(idsOf(render('bac')), 'bac');
  env.appReduce(false);
  render('abc');
  tick(120);
  assert.equal(idsOf(hook.output), 'abc');
  hook.unmount();
  tick(500);
  env.assertClean();
});

test('pending timers survive StrictMode effect replay correctly, but never survive unmount', (t) => {
  const tick = clock(t);
  const { hook, env, render } = orderHarness();
  render('abc');
  hook.strictReplay();
  render('bac');
  hook.strictReplay();
  tick(120);
  assert.equal(idsOf(hook.output), 'bac');
  render('cba');
  hook.unmount();
  tick(500);
  env.assertClean();
});

function gridHarness({ coalesce = false, scale = 1, reduced = false } = {}) {
  const env = environment();
  env.reduce(reduced);
  let order = [];
  let scans = 0;
  let gap = 100;
  let mounted = true;
  const elements = new Map();
  const animations = [];
  const foreignAnimation = { id: 'flip-placement', cancel: () => assert.fail('must not cancel foreign animations, even with the same ID') };
  const outer = { offsetLeft: 400, offsetTop: 100, offsetParent: null, scrollTop: 0 };
  let container = { offsetLeft: 25, offsetTop: 50, offsetParent: outer, scrollTop: 0,
    querySelectorAll() { scans++; return order.map((id) => elements.get(id)); },
    getBoundingClientRect() { assert.fail('viewport/scaled geometry must not enter local placement math'); } };
  function element(id) {
    return {
      offsetParent: outer, offsetWidth: 90, offsetHeight: 80,
      get offsetLeft() { return container.offsetLeft + order.indexOf(id) * gap; },
      get offsetTop() { return container.offsetTop; },
      getBoundingClientRect: () => ({ left: order.indexOf(id) * 100 * scale, width: 90 * scale }),
      getAttribute: () => id,
      getAnimations: () => [foreignAnimation],
      animate(frames, options) {
        const animation = { frames, options, id: '', progress: 0, playState: 'running', cancelled: false,
          effect: { getComputedTiming: () => ({ progress: animation.progress }) },
          cancel() { this.cancelled = true; this.playState = 'idle'; },
          finish() { this.playState = 'finished'; this.progress = null; this.onfinish?.(); },
        };
        animations.push({ id, animation });
        return animation;
      },
    };
  }
  const hook = harness(env, (api, { items, resetKey = '', ...options }) => {
    const displayed = coalesce ? api.useCoalescedGridOrder(items, resetKey) : items;
    const ref = api.useFlipGridAnimation(displayed, { ...options, resetKey });
    return { displayed, ref };
  }, ({ displayed, ref }) => {
    order = displayed.map(({ id }) => id);
    for (const id of order) if (!elements.has(id)) elements.set(id, element(id));
    ref.current = mounted && order.length > 0 ? container : null;
  });
  return { hook, env, elements, animations, outer,
    get container() { return container; },
    setMounted(value) { mounted = value; },
    replaceContainer() { container = { ...container }; elements.clear(); },
    setGap(value) { gap = value; },
    get scans() { return scans; },
    render: (ids, options = {}, version = 0) => hook.render({ items: items(ids, version), ...options }),
  };
}

function firstTranslate(grid, id) {
  return grid.animations.filter((entry) => entry.id === id).at(-1).animation.frames[0].transform;
}

test('FLIP skips placements through 500ms, animates after 500ms, and resets the grace period on rebinding', () => {
  const grid = gridHarness();
  grid.render('abc');
  grid.render('bac');
  assert.equal(grid.animations.length, 0, 'immediate reorder stays static');
  grid.env.advanceTime(499);
  grid.render('cba');
  assert.equal(grid.animations.length, 0, 'reorder before 500ms stays static');
  grid.env.advanceTime(1);
  grid.render('abc');
  assert.equal(grid.animations.length, 0, 'reorder at exactly 500ms stays static');
  grid.env.advanceTime(1);
  grid.render('bac');
  assert.equal(grid.animations.length, 2, 'reorder at 501ms animates');
  assert.equal(firstTranslate(grid, 'a'), 'translate(-100px, 0px)');

  const count = grid.animations.length;
  grid.replaceContainer();
  grid.render('bac');
  assert.equal(grid.animations.length, count, 'replacement establishes a new baseline');
  assert.ok(grid.animations.every(({ animation }) => animation.cancelled));
  grid.env.advanceTime(500);
  grid.render('bca');
  assert.equal(grid.animations.length, count, 'new binding gets its own full 500ms grace period');
  grid.env.advanceTime(1);
  grid.render('bac');
  assert.equal(grid.animations.length, count + 2, 'new binding animates at 501ms');
  assert.equal(firstTranslate(grid, 'a'), 'translate(100px, 0px)');
  grid.hook.unmount();
  grid.env.assertClean();
});

test('integrated order and FLIP commit exactly one final move; no layout scans on same-order data', (t) => {
  const tick = clock(t);
  const grid = gridHarness({ coalesce: true });
  grid.render('abc');
  grid.env.advanceTime(501);
  const baselineScans = grid.scans;
  grid.render('bac');
  tick(60);
  grid.render('cba');
  for (let version = 1; version < 10; version++) grid.render('cba', {}, version);
  assert.equal(grid.scans, baselineScans);
  assert.equal(grid.animations.length, 0);
  assert.equal(idsOf(grid.hook.output.displayed), 'abc');
  tick(120);
  assert.equal(idsOf(grid.hook.output.displayed), 'cba');
  assert.equal(grid.animations.length, 2, 'only a and c moved');
  assert.equal(firstTranslate(grid, 'a'), 'translate(-200px, 0px)');
  const scans = grid.scans;
  grid.render('cba', {}, 20);
  assert.equal(grid.scans, scans);
  grid.hook.unmount();
  tick(500);
  grid.env.assertClean();
});

for (const scale of [0.96, 1, 1.25]) {
  test(`FLIP interruption starts at visible local coordinates under ancestor scale ${scale}`, () => {
    const grid = gridHarness({ scale });
    grid.render('abc');
    grid.env.advanceTime(501);
    grid.render('bac');
    assert.equal(firstTranslate(grid, 'a'), 'translate(-100px, 0px)');
    const first = grid.animations.map(({ animation }) => animation);
    first.forEach((animation) => { animation.progress = 0.4; });
    grid.render('bca');
    assert.equal(firstTranslate(grid, 'a'), 'translate(-160px, 0px)', 'old slot 100 minus new slot 200 minus remaining translate 60');
    assert.equal(firstTranslate(grid, 'b'), 'translate(60px, 0px)', 'still-moving card retains its current visible offset');
    assert.ok(first.every((animation) => animation.cancelled));
    assert.ok(grid.animations.slice(first.length).every(({ animation }) =>
      animation.id === 'flip-placement' && animation.options.fill === 'none'));
    grid.hook.unmount();
    assert.ok(grid.animations.every(({ animation }) => animation.cancelled));
    grid.env.assertClean();
  });
}

test('a reorder before the first animation frame preserves its full pending translate', () => {
  const grid = gridHarness();
  grid.render('abc');
  grid.env.advanceTime(501);
  grid.render('bac');
  grid.animations.forEach(({ animation }) => { animation.progress = null; });
  grid.render('bca');
  assert.equal(firstTranslate(grid, 'a'), 'translate(-200px, 0px)');
  grid.hook.unmount();
});

test('scroll and movement of the grid origin cannot introduce placement deltas', () => {
  const grid = gridHarness();
  grid.render('abc');
  grid.env.advanceTime(501);
  grid.container.scrollTop = 50;
  grid.outer.scrollTop = 100;
  grid.container.offsetTop += 80;
  grid.container.offsetLeft += 30;
  grid.render('bac');
  assert.equal(firstTranslate(grid, 'a'), 'translate(-100px, 0px)');
  assert.equal(firstTranslate(grid, 'b'), 'translate(100px, 0px)');
  grid.hook.unmount();
});

test('height changes synchronously with reorder never animate stale dimensions', () => {
  const grid = gridHarness();
  grid.render('abc');
  grid.env.advanceTime(501);
  grid.elements.get('b').offsetHeight = 120;
  grid.render('bac');
  assert.equal(grid.animations.length, 0);
  grid.render('bca');
  assert.equal(firstTranslate(grid, 'a'), 'translate(-100px, 0px)', 'the new valid baseline is usable');
  grid.hook.unmount();
});

test('synchronous layout slot changes are not mistaken for order deltas even with unchanged card sizes', () => {
  const grid = gridHarness();
  grid.render('abc');
  grid.env.advanceTime(501);
  grid.setGap(120);
  grid.render('bac');
  assert.equal(grid.animations.length, 0);
  grid.render('bca');
  assert.equal(firstTranslate(grid, 'a'), 'translate(-120px, 0px)');
  grid.hook.unmount();
});

test('membership changes discard active placements and do not move newly inserted cards from stale slots', () => {
  const grid = gridHarness();
  grid.render('abc');
  grid.env.advanceTime(501);
  grid.render('bac');
  const count = grid.animations.length;
  assert.ok(count > 0);
  grid.render('bcad');
  assert.equal(grid.animations.length, count);
  assert.ok(grid.animations.every(({ animation }) => animation.cancelled));
  grid.render('bca');
  assert.equal(grid.animations.length, count);
  grid.hook.unmount();
});

test('ResizeObserver rebases data-driven reflow without scanning unchanged data commits', () => {
  const grid = gridHarness();
  grid.render('abc');
  grid.env.advanceTime(501);
  grid.render('bac');
  grid.elements.get('b').offsetHeight = 100;
  const scans = grid.scans;
  grid.render('bac', {}, 2);
  assert.equal(grid.scans, scans);
  grid.env.observeResize();
  assert.ok(grid.animations.every(({ animation }) => animation.cancelled));
  grid.render('bca');
  assert.equal(firstTranslate(grid, 'a'), 'translate(-100px, 0px)');
  grid.env.resize();
  assert.ok(grid.animations.every(({ animation }) => animation.cancelled));
  grid.hook.unmount();
  grid.env.assertClean();
});

for (const options of [{ animate: false }, { skipPlacement: true }, { durationMs: 0 }, { resetKey: 'tab=claude' }]) {
  test(`placement bypass cancels only owned animations: ${JSON.stringify(options)}`, () => {
    const grid = gridHarness();
    grid.render('abc');
    grid.env.advanceTime(501);
    grid.render('bac');
    const count = grid.animations.length;
    assert.ok(count > 0);
    grid.render('bca', options);
    assert.equal(grid.animations.length, count);
    assert.ok(grid.animations.every(({ animation }) => animation.cancelled));
    grid.hook.unmount();
    grid.env.assertClean();
  });
}

test('FLIP honors reduced motion on mount/change and clears animations/listeners on StrictMode unmount', () => {
  const grid = gridHarness({ reduced: true });
  grid.render('abc');
  grid.hook.strictReplay();
  grid.env.advanceTime(501);
  grid.render('bac');
  assert.equal(grid.animations.length, 0);
  grid.env.reduce(false);
  grid.render('bca');
  assert.ok(grid.animations.length > 0);
  grid.env.reduce(true);
  assert.ok(grid.animations.every(({ animation }) => animation.cancelled));
  grid.env.reduce(false);
  grid.render('abc');
  grid.hook.strictReplay();
  const count = grid.animations.length;
  grid.render('abc', {}, 2);
  assert.equal(grid.animations.length, count);
  grid.hook.unmount();
  assert.ok(grid.animations.every(({ animation }) => animation.cancelled));
  grid.env.assertClean();
});

test('app preference cancels running FLIP; either preference keeps it static until both are disabled', () => {
  const grid = gridHarness();
  grid.render('abc');
  grid.env.advanceTime(501);
  grid.render('bac');
  assert.ok(grid.animations.length > 0);
  grid.env.appReduce(true);
  assert.ok(grid.animations.every(({ animation }) => animation.cancelled));
  const count = grid.animations.length;
  grid.render('cba');
  grid.env.reduce(true);
  grid.env.appReduce(false);
  grid.render('abc');
  assert.equal(grid.animations.length, count, 'system preference still prevents motion');
  grid.env.reduce(false);
  assert.equal(grid.animations.length, count, 'restoring motion does not replay placement');
  grid.render('bac');
  assert.ok(grid.animations.length > count);
  grid.hook.unmount();
  grid.env.assertClean();
});

test('initial loading null ref attaches observers later and always cleans up after StrictMode replay', () => {
  const grid = gridHarness();
  grid.render('');
  grid.hook.strictReplay();
  grid.env.assertBound(null);
  grid.render('abc');
  grid.env.assertBound(grid.container, [...grid.elements.values()]);
  assert.equal(grid.animations.length, 0, 'late attachment establishes a baseline without animation');
  const scans = grid.scans;
  grid.elements.get('c').offsetHeight = 100;
  grid.env.observeResize();
  assert.equal(grid.scans, scans + 1, 'late-attached observer handles card reflow');
  grid.env.advanceTime(501);
  grid.render('bac');
  assert.ok(grid.animations.length > 0);
  grid.hook.output.ref.current = null;
  grid.hook.unmount();
  assert.ok(grid.animations.every(({ animation }) => animation.cancelled));
  grid.env.assertClean();
});

test('null→attach and detach→reattach are detected even with identical order and options', () => {
  const grid = gridHarness();
  grid.setMounted(false);
  grid.render('abc');
  grid.env.assertBound(null);
  assert.equal(grid.scans, 0);
  grid.setMounted(true);
  grid.render('abc');
  grid.env.assertBound(grid.container, [...grid.elements.values()]);
  grid.env.advanceTime(501);
  grid.render('bac');
  const count = grid.animations.length;
  assert.ok(count > 0);
  const scans = grid.scans;
  grid.setMounted(false);
  grid.render('bac');
  grid.env.assertBound(null);
  assert.equal(grid.scans, scans, 'detaching must not scan disconnected layout');
  assert.ok(grid.animations.every(({ animation }) => animation.cancelled));
  grid.setMounted(true);
  grid.render('bac');
  grid.env.assertBound(grid.container, [...grid.elements.values()]);
  assert.equal(grid.animations.length, count, 'reattachment must not replay a stale placement');
  grid.env.advanceTime(501);
  grid.render('bca');
  assert.ok(grid.animations.length > count);
  grid.hook.unmount();
  assert.ok(grid.animations.every(({ animation }) => animation.cancelled));
  grid.env.assertClean();
});

test('empty→reappear drops old placement state and establishes a new observed baseline', () => {
  const grid = gridHarness();
  grid.render('abc');
  grid.env.advanceTime(501);
  grid.render('bac');
  grid.render('');
  grid.env.assertBound(null);
  assert.ok(grid.animations.every(({ animation }) => animation.cancelled));
  const count = grid.animations.length;
  grid.render('bac');
  grid.env.assertBound(grid.container, [...grid.elements.values()]);
  assert.equal(grid.animations.length, count);
  grid.env.advanceTime(501);
  grid.render('bca');
  assert.ok(grid.animations.length > count);
  grid.hook.unmount();
  grid.env.assertClean();
});

test('same-order replacement container releases old resources and ignores queued old observer callbacks', () => {
  const grid = gridHarness();
  grid.render('abc');
  grid.env.advanceTime(501);
  grid.render('bac');
  const oldCallbacks = grid.env.captureObserverCallbacks();
  const count = grid.animations.length;
  grid.replaceContainer();
  grid.render('bac');
  grid.env.assertBound(grid.container, [...grid.elements.values()]);
  assert.ok(grid.animations.every(({ animation }) => animation.cancelled));
  assert.equal(grid.animations.length, count);
  const scans = grid.scans;
  oldCallbacks.forEach((callback) => callback());
  assert.equal(grid.scans, scans, 'disconnected observer callbacks cannot touch the replacement baseline');
  grid.env.observeResize();
  assert.equal(grid.scans, scans + 1);
  grid.env.advanceTime(501);
  grid.render('bca');
  assert.ok(grid.animations.length > count);
  const beforeReplay = grid.env.captureObserverCallbacks();
  grid.hook.strictReplay();
  grid.env.assertBound(grid.container, [...grid.elements.values()]);
  const afterReplayScans = grid.scans;
  beforeReplay.forEach((callback) => callback());
  assert.equal(grid.scans, afterReplayScans, 'replayed binding rejects callbacks from its previous lifetime');
  grid.env.advanceTime(501);
  grid.render('abc');
  grid.hook.unmount();
  assert.ok(grid.animations.every(({ animation }) => animation.cancelled));
  grid.env.assertClean();
});

test('finished placements are released and never supply a stale continuation offset', () => {
  const grid = gridHarness();
  grid.render('abc');
  grid.env.advanceTime(501);
  grid.render('bac');
  grid.animations.forEach(({ animation }) => animation.finish());
  grid.render('bca');
  assert.equal(firstTranslate(grid, 'a'), 'translate(-100px, 0px)');
  grid.hook.unmount();
});

const QUOTA_NOW_MS = 2_000_000_000_000;
function quotaClockHarness(t) {
  t.mock.timers.enable({ apis: ['setTimeout', 'Date'], now: QUOTA_NOW_MS });
  const env = environment();
  const pending = new Map();
  const delays = [];
  let renders = 0;
  env.setTimeout = (callback, delay) => {
    delays.push(delay);
    const timer = setTimeout(() => { pending.delete(timer); callback(); }, delay);
    pending.set(timer, delay);
    assert.equal(pending.size, 1, 'one page-level local timeout at most');
    return timer;
  };
  env.clearTimeout = (timer) => { pending.delete(timer); clearTimeout(timer); };
  const hook = harness(env, (api, quotas) => { renders++; return api.useQuotaResetClock(quotas); });
  return { hook, env, pending, delays, now: QUOTA_NOW_MS / 1000,
    tick: (ms) => t.mock.timers.tick(ms),
    get renders() { return renders; },
  };
}

test('quota reset clock wakes only at successive raw group/model boundaries, with ISO fallback and no polling', (t) => {
  const clock = quotaClockHarness(t);
  const { hook, now, pending, env } = clock;
  const iso = new Date(QUOTA_NOW_MS + 5000).toISOString();
  hook.render({
    a: { groups: [{ buckets: [{ resetTimeEpochSeconds: now + 2 }, { resetTimeEpochSeconds: now - 1 },
      { resetTimeIso: 'invalid' }] }], models: [] },
    b: { groups: [], models: [{ resetTimeEpochSeconds: now + 3 }, { resetTimeIso: iso },
      { resetTimeEpochSeconds: NaN, resetTimeIso: iso }] },
    empty: {},
  });
  assert.equal(hook.output, now);
  assert.equal(pending.size, 1);
  const initialRenders = clock.renders;
  clock.tick(1999);
  assert.equal(clock.renders, initialRenders);
  clock.tick(1);
  assert.equal(hook.output, now + 2);
  assert.equal(clock.renders, initialRenders + 1);
  clock.tick(1000);
  assert.equal(hook.output, now + 3);
  clock.tick(2000);
  assert.equal(hook.output, now + 5);
  assert.equal(pending.size, 0, 'no timer remains once every snapshot boundary is stale');
  const doneRenders = clock.renders;
  clock.tick(10_000);
  assert.equal(clock.renders, doneRenders);
  hook.unmount();
  env.assertClean();
});

test('quota snapshot changes cancel and reschedule; expired/malformed/removed snapshots leave no timer', (t) => {
  const clock = quotaClockHarness(t);
  const { hook, now, pending, env } = clock;
  hook.render({ a: { models: [{ resetTimeEpochSeconds: now + 2 }] } });
  clock.tick(500);
  hook.render({ a: { groups: [{ buckets: [{ resetTimeEpochSeconds: now + 6 }] }] } });
  assert.equal(hook.output, now + 0.5, 'new snapshots resynchronize local time');
  assert.equal(pending.size, 1);
  const renders = clock.renders;
  clock.tick(1500);
  assert.equal(clock.renders, renders, 'cancelled old boundary must not render');
  clock.tick(4000);
  assert.equal(hook.output, now + 6);
  assert.equal(pending.size, 0);
  hook.render({ a: { models: [{ resetTimeEpochSeconds: now - 1 }, { resetTimeIso: 'bad' },
    { resetTimeEpochSeconds: Infinity }] } });
  assert.equal(pending.size, 0);
  hook.render({ a: { models: [{ resetTimeEpochSeconds: now + 20 }] } });
  assert.equal(pending.size, 1);
  hook.render({});
  assert.equal(pending.size, 0);
  hook.unmount();
  clock.tick(30_000);
  env.assertClean();
});

test('quota reset clock caps long timeouts without rendering before the actual boundary', (t) => {
  const clock = quotaClockHarness(t);
  const { hook, now, pending, delays, env } = clock;
  const maxTimeout = 2_147_483_647;
  const waitSeconds = 2_147_485;
  hook.render({ a: { models: [{ resetTimeEpochSeconds: now + waitSeconds }] } });
  assert.equal(delays.at(-1), maxTimeout);
  const renders = clock.renders;
  clock.tick(maxTimeout);
  assert.equal(clock.renders, renders, 'the cap checkpoint only re-arms');
  const remaining = waitSeconds * 1000 - maxTimeout;
  assert.equal(delays.at(-1), remaining);
  clock.tick(remaining - 1);
  assert.equal(clock.renders, renders);
  clock.tick(1);
  assert.equal(hook.output, now + waitSeconds);
  assert.equal(pending.size, 0);
  assert.ok(delays.every((delay) => delay > 0 && delay <= maxTimeout));
  hook.unmount();
  env.assertClean();
});

test('quota reset clock catches up on focus/visibility and cleans its single timer/listeners in StrictMode', (t) => {
  const clock = quotaClockHarness(t);
  const { hook, now, pending, env } = clock;
  hook.render({ a: { models: [2, 5, 8].map((seconds) => ({ resetTimeEpochSeconds: now + seconds })) } });
  hook.strictReplay();
  assert.equal(pending.size, 1);
  env.assertClockListeners(1);
  t.mock.timers.setTime(QUOTA_NOW_MS + 3000); // Suspended timers have not run.
  env.focus();
  assert.equal(hook.output, now + 3);
  assert.equal(clock.delays.at(-1), 2000, 'skip missed reset and arm the next future one');
  env.visibility('hidden');
  t.mock.timers.setTime(QUOTA_NOW_MS + 6000);
  assert.equal(hook.output, now + 3);
  env.visibility('visible');
  assert.equal(hook.output, now + 6);
  assert.equal(clock.delays.at(-1), 2000);
  assert.equal(pending.size, 1);
  hook.unmount();
  assert.equal(pending.size, 0);
  env.assertClean();
  clock.tick(10_000);
  env.focus();
  env.visibility('visible');
});

test('coalesced grid order freezes automatic reorders while hovered, updates live item data, and flushes on leave', (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const env = environment();
  const hook = harness(env, (api, props) => api.useCoalescedGridOrder(props.items, props.resetKey, props.frozen));

  const base = [{ id: 'a', pct: 80 }, { id: 'b', pct: 70 }, { id: 'c', pct: 60 }];
  hook.render({ items: base, resetKey: 'default', frozen: false });
  assert.deepEqual(hook.output.map((item) => item.id), ['a', 'b', 'c']);

  // 鼠标悬停冻结：顺序变更为 [c, a, b]，且数据已更新，但输出仍保持原顺序且携带最新数据
  const reordered = [{ id: 'c', pct: 55 }, { id: 'a', pct: 80 }, { id: 'b', pct: 70 }];
  hook.render({ items: reordered, resetKey: 'default', frozen: true });
  t.mock.timers.tick(500);
  assert.deepEqual(hook.output.map((item) => item.id), ['a', 'b', 'c']);
  assert.equal(hook.output.find((item) => item.id === 'c')?.pct, 55);

  // 悬停期间用户主动切换排序/筛选（resetKey 改变）仍立即生效
  hook.render({ items: reordered, resetKey: 'manual-sort', frozen: true });
  assert.deepEqual(hook.output.map((item) => item.id), ['c', 'a', 'b']);

  // 再次悬停冻结并发生自动重排 -> 移出网格后在合并延迟后平滑提交新顺序
  const nextAuto = [{ id: 'b', pct: 68 }, { id: 'c', pct: 55 }, { id: 'a', pct: 80 }];
  hook.render({ items: nextAuto, resetKey: 'manual-sort', frozen: true });
  t.mock.timers.tick(500);
  assert.deepEqual(hook.output.map((item) => item.id), ['c', 'a', 'b']);

  hook.render({ items: nextAuto, resetKey: 'manual-sort', frozen: false });
  t.mock.timers.tick(120);
  assert.deepEqual(hook.output.map((item) => item.id), ['b', 'c', 'a']);

  hook.unmount();
  env.assertClean();
});
