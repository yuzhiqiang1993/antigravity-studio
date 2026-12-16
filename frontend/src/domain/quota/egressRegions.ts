export interface EgressRegionLike {
  region_code?: string | null;
  country_name?: string | null;
  checked_at?: number;
  error?: string;
}

export const EGRESS_REGION_ZH_NAMES: Record<string, string> = {
  US: '美国',
  JP: '日本',
  SG: '新加坡',
  TW: '中国台湾',
  HK: '中国香港',
  MO: '中国澳门',
  CN: '中国大陆',
  GB: '英国',
  KR: '韩国',
  CA: '加拿大',
  DE: '德国',
  FR: '法国',
  AU: '澳大利亚',
  NL: '荷兰',
  IN: '印度',
  IE: '爱尔兰',
  CH: '瑞士',
  SE: '瑞典',
  NO: '挪威',
  FI: '芬兰',
  DK: '丹麦',
  IT: '意大利',
  ES: '西班牙',
  PL: '波兰',
  BR: '巴西',
  MX: '墨西哥',
  AR: '阿根廷',
  MY: '马来西亚',
  TH: '泰国',
  VN: '越南',
  ID: '印度尼西亚',
  PH: '菲律宾',
  NZ: '新西兰',
  TR: '土耳其',
  RU: '俄罗斯',
  UA: '乌克兰',
  IL: '以色列',
  AE: '阿联酋',
  ZA: '南非',
};

export function normalizeEgressRegionCode(code?: string | null): string {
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
  isEn: boolean,
): string {
  if (!result || result.error) return '';
  const code = normalizeEgressRegionCode(result.region_code);
  const countryName = (result.country_name ?? '').trim();
  if (!code) return countryName;
  let displayName = isEn ? countryName : (EGRESS_REGION_ZH_NAMES[code] || countryName);
  if (!displayName && /^[A-Z]{2}$/.test(code) && typeof Intl.DisplayNames === 'function') {
    displayName = new Intl.DisplayNames(isEn ? 'en' : 'zh-CN', { type: 'region', fallback: 'none' }).of(code) ?? '';
  }
  return displayName ? `${displayName} (${code})` : code;
}
