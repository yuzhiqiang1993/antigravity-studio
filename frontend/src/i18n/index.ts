import { useMemo, useCallback } from 'react';
import { useThemeStore } from '../stores/useThemeStore';
import { zhCN } from './zh_CN';
import { enUS } from './en_US';
import { L5_SESSIONS_ZH, L5_SESSIONS_EN } from './l5_sessions';
import { L5_ACTIVITY_ZH, L5_ACTIVITY_EN } from './l5_activity';
import { L5_USAGE_ZH, L5_USAGE_EN } from './l5_usage';
import { L6_SETTINGS_ZH, L6_SETTINGS_EN } from './l6_settings';
import { L6_GLOBAL_ZH, L6_GLOBAL_EN } from './l6_global';
import type { I18nDictionary, I18nKey, TranslationParams, TranslationContext } from './types';

export * from './types';
export { zhCN } from './zh_CN';
export { enUS } from './en_US';
export { L5_SESSIONS_ZH, L5_SESSIONS_EN } from './l5_sessions';
export { L5_ACTIVITY_ZH, L5_ACTIVITY_EN } from './l5_activity';
export { L5_USAGE_ZH, L5_USAGE_EN } from './l5_usage';
export { L6_SETTINGS_ZH, L6_SETTINGS_EN } from './l6_settings';
export { L6_GLOBAL_ZH, L6_GLOBAL_EN } from './l6_global';

/**
 * 合并后的权威字典。
 *
 * 基线词条来自 Kotlin Desktop 自动生成的 `zh_CN` / `en_US`；各攻坚线新增词条
 * 按模块拆分在 `l5_*.ts` / `l6_*.ts` 中增量叠加，保证多条并行工作线各自只写
 * 自己的文件，不会互相覆盖。
 */
const ZH_DICT = {
  ...zhCN,
  ...L5_SESSIONS_ZH,
  ...L5_ACTIVITY_ZH,
  ...L5_USAGE_ZH,
  ...L6_SETTINGS_ZH,
  ...L6_GLOBAL_ZH,
} as unknown as I18nDictionary;

const EN_DICT = {
  ...enUS,
  ...L5_SESSIONS_EN,
  ...L5_ACTIVITY_EN,
  ...L5_USAGE_EN,
  ...L6_SETTINGS_EN,
  ...L6_GLOBAL_EN,
} as unknown as I18nDictionary;

/**
 * 词条模板替换。
 *
 * CMP 词条同时存在三种占位符风格，必须全部支持：
 *   - `$count`       —— CMP 原生写法（`Strings.kt` 的 `fun(x: Int) = "...$x..."`）
 *   - `${seconds}`   —— CMP 模板字符串写法
 *   - `{{param}}`    —— Go 版既有字典写法
 *
 * `$name` 使用词边界匹配，避免 `$count` 误伤 `$counts` 之类的前缀词。
 */
function interpolate(str: string, params?: TranslationParams): string {
  if (!params) return str;
  return Object.entries(params).reduce((acc, [key, value]) => {
    const raw = String(value);
    const escaped = key.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
    return acc
      .replace(new RegExp(`\\{\\{${escaped}\\}\\}`, 'g'), raw)
      .replace(new RegExp(`\\$\\{${escaped}\\}`, 'g'), raw)
      .replace(new RegExp(`\\$${escaped}(?![A-Za-z0-9_])`, 'g'), raw);
  }, str);
}

/**
 * Reactive useTranslation Hook
 * Listens to useThemeStore.language and provides zero-refresh dynamic translation.
 */
export function useTranslation(): TranslationContext {
  const language = useThemeStore((state) => state.language);

  const dict: I18nDictionary = useMemo(() => {
    return language === 'en-US' ? EN_DICT : ZH_DICT;
  }, [language]);

  const t = useCallback(
    (key: I18nKey, params?: TranslationParams): string => {
      const str = (dict[key] as string) ?? (ZH_DICT[key] as string) ?? String(key);
      return interpolate(str, params);
    },
    [dict]
  );

  return { t, s: dict, language };
}
