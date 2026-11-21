#!/usr/bin/env node
/**
 * 前端架构分层边界门禁：
 * 1. 禁止反向分层（stores / utils / components / hooks / ipc / types / domain -> screens）
 * 2. 禁止跨 Screen 互引（screens/A -> screens/B）
 * 3. 禁止 tray/* 直接导入 screens/*
 * 4. 禁止非 ipc/* 与非 types/* 业务文件运行时或类型直引 mygo.ts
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

// 全部前端架构边界违规边已清零并永久锁死为 0。
const BASELINE_LIMITS = {
  reverseLayer: 0,
  crossScreen: 0,
  trayToScreen: 0,
  directMygoType: 0,
  directMygoRuntime: 0,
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

function main() {
  const violations = Object.fromEntries(Object.keys(BASELINE_LIMITS).map((key) => [key, []]));
  for (const filePath of walk(SRC_ROOT)) {
    const rel = path.relative(SRC_ROOT, filePath).split(path.sep).join('/');
    if (rel === 'mygo.ts') continue;
    for (const [category, edge] of fileViolations(rel, fs.readFileSync(filePath, 'utf8'))) {
      violations[category].push(edge);
    }
  }

  let failed = false;
  for (const [category, list] of Object.entries(violations)) {
    const limit = STRICT ? 0 : BASELINE_LIMITS[category];
    if (list.length > limit) {
      failed = true;
      console.error(
        `[arch] ✗ ${category} 超出允许基线（当前 ${list.length} > 上限 ${limit}）：`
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
