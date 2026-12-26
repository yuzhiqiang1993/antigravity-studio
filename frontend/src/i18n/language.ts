// 设置页展示语言自称。这里不依赖 React 或业务词典，入口加载失败时也能解析语言。
export const LANGUAGE_OPTIONS = [
  { value: 'zh-CN', label: '简体中文' },
  { value: 'en-US', label: 'English' },
] as const;

export type SupportedLanguage = (typeof LANGUAGE_OPTIONS)[number]['value'];
export const DEFAULT_LANGUAGE: SupportedLanguage = 'en-US';
// 旧版 WebView 无语言信息时沿用中文，只有明确但未支持的语种才回退英文。
export const LEGACY_LANGUAGE: SupportedLanguage = 'zh-CN';

/** 兼容系统区域名（如 zh_Hant_TW.UTF-8）和 BCP 47 标签。 */
export function localeTag(raw?: string | null): string {
  return typeof raw === 'string' ? raw.trim().replace(/[.@:].*$/, '').replace(/_/g, '-').toLowerCase() : '';
}

export function normalizeLanguage(raw?: string | null): SupportedLanguage {
  for (const { value } of LANGUAGE_OPTIONS) if (value === raw) return value;
  const tag = localeTag(raw);
  if (!tag) return LEGACY_LANGUAGE;
  const exact = LANGUAGE_OPTIONS.find(({ value }) => value.toLowerCase() === tag);
  if (exact) return exact.value;
  const primary = tag.split('-')[0];
  return LANGUAGE_OPTIONS.find(({ value }) => value.split('-')[0] === primary)?.value ?? DEFAULT_LANGUAGE;
}

export function isChineseLanguage(raw?: string | null): boolean {
  return normalizeLanguage(raw).startsWith('zh-');
}

/** 仅供上游已固定为 zh / en 两个字段的数据使用。界面文案通过词典查找。 */
export function localizedField(language: string | undefined, record: { zh: string; en: string }): string {
  return isChineseLanguage(language) ? record.zh || record.en : record.en || record.zh;
}
