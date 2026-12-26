#!/usr/bin/env node
import { readdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { resolve, sep } from 'node:path';
import ts from 'typescript';
import { DEFAULT_LANGUAGE, LANGUAGE_OPTIONS } from '../src/i18n/language.ts';
import { PLACEHOLDER } from '../src/i18n/interpolate.ts';
import { dictionaryFor } from '../src/i18n/lookup.ts';

const src = fileURLToPath(new URL('../src/', import.meta.url));
const locales = resolve(src, 'i18n/locales') + sep;
const errors = [];

function placeholders(text) {
  const names = Array.from(text.matchAll(PLACEHOLDER), m => m[1] ?? m[2] ?? m[3]);
  return [...new Set(names)].sort().join(', ');
}

// 按实际文件检查各域，再对照运行时词典，防止漏注册或展开时被覆盖。
async function inspect(language) {
  const dir = new URL(`../src/i18n/locales/${language}/`, import.meta.url);
  const dictionary = dictionaryFor(language);
  const keys = new Map();
  for (const file of readdirSync(dir).filter(f => f.endsWith('.ts') && f !== 'index.ts')) {
    const module = await import(new URL(file, dir));
    for (const entries of Object.values(module)) {
      for (const [key, text] of Object.entries(entries)) {
        const where = `[${language}/${file}] ${key}`;
        if (keys.has(key)) errors.push(`${where} 与 ${keys.get(key)} 重复`);
        if (typeof text !== 'string' || (!text.trim() && !/(?:Unit|Suffix)$/.test(key))) {
          errors.push(`${where} 为空或非字符串`);
        }
        if (dictionary[key] !== text) errors.push(`${where} 与运行时词典不一致`);
        keys.set(key, file);
      }
    }
  }
  for (const key of Object.keys(dictionary)) {
    if (!keys.has(key)) errors.push(`[${language}] 找不到 ${key} 所属模块`);
  }
  return keys;
}

const reference = await inspect(DEFAULT_LANGUAGE);
const baseline = dictionaryFor(DEFAULT_LANGUAGE);
for (const { value: language } of LANGUAGE_OPTIONS) {
  if (language === DEFAULT_LANGUAGE) continue;
  const keys = await inspect(language);
  const dictionary = dictionaryFor(language);
  for (const [key, file] of reference) {
    if (keys.get(key) !== file) {
      errors.push(`[${language}/${file}] 缺少 ${key} 或模块不一致`);
    } else if (placeholders(dictionary[key]) !== placeholders(baseline[key])) {
      errors.push(`[${language}/${file}] ${key} 与 ${DEFAULT_LANGUAGE} 的占位符不一致`);
    }
  }
  for (const key of keys.keys()) {
    if (!reference.has(key)) errors.push(`[${DEFAULT_LANGUAGE}] 缺少 ${key}`);
  }
}

// 支持 s.label、解构、t('label') 和传给 s[item.labelKey] 的字面量。
const used = new Set();
function visit(node) {
  if (ts.isStringLiteralLike(node)) used.add(node.text);
  if (ts.isPropertyAccessExpression(node)) used.add(node.name.text);
  if (ts.isBindingElement(node)) used.add((node.propertyName ?? node.name).text);
  ts.forEachChild(node, visit);
}
for (const file of ts.sys.readDirectory(src, ['.ts', '.tsx', '.mts', '.cts'])) {
  if (file === resolve(src, 'mygo.ts') || file.startsWith(locales)) continue;
  visit(ts.createSourceFile(file, ts.sys.readFile(file), ts.ScriptTarget.Latest));
}
for (const [key, file] of reference) {
  if (!used.has(key)) errors.push(`[${file}] 未引用词条 ${key}`);
}
if (errors.length > 0) {
  console.error(`[i18n] 发现 ${errors.length} 处问题`);
  for (const error of errors) console.error(`  - ${error}`);
  process.exit(1);
}
console.log(`[i18n] ✓ ${LANGUAGE_OPTIONS.length} 个语言、${new Set(reference.values()).size} 个模块、${reference.size} 个词条，键名、占位符与运行时词典一致`);
