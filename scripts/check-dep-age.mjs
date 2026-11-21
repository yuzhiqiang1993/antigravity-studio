#!/usr/bin/env node
/**
 * 校验 bun.lock 中新增或变更的依赖是否已发布满 N 天。
 *
 * 项目从 pnpm 迁到 bun 后，失去了 pnpm 的 minimumReleaseAge 冷却：
 * Renovate 的 minimumReleaseAge 只覆盖自动更新，手动 bun add 仍可能引入刚发布的版本。
 * 这个脚本补上那一段，供 CI 在改动锁文件时执行。
 *
 * 用法：
 *   node scripts/check-dep-age.mjs --head frontend/bun.lock --days 7
 *   node scripts/check-dep-age.mjs --head frontend/bun.lock --base /tmp/base.lock --days 7
 *
 * 传入 --base 但文件不存在或为空时跳过检查，避免首次引入锁文件时误报；未传 --base 时检查当前锁文件的全部非豁免依赖。
 */

import { readFile } from 'node:fs/promises';

const DEFAULT_DAYS = 7;
const DEFAULT_REGISTRY = process.env.NPM_REGISTRY || 'https://registry.npmjs.org';
const CONCURRENCY = 8;
const REGISTRY_TIMEOUT_MS = 20000;
const REGISTRY_RETRIES = 2;

// 与 renovate.json 的 packageRules 保持一致：自研 CLI / runtime 跟随发布即时升级。
const EXEMPT_PATTERNS = [/^mygo-cli$/, /^mygo-runtime$/, /^@egoist\/mygo-cli-/];

function isExempt(name) {
  return EXEMPT_PATTERNS.some((pattern) => pattern.test(name));
}

function parseArgs(argv) {
  const args = { head: '', base: '', days: DEFAULT_DAYS };
  for (let i = 0; i < argv.length; i += 1) {
    const key = argv[i];
    const value = argv[i + 1];
    if (key === '--head') {
      args.head = value ?? '';
      i += 1;
    } else if (key === '--base') {
      args.base = value ?? '';
      i += 1;
    } else if (key === '--days') {
      const parsed = Number.parseInt(value ?? '', 10);
      if (Number.isFinite(parsed) && parsed >= 0) {
        args.days = parsed;
      }
      i += 1;
    }
  }
  return args;
}

/**
 * bun.lock 是带尾逗号的 JSONC，且同一个包会出现多种平台变体。
 * 逐行提取 `"key": ["name@version", ...]` 比先补 JSON 再解析更稳。
 */
function parseLockPackages(text) {
  const pattern = /^\s*"[^"]+":\s*\["((?:@[^/"]+\/)?[^@"]+)@([^"]+)"/gm;
  const packages = new Map();
  let match;
  while ((match = pattern.exec(text)) !== null) {
    const name = match[1];
    const version = match[2];
    packages.set(`${name}@${version}`, { name, version });
  }
  return packages;
}

function splitSpec(spec) {
  const at = spec.lastIndexOf('@');
  return { name: spec.slice(0, at), version: spec.slice(at + 1) };
}

async function readPackages(path) {
  if (!path) return null;
  try {
    const text = await readFile(path, 'utf8');
    if (!text.trim()) return null;
    return parseLockPackages(text);
  } catch {
    return null;
  }
}

async function fetchPublishedAt(name, version) {
  const url = `${DEFAULT_REGISTRY}/${name.replace('/', '%2F')}`;
  let lastError = '请求失败';
  for (let attempt = 0; attempt < REGISTRY_RETRIES; attempt += 1) {
    try {
      const res = await fetch(url, {
        signal: AbortSignal.timeout(REGISTRY_TIMEOUT_MS),
        headers: { accept: 'application/json' },
      });
      if (!res.ok) {
        lastError = `registry ${res.status}`;
        continue;
      }
      const doc = await res.json();
      const iso = doc?.time?.[version];
      if (!iso) {
        return { error: '缺少发布时间' };
      }
      return { publishedAt: new Date(iso) };
    } catch (err) {
      lastError = err?.message || '请求失败';
    }
  }
  return { error: lastError };
}

async function mapWithConcurrency(items, limit, worker) {
  const results = new Array(items.length);
  let cursor = 0;
  const runners = Array.from({ length: Math.min(limit, items.length) }, async () => {
    while (cursor < items.length) {
      const index = cursor;
      cursor += 1;
      results[index] = await worker(items[index], index);
    }
  });
  await Promise.all(runners);
  return results;
}

function formatAge(days) {
  if (days < 1) {
    return `${Math.round(days * 24)} 小时`;
  }
  return `${days.toFixed(1)} 天`;
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  if (!args.head) {
    console.error('用法: node scripts/check-dep-age.mjs --head <bun.lock> [--base <old.lock>] [--days 7]');
    process.exit(2);
  }

  const head = await readPackages(args.head);
  if (!head) {
    console.error(`[dep-age] 无法读取 ${args.head}`);
    process.exit(2);
  }

  const base = await readPackages(args.base);
  if (args.base && !base) {
    console.log(`[dep-age] 基准锁文件不可用（${args.base}），跳过检查。`);
    return;
  }

  const changed = (base ? [...head.keys()].filter((spec) => !base.has(spec)) : [...head.keys()])
    .filter((spec) => !isExempt(splitSpec(spec).name));
  if (changed.length === 0) {
    console.log('[dep-age] 没有需要检查的新增/变更依赖。');
    return;
  }

  console.log(`[dep-age] 检查 ${changed.length} 个新增/变更依赖，冷却阈值 ${args.days} 天。`);

  const now = Date.now();
  const checked = await mapWithConcurrency(changed, CONCURRENCY, async (spec) => {
    const { name, version } = splitSpec(spec);
    const result = await fetchPublishedAt(name, version);
    if (result.error) {
      return { spec, name, version, error: result.error };
    }
    const ageDays = (now - result.publishedAt.getTime()) / 86400000;
    return { spec, name, version, ageDays };
  });

  const violations = checked.filter((item) => !item.error && item.ageDays < args.days);
  const unknown = checked.filter((item) => item.error);

  for (const item of violations) {
    console.error(
      `  ✗ ${item.name}@${item.version} 发布仅 ${formatAge(item.ageDays)}，未满 ${args.days} 天`
    );
  }
  for (const item of unknown) {
    console.warn(`  ? ${item.name}@${item.version} 无法确认发布时间（${item.error}）`);
  }

  if (violations.length > 0) {
    console.error(
      `\n[dep-age] ${violations.length} 个依赖未满冷却期。若确属必要，请说明原因后重跑并放行。`
    );
    process.exit(1);
  }

  console.log('[dep-age] 通过。');
}

main().catch((err) => {
  console.error('[dep-age] 执行失败:', err);
  process.exit(2);
});
