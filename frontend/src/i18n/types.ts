import type { zhCN } from './locales/zh-CN/index.ts';
import type { ZH_SESSIONS } from './locales/zh-CN/sessions.ts';
import type { ZH_ACTIVITY } from './locales/zh-CN/activity.ts';
import type { ZH_USAGE } from './locales/zh-CN/usage.ts';
import type { ZH_SETTINGS } from './locales/zh-CN/settings.ts';
import type { ZH_BACKUP } from './locales/zh-CN/backup.ts';
import type { ZH_GLOBAL } from './locales/zh-CN/global.ts';
import type { ZH_TRAY } from './locales/zh-CN/tray.ts';
import type { ZH_BROWSER } from './locales/zh-CN/browser.ts';

type RawZhDictionary = typeof zhCN &
  typeof ZH_SESSIONS &
  typeof ZH_ACTIVITY &
  typeof ZH_USAGE &
  typeof ZH_SETTINGS &
  typeof ZH_BACKUP &
  typeof ZH_GLOBAL &
  typeof ZH_TRAY &
  typeof ZH_BROWSER;

/**
 * 完整字典类型（按域合并词典 + 编译期双向 key 对齐校验）。
 */
export type I18nDictionary = {
  readonly [K in keyof RawZhDictionary]: string;
};

export type I18nKey = keyof I18nDictionary;
export type SupportedLanguage = 'zh-CN' | 'en-US';

export type TranslationParams = Record<string, string | number>;

export interface TranslationContext {
  t: (key: I18nKey, params?: TranslationParams) => string;
  s: I18nDictionary;
  language: SupportedLanguage;
}
