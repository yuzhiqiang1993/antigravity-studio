import { existsSync, readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { basename, dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import ts from 'typescript';

const dialogs = fileURLToPath(new URL('../src/screens/Accounts/dialogs/', import.meta.url));
const compiled = new Map();

// Run the actual dialog import graph, not a hand-picked set of AST declarations.
// Only React, IPC, stores and UI leaves are supplied by the caller.
export function loadAccountDialog(name, mocks) {
  const modules = new Map();
  function load(file) {
    if (modules.has(file)) return modules.get(file);
    if (!compiled.has(file)) {
      const { outputText } = ts.transpileModule(readFileSync(file, 'utf8'), { fileName: file, compilerOptions: {
        module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, jsx: ts.JsxEmit.React,
        jsxFactory: 'ui.createElement', jsxFragmentFactory: 'ui.Fragment', esModuleInterop: true,
      } });
      compiled.set(file, new Function('exports', 'require', 'ui', outputText));
    }
    const exports = {};
    modules.set(file, exports);
    const require = createRequire(file);
    compiled.get(file)(exports, (specifier) => {
      if (!specifier.startsWith('.')) return mocks[specifier] ?? require(specifier);
      const path = resolve(dirname(file), specifier);
      const stub = mocks[basename(path)];
      if (stub) return stub;
      const resolved = [path + '.ts', path + '.tsx', path].find(existsSync);
      if (!resolved?.startsWith(dialogs) && !resolved?.endsWith('.tsx')) return require(resolved ?? specifier);
      return load(resolved);
    }, mocks.react);
    return exports;
  }
  return load(resolve(dialogs, name + '.tsx'));
}

export function loadRelayDialog(react, useTranslation) {
  const stubs = Object.fromEntries(['StudioDialogScaffold', 'StudioButton', 'StudioSwitch', 'StudioTooltip',
    'ModelDispatchConfigSection'].map((key) => [key, { [key]: key }]));
  return loadAccountDialog('AccountPoolRelayConfigDialog', {
    ...stubs, react, i18n: { useTranslation }, StudioMenu: { StudioSelect: 'StudioSelect' },
    bindings: { StudioApi: { evaluateModelDispatch: async () => ({ series_options: [], availability: {} }) } },
    events: { StudioEvents: {} },
    useModelStore: { useModelStore: Object.assign((select) => select({ officialCatalog: { models: [] } }), {
      getState: () => ({ ensureAvailableOfficialCatalog: async () => {} }),
    }) },
  }).AccountPoolRelayConfigDialog;
}
