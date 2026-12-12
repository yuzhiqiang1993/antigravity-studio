import assert from 'node:assert/strict';
import { afterEach, test } from 'bun:test';
import { act } from 'react';
import { createHookRenderer } from './react-hook-harness.mjs';
import { useCopyFeedback } from '../src/hooks/useCopyFeedback';
import { copyTextToClipboard } from '../src/utils/clipboard';
import { useNotificationStore } from '../src/stores/useNotificationStore';

const renderHook = createHookRenderer();
const originalClipboard = Object.getOwnPropertyDescriptor(navigator, 'clipboard');
const originalDocument = globalThis.document;
afterEach(() => {
  if (originalClipboard) Object.defineProperty(navigator, 'clipboard', originalClipboard);
  else delete navigator.clipboard;
  globalThis.document = originalDocument;
  useNotificationStore.getState().reset();
});

test('fallback selects the entire payload and removes the temporary field even when copying throws', async () => {
  Object.defineProperty(navigator, 'clipboard', { configurable: true, value: undefined });
  const text = 'x'.repeat(120000);
  let field, selected;
  globalThis.document = {
    createElement: () => ({
      style: {}, setAttribute() {}, select() {},
      setSelectionRange(start, end) { selected = this.value.slice(start, end); },
      remove() { field = null; },
    }),
    body: { appendChild(el) { field = el; }, removeChild() { field = null; } },
    execCommand: () => true,
  };
  assert.equal(await copyTextToClipboard(text), true);
  assert.equal(selected.length, text.length);
  assert.equal(field, null);
  document.execCommand = () => { throw new Error('denied'); };
  assert.equal(await copyTextToClipboard('fixture', 'copied'), false);
  assert.equal(field, null);
  assert.equal(useNotificationStore.getState().notice.kind, 'ERROR');
});

test('feedback only confirms the latest successful clipboard write', async () => {
  const old = Promise.withResolvers();
  const staleError = Promise.withResolvers();
  Object.defineProperty(navigator, 'clipboard', { configurable: true, value: {
    writeText: async (value) => {
      if (value === 'pending') return old.promise;
      if (value === 'stale') return staleError.promise;
      if (value === 'denied') throw new Error('denied');
    },
  } });
  let ui;
  function Probe() {
    ui = useCopyFeedback();
    return null;
  }
  await renderHook(Probe);
  let pending, rejected;
  await act(() => { rejected = ui.triggerCopy('stale', 'stale'); });
  await act(() => { pending = ui.triggerCopy('old', 'pending', 'old copied'); });
  await act(async () => { await ui.triggerCopy('new', 'ok', 'new copied'); });
  await act(async () => { old.resolve(); await pending; });
  await act(async () => { staleError.reject(new Error('stale')); await rejected; });
  assert.equal(ui.copiedKey, 'new');
  assert.equal(useNotificationStore.getState().notice.message, 'new copied');
  await act(async () => { await ui.triggerCopy('failed', 'denied', 'false success'); });
  assert.equal(ui.copiedKey, null);
  assert.equal(useNotificationStore.getState().notice.kind, 'ERROR');
});
