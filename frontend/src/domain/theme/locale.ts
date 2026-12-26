import { localeTag } from '../../i18n/language.ts';
import type { ThemeLocaleEntry } from '../../types/ipc';

// 主题格式的语言集合独立于 Studio 可选界面语言，与 pkg/themes/locale.go 保持一致。
export function normalizeThemeLocaleTag(raw: string) {
  const [primary, ...parts] = localeTag(raw).split('-');
  switch (primary) {
    case 'zh':
      return parts.some(part => ['tw', 'hk', 'mo', 'hant'].includes(part)) ? 'zh-TW' : 'zh-CN';
    case 'pt':
      return 'pt-BR';
    case 'en': case 'ja': case 'ko': case 'fr': case 'de': case 'es': case 'ru': case 'id': case 'vi':
      return primary;
    default:
      return '';
  }
}

export function buildThemeLocaleFallbackChain(targetLocale: string): string[] {
  const tag = normalizeThemeLocaleTag(targetLocale);
  if (tag === 'zh-TW') return [tag, 'zh-CN', 'en'];
  return tag && tag !== 'en' ? [tag, 'en'] : ['en'];
}

function lookupEntry(
  i18n: Record<string, ThemeLocaleEntry> | undefined,
  tag: string,
): ThemeLocaleEntry | undefined {
  if (!i18n) return undefined;
  if (i18n[tag]) return i18n[tag];
  for (const [k, v] of Object.entries(i18n)) {
    if (normalizeThemeLocaleTag(k) === tag) return v;
  }
  return undefined;
}

/**
 * 按语言逐字段回退，保留主题已有的本地化名称或简介。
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

/** 收集主题所有语种的名称、标签与简介作为前端跨语言搜索池。 */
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
