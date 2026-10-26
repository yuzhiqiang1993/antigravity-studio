#!/usr/bin/env node
/**
 * 绑定一致性校验。
 *
 * mygo.ts 由 Go 契约生成，不应手工补充方法或修改类型。
 * main.go 的 MYGO_GENERATE 分支仅注册服务与事件，避免生成被单实例锁拦截。
 *
 * 本脚本在 `bun run build` 前对比 Go 侧 StudioService 的导出方法与 mygo.ts 中的客户端方法，
 * 防止漏生成导致运行时 `xxx is not a function`；此检查不替代字段和类型核对。
 */

import { readdirSync, readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..');
const serviceDir = resolve(root, 'pkg/service');
const goFiles = process.env.BINDINGS_GO_FILE
  ? [process.env.BINDINGS_GO_FILE]
  : readdirSync(serviceDir)
      .filter((name) => name.endsWith('.go') && !name.endsWith('_test.go'))
      .sort()
      .map((name) => resolve(serviceDir, name));
const tsFile = process.env.BINDINGS_TS_FILE || resolve(root, 'frontend/src/mygo.ts');

function parseGoMethods(source) {
  const methods = new Map();
  const pattern = /^func \(s \*StudioService\) ([A-Z]\w*)\(([^)]*)\)\s*([^{]*)\{/gm;
  let match;
  while ((match = pattern.exec(source)) !== null) {
    methods.set(match[1], { params: match[2].trim(), returns: match[3].trim() });
  }
  return methods;
}

function parseTsMethods(source) {
  const marker = 'export const StudioService = {';
  const index = source.indexOf(marker);
  if (index < 0) {
    throw new Error('mygo.ts 中未找到 `export const StudioService = {`');
  }
  const block = source.slice(index);
  const methods = new Set();
  const pattern = /^ {2}([a-z]\w*)\(/gm;
  let match;
  while ((match = pattern.exec(block)) !== null) {
    methods.add(match[1]);
  }
  return methods;
}

function toCamel(name) {
  return name.charAt(0).toLowerCase() + name.slice(1);
}

function main() {
  const goMethods = parseGoMethods(goFiles.map((file) => readFileSync(file, 'utf8')).join('\n'));
  const tsMethods = parseTsMethods(readFileSync(tsFile, 'utf8'));

  const missing = [...goMethods.keys()].filter((name) => !tsMethods.has(toCamel(name))).sort();
  const goCamel = new Set([...goMethods.keys()].map(toCamel));
  const extra = [...tsMethods].filter((name) => !goCamel.has(name)).sort();

  if (missing.length === 0 && extra.length === 0) {
    console.log(`[bindings] ✓ ${goMethods.size} 个 RPC 与前端绑定一致`);
    return;
  }

  console.error('\n[bindings] ✗ Go 与前端绑定不一致\n');
  if (missing.length > 0) {
    console.error('前端缺少以下 RPC（调用会报 is not a function）：');
    for (const name of missing) {
      const info = goMethods.get(name);
      console.error(`  - ${name}  (params: ${info.params || '无'})`);
    }
    console.error('\n修复方式：在仓库根目录运行 `task bindings` 重新生成并校验。');
    console.error('  无需删除 mygo.ts 或退出运行中的应用；不要在生成文件中手工补方法。');
  }
  if (extra.length > 0) {
    console.error('\n前端存在 Go 侧已不存在的 RPC（可能是重命名或删除后的残留）：');
    for (const name of extra) console.error(`  - ${name}`);
  }
  console.error('');
  process.exit(1);
}

main();
