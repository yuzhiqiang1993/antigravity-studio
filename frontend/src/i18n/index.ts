import { useMemo, useCallback } from 'react';
import { useThemeStore } from '../stores/useThemeStore';
import { ZH_DICT, EN_DICT, interpolateMessage } from './lookup.ts';
import type { I18nDictionary, I18nKey, TranslationParams, TranslationContext } from './types.ts';

export * from './types.ts';
export { ZH_DICT, EN_DICT, translateMessage, interpolateMessage } from './lookup.ts';
export { zhCN } from './zh_CN.ts';
export { enUS } from './en_US.ts';
export { L5_SESSIONS_ZH, L5_SESSIONS_EN } from './l5_sessions.ts';
export { L5_ACTIVITY_ZH, L5_ACTIVITY_EN } from './l5_activity.ts';
export { L5_USAGE_ZH, L5_USAGE_EN } from './l5_usage.ts';
export { L6_SETTINGS_ZH, L6_SETTINGS_EN } from './l6_settings.ts';
export { L6_GLOBAL_ZH, L6_GLOBAL_EN } from './l6_global.ts';
export { ZH_TRAY } from './locales/zh-CN/tray.ts';
export { EN_TRAY } from './locales/en-US/tray.ts';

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
      const str = dict[key] ?? ZH_DICT[key] ?? String(key);
      return interpolateMessage(str, params);
    },
    [dict]
  );

  return { t, s: dict, language };
}
