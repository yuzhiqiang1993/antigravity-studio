import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import ts from 'typescript';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';
import * as marqueeGeometry from '../src/components/lib/marqueeGeometry.ts';

// Load the whole component, including its local hooks, with layout doubles instead of a DOM.
function compileComponent(file, name, context) {
  const source = ts.createSourceFile(file, readFileSync(
    new URL(`../src/components/${file}`, import.meta.url), 'utf8',
  ), ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
  const body = source.statements.filter(node => !ts.isImportDeclaration(node))
    .map(node => node.getText(source)).join('\n');
  const { outputText } = ts.transpileModule(body, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, jsx: ts.JsxEmit.React },
  });
  const exports = {};
  new Function('exports', ...Object.keys(context), outputText)(exports, ...Object.values(context));
  return exports[name];
}

// Some tests below exercise a single closure against exact layout measurements.
function compileInitializer(file, name, context) {
  const source = ts.createSourceFile(file, readFileSync(
    new URL(`../src/components/${file}`, import.meta.url), 'utf8',
  ), ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
  let expression;
  function visit(node) {
    if (ts.isVariableDeclaration(node) && node.name.getText(source) === name) {
      expression = node.initializer.getText(source);
    }
    ts.forEachChild(node, visit);
  }
  visit(source);
  assert.ok(expression, `${name} exists`);
  const { outputText } = ts.transpileModule(`const fn = ${expression};`, {
    compilerOptions: { target: ts.ScriptTarget.ES2022, jsx: ts.JsxEmit.React },
  });
  return new Function(...Object.keys(context), `${outputText}\nreturn fn;`)(...Object.values(context));
}

test('display clocks coalesce within a window, pause on hide and dispose on the last unsubscribe', () => {
  const frames = new Map();
  const intervals = new Map();
  const doc = new EventTarget();
  doc.visibilityState = 'visible';
  doc.hidden = false;
  const win = new EventTarget();
  let sequence = 0;
  win.setInterval = (tick) => { intervals.set(++sequence, tick); return sequence; };
  win.clearInterval = (id) => intervals.delete(id);
  const createClocks = compileComponent('../hooks/useDisplayClocks.ts', 'createDisplayClocks', {
    createContext: React.createContext, document: doc, window: win,
    requestAnimationFrame: (paint) => { frames.set(++sequence, paint); return sequence; },
    cancelAnimationFrame: (id) => frames.delete(id),
  });
  const clocks = createClocks();
  const secondWindow = createClocks();
  let count = 0;
  const stopA = clocks.marquee(() => count++);
  const stopB = clocks.marquee(() => count++);
  const stopOther = secondWindow.marquee(() => count++);
  assert.equal(frames.size, 2);
  stopOther();
  assert.equal(frames.size, 1);
  const stopClockA = clocks.second.subscribe(() => {});
  const stopClockB = clocks.second.subscribe(() => {});
  assert.equal(intervals.size, 1);
  const setHidden = (hidden) => {
    doc.hidden = hidden;
    doc.visibilityState = hidden ? 'hidden' : 'visible';
    doc.dispatchEvent(new Event('visibilitychange'));
  };
  setHidden(true);
  assert.equal(frames.size + intervals.size, 0);
  setHidden(false);
  assert.equal(count, 2);
  stopA();
  stopClockB();
  assert.equal(frames.size + intervals.size, 2);
  stopB();
  stopClockA();
  setHidden(false);
  win.dispatchEvent(new Event('focus'));
  assert.equal(count, 2);
  assert.equal(frames.size + intervals.size, 0);
});

test('marquee renders exact rounded-rect canvas orbit with dual-comet geometry and color parsing', () => {
  const Marquee = compileComponent('ui/StudioMarqueeBorder.tsx', 'StudioMarqueeBorder', {
    React, ...marqueeGeometry,
    useReducedMotion: () => false,
    useEffect: () => {},
    useRef: () => ({ current: null }), useLayoutEffect: () => {},
    useState: () => [{ width: 390, height: 450 }, () => {}],
  });
  const tree = Marquee({ dualComet: true, primaryColor: '#0284C7', secondaryColor: '#9333EA', beamRatio: .36 });
  const orbit = tree.props.children[1];
  assert.ok(orbit);
  assert.equal(orbit.props.width, 390);
  assert.equal(orbit.props.height, 450);
  assert.equal(orbit.props.dualComet, true);
  assert.equal(orbit.props.primaryColor, '#0284C7');
  assert.equal(orbit.props.secondaryColor, '#9333EA');
  assert.ok(orbit.props.beamLength > 450, 'account trail extends beyond one long edge');

  const geo = marqueeGeometry.buildMarqueeRectGeometry(380, 94, 12, 1.6, 3);
  // The centerline of the 1.6px stroke is inset by 0.8px on every side.
  const radius = 12 - 0.8;
  const perimeter = 2 * (380 - 1.6 + 94 - 1.6 - 4 * radius) + 2 * Math.PI * radius;
  assert.ok(Math.abs(geo.perimeter - perimeter) < 1e-6, 'canvas geometry matches rounded-rect perimeter');
  const ops = [];
  const recorder = {
    moveTo: (x, y) => ops.push(['M', x, y]),
    lineTo: (x, y) => ops.push(['L', x, y]),
    arc: (x, y, r, a0, a1) => ops.push(['A', x, y, r, a0, a1]),
  };
  // Trace across the top-left seam (wrapping from perimeter - 20 through 0 to +40)
  marqueeGeometry.traceMarqueeArcSegment(recorder, geo, geo.perimeter - 20, 60);
  assert.equal(ops[0][0], 'M');
  assert.ok(ops.some((op) => op[0] === 'A'), 'traces corner arc smoothly');
  assert.ok(ops.some((op) => op[0] === 'L'), 'continues along straight edge after wrap');

  const idle = Marquee({ enabled: false, children: 'preserved content' });
  assert.equal(idle.props.children[0], 'preserved content');
  assert.equal(idle.props.children[1], null);
});

test('marquee reduced motion removes canvas and observers while preserving card content and static status', () => {
  let reduced = false;
  let cursor = 0;
  let observing = false;
  let cleanup;
  const refs = [{ current: { clientWidth: 390, clientHeight: 450 } }];
  const child = React.createElement('button', null, 'Account');
  const Marquee = compileComponent('ui/StudioMarqueeBorder.tsx', 'StudioMarqueeBorder', {
    React, ...marqueeGeometry,
    useReducedMotion: () => reduced,
    useEffect: () => {},
    useRef: () => refs[cursor++],
    useState: () => [{ width: 390, height: 450 }, () => {}],
    useLayoutEffect: (effect) => { cleanup?.(); cleanup = effect(); },
    ResizeObserver: class {
      observe() { observing = true; }
      disconnect() { observing = false; }
    },
  });
  const render = () => {
    cursor = 0;
    return Marquee({ enabled: true, fallbackBorderOnReducedMotion: true, children: child });
  };
  assert.ok(render().props.children[1]);
  assert.equal(observing, true);
  reduced = true;
  const staticTree = render();
  assert.equal(staticTree.props.children[0], child);
  assert.equal(staticTree.props.children[1], null);
  assert.equal(staticTree.props['data-marquee-enabled'], true);
  assert.equal(staticTree.props['data-marquee-reduced'], true);
  assert.equal(staticTree.props['data-marquee-reduced-border'], true);
  assert.equal(observing, false);
  reduced = false;
  assert.ok(render().props.children[1]);
  assert.equal(observing, true);
  cleanup();
  assert.equal(observing, false);
});

function segmentedHarness(scale, value = 'selected') {
  const calls = [];
  let reducedMotion = true;
  let kills = 0;
  const container = {
    clientLeft: 1, clientTop: 1, scrollLeft: 12, scrollTop: 5,
    getBoundingClientRect: () => ({ left: 100, top: 50 }),
  };
  const target = {
    offsetParent: container,
    offsetLeft: 84, offsetTop: 4, offsetWidth: 80, offsetHeight: 28,
    getBoundingClientRect: () => ({
      left: 100 + (1 + 84 - 12) * scale,
      top: 50 + (1 + 4 - 5) * scale,
      width: 80 * scale, height: 28 * scale,
    }),
  };
  const sync = compileInitializer('ui/StudioSegmented.tsx', 'syncPill', {
    useCallback: (fn) => fn,
    containerRef: { current: container },
    pillRef: { current: {} },
    buttonsRef: { current: new Map([['selected', target]]) },
    hasEverPositioned: { current: false },
    value,
    MOTION: { structural: { duration: 0.32, ease: 'power3.out' } },
    webMotion: {
      killTweensOf: () => kills++,
      getProperty: () => 1,
      set: (_pill, vars) => calls.push(vars),
      to: (_pill, vars) => calls.push(vars),
    },
    prefersReducedMotion: () => reducedMotion,
  });
  return { sync, calls, target, setReducedMotion: (value) => { reducedMotion = value; }, getKills: () => kills };
}

for (const scale of [0.96, 0.97, 1]) {
  test(`segmented uses local layout coordinates at ancestor scale ${scale}`, () => {
    const { sync, calls } = segmentedHarness(scale);
    sync(false);
    assert.deepEqual(calls, [{ x: 84, y: 4, width: 80, height: 28, autoAlpha: 1 }]);
  });
}

test('segmented skips hidden geometry and resynchronizes after layout changes', () => {
  const { sync, calls, target } = segmentedHarness(0.96);
  target.offsetWidth = 0;
  sync(false);
  assert.equal(calls.length, 0);
  Object.assign(target, { offsetLeft: 104, offsetWidth: 100 });
  sync(false);
  assert.deepEqual(calls, [{ x: 104, y: 4, width: 100, height: 28, autoAlpha: 1 }]);
});

test('segmented cancels an in-flight slide and settles on the selected geometry', () => {
  const { sync, calls, target, setReducedMotion, getKills } = segmentedHarness(1);
  sync(false);
  setReducedMotion(false);
  target.offsetLeft = 184;
  sync(true);
  assert.equal(calls.at(-1).duration, 0.32);
  setReducedMotion(true);
  sync(true);
  assert.equal(getKills(), 3);
  assert.deepEqual(calls.at(-1), { x: 184, y: 4, width: 80, height: 28, autoAlpha: 1 });
});

for (const value of [null, 'missing']) {
  test(`segmented hides an ${value === null ? 'unselected' : 'unmatched'} indicator without a tween in reduced motion`, () => {
    const { sync, calls, getKills } = segmentedHarness(1, value);
    sync(true);
    assert.equal(getKills(), 1);
    assert.deepEqual(calls, [{ autoAlpha: 0 }]);
  });
}

const ToolButton = compileInitializer('../screens/Models/components/ModernToolButton.tsx', 'ModernToolButton', {
  React, StudioButton: 'button',
});
const IconButton = compileComponent('ui/StudioIconButton.tsx', 'StudioIconButton', {
  React, clsx, twMerge, Loader2: 'loader', StudioTooltip: (props) => props.children,
});
const Button = compileInitializer('ui/StudioButton.tsx', 'StudioButton', {
  React, clsx, twMerge, Loader2: 'loader',
});

test('tool actions are forwarded exactly once and disabled while busy', () => {
  let clicks = 0;
  const props = { icon: 'icon', text: 'Refresh', onClick: () => clicks++ };
  ToolButton(props).props.onClick();
  assert.equal(clicks, 1);
  for (const status of [{ enabled: false }, { isLoading: true }]) {
    const button = ToolButton({ ...props, ...status });
    assert.equal(button.props.disabled, true);
    assert.equal(button.props.onClick, undefined);
  }
});

for (const [name, render] of [['icon', IconButton], ['text', Button]]) {
  test(name + ' button keeps its icon and business events without a player', () => {
    let clicked = 0;
    let hovered = 0;
    const button = render({
      icon: 'fixture-icon', 'aria-pressed': true,
      onClick: () => clicked++, onMouseEnter: () => hovered++,
    });
    assert.equal(button.type, 'button');
    assert.equal(button.props['aria-pressed'], true);
    button.props.onMouseEnter();
    button.props.onClick();
    assert.equal(clicked, 1);
    assert.equal(hovered, 1);
    const html = renderToStaticMarkup(button);
    assert.match(html, /studio-action-icon/);
    assert.match(html, /fixture-icon/);
  });

  test(name + ' button blocks clicks when disabled or loading and keeps an accessible label', () => {
    for (const state of [{ loading: true }, { disabled: true }]) {
      const tree = render({ ...state, icon: 'icon', 'aria-label': 'Refresh', onClick: () => assert.fail('disabled click') });
      assert.equal(tree.props.disabled, true);
      assert.equal(tree.props.onClick, undefined);
      assert.equal(tree.props['aria-label'], 'Refresh');
      assert.equal(renderToStaticMarkup(tree).includes('animate-spin'), !!state.loading);
    }
  });
}

test('native icon motion respects system and app reduced motion and keyboard focus', () => {
  const sheet = readFileSync(new URL('../src/styles/animations.css', import.meta.url), 'utf8');
  const block = sheet.slice(sheet.indexOf('@media (prefers-reduced-motion: no-preference)'));
  const rules = block.split('\n').filter(line => line.includes('.studio-action-icon'));
  assert.ok(rules.length > 0);
  assert.ok(rules.every(rule => rule.includes('html:not([data-reduced-motion="true"]) button:enabled')));
  assert.ok(rules.some(rule => rule.includes(':focus-visible')));
});

test('policy dialog header dismissal is blocked during saving and restored afterwards', () => {
  const source = ts.createSourceFile('PolicyEditorDialog.tsx', readFileSync(new URL(
    '../src/screens/Models/dialogs/PolicyEditorDialog.tsx', import.meta.url), 'utf8'),
  ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
  let expression;
  function visit(node) {
    if (ts.isJsxOpeningElement(node) && node.tagName.getText(source) === 'StudioDialogScaffold') {
      expression = node.attributes.properties.find((attr) => ts.isJsxAttribute(attr) && attr.name.text === 'onDismiss')
        ?.initializer?.expression?.getText(source);
    }
    ts.forEachChild(node, visit);
  }
  visit(source);
  assert.ok(expression, 'scaffold has a dismissal handler');
  let dismissed = 0;
  const makeHandler = new Function('saving', 'onDismiss', `return (${expression});`);
  makeHandler(true, () => dismissed++)();
  assert.equal(dismissed, 0, 'saving must retain the draft');
  makeHandler(false, () => dismissed++)();
  assert.equal(dismissed, 1, 'idle dialog can close');
});

const Slider = compileInitializer('ui/StudioSlider.tsx', 'StudioSlider', { React, clsx, twMerge });

test('slider renders a visible focus-within outline outside the transparent native range', () => {
  const markup = renderToStaticMarkup(React.createElement(Slider, {
    value: 30, min: 7, max: 180, onChange: () => {}, ariaLabel: 'Days',
  }));
  const wrapper = markup.match(/^<div class="([^"]+)"/)[1];
  assert.match(wrapper, /focus-within:outline-2/);
  assert.match(wrapper, /focus-within:outline-offset-4/);
  assert.match(wrapper, /focus-within:outline-\[var\(--md-sys-color-primary\)\]/);
  assert.match(markup, /<input[^>]*type="range"/);
  assert.match(markup, /aria-label="Days"/);
  assert.doesNotMatch(markup, /tabindex="-1"/);
});

test('slider preserves native disabled behavior', () => {
  const markup = renderToStaticMarkup(React.createElement(Slider, {
    value: 30, disabled: true, onChange: () => assert.fail('disabled slider changed'),
  }));
  assert.match(markup, /<input[^>]*disabled=""/);
});

test('useAccountsTransition determines correct slide directions and mode offsets', () => {
  const file = new URL('../src/screens/Accounts/hooks/useAccountsTransition.ts', import.meta.url);
  const source = ts.createSourceFile('useAccountsTransition.ts', readFileSync(file, 'utf8'), ts.ScriptTarget.Latest, true);
  const code = source.text.replace(/import\s+.*?from\s+['"].*?['"];?/g, '');
  const { outputText } = ts.transpileModule(code, {
    compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.CommonJS },
  });

  const calls = [];
  const fakeMotion = {
    fromTo: (el, from, to) => {
      calls.push({ el, from, to });
      return { kill: () => {} };
    },
    set: () => {},
  };

  let reduced = false;
  let layoutEffectFn = null;
  let refCursor = 0;
  const refSlots = [];
  const mockHooks = {
    useReducedMotion: () => reduced,
    useRef: (init) => {
      const idx = refCursor++;
      return (refSlots[idx] ??= { current: init });
    },
    useLayoutEffect: (fn) => { layoutEffectFn = fn; },
  };

  const exports = {};
  const fn = new Function('exports', 'useReducedMotion', 'useRef', 'useLayoutEffect', 'webMotion', 'MOTION',
    'CLEARED_MOTION_PROPS', 'releaseClearedMotion', `${outputText}\nreturn exports;`
  );
  const clearedProps = 'cleared-props';
  const released = [];
  const compiled = fn(exports, mockHooks.useReducedMotion, mockHooks.useRef, mockHooks.useLayoutEffect, fakeMotion, {
    entrance: { duration: 0.26, ease: 'power2.out' },
    structural: { duration: 0.32, ease: 'power3.out' },
  }, clearedProps, (_tween, el) => released.push(el));

  const renderHook = (props) => {
    refCursor = 0;
    return compiled.useAccountsTransition(props);
  };

  const ref = renderHook({
    modelTab: 'GEMINI',
    isCompactMode: false,
    tierFilter: 'ALL',
  });
  const mockEl = { id: 'grid-container' };
  ref.current = mockEl;

  // 1. Initial mount effect runs: no tween recorded
  layoutEffectFn();
  assert.equal(calls.length, 0, 'initial mount does not trigger transition');

  // 2. Gemini -> Claude model tab switch (direction = 1, x: 16 -> 0)
  renderHook({
    modelTab: 'CLAUDE',
    isCompactMode: false,
    tierFilter: 'ALL',
  });
  const cleanup = layoutEffectFn();
  assert.equal(calls.length, 1);
  assert.equal(calls[0].from.x, 16);
  assert.equal(calls[0].to.x, 0);
  assert.equal(calls[0].to.clearProps, clearedProps);
  cleanup();
  assert.deepEqual(released, [mockEl]);

  // 3. Compact mode toggle (standard -> compact: y = -8)
  renderHook({
    modelTab: 'CLAUDE',
    isCompactMode: true,
    tierFilter: 'ALL',
  });
  layoutEffectFn();
  assert.equal(calls.length, 2);
  assert.equal(calls[1].from.y, -8);
  assert.equal(calls[1].from.scale, 0.985);

  // 4. Reduced motion skips GSAP calls
  reduced = true;
  renderHook({
    modelTab: 'GEMINI',
    isCompactMode: false,
    tierFilter: 'ALL',
  });
  layoutEffectFn();
  assert.equal(calls.length, 2, 'reduced motion does not animate');
});

test('StudioTooltip only applies full-width flex wrapper for exact w-full class, not max-w-full', () => {
  const noop = () => {};
  const Tooltip = compileComponent('ui/StudioTooltip.tsx', 'StudioTooltip', {
    React,
    useState: (init) => [init, noop],
    useRef: (init) => ({ current: init }),
    useCallback: (fn) => fn,
    useEffect: noop,
    useLayoutEffect: noop,
    createPortal: () => null,
    webMotion: { set: noop, fromTo: noop, to: noop },
    prefersReducedMotion: () => false,
    useReducedMotion: () => false,
  });

  const maxWTree = Tooltip({ text: 'Neon', className: 'max-w-full', children: React.createElement('span', null, 'Neon') });
  const maxWAnchor = maxWTree.props.children[0];
  assert.equal(maxWAnchor.props.style.display, 'inline-flex');
  assert.equal(maxWAnchor.props.style.width, undefined);

  const fullWTree = Tooltip({ text: 'Full', className: 'foo w-full bar', children: React.createElement('span', null, 'Full') });
  const fullWAnchor = fullWTree.props.children[0];
  assert.equal(fullWAnchor.props.style.display, 'flex');
  assert.equal(fullWAnchor.props.style.width, '100%');
});
