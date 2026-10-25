#!/usr/bin/env node
/**
 * 绑定一致性校验。
 *
 * `mygo generate` 有两个已知问题：
 *   1. 对已存在的 mygo.ts 可能只提示 "up to date" 而不补新方法；
 *   2. 重新生成时会覆盖手工补充的方法。
 * 结果是前端调用新 RPC 时报 `xxx is not a function`，且只在运行时暴露。
 *
 * 本脚本在 `bun run build` 前对比 Go 侧 StudioService 的导出方法与 mygo.ts 中的客户端方法，
 * 不一致时直接失败并给出可执行的修复提示。
 */

import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..');
const goFile = process.env.BINDINGS_GO_FILE || resolve(root, 'pkg/service/studio_service.go');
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
  const goMethods = parseGoMethods(readFileSync(goFile, 'utf8'));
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
    console.error('\n修复方式（二选一）：');
    console.error('  a) 删除 frontend/src/mygo.ts 后运行 `mygo generate` 全量重建（会丢失手工补充的方法，需重补）');
    console.error('  b) 在 mygo.ts 的 StudioService 对象中按现有格式手工补充上述方法');
  }
  if (extra.length > 0) {
    console.error('\n前端存在 Go 侧已不存在的 RPC（可能是重命名或删除后的残留）：');
    for (const name of extra) console.error(`  - ${name}`);
  }
  console.error('');
  process.exit(1);
}

main();
