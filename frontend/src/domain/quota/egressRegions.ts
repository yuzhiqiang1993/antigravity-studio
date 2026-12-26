import { DEFAULT_LANGUAGE, normalizeLanguage, type SupportedLanguage } from '../../i18n/language.ts';
import { dictionaryFor } from '../../i18n/lookup.ts';
import type { I18nKey } from '../../i18n/types.ts';

interface EgressRegionLike {
  region_code?: string | null;
  country_name?: string | null;
  checked_at?: number;
  error?: string;
}

// 仅覆盖原地区表中的条款名称，其他地区保留上游原名。此表不参与可用性判断。
const localizedTermsRegions = new Set([
  'US', 'JP', 'SG', 'TW', 'HK', 'MO', 'CN', 'GB', 'KR', 'CA', 'DE', 'FR', 'AU',
  'NL', 'IN', 'IE', 'CH', 'SE', 'NO', 'FI', 'DK', 'IT', 'ES', 'PL', 'BR', 'MX',
  'AR', 'MY', 'TH', 'VN', 'ID', 'PH', 'NZ', 'TR', 'RU', 'UA', 'IL', 'AE', 'ZA',
]);
const regionLabels: Record<string, I18nKey> = {
  CN: 'accountsEgressRegionCN',
  HK: 'accountsEgressRegionHK',
  MO: 'accountsEgressRegionMO',
  TW: 'accountsEgressRegionTW',
  AE: 'accountsEgressRegionAE',
};
const regionNames = new Map<SupportedLanguage, Intl.DisplayNames>();

function localizedRegionName(code: string, language: SupportedLanguage): string | undefined {
  if (!/^[A-Z]{2}$/.test(code)) return;
  const key = regionLabels[code];
  if (key) return dictionaryFor(language)[key];
  if (typeof Intl.DisplayNames !== 'function') return;
  let names = regionNames.get(language);
  if (!names) {
    names = new Intl.DisplayNames(language, { type: 'region', fallback: 'none' });
    regionNames.set(language, names);
  }
  return names.of(code);
}

function normalizeEgressRegionCode(code?: string | null): string {
  return (code ?? '').trim().toUpperCase();
}

// 条款页和 FAQ 的少数地区拼写不同。这里只对齐名称，支持范围以线上名单为准。
const countryAliases: Record<string, string> = {
  macao: 'macau',
  'hong kong sar china': 'hong kong',
  'macao sar china': 'macau',
  korea: 'south korea',
  turkey: 'türkiye',
  bahamas: 'the bahamas',
  gambia: 'the gambia',
  'czech republic': 'czechia',
};

function countryKey(name: string): string {
  const key = name.trim().toLowerCase().replace(/’/g, "'");
  return countryAliases[key] ?? key;
}

export function egressAvailability(result: EgressRegionLike | null | undefined, countries?: readonly string[] | null) {
  const name = result?.country_name?.trim();
  if (!name || result?.error || !countries?.length) return 'unknown';
  const key = countryKey(name);
  if (countries.some((country) => countryKey(country) === key)) return 'listed';
  if (countries.some((country) => countryKey(country) === `${key} (supported territories)`)) return 'unknown';
  return result?.region_code ? 'unlisted' : 'unknown';
}

export function egressShortCode(result?: EgressRegionLike | null): string {
  if (!result || result.error) return '';
  const code = normalizeEgressRegionCode(result.region_code);
  if (code) return code;
  return (result.country_name ?? '').trim();
}

export function formatEgressCountryDisplay(
  result: EgressRegionLike | null | undefined,
  language: string,
): string {
  if (!result || result.error) return '';
  const code = normalizeEgressRegionCode(result.region_code);
  const countryName = (result.country_name ?? '').trim();
  if (!code) return countryName;
  const locale = normalizeLanguage(language);
  const localize = !countryName || (locale !== DEFAULT_LANGUAGE && localizedTermsRegions.has(code));
  const displayName = localize ? localizedRegionName(code, locale) ?? countryName : countryName;
  return displayName ? `${displayName} (${code})` : code;
}
