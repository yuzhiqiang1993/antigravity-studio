import { readFileSync, readdirSync } from 'node:fs';
import { deepStrictEqual } from 'node:assert';
import languages from '../pkg/model/studio_languages.json' with { type: 'json' };
import actions from '../pkg/model/action_labels.json' with { type: 'json' };

const root = new URL('../internal/nativeui/locale/messages/', import.meta.url);
const read = path => JSON.parse(readFileSync(new URL(path, root), 'utf8'));
const tags = Object.keys(languages);
const baseline = read('en-US.json').messages;
const labels = [
  ...Object.values(actions.tools).flat().map(tool => tool.labels),
  ...Object.values(actions.auxiliary),
  ...Object.values(actions.phases),
];

// 与 locale.Text 的四种参数写法一致，翻译可调整参数顺序。
function placeholders(text) {
  const matches = text.matchAll(/\{\{(\w+)\}\}|\$?\{(\w+)\}|\$([A-Za-z_]\w*)/g);
  return [...new Set(Array.from(matches, m => m[1] ?? m[2] ?? m[3]))].sort().join(',');
}

deepStrictEqual(read('../../settings/studio_languages.json'), languages, '设置页的语言清单与 Go 模型不一致');
deepStrictEqual(readdirSync(root).filter(name => name.endsWith('.json')).sort(), tags.map(t => t + '.json').sort());
const seen = new Set();
for (const tag of tags) {
  const { label, aliases } = languages[tag];
  if (!label.trim()) throw new Error(`[${tag}] 缺少语言自称`);
  for (const alias of [tag, ...aliases]) {
    const key = alias.toLowerCase();
    if (seen.has(key)) throw new Error(`[${tag}] 重复的语言标签 ${alias}`);
    seen.add(key);
  }
  for (const action of labels) {
    if (!action[tag]?.trim()) throw new Error(`[${tag}] 缺少动作翻译 ${action['en-US']}`);
  }
  const { messages, plurals } = read(tag + '.json');
  deepStrictEqual(Object.keys(messages).sort(), Object.keys(baseline).sort(), `[${tag}] 词典键名不一致`);
  for (const [key, value] of Object.entries(messages)) {
    if (typeof value !== 'string' || placeholders(value) !== placeholders(baseline[key])) {
      throw new Error(`[${tag}] ${key} 与英文的占位符不一致`);
    }
  }
  const categories = new Intl.PluralRules(tag).resolvedOptions().pluralCategories;
  for (const [key, variants] of Object.entries(plurals)) {
    if (!messages[key]) throw new Error(`[${tag}] 未知的复数词条 ${key}`);
    for (const [category, value] of Object.entries(variants)) {
      if (category === 'param') continue;
      if (!categories.includes(category) || !value.trim() || placeholders(value) !== placeholders(messages[key])) {
        throw new Error(`[${tag}] ${key} 的 ${category} 词形或占位符错误`);
      }
    }
  }
}
console.log(`已校验 ${tags.length} 种语言，每种 ${Object.keys(baseline).length} 条原生文案`);
