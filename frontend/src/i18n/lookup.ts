import { zhCN } from './zh_CN.ts';
import { enUS } from './en_US.ts';
import { L5_SESSIONS_ZH, L5_SESSIONS_EN } from './l5_sessions.ts';
import { L5_ACTIVITY_ZH, L5_ACTIVITY_EN } from './l5_activity.ts';
import { L5_USAGE_ZH, L5_USAGE_EN } from './l5_usage.ts';
import { L6_SETTINGS_ZH, L6_SETTINGS_EN } from './l6_settings.ts';
import { L6_GLOBAL_ZH, L6_GLOBAL_EN } from './l6_global.ts';
import { ZH_TRAY } from './locales/zh-CN/tray.ts';
import { EN_TRAY } from './locales/en-US/tray.ts';
import type { I18nDictionary, I18nKey, SupportedLanguage, TranslationParams } from './types.ts';

/**
 * 合并后的完整词典（零 React/Store 依赖，编译期强类型对齐校验，零强制类型断言）。
 */
export const ZH_DICT: I18nDictionary = {
  ...zhCN,
  ...L5_SESSIONS_ZH,
  ...L5_ACTIVITY_ZH,
  ...L5_USAGE_ZH,
  ...L6_SETTINGS_ZH,
  ...L6_GLOBAL_ZH,
  ...ZH_TRAY,
} satisfies I18nDictionary;

export const EN_DICT: I18nDictionary = {
  ...enUS,
  ...L5_SESSIONS_EN,
  ...L5_ACTIVITY_EN,
  ...L5_USAGE_EN,
  ...L6_SETTINGS_EN,
  ...L6_GLOBAL_EN,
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
