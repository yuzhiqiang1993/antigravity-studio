import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { test } from 'node:test';
import ts from 'typescript';
import { isSuspensionMessage } from '../src/domain/quota/accountAnomaly.ts';
import { translateMessage } from '../src/i18n/lookup.ts';

// Execute the actual TSX handlers with controlled IPC promises, without a browser or live credentials.
const source = ts.createSourceFile('AccountAPIDebugDialog.tsx', readFileSync(
  new URL('../src/screens/Accounts/dialogs/AccountAPIDebugDialog.tsx', import.meta.url), 'utf8',
), ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
function initializer(name) {
  let expression;
  function visit(node) {
    if (ts.isVariableDeclaration(node) && node.name.getText(source) === name) expression = node.initializer.getText(source);
    ts.forEachChild(node, visit);
  }
  visit(source);
  assert.ok(expression, `${name} exists`);
  return expression;
}
function compile(expression, context) {
  const code = ts.transpileModule(`const fn = ${expression};`, {
    compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext },
  }).outputText;
  return new Function(...Object.keys(context), `${code}\nreturn fn;`)(...Object.values(context));
}
function deferred() {
  let resolve;
  let reject;
  const promise = new Promise((yes, no) => { resolve = yes; reject = no; });
  return { promise, resolve, reject };
}
function harness(accountId = 'target-id', endpoint = 'loadCodeAssist', selectedModel = '') {
  const pending = deferred();
  const calls = [];
  const state = { loading: false, failure: '', result: null, attemptIndex: 0, copied: null };
  const context = {
    accountId, endpoint, busy: { current: false }, requestSequence: { current: 0 },
    selectedModel,
    t: (key) => key,
    StudioApi: { debugAccountAPI: (...args) => { calls.push(args); return pending.promise; } },
    clearCopied: () => { state.copied = null; },
    ...Object.fromEntries(Object.keys(state).filter((key) => key !== 'copied').map((key) => [
      `set${key[0].toUpperCase()}${key.slice(1)}`, (value) => { state[key] = value; },
    ])),
  };
  return { pending, calls, state, context, send: compile(initializer('sendRequest'), context) };
}
const response = (accountId = 'target-id', endpoint = 'loadCodeAssist', attempts = []) => ({ accountId, endpoint, attempts, error: '' });

test('debug is manual, targets the selected account, and deduplicates in-flight sends', async () => {
  const h = harness();
  assert.deepEqual(h.calls, []);
  const first = h.send();
  const second = h.send();
  assert.deepEqual(h.calls, [['target-id', 'loadCodeAssist']]);
  assert.equal(h.state.loading, true);
  h.pending.resolve(response());
  await Promise.all([first, second]);
  assert.equal(h.context.busy.current, false);
  assert.equal(h.state.loading, false);
  assert.deepEqual(h.state.result, response());
});

test('preserves prerequisite, 401 and non-JSON 403 bodies; selects the last attempt', async () => {
  const h = harness('account-b', 'retrieveUserQuotaSummary');
  const attempts = [
    { endpoint: 'loadCodeAssist', statusCode: 200, body: '{"cloudaicompanionProject":"b"}' },
    { endpoint: 'retrieveUserQuotaSummary', statusCode: 401, body: 'first unauthorized response' },
    { endpoint: 'retrieveUserQuotaSummary', statusCode: 403, body: '<html>Permission denied</html>' },
  ];
  const run = h.send();
  const result = { ...response('account-b', 'retrieveUserQuotaSummary', attempts), error: 'HTTP 403' };
  h.pending.resolve(result);
  await run;
  assert.deepEqual(h.calls, [['account-b', 'retrieveUserQuotaSummary']]);
  assert.equal(h.state.result, result);
  assert.equal(h.state.attemptIndex, 2);
});

test('mismatched account or endpoint response is discarded', async () => {
  for (const result of [response('wrong-account'), response('target-id', 'fetchAvailableModels')]) {
    const h = harness();
    const run = h.send();
    h.pending.resolve(result);
    await run;
    assert.equal(h.state.result, null);
    assert.equal(h.state.failure, 'accountsDebugApiAccountMismatch');
    assert.equal(h.state.loading, false);
  }
});

test('transport rejection displays a safe message rather than the exception', async () => {
  const h = harness();
  const run = h.send();
  h.pending.reject(new Error('transport reflected access_token=secret'));
  await run;
  assert.equal(h.state.failure, 'accountsDebugApiFailed');
  assert.equal(h.state.loading, false);
  assert.equal(h.context.busy.current, false);
});

test('actual unmount cleanup invalidates late replies; reopening has independent state', async () => {
  const h = harness();
  const run = h.send();
  let effect;
  function visit(node) {
    if (ts.isCallExpression(node) && node.expression.getText(source) === 'useEffect') {
      const body = node.arguments[0]?.getText(source) ?? '';
      // 生命周期清理 effect 是唯一递增 requestSequence 并清理复制定时器的那个。
      if (body.includes('requestSequence.current += 1')) effect = body;
    }
    ts.forEachChild(node, visit);
  }
  visit(source);
  assert.ok(effect, 'lifecycle effect exists');
  const cleanup = compile(effect, {
    document: { activeElement: null }, HTMLElement: class {},
    contentRef: { current: null }, clearCopied: () => {}, requestSequence: h.context.requestSequence,
  })();
  cleanup();
  const afterUnmount = { ...h.state };
  const reopened = harness();
  h.pending.resolve(response());
  await run;
  assert.deepEqual(h.state, afterUnmount);
  assert.equal(reopened.state.result, null);
  assert.deepEqual(reopened.calls, []);
});

test('debug copies the selected payload and starting a new request clears prior feedback', async () => {
  const h = harness();
  const copies = {};
  const copy = compile(initializer('copyResult'), {
    result: response(), detailBody: '{"ok":true}',
    triggerCopy: (kind, text) => { copies[kind] = text; h.state.copied = kind; },
  });
  copy('body');
  copy('trace');
  assert.equal(copies.body, '{"ok":true}');
  assert.deepEqual(JSON.parse(copies.trace), response());
  assert.equal(h.state.copied, 'trace');
  const run = h.send();
  assert.equal(h.state.copied, null);
  h.pending.resolve(response());
  await run;
});

test('formatting indents JSON and preserves non-JSON, partial and empty bodies', () => {
  const declaration = source.statements.find((node) => ts.isFunctionDeclaration(node) && node.name?.text === 'formatBody');
  const format = compile(declaration.getText(source), {});
  assert.equal(format('{"a":1}'), '{\n  "a": 1\n}');
  assert.equal(format('<html>403</html>'), '<html>403</html>');
  assert.equal(format('partial {'), 'partial {');
  assert.equal(format(''), '');
});

test('menu, parent and IPC wiring retain developer gates and no global refresh fallback', () => {
  const read = (path) => readFileSync(fileURLToPath(new URL(path, import.meta.url)), 'utf8');
  const card = read('../src/screens/Accounts/cards/AccountCardMenu.tsx');
  assert.match(card, /state\.isDebugMode && actions\.onDebugAPI/);
  assert.ok(card.indexOf('accountsDebugApiMenu') < card.indexOf('text={s.accountsDeleteThisTooltip}'));
  const screen = read('../src/screens/Accounts/AccountsScreen.tsx');
  assert.match(screen, /if \(!isDebugMode\) setDebugAccount\(null\)/);
  assert.match(screen, /isDebugMode && debugAccount && accounts\.some/);
  assert.match(screen, /key=\{debugAccount\.id\}/);
  const bindings = read('../src/ipc/domains/account.ts');
  assert.match(bindings, /debugAccountAPI:[\s\S]*?StudioService\.debugAccountAPI\(accountId, endpoint\)/);
});

test('identifies banned accounts and detects streamGenerateContent endpoint', async () => {
  const isBannedFn = source.statements.find((node) => ts.isFunctionDeclaration(node) && node.name?.text === 'isBannedAttempt');
  assert.ok(isBannedFn, 'isBannedAttempt exists');
  const isBanned = compile(isBannedFn.getText(source), { isSuspensionMessage });

  assert.equal(isBanned({ statusCode: 403, body: 'Please accept the Terms of Service' }), false);
  assert.equal(isBanned({ statusCode: 403, body: 'SERVICE_DISABLED' }), true);
  assert.equal(isBanned({ statusCode: 200, body: 'ok' }), false);
  assert.equal(isBanned({ statusCode: 403, body: '[{"error":{"message":"The caller does not have permission","details":[{"reason":"TOS_VIOLATION"}]}}]' }), true);
  assert.equal(isBanned({ statusCode: 400, body: 'Terms of service violation' }), true);
  assert.equal(isBanned({ statusCode: 403, body: 'Permission denied: other reason' }), false);

  const endpointsDecl = initializer('endpoints');
  assert.match(endpointsDecl, /'streamGenerateContent'/);

  // 未同步任何模型时，绝不硬编码注入具体型号或展示静态 <option>
  const rawSource = readFileSync(fileURLToPath(new URL('../src/screens/Accounts/dialogs/AccountAPIDebugDialog.tsx', import.meta.url)), 'utf8');
  assert.doesNotMatch(rawSource, /<option[^>]+value="gemini-/i);
  assert.match(rawSource, /availableModels\.length === 0[\s\S]*?t\('accountsDebugApiNoModels'\)/);
  assert.equal(translateMessage('zh-CN', 'accountsDebugApiNoModels'), '暂无可用模型，请先刷新配额');
  assert.equal(translateMessage('en-US', 'accountsDebugApiNoModels'), 'No models synced. Refresh quota first.');

  const hEmpty = harness('acc-probe', 'streamGenerateContent', '');
  const emptyRun = hEmpty.send();
  hEmpty.pending.resolve(response('acc-probe', 'streamGenerateContent'));
  await emptyRun;
  assert.deepEqual(hEmpty.calls, [['acc-probe', 'streamGenerateContent']]);

  const h = harness('acc-probe', 'streamGenerateContent', 'custom-probe-model');
  const run = h.send();
  h.pending.resolve(response('acc-probe', 'streamGenerateContent'));
  await run;
  assert.deepEqual(h.calls, [['acc-probe', 'streamGenerateContent', 'custom-probe-model']]);

  // 动态评分与目录回退排序验证（高版本 Flash > 低版本 Flash > Pro > 占位符/参数标）
  const availableExpr = initializer('availableModels');
  const helpers = source.statements
    .filter((node) => ts.isFunctionDeclaration(node) && ['excludeDebugModel', 'debugModelScore'].includes(node.name?.text))
    .map((node) => node.getText(source)).join('\n');
  const computeModels = (quotaSnapshot, officialCatalog) =>
    compile(`() => { ${helpers} const useMemo = (fn) => fn(); return ${availableExpr}; }`, {
      quotaSnapshot,
      officialCatalog,
    })();
  assert.deepEqual(computeModels(undefined, null), []);
  const fromQuota = computeModels({
    models: [
      { id: 'gpt-oss-120b', disabled: false },
      { id: 'gemini-4-argon-high', disabled: false },
      { id: 'gemini-3.1-flash-image', disabled: false },
      { id: 'gemini-3.8-pro', disabled: false },
      { id: 'gemini-4.2-flash-lite', disabled: false },
      { id: 'gemini-3.8-flash-high', disabled: false },
      { id: 'gemini-3.8-flash', disabled: false },
      { id: 'disabled-flash', disabled: true },
    ],
  }, null);
  assert.deepEqual(fromQuota.map((m) => m.id), [
    'gemini-4.2-flash-lite',
    'gemini-3.8-flash',
    'gemini-3.8-flash-high',
    'gemini-3.8-pro',
    'gemini-4-argon-high',
    'gpt-oss-120b',
  ]);
  const fromCatalog = computeModels(undefined, {
    models: [
      { catalog_model_id: 'catalog-pro-2.5', is_deprecated: false },
      { catalog_model_id: 'catalog-flash-4.5', is_deprecated: false },
      { catalog_model_id: 'deprecated-flash-9.0', is_deprecated: true },
    ],
  });
  assert.deepEqual(fromCatalog.map((m) => m.id), ['catalog-flash-4.5', 'catalog-pro-2.5']);
});
