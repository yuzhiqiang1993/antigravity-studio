// AST worker for TestProductionSourceLines. Read repo-relative paths as JSON on stdin.
import { readFileSync } from 'node:fs';
import ts from 'typescript';
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { assembleHudSource, assembleHudModuleChunk, HUD_OPTIONAL_MODULES } from './hud/build-hud.mjs';

function functionName(fn) {
  if (fn.name) return fn.name.getText();
  if (ts.isConstructorDeclaration(fn)) return 'constructor';
  if (fn.parent.name && fn.parent.initializer === fn) return fn.parent.name.getText();
  return ts.isArrowFunction(fn) ? '<arrow>' : '<function expression>';
}

function measureScript(path, text) {
  if (path === 'pkg/host/composer_hud.js' && text === assembleHudSource()) {
    return { path, excluded: 'assembled HUD core (sources measured)' };
  }
  for (const [name, spec] of Object.entries(HUD_OPTIONAL_MODULES)) {
    if (path === spec.repoRelPath && text === assembleHudModuleChunk(name)) {
      return { path, excluded: `assembled HUD module ${name} (sources measured)` };
    }
  }
  const lines = text === '' ? 0 : text.split('\n').length - Number(text.endsWith('\n'));
  if (path.endsWith('.css')) return { path, lines };

  const source = ts.createSourceFile(path, text, ts.ScriptTarget.Latest, true);
  for (const diagnostic of source.parseDiagnostics) {
    const { line, character } = source.getLineAndCharacterOfPosition(diagnostic.start);
    throw new Error(`${path}:${line + 1}:${character + 1}: ${ts.flattenDiagnosticMessageText(diagnostic.messageText, '\n')}`);
  }
  // Use LF/CRLF physical lines throughout, even for a JS string containing a
  // Unicode line separator (TS's diagnostic line map would count that as a newline).
  const starts = [0];
  for (let i = text.indexOf('\n'); i !== -1; i = text.indexOf('\n', i + 1)) starts.push(i + 1);
  function physicalLine(offset) {
    let lo = 0, hi = starts.length;
    while (lo < hi) {
      const mid = (lo + hi) >>> 1;
      if (starts[mid] <= offset) lo = mid + 1;
      else hi = mid;
    }
    return lo;
  }
  const functions = [];
  function visit(node) {
    if (ts.isFunctionLike(node) && node.body) {
      functions.push({ name: functionName(node), start: physicalLine(node.getStart(source)), end: physicalLine(node.end - 1) });
    }
    ts.forEachChild(node, visit);
  }
  visit(source);
  return { path, lines, functions };
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const files = JSON.parse(readFileSync(0, 'utf8'));
  console.log(JSON.stringify(files.map(path => measureScript(path, readFileSync(path, 'utf8').replaceAll('\r\n', '\n')))));
}
