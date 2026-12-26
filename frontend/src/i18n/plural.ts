import type { I18nKey, TranslationParams } from './types.ts';

export type PluralVariants = Partial<Record<Intl.LDMLPluralRule, string>> & { param?: string };
export type PluralDictionary = Partial<Record<I18nKey, PluralVariants>>;

const rules = new Map<string, Intl.PluralRules>();

// 先用原始数量选择整句，再插入用于显示的值。格式化后的“1,021”或“1.2K”不能用来选词形。
export function pluralTemplate(
  language: string,
  variants: PluralVariants,
  params: TranslationParams,
): string | undefined {
  const value = params.rawCount ?? params[variants.param ?? 'count'];
  if (value == null || value === '') return;
  const count = Number(value);
  if (!Number.isFinite(count)) return;
  let rule = rules.get(language);
  if (!rule) {
    rule = new Intl.PluralRules(language);
    rules.set(language, rule);
  }
  return variants[rule.select(count)];
}
