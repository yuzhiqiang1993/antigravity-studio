import { normalizeLanguage, type SupportedLanguage } from './language.ts';
import { ZH_ENTRY } from './locales/zh-CN/entry.ts';
import { EN_ENTRY } from './locales/en-US/entry.ts';
import { TW_ENTRY } from './locales/zh-TW/entry.ts';
import { JA_ENTRY } from './locales/ja/entry.ts';
import { KO_ENTRY } from './locales/ko/entry.ts';
import { ES_ENTRY } from './locales/es/entry.ts';
import { PT_BR_ENTRY } from './locales/pt-BR/entry.ts';
import { ID_ENTRY } from './locales/id/entry.ts';
import { VI_ENTRY } from './locales/vi/entry.ts';
import { RU_ENTRY } from './locales/ru/entry.ts';

// 业务模块加载失败时，仍可独立渲染错误和重试按钮。
type EntryCopy = Record<keyof typeof ZH_ENTRY, string>;
const entries: Record<SupportedLanguage, EntryCopy> = {
  'zh-CN': ZH_ENTRY,
  'en-US': EN_ENTRY,
  'zh-TW': TW_ENTRY,
  ja: JA_ENTRY,
  ko: KO_ENTRY,
  es: ES_ENTRY,
  'pt-BR': PT_BR_ENTRY,
  id: ID_ENTRY,
  vi: VI_ENTRY,
  ru: RU_ENTRY,
};

export function entryCopy(language: string): EntryCopy {
  return entries[normalizeLanguage(language)];
}
