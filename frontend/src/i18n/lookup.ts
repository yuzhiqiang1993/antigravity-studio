import { fillTemplate } from './interpolate.ts';
import { DEFAULT_LANGUAGE, normalizeLanguage } from './language.ts';
import { zhCN } from './locales/zh-CN/index.ts';
import { enUS } from './locales/en-US/index.ts';
import { zhTW } from './locales/zh-TW/index.ts';
import { ja } from './locales/ja/index.ts';
import { ko } from './locales/ko/index.ts';
import type { I18nDictionary, I18nKey, SupportedLanguage, TranslationParams } from './types.ts';

export { fillTemplate as interpolateMessage };
export const ZH_DICT: I18nDictionary = zhCN;
export const EN_DICT: I18nDictionary = enUS;

const dictionaries: Record<SupportedLanguage, I18nDictionary> = {
  'zh-CN': ZH_DICT,
  'en-US': EN_DICT,
  'zh-TW': zhTW,
  ja,
  ko,
};

export function dictionaryFor(language?: string | null): I18nDictionary {
  return dictionaries[normalizeLanguage(language)];
}

/** 与 useTranslation 共用同一张表，供 Store、托盘和后台通知使用。 */
export function translateMessage(
  language: string | undefined,
  key: I18nKey,
  params?: TranslationParams
): string {
  const str = dictionaryFor(language)[key] ?? dictionaries[DEFAULT_LANGUAGE][key] ?? String(key);
  return fillTemplate(str, params);
}
