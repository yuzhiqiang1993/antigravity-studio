import { zhCN } from './locales/zh-CN/index.ts';
import { enUS } from './locales/en-US/index.ts';
import { ZH_SESSIONS } from './locales/zh-CN/sessions.ts';
import { EN_SESSIONS } from './locales/en-US/sessions.ts';
import { ZH_ACTIVITY } from './locales/zh-CN/activity.ts';
import { EN_ACTIVITY } from './locales/en-US/activity.ts';
import { ZH_USAGE } from './locales/zh-CN/usage.ts';
import { EN_USAGE } from './locales/en-US/usage.ts';
import { ZH_SETTINGS } from './locales/zh-CN/settings.ts';
import { EN_SETTINGS } from './locales/en-US/settings.ts';
import { ZH_GLOBAL } from './locales/zh-CN/global.ts';
import { EN_GLOBAL } from './locales/en-US/global.ts';
import { ZH_TRAY } from './locales/zh-CN/tray.ts';
import { EN_TRAY } from './locales/en-US/tray.ts';
import type { I18nDictionary, I18nKey, SupportedLanguage, TranslationParams } from './types.ts';

/**
 * 合并后的完整词典（零 React/Store 依赖，编译期强类型对齐校验，零强制类型断言）。
 */
export const ZH_DICT: I18nDictionary = {
  ...zhCN,
  ...ZH_SESSIONS,
  ...ZH_ACTIVITY,
  ...ZH_USAGE,
  ...ZH_SETTINGS,
  ...ZH_GLOBAL,
  ...ZH_TRAY,
} satisfies I18nDictionary;

export const EN_DICT: I18nDictionary = {
  ...enUS,
  ...EN_SESSIONS,
  ...EN_ACTIVITY,
  ...EN_USAGE,
  ...EN_SETTINGS,
  ...EN_GLOBAL,
  ...EN_TRAY,
} satisfies I18nDictionary;

/**
 * 词条模板替换，支持 `$count`、`${seconds}`、`{{param}}` 三种占位符风格。
 */
export function interpolateMessage(str: string, params?: TranslationParams): string {
  if (!params) return str;
  return Object.entries(params).reduce((acc, [key, value]) => {
    const raw = String(value);
    const escaped = key.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
    return acc
      .replace(new RegExp(`\\{\\{${escaped}\\}\\}`, 'g'), () => raw)
      .replace(new RegExp(`\\$\\{${escaped}\\}`, 'g'), () => raw)
      .replace(new RegExp(`\\$${escaped}(?![A-Za-z0-9_])`, 'g'), () => raw);
  }, str);
}

/** 按指定语言查表并插值（无 React Hook 依赖，适用于 Store / 托盘 / 后台通知）。 */
export function translateMessage(
  language: SupportedLanguage | string | undefined,
  key: I18nKey,
  params?: TranslationParams
): string {
  const dict = language === 'en-US' ? EN_DICT : ZH_DICT;
  const str = dict[key] ?? ZH_DICT[key] ?? String(key);
  return interpolateMessage(str, params);
}
