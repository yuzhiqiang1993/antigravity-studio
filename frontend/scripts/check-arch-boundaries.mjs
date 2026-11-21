#!/usr/bin/env node
/**
 * 前端架构分层边界门禁：
 * 1. 禁止反向分层（stores / utils / components / hooks / ipc / types / domain -> screens）
 * 2. 禁止跨 Screen 互引（screens/A -> screens/B）
 * 3. 禁止 tray/* 直接导入 screens/*
 * 4. 禁止非 ipc/* 与非 types/* 业务文件运行时或类型直引 mygo.ts
 *
 * 传 --strict 时不允许任何基线豁免；默认使用当前收口基线，禁止新增任何违规边。
 * 随着 Batch 4 推进，基线将被逐步清零直至永久严格模式。
 */
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const SRC_ROOT = path.resolve(__dirname, '../src');
const STRICT = process.argv.includes('--strict');

const IMPORT_RE = /import\s+(?:type\s+)?[\s\S]*?\s+from\s+['"]([^'"]+)['"]/g;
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

const violations = {
  reverseLayer: [],
  crossScreen: [],
  trayToScreen: [],
  directMygoType: [],
  directMygoRuntime: [],
};

for (const filePath of walk(SRC_ROOT)) {
  const rel = path.relative(SRC_ROOT, filePath).split(path.sep).join('/');
  if (rel === 'mygo.ts') continue;

  const text = fs.readFileSync(filePath, 'utf8');
  const parts = rel.split('/');
  const top = parts.length > 1 ? parts[0] : 'root';
  const screenName = top === 'screens' && parts.length > 2 ? parts[1] : null;
  const curDir = path.dirname(filePath);

  for (const match of text.matchAll(IMPORT_RE)) {
    const rawClause = match[0];
    const spec = match[1];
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
      violations.reverseLayer.push(edge);
    }
    if (top === 'screens' && tTop === 'screens' && screenName && tScreen && screenName !== tScreen) {
      violations.crossScreen.push(edge);
    }
    if (top === 'tray' && tTop === 'screens') {
      violations.trayToScreen.push(edge);
    }
    if (targetRel === 'mygo' || targetRel === 'mygo.ts') {
      const isTypeOnly = /^import\s+type\s+/.test(rawClause);
      if (!isTypeOnly && !RUNTIME_MYGO_ALLOWED_PREFIXES.some((prefix) => rel.startsWith(prefix))) {
        violations.directMygoRuntime.push(edge);
      } else if (
        isTypeOnly &&
        !TYPE_MYGO_ALLOWED_PREFIXES.some((prefix) => rel.startsWith(prefix))
      ) {
        violations.directMygoType.push(edge);
      }
    }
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

if (failed) {
  process.exit(1);
}

const summary = Object.entries(violations)
  .map(([k, list]) => `${k}=${list.length}/${STRICT ? 0 : BASELINE_LIMITS[k]}`)
  .join(', ');
console.log(`[arch] ✓ 前端依赖边界检查通过 (${summary})`);
