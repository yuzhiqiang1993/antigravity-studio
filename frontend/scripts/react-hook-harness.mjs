import { afterEach } from 'bun:test';
import React, { act } from 'react';
import { createRoot } from 'react-dom/client';

// Mount a hook-only component (returns null) and keep its state across renders within one test.
export function createHookRenderer() {
  const originalWindow = globalThis.window;
  const originalAct = globalThis.IS_REACT_ACT_ENVIRONMENT;
  let root;
  afterEach(async () => {
    if (!root) return;
    try {
      await act(() => root.unmount());
    } finally {
      root = null;
      globalThis.window = originalWindow;
      globalThis.IS_REACT_ACT_ENVIRONMENT = originalAct;
    }
  });

  return (Component, props) => {
    if (!root) {
      globalThis.window = { HTMLIFrameElement: class {} };
      globalThis.IS_REACT_ACT_ENVIRONMENT = true;
      root = createRoot({ nodeType: 1, tagName: 'DIV', nodeName: 'DIV', ownerDocument: { addEventListener() {} }, addEventListener() {} });
    }
    return act(async () => { root.render(React.createElement(Component, props)); });
  };
}
