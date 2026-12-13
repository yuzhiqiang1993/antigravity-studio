import { useCallback } from 'react';
import { useThemeStore } from '../stores/useThemeStore';
import { dictionaryFor, translateMessage } from './lookup.ts';
import type { I18nKey, TranslationParams, TranslationContext } from './types.ts';

export * from './types.ts';
export { ZH_DICT, EN_DICT, translateMessage, interpolateMessage } from './lookup.ts';

/**
 * Reactive useTranslation Hook
 * Listens to useThemeStore.language and provides zero-refresh dynamic translation.
 */
export function useTranslation(): TranslationContext {
  const language = useThemeStore((state) => state.language);

  const t = useCallback(
    (key: I18nKey, params?: TranslationParams) => translateMessage(language, key, params),
    [language]
  );

  return { t, s: dictionaryFor(language), language };
}
