import type { zhCN } from './zh_CN.ts';
import type { L5_SESSIONS_ZH } from './l5_sessions.ts';
import type { L5_ACTIVITY_ZH } from './l5_activity.ts';
import type { L5_USAGE_ZH } from './l5_usage.ts';
import type { L6_SETTINGS_ZH } from './l6_settings.ts';
import type { L6_GLOBAL_ZH } from './l6_global.ts';
import type { ZH_TRAY } from './locales/zh-CN/tray.ts';

type RawZhDictionary = typeof zhCN &
  typeof L5_SESSIONS_ZH &
  typeof L5_ACTIVITY_ZH &
  typeof L5_USAGE_ZH &
  typeof L6_SETTINGS_ZH &
  typeof L6_GLOBAL_ZH &
  typeof ZH_TRAY;

/**
 * 完整字典类型（9 大按域模块合并 + 编译期双向 key 对齐校验）。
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
