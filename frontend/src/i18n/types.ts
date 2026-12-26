import type { SupportedLanguage } from './language.ts';
import type { zhCN } from './locales/zh-CN/index.ts';

export type { SupportedLanguage } from './language.ts';

export type I18nDictionary = {
  readonly [K in keyof typeof zhCN]: string;
};

export type I18nKey = keyof I18nDictionary;

export type TranslationParams = Record<string, string | number>;

export interface TranslationContext {
  t: (key: I18nKey, params?: TranslationParams) => string;
  s: I18nDictionary;
  language: SupportedLanguage;
}
