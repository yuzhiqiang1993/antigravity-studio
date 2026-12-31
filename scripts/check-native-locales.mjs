import { readFileSync, readdirSync } from 'node:fs';
import { deepStrictEqual } from 'node:assert';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import languages from '../pkg/model/studio_languages.json' with { type: 'json' };
import actions from '../pkg/model/action_labels.json' with { type: 'json' };

const root = new URL('../internal/nativeui/locale/messages/', import.meta.url);
const repoRoot = fileURLToPath(new URL('..', import.meta.url));
const read = rel => JSON.parse(readFileSync(new URL(rel, root), 'utf8'));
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

// 收集全仓 Go 源码中的字符串字面量与显式登记的动态拼接键，拦截不再引用的原生文案死键。
function collectReferencedKeys(allKeys) {
  const keySet = new Set(allKeys);
  const literals = new Set();
  const expBases = new Set();
  const skipDirs = new Set(['.git', 'node_modules', 'dist', 'build', 'docs']);
  const messagesDir = path.join(repoRoot, 'internal', 'nativeui', 'locale', 'messages');

  const walk = dir => {
    for (const ent of readdirSync(dir, { withFileTypes: true })) {
      const full = path.join(dir, ent.name);
      if (ent.isDirectory()) {
        if (skipDirs.has(ent.name) || full === messagesDir) continue;
        walk(full);
        continue;
      }
      if (!ent.name.endsWith('.go')) continue;
      const content = readFileSync(full, 'utf8');
      for (const m of content.matchAll(/"([A-Za-z0-9_.:-]+)"|`([A-Za-z0-9_.:-]+)`/g)) {
        literals.add(m[1] ?? m[2]);
      }
      for (const m of content.matchAll(/I18nKey:\s*"([^"]+)"/g)) {
        expBases.add(m[1]);
      }
    }
  };
  walk(repoRoot);

  const referenced = new Set();
  const mark = k => {
    if (keySet.has(k)) referenced.add(k);
  };
  for (const lit of literals) {
    mark(lit);
    // accounts/browser.go & browsers/quicklinks.go: key + "Desc"
    if (lit.startsWith('accountsQuickLink') || lit.startsWith('browserQuickLink')) mark(lit + 'Desc');
    // accounts/quota.go: title += "Short"
    if (lit === 'accountsQuotaFiveHour' || lit === 'accountsQuotaWeekly') mark(lit + 'Short');
    // models/policy.go: key + "Help"
    if (lit === 'policyContextLimit' || lit === 'policyCheckpoint') mark(lit + 'Help');
    // overview/gateway.go: key + "Tooltip"
    if (lit === 'topologyGatewayTodayRequests' || lit === 'topologyGatewayAvgLatency') mark(lit + 'Tooltip');
    // sessions/import.go: folder/file += "Initial"
    if (lit === 'sessionsImportWorkspacePickDir' || lit === 'sessionsImportWorkspacePickFile') mark(lit + 'Initial');
    // sessions/telemetry.go: key + "Hint"
    if (lit === 'modelsContextPhysicalLimit' || lit === 'modelsContextAutoLimit' || lit === 'modelsContextCustomLimit') mark(lit + 'Hint');
    // settings/general.go: metric.key + "Desc"
    if (lit === 'settingsTrayActiveSessions' || lit === 'settingsTrayAvgDuration' || lit === 'settingsTrayTps' || lit === 'settingsTrayLatestModel') mark(lit + 'Desc');
    // settings/routing.go: key + "ModeDesc"/"ModeCustom"/"ModeTitle"/"TargetModel"/"ModelNotFound"
    if (lit === 'settingsSubagent' || lit === 'settingsPolicyGuardian') {
      for (const sfx of ['ModeDesc', 'ModeCustom', 'ModeTitle', 'TargetModel', 'ModelNotFound']) mark(lit + sfx);
    }
    // settings/rules.go: role.key + "Desc"
    if (lit.startsWith('settingsSubagentRole')) mark(lit + 'Desc');
    // updates/view.go: key + "Desc"
    if (lit === 'settingsAutoCheckUpdate' || lit === 'settingsAutoDownloadUpdate') mark(lit + 'Desc');
  }
  // experiments/view.go & pkg/model/host_experiments.go: I18nKey + Title/Desc/Restart/DisabledNotice/EnabledNotice
  for (const base of expBases) {
    mark(base);
    for (const sfx of ['Title', 'Desc', 'Restart', 'DisabledNotice', 'EnabledNotice']) mark(base + sfx);
  }
  // accounts/display.go: "accountsCardView" + option / "accountsCardViewModule" + field
  for (const sfx of [
    'Density', 'DensityCompact', 'DensityStandard',
    'QuotaStyle', 'QuotaRing', 'QuotaBar',
    'ResetTime', 'ResetHidden', 'ResetCountdown', 'ResetFull',
    'FeatureModels', 'FeatureHidden', 'FeatureSummary', 'FeatureAll',
    'NoteMode', 'NoteHidden', 'NoteFilled', 'NoteAlways',
  ]) {
    mark('accountsCardView' + sfx);
  }
  for (const sfx of ['Tier', 'Runtime', 'Tags', 'Proxy', 'Tickets', 'SyncTime', 'Diagnostics', 'Requests', 'Tokens', 'Cost']) {
    mark('accountsCardViewModule' + sfx);
  }
  return referenced;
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

const baselineKeys = Object.keys(baseline);
const referenced = collectReferencedKeys(baselineKeys);
const unreferenced = baselineKeys.filter(key => !referenced.has(key));
if (unreferenced.length > 0) {
  const preview = unreferenced.slice(0, 15).join(', ');
  throw new Error(`发现 ${unreferenced.length} 条未被引用的原生文案死键: ${preview}${unreferenced.length > 15 ? ' ...' : ''}`);
}

console.log(`已校验 ${tags.length} 种语言，每种 ${baselineKeys.length} 条原生文案（0 死键）`);
