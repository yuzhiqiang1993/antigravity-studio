#!/usr/bin/env node
/**
 * 前端验证总控脚本：
 * 自动发现 frontend/scripts/verify-*.mjs，并统一执行显式 any、i18n 与架构门禁，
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

const entries = fs.readdirSync(__dirname)
  .filter((fn) => fn.startsWith('verify-') && fn.endsWith('.mjs'))
  .sort();

const nodeDirect = [];
const nodeTest = [];
const bunTest = [];

// 测试文件按自身导入的运行器分组，避免在这里再维护一份文件名清单。
for (const fn of entries) {
  const rel = path.join('scripts', fn);
  const source = fs.readFileSync(path.join(__dirname, fn), 'utf8');
  if (/\bfrom\s*['"]bun:test['"]/.test(source)) bunTest.push(rel);
  else if (/\bfrom\s*['"]node:test['"]/.test(source)) nodeTest.push(rel);
  else nodeDirect.push(rel);
}

console.log(
  `[verify] 自动发现 ${entries.length} 个验证脚本 (node=${nodeDirect.length}, node:test=${nodeTest.length}, bun:test=${bunTest.length})`
);

run('node', ['scripts/check-explicit-any.mjs'], 'check-explicit-any');

for (const file of nodeDirect) {
  run('node', ['--experimental-strip-types', file], file);
}

if (nodeTest.length > 0) {
  run('node', ['--experimental-strip-types', '--test', ...nodeTest], 'node:test suite');
}

if (bunTest.length > 0) {
  run('bun', ['test', '--isolate', ...bunTest], 'bun:test suite');
}

run('node', ['--experimental-strip-types', 'scripts/check-i18n.mjs'], 'check-i18n');
run('node', ['scripts/check-arch-boundaries.mjs'], 'check-arch-boundaries');
console.log(`\n[verify] ✓ 全部 ${entries.length} 个前端验证脚本与 i18n/架构门禁通过`);
