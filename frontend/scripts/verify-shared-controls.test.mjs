import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import ts from 'typescript';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';

// Execute actual component expressions with layout doubles; no browser layout is simulated.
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

function segmentedHarness(scale) {
  const calls = [];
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
  const sync = compileInitializer('StudioSegmented.tsx', 'syncPill', {
    useCallback: (fn) => fn,
    containerRef: { current: container },
    pillRef: { current: {} },
    buttonsRef: { current: new Map([['selected', target]]) },
    hasEverPositioned: { current: false },
    value: 'selected',
    gsap: {
      getProperty: () => 1,
      set: (_pill, vars) => calls.push(vars),
      to: (_pill, vars) => calls.push(vars),
    },
    prefersReducedMotion: () => true,
  });
  return { sync, calls, target };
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

const ToolButton = compileInitializer('../screens/Models/components/ModernToolButton.tsx', 'ModernToolButton', {
  React, StudioButton: 'button', StudioAnimatedIcon: 'animated-icon',
});

test('animated tool buttons retain the business click callback', () => {
  let refreshed = 0;
  const tree = ToolButton({ icon: null, animation: {}, text: 'Refresh', onClick: () => refreshed++ });
  const button = tree.props.render({ onClick: () => {} }, null);
  button.props.onClick();
  assert.equal(refreshed, 1);
});

test('animation events cannot re-enable a disabled tool button', () => {
  const tree = ToolButton({ icon: null, animation: {}, text: 'Refresh', enabled: false, onClick: () => assert.fail('disabled click') });
  const button = tree.props.render({ onClick: () => assert.fail('animation click') }, null);
  assert.equal(button.props.disabled, true);
  assert.equal(button.props.onClick, undefined);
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

const Slider = compileInitializer('StudioSlider.tsx', 'StudioSlider', { React, clsx, twMerge });

test('slider renders a visible focus-within outline outside the transparent native range', () => {
  const markup = renderToStaticMarkup(React.createElement(Slider, {
    value: 30, min: 7, max: 180, onChange: () => {}, ariaLabel: 'Days',
  }));
  const wrapper = markup.match(/^<div class="([^"]+)"/)[1];
  assert.match(wrapper, /focus-within:outline-2/);
  assert.match(wrapper, /focus-within:outline-offset-4/);
  assert.match(wrapper, /focus-within:outline-\[var\(--md-sys-color-primary,#0284C7\)\]/);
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
