#!/usr/bin/env node
/**
 * 校验 frontend/src/i18n 词典一致性：
 * 1. 各按域模块（locales/{zh-CN,en-US}/*）中英文 key 集合必须 100% 对齐；
 * 2. 跨模块禁止重复定义同名 key（避免展开合并时静默覆盖）；
 * 3. 校验空值与孤立词条，动态索引的候选 key 必须在代码中明确给出。
 */
import { fileURLToPath } from 'node:url';
import { resolve, sep } from 'node:path';
import ts from 'typescript';
import { ZH_COMMON } from '../src/i18n/locales/zh-CN/common.ts';
import { EN_COMMON } from '../src/i18n/locales/en-US/common.ts';
import { ZH_OVERVIEW } from '../src/i18n/locales/zh-CN/overview.ts';
import { EN_OVERVIEW } from '../src/i18n/locales/en-US/overview.ts';
import { ZH_ACCOUNTS } from '../src/i18n/locales/zh-CN/accounts.ts';
import { EN_ACCOUNTS } from '../src/i18n/locales/en-US/accounts.ts';
import { ZH_ACCOUNT_DIAGNOSTICS } from '../src/i18n/locales/zh-CN/accountDiagnostics.ts';
import { EN_ACCOUNT_DIAGNOSTICS } from '../src/i18n/locales/en-US/accountDiagnostics.ts';
import { ZH_MODELS } from '../src/i18n/locales/zh-CN/models.ts';
import { EN_MODELS } from '../src/i18n/locales/en-US/models.ts';
import { ZH_SESSIONS } from '../src/i18n/locales/zh-CN/sessions.ts';
import { EN_SESSIONS } from '../src/i18n/locales/en-US/sessions.ts';
import { ZH_ACTIVITY } from '../src/i18n/locales/zh-CN/activity.ts';
import { EN_ACTIVITY } from '../src/i18n/locales/en-US/activity.ts';
import { ZH_USAGE } from '../src/i18n/locales/zh-CN/usage.ts';
import { EN_USAGE } from '../src/i18n/locales/en-US/usage.ts';
import { ZH_SETTINGS } from '../src/i18n/locales/zh-CN/settings.ts';
import { EN_SETTINGS } from '../src/i18n/locales/en-US/settings.ts';
import { ZH_BACKUP } from '../src/i18n/locales/zh-CN/backup.ts';
import { EN_BACKUP } from '../src/i18n/locales/en-US/backup.ts';
import { ZH_TRAY } from '../src/i18n/locales/zh-CN/tray.ts';
import { EN_TRAY } from '../src/i18n/locales/en-US/tray.ts';
import { ZH_GLOBAL } from '../src/i18n/locales/zh-CN/global.ts';
import { EN_GLOBAL } from '../src/i18n/locales/en-US/global.ts';

const MODULES = [
  { name: 'locales/common', zh: ZH_COMMON, en: EN_COMMON },
  { name: 'locales/overview', zh: ZH_OVERVIEW, en: EN_OVERVIEW },
  { name: 'locales/accounts', zh: ZH_ACCOUNTS, en: EN_ACCOUNTS },
  { name: 'locales/accountDiagnostics', zh: ZH_ACCOUNT_DIAGNOSTICS, en: EN_ACCOUNT_DIAGNOSTICS },
  { name: 'locales/models', zh: ZH_MODELS, en: EN_MODELS },
  { name: 'locales/sessions', zh: ZH_SESSIONS, en: EN_SESSIONS },
  { name: 'locales/activity', zh: ZH_ACTIVITY, en: EN_ACTIVITY },
  { name: 'locales/usage', zh: ZH_USAGE, en: EN_USAGE },
  { name: 'locales/settings', zh: ZH_SETTINGS, en: EN_SETTINGS },
  { name: 'locales/backup', zh: ZH_BACKUP, en: EN_BACKUP },
  { name: 'locales/tray', zh: ZH_TRAY, en: EN_TRAY },
  { name: 'locales/global', zh: ZH_GLOBAL, en: EN_GLOBAL },
];

const errors = [];
const seenZh = new Map();
const seenEn = new Map();

const ALLOW_EMPTY_KEY_RE = /(?:Unit|Suffix)$/;

for (const mod of MODULES) {
  const zhKeys = Object.keys(mod.zh);
  const enKeys = Object.keys(mod.en);
  const zhSet = new Set(zhKeys);
  const enSet = new Set(enKeys);

  for (const k of zhKeys) {
    if (!enSet.has(k)) errors.push(`[${mod.name}] 英文缺失 key: ${k}`);
    if (typeof mod.zh[k] !== 'string' || (mod.zh[k].length === 0 && !ALLOW_EMPTY_KEY_RE.test(k))) {
      errors.push(`[${mod.name}] 中文词条为空或非字符串: ${k}`);
    }
    if (seenZh.has(k)) {
      errors.push(`跨文件重复中文 key "${k}": 同时存在于 [${seenZh.get(k)}] 与 [${mod.name}]`);
    } else {
      seenZh.set(k, mod.name);
    }
  }
  for (const k of enKeys) {
    if (!zhSet.has(k)) errors.push(`[${mod.name}] 中文缺失 key: ${k}`);
    if (typeof mod.en[k] !== 'string' || (mod.en[k].length === 0 && !ALLOW_EMPTY_KEY_RE.test(k))) {
      errors.push(`[${mod.name}] 英文词条为空或非字符串: ${k}`);
    }
    if (seenEn.has(k)) {
      errors.push(`跨文件重复英文 key "${k}": 同时存在于 [${seenEn.get(k)}] 与 [${mod.name}]`);
    } else {
      seenEn.set(k, mod.name);
    }
  }
}

// s.label、解构和 t('label')，以及作为配置传给 s[item.labelKey] 的字面量。
// 只看业务代码的语法节点，忽略词典、注释、生成绑定和测试本身。
function translationReferences() {
  const src = fileURLToPath(new URL('../src/', import.meta.url));
  const locales = resolve(src, 'i18n/locales') + sep;
  const keys = new Set();
  function visit(node) {
    if (ts.isStringLiteralLike(node)) keys.add(node.text);
    if (ts.isPropertyAccessExpression(node)) keys.add(node.name.text);
    if (ts.isBindingElement(node)) keys.add((node.propertyName ?? node.name).text);
    ts.forEachChild(node, visit);
  }
  for (const file of ts.sys.readDirectory(src, ['.ts', '.tsx', '.mts', '.cts'])) {
    if (file === resolve(src, 'mygo.ts') || file.startsWith(locales)) continue;
    visit(ts.createSourceFile(file, ts.sys.readFile(file), ts.ScriptTarget.Latest));
  }
  return keys;
}

const used = translationReferences();
for (const [key, module] of seenZh) {
  if (!used.has(key)) errors.push(`[${module}] 未引用词条: ${key}`);
}

if (errors.length > 0) {
  console.error(`[i18n] ✗ 发现 ${errors.length} 处词典一致性问题：`);
  for (const err of errors) console.error(`  - ${err}`);
  process.exit(1);
}

console.log(`[i18n] ✓ ${MODULES.length} 个词典模块共 ${seenZh.size} 个唯一 key 中英文一致、无重复覆盖或孤立词条`);
