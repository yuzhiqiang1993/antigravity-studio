import languages from '../../../pkg/model/studio_languages.json' with { type: 'json' };

// 入口模块也会调用这里，不能依赖 React 或业务词典。
export type SupportedLanguage = keyof typeof languages;
export const LANGUAGE_OPTIONS = (Object.keys(languages) as SupportedLanguage[]).map(
  value => ({ value, label: languages[value].label }),
);
export const DEFAULT_LANGUAGE: SupportedLanguage = 'en-US';
// 旧版 WebView 未提供语言时沿用中文。
export const LEGACY_LANGUAGE: SupportedLanguage = 'zh-CN';

const tags = new Map<string, SupportedLanguage>();
for (const { value } of LANGUAGE_OPTIONS) {
  for (const tag of [value, ...languages[value].aliases]) tags.set(tag.toLowerCase(), value);
}

/** 兼容系统区域名（如 zh_Hant_TW.UTF-8）和 BCP 47 标签。 */
export function localeTag(raw?: string | null): string {
  return typeof raw === 'string' ? raw.trim().replace(/[.@:].*$/, '').replace(/_/g, '-').toLowerCase() : '';
}

export function normalizeLanguage(raw?: string | null): SupportedLanguage {
  if (typeof raw !== 'string' || !raw.trim()) return LEGACY_LANGUAGE;
  if (Object.prototype.hasOwnProperty.call(languages, raw)) return raw as SupportedLanguage;
  let tag = localeTag(raw);
  while (tag) {
    const value = tags.get(tag);
    if (value) return value;
    const end = tag.lastIndexOf('-');
    if (end < 0) break;
    tag = tag.slice(0, end);
  }
  return DEFAULT_LANGUAGE;
}

export function isChineseLanguage(raw?: string | null): boolean {
  return normalizeLanguage(raw).startsWith('zh-');
}

/** 仅供上游已固定为 zh / en 两个字段的数据使用。界面文案通过词典查找。 */
export function localizedField(language: string | undefined, record: { zh: string; en: string }): string {
  return isChineseLanguage(language) ? record.zh || record.en : record.en || record.zh;
}
