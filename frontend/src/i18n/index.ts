import { useMemo, useCallback } from 'react';
import { useThemeStore } from '../stores/useThemeStore';
import { ZH_DICT, EN_DICT, interpolateMessage } from './lookup.ts';
import type { I18nDictionary, I18nKey, TranslationParams, TranslationContext } from './types.ts';

export * from './types.ts';
export { ZH_DICT, EN_DICT, translateMessage, interpolateMessage } from './lookup.ts';
export { zhCN } from './locales/zh-CN/index.ts';
export { enUS } from './locales/en-US/index.ts';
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
