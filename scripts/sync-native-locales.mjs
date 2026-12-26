// 在仓库根目录跑 bun scripts/sync-native-locales.mjs --write 同步，省略 --write 只校验。
// Go 构建直接嵌入入库的 JSON，不执行此脚本。
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { LANGUAGE_OPTIONS } from '../frontend/src/i18n/language.ts';
import { dictionaryFor, pluralDictionaries, EN_DICT } from '../frontend/src/i18n/lookup.ts';

const output = new URL('../internal/nativeui/locale/messages/', import.meta.url);
const write = process.argv.includes('--write');
if (write) mkdirSync(output, { recursive: true });
const keys = Object.keys(EN_DICT);
for (const { value: language } of LANGUAGE_OPTIONS) {
  const messages = dictionaryFor(language);
  const plurals = pluralDictionaries.get(messages)?.forms ?? {};
  if (Object.keys(messages).length !== keys.length || keys.some(key => typeof messages[key] !== 'string')) {
    throw new Error(`${language} 词典的键与英文不一致`);
  }
  const target = new URL(`${language}.json`, output);
  // 各语种按同一顺序保留原词典的模块分组，便于逐行核对。
  const ordered = Object.fromEntries(keys.map(key => [key, messages[key]]));
  const json = JSON.stringify({ messages: ordered, plurals }, null, 2) + '\n';
  if (write) writeFileSync(target, json);
  else if (readFileSync(target, 'utf8') !== json) {
    throw new Error(`${language} 词典已变更，请跑 bun scripts/sync-native-locales.mjs --write`);
  }
}
console.log(`已${write ? '同步' : '校验'} ${LANGUAGE_OPTIONS.length} 种语言，每种 ${keys.length} 条文案`);
