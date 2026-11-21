#!/usr/bin/env node
/**
 * 前端验证总控脚本：
 * 自动发现 frontend/scripts/verify-*.mjs 并统一执行 check-i18n 与 check-arch-boundaries，
 * 避免 package.json 手工维护超长命令链导致新增测试文件漏跑。
 */
import fs from 'node:fs';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const FRONTEND_ROOT = path.resolve(__dirname, '..');

function run(cmd, args, label) {
  const res = spawnSync(cmd, args, {
    cwd: FRONTEND_ROOT,
    stdio: 'inherit',
  });
  if (res.status !== 0) {
    console.error(`\n[verify] ✗ 失败: ${label} (exit=${res.status ?? 1})`);
    process.exit(res.status ?? 1);
  }
}

// 由 verify-pure-logic.mjs 内部显式子进程调用的脚本，跳过避免重复执行。
const EMBEDDED_IN_PURE_LOGIC = new Set([
  'verify-store-snapshots.test.mjs',
  'verify-usage-presentation.test.mjs',
]);

// 直接通过 node --experimental-strip-types 执行的独立入口脚本。
const NODE_DIRECT_SCRIPTS = new Set([
  'verify-pure-logic.mjs',
  'verify-account-tier.mjs',
  'verify-account-api-debug.mjs',
]);

// 通过 node --experimental-strip-types --test 执行的纯 Node ESM 测试（兼容 node:test 原生 API）。
const NODE_TEST_SCRIPTS = new Set([
  'verify-refresh-token-parser.test.mjs',
  'verify-argon-quota.test.mjs',
  'verify-shared-controls.test.mjs',
  'verify-model-capabilities.test.mjs',
  'verify-argon-ui.test.mjs',
  'verify-account-model-availability.test.mjs',
  'verify-flip-grid.test.mjs',
  'verify-topology-flight.test.mjs',
]);

const entries = fs
  .readdirSync(__dirname)
  .filter((fn) => fn.startsWith('verify-') && fn.endsWith('.mjs') && !EMBEDDED_IN_PURE_LOGIC.has(fn))
  .sort();

const nodeDirect = [];
const nodeTest = [];
const bunTest = [];

for (const fn of entries) {
  const rel = path.join('scripts', fn);
  if (NODE_DIRECT_SCRIPTS.has(fn)) {
    nodeDirect.push(rel);
  } else if (NODE_TEST_SCRIPTS.has(fn)) {
    nodeTest.push(rel);
  } else {
    bunTest.push(rel);
  }
}

console.log(
  `[verify] 自动发现 ${entries.length} 个验证脚本 (node=${nodeDirect.length}, node:test=${nodeTest.length}, bun:test=${bunTest.length})`
);

for (const file of nodeDirect) {
  run('node', ['--experimental-strip-types', file], file);
}

if (nodeTest.length > 0) {
  run('node', ['--experimental-strip-types', '--test', ...nodeTest], 'node:test suite');
}

for (const file of bunTest) {
  run('bun', ['test', file], file);
}

run('node', ['--experimental-strip-types', 'scripts/check-i18n.mjs'], 'check-i18n');
run('node', ['scripts/check-arch-boundaries.mjs'], 'check-arch-boundaries');
console.log(`\n[verify] ✓ 全部 ${entries.length} 个前端验证脚本与 i18n/架构门禁通过`);
