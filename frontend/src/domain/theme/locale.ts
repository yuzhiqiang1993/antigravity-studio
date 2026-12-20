import type { ThemeLocaleEntry } from '../../types/ipc';

/** 将语言标识归一为 Studio 主题系统允许的语言白名单（仅限 "en" 与 "zh-CN"）。 */
export function normalizeThemeLocaleTag(raw: string): 'en' | 'zh-CN' | '' {
  const trimmed = (raw || '').trim().replace(/[.@:].*$/, '').replace(/_/g, '-').toLowerCase();
  const primary = trimmed.split('-')[0];
  if (primary === 'zh') return 'zh-CN';
  if (primary === 'en') return 'en';
  return '';
}

/** 生成主题双语解析回退链（中文界面优先 zh-CN 再兜底 en；英文界面直接使用 en）。 */
export function buildThemeLocaleFallbackChain(targetLocale: string): ('zh-CN' | 'en')[] {
  return normalizeThemeLocaleTag(targetLocale) === 'zh-CN' ? ['zh-CN', 'en'] : ['en'];
}

function lookupEntry(
  i18n: Record<string, ThemeLocaleEntry> | undefined,
  tag: 'zh-CN' | 'en',
): ThemeLocaleEntry | undefined {
  if (!i18n) return undefined;
  if (i18n[tag]) return i18n[tag];
  for (const [k, v] of Object.entries(i18n)) {
    if (normalizeThemeLocaleTag(k) === tag) return v;
  }
  return undefined;
}

/**
 * 按当前界面语言（zh-CN / en）实时解析主题展示名与简介。
 * 数据完全来自主题包自身 plugin.json.i18n 或社区索引，不包含任何硬编码预设映射。
 */
export function resolveLocalizedThemeText(
  item: {
    display_name?: string;
    description?: string;
    i18n?: Record<string, ThemeLocaleEntry>;
  },
  locale: string,
  fallbackId = '',
): { displayName: string; description: string } {
  let displayName = '';
  let description = '';
  const i18n = item.i18n;
  if (i18n) {
    for (const tag of buildThemeLocaleFallbackChain(locale)) {
      const entry = lookupEntry(i18n, tag);
      if (!entry) continue;
      if (!displayName && entry.displayName?.trim()) displayName = entry.displayName.trim();
      if (!description && entry.description?.trim()) description = entry.description.trim();
      if (displayName && description) break;
    }
  }
  return {
    displayName: displayName || item.display_name?.trim() || fallbackId,
    description: description || item.description?.trim() || '',
  };
}

/** 收集主题所有语种（en / zh-CN）的名称、标签与简介作为前端跨语言搜索池。 */
export function collectThemeSearchTexts(item: {
  display_name?: string;
  description?: string;
  i18n?: Record<string, ThemeLocaleEntry>;
  search_aliases?: string[];
  tags?: string[];
}): string[] {
  const out: string[] = [];
  if (item.display_name) out.push(item.display_name);
  if (item.description) out.push(item.description);
  if (item.search_aliases?.length) out.push(...item.search_aliases);
  if (item.tags?.length) out.push(...item.tags);
  if (item.i18n) {
    for (const entry of Object.values(item.i18n)) {
      if (entry.displayName) out.push(entry.displayName);
      if (entry.description) out.push(entry.description);
      if (entry.labels) out.push(...Object.values(entry.labels));
    }
  }
  return out;
}
