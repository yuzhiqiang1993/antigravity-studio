import type { zhCN } from './zh_CN';
import type { L5_SESSIONS_ZH } from './l5_sessions';
import type { L5_ACTIVITY_ZH } from './l5_activity';
import type { L5_USAGE_ZH } from './l5_usage';
import type { L6_SETTINGS_ZH } from './l6_settings';
import type { L6_GLOBAL_ZH } from './l6_global';

/**
 * 完整中文字典类型（基础词条 + 各模块补充词条）。
 *
 * `L5_*` / `L6_*` 的 key 集合与 `en_US` 侧保持一一对应，且不与基础词条重复。
 */
export type I18nDictionary = typeof zhCN &
  typeof L5_SESSIONS_ZH &
  typeof L5_ACTIVITY_ZH &
  typeof L5_USAGE_ZH &
  typeof L6_SETTINGS_ZH &
  typeof L6_GLOBAL_ZH;

export type I18nKey = keyof I18nDictionary;
export type SupportedLanguage = 'zh-CN' | 'en-US';

export type TranslationParams = Record<string, string | number>;

export interface TranslationContext {
  t: (key: I18nKey, params?: TranslationParams) => string;
  s: I18nDictionary;
  language: SupportedLanguage;
}
