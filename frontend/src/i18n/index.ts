import { useCallback } from 'react';
import { useThemeStore } from '../stores/useThemeStore';
import { dictionaryFor, translateMessage } from './lookup.ts';
import type { I18nKey, TranslationParams, TranslationContext } from './types.ts';

export * from './types.ts';
export { ZH_DICT, EN_DICT, translateMessage, interpolateMessage } from './lookup.ts';

/** 供通知和 IPC 错误在发生时读取最新语言，不缓存翻译结果。 */
export function currentMessage(key: I18nKey, params?: TranslationParams): string {
  return translateMessage(useThemeStore.getState().language, key, params);
}

/** 组件随语言设置更新。 */
export function useTranslation(): TranslationContext {
  const language = useThemeStore((state) => state.language);

  const t = useCallback(
    (key: I18nKey, params?: TranslationParams) => translateMessage(language, key, params),
    [language]
  );

  return { t, s: dictionaryFor(language), language };
}
