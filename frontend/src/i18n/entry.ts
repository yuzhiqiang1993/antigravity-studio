import { normalizeLanguage, type SupportedLanguage } from './language.ts';
import { ZH_ENTRY } from './locales/zh-CN/entry.ts';
import { EN_ENTRY } from './locales/en-US/entry.ts';

// 业务模块加载失败时，仍可独立渲染错误和重试按钮。
type EntryCopy = Record<keyof typeof ZH_ENTRY, string>;
const entries: Record<SupportedLanguage, EntryCopy> = { 'zh-CN': ZH_ENTRY, 'en-US': EN_ENTRY };

export function entryCopy(language: string): EntryCopy {
  return entries[normalizeLanguage(language)];
}
