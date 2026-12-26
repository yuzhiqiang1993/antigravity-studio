import { fillTemplate } from './interpolate.ts';
import { pluralTemplate, type PluralDictionary } from './plural.ts';
import { enUSPlurals } from './locales/en-US/plurals.ts';
import { esPlurals } from './locales/es/plurals.ts';
import { ptBRPlurals } from './locales/pt-BR/plurals.ts';
import { ruPlurals } from './locales/ru/plurals.ts';
import { DEFAULT_LANGUAGE, normalizeLanguage } from './language.ts';
import { zhCN } from './locales/zh-CN/index.ts';
import { enUS } from './locales/en-US/index.ts';
import { zhTW } from './locales/zh-TW/index.ts';
import { ja } from './locales/ja/index.ts';
import { ko } from './locales/ko/index.ts';
import { es } from './locales/es/index.ts';
import { ptBR } from './locales/pt-BR/index.ts';
import { id } from './locales/id/index.ts';
import { vi } from './locales/vi/index.ts';
import { ru } from './locales/ru/index.ts';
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
  es,
  'pt-BR': ptBR,
  id,
  vi,
  ru,
};

// 不同语种可用不同的词形。未声明变体时使用业务词典的默认句子。
export const pluralDictionaries = new Map<I18nDictionary, { language: SupportedLanguage; forms: PluralDictionary }>([
  [enUS, { language: 'en-US', forms: enUSPlurals }],
  [es, { language: 'es', forms: esPlurals }],
  [ptBR, { language: 'pt-BR', forms: ptBRPlurals }],
  [ru, { language: 'ru', forms: ruPlurals }],
]);

export function dictionaryFor(language?: string | null): I18nDictionary {
  return dictionaries[normalizeLanguage(language)];
}

// 已持有词典的组件与纯函数也需要先选词形，不能直接拼接单复数后缀。
export function formatMessage(
  dictionary: I18nDictionary,
  key: I18nKey,
  params?: TranslationParams,
): string {
  let text = dictionary[key] ?? dictionaries[DEFAULT_LANGUAGE][key] ?? String(key);
  if (params) {
    const bundle = pluralDictionaries.get(dictionary);
    const variants = bundle?.forms[key];
    if (bundle && variants) text = pluralTemplate(bundle.language, variants, params) ?? text;
  }
  return fillTemplate(text, params);
}

/** 与 useTranslation 共用同一张表，供 Store、托盘和后台通知使用。 */
export function translateMessage(
  language: string | undefined,
  key: I18nKey,
  params?: TranslationParams
): string {
  return formatMessage(dictionaryFor(language), key, params);
}
