#!/usr/bin/env node
/**
 * 前端架构分层与模块循环依赖门禁：
 * 1. 禁止反向分层（stores / utils / components / hooks / ipc / types / domain / theme -> screens）
 * 2. 禁止跨 Screen 互引（screens/A -> screens/B）
 * 3. 禁止 tray/* 直接导入 screens/*
 * 4. 禁止非 ipc/* 与非 types/* 业务文件运行时或类型直引 mygo.ts
 * 5. 禁止 stores -> components（storeToComponent）
 * 6. 禁止 theme -> ipc/stores/components/hooks/domain/tray（themeLayer）
 * 7. 禁止 domain -> stores/ipc/hooks/tray 及运行时 components（domainBoundary）
 * 8. 禁止 utils -> components/ipc/hooks/tray（utilBoundary）
 * 9. 禁止 types -> 非 types 且非 mygo（typeLayerBoundary）
 * 10. 禁止前端模块间出现运行时值依赖环（runtimeCycle）或静态类型依赖环（typeCycle）
 *
 * 检查可静态确定的相对模块路径；变量或拼接产生的路径不在检查范围内。
 */
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import ts from 'typescript';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const SRC_ROOT = path.resolve(__dirname, '../src');
const STRICT = process.argv.includes('--strict');

const RUNTIME_MYGO_ALLOWED_PREFIXES = ['ipc/'];
const TYPE_MYGO_ALLOWED_PREFIXES = ['ipc/', 'types/'];

// 全部前端架构边界违规边与循环依赖均已清零并永久锁死为 0。
const BASELINE_LIMITS = {
  reverseLayer: 0,
  crossScreen: 0,
  trayToScreen: 0,
  directMygoType: 0,
  directMygoRuntime: 0,
  storeToComponent: 0,
  themeLayer: 0,
  domainBoundary: 0,
  utilBoundary: 0,
  typeLayerBoundary: 0,
  runtimeCycle: 0,
  typeCycle: 0,
};

function walk(dir, acc = []) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      walk(full, acc);
    } else if (entry.name.endsWith('.ts') || entry.name.endsWith('.tsx')) {
      acc.push(full);
    }
  }
  return acc;
}

function allTypeSpecifiers(bindings) {
  return bindings?.elements?.length > 0 && bindings.elements.every((item) => item.isTypeOnly);
}

function dependencies(fileName, text) {
  const edges = [];
  function visit(node) {
    let specifier;
    let isTypeOnly = false;
    if (ts.isImportDeclaration(node)) {
      specifier = node.moduleSpecifier;
      const clause = node.importClause;
      isTypeOnly = clause?.isTypeOnly || (!clause?.name && allTypeSpecifiers(clause?.namedBindings));
    } else if (ts.isExportDeclaration(node)) {
      specifier = node.moduleSpecifier;
      isTypeOnly = node.isTypeOnly || allTypeSpecifiers(node.exportClause);
    } else if (ts.isImportTypeNode(node) && ts.isLiteralTypeNode(node.argument)) {
      specifier = node.argument.literal;
      isTypeOnly = true;
    } else if (ts.isCallExpression(node) && node.expression.kind === ts.SyntaxKind.ImportKeyword) {
      specifier = node.arguments[0];
    } else if (ts.isImportEqualsDeclaration(node) && ts.isExternalModuleReference(node.moduleReference)) {
      specifier = node.moduleReference.expression;
      isTypeOnly = node.isTypeOnly;
    }
    if (specifier && ts.isStringLiteralLike(specifier)) edges.push({ spec: specifier.text, isTypeOnly });
    ts.forEachChild(node, visit);
  }
  visit(ts.createSourceFile(fileName, text, ts.ScriptTarget.Latest));
  return edges;
}

export function* fileViolations(rel, text) {
  const parts = rel.split('/');
  const top = parts.length > 1 ? parts[0] : 'root';
  const screenName = top === 'screens' && parts.length > 2 ? parts[1] : null;
  const curDir = path.dirname(path.join(SRC_ROOT, rel));

  for (const { spec, isTypeOnly } of dependencies(rel, text)) {
    if (!spec.startsWith('.')) continue;

    const resolved = path.normalize(path.join(curDir, spec));
    const targetRel = path.relative(SRC_ROOT, resolved).split(path.sep).join('/');
    const tParts = targetRel.split('/');
    const tTop = tParts.length > 1 ? tParts[0] : 'root';
    const tScreen = tTop === 'screens' && tParts.length > 2 ? tParts[1] : null;
    const edge = `${rel} -> ${targetRel}`;

    if (
      ['stores', 'utils', 'components', 'hooks', 'ipc', 'types', 'domain', 'theme'].includes(top) &&
      tTop === 'screens'
    ) {
      yield ['reverseLayer', edge];
    }
    if (top === 'screens' && tTop === 'screens' && screenName && tScreen && screenName !== tScreen) {
      yield ['crossScreen', edge];
    }
    if (top === 'tray' && tTop === 'screens') {
      yield ['trayToScreen', edge];
    }
    if (top === 'stores' && tTop === 'components') {
      yield ['storeToComponent', edge];
    }
    if (top === 'theme' && ['ipc', 'stores', 'components', 'hooks', 'domain', 'tray'].includes(tTop)) {
      yield ['themeLayer', edge];
    }
    if (
      top === 'domain' &&
      (['stores', 'ipc', 'hooks', 'tray'].includes(tTop) || (tTop === 'components' && !isTypeOnly))
    ) {
      yield ['domainBoundary', edge];
    }
    if (top === 'utils' && ['components', 'ipc', 'hooks', 'tray'].includes(tTop)) {
      yield ['utilBoundary', edge];
    }
    if (top === 'types' && tTop !== 'types' && !(targetRel === 'mygo' || targetRel === 'mygo.ts')) {
      yield ['typeLayerBoundary', edge];
    }
    if (targetRel === 'mygo' || targetRel === 'mygo.ts') {
      if (!isTypeOnly && !RUNTIME_MYGO_ALLOWED_PREFIXES.some((prefix) => rel.startsWith(prefix))) {
        yield ['directMygoRuntime', edge];
      } else if (
        isTypeOnly &&
        !TYPE_MYGO_ALLOWED_PREFIXES.some((prefix) => rel.startsWith(prefix))
      ) {
        yield ['directMygoType', edge];
      }
    }
  }
}

function resolveLocalModule(fromRel, spec, knownFiles) {
  if (!spec.startsWith('.')) return null;
  const baseRel = path.posix.normalize(path.posix.join(path.posix.dirname(fromRel), spec));
  const candidates = [
    baseRel,
    `${baseRel}.ts`,
    `${baseRel}.tsx`,
    `${baseRel}/index.ts`,
    `${baseRel}/index.tsx`,
  ];
  for (const candidate of candidates) {
    if (knownFiles.has(candidate)) return candidate;
  }
  return null;
}

function findStronglyConnectedCycles(adjacency) {
  let index = 0;
  const indices = new Map();
  const lowlink = new Map();
  const stack = [];
  const onStack = new Set();
  const sccs = [];

  function strongConnect(v) {
    indices.set(v, index);
    lowlink.set(v, index);
    index += 1;
    stack.push(v);
    onStack.add(v);

    for (const w of adjacency.get(v) ?? []) {
      if (!indices.has(w)) {
        strongConnect(w);
        lowlink.set(v, Math.min(lowlink.get(v), lowlink.get(w)));
      } else if (onStack.has(w)) {
        lowlink.set(v, Math.min(lowlink.get(v), indices.get(w)));
      }
    }

    if (lowlink.get(v) === indices.get(v)) {
      const comp = [];
      let w;
      do {
        w = stack.pop();
        onStack.delete(w);
        comp.push(w);
      } while (w !== v);
      if (comp.length > 1) {
        comp.sort();
        sccs.push(comp);
      }
    }
  }

  for (const node of [...adjacency.keys()].sort()) {
    if (!indices.has(node)) strongConnect(node);
  }
  return sccs;
}

/**
 * 在一组 `[rel, sourceText]` 条目上检测模块级循环依赖：
 * - `runtimeCycle`：仅由运行时值导入/重导出构成的强连通环；
 * - `typeCycle`：包含 `import type` / `export type` 才闭合的类型依赖环。
 */
export function detectModuleCycles(entries) {
  const knownFiles = new Set(entries.map(([rel]) => rel));
  const runtimeAdj = new Map();
  const allAdj = new Map();
  for (const [rel] of entries) {
    runtimeAdj.set(rel, new Set());
    allAdj.set(rel, new Set());
  }

  for (const [rel, text] of entries) {
    for (const { spec, isTypeOnly } of dependencies(rel, text)) {
      const target = resolveLocalModule(rel, spec, knownFiles);
      if (!target || target === rel) continue;
      allAdj.get(rel).add(target);
      if (!isTypeOnly) runtimeAdj.get(rel).add(target);
    }
  }

  const runtimeSccs = findStronglyConnectedCycles(runtimeAdj);
  const allSccs = findStronglyConnectedCycles(allAdj);
  const runtimeNodes = new Set(runtimeSccs.flat());

  const runtimeCycle = runtimeSccs.map((comp) => `${comp.join(' <-> ')}`);
  const typeCycle = allSccs
    .filter((comp) => !comp.every((node) => runtimeNodes.has(node)))
    .map((comp) => `${comp.join(' <-> ')}`);

  return { runtimeCycle, typeCycle };
}

function main() {
  const violations = Object.fromEntries(Object.keys(BASELINE_LIMITS).map((key) => [key, []]));
  const entries = [];
  for (const filePath of walk(SRC_ROOT)) {
    const rel = path.relative(SRC_ROOT, filePath).split(path.sep).join('/');
    if (rel === 'mygo.ts') continue;
    const text = fs.readFileSync(filePath, 'utf8');
    entries.push([rel, text]);
    for (const [category, edge] of fileViolations(rel, text)) {
      violations[category].push(edge);
    }
  }

  const cycles = detectModuleCycles(entries);
  violations.runtimeCycle.push(...cycles.runtimeCycle);
  violations.typeCycle.push(...cycles.typeCycle);

  let failed = false;
  for (const [category, list] of Object.entries(violations)) {
    const limit = STRICT ? 0 : BASELINE_LIMITS[category];
    if (list.length > limit) {
      failed = true;
      console.error(
        `[arch] ✗ ${category} 超出允许基线（当前 ${list.length} > 上限 ${limit}）：`,
      );
      for (const item of list.slice(0, 15)) {
        console.error(`  - ${item}`);
      }
      if (list.length > 15) {
        console.error(`  ... 共 ${list.length} 条`);
      }
    }
  }

  if (failed) process.exit(1);

  const summary = Object.entries(violations)
    .map(([k, list]) => `${k}=${list.length}/${STRICT ? 0 : BASELINE_LIMITS[k]}`)
    .join(', ');
  console.log(`[arch] ✓ 前端依赖边界检查通过 (${summary})`);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) main();
