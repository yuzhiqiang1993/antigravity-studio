#!/usr/bin/env node
import { readdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { resolve, sep } from 'node:path';
import ts from 'typescript';
import { DEFAULT_LANGUAGE, LANGUAGE_OPTIONS } from '../src/i18n/language.ts';
import { PLACEHOLDER } from '../src/i18n/interpolate.ts';
import { dictionaryFor, pluralDictionaries } from '../src/i18n/lookup.ts';
import { entryCopy } from '../src/i18n/entry.ts';
import languages from '../../pkg/model/studio_languages.json' with { type: 'json' };
import actions from '../../pkg/model/action_labels.json' with { type: 'json' };

const src = fileURLToPath(new URL('../src/', import.meta.url));
const locales = resolve(src, 'i18n/locales') + sep;
const errors = [];

// 语言别名若冲突，Go 的 map 遍历顺序与浏览器的读取顺序可能得到不同结果。
const tags = new Set();
for (const [language, { aliases, label }] of Object.entries(languages)) {
  if (!label.trim()) errors.push(`[${language}] 缺少语言自称`);
  for (const tag of [language, ...aliases]) {
    const key = tag.toLowerCase();
    if (tags.has(key)) errors.push(`[${language}] 重复的语言标签 ${tag}`);
    tags.add(key);
  }
}
const actionLabels = [
  ...Object.values(actions.tools).flat().map(tool => tool.labels),
  ...Object.values(actions.auxiliary),
  ...Object.values(actions.phases),
];
for (const labels of actionLabels) {
  for (const { value } of LANGUAGE_OPTIONS) {
    if (!labels[value]?.trim()) errors.push(`[${value}] 缺少动作翻译 ${labels[DEFAULT_LANGUAGE]}`);
  }
}

function placeholders(text) {
  const names = Array.from(text.matchAll(PLACEHOLDER), m => m[1] ?? m[2] ?? m[3]);
  return [...new Set(names)].sort().join(', ');
}

// 按实际文件检查各域，再对照运行时词典，防止漏注册或展开时被覆盖。
async function inspect(language) {
  const dir = new URL(`../src/i18n/locales/${language}/`, import.meta.url);
  const dictionary = dictionaryFor(language);
  const keys = new Map();
  for (const file of readdirSync(dir).filter(f => f.endsWith('.ts') && f !== 'index.ts' && f !== 'plurals.ts')) {
    const module = await import(new URL(file, dir));
    for (const entries of Object.values(module)) {
      for (const [key, text] of Object.entries(entries)) {
        const where = `[${language}/${file}] ${key}`;
        if (keys.has(key)) errors.push(`${where} 与 ${keys.get(key)} 重复`);
        if (typeof text !== 'string' || (!text.trim() && !/(?:Unit|Suffix)$/.test(key))) {
          errors.push(`${where} 为空或非字符串`);
        }
        if (file === 'entry.ts' && entryCopy(language)[key] !== text) errors.push(`${where} 启动提示未同步`);
        if (dictionary[key] !== text) errors.push(`${where} 与运行时词典不一致`);
        keys.set(key, file);
      }
    }
  }
  for (const key of Object.keys(dictionary)) {
    if (!keys.has(key)) errors.push(`[${language}] 找不到 ${key} 所属模块`);
  }
  const bundle = pluralDictionaries.get(dictionary);
  const hasForms = readdirSync(dir).includes('plurals.ts');
  if (hasForms !== Boolean(bundle) || (bundle && bundle.language !== language)) {
    errors.push(`[${language}] 复数词典与注册信息不一致`);
  }
  const categories = new Intl.PluralRules(language).resolvedOptions().pluralCategories;
  for (const [key, variants] of Object.entries(bundle?.forms ?? {})) {
    const original = dictionary[key];
    if (!original) {
      errors.push(`[${language}] 未知的复数词条 ${key}`);
      continue;
    }
    for (const [category, value] of Object.entries(variants)) {
      if (category === 'param') continue;
      if (!categories.includes(category) || !value.trim() || placeholders(value) !== placeholders(original)) {
        errors.push(`[${language}] ${key} 的 ${category} 词形或占位符错误`);
      }
    }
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
