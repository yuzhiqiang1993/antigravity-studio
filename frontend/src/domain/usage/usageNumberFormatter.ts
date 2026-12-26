import type { UsageModelBucket, UsageStats } from '../../types/ipc';
import { fillTemplate } from '../../i18n/interpolate.ts';
import { isChineseLanguage, LANGUAGE_OPTIONS, normalizeLanguage } from '../../i18n/language.ts';

/**
 * 用量页面唯一的数值展示入口。
 *
 * 中文规则与插件 shared/helpers.ts 的 fmtBig 保持一致 —— 小于 1 万显示原数，
 * 1 万以上使用"万"，1 亿以上使用"亿"，最多两位小数并去掉尾零。
 */

/** 后端汇率缓存不可用时的默认 USD→CNY 汇率（与 Go 侧 defaultUSDToCNYRate 对齐）。 */
export const DEFAULT_CNY_RATE = 7.25;

/** 固定小数位。 */
function fixed(value: number, decimals: number): string {
  if (!Number.isFinite(value)) value = 0;
  if (value < 0) value = 0;
  if (decimals <= 0) return String(Math.round(value));
  const factor = Math.pow(10, decimals);
  // 采用 half-up 舍入语义避免二进制浮点偏差
  const scaled = value * factor;
  const rounded = Math.floor(scaled + 0.5) / factor;
  const whole = Math.floor(rounded);
  let frac = Math.round((rounded - whole) * factor);
  // 进位修正：frac 可能因浮点误差等于 factor
  let wholeAdj = whole;
  if (frac >= factor) {
    frac -= factor;
    wholeAdj += 1;
  }
  return `${wholeAdj}.${String(frac).padStart(decimals, '0')}`;
}

/** 固定小数位并去掉尾随零与小数点。 */
function trimFixed(value: number, decimals: number): string {
  return fixed(value, decimals).replace(/0+$/, '').replace(/\.$/, '');
}

// 仅从本地化数据提取单位，沿用既有阈值和四舍五入规则。
const tokenUnits = new Map(LANGUAGE_OPTIONS.filter(({ value }) => isChineseLanguage(value)).map(({ value }) => {
  const format = new Intl.NumberFormat(value, { notation: 'compact' });
  const unit = (n: number) => format.formatToParts(n).find(part => part.type === 'compact')?.value;
  return [value, { tenThousand: unit(10_000), hundredMillion: unit(100_000_000) }];
}));

export function formatTokens(value: number, language?: string): string {
  const safe = Number.isFinite(value) ? Math.max(0, Math.floor(value)) : 0;
  const units = tokenUnits.get(normalizeLanguage(language));
  if (units?.tenThousand && units.hundredMillion) {
    if (safe >= 100_000_000) return `${trimFixed(safe / 100_000_000, 2)} ${units.hundredMillion}`;
    if (safe >= 10_000) return `${trimFixed(safe / 10_000, 2)} ${units.tenThousand}`;
    return String(safe);
  }
  if (safe >= 1_000_000_000) return `${fixed(safe / 1_000_000_000, 2)}B`;
  if (safe >= 1_000_000) return `${fixed(safe / 1_000_000, 1)}M`;
  if (safe >= 1_000) return `${fixed(safe / 1_000, 1)}K`;
  return String(safe);
}

/** 人民币金额（不带货币符号）。 */
export function formatCnyAmount(value: number): string {
  const safe = Number.isFinite(value) ? Math.max(0, value) : 0;
  if (safe < 0.01) return '0';
  if (safe < 1.0) return fixed(safe, 2);
  if (safe < 10.0) return fixed(safe, 1);
  return formatCount(Math.round(safe));
}

/** 美元金额（不带货币符号）。 */
export function formatUsdAmount(value: number): string {
  const safe = Number.isFinite(value) ? Math.max(0, value) : 0;
  if (safe === 0) return '0';
  if (safe < 0.01) return safe.toLocaleString('en-US', { maximumSignificantDigits: 2, useGrouping: false });
  if (safe < 1.0) return fixed(safe, 2);
  if (safe < 10.0) return fixed(safe, 1);
  return formatCount(Math.round(safe));
}

/** 单次调用可能只匹配部分价格。未匹配的部分不能视为免费。 */
export function usageCostCoverage(stats: UsageStats) {
  const unpriced = stats.unpriced_calls ?? 0;
  const incomplete = Boolean(stats.cost_lower_bound || unpriced > 0 || stats.unpriced_tokens > 0 || stats.uncertain_calls > 0);
  const pricingMatched = !incomplete || stats.estimated_cost_usd > 0 || stats.total_calls > unpriced ||
    (stats.model_buckets ?? []).some((bucket) => bucket.pricing_matched);
  return { pricingMatched, incomplete };
}

export function modelCostCoverage(bucket: UsageModelBucket) {
  const pricingMatched = bucket.pricing_status !== 'unpriced' &&
    (bucket.pricing_matched === true || (bucket.cost_usd ?? 0) > 0);
  return { pricingMatched, incomplete: bucket.pricing_status === 'partial' || Boolean(bucket.cost_lower_bound) };
}

export function usageCostLabel(
  costUsd: number,
  pricingMatched: boolean,
  incomplete: boolean,
  dict: { usageCostUnavailable: string; usageCostLowerBound: string; usageCostValue: string },
): string {
  if (!pricingMatched && costUsd <= 0) return dict.usageCostUnavailable;
  return fillTemplate(incomplete ? dict.usageCostLowerBound : dict.usageCostValue, { cost: formatUsdAmount(costUsd) });
}

const countFormats = new Map(LANGUAGE_OPTIONS.map(({ value }) => [value, new Intl.NumberFormat(value)]));

export function countParams(value: number, language: string) {
  const rawCount = Number.isFinite(value) ? Math.max(0, Math.floor(value)) : 0;
  const count = countFormats.get(normalizeLanguage(language))!.format(rawCount);
  return { count, rawCount };
}

/** 整数千位分组（不使用 Token 缩写）。 */
export function formatCount(value: number): string {
  const safe = Number.isFinite(value) ? Math.max(0, Math.floor(value)) : 0;
  const s = String(safe);
  if (s.length <= 3) return s;
  const parts: string[] = [];
  const firstGroup = s.length % 3;
  let i = 0;
  if (firstGroup > 0) {
    parts.push(s.substring(0, firstGroup));
    i = firstGroup;
  }
  while (i < s.length) {
    parts.push(s.substring(i, i + 3));
    i += 3;
  }
  return parts.join(',');
}

/** 百分比，默认保留一位小数。 */
export function formatPercent(value: number, decimals = 1): string {
  const safe = Number.isFinite(value) ? Math.max(0, value) : 0;
  return fixed(safe, decimals);
}

export function formatUsageAxisLabel(date: string, hourly: boolean, language?: string): string {
  if (!hourly) return formatShortDate(date, language);
  // 仅缩短展示，原始日期和 UTC offset 留在桶中供 tooltip 使用。
  return date.match(/(?:^| )(\d{1,2}:\d{2})(?: |$)/)?.[1].padStart(5, '0') ?? date;
}

/** 短日期：中文 "M月D日"，英文 "Mon D"。 */
export function formatShortDate(isoDate: string, language?: string): string {
  const parts = (isoDate ?? '').split('-');
  if (parts.length < 3) return isoDate;
  const month = Number.parseInt(parts[1], 10);
  const day = Number.parseInt(parts[2].substring(0, 2), 10);
  // 桶内的月日按原样展示。用闰年承载 2 月 29 日，避免时区换算跨天。
  const date = new Date(Date.UTC(2000, month - 1, day));
  if (date.getUTCMonth() !== month - 1 || date.getUTCDate() !== day) return isoDate;
  return date.toLocaleDateString(normalizeLanguage(language), { month: 'short', day: 'numeric', timeZone: 'UTC' });
}

function trimTrailingZeros(formatted: string): string {
  return formatted.replace(/\.0+$/, '').replace(/(\.\d*[1-9])0+$/, '$1');
}

/** 紧凑 K/M/B Token 缩写（如 176M、42.8K、1.25B、0），用于托盘窄栏防溢出展示。 */
export function compactTokens(value: number): string {
  const safe = Number.isFinite(value) ? Math.max(0, Math.floor(value)) : 0;
  if (safe === 0) return '0';
  if (safe >= 1_000_000_000) {
    const b = safe / 1_000_000_000;
    return b >= 100 ? `${Math.round(b)}B` : `${trimTrailingZeros(b.toFixed(2))}B`;
  }
  if (safe >= 1_000_000) {
    const m = safe / 1_000_000;
    return m >= 100 ? `${Math.round(m)}M` : `${trimTrailingZeros(m.toFixed(1))}M`;
  }
  if (safe >= 1_000) {
    const k = safe / 1_000;
    return k >= 100 ? `${Math.round(k)}K` : `${trimTrailingZeros(k.toFixed(1))}K`;
  }
  return String(safe);
}

/** 金额固定保留 2 位小数并带千分位（如 198.34、1,240.50、0.00）。 */
export function formatCurrencyTwoDecimals(value: number): string {
  const safe = Number.isFinite(value) ? Math.max(0, value) : 0;
  const roundedCents = Math.round(safe * 100);
  const whole = Math.floor(roundedCents / 100);
  const cents = String(roundedCents % 100).padStart(2, '0');
  return `${formatCount(whole)}.${cents}`;
}

/** 美元副标题金额：常规保留 2 位小数带千分位；非零但不足 1 美分时最多保留 4 位小数避免误显 0.00。 */
export function formatUsdSubtitle(value: number): string {
  const safe = Number.isFinite(value) ? Math.max(0, value) : 0;
  if (safe > 0 && safe < 0.01) {
    return trimTrailingZeros(safe.toFixed(4));
  }
  return formatCurrencyTwoDecimals(safe);
}

/** 趋势图 Y 轴紧凑人民币刻度（如 ¥0、¥0.50、¥18.5、¥240、¥1.2K）。 */
export function formatCompactCnyAxis(value: number): string {
  const safe = Number.isFinite(value) ? Math.max(0, value) : 0;
  if (safe <= 0) return '¥0';
  if (safe >= 10_000) {
    return `¥${trimTrailingZeros((safe / 1_000).toFixed(0))}K`;
  }
  if (safe >= 1_000) {
    return `¥${trimTrailingZeros((safe / 1_000).toFixed(1))}K`;
  }
  if (safe >= 100) {
    return `¥${Math.round(safe)}`;
  }
  if (safe >= 1) {
    return `¥${trimTrailingZeros(safe.toFixed(1))}`;
  }
  return `¥${safe.toFixed(2)}`;
}
